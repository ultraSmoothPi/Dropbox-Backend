package dao

import (
	"encoding/json"
	"time"

	"github.com/ultrasmoothpi/dropbox-backend/internal/models"
)

type DeviceLog struct {
	ID               *string    `gorm:"column:id;type:uuid;primaryKey"`
	DropBoxID        *string    `gorm:"column:drop_box_id;type:uuid;not null;index:idx_device_log_box_time,priority:1"`
	UserID           *int64     `gorm:"column:user_id;type:int4;not null;index:idx_device_log_user_time,priority:1"`
	Type             *string    `gorm:"column:type;type:varchar(40);not null;index"`
	Severity         *string    `gorm:"column:severity;type:varchar(16);not null;default:'info'"`
	Source           *string    `gorm:"column:source;type:varchar(16);not null;default:'device'"`
	Seq              *int64     `gorm:"column:seq;type:bigint"`
	OccurredAt       *time.Time `gorm:"column:occurred_at;type:timestamptz;not null;primaryKey;index:idx_device_log_box_time,priority:2;index:idx_device_log_user_time,priority:2"`
	ReceivedAt       *time.Time `gorm:"column:received_at;type:timestamptz;not null"`
	DataJSON         *string    `gorm:"column:data;type:jsonb;not null;default:'{}'"`
	ImageKeysJSON    *string    `gorm:"column:image_keys;type:jsonb;not null;default:'[]'"`
	IntrusionEventID *string    `gorm:"column:intrusion_event_id;type:uuid;index"`
	ImageStatus      *string    `gorm:"column:image_status;type:varchar(16);not null;default:'present'"`
	CreatedAt        *time.Time `gorm:"column:created_at;type:timestamptz;not null"`
}

func (DeviceLog) TableName() string { return "device_logs" }

func (d DeviceLog) ToModel() *models.DeviceLog {
	var data json.RawMessage
	if d.DataJSON != nil {
		data = json.RawMessage(*d.DataJSON)
	}
	var images []models.LogImage
	if d.ImageKeysJSON != nil {
		_ = json.Unmarshal([]byte(*d.ImageKeysJSON), &images)
	}
	return &models.DeviceLog{
		ID: d.ID, DropBoxID: d.DropBoxID, UserID: d.UserID, Type: d.Type,
		Severity: d.Severity, Source: d.Source, Seq: d.Seq,
		OccurredAt: d.OccurredAt, ReceivedAt: d.ReceivedAt, Data: data,
		Images: images, IntrusionEventID: d.IntrusionEventID,
		ImageStatus: d.ImageStatus, CreatedAt: d.CreatedAt,
	}
}

func (d *DeviceLog) FromModel(m *models.DeviceLog) {
	d.ID = m.ID
	d.DropBoxID = m.DropBoxID
	d.UserID = m.UserID
	d.Type = m.Type
	d.Severity = m.Severity
	d.Source = m.Source
	d.Seq = m.Seq
	d.OccurredAt = m.OccurredAt
	d.ReceivedAt = m.ReceivedAt
	if len(m.Data) > 0 {
		value := string(m.Data)
		d.DataJSON = &value
	}
	if m.Images != nil {
		if encoded, err := json.Marshal(m.Images); err == nil {
			value := string(encoded)
			d.ImageKeysJSON = &value
		}
	}
	d.IntrusionEventID = m.IntrusionEventID
	d.ImageStatus = m.ImageStatus
	d.CreatedAt = m.CreatedAt
}
