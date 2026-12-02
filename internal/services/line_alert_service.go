package services

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/ultrasmoothpi/dropbox-backend/internal/config"
	"github.com/ultrasmoothpi/dropbox-backend/internal/models"
	"github.com/ultrasmoothpi/dropbox-backend/internal/repositories"
)

// LineAlertService formats event notifications and resolves the linked LINE
// recipient. Domain services call it only after an event is persisted.
type LineAlertService struct {
	users        repositories.UserRepository
	boxes        repositories.DropBoxRepository
	files        repositories.FileRepository
	line         LineNotifier
	imageBaseURL string
	imageSecret  string
}

func NewLineAlertService(users repositories.UserRepository, boxes repositories.DropBoxRepository, files repositories.FileRepository, line LineNotifier, cfg *config.Config) *LineAlertService {
	return &LineAlertService{
		users: users, boxes: boxes, files: files, line: line,
		imageBaseURL: cfg.Line.ImageBaseURL, imageSecret: cfg.JWTSecret,
	}
}

// NotifyDeviceLog sends a LINE message for a newly persisted device log.
// The log ID is deduplicated by the repository before this method is called.
func (s *LineAlertService) NotifyDeviceLog(ctx context.Context, log *models.DeviceLog) error {
	if s == nil || log == nil || log.UserID == nil || log.Type == nil {
		return nil
	}
	name := "your Smart Dropbox"
	if log.DropBoxID != nil && s.boxes != nil {
		if box, err := s.boxes.GetClaimedByID(ctx, *log.DropBoxID); err == nil {
			name = boxDisplayName(box)
		}
	}
	severity := models.LogSeverityInfo
	if log.Severity != nil && strings.TrimSpace(*log.Severity) != "" {
		severity = strings.TrimSpace(*log.Severity)
	}
	message := fmt.Sprintf("Smart Dropbox log\nBox: %s\nEvent: %s\nSeverity: %s", name, *log.Type, severity)
	if log.OccurredAt != nil {
		message += "\nTime: " + log.OccurredAt.UTC().Format(time.RFC3339)
	}
	if details := strings.TrimSpace(string(log.Data)); details != "" && details != "{}" {
		message += "\nDetails: " + truncateRunes(details, 1200)
	}
	if len(log.Images) > 0 {
		if originalURL, previewURL, ok := lineImageURLs(s.imageBaseURL, s.imageSecret, log.Images[0].Key); ok {
			return s.notifyWithImage(ctx, *log.UserID, message, originalURL, previewURL)
		}
	}
	return s.notify(ctx, *log.UserID, message)
}

// ReadNotificationImage serves a signed image URL that LINE can fetch without
// making the underlying SeaweedFS object publicly browsable.
func (s *LineAlertService) ReadNotificationImage(ctx context.Context, token string, preview bool) ([]byte, string, error) {
	if s == nil {
		return nil, "", ErrLineImageNotFound
	}
	return readLineImage(ctx, s.files, s.imageSecret, token, preview)
}

func (s *LineAlertService) NotifyParcelStatus(ctx context.Context, parcel *models.Parcel, boxID, status string) error {
	if s == nil || parcel == nil || parcel.UserID == nil || parcel.TrackingID == nil {
		return nil
	}
	name := "your Smart Dropbox"
	if boxID != "" && s.boxes != nil {
		if box, err := s.boxes.GetClaimedByID(ctx, boxID); err == nil {
			name = boxDisplayName(box)
		}
	}

	var message string
	switch status {
	case models.ParcelStatusComplete:
		message = fmt.Sprintf("Parcel %s has been placed in %s and is ready for pickup.", *parcel.TrackingID, name)
	case models.ParcelStatusFail:
		message = fmt.Sprintf("%s could not store parcel %s. Please check the box.", name, *parcel.TrackingID)
	default:
		return nil
	}
	return s.notify(ctx, *parcel.UserID, message)
}

func (s *LineAlertService) NotifyBoxOnboarded(ctx context.Context, box *models.DropBox) error {
	if s == nil || box == nil || box.ID == nil || box.UserID == nil {
		return nil
	}
	message := fmt.Sprintf("Smart Dropbox onboarded\nBox: %s\nID: %s", boxDisplayName(box), *box.ID)
	return s.notify(ctx, *box.UserID, message)
}

func (s *LineAlertService) notify(ctx context.Context, userID int64, message string) error {
	if s == nil || s.line == nil || s.users == nil || userID < 1 || strings.TrimSpace(message) == "" {
		return nil
	}
	user, err := s.users.GetUserByID(ctx, userID)
	if err != nil || user == nil || user.LineUserID == nil || strings.TrimSpace(*user.LineUserID) == "" {
		return err
	}
	return s.line.SendText(ctx, *user.LineUserID, message)
}

func (s *LineAlertService) notifyWithImage(ctx context.Context, userID int64, message, originalURL, previewURL string) error {
	if s == nil || s.line == nil || s.users == nil || userID < 1 || strings.TrimSpace(message) == "" {
		return nil
	}
	user, err := s.users.GetUserByID(ctx, userID)
	if err != nil || user == nil || user.LineUserID == nil || strings.TrimSpace(*user.LineUserID) == "" {
		return err
	}
	if sender, ok := s.line.(LineImageNotifier); ok {
		return sender.SendTextWithImage(ctx, *user.LineUserID, message, originalURL, previewURL)
	}
	return s.line.SendText(ctx, *user.LineUserID, message)
}

func boxDisplayName(box *models.DropBox) string {
	if box != nil && box.Name != nil && strings.TrimSpace(*box.Name) != "" {
		return strings.TrimSpace(*box.Name)
	}
	return "your Smart Dropbox"
}

func truncateRunes(value string, limit int) string {
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit]) + "…"
}
