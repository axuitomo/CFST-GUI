package host

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore"
)

func TestReloadSchedulerFromSnapshotDoesNotCancelActiveRunOrOverlapLoops(t *testing.T) {
	_ = isolateStorageForTest(t)
	application := NewHost(Options{})
	t.Cleanup(application.Shutdown)

	started := make(chan struct{}, 1)
	releaseRun := make(chan struct{})
	var activeRuns atomic.Int32
	var maxConcurrentRuns atomic.Int32
	var canceledDuringSave atomic.Bool

	application.schedulerMu.Lock()
	application.scheduledProbeRunner = func(ctx context.Context) appcore.CommandResult {
		cur := activeRuns.Add(1)
		for {
			prev := maxConcurrentRuns.Load()
			if cur <= prev || maxConcurrentRuns.CompareAndSwap(prev, cur) {
				break
			}
		}
		defer activeRuns.Add(-1)

		_ = application.Core.SaveSchedulerStatus(appcore.SchedulerStatus{
			Enabled:       true,
			LastRunAt:     time.Now().Format(time.RFC3339),
			WorkflowStage: "dns",
			LastMessage:   "正在推送 DNS 记录",
		})
		select {
		case started <- struct{}{}:
		default:
		}
		select {
		case <-releaseRun:
		case <-ctx.Done():
			canceledDuringSave.Store(true)
			return appcore.NewCommandResult("SCHEDULER_RUN_ABORTED", nil, ctx.Err().Error(), false, nil, nil)
		}
		_ = application.Core.SaveSchedulerStatus(appcore.SchedulerStatus{
			Enabled:       true,
			LastRunAt:     time.Now().Add(time.Minute).Format(time.RFC3339),
			WorkflowStage: "completed",
			LastMessage:   "已完成上传",
		})
		return appcore.NewCommandResult("SCHEDULER_RUN_OK", nil, "完成", true, nil, nil)
	}
	application.schedulerMu.Unlock()

	triggerAt := time.Now().Truncate(time.Second).Add(2 * time.Second).Format("15:04:05")
	initialSnapshot := map[string]any{
		"scheduler": map[string]any{
			"enabled":     true,
			"daily_times": []string{triggerAt},
		},
	}
	application.ReloadSchedulerFromSnapshot(initialSnapshot)

	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for scheduled probe run to start")
	}

	// Simulate frontend auto-saving config multiple times while RunScheduledProbe is in-flight.
	updatedSnapshot := map[string]any{
		"scheduler": map[string]any{
			"enabled":          true,
			"interval_minutes": 45,
		},
	}
	for i := 0; i < 3; i++ {
		if _, err := application.Core.SaveConfig(updatedSnapshot); err != nil {
			t.Fatal(err)
		}
	}

	if canceledDuringSave.Load() {
		t.Fatal("config.save canceled in-flight scheduled probe context")
	}
	midRunStatus := application.CurrentSchedulerStatus()
	if midRunStatus.WorkflowStage != "dns" || midRunStatus.LastMessage != "正在推送 DNS 记录" {
		t.Fatalf("config.save clobbered active run status: %#v", midRunStatus)
	}

	close(releaseRun)
	deadline := time.Now().Add(5 * time.Second)
	for activeRuns.Load() > 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if maxConcurrentRuns.Load() != 1 {
		t.Fatalf("max concurrent scheduled runs = %d, want 1", maxConcurrentRuns.Load())
	}
	if canceledDuringSave.Load() {
		t.Fatal("scheduled run context was canceled before completion")
	}
}

func TestStopSchedulerCancelsActiveRunAndWaits(t *testing.T) {
	_ = isolateStorageForTest(t)
	application := NewHost(Options{})

	started := make(chan struct{}, 1)
	canceled := make(chan struct{})
	application.schedulerMu.Lock()
	application.scheduledProbeRunner = func(ctx context.Context) appcore.CommandResult {
		close(started)
		<-ctx.Done()
		close(canceled)
		return appcore.NewCommandResult("SCHEDULER_RUN_ABORTED", nil, ctx.Err().Error(), false, nil, nil)
	}
	application.schedulerMu.Unlock()

	triggerAt := time.Now().Truncate(time.Second).Add(2 * time.Second).Format("15:04:05")
	application.ReloadSchedulerFromSnapshot(map[string]any{
		"scheduler": map[string]any{
			"enabled":     true,
			"daily_times": []string{triggerAt},
		},
	})

	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for scheduled run to start")
	}

	application.StopScheduler()
	select {
	case <-canceled:
	case <-time.After(2 * time.Second):
		t.Fatal("StopScheduler should cancel active run context")
	}
}

