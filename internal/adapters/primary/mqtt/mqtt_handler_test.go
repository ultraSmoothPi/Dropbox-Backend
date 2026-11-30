package mqtt

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/ultrasmoothpi/dropbox-backend/internal/models"
)

const (
	ackTestBoxID   = "b1e4c0de-0000-0000-0000-000000000000"
	ackTestEventID = "0193a4f2-8c1e-7b02-9f6d-2a4b6c8d0e11"
)

func TestBuildLogAck(t *testing.T) {
	now := time.Date(2026, 11, 30, 9, 12, 44, 183e6, time.UTC)
	payload := []byte(`{"v":1,"eventId":"` + ackTestEventID + `","type":"parcel.stored"}`)

	topic, encoded, ok := buildLogAck("dropbox/"+ackTestBoxID+"/logs", payload, now)
	if !ok {
		t.Fatal("buildLogAck() rejected a valid log message")
	}
	if want := "dropbox/" + ackTestBoxID + "/logs/ack"; topic != want {
		t.Fatalf("ack topic = %q, want %q", topic, want)
	}
	var ack models.LogAck
	if err := json.Unmarshal(encoded, &ack); err != nil {
		t.Fatalf("unmarshal ack: %v", err)
	}
	if ack.Version != 1 || ack.BoxID != ackTestBoxID || ack.EventID != ackTestEventID || ack.Status != "stored" {
		t.Fatalf("unexpected ack payload: %+v", ack)
	}
	if !ack.StoredAt.Equal(now) {
		t.Fatalf("storedAt = %v, want %v", ack.StoredAt, now)
	}
}

func TestBuildLogAckRejectsInvalidMessages(t *testing.T) {
	now := time.Now().UTC()
	tests := []struct {
		name    string
		topic   string
		payload []byte
	}{
		{"status topic", "dropbox/" + ackTestBoxID + "/status", []byte(`{"eventId":"` + ackTestEventID + `"}`)},
		{"invalid box", "dropbox/not-a-uuid/logs", []byte(`{"eventId":"` + ackTestEventID + `"}`)},
		{"missing event", "dropbox/" + ackTestBoxID + "/logs", []byte(`{"v":1}`)},
		{"invalid event", "dropbox/" + ackTestBoxID + "/logs", []byte(`{"eventId":"not-a-uuid"}`)},
		{"malformed json", "dropbox/" + ackTestBoxID + "/logs", []byte(`{"eventId":`)},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if topic, payload, ok := buildLogAck(test.topic, test.payload, now); ok || topic != "" || payload != nil {
				t.Fatalf("buildLogAck() = (%q, %q, %v), want rejection", topic, payload, ok)
			}
		})
	}
}
