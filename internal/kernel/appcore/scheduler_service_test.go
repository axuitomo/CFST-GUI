package appcore

import (
	"context"
	"net"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/contracts"
	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/notify"
	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/sources"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/probecore"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/task"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/utils"
)

func TestServiceSchedulerRunSkipsActiveTaskAndClearsProgress(t *testing.T) {
	service := newSchedulerServiceForTest(t, func() (utils.PingDelaySet, error) { return nil, nil })
	snapshot := schedulerSnapshotForTest(true)
	if _, err := service.SaveConfig(snapshot); err != nil {
		t.Fatal(err)
	}
	if err := service.SaveSchedulerStatus(SchedulerStatus{
		UploadInputCount:        2,
		UploadFilteredCount:     2,
		CloudflareUploadCount:   2,
		GitHubUploadCount:       1,
		LastSourceProfileAction: "updated",
		UploadNotification:      &contracts.UploadNotification{Status: notify.UploadNotificationStatusCompleted},
	}); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := service.runtime.Start("manual-task"); !ok {
		t.Fatal("failed to start active task")
	}
	defer service.runtime.Clear("manual-task")

	result := service.RunScheduledProbe(context.Background(), SchedulerRunRequest{TaskID: "scheduled-task"})
	if !result.OK || result.Code != "SCHEDULER_RUN_SKIPPED" {
		t.Fatalf("scheduler result = %#v", result)
	}
	status := result.Data.(SchedulerStatus)
	if status.LastProbeStatus != "skipped" || status.WorkflowStage != "skipped" {
		t.Fatalf("status = %#v", status)
	}
	if status.UploadInputCount != 0 || status.UploadFilteredCount != 0 || status.CloudflareUploadCount != 0 || status.GitHubUploadCount != 0 || status.UploadNotification != nil || status.LastSourceProfileAction != "" {
		t.Fatalf("stale progress was not cleared: %#v", status)
	}
}

func TestServiceSchedulerRunTreatsConcurrentProbeAsSkipped(t *testing.T) {
	service := newSchedulerServiceForTest(t, func() (utils.PingDelaySet, error) { return nil, nil })
	snapshot := schedulerSnapshotForTest(true)
	mapValue(snapshot["scheduler"])["skip_if_active"] = false
	if _, err := service.SaveConfig(snapshot); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := service.runtime.Start("manual-task"); !ok {
		t.Fatal("failed to start active task")
	}
	defer service.runtime.Clear("manual-task")

	result := service.RunScheduledProbe(context.Background(), SchedulerRunRequest{TaskID: "scheduled-race"})
	if !result.OK || result.Code != "SCHEDULER_RUN_SKIPPED" {
		t.Fatalf("scheduler result = %#v", result)
	}
	status := result.Data.(SchedulerStatus)
	if status.LastProbeStatus != "skipped" || status.WorkflowStage != "skipped" || strings.Contains(status.LastMessage, "already running") {
		t.Fatalf("status = %#v, want skipped status without a raw probe error", status)
	}
}

func TestServiceSchedulerRunCompletesCoreWorkflowAndNotification(t *testing.T) {
	service := newSchedulerServiceForTest(t, func() (utils.PingDelaySet, error) { return utils.PingDelaySet{}, nil })
	var events []ProbeEvent
	service.SetEventSink(EventSinkFunc(func(_ context.Context, event ProbeEvent) { events = append(events, event) }))
	if _, err := service.SaveConfig(schedulerSnapshotForTest(true)); err != nil {
		t.Fatal(err)
	}
	result := service.RunScheduledProbe(context.Background(), SchedulerRunRequest{TaskID: "scheduled-empty"})
	if !result.OK || result.Code != "SCHEDULER_RUN_COMPLETED" {
		t.Fatalf("scheduler result = %#v", result)
	}
	status := result.Data.(SchedulerStatus)
	if status.LastProbeStatus != "completed" || status.WorkflowStage != "completed" || status.LastSourceProfileAction != "created" {
		t.Fatalf("status = %#v", status)
	}
	if status.UploadNotification == nil || status.UploadNotification.Status != notify.UploadNotificationStatusSkipped {
		t.Fatalf("notification = %#v", status.UploadNotification)
	}
	// 通知要带上测速漏斗：这一条是「没有可用结果」时判断链路有没有跑过的依据。
	funnel := status.UploadNotification.Funnel
	if funnel == nil || funnel.Scanned < 1 || funnel.Candidates < 1 || funnel.Passed != 0 {
		t.Fatalf("funnel = %#v, want scanned and candidates from the probe source", funnel)
	}
	store, err := sources.LoadSourceProfileStore(service.StorageLayout().SourceProfilesPath(), sources.DefaultSourceProfilesSchemaVersion)
	if err != nil || len(store.Items) != 1 || store.ActiveProfileID != sources.RecentRunSourceProfileID {
		t.Fatalf("source profiles = %#v, %v", store, err)
	}
	foundNotification := false
	for _, event := range events {
		if event.Event == "upload.notification" {
			foundNotification = true
		}
	}
	if !foundNotification {
		t.Fatalf("events = %#v, want upload.notification", events)
	}
}

