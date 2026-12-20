package appcore

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/notify"
	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/scheduler"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
)

func (s *Service) runCanaryInspection(
	ctx context.Context,
	level string,
	snapshot map[string]any,
	configSource string,
	cfg CanaryOpsConfig,
	status SchedulerStatus,
	taskID string,
	now time.Time,
) CommandResult {
	status.Enabled = cfg.Enabled
	status.LastRunAt = now.Format(time.RFC3339)
	status.LastRunLevel = level
	status.LastTaskID = taskID
	status.LastProbeStatus = "running"
	status.LastDNSStatus = "skipped"
	status.LastGitHubStatus = "skipped"
	status.LastMessage = i18n.Textf("金丝雀 %s 巡检开始执行。", "Canary %s inspection started.", canaryLevelLabel(level))
	status.WorkflowStage = "canary_" + level
	status.ConfigSource = configSource
	status.LastSourceProfileAction = ""
	status.LastInspectedCount = 0
	status.LastPrunedCount = 0
	status.LastWakeupTriggered = false
	clearSchedulerProgress(&status)
	status = s.commitCanarySchedulerStatus(status, configSource, cfg, now, false)

	if cfg.SkipIfActive && s.hasActiveProbeRuntime() {
		status.LastProbeStatus = "skipped"
		status.LastMessage = i18n.Text("已有探测任务运行或暂停，本次金丝雀巡检已跳过。", "A probe task is already running or paused; this canary inspection was skipped.")
		status.WorkflowStage = "skipped"
		markCanaryLevelOwnLastRun(&status, level, now)
		status = s.commitCanarySchedulerStatus(status, configSource, cfg, now, true)
		return NewCommandResult("SCHEDULER_RUN_SKIPPED", status, status.LastMessage, true, &taskID, nil)
	}

	selectedProviders := canarySelectedProviders(snapshot, cfg.ProviderIDs)
	if len(selectedProviders) == 0 {
		status.LastProbeStatus = "skipped"
		status.LastMessage = i18n.Textf("金丝雀 %s 巡检已跳过：未勾选有效且已启用的 DNS 解析平台。", "Canary %s inspection skipped: no valid enabled DNS provider is selected.", canaryLevelLabel(level))
		status.WorkflowStage = "completed"
		markCanaryLevelOwnLastRun(&status, level, now)
		status = s.commitCanarySchedulerStatus(status, configSource, cfg, now, true)
		return NewCommandResult("SCHEDULER_RUN_COMPLETED", status, status.LastMessage, true, &taskID, nil)
	}

	dnsReadCtx, dnsReadCancel := context.WithTimeout(ctx, 2*time.Minute)

	var warnings []string
	var activeTargets []canaryTargetState
	uniqueIPs := make([]string, 0)
	seenIPs := make(map[string]struct{})
	needsWakeup := false
	readFailures := 0
	successfulTargets := 0

	for _, provider := range selectedProviders {
		module, ok := dnsProviderModuleFor(provider.Provider)
		if !ok || module.canaryClient == nil {
			continue
		}
		client := module.canaryClient(s, provider)
		targets, targetErr := canaryTargetsForProvider(dnsReadCtx, client, provider)
		if targetErr != nil {
			readFailures++
			warnings = append(warnings, i18n.Textf("%s 目标解析失败：%v", "%s target resolution failed: %v", dnsProviderDisplayName(provider), targetErr))
			continue
		}
		for _, targetName := range targets {
			records, listErr := client.ListTargetRecords(dnsReadCtx, targetName)
			if listErr != nil {
				readFailures++
				warnings = append(warnings, i18n.Textf("%s (%s) 读取记录失败：%v", "%s (%s) failed to read records: %v", dnsProviderDisplayName(provider), targetName, listErr))
				continue
			}
			successfulTargets++
			addrRecords, cnameRecords := splitCanaryDNSRecords(records)
			if len(addrRecords) == 0 && len(cnameRecords) > 0 {
				if !provider.AllowCNAME {
					// 未开启 allowCNAME：严格遵守边界，直接跳过不修改、不触发补货。
					continue
				}
				// 已开启 allowCNAME 且线上仅有 CNAME：视作 0 条有效 A/AAAA 记录。
				if cfg.MinKeepIPs > 0 {
					needsWakeup = true
				}
				continue
			}
			if len(addrRecords) == 0 {
				if cfg.MinKeepIPs > 0 {
					needsWakeup = true
				}
				continue
			}
			activeTargets = append(activeTargets, canaryTargetState{
				client:      client,
				provider:    provider,
				recordName:  targetName,
				addrRecords: addrRecords,
			})
			for _, rec := range addrRecords {
				ip := canonicalIPString(rec.Content)
				if ip == "" {
					continue
				}
				if _, exists := seenIPs[ip]; !exists {
					seenIPs[ip] = struct{}{}
					uniqueIPs = append(uniqueIPs, ip)
				}
			}
		}
	}
	dnsReadCancel()

	if readFailures > 0 && successfulTargets == 0 {
		dedupedWarnings := notify.DedupeStrings(warnings)
		status.LastProbeStatus = "failed"
		status.WorkflowStage = "dns_read_failed"
		status.LastMessage = i18n.Textf("金丝雀 %s 巡检失败：DNS 记录读取失败（%s）。", "Canary %s inspection failed: failed to read DNS records (%s).", canaryLevelLabel(level), strings.Join(dedupedWarnings, i18n.Text("；", "; ")))
		markCanaryLevelOwnLastRun(&status, level, now)
		status = s.commitCanarySchedulerStatus(status, configSource, cfg, now, true)
		return NewCommandResult("SCHEDULER_RUN_FAILED", status, status.LastMessage, false, &taskID, dedupedWarnings)
	}

	status.LastInspectedCount = len(uniqueIPs)
	failCounts := cloneCanaryFailCounts(status.Level1FailCounts)
	pruneIPs := make(map[string]bool)

	if len(uniqueIPs) > 0 {
		switch level {
		case scheduler.CanaryLevel1:
			probeCtx, probeCancel := context.WithTimeout(ctx, 2*time.Minute)
			edgeRejected, probeErr := s.executeCanaryLevel1Trace(probeCtx, taskID, snapshot, uniqueIPs)
			probeCancel()
			if probeErr != nil {
				if errors.Is(probeErr, errCanaryProbeSkippedActive) {
					status.LastProbeStatus = "skipped"
					status.LastMessage = i18n.Text("已有探测任务运行或暂停，本次金丝雀巡检已跳过。", "A probe task is already running or paused; this canary inspection was skipped.")
					status.WorkflowStage = "skipped"
					markCanaryLevelOwnLastRun(&status, level, now)
					status = s.commitCanarySchedulerStatus(status, configSource, cfg, now, true)
					return NewCommandResult("SCHEDULER_RUN_SKIPPED", status, status.LastMessage, true, &taskID, notify.DedupeStrings(warnings))
				}
				status.LastProbeStatus = "failed"
				status.WorkflowStage = "probe_failed"
				status.LastMessage = i18n.Textf("金丝雀 1 级巡检失败：%v", "Canary Level 1 inspection failed: %v", probeErr)
				markCanaryLevelOwnLastRun(&status, level, now)
				status = s.commitCanarySchedulerStatus(status, configSource, cfg, now, true)
				return NewCommandResult("SCHEDULER_RUN_FAILED", status, status.LastMessage, false, &taskID, notify.DedupeStrings(warnings))
			}
			for _, ip := range uniqueIPs {
				if edgeRejected[ip] {
					failCounts[ip]++
					if failCounts[ip] >= max(1, cfg.Level1FailThreshold) {
						pruneIPs[ip] = true
						delete(failCounts, ip)
					}
				} else {
					delete(failCounts, ip)
				}
			}
		case scheduler.CanaryLevel2:
			probeCtx, probeCancel := context.WithTimeout(ctx, s.canaryLevel2Timeout(snapshot, len(uniqueIPs)))
			passed, edgeRejected, probeErr := s.executeCanaryLevel2Probe(probeCtx, taskID, snapshot, uniqueIPs, cfg.Level2MinDownloadMBs)
			probeCancel()
			if probeErr != nil {
				if errors.Is(probeErr, errCanaryProbeSkippedActive) {
					status.LastProbeStatus = "skipped"
					status.LastMessage = i18n.Text("已有探测任务运行或暂停，本次金丝雀巡检已跳过。", "A probe task is already running or paused; this canary inspection was skipped.")
					status.WorkflowStage = "skipped"
					markCanaryLevelOwnLastRun(&status, level, now)
					status = s.commitCanarySchedulerStatus(status, configSource, cfg, now, true)
					return NewCommandResult("SCHEDULER_RUN_SKIPPED", status, status.LastMessage, true, &taskID, notify.DedupeStrings(warnings))
				}
				status.LastProbeStatus = "failed"
				status.WorkflowStage = "probe_failed"
				status.LastMessage = i18n.Textf("金丝雀 2 级测速失败：%v", "Canary Level 2 probe failed: %v", probeErr)
				markCanaryLevelOwnLastRun(&status, level, now)
				status = s.commitCanarySchedulerStatus(status, configSource, cfg, now, true)
				return NewCommandResult("SCHEDULER_RUN_FAILED", status, status.LastMessage, false, &taskID, notify.DedupeStrings(warnings))
			}
			for _, ip := range uniqueIPs {
				if passed[ip] && !edgeRejected[ip] {
					delete(failCounts, ip)
				} else {
					pruneIPs[ip] = true
					delete(failCounts, ip)
				}
			}
		}
	}

	// 清理不再存在于任何被巡检域名上的旧防抖计数，避免状态文件无限累积。
	for ip := range failCounts {
		if _, active := seenIPs[ip]; !active {
			delete(failCounts, ip)
		}
	}
	status.Level1FailCounts = failCounts

	prunedTotal := 0
	deleteFailures := 0
	var dnsWriteCtx context.Context
	var dnsWriteCancel context.CancelFunc
	if len(pruneIPs) > 0 {
		dnsWriteCtx, dnsWriteCancel = context.WithTimeout(ctx, 2*time.Minute)
	}
	for _, target := range activeTargets {
		deletedInTarget := 0
		unlock := s.lockDNSPushTarget(dnsProviderTargetLockKeyForRecord(target.provider, target.recordName))
		for _, rec := range target.addrRecords {
			ip := canonicalIPString(rec.Content)
			if !pruneIPs[ip] {
				continue
			}
			if delErr := target.client.DeleteRecord(dnsWriteCtx, rec); delErr != nil {
				deleteFailures++
				warnings = append(warnings, i18n.Textf("%s (%s) 剔除 %s 失败：%v", "%s (%s) failed to prune %s: %v", dnsProviderDisplayName(target.provider), target.recordName, ip, delErr))
				continue
			}
			deletedInTarget++
			prunedTotal++
		}
		unlock()
		remaining := len(target.addrRecords) - deletedInTarget
		if remaining < cfg.MinKeepIPs {
			needsWakeup = true
		}
	}
	if dnsWriteCancel != nil {
		dnsWriteCancel()
	}

	status.LastPrunedCount = prunedTotal
	markCanaryLevelLastRun(&status, level, cfg, now)
	warningSuffix := canaryWarningSuffix(readFailures, deleteFailures)

	if needsWakeup {
		cooldownUntil := parseSchedulerTimestamp(status.CooldownUntil)
		if !cooldownUntil.IsZero() && cooldownUntil.After(now) {
			status.LastProbeStatus = "completed"
			status.WorkflowStage = "completed"
			status.LastWakeupTriggered = false
			status.LastMessage = i18n.Textf(
				"金丝雀 %s 巡检完成（检查 %d 个 IP，剔除 %d 条记录）；剩余有效 IP 低于保留阈值(%d)，处于冷却期至 %s，已跳过自动唤醒。%s",
				"Canary %s inspection completed (checked %d IPs, pruned %d records); remaining valid IPs are below the threshold (%d), in cooldown until %s, auto-wakeup skipped.%s",
				canaryLevelLabel(level), len(uniqueIPs), prunedTotal, cfg.MinKeepIPs, cooldownUntil.Format(time.RFC3339), warningSuffix,
			)
			status = s.commitCanarySchedulerStatus(status, configSource, cfg, now, true)
			return NewCommandResult("SCHEDULER_RUN_COMPLETED", status, status.LastMessage, true, &taskID, notify.DedupeStrings(warnings))
		}
		if cfg.DisableLevel3DuringPeakHours && scheduler.IsCanaryPeakHours(now) {
			status.LastProbeStatus = "completed"
			status.WorkflowStage = "completed"
			status.LastWakeupTriggered = false
			status.LastMessage = i18n.Textf(
				"金丝雀 %s 巡检完成（检查 %d 个 IP，剔除 %d 条记录）；剩余有效 IP 低于保留阈值(%d)，当前处于高峰期（19:30 至次日 01:00），已跳过 3 级补货。%s",
				"Canary %s inspection completed (checked %d IPs, pruned %d records); remaining valid IPs are below the threshold (%d), currently in peak hours (19:30 to 01:00), Level 3 replenishment skipped.%s",
				canaryLevelLabel(level), len(uniqueIPs), prunedTotal, cfg.MinKeepIPs, warningSuffix,
			)
			status = s.commitCanarySchedulerStatus(status, configSource, cfg, now, true)
			return NewCommandResult("SCHEDULER_RUN_COMPLETED", status, status.LastMessage, true, &taskID, notify.DedupeStrings(warnings))
		}
		status.LastWakeupTriggered = true
		return s.runCanaryLevel3(ctx, snapshot, configSource, cfg, status, taskID, now, true, warnings)
	}

	status.LastProbeStatus = "completed"
	status.WorkflowStage = "completed"
	status.LastMessage = i18n.Textf("金丝雀 %s 巡检完成：检查 %d 个线上 IP，剔除 %d 条异常记录。%s", "Canary %s inspection completed: checked %d live IPs, pruned %d unhealthy records.%s", canaryLevelLabel(level), len(uniqueIPs), prunedTotal, warningSuffix)
	status = s.commitCanarySchedulerStatus(status, configSource, cfg, now, true)
	return NewCommandResult("SCHEDULER_RUN_COMPLETED", status, status.LastMessage, true, &taskID, notify.DedupeStrings(warnings))
}
