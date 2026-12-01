package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/rs/zerolog/log"
	"github.com/ultrasmoothpi/dropbox-backend/internal/adapters/secondary/line_messaging"
	"github.com/ultrasmoothpi/dropbox-backend/internal/config"
	"github.com/ultrasmoothpi/dropbox-backend/internal/models"
	"github.com/ultrasmoothpi/dropbox-backend/internal/repositories"
)

var (
	ErrLineWebhookNotConfigured = errors.New("LINE webhook is not configured")
	ErrLineWebhookSignature     = errors.New("LINE webhook signature is invalid")
	ErrLineWebhookPayload       = errors.New("LINE webhook payload is invalid")
)

const maxListedItems = 10

type lineWebhookPayload struct {
	Destination string             `json:"destination"`
	Events      []lineWebhookEvent `json:"events"`
}

type lineWebhookEvent struct {
	Type       string `json:"type"`
	ReplyToken string `json:"replyToken"`
	Source     struct {
		Type   string `json:"type"`
		UserID string `json:"userId"`
	} `json:"source"`
	Message *struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"message"`
	Postback *struct {
		Data string `json:"data"`
	} `json:"postback"`
}

// LineBotService answers the LINE Official Account webhook: welcome and
// unlink on follow/unfollow, and a few text commands for linked users.
type LineBotService struct {
	users   repositories.UserRepository
	boxes   repositories.DropBoxRepository
	parcels repositories.ParcelRepository
	files   repositories.FileRepository
	images  *LineImageSigner
	line    LineMessenger
	cfg     *config.Config
}

func NewLineBotService(users repositories.UserRepository, boxes repositories.DropBoxRepository, parcels repositories.ParcelRepository, files repositories.FileRepository, images *LineImageSigner, line LineMessenger, cfg *config.Config) *LineBotService {
	return &LineBotService{users: users, boxes: boxes, parcels: parcels, files: files, images: images, line: line, cfg: cfg}
}

// ReadSignedImage serves an image referenced by a signed LINE image URL.
func (s *LineBotService) ReadSignedImage(ctx context.Context, token string) ([]byte, string, error) {
	key, err := s.images.Verify(token)
	if err != nil {
		return nil, "", err
	}
	data, err := s.files.Read(ctx, key)
	if err != nil {
		return nil, "", err
	}
	contentType := "image/jpeg"
	if strings.HasSuffix(strings.ToLower(key), ".png") {
		contentType = "image/png"
	}
	return data, contentType, nil
}

// HandleWebhook verifies the signature, then handles each event. Failures of
// single events are logged, not returned, so LINE does not redeliver the batch.
func (s *LineBotService) HandleWebhook(ctx context.Context, body []byte, signature string) error {
	if s.cfg.Line.ChannelSecret == "" {
		return ErrLineWebhookNotConfigured
	}
	if !line_messaging.VerifySignature(s.cfg.Line.ChannelSecret, body, signature) {
		return ErrLineWebhookSignature
	}
	var payload lineWebhookPayload
	if err := json.Unmarshal(body, &payload); err != nil {
		return ErrLineWebhookPayload
	}
	for i := range payload.Events {
		event := &payload.Events[i]
		if err := s.handleEvent(ctx, event); err != nil {
			log.Error().Err(err).Str("type", event.Type).Msg("LINE webhook event failed")
		}
	}
	return nil
}

func (s *LineBotService) handleEvent(ctx context.Context, event *lineWebhookEvent) error {
	// Group and room chats are ignored: notifications are personal.
	if event.Source.Type != "user" || event.Source.UserID == "" {
		return nil
	}
	lineUserID := event.Source.UserID
	switch event.Type {
	case "unfollow":
		// Blocking the OA makes pushes fail; drop the link so the web shows
		// the account as unlinked and the user can link again later.
		return s.users.UnlinkLineUserID(ctx, lineUserID)
	case "follow":
		user, err := s.users.GetUserByLineUserID(ctx, lineUserID)
		if err != nil {
			return err
		}
		if user != nil {
			return s.reply(ctx, event.ReplyToken, textMessage("ยินดีต้อนรับกลับมา "+displayName(user)+" 👋\nบัญชี LINE นี้ผูกกับ Smart Dropbox แล้ว คุณจะได้รับแจ้งเตือนทุกเหตุการณ์จากตู้\n\n"+commandHelp))
		}
		return s.reply(ctx, event.ReplyToken, textMessage("ยินดีต้อนรับสู่ Smart Dropbox 📦\n"+s.linkInstructions()))
	case "message":
		if event.Message == nil || event.Message.Type != "text" {
			return nil
		}
		return s.handleCommand(ctx, event.ReplyToken, lineUserID, event.Message.Text)
	case "postback":
		if event.Postback == nil {
			return nil
		}
		return s.handleCommand(ctx, event.ReplyToken, lineUserID, event.Postback.Data)
	}
	return nil
}

const commandHelp = "พิมพ์คำสั่งได้เลย:\n• พัสดุ — ดูพัสดุที่รอรับ\n• ตู้ — ดูสถานะตู้\n• ผูกบัญชี — วิธีเชื่อมบัญชี"

type lineCommand int

const (
	commandHelpText lineCommand = iota
	commandParcels
	commandBoxes
	commandLink
)

func parseLineCommand(text string) lineCommand {
	normalized := strings.ToLower(strings.TrimSpace(text))
	normalized = strings.TrimPrefix(normalized, "cmd=")
	switch normalized {
	case "พัสดุ", "พัสดุของฉัน", "parcel", "parcels":
		return commandParcels
	case "ตู้", "สถานะ", "สถานะตู้", "box", "boxes", "status":
		return commandBoxes
	case "ผูกบัญชี", "เชื่อมบัญชี", "link":
		return commandLink
	}
	return commandHelpText
}

func (s *LineBotService) handleCommand(ctx context.Context, replyToken, lineUserID, text string) error {
	command := parseLineCommand(text)
	user, err := s.users.GetUserByLineUserID(ctx, lineUserID)
	if err != nil {
		return err
	}
	if user == nil || user.ID == nil {
		return s.reply(ctx, replyToken, textMessage(s.linkInstructions()))
	}
	switch command {
	case commandParcels:
		parcels, err := s.parcels.ListByOwner(ctx, *user.ID)
		if err != nil {
			return err
		}
		return s.reply(ctx, replyToken, textMessage(s.parcelSummary(parcels)))
	case commandBoxes:
		boxes, err := s.boxes.ListByOwner(ctx, *user.ID)
		if err != nil {
			return err
		}
		return s.reply(ctx, replyToken, textMessage(s.boxSummary(boxes)))
	case commandLink:
		return s.reply(ctx, replyToken, textMessage("บัญชี LINE นี้ผูกกับผู้ใช้ "+displayName(user)+" แล้ว ✅\nยกเลิกการผูกได้ที่หน้าโปรไฟล์บนเว็บ"+s.webLink("/profile")))
	}
	return s.reply(ctx, replyToken, textMessage(commandHelp))
}

func (s *LineBotService) parcelSummary(parcels []*models.Parcel) string {
	var waiting []*models.Parcel
	for _, parcel := range parcels {
		if parcel.Status != nil && *parcel.Status == models.ParcelStatusWaiting {
			waiting = append(waiting, parcel)
		}
	}
	if len(waiting) == 0 {
		return "ไม่มีพัสดุที่รอรับ ✨\nเพิ่มเลขพัสดุได้ที่เว็บ" + s.webLink("/parcels")
	}
	var b strings.Builder
	fmt.Fprintf(&b, "📋 พัสดุที่รอรับ %d รายการ", len(waiting))
	for i, parcel := range waiting {
		if i == maxListedItems {
			fmt.Fprintf(&b, "\n…และอีก %d รายการ", len(waiting)-maxListedItems)
			break
		}
		b.WriteString("\n• ")
		b.WriteString(valueOr(parcel.TrackingID, "-"))
		if description := valueOr(parcel.Description, ""); description != "" {
			b.WriteString(" — " + truncateRunes(description, 40))
		}
		if carrier := valueOr(parcel.Carrier, ""); carrier != "" {
			b.WriteString(" (" + carrier + ")")
		}
	}
	b.WriteString(s.webLink("/parcels"))
	return b.String()
}

func (s *LineBotService) boxSummary(boxes []*models.DropBox) string {
	if len(boxes) == 0 {
		return "ยังไม่มีตู้ในบัญชี\nเพิ่มตู้ได้ที่เว็บ" + s.webLink("/dropboxes")
	}
	var b strings.Builder
	b.WriteString("📦 สถานะตู้ของคุณ")
	for i, box := range boxes {
		if i == maxListedItems {
			fmt.Fprintf(&b, "\n…และอีก %d ตู้", len(boxes)-maxListedItems)
			break
		}
		status := valueOr(box.Status, "")
		icon, label := "⚪", "ยังไม่ได้เชื่อมต่อ"
		switch status {
		case "online":
			icon, label = "🟢", "ออนไลน์"
		case "offline":
			icon, label = "🔴", "ออฟไลน์"
		}
		fmt.Fprintf(&b, "\n%s %s — %s", icon, valueOr(box.Name, "ไม่มีชื่อ"), label)
		if box.LastSeenAt != nil {
			b.WriteString("\n    ล่าสุด " + formatThaiTime(*box.LastSeenAt))
		}
	}
	b.WriteString(s.webLink("/dropboxes"))
	return b.String()
}

func (s *LineBotService) linkInstructions() string {
	return "ยังไม่ได้ผูกบัญชี LINE กับ Smart Dropbox\nเข้าสู่ระบบบนเว็บ แล้วกด \"เชื่อมต่อ LINE\" ที่หน้าโปรไฟล์ เพื่อรับแจ้งเตือนจากตู้" + s.webLink("/profile")
}

func (s *LineBotService) webLink(path string) string {
	base := s.cfg.FrontendURL()
	if base == "" {
		return ""
	}
	return "\n" + base + path
}

func (s *LineBotService) reply(ctx context.Context, replyToken string, messages ...any) error {
	if replyToken == "" || s.cfg.Line.ChannelAccessToken == "" {
		return nil
	}
	return s.line.Reply(ctx, replyToken, messages)
}

func textMessage(text string) map[string]any {
	return map[string]any{"type": "text", "text": truncateRunes(text, 5000)}
}

func displayName(user *models.User) string {
	if user.Username != nil && *user.Username != "" {
		return *user.Username
	}
	return "คุณ"
}

func valueOr(value *string, fallback string) string {
	if value == nil || strings.TrimSpace(*value) == "" {
		return fallback
	}
	return strings.TrimSpace(*value)
}
