package appcore

import (
	"context"
	"errors"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/notify"
	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/probe"
	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/scheduler"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/dns/dnspush"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/colodict"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/probecore"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/task"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/utils"
)

var (
	errCanaryProbeSkippedActive    = errors.New("canary probe skipped: active probe runtime")
	errCanaryLocalNetworkSuspected = errors.New("all live IPs failed simultaneously (suspected local network or test endpoint outage)")
)

type CanaryOpsHooks struct {
	RunLevel1Trace func(ctx context.Context, snapshot map[string]any, ips []string) (map[string]bool, error)
	RunLevel2Probe func(ctx context.Context, snapshot map[string]any, ips []string, minSpeedMBs float64) (map[string]bool, map[string]bool, error)
}

func (s *Service) CanaryOpsConfig(snapshot map[string]any) CanaryOpsConfig {
	return scheduler.CanaryOpsConfigFromSnapshot(snapshot, s.schedulerDefaults())
}

func (s *Service) NextCanaryRunFromStatus(now time.Time, status SchedulerStatus, cfg CanaryOpsConfig) CanarySchedulePlan {
	return scheduler.ComputeCanarySchedule(now, status, cfg)
}

type canaryTargetState struct {
	client      canaryDNSClient
	provider    DNSProviderConfig
	recordName  string
	addrRecords []dnspush.Record
}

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

	if s.hasActiveProbeRuntime() {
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
		finishNow := s.now()
		dedupedWarnings := notify.DedupeStrings(warnings)
		status.LastProbeStatus = "failed"
		status.WorkflowStage = "dns_read_failed"
		status.LastMessage = i18n.Textf("金丝雀 %s 巡检失败：DNS 记录读取失败（%s）。", "Canary %s inspection failed: failed to read DNS records (%s).", canaryLevelLabel(level), strings.Join(dedupedWarnings, i18n.Text("；", "; ")))
		markCanaryLevelOwnLastRun(&status, level, finishNow)
		status = s.commitCanarySchedulerStatus(status, configSource, cfg, finishNow, true)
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
				finishNow := s.now()
				if errors.Is(probeErr, errCanaryProbeSkippedActive) {
					status.LastProbeStatus = "skipped"
					status.LastMessage = i18n.Text("已有探测任务运行或暂停，本次金丝雀巡检已跳过。", "A probe task is already running or paused; this canary inspection was skipped.")
					status.WorkflowStage = "skipped"
					markCanaryLevelOwnLastRun(&status, level, finishNow)
					status = s.commitCanarySchedulerStatus(status, configSource, cfg, finishNow, true)
					return NewCommandResult("SCHEDULER_RUN_SKIPPED", status, status.LastMessage, true, &taskID, notify.DedupeStrings(warnings))
				}
				if errors.Is(probeErr, errCanaryLocalNetworkSuspected) {
					status.LastProbeStatus = "skipped"
					status.WorkflowStage = "skipped"
					status.LastMessage = i18n.Text("金丝雀 1 级巡检已跳过剔除：全部线上 IP 同时失联，疑似本机网络或测速服务异常。", "Canary Level 1 pruning skipped: all live IPs were unreachable simultaneously, suspected local network or endpoint outage.")
					markCanaryLevelOwnLastRun(&status, level, finishNow)
					status = s.commitCanarySchedulerStatus(status, configSource, cfg, finishNow, true)
					return NewCommandResult("SCHEDULER_RUN_SKIPPED", status, status.LastMessage, true, &taskID, notify.DedupeStrings(warnings))
				}
				status.LastProbeStatus = "failed"
				status.WorkflowStage = "probe_failed"
				status.LastMessage = i18n.Textf("金丝雀 1 级巡检失败：%v", "Canary Level 1 inspection failed: %v", probeErr)
				markCanaryLevelOwnLastRun(&status, level, finishNow)
				status = s.commitCanarySchedulerStatus(status, configSource, cfg, finishNow, true)
				return NewCommandResult("SCHEDULER_RUN_FAILED", status, status.LastMessage, false, &taskID, notify.DedupeStrings(warnings))
			}
			for _, ip := range uniqueIPs {
				if edgeRejected[ip] {
					failCounts[ip]++
					if failCounts[ip] >= max(1, cfg.Level1FailThreshold) {
						pruneIPs[ip] = true
					}
				} else {
					delete(failCounts, ip)
				}
			}
		case scheduler.CanaryLevel2:
			probeCtx, probeCancel := context.WithTimeout(ctx, s.canaryLevel2Timeout(snapshot, len(uniqueIPs)))
			passed, edgeRejected, traceIgnored, probeErr := s.executeCanaryLevel2Probe(probeCtx, taskID, snapshot, uniqueIPs, cfg.Level2MinDownloadMBs)
			probeCancel()
			if probeErr != nil {
				finishNow := s.now()
				if errors.Is(probeErr, errCanaryProbeSkippedActive) {
					status.LastProbeStatus = "skipped"
					status.LastMessage = i18n.Text("已有探测任务运行或暂停，本次金丝雀巡检已跳过。", "A probe task is already running or paused; this canary inspection was skipped.")
					status.WorkflowStage = "skipped"
					markCanaryLevelOwnLastRun(&status, level, finishNow)
					status = s.commitCanarySchedulerStatus(status, configSource, cfg, finishNow, true)
					return NewCommandResult("SCHEDULER_RUN_SKIPPED", status, status.LastMessage, true, &taskID, notify.DedupeStrings(warnings))
				}
				status.LastProbeStatus = "failed"
				status.WorkflowStage = "probe_failed"
				status.LastMessage = i18n.Textf("金丝雀 2 级测速失败：%v", "Canary Level 2 probe failed: %v", probeErr)
				markCanaryLevelOwnLastRun(&status, level, finishNow)
				status = s.commitCanarySchedulerStatus(status, configSource, cfg, finishNow, true)
				return NewCommandResult("SCHEDULER_RUN_FAILED", status, status.LastMessage, false, &taskID, notify.DedupeStrings(warnings))
			}
			if len(uniqueIPs) >= 2 && len(passed) == 0 && len(edgeRejected) == 0 && len(traceIgnored) == 0 {
				finishNow := s.now()
				status.LastProbeStatus = "skipped"
				status.WorkflowStage = "skipped"
				status.LastMessage = i18n.Text("金丝雀 2 级巡检已跳过剔除：全部线上 IP 同时未达标且无边缘拦截特征，疑似本机网络或测速服务异常。", "Canary Level 2 pruning skipped: all live IPs failed simultaneously with no edge rejection signal, suspected local network or endpoint outage.")
				markCanaryLevelOwnLastRun(&status, level, finishNow)
				status = s.commitCanarySchedulerStatus(status, configSource, cfg, finishNow, true)
				return NewCommandResult("SCHEDULER_RUN_SKIPPED", status, status.LastMessage, true, &taskID, notify.DedupeStrings(warnings))
			}
			for _, ip := range uniqueIPs {
				if (passed[ip] || traceIgnored[ip]) && !edgeRejected[ip] {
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
	protectedTargets := 0
	protectedIPs := make(map[string]bool)
	checkNow := s.now()
	cooldownUntil := parseSchedulerTimestamp(status.CooldownUntil)
	inCooldown := !cooldownUntil.IsZero() && cooldownUntil.After(checkNow)
	inPeakHours := cfg.DisableLevel3DuringPeakHours && scheduler.IsCanaryPeakHours(checkNow)
	l3Blocked := inCooldown || inPeakHours
	var dnsWriteCtx context.Context
	var dnsWriteCancel context.CancelFunc
	if len(pruneIPs) > 0 {
		dnsWriteCtx, dnsWriteCancel = context.WithTimeout(ctx, 2*time.Minute)
	}
	for _, target := range activeTargets {
		deletedInTarget := 0
		unlock := s.lockDNSPushTarget(dnsProviderTargetLockKeyForRecord(target.provider, target.recordName))
		currentRecords := target.addrRecords
		if len(pruneIPs) > 0 {
			if latest, listErr := target.client.ListTargetRecords(dnsWriteCtx, target.recordName); listErr != nil {
				deleteFailures++
				warnings = append(warnings, i18n.Textf("%s (%s) 剔除前复核记录失败：%v", "%s (%s) failed to re-read records before pruning: %v", dnsProviderDisplayName(target.provider), target.recordName, listErr))
				unlock()
				continue
			} else {
				currentRecords, _ = splitCanaryDNSRecords(latest)
			}
		}
		maxDeletable := len(currentRecords)
		if l3Blocked && cfg.MinKeepIPs > 0 {
			maxDeletable = max(0, len(currentRecords)-cfg.MinKeepIPs)
		}
		for _, rec := range currentRecords {
			ip := canonicalIPString(rec.Content)
			if !pruneIPs[ip] {
				continue
			}
			if deletedInTarget >= maxDeletable {
				protectedTargets++
				protectedIPs[ip] = true
				needsWakeup = true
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
		remaining := len(currentRecords) - deletedInTarget
		if remaining < cfg.MinKeepIPs {
			needsWakeup = true
		}
	}
	if level == scheduler.CanaryLevel1 {
		for ip := range pruneIPs {
			if !protectedIPs[ip] {
				delete(failCounts, ip)
			}
		}
	}
	if protectedTargets > 0 {
		warnings = append(warnings, i18n.Text("当前无法执行 3 级补货（冷却期或晚高峰），已保留最低数量线上记录。", "Level 3 replenish is currently blocked (cooldown or peak hours); kept minimum live records."))
	}
	if dnsWriteCancel != nil {
		dnsWriteCancel()
	}

	finishNow := s.now()
	status.LastPrunedCount = prunedTotal
	markCanaryLevelLastRun(&status, level, cfg, finishNow)
	warningSuffix := canaryWarningSuffix(readFailures, deleteFailures)

	if needsWakeup {
		cooldownUntil = parseSchedulerTimestamp(status.CooldownUntil)
		if !cooldownUntil.IsZero() && cooldownUntil.After(finishNow) {
			status.LastProbeStatus = "completed"
			status.WorkflowStage = "completed"
			status.LastWakeupTriggered = false
			status.Level3WakeupPending = true
			status.LastMessage = i18n.Textf(
				"金丝雀 %s 巡检完成（检查 %d 个 IP，剔除 %d 条记录）；剩余有效 IP 低于保留阈值(%d)，处于冷却期至 %s，已计划在冷却结束后自动补货。%s",
				"Canary %s inspection completed (checked %d IPs, pruned %d records); remaining valid IPs are below the threshold (%d), in cooldown until %s, replenishment queued after cooldown.%s",
				canaryLevelLabel(level), len(uniqueIPs), prunedTotal, cfg.MinKeepIPs, cooldownUntil.Format(time.RFC3339), warningSuffix,
			)
			status = s.commitCanarySchedulerStatus(status, configSource, cfg, finishNow, true)
			return NewCommandResult("SCHEDULER_RUN_COMPLETED", status, status.LastMessage, true, &taskID, notify.DedupeStrings(warnings))
		}
		finishInPeakHours := cfg.DisableLevel3DuringPeakHours && scheduler.IsCanaryPeakHours(finishNow)
		if finishInPeakHours {
			status.LastProbeStatus = "completed"
			status.WorkflowStage = "completed"
			status.LastWakeupTriggered = false
			status.Level3WakeupPending = true
			status.LastMessage = i18n.Textf(
				"金丝雀 %s 巡检完成（检查 %d 个 IP，剔除 %d 条记录）；剩余有效 IP 低于保留阈值(%d)，当前处于高峰期（19:30 至次日 01:00），已计划在高峰期结束后自动补货。%s",
				"Canary %s inspection completed (checked %d IPs, pruned %d records); remaining valid IPs are below the threshold (%d), currently in peak hours (19:30 to 01:00), replenishment queued after peak hours.%s",
				canaryLevelLabel(level), len(uniqueIPs), prunedTotal, cfg.MinKeepIPs, warningSuffix,
			)
			status = s.commitCanarySchedulerStatus(status, configSource, cfg, finishNow, true)
			return NewCommandResult("SCHEDULER_RUN_COMPLETED", status, status.LastMessage, true, &taskID, notify.DedupeStrings(warnings))
		}
		status.Level3WakeupPending = false
		status.LastWakeupTriggered = true
		return s.runCanaryLevel3(ctx, snapshot, configSource, cfg, status, taskID, finishNow, true, false, warnings)
	}

	if readFailures == 0 && deleteFailures == 0 {
		status.Level3WakeupPending = false
	}
	status.LastProbeStatus = "completed"
	status.WorkflowStage = "completed"
	status.LastMessage = i18n.Textf("金丝雀 %s 巡检完成：检查 %d 个线上 IP，剔除 %d 条异常记录。%s", "Canary %s inspection completed: checked %d live IPs, pruned %d unhealthy records.%s", canaryLevelLabel(level), len(uniqueIPs), prunedTotal, warningSuffix)
	status = s.commitCanarySchedulerStatus(status, configSource, cfg, finishNow, true)
	return NewCommandResult("SCHEDULER_RUN_COMPLETED", status, status.LastMessage, true, &taskID, notify.DedupeStrings(warnings))
}

func canarySelectedProviderIDs(selectedIDs []string) []string {
	ids := make([]string, 0, len(selectedIDs))
	seen := make(map[string]struct{}, len(selectedIDs))
	for _, id := range selectedIDs {
		trimmed := strings.TrimSpace(id)
		if trimmed == "" {
			continue
		}
		if _, exists := seen[trimmed]; exists {
			continue
		}
		seen[trimmed] = struct{}{}
		ids = append(ids, trimmed)
	}
	return ids
}

func canarySelectedProviders(snapshot map[string]any, selectedIDs []string) []DNSProviderConfig {
	ids := canarySelectedProviderIDs(selectedIDs)
	if len(ids) == 0 {
		return nil
	}
	selectedSet := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		selectedSet[id] = struct{}{}
	}
	providers := DNSProvidersFromSnapshot(snapshot)
	result := make([]DNSProviderConfig, 0, len(providers))
	for _, provider := range providers {
		if !provider.Enabled {
			continue
		}
		if _, ok := selectedSet[provider.ID]; !ok {
			continue
		}
		if dnsProviderConfigProblem(provider) != "" {
			continue
		}
		result = append(result, provider)
	}
	return result
}

func canaryTargetsForProvider(ctx context.Context, client canaryDNSClient, provider DNSProviderConfig) ([]string, error) {
	targets := make([]string, 0, 1+len(provider.Routing.Rules))
	add := func(name string) {
		normalized := normalizeDNSRecordName(name)
		if normalized == "" || slices.Contains(targets, normalized) {
			return
		}
		targets = append(targets, normalized)
	}
	if dnsProviderHasPrimaryTarget(provider) {
		primary, err := client.PrimaryRecordName(ctx)
		if err != nil {
			return nil, err
		}
		add(primary)
	}
	if provider.Routing.Enabled {
		for _, rule := range provider.Routing.Rules {
			if rule.Enabled {
				add(rule.RecordName)
			}
		}
	}
	return targets, nil
}

func splitCanaryDNSRecords(records []dnspush.Record) (addr []dnspush.Record, cname []dnspush.Record) {
	for _, rec := range records {
		switch strings.ToUpper(strings.TrimSpace(rec.Type)) {
		case dnspush.RecordTypeA, dnspush.RecordTypeAAAA:
			if canonicalIPString(rec.Content) != "" {
				addr = append(addr, rec)
			}
		case dnspush.RecordTypeCNAME:
			cname = append(cname, rec)
		}
	}
	return addr, cname
}

func canonicalIPString(raw string) string {
	ip := net.ParseIP(strings.TrimSpace(raw))
	if ip == nil {
		return ""
	}
	return ip.String()
}

func (s *Service) newCanaryProbeEngine(ctx context.Context, cfg probecore.ProbeConfig, ips []string) (*task.Engine, map[string]bool, map[string]bool, error) {
	cfg.IPFile = ""
	cfg.IPText = strings.Join(ips, ",")

	edgeRejected := make(map[string]bool)
	traceIgnored := make(map[string]bool)
	var edgeMu sync.Mutex
	recordEdge := func(rawIP string) {
		if ip := canonicalIPString(rawIP); ip != "" {
			edgeMu.Lock()
			edgeRejected[ip] = true
			edgeMu.Unlock()
		}
	}
	recordIgnored := func(rawIP string) {
		if ip := canonicalIPString(rawIP); ip != "" {
			edgeMu.Lock()
			traceIgnored[ip] = true
			edgeMu.Unlock()
		}
	}

	engine, err := probe.NewProbeEngine(cfg, probe.ProbeEngineOptions{
		CaptureAddress: effectiveServiceCaptureAddress(cfg),
		ColoPaths:      colodict.DefaultPaths(s.StorageLayout().Root),
		Hooks: task.Hooks{
			DebugEvent:   s.DebugLogger().Event,
			DebugEnabled: s.DebugLogger().Enabled,
			ProbeContext: func() context.Context { return ctx },
			EdgeRejected: func(rej task.EdgeRejection) {
				recordEdge(rej.IP)
			},
			TraceDiagnostic: func(diag task.TraceDiagnostic) {
				if diag.StatusCode == http.StatusForbidden {
					recordEdge(diag.IP)
				} else if diag.StatusCode == http.StatusTooManyRequests || diag.Reason == "rate_limited" {
					recordIgnored(diag.IP)
				}
			},
		},
	})
	if err != nil {
		return nil, nil, nil, err
	}
	return engine, edgeRejected, traceIgnored, nil
}

func (s *Service) acquireCanaryProbeLock(ctx context.Context, taskID string) (func(), error) {
	id := strings.TrimSpace(taskID)
	if id == "" {
		id = "canary-inspection"
	}
	tryAcquire := func() (func(), bool, error) {
		s.probeInitMu.Lock()
		defer s.probeInitMu.Unlock()
		if s.hasActiveProbeRuntimeUnlocked() {
			return nil, false, errCanaryProbeSkippedActive
		}
		if s.probeMu.TryLock() {
			s.canaryProbeTaskID = id
			return func() {
				s.probeInitMu.Lock()
				s.canaryProbeTaskID = ""
				s.probeInitMu.Unlock()
				s.probeMu.Unlock()
			}, true, nil
		}
		return nil, false, nil
	}
	if unlock, ok, err := tryAcquire(); err != nil || ok {
		return unlock, err
	}
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-ticker.C:
			if unlock, ok, err := tryAcquire(); err != nil || ok {
				return unlock, err
			}
		}
	}
}

