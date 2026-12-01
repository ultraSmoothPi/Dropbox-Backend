package line_messaging

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/ultrasmoothpi/dropbox-backend/internal/config"
)

type Client struct {
	token string
	http  *http.Client
}

func NewClient(token string) *Client {
	return &Client{token: strings.TrimSpace(token), http: &http.Client{Timeout: 12 * time.Second}}
}

func NewFromConfig(cfg *config.Config) *Client { return NewClient(cfg.Line.ChannelAccessToken) }

func (c *Client) request(ctx context.Context, method, endpoint string, body any, result any) error {
	if c.token == "" {
		return fmt.Errorf("LINE Messaging API is not configured")
	}
	var payload io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return err
		}
		payload = bytes.NewReader(encoded)
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, payload)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		data, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return fmt.Errorf("LINE Messaging API returned %s: %s", resp.Status, strings.TrimSpace(string(data)))
	}
	if result != nil {
		return json.NewDecoder(resp.Body).Decode(result)
	}
	return nil
}

func (c *Client) VerifyIDToken(ctx context.Context, idToken, clientID string) (string, error) {
	form := url.Values{"id_token": {idToken}, "client_id": {clientID}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.line.me/oauth2/v2.1/verify", strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := c.http.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		data, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return "", fmt.Errorf("LINE ID token verification returned %s: %s", resp.Status, strings.TrimSpace(string(data)))
	}
	var claims struct {
		Subject  string `json:"sub"`
		Audience string `json:"aud"`
		Issuer   string `json:"iss"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&claims); err != nil {
		return "", err
	}
	if claims.Subject == "" || claims.Audience != clientID || claims.Issuer != "https://access.line.me" {
		return "", fmt.Errorf("LINE ID token has invalid issuer, audience, or subject")
	}
	return claims.Subject, nil
}

func (c *Client) SendText(ctx context.Context, lineUserID, message string) error {
	return c.Push(ctx, lineUserID, []any{map[string]string{"type": "text", "text": message}})
}

// Push sends up to five messages (text, image, flex …) to one LINE user.
func (c *Client) Push(ctx context.Context, lineUserID string, messages []any) error {
	body := map[string]any{"to": lineUserID, "messages": messages}
	return c.request(ctx, http.MethodPost, "https://api.line.me/v2/bot/message/push", body, nil)
}

// Reply answers a webhook event with its one-time reply token. Replies are
// free, unlike pushes, so webhook answers should always use this.
func (c *Client) Reply(ctx context.Context, replyToken string, messages []any) error {
	body := map[string]any{"replyToken": replyToken, "messages": messages}
	return c.request(ctx, http.MethodPost, "https://api.line.me/v2/bot/message/reply", body, nil)
}

// VerifySignature checks the X-Line-Signature header: base64(HMAC-SHA256(body)
// keyed with the channel secret).
func VerifySignature(channelSecret string, body []byte, signature string) bool {
	if channelSecret == "" || signature == "" {
		return false
	}
	given, err := base64.StdEncoding.DecodeString(signature)
	if err != nil {
		return false
	}
	mac := hmac.New(sha256.New, []byte(channelSecret))
	mac.Write(body)
	return hmac.Equal(given, mac.Sum(nil))
}
