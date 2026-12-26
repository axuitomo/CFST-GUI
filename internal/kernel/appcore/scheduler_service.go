package appcore

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/contracts"
	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/notify"
	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/scheduler"
	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/sources"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/probecore"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
)

type SchedulerRunRequest struct {
	Config       map[string]any `json:"config"`
	ConfigSource string         `json:"config_source"`
	Level        string         `json:"level,omitempty"`
	TaskID       string         `json:"task_id"`
}

func (s *Service) invokeSchedulerStatus(payloadJSON string) CommandResult {
	if _, err := decodeCommandObject(payloadJSON); err != nil {
		return NewCommandResult("COMMAND_PAYLOAD_INVALID", nil, err.Error(), false, nil, nil)
	}
	status, err := s.CurrentSchedulerStatus()
	if err != nil {
		return NewCommandResult("SCHEDULER_STATUS_READ_FAILED", nil, err.Error(), false, nil, nil)
	}
	return NewCommandResult("SCHEDULER_STATUS_READY", status, i18n.Text("定时任务状态已读取。", "Scheduler status loaded."), true, nil, nil)
}

func (s *Service) invokeSchedulerRefresh(payloadJSON string) CommandResult {
	payload, err := decodeCommandObject(payloadJSON)
	if err != nil {
		return NewCommandResult("SCHEDULER_REFRESH_FAILED", nil, err.Error(), false, nil, nil)
	}
	explicit := mapValue(firstNonNil(payload["config"], payload["config_snapshot"], payload["configSnapshot"]))
	var snapshot map[string]any
	if len(explicit) > 0 {
		snapshot = s.sanitizeConfig(explicit)
	} else {
		loaded, loadErr := s.LoadConfig()
		if loadErr != nil {
			return NewCommandResult("SCHEDULER_REFRESH_FAILED", nil, loadErr.Error(), false, nil, nil)
		}
		snapshot = loaded.Snapshot
	}
	cfg := s.CanaryOpsConfig(snapshot)
	normalizeSavedSource := len(explicit) == 0
	failureMessage := strings.TrimSpace(stringValue(firstNonNil(payload["failure_message"], payload["failureMessage"]), ""))
	preserveDue := boolValue(firstNonNil(payload["preserve_due"], payload["preserveDue"]), true)
	failureStage := strings.TrimSpace(stringValue(firstNonNil(payload["failure_stage"], payload["failureStage"]), ""))
	if failureStage != "skipped" {
		failureStage = "start_failed"
	}
	probeStatus := "failed"
	if failureStage == "skipped" {
		probeStatus = "skipped"
	}
	now := s.now()
	status, err := s.UpdateSchedulerStatus(func(st *SchedulerStatus) error {
		prevStatus := *st
		applyCanarySchedulerRefresh(st, cfg, now)
		if normalizeSavedSource && st.ConfigSource != "saved" {
			st.ConfigSource = "saved"
		}
		if failureMessage != "" && st.NextRunAt != "" && !SchedulerStageActive(st.WorkflowStage) {
			st.LastProbeStatus = probeStatus
			st.WorkflowStage = failureStage
			st.LastMessage = failureMessage
			if failureStage == "skipped" {
				st.LastRunAt = now.Format(time.RFC3339)
			} else if preserveDue {
				preserveDueCanaryTimes(st, prevStatus, now, time.Hour, cfg)
			}
		}
		return nil
	})
	if err != nil {
		return NewCommandResult("SCHEDULER_REFRESH_FAILED", nil, err.Error(), false, nil, nil)
	}
	return NewCommandResult("SCHEDULER_REFRESH_OK", status, i18n.Text("定时任务已刷新。", "Scheduler refreshed."), true, nil, nil)
}

func (s *Service) invokeSchedulerRun(payloadJSON string) CommandResult {
	request, err := decodeCommandPayload[SchedulerRunRequest](payloadJSON)
	if err != nil {
		return NewCommandResult("SCHEDULER_RUN_INVALID", nil, err.Error(), false, nil, nil)
	}
	return s.RunScheduledProbe(context.Background(), request)
}

func (s *Service) CurrentSchedulerStatus() (SchedulerStatus, error) {
	status, existed, err := s.LoadSchedulerStatus()
	if err != nil {
		return SchedulerStatus{}, err
	}
	if !existed {
		status.ConfigSource = s.schedulerDefaults().ConfigSource
		status.LastMessage = i18n.Text("定时任务未启用。", "Scheduled task is disabled.")
	}
	return status, nil
}

func (s *Service) RefreshSchedulerStatus(snapshot map[string]any) (SchedulerStatus, error) {
	cfg := s.CanaryOpsConfig(snapshot)
	now := s.now()
	return s.UpdateSchedulerStatus(func(status *SchedulerStatus) error {
		applyCanarySchedulerRefresh(status, cfg, now)
		return nil
	})
}