func (s *Service) canaryLevel2Timeout(snapshot map[string]any, ipCount int) time.Duration {
	probeCfg, _ := s.probeConfigFromSnapshot(snapshot)
	cfg, _ := probecore.NormalizeProbeConfig(probeCfg, s.probeNormalizeOptions())
	perIP := time.Duration(max(1, cfg.DownloadTimeSeconds+cfg.DownloadWarmupSeconds+2)) * time.Second
	conc := max(1, cfg.Stage3Concurrency)
	batches := (max(1, ipCount) + conc - 1) / conc
	est := time.Duration(batches)*perIP + 2*time.Minute
	return max(3*time.Minute, min(est, 15*time.Minute))
}

func canaryWarningSuffix(readFailures, deleteFailures int) string {
	total := readFailures + deleteFailures
	if total <= 0 {
		return ""
	}
	return i18n.Textf("（另有 %d 个目标读取或剔除异常）", " (%d additional targets failed to read or prune)", total)
}

func (s *Service) executeCanaryLevel1Trace(ctx context.Context, taskID string, snapshot map[string]any, ips []string) (map[string]bool, error) {
	unlock, lockErr := s.acquireCanaryProbeLock(ctx, taskID)
	if lockErr != nil {
		return nil, lockErr
	}
	defer unlock()

	s.mu.RLock()
	hook := s.options.CanaryHooks.RunLevel1Trace
	s.mu.RUnlock()
	if hook != nil {
		return hook(ctx, snapshot, ips)
	}

	probeCfg, _ := s.probeConfigFromSnapshot(snapshot)
	cfg, _ := probecore.NormalizeProbeConfig(probeCfg, s.probeNormalizeOptions())
	cfg.HeadTestCount = 0
	cfg.TraceCFColo = ""

	engine, edgeRejected, traceIgnored, err := s.newCanaryProbeEngine(ctx, cfg, ips)
	if err != nil {
		return nil, err
	}

	pingSet := canaryPingSetFromIPs(ips)
	traceData := s.runTrace(engine, pingSet)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	passed := make(map[string]bool, len(traceData))
	for _, item := range traceData {
		if item.IP != nil {
			if ip := canonicalIPString(item.IP.String()); ip != "" {
				passed[ip] = true
			}
		}
	}
	// 全部线上 IP 同时失联且无 403/1034 或限流特征时，视为疑似本机网络或测速服务异常，避免整批误计失败。
	if len(ips) >= 2 && len(passed) == 0 && len(edgeRejected) == 0 && len(traceIgnored) == 0 {
		return nil, errCanaryLocalNetworkSuspected
	}
	failed := make(map[string]bool, len(edgeRejected))
	for ip := range edgeRejected {
		failed[ip] = true
	}
	for _, ip := range ips {
		if !passed[ip] && !traceIgnored[ip] {
			failed[ip] = true
		}
	}
	return failed, nil
}

