package services

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/ultrasmoothpi/dropbox-backend/internal/config"
	"github.com/ultrasmoothpi/dropbox-backend/internal/models"
)

const (
	testBoxID      = "b1e4c0de-0000-0000-0000-000000000000"
	testEventID    = "0193a4f2-8c1e-7b02-9f6d-2a4b6c8d0e11"
	testLineUserID = "U0123456789abcdef"
)

type fakeLineUsers struct {
	users    []*models.User
	unlinked string
}

func (f *fakeLineUsers) GetUser(context.Context, string) (*models.User, error) { return nil, nil }
func (f *fakeLineUsers) GetUserByID(_ context.Context, id int64) (*models.User, error) {
	for _, user := range f.users {
		if user.ID != nil && *user.ID == id {
			return user, nil
		}
	}
	return nil, nil
}
func (f *fakeLineUsers) CreateUser(context.Context, *models.User) error { return nil }
func (f *fakeLineUsers) UpdateUser(context.Context, *models.User) error { return nil }
func (f *fakeLineUsers) StartLineLink(context.Context, int64, string, time.Time) error {
	return nil
}
func (f *fakeLineUsers) CompleteLineLink(context.Context, string, string, time.Time) error {
	return nil
}
func (f *fakeLineUsers) UnlinkLineUser(context.Context, int64) error { return nil }
func (f *fakeLineUsers) GetUserByLineUserID(_ context.Context, lineUserID string) (*models.User, error) {
	for _, user := range f.users {
		if user.LineUserID != nil && *user.LineUserID == lineUserID {
			return user, nil
		}
	}
	return nil, nil
}
func (f *fakeLineUsers) UnlinkLineUserID(_ context.Context, lineUserID string) error {
	f.unlinked = lineUserID
	return nil
}

type fakeLineParcels struct {
	fakeParcelRepository
	parcels []*models.Parcel
}

func (f *fakeLineParcels) ListByOwner(context.Context, int64) ([]*models.Parcel, error) {
	return f.parcels, nil
}

type sentLineMessage struct {
	to       string
	messages []any
}

type fakeLineMessenger struct {
	pushes  []sentLineMessage
	replies []sentLineMessage
}

func (f *fakeLineMessenger) Push(_ context.Context, to string, messages []any) error {
	f.pushes = append(f.pushes, sentLineMessage{to, messages})
	return nil
}
func (f *fakeLineMessenger) Reply(_ context.Context, token string, messages []any) error {
	f.replies = append(f.replies, sentLineMessage{token, messages})
	return nil
}

func ptr[T any](value T) *T { return &value }

func testLineConfig() *config.Config {
	cfg := &config.Config{JWTSecret: "test-secret-test-secret-test-secret", WebOrigin: "https://cloud.example.com", PublicAPIURL: "https://api.example.com"}
	cfg.Line.ChannelAccessToken = "token"
	cfg.Line.ChannelSecret = "channel-secret"
	cfg.Line.ImageURLTTL = time.Hour
	cfg.Line.AlertCooldown = 5 * time.Minute
	return cfg
}

func asJSON(t *testing.T, value any) string {
	t.Helper()
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(encoded)
}

