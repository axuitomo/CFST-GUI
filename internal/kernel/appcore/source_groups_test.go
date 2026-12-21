package appcore

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/contracts"
	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/sources"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/probecore"
)

func TestSourceGroupModePreservesLegacySources(t *testing.T) {
	mixed := []contracts.Source{{IPMode: "mcis"}, {IPMode: "traverse"}}
	if got := sources.SourceGroupIPMode("", mixed); got != "" {
		t.Fatalf("mixed legacy mode = %q", got)
	}
	if got := sources.SourceGroupIPMode("", mixed[:1]); got != "mcis" {
		t.Fatalf("uniform legacy mode = %q", got)
	}
	if got := sources.SourceGroupIPMode("", nil); got != "traverse" {
		t.Fatalf("new empty group mode = %q", got)
	}
	updated := sources.SourcesWithGroupIPMode(mixed, "traverse")
	if mixed[0].IPMode != "mcis" || updated[0].IPMode != "traverse" {
		t.Fatalf("group mode must override a copy: original=%#v updated=%#v", mixed, updated)
	}
	if warnings := sources.SourceGroupWarnings(map[string]any{}, mixed); len(warnings) != 1 {
		t.Fatalf("mixed legacy warnings = %#v", warnings)
	}
}

func TestSourceProfileGroupModePersistsAndSwitches(t *testing.T) {
	service := NewService(ServiceOptions{
		Storage:      StorageLayout{Root: t.TempDir(), ConfigFileName: "config.json", SourceProfilesFile: "profiles.json"},
		ConfigPolicy: ConfigPolicy{DefaultSnapshot: func() map[string]any { return map[string]any{"sources": []contracts.Source{}} }},
	})
	mcis := "mcis"
	traverse := "traverse"
	saved := service.SaveSourceProfile(SourceProfileSaveRequest{
		Name: "random", ProfileID: "random", IPMode: &mcis,
		Sources: []contracts.Source{{ID: "one", Kind: "inline", Content: "1.1.1.1", Enabled: true, IPMode: "traverse"}},
	})
	if !saved.OK {
		t.Fatal(saved.Message)
	}
	assertGroup := func(id, mode string, count int) {
		t.Helper()
		loaded, err := service.LoadConfig()
		if err != nil {
			t.Fatal(err)
		}
		loadedSources := sources.SourcesFromAny(loaded.Snapshot["sources"])
		if loaded.Snapshot["source_ip_mode"] != mode || len(loadedSources) != count {
			t.Fatalf("snapshot = %#v", loaded.Snapshot)
		}
		for _, source := range loadedSources {
			if source.IPMode != mode {
				t.Fatalf("source mode = %q, want %q", source.IPMode, mode)
			}
		}
		store, err := sources.LoadSourceProfileStore(service.StorageLayout().SourceProfilesPath(), sources.DefaultSourceProfilesSchemaVersion)
		if err != nil {
			t.Fatal(err)
		}
		if store.ActiveProfileID != id || sources.ActiveSourceProfileIPMode(store) != mode {
			t.Fatalf("active profile = %#v", store)
		}
	}
	assertGroup("random", "mcis", 1)
	// Older callers omit the group mode and still inherit the saved mode.
	updated := service.UpdateCurrentSourceProfile(SourceProfileUpdateRequest{
		ProfileID: "random", Sources: []contracts.Source{{ID: "two", Kind: "inline", Content: "1.0.0.1", IPMode: "traverse"}},
	})
	if !updated.OK {
		t.Fatal(updated.Message)
	}
	assertGroup("random", "mcis", 1)
	if result := service.SaveSourceProfile(SourceProfileSaveRequest{Name: "empty", ProfileID: "empty", IPMode: &traverse, Sources: []contracts.Source{}}); !result.OK {
		t.Fatal(result.Message)
	}
	assertGroup("empty", "traverse", 0)
	if result := service.SwitchSourceProfile(SourceProfileSelectRequest{ProfileID: "random"}); !result.OK {
		t.Fatal(result.Message)
	}
	assertGroup("random", "mcis", 1)
	if result := service.DeleteSourceProfile(SourceProfileSelectRequest{ProfileID: "random"}); !result.OK {
		t.Fatal(result.Message)
	}
	assertGroup("empty", "traverse", 0)
	// Empty groups retain an explicit mode across save and reload.
	if result := service.UpdateCurrentSourceProfile(SourceProfileUpdateRequest{ProfileID: "empty", IPMode: &mcis, Sources: []contracts.Source{}}); !result.OK {
		t.Fatal(result.Message)
	}
	assertGroup("empty", "mcis", 0)
}

