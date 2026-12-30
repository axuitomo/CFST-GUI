package archivecore

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	configvalue "github.com/axuitomo/CFST-GUI/internal/kernel/domain/config"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/httpclient"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/utils"
)

const (
	ConfigArchiveEntryName      = "cfst-gui-config.json"
	DefaultConfigArchiveName    = "cfst-gui-config.zip"
	DefaultWebDAVTimeoutSeconds = 30
	MaxConfigArchiveBytes       = 32 * 1024 * 1024
	MaxConfigArchiveJSONBytes   = 32 * 1024 * 1024
	MaxWebDAVErrorBodyBytes     = 64 * 1024
)

type WebDAVConfig struct {
	Enabled        bool
	Password       string
	RemotePath     string
	ServerURL      string
	TimeoutSeconds int
	Username       string
}

type PayloadOptions struct {
	AllowPathRead bool
}

func ZipSingleFile(name string, raw []byte, modTime ...time.Time) ([]byte, error) {
	if strings.TrimSpace(name) == "" {
		name = ConfigArchiveEntryName
	}
	timestamp := time.Now()
	if len(modTime) > 0 && !modTime[0].IsZero() {
		timestamp = modTime[0]
	}
	buffer := bytes.NewBuffer(nil)
	writer := zip.NewWriter(buffer)
	// Export archives and WebDAV backups use Deflate BestCompression while live disk configs remain uncompressed compact JSON.
	writer.RegisterCompressor(zip.Deflate, func(out io.Writer) (io.WriteCloser, error) {
		return flate.NewWriter(out, flate.BestCompression)
	})
	header := &zip.FileHeader{
		Name:   name,
		Method: zip.Deflate,
	}
	header.Modified = timestamp
	entry, err := writer.CreateHeader(header)
	if err != nil {
		_ = writer.Close()
		return nil, err
	}
	if _, err := entry.Write(raw); err != nil {
		_ = writer.Close()
		return nil, err
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}

func ParseConfigArchive(raw []byte) (map[string]any, error) {
	if len(raw) > MaxConfigArchiveBytes {
		return nil, fmt.Errorf("configuration archive exceeds %d bytes", MaxConfigArchiveBytes)
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return nil, errors.New(i18n.Text("配置文件内容为空", "Configuration file content is empty"))
	}
	if bytes.HasPrefix(trimmed, []byte("{")) {
		return ParseConfigArchiveJSON(trimmed)
	}
	reader, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return nil, err
	}
	var fallback *zip.File
	for _, file := range reader.File {
		if file.Name == ConfigArchiveEntryName {
			return readArchiveJSONFile(file)
		}
		if fallback == nil && strings.HasSuffix(strings.ToLower(file.Name), ".json") {
			fallback = file
		}
	}
	if fallback != nil {
		return readArchiveJSONFile(fallback)
	}
	return nil, errors.New(i18n.Textf("配置压缩包缺少 %s", "Configuration archive is missing %s", ConfigArchiveEntryName))
}

func ParseConfigArchiveJSON(raw []byte) (map[string]any, error) {
	if len(raw) > MaxConfigArchiveJSONBytes {
		return nil, fmt.Errorf("configuration JSON exceeds %d bytes", MaxConfigArchiveJSONBytes)
	}
	var body map[string]any
	if err := json.Unmarshal(raw, &body); err != nil {
		return nil, err
	}
	return body, nil
}

func ArchivePayloadBytes(payload map[string]any, options ...PayloadOptions) ([]byte, string, error) {
	allowPathRead := true
	if len(options) > 0 {
		allowPathRead = options[0].AllowPathRead
	}
	if encoded := strings.TrimSpace(configvalue.String(configvalue.FirstNonNil(payload["content_base64"], payload["contentBase64"]), "")); encoded != "" {
		if base64.StdEncoding.DecodedLen(len(encoded)) > MaxConfigArchiveBytes {
			return nil, "", fmt.Errorf("configuration archive exceeds %d bytes", MaxConfigArchiveBytes)
		}
		raw, err := base64.StdEncoding.DecodeString(encoded)
		return raw, DefaultConfigArchiveName, err
	}
	if content := configvalue.String(payload["content"], ""); strings.TrimSpace(content) != "" {
		if len(content) > MaxConfigArchiveJSONBytes {
			return nil, "", fmt.Errorf("configuration JSON exceeds %d bytes", MaxConfigArchiveJSONBytes)
		}
		return []byte(content), ConfigArchiveEntryName, nil
	}
	if targetPath := strings.TrimSpace(configvalue.String(configvalue.FirstNonNil(payload["path"], payload["target_path"], payload["targetPath"], payload["source_path"], payload["sourcePath"]), "")); targetPath != "" {
		if !allowPathRead || strings.HasPrefix(targetPath, "content://") {
			return nil, "", errors.New(i18n.Text("缺少配置压缩包内容或路径", "Missing configuration archive content or path"))
		}
		raw, err := readFileLimited(targetPath, MaxConfigArchiveBytes)
		return raw, filepath.Base(targetPath), err
	}
	return nil, "", errors.New(i18n.Text("缺少配置压缩包内容或路径", "Missing configuration archive content or path"))
}