func TestLineImageSigner(t *testing.T) {
	cfg := testLineConfig()
	signer := NewLineImageSigner(cfg)
	now := time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC)
	signer.now = func() time.Time { return now }
	key := "logs/" + testBoxID + "/" + testEventID + "/parcel-00.jpg"

	url := signer.URL(key)
	if !strings.HasPrefix(url, "https://api.example.com/api/v1/line/images/") {
		t.Fatalf("unexpected URL %q", url)
	}
	token := strings.TrimPrefix(url, "https://api.example.com/api/v1/line/images/")
	if got, err := signer.Verify(token); err != nil || got != key {
		t.Fatalf("Verify() = %q, %v; want %q", got, err, key)
	}

	parts := strings.Split(token, ".")
	forged := base64.RawURLEncoding.EncodeToString([]byte("avatars/someone.png")) + "." + parts[1] + "." + parts[2]
	if _, err := signer.Verify(forged); !errors.Is(err, ErrLineImageToken) {
		t.Fatalf("forged key accepted: %v", err)
	}
	if _, err := signer.Verify(parts[0] + "." + parts[1] + "." + parts[2] + "x"); !errors.Is(err, ErrLineImageToken) {
		t.Fatalf("bad signature accepted: %v", err)
	}

	now = now.Add(2 * time.Hour)
	if _, err := signer.Verify(token); !errors.Is(err, ErrLineImageToken) {
		t.Fatalf("expired token accepted: %v", err)
	}

	if signer.URL("avatars/1.png") != "" {
		t.Fatal("avatar keys must not be signable")
	}
	cfg.PublicAPIURL = "http://localhost:8080"
	if NewLineImageSigner(cfg).URL(key) != "" {
		t.Fatal("LINE needs HTTPS; plain HTTP base must give no URL")
	}
}

func TestBuildLogMessageParcelUnknown(t *testing.T) {
	occurred := time.Date(2026, 11, 30, 9, 12, 44, 0, time.UTC)
	entry := &models.DeviceLog{
		Type: ptr(models.LogTypeParcelUnknown), OccurredAt: &occurred,
		Data: json.RawMessage(`{"trackingId":"TH 123&4"}`),
	}
	box := &models.DropBox{Name: ptr("ตู้หน้าบ้าน"), Location: ptr("ประตูหน้า")}
	message := BuildLogMessage(entry, box, nil, "https://api.example.com/img", "https://cloud.example.com", occurred.Add(time.Minute))
	if alt := message["altText"]; alt != "ตู้หน้าบ้าน: ❓ พบพัสดุที่ไม่มีในระบบ (TH 123&4)" {
		t.Errorf("altText = %q", alt)
	}
	encoded := asJSON(t, message)

	for _, want := range []string{
		`"hero"`,
		`"https://cloud.example.com/parcels?trackingId=TH+123%264"`,
		`"https://cloud.example.com/logs"`,
		`30/11/2026 16:12:44 น.`,
		`ประตูหน้า`,
	} {
		if !strings.Contains(encoded, want) {
			t.Errorf("message missing %s\n%s", want, encoded)
		}
	}
	if strings.Contains(encoded, "แจ้งย้อนหลัง") {
		t.Error("fresh event must not be marked late")
	}
}

func TestBuildLogMessageLateOfflineWithoutImage(t *testing.T) {
	occurred := time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC)
	entry := &models.DeviceLog{
		Type: ptr(models.LogTypeBoxOffline), OccurredAt: &occurred,
		Data: json.RawMessage(`{"reason":"lwt","lastSeenAt":"2026-11-30T08:59:00Z"}`),
	}
	encoded := asJSON(t, BuildLogMessage(entry, nil, nil, "", "", occurred.Add(time.Hour)))
	for _, want := range []string{"เชื่อมต่อตู้ไม่ได้", "ออนไลน์ล่าสุด", "15:59:00", "แจ้งย้อนหลัง", "ตู้ของคุณ"} {
		if !strings.Contains(encoded, want) {
			t.Errorf("message missing %s\n%s", want, encoded)
		}
	}
	if strings.Contains(encoded, `"hero"`) || strings.Contains(encoded, `"footer"`) {
		t.Errorf("no image and no web URL must give no hero and no footer\n%s", encoded)
	}
}

func newTestNotifier(t *testing.T, users *fakeLineUsers, parcels []*models.Parcel) (*LineNotifyService, *fakeLineMessenger, *time.Time) {
	t.Helper()
	boxes := &fakeDropBoxRepository{boxes: []*models.DropBox{{ID: ptr(testBoxID), UserID: ptr(int64(7)), Name: ptr("Box A")}}}
	messenger := &fakeLineMessenger{}
	cfg := testLineConfig()
	service := NewLineNotifyService(boxes, users, &fakeLineParcels{parcels: parcels}, nil, messenger, NewLineImageSigner(cfg), cfg)
	now := time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC)
	service.now = func() time.Time { return now }
	return service, messenger, &now
}