func TestSourceGroupModeOverridesProbeAndPreview(t *testing.T) {
	service := newSourceServiceForTest(t, ServiceOptions{})
	original := contracts.Source{ID: "one", Kind: "inline", Content: "1.1.1.1", Enabled: true, IPMode: "mcis"}
	config := map[string]any{"source_ip_mode": "traverse"}
	payload, _, _, _, err := service.prepareProbePayload(contracts.ProbePayload{Config: config, Sources: []contracts.Source{original}})
	if err != nil {
		t.Fatal(err)
	}
	if payload.Sources[0].IPMode != "traverse" || original.IPMode != "mcis" {
		t.Fatalf("probe sources = %#v", payload.Sources)
	}
	preview := service.inspectSource(contracts.SourcePreviewRequest{Config: config, Source: original}, false)
	if !preview.OK {
		t.Fatal(preview.Message)
	}
	if summary := mapValue(mapValue(preview.Data)["summary"]); summary["mode"] != "traverse" || summary["total_count"] != 1 {
		t.Fatalf("preview summary = %#v", summary)
	}
	mixed := []contracts.Source{original, {ID: "two", IPMode: "traverse"}}
	legacy, _, warnings, _, err := service.prepareProbePayload(contracts.ProbePayload{Config: map[string]any{"sources": mixed}, Sources: mixed})
	if err != nil || legacy.Sources[0].IPMode != "mcis" || len(warnings) == 0 {
		t.Fatalf("legacy sources=%#v warnings=%#v err=%v", legacy.Sources, warnings, err)
	}
}

func TestSourceGroupModeSanitizationAndArchive(t *testing.T) {
	defaults := probecore.DefaultConfigSnapshot(probecore.ConfigSnapshotOptions{})
	if len(sources.SourcesFromAny(defaults["sources"])) != 0 {
		t.Fatal("new installations must choose a source type before creating a source")
	}
	blankDraft := probecore.SanitizeConfigSnapshot(map[string]any{"sources": []map[string]any{{"kind": "url", "url": ""}}}, probecore.ConfigSnapshotOptions{})
	if len(sources.SourcesFromAny(blankDraft["sources"])) != 1 {
		t.Fatal("existing blank source drafts must be retained")
	}
	mixed := []map[string]any{{"ip_mode": "mcis"}, {"ip_mode": "traverse"}}
	legacy := probecore.SanitizeConfigSnapshot(map[string]any{"sources": mixed}, probecore.ConfigSnapshotOptions{})
	if legacy["source_ip_mode"] != "" || sources.SourcesFromAny(legacy["sources"])[0].IPMode != "mcis" {
		t.Fatalf("legacy snapshot = %#v", legacy)
	}
	unified := probecore.SanitizeConfigSnapshot(map[string]any{"source_ip_mode": "traverse", "sources": mixed}, probecore.ConfigSnapshotOptions{})
	for _, source := range sources.SourcesFromAny(unified["sources"]) {
		if source.IPMode != "traverse" {
			t.Fatalf("unified source = %#v", source)
		}
	}
	store := sources.DefaultSourceProfileStoreFromSnapshot(map[string]any{"source_ip_mode": "mcis", "sources": []contracts.Source{}}, nil, sources.DefaultSourceProfilesSchemaVersion)
	store = sources.NormalizeSourceProfileStoreForSave(store, sources.DefaultSourceProfilesSchemaVersion, "now", nil)
	if store.Items[0].IPMode != "mcis" {
		t.Fatalf("archive empty group mode = %#v", store)
	}
}

