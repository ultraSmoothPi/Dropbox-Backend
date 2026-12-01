package services

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/rs/zerolog/log"
	"github.com/ultrasmoothpi/dropbox-backend/internal/adapters/secondary/gemini"
	"github.com/ultrasmoothpi/dropbox-backend/internal/config"
	"github.com/ultrasmoothpi/dropbox-backend/internal/models"
	"github.com/ultrasmoothpi/dropbox-backend/internal/repositories"
)

var (
	ErrInvalidIntrusionEvent  = errors.New("invalid intrusion event")
	ErrIntrusionEventConflict = errors.New("event identifier already belongs to another box")
)

type IntrusionService struct {
	events   repositories.IntrusionEventRepository
	boxes    repositories.DropBoxRepository
	users    repositories.UserRepository
	files    repositories.FileRepository
	analyzer gemini.Analyzer
	line     LineNotifier
	model    string
}

type LineNotifier interface {
	SendText(context.Context, string, string) error
}

func NewIntrusionService(events repositories.IntrusionEventRepository, boxes repositories.DropBoxRepository, users repositories.UserRepository, files repositories.FileRepository, analyzer gemini.Analyzer, line LineNotifier, cfg *config.Config) *IntrusionService {
	return &IntrusionService{events: events, boxes: boxes, users: users, files: files, analyzer: analyzer, line: line, model: cfg.GeminiModel}
}

func (s *IntrusionService) Upload(ctx context.Context, input *models.CreateIntrusionEventInput) (*models.IntrusionEvent, error) {
	if input == nil || input.ID == nil || input.DropBoxID == nil || input.CapturedAt == nil || input.Detector == nil || input.MotionScore == nil || len(input.Images) < 1 || len(input.Images) > 5 {
		return nil, ErrInvalidIntrusionEvent
	}
	if _, err := uuid.Parse(*input.ID); err != nil {
		return nil, ErrInvalidIntrusionEvent
	}
	if _, err := uuid.Parse(*input.DropBoxID); err != nil {
		return nil, ErrInvalidIntrusionEvent
	}
	now := time.Now().UTC()
	if input.CapturedAt.After(now.Add(5*time.Minute)) || input.CapturedAt.Before(now.Add(-24*time.Hour)) {
		return nil, ErrInvalidIntrusionEvent
	}
	if *input.MotionScore < 0 || *input.MotionScore > 1 {
		return nil, ErrInvalidIntrusionEvent
	}
	if *input.Detector != "pir" && *input.Detector != "frame_difference" && *input.Detector != "manual_test" && *input.Detector != "accelerometer" {
		return nil, ErrInvalidIntrusionEvent
	}
	if _, err := s.boxes.GetClaimedByID(ctx, *input.DropBoxID); err != nil {
		return nil, err
	}
	status := "uploading"
	attempts := 0
	created := now
	event := &models.IntrusionEvent{ID: input.ID, DropBoxID: input.DropBoxID, CapturedAt: input.CapturedAt, Detector: input.Detector, MotionScore: input.MotionScore, Status: &status, Attempts: &attempts, CreatedAt: &created, UpdatedAt: &created}
	newEvent, err := s.events.CreateUploading(ctx, event)
	if errors.Is(err, repositories.ErrIntrusionEventConflict) {
		return nil, ErrIntrusionEventConflict
	}
	if err != nil {
		return nil, err
	}
	if !newEvent {
		existing, err := s.events.GetByID(ctx, *input.ID)
		if err != nil {
			return nil, err
		}
		if existing.Status == nil || *existing.Status != "uploading" {
			return existing, nil
		}
		event = existing
	}
	paths := make([]string, 0, len(input.Images))
	stored := make([]*models.StoredFile, 0, len(input.Images))
	for index, image := range input.Images {
		file, storeErr := s.files.StoreEventImage(ctx, *input.DropBoxID, *input.ID, index, image)
		if storeErr != nil {
			for _, saved := range stored {
				_ = s.files.Delete(ctx, saved)
			}
			_ = s.events.MarkUploadFailed(ctx, *input.ID, storeErr.Error())
			return nil, storeErr
		}
		stored = append(stored, file)
		paths = append(paths, *file.Path)
	}
	if err = s.events.MarkQueued(ctx, *input.ID, paths); err != nil {
		for _, saved := range stored {
			_ = s.files.Delete(ctx, saved)
		}
		return nil, err
	}
	event.ImagePaths = &paths
	status = "queued"
	event.Status = &status
	event.UpdatedAt = &now
	return event, nil
}

func (s *IntrusionService) List(ctx context.Context, ownerID int64, limit int) ([]*models.IntrusionEvent, error) {
	return s.events.ListByOwner(ctx, ownerID, limit)
}
func (s *IntrusionService) PublicImageURL(path string) string { return s.files.PublicURL(path) }