func (s *Service) executeCanaryLevel2Probe(ctx context.Context, taskID string, snapshot map[string]any, ips []string, minSpeedMBs float64) (map[string]bool, map[string]bool, map[string]bool, error) {
	unlock, lockErr := s.acquireCanaryProbeLock(ctx, taskID)
	if lockErr != nil {
		return nil, nil, nil, lockErr
	}
	defer unlock()

	s.mu.RLock()
	hook := s.options.CanaryHooks.RunLevel2Probe
	s.mu.RUnlock()
	if hook != nil {
		passed, edgeRejected, err := hook(ctx, snapshot, ips, minSpeedMBs)
		return passed, edgeRejected, nil, err
	}

	probeCfg, _ := s.probeConfigFromSnapshot(snapshot)
	cfg, _ := probecore.NormalizeProbeConfig(probeCfg, s.probeNormalizeOptions())
	primaryMin := cfg.MinSpeedMB
	if minSpeedMBs > primaryMin {
		primaryMin = minSpeedMBs
	}
	fallbackMin := cfg.FallbackMinSpeedMB
	targetLimit := cfg.DownloadSuccessLimit
	useFallback := targetLimit > 0 && fallbackMin > 0 && fallbackMin < primaryMin

	cfg.DisableDownload = false
	cfg.HeadTestCount = 0
	cfg.Stage3Limit = 0
	cfg.PrintNum = 0
	cfg.DownloadSuccessLimit = 0
	cfg.FallbackMinSpeedMB = 0
	if useFallback {
		cfg.MinSpeedMB = fallbackMin
	} else {
		cfg.MinSpeedMB = primaryMin
	}

	engine, edgeRejected, traceIgnored, err := s.newCanaryProbeEngine(ctx, cfg, ips)
	if err != nil {
		return nil, nil, nil, err
	}

	tcpData, tcpErr := s.runTCP(engine)
	if tcpErr != nil {
		return nil, nil, nil, tcpErr
	}
	if ctx.Err() != nil {
		return nil, nil, nil, ctx.Err()
	}
	traceData := s.runTrace(engine, tcpData)
	if ctx.Err() != nil {
		return nil, nil, nil, ctx.Err()
	}
	for _, item := range traceData {
		if item.IP != nil {
			if ip := canonicalIPString(item.IP.String()); ip != "" {
				delete(traceIgnored, ip)
			}
		}
	}
	downloadData := s.runDownload(engine, traceData)
	if ctx.Err() != nil {
		return nil, nil, nil, ctx.Err()
	}

	selected, _ := task.SelectDownloadSpeedResults(downloadData, primaryMin, fallbackMin, targetLimit, cfg.DownloadSpeedMetric)
	passed := make(map[string]bool, len(selected))
	for _, item := range selected {
		if item.IP == nil {
			continue
		}
		if ip := canonicalIPString(item.IP.String()); ip != "" {
			passed[ip] = true
		}
	}
	return passed, edgeRejected, traceIgnored, nil
}