func TestLineNotifyDeliver(t *testing.T) {
	users := &fakeLineUsers{users: []*models.User{{ID: ptr(int64(7)), LineUserID: ptr(testLineUserID)}}}
	parcels := []*models.Parcel{{TrackingID: ptr("TH123"), Description: ptr("หนังสือ"), Carrier: ptr("Kerry")}}
	service, messenger, now := newTestNotifier(t, users, parcels)
	occurred := *now
	entry := &models.DeviceLog{
		DropBoxID: ptr(testBoxID), UserID: ptr(int64(7)), Type: ptr(models.LogTypeParcelStored), OccurredAt: &occurred,
		Data:   json.RawMessage(`{"trackingId":"th123"}`),
		Images: []models.LogImage{{Key: "logs/" + testBoxID + "/" + testEventID + "/parcel-00.jpg", Kind: "parcel"}},
	}
	if err := service.Deliver(context.Background(), entry); err != nil {
		t.Fatal(err)
	}
	if len(messenger.pushes) != 1 || messenger.pushes[0].to != testLineUserID {
		t.Fatalf("pushes = %+v", messenger.pushes)
	}
	encoded := asJSON(t, messenger.pushes[0].messages)
	for _, want := range []string{"รับพัสดุสำเร็จ", "หนังสือ", "Kerry", "https://api.example.com/api/v1/line/images/"} {
		if !strings.Contains(encoded, want) {
			t.Errorf("push missing %s\n%s", want, encoded)
		}
	}
}

func TestLineNotifySkipsUnlinkedOwner(t *testing.T) {
	users := &fakeLineUsers{users: []*models.User{{ID: ptr(int64(7))}}}
	service, messenger, now := newTestNotifier(t, users, nil)
	entry := &models.DeviceLog{DropBoxID: ptr(testBoxID), UserID: ptr(int64(7)), Type: ptr(models.LogTypeBoxTampered), OccurredAt: now}
	if err := service.Deliver(context.Background(), entry); err != nil {
		t.Fatal(err)
	}
	if len(messenger.pushes) != 0 {
		t.Fatalf("unlinked owner got %d pushes", len(messenger.pushes))
	}
}

func TestLineNotifyCooldown(t *testing.T) {
	users := &fakeLineUsers{users: []*models.User{{ID: ptr(int64(7)), LineUserID: ptr(testLineUserID)}}}
	service, messenger, now := newTestNotifier(t, users, nil)
	send := func(logType string) {
		occurred := *now
		entry := &models.DeviceLog{DropBoxID: ptr(testBoxID), UserID: ptr(int64(7)), Type: ptr(logType), OccurredAt: &occurred}
		if err := service.Deliver(context.Background(), entry); err != nil {
			t.Fatal(err)
		}
	}
	send(models.LogTypePersonDetected)
	*now = now.Add(time.Minute)
	send(models.LogTypePersonDetected) // muted
	send(models.LogTypeParcelStored)   // never muted
	send(models.LogTypeParcelStored)
	*now = now.Add(5 * time.Minute)
	send(models.LogTypePersonDetected) // cooldown over
	if len(messenger.pushes) != 4 {
		t.Fatalf("pushes = %d, want 4", len(messenger.pushes))
	}
}

