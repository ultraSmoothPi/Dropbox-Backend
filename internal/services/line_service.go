package services

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/ultrasmoothpi/dropbox-backend/internal/config"
	"github.com/ultrasmoothpi/dropbox-backend/internal/models"
	"github.com/ultrasmoothpi/dropbox-backend/internal/repositories"
)

var (
	ErrLineNotConfigured = errors.New("LINE Messaging API is not configured")
	ErrLineAccountLinked = errors.New("LINE account is already linked")
	ErrLineLinkInvalid   = errors.New("LINE link request is invalid or expired")
)

type LineMessaging interface {
	IssueLinkToken(context.Context, string) (string, error)
	SendText(context.Context, string, string) error
}

type LineService struct {
	users repositories.UserRepository
	line  LineMessaging
	cfg   *config.Config
}

func NewLineService(users repositories.UserRepository, line LineMessaging, cfg *config.Config) *LineService {
	return &LineService{users: users, line: line, cfg: cfg}
}

func (s *LineService) StartLink(ctx context.Context, userID int64) (*models.LineLinkStart, error) {
	if userID < 1 {
		return nil, ErrLineLinkInvalid
	}
	if s.cfg.Line.ChannelAccessToken == "" || s.cfg.Line.ChannelSecret == "" || strings.TrimSpace(s.cfg.Line.BotBasicID) == "" {
		return nil, ErrLineNotConfigured
	}
	user, err := s.users.GetUserByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if user == nil {
		return nil, ErrUserNotFound
	}
	if user.LineUserID != nil && *user.LineUserID != "" {
		return nil, ErrLineAccountLinked
	}
	code, err := randomLineToken(24)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256([]byte(code))
	expires := time.Now().UTC().Add(10 * time.Minute)
	if err := s.users.StartLineLink(ctx, userID, hex.EncodeToString(sum[:]), expires); err != nil {
		if errors.Is(err, repositories.ErrLineAccountAlreadyLinked) {
			return nil, ErrLineAccountLinked
		}
		return nil, err
	}
	botID := strings.TrimSpace(s.cfg.Line.BotBasicID)
	if !strings.HasPrefix(botID, "@") {
		botID = "@" + botID
	}
	friendURL := "https://line.me/R/oaMessage/" + url.QueryEscape(botID) + "/?" + url.QueryEscape("Link account "+code)
	return &models.LineLinkStart{FriendURL: friendURL, ExpiresAt: expires.Format(time.RFC3339)}, nil
}

func (s *LineService) Status(ctx context.Context, userID int64) (*models.LineLinkStatus, error) {
	user, err := s.users.GetUserByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if user == nil {
		return nil, ErrUserNotFound
	}
	return &models.LineLinkStatus{Linked: user.LineUserID != nil && *user.LineUserID != ""}, nil
}

func (s *LineService) Unlink(ctx context.Context, userID int64) error {
	if userID < 1 {
		return ErrLineLinkInvalid
	}
	return s.users.UnlinkLineUser(ctx, userID)
}

func (s *LineService) ProcessWebhook(ctx context.Context, events []models.LineWebhookEvent) error {
	for _, event := range events {
		switch event.Type {
		case "message":
			if event.MessageType == "text" {
				if err := s.processLinkCode(ctx, event.UserID, event.Text); err != nil {
					return err
				}
			}
		case "accountLink":
			if event.LinkResult == "ok" {
				err := s.users.CompleteLineLink(ctx, event.Nonce, event.UserID, time.Now().UTC())
				if errors.Is(err, repositories.ErrLineLinkExpired) {
					continue
				}
				if errors.Is(err, repositories.ErrLineAccountAlreadyLinked) {
					if clearErr := s.users.FailLineLink(ctx, event.Nonce); clearErr != nil {
						return clearErr
					}
					continue
				}
				if err != nil {
					return err
				}
			} else if event.Nonce != "" {
				if err := s.users.FailLineLink(ctx, event.Nonce); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func (s *LineService) processLinkCode(ctx context.Context, lineUserID, text string) error {
	if lineUserID == "" {
		return nil
	}
	parts := strings.Fields(text)
	if len(parts) != 3 || !strings.EqualFold(parts[0], "link") || !strings.EqualFold(parts[1], "account") {
		return nil
	}
	code := parts[2]
	sum := sha256.Sum256([]byte(code))
	codeHash := hex.EncodeToString(sum[:])
	user, err := s.users.FindLineLinkByCode(ctx, codeHash, time.Now().UTC())
	if err != nil || user == nil || user.ID == nil {
		return err
	}
	linkToken, err := s.line.IssueLinkToken(ctx, lineUserID)
	if err != nil {
		return err
	}
	nonce, err := randomLineToken(24)
	if err != nil {
		return err
	}
	expires := time.Now().UTC().Add(10 * time.Minute)
	if err = s.users.SetPendingLineUser(ctx, *user.ID, codeHash, lineUserID, nonce, expires); errors.Is(err, repositories.ErrLineLinkExpired) {
		return nil
	}
	if err != nil {
		return err
	}
	linkURL := "https://access.line.me/dialog/bot/accountLink?" + url.Values{"linkToken": {linkToken}, "nonce": {nonce}}.Encode()
	return s.line.SendText(ctx, lineUserID, "Tap this link to connect your Smart Dropbox account: "+linkURL)
}

func randomLineToken(size int) (string, error) {
	buffer := make([]byte, size)
	if _, err := rand.Read(buffer); err != nil {
		return "", fmt.Errorf("generate LINE link token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(buffer), nil
}
