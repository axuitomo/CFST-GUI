package sources

import (
	"errors"
	"strings"

	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/probecore"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/httpclient"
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
	schemePart, _, hasScheme := strings.Cut(value, "://")
	if hasScheme && !strings.EqualFold(schemePart, "http") && !strings.EqualFold(schemePart, "https") {
		return "", errors.New(i18n.Textf("远程 URL 仅支持 http/https：%s", "Remote URL only supports http/https: %s", schemePart))
	}
	parsed, err := httpclient.ValidateEndpointURL(value, true)
	if err != nil {
		return "", err
	}
	return parsed.String(), nil
}
