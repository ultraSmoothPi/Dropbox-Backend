package seaweed_fs

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"

	"github.com/ultrasmoothpi/dropbox-backend/internal/config"
)

type Client struct {
	filerURL   *url.URL
	publicURL  *url.URL
	rootPath   string
	httpClient *http.Client
}

func NewClient(filerURL, publicURL, rootPath string) (*Client, error) {
	filer, err := url.Parse(filerURL)
	if err != nil || filer.Scheme == "" || filer.Host == "" {
		return nil, fmt.Errorf("invalid SeaweedFS filer URL")
	}
	public, err := url.Parse(publicURL)
	if err != nil || public.Scheme == "" || public.Host == "" {
		return nil, fmt.Errorf("invalid SeaweedFS public URL")
	}
	return &Client{filerURL: filer, publicURL: public, rootPath: "/" + strings.Trim(path.Clean("/"+rootPath), "/"), httpClient: &http.Client{Timeout: 30 * time.Second}}, nil
}

func (c *Client) Put(ctx context.Context, key, contentType string, data []byte) error {
	endpoint, err := url.JoinPath(c.filerURL.String(), c.rootPath, key)
	if err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPut, endpoint, bytes.NewReader(data))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", contentType)
	response, err := c.httpClient.Do(request)
	if err != nil {
		return fmt.Errorf("upload avatar to SeaweedFS: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(response.Body, 1024))
		return fmt.Errorf("SeaweedFS upload failed with status %d: %s", response.StatusCode, strings.TrimSpace(string(body)))
	}
	return nil
}

func (c *Client) Delete(ctx context.Context, key string) error {
	endpoint, err := url.JoinPath(c.filerURL.String(), c.rootPath, key)
	if err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodDelete, endpoint, nil)
	if err != nil {
		return err
	}
	response, err := c.httpClient.Do(request)
	if err != nil {
		return fmt.Errorf("delete avatar from SeaweedFS: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(response.Body, 1024))
		return fmt.Errorf("SeaweedFS delete failed with status %d: %s", response.StatusCode, strings.TrimSpace(string(body)))
	}
	return nil
}

func (c *Client) Get(ctx context.Context, key string) ([]byte, error) {
	endpoint, err := url.JoinPath(c.filerURL.String(), c.rootPath, key)
	if err != nil {
		return nil, err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	response, err := c.httpClient.Do(request)
	if err != nil {
		return nil, fmt.Errorf("read file from SeaweedFS: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(response.Body, 1024))
		return nil, fmt.Errorf("SeaweedFS read failed with status %d: %s", response.StatusCode, strings.TrimSpace(string(body)))
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, (8<<20)+1))
	if err != nil {
		return nil, err
	}
	if len(data) > 8<<20 {
		return nil, fmt.Errorf("SeaweedFS image exceeds size limit")
	}
	return data, nil
}

func (c *Client) PublicURL(key string) string {
	result, _ := url.JoinPath(c.publicURL.String(), c.rootPath, key)
	return result
}

func NewFromConfig(cfg *config.Config) (*Client, error) {
	return NewClient(cfg.SeaweedFS.FilerURL, cfg.SeaweedFS.PublicURL, cfg.SeaweedFS.RootPath)
}
