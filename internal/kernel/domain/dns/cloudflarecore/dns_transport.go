package cloudflarecore

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"path"
	"strings"

	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
)

func (c *Client) endpoint(rawPath string) (*url.URL, error) {
	parsed, err := url.Parse(c.baseURL)
	if err != nil {
		return nil, err
	}
	parsed.Path = path.Join(parsed.Path, rawPath)
	return parsed, nil
}

func (c *Client) do(ctx context.Context, method, endpoint string, body any, target any) error {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(raw)
	}

	req, err := http.NewRequestWithContext(ctx, method, endpoint, reader)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Content-Type", "application/json")

	res, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		return err
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return errors.New(i18n.Textf("Cloudflare API 返回状态 %s：%s", "Cloudflare API returned status %s: %s", res.Status, strings.TrimSpace(string(raw))))
	}
	if len(raw) == 0 {
		return nil
	}
	if err := json.Unmarshal(raw, target); err != nil {
		return err
	}
	return responseError(target)
}

func responseError(response any) error {
	var success bool
	var apiErrors []apiError
	switch typed := response.(type) {
	case *listResponse:
		success = typed.Success
		apiErrors = typed.Errors
	case *recordResponse:
		success = typed.Success
		apiErrors = typed.Errors
	default:
		return nil
	}
	if success {
		return nil
	}
	if len(apiErrors) == 0 {
		return errors.New(i18n.Text("Cloudflare API 返回失败", "Cloudflare API returned an error"))
	}
	parts := make([]string, 0, len(apiErrors))
	for _, item := range apiErrors {
		if item.Message != "" {
			parts = append(parts, item.Message)
		}
	}
	if len(parts) == 0 {
		return errors.New(i18n.Text("Cloudflare API 返回失败", "Cloudflare API returned an error"))
	}
	return errors.New(strings.Join(parts, "；"))
}
