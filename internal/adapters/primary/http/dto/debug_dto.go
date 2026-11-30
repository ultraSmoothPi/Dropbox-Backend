package dto

import (
	"github.com/ultrasmoothpi/dropbox-backend/internal/models"
	"time"
)

type DebugMessageRequestDTO struct {
	Topic   string `json:"topic"`
	Payload string `json:"payload"`
	QoS     byte   `json:"qos"`
}
type MQTTQueryDTO struct {
	Limit   int    `query:"limit"`
	Topic   string `query:"topic"`
	Search  string `query:"search"`
	Channel string `query:"channel"`
}

func (d MQTTQueryDTO) ToModel() *models.MQTTQuery {
	return &models.MQTTQuery{Limit: &d.Limit, Topic: &d.Topic, Search: &d.Search, Channel: &d.Channel}
}

type MQTTMessageDTO struct {
	ID      *string    `json:"id"`
	Topic   *string    `json:"topic"`
	Payload *string    `json:"payload"`
	Time    *time.Time `json:"time"`
	QoS     *byte      `json:"qos"`
}

func (d *MQTTMessageDTO) FromModel(m *models.MQTTMessage) {
	d.ID = m.ID
	d.Topic = m.Topic
	d.Payload = m.Payload
	d.Time = m.Time
	d.QoS = m.QoS
}
