package appcore

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/dns"
	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/export"
	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/notify"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/dns/cloudflarecore"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/probecore"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
)

func (s *Service) invokeCloudflareList(payloadJSON string) CommandResult {
	payload, err := decodeCommandObject(payloadJSON)
	if err != nil {
		return NewCommandResult("COMMAND_PAYLOAD_INVALID", nil, err.Error(), false, nil, nil)
	}
	cfg, warnings, err := dns.CloudflareDNSListConfigFromPayload(payload)
	if err != nil {
		return NewCommandResult("DNS_CONFIG_INVALID", nil, err.Error(), false, nil, warnings)
	}
	options, err := cloudflareDNSListOptionsFromPayload(payload, cfg)
	if err != nil {
		return NewCommandResult("DNS_CONFIG_INVALID", nil, err.Error(), false, nil, warnings)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	records, err := s.newCloudflareClient(cfg.APIToken).ListRecordsWithOptions(ctx, cfg, options)
	if err != nil {
		return NewCommandResult("DNS_LIST_FAILED", nil, err.Error(), false, nil, warnings)
	}
	target := i18n.Text("当前域名区", "current zone")
	if strings.TrimSpace(options.Name) != "" {
		target = strings.TrimSpace(options.Name)
	}
	return NewCommandResult("DNS_RECORDS_LISTED", map[string]any{
		"count": len(records), "records": records,
	}, i18n.Textf("已读取 %d 条匹配 %s 的 Cloudflare DNS 记录。", "Read %d Cloudflare DNS records matching %s.", len(records), target), true, nil, warnings)
}

func (s *Service) invokeDNSProviderPush(payloadJSON string) CommandResult {
	payload, err := decodeCommandObject(payloadJSON)
	if err != nil {
		return NewCommandResult("COMMAND_PAYLOAD_INVALID", nil, err.Error(), false, nil, nil)
	}
	result := s.pushDNSProvidersContext(context.Background(), payload)
	return s.attachManualDNSNotification(payload, result)
}

func (s *Service) pushCloudflareDNSRecordsContext(ctx context.Context, payload map[string]any) CommandResult {
	cfgPayload := cloudflareDNSConfigPayloadForPush(payload)
	cfg, warnings, err := dns.CloudflareDNSConfigFromPayload(cfgPayload)
	if err != nil {
		return NewCommandResult("DNS_CONFIG_INVALID", nil, err.Error(), false, nil, warnings)
	}
	cfg.RecordType = cloudflareDNSRecordTypeFromPayload(cfgPayload, cfg.RecordType)
	cfg.Proxied = false

	// This entry point only accepts probe rows. Rows carry the record_type
	// filtering and the upload selection rules; a bare ipsRaw list would bypass
	// both and silently write the other address family. Callers that only have
	// an IP list must build rows first (the provider dispatch already does).
	rawRows := firstNonNil(payload["results"], payload["rows"])
	if rawRows == nil {
		return NewCommandResult("DNS_INPUT_EMPTY", emptyCloudflarePushData(), i18n.Text("没有可推送的探测结果。", "No probe results to push."), false, nil, warnings)
	}
	rows := export.ProbeRowsFromAny(rawRows)
	if len(rows) == 0 {
		return NewCommandResult("DNS_INPUT_EMPTY", emptyCloudflarePushData(), i18n.Text("没有可推送的探测结果。", "No probe results to push."), false, nil, warnings)
	}

	config := mapValue(firstNonNil(payload["config"], payload["config_snapshot"], payload["configSnapshot"]))
	probeCfg, _ := s.probeConfigFromSnapshot(config)
	selection, selectErr := notify.BuildUploadSelectionWithColoPaths(config, rows, probeCfg.DownloadSpeedMetric, s.ColoPaths())
	if selectErr != nil {
		return NewCommandResult("DNS_CONFIG_INVALID", nil, selectErr.Error(), false, nil, warnings)
	}
	warnings = append(warnings, selection.Warnings...)
	if routes, routeWarnings := notify.BuildCloudflareRouteSelections(config, selection.FilteredRows, probeCfg.DownloadSpeedMetric, s.ColoPaths()); len(routes) > 0 {
		warnings = append(warnings, routeWarnings...)
		return s.pushCloudflareDNSCombinedSelections(ctx, config, probeCfg, cfg, selection, routes, warnings, cloudflarePayloadHasRecordName(payload))
	}
	selectionCfg := notify.UploadSelectionConfigFromSnapshot(config)
	rows = notify.LimitUploadRows(notify.FilterRowsForCloudflareRecordType(selection.FilteredRows, cfg.RecordType), selectionCfg.CloudflareTopN, probeCfg.DownloadSpeedMetric)
	if len(rows) == 0 {
		return NewCommandResult("DNS_INPUT_EMPTY", emptyCloudflarePushData(), i18n.Text("本次筛选后没有匹配 IP，已跳过 DNS 推送。", "No matching IPs after filtering; DNS push skipped."), false, nil, warnings)
	}
	ipsRaw := probeRowsIPList(rows)
	requestCtx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	unlock := s.lockDNSPushTarget(cloudflareTargetLockKey(cfg))
	defer unlock()
	pushResult, err := dns.PushCloudflareDNSRecords(requestCtx, s.newCloudflareClient(cfg.APIToken), cfg, ipsRaw)
	if err != nil {
		warnings = append(warnings, pushResult.Warnings...)
		return NewCommandResult(dns.CloudflareDNSErrorCode(err), map[string]any{
			"ignored_entries": pushResult.IgnoredEntries,
			"records_after":   pushResult.RecordsAfter,
			"summary":         dns.CloudflareSummaryMap(pushResult.Summary),
		}, err.Error(), false, nil, notify.DedupeStrings(warnings))
	}
	warnings = append(warnings, pushResult.Warnings...)
	if !pushResult.HasInputIPs {
		data := emptyCloudflarePushData()
		data["ignored_entries"] = pushResult.IgnoredEntries
		data["summary"] = dns.CloudflareSummaryMap(pushResult.Summary)
		return NewCommandResult("DNS_INPUT_EMPTY", data, i18n.Text("没有可推送的有效 IP。", "No valid IPs to push."), false, nil, warnings)
	}
	uploadCount := len(normalizeDNSPushIPsForCount(ipsRaw))
	targetCount, halfSuccess := dnsTargetHalfSuccess(uploadCount, selectionCfg.CloudflareTopN, effectiveProbeDownloadLimit(probeCfg), dnsCanaryMinKeepIPs(config))
	code := "DNS_PUSH_COMPLETED"
	message := i18n.Textf("Cloudflare DNS 替换完成：创建 %d、更新 %d、删除 %d、忽略 %d。", "Cloudflare DNS replacement completed: created %d, updated %d, deleted %d, ignored %d.", pushResult.Summary.Created, pushResult.Summary.Updated, pushResult.Summary.Deleted, pushResult.Summary.Ignored)
	if halfSuccess {
		code = "DNS_PUSH_HALF_SUCCESS"
		message = i18n.Textf("Cloudflare 推送半成功（目标 %d 条，实际 %d 条）：创建 %d、更新 %d、删除 %d、忽略 %d。", "Cloudflare push partially succeeded (target %d, actual %d): created %d, updated %d, deleted %d, ignored %d.", targetCount, uploadCount, pushResult.Summary.Created, pushResult.Summary.Updated, pushResult.Summary.Deleted, pushResult.Summary.Ignored)
	}
	return NewCommandResult(code, map[string]any{
		"half_success": halfSuccess, "ignored_entries": pushResult.IgnoredEntries, "records_after": pushResult.RecordsAfter,
		"summary": dns.CloudflareSummaryMap(pushResult.Summary), "target_count": targetCount, "upload_count": uploadCount,
	}, message, true, nil, notify.DedupeStrings(warnings))
}

func (s *Service) pushCloudflareDNSCombinedSelections(parent context.Context, snapshot map[string]any, probeCfg probecore.ProbeConfig, baseCfg dns.CloudflareDNSConfig, selection notify.UploadSelectionResult, routes []notify.UploadCloudflareRouteSelection, warnings []string, includePrimary bool) CommandResult {
	ctx, cancel := context.WithTimeout(parent, 2*time.Minute)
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
		rows := notify.LimitUploadRows(notify.FilterRowsForCloudflareRecordType(selection.FilteredRows, baseCfg.RecordType), selectionCfg.CloudflareTopN, probeCfg.DownloadSpeedMetric)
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
	uploadCount := len(normalizeDNSPushIPsForCount(probeRowsIPList(rows)))
	target := map[string]any{
		"kind": kind, "record_name": cfg.RecordName, "record_type": cfg.RecordType,
		"summary": dns.CloudflareSummaryMap(dns.CloudflareDNSPushSummary{}), "upload_count": uploadCount,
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
		s.logCloudflarePushTarget("cloudflare.push.target_failed", kind, cfg, uploadCount, message, nil, err)
		return target, false, false, 0, []string{message}
	}
	message := i18n.Textf("Cloudflare %s 推送完成：创建 %d、更新 %d、删除 %d、忽略 %d。", "Cloudflare %s push completed: created %d, updated %d, deleted %d, ignored %d.", label, result.Summary.Created, result.Summary.Updated, result.Summary.Deleted, result.Summary.Ignored)
	warnings := append([]string{message}, result.Warnings...)
	target["ignored_entries"], target["message"], target["ok"] = result.IgnoredEntries, message, true
	target["records_after"], target["skipped"], target["summary"], target["warnings"] = result.RecordsAfter, false, dns.CloudflareSummaryMap(result.Summary), notify.DedupeStrings(warnings)
	s.logCloudflarePushTarget("cloudflare.push.target_completed", kind, cfg, uploadCount, message, result.Summary, nil)
	return target, true, false, uploadCount, warnings
}

func cloudflareTargetLockKey(cfg dns.CloudflareDNSConfig) string {
	recordName := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(cfg.RecordName)), ".")
	if recordName == "" {
		return ""
	}
	return DNSProviderCloudflare + ":" + strings.ToLower(strings.TrimSpace(cfg.ZoneID)) + ":" + recordName
}

