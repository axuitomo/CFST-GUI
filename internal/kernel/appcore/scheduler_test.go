package appcore

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/contracts"
	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/scheduler"
	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/sources"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/fileio"
)

func TestNextSchedulerRunUsesEarliestValidRule(t *testing.T) {
	location := time.FixedZone("test", 8*60*60)
	now := time.Date(2026, 5, 9, 10, 30, 0, 0, location)
	got := NextSchedulerRun(now, time.Time{}, SchedulerTimingConfig{Enabled: true, IntervalMinutes: 120, DailyTimes: []string{"10：45"}})
	want := time.Date(2026, 5, 9, 10, 45, 0, 0, location)
	if !got.Equal(want) {
		t.Fatalf("NextSchedulerRun() = %v, want %v", got, want)
	}
}

func TestSchedulerConfigFromSnapshotUsesSharedSupersetAndLegacyFieldNames(t *testing.T) {
	config := scheduler.SchedulerConfigFromSnapshot(map[string]any{
		"scheduler": map[string]any{
			"enabled":                    true,
			"intervalMinutes":            30,
			"daily_times":                "08:00，20:30",
			"autoDnsPush":                false,
			"configSource":               "draft_preferred",
			"postRunSourceProfileAction": "update_recent_run_source_profile",
		},
	}, SchedulerConfig{AutoDNSPush: true, AutoGitHubExport: true, SkipIfActive: true, ConfigSource: "saved"})
	if !config.Enabled || config.IntervalMinutes != 30 || len(config.DailyTimes) != 2 {
		t.Fatalf("timing config = %#v", config)
	}
	if config.AutoDNSPush || !config.AutoGitHubExport || !config.SkipIfActive {
		t.Fatalf("workflow defaults = %#v", config)
	}
	if config.ConfigSource != "draft_preferred" || config.PostRunSourceProfileAction != "update_recent_run_source_profile" {
		t.Fatalf("capability superset = %#v", config)
	}
}

func TestApplySchedulerSourceProfileActionCreatesUpdatesAndSkips(t *testing.T) {
	now := time.Date(2026, time.August, 8, 12, 0, 0, 0, time.UTC)
	store, status, changed := sources.ApplySchedulerSourceProfileAction(contracts.SourceProfileStore{}, []contracts.Source{{ID: "source-1"}}, SchedulerSourceProfileActionUpdate, now)
	if status != "created" || !changed || len(store.Items) != 1 || store.Items[0].ID != sources.RecentRunSourceProfileID {
		t.Fatalf("create = %#v, %q, %v", store, status, changed)
	}
	store, status, changed = sources.ApplySchedulerSourceProfileAction(store, []contracts.Source{{ID: "source-2"}}, SchedulerSourceProfileActionUpdate, now.Add(time.Minute))
	if status != "updated" || !changed || len(store.Items) != 1 || store.Items[0].Sources[0].ID != "source-2" {
		t.Fatalf("update = %#v, %q, %v", store, status, changed)
	}
	unchanged, status, changed := sources.ApplySchedulerSourceProfileAction(store, nil, "none", now)
	if status != "skipped" || changed || unchanged.Items[0].Sources[0].ID != "source-2" {
		t.Fatalf("skip = %#v, %q, %v", unchanged, status, changed)
	}
}

