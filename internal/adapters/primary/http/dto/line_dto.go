package dto

import "github.com/ultrasmoothpi/dropbox-backend/internal/models"

type LineLinkStartResponseDTO struct {
	LIFFURL   string `json:"liffUrl"`
	ExpiresAt string `json:"expiresAt"`
}

func (d *LineLinkStartResponseDTO) FromModel(m *models.LineLinkStart) {
	d.LIFFURL = m.LIFFURL
	d.ExpiresAt = m.ExpiresAt
}

type LineLinkStatusResponseDTO struct {
	Linked bool `json:"linked"`
}

type LineLIFFConfigResponseDTO struct {
	LIFFID string `json:"liffId"`
}

type CompleteLineLinkRequestDTO struct {
	Code    string `json:"code"`
	IDToken string `json:"idToken"`
}
