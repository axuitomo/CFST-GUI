package appcore

import (
	"context"
	"strings"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/notify"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/dns/alidnscore"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/dns/dnshecore"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/dns/dnspodcore"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/dns/dnspush"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/probecore"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
)

// providerRowsPush runs one provider push against an already-selected IP list.
// Routing targets call it once per target with a different record name.
type providerRowsPush func(ctx context.Context, provider DNSProviderConfig, rows []probecore.ProbeRow) (dnspush.PushResult, error)

// pushProviderWithRoutingContext pushes the provider's main record (when
// configured) plus every enabled routing rule. It is used by zone-scoped
// providers; Cloudflare keeps its own combined path for proxied/summary details.
func (s *Service) pushProviderWithRoutingContext(ctx context.Context, provider DNSProviderConfig, snapshot map[string]any, rows []probecore.ProbeRow, push providerRowsPush, label string) CommandResult {
	probeCfg, _ := s.probeConfigFromSnapshot(snapshot)
	selection, err := notify.BuildUploadSelectionWithColoPaths(snapshot, rows, probeCfg.DownloadSpeedMetric, s.ColoPaths())
	if err != nil {
		return NewCommandResult("DNS_CONFIG_INVALID", emptyDNSProviderPushData(), err.Error(), false, nil, nil)
	}
	warnings := append([]string(nil), selection.Warnings...)
	routes, routeWarnings := notify.BuildCloudflareRouteSelections(dnsProviderSnapshot(snapshot, provider), selection.FilteredRows, probeCfg.DownloadSpeedMetric, s.ColoPaths())
	warnings = append(warnings, routeWarnings...)

	pushCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()

	targets := make([]map[string]any, 0, len(routes)+1)
	totalUpload, successCount, failureCount, skippedCount, halfSuccessCount := 0, 0, 0, 0, 0
	canaryMinKeepIPs := dnsCanaryMinKeepIPs(snapshot)
	totalSummary := dnspush.Summary{}
	ignored := make([]string, 0)
	recordsAfter := []dnspush.Record{}
	var firstErr error

	type routingPushJob struct {
		cfg         DNSProviderConfig
		rows        []probecore.ProbeRow
		kind        string
		targetLabel string
		route       *notify.UploadCloudflareRouteSelection
	}
	type routingPushOutcome struct {
		target       map[string]any
		warnings     []string
		ignored      []string
		recordsAfter []dnspush.Record
		summary      dnspush.Summary
		uploadCount  int
		ok           bool
		skipped      bool
		halfSuccess  bool
		err          error
	}

	executeTarget := func(job routingPushJob) routingPushOutcome {
		target := map[string]any{
			"kind":         job.kind,
			"record_name":  job.cfg.RecordName,
			"record_type":  job.cfg.RecordType,
			"top_n":        job.cfg.TopN,
			"summary":      dnspush.SummaryMap(dnspush.Summary{}),
			"upload_count": 0,
		}
		if job.route != nil {
			target["filtered_count"] = job.route.FilteredCount
			target["input_count"] = job.route.InputCount
			target["rule_name"] = job.route.Rule.Name
			target["selected_count"] = len(job.route.Rows)
		}
		if job.route != nil && job.route.Skipped {
			message := i18n.Textf("%s 分流目标 %s 已跳过：筛选后没有匹配 IP。", "%s routing target %s skipped: no matching IPs after filtering.", label, job.targetLabel)
			target["message"], target["ok"], target["skipped"] = message, false, true
			target["warnings"] = notify.DedupeStrings(job.route.Warnings)
			return routingPushOutcome{target: target, warnings: job.route.Warnings, skipped: true}
		}
		if len(job.rows) == 0 {
			message := i18n.Textf("%s 目标 %s：记录类型 %s 没有匹配 IP，已跳过。", "%s target %s: no matching IPs for record type %s; skipped.", label, job.targetLabel, job.cfg.RecordType)
			target["message"], target["ok"], target["skipped"], target["warnings"] = message, false, true, []string{message}
			return routingPushOutcome{target: target, warnings: []string{message}, skipped: true}
		}
		targetCtx, targetCancel := context.WithTimeout(pushCtx, time.Minute)
		defer targetCancel()
		unlock := s.lockDNSPushTarget(dnsProviderTargetLockKey(job.cfg))
		defer unlock()
		result, pushErr := push(targetCtx, job.cfg, job.rows)
		targetWarnings := append([]string(nil), result.Warnings...)
		if job.route != nil && len(job.route.Warnings) > 0 {
			targetWarnings = append(targetWarnings, job.route.Warnings...)
		}
		if pushErr != nil {
			message := i18n.Textf("%s 目标 %s 推送失败：%v", "%s target %s push failed: %v", label, job.targetLabel, pushErr)
			target["message"], target["ok"], target["skipped"], target["error"] = message, false, false, pushErr.Error()
			target["warnings"] = notify.DedupeStrings(append(routeWarningsFromRoute(job.route), result.Warnings...))
			return routingPushOutcome{
				target:   target,
				warnings: append(targetWarnings, message),
				err:      pushErr,
			}
		}
		uploadCount := len(normalizeDNSPushIPsForCount(probeRowsIPList(job.rows)))
		targetCount, halfSuccess := dnsTargetHalfSuccess(uploadCount, job.cfg.TopN, effectiveProbeDownloadLimit(probeCfg), canaryMinKeepIPs)
		message := i18n.Textf("%s 目标 %s 推送完成：创建 %d、更新 %d、删除 %d、忽略 %d。", "%s target %s push completed: created %d, updated %d, deleted %d, ignored %d.", label, job.targetLabel, result.Summary.Created, result.Summary.Updated, result.Summary.Deleted, result.Summary.Ignored)
		status := notify.UploadNotificationStatusCompleted
		if halfSuccess {
			status = notify.UploadNotificationStatusHalfSuccess
			message = i18n.Textf("%s 目标 %s 推送半成功（目标 %d 条，实际 %d 条）：创建 %d、更新 %d、删除 %d、忽略 %d。", "%s target %s push half-succeeded (target %d, actual %d): created %d, updated %d, deleted %d, ignored %d.", label, job.targetLabel, targetCount, uploadCount, result.Summary.Created, result.Summary.Updated, result.Summary.Deleted, result.Summary.Ignored)
		}
		target["message"], target["ok"], target["skipped"], target["status"] = message, true, false, status
		target["half_success"], target["target_count"] = halfSuccess, targetCount
		target["summary"], target["upload_count"] = dnspush.SummaryMap(result.Summary), uploadCount
		target["records_after"] = result.RecordsAfter
		target["warnings"] = notify.DedupeStrings(append(routeWarningsFromRoute(job.route), result.Warnings...))
		return routingPushOutcome{
			target:       target,
			warnings:     append(targetWarnings, message),
			ignored:      result.IgnoredEntries,
			recordsAfter: result.RecordsAfter,
			summary:      result.Summary,
			uploadCount:  uploadCount,
			ok:           true,
			halfSuccess:  halfSuccess,
		}
	}

	jobs := make([]routingPushJob, 0, len(routes)+1)
	if dnsProviderHasPrimaryTarget(provider) {
		primaryRows := notify.LimitUploadRows(notify.FilterRowsForCloudflareRecordType(selection.FilteredRows, provider.RecordType), provider.TopN, probeCfg.DownloadSpeedMetric)
		jobs = append(jobs, routingPushJob{
			cfg:         provider,
			rows:        primaryRows,
			kind:        "primary",
			targetLabel: cloudflareTargetLabel(i18n.Text("主目标", "primary target"), dnsProviderPrimaryTargetLabel(provider)),
		})
	}
	for index := range routes {
		route := routes[index]
		cfg := provider
		cfg.RecordName, cfg.RecordType, cfg.TopN = route.Rule.RecordName, route.Rule.RecordType, route.Rule.TopN
		// 分流目标按 record_name 解析所属子域，不继承主目标的子域绑定。
		cfg.Subdomain, cfg.SubdomainID = "", 0
		routeRows := notify.FilterRowsForCloudflareRecordType(route.Rows, cfg.RecordType)
		jobs = append(jobs, routingPushJob{
			cfg:         cfg,
			rows:        routeRows,
			kind:        "route",
			targetLabel: cloudflareTargetLabel(i18n.Text("分流目标", "routing target"), cloudflareRouteLabel(route.Rule)),
			route:       &route,
		})
	}

	outcomes := make([]routingPushOutcome, len(jobs))
	runBoundedParallel(len(jobs), maxDNSPushConcurrency, func(index int) {
		outcomes[index] = executeTarget(jobs[index])
	})
	for _, outcome := range outcomes {
		targets = append(targets, outcome.target)
		warnings = append(warnings, outcome.warnings...)
		switch {
		case outcome.skipped:
			skippedCount++
		case outcome.ok:
			successCount++
			if outcome.halfSuccess {
				halfSuccessCount++
			}
			totalUpload += outcome.uploadCount
			totalSummary.Created += outcome.summary.Created
			totalSummary.Updated += outcome.summary.Updated
			totalSummary.Deleted += outcome.summary.Deleted
			totalSummary.Ignored += outcome.summary.Ignored
			ignored = append(ignored, outcome.ignored...)
			if len(outcome.recordsAfter) > 0 {
				recordsAfter = append(recordsAfter, outcome.recordsAfter...)
			}
		default:
			failureCount++
			if firstErr == nil {
				firstErr = outcome.err
			}
		}
	}

	data := map[string]any{
		"failed_targets":  failureCount,
		"half_success":    failureCount == 0 && halfSuccessCount > 0,
		"ignored_entries": notify.DedupeStrings(ignored),
		"records_after":   recordsAfter,
		"routing_enabled": true,
		"skipped_targets": skippedCount,
		"success_targets": successCount,
		"summary":         dnspush.SummaryMap(totalSummary),
		"targets":         targets,
		"upload_count":    totalUpload,
	}
	switch {
	case successCount == 0 && failureCount > 0:
		code := dnsProviderErrorCode(provider.Provider, firstErr)
		return NewCommandResult(code, data, i18n.Textf("%s 分流推送失败：没有目标完成。", "%s routing push failed: no targets succeeded.", label), false, nil, notify.DedupeStrings(warnings))
	case successCount == 0:
		return NewCommandResult("DNS_INPUT_EMPTY", data, i18n.Textf("%s 分流推送已跳过：没有目标可写。", "%s routing push skipped: no targets to update.", label), false, nil, notify.DedupeStrings(warnings))
	case failureCount > 0:
		return NewCommandResult("DNS_PUSH_PARTIAL", data, i18n.Textf("%s 分流推送部分完成：成功 %d 个目标，失败 %d 个，跳过 %d 个。", "%s routing push partially completed: %d succeeded, %d failed, %d skipped.", label, successCount, failureCount, skippedCount), true, nil, notify.DedupeStrings(warnings))
	case halfSuccessCount > 0:
		return NewCommandResult("DNS_PUSH_HALF_SUCCESS", data, i18n.Textf("%s 分流推送半成功：成功 %d 个目标（含 %d 个低于目标），跳过 %d 个，共推送 %d 条。", "%s routing push half-succeeded: %d target(s) succeeded (%d below target), %d skipped, %d record(s) pushed.", label, successCount, halfSuccessCount, skippedCount, totalUpload), true, nil, notify.DedupeStrings(warnings))
	default:
		return NewCommandResult("DNS_PUSH_COMPLETED", data, i18n.Textf("%s 分流推送完成：成功 %d 个目标，跳过 %d 个，共推送 %d 条。", "%s routing push completed: %d target(s) succeeded, %d skipped, %d record(s) pushed.", label, successCount, skippedCount, totalUpload), true, nil, notify.DedupeStrings(warnings))
	}
}

