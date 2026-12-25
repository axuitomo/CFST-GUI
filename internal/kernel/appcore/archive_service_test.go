package appcore

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/contracts"
	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/export"
	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/sources"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/archivecore"
)

func TestServiceArchiveExportSupportsFileAndPublishingTargets(t *testing.T) {
	service := newArchiveServiceForTest(t, ServiceOptions{})
	snapshot := archiveSnapshotForTest("local", "")
	if _, err := service.SaveConfig(snapshot); err != nil {
		t.Fatal(err)
	}
	targetPath := filepath.Join(t.TempDir(), "config.zip")
	fileResult := service.Invoke("archive.export", encodeArchivePayload(t, map[string]any{
		"config_snapshot": snapshot,
		"target_path":     targetPath,
	}))
	if !fileResult.OK || fileResult.Code != "CONFIG_ARCHIVE_EXPORT_OK" {
		t.Fatalf("file export = %#v", fileResult)
	}
	raw, err := os.ReadFile(targetPath)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := export.ParseConfigArchive(raw)
	if err != nil || len(mapValue(parsed["config_snapshot"])) == 0 {
		t.Fatalf("parsed archive = %#v, %v", parsed, err)
	}

	publishResult := service.Invoke("archive.export", encodeArchivePayload(t, map[string]any{
		"config_snapshot": snapshot,
		"target_uri":      "content://exports/config.zip",
	}))
	if !publishResult.OK {
		t.Fatalf("publish export = %#v", publishResult)
	}
	publishData := mapValue(publishResult.Data)
	published, err := base64.StdEncoding.DecodeString(stringValue(publishData["content_base64"], ""))
	if err != nil || len(published) == 0 {
		t.Fatalf("published archive bytes = %d, %v", len(published), err)
	}
	if publishData["target_uri"] != "content://exports/config.zip" {
		t.Fatalf("target_uri = %#v", publishData["target_uri"])
	}
}

func TestServiceArchiveImportPreservesLocalTargetProfilesAndCreatesBackup(t *testing.T) {
	service := newArchiveServiceForTest(t, ServiceOptions{})
	current := archiveSnapshotForTest("local.csv", "content://local/exports")
	if _, err := service.SaveConfig(current); err != nil {
		t.Fatal(err)
	}
	oldStore := contracts.SourceProfileStore{
		ActiveProfileID: "old-profile",
		Items:           []contracts.SourceProfileItem{{ID: "old-profile", Name: "Old"}},
		SchemaVersion:   sources.DefaultSourceProfilesSchemaVersion,
	}
	if err := service.saveSourceProfiles(oldStore); err != nil {
		t.Fatal(err)
	}
	incoming := archiveSnapshotForTest("restored.csv", "content://remote/exports")
	importedStore := contracts.SourceProfileStore{
		ActiveProfileID: "imported-profile",
		Items: []contracts.SourceProfileItem{{
			ID:      "imported-profile",
			Name:    "Imported",
			Sources: []contracts.Source{{ID: "source-imported", Kind: "url", URL: "https://example.com/ips.txt"}},
		}},
		SchemaVersion: sources.DefaultSourceProfilesSchemaVersion,
	}
	archive, _, err := export.BuildConfigArchive(incoming, importedStore, nil, "test", contracts.ConfigSchemaVersion, time.Now().Format(time.RFC3339))
	if err != nil {
		t.Fatal(err)
	}
	result := service.Invoke("archive.import", encodeArchivePayload(t, map[string]any{
		"content_base64":          base64.StdEncoding.EncodeToString(archive),
		"current_config_snapshot": current,
	}))
	if !result.OK || result.Code != "CONFIG_ARCHIVE_IMPORT_OK" {
		t.Fatalf("archive import = %#v", result)
	}
	loaded, err := service.LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	exportConfig := mapValue(loaded.Snapshot["export"])
	if exportConfig["file_name"] != "restored.csv" || exportConfig["target_uri"] != "content://local/exports" {
		t.Fatalf("preserved export config = %#v", exportConfig)
	}
	store, err := sources.LoadSourceProfileStore(service.StorageLayout().SourceProfilesPath(), sources.DefaultSourceProfilesSchemaVersion)
	if err != nil || store.ActiveProfileID != "imported-profile" {
		t.Fatalf("source profiles = %#v, %v", store, err)
	}
	backupPath := stringValue(mapValue(result.Data)["backup_path"], "")
	if info, err := os.Stat(backupPath); err != nil || info.IsDir() {
		t.Fatalf("backup_path = %q, %v", backupPath, err)
	}
}

