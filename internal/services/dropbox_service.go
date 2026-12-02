package services

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	zerologlog "github.com/rs/zerolog/log"
	"github.com/ultrasmoothpi/dropbox-backend/internal/config"
	"github.com/ultrasmoothpi/dropbox-backend/internal/models"
	"github.com/ultrasmoothpi/dropbox-backend/internal/repositories"
)

var (
	ErrInvalidDropBox     = errors.New("invalid drop box")
	ErrInvalidDeviceToken = errors.New("invalid device token")
)

type CertificateIssuer interface {
	IssueClientCertificate(context.Context, string, string, time.Duration) (*models.IssuedDeviceCertificate, error)
}

type BoxOnboardingNotifier interface {
	NotifyBoxOnboarded(context.Context, *models.DropBox) error
}

type DropBoxService struct {
	repo              repositories.DropBoxRepository
	issuer            CertificateIssuer
	logs              *DeviceLogService
	alerts            BoxOnboardingNotifier
	claimTTL, certTTL time.Duration
	mtlsURL           string
}

func NewDropBoxService(repo repositories.DropBoxRepository, issuer CertificateIssuer, cfg *config.Config, logs *DeviceLogService, alerts BoxOnboardingNotifier) *DropBoxService {
	return &DropBoxService{repo: repo, issuer: issuer, logs: logs, alerts: alerts, claimTTL: cfg.Device.ClaimTTL, certTTL: cfg.Device.CertTTL, mtlsURL: cfg.MQTT.MTLSURL}
}

func (s *DropBoxService) Create(ctx context.Context, owner int64, input *models.CreateDropBoxInput) (*models.DropBox, error) {
	if input == nil || input.Name == nil || strings.TrimSpace(*input.Name) == "" || len(strings.TrimSpace(*input.Name)) > 100 || owner < 1 {
		return nil, ErrInvalidDropBox
	}
	now := time.Now().UTC()
	name := strings.TrimSpace(*input.Name)
	location := ""
	if input.Location != nil {
		location = strings.TrimSpace(*input.Location)
		if len(location) > 200 {
			return nil, ErrInvalidDropBox
		}
	}
	id := uuid.NewString()
	status := "not_onboarded"
	box := &models.DropBox{ID: &id, UserID: &owner, Name: &name, Location: &location, Status: &status, CreatedAt: &now, UpdatedAt: &now}
	if err := s.repo.Create(ctx, box); err != nil {
		return nil, err
	}
	return box, nil
}

func (s *DropBoxService) List(ctx context.Context, owner int64) ([]*models.DropBox, error) {
	return s.repo.ListByOwner(ctx, owner)
}

func (s *DropBoxService) Update(ctx context.Context, owner int64, id string, input *models.UpdateDropBoxInput) (*models.DropBox, error) {
	if owner < 1 || id == "" || input == nil || input.Name == nil {
		return nil, ErrInvalidDropBox
	}
	name := strings.TrimSpace(*input.Name)
	if name == "" || len(name) > 100 {
		return nil, ErrInvalidDropBox
	}
	location := ""
	if input.Location != nil {
		location = strings.TrimSpace(*input.Location)
		if len(location) > 200 {
			return nil, ErrInvalidDropBox
		}
	}
	return s.repo.UpdateByOwner(ctx, owner, id, name, location, time.Now().UTC())
}

func (s *DropBoxService) Delete(ctx context.Context, owner int64, id string) error {
	if owner < 1 || id == "" {
		return ErrInvalidDropBox
	}
	return s.repo.DeleteByOwner(ctx, owner, id)
}

func (s *DropBoxService) StartOnboarding(ctx context.Context, owner int64, id string) (*models.DropBox, *models.OnboardingToken, error) {
	box, err := s.repo.GetByOwner(ctx, owner, id)
	if err != nil {
		return nil, nil, err
	}
	if box.ClaimedAt != nil {
		return nil, nil, repositories.ErrDropBoxAlreadyClaimed
	}
	bytes := make([]byte, 32)
	if _, err = rand.Read(bytes); err != nil {
		return nil, nil, err
	}
	token := base64.RawURLEncoding.EncodeToString(bytes)
	sum := sha256.Sum256([]byte(token))
	hash := hex.EncodeToString(sum[:])
	expires := time.Now().UTC().Add(s.claimTTL)
	if err = s.repo.SetClaimToken(ctx, owner, id, hash, expires); err != nil {
		return nil, nil, err
	}
	status := "not_onboarded"
	box.Status = &status
	return box, &models.OnboardingToken{Token: &token, ExpiresAt: &expires}, nil
}

