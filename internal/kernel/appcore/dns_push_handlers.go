package appcore

import (
	"context"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/notify"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/dns/alidnscore"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/dns/dnshecore"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/dns/dnspodcore"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/dns/dnspush"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/probecore"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
)

func (s *Service) pushDNSHERecordsContext(ctx context.Context, provider DNSProviderConfig, snapshot map[string]any, rows []probecore.ProbeRow) CommandResult {
	label := dnsProviderDisplayName(provider)
	if hasUsableRoutingTarget(provider.Routing) {
		return s.pushProviderWithRoutingContext(ctx, provider, snapshot, rows, s.pushDNSHERows, label)
	}
	probeCfg, _ := s.probeConfigFromSnapshot(snapshot)
	selection, err := notify.BuildUploadSelectionWithColoPaths(snapshot, rows, probeCfg.DownloadSpeedMetric, s.ColoPaths())
	if err != nil {
		return NewCommandResult("DNS_CONFIG_INVALID", emptyDNSProviderPushData(), err.Error(), false, nil, nil)
	}
	warnings := append([]string(nil), selection.Warnings...)
	selected := notify.FilterRowsForCloudflareRecordType(notify.LimitUploadRows(selection.FilteredRows, provider.TopN, probeCfg.DownloadSpeedMetric), provider.RecordType)
	if len(selected) == 0 {
		warnings = append(warnings, i18n.Textf("%s：本次筛选后没有匹配 IP，已跳过 DNS 推送。", "%s: no matching IPs after filtering; skipped DNS push.", label))
		return NewCommandResult("DNS_INPUT_EMPTY", emptyDNSProviderPushData(), i18n.Textf("%s 本次筛选后没有匹配 IP，已跳过。", "%s skipped: no matching IPs after filtering.", label), false, nil, notify.DedupeStrings(warnings))
	}
	requestCtx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	unlock := s.lockDNSPushTarget(dnsProviderTargetLockKey(provider))
	defer unlock()
	pushResult, pushErr := dnshecore.Push(requestCtx, s.newDNSHEClient(provider), dnsheDNSConfig(provider), probeRowsIPList(selected))
	warnings = append(warnings, pushResult.Warnings...)
	if pushErr != nil {
		return NewCommandResult(dnsheErrorCode(pushErr), map[string]any{
			"ignored_entries": pushResult.IgnoredEntries,
			"summary":         dnsheSummaryMap(pushResult.Summary),
			"upload_count":    0,
		}, i18n.Textf("%s 推送失败：%v", "%s push failed: %v", label, pushErr), false, nil, notify.DedupeStrings(warnings))
	}
	if !pushResult.HasInputIPs {
		data := emptyDNSProviderPushData()
		data["ignored_entries"] = pushResult.IgnoredEntries
		data["summary"] = dnsheSummaryMap(pushResult.Summary)
		return NewCommandResult("DNS_INPUT_EMPTY", data, i18n.Text("没有可推送的有效 IP。", "No valid IPs to push."), false, nil, warnings)
	}
	targetCount, halfSuccess := dnsTargetHalfSuccess(len(selected), provider.TopN, effectiveProbeDownloadLimit(probeCfg), dnsCanaryMinKeepIPs(snapshot))
	code := "DNS_PUSH_COMPLETED"
	message := i18n.Textf("%s 推送完成：创建 %d、更新 %d、删除 %d、忽略 %d。", "%s push completed: created %d, updated %d, deleted %d, ignored %d.", label, pushResult.Summary.Created, pushResult.Summary.Updated, pushResult.Summary.Deleted, pushResult.Summary.Ignored)
	if halfSuccess {
		code = "DNS_PUSH_HALF_SUCCESS"
		message = i18n.Textf("%s 推送半成功（目标 %d 条，实际 %d 条）：创建 %d、更新 %d、删除 %d、忽略 %d。", "%s push half-succeeded (target %d, actual %d): created %d, updated %d, deleted %d, ignored %d.", label, targetCount, len(selected), pushResult.Summary.Created, pushResult.Summary.Updated, pushResult.Summary.Deleted, pushResult.Summary.Ignored)
	}
	return NewCommandResult(code, map[string]any{
		"half_success":    halfSuccess,
		"ignored_entries": pushResult.IgnoredEntries,
		"records_after":   pushResult.RecordsAfter,
		"summary":         dnsheSummaryMap(pushResult.Summary),
		"target_count":    targetCount,
		"upload_count":    len(selected),
	}, message, true, nil, notify.DedupeStrings(warnings))
}

// zonePushFunc runs one provider push for the selected IP list.
type zonePushFunc func(ctx context.Context, ips string) (dnspush.PushResult, error)

func (s *Service) pushAliyunDNSRecordsContext(ctx context.Context, provider DNSProviderConfig, snapshot map[string]any, rows []probecore.ProbeRow) CommandResult {
	label := dnsProviderDisplayName(provider)
	if hasUsableRoutingTarget(provider.Routing) {
		return s.pushProviderWithRoutingContext(ctx, provider, snapshot, rows, s.pushAliyunRows, label)
	}
	client := s.newAliyunClient(provider)
	cfg := aliyunDNSConfig(provider)
	return s.pushZoneDNSRecordsContext(ctx, provider, snapshot, rows, func(pushCtx context.Context, ips string) (dnspush.PushResult, error) {
		return alidnscore.Push(pushCtx, client, cfg, ips)
	})
}

