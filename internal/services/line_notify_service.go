package services

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/rs/zerolog/log"
	"github.com/ultrasmoothpi/dropbox-backend/internal/config"
	"github.com/ultrasmoothpi/dropbox-backend/internal/models"
	"github.com/ultrasmoothpi/dropbox-backend/internal/repositories"
)

// LineMessenger is the part of the LINE Messaging API the OA features use.
type LineMessenger interface {
	Push(ctx context.Context, lineUserID string, messages []any) error
	Reply(ctx context.Context, replyToken string, messages []any) error
}

// DeviceLogNotifier is told about every newly stored device log.
type DeviceLogNotifier interface {
	NotifyLog(log *models.DeviceLog)
}

// bangkok is fixed instead of loaded so the container needs no tzdata.
var bangkok = time.FixedZone("ICT", 7*60*60)

const (
	lineColorInfo     = "#5E8C61"
	lineColorWarning  = "#C9952B"
	lineColorCritical = "#C0392B"
	lineTextMuted     = "#8A8A8A"
	lineTextBody      = "#333333"
	lateNoticeAfter   = 5 * time.Minute
)

// LineNotifyService pushes every device log (the same rows the web timeline
// shows) to the box owner's linked LINE account.
type LineNotifyService struct {
	boxes      repositories.DropBoxRepository
	users      repositories.UserRepository
	parcels    repositories.ParcelRepository
	intrusions repositories.IntrusionEventRepository
	line       LineMessenger
	images     *LineImageSigner
	cfg        *config.Config

	mu        sync.Mutex
	lastAlert map[string]time.Time
	now       func() time.Time
}

func NewLineNotifyService(boxes repositories.DropBoxRepository, users repositories.UserRepository, parcels repositories.ParcelRepository, intrusions repositories.IntrusionEventRepository, line LineMessenger, images *LineImageSigner, cfg *config.Config) *LineNotifyService {
	return &LineNotifyService{
		boxes: boxes, users: users, parcels: parcels, intrusions: intrusions,
		line: line, images: images, cfg: cfg,
		lastAlert: make(map[string]time.Time), now: time.Now,
	}
}

// NotifyLog sends the notification in the background so a slow LINE API never
// delays storing the log or the MQTT acknowledgement.
func (s *LineNotifyService) NotifyLog(entry *models.DeviceLog) {
	if s == nil || entry == nil || s.cfg.Line.ChannelAccessToken == "" {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := s.Deliver(ctx, entry); err != nil {
			event := log.Error().Err(err)
			if entry.ID != nil {
				event = event.Str("log_id", *entry.ID)
			}
			event.Msg("LINE device-log notification failed")
		}
	}()
}

// Deliver builds and pushes the message for one log. It returns nil without
// sending when the owner has no linked LINE account or the alert is muted by
// the cooldown.
func (s *LineNotifyService) Deliver(ctx context.Context, entry *models.DeviceLog) error {
	if entry.Type == nil || entry.DropBoxID == nil {
		return nil
	}
	if !s.allow(*entry.Type, *entry.DropBoxID) {
		return nil
	}
	box, err := s.boxes.GetClaimedByID(ctx, *entry.DropBoxID)
	if err != nil {
		return err
	}
	owner := entry.UserID
	if owner == nil {
		owner = box.UserID
	}
	if owner == nil {
		return nil
	}
	user, err := s.users.GetUserByID(ctx, *owner)
	if err != nil || user == nil || user.LineUserID == nil || *user.LineUserID == "" {
		return err
	}
	data := logData(entry.Data)
	var parcel *models.Parcel
	if tracking := data["trackingId"]; tracking != "" {
		parcel = s.findParcel(ctx, *owner, tracking)
	}
	message := BuildLogMessage(entry, box, parcel, s.imageURL(ctx, entry), s.cfg.FrontendURL(), s.now())
	return s.line.Push(ctx, *user.LineUserID, []any{message})
}

// allow applies the per-box cooldown to the event types that arrive in bursts.
func (s *LineNotifyService) allow(logType, boxID string) bool {
	if logType != models.LogTypePersonDetected && logType != models.LogTypeBoxTampered {
		return true
	}
	cooldown := s.cfg.Line.AlertCooldown
	if cooldown <= 0 {
		return true
	}
	key := logType + "|" + boxID
	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	if last, ok := s.lastAlert[key]; ok && now.Sub(last) < cooldown {
		return false
	}
	s.lastAlert[key] = now
	for k, t := range s.lastAlert {
		if now.Sub(t) > cooldown {
			delete(s.lastAlert, k)
		}
	}
	return true
}

