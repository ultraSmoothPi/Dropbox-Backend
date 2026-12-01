package services

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	zerologlog "github.com/rs/zerolog/log"
	"github.com/ultrasmoothpi/dropbox-backend/internal/models"
	"github.com/ultrasmoothpi/dropbox-backend/internal/repositories"
)

var (
	ErrInvalidDeviceLog = errors.New("invalid device log")
	ErrInvalidLogImage  = errors.New("invalid log image")
)

const (
	maxLogPayloadBytes = 64 << 10
	maxLogImageBytes   = 3 << 20
	maxLogImages       = 5
)

var logTypes = map[string]struct{}{
	models.LogTypePersonDetected: {},
	models.LogTypeParcelUnknown:  {},
	models.LogTypeParcelStored:   {},
	models.LogTypeParcelRejected: {},
	models.LogTypeBoxTampered:    {},
	models.LogTypeBoxOffline:     {},
}

var logImageKinds = map[string]struct{}{
	"face":   {},
	"parcel": {},
	"scene":  {},
}

type DeviceLogService struct {
	logs        repositories.DeviceLogRepository
	boxes       repositories.DropBoxRepository
	intrusions  repositories.IntrusionEventRepository
	files       repositories.FileRepository
	alerts      *LineAlertService
	mu          sync.RWMutex
	subscribers map[chan *models.DeviceLog]struct{}
}

func NewDeviceLogService(logs repositories.DeviceLogRepository, boxes repositories.DropBoxRepository, intrusions repositories.IntrusionEventRepository, files repositories.FileRepository, alerts *LineAlertService) *DeviceLogService {
	return &DeviceLogService{logs: logs, boxes: boxes, intrusions: intrusions, files: files, alerts: alerts, subscribers: make(map[chan *models.DeviceLog]struct{})}
}

// ReceiveMessage handles dropbox/{boxId}/logs messages from an authenticated device.
func (s *DeviceLogService) ReceiveMessage(ctx context.Context, topic string, payload []byte, _ byte) error {
	parts := strings.Split(topic, "/")
	if len(parts) != 3 || parts[0] != "dropbox" || parts[2] != "logs" {
		return nil
	}
	boxID := parts[1]
	if _, err := uuid.Parse(boxID); err != nil {
		return nil
	}
	if len(payload) == 0 || len(payload) > maxLogPayloadBytes {
		return ErrInvalidDeviceLog
	}
	var envelope models.DeviceLogEnvelope
	if err := json.Unmarshal(payload, &envelope); err != nil {
		return fmt.Errorf("%w: invalid JSON", ErrInvalidDeviceLog)
	}
	log, err := s.fromEnvelope(ctx, boxID, &envelope)
	if err != nil {
		return err
	}
	_, err = s.record(ctx, log)
	return err
}

