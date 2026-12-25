package appcore

import (
	"encoding/json"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/contracts"
)

func TestServiceInvokeRoutesSharedCommandsAndRejectsInvalidPayload(t *testing.T) {
	service := newTaskServiceForTest(t)
	if _, ok, _ := service.runtime.Start("invoke-task"); !ok {
		t.Fatal("start invoke task")
	}
	result := service.Invoke("probe.pause", `{"task_id":"invoke-task"}`)
	if !result.OK || result.Code != "PROBE_PAUSE_REQUESTED" {
		t.Fatalf("pause result = %#v", result)
	}
	invalid := service.Invoke("task.get", `{`)
	if invalid.OK || invalid.Code != "COMMAND_PAYLOAD_INVALID" {
		t.Fatalf("invalid result = %#v", invalid)
	}
	unknown := service.Invoke("platform.window.show", `{`)
	if unknown.OK || unknown.Code != "COMMAND_UNKNOWN" {
		t.Fatalf("unknown result = %#v", unknown)
	}
}

func TestServiceTryInvokeLeavesPlatformCommandsForAdapters(t *testing.T) {
	service := newTaskServiceForTest(t)
	if result, handled := service.TryInvoke("platform.window.show", `{`); handled || result.Code != "" {
		t.Fatalf("TryInvoke = %#v, %v", result, handled)
	}
}

func TestServiceTryInvokeOwnsConfigCommands(t *testing.T) {
	var savedHookSnapshot map[string]any
	service := NewService(ServiceOptions{
		ArchiveStorageState: func() any { return map[string]any{"backend": "test"} },
		ConfigSavedHook:     func(snapshot map[string]any) { savedHookSnapshot = snapshot },
		Storage: StorageLayout{
			Root:               t.TempDir(),
			ConfigFileName:     "config.json",
			DraftFileName:      "draft.json",
			SourceProfilesFile: "source-profiles.json",
		},
		ConfigPolicy: ConfigPolicy{
			DefaultSnapshot: func() map[string]any { return map[string]any{"probe": map[string]any{"tcp_port": 443}} },
		},
	})

	loaded, handled := service.TryInvoke("config.load", `{}`)
	if !handled || !loaded.OK || loaded.Code != "CONFIG_READY" {
		t.Fatalf("config.load = %#v, handled=%v", loaded, handled)
	}
	snapshot := mapValue(mapValue(loaded.Data)["config_snapshot"])
	if _, ok := snapshot["probe"]; !ok {
		t.Fatalf("config.load snapshot = %#v, want default probe", snapshot)
	}
	if mapValue(mapValue(loaded.Data)["storage"])["backend"] != "test" {
		t.Fatalf("config.load storage = %#v", mapValue(loaded.Data)["storage"])
	}

	if _, err := service.SaveDraft(snapshot); err != nil {
		t.Fatalf("SaveDraft: %v", err)
	}
	saved, handled := service.TryInvoke("config.save", encodeTestJSON(map[string]any{"config_snapshot": snapshot}))
	if !handled || !saved.OK || saved.Code != "CONFIG_SAVE_OK" {
		t.Fatalf("config.save = %#v, handled=%v", saved, handled)
	}
	if status := mapValue(mapValue(saved.Data)["draft_status"]); boolValue(status["exists"], true) {
		t.Fatalf("config.save draft status = %#v, want discarded", status)
	}
	data := mapValue(saved.Data)
	if mapValue(data["storage"])["backend"] != "test" || data["scheduler_status"] == nil {
		t.Fatalf("config.save data = %#v", data)
	}
	if intValue(mapValue(savedHookSnapshot["probe"])["tcp_port"], 0) != 443 {
		t.Fatalf("config saved hook snapshot = %#v", savedHookSnapshot)
	}

	masked := service.Invoke("config.save", encodeTestJSON(map[string]any{
		"config_snapshot": map[string]any{
			"dns_providers": []any{map[string]any{"provider": "cloudflare", "api_token": "******"}},
		},
	}))
	if masked.OK || masked.Code != "CONFIG_INVALID" {
		t.Fatalf("config.save masked secret = %#v, want CONFIG_INVALID", masked)
	}

	maskedExportGitHub := service.Invoke("config.save", encodeTestJSON(map[string]any{
		"config_snapshot": map[string]any{
			"export": map[string]any{"github": map[string]any{"token": "ghp_***"}},
		},
	}))
	if maskedExportGitHub.OK || maskedExportGitHub.Code != "CONFIG_INVALID" {
		t.Fatalf("config.save masked export.github.token = %#v, want CONFIG_INVALID", maskedExportGitHub)
	}

	maskedWebDAVBackup := service.Invoke("webdav.backup", encodeTestJSON(map[string]any{
		"config_snapshot": map[string]any{
			"backup": map[string]any{"webdav": map[string]any{"enabled": true, "server_url": "https://example.com/dav", "username": "u", "password": "pw"}},
			"github": map[string]any{"token": "ghp_***"},
		},
	}))
	if maskedWebDAVBackup.OK || maskedWebDAVBackup.Code != "CONFIG_INVALID" {
		t.Fatalf("webdav.backup masked secret = %#v, want CONFIG_INVALID", maskedWebDAVBackup)
	}
}

