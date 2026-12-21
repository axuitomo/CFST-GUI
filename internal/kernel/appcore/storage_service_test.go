package appcore

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestServiceInvokeStorageUsesInjectedPlatformCapabilities(t *testing.T) {
	var setPayload map[string]any
	service := NewService(ServiceOptions{
		ArchiveStorageState: func() any { return map[string]any{"backend": "fallback"} },
		StorageCommands: StorageCommandHooks{
			Set: func(payload map[string]any) (StorageSetResult, error) {
				setPayload = payload
				return StorageSetResult{
					Migration: map[string]any{"copied": []string{"config.json"}},
					Storage:   map[string]any{"backend": "platform"},
				}, nil
			},
			Health: func(payload map[string]any) (StorageHealthResult, error) {
				if len(payload) != 0 {
					t.Fatalf("health payload = %#v", payload)
				}
				return StorageHealthResult{
					Health:  map[string]any{"writable": true},
					Storage: map[string]any{"backend": "platform"},
				}, nil
			},
		},
	})

	setResult := service.Invoke("storage.set", `{"display_name":"Documents"}`)
	if !setResult.OK || setResult.Code != "STORAGE_SET_DEPRECATED" || setPayload["display_name"] != "Documents" {
		t.Fatalf("storage set = %#v, payload = %#v", setResult, setPayload)
	}
	setData := mapValue(setResult.Data)
	if mapValue(setData["storage"])["backend"] != "platform" || !reflect.DeepEqual(mapValue(setData["migration"])["copied"], []string{"config.json"}) {
		t.Fatalf("storage set data = %#v", setData)
	}

	healthResult := service.Invoke("storage.health", `{}`)
	if !healthResult.OK || healthResult.Code != "STORAGE_HEALTH_READY" {
		t.Fatalf("storage health = %#v", healthResult)
	}
	healthData := mapValue(healthResult.Data)
	if !boolValue(mapValue(healthData["health"])["writable"], false) || mapValue(healthData["storage"])["backend"] != "platform" {
		t.Fatalf("storage health data = %#v", healthData)
	}
}

func TestServiceInvokeStorageReturnsStructuredErrors(t *testing.T) {
	service := NewService(ServiceOptions{StorageCommands: StorageCommandHooks{
		Set: func(map[string]any) (StorageSetResult, error) {
			return StorageSetResult{Storage: map[string]any{"writable": false}}, errors.New("write failed")
		},
		Health: func(map[string]any) (StorageHealthResult, error) {
			return StorageHealthResult{}, errors.New("health failed")
		},
	}})
	if result := service.Invoke("storage.set", `{}`); result.OK || result.Code != "STORAGE_SET_FAILED" {
		t.Fatalf("storage set error = %#v", result)
	}
	if result := service.Invoke("storage.health", `{}`); result.OK || result.Code != "STORAGE_HEALTH_FAILED" {
		t.Fatalf("storage health error = %#v", result)
	}
	if result := service.Invoke("storage.set", "{"); result.OK || result.Code != "COMMAND_PAYLOAD_INVALID" {
		t.Fatalf("storage malformed payload = %#v", result)
	}
}

func TestStorageHealthSkipsEmptyTiersAndIncludesBackupsAndUpdates(t *testing.T) {
	root := t.TempDir()
	service := NewService(ServiceOptions{Storage: StorageLayout{Root: root}})
	cleanup := service.runStorageCleanup(CleanupPolicy{DiagnosticRetentionDays: 7})
	if len(cleanup.Errors) != 0 {
		t.Fatalf("cleanup with empty ColdDiagnosticsDir returned errors: %v", cleanup.Errors)
	}
	health := service.storageHealth(map[string]any{"refresh": true})
	rawTiers, ok := health["tiers"].([]map[string]any)
	if !ok {
		t.Fatalf("tiers = %#v", health["tiers"])
	}
	seen := map[string]bool{}
	for _, tier := range rawTiers {
		name, _ := tier["tier"].(string)
		path, _ := tier["path"].(string)
		if path == "" {
			t.Fatalf("tier %q should have been skipped when path is empty", name)
		}
		seen[name] = true
	}
	if seen["warm"] {
		t.Fatalf("empty warm tier should be skipped: %#v", rawTiers)
	}
	if !seen["backups"] || !seen["updates"] {
		t.Fatalf("expected backups and updates tiers, got: %#v", rawTiers)
	}
}