func applyCanarySchedulerRefresh(status *SchedulerStatus, cfg CanaryOpsConfig, now time.Time) {
	activeRun := SchedulerStageActive(status.WorkflowStage)
	status.Enabled = cfg.Enabled
	status.ConfigSource = cfg.ConfigSource
	if !cfg.Enabled {
		status.NextRunAt = ""
		status.NextRunLevel = ""
		status.Level1NextRunAt = ""
		status.Level2NextRunAt = ""
		status.Level3NextRunAt = ""
		status.Level3WakeupPending = false
		if !activeRun {
			status.WorkflowStage = ""
			status.LastMessage = i18n.Text("金丝雀运维未启用。", "Canary ops is disabled.")
		}
		return
	}
	plan := ComputeCanarySchedule(now, *status, cfg)
	status.Level1NextRunAt = formatOptionalRFC3339(plan.Level1NextRunAt)
	status.Level2NextRunAt = formatOptionalRFC3339(plan.Level2NextRunAt)
	status.Level3NextRunAt = formatOptionalRFC3339(plan.Level3NextRunAt)
	if plan.NextRunAt.IsZero() {
		status.Enabled = false
		status.NextRunAt = ""
		status.NextRunLevel = ""
		status.Level3WakeupPending = false
		if !activeRun {
			status.LastMessage = i18n.Text("金丝雀运维已启用，但没有可用的间隔或每日时间规则。", "Canary ops is enabled, but no valid interval or daily time rule is configured.")
		}
		return
	}
	status.NextRunAt = plan.NextRunAt.Format(time.RFC3339)
	status.NextRunLevel = plan.NextRunLevel
	if !activeRun && (status.WorkflowStage == "" || status.WorkflowStage == "load_config_failed" || strings.TrimSpace(status.LastMessage) == "") {
		status.WorkflowStage = ""
		status.LastMessage = i18n.Text("金丝雀运维已启用。", "Canary ops is enabled.")
	}
}

func (s *Service) SchedulerConfig(snapshot map[string]any) SchedulerConfig {
	return scheduler.SchedulerConfigFromSnapshot(snapshot, s.schedulerDefaults())
}

func (s *Service) RunScheduledProbe(ctx context.Context, request SchedulerRunRequest) CommandResult {
	if ctx == nil {
		ctx = context.Background()
	}
	now := s.now()
	taskID := strings.TrimSpace(request.TaskID)
	if taskID == "" {
		taskID = "scheduled-" + now.Format("20060102-150405")
	}
	if !s.schedulerRunMu.TryLock() {
		status, _ := s.CurrentSchedulerStatus()
		return NewCommandResult("SCHEDULER_RUN_SKIPPED", status, i18n.Text("已有定时任务或巡检正在执行，本次运行已跳过。", "A scheduled task or inspection is already running; skipped this run."), true, &taskID, nil)
	}
	defer s.schedulerRunMu.Unlock()
	selection, err := s.selectSchedulerRunConfig(request)
	if err != nil {
		status, _ := s.CurrentSchedulerStatus()
		status.Enabled = false
		status.NextRunAt = ""
		status.NextRunLevel = ""
		status.Level1NextRunAt = ""
		status.Level2NextRunAt = ""
		status.Level3NextRunAt = ""
		status.LastRunAt = now.Format(time.RFC3339)
		status.LastTaskID = taskID
		status.LastProbeStatus = "failed"
		status.LastDNSStatus = ""
		status.LastGitHubStatus = ""
		status.LastMessage = i18n.Textf("读取金丝雀运维配置失败：%v", "Failed to load canary ops configuration: %v", err)
		status.WorkflowStage = "load_config_failed"
		status.ConfigSource = selection.Source
		status.LastSourceProfileAction = ""
		clearSchedulerProgress(&status)
		_ = s.SaveSchedulerStatus(status)
		return NewCommandResult("SCHEDULER_RUN_FAILED", status, status.LastMessage, false, &taskID, nil)
	}
	snapshot := selection.Snapshot
	cfg := s.CanaryOpsConfig(snapshot)
	status, _ := s.CurrentSchedulerStatus()
	if !cfg.Enabled {
		status.Enabled = false
		status.NextRunAt = ""
		status.NextRunLevel = ""
		status.LastRunAt = now.Format(time.RFC3339)
		status.LastTaskID = taskID
		status.LastProbeStatus = "skipped"
		status.LastDNSStatus = "skipped"
		status.LastGitHubStatus = "skipped"
		status.LastMessage = i18n.Text("金丝雀运维未启用，本次已跳过。", "Canary ops is disabled; skipped.")
		status.WorkflowStage = "skipped"
		status.ConfigSource = selection.Source
		status.LastSourceProfileAction = ""
		clearSchedulerProgress(&status)
		status = s.commitCanarySchedulerStatus(status, selection.Source, cfg, now, true)
		return NewCommandResult("SCHEDULER_RUN_SKIPPED", status, status.LastMessage, true, &taskID, nil)
	}

	level := ResolveDueCanaryLevel(now, status, cfg, request.Level)
	if level == "" {
		status.LastMessage = i18n.Text("尚未到下次计划执行时间，本次调度唤醒已忽略。", "The next scheduled run time has not arrived; ignored this scheduler wake-up.")
		return NewCommandResult("SCHEDULER_RUN_SKIPPED", status, status.LastMessage, true, &taskID, nil)
	}
	if level == scheduler.CanaryLevel1 || level == scheduler.CanaryLevel2 {
		return s.runCanaryInspection(ctx, level, snapshot, selection.Source, cfg, status, taskID, now)
	}
	manual := strings.TrimSpace(request.Level) != ""
	return s.runCanaryLevel3(ctx, snapshot, selection.Source, cfg, status, taskID, now, false, manual, nil)
}