func (s *Service) pushDNSPodDNSRecordsContext(ctx context.Context, provider DNSProviderConfig, snapshot map[string]any, rows []probecore.ProbeRow) CommandResult {
	label := dnsProviderDisplayName(provider)
	if hasUsableRoutingTarget(provider.Routing) {
		return s.pushProviderWithRoutingContext(ctx, provider, snapshot, rows, s.pushDNSPodRows, label)
	}
	client := s.newDNSPodClient(provider)
	cfg := dnspodDNSConfig(provider)
	return s.pushZoneDNSRecordsContext(ctx, provider, snapshot, rows, func(pushCtx context.Context, ips string) (dnspush.PushResult, error) {
		return dnspodcore.Push(pushCtx, client, cfg, ips)
	})
}

// pushZoneDNSRecordsContext is the shared path for providers that resolve their
// own zone from the record name and reconcile A/AAAA records inside it.
func (s *Service) pushZoneDNSRecordsContext(ctx context.Context, provider DNSProviderConfig, snapshot map[string]any, rows []probecore.ProbeRow, push zonePushFunc) CommandResult {
	label := dnsProviderDisplayName(provider)
	probeCfg, _ := s.probeConfigFromSnapshot(snapshot)
	selection, err := notify.BuildUploadSelectionWithColoPaths(snapshot, rows, probeCfg.DownloadSpeedMetric, s.ColoPaths())
	if err != nil {
		return NewCommandResult("DNS_CONFIG_INVALID", emptyDNSProviderPushData(), err.Error(), false, nil, nil)
	}
	warnings := append([]string(nil), selection.Warnings...)
	selected := notify.FilterRowsForCloudflareRecordType(notify.LimitUploadRows(selection.FilteredRows, provider.TopN, probeCfg.DownloadSpeedMetric), provider.RecordType)
	if len(selected) == 0 {
		warnings = append(warnings, i18n.Textf("%s：本次筛选后没有匹配 IP，已跳过 DNS 推送。", "%s: no matching IPs after filtering; skipped DNS push.", label))
		return NewCommandResult("DNS_INPUT_EMPTY", emptyDNSProviderPushData(), i18n.Textf("%s 本次筛选后没有匹配 IP，已跳过。", "%s skipped: no matching IPs after filtering.", label), false, nil, notify.DedupeStrings(warnings))
	}
	requestCtx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	unlock := s.lockDNSPushTarget(dnsProviderTargetLockKey(provider))
	defer unlock()
	pushResult, pushErr := push(requestCtx, probeRowsIPList(selected))
	warnings = append(warnings, pushResult.Warnings...)
	summary := dnspush.SummaryMap(pushResult.Summary)
	if pushErr != nil {
		return NewCommandResult(dnsProviderErrorCode(provider.Provider, pushErr), map[string]any{
			"ignored_entries": pushResult.IgnoredEntries,
			"records_after":   pushResult.RecordsAfter,
			"summary":         summary,
			"upload_count":    0,
		}, i18n.Textf("%s 推送失败：%v", "%s push failed: %v", label, pushErr), false, nil, notify.DedupeStrings(warnings))
	}
	if !pushResult.HasInputIPs {
		data := emptyDNSProviderPushData()
		data["ignored_entries"] = pushResult.IgnoredEntries
		data["summary"] = summary
		return NewCommandResult("DNS_INPUT_EMPTY", data, i18n.Text("没有可推送的有效 IP。", "No valid IPs to push."), false, nil, warnings)
	}
	targetCount, halfSuccess := dnsTargetHalfSuccess(len(selected), provider.TopN, effectiveProbeDownloadLimit(probeCfg), dnsCanaryMinKeepIPs(snapshot))
	code := "DNS_PUSH_COMPLETED"
	message := i18n.Textf("%s 推送完成：创建 %d、更新 %d、删除 %d、忽略 %d。", "%s push completed: created %d, updated %d, deleted %d, ignored %d.", label, pushResult.Summary.Created, pushResult.Summary.Updated, pushResult.Summary.Deleted, pushResult.Summary.Ignored)
	if halfSuccess {
		code = "DNS_PUSH_HALF_SUCCESS"
		message = i18n.Textf("%s 推送半成功（目标 %d 条，实际 %d 条）：创建 %d、更新 %d、删除 %d、忽略 %d。", "%s push half-succeeded (target %d, actual %d): created %d, updated %d, deleted %d, ignored %d.", label, targetCount, len(selected), pushResult.Summary.Created, pushResult.Summary.Updated, pushResult.Summary.Deleted, pushResult.Summary.Ignored)
	}
	return NewCommandResult(code, map[string]any{
		"half_success":    halfSuccess,
		"ignored_entries": pushResult.IgnoredEntries,
		"records_after":   pushResult.RecordsAfter,
		"summary":         summary,
		"target_count":    targetCount,
		"upload_count":    len(selected),
	}, message, true, nil, notify.DedupeStrings(warnings))
}
