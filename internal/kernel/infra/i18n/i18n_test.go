package i18n

import "testing"

func TestNormalizeLanguageMode(t *testing.T) {
	cases := []struct {
		input string
		want  string
	}{
		{"", ModeAuto},
		{"auto", ModeAuto},
		{"AUTO", ModeAuto},
		{"system", ModeAuto},
		{"zh", LocaleZhCN},
		{"zh-CN", LocaleZhCN},
		{"zh_CN", LocaleZhCN},
		{"zh-Hans", LocaleZhCN},
		{"zh-TW", LocaleZhCN},
		{"en", LocaleEnUS},
		{"en-US", LocaleEnUS},
		{"en_GB", LocaleEnUS},
		{"fr-FR", ModeAuto},
	}
	for _, tc := range cases {
		if got := NormalizeLanguageMode(tc.input); got != tc.want {
			t.Fatalf("NormalizeLanguageMode(%q) = %q, want %q", tc.input, got, tc.want)
		}
	}
}

func TestNormalizeLocale(t *testing.T) {
	cases := []struct {
		input string
		want  string
	}{
		{"", ""},
		{"zh", LocaleZhCN},
		{"zh-CN", LocaleZhCN},
		{"zh_TW", LocaleZhCN},
		{"en-US", LocaleEnUS},
		{"ja-JP", LocaleEnUS},
	}
	for _, tc := range cases {
		if got := NormalizeLocale(tc.input); got != tc.want {
			t.Fatalf("NormalizeLocale(%q) = %q, want %q", tc.input, got, tc.want)
		}
	}
}

func TestAutoAndManualLanguageResolution(t *testing.T) {
	restore := SetLocaleForTest(LocaleZhCN)
	defer restore()

	EnableSystemAutoDetection()
	SetSystemLocaleOverride("en-US")
	if got := ApplyLanguageMode(ModeAuto); got != LocaleEnUS {
		t.Fatalf("auto with en-US override = %q, want %q", got, LocaleEnUS)
	}
	if !IsEnglish() || Text("中文", "English") != "English" {
		t.Fatalf("expected English text when active locale is %q", ActiveLocale())
	}

	if got := ApplyLanguageMode(LocaleZhCN); got != LocaleZhCN {
		t.Fatalf("manual zh-CN = %q, want %q", got, LocaleZhCN)
	}
	if IsEnglish() || Text("中文", "English") != "中文" {
		t.Fatalf("expected Chinese text when active locale is %q", ActiveLocale())
	}

	SetSystemLocaleOverride("zh-TW")
	if got := ApplySnapshotLanguage(map[string]any{"ui": map[string]any{"language": "auto"}}); got != LocaleZhCN {
		t.Fatalf("auto with zh-TW override = %q, want %q", got, LocaleZhCN)
	}

	SetSystemLocaleOverride("ja-JP")
	if got := ApplySnapshotLanguage(map[string]any{"ui": map[string]any{"language": "auto"}}); got != LocaleEnUS {
		t.Fatalf("auto with ja-JP override = %q, want %q", got, LocaleEnUS)
	}
}
