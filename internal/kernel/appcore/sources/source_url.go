package sources

import (
	"errors"
	"net/url"
	"strings"

	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/probecore"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
)

func NormalizeSourceURLInput(rawURL string) (string, error) {
	value := probecore.NormalizeProbeURLInput(rawURL)
	if value == "" {
		return "", errors.New(i18n.Text("缺少远程 URL", "Missing remote URL"))
	}
	if strings.HasPrefix(value, "//") {
		value = "https:" + value
	} else if !strings.Contains(value, "://") {
		value = "https://" + value
	}
	parsed, err := url.Parse(value)
	if err != nil {
		return "", err
	}
	if parsed.Scheme == "" || parsed.Host == "" {
		return "", errors.New(i18n.Text("远程 URL 必须包含有效主机", "Remote URL must include a valid host"))
	}
	if !strings.EqualFold(parsed.Scheme, "http") && !strings.EqualFold(parsed.Scheme, "https") {
		return "", errors.New(i18n.Textf("远程 URL 仅支持 http/https：%s", "Remote URL only supports http/https: %s", parsed.Scheme))
	}
	parsed.Scheme = strings.ToLower(parsed.Scheme)
	return parsed.String(), nil
}