func (s *DeviceLogService) fromEnvelope(ctx context.Context, boxID string, envelope *models.DeviceLogEnvelope) (*models.DeviceLog, error) {
	if envelope.Version != 1 || envelope.BoxID != boxID {
		return nil, ErrInvalidDeviceLog
	}
	if _, err := uuid.Parse(envelope.EventID); err != nil {
		return nil, ErrInvalidDeviceLog
	}
	if _, ok := logTypes[envelope.Type]; !ok || envelope.Type == models.LogTypeBoxOffline {
		return nil, ErrInvalidDeviceLog
	}
	severity := strings.TrimSpace(envelope.Severity)
	if severity == "" {
		severity = models.LogSeverityInfo
	}
	if severity != models.LogSeverityInfo && severity != models.LogSeverityWarning && severity != models.LogSeverityCritical {
		return nil, ErrInvalidDeviceLog
	}
	now := time.Now().UTC()
	if envelope.OccurredAt.IsZero() || envelope.OccurredAt.After(now.Add(5*time.Minute)) || envelope.OccurredAt.Before(now.Add(-24*time.Hour)) {
		return nil, ErrInvalidDeviceLog
	}
	if envelope.Seq != nil && *envelope.Seq < 0 {
		return nil, ErrInvalidDeviceLog
	}
	if len(envelope.Images) > maxLogImages {
		return nil, ErrInvalidDeviceLog
	}
	images := make([]models.LogImage, 0, len(envelope.Images))
	for _, image := range envelope.Images {
		if _, ok := logImageKinds[image.Kind]; !ok {
			return nil, ErrInvalidDeviceLog
		}
		if !validLogImageKey(image.Key, boxID, envelope.EventID) {
			return nil, ErrInvalidDeviceLog
		}
		images = append(images, image)
	}
	data := envelope.Data
	if len(data) == 0 {
		data = json.RawMessage(`{}`)
	}
	if !json.Valid(data) {
		return nil, ErrInvalidDeviceLog
	}
	box, err := s.boxes.GetClaimedByID(ctx, boxID)
	if err != nil {
		return nil, err
	}
	if box.UserID == nil {
		return nil, ErrInvalidDeviceLog
	}
	var intrusionEventID *string
	if envelope.Type == models.LogTypePersonDetected || envelope.Type == models.LogTypeBoxTampered {
		id := ""
		var fields map[string]any
		if json.Unmarshal(data, &fields) == nil {
			if value, ok := fields["intrusionEventId"].(string); ok {
				id = value
			}
		}
		// Person events always come from the burst upload. Tamper events only
		// link to an intrusion record when the device supplies its identifier.
		if id == "" && envelope.Type == models.LogTypePersonDetected {
			id = envelope.EventID
		}
		if id != "" {
			if _, err := uuid.Parse(id); err != nil {
				return nil, ErrInvalidDeviceLog
			}
			event, err := s.intrusions.GetByID(ctx, id)
			if err != nil || event.DropBoxID == nil || *event.DropBoxID != boxID {
				return nil, ErrInvalidDeviceLog
			}
			intrusionEventID = &id
		}
	}
	imageStatus := models.LogImageStatusPresent
	if len(images) == 0 && (envelope.Type == models.LogTypeParcelUnknown || envelope.Type == models.LogTypeParcelStored || envelope.Type == models.LogTypeParcelRejected) {
		imageStatus = models.LogImageStatusMissing
	}
	received := now
	created := now
	return &models.DeviceLog{
		ID: &envelope.EventID, DropBoxID: &boxID, UserID: box.UserID,
		Type: &envelope.Type, Severity: &severity, Source: stringPointer(models.LogSourceDevice),
		Seq: envelope.Seq, OccurredAt: &envelope.OccurredAt, ReceivedAt: &received,
		Data: data, Images: images, IntrusionEventID: intrusionEventID,
		ImageStatus: &imageStatus, CreatedAt: &created,
	}, nil
}

// RecordOffline creates the server-side "box unreachable" log. It is debounced
// so a flapping connection does not flood the timeline.
func (s *DeviceLogService) RecordOffline(ctx context.Context, boxID string, lastSeenAt *time.Time) error {
	if _, err := uuid.Parse(boxID); err != nil {
		return nil
	}
	now := time.Now().UTC()
	recent, err := s.logs.HasRecent(ctx, boxID, models.LogTypeBoxOffline, now.Add(-5*time.Minute))
	if err != nil || recent {
		return err
	}
	box, err := s.boxes.GetClaimedByID(ctx, boxID)
	if err != nil {
		if errors.Is(err, repositories.ErrDropBoxNotFound) {
			return nil
		}
		return err
	}
	if box.UserID == nil {
		return nil
	}
	data := map[string]any{"reason": "lwt"}
	if lastSeenAt != nil {
		data["lastSeenAt"] = lastSeenAt.UTC().Format(time.RFC3339)
	}
	encoded, _ := json.Marshal(data)
	id := uuid.NewString()
	logType := models.LogTypeBoxOffline
	severity := models.LogSeverityCritical
	source := models.LogSourceServer
	imageStatus := models.LogImageStatusPresent
	created := now
	log := &models.DeviceLog{
		ID: &id, DropBoxID: &boxID, UserID: box.UserID, Type: &logType,
		Severity: &severity, Source: &source, OccurredAt: &now, ReceivedAt: &now,
		Data: encoded, Images: []models.LogImage{}, ImageStatus: &imageStatus, CreatedAt: &created,
	}
	_, err = s.record(ctx, log)
	return err
}

