package dto

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/ultrasmoothpi/dropbox-backend/internal/models"
)

type DeviceLogImageDTO struct {
	URL  string `json:"url"`
	Kind string `json:"kind"`
}

type DeviceLogImageUploadResponseDTO struct {
	Key         string `json:"key"`
	Kind        string `json:"kind"`
	ContentType string `json:"contentType"`
	Size        int64  `json:"size"`
	SHA256      string `json:"sha256"`
}

type DeviceLogResponseDTO struct {
	ID               string              `json:"id"`
	DropBoxID        string              `json:"dropBoxId"`
	Type             string              `json:"type"`
	Severity         string              `json:"severity"`
	Seq              *int64              `json:"seq,omitempty"`
	OccurredAt       time.Time           `json:"occurredAt"`
	ReceivedAt       time.Time           `json:"receivedAt"`
	Data             json.RawMessage     `json:"data"`
	Images           []DeviceLogImageDTO `json:"images"`
	IntrusionEventID *string             `json:"intrusionEventId,omitempty"`
	ImageStatus      string              `json:"imageStatus"`
}

func (d *DeviceLogResponseDTO) FromModel(log *models.DeviceLog) {
	d.ID = derefString(log.ID)
	d.DropBoxID = derefString(log.DropBoxID)
	d.Type = derefString(log.Type)
	d.Severity = derefString(log.Severity)
	d.Seq = log.Seq
	if log.OccurredAt != nil {
		d.OccurredAt = *log.OccurredAt
	}
	if log.ReceivedAt != nil {
		d.ReceivedAt = *log.ReceivedAt
	}
	if len(log.Data) > 0 {
		d.Data = log.Data
	} else {
		d.Data = json.RawMessage(`{}`)
	}
	d.IntrusionEventID = log.IntrusionEventID
	d.ImageStatus = derefString(log.ImageStatus)
	d.Images = make([]DeviceLogImageDTO, 0, len(log.Images))
	for index, image := range log.Images {
		d.Images = append(d.Images, DeviceLogImageDTO{
			URL:  fmt.Sprintf("/api/v1/logs/%s/images/%d", d.ID, index),
			Kind: image.Kind,
		})
	}
}

func derefString(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
