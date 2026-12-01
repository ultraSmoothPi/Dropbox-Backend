package services

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	zerologlog "github.com/rs/zerolog/log"
	"github.com/ultrasmoothpi/dropbox-backend/internal/models"
	"github.com/ultrasmoothpi/dropbox-backend/internal/repositories"
)

var ErrInvalidParcel = errors.New("invalid parcel")

type ParcelService struct {
	repo   repositories.ParcelRepository
	boxes  repositories.DropBoxRepository
	alerts *LineAlertService
}

func NewParcelService(repo repositories.ParcelRepository, boxes repositories.DropBoxRepository, alerts *LineAlertService) *ParcelService {
	return &ParcelService{repo: repo, boxes: boxes, alerts: alerts}
}

func (s *ParcelService) Create(ctx context.Context, owner int64, input *models.CreateParcelInput) (*models.Parcel, error) {
	if owner < 1 || input == nil || input.TrackingID == nil {
		return nil, ErrInvalidParcel
	}
	trackingID, ok := normalizeTrackingID(*input.TrackingID)
	if !ok {
		return nil, ErrInvalidParcel
	}
	description, ok := normalizeOptionalText(input.Description, 500)
	if !ok {
		return nil, ErrInvalidParcel
	}
	carrier, ok := normalizeOptionalText(input.Carrier, 100)
	if !ok {
		return nil, ErrInvalidParcel
	}
	boxIDs, ok := normalizeBoxIDs(input.BoxIDs)
	if !ok {
		return nil, ErrInvalidParcel
	}
	if err := s.validateOwnedBoxes(ctx, owner, boxIDs); err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	id := uuid.NewString()
	status := models.ParcelStatusWaiting
	parcel := &models.Parcel{ID: &id, UserID: &owner, TrackingID: &trackingID, Description: &description, Carrier: &carrier, Status: &status, BoxIDs: boxIDs, CreatedAt: &now, UpdatedAt: &now}
	if err := s.repo.Create(ctx, parcel); err != nil {
		return nil, err
	}
	return parcel, nil
}

func (s *ParcelService) List(ctx context.Context, owner int64) ([]*models.Parcel, error) {
	if owner < 1 {
		return nil, ErrInvalidParcel
	}
	return s.repo.ListByOwner(ctx, owner)
}

func (s *ParcelService) Update(ctx context.Context, owner int64, id string, input *models.UpdateParcelInput) (*models.Parcel, error) {
	if owner < 1 || id == "" || input == nil || (input.TrackingID == nil && input.Description == nil && input.Carrier == nil && input.BoxIDs == nil) {
		return nil, ErrInvalidParcel
	}
	normalized := &models.UpdateParcelInput{}
	if input.TrackingID != nil {
		trackingID, ok := normalizeTrackingID(*input.TrackingID)
		if !ok {
			return nil, ErrInvalidParcel
		}
		normalized.TrackingID = &trackingID
	}
	if input.Description != nil {
		description, ok := normalizeOptionalText(input.Description, 500)
		if !ok {
			return nil, ErrInvalidParcel
		}
		normalized.Description = &description
	}
	if input.Carrier != nil {
		carrier, ok := normalizeOptionalText(input.Carrier, 100)
		if !ok {
			return nil, ErrInvalidParcel
		}
		normalized.Carrier = &carrier
	}
	if input.BoxIDs != nil {
		boxIDs, ok := normalizeBoxIDs(*input.BoxIDs)
		if !ok {
			return nil, ErrInvalidParcel
		}
		if err := s.validateOwnedBoxes(ctx, owner, boxIDs); err != nil {
			return nil, err
		}
		normalized.BoxIDs = &boxIDs
	}
	return s.repo.UpdateByOwner(ctx, owner, id, normalized, time.Now().UTC())
}

func (s *ParcelService) Check(ctx context.Context, trackingID, boxID string) (*models.Parcel, error) {
	trackingID, ok := normalizeTrackingID(trackingID)
	if !ok || strings.TrimSpace(boxID) == "" {
		return nil, ErrInvalidParcel
	}
	return s.repo.GetByTrackingIDForBox(ctx, trackingID, boxID)
}

func (s *ParcelService) SetStatus(ctx context.Context, trackingID, status, boxID string) (*models.Parcel, error) {
	trackingID, ok := normalizeTrackingID(trackingID)
	status = strings.TrimSpace(status)
	if !ok || boxID == "" || (status != models.ParcelStatusComplete && status != models.ParcelStatusFail) {
		return nil, ErrInvalidParcel
	}
	parcel, err := s.repo.SetStatusByTrackingID(ctx, trackingID, status, boxID, time.Now().UTC())
	if err != nil {
		return nil, err
	}
	if s.alerts != nil {
		if notifyErr := s.alerts.NotifyParcelStatus(ctx, parcel, boxID, status); notifyErr != nil {
			zerologlog.Error().Err(notifyErr).Str("parcel_id", stringValue(parcel.ID)).Msg("LINE parcel notification failed")
		}
	}
	return parcel, nil
}

func (s *ParcelService) Delete(ctx context.Context, owner int64, id string) error {
	if owner < 1 || id == "" {
		return ErrInvalidParcel
	}
	parcel, err := s.repo.GetByOwner(ctx, owner, id)
	if err != nil {
		return err
	}
	if parcel.Status == nil || *parcel.Status != models.ParcelStatusWaiting {
		return repositories.ErrParcelNotEditable
	}
	return s.repo.DeleteIfWaiting(ctx, owner, id)
}

func (s *ParcelService) validateOwnedBoxes(ctx context.Context, owner int64, boxIDs []string) error {
	owned, err := s.boxes.ListByOwner(ctx, owner)
	if err != nil {
		return err
	}
	ownedIDs := make(map[string]struct{}, len(owned))
	for _, box := range owned {
		if box.ID != nil {
			ownedIDs[*box.ID] = struct{}{}
		}
	}
	for _, boxID := range boxIDs {
		if _, ok := ownedIDs[boxID]; !ok {
			return repositories.ErrDropBoxNotFound
		}
	}
	return nil
}

func normalizeTrackingID(value string) (string, bool) {
	value = strings.TrimSpace(value)
	if value == "" || len(value) > 128 {
		return "", false
	}
	return value, true
}

func stringValue(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func normalizeOptionalText(value *string, max int) (string, bool) {
	if value == nil {
		return "", true
	}
	text := strings.TrimSpace(*value)
	if len(text) > max {
		return "", false
	}
	return text, true
}

func normalizeBoxIDs(values []string) ([]string, bool) {
	if len(values) == 0 {
		return nil, false
	}
	seen := make(map[string]struct{}, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		id := strings.TrimSpace(value)
		if id == "" {
			return nil, false
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		result = append(result, id)
	}
	if len(result) == 0 {
		return nil, false
	}
	return result, true
}
