// Command line-preview pushes sample device-log notifications to one LINE
// user, so the Flex messages can be checked on a phone without a database,
// broker or device. It uses the same BuildLogMessage as the backend.
//
//	go run ./cmd/line-preview            send all six log types
//	go run ./cmd/line-preview -type parcel.unknown
//	go run ./cmd/line-preview -dry       print the JSON, send nothing
//
// Reads LINE_CHANNEL_ACCESS_TOKEN and LINE_TEST_USER_ID from .env.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/joho/godotenv"
	"github.com/ultrasmoothpi/dropbox-backend/internal/adapters/secondary/line_messaging"
	"github.com/ultrasmoothpi/dropbox-backend/internal/models"
	"github.com/ultrasmoothpi/dropbox-backend/internal/services"
)

var allTypes = []string{
	models.LogTypePersonDetected,
	models.LogTypeParcelUnknown,
	models.LogTypeParcelStored,
	models.LogTypeParcelRejected,
	models.LogTypeBoxTampered,
	models.LogTypeBoxOffline,
}

func main() {
	_ = godotenv.Load()

	to := flag.String("to", os.Getenv("LINE_TEST_USER_ID"), "LINE user ID to push to (U...)")
	only := flag.String("type", "", "send only this log type, e.g. parcel.unknown")
	image := flag.String("image", "", "public https image URL for the hero image (optional)")
	web := flag.String("web", envOr("WEB_URL", "http://localhost:3000"), "web base URL for the buttons")
	dry := flag.Bool("dry", false, "print the messages instead of sending them")
	flag.Parse()

	types := allTypes
	if *only != "" {
		types = []string{*only}
	}

	now := time.Now()
	box := &models.DropBox{Name: ptr("ตู้หน้าบ้าน (ทดสอบ)"), Location: ptr("หน้าประตูบ้าน")}
	parcel := &models.Parcel{TrackingID: ptr("TH1234567890"), Description: ptr("หนังสือเรียน IoT"), Carrier: ptr("Flash Express")}

	var messages []any
	for _, logType := range types {
		entry, withParcel := sampleLog(logType, now)
		var p *models.Parcel
		if withParcel {
			p = parcel
		}
		imageURL := ""
		if logType != models.LogTypeBoxOffline {
			imageURL = *image
		}
		messages = append(messages, services.BuildLogMessage(entry, box, p, imageURL, strings.TrimRight(*web, "/"), now))
	}

	if *dry {
		out, _ := json.MarshalIndent(messages, "", "  ")
		fmt.Println(string(out))
		return
	}

	token := os.Getenv("LINE_CHANNEL_ACCESS_TOKEN")
	if token == "" || *to == "" {
		fmt.Fprintln(os.Stderr, "set LINE_CHANNEL_ACCESS_TOKEN and LINE_TEST_USER_ID in .env (or pass -to)")
		os.Exit(2)
	}

	client := line_messaging.NewClient(token)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	// One push per message keeps a bad message from hiding the others.
	failed := 0
	for i, message := range messages {
		if err := client.Push(ctx, *to, []any{message}); err != nil {
			fmt.Fprintf(os.Stderr, "✗ %s: %v\n", types[i], err)
			failed++
			continue
		}
		fmt.Printf("✓ %s\n", types[i])
	}
	if failed > 0 {
		os.Exit(1)
	}
}

// sampleLog returns a realistic log of the given type and whether a matching
// parcel from the user's list should be shown with it.
func sampleLog(logType string, now time.Time) (*models.DeviceLog, bool) {
	occurred := now.Add(-30 * time.Second)
	data := map[string]any{}
	withParcel := false
	switch logType {
	case models.LogTypeParcelUnknown:
		data["trackingId"] = "TH9999999999"
	case models.LogTypeParcelStored, models.LogTypeParcelRejected:
		data["trackingId"] = "TH1234567890"
		withParcel = true
	case models.LogTypeBoxOffline:
		// Shows the "late notice" line and the last-online row.
		occurred = now.Add(-12 * time.Minute)
		data["lastSeenAt"] = now.Add(-15 * time.Minute).Format(time.RFC3339)
	}
	raw, _ := json.Marshal(data)
	return &models.DeviceLog{Type: ptr(logType), OccurredAt: &occurred, Data: raw}, withParcel
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func ptr[T any](value T) *T { return &value }