func TestPersistGitHubLastExportAtPreservesSavedAtAndSkipsMissingConfig(t *testing.T) {
	now := time.Date(2026, 4, 1, 9, 0, 0, 0, time.UTC)
	service := NewService(ServiceOptions{
		Clock:   func() time.Time { return now },
		Storage: StorageLayout{Root: t.TempDir(), ConfigFileName: "config.json", DraftFileName: "draft.json"},
		ConfigPolicy: ConfigPolicy{
			DefaultSnapshot:  func() map[string]any { return map[string]any{} },
			SanitizeSnapshot: func(snapshot map[string]any) map[string]any { return snapshot },
		},
	})
	if err := service.persistGitHubLastExportAt("2026-04-01T09:05:00Z"); err != nil {
		t.Fatalf("missing config persistGitHubLastExportAt() error = %v", err)
	}
	if _, err := os.Stat(service.StorageLayout().ConfigPath()); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected missing config.json to stay uncreated, err=%v", err)
	}
	if _, err := service.SaveConfig(map[string]any{"github": map[string]any{}, "export": map[string]any{"github": map[string]any{}}}); err != nil {
		t.Fatal(err)
	}
	now = now.Add(time.Minute)
	if _, err := service.SaveDraft(map[string]any{"github": map[string]any{}}); err != nil {
		t.Fatal(err)
	}
	now = now.Add(time.Minute)
	const exportedAt = "2026-04-01T09:02:00Z"
	if err := service.persistGitHubLastExportAt(exportedAt); err != nil {
		t.Fatalf("persistGitHubLastExportAt() error = %v", err)
	}
	if status := service.DraftStatus(); !status.IsNewerThanSaved {
		t.Fatalf("persistGitHubLastExportAt must not advance saved_at past draft: %#v", status)
	}
	loaded, err := service.LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if got := stringValue(mapValue(loaded.Snapshot["github"])["last_export_at"], ""); got != exportedAt {
		t.Fatalf("github.last_export_at = %q, want %q", got, exportedAt)
	}
	if got := stringValue(mapValue(mapValue(loaded.Snapshot["export"])["github"])["last_export_at"], ""); got != exportedAt {
		t.Fatalf("export.github.last_export_at = %q, want %q", got, exportedAt)
	}
}

func encodeTestJSON(value any) string {
	raw, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	return string(raw)
}

func TestServiceTryInvokeOwnsTaskResultsCommand(t *testing.T) {
	service := newTaskServiceForTest(t)
	speed := 12.5
	if err := service.taskStore.WriteResults("invoke-results", []contracts.ProbeResultRow{{
		Address:      "1.1.1.1",
		DownloadMbps: &speed,
		ExportStatus: "exported",
		StageStatus:  "completed",
	}}); err != nil {
		t.Fatalf("WriteResults: %v", err)
	}
	result, handled := service.TryInvoke("task.results", encodeTestJSON(map[string]any{
		"task_id": "invoke-results",
		"filter":  "exported",
	}))
	if !handled || !result.OK || result.Code != "RESULT_FILE_LISTED" {
		t.Fatalf("task.results = %#v, handled=%v", result, handled)
	}
	data := mapValue(result.Data)
	if intValue(data["count"], 0) != 1 || len(data["results"].([]contracts.ProbeResultRow)) != 1 || data["source_kind"] != "persisted" {
		t.Fatalf("task.results data = %#v", data)
	}
}