func ParseWebDAVConfig(raw map[string]any) (WebDAVConfig, error) {
	cfg := WebDAVConfig{
		Enabled:        configvalue.Bool(raw["enabled"], false),
		Password:       configvalue.String(raw["password"], ""),
		RemotePath:     strings.TrimSpace(configvalue.String(configvalue.FirstNonNil(raw["remote_path"], raw["remotePath"]), DefaultConfigArchiveName)),
		ServerURL:      strings.TrimSpace(configvalue.String(configvalue.FirstNonNil(raw["server_url"], raw["serverUrl"], raw["url"]), "")),
		TimeoutSeconds: configvalue.Int(configvalue.FirstNonNil(raw["timeout_seconds"], raw["timeoutSeconds"]), DefaultWebDAVTimeoutSeconds),
		Username:       configvalue.String(raw["username"], ""),
	}
	if cfg.RemotePath == "" {
		cfg.RemotePath = DefaultConfigArchiveName
	}
	if cfg.TimeoutSeconds <= 0 {
		cfg.TimeoutSeconds = DefaultWebDAVTimeoutSeconds
	}
	if cfg.ServerURL == "" {
		return WebDAVConfig{}, errors.New(i18n.Text("缺少 WebDAV 地址", "Missing WebDAV server URL"))
	}
	if err := validateWebDAVRemotePath(cfg.RemotePath); err != nil {
		return WebDAVConfig{}, err
	}
	return cfg, nil
}

func WebDAVTargetURL(cfg WebDAVConfig) (string, error) {
	if err := validateWebDAVRemotePath(cfg.RemotePath); err != nil {
		return "", err
	}
	base, err := httpclient.ValidateEndpointURL(cfg.ServerURL, true)
	if err != nil {
		return "", fmt.Errorf("%s: %w", i18n.Text("WebDAV 地址无效", "Invalid WebDAV URL"), err)
	}
	if !strings.HasSuffix(base.Path, "/") {
		base.Path += "/"
	}
	remotePath := strings.TrimLeft(cfg.RemotePath, "/")
	base.Path = path.Join(base.Path, remotePath)
	if strings.HasSuffix(remotePath, "/") {
		base.Path += "/"
	}
	return base.String(), nil
}

// webDAVHTTPClient 固定直连：备份/恢复不是测速阶段，不跟随系统代理，也不读
// HTTP_PROXY 等环境代理变量。
func webDAVHTTPClient(timeout time.Duration) *http.Client {
	return httpclient.NewClient(httpclient.Options{
		BlockLinkLocal: true,
		DisableProxy:   true,
		Protocol:       httpclient.ProtocolTCP,
		Timeout:        timeout,
	})
}

func WebDAVRequest(ctx context.Context, cfg WebDAVConfig, method, targetURL string, body []byte, userAgent string) (int, []byte, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if strings.TrimSpace(userAgent) == "" {
		userAgent = "CFST-GUI"
	}
	parsedURL, err := httpclient.ValidateEndpointURL(targetURL, true)
	if err != nil {
		return 0, nil, fmt.Errorf("%s: %w", i18n.Text("WebDAV 地址无效", "Invalid WebDAV URL"), err)
	}
	timeout := time.Duration(cfg.TimeoutSeconds) * time.Second
	client := webDAVHTTPClient(timeout)
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, parsedURL.String(), reader)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	if body != nil {
		req.Header.Set("Content-Type", "application/zip")
	}
	if cfg.Username != "" || cfg.Password != "" {
		if cfg.Password != "" && utils.IsMaskedSecret(cfg.Password) {
			return 0, nil, errors.New(i18n.Text("WebDAV 密码为脱敏占位符，请重新输入完整凭据", "WebDAV password is a masked placeholder; please re-enter the full credential."))
		}
		req.SetBasicAuth(cfg.Username, cfg.Password)
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	if method == http.MethodGet && resp.StatusCode >= 200 && resp.StatusCode < 300 {
		raw, err := io.ReadAll(io.LimitReader(resp.Body, MaxConfigArchiveBytes+1))
		if err != nil {
			return resp.StatusCode, nil, err
		}
		if len(raw) > MaxConfigArchiveBytes {
			return resp.StatusCode, nil, fmt.Errorf("configuration archive exceeds %d bytes", MaxConfigArchiveBytes)
		}
		return resp.StatusCode, raw, nil
	}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, MaxWebDAVErrorBodyBytes))
	return resp.StatusCode, raw, nil
}

