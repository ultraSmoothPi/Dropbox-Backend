package models

import "time"

const (
	ParcelStatusWaiting  = "waiting"
	ParcelStatusComplete = "complete"
	ParcelStatusFail     = "fail"
)

type Parcel struct {
	ID               *string
	UserID           *int64
	TrackingID       *string
	Description      *string
	Carrier          *string
	Status           *string
	BoxIDs           []string
	CompletedByBoxID *string
	CreatedAt        *time.Time
	UpdatedAt        *time.Time
}

type CreateParcelInput struct {
	TrackingID  *string
	Description *string
	Carrier     *string
	BoxIDs      []string
}

type UpdateParcelInput struct {
	TrackingID  *string
	Description *string
	Carrier     *string
	BoxIDs      *[]string
}
