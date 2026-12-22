package appcore

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/contracts"
	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/sources"
)

func TestServiceConfigExportOwnsSerializationAndPublishing(t *testing.T) {
	now := time.Date(2026, time.August, 10, 9, 8, 7, 0, time.FixedZone("CST", 8*60*60))
	root := t.TempDir()
	service := NewService(ServiceOptions{
		AppVersion: "test-version",
		ArchiveStorageState: func() any {
			return map[string]any{"backend": "test", "current_dir": root}
		},
		Clock:   func() time.Time { return now },
		Storage: StorageLayout{Root: root, ConfigFileName: "config.json", SourceProfilesFile: "source-profiles.json"},
		ConfigPolicy: ConfigPolicy{
			DefaultSnapshot:  func() map[string]any { return map[string]any{} },
			SanitizeSnapshot: func(snapshot map[string]any) map[string]any { return snapshot },
		},
	})
	snapshot := map[string]any{
		"cloudflare": map[string]any{"api_token": "full-token"},
		"probe":      map[string]any{"tcp_port": 443},
	}
	if _, err := service.SaveConfig(snapshot); err != nil {
		t.Fatal(err)
	}
	if err := service.saveSourceProfiles(contracts.SourceProfileStore{
		ActiveProfileID: "profile-1",
		Items:           []contracts.SourceProfileItem{{ID: "profile-1", Name: "Profile 1"}},
	}); err != nil {
		t.Fatal(err)
	}

	contentResult := service.Invoke("config.export", `{}`)
	if !contentResult.OK || contentResult.Code != "CONFIG_EXPORT_OK" {
		t.Fatalf("content export = %#v", contentResult)
	}
	contentData := mapValue(contentResult.Data)
	var exported map[string]any
	if err := json.Unmarshal([]byte(stringValue(contentData["content"], "")), &exported); err != nil {
		t.Fatal(err)
	}
	if exported["app_version"] != "test-version" || mapValue(exported["storage"])["backend"] != "test" {
		t.Fatalf("export envelope = %#v", exported)
	}
	if mapValue(mapValue(exported["config_snapshot"])["cloudflare"])["api_token"] != "full-token" {
		t.Fatalf("config snapshot = %#v", exported["config_snapshot"])
	}
	if mapValue(exported["source_profiles"])["active_profile_id"] != "profile-1" {
		t.Fatalf("source profiles = %#v", exported["source_profiles"])
	}

	targetPath := filepath.Join(root, "published", "config.json")
	publishedResult := service.Invoke("config.export", encodeSourceServicePayload(t, map[string]any{"target_path": targetPath}))
	if !publishedResult.OK || mapValue(publishedResult.Data)["path"] != targetPath {
		t.Fatalf("published export = %#v", publishedResult)
	}
	if raw, err := os.ReadFile(targetPath); err != nil || len(raw) == 0 {
		t.Fatalf("published file bytes = %d, %v", len(raw), err)
	}
	if _, hasContent := mapValue(publishedResult.Data)["content"]; hasContent {
		t.Fatalf("published export should omit content from response: %#v", publishedResult.Data)
	}
	rawPublished, err := os.ReadFile(targetPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(rawPublished) > 0 && rawPublished[len(rawPublished)-1] == '\n' {
		t.Fatalf("published export should be compact JSON, got trailing newline")
	}
	for _, b := range rawPublished {
		if b == '\n' {
			t.Fatalf("published export should be compact JSON without embedded newlines: %q", string(rawPublished))
		}
	}
}

func TestServiceConfigBackupUsesStorageLayoutAndClock(t *testing.T) {
	now := time.Date(2026, time.August, 10, 9, 8, 7, 0, time.UTC)
	root := t.TempDir()
	service := NewService(ServiceOptions{
		Clock:   func() time.Time { return now },
		Storage: StorageLayout{Root: root, ConfigFileName: "config.json", SourceProfilesFile: "source-profiles.json"},
		ConfigPolicy: ConfigPolicy{
			DefaultSnapshot:  func() map[string]any { return map[string]any{} },
			SanitizeSnapshot: func(snapshot map[string]any) map[string]any { return snapshot },
		},
	})
	result := service.Invoke("config.backup", encodeSourceServicePayload(t, map[string]any{
		"config_snapshot": map[string]any{"probe": map[string]any{"tcp_port": 2053}},
	}))
	wantPath := filepath.Join(root, "backups", "cfst-gui-manual-20260810-090807.000.zip")
	if !result.OK || mapValue(result.Data)["path"] != wantPath {
		t.Fatalf("backup result = %#v, want %q", result, wantPath)
	}
	second := service.Invoke("config.backup", encodeSourceServicePayload(t, map[string]any{
		"config_snapshot": map[string]any{"probe": map[string]any{"tcp_port": 2083}},
	}))
	wantSecond := filepath.Join(root, "backups", "cfst-gui-manual-20260810-090807.000-1.zip")
	if !second.OK || mapValue(second.Data)["path"] != wantSecond {
		t.Fatalf("second same-ms backup result = %#v, want %q", second, wantSecond)
	}
	raw, err := os.ReadFile(wantPath)
	if err != nil {
		t.Fatal(err)
	}
	reader, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil || len(reader.File) != 1 || reader.File[0].Name != "cfst-gui-config.json" {
		t.Fatalf("backup zip invalid: err=%v files=%v", err, reader.File)
	}
	entry, err := reader.File[0].Open()
	if err != nil {
		t.Fatal(err)
	}
	defer entry.Close()
	var backup map[string]any
	if err := json.NewDecoder(entry).Decode(&backup); err != nil {
		t.Fatal(err)
	}
	if backup["exported_at"] != now.Format(time.RFC3339) || intValue(mapValue(mapValue(backup["config_snapshot"])["probe"])["tcp_port"], 0) != 2053 {
		t.Fatalf("backup envelope = %#v", backup)
	}
}

func TestServiceConfigExportAndBackupRejectMalformedPayloads(t *testing.T) {
	service := NewService(ServiceOptions{})
	if result := service.Invoke("config.export", "{"); result.OK || result.Code != "CONFIG_EXPORT_INVALID" {
		t.Fatalf("export malformed result = %#v", result)
	}
	if result := service.Invoke("config.backup", "{"); result.OK || result.Code != "CONFIG_BACKUP_INVALID" {
		t.Fatalf("backup malformed result = %#v", result)
	}
}

func TestServiceConfigExportAllowsLargeInlineSourceWithoutContentRef(t *testing.T) {
	now := time.Date(2026, time.December, 21, 21, 30, 0, 0, time.UTC)
	root := t.TempDir()
	service := NewService(ServiceOptions{
		AppVersion: "test-version",
		Clock:      func() time.Time { return now },
		Storage:    StorageLayout{Root: root, ConfigFileName: "config.json", SourceProfilesFile: "source-profiles.json"},
		ConfigPolicy: ConfigPolicy{
			DefaultSnapshot:  func() map[string]any { return map[string]any{} },
			SanitizeSnapshot: func(snapshot map[string]any) map[string]any { return snapshot },
		},
	})
	// ~6.5 MiB inline CSV: doubled ~13 MiB still fits comfortably inside the 32 MiB JSON limit without content_ref.
	large := strings.Repeat("104.16.0.1,HKG,12.3,45.6\n", 260000)
	inlineSource := contracts.Source{ID: "local", Name: "本地", Kind: "inline", Content: large, Enabled: true, IPMode: "traverse"}
	if _, err := service.SaveConfig(map[string]any{
		"sources": []any{map[string]any{"id": "local", "name": "本地", "kind": "inline", "content": large, "enabled": true, "ip_mode": "traverse"}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := service.saveSourceProfiles(contracts.SourceProfileStore{
		ActiveProfileID: sources.RecentRunSourceProfileID,
		Items: []contracts.SourceProfileItem{
			{ID: "custom", Name: "Custom", IPMode: "traverse", Sources: []contracts.Source{inlineSource}},
		},
	}); err != nil {
		t.Fatal(err)
	}

	targetPath := filepath.Join(root, "published", "full-config.json")
	result := service.Invoke("config.export", encodeSourceServicePayload(t, map[string]any{"target_path": targetPath}))
	if !result.OK || result.Code != "CONFIG_EXPORT_OK" {
		t.Fatalf("large config export failed: %#v", result)
	}
	raw, err := os.ReadFile(targetPath)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte("content_ref")) {
		t.Fatal("exported JSON must not emit content_ref for v2.3.3 compatibility")
	}
	var exported struct {
		ConfigSnapshot struct {
			Sources []contracts.Source `json:"sources"`
		} `json:"config_snapshot"`
		SourceProfiles contracts.SourceProfileStore `json:"source_profiles"`
	}
	if err := json.Unmarshal(raw, &exported); err != nil {
		t.Fatal(err)
	}
	if exported.ConfigSnapshot.Sources[0].Content != large || exported.SourceProfiles.Items[0].Sources[0].Content != large {
		t.Fatal("expected full self-contained inline content in snapshot and source_profiles")
	}
}