func canaryPingSetFromIPs(ips []string) utils.PingDelaySet {
	set := make(utils.PingDelaySet, 0, len(ips))
	for _, raw := range ips {
		parsed := net.ParseIP(strings.TrimSpace(raw))
		if parsed == nil {
			continue
		}
		set = append(set, utils.CloudflareIPData{
			PingData: &utils.PingData{
				IP: &net.IPAddr{IP: parsed},
			},
		})
	}
	return set
}

func (s *Service) sendCanaryFailureAlert(ctx context.Context, snapshot map[string]any, taskID, message string) []string {
	input := notify.TaskFailureNotificationInput{
		CreatedAt: s.now(),
		Message:   message,
		Stage:     "canary_level3_replenish",
		TaskID:    taskID,
	}
	s.mu.RLock()
	client, baseURL := s.options.HTTPClient, s.options.TelegramAPIBaseURL
	s.mu.RUnlock()

	var warnings []string
	if err := notify.SendTelegramTaskFailureNotification(ctx, snapshot, input, client, baseURL); err != nil {
		warnings = append(warnings, i18n.Text("Telegram 失败告警发送失败：", "Telegram failure alert failed: ")+err.Error())
	}
	if err := notify.SendWebhookTaskFailureNotification(ctx, snapshot, input, client); err != nil {
		warnings = append(warnings, i18n.Text("Webhook 失败告警发送失败：", "Webhook failure alert failed: ")+err.Error())
	}
	if err := notify.SendEmailTaskFailureNotification(ctx, snapshot, input); err != nil {
		warnings = append(warnings, i18n.Text("邮件失败告警发送失败：", "Email failure alert failed: ")+err.Error())
	}
	return notify.DedupeStrings(warnings)
}