func preserveDueCanaryTimes(target *SchedulerStatus, prev SchedulerStatus, now time.Time, maxAge time.Duration, cfg CanaryOpsConfig) {
	keepIfDue := func(raw string) bool {
		ts := parseSchedulerTimestamp(raw)
		return !ts.IsZero() && !ts.After(now) && now.Sub(ts) <= maxAge
	}
	changed := false
	if target.Level1NextRunAt != "" && keepIfDue(prev.Level1NextRunAt) {
		target.Level1NextRunAt = prev.Level1NextRunAt
		changed = true
	}
	if target.Level2NextRunAt != "" && keepIfDue(prev.Level2NextRunAt) {
		target.Level2NextRunAt = prev.Level2NextRunAt
		changed = true
	}
	if target.Level3NextRunAt != "" && (!cfg.DisableLevel3DuringPeakHours || !scheduler.IsCanaryPeakHours(now)) && keepIfDue(prev.Level3NextRunAt) {
		target.Level3NextRunAt = prev.Level3NextRunAt
		changed = true
	}
	if !changed {
		return
	}
	var earliest time.Time
	earliestLevel := ""
	for _, candidate := range []struct {
		level string
		raw   string
	}{
		{scheduler.CanaryLevel3, target.Level3NextRunAt},
		{scheduler.CanaryLevel2, target.Level2NextRunAt},
		{scheduler.CanaryLevel1, target.Level1NextRunAt},
	} {
		ts := parseSchedulerTimestamp(candidate.raw)
		if ts.IsZero() {
			continue
		}
		if earliest.IsZero() || ts.Before(earliest) {
			earliest = ts
			earliestLevel = candidate.level
		}
	}
	if !earliest.IsZero() {
		target.NextRunAt = earliest.Format(time.RFC3339)
		target.NextRunLevel = earliestLevel
	}
}