// StoreImage persists an HTTPS-uploaded image and returns the key that the
// device must put in the MQTT log payload.
func (s *DeviceLogService) StoreImage(ctx context.Context, boxID, eventID, kind string, index int, image *models.EventImage) (*models.LogImage, error) {
	if _, err := uuid.Parse(boxID); err != nil {
		return nil, ErrInvalidLogImage
	}
	if _, err := uuid.Parse(eventID); err != nil {
		return nil, ErrInvalidLogImage
	}
	if _, ok := logImageKinds[kind]; !ok || index < 0 || index >= maxLogImages {
		return nil, ErrInvalidLogImage
	}
	if image == nil || image.ContentType == nil || image.Data == nil || len(*image.Data) == 0 || len(*image.Data) > maxLogImageBytes {
		return nil, ErrInvalidLogImage
	}
	if _, err := s.boxes.GetClaimedByID(ctx, boxID); err != nil {
		return nil, ErrInvalidLogImage
	}
	file, err := s.files.StoreLogImage(ctx, boxID, eventID, kind, index, image)
	if err != nil {
		return nil, err
	}
	if file.Path == nil {
		return nil, errors.New("stored image has no key")
	}
	sum := sha256.Sum256(*image.Data)
	return &models.LogImage{
		Key: *file.Path, Kind: kind, ContentType: *image.ContentType,
		Size: int64(len(*image.Data)), SHA256: hex.EncodeToString(sum[:]),
	}, nil
}

func (s *DeviceLogService) List(ctx context.Context, owner int64, limit int) ([]*models.DeviceLog, error) {
	if owner < 1 {
		return nil, ErrInvalidDeviceLog
	}
	return s.logs.ListByOwner(ctx, owner, limit)
}

func (s *DeviceLogService) ReadImage(ctx context.Context, owner int64, id string, index int) ([]byte, string, error) {
	log, err := s.logs.GetByOwner(ctx, owner, id)
	if err != nil {
		return nil, "", err
	}
	if index < 0 || index >= len(log.Images) {
		return nil, "", repositories.ErrDeviceLogNotFound
	}
	image := log.Images[index]
	data, err := s.files.Read(ctx, image.Key)
	if err != nil {
		return nil, "", err
	}
	contentType := image.ContentType
	if contentType == "" {
		contentType = "image/jpeg"
		if strings.HasSuffix(strings.ToLower(image.Key), ".png") {
			contentType = "image/png"
		}
	}
	return data, contentType, nil
}

func (s *DeviceLogService) Subscribe() (<-chan *models.DeviceLog, func()) {
	ch := make(chan *models.DeviceLog, 64)
	s.mu.Lock()
	s.subscribers[ch] = struct{}{}
	s.mu.Unlock()
	var once sync.Once
	cancel := func() {
		once.Do(func() {
			s.mu.Lock()
			delete(s.subscribers, ch)
			close(ch)
			s.mu.Unlock()
		})
	}
	return ch, cancel
}

func (s *DeviceLogService) record(ctx context.Context, log *models.DeviceLog) (bool, error) {
	inserted, err := s.logs.Create(ctx, log)
	if err != nil || !inserted {
		return inserted, err
	}
	if s.alerts != nil {
		// LINE is best-effort and must not delay MQTT ingestion or the SSE feed.
		go func(deviceLog *models.DeviceLog) {
			notifyCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			if notifyErr := s.alerts.NotifyDeviceLog(notifyCtx, deviceLog); notifyErr != nil {
				zerologlog.Error().Err(notifyErr).Str("log_id", valueOrEmpty(deviceLog.ID)).Msg("LINE device log notification failed")
			}
		}(log)
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	for ch := range s.subscribers {
		select {
		case ch <- log:
		default:
		}
	}
	return true, nil
}

func valueOrEmpty(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func validLogImageKey(key, boxID, eventID string) bool {
	if key == "" || len(key) > 512 || strings.Contains(key, "..") || strings.HasPrefix(key, "/") {
		return false
	}
	logPrefix := "logs/" + boxID + "/" + eventID + "/"
	eventPrefix := "events/" + boxID + "/" + eventID + "/"
	return strings.HasPrefix(key, logPrefix) || strings.HasPrefix(key, eventPrefix)
}

func stringPointer(value string) *string { return &value }
