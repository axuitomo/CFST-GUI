package githubcore

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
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
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	res, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		return err
	}
	if res.StatusCode == http.StatusNotFound && method == http.MethodGet && strings.Contains(endpoint, "/contents") {
		return ErrContentNotFound
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return errors.New(i18n.Textf("GitHub API 返回状态 %s：%s", "GitHub API returned status %s: %s", res.Status, strings.TrimSpace(string(raw))))
	}
	if target == nil || len(raw) == 0 {
		return nil
	}
	return json.Unmarshal(raw, target)
}

func normalizeConfigDefaults(defaults ConfigDefaults) ConfigDefaults {
	defaults.Owner = strings.TrimSpace(defaults.Owner)
	defaults.Repo = strings.TrimSpace(defaults.Repo)
	if defaults.Owner == "" {
		defaults.Owner = DefaultOwner
	}
	if defaults.Repo == "" {
		defaults.Repo = DefaultRepo
	}
	return defaults
}

func NormalizeAPIBaseURL(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return "", fmt.Errorf("%s: %w", i18n.Text("GitHub API Base URL 格式无效", "Invalid GitHub API Base URL format"), err)
	}
	scheme := strings.ToLower(strings.TrimSpace(parsed.Scheme))
	if scheme != "http" && scheme != "https" {
		return "", errors.New(i18n.Text("GitHub API Base URL 必须使用 http:// 或 https://", "GitHub API Base URL must use http:// or https://"))
	}
	if strings.TrimSpace(parsed.Host) == "" {
		return "", errors.New(i18n.Text("GitHub API Base URL 缺少主机名", "GitHub API Base URL is missing hostname"))
	}
	parsed.RawQuery = ""
	parsed.Fragment = ""
	return strings.TrimRight(parsed.String(), "/"), nil
}

func isMaskedSecret(value string) bool {
	value = strings.TrimSpace(value)
	return strings.Contains(value, "...") || strings.Contains(value, "***") || strings.Trim(value, "*") == ""
}
