package services

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/ultrasmoothpi/dropbox-backend/internal/models"
)

const heartbeatTestBoxID = "b1e4c0de-0000-0000-0000-000000000000"

func heartbeatPayload(t *testing.T, version int, boxID string) []byte {
	t.Helper()
	encoded, err := json.Marshal(models.HeartbeatEnvelope{
		Version: version,
		BoxID:   boxID,
		SentAt:  time.Now().UTC(),
	})
	if err != nil {
		t.Fatalf("marshal heartbeat: %v", err)
	}
	return encoded
}

func TestHeartbeatUpdatesLastSeen(t *testing.T) {
	repo := &fakeDropBoxRepository{}
	service := &DropBoxService{repo: repo}
	topic := "dropbox/" + heartbeatTestBoxID + "/heartbeat"
	if err := service.ReceiveMessage(context.Background(), topic, heartbeatPayload(t, 1, heartbeatTestBoxID), 0); err != nil {
		t.Fatalf("ReceiveMessage() error = %v", err)
	}
	if repo.touchedID != heartbeatTestBoxID {
		t.Fatalf("touched box = %q, want %q", repo.touchedID, heartbeatTestBoxID)
	}
	if repo.touchedAt.IsZero() {
		t.Fatal("last seen timestamp was not updated")
	}
}

func TestHeartbeatRejectsInvalidMessages(t *testing.T) {
	tests := []struct {
		name    string
		topic   string
		payload []byte
	}{
		{"wrong version", "dropbox/" + heartbeatTestBoxID + "/heartbeat", heartbeatPayload(t, 2, heartbeatTestBoxID)},
		{"wrong box", "dropbox/" + heartbeatTestBoxID + "/heartbeat", heartbeatPayload(t, 1, "00000000-0000-0000-0000-000000000000")},
		{"invalid json", "dropbox/" + heartbeatTestBoxID + "/heartbeat", []byte(`{"v":`)},
		{"empty payload", "dropbox/" + heartbeatTestBoxID + "/heartbeat", nil},
		{"wrong channel", "dropbox/" + heartbeatTestBoxID + "/status", heartbeatPayload(t, 1, heartbeatTestBoxID)},
		{"invalid box id", "dropbox/not-a-uuid/heartbeat", heartbeatPayload(t, 1, "not-a-uuid")},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			repo := &fakeDropBoxRepository{}
			service := &DropBoxService{repo: repo}
			if err := service.ReceiveMessage(context.Background(), test.topic, test.payload, 0); err != nil {
				t.Fatalf("ReceiveMessage() error = %v", err)
			}
			if !repo.touchedAt.IsZero() {
				t.Fatal("invalid heartbeat updated last seen")
			}
		})
	}
}