func (s *DropBoxService) Claim(ctx context.Context, input *models.ClaimDeviceInput) (*models.ClaimedDevice, error) {
	if input == nil || input.Token == nil || input.CSR == nil || *input.Token == "" || *input.CSR == "" {
		return nil, ErrInvalidDropBox
	}
	sum := sha256.Sum256([]byte(*input.Token))
	hash := hex.EncodeToString(sum[:])
	now := time.Now().UTC()
	box, err := s.repo.GetPendingClaim(ctx, hash, now)
	if err != nil {
		return nil, err
	}
	if box.ID == nil {
		return nil, fmt.Errorf("pending box has no identifier")
	}
	cert, err := s.issuer.IssueClientCertificate(ctx, *input.CSR, *box.ID, s.certTTL)
	if err != nil {
		return nil, err
	}
	tokenBytes := make([]byte, 32)
	if _, err = rand.Read(tokenBytes); err != nil {
		return nil, err
	}
	deviceToken := base64.RawURLEncoding.EncodeToString(tokenBytes)
	sum = sha256.Sum256([]byte(deviceToken))
	deviceTokenHash := hex.EncodeToString(sum[:])
	box, err = s.repo.ConsumeClaim(ctx, hash, now, *cert.Serial, *cert.ExpiresAt, deviceTokenHash)
	if err != nil {
		return nil, err
	}
	if s.alerts != nil {
		go func(onboardedBox *models.DropBox) {
			notifyCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			if notifyErr := s.alerts.NotifyBoxOnboarded(notifyCtx, onboardedBox); notifyErr != nil {
				zerologlog.Error().Err(notifyErr).Str("box_id", valueOrEmpty(onboardedBox.ID)).Msg("LINE box onboarding notification failed")
			}
		}(box)
	}
	prefix := "dropbox/" + *box.ID
	return &models.ClaimedDevice{DropBox: box, Certificate: cert, BrokerURL: &s.mtlsURL, TopicPrefix: &prefix, DeviceAPIToken: &deviceToken}, nil
}

func (s *DropBoxService) AuthenticateDevice(ctx context.Context, token string) (*models.DropBox, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return nil, ErrInvalidDeviceToken
	}
	sum := sha256.Sum256([]byte(token))
	box, err := s.repo.GetByDeviceTokenHash(ctx, hex.EncodeToString(sum[:]))
	if err != nil {
		return nil, err
	}
	if box == nil || box.ClaimedAt == nil {
		return nil, ErrInvalidDeviceToken
	}
	if box.CertificateExpiresAt != nil && box.CertificateExpiresAt.Before(time.Now()) {
		return nil, ErrInvalidDeviceToken
	}
	return box, nil
}

const maxHeartbeatPayloadBytes = 1 << 10

func (s *DropBoxService) ReceiveMessage(ctx context.Context, topic string, payload []byte, qos byte) error {
	parts := strings.Split(topic, "/")
	if len(parts) != 3 || parts[0] != "dropbox" {
		return nil
	}
	switch parts[2] {
	case "status":
		return s.handleStatus(ctx, parts[1], payload)
	case "heartbeat":
		return s.handleHeartbeat(ctx, parts[1], payload)
	default:
		return nil
	}
}

func (s *DropBoxService) handleStatus(ctx context.Context, boxID string, payload []byte) error {
	status := strings.TrimSpace(string(payload))
	if status != "online" && status != "offline" {
		return nil
	}
	now := time.Now().UTC()
	changed, err := s.repo.UpdateDeviceStatus(ctx, boxID, status, now)
	if err != nil {
		return err
	}
	// An offline status is either the device's graceful disconnect or the
	// broker's Last Will. Both mean the box is unreachable, so record one
	// server-side log per outage (debounced inside the log service).
	if status == "offline" && changed && s.logs != nil {
		return s.logs.RecordOffline(ctx, boxID, &now)
	}
	return nil
}

// handleHeartbeat refreshes last_seen_at so the dashboard can show liveness
// between status changes. Presence itself stays owned by the status topic.
func (s *DropBoxService) handleHeartbeat(ctx context.Context, boxID string, payload []byte) error {
	if _, err := uuid.Parse(boxID); err != nil {
		return nil
	}
	if len(payload) == 0 || len(payload) > maxHeartbeatPayloadBytes {
		return nil
	}
	var heartbeat models.HeartbeatEnvelope
	if err := json.Unmarshal(payload, &heartbeat); err != nil {
		return nil
	}
	if heartbeat.Version != 1 || heartbeat.BoxID != boxID {
		return nil
	}
	now := time.Now().UTC()
	if !heartbeat.SentAt.IsZero() && (heartbeat.SentAt.After(now.Add(5*time.Minute)) || heartbeat.SentAt.Before(now.Add(-24*time.Hour))) {
		return nil
	}
	return s.repo.TouchLastSeen(ctx, boxID, now)
}