func TestApplySchedulerSourceProfileActionReusesMatchingProfileWithoutDuplicating(t *testing.T) {
	now := time.Date(2026, time.August, 8, 12, 0, 0, 0, time.UTC)
	large := "1.1.1.1\n"
	source := contracts.Source{ID: "local", Name: "本地", Kind: "inline", Content: large, Enabled: true, IPMode: "traverse"}
	store := contracts.SourceProfileStore{
		ActiveProfileID: "custom",
		Items: []contracts.SourceProfileItem{
			{ID: "other", Name: "Other", IPMode: "traverse", Sources: []contracts.Source{{ID: "u1", Kind: "url", URL: "https://example.com/ip.txt", Enabled: true, IPMode: "traverse"}}},
			{ID: "custom", Name: "Custom", IPMode: "traverse", ColoFilterMode: "allow", Sources: []contracts.Source{source}},
		},
	}

	// Active profile matches (ignoring ephemeral fetch metadata): do not create recent-run duplicate.
	withRuntimeStatus := source
	withRuntimeStatus.LastFetchedAt = now.Format(time.RFC3339)
	withRuntimeStatus.LastFetchedCount = 10
	withRuntimeStatus.StatusText = "ok"
	sameStore, status, changed := sources.ApplySchedulerSourceProfileAction(store, []contracts.Source{withRuntimeStatus}, SchedulerSourceProfileActionUpdate, now)
	if status != "unchanged" || changed || sameStore.ActiveProfileID != "custom" || len(sameStore.Items) != 2 {
		t.Fatalf("unchanged = %#v, %q, %v", sameStore, status, changed)
	}

	// Different active profile, but another saved profile matches: switch active pointer without cloning.
	store.ActiveProfileID = "other"
	reusedStore, status, changed := sources.ApplySchedulerSourceProfileAction(store, []contracts.Source{source}, SchedulerSourceProfileActionUpdate, now)
	if status != "reused" || !changed || reusedStore.ActiveProfileID != "custom" || len(reusedStore.Items) != 2 {
		t.Fatalf("reused = %#v, %q, %v", reusedStore, status, changed)
	}

	// Diverged sources still create source-profile-recent-run and activate it.
	diverged := source
	diverged.Content = "2.2.2.2"
	createdStore, status, changed := sources.ApplySchedulerSourceProfileAction(store, []contracts.Source{diverged}, SchedulerSourceProfileActionUpdate, now)
	if status != "created" || !changed || createdStore.ActiveProfileID != sources.RecentRunSourceProfileID || len(createdStore.Items) != 3 {
		t.Fatalf("diverged create = %#v, %q, %v", createdStore, status, changed)
	}

	// Diverged snapshot source_ip_mode must not match existing traverse profile.
	modeDiverged, status, changed := sources.ApplySchedulerSourceProfileActionWithMode(store, []contracts.Source{source}, SchedulerSourceProfileActionUpdate, "mcis", now)
	if status != "created" || !changed || modeDiverged.ActiveProfileID != sources.RecentRunSourceProfileID || modeDiverged.Items[2].IPMode != "mcis" {
		t.Fatalf("mode diverged create = %#v, %q, %v", modeDiverged, status, changed)
	}
}