func effectiveForcedCooldownMinutes(configured int) int {
	if configured > 0 {
		return configured
	}
	return probecore.DefaultCanaryCooldownMinutes
}

func markCanaryLevelOwnLastRun(status *SchedulerStatus, level string, now time.Time) {
	ts := now.Format(time.RFC3339)
	switch level {
	case scheduler.CanaryLevel1:
		status.Level1LastRunAt = ts
	case scheduler.CanaryLevel2:
		status.Level2LastRunAt = ts
	case scheduler.CanaryLevel3:
		status.Level3LastRunAt = ts
	}
}

func markCanaryLevelLastRun(status *SchedulerStatus, level string, cfg CanaryOpsConfig, now time.Time) {
	markCanaryLevelOwnLastRun(status, level, now)
	ts := now.Format(time.RFC3339)
	switch level {
	case scheduler.CanaryLevel2:
		if cfg.Level1IntervalMinutes > 0 {
			status.Level1LastRunAt = ts
		}
	case scheduler.CanaryLevel3:
		if cfg.Level1IntervalMinutes > 0 {
			status.Level1LastRunAt = ts
		}
		if cfg.Level2IntervalMinutes > 0 || len(cfg.Level2DailyTimes) > 0 {
			status.Level2LastRunAt = ts
		}
	}
}