func (s *Service) runCanaryLevel3(
	ctx context.Context,
	snapshot map[string]any,
	configSource string,
	cfg CanaryOpsConfig,
	status SchedulerStatus,
	taskID string,
	now time.Time,
	wokenUp bool,
	manual bool,
	priorWarnings []string,
) CommandResult {
	status.Enabled = cfg.Enabled
	status.LastRunAt = now.Format(time.RFC3339)
	status.LastRunLevel = scheduler.CanaryLevel3
	status.LastTaskID = taskID
	status.LastProbeStatus = "running"
	status.LastDNSStatus = "skipped"
	status.LastGitHubStatus = "skipped"
	if wokenUp {
		status.LastMessage = i18n.Text("金丝雀 3 级全量补货已由巡检自动唤醒。", "Canary Level 3 full replenishment was woken up automatically by inspection.")
	} else {
		status.LastMessage = i18n.Text("定时测速开始执行。", "Scheduled probe started.")
	}
	status.WorkflowStage = "probe"
	status.ConfigSource = configSource
	status.LastSourceProfileAction = ""
	if !wokenUp {
		status.LastInspectedCount = 0
		status.LastPrunedCount = 0
		status.LastWakeupTriggered = false
	}
	clearSchedulerProgress(&status)
	status = s.commitCanarySchedulerStatus(status, configSource, cfg, now, false)

	if !wokenUp && !manual && cfg.DisableLevel3DuringPeakHours && scheduler.IsCanaryPeakHours(now) {
		status.LastProbeStatus = "skipped"
		status.WorkflowStage = "skipped"
		status.LastMessage = i18n.Text("当前处于高峰期（19:30 至次日 01:00），已按配置跳过 3 级全量测速。", "Currently in peak hours (19:30 to 01:00 next day); skipped Level 3 full probe as configured.")
		status = s.commitCanarySchedulerStatus(status, configSource, cfg, now, true)
		return NewCommandResult("SCHEDULER_RUN_SKIPPED", status, status.LastMessage, true, &taskID, priorWarnings)
	}

	if !wokenUp && !manual {
		cooldownUntil := parseSchedulerTimestamp(status.CooldownUntil)
		if !cooldownUntil.IsZero() && cooldownUntil.After(now) {
			status.LastProbeStatus = "skipped"
			status.WorkflowStage = "skipped"
			status.LastMessage = i18n.Textf("当前处于冷却期至 %s，已跳过定时 3 级全量测速。", "In cooldown until %s; skipped scheduled Level 3 full probe.", cooldownUntil.Format(time.RFC3339))
			status = s.commitCanarySchedulerStatus(status, configSource, cfg, now, true)
			return NewCommandResult("SCHEDULER_RUN_SKIPPED", status, status.LastMessage, true, &taskID, priorWarnings)
		}
	}

	prevPending := status.Level3WakeupPending
	deferredWakeup := !wokenUp && !manual && prevPending
	if s.hasActiveProbeRuntime() {
		status.LastProbeStatus = "skipped"
		status.LastMessage = i18n.Text("已有探测任务运行或暂停，本次定时任务已跳过。", "A probe task is already running or paused; skipped this scheduled run.")
		status.WorkflowStage = "skipped"
		status = s.commitCanarySchedulerStatus(status, configSource, cfg, now, true)
		return NewCommandResult("SCHEDULER_RUN_SKIPPED", status, status.LastMessage, true, &taskID, priorWarnings)
	}
	if deferredWakeup {
		status.LastWakeupTriggered = true
		wokenUp = true
	}

	selectedProviders := canarySelectedProviders(snapshot, cfg.ProviderIDs)
	selectedProviderIDs := make([]string, 0, len(selectedProviders))
	for _, provider := range selectedProviders {
		selectedProviderIDs = append(selectedProviderIDs, provider.ID)
	}
	pushDNS := (cfg.AutoDNSPush || wokenUp) && len(selectedProviderIDs) > 0
	if (cfg.AutoDNSPush || wokenUp) && len(selectedProviderIDs) == 0 {
		if len(canarySelectedProviderIDs(cfg.ProviderIDs)) == 0 {
			priorWarnings = append(priorWarnings, i18n.Text("未勾选任何维护平台，3 级 DNS 回写已跳过。", "No managed DNS provider is selected; Level 3 DNS write skipped."))
		} else {
			priorWarnings = append(priorWarnings, i18n.Text("已勾选的维护平台均已停用、删除或配置不完整，3 级 DNS 回写已跳过。", "All selected managed DNS providers are disabled, deleted, or incomplete; Level 3 DNS write skipped."))
		}
	}
	notifyUpload := pushDNS || cfg.AutoGitHubExport
	var notificationTopEntries []contracts.UploadNotificationTopEntry
	var notificationFunnel *contracts.UploadNotificationFunnel
	var notificationDurationMS int64
	finalize := func(result CommandResult) CommandResult {
		finishNow := s.now()
		if len(priorWarnings) > 0 {
			result.Warnings = notify.DedupeStrings(append(append([]string(nil), priorWarnings...), result.Warnings...))
		}
		if notifyUpload {
			// 通知本身是这次运行的结论，不能因为任务 ctx 已取消就静默丢掉；
			// 发送超时仍由各渠道自己的时限兜住。
			updated, warnings := s.RecordSchedulerUploadNotification(context.WithoutCancel(ctx), snapshot, status, notify.UploadNotificationSourceScheduledProbe, taskID, pushDNS, cfg.AutoGitHubExport, notificationTopEntries, notificationFunnel, notificationDurationMS)
			status = updated
			result.Warnings = notify.DedupeStrings(append(result.Warnings, warnings...))
		}
		status = s.commitCanarySchedulerStatus(status, configSource, cfg, finishNow, true)
		result.Data = status
		return result
	}

	stopCancelWatch := make(chan struct{})
	if ctx.Done() != nil {
		go func() {
			select {
			case <-ctx.Done():
				_ = s.CancelProbe(ProbeControlRequest{TaskID: taskID})
			case <-stopCancelWatch:
			}
		}()
	}
	probeResult, runErr := s.RunProbe(contracts.ProbePayload{
		Config:               snapshot,
		ConfigSource:         configSource,
		DisablePostProbePush: true,
		Sources:              sources.SourcesFromAny(snapshot["sources"]),
		TaskID:               taskID,
	})
	close(stopCancelWatch)
	finishNow := s.now()
	if runErr != nil {
		var taskErr *ProbeTaskError
		if errors.As(runErr, &taskErr) && taskErr.Code == "PROBE_ALREADY_RUNNING" {
			// 与并发启动的探测撞车：按跳过处理，避免污染调度历史、误发通知或丢掉待补货标记。
			status.Level3WakeupPending = prevPending
			if deferredWakeup {
				status.LastWakeupTriggered = false
			}
			status.LastProbeStatus = "skipped"
			status.LastMessage = i18n.Text("已有探测任务运行或暂停，本次定时任务已跳过。", "A probe task is already running or paused; skipped this scheduled run.")
			status.WorkflowStage = "skipped"
			status = s.commitCanarySchedulerStatus(status, configSource, cfg, finishNow, true)
			warnings := notify.DedupeStrings(append(append([]string(nil), priorWarnings...), probeResult.Warnings...))
			return NewCommandResult("SCHEDULER_RUN_SKIPPED", status, status.LastMessage, true, &taskID, warnings)
		}
		if errors.Is(runErr, probecore.ErrProbeCanceled) {
			// 用户终止或冷却熔断：上传链路根本没跑。标成 aborted，既不是失败（不用去查网络）
			// 也不是跳过（不是「没有可推送结果」）。
			status.LastProbeStatus = notify.UploadNotificationStatusAborted
			status.LastDNSStatus = schedulerAbortedStatus(pushDNS)
			status.LastGitHubStatus = schedulerAbortedStatus(cfg.AutoGitHubExport)
			status.LastMessage = i18n.Text("定时测速被终止，本次上传与导出未执行。", "Scheduled probe was terminated; upload and export did not run.")
			status.WorkflowStage = "aborted"
			markCanaryLevelOwnLastRun(&status, scheduler.CanaryLevel3, finishNow)
			return finalize(NewCommandResult("SCHEDULER_RUN_ABORTED", status, status.LastMessage, false, &taskID, probeResult.Warnings))
		}
		status.LastProbeStatus = "failed"
		status.LastDNSStatus = schedulerDownstreamStatus(pushDNS)
		status.LastGitHubStatus = schedulerDownstreamStatus(cfg.AutoGitHubExport)
		status.LastMessage = runErr.Error()
		status.WorkflowStage = "probe_failed"
		forcedCooldown := effectiveForcedCooldownMinutes(cfg.CooldownMinutes)
		status.CooldownUntil = finishNow.Add(time.Duration(forcedCooldown) * time.Minute).Format(time.RFC3339)
		status.LastAlertAt = finishNow.Format(time.RFC3339)
		status.LastAlertMessage = i18n.Textf("金丝雀 3 级全量补货探测失败（%v），已强制进入 %d 分钟冷却期。", "Canary Level 3 full replenishment probe failed (%v); entered mandatory %d-minute cooldown.", runErr, forcedCooldown)
		markCanaryLevelOwnLastRun(&status, scheduler.CanaryLevel3, finishNow)
		return finalize(NewCommandResult("SCHEDULER_RUN_FAILED", status, status.LastMessage, false, &taskID, probeResult.Warnings))
	}

	status.LastProbeStatus = "completed"
	status.LastMessage = i18n.Textf("定时测速完成，结果 %d 条。", "Scheduled probe completed with %d result(s).", len(probeResult.Results))
	status.WorkflowStage = "post_run_source_profiles"
	status.LastSourceProfileAction = s.applySchedulerSourceProfileAction(snapshot, cfg.PostRunSourceProfileAction)
	if status.LastSourceProfileAction == "failed" {
		priorWarnings = append(priorWarnings, i18n.Text("探测后输入源配置更新失败，请查看运行日志。", "Post-run source profile action failed; check runtime logs."))
	}
	selectionResult, selectionErr := notify.BuildUploadSelectionWithColoPaths(snapshot, probeResult.Results, probeResult.Config.DownloadSpeedMetric, s.ColoPaths())
	if selectionErr != nil {
		status.LastProbeStatus = "failed"
		if pushDNS {
			status.LastDNSStatus = "failed"
		}
		if cfg.AutoGitHubExport {
			status.LastGitHubStatus = "failed"
		}
		status.LastMessage = i18n.Textf("上传筛选失败：%v", "Upload selection failed: %v", selectionErr)
		status.WorkflowStage = "upload_selection_failed"
		markCanaryLevelOwnLastRun(&status, scheduler.CanaryLevel3, finishNow)
		return finalize(NewCommandResult("SCHEDULER_RUN_FAILED", status, status.LastMessage, false, &taskID, probeResult.Warnings))
	}
	status.UploadInputCount = len(selectionResult.InputRows)
	status.UploadFilteredCount = len(selectionResult.FilteredRows)
	status.CloudflareUploadCount = len(selectionResult.CloudflareRows)
	status.GitHubUploadCount = len(selectionResult.GitHubRows)
	status.DNSProviders = skippedDNSProviderReports(snapshot)
	if len(selectionResult.Warnings) > 0 {
		status.LastMessage = i18n.Textf("定时测速完成，原始 %d 条，筛选后 %d 条。", "Scheduled probe completed: %d raw, %d after filtering.", len(selectionResult.InputRows), len(selectionResult.FilteredRows)) + " " + strings.Join(selectionResult.Warnings, " ")
	} else {
		status.LastMessage = i18n.Textf("定时测速完成，原始 %d 条，筛选后 %d 条。", "Scheduled probe completed: %d raw, %d after filtering.", len(selectionResult.InputRows), len(selectionResult.FilteredRows))
	}
	notificationTopEntries = notify.BuildUploadNotificationTopEntriesForSnapshot(snapshot, selectionResult.FilteredRows, probeResult.Config.DownloadSpeedMetric)
	notificationFunnel = notify.UploadNotificationFunnelForProbe(probeResult.Source, probeResult.Summary, len(selectionResult.FilteredRows))
	notificationDurationMS = probeResult.DurationMS

	if pushDNS {
		status.WorkflowStage = "dns"
		if len(probeResult.Results) == 0 {
			status.LastDNSStatus = "skipped"
		} else {
			dnsResult := s.PushDNSProviders(ctx, map[string]any{
				"canary_min_keep_ips": cfg.MinKeepIPs,
				"provider_ids":        selectedProviderIDs,
				"config":              snapshot,
				"results":             probeResult.Results,
			})
			status.LastDNSStatus = schedulerDNSStatus(dnsResult)
			status.DNSProviders = DNSProviderReportsFromCommandData(dnsResult.Data)
			if !dnsResult.OK || status.LastDNSStatus == notify.UploadNotificationStatusPartial || status.LastDNSStatus == notify.UploadNotificationStatusHalfSuccess {
				status.LastMessage = dnsResult.Message
			}
			if uploadCount := intValue(mapValue(dnsResult.Data)["upload_count"], -1); uploadCount >= 0 {
				status.CloudflareUploadCount = uploadCount
			}
		}
	}
	if cfg.AutoGitHubExport {
		status.WorkflowStage = "github"
		switch {
		case !notify.GitHubProviderEnabledFromSnapshot(snapshot), len(selectionResult.GitHubRows) == 0:
			status.LastGitHubStatus = "skipped"
		default:
			exportRes, exportErr := s.ExportProbeRowsToGitHub(ctx, snapshot, taskID, selectionResult.GitHubRows)
			if exportErr != nil {
				status.LastGitHubStatus = "failed"
				status.LastMessage = i18n.Textf("%s GitHub 错误：%v", "%s GitHub error: %v", schedulerCompletionMessage(status.LastDNSStatus, status.LastGitHubStatus, cfg.ToSchedulerConfig()), exportErr)
			} else {
				selectionCfg := notify.UploadSelectionConfigFromSnapshot(snapshot)
				if _, halfSuccess := dnsTargetHalfSuccess(exportRes.WrittenRows, selectionCfg.GitHubTopN, effectiveProbeDownloadLimit(probeResult.Config), cfg.MinKeepIPs); halfSuccess {
					status.LastGitHubStatus = notify.UploadNotificationStatusHalfSuccess
				} else {
					status.LastGitHubStatus = "completed"
				}
			}
		}
	}
	status.WorkflowStage = "completed"
	if (pushDNS || cfg.AutoGitHubExport) && status.LastGitHubStatus != "failed" && scheduler.ShouldOverwriteSchedulerDNSMessage(status.LastDNSStatus, status.LastGitHubStatus, pushDNS, cfg.AutoGitHubExport) {
		status.LastMessage = schedulerCompletionMessage(status.LastDNSStatus, status.LastGitHubStatus, cfg.ToSchedulerConfig())
	}

	var alertWarnings []string
	finishNow = s.now()
	forcedCooldown := effectiveForcedCooldownMinutes(cfg.CooldownMinutes)
	githubEnabled := notify.GitHubProviderEnabledFromSnapshot(snapshot)
	alertReason := canaryLevel3NoUsableIPsReason(len(probeResult.Results), selectionResult, status, pushDNS, cfg.AutoGitHubExport, githubEnabled, forcedCooldown)
	if alertReason != "" {
		// 全量测速无合格 IP、过滤后无可用 IP 或 DNS 推送失败：强制进入冷却期并发送失败告警，防止“剔光->补货失败->再唤醒”死循环。
		status.CooldownUntil = finishNow.Add(time.Duration(forcedCooldown) * time.Minute).Format(time.RFC3339)
		status.LastAlertAt = finishNow.Format(time.RFC3339)
		status.LastAlertMessage = alertReason
		if wokenUp || len(probeResult.Results) > 0 {
			status.LastMessage = status.LastAlertMessage
		}
		alertWarnings = s.sendCanaryFailureAlert(context.WithoutCancel(ctx), snapshot, taskID, status.LastAlertMessage)
		markCanaryLevelOwnLastRun(&status, scheduler.CanaryLevel3, finishNow)
	} else {
		if pushDNS && (wokenUp || manual) {
			status.Level3WakeupPending = false
		}
		if cfg.CooldownMinutes > 0 {
			status.CooldownUntil = finishNow.Add(time.Duration(cfg.CooldownMinutes) * time.Minute).Format(time.RFC3339)
		} else {
			status.CooldownUntil = ""
		}
		markCanaryLevelLastRun(&status, scheduler.CanaryLevel3, cfg, finishNow)
	}

	allWarnings := append(append([]string(nil), priorWarnings...), probeResult.Warnings...)
	allWarnings = notify.DedupeStrings(append(allWarnings, alertWarnings...))
	code := "SCHEDULER_RUN_COMPLETED"
	ok := true
	if status.LastDNSStatus == "failed" || status.LastGitHubStatus == "failed" {
		code = "SCHEDULER_RUN_FAILED"
		ok = false
	}
	return finalize(NewCommandResult(code, status, status.LastMessage, ok, &taskID, allWarnings))
}

