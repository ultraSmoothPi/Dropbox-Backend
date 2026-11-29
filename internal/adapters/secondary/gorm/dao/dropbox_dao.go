package dao

import (
	"time"

	"github.com/ultrasmoothpi/dropbox-backend/internal/models"
)

type DropBox struct {
	ID                   *string    `gorm:"column:id;type:uuid;primaryKey"`
	UserID               *int64     `gorm:"column:user_id;type:int4;not null;index"`
	Name                 *string    `gorm:"column:name;type:varchar(100);not null"`
	Location             *string    `gorm:"column:location;type:varchar(200);not null;default:''"`
	Status               *string    `gorm:"column:status;type:varchar(24);not null;default:'not_onboarded'"`
	CreatedAt            *time.Time `gorm:"column:created_at;type:timestamptz;not null"`
	UpdatedAt            *time.Time `gorm:"column:updated_at;type:timestamptz;not null"`
	ClaimTokenHash       *string    `gorm:"column:claim_token_hash;type:char(64);uniqueIndex"`
	ClaimExpiresAt       *time.Time `gorm:"column:claim_expires_at;type:timestamptz;index"`
	ClaimedAt            *time.Time `gorm:"column:claimed_at;type:timestamptz"`
	LastSeenAt           *time.Time `gorm:"column:last_seen_at;type:timestamptz"`
	CertificateSerial    *string    `gorm:"column:certificate_serial;type:varchar(64)"`
	CertificateExpiresAt *time.Time `gorm:"column:certificate_expires_at;type:timestamptz"`
	DeviceAPITokenHash   *string    `gorm:"column:device_api_token_hash;type:char(64);uniqueIndex"`
}

func (DropBox) TableName() string { return "drop_boxes" }

func (d DropBox) ToModel() *models.DropBox {
	return &models.DropBox{
		ID: d.ID, UserID: d.UserID, Name: d.Name, Location: d.Location, Status: d.Status,
		CreatedAt: d.CreatedAt, UpdatedAt: d.UpdatedAt, ClaimTokenHash: d.ClaimTokenHash,
		ClaimExpiresAt: d.ClaimExpiresAt, ClaimedAt: d.ClaimedAt, LastSeenAt: d.LastSeenAt,
		CertificateSerial: d.CertificateSerial, CertificateExpiresAt: d.CertificateExpiresAt,
		DeviceAPITokenHash: d.DeviceAPITokenHash,
	}
}

func (d *DropBox) FromModel(m *models.DropBox) {
	d.ID = m.ID
	d.UserID = m.UserID
	d.Name = m.Name
	d.Location = m.Location
	d.Status = m.Status
	d.CreatedAt = m.CreatedAt
	d.UpdatedAt = m.UpdatedAt
	d.ClaimTokenHash = m.ClaimTokenHash
	d.ClaimExpiresAt = m.ClaimExpiresAt
	d.ClaimedAt = m.ClaimedAt
	d.LastSeenAt = m.LastSeenAt
	d.CertificateSerial = m.CertificateSerial
	d.CertificateExpiresAt = m.CertificateExpiresAt
	d.DeviceAPITokenHash = m.DeviceAPITokenHash
}