func (s *IntrusionService) ReadImage(ctx context.Context, ownerID int64, eventID string, index int) ([]byte, string, error) {
	event, err := s.events.GetByOwner(ctx, ownerID, eventID)
	if err != nil {
		return nil, "", err
	}
	if event.ImagePaths == nil || index < 0 || index >= len(*event.ImagePaths) {
		return nil, "", repositories.ErrIntrusionEventNotFound
	}
	path := (*event.ImagePaths)[index]
	data, err := s.files.Read(ctx, path)
	if err != nil {
		return nil, "", err
	}
	return data, gemini.ContentTypeForPath(path), nil
}

func (s *IntrusionService) ProcessNext(ctx context.Context) (bool, error) {
	now := time.Now().UTC()
	event, err := s.events.ClaimNext(ctx, now)
	if err != nil || event == nil {
		return false, err
	}
	paths := []string{}
	if event.ImagePaths != nil {
		paths = *event.ImagePaths
	}
	images := make([]*models.EventImage, 0, len(paths))
	for _, path := range paths {
		data, readErr := s.files.Read(ctx, path)
		if readErr != nil {
			err = readErr
			break
		}
		mime := gemini.ContentTypeForPath(path)
		images = append(images, &models.EventImage{ContentType: &mime, Data: &data})
	}
	var analysis *models.IntrusionAnalysis
	if err == nil {
		processCtx, cancel := context.WithTimeout(ctx, 90*time.Second)
		analysis, err = s.analyzer.Analyze(processCtx, images)
		cancel()
	}
	if err != nil {
		attempts := 0
		if event.Attempts != nil {
			attempts = *event.Attempts
		}
		retryable := true
		var apiError *gemini.APIError
		var configError *gemini.ConfigurationError
		if errors.As(err, &apiError) {
			retryable = apiError.Retryable()
		}
		if errors.As(err, &configError) {
			retryable = false
		}
		retry := attempts < 6 && retryable
		delay := time.Duration(5*math.Pow(2, float64(max(0, attempts-1)))) * time.Second
		if delay > 15*time.Minute {
			delay = 15 * time.Minute
		}
		if saveErr := s.events.Fail(ctx, *event.ID, truncateError(err.Error(), 1000), now.Add(delay), retry); saveErr != nil {
			return true, saveErr
		}
		log.Error().Err(err).Str("event_id", *event.ID).Int("attempt", attempts).Bool("retry", retry).Msg("intrusion analysis failed")
		return true, nil
	}
	if err = s.events.Complete(ctx, *event.ID, analysis, s.model, time.Now().UTC()); err != nil {
		return true, err
	}
	if analysis.Suspicious != nil && *analysis.Suspicious {
		if notifyErr := s.notifyOwner(ctx, event, analysis); notifyErr != nil {
			log.Error().Err(notifyErr).Str("event_id", *event.ID).Msg("LINE intrusion notification failed")
		}
	}
	log.Info().Str("event_id", *event.ID).Bool("suspicious", *analysis.Suspicious).Float64("confidence", *analysis.Confidence).Msg("intrusion event analyzed")
	return true, nil
}

func (s *IntrusionService) notifyOwner(ctx context.Context, event *models.IntrusionEvent, analysis *models.IntrusionAnalysis) error {
	if event.DropBoxID == nil || s.line == nil || s.users == nil {
		return nil
	}
	box, err := s.boxes.GetClaimedByID(ctx, *event.DropBoxID)
	if err != nil {
		return err
	}
	if box.UserID == nil {
		return nil
	}
	user, err := s.users.GetUserByID(ctx, *box.UserID)
	if err != nil || user == nil || user.LineUserID == nil || *user.LineUserID == "" {
		return err
	}
	// The person.detected / box.tampered log already notified the owner with
	// the photo; this is the follow-up carrying the AI verdict only.
	name := "ตู้ของคุณ"
	if box.Name != nil && *box.Name != "" {
		name = *box.Name
	}
	summary := "🤖 ผลวิเคราะห์ภาพจาก AI (" + name + "): พฤติกรรมน่าสงสัย"
	if event.CapturedAt != nil {
		summary += "\nเวลา: " + formatThaiTime(*event.CapturedAt)
	}
	if analysis.Summary != nil && *analysis.Summary != "" {
		summary += "\n" + *analysis.Summary
	}
	return s.line.SendText(ctx, *user.LineUserID, summary)
}

func (s *IntrusionService) Run(ctx context.Context) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		processed, err := s.ProcessNext(ctx)
		if err != nil {
			log.Error().Err(err).Msg("process intrusion event")
		}
		if processed {
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func truncateError(s string, max int) string {
	s = strings.TrimSpace(s)
	if len(s) > max {
		return fmt.Sprintf("%s…", s[:max])
	}
	return s
}