func TestServiceSelectSchedulerConfigSupportsDraftPreferredAndPayload(t *testing.T) {
	root := t.TempDir()
	layout := StorageLayout{Root: root, ConfigFileName: "config.json", DraftFileName: "draft.json"}
	service := NewService(ServiceOptions{Storage: layout})
	if err := os.MkdirAll(filepath.Dir(layout.ConfigPath()), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := fileio.WriteFileAtomic(layout.ConfigPath(), []byte(`{"saved_at":"2026-08-08T10:00:00Z","config_snapshot":{"source":"saved"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := fileio.WriteFileAtomic(layout.DraftPath(), []byte(`{"saved_at":"2026-08-08T10:00:01Z","config_snapshot":{"source":"draft"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	selection, err := service.SelectSchedulerConfig("draft_preferred", nil)
	if err != nil || selection.Source != "draft" || selection.Snapshot["source"] != "draft" {
		t.Fatalf("draft selection = %#v, %v", selection, err)
	}
	selection, err = service.SelectSchedulerConfig("payload", map[string]any{"source": "payload"})
	if err != nil || selection.Source != "payload" || selection.Snapshot["source"] != "payload" {
		t.Fatalf("payload selection = %#v, %v", selection, err)
	}
}

func TestServiceSchedulerStatusRepositoryReadsLegacyAndWritesSuperset(t *testing.T) {
	layout := StorageLayout{Root: t.TempDir(), SchedulerFileName: "scheduler-status.json"}
	service := NewService(ServiceOptions{Storage: layout})
	legacy := []byte(`{"enabled":true,"last_task_id":"legacy-task","config_source":"saved"}`)
	if err := fileio.WriteFileAtomic(layout.SchedulerPath(), legacy, 0o600); err != nil {
		t.Fatal(err)
	}
	status, existed, err := service.LoadSchedulerStatus()
	if err != nil || !existed || status.LastTaskID != "legacy-task" || status.LastSourceProfileAction != "" {
		t.Fatalf("legacy status = %#v, %v, %v", status, existed, err)
	}
	status.LastSourceProfileAction = "updated"
	if err := service.SaveSchedulerStatus(status); err != nil {
		t.Fatal(err)
	}
	reloaded, existed, err := service.LoadSchedulerStatus()
	if err != nil || !existed || reloaded.LastSourceProfileAction != "updated" {
		t.Fatalf("reloaded status = %#v, %v, %v", reloaded, existed, err)
	}
}

func TestCanaryScheduleUsesProvidedTimeLocation(t *testing.T) {
	service := NewService(ServiceOptions{Storage: StorageLayout{Root: t.TempDir()}})
	snapshot := map[string]any{
		"canary_ops": map[string]any{
			"enabled":            true,
			"level3_daily_times": []string{"09:00"},
		},
		"ui": map[string]any{
			"utc_offset_minutes": 480, // legacy field is ignored; system/process timezone wins
		},
	}
	cfg := service.CanaryOpsConfig(snapshot)
	loc := time.FixedZone("UTC-5", -5*3600)
	// 08:50 at the runtime's local zone: next 09:00 must fire 10 minutes later in that zone.
	nowLocal := time.Date(2026, 12, 6, 8, 50, 0, 0, loc)
	plan := service.NextCanaryRunFromStatus(nowLocal, SchedulerStatus{}, cfg)
	want := time.Date(2026, 12, 6, 9, 0, 0, 0, loc)
	if !plan.NextRunAt.Equal(want) {
		t.Fatalf("NextRunAt = %v, want %v (09:00 local)", plan.NextRunAt, want)
	}
}
func TestResolveDueCanaryLevelIgnoresEarlyWakeWhenNextRunInFuture(t *testing.T) {
	now := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
	status := SchedulerStatus{
		Level1NextRunAt: now.Add(5 * time.Minute).Format(time.RFC3339),
		NextRunLevel:    "level1",
	}
	cfg := CanaryOpsConfig{Enabled: true, Level1IntervalMinutes: 10}
	if got := ResolveDueCanaryLevel(now, status, cfg, ""); got != "" {
		t.Fatalf("ResolveDueCanaryLevel() = %q, want empty for early wake", got)
	}
	if got := ResolveDueCanaryLevel(now, status, cfg, "level2"); got != "level2" {
		t.Fatalf("requested level = %q, want level2", got)
	}
	status.Level1NextRunAt = now.Add(-time.Second).Format(time.RFC3339)
	if got := ResolveDueCanaryLevel(now, status, cfg, ""); got != "level1" {
		t.Fatalf("due level = %q, want level1", got)
	}
}

func TestComputeCanarySchedulePreservesInitialIntervalAndPeakEndBoundary(t *testing.T) {
	loc := time.FixedZone("CST", 8*3600)
	now := time.Date(2026, 12, 19, 10, 0, 0, 0, loc)
	existing := now.Add(3 * time.Minute).Format(time.RFC3339)
	cfg := CanaryOpsConfig{Enabled: true, Level1IntervalMinutes: 10}
	plan := ComputeCanarySchedule(now, SchedulerStatus{Level1NextRunAt: existing}, cfg)
	if got := plan.Level1NextRunAt.Format(time.RFC3339); got != existing {
		t.Fatalf("expected initial future run preserved (%s), got %s", existing, got)
	}
	// Shortening the interval recomputes down to now+2m.
	cfg.Level1IntervalMinutes = 2
	plan = ComputeCanarySchedule(now, SchedulerStatus{Level1NextRunAt: existing}, cfg)
	want := now.Add(2 * time.Minute).Format(time.RFC3339)
	if got := plan.Level1NextRunAt.Format(time.RFC3339); got != want {
		t.Fatalf("expected shortened interval to recompute (%s), got %s", want, got)
	}
	beforePeak := time.Date(2026, 12, 19, 19, 15, 0, 0, loc)
	if got := scheduler.NextCanaryPeakEnd(beforePeak); got.Day() != 19 || got.Hour() != 1 {
		t.Fatalf("NextCanaryPeakEnd(19:15) = %v, want same day 01:00", got)
	}
	inPeak := time.Date(2026, 12, 19, 19, 30, 0, 0, loc)
	if got := scheduler.NextCanaryPeakEnd(inPeak); got.Day() != 20 || got.Hour() != 1 {
		t.Fatalf("NextCanaryPeakEnd(19:30) = %v, want next day 01:00", got)
	}
}

func TestSchedulerCompletionMessageCoversCombinedOutcomes(t *testing.T) {
	if got := scheduler.SchedulerCompletionMessage("", "completed", "completed"); got == "" || got == "定时测速已完成。" {
		t.Fatalf("unexpected completed/completed message: %q", got)
	}
	failedBoth := scheduler.SchedulerCompletionMessage("", "failed", "failed")
	if failedBoth != "定时测速已完成，DNS 推送与 GitHub 导出失败。" && failedBoth != "Scheduled speed test completed; DNS push and GitHub export failed." {
		t.Fatalf("unexpected failed/failed message: %q", failedBoth)
	}
	dnsPartialGhFailed := scheduler.SchedulerCompletionMessage("", "partial", "failed")
	if dnsPartialGhFailed != "定时测速已完成，DNS 推送部分完成，GitHub 导出失败。" && dnsPartialGhFailed != "Scheduled speed test completed; DNS push partially completed; GitHub export failed." {
		t.Fatalf("unexpected partial/failed message: %q", dnsPartialGhFailed)
	}
}

func TestCanaryOpsDisabledDoesNotReactivateFromStaleScheduler(t *testing.T) {
	cfg := scheduler.CanaryOpsConfigFromSnapshot(map[string]any{
		"canary_ops": map[string]any{"enabled": false},
		"scheduler":  map[string]any{"enabled": true, "interval_minutes": 60},
	}, SchedulerConfig{SkipIfActive: true, AutoDNSPush: true, AutoGitHubExport: true})
	if cfg.Enabled {
		t.Fatalf("disabled canary_ops was reactivated from stale scheduler: %#v", cfg)
	}
}

func TestComputeCanaryScheduleHandlesCooldownAndPendingWakeup(t *testing.T) {
	loc := time.FixedZone("CST", 8*3600)
	now := time.Date(2026, 12, 19, 10, 0, 0, 0, loc)
	cooldownEnd := now.Add(25 * time.Minute)
	// Wakeup-only Level 3 with pending wakeup during cooldown plans Level3NextRunAt at cooldown end.
	cfg := CanaryOpsConfig{Enabled: true, Level1IntervalMinutes: 10}
	plan := ComputeCanarySchedule(now, SchedulerStatus{
		CooldownUntil:       cooldownEnd.Format(time.RFC3339),
		Level3WakeupPending: true,
	}, cfg)
	if !plan.Level3NextRunAt.Equal(cooldownEnd) {
		t.Fatalf("pending Level3NextRunAt = %v, want %v", plan.Level3NextRunAt, cooldownEnd)
	}
	// Scheduled Level 3 earlier than cooldownEnd is deferred until cooldownEnd.
	cfgScheduled := CanaryOpsConfig{Enabled: true, Level3IntervalMinutes: 10}
	planDeferred := ComputeCanarySchedule(now, SchedulerStatus{
		CooldownUntil: cooldownEnd.Format(time.RFC3339),
	}, cfgScheduled)
	if !planDeferred.Level3NextRunAt.Equal(cooldownEnd) {
		t.Fatalf("deferred Level3NextRunAt = %v, want %v", planDeferred.Level3NextRunAt, cooldownEnd)
	}
	// Pending wakeup whose cooldown ends inside peak hours defers to 01:00 next day.
	peakNow := time.Date(2026, 12, 19, 19, 20, 0, 0, loc)
	peakCooldownEnd := peakNow.Add(20 * time.Minute)
	cfgPeak := CanaryOpsConfig{Enabled: true, Level1IntervalMinutes: 10, DisableLevel3DuringPeakHours: true}
	planPeak := ComputeCanarySchedule(peakNow, SchedulerStatus{
		CooldownUntil:       peakCooldownEnd.Format(time.RFC3339),
		Level3WakeupPending: true,
	}, cfgPeak)
	wantPeakEnd := time.Date(2026, 12, 20, 1, 0, 0, 0, loc)
	if !planPeak.Level3NextRunAt.Equal(wantPeakEnd) {
		t.Fatalf("peak-deferred pending Level3NextRunAt = %v, want %v", planPeak.Level3NextRunAt, wantPeakEnd)
	}
	// Pending wakeup skipped due to active runtime backs off 1 minute (even if Level 1 subsequently skips).
	skippedAt := now.Add(25 * time.Minute)
	planSkipped := ComputeCanarySchedule(skippedAt.Add(time.Second), SchedulerStatus{
		CooldownUntil:       cooldownEnd.Format(time.RFC3339),
		LastProbeStatus:     "skipped",
		LastRunAt:           skippedAt.Format(time.RFC3339),
		LastRunLevel:        "level1",
		Level3WakeupPending: true,
	}, cfg)
	wantRetry := skippedAt.Add(time.Minute)
	if !planSkipped.Level3NextRunAt.Equal(wantRetry) {
		t.Fatalf("skipped pending Level3NextRunAt = %v, want %v", planSkipped.Level3NextRunAt, wantRetry)
	}
}
