package host

import (
	"context"
	"log"
	"strings"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
)

var (
	schedulerStopTimeout    = 15 * time.Second
	schedulerSkippedBackoff = 5 * time.Second
)

// The host adapter only wakes the shared scheduler. Workflow state and execution
// remain owned by appcore.Service.
func (h *Host) ReloadSchedulerFromDisk() {
	loaded, err := h.Core.LoadConfig()
	if err != nil {
		h.StopScheduler()
		_, _ = h.Core.UpdateSchedulerStatus(func(status *appcore.SchedulerStatus) error {
			status.Enabled = false
			status.NextRunAt = ""
			status.NextRunLevel = ""
			status.Level1NextRunAt = ""
			status.Level2NextRunAt = ""
			status.Level3NextRunAt = ""
			status.LastMessage = i18n.Textf("读取定时任务配置失败：%v", "Failed to read scheduled task config: %v", err)
			status.WorkflowStage = "load_config_failed"
			status.ConfigSource = "saved"
			status.LastSourceProfileAction = ""
			return nil
		})
		return
	}
	h.ReloadSchedulerFromSnapshot(loaded.Snapshot)
}

func (h *Host) ReloadSchedulerFromSnapshot(snapshot map[string]any) {
	cfg := h.Core.CanaryOpsConfig(snapshot)
	status, err := h.Core.RefreshSchedulerStatus(snapshot)
	shouldRun := err == nil && cfg.Enabled && status.NextRunAt != ""

	for {
		h.schedulerMu.Lock()
		if h.schedulerRunning && h.schedulerStopCh == nil {
			// A StopScheduler() is currently winding down the previous loop; wait for it to finish
			// before starting or signaling a replacement loop.
			doneCh := h.schedulerDoneCh
			h.schedulerMu.Unlock()
			if doneCh != nil {
				<-doneCh
			}
			continue
		}
		h.schedulerCfg = cfg
		h.schedulerHasNext = shouldRun
		h.schedulerGen++
		if h.schedulerWakeCh == nil {
			h.schedulerWakeCh = make(chan struct{}, 1)
		}
		if h.schedulerRunning {
			select {
			case h.schedulerWakeCh <- struct{}{}:
			default:
			}
			h.schedulerMu.Unlock()
			return
		}
		if !shouldRun {
			h.schedulerMu.Unlock()
			return
		}
		stopCh := make(chan struct{})
		doneCh := make(chan struct{})
		wakeCh := h.schedulerWakeCh
		runCtx, runCancel := context.WithCancel(context.Background())
		h.schedulerStopCh = stopCh
		h.schedulerDoneCh = doneCh
		h.schedulerRunCancel = runCancel
		h.schedulerRunning = true
		h.schedulerMu.Unlock()

		go h.schedulerLoop(stopCh, wakeCh, runCtx, doneCh)
		return
	}
}

func (h *Host) StopScheduler() {
	h.schedulerMu.Lock()
	stopCh := h.schedulerStopCh
	doneCh := h.schedulerDoneCh
	runCancel := h.schedulerRunCancel
	h.schedulerStopCh = nil
	h.schedulerRunCancel = nil
	h.schedulerCfg = appcore.CanaryOpsConfig{}
	h.schedulerHasNext = false
	h.schedulerGen++
	h.schedulerMu.Unlock()

	if stopCh != nil {
		close(stopCh)
	}
	if runCancel != nil {
		runCancel()
	}
	if doneCh != nil {
		timer := time.NewTimer(schedulerStopTimeout)
		defer drainTimer(timer)
		select {
		case <-doneCh:
		case <-timer.C:
			log.Printf("scheduler: timed out waiting %s for scheduler loop to stop", schedulerStopTimeout)
		}
	}
}

func (h *Host) runScheduledProbe(ctx context.Context) appcore.CommandResult {
	h.schedulerMu.Lock()
	runner := h.scheduledProbeRunner
	h.schedulerMu.Unlock()
	if runner != nil {
		return runner(ctx)
	}
	return h.Core.RunScheduledProbe(ctx, appcore.SchedulerRunRequest{})
}

