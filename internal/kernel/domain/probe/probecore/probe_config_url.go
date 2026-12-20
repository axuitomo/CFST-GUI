package probecore

import (
	"net/url"
	"runtime"
	"strings"

	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/httpclient"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
)

func ResolveDownloadHTTPProtocol(value string) (string, []string) {
	return ResolveDownloadHTTPProtocolForPlatform(value, runtime.GOOS, runtime.GOARCH)
}

func ResolveDownloadHTTPProtocolForPlatform(value, goos, goarch string) (string, []string) {
	warnings := make([]string, 0, 2)
	raw := strings.TrimSpace(value)
	normalized := httpclient.NormalizeProtocol(raw, "")
	if raw == "" {
		normalized = httpclient.ProtocolAuto
	} else if normalized == "" {
		warnings = append(warnings, i18n.Textf("未知下载 HTTP 协议 %q，已改为 auto。", "Unknown download HTTP protocol %q; changed to auto.", value))
		normalized = httpclient.ProtocolAuto
	}
	if normalized == httpclient.ProtocolAuto {
		if fallbackProtocol := platformDownloadAutoFallback(goos, goarch); fallbackProtocol != "" {
			warnings = append(warnings, i18n.Textf(
				"当前平台 %s/%s 默认将下载 HTTP 协议 auto 调整为 %s，以避免 H3/UDP 异常。",
				"Platform %s/%s defaults download HTTP protocol auto to %s to avoid H3/UDP issues.",
				goos, goarch, fallbackProtocol,
			))
			normalized = fallbackProtocol
		}
	}
	return string(normalized), warnings
}

func platformDownloadAutoFallback(goos, goarch string) httpclient.Protocol {
	switch strings.ToLower(strings.TrimSpace(goos)) {
	case "android":
		return httpclient.ProtocolTCP
	case "linux":
		switch strings.ToLower(strings.TrimSpace(goarch)) {
		case "arm", "arm64":
			return httpclient.ProtocolTCP
		}
	}
	return ""
}

// CleartextDownloadURLWarning 提醒 Android 上的明文测速地址。Android 的明文策略只作用于
// Java/WebView 网络栈，测速引擎走原生 socket 不受拦截，所以这里只建议换 https，不改写 URL。
func CleartextDownloadURLWarning(goos, rawURL string) string {
	if !strings.EqualFold(strings.TrimSpace(goos), "android") {
		return ""
	}
	parsed, err := url.Parse(NormalizeProbeURLInput(rawURL))
	if err != nil || !strings.EqualFold(parsed.Scheme, "http") {
		return ""
	}
	return i18n.Text(
		"Android 建议文件测速使用 https:// 地址：明文 HTTP 不受平台策略拦截，但容易被中间网络劫持或改写。",
		"Android recommends https:// for file speed tests: cleartext HTTP is not blocked by platform policy, but is susceptible to interception or tampering.",
	)
}

func DeriveTraceURL(rawURL string) (string, bool) {
	parsed, err := url.Parse(NormalizeProbeURLInput(rawURL))
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return "", false
	}
	parsed.Path = "/cdn-cgi/trace"
	parsed.RawPath = ""
	parsed.RawQuery = ""
	parsed.Fragment = ""
	return parsed.String(), true
}

func IsValidProbeURL(rawURL string) bool {
	parsed, err := url.Parse(NormalizeProbeURLInput(rawURL))
	return err == nil && parsed.Scheme != "" && parsed.Host != ""
}

func IsTraceProbeURL(rawURL string) bool {
	parsed, err := url.Parse(NormalizeProbeURLInput(rawURL))
	if err != nil {
		return false
	}
	return strings.EqualFold(strings.TrimRight(parsed.EscapedPath(), "/"), "/cdn-cgi/trace")
}

func DefaultFileTestURLs() []string {
	return []string{DefaultFileTestURL, DefaultBackupFileTestURL, DefaultSecondaryBackupFileTestURL}
}

func isDefaultFileTestURL(rawURL string) bool {
	for _, entry := range DefaultFileTestURLs() {
		if rawURL == entry {
			return true
		}
	}
	return false
}

func normalizeFileTestURLList(primaryURL string, rawURLs []string) ([]string, []string) {
	capacity := max(len(rawURLs), 3)
	cleaned := make([]string, 0, capacity)
	invalid := make([]string, 0)
	seen := make(map[string]struct{}, capacity)
	addValid := func(raw string, recordInvalid bool) {
		candidate := NormalizeProbeURLInput(raw)
		if candidate == "" {
			return
		}
		if isLegacyDefaultFileTestURL(candidate) {
			candidate = DefaultFileTestURL
		}
		if !IsValidProbeURL(candidate) {
			if recordInvalid {
				invalid = append(invalid, candidate)
			}
			return
		}
		if _, exists := seen[candidate]; exists {
			return
		}
		seen[candidate] = struct{}{}
		cleaned = append(cleaned, candidate)
	}
	for _, entry := range rawURLs {
		addValid(entry, true)
	}
	if len(cleaned) == 0 {
		if primaryURL == "" || isDefaultFileTestURL(primaryURL) {
			for _, entry := range DefaultFileTestURLs() {
				addValid(entry, false)
			}
		} else {
			addValid(primaryURL, false)
		}
	}
	if primaryURL != "" && IsValidProbeURL(primaryURL) {
		reordered := make([]string, 0, len(cleaned))
		reordered = append(reordered, primaryURL)
		for _, entry := range cleaned {
			if entry != primaryURL {
				reordered = append(reordered, entry)
			}
		}
		cleaned = reordered
	}
	return cleaned, invalid
}

func NormalizeProbeURLInput(rawURL string) string {
	value := strings.TrimSpace(rawURL)
	for strings.Contains(value, `\/`) {
		value = strings.ReplaceAll(value, `\/`, `/`)
	}
	return value
}

// isLegacyDefaultFileTestURL 判断是否历史版本内置的默认测速地址；
// 命中说明用户没自定义过，按未配置处理，跟随当前默认值。
func isLegacyDefaultFileTestURL(rawURL string) bool {
	switch NormalizeProbeURLInput(rawURL) {
	case "https://speedtest.xyz9923.dpdns.org/500m",
		"https://speed.cloudflare.com/__down?bytes=25000000":
		return true
	}
	return false
}

// NormalizeECHDomain 校验 ECH 自动获取用的裸域名：去掉首尾空白和结尾的点，
// 只保留主机名字符；带协议、端口、路径或空格的值返回空串。
func NormalizeECHDomain(value string) string {
	domain := strings.TrimSuffix(strings.TrimSpace(value), ".")
	if domain == "" || len(domain) > 253 {
		return ""
	}
	for _, char := range domain {
		switch {
		case char >= 'a' && char <= 'z', char >= 'A' && char <= 'Z', char >= '0' && char <= '9', char == '-', char == '.', char == '_':
		default:
			return ""
		}
	}
	return domain
}
