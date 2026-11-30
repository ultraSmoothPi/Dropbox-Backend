package dao

import (
	"time"

	"github.com/ultrasmoothpi/dropbox-backend/internal/models"
)

type User struct {
	ID                *int64     `gorm:"column:id;type:int4;primaryKey;autoIncrement"`
	Username          *string    `gorm:"column:username;type:varchar(64);not null;default:''"`
	Email             *string    `gorm:"column:email;type:varchar(320);uniqueIndex;not null"`
	PasswordHash      *string    `gorm:"column:password_hash;type:text;not null;default:''"`
	AvatarPath        *string    `gorm:"column:avatar_path;type:text;not null;default:''"`
	LineUserID        *string    `gorm:"column:line_user_id;type:varchar(64);uniqueIndex"`
	LineLinkCodeHash  *string    `gorm:"column:line_link_code_hash;type:char(64);index"`
	LineLinkExpiresAt *time.Time `gorm:"column:line_link_expires_at;type:timestamptz"`
	LinePendingUserID *string    `gorm:"column:line_pending_user_id;type:varchar(64)"`
	LineLinkNonce     *string    `gorm:"column:line_link_nonce;type:varchar(128);uniqueIndex"`
	CreatedAt         *time.Time `gorm:"column:created_at;type:timestamptz;not null"`
	UpdatedAt         *time.Time `gorm:"column:updated_at;type:timestamptz;not null"`
}

func (User) TableName() string { return "users" }

func (d User) ToModel() *models.User {
	return &models.User{ID: d.ID, Username: d.Username, Email: d.Email, PasswordHash: d.PasswordHash, AvatarPath: d.AvatarPath, LineUserID: d.LineUserID, LineLinkCodeHash: d.LineLinkCodeHash, LineLinkExpiresAt: d.LineLinkExpiresAt, LinePendingUserID: d.LinePendingUserID, LineLinkNonce: d.LineLinkNonce, CreatedAt: d.CreatedAt, UpdatedAt: d.UpdatedAt}
}

func (d *User) FromModel(m *models.User) {
	d.ID = m.ID
	d.Username = m.Username
	d.Email = m.Email
	d.PasswordHash = m.PasswordHash
	d.AvatarPath = m.AvatarPath
	d.LineUserID = m.LineUserID
	d.LineLinkCodeHash = m.LineLinkCodeHash
	d.LineLinkExpiresAt = m.LineLinkExpiresAt
	d.LinePendingUserID = m.LinePendingUserID
	d.LineLinkNonce = m.LineLinkNonce
	d.CreatedAt = m.CreatedAt
	d.UpdatedAt = m.UpdatedAt
}
