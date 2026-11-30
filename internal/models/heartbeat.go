package models

import "time"

// HeartbeatEnvelope is the JSON document published by the box to
// dropbox/{boxId}/heartbeat. It is presence telemetry, not an event log.
type HeartbeatEnvelope struct {
	Version int       `json:"v"`
	BoxID   string    `json:"boxId"`
	SentAt  time.Time `json:"sentAt,omitempty"`
}

// LogAck is published by the backend to dropbox/{boxId}/logs/ack after a
// device log has been stored. The device removes the matching outbox entry.
type LogAck struct {
	Version  int       `json:"v"`
	BoxID    string    `json:"boxId"`
	EventID  string    `json:"eventId"`
	Status   string    `json:"status"`
	StoredAt time.Time `json:"storedAt"`
}
