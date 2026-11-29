package services

import (
	"context"
	"testing"
	"time"

	"github.com/ultrasmoothpi/dropbox-backend/internal/models"
)

type fakeParcelRepository struct {
	updateInput *models.UpdateParcelInput
}

func (f *fakeParcelRepository) Create(context.Context, *models.Parcel) error { return nil }
func (f *fakeParcelRepository) ListByOwner(context.Context, int64) ([]*models.Parcel, error) {
	return nil, nil
}
func (f *fakeParcelRepository) GetByOwner(context.Context, int64, string) (*models.Parcel, error) {
	return nil, nil
}
func (f *fakeParcelRepository) GetByTrackingID(context.Context, string) (*models.Parcel, error) {
	return nil, nil
}
func (f *fakeParcelRepository) UpdateByOwner(_ context.Context, _ int64, _ string, input *models.UpdateParcelInput, _ time.Time) (*models.Parcel, error) {
	f.updateInput = input
	return &models.Parcel{}, nil
}
func (f *fakeParcelRepository) SetStatusByTrackingID(context.Context, string, string, string, time.Time) (*models.Parcel, error) {
	return nil, nil
}
func (f *fakeParcelRepository) DeleteIfWaiting(context.Context, int64, string) error { return nil }

func TestUpdateParcelDescriptionOnly(t *testing.T) {
	repository := &fakeParcelRepository{}
	description := "Books"
	parcel, err := NewParcelService(repository).Update(context.Background(), 1, "parcel-id", &models.UpdateParcelInput{Description: &description})
	if err != nil {
		t.Fatalf("Update returned error: %v", err)
	}
	if parcel == nil || repository.updateInput == nil {
		t.Fatal("expected an update")
	}
	if repository.updateInput.TrackingID != nil {
		t.Fatal("description-only update must not send a tracking id")
	}
	if repository.updateInput.Description == nil || *repository.updateInput.Description != description {
		t.Fatalf("description = %v, want %q", repository.updateInput.Description, description)
	}
}

func TestUpdateParcelCarrierOnly(t *testing.T) {
	repository := &fakeParcelRepository{}
	carrier := "UPS"
	parcel, err := NewParcelService(repository).Update(context.Background(), 1, "parcel-id", &models.UpdateParcelInput{Carrier: &carrier})
	if err != nil {
		t.Fatalf("Update returned error: %v", err)
	}
	if parcel == nil || repository.updateInput == nil {
		t.Fatal("expected an update")
	}
	if repository.updateInput.TrackingID != nil {
		t.Fatal("carrier-only update must not send a tracking id")
	}
	if repository.updateInput.Carrier == nil || *repository.updateInput.Carrier != carrier {
		t.Fatalf("carrier = %v, want %q", repository.updateInput.Carrier, carrier)
	}
}

func TestUpdateParcelRejectsEmptyInput(t *testing.T) {
	if _, err := NewParcelService(&fakeParcelRepository{}).Update(context.Background(), 1, "parcel-id", &models.UpdateParcelInput{}); err != ErrInvalidParcel {
		t.Fatalf("error = %v, want %v", err, ErrInvalidParcel)
	}
}
