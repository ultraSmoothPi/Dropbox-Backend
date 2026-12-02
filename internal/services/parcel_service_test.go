package services

import (
	"context"
	"testing"
	"time"

	"github.com/ultrasmoothpi/dropbox-backend/internal/models"
	"github.com/ultrasmoothpi/dropbox-backend/internal/repositories"
)

type fakeParcelRepository struct {
	updateInput *models.UpdateParcelInput
	created     *models.Parcel
}

func (f *fakeParcelRepository) Create(_ context.Context, parcel *models.Parcel) error {
	f.created = parcel
	return nil
}
func (f *fakeParcelRepository) ListByOwner(context.Context, int64) ([]*models.Parcel, error) {
	return nil, nil
}
func (f *fakeParcelRepository) GetByOwner(context.Context, int64, string) (*models.Parcel, error) {
	return nil, nil
}
func (f *fakeParcelRepository) GetByTrackingIDForBox(context.Context, string, string) (*models.Parcel, error) {
	return nil, nil
}
func (f *fakeParcelRepository) UpdateByOwner(_ context.Context, _ int64, _ string, input *models.UpdateParcelInput, _ time.Time) (*models.Parcel, error) {
	f.updateInput = input
	return &models.Parcel{}, nil
}
func (f *fakeParcelRepository) SetStatusByTrackingID(context.Context, string, string, string, time.Time) (*models.Parcel, error) {
	return nil, nil
}
func (f *fakeParcelRepository) DeleteIfRetryable(context.Context, int64, string) error { return nil }

type fakeDropBoxRepository struct {
	boxes     []*models.DropBox
	touchedID string
	touchedAt time.Time
}

func (f *fakeDropBoxRepository) Create(context.Context, *models.DropBox) error { return nil }
func (f *fakeDropBoxRepository) ListByOwner(context.Context, int64) ([]*models.DropBox, error) {
	return f.boxes, nil
}
func (f *fakeDropBoxRepository) GetByOwner(context.Context, int64, string) (*models.DropBox, error) {
	return nil, nil
}
func (f *fakeDropBoxRepository) GetClaimedByID(_ context.Context, id string) (*models.DropBox, error) {
	for _, box := range f.boxes {
		if box.ID != nil && *box.ID == id {
			return box, nil
		}
	}
	return nil, repositories.ErrDropBoxNotFound
}
func (f *fakeDropBoxRepository) GetByDeviceTokenHash(context.Context, string) (*models.DropBox, error) {
	return nil, nil
}
func (f *fakeDropBoxRepository) SetClaimToken(context.Context, int64, string, string, time.Time) error {
	return nil
}
func (f *fakeDropBoxRepository) GetPendingClaim(context.Context, string, time.Time) (*models.DropBox, error) {
	return nil, nil
}
func (f *fakeDropBoxRepository) ConsumeClaim(context.Context, string, time.Time, string, time.Time, string) (*models.DropBox, error) {
	return nil, nil
}
func (f *fakeDropBoxRepository) UpdateDeviceStatus(context.Context, string, string, time.Time) (bool, error) {
	return false, nil
}
func (f *fakeDropBoxRepository) TouchLastSeen(_ context.Context, id string, at time.Time) error {
	f.touchedID = id
	f.touchedAt = at
	return nil
}
func (f *fakeDropBoxRepository) DeleteByOwner(context.Context, int64, string) error {
	return nil
}
func (f *fakeDropBoxRepository) UpdateByOwner(context.Context, int64, string, string, string, time.Time) (*models.DropBox, error) {
	return nil, nil
}

func ownedBoxes(ids ...string) *fakeDropBoxRepository {
	boxes := make([]*models.DropBox, 0, len(ids))
	for _, id := range ids {
		boxID := id
		boxes = append(boxes, &models.DropBox{ID: &boxID})
	}
	return &fakeDropBoxRepository{boxes: boxes}
}

func TestCreateParcelRequiresBox(t *testing.T) {
	trackingID := "TRK-1"
	if _, err := NewParcelService(&fakeParcelRepository{}, ownedBoxes("box-1"), nil).Create(context.Background(), 1, &models.CreateParcelInput{TrackingID: &trackingID}); err != ErrInvalidParcel {
		t.Fatalf("error = %v, want %v", err, ErrInvalidParcel)
	}
}