func (s *Service) effectiveRearmCanaryConfig(configSource string, fallback CanaryOpsConfig) CanaryOpsConfig {
	source := strings.ToLower(strings.TrimSpace(configSource))
	if source == "payload" || source == "provided" || source == "request" {
		return fallback
	}
	selection, err := s.SelectSchedulerConfig(configSource, nil)
	if err != nil || len(selection.Snapshot) == 0 {
		return fallback
	}
	return s.CanaryOpsConfig(selection.Snapshot)
}

func (s *Service) commitCanarySchedulerStatus(runStatus SchedulerStatus, configSource string, fallbackCfg CanaryOpsConfig, now time.Time, rearm bool) SchedulerStatus {
	effectiveCfg := fallbackCfg
	if rearm {
		effectiveCfg = s.effectiveRearmCanaryConfig(configSource, fallbackCfg)
	}
	updated, err := s.UpdateSchedulerStatus(func(disk *SchedulerStatus) error {
		disk.LastRunAt = runStatus.LastRunAt
		disk.LastRunLevel = runStatus.LastRunLevel
		disk.LastTaskID = runStatus.LastTaskID
		disk.LastProbeStatus = runStatus.LastProbeStatus
		disk.LastDNSStatus = runStatus.LastDNSStatus
		disk.LastGitHubStatus = runStatus.LastGitHubStatus
		disk.LastMessage = runStatus.LastMessage
		disk.WorkflowStage = runStatus.WorkflowStage
		disk.LastSourceProfileAction = runStatus.LastSourceProfileAction
		disk.UploadInputCount = runStatus.UploadInputCount
		disk.UploadFilteredCount = runStatus.UploadFilteredCount
		disk.CloudflareUploadCount = runStatus.CloudflareUploadCount
		disk.GitHubUploadCount = runStatus.GitHubUploadCount
		disk.DNSProviders = runStatus.DNSProviders
		disk.UploadNotification = runStatus.UploadNotification
		if runStatus.Level1LastRunAt != "" {
			disk.Level1LastRunAt = runStatus.Level1LastRunAt
		}
		if runStatus.Level2LastRunAt != "" {
			disk.Level2LastRunAt = runStatus.Level2LastRunAt
		}
		if runStatus.Level3LastRunAt != "" {
			disk.Level3LastRunAt = runStatus.Level3LastRunAt
		}
		disk.CooldownUntil = runStatus.CooldownUntil
		disk.Level3WakeupPending = runStatus.Level3WakeupPending
		disk.Level1FailCounts = runStatus.Level1FailCounts
		disk.LastInspectedCount = runStatus.LastInspectedCount
		disk.LastPrunedCount = runStatus.LastPrunedCount
		disk.LastWakeupTriggered = runStatus.LastWakeupTriggered
		disk.LastAlertAt = runStatus.LastAlertAt
		disk.LastAlertMessage = runStatus.LastAlertMessage
		if rearm {
			disk.Enabled = effectiveCfg.Enabled
			disk.ConfigSource = effectiveCfg.ConfigSource
			if !effectiveCfg.Enabled {
				disk.NextRunAt = ""
				disk.NextRunLevel = ""
				disk.Level1NextRunAt = ""
				disk.Level2NextRunAt = ""
				disk.Level3NextRunAt = ""
				disk.Level3WakeupPending = false
			} else {
				rearmCanarySchedulerStatus(disk, effectiveCfg, now)
				if disk.NextRunAt == "" {
					disk.Enabled = false
					disk.Level3WakeupPending = false
				}
			}
		} else {
			if strings.TrimSpace(disk.ConfigSource) == "" {
				disk.ConfigSource = runStatus.ConfigSource
			}
			if !scheduler.SchedulerStageActive(disk.WorkflowStage) {
				disk.Enabled = effectiveCfg.Enabled
			}
		}
		return nil
	})
	if err != nil {
		if rearm {
			runStatus.Enabled = effectiveCfg.Enabled
			rearmCanarySchedulerStatus(&runStatus, effectiveCfg, now)
		}
		return runStatus
	}
	return updated
}