func cloudflareDNSListOptionsFromPayload(payload map[string]any, cfg dns.CloudflareDNSConfig) (cloudflarecore.ListOptions, error) {
	scope := strings.ToLower(strings.TrimSpace(stringValue(firstNonNil(payload["scope"], payload["filter"], payload["mode"]), "")))
	name := strings.TrimSpace(stringValue(firstNonNil(payload["name"], payload["record_name"], payload["recordName"]), ""))
	recordType := strings.TrimSpace(stringValue(firstNonNil(payload["record_type"], payload["recordType"], payload["type"]), ""))
	switch scope {
	case "zone", "all", "domain":
		name = ""
	case "custom", "subdomain", "name":
		if name == "" {
			return cloudflarecore.ListOptions{}, errorsNew(i18n.Text("缺少要读取的 Cloudflare DNS 记录名称", "Missing Cloudflare DNS record name to read"))
		}
	default:
		if name == "" {
			name = strings.TrimSpace(cfg.RecordName)
		}
		if name == "" {
			return cloudflarecore.ListOptions{}, errorsNew(i18n.Text("缺少 Cloudflare DNS 记录名称", "Missing Cloudflare DNS record name"))
		}
	}
	return cloudflarecore.ListOptions{Name: name, Type: recordType}, nil
}

