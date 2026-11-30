package models

import "time"

type User struct {
	Username          *string
	ID                *int64
	Email             *string
	PasswordHash      *string
	AvatarPath        *string
	LineUserID        *string
	LineLinkCodeHash  *string
	LineLinkExpiresAt *time.Time
	LinePendingUserID *string
	LineLinkNonce     *string
	CreatedAt         *time.Time
	UpdatedAt         *time.Time
}

type LoginCredentials struct {
	Email    *string
	Password *string
}

type RegistrationCredentials struct {
	Username *string
	Email    *string
	Password *string
	Avatar   *AvatarUpload
}

type AvatarUpload struct {
	ContentType *string
	Data        *[]byte
}

type ProfileUpdate struct {
	Username *string
	Avatar   *AvatarUpload
}

type StoredFile struct {
	Path *string
}
