package sources

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/contracts"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/probecore"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
)

type RemoteSourceAttempt struct {
	URL string
}

type SourceContentLoadOptions struct {
	BuildAttempts     func(primaryURL string, source contracts.Source) []RemoteSourceAttempt
	ShouldRetry       func(statusCode int, err error) bool
	OnFallbackSuccess func(primaryURL string, used RemoteSourceAttempt, source contracts.Source) []string
}

func LoadSourceContent(source contracts.Source, cfg probecore.ProbeConfig, client *http.Client, opts SourceContentLoadOptions) (SourceContentResult, error) {
	return LoadSourceContentContext(context.Background(), source, cfg, client, opts)
}

func LoadSourceContentContext(ctx context.Context, source contracts.Source, cfg probecore.ProbeConfig, client *http.Client, opts SourceContentLoadOptions) (SourceContentResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return SourceContentResult{}, err
	}
	switch SourceKind(source) {
	case "inline":
		return SourceContentResult{Raw: strings.TrimSpace(source.Content)}, nil
	case "file":
		path := strings.TrimSpace(source.Path)
		if path == "" {
			return SourceContentResult{}, errors.New(i18n.Text("缺少文件路径", "Missing file path"))
		}
		return LoadLocalSourceFile(ctx, path, contracts.MaxSourceContentBytes)
	default:
		return loadRemoteSourceContent(ctx, source, cfg, client, opts)
	}
}

func LoadLocalSourceFile(ctx context.Context, path string, limit int64) (SourceContentResult, error) {
	file, err := os.Open(path)
	if err != nil {
		return SourceContentResult{}, err
	}
	defer file.Close()
	if info, err := file.Stat(); err != nil {
		return SourceContentResult{}, err
	} else if limit > 0 && info.Size() > limit {
		return SourceContentResult{}, errors.New(i18n.Textf("本地来源超过 %d 字节上限", "Local source exceeds %d-byte limit", limit))
	}
	reader := io.Reader(file)
	if limit > 0 {
		reader = io.LimitReader(file, limit+1)
	}
	raw, err := io.ReadAll(reader)
	if err != nil {
		return SourceContentResult{}, err
	}
	if limit > 0 && int64(len(raw)) > limit {
		return SourceContentResult{}, errors.New(i18n.Textf("本地来源超过 %d 字节上限", "Local source exceeds %d-byte limit", limit))
	}
	if err := ctx.Err(); err != nil {
		return SourceContentResult{}, err
	}
	return SourceContentResult{Raw: string(raw)}, nil
}

func loadRemoteSourceContent(ctx context.Context, source contracts.Source, cfg probecore.ProbeConfig, client *http.Client, opts SourceContentLoadOptions) (SourceContentResult, error) {
	primaryURL, err := NormalizeSourceURLInput(source.URL)
	if err != nil {
		return SourceContentResult{}, err
	}
	attempts := []RemoteSourceAttempt{{URL: primaryURL}}
	if opts.BuildAttempts != nil {
		if built := opts.BuildAttempts(primaryURL, source); len(built) > 0 {
			attempts = built
		}
	}

	var firstErr error
	for index, attempt := range attempts {
		if err := ctx.Err(); err != nil {
			return SourceContentResult{}, err
		}
		// 还有下一个候选地址时不在这里重试：换 CDN 兜底比死等同一地址更有用。
		raw, statusCode, err := fetchSourceAttempt(ctx, attempt.URL, cfg, client, index+1 == len(attempts))
		if err == nil {
			result := SourceContentResult{Raw: raw}
			if index > 0 && opts.OnFallbackSuccess != nil {
				result.Warnings = append(result.Warnings, opts.OnFallbackSuccess(primaryURL, attempt, source)...)
			}
			result.Warnings = probecore.DedupeStrings(result.Warnings)
			return result, nil
		}
		if index == 0 {
			firstErr = err
		}
		if opts.ShouldRetry == nil || !opts.ShouldRetry(statusCode, err) {
			if firstErr != nil {
				// 主 URL 的根因最重要，兜底地址的失败只作为附加信息。
				return SourceContentResult{}, errors.Join(firstErr, err)
			}
			return SourceContentResult{}, err
		}
	}

	if firstErr != nil {
		return SourceContentResult{}, firstErr
	}
	return SourceContentResult{}, errors.New(i18n.Text("远程来源读取失败", "Failed to load remote source"))
}

// sourceRetryDelay 是瞬时服务端错误（429/5xx）就地重试前的等待时间。
const sourceRetryDelay = time.Second

// fetchSourceAttempt 读取单个地址；allowRetry 为真时遇到 429/5xx 就地重试一次。
// 这类响应返回很快，重试成本远低于让整份输入源在本次任务里被跳过；
// 传输层错误（status 0，含超时）不重试，避免把最坏耗时翻倍。
func fetchSourceAttempt(ctx context.Context, targetURL string, cfg probecore.ProbeConfig, client *http.Client, allowRetry bool) (string, int, error) {
	raw, statusCode, err := FetchSourceURLContext(ctx, targetURL, cfg, client)
	if !allowRetry || err == nil || statusCode != http.StatusTooManyRequests && statusCode < 500 {
		return raw, statusCode, err
	}
	timer := time.NewTimer(sourceRetryDelay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return "", statusCode, ctx.Err()
	case <-timer.C:
	}
	return FetchSourceURLContext(ctx, targetURL, cfg, client)
}
