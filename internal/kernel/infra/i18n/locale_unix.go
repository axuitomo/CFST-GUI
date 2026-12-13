//go:build !windows

package i18n

import (
	"os/exec"
	"runtime"
	"strings"
)

func detectOSSystemLocale() string {
	if detected := envSystemLocale(); detected != "" {
		return detected
	}
	if runtime.GOOS == "darwin" {
		if out, err := exec.Command("defaults", "read", "-g", "AppleLocale").Output(); err == nil {
			if normalized := NormalizeLocale(strings.TrimSpace(string(out))); normalized != "" {
				return normalized
			}
		}
	}
	return ""
}
