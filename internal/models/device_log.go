package models

import (
	"encoding/json"
	"time"
)

// Device log types carried by the `dropbox/{boxId}/logs` MQTT topic.
const (
	LogTypePersonDetected = "person.detected"
	LogTypeParcelUnknown  = "parcel.unknown"
	LogTypeParcelStored   = "parcel.stored"
	LogTypeParcelRejected = "parcel.rejected"
	LogTypeBoxTampered    = "box.tampered"
	LogTypeBoxOffline     = "box.offline"
)

const (
	LogSeverityInfo     = "info"
	LogSeverityWarning  = "warning"
	LogSeverityCritical = "critical"
)

const (
	LogSourceDevice = "device"
	LogSourceServer = "server"
)

const (
	LogImageStatusPresent = "present"
	LogImageStatusMissing = "missing"
)

// LogImage describes an image that was uploaded over HTTPS. Only the storage
// key travels over MQTT; the binary never does.
type LogImage struct {
	Key         string `json:"key"`
	Kind        string `json:"kind"`
	ContentType string `json:"contentType,omitempty"`
	Size        int64  `json:"size,omitempty"`
	SHA256      string `json:"sha256,omitempty"`
}

// DeviceLogEnvelope is the JSON document published to dropbox/{boxId}/logs.
type DeviceLogEnvelope struct {
	Version    int             `json:"v"`
	EventID    string          `json:"eventId"`
	BoxID      string          `json:"boxId"`
	Seq        *int64          `json:"seq,omitempty"`
	Type       string          `json:"type"`
	OccurredAt time.Time       `json:"occurredAt"`
	Severity   string          `json:"severity,omitempty"`
	Images     []LogImage      `json:"images,omitempty"`
	Data       json.RawMessage `json:"data,omitempty"`
}

// DeviceLog is the unified timeline row shown on the web. Intrusion analysis
// stays in intrusion_events; person/tamper rows link to it by identifier.
type DeviceLog struct {
	ID               *string
	DropBoxID        *string
	UserID           *int64
	Type             *string
	Severity         *string
	Source           *string
	Seq              *int64
	OccurredAt       *time.Time
	ReceivedAt       *time.Time
	Data             json.RawMessage
	Images           []LogImage
	IntrusionEventID *string
	ImageStatus      *string
	CreatedAt        *time.Time
}