func canaryLevel3NoUsableIPsReason(probeCount int, selection notify.UploadSelectionResult, status SchedulerStatus, pushDNS, autoGitHub, githubEnabled bool, forcedCooldown int) string {
	if probeCount == 0 {
		return i18n.Textf("金丝雀 3 级全量补货未获得任何合格 IP，已强制进入 %d 分钟冷却期。", "Canary Level 3 full replenishment found no qualified IPs; entered mandatory %d-minute cooldown.", forcedCooldown)
	}
	if len(selection.FilteredRows) == 0 {
		return i18n.Textf("金丝雀 3 级全量补货测速有结果（%d 条），但过滤后无可用 IP，已强制进入 %d 分钟冷却期。", "Canary Level 3 full replenishment produced %d result(s), but none remained after filtering; entered mandatory %d-minute cooldown.", probeCount, forcedCooldown)
	}
	hasDNSTargets := pushDNS && len(status.DNSProviders) > 0
	if hasDNSTargets && status.LastDNSStatus == "failed" {
		return i18n.Textf("金丝雀 3 级全量补货测速有结果（%d 条），但 DNS 推送失败，已强制进入 %d 分钟冷却期。", "Canary Level 3 full replenishment produced %d result(s), but DNS push failed; entered mandatory %d-minute cooldown.", probeCount, forcedCooldown)
	}
	if hasDNSTargets && status.LastDNSStatus == "skipped" {
		return i18n.Textf("金丝雀 3 级全量补货测速有结果（%d 条），但按平台过滤后无可用 IP，已强制进入 %d 分钟冷却期。", "Canary Level 3 full replenishment produced %d result(s), but no IPs matched provider filters; entered mandatory %d-minute cooldown.", probeCount, forcedCooldown)
	}
	if !hasDNSTargets && autoGitHub && githubEnabled && (status.LastGitHubStatus == "skipped" || len(selection.GitHubRows) == 0) {
		return i18n.Textf("金丝雀 3 级全量补货测速有结果（%d 条），但过滤后无可用 IP，已强制进入 %d 分钟冷却期。", "Canary Level 3 full replenishment produced %d result(s), but no IPs remained after filtering; entered mandatory %d-minute cooldown.", probeCount, forcedCooldown)
	}
	return ""
}