func TestServiceSchedulerCommandsUsePersistedCoreStatus(t *testing.T) {
	service := newSchedulerServiceForTest(t, func() (utils.PingDelaySet, error) { return nil, nil })
	snapshot := schedulerSnapshotForTest(true)
	if _, err := service.SaveConfig(snapshot); err != nil {
		t.Fatal(err)
	}
	refresh := service.Invoke("scheduler.refresh", `{"config_snapshot":{"scheduler":{"enabled":true,"interval_minutes":15}}}`)
	if !refresh.OK || refresh.Code != "SCHEDULER_REFRESH_OK" {
		t.Fatalf("refresh = %#v", refresh)
	}
	status := refresh.Data.(SchedulerStatus)
	if status.NextRunAt == "" || !status.Enabled {
		t.Fatalf("refreshed status = %#v", status)
	}
	loaded := service.Invoke("scheduler.status", `{}`)
	if !loaded.OK || loaded.Code != "SCHEDULER_STATUS_READY" {
		t.Fatalf("status = %#v", loaded)
	}
	if loaded.Data.(SchedulerStatus).NextRunAt != status.NextRunAt {
		t.Fatalf("persisted status = %#v, refreshed = %#v", loaded.Data, status)
	}
}

// 定时测速被终止时，启用的下游渠道记成 aborted 并照常发一条带状态的通知，
// 让「我终止了任务」和「没有可推送结果」在通知里能分开。
func TestServiceSchedulerRunReportsAbortedWhenProbeCanceled(t *testing.T) {
	service := newSchedulerServiceForTest(t, func() (utils.PingDelaySet, error) { return nil, probecore.ErrProbeCanceled })
	var events []ProbeEvent
	service.SetEventSink(EventSinkFunc(func(_ context.Context, event ProbeEvent) { events = append(events, event) }))
	snapshot := schedulerSnapshotForTest(true)
	snapshot["dns_providers"] = []map[string]any{
		{
			"id":          "cloudflare",
			"name":        "CF",
			"provider":    "cloudflare",
			"enabled":     true,
			"api_token":   "cf-test-token",
			"zone_id":     "zone-1",
			"record_name": "edge.example.com",
			"record_type": "A",
			"top_n":       2,
			"ttl":         300,
		},
	}
	canary := mapValue(snapshot["canary_ops"])
	canary["enabled"] = true
	canary["provider_ids"] = []string{"cloudflare"}
	snapshot["canary_ops"] = canary
	if _, err := service.SaveConfig(snapshot); err != nil {
		t.Fatal(err)
	}
	result := service.RunScheduledProbe(context.Background(), SchedulerRunRequest{TaskID: "scheduled-aborted"})
	if result.OK || result.Code != "SCHEDULER_RUN_ABORTED" {
		t.Fatalf("scheduler result = %#v", result)
	}
	status := result.Data.(SchedulerStatus)
	if status.LastProbeStatus != notify.UploadNotificationStatusAborted || status.WorkflowStage != "aborted" {
		t.Fatalf("status = %#v", status)
	}
	if status.LastDNSStatus != notify.UploadNotificationStatusAborted || status.LastGitHubStatus != notify.UploadNotificationStatusAborted {
		t.Fatalf("downstream status = %q/%q, want aborted", status.LastDNSStatus, status.LastGitHubStatus)
	}
	notification := status.UploadNotification
	if notification == nil || notification.Status != notify.UploadNotificationStatusAborted {
		t.Fatalf("notification = %#v, want aborted", notification)
	}
	found := false
	for _, event := range events {
		if event.Event == UploadNotificationEvent {
			found = true
		}
	}
	if !found {
		t.Fatalf("events = %#v, want %s", events, UploadNotificationEvent)
	}
}

