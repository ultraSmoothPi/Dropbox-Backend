package gemini

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	"github.com/ultrasmoothpi/dropbox-backend/internal/config"
	"github.com/ultrasmoothpi/dropbox-backend/internal/models"
)

type Analyzer interface {
	Analyze(context.Context, []*models.EventImage) (*models.IntrusionAnalysis, error)
}

type Client struct {
	apiKey, model string
	http          *http.Client
}

type APIError struct {
	StatusCode int
	Body       string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("Gemini API returned %d: %s", e.StatusCode, strings.TrimSpace(e.Body))
}
func (e *APIError) Retryable() bool {
	return e.StatusCode == 408 || e.StatusCode == 429 || e.StatusCode >= 500
}

type ConfigurationError struct{ Message string }

func (e *ConfigurationError) Error() string { return e.Message }

func NewClient(cfg *config.Config) *Client {
	return &Client{apiKey: cfg.GeminiAPIKey, model: cfg.GeminiModel, http: &http.Client{Timeout: 75 * time.Second}}
}

type part struct {
	Text       string      `json:"text,omitempty"`
	InlineData *inlineData `json:"inlineData,omitempty"`
}
type inlineData struct {
	MIMEType string `json:"mimeType"`
	Data     string `json:"data"`
}

func (c *Client) Analyze(ctx context.Context, images []*models.EventImage) (*models.IntrusionAnalysis, error) {
	if strings.TrimSpace(c.apiKey) == "" {
		return nil, &ConfigurationError{Message: "GEMINI_API_KEY is not configured"}
	}
	parts := []part{{Text: "Analyze these sequential images from one residential smart drop box event. Classify only visible actions. Do not identify a person or infer intent from appearance, age, gender, or other personal characteristics. `suspicious` should be true only for visible tampering, attempted forced access, or sustained suspicious loitering near the box. Normal delivery, residents approaching, animals, and unclear scenes should not be called suspicious. If evidence is unclear, use action unknown, confidence below 0.5, and suspicious false. Return only the requested structured JSON."}}
	if len(images) == 0 || len(images) > 5 {
		return nil, fmt.Errorf("analysis requires 1 to 5 images")
	}
	for _, image := range images {
		if image == nil || image.ContentType == nil || image.Data == nil {
			return nil, fmt.Errorf("invalid event image")
		}
		parts = append(parts, part{InlineData: &inlineData{MIMEType: *image.ContentType, Data: base64.StdEncoding.EncodeToString(*image.Data)}})
	}
	requestBody := map[string]any{
		"contents": []any{map[string]any{"role": "user", "parts": parts}},
		"generationConfig": map[string]any{"temperature": 0, "maxOutputTokens": 512, "responseMimeType": "application/json", "responseSchema": map[string]any{
			"type": "OBJECT", "properties": map[string]any{
				"personDetected": map[string]any{"type": "BOOLEAN"}, "suspicious": map[string]any{"type": "BOOLEAN"},
				"action":     map[string]any{"type": "STRING", "enum": []string{"delivery", "approaching", "lingering", "tampering", "forced_access", "none", "unknown"}},
				"confidence": map[string]any{"type": "NUMBER"}, "summary": map[string]any{"type": "STRING"},
			}, "required": []string{"personDetected", "suspicious", "action", "confidence", "summary"},
		}},
	}
	body, err := json.Marshal(requestBody)
	if err != nil {
		return nil, err
	}
	endpoint := "https://generativelanguage.googleapis.com/v1beta/models/" + url.PathEscape(c.model) + ":generateContent"
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("x-goog-api-key", c.apiKey)
	response, err := c.http.Do(request)
	if err != nil {
		return nil, fmt.Errorf("call Gemini API: %w", err)
	}
	defer response.Body.Close()
	responseBytes, err := io.ReadAll(io.LimitReader(response.Body, 2<<20))
	if err != nil {
		return nil, err
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, &APIError{StatusCode: response.StatusCode, Body: string(responseBytes)}
	}
	var result struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text string `json:"text"`
				} `json:"parts"`
			} `json:"content"`
			FinishReason string `json:"finishReason"`
		} `json:"candidates"`
	}
	if err = json.Unmarshal(responseBytes, &result); err != nil {
		return nil, fmt.Errorf("decode Gemini response: %w", err)
	}
	if len(result.Candidates) == 0 {
		return nil, fmt.Errorf("Gemini returned no candidate")
	}
	var output strings.Builder
	for _, p := range result.Candidates[0].Content.Parts {
		output.WriteString(p.Text)
	}
	var analysis models.IntrusionAnalysis
	if err = json.Unmarshal([]byte(output.String()), &analysis); err != nil {
		return nil, fmt.Errorf("decode Gemini analysis: %w", err)
	}
	if analysis.PersonDetected == nil || analysis.Suspicious == nil || analysis.Action == nil || analysis.Confidence == nil || analysis.Summary == nil {
		return nil, fmt.Errorf("Gemini result is missing required fields")
	}
	if *analysis.Confidence < 0 || *analysis.Confidence > 1 {
		return nil, fmt.Errorf("Gemini confidence is outside 0..1")
	}
	return &analysis, nil
}

func ContentTypeForPath(path string) string {
	switch filepath.Ext(path) {
	case ".png":
		return "image/png"
	default:
		return "image/jpeg"
	}
}
