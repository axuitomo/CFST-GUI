package desktop

import (
	"strconv"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

const (
	defaultThemeLightStartMinutes = 7 * 60
	defaultThemeDarkStartMinutes  = 19 * 60
)

var (
	startupLightBackground = application.NewRGB(245, 247, 252) // #F5F7FC
	startupDarkBackground  = application.NewRGB(9, 9, 11)      // #09090B
)

func resolveStartupBackgroundColour(snapshot map[string]any, systemDark bool, now time.Time) application.RGBA {
	if resolveStartupDarkMode(snapshot, systemDark, now) {
		return startupDarkBackground
	}
	return startupLightBackground
}

// 与 packages/frontend/src/composables/useTheme.ts 及 index.html 首帧判定口径保持一致。
func resolveStartupDarkMode(snapshot map[string]any, systemDark bool, now time.Time) bool {
	var ui map[string]any
	if snapshot != nil {
		ui, _ = snapshot["ui"].(map[string]any)
	}
	mode, _ := ui["theme_mode"].(string)
	switch strings.TrimSpace(mode) {
	case "light":
		return false
	case "dark":
		return true
	case "auto_system_time":
		return systemDark
	default:
		lightStartRaw, _ := ui["theme_light_start"].(string)
		darkStartRaw, _ := ui["theme_dark_start"].(string)
		lightStart := parseClockMinutes(lightStartRaw, defaultThemeLightStartMinutes)
		darkStart := parseClockMinutes(darkStartRaw, defaultThemeDarkStartMinutes)
		current := now.Hour()*60 + now.Minute()
		if lightStart <= darkStart {
			return current >= darkStart || current < lightStart
		}
		return current >= darkStart && current < lightStart
	}
}

func parseClockMinutes(raw string, fallback int) int {
	hourRaw, minuteRaw, ok := strings.Cut(strings.TrimSpace(raw), ":")
	if !ok {
		return fallback
	}
	hour, err := strconv.Atoi(hourRaw)
	if err != nil || hour < 0 || hour > 23 {
		return fallback
	}
	minute, err := strconv.Atoi(minuteRaw)
	if err != nil || minute < 0 || minute > 59 {
		return fallback
	}
	return hour*60 + minute
}
