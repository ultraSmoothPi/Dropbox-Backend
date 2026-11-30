package dto

import (
	"time"

	"github.com/ultrasmoothpi/dropbox-backend/internal/models"
)

type CreateParcelRequestDTO struct {
	TrackingID  string   `json:"trackingId"`
	Description string   `json:"description"`
	Carrier     string   `json:"carrier"`
	BoxIDs      []string `json:"boxIds"`
}

func (d CreateParcelRequestDTO) ToModel() *models.CreateParcelInput {
	return &models.CreateParcelInput{TrackingID: &d.TrackingID, Description: &d.Description, Carrier: &d.Carrier, BoxIDs: d.BoxIDs}
}

type UpdateParcelRequestDTO struct {
	TrackingID  *string   `json:"trackingId"`
	Description *string   `json:"description"`
	Carrier     *string   `json:"carrier"`
	BoxIDs      *[]string `json:"boxIds"`
}

func (d UpdateParcelRequestDTO) ToModel() *models.UpdateParcelInput {
	return &models.UpdateParcelInput{TrackingID: d.TrackingID, Description: d.Description, Carrier: d.Carrier, BoxIDs: d.BoxIDs}
}

type ParcelResponseDTO struct {
	ID               *string    `json:"id"`
	TrackingID       *string    `json:"trackingId"`
	Description      *string    `json:"description"`
	Carrier          *string    `json:"carrier"`
	Status           *string    `json:"status"`
	BoxIDs           []string   `json:"boxIds"`
	CompletedByBoxID *string    `json:"completedByBoxId"`
	CreatedAt        *time.Time `json:"createdAt"`
	UpdatedAt        *time.Time `json:"updatedAt"`
}

func (d *ParcelResponseDTO) FromModel(parcel *models.Parcel) {
	d.ID = parcel.ID
	d.TrackingID = parcel.TrackingID
	d.Description = parcel.Description
	d.Carrier = parcel.Carrier
	d.Status = parcel.Status
	d.BoxIDs = parcel.BoxIDs
	d.CompletedByBoxID = parcel.CompletedByBoxID
	d.CreatedAt = parcel.CreatedAt
	d.UpdatedAt = parcel.UpdatedAt
}

type ParcelCheckRequestDTO struct {
	TrackingID string `json:"trackingId"`
}

type ParcelCheckResponseDTO struct {
	TrackingID string  `json:"trackingId"`
	Valid      bool    `json:"valid"`
	Status     *string `json:"status"`
}

type GatewayStatusRequestDTO struct {
	TrackingID string `json:"trackingId"`
	Status     string `json:"status"`
}