func WebDAVHTTPErrorMessage(prefix string, status int, body []byte) string {
	detail := strings.TrimSpace(string(body))
	if detail == "" {
		return fmt.Sprintf("%s：HTTP %d", prefix, status)
	}
	if len(detail) > 240 {
		runes := []rune(detail)
		if len(runes) > 240 {
			detail = string(runes[:240]) + "..."
		}
	}
	return fmt.Sprintf("%s：HTTP %d，%s", prefix, status, detail)
}

func SetWebDAVTimestamp(snapshot map[string]any, key string, value string) map[string]any {
	backup := configvalue.Map(snapshot["backup"])
	webdav := configvalue.Map(backup["webdav"])
	webdav[key] = value
	backup["webdav"] = webdav
	snapshot["backup"] = backup
	return snapshot
}

func SensitiveArchiveWarnings() []string {
	return []string{i18n.Text(
		"配置压缩包包含完整 DNS 平台（Cloudflare/Aliyun/DNSPod/DNSHE）、GitHub、通知（Telegram/Webhook/Email）与 WebDAV 凭据，请只保存到可信位置。",
		"The configuration archive contains full DNS provider (Cloudflare/Aliyun/DNSPod/DNSHE), GitHub, notification (Telegram/Webhook/Email), and WebDAV credentials; save it only to a trusted location.",
	)}
}

func validateWebDAVRemotePath(remotePath string) error {
	remotePath = strings.TrimSpace(remotePath)
	for _, r := range remotePath {
		if r < 0x20 || r == 0x7f {
			return errors.New(i18n.Text("WebDAV 远端路径不能包含控制字符", "WebDAV remote path cannot contain control characters"))
		}
	}
	parsed, err := url.Parse(remotePath)
	if err != nil {
		return fmt.Errorf("%s: %w", i18n.Text("WebDAV 远端路径无效", "Invalid WebDAV remote path"), err)
	}
	if parsed.Scheme != "" || parsed.Host != "" {
		return errors.New(i18n.Text("WebDAV 远端路径必须是相对路径，不能填写完整 URL", "WebDAV remote path must be a relative path, not a full URL"))
	}
	for _, segment := range strings.Split(strings.ReplaceAll(remotePath, "\\", "/"), "/") {
		if segment == ".." {
			return errors.New(i18n.Text("WebDAV 远端路径不能包含上级目录跳转", "WebDAV remote path cannot contain parent directory traversal"))
		}
	}
	return nil
}

func readArchiveJSONFile(file *zip.File) (map[string]any, error) {
	if file.UncompressedSize64 > MaxConfigArchiveJSONBytes {
		return nil, fmt.Errorf("configuration JSON exceeds %d bytes", MaxConfigArchiveJSONBytes)
	}
	reader, err := file.Open()
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	raw, err := io.ReadAll(io.LimitReader(reader, MaxConfigArchiveJSONBytes+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > MaxConfigArchiveJSONBytes {
		return nil, fmt.Errorf("configuration JSON exceeds %d bytes", MaxConfigArchiveJSONBytes)
	}
	return ParseConfigArchiveJSON(raw)
}

func readFileLimited(filePath string, limit int64) ([]byte, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	if info, err := file.Stat(); err != nil {
		return nil, err
	} else if info.Size() > limit {
		return nil, fmt.Errorf("configuration archive exceeds %d bytes", limit)
	}
	raw, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(raw)) > limit {
		return nil, fmt.Errorf("configuration archive exceeds %d bytes", limit)
	}
	return raw, nil
}