func TestLoadSourceProfileStoreDeduplicatesIDsButPreservesNames(t *testing.T) {
	path := filepath.Join(t.TempDir(), "profiles.json")
	data := `{"active_profile_id":"source-profile-recent-run","items":[{"id":"source-profile-recent-run","name":"最近运行输入源","sources":[{"id":"latest"}]},{"id":"source-profile-recent-run","name":"最近运行输入源","sources":[{"id":"stale"}]},{"id":"named-copy","name":"最近运行输入源","sources":[]}]}`
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}

	store, err := sources.LoadSourceProfileStore(path, sources.DefaultSourceProfilesSchemaVersion)
	if err != nil {
		t.Fatal(err)
	}
	if len(store.Items) != 2 || store.Items[0].Sources[0].ID != "latest" {
		t.Fatalf("source profiles = %#v, want first recent item plus distinct ID", store.Items)
	}
}

func TestMissingSourceProfileStoreInheritsCurrentGroupSettings(t *testing.T) {
	service := NewService(ServiceOptions{
		Storage:      StorageLayout{Root: t.TempDir(), ConfigFileName: "config.json", SourceProfilesFile: "profiles.json"},
		ConfigPolicy: ConfigPolicy{DefaultSnapshot: func() map[string]any { return map[string]any{"sources": []contracts.Source{}} }},
	})
	if _, err := service.SaveConfig(map[string]any{"sources": []contracts.Source{{
		ID: "legacy", Kind: "inline", Content: "1.1.1.1", Enabled: true,
		ColoFilter: "JP,HKG", ColoFilterMode: "deny",
	}}}); err != nil {
		t.Fatal(err)
	}

	store := service.LoadSourceProfiles().Data.(contracts.SourceProfileStore)
	profile := store.Items[0]
	if profile.ColoFilter != "JP,HKG" || profile.ColoFilterMode != "deny" {
		t.Fatalf("migrated group filter = %q/%q", profile.ColoFilter, profile.ColoFilterMode)
	}
	if len(profile.Sources) != 1 || profile.Sources[0].ColoFilter != "JP,HKG" {
		t.Fatalf("migrated group sources = %#v", profile.Sources)
	}
}

func TestSaveSourceProfileUsesGroupColoFilterForAllSources(t *testing.T) {
	service := NewService(ServiceOptions{
		Storage:      StorageLayout{Root: t.TempDir(), ConfigFileName: "config.json", SourceProfilesFile: "profiles.json"},
		ConfigPolicy: ConfigPolicy{DefaultSnapshot: func() map[string]any { return map[string]any{"sources": []contracts.Source{}} }},
	})
	result := service.SaveSourceProfile(SourceProfileSaveRequest{
		Name: "group", ProfileID: "group", ColoFilter: "JP,HKG", ColoFilterMode: "deny",
		Sources: []contracts.Source{
			{ID: "one", ColoFilter: "US", ColoFilterMode: "allow"},
			{ID: "two", ColoFilter: "EU", ColoFilterMode: "deny"},
		},
	})
	if !result.OK {
		t.Fatal(result.Message)
	}
	store := result.Data.(contracts.SourceProfileStore)
	profile := store.Items[0]
	if profile.ColoFilter != "JP,HKG" || profile.ColoFilterMode != "deny" {
		t.Fatalf("group filter = %q/%q", profile.ColoFilter, profile.ColoFilterMode)
	}
	for _, source := range profile.Sources {
		if source.ColoFilter != profile.ColoFilter || source.ColoFilterMode != profile.ColoFilterMode {
			t.Fatalf("source filter = %q/%q, want group filter", source.ColoFilter, source.ColoFilterMode)
		}
	}
}

