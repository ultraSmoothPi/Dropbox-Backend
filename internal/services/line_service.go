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
	"time"

	"github.com/ultrasmoothpi/dropbox-backend/internal/config"
	"github.com/ultrasmoothpi/dropbox-backend/internal/models"
	"github.com/ultrasmoothpi/dropbox-backend/internal/repositories"
)

var (
	ErrLineNotConfigured = errors.New("LINE LIFF is not configured")
	ErrLineAccountLinked = errors.New("LINE account is already linked")
	ErrLineLinkInvalid   = errors.New("LINE link request is invalid or expired")
)

type LineIdentity interface {
	VerifyIDToken(context.Context, string, string) (string, error)
}

type LineService struct {
	users repositories.UserRepository
	line  LineIdentity
	cfg   *config.Config
}

func NewLineService(users repositories.UserRepository, line LineIdentity, cfg *config.Config) *LineService {
	return &LineService{users: users, line: line, cfg: cfg}
}

func (s *LineService) LIFFID() (string, error) {
	if s.cfg.Line.LIFFID == "" {
		return "", ErrLineNotConfigured
	}
	return s.cfg.Line.LIFFID, nil
}

func (s *LineService) StartLink(ctx context.Context, userID int64) (*models.LineLinkStart, error) {
	if userID < 1 {
		return nil, ErrLineLinkInvalid
	}
	if s.cfg.Line.LoginChannelID == "" || s.cfg.Line.LIFFID == "" {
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
	liffURL := "https://liff.line.me/" + url.PathEscape(s.cfg.Line.LIFFID) + "/" + url.PathEscape(code)
	return &models.LineLinkStart{LIFFURL: liffURL, ExpiresAt: expires.Format(time.RFC3339)}, nil
}

func (s *LineService) CompleteLink(ctx context.Context, code, idToken string) error {
	if len(code) < 32 || len(code) > 128 || idToken == "" || len(idToken) > 8192 || s.cfg.Line.LoginChannelID == "" {
		return ErrLineLinkInvalid
	}
	lineUserID, err := s.line.VerifyIDToken(ctx, idToken, s.cfg.Line.LoginChannelID)
	if err != nil || lineUserID == "" {
		return ErrLineLinkInvalid
	}
	sum := sha256.Sum256([]byte(code))
	err = s.users.CompleteLineLink(ctx, hex.EncodeToString(sum[:]), lineUserID, time.Now().UTC())
	if errors.Is(err, repositories.ErrLineAccountAlreadyLinked) {
		return ErrLineAccountLinked
	}
	if errors.Is(err, repositories.ErrLineLinkExpired) {
		return ErrLineLinkInvalid
	}
	return err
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

func randomLineToken(size int) (string, error) {
	buffer := make([]byte, size)
	if _, err := rand.Read(buffer); err != nil {
		return "", fmt.Errorf("generate LINE link token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(buffer), nil
}