func TestServiceArchiveImportRollsBackConfigAndProfiles(t *testing.T) {
	root := t.TempDir()
	layout := archiveLayoutForTest(root)
	seed := newArchiveServiceAt(t, layout, ServiceOptions{})
	oldSnapshot := archiveSnapshotForTest("old.csv", "content://old")
	oldSnapshot["marker"] = "old"
	if _, err := seed.SaveConfig(oldSnapshot); err != nil {
		t.Fatal(err)
	}
	oldStore := contracts.SourceProfileStore{ActiveProfileID: "old", Items: []contracts.SourceProfileItem{{ID: "old", Name: "Old"}}, SchemaVersion: sources.DefaultSourceProfilesSchemaVersion}
	if err := seed.saveSourceProfiles(oldStore); err != nil {
		t.Fatal(err)
	}
	service := newArchiveServiceAt(t, layout, ServiceOptions{
		ArchiveSaveSourceProfiles: func(contracts.SourceProfileStore) error { return errors.New("injected source profile failure") },
	})
	incoming := archiveSnapshotForTest("new.csv", "content://new")
	incoming["marker"] = "new"
	archive, _, err := export.BuildConfigArchive(incoming, contracts.SourceProfileStore{ActiveProfileID: "new", Items: []contracts.SourceProfileItem{{ID: "new", Name: "New"}}}, nil, "test", contracts.ConfigSchemaVersion, time.Now().Format(time.RFC3339))
	if err != nil {
		t.Fatal(err)
	}
	result := service.Invoke("archive.import", encodeArchivePayload(t, map[string]any{
		"content_base64":          base64.StdEncoding.EncodeToString(archive),
		"current_config_snapshot": oldSnapshot,
	}))
	if result.OK || result.Code != "CONFIG_ARCHIVE_IMPORT_SOURCE_PROFILE_SAVE_FAILED" {
		t.Fatalf("archive import = %#v", result)
	}
	loaded, err := service.LoadConfig()
	if err != nil || loaded.Snapshot["marker"] != "old" {
		t.Fatalf("rolled back config = %#v, %v", loaded.Snapshot, err)
	}
	store, err := sources.LoadSourceProfileStore(layout.SourceProfilesPath(), sources.DefaultSourceProfilesSchemaVersion)
	if err != nil || store.ActiveProfileID != "old" {
		t.Fatalf("rolled back profiles = %#v, %v", store, err)
	}
}

