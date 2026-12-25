package appcore

import (
	"testing"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/contracts"
	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/sources"
)

func TestServiceInvokeManagesSourceProfilesAndConfigTogether(t *testing.T) {
	now := time.Date(2026, 8, 8, 12, 30, 0, 0, time.UTC)
	service := NewService(ServiceOptions{
		Clock: func() time.Time { return now },
		Storage: StorageLayout{
			Root:               t.TempDir(),
			ConfigFileName:     "desktop-config.json",
			SourceProfilesFile: "source-profiles.json",
		},
		ConfigPolicy: ConfigPolicy{
			DefaultSnapshot: func() map[string]any { return map[string]any{"sources": []any{}} },
		},
	})

	saved := service.Invoke("source_profiles.save", `{
		"name":"primary",
		"profile_id":"profile-1",
		"sources":[{"id":"source-1","name":"inline","kind":"inline","content":"1.1.1.1","enabled":true}]
	}`)
	if !saved.OK || saved.Code != "SOURCE_PROFILE_SAVE_OK" {
		t.Fatalf("save result = %#v", saved)
	}
	store, ok := saved.Data.(contracts.SourceProfileStore)
	if !ok || store.ActiveProfileID != "profile-1" || len(store.Items) != 1 {
		t.Fatalf("saved store = %#v", saved.Data)
	}
	if store.Items[0].CreatedAt != now.Format(time.RFC3339) || store.SchemaVersion != sources.DefaultSourceProfilesSchemaVersion {
		t.Fatalf("saved profile metadata = %#v", store.Items[0])
	}

	loaded, err := service.LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	loadedSources := sources.SourcesFromAny(loaded.Snapshot["sources"])
	if len(loadedSources) != 1 || loadedSources[0].ID != "source-1" {
		t.Fatalf("config sources = %#v", loadedSources)
	}

	updated := service.Invoke("source_profiles.update_current", `{
		"profile_id":"profile-1",
		"sources":[{"id":"source-2","name":"updated","kind":"inline","content":"2.2.2.2","enabled":true}]
	}`)
	if !updated.OK || updated.Code != "SOURCE_PROFILE_UPDATE_OK" {
		t.Fatalf("update result = %#v", updated)
	}

	deleted := service.Invoke("source_profiles.delete", `{"profile_id":"profile-1"}`)
	if !deleted.OK || deleted.Code != "SOURCE_PROFILE_DELETE_OK" {
		t.Fatalf("delete result = %#v", deleted)
	}
	store, ok = deleted.Data.(contracts.SourceProfileStore)
	if !ok || store.ActiveProfileID != sources.DefaultSourceProfileID || len(store.Items) != 1 {
		t.Fatalf("deleted store = %#v", deleted.Data)
	}
}

func TestServiceInvokeSourceProfilesUsesTypedPayloadErrors(t *testing.T) {
	service := NewService(ServiceOptions{Storage: StorageLayout{Root: t.TempDir(), ConfigFileName: "config.json", SourceProfilesFile: "profiles.json"}})
	invalid := service.Invoke("source_profiles.save", `{`)
	if invalid.OK || invalid.Code != "SOURCE_PROFILE_INVALID" {
		t.Fatalf("invalid result = %#v", invalid)
	}
	if result := service.Invoke("source_profiles.switch", `{}`); result.OK || result.Code != "SOURCE_PROFILE_INVALID" {
		t.Fatalf("missing profile result = %#v", result)
	}
}

func TestSwitchSourceProfileSyncsColoFilterDiscardsDraftAndRunsHook(t *testing.T) {
	now := time.Date(2026, 8, 8, 12, 30, 0, 0, time.UTC)
	hookCalls := 0
	service := NewService(ServiceOptions{
		Clock:           func() time.Time { return now },
		ConfigSavedHook: func(map[string]any) { hookCalls++ },
		Storage: StorageLayout{
			Root:               t.TempDir(),
			ConfigFileName:     "desktop-config.json",
			DraftFileName:      "desktop-draft.json",
			SourceProfilesFile: "source-profiles.json",
		},
		ConfigPolicy: ConfigPolicy{
			DefaultSnapshot: func() map[string]any { return map[string]any{"sources": []any{}} },
		},
	})
	if _, err := service.SaveDraft(map[string]any{"sources": []any{}}); err != nil {
		t.Fatal(err)
	}
	if res := service.SaveSourceProfile(SourceProfileSaveRequest{
		Name:           "filtered",
		ProfileID:      "p-colo",
		ColoFilter:     "HKG,SJC",
		ColoFilterMode: "deny",
		Sources:        []contracts.Source{{ID: "s1", Name: "inline", Kind: "inline", Content: "1.1.1.1", Enabled: true}},
	}); !res.OK {
		t.Fatalf("save failed: %#v", res)
	}
	if service.DraftStatus().Exists || hookCalls != 1 {
		t.Fatalf("after SaveSourceProfile: draft=%v hookCalls=%d, want false/1", service.DraftStatus().Exists, hookCalls)
	}
	if _, err := service.SaveDraft(map[string]any{"sources": []any{}}); err != nil {
		t.Fatal(err)
	}
	if res := service.UpdateCurrentSourceProfile(SourceProfileUpdateRequest{
		ProfileID:      "p-colo",
		ColoFilter:     "HKG,SJC",
		ColoFilterMode: "deny",
		Sources:        []contracts.Source{{ID: "s1", Name: "inline", Kind: "inline", Content: "1.1.1.1", Enabled: true}},
	}); !res.OK {
		t.Fatalf("update failed: %#v", res)
	}
	if service.DraftStatus().Exists || hookCalls != 2 {
		t.Fatalf("after UpdateCurrentSourceProfile: draft=%v hookCalls=%d, want false/2", service.DraftStatus().Exists, hookCalls)
	}
	if _, err := service.SaveDraft(map[string]any{"sources": []any{}}); err != nil {
		t.Fatal(err)
	}
	switched := service.SwitchSourceProfile(SourceProfileSelectRequest{ProfileID: "p-colo"})
	if !switched.OK {
		t.Fatalf("switch failed: %#v", switched)
	}
	if service.DraftStatus().Exists || hookCalls != 3 {
		t.Fatalf("after SwitchSourceProfile: draft=%v hookCalls=%d, want false/3", service.DraftStatus().Exists, hookCalls)
	}
	loaded, err := service.LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	gotSources := sources.SourcesFromAny(loaded.Snapshot["sources"])
	if len(gotSources) != 1 || gotSources[0].ColoFilter != "HKG,SJC" || gotSources[0].ColoFilterMode != "deny" {
		t.Fatalf("switched sources = %#v, want colo filter synced", gotSources)
	}
	if _, err := service.SaveDraft(map[string]any{"sources": []any{}}); err != nil {
		t.Fatal(err)
	}
	if res := service.DeleteSourceProfile(SourceProfileSelectRequest{ProfileID: "p-colo"}); !res.OK {
		t.Fatalf("delete failed: %#v", res)
	}
	if service.DraftStatus().Exists || hookCalls != 4 {
		t.Fatalf("after DeleteSourceProfile: draft=%v hookCalls=%d, want false/4", service.DraftStatus().Exists, hookCalls)
	}
}
