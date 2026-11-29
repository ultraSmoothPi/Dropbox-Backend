package dao

import (
	"time"

	"github.com/ultrasmoothpi/dropbox-backend/internal/models"
)

type MQTTMessage struct {
	ID      *string    `gorm:"column:id;type:uuid;primaryKey"`
	Topic   *string    `gorm:"column:topic;type:text;not null;index"`
	Payload *string    `gorm:"column:payload;type:text;not null"`
	Time    *time.Time `gorm:"column:time;type:timestamptz;not null;index"`
	QoS     *int16     `gorm:"column:qos;type:int2;not null"`
}

func (MQTTMessage) TableName() string { return "mqtt_messages" }

func (d MQTTMessage) ToModel() *models.MQTTMessage {
	var qos *byte
	if d.QoS != nil {
		value := byte(*d.QoS)
		qos = &value
	}
	return &models.MQTTMessage{ID: d.ID, Topic: d.Topic, Payload: d.Payload, Time: d.Time, QoS: qos}
}

func (d *MQTTMessage) FromModel(m *models.MQTTMessage) {
	d.ID, d.Topic, d.Payload, d.Time = m.ID, m.Topic, m.Payload, m.Time
	if m.QoS != nil {
		value := int16(*m.QoS)
		d.QoS = &value
	}
}