func (h *Host) exitSchedulerLoop(stopCh chan struct{}) {
	h.schedulerMu.Lock()
	if h.schedulerStopCh == stopCh {
		h.schedulerStopCh = nil
	}
	if h.schedulerRunCancel != nil {
		runCancel := h.schedulerRunCancel
		h.schedulerRunCancel = nil
		h.schedulerRunning = false
		h.schedulerDoneCh = nil
		h.schedulerMu.Unlock()
		runCancel()
		return
	}
	h.schedulerRunning = false
	h.schedulerDoneCh = nil
	h.schedulerMu.Unlock()
}

func (h *Host) schedulerLoop(stopCh, wakeCh chan struct{}, runCtx context.Context, doneCh chan struct{}) {
	defer close(doneCh)
	for {
		select {
		case <-wakeCh:
		default:
		}
		select {
		case <-stopCh:
			h.exitSchedulerLoop(stopCh)
			return
		default:
		}

		h.schedulerMu.Lock()
		cfg := h.schedulerCfg
		shouldRun := h.schedulerHasNext && cfg.Enabled
		gen := h.schedulerGen
		if !shouldRun {
			select {
			case <-wakeCh:
				h.schedulerMu.Unlock()
				continue
			default:
			}
			if h.schedulerStopCh == stopCh {
				h.schedulerStopCh = nil
			}
			runCancel := h.schedulerRunCancel
			h.schedulerRunCancel = nil
			h.schedulerRunning = false
			h.schedulerDoneCh = nil
			h.schedulerMu.Unlock()
			if runCancel != nil {
				runCancel()
			}
			_, _ = h.Core.UpdateSchedulerStatus(func(status *appcore.SchedulerStatus) error {
				h.schedulerMu.Lock()
				stillDisabled := h.schedulerGen == gen && !h.schedulerCfg.Enabled
				h.schedulerMu.Unlock()
				if stillDisabled {
					status.Enabled = false
					status.NextRunAt = ""
					status.NextRunLevel = ""
					status.Level1NextRunAt = ""
					status.Level2NextRunAt = ""
					status.Level3NextRunAt = ""
				}
				return nil
			})
			return
		}
		h.schedulerMu.Unlock()

		status, err := h.Core.CurrentSchedulerStatus()
		if err != nil {
			log.Printf("scheduler: failed to read scheduler status, stopping loop: %v", err)
			h.exitSchedulerLoop(stopCh)
			return
		}
		plan := h.Core.NextCanaryRunFromStatus(time.Now(), status, cfg)
		next := plan.NextRunAt
		if next.IsZero() {
			_, _ = h.Core.UpdateSchedulerStatus(func(st *appcore.SchedulerStatus) error {
				h.schedulerMu.Lock()
				unchanged := h.schedulerGen == gen
				h.schedulerMu.Unlock()
				if unchanged {
					clearSchedulerNextRunFields(st)
				}
				return nil
			})
			if h.stopLoopIfGenUnchanged(stopCh, gen) {
				return
			}
			continue
		}
		nextStr := next.Format(time.RFC3339)
		l1NextStr := ""
		if !plan.Level1NextRunAt.IsZero() {
			l1NextStr = plan.Level1NextRunAt.Format(time.RFC3339)
		}
		l2NextStr := ""
		if !plan.Level2NextRunAt.IsZero() {
			l2NextStr = plan.Level2NextRunAt.Format(time.RFC3339)
		}
		l3NextStr := ""
		if !plan.Level3NextRunAt.IsZero() {
			l3NextStr = plan.Level3NextRunAt.Format(time.RFC3339)
		}
		if status.Enabled != cfg.Enabled || status.NextRunAt != nextStr || status.NextRunLevel != plan.NextRunLevel ||
			status.Level1NextRunAt != l1NextStr || status.Level2NextRunAt != l2NextStr || status.Level3NextRunAt != l3NextStr {
			noNext := false
			_, _ = h.Core.UpdateSchedulerStatus(func(st *appcore.SchedulerStatus) error {
				noNext = false
				h.schedulerMu.Lock()
				unchanged := h.schedulerGen == gen
				h.schedulerMu.Unlock()
				if !unchanged {
					return nil
				}
				fresh := h.Core.NextCanaryRunFromStatus(time.Now(), *st, cfg)
				if fresh.NextRunAt.IsZero() {
					noNext = true
					clearSchedulerNextRunFields(st)
					return nil
				}
				st.Enabled = cfg.Enabled
				st.NextRunAt = fresh.NextRunAt.Format(time.RFC3339)
				st.NextRunLevel = fresh.NextRunLevel
				st.Level1NextRunAt = formatHostOptionalRFC3339(fresh.Level1NextRunAt)
				st.Level2NextRunAt = formatHostOptionalRFC3339(fresh.Level2NextRunAt)
				st.Level3NextRunAt = formatHostOptionalRFC3339(fresh.Level3NextRunAt)
				next = fresh.NextRunAt
				return nil
			})
			if noNext {
				if h.stopLoopIfGenUnchanged(stopCh, gen) {
					return
				}
				continue
			}
		}
		timer := time.NewTimer(time.Until(next))
		select {
		case <-stopCh:
			drainTimer(timer)
			h.exitSchedulerLoop(stopCh)
			return
		case <-wakeCh:
			drainTimer(timer)
			continue
		case <-timer.C:
			if remaining := time.Until(next); remaining > 0 {
				// Prevent sub-millisecond early timer wakeups from running before nextRFC3339 <= now.
				remTimer := time.NewTimer(remaining + time.Millisecond)
				select {
				case <-stopCh:
					drainTimer(remTimer)
					h.exitSchedulerLoop(stopCh)
					return
				case <-wakeCh:
					drainTimer(remTimer)
					continue
				case <-remTimer.C:
				}
			}
			result := h.runScheduledProbe(runCtx)
			if result.Code == "SCHEDULER_RUN_SKIPPED" {
				backoffTimer := time.NewTimer(schedulerSkippedBackoff)
				select {
				case <-stopCh:
					drainTimer(backoffTimer)
					h.exitSchedulerLoop(stopCh)
					return
				case <-wakeCh:
					drainTimer(backoffTimer)
				case <-backoffTimer.C:
				}
				continue
			}
			if st, ok := result.Data.(appcore.SchedulerStatus); ok && result.Code == "SCHEDULER_RUN_FAILED" && st.WorkflowStage == "load_config_failed" {
				h.schedulerMu.Lock()
				unchanged := h.schedulerGen == gen
				if unchanged {
					h.schedulerHasNext = false
				}
				h.schedulerMu.Unlock()
				if unchanged {
					h.exitSchedulerLoop(stopCh)
					return
				}
			}
			if !result.OK && strings.TrimSpace(result.Message) != "" {
				_, _ = h.Core.UpdateSchedulerStatus(func(st *appcore.SchedulerStatus) error {
					h.schedulerMu.Lock()
					unchanged := h.schedulerGen == gen
					h.schedulerMu.Unlock()
					if unchanged {
						st.LastMessage = result.Message
					}
					return nil
				})
			}
		}
	}
}

