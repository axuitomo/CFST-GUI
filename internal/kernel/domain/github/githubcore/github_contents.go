package githubcore

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
)

func (c *Client) CheckRepository(ctx context.Context, cfg Config) error {
	endpoint, err := c.endpoint("/repos/" + url.PathEscape(cfg.Owner) + "/" + url.PathEscape(cfg.Repo))
	if err != nil {
		return err
	}
	return c.do(ctx, http.MethodGet, endpoint.String(), nil, nil)
}

func (c *Client) CheckExportAccess(ctx context.Context, cfg Config) error {
	if err := c.CheckRepository(ctx, cfg); err != nil {
		return err
	}
	if err := c.CheckBranch(ctx, cfg); err != nil {
		return err
	}
	return c.CheckContentsRead(ctx, cfg, RenderTemplate(cfg.PathTemplate, "test", time.Now()))
}

func (c *Client) CheckBranch(ctx context.Context, cfg Config) error {
	endpoint, err := c.endpoint("/repos/" + url.PathEscape(cfg.Owner) + "/" + url.PathEscape(cfg.Repo) + "/branches/" + url.PathEscape(cfg.Branch))
	if err != nil {
		return err
	}
	return c.do(ctx, http.MethodGet, endpoint.String(), nil, nil)
}

func (c *Client) CheckContentsRead(ctx context.Context, cfg Config, targetPath string) error {
	contentPath := path.Dir(strings.Trim(targetPath, "/"))
	if contentPath == "." {
		contentPath = ""
	}
	endpoint, err := c.endpoint("/repos/" + url.PathEscape(cfg.Owner) + "/" + url.PathEscape(cfg.Repo) + "/contents/" + EscapeContentPath(contentPath))
	if err != nil {
		return err
	}
	query := endpoint.Query()
	if cfg.Branch != "" {
		query.Set("ref", cfg.Branch)
	}
	endpoint.RawQuery = query.Encode()
	err = c.do(ctx, http.MethodGet, endpoint.String(), nil, nil)
	if errors.Is(err, ErrContentNotFound) {
		return nil
	}
	return err
}

func (c *Client) GetContentSHA(ctx context.Context, cfg Config, targetPath string) (string, error) {
	endpoint, err := c.endpoint("/repos/" + url.PathEscape(cfg.Owner) + "/" + url.PathEscape(cfg.Repo) + "/contents/" + EscapeContentPath(targetPath))
	if err != nil {
		return "", err
	}
	query := endpoint.Query()
	if cfg.Branch != "" {
		query.Set("ref", cfg.Branch)
	}
	endpoint.RawQuery = query.Encode()
	var response ContentsResponse
	err = c.do(ctx, http.MethodGet, endpoint.String(), nil, &response)
	if err != nil {
		if errors.Is(err, ErrContentNotFound) {
			return "", nil
		}
		return "", err
	}
	return response.SHA, nil
}

func (c *Client) PutContent(ctx context.Context, cfg Config, targetPath string, message string, body []byte, sha string) (PutContentsResponse, error) {
	endpoint, err := c.endpoint("/repos/" + url.PathEscape(cfg.Owner) + "/" + url.PathEscape(cfg.Repo) + "/contents/" + EscapeContentPath(targetPath))
	if err != nil {
		return PutContentsResponse{}, err
	}
	request := ContentsPutRequest{
		Branch:  cfg.Branch,
		Content: base64.StdEncoding.EncodeToString(body),
		Message: message,
		SHA:     sha,
	}
	var response PutContentsResponse
	if err := c.do(ctx, http.MethodPut, endpoint.String(), request, &response); err != nil {
		return PutContentsResponse{}, err
	}
	return response, nil
}

func ExportCSV(ctx context.Context, client *Client, cfg Config, taskID string, body []byte, rowCount int, now time.Time) (ExportResult, error) {
	if rowCount <= 0 || len(body) == 0 {
		return ExportResult{}, errors.New(i18n.Text("没有可导出的测速结果", "No speed test results to export"))
	}
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()

	if client == nil {
		client = NewClient(cfg.Token)
	}
	targetPath := RenderTemplate(cfg.PathTemplate, taskID, now)
	message := RenderTemplate(cfg.CommitMessageTemplate, taskID, now)
	if message == "" {
		message = RenderTemplate(DefaultCommitMessageTemplate, taskID, now)
	}
	sha, err := client.GetContentSHA(ctx, cfg, targetPath)
	if err != nil {
		return ExportResult{}, err
	}
	response, err := client.PutContent(ctx, cfg, targetPath, message, body, sha)
	if err != nil {
		return ExportResult{}, err
	}
	return ExportResult{
		Branch:      cfg.Branch,
		CommitSHA:   response.Commit.SHA,
		ContentSHA:  response.Content.SHA,
		ExportedAt:  now.Format(time.RFC3339),
		HTMLURL:     response.Content.HTMLURL,
		Owner:       cfg.Owner,
		Path:        response.Content.Path,
		Repo:        cfg.Repo,
		WrittenRows: rowCount,
	}, nil
}