func cloudflareDNSConfigPayloadForPush(payload map[string]any) map[string]any {
	if firstNonNil(payload["results"], payload["rows"]) == nil {
		return payload
	}
	config := mapValue(firstNonNil(payload["config"], payload["config_snapshot"], payload["configSnapshot"]))
	if len(config) == 0 {
		return payload
	}
	cloudflare := mapValue(config["cloudflare"])
	if strings.TrimSpace(stringValue(firstNonNil(cloudflare["record_name"], cloudflare["recordName"]), "")) != "" {
		return payload
	}
	routing := notify.CloudflareRoutingConfigFromSnapshot(config)
	if !routing.Enabled {
		return payload
	}
	for _, rule := range routing.Rules {
		if !rule.Enabled || strings.TrimSpace(rule.RecordName) == "" {
			continue
		}
		nextPayload, nextConfig, nextCloudflare := cloneAnyMap(payload), cloneAnyMap(config), cloneAnyMap(cloudflare)
		nextCloudflare["record_name"], nextCloudflare["record_type"] = rule.RecordName, rule.RecordType
		nextConfig["cloudflare"], nextPayload["config"] = nextCloudflare, nextConfig
		return nextPayload
	}
	return payload
}

func cloudflareDNSRecordTypeFromPayload(payload map[string]any, fallback string) string {
	config := mapValue(firstNonNil(payload["config"], payload["config_snapshot"]))
	if len(config) == 0 {
		config = payload
	}
	cloudflare := mapValue(config["cloudflare"])
	if len(cloudflare) == 0 {
		cloudflare = config
	}
	switch strings.ToUpper(strings.TrimSpace(stringValue(firstNonNil(cloudflare["record_type"], cloudflare["recordType"]), fallback))) {
	case notify.CloudflareRecordTypeAll:
		return notify.CloudflareRecordTypeAll
	case dns.CloudflareRecordTypeAAAA:
		return dns.CloudflareRecordTypeAAAA
	default:
		return dns.CloudflareRecordTypeA
	}
}

