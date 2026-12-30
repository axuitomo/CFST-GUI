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

func TestStorageCleanupCompactsPrettyFilesPreservesSavedAtAndCleansResidue(t *testing.T) {
	now := time.Date(2026, time.December, 21, 12, 0, 0, 0, time.UTC)
	savedAt := now.Add(-2 * time.Hour).Format(time.RFC3339)
	draftAt := now.Add(-10 * time.Minute).Format(time.RFC3339)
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
	prettyConfig := "{\n  \"config_snapshot\": {\n    \"marker\": \"saved\",\n    \"sources\": [\n      {\n        \"kind\": \"file\",\n        \"path\": \"imports/kept.txt\"\n      },\n      {\n        \"kind\": \"file\",\n        \"path\": \"C:\\\\host\\\\imports\\\\cross-kept-a1b2c3d4e5f6.txt\"\n      }\n    ]\n  },\n  \"saved_at\": \"" + savedAt + "\",\n  \"schema_version\": \"cfst-gui-config-v2\"\n}\n"
	if err := os.WriteFile(layout.ConfigPath(), []byte(prettyConfig), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(layout.ConfigPath()+".v1.bak", []byte(`{"legacy":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	newerDraft := `{"config_snapshot":{"marker":"draft"},"saved_at":"` + draftAt + `","schema_version":"cfst-gui-config-v2"}`
	if err := os.WriteFile(layout.DraftPath(), []byte(newerDraft), 0o600); err != nil {
		t.Fatal(err)
	}

	// Set up residue across imports, tasks, logs, corrupt history, and temp files.
	importsDir := filepath.Join(root, "imports")
	tasksDir := layout.TasksRoot()
	logsDir := layout.LogsRoot()
	for _, dir := range []string{importsDir, tasksDir, logsDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	oldStamp := now.Add(-48 * time.Hour)
	oldLogStamp := now.AddDate(0, 0, -10)
	writeAged := func(path, content string, stamp time.Time) {
		t.Helper()
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, stamp, stamp); err != nil {
			t.Fatal(err)
		}
	}
	writeAged(filepath.Join(importsDir, "kept.txt"), "1.1.1.1", oldStamp)
	writeAged(filepath.Join(importsDir, "cross-kept-a1b2c3d4e5f6.txt"), "1.0.0.1", oldStamp)
	writeAged(filepath.Join(importsDir, "unused.txt"), "2.2.2.2", oldStamp)
	writeAged(filepath.Join(importsDir, ".upload-stale.tmp"), "partial-upload", now.Add(-2*time.Hour))
	writeAged(filepath.Join(importsDir, ".upload-active.tmp"), "in-flight-upload", now.Add(-5*time.Minute))
	writeAged(filepath.Join(tasksDir, "orphan-results.json"), "[]", now.Add(-2*time.Hour))
	writeAged(filepath.Join(root, ".config.json.tmp-stale"), "tmp", now.Add(-2*time.Hour))
	writeAged(layout.ResultHistoryPath()+".corrupt-20261201-000000.000", "old-corrupt", oldLogStamp)
	writeAged(layout.ResultHistoryPath()+".corrupt-20261220-000000.000", "new-corrupt", now.Add(-time.Hour))
	writeAged(filepath.Join(logsDir, "cfip-log.20261201-000000-1.txt.gz"), "gz", oldLogStamp)
	writeAged(filepath.Join(logsDir, "cfip-log.txt"), "active", oldLogStamp)

	health := service.StorageHealthReport(map[string]any{"refresh": true})
	if got := health["estimated_reclaimable_bytes"].(int64); got <= 0 {
		t.Fatalf("expected positive estimated_reclaimable_bytes, got %d (%#v)", got, health)
	}

	res := service.Invoke("storage.cleanup", `{"diagnostic_retention_days":7}`)
	if !res.OK {
		t.Fatalf("storage.cleanup failed: %#v", res)
	}
	data := res.Data.(CleanupResult)
	if data.CompactedConfigFiles != 1 || data.DeletedImports != 1 || data.DeletedOrphans != 1 || data.DeletedTemps != 2 || data.DeletedLegacyBackups != 1 || data.DeletedLogs != 1 || data.DeletedDiagnostics != 1 {
		t.Fatalf("unexpected cleanup result: %+v", data)
	}
	// Newer draft must remain newer than saved config after compaction.
	if status := service.DraftStatus(); !status.Exists || !status.IsNewerThanSaved {
		t.Fatalf("compaction disturbed draft timestamp comparison: %+v", status)
	}
	if _, err := os.Stat(filepath.Join(importsDir, "kept.txt")); err != nil {
		t.Fatalf("referenced import deleted: %v", err)
	}
	if _, err := os.Stat(filepath.Join(importsDir, "cross-kept-a1b2c3d4e5f6.txt")); err != nil {
		t.Fatalf("cross-platform referenced import deleted: %v", err)
	}
	if _, err := os.Stat(filepath.Join(importsDir, ".upload-active.tmp")); err != nil {
		t.Fatalf("in-flight upload temp deleted: %v", err)
	}
	if _, err := os.Stat(filepath.Join(importsDir, ".upload-stale.tmp")); !os.IsNotExist(err) {
		t.Fatalf("stale upload temp not deleted: %v", err)
	}
	if _, err := os.Stat(filepath.Join(logsDir, "cfip-log.txt")); err != nil {
		t.Fatalf("active log deleted: %v", err)
	}
	if _, err := os.Stat(layout.ResultHistoryPath() + ".corrupt-20261220-000000.000"); err != nil {
		t.Fatalf("newest corrupt history deleted: %v", err)
	}
}

func TestStorageHealthCachesSeparatelyByRetentionPolicyAndParsesReport(t *testing.T) {
	now := time.Date(2026, time.December, 22, 12, 0, 0, 0, time.UTC)
	root := t.TempDir()
	layout := StorageLayout{Root: root, ConfigFileName: "config.json", SourceProfilesFile: "source-profiles.json"}
	service := NewService(ServiceOptions{
		Clock:   func() time.Time { return now },
		Storage: layout,
		ConfigPolicy: ConfigPolicy{
			DefaultSnapshot:  func() map[string]any { return map[string]any{} },
			SanitizeSnapshot: func(s map[string]any) map[string]any { return s },
		},
	})
	tasksDir := layout.TasksRoot()
	if err := os.MkdirAll(tasksDir, 0o755); err != nil {
		t.Fatal(err)
	}
	agedTime := now.AddDate(0, 0, -10).Format(time.RFC3339)
	archivedJSON := `{"task_id":"arch-10d","status":"completed","archived":true,"updated_at":"` + agedTime + `"}`
	if err := os.WriteFile(filepath.Join(tasksDir, "arch-10d.json"), []byte(archivedJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	resultsPayload := []byte(`[{"address":"1.1.1.1","stage_status":"completed"}]`)
	if err := os.WriteFile(filepath.Join(tasksDir, "arch-10d-results.json"), resultsPayload, 0o600); err != nil {
		t.Fatal(err)
	}

	// With default 30-day retention, the 10-day-old archived task is not reclaimable.
	defaultHealth := service.StorageHealthReport(map[string]any{"task_archive_retention_days": 30})
	if got := defaultHealth["estimated_reclaimable_bytes"].(int64); got != 0 {
		t.Fatalf("expected 0 reclaimable with 30d retention, got %d", got)
	}
	// Switching policy to 7-day retention must bypass the 30-day cache entry.
	shortHealth := service.StorageHealthReport(map[string]any{"task_archive_retention_days": 7})
	wantMin := int64(len(archivedJSON) + len(resultsPayload))
	if got := shortHealth["estimated_reclaimable_bytes"].(int64); got < wantMin {
		t.Fatalf("expected >=%d reclaimable with 7d retention, got %d", wantMin, got)
	}
	parsed := ParseStorageUsageReport(shortHealth)
	if parsed.EstimatedReclaimableBytes != shortHealth["estimated_reclaimable_bytes"].(int64) || len(parsed.Tiers) == 0 {
		t.Fatalf("ParseStorageUsageReport mismatch: %+v vs %#v", parsed, shortHealth)
	}
	if empty := ParseStorageUsageReport(nil); empty.TotalUsedBytes != 0 || empty.EstimatedReclaimableBytes != 0 || len(empty.Tiers) != 0 {
		t.Fatalf("expected zero report for nil input, got %+v", empty)
	}

	// Backup retention overrides must be respected in health estimation and cache keying.
	backupsDir := layout.BackupsRoot()
	if err := os.MkdirAll(backupsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for i, name := range []string{"cfst-gui-manual-20261222-100000.000.zip", "cfst-gui-manual-20261222-110000.000.zip"} {
		path := filepath.Join(backupsDir, name)
		data := []byte("backup-payload-" + name)
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
		modTime := now.Add(time.Duration(-2+i) * time.Hour)
		if err := os.Chtimes(path, modTime, modTime); err != nil {
			t.Fatal(err)
		}
	}
	keepTwo := service.StorageHealthReport(map[string]any{"task_archive_retention_days": 30, "backup_max_files": 2})
	keepOne := service.StorageHealthReport(map[string]any{"task_archive_retention_days": 30, "backup_max_files": 1})
	if keepTwo["estimated_reclaimable_bytes"].(int64) != 0 {
		t.Fatalf("expected 0 reclaimable with backup_max_files=2, got %d", keepTwo["estimated_reclaimable_bytes"])
	}
	if keepOne["estimated_reclaimable_bytes"].(int64) <= 0 {
		t.Fatalf("expected positive reclaimable with backup_max_files=1, got %d", keepOne["estimated_reclaimable_bytes"])
	}
}

func TestStorageCleanupSkipsTOCTOUChangedConfigAndDraft(t *testing.T) {
	now := time.Date(2026, time.December, 22, 12, 0, 0, 0, time.UTC)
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
	if _, err := service.SaveConfig(map[string]any{"marker": "old"}); err != nil {
		t.Fatal(err)
	}
	// Inflate config.json with whitespace so planner schedules compaction.
	raw, err := os.ReadFile(layout.ConfigPath())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(layout.ConfigPath(), append(raw, []byte("   \n")...), 0o600); err != nil {
		t.Fatal(err)
	}
	// Write a stale draft older than saved config.
	if err := os.WriteFile(layout.DraftPath(), []byte(`{"config_snapshot":{"marker":"stale"},"saved_at":"2026-12-21T12:00:00Z","schema_version":"v2"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	plan, errs := service.planStorageCleanup(CleanupPolicy{}, now)
	if len(errs) != 0 || plan.compactConfig == nil || plan.staleDraft == nil {
		t.Fatalf("expected compactConfig and staleDraft in plan, got errs=%v compact=%v draft=%v", errs, plan.compactConfig, plan.staleDraft)
	}
	// Simulate concurrent save of config and newer draft after planning.
	if _, err := service.SaveConfig(map[string]any{"marker": "new"}); err != nil {
		t.Fatal(err)
	}
	newerDraft := []byte(`{"config_snapshot":{"marker":"fresh"},"saved_at":"2026-12-22T12:05:00Z","schema_version":"v2"}`)
	if err := os.WriteFile(layout.DraftPath(), newerDraft, 0o600); err != nil {
		t.Fatal(err)
	}
	applied, err := service.applyCompactConfig(layout.ConfigPath(), plan.compactConfig)
	if err != nil || applied {
		t.Fatalf("applyCompactConfig = (%v, %v), want (false, nil)", applied, err)
	}
	loaded, err := service.LoadConfig()
	if err != nil || loaded.Snapshot["marker"] != "new" {
		t.Fatalf("config was overwritten: loaded=%#v err=%v", loaded.Snapshot, err)
	}
	removed, err := service.removeStaleDraft(plan.staleDraft)
	if err != nil || removed {
		t.Fatalf("removeStaleDraft = (%v, %v), want (false, nil)", removed, err)
	}
	if _, err := os.Stat(layout.DraftPath()); err != nil {
		t.Fatalf("fresh draft was deleted: %v", err)
	}
}
