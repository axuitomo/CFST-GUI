package appcore

import (
	"context"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/dns"
	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/notify"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/dns/cloudflarecore"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/probecore"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
)

func (s *Service) pushCloudflareDNSCombinedSelections(parent context.Context, snapshot map[string]any, probeCfg probecore.ProbeConfig, baseCfg dns.CloudflareDNSConfig, selection notify.UploadSelectionResult, routes []notify.UploadCloudflareRouteSelection, warnings []string, includePrimary bool) CommandResult {
	ctx, cancel := context.WithTimeout(parent, time.Minute)
	defer cancel()
	client := s.newCloudflareClient(baseCfg.APIToken)
	selectionCfg := notify.UploadSelectionConfigFromSnapshot(snapshot)
	canaryMinKeepIPs := dnsCanaryMinKeepIPs(snapshot)
	targets := make([]map[string]any, 0, len(routes)+1)
	totalUploadCount, successCount, failureCount, skippedCount, halfSuccessCount := 0, 0, 0, 0, 0

	type cloudflareTargetJob struct {
		cfg        dns.CloudflareDNSConfig
		rows       []probecore.ProbeRow
		targetTopN int
		label      string
		kind       string
		route      *notify.UploadCloudflareRouteSelection
	}
	type cloudflareTargetOutcome struct {
		target      map[string]any
		warnings    []string
		uploadCount int
		ok          bool
		skipped     bool
		halfSuccess bool
	}

	executeTarget := func(job cloudflareTargetJob) cloudflareTargetOutcome {
		var target map[string]any
		var ok, skipped bool
		var uploadCount int
		var targetWarnings []string
		if job.route != nil && job.route.Skipped {
			target = s.skippedCloudflareDNSTarget(job.cfg, job.route.Warnings, job.label, job.kind)
			skipped = true
		} else {
			target, ok, skipped, uploadCount, targetWarnings = s.pushCloudflareDNSTarget(ctx, client, job.cfg, job.rows, job.label, job.kind)
		}
		targetCount, halfSuccess := dnsTargetHalfSuccess(uploadCount, job.targetTopN, effectiveProbeDownloadLimit(probeCfg), canaryMinKeepIPs)
		if ok && halfSuccess {
			target["half_success"] = true
			target["status"] = notify.UploadNotificationStatusHalfSuccess
			target["target_count"] = targetCount
		}
		if job.route != nil {
			target["filtered_count"] = job.route.FilteredCount
			target["input_count"] = job.route.InputCount
			target["rule_name"] = job.route.Rule.Name
			target["selected_count"] = len(job.route.Rows)
			if len(job.route.Warnings) > 0 && !job.route.Skipped {
				targetWarnings = append(job.route.Warnings, targetWarnings...)
				target["warnings"] = notify.DedupeStrings(targetWarnings)
			}
		}
		return cloudflareTargetOutcome{
			target:      target,
			warnings:    targetWarnings,
			uploadCount: uploadCount,
			ok:          ok,
			skipped:     skipped,
			halfSuccess: ok && halfSuccess,
		}
	}

	jobs := make([]cloudflareTargetJob, 0, len(routes)+1)
	if includePrimary {
		rows := notify.FilterRowsForCloudflareRecordType(selection.CloudflareRows, baseCfg.RecordType)
		jobs = append(jobs, cloudflareTargetJob{
			cfg:        baseCfg,
			rows:       rows,
			targetTopN: selectionCfg.CloudflareTopN,
			label:      cloudflareTargetLabel(i18n.Text("主目标", "primary target"), baseCfg.RecordName),
			kind:       "primary",
		})
	}
	for index := range routes {
		route := routes[index]
		cfg := baseCfg
		cfg.RecordName, cfg.RecordType = route.Rule.RecordName, route.Rule.RecordType
		rows := notify.FilterRowsForCloudflareRecordType(route.Rows, cfg.RecordType)
		jobs = append(jobs, cloudflareTargetJob{
			cfg:        cfg,
			rows:       rows,
			targetTopN: route.Rule.TopN,
			label:      cloudflareTargetLabel(i18n.Text("分流目标", "routing target"), cloudflareRouteLabel(route.Rule)),
			kind:       "route",
			route:      &route,
		})
	}
	outcomes := make([]cloudflareTargetOutcome, len(jobs))
	runBoundedParallel(len(jobs), maxDNSPushConcurrency, func(index int) {
		outcomes[index] = executeTarget(jobs[index])
	})
	for _, outcome := range outcomes {
		targets = append(targets, outcome.target)
		warnings = append(warnings, outcome.warnings...)
		if outcome.ok {
			successCount++
			totalUploadCount += outcome.uploadCount
			if outcome.halfSuccess {
				halfSuccessCount++
			}
		} else if outcome.skipped {
			skippedCount++
		} else {
			failureCount++
		}
	}
	data := map[string]any{
		"cloudflare_count": totalUploadCount, "failed_targets": failureCount, "filtered_count": len(selection.FilteredRows),
		"half_success": failureCount == 0 && halfSuccessCount > 0, "input_count": len(selection.InputRows),
		"routing_enabled": len(routes) > 0, "skipped_targets": skippedCount,
		"success_targets": successCount, "targets": targets, "upload_count": totalUploadCount,
	}
	if successCount == 0 {
		if failureCount > 0 {
			return NewCommandResult("DNS_PUSH_FAILED", data, i18n.Text("Cloudflare 推送失败：没有目标完成。", "Cloudflare push failed: no target completed."), false, nil, notify.DedupeStrings(warnings))
		}
		return NewCommandResult("DNS_INPUT_EMPTY", data, i18n.Text("Cloudflare 推送已跳过：没有目标包含可上传 IP。", "Cloudflare push skipped: no target had uploadable IPs."), false, nil, notify.DedupeStrings(warnings))
	}
	if failureCount > 0 {
		return NewCommandResult("DNS_PUSH_PARTIAL", data, i18n.Textf("Cloudflare 推送部分完成：成功 %d 个目标，失败 %d 个目标，跳过 %d 个目标。", "Cloudflare push partially completed: %d succeeded, %d failed, %d skipped.", successCount, failureCount, skippedCount), true, nil, notify.DedupeStrings(warnings))
	}
	if halfSuccessCount > 0 {
		return NewCommandResult("DNS_PUSH_HALF_SUCCESS", data, i18n.Textf("Cloudflare 推送半成功：成功 %d 个目标（含 %d 个低于目标），跳过 %d 个目标。", "Cloudflare push partially succeeded: %d succeeded (%d below target), %d skipped.", successCount, halfSuccessCount, skippedCount), true, nil, notify.DedupeStrings(warnings))
	}
	return NewCommandResult("DNS_PUSH_COMPLETED", data, i18n.Textf("Cloudflare 推送完成：成功 %d 个目标，跳过 %d 个目标。", "Cloudflare push completed: %d succeeded, %d skipped.", successCount, skippedCount), true, nil, notify.DedupeStrings(warnings))
}