func (s *Service) selectSchedulerRunConfig(request SchedulerRunRequest) (scheduler.SchedulerConfigSelection, error) {
	source := strings.TrimSpace(request.ConfigSource)
	if source == "" {
		// All platforms schedule strictly from saved config unless a caller explicitly requests another source.
		source = "saved"
	}
	return s.SelectSchedulerConfig(source, request.Config)
}

func (s *Service) applySchedulerSourceProfileAction(snapshot map[string]any, action string) string {
	store, err := sources.LoadSourceProfileStore(s.StorageLayout().SourceProfilesPath(), sources.DefaultSourceProfilesSchemaVersion)
	if err != nil {
		return "failed"
	}
	groupMode := sources.SourceGroupModeFromSnapshot(snapshot)
	store, status, changed := sources.ApplySchedulerSourceProfileActionWithMode(store, sources.SourcesFromAny(snapshot["sources"]), action, groupMode, s.now())
	if !changed {
		return status
	}
	if status == "created" || status == "updated" {
		for index := range store.Items {
			if store.Items[index].ID == sources.RecentRunSourceProfileID {
				store.Items[index].IPMode = sources.SourceGroupIPMode(groupMode, store.Items[index].Sources)
			}
		}
	}
	if err := s.saveSourceProfiles(store); err != nil {
		return "failed"
	}
	return status
}

