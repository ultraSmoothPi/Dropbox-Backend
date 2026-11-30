package dto

import "github.com/ultrasmoothpi/dropbox-backend/internal/models"

type LineLinkStartResponseDTO struct {
	FriendURL string `json:"friendUrl"`
	ExpiresAt string `json:"expiresAt"`
}

func (d *LineLinkStartResponseDTO) FromModel(m *models.LineLinkStart) {
	d.FriendURL = m.FriendURL
	d.ExpiresAt = m.ExpiresAt
}

type LineLinkStatusResponseDTO struct {
	Linked bool `json:"linked"`
}

type LineWebhookRequestDTO struct {
	Events []LineWebhookEventDTO `json:"events"`
}
type LineWebhookEventDTO struct {
	Type   string `json:"type"`
	Source struct {
		UserID string `json:"userId"`
	} `json:"source"`
	Message struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"message"`
	Link struct {
		Result string `json:"result"`
		Nonce  string `json:"nonce"`
	} `json:"link"`
}

func (d LineWebhookRequestDTO) ToModel() []models.LineWebhookEvent {
	result := make([]models.LineWebhookEvent, 0, len(d.Events))
	for _, event := range d.Events {
		result = append(result, models.LineWebhookEvent{Type: event.Type, UserID: event.Source.UserID, MessageType: event.Message.Type, Text: event.Message.Text, LinkResult: event.Link.Result, Nonce: event.Link.Nonce})
	}
	return result
}