func TestServiceWebDAVTestBackupAndRestore(t *testing.T) {
	var remoteArchive []byte
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		user, password, _ := request.BasicAuth()
		if user != "user" || password != "password" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch request.Method {
		case http.MethodHead:
			w.WriteHeader(http.StatusNotFound)
		case http.MethodPut:
			defer request.Body.Close()
			remoteArchive, _ = io.ReadAll(request.Body)
			w.WriteHeader(http.StatusCreated)
		case http.MethodGet:
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(remoteArchive)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	defer server.Close()

	hookCalled := false
	service := newArchiveServiceForTest(t, ServiceOptions{
		ConfigSavedHook: func(map[string]any) { hookCalled = true },
	})
	snapshot := archiveSnapshotForTest("local.csv", "content://local")
	snapshot["marker"] = "remote"
	snapshot["backup"] = map[string]any{"webdav": map[string]any{
		"password":    "password",
		"remote_path": "backups/config.zip",
		"server_url":  server.URL,
		"username":    "user",
	}}
	if _, err := service.SaveConfig(snapshot); err != nil {
		t.Fatal(err)
	}
	if _, err := service.SaveDraft(snapshot); err != nil {
		t.Fatal(err)
	}
	if result := service.Invoke("webdav.test", `{}`); !result.OK || result.Code != "WEBDAV_TEST_OK" {
		t.Fatalf("webdav test = %#v", result)
	}
	backupResult := service.Invoke("webdav.backup", `{}`)
	if !backupResult.OK || backupResult.Code != "WEBDAV_BACKUP_OK" {
		t.Fatalf("webdav backup = %#v", backupResult)
	}
	if !hookCalled {
		t.Fatal("webdav backup did not invoke ConfigSavedHook")
	}
	if status := service.DraftStatus(); status.Exists {
		t.Fatalf("webdav backup did not discard stale draft: %#v", status)
	}
	backupData := mapValue(backupResult.Data)
	if _, ok := backupData["scheduler_status"].(SchedulerStatus); !ok {
		t.Fatalf("webdav backup missing scheduler_status: %#v", backupData)
	}
	if len(mapValue(backupData["config_snapshot"])) == 0 {
		t.Fatalf("webdav backup missing config_snapshot: %#v", backupData)
	}
	if len(remoteArchive) == 0 {
		t.Fatal("webdav backup did not upload archive")
	}
	loaded, err := service.LoadConfig()
	if err != nil || stringValue(mapValue(mapValue(loaded.Snapshot["backup"])["webdav"])["last_backup_at"], "") == "" {
		t.Fatalf("backup timestamp = %#v, %v", loaded.Snapshot, err)
	}
	loaded.Snapshot["marker"] = "local-change"
	if _, err := service.SaveConfig(loaded.Snapshot); err != nil {
		t.Fatal(err)
	}
	webdav := mapValue(mapValue(loaded.Snapshot["backup"])["webdav"])
	restoreResult := service.Invoke("webdav.restore", encodeArchivePayload(t, map[string]any{
		"current_config_snapshot": loaded.Snapshot,
		"webdav":                  webdav,
	}))
	if !restoreResult.OK || restoreResult.Code != "CONFIG_ARCHIVE_IMPORT_OK" {
		t.Fatalf("webdav restore = %#v", restoreResult)
	}
	loaded, err = service.LoadConfig()
	if err != nil || loaded.Snapshot["marker"] != "remote" {
		t.Fatalf("restored config = %#v, %v", loaded.Snapshot, err)
	}
	if stringValue(mapValue(mapValue(loaded.Snapshot["backup"])["webdav"])["last_restore_at"], "") == "" {
		t.Fatalf("restore timestamp missing: %#v", loaded.Snapshot)
	}
}

func TestBuildConfigArchiveCompactsJSONStripsInactiveContentAndEnforcesLimit(t *testing.T) {
	store := contracts.SourceProfileStore{
		ActiveProfileID: "p1",
		Items: []contracts.SourceProfileItem{{
			ID: "p1",
			Sources: []contracts.Source{
				{ID: "url-1", Kind: "url", URL: "https://example.com/ip.txt", Content: "stale-payload"},
				{ID: "inline-1", Kind: "inline", Content: "1.1.1.1"},
			},
		}},
	}
	archive, _, err := export.BuildConfigArchive(archiveSnapshotForTest("result.csv", ""), store, nil, "test", contracts.ConfigSchemaVersion, "2026-08-09T13:00:00Z")
	if err != nil {
		t.Fatalf("BuildConfigArchive error: %v", err)
	}
	reader, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		t.Fatal(err)
	}
	entry, err := reader.File[0].Open()
	if err != nil {
		t.Fatal(err)
	}
	rawJSON, err := io.ReadAll(entry)
	_ = entry.Close()
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(rawJSON, []byte("\n  ")) {
		t.Fatal("archive JSON must be compact without pretty-print indentation")
	}
	if bytes.Contains(rawJSON, []byte("stale-payload")) {
		t.Fatal("inactive url source content leaked into config archive")
	}
	if store.Items[0].Sources[0].Content != "stale-payload" {
		t.Fatal("BuildConfigArchive mutated caller source profile store")
	}

	oversized := archiveSnapshotForTest("result.csv", "")
	oversized["blob"] = strings.Repeat("a", archivecore.MaxConfigArchiveJSONBytes)
	if _, _, err := export.BuildConfigArchive(oversized, contracts.SourceProfileStore{}, nil, "test", contracts.ConfigSchemaVersion, "2026-08-09T13:00:00Z"); err == nil {
		t.Fatal("BuildConfigArchive accepted JSON exceeding MaxConfigArchiveJSONBytes")
	}
}