func (s *Service) skippedCloudflareDNSTarget(cfg dns.CloudflareDNSConfig, routeWarnings []string, label, kind string) map[string]any {
	message := i18n.Textf("Cloudflare %s 已跳过。", "Cloudflare %s skipped.", label)
	if len(routeWarnings) > 0 {
		message = routeWarnings[len(routeWarnings)-1]
	}
	target := map[string]any{
		"kind": kind, "message": message, "ok": false, "record_name": cfg.RecordName, "record_type": cfg.RecordType,
		"skipped": true, "summary": dns.CloudflareSummaryMap(dns.CloudflareDNSPushSummary{}), "upload_count": 0,
		"warnings": notify.DedupeStrings(routeWarnings),
	}
	s.logCloudflarePushTarget("cloudflare.push.target_skipped", kind, cfg, 0, message, nil, nil)
	return target
}

func (s *Service) pushCloudflareDNSTarget(ctx context.Context, client *cloudflarecore.Client, cfg dns.CloudflareDNSConfig, rows []probecore.ProbeRow, label, kind string) (map[string]any, bool, bool, int, []string) {
	target := map[string]any{
		"kind": kind, "record_name": cfg.RecordName, "record_type": cfg.RecordType,
		"summary": dns.CloudflareSummaryMap(dns.CloudflareDNSPushSummary{}), "upload_count": len(rows),
	}
	if len(rows) == 0 {
		message := i18n.Textf("Cloudflare %s：记录类型 %s 没有匹配 IP，已跳过。", "Cloudflare %s: record type %s has no matching IPs and was skipped.", label, cfg.RecordType)
		target["message"], target["ok"], target["skipped"], target["warnings"] = message, false, true, []string{message}
		s.logCloudflarePushTarget("cloudflare.push.target_skipped", kind, cfg, 0, message, nil, nil)
		return target, false, true, 0, []string{message}
	}
	unlock := s.lockDNSPushTarget(cloudflareTargetLockKey(cfg))
	defer unlock()
	result, err := dns.PushCloudflareDNSRecords(ctx, client, cfg, probeRowsIPList(rows))
	if err != nil {
		message := i18n.Textf("Cloudflare %s 推送失败：%s", "Cloudflare %s push failed: %s", label, err)
		target["error"], target["message"], target["ok"], target["skipped"], target["warnings"] = err.Error(), message, false, false, []string{message}
		s.logCloudflarePushTarget("cloudflare.push.target_failed", kind, cfg, len(rows), message, nil, err)
		return target, false, false, 0, []string{message}
	}
	message := i18n.Textf("Cloudflare %s 推送完成：创建 %d、更新 %d、删除 %d、忽略 %d。", "Cloudflare %s push completed: created %d, updated %d, deleted %d, ignored %d.", label, result.Summary.Created, result.Summary.Updated, result.Summary.Deleted, result.Summary.Ignored)
	warnings := append([]string{message}, result.Warnings...)
	target["ignored_entries"], target["message"], target["ok"] = result.IgnoredEntries, message, true
	target["records_after"], target["skipped"], target["summary"], target["warnings"] = result.RecordsAfter, false, dns.CloudflareSummaryMap(result.Summary), notify.DedupeStrings(warnings)
	s.logCloudflarePushTarget("cloudflare.push.target_completed", kind, cfg, len(rows), message, result.Summary, nil)
	return target, true, false, len(rows), warnings
}
