package desktop

import (
	"testing"
	"time"
)

func TestResolveStartupBackgroundColour(t *testing.T) {
	noon := time.Date(2026, 12, 30, 12, 0, 0, 0, time.Local)
	night := time.Date(2026, 12, 30, 22, 0, 0, 0, time.Local)

	cases := []struct {
		name       string
		snapshot   map[string]any
		systemDark bool
		now        time.Time
		wantDark   bool
	}{
		{name: "explicit light overrides night and system dark", snapshot: map[string]any{"ui": map[string]any{"theme_mode": "light"}}, systemDark: true, now: night, wantDark: false},
		{name: "explicit dark overrides noon and system light", snapshot: map[string]any{"ui": map[string]any{"theme_mode": "dark"}}, systemDark: false, now: noon, wantDark: true},
		{name: "auto_system_time follows dark", snapshot: map[string]any{"ui": map[string]any{"theme_mode": "auto_system_time"}}, systemDark: true, now: noon, wantDark: true},
		{name: "auto_system_time follows light", snapshot: map[string]any{"ui": map[string]any{"theme_mode": "auto_system_time"}}, systemDark: false, now: night, wantDark: false},
		{name: "default auto_time light at noon", snapshot: nil, systemDark: true, now: noon, wantDark: false},
		{name: "default auto_time dark at night", snapshot: nil, systemDark: false, now: night, wantDark: true},
		{name: "custom auto_time inverted window", snapshot: map[string]any{"ui": map[string]any{"theme_mode": "auto_time", "theme_light_start": "20:00", "theme_dark_start": "08:00"}}, now: noon, wantDark: true},
		{name: "invalid clock falls back to defaults", snapshot: map[string]any{"ui": map[string]any{"theme_mode": "auto_time", "theme_light_start": "25:99", "theme_dark_start": "bad"}}, now: night, wantDark: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := resolveStartupBackgroundColour(tc.snapshot, tc.systemDark, tc.now)
			want := startupLightBackground
			if tc.wantDark {
				want = startupDarkBackground
			}
			if got != want {
				t.Fatalf("resolveStartupBackgroundColour() = %v, want %v", got, want)
			}
		})
	}
}
