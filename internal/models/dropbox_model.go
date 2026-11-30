package models

import "time"

type DropBox struct {
	ID                   *string
	UserID               *int64
	Name                 *string
	Location             *string
	Status               *string
	CreatedAt            *time.Time
	UpdatedAt            *time.Time
	ClaimTokenHash       *string
	ClaimExpiresAt       *time.Time
	ClaimedAt            *time.Time
	LastSeenAt           *time.Time
	CertificateSerial    *string
	CertificateExpiresAt *time.Time
	DeviceAPITokenHash   *string
}

type CreateDropBoxInput struct {
	Name     *string
	Location *string
}

type UpdateDropBoxInput struct {
	Name     *string
	Location *string
}

type OnboardingToken struct {
	Token     *string
	ExpiresAt *time.Time
}

type ClaimDeviceInput struct {
	Token *string
	CSR   *string
}

type IssuedDeviceCertificate struct {
	CertificatePEM *string
	IssuerPEM      *string
	Serial         *string
	ExpiresAt      *time.Time
}

type ClaimedDevice struct {
	DropBox        *DropBox
	Certificate    *IssuedDeviceCertificate
	BrokerURL      *string
	TopicPrefix    *string
	DeviceAPIToken *string
}
