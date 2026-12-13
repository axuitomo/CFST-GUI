package i18n

import (
	"fmt"
	"os"
	"strings"
	"sync"
)

const (
	ModeAuto   = "auto"
	LocaleZhCN = "zh-CN"
	LocaleEnUS = "en-US"
)

var state = struct {
	mu                   sync.RWMutex
	activeLocale         string
	languageMode         string
	systemAutoEnabled    bool
	systemLocaleOverride string
}{
	activeLocale: LocaleZhCN,
	languageMode: ModeAuto,
}

// NormalizeLanguageMode maps user-configured language strings to one of
// "auto", "zh-CN", or "en-US".
func NormalizeLanguageMode(raw string) string {
	cleaned := strings.ToLower(strings.TrimSpace(strings.ReplaceAll(raw, "_", "-")))
	switch {
	case cleaned == "" || cleaned == ModeAuto || cleaned == "system":
		return ModeAuto
	case strings.HasPrefix(cleaned, "zh"):
		return LocaleZhCN
	case strings.HasPrefix(cleaned, "en"):
		return LocaleEnUS
	default:
		return ModeAuto
	}
}

// NormalizeLocale maps an OS/browser locale tag to "zh-CN" or "en-US".
// Returns "" when the input is empty.
func NormalizeLocale(tag string) string {
	cleaned := strings.ToLower(strings.TrimSpace(strings.ReplaceAll(tag, "_", "-")))
	if cleaned == "" {
		return ""
	}
	if strings.HasPrefix(cleaned, "zh") {
		return LocaleZhCN
	}
	return LocaleEnUS
}

func envSystemLocale() string {
	for _, key := range []string{"LC_ALL", "LC_MESSAGES", "LANG", "LANGUAGE"} {
		val := strings.TrimSpace(os.Getenv(key))
		if val == "" || strings.EqualFold(val, "C") || strings.EqualFold(val, "POSIX") {
			continue
		}
		if idx := strings.IndexAny(val, ".:@"); idx > 0 {
			val = val[:idx]
		}
		if normalized := NormalizeLocale(val); normalized != "" {
			return normalized
		}
	}
	return ""
}

// DetectSystemLocale returns the resolved OS locale ("zh-CN" or "en-US").
func DetectSystemLocale() string {
	state.mu.RLock()
	override := state.systemLocaleOverride
	state.mu.RUnlock()
	if normalized := NormalizeLocale(override); normalized != "" {
		return normalized
	}
	if detected := detectOSSystemLocale(); detected != "" {
		return detected
	}
	return LocaleEnUS
}

// EnableSystemAutoDetection enables OS-language resolution when language mode is "auto".
// Application entrypoints (desktop, webui, mobile) call this at startup; unit tests leave it off
// unless explicitly testing auto-detection so default test assertions remain deterministic.
func EnableSystemAutoDetection() string {
	state.mu.Lock()
	state.systemAutoEnabled = true
	locale := resolveLocked(state.languageMode)
	state.activeLocale = locale
	state.mu.Unlock()
	return locale
}

// SetSystemLocaleOverride overrides the detected OS locale (for example from a WebView/Android host).
func SetSystemLocaleOverride(tag string) string {
	state.mu.Lock()
	state.systemLocaleOverride = strings.TrimSpace(tag)
	locale := resolveLocked(state.languageMode)
	state.activeLocale = locale
	state.mu.Unlock()
	return locale
}

// ApplyLanguageMode updates the active language mode ("auto" | "zh-CN" | "en-US")
// and returns the resolved active locale.
func ApplyLanguageMode(mode string) string {
	normalized := NormalizeLanguageMode(mode)
	state.mu.Lock()
	state.languageMode = normalized
	locale := resolveLocked(normalized)
	state.activeLocale = locale
	state.mu.Unlock()
	return locale
}

// ApplySnapshotLanguage extracts ui.language from a config snapshot and applies it.
func ApplySnapshotLanguage(snapshot map[string]any) string {
	if snapshot == nil {
		return ApplyLanguageMode(ModeAuto)
	}
	ui, ok := snapshot["ui"].(map[string]any)
	if !ok || ui == nil {
		return ApplyLanguageMode(ModeAuto)
	}
	raw, _ := ui["language"].(string)
	return ApplyLanguageMode(raw)
}

func resolveLocked(mode string) string {
	switch NormalizeLanguageMode(mode) {
	case LocaleZhCN:
		return LocaleZhCN
	case LocaleEnUS:
		return LocaleEnUS
	default:
		if !state.systemAutoEnabled {
			return LocaleZhCN
		}
		if normalized := NormalizeLocale(state.systemLocaleOverride); normalized != "" {
			return normalized
		}
		if detected := detectOSSystemLocale(); detected != "" {
			return detected
		}
		return LocaleEnUS
	}
}

// ActiveLocale returns the active backend locale ("zh-CN" or "en-US").
func ActiveLocale() string {
	state.mu.RLock()
	locale := state.activeLocale
	state.mu.RUnlock()
	if locale == "" {
		return LocaleZhCN
	}
	return locale
}

// LanguageMode returns the currently configured mode ("auto", "zh-CN", or "en-US").
func LanguageMode() string {
	state.mu.RLock()
	mode := state.languageMode
	state.mu.RUnlock()
	if mode == "" {
		return ModeAuto
	}
	return mode
}

// IsEnglish reports whether the active backend locale is English.
func IsEnglish() bool {
	return ActiveLocale() == LocaleEnUS
}

// Text returns en when ActiveLocale is "en-US", otherwise zh.
func Text(zh, en string) string {
	if IsEnglish() {
		return en
	}
	return zh
}

// Textf formats the localized template selected by ActiveLocale.
func Textf(zh, en string, args ...any) string {
	return fmt.Sprintf(Text(zh, en), args...)
}

// SetLocaleForTest temporarily forces the active locale and returns a restore callback.
func SetLocaleForTest(locale string) func() {
	state.mu.Lock()
	prevLocale := state.activeLocale
	prevMode := state.languageMode
	prevAuto := state.systemAutoEnabled
	prevOverride := state.systemLocaleOverride
	normalized := NormalizeLocale(locale)
	if normalized == "" {
		normalized = LocaleZhCN
	}
	state.activeLocale = normalized
	state.languageMode = normalized
	state.mu.Unlock()
	return func() {
		state.mu.Lock()
		state.activeLocale = prevLocale
		state.languageMode = prevMode
		state.systemAutoEnabled = prevAuto
		state.systemLocaleOverride = prevOverride
		state.mu.Unlock()
	}
}
