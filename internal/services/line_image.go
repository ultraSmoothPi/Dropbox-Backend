package services

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	_ "image/jpeg"
	_ "image/png"
	"net/url"
	"path"
	"strings"

	"github.com/ultrasmoothpi/dropbox-backend/internal/repositories"
)

var ErrLineImageNotFound = errors.New("LINE image not found")

type LineImageNotifier interface {
	SendTextWithImage(context.Context, string, string, string, string) error
}

func lineImageURLs(baseURL, secret, key string) (string, string, bool) {
	parsed, err := url.Parse(strings.TrimSpace(baseURL))
	if err != nil || parsed.Scheme != "https" || parsed.Host == "" || secret == "" || !validLineImageKey(key) {
		return "", "", false
	}
	token := signLineImageKey(secret, key)
	if token == "" {
		return "", "", false
	}
	endpoint := strings.TrimRight(baseURL, "/") + "/api/v1/line/images/" + token
	return endpoint, endpoint + "?preview=1", true
}

func signLineImageKey(secret, key string) string {
	if secret == "" || !validLineImageKey(key) {
		return ""
	}
	payload := base64.RawURLEncoding.EncodeToString([]byte(key))
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(payload))
	signature := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return payload + "." + signature
}

func verifyLineImageKey(secret, token string) (string, string, error) {
	parts := strings.Split(token, ".")
	if secret == "" || len(parts) != 2 {
		return "", "", ErrLineImageNotFound
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return "", "", ErrLineImageNotFound
	}
	provided, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return "", "", ErrLineImageNotFound
	}
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(parts[0]))
	if !hmac.Equal(provided, mac.Sum(nil)) {
		return "", "", ErrLineImageNotFound
	}
	key := string(payload)
	if !validLineImageKey(key) {
		return "", "", ErrLineImageNotFound
	}
	contentType := "image/jpeg"
	if strings.EqualFold(path.Ext(key), ".png") {
		contentType = "image/png"
	}
	return key, contentType, nil
}

func validLineImageKey(key string) bool {
	if key == "" || len(key) > 512 || strings.Contains(key, "..") || strings.Contains(key, "\\") || strings.HasPrefix(key, "/") {
		return false
	}
	if path.Clean(key) != key || (!strings.HasPrefix(key, "logs/") && !strings.HasPrefix(key, "events/")) {
		return false
	}
	extension := strings.ToLower(path.Ext(key))
	return extension == ".jpg" || extension == ".jpeg" || extension == ".png"
}

func readLineImage(ctx context.Context, files repositories.FileRepository, secret, token string, preview bool) ([]byte, string, error) {
	if files == nil {
		return nil, "", ErrLineImageNotFound
	}
	key, contentType, err := verifyLineImageKey(secret, token)
	if err != nil {
		return nil, "", err
	}
	data, err := files.Read(ctx, key)
	if err != nil {
		return nil, "", ErrLineImageNotFound
	}
	if !preview {
		return data, contentType, nil
	}
	thumbnail, err := makeLinePreview(data)
	if err != nil {
		return nil, "", ErrLineImageNotFound
	}
	return thumbnail, "image/jpeg", nil
}

func makeLinePreview(data []byte) ([]byte, error) {
	source, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("decode LINE preview source: %w", err)
	}
	for _, maxSide := range []int{1024, 768, 512, 384} {
		preview := scaleLinePreview(source, maxSide)
		for _, quality := range []int{72, 58, 44} {
			var encoded bytes.Buffer
			if err := jpeg.Encode(&encoded, preview, &jpeg.Options{Quality: quality}); err != nil {
				return nil, err
			}
			if encoded.Len() <= 1<<20 {
				return encoded.Bytes(), nil
			}
		}
	}
	return nil, errors.New("LINE preview exceeds 1 MB")
}

func scaleLinePreview(source image.Image, maxSide int) *image.RGBA {
	bounds := source.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	if width < 1 || height < 1 {
		return image.NewRGBA(image.Rect(0, 0, 1, 1))
	}
	scale := float64(maxSide) / float64(max(width, height))
	if scale > 1 {
		scale = 1
	}
	destWidth := max(1, int(float64(width)*scale))
	destHeight := max(1, int(float64(height)*scale))
	destination := image.NewRGBA(image.Rect(0, 0, destWidth, destHeight))
	for y := 0; y < destHeight; y++ {
		sourceY := bounds.Min.Y + y*height/destHeight
		for x := 0; x < destWidth; x++ {
			sourceX := bounds.Min.X + x*width/destWidth
			destination.Set(x, y, source.At(sourceX, sourceY))
		}
	}
	return destination
}