func clearSchedulerNextRunFields(st *appcore.SchedulerStatus) {
	st.Enabled = false
	st.NextRunAt = ""
	st.NextRunLevel = ""
	st.Level1NextRunAt = ""
	st.Level2NextRunAt = ""
	st.Level3NextRunAt = ""
	if !appcore.SchedulerStageActive(st.WorkflowStage) {
		st.LastMessage = i18n.Text("金丝雀运维没有下一次运行时间。", "Canary ops has no next scheduled run time.")
	}
}

func (h *Host) stopLoopIfGenUnchanged(stopCh chan struct{}, gen uint64) bool {
	h.schedulerMu.Lock()
	if h.schedulerGen != gen {
		h.schedulerMu.Unlock()
		return false
	}
	if h.schedulerStopCh == stopCh {
		h.schedulerStopCh = nil
	}
	runCancel := h.schedulerRunCancel
	h.schedulerRunCancel = nil
	h.schedulerRunning = false
	h.schedulerDoneCh = nil
	h.schedulerMu.Unlock()
	if runCancel != nil {
		runCancel()
	}
	return true
}

func formatHostOptionalRFC3339(ts time.Time) string {
	if ts.IsZero() {
		return ""
	}
	return ts.Format(time.RFC3339)
}

func drainTimer(timer *time.Timer) {
	if !timer.Stop() {
		select {
		case <-timer.C:
		default:
		}
	}
}

func (h *Host) CurrentSchedulerStatus() appcore.SchedulerStatus {
	status, err := h.Core.CurrentSchedulerStatus()
	if err != nil {
		return appcore.SchedulerStatus{LastMessage: err.Error()}
	}
	return status
}