func TestCleanupBackupFilesEnforcesRetentionCountAndProtectedPath(t *testing.T) {
	now := time.Date(2026, time.December, 21, 12, 0, 0, 0, time.UTC)
	service := newArchiveServiceForTest(t, ServiceOptions{
		Clock: func() time.Time { return now },
	})
	backupsDir := service.StorageLayout().BackupsRoot()
	if err := os.MkdirAll(backupsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeBackup := func(name string, age time.Duration, size int) string {
		path := filepath.Join(backupsDir, name)
		if err := os.WriteFile(path, bytes.Repeat([]byte("b"), size), 0o600); err != nil {
			t.Fatal(err)
		}
		stamp := now.Add(-age)
		if err := os.Chtimes(path, stamp, stamp); err != nil {
			t.Fatal(err)
		}
		return path
	}
	writeBackup("expired.zip", 31*24*time.Hour, 10)
	for i := range 6 {
		writeBackup(fmt.Sprintf("recent-%d.zip", i), time.Duration(i+1)*time.Hour, 10)
	}
	protected := writeBackup("protected-old.zip", 40*24*time.Hour, 10)
	deleted, _, errs := service.cleanupBackupFiles(now, protected)
	if len(errs) > 0 {
		t.Fatalf("cleanup errs = %v", errs)
	}
	if deleted != 3 {
		t.Fatalf("deleted = %d, want 3 (expired + 2 oldest beyond max 5 including protected)", deleted)
	}
	if _, err := os.Stat(protected); err != nil {
		t.Fatalf("protected backup removed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(backupsDir, "expired.zip")); !os.IsNotExist(err) {
		t.Fatalf("expired backup still exists: %v", err)
	}
}

func TestCleanupBackupFilesKeepsNewestOversizedNonExpiredBackup(t *testing.T) {
	now := time.Date(2026, time.December, 21, 12, 0, 0, 0, time.UTC)
	service := newArchiveServiceForTest(t, ServiceOptions{Clock: func() time.Time { return now }})
	backupsDir := service.StorageLayout().BackupsRoot()
	if err := os.MkdirAll(backupsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	newest := filepath.Join(backupsDir, "newest.zip")
	if err := os.WriteFile(newest, make([]byte, maxBackupTotalBytes+1024), 0o600); err != nil {
		t.Fatal(err)
	}
	older := filepath.Join(backupsDir, "older.zip")
	if err := os.WriteFile(older, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	_ = os.Chtimes(newest, now.Add(-time.Minute), now.Add(-time.Minute))
	_ = os.Chtimes(older, now.Add(-time.Hour), now.Add(-time.Hour))

	deleted, _, errs := service.cleanupBackupFiles(now, "")
	if len(errs) > 0 || deleted != 1 {
		t.Fatalf("deleted=%d errs=%v, want 1 deleted and 0 errs", deleted, errs)
	}
	if _, err := os.Stat(newest); err != nil {
		t.Fatalf("newest backup should be preserved even when exceeding total cap: %v", err)
	}
	if _, err := os.Stat(older); !os.IsNotExist(err) {
		t.Fatalf("older backup should be pruned: %v", err)
	}
}

func TestServiceArchiveImportDiscardsStaleDraft(t *testing.T) {
	service := newArchiveServiceForTest(t, ServiceOptions{})
	current := archiveSnapshotForTest("local.csv", "")
	if _, err := service.SaveConfig(current); err != nil {
		t.Fatal(err)
	}
	draftSnapshot := archiveSnapshotForTest("draft.csv", "")
	draftSnapshot["marker"] = "stale-draft"
	if _, err := service.SaveDraft(draftSnapshot); err != nil {
		t.Fatal(err)
	}
	if status := service.DraftStatus(); !status.Exists {
		t.Fatalf("expected draft before import, status=%#v", status)
	}
	incoming := archiveSnapshotForTest("restored.csv", "")
	archive, _, err := export.BuildConfigArchive(incoming, contracts.SourceProfileStore{}, nil, "test", contracts.ConfigSchemaVersion, time.Now().Format(time.RFC3339))
	if err != nil {
		t.Fatal(err)
	}
	result := service.Invoke("archive.import", encodeArchivePayload(t, map[string]any{
		"content_base64":          base64.StdEncoding.EncodeToString(archive),
		"current_config_snapshot": current,
	}))
	if !result.OK {
		t.Fatalf("archive import failed: %#v", result)
	}
	if status := service.DraftStatus(); status.Exists {
		t.Fatalf("expected draft discarded after import, status=%#v", status)
	}
}

func TestPrepareEnvelopeForExportStripsInactiveSnapshotContentAndCompressesArchive(t *testing.T) {
	large := strings.Repeat("104.16.0.2,SJC,18.0,55.0\n", 10000) // ~250 KiB highly compressible inline payload
	snapshot := map[string]any{
		"export": map[string]any{"file_name": "result.csv", "target_dir": "", "target_uri": ""},
		"sources": []any{
			map[string]any{"id": "local", "name": "本地", "kind": "inline", "content": large, "enabled": true, "ip_mode": "traverse"},
			map[string]any{"id": "remote", "name": "远程", "kind": "url", "url": "https://example.com/ip.txt", "content": "stale-snapshot-content", "enabled": true, "ip_mode": "traverse"},
		},
	}
	store := contracts.SourceProfileStore{
		ActiveProfileID: sources.RecentRunSourceProfileID,
		Items: []contracts.SourceProfileItem{
			{ID: sources.RecentRunSourceProfileID, Name: sources.RecentRunSourceProfileName, IPMode: "traverse", Sources: []contracts.Source{
				{ID: "local", Name: "本地", Kind: "inline", Content: large, Enabled: true, IPMode: "traverse"},
				{ID: "remote", Name: "远程", Kind: "url", URL: "https://example.com/ip.txt", Content: "stale-profile-content", Enabled: true, IPMode: "traverse"},
			}},
		},
	}
	archive, body, err := export.BuildConfigArchive(snapshot, store, nil, "test", contracts.ConfigSchemaVersion, "2026-12-21T21:30:00Z")
	if err != nil {
		t.Fatalf("BuildConfigArchive error: %v", err)
	}
	rawJSON, _ := json.Marshal(body)
	if len(archive) >= len(rawJSON)/5 {
		t.Fatalf("expected strong Deflate compression: zip=%d raw=%d", len(archive), len(rawJSON))
	}
	if bytes.Contains(rawJSON, []byte("stale-snapshot-content")) || bytes.Contains(rawJSON, []byte("stale-profile-content")) {
		t.Fatal("inactive url source content leaked into archive")
	}
	if bytes.Contains(rawJSON, []byte("content_ref")) {
		t.Fatal("archive must not emit content_ref")
	}
	// Caller snapshot and store must stay untouched.
	if snapshot["sources"].([]any)[1].(map[string]any)["content"] != "stale-snapshot-content" {
		t.Fatal("BuildConfigArchive mutated caller snapshot")
	}
	if store.Items[0].Sources[1].Content != "stale-profile-content" {
		t.Fatal("BuildConfigArchive mutated caller store")
	}

	service := newArchiveServiceForTest(t, ServiceOptions{})
	result := service.Invoke("archive.import", encodeArchivePayload(t, map[string]any{
		"content_base64": base64.StdEncoding.EncodeToString(archive),
	}))
	if !result.OK {
		t.Fatalf("archive import failed: %#v", result)
	}
	loaded, err := service.LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	loadedSources := sources.SourcesFromAny(loaded.Snapshot["sources"])
	if len(loadedSources) != 2 || loadedSources[0].Content != large || loadedSources[1].Content != "" {
		t.Fatalf("loaded config sources mismatch: len=%d", len(loadedSources))
	}
	loadedProfiles, err := sources.LoadSourceProfileStore(service.StorageLayout().SourceProfilesPath(), sources.DefaultSourceProfilesSchemaVersion)
	if err != nil {
		t.Fatal(err)
	}
	if loadedProfiles.Items[0].Sources[0].Content != large || loadedProfiles.Items[0].Sources[1].Content != "" {
		t.Fatalf("loaded profile sources mismatch: len=%d", len(loadedProfiles.Items[0].Sources))
	}
}

func newArchiveServiceForTest(t *testing.T, overrides ServiceOptions) *Service {
	t.Helper()
	return newArchiveServiceAt(t, archiveLayoutForTest(t.TempDir()), overrides)
}

func newArchiveServiceAt(t *testing.T, layout StorageLayout, overrides ServiceOptions) *Service {
	t.Helper()
	options := overrides
	options.AppVersion = "test"
	options.Clock = func() time.Time { return time.Date(2026, time.August, 9, 13, 0, 0, 0, time.UTC) }
	options.Storage = layout
	options.ConfigPolicy = ConfigPolicy{
		DefaultSnapshot: func() map[string]any { return archiveSnapshotForTest("result.csv", "") },
		SanitizeSnapshot: func(snapshot map[string]any) map[string]any {
			raw, _ := json.Marshal(snapshot)
			cloned := map[string]any{}
			_ = json.Unmarshal(raw, &cloned)
			return cloned
		},
	}
	return NewService(options)
}

func archiveLayoutForTest(root string) StorageLayout {
	return StorageLayout{Root: root, ConfigFileName: "config.json", DraftFileName: "draft.json", SchedulerFileName: "scheduler.json", SourceProfilesFile: "profiles.json"}
}

func archiveSnapshotForTest(fileName, targetURI string) map[string]any {
	return map[string]any{
		"export":  map[string]any{"file_name": fileName, "target_dir": "", "target_uri": targetURI},
		"sources": []any{},
	}
}

func encodeArchivePayload(t *testing.T, payload map[string]any) string {
	t.Helper()
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}