func newSchedulerServiceForTest(t *testing.T, runTCP func() (utils.PingDelaySet, error)) *Service {
	t.Helper()
	root := t.TempDir()
	service := NewService(ServiceOptions{
		AppVersion: "test",
		Clock:      func() time.Time { return time.Date(2026, time.August, 9, 14, 0, 0, 0, time.UTC) },
		Storage:    StorageLayout{Root: root, ConfigFileName: "config.json", DraftFileName: "draft.json", SchedulerFileName: "scheduler.json", SourceProfilesFile: "profiles.json"},
		ConfigPolicy: ConfigPolicy{
			DefaultSnapshot:  func() map[string]any { return schedulerSnapshotForTest(false) },
			SanitizeSnapshot: func(snapshot map[string]any) map[string]any { return snapshot },
		},
		SchedulerDefaults:  SchedulerConfig{AutoDNSPush: true, AutoGitHubExport: true, SkipIfActive: true, ConfigSource: "saved", PostRunSourceProfileAction: SchedulerSourceProfileActionUpdate},
		ProbeConfigOptions: probecore.ConfigSnapshotOptions{IncludeSchedulerMetadata: true},
		ProbeHooks: ProbeExecutionHooks{
			RunTCP:   func(*task.Engine) (utils.PingDelaySet, error) { return runTCP() },
			RunTrace: func(_ *task.Engine, input utils.PingDelaySet) utils.PingDelaySet { return input },
			RunDownload: func(_ *task.Engine, input utils.PingDelaySet) utils.DownloadSpeedSet {
				return utils.DownloadSpeedSet(input)
			},
		},
	})
	return service
}

func TestServiceSchedulerRunSkipsEarlyWakeWhenNextRunInFuture(t *testing.T) {
	service := newSchedulerServiceForTest(t, func() (utils.PingDelaySet, error) {
		t.Fatal("probe should not run on early scheduler wake")
		return nil, nil
	})
	snapshot := schedulerSnapshotForTest(true)
	canary := mapValue(snapshot["canary_ops"])
	canary["enabled"] = true
	canary["level1_interval_minutes"] = 10
	snapshot["canary_ops"] = canary
	if _, err := service.SaveConfig(snapshot); err != nil {
		t.Fatal(err)
	}
	now := service.now()
	if err := service.SaveSchedulerStatus(SchedulerStatus{
		Enabled:         true,
		NextRunAt:       now.Add(10 * time.Minute).Format(time.RFC3339),
		NextRunLevel:    "level1",
		Level1NextRunAt: now.Add(10 * time.Minute).Format(time.RFC3339),
	}); err != nil {
		t.Fatal(err)
	}
	result := service.RunScheduledProbe(context.Background(), SchedulerRunRequest{TaskID: "scheduled-early"})
	if !result.OK || result.Code != "SCHEDULER_RUN_SKIPPED" {
		t.Fatalf("result = %#v", result)
	}
}