func (s *LineNotifyService) findParcel(ctx context.Context, owner int64, trackingID string) *models.Parcel {
	parcels, err := s.parcels.ListByOwner(ctx, owner)
	if err != nil {
		return nil
	}
	for _, parcel := range parcels {
		if parcel.TrackingID != nil && strings.EqualFold(*parcel.TrackingID, trackingID) {
			return parcel
		}
	}
	return nil
}

// imageURL picks the most useful image: a face for person/tamper events, the
// parcel photo for parcel events, else the first frame of the linked
// intrusion burst.
func (s *LineNotifyService) imageURL(ctx context.Context, entry *models.DeviceLog) string {
	if s.images == nil {
		return ""
	}
	preferred := "parcel"
	if *entry.Type == models.LogTypePersonDetected || *entry.Type == models.LogTypeBoxTampered {
		preferred = "face"
	}
	key := ""
	for _, image := range entry.Images {
		if image.Kind == preferred {
			key = image.Key
			break
		}
	}
	if key == "" && len(entry.Images) > 0 {
		key = entry.Images[0].Key
	}
	if key == "" && entry.IntrusionEventID != nil && s.intrusions != nil {
		event, err := s.intrusions.GetByID(ctx, *entry.IntrusionEventID)
		if err == nil && event.ImagePaths != nil && len(*event.ImagePaths) > 0 {
			key = (*event.ImagePaths)[0]
		}
	}
	if key == "" {
		return ""
	}
	return s.images.URL(key)
}

type logPresentation struct {
	title       string
	description string
	color       string
}

func presentLog(logType string) logPresentation {
	switch logType {
	case models.LogTypePersonDetected:
		return logPresentation{"👤 มีคนอยู่หน้าตู้", "ตรวจพบบุคคลบริเวณหน้าตู้", lineColorWarning}
	case models.LogTypeParcelUnknown:
		return logPresentation{"❓ พบพัสดุที่ไม่มีในระบบ", "ตู้อ่านเลขพัสดุได้ แต่ไม่พบในรายการพัสดุที่รอรับ", lineColorWarning}
	case models.LogTypeParcelStored:
		return logPresentation{"📦 รับพัสดุสำเร็จ", "พัสดุถูกเก็บเข้าตู้เรียบร้อยแล้ว", lineColorInfo}
	case models.LogTypeParcelRejected:
		return logPresentation{"⚠️ รับพัสดุไม่สำเร็จ", "เลขพัสดุถูกต้อง แต่ไม่พบการใส่พัสดุเข้าตู้", lineColorWarning}
	case models.LogTypeBoxTampered:
		return logPresentation{"🚨 ตู้ถูกกระทบกระเทือน", "ตรวจพบแรงกระแทกหรือการงัดตู้", lineColorCritical}
	case models.LogTypeBoxOffline:
		return logPresentation{"📴 เชื่อมต่อตู้ไม่ได้", "ตู้ขาดการเชื่อมต่อ กรุณาตรวจสอบไฟและอินเทอร์เน็ตของตู้", lineColorCritical}
	default:
		return logPresentation{"🔔 แจ้งเตือนจากตู้", logType, lineColorInfo}
	}
}

