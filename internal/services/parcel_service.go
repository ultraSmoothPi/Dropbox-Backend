package services

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/ultrasmoothpi/dropbox-backend/internal/models"
	"github.com/ultrasmoothpi/dropbox-backend/internal/repositories"
)

var ErrInvalidParcel = errors.New("invalid parcel")

type ParcelService struct {
	repo repositories.ParcelRepository
}

func NewParcelService(repo repositories.ParcelRepository) *ParcelService {
	return &ParcelService{repo: repo}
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
	now := time.Now().UTC()
	id := uuid.NewString()
	status := models.ParcelStatusWaiting
	parcel := &models.Parcel{ID: &id, UserID: &owner, TrackingID: &trackingID, Description: &description, Carrier: &carrier, Status: &status, CreatedAt: &now, UpdatedAt: &now}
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
	if owner < 1 || id == "" || input == nil || (input.TrackingID == nil && input.Description == nil && input.Carrier == nil) {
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
	return s.repo.UpdateByOwner(ctx, owner, id, normalized, time.Now().UTC())
}

func (s *ParcelService) Check(ctx context.Context, trackingID string) (*models.Parcel, error) {
	trackingID, ok := normalizeTrackingID(trackingID)
	if !ok {
		return nil, ErrInvalidParcel
	}
	return s.repo.GetByTrackingID(ctx, trackingID)
}

func (s *ParcelService) SetStatus(ctx context.Context, trackingID, status, boxID string) (*models.Parcel, error) {
	trackingID, ok := normalizeTrackingID(trackingID)
	status = strings.TrimSpace(status)
	if !ok || boxID == "" || (status != models.ParcelStatusComplete && status != models.ParcelStatusFail) {
		return nil, ErrInvalidParcel
	}
	return s.repo.SetStatusByTrackingID(ctx, trackingID, status, boxID, time.Now().UTC())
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

func normalizeTrackingID(value string) (string, bool) {
	value = strings.TrimSpace(value)
	if value == "" || len(value) > 128 {
		return "", false
	}
	return value, true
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