func TestServiceSchedulerRefreshUsesSavedOnlyAndPreservesStatusMessages(t *testing.T) {
	now := time.Date(2026, time.August, 9, 14, 0, 0, 0, time.UTC)
	service := newSchedulerServiceForTest(t, func() (utils.PingDelaySet, error) { return nil, nil })
	service.options.Clock = func() time.Time { return now }
	saved := schedulerSnapshotForTest(true)
	savedCanary := mapValue(saved["canary_ops"])
	savedCanary["enabled"] = true
	savedCanary["level3_interval_minutes"] = 15
	savedCanary["config_source"] = "draft_preferred"
	if _, err := service.SaveConfig(saved); err != nil {
		t.Fatal(err)
	}
	now = now.Add(time.Second)
	draft := schedulerSnapshotForTest(false)
	draftCanary := mapValue(draft["canary_ops"])
	draftCanary["enabled"] = false
	draftCanary["config_source"] = "draft_preferred"
	if _, err := service.SaveDraft(draft); err != nil {
		t.Fatal(err)
	}

	// Automatic refresh and run must strictly read saved config even if a newer draft exists.
	refresh := service.Invoke("scheduler.refresh", `{"failure_stage":"start_failed","failure_message":"Android blocked background start"}`)
	if !refresh.OK || refresh.Code != "SCHEDULER_REFRESH_OK" {
		t.Fatalf("refresh = %#v", refresh)
	}
	status := refresh.Data.(SchedulerStatus)
	if !status.Enabled || status.NextRunAt == "" || status.ConfigSource != "saved" || status.WorkflowStage != "start_failed" || status.LastProbeStatus != "failed" || status.LastMessage != "Android blocked background start" {
		t.Fatalf("failure refresh status = %#v", status)
	}
	runRes := service.RunScheduledProbe(context.Background(), SchedulerRunRequest{TaskID: "scheduled-saved-only"})
	if !runRes.OK || runRes.Code != "SCHEDULER_RUN_SKIPPED" {
		t.Fatalf("runRes = %#v, want saved config early-wake skip (not draft disabled)", runRes)
	}
	if !strings.Contains(runRes.Message, "尚未到下次计划执行时间") {
		t.Fatalf("runRes.Message = %q, expected early-wake skip from saved config", runRes.Message)
	}

	// Subsequent plain refresh (e.g. reopening the app) must keep failure messages visible.
	reopen := service.Invoke("scheduler.refresh", `{}`)
	reopenStatus := reopen.Data.(SchedulerStatus)
	if reopenStatus.WorkflowStage != "start_failed" || reopenStatus.LastMessage != "Android blocked background start" {
		t.Fatalf("reopen refresh overwrote start_failed: %#v", reopenStatus)
	}
	// Unknown or active failure_stage values must be clamped to start_failed so refresh cannot lock itself.
	clamped := service.Invoke("scheduler.refresh", `{"failure_stage":"probe","failure_message":"clamped error"}`)
	clampedStatus := clamped.Data.(SchedulerStatus)
	if clampedStatus.WorkflowStage != "start_failed" || clampedStatus.LastProbeStatus != "failed" || clampedStatus.LastMessage != "clamped error" {
		t.Fatalf("clamped refresh status = %#v", clampedStatus)
	}
	if _, err := service.UpdateSchedulerStatus(func(st *SchedulerStatus) error {
		st.WorkflowStage = "probe_failed"
		st.LastMessage = "TCP probe failed"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	afterProbeFail, err := service.RefreshSchedulerStatus(saved)
	if err != nil {
		t.Fatal(err)
	}
	if afterProbeFail.LastMessage != "TCP probe failed" {
		t.Fatalf("RefreshSchedulerStatus overwrote probe_failed message: %#v", afterProbeFail)
	}

	// Load-config failure must clear once a valid saved config is loaded and refreshed.
	if _, err := service.UpdateSchedulerStatus(func(st *SchedulerStatus) error {
		st.WorkflowStage = "load_config_failed"
		st.LastMessage = "invalid JSON"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	afterFix, err := service.RefreshSchedulerStatus(saved)
	if err != nil {
		t.Fatal(err)
	}
	if afterFix.WorkflowStage != "" || strings.Contains(afterFix.LastMessage, "invalid JSON") {
		t.Fatalf("RefreshSchedulerStatus kept stale load_config_failed: %#v", afterFix)
	}

	// Skip stage from foreground service overlap records skipped status rather than failed.
	skipRefresh := service.Invoke("scheduler.refresh", `{"failure_stage":"skipped","failure_message":"Task already running"}`)
	skipStatus := skipRefresh.Data.(SchedulerStatus)
	if skipStatus.WorkflowStage != "skipped" || skipStatus.LastProbeStatus != "skipped" || skipStatus.LastMessage != "Task already running" || skipStatus.LastRunAt == "" {
		t.Fatalf("skip refresh status = %#v", skipStatus)
	}

	// Clearing all schedule rules while enabled clears stale Level3WakeupPending.
	noRules := schedulerSnapshotForTest(true)
	noRulesCanary := mapValue(noRules["canary_ops"])
	noRulesCanary["level1_interval_minutes"] = 0
	noRulesCanary["level2_interval_minutes"] = 0
	noRulesCanary["level2_daily_times"] = []string{}
	noRulesCanary["level3_interval_minutes"] = 0
	noRulesCanary["level3_daily_times"] = []string{}
	if _, err := service.UpdateSchedulerStatus(func(st *SchedulerStatus) error {
		st.Level3WakeupPending = true
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	clearedNoRules, err := service.RefreshSchedulerStatus(noRules)
	if err != nil {
		t.Fatal(err)
	}
	if clearedNoRules.Enabled || clearedNoRules.Level3WakeupPending {
		t.Fatalf("clearing all rules must disable and clear pending wakeup: %#v", clearedNoRules)
	}

	// Disabling automation clears workflow stage and failure message.
	disabled := schedulerSnapshotForTest(false)
	if _, err := service.SaveConfig(disabled); err != nil {
		t.Fatal(err)
	}
	cleared, err := service.RefreshSchedulerStatus(disabled)
	if err != nil {
		t.Fatal(err)
	}
	if cleared.Enabled || cleared.WorkflowStage != "" {
		t.Fatalf("disable did not clear failure stage: %#v", cleared)
	}
}

func TestServiceSchedulerRunLoadConfigFailedClearsEnabledAndNextRunTimes(t *testing.T) {
	service := newSchedulerServiceForTest(t, func() (utils.PingDelaySet, error) { return nil, nil })
	if err := service.SaveSchedulerStatus(SchedulerStatus{
		Enabled:         true,
		NextRunAt:       "2026-12-25T10:05:00Z",
		Level1NextRunAt: "2026-12-25T10:05:00Z",
		Level2NextRunAt: "2026-12-25T10:10:00Z",
		Level3NextRunAt: "2026-12-25T10:15:00Z",
	}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(service.StorageLayout().ConfigPath(), []byte("{invalid"), 0o600); err != nil {
		t.Fatal(err)
	}
	res := service.RunScheduledProbe(context.Background(), SchedulerRunRequest{})
	if res.OK || res.Code != "SCHEDULER_RUN_FAILED" {
		t.Fatalf("res = %#v", res)
	}
	st := res.Data.(SchedulerStatus)
	if st.Enabled || st.WorkflowStage != "load_config_failed" || st.NextRunAt != "" || st.Level1NextRunAt != "" || st.Level2NextRunAt != "" || st.Level3NextRunAt != "" {
		t.Fatalf("expected enabled and all next run times cleared, got %#v", st)
	}
}

func TestServiceImportArchiveRefreshesSchedulerAndCallsSavedHook(t *testing.T) {
	service := newSchedulerServiceForTest(t, func() (utils.PingDelaySet, error) { return nil, nil })
	hookCalled := false
	service.SetConfigSavedHook(func(map[string]any) { hookCalled = true })
	snapshot := schedulerSnapshotForTest(true)
	canary := mapValue(snapshot["canary_ops"])
	canary["enabled"] = true
	canary["level3_interval_minutes"] = 10
	raw, _, err := service.buildConfigArchive(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	res := service.importConfigArchiveBytes(raw, "backup.zip", map[string]any{}, "imported")
	if !res.OK || !hookCalled {
		t.Fatalf("import result=%#v hookCalled=%v", res, hookCalled)
	}
	data := mapValue(res.Data)
	st, ok := data["scheduler_status"].(SchedulerStatus)
	if !ok || !st.Enabled || st.NextRunAt == "" {
		t.Fatalf("expected refreshed scheduler_status in import data, got %#v", data["scheduler_status"])
	}
}

func TestServiceSchedulerLevel3UsesFinishTimeAndCancelsOnContextDone(t *testing.T) {
	now := time.Date(2026, time.August, 9, 14, 0, 0, 0, time.UTC)
	service := newSchedulerServiceForTest(t, func() (utils.PingDelaySet, error) {
		now = now.Add(12 * time.Minute)
		return utils.PingDelaySet{}, nil
	})
	service.options.Clock = func() time.Time { return now }
	snapshot := schedulerSnapshotForTest(true)
	canary := mapValue(snapshot["canary_ops"])
	canary["enabled"] = true
	canary["level1_interval_minutes"] = 10
	canary["level3_interval_minutes"] = 10
	canary["cooldown_minutes"] = 5
	if _, err := service.SaveConfig(snapshot); err != nil {
		t.Fatal(err)
	}
	res := service.RunScheduledProbe(context.Background(), SchedulerRunRequest{TaskID: "scheduled-overrun"})
	if !res.OK {
		t.Fatalf("res = %#v", res)
	}
	st := res.Data.(SchedulerStatus)
	wantNext := now.Add(10 * time.Minute).Format(time.RFC3339)
	if st.Level1NextRunAt != wantNext || st.Level3NextRunAt != wantNext {
		t.Fatalf("expected next runs anchored to finish time %s, got l1=%s l3=%s", wantNext, st.Level1NextRunAt, st.Level3NextRunAt)
	}
	if st.CooldownUntil != now.Add(5*time.Minute).Format(time.RFC3339) {
		t.Fatalf("cooldown = %s, want %s", st.CooldownUntil, now.Add(5*time.Minute).Format(time.RFC3339))
	}

	cancelCh := make(chan struct{}, 1)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cancelService := newSchedulerServiceForTest(t, func() (utils.PingDelaySet, error) {
		cancel()
		select {
		case <-cancelCh:
		case <-time.After(2 * time.Second):
			t.Error("timed out waiting for RunScheduledProbe ctx cancellation to call CancelProbe")
		}
		return nil, probecore.ErrProbeCanceled
	})
	cancelService.SetEventSink(EventSinkFunc(func(_ context.Context, event ProbeEvent) {
		if event.Event == "probe.cooling" && event.TaskID == "scheduled-cancel" {
			select {
			case cancelCh <- struct{}{}:
			default:
			}
		}
	}))
	if _, err := cancelService.SaveConfig(snapshot); err != nil {
		t.Fatal(err)
	}
	aborted := cancelService.RunScheduledProbe(ctx, SchedulerRunRequest{TaskID: "scheduled-cancel"})
	if aborted.OK || aborted.Code != "SCHEDULER_RUN_ABORTED" {
		t.Fatalf("aborted = %#v", aborted)
	}
}

func TestServiceSchedulerRefreshPreservesDueDailyRunOnStartFailed(t *testing.T) {
	loc := time.FixedZone("CST", 8*3600)
	dueAt := time.Date(2026, 12, 25, 6, 0, 0, 0, loc)
	now := dueAt.Add(30 * time.Second)
	service := newSchedulerServiceForTest(t, func() (utils.PingDelaySet, error) { return nil, nil })
	service.mu.Lock()
	service.options.Clock = func() time.Time { return now }
	service.mu.Unlock()
	snapshot := schedulerSnapshotForTest(true)
	canary := mapValue(snapshot["canary_ops"])
	canary["enabled"] = true
	canary["level3_interval_minutes"] = 0
	canary["level3_daily_times"] = []string{"06:00"}
	if _, err := service.SaveConfig(snapshot); err != nil {
		t.Fatal(err)
	}
	if _, err := service.UpdateSchedulerStatus(func(st *SchedulerStatus) error {
		st.Level3NextRunAt = dueAt.Format(time.RFC3339)
		st.NextRunAt = dueAt.Format(time.RFC3339)
		st.NextRunLevel = "level3"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	res := service.Invoke("scheduler.refresh", `{"failure_stage":"start_failed","failure_message":"blocked"}`)
	if !res.OK {
		t.Fatalf("refresh failed: %#v", res)
	}
	st := res.Data.(SchedulerStatus)
	if st.Level3NextRunAt != dueAt.Format(time.RFC3339) || st.NextRunAt != dueAt.Format(time.RFC3339) {
		t.Fatalf("expected due daily run preserved on start_failed, got %#v", st)
	}
	resExhausted := service.Invoke("scheduler.refresh", `{"failure_stage":"start_failed","failure_message":"blocked","preserve_due":false}`)
	stExhausted := resExhausted.Data.(SchedulerStatus)
	if stExhausted.Level3NextRunAt == dueAt.Format(time.RFC3339) {
		t.Fatalf("expected next day scheduled when preserve_due=false, got %#v", stExhausted)
	}
}

func TestServiceSchedulerRefreshDoesNotResurrectDisabledOrPeakDeferredLevels(t *testing.T) {
	now := time.Date(2026, 12, 25, 19, 30, 30, 0, time.Local)
	service := newSchedulerServiceForTest(t, func() (utils.PingDelaySet, error) { return nil, nil })
	service.mu.Lock()
	service.options.Clock = func() time.Time { return now }
	service.mu.Unlock()
	snapshot := schedulerSnapshotForTest(true)
	canary := mapValue(snapshot["canary_ops"])
	canary["level1_interval_minutes"] = 0
	canary["level3_interval_minutes"] = 15
	canary["disable_level3_during_peak_hours"] = true
	if _, err := service.SaveConfig(snapshot); err != nil {
		t.Fatal(err)
	}
	staleDue := now.Add(-1 * time.Minute).Format(time.RFC3339)
	if _, err := service.UpdateSchedulerStatus(func(st *SchedulerStatus) error {
		st.Level1NextRunAt = staleDue
		st.Level3NextRunAt = staleDue
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	res := service.Invoke("scheduler.refresh", `{"failure_stage":"start_failed","failure_message":"blocked"}`)
	if !res.OK {
		t.Fatalf("refresh failed: %#v", res)
	}
	st := res.Data.(SchedulerStatus)
	if st.Level1NextRunAt != "" {
		t.Fatalf("expected disabled level1 not resurrected, got %#v", st)
	}
	if st.Level3NextRunAt == staleDue {
		t.Fatalf("expected peak-deferred level3 not resurrected, got %#v", st)
	}
}

func TestServiceScheduledLevel3RespectsCooldown(t *testing.T) {
	now := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	ran := false
	service := newSchedulerServiceForTest(t, func() (utils.PingDelaySet, error) {
		ran = true
		return nil, nil
	})
	service.mu.Lock()
	service.options.Clock = func() time.Time { return now }
	service.mu.Unlock()
	if _, err := service.SaveConfig(schedulerSnapshotForTest(true)); err != nil {
		t.Fatal(err)
	}
	if _, err := service.UpdateSchedulerStatus(func(st *SchedulerStatus) error {
		st.CooldownUntil = now.Add(15 * time.Minute).Format(time.RFC3339)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	res := service.RunScheduledProbe(context.Background(), SchedulerRunRequest{TaskID: "scheduled-cooldown"})
	if !res.OK || res.Code != "SCHEDULER_RUN_SKIPPED" || ran {
		t.Fatalf("expected scheduled level3 skipped during cooldown, res=%#v ran=%v", res, ran)
	}
	if st := res.Data.(SchedulerStatus); st.Level3LastRunAt != "" {
		t.Fatalf("cooldown skip must not advance Level3LastRunAt, got %#v", st)
	}

	// Manual trigger returns skipped immediately instead of blocking when schedulerRunMu is held.
	service.schedulerRunMu.Lock()
	manualBusy := service.RunScheduledProbe(context.Background(), SchedulerRunRequest{Level: "level1", TaskID: "manual-busy"})
	service.schedulerRunMu.Unlock()
	if !manualBusy.OK || manualBusy.Code != "SCHEDULER_RUN_SKIPPED" {
		t.Fatalf("expected immediate SCHEDULER_RUN_SKIPPED for busy manual call, got %#v", manualBusy)
	}
}

func schedulerSnapshotForTest(enabled bool) map[string]any {
	snapshot := probecore.DefaultConfigSnapshot(probecore.ConfigSnapshotOptions{IncludeSchedulerMetadata: true, SchedulerConfigSource: "saved", SchedulerSourceProfileAction: SchedulerSourceProfileActionUpdate})
	probe := mapValue(snapshot["probe"])
	probe["disable_trace"] = true
	probe["disable_download"] = true
	probe["print_num"] = 0
	canary := mapValue(snapshot["canary_ops"])
	canary["enabled"] = enabled
	canary["level3_interval_minutes"] = 15
	canary["auto_dns_push"] = true
	canary["auto_github_export"] = true
	scheduler := mapValue(snapshot["scheduler"])
	scheduler["enabled"] = enabled
	scheduler["interval_minutes"] = 15
	scheduler["auto_dns_push"] = true
	scheduler["auto_github_export"] = true
	snapshot["sources"] = []map[string]any{{"content": "1.1.1.1", "enabled": true, "ip_limit": 10, "ip_mode": "traverse", "kind": "inline", "name": "valid-source"}}
	return snapshot
}

func schedulerPing(ip string, speed float64) utils.PingDelaySet {
	return utils.PingDelaySet{{PingData: &utils.PingData{IP: &net.IPAddr{IP: net.ParseIP(ip)}, Sended: 3, Received: 3, Delay: 10 * time.Millisecond}, DownloadSpeed: speed}}
}