func rearmCanarySchedulerStatus(status *SchedulerStatus, cfg CanaryOpsConfig, now time.Time) {
	plan := scheduler.ComputeCanarySchedule(now, *status, cfg)
	if plan.NextRunAt.IsZero() {
		status.NextRunAt = ""
		status.NextRunLevel = ""
	} else {
		status.NextRunAt = plan.NextRunAt.Format(time.RFC3339)
		status.NextRunLevel = plan.NextRunLevel
	}
	status.Level1NextRunAt = formatOptionalRFC3339(plan.Level1NextRunAt)
	status.Level2NextRunAt = formatOptionalRFC3339(plan.Level2NextRunAt)
	status.Level3NextRunAt = formatOptionalRFC3339(plan.Level3NextRunAt)
}

func formatOptionalRFC3339(ts time.Time) string {
	if ts.IsZero() {
		return ""
	}
	return ts.Format(time.RFC3339)
}

func canaryLevelLabel(level string) string {
	switch level {
	case scheduler.CanaryLevel1:
		return i18n.Text("1 级（轻量边缘巡检）", "Level 1 (Light Edge Check)")
	case scheduler.CanaryLevel2:
		return i18n.Text("2 级（线上 IP 完整测速）", "Level 2 (Full Live IP Probe)")
	default:
		return i18n.Text("3 级（全量补货）", "Level 3 (Full Replenish)")
	}
}

func cloneCanaryFailCounts(source map[string]int) map[string]int {
	if len(source) == 0 {
		return map[string]int{}
	}
	cloned := make(map[string]int, len(source))
	for k, v := range source {
		if v > 0 {
			cloned[k] = v
		}
	}
	return cloned
}
