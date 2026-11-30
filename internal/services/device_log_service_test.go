package services

import "testing"

func TestValidLogImageKey(t *testing.T) {
	const boxID = "b1e4c0de-0000-0000-0000-000000000000"
	const eventID = "0193a4f2-8c1e-7b02-9f6d-2a4b6c8d0e11"
	tests := []struct {
		name string
		key  string
		want bool
	}{
		{"log image", "logs/" + boxID + "/" + eventID + "/parcel-00.jpg", true},
		{"intrusion image", "events/" + boxID + "/" + eventID + "/frame-01.jpg", true},
		{"another box", "logs/00000000-0000-0000-0000-000000000000/" + eventID + "/parcel-00.jpg", false},
		{"another event", "logs/" + boxID + "/00000000-0000-0000-0000-000000000000/parcel-00.jpg", false},
		{"traversal", "logs/" + boxID + "/" + eventID + "/../secret.jpg", false},
		{"absolute", "/logs/" + boxID + "/" + eventID + "/parcel-00.jpg", false},
		{"empty", "", false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := validLogImageKey(test.key, boxID, eventID); got != test.want {
				t.Fatalf("validLogImageKey(%q) = %v, want %v", test.key, got, test.want)
			}
		})
	}
}