func TestStorageCleanupRespectsPolicyCompactsProfilesAndDropsStaleDraft(t *testing.T) {
	now := time.Date(2026, time.December, 21, 12, 0, 0, 0, time.UTC)
	root := t.TempDir()
	layout := StorageLayout{Root: root, ConfigFileName: "config.json", DraftFileName: "draft.json", SourceProfilesFile: "source-profiles.json"}
	service := NewService(ServiceOptions{
		Clock:   func() time.Time { return now },
		Storage: layout,
		ConfigPolicy: ConfigPolicy{
			DefaultSnapshot:  func() map[string]any { return map[string]any{} },
			SanitizeSnapshot: func(s map[string]any) map[string]any { return s },
		},
	})
	if _, err := service.SaveConfig(map[string]any{"marker": "saved"}); err != nil {
		t.Fatal(err)
	}
	// Write a stale draft older than saved config.
	staleDraft := `{"config_snapshot":{"marker":"stale"},"saved_at":"` + now.Add(-time.Hour).Format(time.RFC3339) + `","schema_version":"cfst-gui-config-v2"}`
	if err := os.WriteFile(layout.DraftPath(), []byte(staleDraft), 0o600); err != nil {
		t.Fatal(err)
	}
	// Write a bloated source-profiles.json with leftover inactive url content.
	bloatedProfiles := `{"schema_version":"cfst-source-profiles-v1","active_profile_id":"p1","items":[{"id":"p1","name":"Default","sources":[{"id":"s1","kind":"url","url":"https://example.com/list.txt","content":"` + strings.Repeat("x", 2048) + `"}]}]}`
	if err := os.WriteFile(layout.SourceProfilesPath(), []byte(bloatedProfiles), 0o600); err != nil {
		t.Fatal(err)
	}
	backupsDir := layout.BackupsRoot()
	if err := os.MkdirAll(backupsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for i, name := range []string{"b1.zip", "b2.zip", "b3.zip"} {
		p := filepath.Join(backupsDir, name)
		if err := os.WriteFile(p, []byte("zip-data"), 0o600); err != nil {
			t.Fatal(err)
		}
		ts := now.Add(-time.Duration(i+1) * time.Hour)
		_ = os.Chtimes(p, ts, ts)
	}

	hookRan := false
	service.SetRuntimeCleanupHooks(nil, func() { hookRan = true })
	res := service.Invoke("storage.cleanup", `{"backup_max_files":1,"backup_retention_days":30,"backup_max_total_mb":16,"task_archive_retention_days":7}`)
	if !res.OK {
		t.Fatalf("storage.cleanup failed: %#v", res)
	}
	if !hookRan {
		t.Fatal("expected RuntimeCleanupHook to execute during storage.cleanup")
	}
	data, ok := res.Data.(CleanupResult)
	if !ok {
		t.Fatalf("result data = %#v", res.Data)
	}
	if data.DeletedBackups != 2 || data.CompactedConfigFiles != 2 || data.FreedBytes <= 0 {
		t.Fatalf("cleanup result = %+v, want DeletedBackups=2 CompactedConfigFiles=2 FreedBytes>0", data)
	}
	if _, err := os.Stat(layout.DraftPath()); !os.IsNotExist(err) {
		t.Fatalf("expected stale draft removed, err=%v", err)
	}
	rawProfiles, err := os.ReadFile(layout.SourceProfilesPath())
	if err != nil || strings.Contains(string(rawProfiles), "xxxx") {
		t.Fatalf("expected inactive url content compacted out of source-profiles.json, err=%v len=%d", err, len(rawProfiles))
	}
}
