package appcore

import (
	"context"
	"strings"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/dns"
	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/export"
	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/notify"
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
	rows = notify.FilterRowsForCloudflareRecordType(selection.CloudflareRows, cfg.RecordType)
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
			"records_before":  pushResult.RecordsAfter,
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
	selectionCfg := notify.UploadSelectionConfigFromSnapshot(config)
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