func cloudflarePayloadHasRecordName(payload map[string]any) bool {
	config := mapValue(firstNonNil(payload["config"], payload["config_snapshot"], payload["configSnapshot"]))
	if len(config) == 0 {
		config = payload
	}
	cloudflare := mapValue(config["cloudflare"])
	if len(cloudflare) == 0 {
		cloudflare = config
	}
	return strings.TrimSpace(stringValue(firstNonNil(cloudflare["record_name"], cloudflare["recordName"]), "")) != ""
}

func cloudflareRouteLabel(rule notify.UploadCloudflareRoutingRule) string {
	if strings.TrimSpace(rule.Name) != "" {
		return strings.TrimSpace(rule.Name)
	}
	if strings.TrimSpace(rule.RecordName) != "" {
		return strings.TrimSpace(rule.RecordName)
	}
	return i18n.Text("未命名规则", "unnamed rule")
}

func cloudflareTargetLabel(prefix, name string) string {
	if strings.TrimSpace(name) == "" {
		return prefix
	}
	return prefix + " " + strings.TrimSpace(name)
}

func (s *Service) logCloudflarePushTarget(event, kind string, cfg dns.CloudflareDNSConfig, uploadCount int, message string, summary any, err error) {
	fields := map[string]any{"message": message, "record_name": cfg.RecordName, "record_type": cfg.RecordType, "target_kind": kind, "upload_count": uploadCount}
	if summary != nil {
		fields["summary"] = summary
	}
	if err != nil {
		fields["error"], fields["level"] = err.Error(), "error"
	}
	s.DebugLogger().Event(event, fields)
}

func normalizeDNSPushIPsForCount(raw string) []string {
	groups, _ := dns.NormalizeDNSPushIPs(raw)
	return append(append(make([]string, 0, len(groups.A)+len(groups.AAAA)), groups.A...), groups.AAAA...)
}

func probeRowsIPList(rows []probecore.ProbeRow) string {
	values := make([]string, 0, len(rows))
	for _, row := range rows {
		if ip := strings.TrimSpace(row.IP); ip != "" {
			values = append(values, ip)
		}
	}
	return strings.Join(values, "\n")
}

func emptyCloudflarePushData() map[string]any {
	return map[string]any{
		"ignored_entries": []string{}, "records_after": []dns.CloudflareDNSRecord{},
		"summary": dns.CloudflareSummaryMap(dns.CloudflareDNSPushSummary{}), "upload_count": 0,
	}
}

func errorsNew(message string) error { return fmt.Errorf("%s", message) }

func (s *Service) newCloudflareClient(token string) *cloudflarecore.Client {
	s.mu.RLock()
	baseURL := s.options.CloudflareAPIBaseURL
	s.mu.RUnlock()
	client := s.nonStageHTTPClient()
	return cloudflarecore.NewClientWithOptions(cloudflarecore.ClientOptions{BaseURL: baseURL, HTTPClient: client, Token: token})
}