func (s *Service) schedulerDefaults() SchedulerConfig {
	s.mu.RLock()
	defaults := s.options.SchedulerDefaults
	s.mu.RUnlock()
	if !defaults.Enabled && defaults.IntervalMinutes == 0 && len(defaults.DailyTimes) == 0 &&
		!defaults.AutoDNSPush && !defaults.AutoGitHubExport && !defaults.SkipIfActive &&
		strings.TrimSpace(defaults.ConfigSource) == "" && strings.TrimSpace(defaults.PostRunSourceProfileAction) == "" {
		defaults.AutoDNSPush = true
		defaults.AutoGitHubExport = true
		defaults.SkipIfActive = true
	}
	if strings.TrimSpace(defaults.ConfigSource) == "" {
		defaults.ConfigSource = "saved"
	}
	if strings.TrimSpace(defaults.PostRunSourceProfileAction) == "" {
		defaults.PostRunSourceProfileAction = SchedulerSourceProfileActionUpdate
	}
	return defaults
}

func (s *Service) hasActiveProbeRuntimeUnlocked() bool {
	if s.canaryProbeTaskID != "" {
		return true
	}
	if s.runtime == nil {
		return false
	}
	state := s.runtime.State()
	return strings.TrimSpace(state.CurrentTaskID) != "" || strings.TrimSpace(state.PausedTaskID) != ""
}

