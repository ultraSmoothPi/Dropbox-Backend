package services

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/ultrasmoothpi/dropbox-backend/internal/config"
)

var ErrLineImageToken = errors.New("LINE image link is invalid or expired")

// LineImageSigner issues short-lived, unguessable URLs for device-log images.
// LINE downloads message images itself, so it cannot send the user's session
// cookie; the signature in the URL is the only credential.
type LineImageSigner struct {
	key     []byte
	ttl     time.Duration
	baseURL string
	now     func() time.Time
}

func NewLineImageSigner(cfg *config.Config) *LineImageSigner {
	key := cfg.Line.ImageSigningKey
	if key == "" {
		key = cfg.JWTSecret
	}
	ttl := cfg.Line.ImageURLTTL
	if ttl <= 0 {
		ttl = 7 * 24 * time.Hour
	}
	return &LineImageSigner{
		key:     []byte("line-image:" + key),
		ttl:     ttl,
		baseURL: strings.TrimRight(cfg.PublicAPIURL, "/"),
		now:     time.Now,
	}
}

// URL returns the public URL of a stored image, or "" when no usable URL can
// be built. LINE only accepts HTTPS image URLs.
func (s *LineImageSigner) URL(storageKey string) string {
	if s == nil || len(s.key) <= len("line-image:") || !lineImageKeyAllowed(storageKey) || !strings.HasPrefix(s.baseURL, "https://") {
		return ""
	}
	return s.baseURL + "/api/v1/line/images/" + s.Token(storageKey)
}

func (s *LineImageSigner) Token(storageKey string) string {
	expires := strconv.FormatInt(s.now().Add(s.ttl).Unix(), 10)
	encodedKey := base64.RawURLEncoding.EncodeToString([]byte(storageKey))
	return encodedKey + "." + expires + "." + s.sign(encodedKey, expires)
}

// Verify returns the storage key carried by a token that is authentic and has
// not expired.
func (s *LineImageSigner) Verify(token string) (string, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 || len(token) > 2048 {
		return "", ErrLineImageToken
	}
	expected := s.sign(parts[0], parts[1])
	if !hmac.Equal([]byte(expected), []byte(parts[2])) {
		return "", ErrLineImageToken
	}
	expires, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil || s.now().Unix() > expires {
		return "", ErrLineImageToken
	}
	key, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil || !lineImageKeyAllowed(string(key)) {
		return "", ErrLineImageToken
	}
	return string(key), nil
}

func (s *LineImageSigner) sign(encodedKey, expires string) string {
	mac := hmac.New(sha256.New, s.key)
	mac.Write([]byte(encodedKey + "." + expires))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// lineImageKeyAllowed limits signed links to device-log and intrusion images,
// never avatars or anything outside those folders.
func lineImageKeyAllowed(key string) bool {
	if key == "" || len(key) > 512 || strings.Contains(key, "..") || strings.HasPrefix(key, "/") {
		return false
	}
	return strings.HasPrefix(key, "logs/") || strings.HasPrefix(key, "events/")
}