func routeWarningsFromRoute(route *notify.UploadCloudflareRouteSelection) []string {
	if route == nil {
		return nil
	}
	return route.Warnings
}

// dnsProviderHasPrimaryTarget reports whether the provider has a main record
// independent of routing. DNSHE can address its apex through a subdomain label
// even when the user leaves record_name empty.
func dnsProviderHasPrimaryTarget(provider DNSProviderConfig) bool {
	if strings.TrimSpace(provider.RecordName) != "" {
		return true
	}
	return provider.Provider == DNSProviderDNSHE && (strings.TrimSpace(provider.Subdomain) != "" || provider.SubdomainID > 0)
}

func dnsProviderPrimaryTargetLabel(provider DNSProviderConfig) string {
	if strings.TrimSpace(provider.RecordName) != "" {
		return provider.RecordName
	}
	if strings.TrimSpace(provider.Subdomain) != "" {
		return i18n.Textf("子域名 %s", "subdomain %s", provider.Subdomain)
	}
	if provider.SubdomainID > 0 {
		return i18n.Textf("子域 ID %d", "subdomain ID %d", provider.SubdomainID)
	}
	return ""
}

func (s *Service) pushDNSHERows(ctx context.Context, provider DNSProviderConfig, rows []probecore.ProbeRow) (dnspush.PushResult, error) {
	result, err := dnshecore.Push(ctx, s.newDNSHEClient(provider), dnsheDNSConfig(provider), probeRowsIPList(rows))
	converted := dnspush.PushResult{
		HasInputIPs:    result.HasInputIPs,
		IgnoredEntries: result.IgnoredEntries,
		Summary:        result.Summary,
		Warnings:       result.Warnings,
	}
	for _, record := range result.RecordsAfter {
		converted.RecordsAfter = append(converted.RecordsAfter, dnspush.Record{
			Attrs:   map[string]string{"provider_record_id": record.ProviderRecordID},
			Content: record.Content,
			ID:      record.ID,
			Name:    record.Name,
			TTL:     record.TTL,
			Type:    record.Type,
		})
	}
	return converted, err
}

func (s *Service) pushAliyunRows(ctx context.Context, provider DNSProviderConfig, rows []probecore.ProbeRow) (dnspush.PushResult, error) {
	return alidnscore.Push(ctx, s.newAliyunClient(provider), aliyunDNSConfig(provider), probeRowsIPList(rows))
}

func (s *Service) pushDNSPodRows(ctx context.Context, provider DNSProviderConfig, rows []probecore.ProbeRow) (dnspush.PushResult, error) {
	return dnspodcore.Push(ctx, s.newDNSPodClient(provider), dnspodDNSConfig(provider), probeRowsIPList(rows))
}