func TestSchedulerLoopStopsOnLoadConfigFailed(t *testing.T) {
	_ = isolateStorageForTest(t)
	application := NewHost(Options{})
	t.Cleanup(application.Shutdown)

	var runs atomic.Int32
	application.schedulerMu.Lock()
	application.scheduledProbeRunner = func(context.Context) appcore.CommandResult {
		runs.Add(1)
		st := appcore.SchedulerStatus{
			Enabled:       false,
			NextRunAt:     "",
			WorkflowStage: "load_config_failed",
			LastMessage:   "broken config",
		}
		_ = application.Core.SaveSchedulerStatus(st)
		return appcore.NewCommandResult("SCHEDULER_RUN_FAILED", st, st.LastMessage, false, nil, nil)
	}
	application.schedulerMu.Unlock()

	triggerAt := time.Now().Truncate(time.Second).Add(1 * time.Second).Format("15:04:05")
	application.ReloadSchedulerFromSnapshot(map[string]any{
		"scheduler": map[string]any{
			"enabled":     true,
			"daily_times": []string{triggerAt},
		},
	})

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		application.schedulerMu.Lock()
		running := application.schedulerRunning
		application.schedulerMu.Unlock()
		if runs.Load() >= 1 && !running {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if runs.Load() != 1 {
		t.Fatalf("expected loop to stop after 1 load_config_failed run, got %d", runs.Load())
	}
	st := application.CurrentSchedulerStatus()
	if st.WorkflowStage != "load_config_failed" || st.NextRunAt != "" {
		t.Fatalf("expected load_config_failed preserved, got %#v", st)
	}
}

func TestLateFailedScheduledRunDoesNotClobberReloadedStatus(t *testing.T) {
	_ = isolateStorageForTest(t)
	application := NewHost(Options{})
	t.Cleanup(application.Shutdown)

	started := make(chan struct{}, 1)
	release := make(chan struct{})
	done := make(chan struct{})
	application.schedulerMu.Lock()
	application.scheduledProbeRunner = func(context.Context) appcore.CommandResult {
		close(started)
		<-release
		close(done)
		return appcore.NewCommandResult("SCHEDULER_RUN_FAILED", nil, "stale run error", false, nil, nil)
	}
	application.schedulerMu.Unlock()

	triggerAt := time.Now().Truncate(time.Second).Add(1 * time.Second).Format("15:04:05")
	application.ReloadSchedulerFromSnapshot(map[string]any{
		"scheduler": map[string]any{
			"enabled":     true,
			"daily_times": []string{triggerAt},
		},
	})
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for scheduled run to start")
	}

	application.ReloadSchedulerFromSnapshot(map[string]any{
		"canary_ops": map[string]any{"enabled": false},
	})
	close(release)
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for stale run to finish")
	}
	time.Sleep(50 * time.Millisecond)
	st := application.CurrentSchedulerStatus()
	if st.LastMessage == "stale run error" || st.Enabled {
		t.Fatalf("stale failed run clobbered disabled status: %#v", st)
	}
}

func TestSchedulerLoopBacksOffOnSkippedRun(t *testing.T) {
	_ = isolateStorageForTest(t)
	oldBackoff := schedulerSkippedBackoff
	schedulerSkippedBackoff = 80 * time.Millisecond
	defer func() { schedulerSkippedBackoff = oldBackoff }()

	application := NewHost(Options{})
	t.Cleanup(application.Shutdown)

	var runs atomic.Int32
	application.schedulerMu.Lock()
	application.scheduledProbeRunner = func(context.Context) appcore.CommandResult {
		runs.Add(1)
		return appcore.NewCommandResult("SCHEDULER_RUN_SKIPPED", nil, "skipped", true, nil, nil)
	}
	application.schedulerMu.Unlock()

	triggerAt := time.Now().Truncate(time.Second).Add(1 * time.Second).Format("15:04:05")
	application.ReloadSchedulerFromSnapshot(map[string]any{
		"scheduler": map[string]any{
			"enabled":     true,
			"daily_times": []string{triggerAt},
		},
	})

	deadline := time.Now().Add(3 * time.Second)
	for runs.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if runs.Load() == 0 {
		t.Fatal("expected at least one skipped scheduler run")
	}
	startCount := runs.Load()
	time.Sleep(110 * time.Millisecond)
	delta := runs.Load() - startCount
	application.StopScheduler()
	if delta > 3 {
		t.Fatalf("scheduler spun without backoff on SCHEDULER_RUN_SKIPPED: delta=%d in 110ms", delta)
	}
}