func signLineBody(body string) string {
	mac := hmac.New(sha256.New, []byte("channel-secret"))
	mac.Write([]byte(body))
	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

func newTestBot(users *fakeLineUsers, parcels []*models.Parcel) (*LineBotService, *fakeLineMessenger) {
	cfg := testLineConfig()
	messenger := &fakeLineMessenger{}
	boxes := &fakeDropBoxRepository{boxes: []*models.DropBox{{ID: ptr(testBoxID), Name: ptr("Box A"), Status: ptr("online")}}}
	return NewLineBotService(users, boxes, &fakeLineParcels{parcels: parcels}, nil, NewLineImageSigner(cfg), messenger, cfg), messenger
}

func TestLineWebhookRejectsBadSignature(t *testing.T) {
	bot, messenger := newTestBot(&fakeLineUsers{}, nil)
	body := `{"events":[]}`
	if err := bot.HandleWebhook(context.Background(), []byte(body), signLineBody(body+" ")); !errors.Is(err, ErrLineWebhookSignature) {
		t.Fatalf("err = %v, want signature error", err)
	}
	if err := bot.HandleWebhook(context.Background(), []byte(body), signLineBody(body)); err != nil {
		t.Fatalf("verification call failed: %v", err)
	}
	if len(messenger.replies) != 0 {
		t.Fatal("empty webhook must not reply")
	}
}

func TestLineWebhookFollowUnfollow(t *testing.T) {
	users := &fakeLineUsers{}
	bot, messenger := newTestBot(users, nil)
	follow := `{"events":[{"type":"follow","replyToken":"r1","source":{"type":"user","userId":"Unew"}}]}`
	if err := bot.HandleWebhook(context.Background(), []byte(follow), signLineBody(follow)); err != nil {
		t.Fatal(err)
	}
	if len(messenger.replies) != 1 || !strings.Contains(asJSON(t, messenger.replies[0].messages), "https://cloud.example.com/profile") {
		t.Fatalf("follow reply = %+v", messenger.replies)
	}

	unfollow := `{"events":[{"type":"unfollow","source":{"type":"user","userId":"Ugone"}}]}`
	if err := bot.HandleWebhook(context.Background(), []byte(unfollow), signLineBody(unfollow)); err != nil {
		t.Fatal(err)
	}
	if users.unlinked != "Ugone" {
		t.Fatalf("unlinked = %q", users.unlinked)
	}
}

func TestLineWebhookParcelCommand(t *testing.T) {
	users := &fakeLineUsers{users: []*models.User{{ID: ptr(int64(7)), Username: ptr("best"), LineUserID: ptr(testLineUserID)}}}
	parcels := []*models.Parcel{
		{TrackingID: ptr("TH-WAIT"), Description: ptr("รองเท้า"), Carrier: ptr("Flash"), Status: ptr(models.ParcelStatusWaiting)},
		{TrackingID: ptr("TH-DONE"), Status: ptr(models.ParcelStatusComplete)},
	}
	bot, messenger := newTestBot(users, parcels)
	body := `{"events":[{"type":"message","replyToken":"r2","source":{"type":"user","userId":"` + testLineUserID + `"},"message":{"type":"text","text":" พัสดุ "}}]}`
	if err := bot.HandleWebhook(context.Background(), []byte(body), signLineBody(body)); err != nil {
		t.Fatal(err)
	}
	if len(messenger.replies) != 1 || messenger.replies[0].to != "r2" {
		t.Fatalf("replies = %+v", messenger.replies)
	}
	text := asJSON(t, messenger.replies[0].messages)
	if !strings.Contains(text, "TH-WAIT") || !strings.Contains(text, "รองเท้า") || strings.Contains(text, "TH-DONE") {
		t.Fatalf("parcel reply = %s", text)
	}
}

func TestParseLineCommand(t *testing.T) {
	tests := map[string]lineCommand{
		"พัสดุ": commandParcels, "Parcels": commandParcels, "cmd=parcels": commandParcels,
		"ตู้": commandBoxes, "สถานะตู้": commandBoxes, "ผูกบัญชี": commandLink,
		"สวัสดี": commandHelpText, "": commandHelpText,
	}
	for input, want := range tests {
		if got := parseLineCommand(input); got != want {
			t.Errorf("parseLineCommand(%q) = %v, want %v", input, got, want)
		}
	}
}
