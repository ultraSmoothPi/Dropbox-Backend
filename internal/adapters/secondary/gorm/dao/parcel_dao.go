package dao

import (
	"time"

	"github.com/ultrasmoothpi/dropbox-backend/internal/models"
)

type Parcel struct {
	ID               *string     `gorm:"column:id;type:uuid;primaryKey"`
	UserID           *int64      `gorm:"column:user_id;type:int4;not null;index"`
	TrackingID       *string     `gorm:"column:tracking_id;type:varchar(128);not null;uniqueIndex"`
	Description      *string     `gorm:"column:description;type:varchar(500);not null;default:''"`
	Carrier          *string     `gorm:"column:carrier;type:varchar(100);not null;default:''"`
	Status           *string     `gorm:"column:status;type:varchar(16);not null;default:'waiting';index"`
	CompletedByBoxID *string     `gorm:"column:completed_by_box_id;type:uuid;index"`
	CreatedAt        *time.Time  `gorm:"column:created_at;type:timestamptz;not null"`
	UpdatedAt        *time.Time  `gorm:"column:updated_at;type:timestamptz;not null"`
	Boxes            []ParcelBox `gorm:"foreignKey:ParcelID;references:ID;constraint:OnDelete:CASCADE"`
}

func (Parcel) TableName() string { return "parcels" }

func (d Parcel) ToModel() *models.Parcel {
	boxIDs := make([]string, 0, len(d.Boxes))
	for _, box := range d.Boxes {
		if box.BoxID != nil {
			boxIDs = append(boxIDs, *box.BoxID)
		}
	}
	return &models.Parcel{
		ID: d.ID, UserID: d.UserID, TrackingID: d.TrackingID, Description: d.Description, Carrier: d.Carrier,
		Status: d.Status, BoxIDs: boxIDs, CompletedByBoxID: d.CompletedByBoxID, CreatedAt: d.CreatedAt, UpdatedAt: d.UpdatedAt,
	}
}

func (d *Parcel) FromModel(m *models.Parcel) {
	d.ID = m.ID
	d.UserID = m.UserID
	d.TrackingID = m.TrackingID
	d.Description = m.Description
	d.Carrier = m.Carrier
	d.Status = m.Status
	d.CompletedByBoxID = m.CompletedByBoxID
	d.CreatedAt = m.CreatedAt
	d.UpdatedAt = m.UpdatedAt
}