func TestCreateParcelRejectsUnownedBox(t *testing.T) {
	trackingID := "TRK-1"
	input := &models.CreateParcelInput{TrackingID: &trackingID, BoxIDs: []string{"box-2"}}
	if _, err := NewParcelService(&fakeParcelRepository{}, ownedBoxes("box-1"), nil).Create(context.Background(), 1, input); err != repositories.ErrDropBoxNotFound {
		t.Fatalf("error = %v, want %v", err, repositories.ErrDropBoxNotFound)
	}
}

func TestCreateParcelAssignsDedupedBoxes(t *testing.T) {
	trackingID := "TRK-1"
	repository := &fakeParcelRepository{}
	input := &models.CreateParcelInput{TrackingID: &trackingID, BoxIDs: []string{"box-1", "box-2", "box-1"}}
	parcel, err := NewParcelService(repository, ownedBoxes("box-1", "box-2"), nil).Create(context.Background(), 1, input)
	if err != nil {
		t.Fatalf("Create returned error: %v", err)
	}
	if parcel == nil || repository.created == nil {
		t.Fatal("expected a parcel to be created")
	}
	if len(repository.created.BoxIDs) != 2 {
		t.Fatalf("boxIds = %v, want 2 unique entries", repository.created.BoxIDs)
	}
	if repository.created.BoxIDs[0] != "box-1" || repository.created.BoxIDs[1] != "box-2" {
		t.Fatalf("boxIds = %v, want [box-1 box-2]", repository.created.BoxIDs)
	}
}

func TestUpdateParcelDescriptionOnly(t *testing.T) {
	repository := &fakeParcelRepository{}
	description := "Books"
	parcel, err := NewParcelService(repository, ownedBoxes(), nil).Update(context.Background(), 1, "parcel-id", &models.UpdateParcelInput{Description: &description})
	if err != nil {
		t.Fatalf("Update returned error: %v", err)
	}
	if parcel == nil || repository.updateInput == nil {
		t.Fatal("expected an update")
	}
	if repository.updateInput.TrackingID != nil {
		t.Fatal("description-only update must not send a tracking id")
	}
	if repository.updateInput.BoxIDs != nil {
		t.Fatal("description-only update must not send box ids")
	}
	if repository.updateInput.Description == nil || *repository.updateInput.Description != description {
		t.Fatalf("description = %v, want %q", repository.updateInput.Description, description)
	}
}

func TestUpdateParcelCarrierOnly(t *testing.T) {
	repository := &fakeParcelRepository{}
	carrier := "UPS"
	parcel, err := NewParcelService(repository, ownedBoxes(), nil).Update(context.Background(), 1, "parcel-id", &models.UpdateParcelInput{Carrier: &carrier})
	if err != nil {
		t.Fatalf("Update returned error: %v", err)
	}
	if parcel == nil || repository.updateInput == nil {
		t.Fatal("expected an update")
	}
	if repository.updateInput.TrackingID != nil {
		t.Fatal("carrier-only update must not send a tracking id")
	}
	if repository.updateInput.BoxIDs != nil {
		t.Fatal("carrier-only update must not send box ids")
	}
	if repository.updateInput.Carrier == nil || *repository.updateInput.Carrier != carrier {
		t.Fatalf("carrier = %v, want %q", repository.updateInput.Carrier, carrier)
	}
}

func TestUpdateParcelRejectsEmptyInput(t *testing.T) {
	if _, err := NewParcelService(&fakeParcelRepository{}, ownedBoxes(), nil).Update(context.Background(), 1, "parcel-id", &models.UpdateParcelInput{}); err != ErrInvalidParcel {
		t.Fatalf("error = %v, want %v", err, ErrInvalidParcel)
	}
}

func TestUpdateParcelRejectsUnownedBox(t *testing.T) {
	boxIDs := []string{"box-2"}
	input := &models.UpdateParcelInput{BoxIDs: &boxIDs}
	if _, err := NewParcelService(&fakeParcelRepository{}, ownedBoxes("box-1"), nil).Update(context.Background(), 1, "parcel-id", input); err != repositories.ErrDropBoxNotFound {
		t.Fatalf("error = %v, want %v", err, repositories.ErrDropBoxNotFound)
	}
}