// BuildLogMessage renders one device log as a LINE Flex message.
func BuildLogMessage(entry *models.DeviceLog, box *models.DropBox, parcel *models.Parcel, imageURL, webURL string, now time.Time) map[string]any {
	logType := ""
	if entry.Type != nil {
		logType = *entry.Type
	}
	view := presentLog(logType)
	data := logData(entry.Data)

	boxName := "ตู้ของคุณ"
	if box != nil && box.Name != nil && strings.TrimSpace(*box.Name) != "" {
		boxName = strings.TrimSpace(*box.Name)
	}
	rows := []any{flexRow("ตู้", boxName)}
	if box != nil && box.Location != nil && strings.TrimSpace(*box.Location) != "" {
		rows = append(rows, flexRow("สถานที่", *box.Location))
	}
	if entry.OccurredAt != nil {
		rows = append(rows, flexRow("เวลา", formatThaiTime(*entry.OccurredAt)))
	}
	tracking := data["trackingId"]
	if tracking != "" {
		rows = append(rows, flexRow("เลขพัสดุ", tracking))
	}
	if parcel != nil {
		if parcel.Description != nil && strings.TrimSpace(*parcel.Description) != "" {
			rows = append(rows, flexRow("รายการ", *parcel.Description))
		}
		if parcel.Carrier != nil && strings.TrimSpace(*parcel.Carrier) != "" {
			rows = append(rows, flexRow("ขนส่ง", *parcel.Carrier))
		}
	}
	if logType == models.LogTypeBoxOffline && data["lastSeenAt"] != "" {
		if seen, err := time.Parse(time.RFC3339, data["lastSeenAt"]); err == nil {
			rows = append(rows, flexRow("ออนไลน์ล่าสุด", formatThaiTime(seen)))
		}
	}

	bodyContents := []any{
		map[string]any{"type": "text", "text": view.title, "weight": "bold", "size": "lg", "color": view.color, "wrap": true},
		map[string]any{"type": "text", "text": view.description, "size": "sm", "color": lineTextMuted, "wrap": true},
	}
	if entry.OccurredAt != nil && now.Sub(*entry.OccurredAt) > lateNoticeAfter {
		bodyContents = append(bodyContents, map[string]any{"type": "text", "text": "แจ้งย้อนหลัง: ตู้เพิ่งส่งข้อมูลนี้มาหลังกลับมาออนไลน์", "size": "xs", "color": lineColorWarning, "wrap": true})
	}
	bodyContents = append(bodyContents,
		map[string]any{"type": "separator", "margin": "md"},
		map[string]any{"type": "box", "layout": "vertical", "spacing": "sm", "margin": "md", "contents": rows},
	)

	bubble := map[string]any{
		"type": "bubble",
		"body": map[string]any{"type": "box", "layout": "vertical", "spacing": "sm", "contents": bodyContents},
	}
	if imageURL != "" {
		bubble["hero"] = map[string]any{
			"type": "image", "url": imageURL, "size": "full", "aspectRatio": "4:3", "aspectMode": "cover",
			"action": map[string]any{"type": "uri", "uri": imageURL},
		}
	}
	if buttons := logButtons(logType, tracking, webURL); len(buttons) > 0 {
		bubble["footer"] = map[string]any{"type": "box", "layout": "vertical", "spacing": "sm", "contents": buttons}
	}

	alt := boxName + ": " + view.title
	if tracking != "" {
		alt += " (" + tracking + ")"
	}
	return map[string]any{"type": "flex", "altText": truncateRunes(alt, 400), "contents": bubble}
}

func logButtons(logType, tracking, webURL string) []any {
	if !strings.HasPrefix(webURL, "http://") && !strings.HasPrefix(webURL, "https://") {
		return nil
	}
	var buttons []any
	if logType == models.LogTypeParcelUnknown && tracking != "" {
		buttons = append(buttons, flexButton("เพิ่มพัสดุนี้", webURL+"/parcels?trackingId="+url.QueryEscape(tracking), "primary"))
	}
	buttons = append(buttons, flexButton("ดูบันทึกทั้งหมด", webURL+"/logs", "secondary"))
	return buttons
}

func flexRow(label, value string) map[string]any {
	return map[string]any{
		"type": "box", "layout": "baseline", "spacing": "sm",
		"contents": []any{
			map[string]any{"type": "text", "text": label, "size": "sm", "color": lineTextMuted, "flex": 2},
			map[string]any{"type": "text", "text": truncateRunes(value, 200), "size": "sm", "color": lineTextBody, "flex": 5, "wrap": true},
		},
	}
}

func flexButton(label, uri, style string) map[string]any {
	button := map[string]any{"type": "button", "style": style, "height": "sm", "action": map[string]any{"type": "uri", "label": label, "uri": uri}}
	if style == "primary" {
		button["color"] = lineColorInfo
	}
	return button
}

func formatThaiTime(t time.Time) string {
	return t.In(bangkok).Format("02/01/2006 15:04:05") + " น."
}

// logData reads the flat string fields of a log's data object.
func logData(raw json.RawMessage) map[string]string {
	result := map[string]string{}
	var fields map[string]any
	if len(raw) == 0 || json.Unmarshal(raw, &fields) != nil {
		return result
	}
	for key, value := range fields {
		if text, ok := value.(string); ok {
			result[key] = strings.TrimSpace(text)
		}
	}
	return result
}

func truncateRunes(value string, limit int) string {
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit-1]) + "…"
}