func (s *Service) hasActiveProbeRuntime() bool {
	s.probeInitMu.Lock()
	defer s.probeInitMu.Unlock()
	return s.hasActiveProbeRuntimeUnlocked()
}

func schedulerDNSStatus(result CommandResult) string {
	if result.Code == "DNS_PUSH_PARTIAL" {
		return notify.UploadNotificationStatusPartial
	}
	if result.Code == "DNS_PUSH_HALF_SUCCESS" {
		return notify.UploadNotificationStatusHalfSuccess
	}
	if result.OK {
		return "completed"
	}
	if result.Code == "DNS_INPUT_EMPTY" {
		return "skipped"
	}
	return "failed"
}

func schedulerDownstreamStatus(enabled bool) string {
	if enabled {
		return "failed"
	}
	return "skipped"
}

// schedulerAbortedStatus 是探测被终止时的下游状态：启用的渠道没有机会执行，一律按熔断/终止上报。
func schedulerAbortedStatus(enabled bool) string {
	if enabled {
		return notify.UploadNotificationStatusAborted
	}
	return notify.UploadNotificationStatusSkipped
}

func schedulerCompletionMessage(dnsStatus, githubStatus string, cfg SchedulerConfig) string {
	if !cfg.AutoDNSPush {
		dnsStatus = ""
	}
	if !cfg.AutoGitHubExport {
		githubStatus = ""
	}
	return scheduler.SchedulerCompletionMessage("", dnsStatus, githubStatus)
}

func clearSchedulerProgress(status *SchedulerStatus) {
	status.UploadInputCount = 0
	status.UploadFilteredCount = 0
	status.CloudflareUploadCount = 0
	status.GitHubUploadCount = 0
	status.DNSProviders = nil
	status.UploadNotification = nil
}

func parseSchedulerTimestamp(raw string) time.Time {
	parsed, _ := time.Parse(time.RFC3339, strings.TrimSpace(raw))
	return parsed
}

func (s *Service) SelectSchedulerConfig(source string, provided map[string]any) (scheduler.SchedulerConfigSelection, error) {
	saved, err := s.LoadConfig()
	if err != nil {
		return scheduler.SchedulerConfigSelection{Source: "saved"}, err
	}
	s.mu.RLock()
	policy := s.options.ConfigPolicy
	s.mu.RUnlock()
	switch strings.ToLower(strings.TrimSpace(source)) {
	case "payload", "provided", "request":
		if len(provided) == 0 {
			return scheduler.SchedulerConfigSelection{Source: "payload"}, errors.New(i18n.Text("需要提供定时任务配置", "scheduler payload config is required"))
		}
		return scheduler.SchedulerConfigSelection{Snapshot: sanitizeServiceConfig(provided, policy), Source: "payload"}, nil
	case "draft":
		draft, draftErr := s.LoadDraft()
		if draftErr != nil {
			return scheduler.SchedulerConfigSelection{Source: "draft"}, draftErr
		}
		if !draft.Existed {
			return scheduler.SchedulerConfigSelection{Source: "draft"}, errors.New(i18n.Text("定时任务草稿配置不存在", "scheduler draft config does not exist"))
		}
		return scheduler.SchedulerConfigSelection{Snapshot: draft.Snapshot, Source: "draft"}, nil
	case "draft_preferred":
		draft, draftErr := s.LoadDraft()
		if draftErr != nil {
			return scheduler.SchedulerConfigSelection{Source: "draft"}, draftErr
		}
		if draft.Existed && (!saved.Existed || saved.SavedAt.IsZero() || draft.SavedAt.After(saved.SavedAt)) {
			return scheduler.SchedulerConfigSelection{Snapshot: draft.Snapshot, Source: "draft"}, nil
		}
	}
	return scheduler.SchedulerConfigSelection{Snapshot: saved.Snapshot, Source: "saved"}, nil
}
