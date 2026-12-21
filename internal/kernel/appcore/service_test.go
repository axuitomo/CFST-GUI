package appcore

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/contracts"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/jsoncompat"
)

func TestWriteConfigSnapshotV2BacksUpLegacyOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "desktop-config.json")
	legacy := []byte(`{"schema_version":"cfst-gui-wails-v1","config_snapshot":{"probe":{"tcp_port":443}}}`)
	if err := os.WriteFile(path, legacy, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := WriteConfigSnapshotV2(path, map[string]any{"probe": map[string]any{"tcp_port": 8443}}, func(value map[string]any) map[string]any { return value }); err != nil {
		t.Fatal(err)
	}
	backup, err := os.ReadFile(path + ".v1.bak")
	if err != nil || string(backup) != string(legacy) {
		t.Fatalf("backup = %q, %v", backup, err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var envelope map[string]any
	if err := json.Unmarshal(raw, &envelope); err != nil {
		t.Fatal(err)
	}
	if envelope["schema_version"] != contracts.ConfigSchemaVersion {
		t.Fatalf("schema_version = %#v", envelope["schema_version"])
	}
}

func TestServiceConfigRepositoryReadsLegacyAndWritesV2(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "desktop-config.json")
	if err := os.WriteFile(path, []byte(`{"probe":{"tcp_port":2053}} trailing`), 0o600); err != nil {
		t.Fatal(err)
	}
	service := NewService(ServiceOptions{
		Storage: StorageLayout{Root: root, ConfigFileName: "desktop-config.json"},
		ConfigPolicy: ConfigPolicy{
			DefaultSnapshot:  func() map[string]any { return map[string]any{"probe": map[string]any{"tcp_port": 443}} },
			SanitizeSnapshot: func(snapshot map[string]any) map[string]any { return snapshot },
		},
	})
	loaded, err := service.LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if !loaded.Existed || !loaded.CompatInfo.IgnoredTrailingContent {
		t.Fatalf("LoadConfig = %#v", loaded)
	}
	if _, err := service.SaveConfig(loaded.Snapshot); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path + ".v1.bak"); err != nil {
		t.Fatalf("legacy backup: %v", err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var envelope map[string]any
	if _, err := jsoncompat.UnmarshalJSONCompat(raw, &envelope); err != nil {
		t.Fatal(err)
	}
	if envelope["schema_version"] != contracts.ConfigSchemaVersion {
		t.Fatalf("schema_version = %v", envelope["schema_version"])
	}
}

func TestNewCommandResultUsesSharedSchemaAndDedupesWarnings(t *testing.T) {
	result := NewCommandResult("READY", nil, "ready", true, nil, []string{"a", "a", "b"})
	if result.SchemaVersion != CommandSchemaVersion {
		t.Fatalf("schema = %q, want %q", result.SchemaVersion, CommandSchemaVersion)
	}
	if len(result.Warnings) != 2 || result.Warnings[0] != "a" || result.Warnings[1] != "b" {
		t.Fatalf("warnings = %#v", result.Warnings)
	}
}

func TestServiceEmitFillsSharedEventEnvelope(t *testing.T) {
	now := time.Date(2026, time.August, 8, 10, 30, 0, 0, time.UTC)
	var received ProbeEvent
	service := NewService(ServiceOptions{
		Clock: func() time.Time { return now },
		EventSink: EventSinkFunc(func(_ context.Context, event ProbeEvent) {
			received = event
		}),
	})
	service.Emit(context.Background(), ProbeEvent{Event: "probe.progress", TaskID: "task-1"})
	if received.SchemaVersion != EventSchemaVersion || received.TS != now.Format(time.RFC3339) {
		t.Fatalf("event = %#v", received)
	}
}

func TestServiceSequencesEventsPerTaskAndLocksTerminalLifecycle(t *testing.T) {
	service := NewService(ServiceOptions{Storage: StorageLayout{Root: t.TempDir()}})
	events := make([]ProbeEvent, 0, 4)
	service.SetEventSink(EventSinkFunc(func(_ context.Context, event ProbeEvent) {
		events = append(events, event)
	}))
	for _, event := range []ProbeEvent{
		{Event: "probe.progress", TaskID: "task-a"},
		{Event: "probe.progress", TaskID: "task-b"},
		{Event: "probe.cancelled", TaskID: "task-a"},
		{Event: "probe.failed", TaskID: "task-a"},
	} {
		if err := service.PublishProbeEvent(context.Background(), event); err != nil {
			t.Fatal(err)
		}
	}
	if len(events) != 3 {
		t.Fatalf("events = %#v, want duplicate terminal suppressed", events)
	}
	if events[0].Seq != 1 || events[1].Seq != 1 || events[2].Seq != 2 {
		t.Fatalf("per-task sequences = %#v", events)
	}
	snapshot, ok, err := service.LoadTaskSnapshot("task-a")
	if err != nil || !ok || snapshot.Status != "cancelled" {
		t.Fatalf("terminal snapshot = %#v, %v, %v", snapshot, ok, err)
	}
}

func TestStorageLayoutKeepsPlatformConfigName(t *testing.T) {
	layout := StorageLayout{
		Root:               filepath.Join("root", "app"),
		ConfigFileName:     "mobile-config.json",
		DraftFileName:      "draft.json",
		SchedulerFileName:  "scheduler-status.json",
		SourceProfilesFile: "source-profiles.json",
	}
	if got, want := layout.ConfigPath(), filepath.Join("root", "app", "mobile-config.json"); got != want {
		t.Fatalf("ConfigPath() = %q, want %q", got, want)
	}
	if got, want := layout.TasksRoot(), filepath.Join("root", "app", "tasks"); got != want {
		t.Fatalf("TasksRoot() = %q, want %q", got, want)
	}
}

func TestServicesOwnIndependentDebugLoggers(t *testing.T) {
	first := NewService(ServiceOptions{})
	second := NewService(ServiceOptions{})
	if first.DebugLogger() == nil || second.DebugLogger() == nil || first.DebugLogger() == second.DebugLogger() {
		t.Fatalf("service debug loggers are not isolated: %p %p", first.DebugLogger(), second.DebugLogger())
	}
}

func TestServiceDraftCommandsUseSharedSchemaAndInjectedClock(t *testing.T) {
	root := t.TempDir()
	now := time.Date(2026, time.August, 8, 10, 30, 0, 0, time.UTC)
	service := NewService(ServiceOptions{
		Clock: func() time.Time { return now },
		Storage: StorageLayout{
			Root:           root,
			ConfigFileName: "config.json",
			DraftFileName:  "draft.json",
		},
		ConfigPolicy: ConfigPolicy{
			DefaultSnapshot:  func() map[string]any { return map[string]any{"probe": map[string]any{"tcp_port": 443}} },
			SanitizeSnapshot: func(snapshot map[string]any) map[string]any { return snapshot },
		},
	})

	saved := service.Invoke("draft.save", `{"config_snapshot":{"probe":{"tcp_port":8443}}}`)
	if !saved.OK || saved.Code != "DRAFT_SAVE_OK" {
		t.Fatalf("draft.save = %#v", saved)
	}
	status, ok := saved.Data.(map[string]any)
	if !ok || status["saved_at"] != now.Format(time.RFC3339) {
		t.Fatalf("draft status = %#v", saved.Data)
	}
	if saved.SchemaVersion != CommandSchemaVersion {
		t.Fatalf("schema = %q", saved.SchemaVersion)
	}

	loaded := service.Invoke("draft.load", `{}`)
	if !loaded.OK || loaded.Code != "DRAFT_READY" {
		t.Fatalf("draft.load = %#v", loaded)
	}

	discarded := service.Invoke("draft.discard", `{}`)
	if !discarded.OK || discarded.Code != "DRAFT_DISCARDED" {
		t.Fatalf("draft.discard = %#v", discarded)
	}
	status = discarded.Data.(map[string]any)
	if status["exists"] != false {
		t.Fatalf("discarded status = %#v", status)
	}
}

func TestConfigLoadReusesLoadedSnapshotAndSkipsWriteProbe(t *testing.T) {
	root := t.TempDir()
	savedAt := time.Date(2026, time.August, 8, 10, 0, 0, 0, time.UTC)
	draftAt := savedAt.Add(2 * time.Minute)
	configJSON := `{"schema_version":"cfst-gui-config-v2","saved_at":"` + savedAt.Format(time.RFC3339) + `","config_snapshot":{"probe":{"tcp_port":443}}}`
	draftJSON := `{"schema_version":"cfst-gui-config-v2","saved_at":"` + draftAt.Format(time.RFC3339) + `","config_snapshot":{"probe":{"tcp_port":8443}}}`
	if err := os.WriteFile(filepath.Join(root, "desktop-config.json"), []byte(configJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "desktop-draft.json"), []byte(draftJSON), 0o600); err != nil {
		t.Fatal(err)
	}

	sanitizeCalls := 0
	probeCalls := 0
	noProbeCalls := 0
	service := NewService(ServiceOptions{
		Clock: func() time.Time { return draftAt },
		Storage: StorageLayout{
			Root:               root,
			ConfigFileName:     "desktop-config.json",
			DraftFileName:      "desktop-draft.json",
			SourceProfilesFile: "source-profiles.json",
		},
		ArchiveStorageState: func() any {
			probeCalls++
			return map[string]any{"probed": true}
		},
		ArchiveStorageStateNoProbe: func() any {
			noProbeCalls++
			return map[string]any{"probed": false}
		},
		ConfigPolicy: ConfigPolicy{
			DefaultSnapshot: func() map[string]any { return map[string]any{} },
			SanitizeSnapshot: func(snapshot map[string]any) map[string]any {
				sanitizeCalls++
				return snapshot
			},
		},
	})

	result := service.Invoke("config.load", `{}`)
	if !result.OK || result.Code != "CONFIG_READ_OK" {
		t.Fatalf("config.load = %#v", result)
	}
	// Expect exactly 2 sanitize passes: 1 for desktop-config.json and 1 for desktop-draft.json.
	if sanitizeCalls != 2 {
		t.Fatalf("SanitizeSnapshot calls = %d, want 2", sanitizeCalls)
	}
	if probeCalls != 0 || noProbeCalls != 1 {
		t.Fatalf("storage providers: probe=%d noProbe=%d, want 0 and 1", probeCalls, noProbeCalls)
	}
	data := result.Data.(map[string]any)
	draftStatus := data["draft_status"].(map[string]any)
	if draftStatus["exists"] != true || draftStatus["is_newer_than_saved"] != true {
		t.Fatalf("draft_status = %#v", draftStatus)
	}
	if draftStatus["config_saved_at"] != savedAt.Format(time.RFC3339) {
		t.Fatalf("config_saved_at = %#v, want %s", draftStatus["config_saved_at"], savedAt.Format(time.RFC3339))
	}
	if _, ok := draftStatus["config_snapshot"]; !ok {
		t.Fatal("newer draft should include config_snapshot")
	}
	storage := data["storage"].(map[string]any)
	if storage["probed"] != false {
		t.Fatalf("storage = %#v, want non-probed provider result", storage)
	}

	// Older draft must not echo its full config_snapshot in config.load.
	olderDraftJSON := `{"schema_version":"cfst-gui-config-v2","saved_at":"` + savedAt.Add(-time.Minute).Format(time.RFC3339) + `","config_snapshot":{"probe":{"tcp_port":2053}}}`
	if err := os.WriteFile(filepath.Join(root, "desktop-draft.json"), []byte(olderDraftJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	staleResult := service.Invoke("config.load", `{}`)
	if !staleResult.OK {
		t.Fatalf("stale config.load = %#v", staleResult)
	}
	staleDraft := staleResult.Data.(map[string]any)["draft_status"].(map[string]any)
	if staleDraft["exists"] != true || staleDraft["is_newer_than_saved"] != false {
		t.Fatalf("stale draft_status = %#v", staleDraft)
	}
	if _, leaked := staleDraft["config_snapshot"]; leaked {
		t.Fatal("stale draft leaked config_snapshot in config.load response")
	}
}