func TestLoadSourceProfilesSeedsAndBackfillsDefaultV4AndV6Groups(t *testing.T) {
	dir := t.TempDir()
	service := NewService(ServiceOptions{
		Storage:      StorageLayout{Root: dir, ConfigFileName: "config.json", SourceProfilesFile: "profiles.json"},
		ConfigPolicy: ConfigPolicy{DefaultSnapshot: func() map[string]any { return map[string]any{"sources": []contracts.Source{}} }},
	})

	loaded := service.Invoke("config.load", `{}`)
	if !loaded.OK {
		t.Fatal(loaded.Message)
	}
	data := loaded.Data.(map[string]any)
	store := data["source_profiles"].(contracts.SourceProfileStore)
	if store.ActiveProfileID != sources.DefaultV4SourceProfileID || len(store.Items) != 2 {
		t.Fatalf("fresh install store = %#v, want 默认组V4 & 默认组V6", store)
	}
	if store.Items[0].Name != "默认组V4" || store.Items[0].Sources[0].URL != "https://cdn.jsdelivr.net/gh/XIU2/CloudflareSpeedTest@master/ip.txt" {
		t.Fatalf("default v4 profile = %#v", store.Items[0])
	}
	if store.Items[1].Name != "默认组V6" || store.Items[1].Sources[0].URL != "https://cdn.jsdelivr.net/gh/XIU2/CloudflareSpeedTest@master/ipv6.txt" {
		t.Fatalf("default v6 profile = %#v", store.Items[1])
	}

	// 已有自定义输入组时自动补齐缺失默认组，且不覆盖原有组或激活项。
	customStore := contracts.SourceProfileStore{
		ActiveProfileID: "custom-1",
		Items: []contracts.SourceProfileItem{
			{ID: "custom-1", Name: "自定义组", IPMode: "mcis", Sources: []contracts.Source{{ID: "c1", Kind: "inline", Content: "1.1.1.1", Enabled: true, IPMode: "mcis"}}},
		},
		SchemaVersion: sources.DefaultSourceProfilesSchemaVersion,
	}
	if err := sources.SaveSourceProfileStore(filepath.Join(dir, "profiles.json"), customStore, sources.DefaultSourceProfilesSchemaVersion); err != nil {
		t.Fatal(err)
	}
	reloaded := service.LoadSourceProfiles()
	if !reloaded.OK {
		t.Fatal(reloaded.Message)
	}
	backfilled := reloaded.Data.(contracts.SourceProfileStore)
	if backfilled.ActiveProfileID != "custom-1" || len(backfilled.Items) != 3 {
		t.Fatalf("backfilled store = %#v, want custom-1 active + 2 default groups", backfilled)
	}
	if backfilled.Items[0].Name != "自定义组" || backfilled.Items[1].Name != "默认组V4" || backfilled.Items[2].Name != "默认组V6" {
		t.Fatalf("backfilled items order/names = %#v", backfilled.Items)
	}
}

func TestInactiveSourceContentIsClearedAcrossSnapshotAndProfiles(t *testing.T) {
	sanitized := probecore.SanitizeConfigSnapshot(map[string]any{
		"sources": []map[string]any{
			{"id": "u1", "kind": "url", "url": "https://example.com/a.txt", "content": "stale-url"},
			{"id": "f1", "kind": "file", "path": "/tmp/a.txt", "content": "stale-file"},
			{"id": "i1", "kind": "inline", "content": "1.1.1.1"},
		},
	}, probecore.ConfigSnapshotOptions{})
	got := sources.SourcesFromAny(sanitized["sources"])
	if got[0].Content != "" || got[1].Content != "" || got[2].Content != "1.1.1.1" {
		t.Fatalf("sanitized source contents = %#v", got)
	}

	path := filepath.Join(t.TempDir(), "profiles.json")
	store := contracts.SourceProfileStore{
		ActiveProfileID: "p1",
		Items: []contracts.SourceProfileItem{{
			ID: "p1",
			Sources: []contracts.Source{
				{ID: "u1", Kind: "url", URL: "https://example.com/a.txt", Content: "stale-url"},
				{ID: "i1", Kind: "inline", Content: "1.0.0.1"},
			},
		}},
	}
	if err := sources.SaveSourceProfileStore(path, store, sources.DefaultSourceProfilesSchemaVersion); err != nil {
		t.Fatal(err)
	}
	loaded, err := sources.LoadSourceProfileStore(path, sources.DefaultSourceProfilesSchemaVersion)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Items[0].Sources[0].Content != "" || loaded.Items[0].Sources[1].Content != "1.0.0.1" {
		t.Fatalf("loaded profile contents = %#v", loaded.Items[0].Sources)
	}
}
