package dto

import (
	"github.com/ultrasmoothpi/dropbox-backend/internal/models"
	"time"
)

type CreateDropBoxRequestDTO struct {
	Name     string `json:"name"`
	Location string `json:"location"`
}

func (d CreateDropBoxRequestDTO) ToModel() *models.CreateDropBoxInput {
	return &models.CreateDropBoxInput{Name: &d.Name, Location: &d.Location}
}

type UpdateDropBoxRequestDTO struct {
	Name     string `json:"name"`
	Location string `json:"location"`
}

func (d UpdateDropBoxRequestDTO) ToModel() *models.UpdateDropBoxInput {
	return &models.UpdateDropBoxInput{Name: &d.Name, Location: &d.Location}
}

type DropBoxResponseDTO struct {
	ID         *string    `json:"id"`
	Name       *string    `json:"name"`
	Location   *string    `json:"location"`
	Status     *string    `json:"status"`
	CreatedAt  *time.Time `json:"createdAt"`
	ClaimedAt  *time.Time `json:"claimedAt"`
	LastSeenAt *time.Time `json:"lastSeenAt"`
}

func (d *DropBoxResponseDTO) FromModel(m *models.DropBox) {
	d.ID = m.ID
	d.Name = m.Name
	d.Location = m.Location
	d.Status = m.Status
	d.CreatedAt = m.CreatedAt
	d.ClaimedAt = m.ClaimedAt
	d.LastSeenAt = m.LastSeenAt
}

type OnboardingResponseDTO struct {
	DropBox   DropBoxResponseDTO `json:"dropBox"`
	Token     *string            `json:"token"`
	ExpiresAt *time.Time         `json:"expiresAt"`
}
type ClaimDeviceRequestDTO struct {
	Token string `json:"token"`
	CSR   string `json:"csr"`
}

func (d ClaimDeviceRequestDTO) ToModel() *models.ClaimDeviceInput {
	return &models.ClaimDeviceInput{Token: &d.Token, CSR: &d.CSR}
}

type ClaimedDeviceResponseDTO struct {
	BoxID                *string    `json:"boxId"`
	CertificatePEM       *string    `json:"certificatePem"`
	IssuerPEM            *string    `json:"issuerPem"`
	CertificateExpiresAt *time.Time `json:"certificateExpiresAt"`
	BrokerURL            *string    `json:"brokerUrl"`
	ClientID             *string    `json:"clientId"`
	TopicPrefix          *string    `json:"topicPrefix"`
	DeviceAPIToken       *string    `json:"deviceApiToken"`
}

func (d *ClaimedDeviceResponseDTO) FromModel(m *models.ClaimedDevice) {
	d.BoxID = m.DropBox.ID
	d.CertificatePEM = m.Certificate.CertificatePEM
	d.IssuerPEM = m.Certificate.IssuerPEM
	d.CertificateExpiresAt = m.Certificate.ExpiresAt
	d.BrokerURL = m.BrokerURL
	d.ClientID = m.DropBox.ID
	d.TopicPrefix = m.TopicPrefix
	d.DeviceAPIToken = m.DeviceAPIToken
}
