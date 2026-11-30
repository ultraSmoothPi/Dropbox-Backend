package line_messaging

import (
	"bytes"
	"context"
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

func (c *Client) IssueLinkToken(ctx context.Context, lineUserID string) (string, error) {
	var response struct {
		LinkToken string `json:"linkToken"`
	}
	err := c.request(ctx, http.MethodPost, "https://api.line.me/v2/bot/user/"+url.PathEscape(lineUserID)+"/linkToken", nil, &response)
	if err != nil {
		return "", err
	}
	if response.LinkToken == "" {
		return "", fmt.Errorf("LINE returned an empty account link token")
	}
	return response.LinkToken, nil
}

func (c *Client) SendText(ctx context.Context, lineUserID, message string) error {
	body := map[string]any{"to": lineUserID, "messages": []any{map[string]string{"type": "text", "text": message}}}
	return c.request(ctx, http.MethodPost, "https://api.line.me/v2/bot/message/push", body, nil)
}
