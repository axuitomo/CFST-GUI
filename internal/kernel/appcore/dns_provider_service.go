package appcore

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/contracts"
	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/export"
	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/notify"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/dns/alidnscore"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/dns/dnshecore"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/dns/dnspodcore"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/dns/dnspush"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/probecore"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
)

func (s *Service) newAliyunClient(provider DNSProviderConfig) *alidnscore.Client {
	s.mu.RLock()
	baseURL := s.options.AliyunAPIBaseURL
	s.mu.RUnlock()
	return alidnscore.NewClientWithOptions(alidnscore.ClientOptions{
		AccessKeyID:     provider.APIKey,
		AccessKeySecret: provider.APISecret,
		BaseURL:         baseURL,
		HTTPClient:      s.nonStageHTTPClient(),
	})
}

func (s *Service) newDNSPodClient(provider DNSProviderConfig) *dnspodcore.Client {
	s.mu.RLock()
	baseURL := s.options.DNSPodAPIBaseURL
	s.mu.RUnlock()
	return dnspodcore.NewClientWithOptions(dnspodcore.ClientOptions{
		BaseURL:    baseURL,
		HTTPClient: s.nonStageHTTPClient(),
		SecretID:   provider.APIKey,
		SecretKey:  provider.APISecret,
	})
}

func (s *Service) newDNSHEClient(provider DNSProviderConfig) *dnshecore.Client {
	s.mu.RLock()
	baseURL := s.options.DNSHEAPIBaseURL
	s.mu.RUnlock()
	return dnshecore.NewClientWithOptions(dnshecore.ClientOptions{
		APIKey:     provider.APIKey,
		APISecret:  provider.APISecret,
		BaseURL:    baseURL,
		HTTPClient: s.nonStageHTTPClient(),
	})
}

// PushDNSProviders pushes probe rows to every enabled DNS platform.
func (s *Service) PushDNSProviders(ctx context.Context, payload map[string]any) CommandResult {
	if ctx == nil {
		ctx = context.Background()
	}
	return s.pushDNSProvidersContext(ctx, payload)
}

func (s *Service) pushDNSProvidersContext(ctx context.Context, payload map[string]any) CommandResult {
	snapshot := mapValue(firstNonNil(payload["config"], payload["config_snapshot"], payload["configSnapshot"]))
	onlyID := strings.TrimSpace(stringValue(firstNonNil(payload["provider_id"], payload["providerId"]), ""))
	providerIDs := stringSliceFromAny(firstNonNil(payload["provider_ids"], payload["providerIds"]))
	providerIDSet := make(map[string]struct{}, len(providerIDs))
	for _, id := range providerIDs {
		if trimmed := strings.TrimSpace(id); trimmed != "" {
			providerIDSet[trimmed] = struct{}{}
		}
	}
	providers := DNSProvidersFromSnapshot(snapshot)
	rows := export.ProbeRowsFromAny(firstNonNil(payload["results"], payload["rows"]))

	targets := make([]map[string]any, 0, len(providers))
	warnings := make([]string, 0)
	totalUpload, succeeded, failed, skipped := 0, 0, 0, 0
	anyRouting, anyPartial, anyHalfSuccess := false, false, false
	canaryMinKeepIPs := max(0, intValue(firstNonNil(payload["canary_min_keep_ips"], payload["canaryMinKeepIps"]), 0))
	if canaryMinKeepIPs > 0 {
		snapshot = cloneAnyMap(snapshot)
		snapshot["__canary_min_keep_ips"] = canaryMinKeepIPs
	}
	// provider_id 用于结果页单平台推送：显式指定时必须严格匹配该 ID，
	// 避免旧 ID 或已停用平台误触发其他全部已启用平台的线上 DNS 改写。
	selectedProviders := make([]DNSProviderConfig, 0, len(providers))
	for _, provider := range providers {
		if len(providerIDSet) > 0 {
			if _, ok := providerIDSet[provider.ID]; !ok {
				continue
			}
		} else if onlyID != "" && provider.ID != onlyID {
			continue
		}
		if !provider.Enabled {
			continue
		}
		selectedProviders = append(selectedProviders, provider)
	}
	if len(providerIDSet) == 0 && onlyID != "" && len(selectedProviders) == 0 {
		return NewCommandResult("DNS_INPUT_EMPTY", map[string]any{
			"failed": 0, "skipped": 1, "succeeded": 0, "targets": targets, "upload_count": 0,
		}, i18n.Textf("指定的 DNS 平台（%s）不存在或已停用，已跳过推送。", "Specified DNS provider (%s) does not exist or is disabled; DNS push skipped.", onlyID), false, nil, notify.DedupeStrings(warnings))
	}
	providerTargets := make([]map[string]any, len(selectedProviders))
	runBoundedParallel(len(selectedProviders), maxDNSPushConcurrency, func(index int) {
		providerTargets[index] = s.pushDNSProviderTarget(ctx, selectedProviders[index], snapshot, rows)
	})
	for _, target := range providerTargets {
		targets = append(targets, target)
		warnings = append(warnings, stringSliceFromAny(target["warnings"])...)
		switch {
		case boolValue(target["skipped"], false):
			skipped++
		case boolValue(target["ok"], false):
			succeeded++
			totalUpload += intValue(target["upload_count"], 0)
		default:
			failed++
		}
		if boolValue(target["routing_enabled"], false) {
			anyRouting = true
		}
		if target["status"] == notify.UploadNotificationStatusPartial {
			anyPartial = true
		}
		if target["status"] == notify.UploadNotificationStatusHalfSuccess {
			anyHalfSuccess = true
		}
	}

	data := map[string]any{
		"failed_targets":  failed,
		"half_success":    failed == 0 && !anyPartial && anyHalfSuccess,
		"providers":       targets,
		"routing_enabled": anyRouting,
		"skipped_targets": skipped,
		"success_targets": succeeded,
		"upload_count":    totalUpload,
		"provider_count":  len(targets),
	}
	if len(targets) == 0 {
		return NewCommandResult("DNS_INPUT_EMPTY", data, i18n.Text("没有启用的 DNS 推送平台，已跳过。", "No enabled DNS push providers; skipped."), false, nil, nil)
	}
	switch {
	case succeeded == 0 && failed > 0:
		return NewCommandResult("DNS_PUSH_FAILED", data, i18n.Textf("DNS 推送失败：%d 个平台全部未完成。", "DNS push failed: all %d provider(s) failed.", failed), false, nil, notify.DedupeStrings(warnings))
	case failed > 0 || anyPartial:
		return NewCommandResult("DNS_PUSH_PARTIAL", data, i18n.Textf("DNS 推送部分完成：成功 %d 个平台，失败 %d 个平台，跳过 %d 个平台。", "DNS push partially completed: %d succeeded, %d failed, %d skipped.", succeeded, failed, skipped), true, nil, notify.DedupeStrings(warnings))
	case succeeded == 0:
		return NewCommandResult("DNS_INPUT_EMPTY", data, i18n.Text("DNS 推送已跳过：没有可推送的 IP。", "DNS push skipped: no IPs to push."), false, nil, notify.DedupeStrings(warnings))
	case anyHalfSuccess:
		return NewCommandResult("DNS_PUSH_HALF_SUCCESS", data, i18n.Textf("DNS 推送半成功：成功 %d 个平台（存在推送数低于目标），跳过 %d 个平台，共推送 %d 条。", "DNS push half-succeeded: %d provider(s) succeeded (below target), %d skipped, %d record(s) pushed.", succeeded, skipped, totalUpload), true, nil, notify.DedupeStrings(warnings))
	default:
		return NewCommandResult("DNS_PUSH_COMPLETED", data, i18n.Textf("DNS 推送完成：成功 %d 个平台，跳过 %d 个平台，共推送 %d 条。", "DNS push completed: %d provider(s) succeeded, %d skipped, %d record(s) pushed.", succeeded, skipped, totalUpload), true, nil, notify.DedupeStrings(warnings))
	}
}

func (s *Service) pushDNSProviderTarget(ctx context.Context, provider DNSProviderConfig, snapshot map[string]any, rows []probecore.ProbeRow) map[string]any {
	target := map[string]any{
		"enabled":      true,
		"id":           provider.ID,
		"label":        dnsProviderDisplayName(provider),
		"provider":     provider.Provider,
		"record_name":  provider.RecordName,
		"record_type":  provider.RecordType,
		"top_n":        provider.TopN,
		"ttl":          provider.TTL,
		"upload_count": 0,
	}
	var result CommandResult
	switch problem := dnsProviderConfigProblem(provider); {
	case problem != "":
		msg := i18n.Textf("%s 配置未完成：%s", "%s configuration incomplete: %s", dnsProviderDisplayName(provider), problem)
		result = NewCommandResult("DNS_CONFIG_INVALID", emptyDNSProviderPushData(), msg, false, nil, []string{msg})
	case len(rows) == 0:
		result = NewCommandResult("DNS_INPUT_EMPTY", emptyDNSProviderPushData(), i18n.Text("没有可推送的探测结果。", "No probe results to push."), false, nil, nil)
	default:
		result = dnsProviderModuleOrDefault(provider.Provider).push(s, ctx, provider, snapshot, rows)
	}

	inner := mapValue(result.Data)
	target["code"] = result.Code
	target["message"] = result.Message
	target["status"] = dnsProviderTargetStatus(result.Code, result.OK)
	target["ok"] = result.OK
	target["upload_count"] = intValue(firstNonNil(inner["upload_count"], inner["cloudflare_count"]), 0)
	target["warnings"] = result.Warnings
	for _, key := range []string{"summary", "records_after", "ignored_entries", "routing_enabled", "success_targets", "failed_targets", "skipped_targets", "targets", "half_success", "target_count"} {
		if value, exists := inner[key]; exists {
			target[key] = value
		}
	}
	if result.Code == "DNS_INPUT_EMPTY" {
		target["skipped"] = true
		target["ok"] = false
	}
	return target
}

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
	selected := notify.LimitUploadRows(notify.FilterRowsForCloudflareRecordType(selection.FilteredRows, provider.RecordType), provider.TopN, probeCfg.DownloadSpeedMetric)
	if len(selected) == 0 {
		warnings = append(warnings, i18n.Textf("%s：本次筛选后没有匹配 IP，已跳过 DNS 推送。", "%s: no matching IPs after filtering; skipped DNS push.", label))
		return NewCommandResult("DNS_INPUT_EMPTY", emptyDNSProviderPushData(), i18n.Textf("%s 本次筛选后没有匹配 IP，已跳过。", "%s skipped: no matching IPs after filtering.", label), false, nil, notify.DedupeStrings(warnings))
	}
	requestCtx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	unlock := s.lockDNSPushTarget(dnsProviderTargetLockKey(provider))
	defer unlock()
	ipsRaw := probeRowsIPList(selected)
	pushResult, pushErr := dnshecore.Push(requestCtx, s.newDNSHEClient(provider), dnsheDNSConfig(provider), ipsRaw)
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
	uploadCount := len(normalizeDNSPushIPsForCount(ipsRaw))
	targetCount, halfSuccess := dnsTargetHalfSuccess(uploadCount, provider.TopN, effectiveProbeDownloadLimit(probeCfg), dnsCanaryMinKeepIPs(snapshot))
	code := "DNS_PUSH_COMPLETED"
	message := i18n.Textf("%s 推送完成：创建 %d、更新 %d、删除 %d、忽略 %d。", "%s push completed: created %d, updated %d, deleted %d, ignored %d.", label, pushResult.Summary.Created, pushResult.Summary.Updated, pushResult.Summary.Deleted, pushResult.Summary.Ignored)
	if halfSuccess {
		code = "DNS_PUSH_HALF_SUCCESS"
		message = i18n.Textf("%s 推送半成功（目标 %d 条，实际 %d 条）：创建 %d、更新 %d、删除 %d、忽略 %d。", "%s push half-succeeded (target %d, actual %d): created %d, updated %d, deleted %d, ignored %d.", label, targetCount, uploadCount, pushResult.Summary.Created, pushResult.Summary.Updated, pushResult.Summary.Deleted, pushResult.Summary.Ignored)
	}
	return NewCommandResult(code, map[string]any{
		"half_success":    halfSuccess,
		"ignored_entries": pushResult.IgnoredEntries,
		"records_after":   pushResult.RecordsAfter,
		"summary":         dnsheSummaryMap(pushResult.Summary),
		"target_count":    targetCount,
		"upload_count":    uploadCount,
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
	selected := notify.LimitUploadRows(notify.FilterRowsForCloudflareRecordType(selection.FilteredRows, provider.RecordType), provider.TopN, probeCfg.DownloadSpeedMetric)
	if len(selected) == 0 {
		warnings = append(warnings, i18n.Textf("%s：本次筛选后没有匹配 IP，已跳过 DNS 推送。", "%s: no matching IPs after filtering; skipped DNS push.", label))
		return NewCommandResult("DNS_INPUT_EMPTY", emptyDNSProviderPushData(), i18n.Textf("%s 本次筛选后没有匹配 IP，已跳过。", "%s skipped: no matching IPs after filtering.", label), false, nil, notify.DedupeStrings(warnings))
	}
	requestCtx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	unlock := s.lockDNSPushTarget(dnsProviderTargetLockKey(provider))
	defer unlock()
	ipsRaw := probeRowsIPList(selected)
	pushResult, pushErr := push(requestCtx, ipsRaw)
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
	uploadCount := len(normalizeDNSPushIPsForCount(ipsRaw))
	targetCount, halfSuccess := dnsTargetHalfSuccess(uploadCount, provider.TopN, effectiveProbeDownloadLimit(probeCfg), dnsCanaryMinKeepIPs(snapshot))
	code := "DNS_PUSH_COMPLETED"
	message := i18n.Textf("%s 推送完成：创建 %d、更新 %d、删除 %d、忽略 %d。", "%s push completed: created %d, updated %d, deleted %d, ignored %d.", label, pushResult.Summary.Created, pushResult.Summary.Updated, pushResult.Summary.Deleted, pushResult.Summary.Ignored)
	if halfSuccess {
		code = "DNS_PUSH_HALF_SUCCESS"
		message = i18n.Textf("%s 推送半成功（目标 %d 条，实际 %d 条）：创建 %d、更新 %d、删除 %d、忽略 %d。", "%s push half-succeeded (target %d, actual %d): created %d, updated %d, deleted %d, ignored %d.", label, targetCount, uploadCount, pushResult.Summary.Created, pushResult.Summary.Updated, pushResult.Summary.Deleted, pushResult.Summary.Ignored)
	}
	return NewCommandResult(code, map[string]any{
		"half_success":    halfSuccess,
		"ignored_entries": pushResult.IgnoredEntries,
		"records_after":   pushResult.RecordsAfter,
		"summary":         summary,
		"target_count":    targetCount,
		"upload_count":    uploadCount,
	}, message, true, nil, notify.DedupeStrings(warnings))
}

const maxDNSPushConcurrency = 4

func runBoundedParallel(count, limit int, fn func(index int)) {
	if count <= 0 || fn == nil {
		return
	}
	if count == 1 || limit <= 1 {
		for index := 0; index < count; index++ {
			fn(index)
		}
		return
	}
	workers := min(count, limit)
	jobs := make(chan int, count)
	for index := 0; index < count; index++ {
		jobs <- index
	}
	close(jobs)
	var wg sync.WaitGroup
	wg.Add(workers)
	for worker := 0; worker < workers; worker++ {
		go func() {
			defer wg.Done()
			for index := range jobs {
				fn(index)
			}
		}()
	}
	wg.Wait()
}

func dnsProviderTargetLockKey(provider DNSProviderConfig) string {
	target := strings.TrimSpace(provider.RecordName)
	if target == "" {
		target = dnsProviderPrimaryTargetLabel(provider)
	}
	return dnsProviderTargetLockKeyForRecord(provider, target)
}

func dnsProviderTargetLockKeyForRecord(provider DNSProviderConfig, recordName string) string {
	target := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(recordName)), ".")
	if target == "" {
		return ""
	}
	scope := strings.TrimSpace(provider.ZoneID)
	if scope == "" {
		scope = strings.TrimSpace(provider.APIKey)
	}
	return strings.ToLower(strings.TrimSpace(provider.Provider)) + ":" + strings.ToLower(scope) + ":" + target
}

// dnsProviderErrorCode maps a provider API error code into the DNS_* result code
// so the UI can show one stable code per failure kind.
func dnsProviderErrorCode(provider string, err error) string {
	if errors.Is(err, dnspush.ErrCNAMEProtected) {
		return "DNS_CNAME_PROTECTED"
	}
	code := ""
	switch provider {
	case DNSProviderAliyun:
		code = alidnscore.ErrorCode(err)
	case DNSProviderDNSPod:
		code = dnspodcore.ErrorCode(err)
	case DNSProviderDNSHE:
		code = dnshecore.ErrorCode(err)
	}
	if code == "" {
		return "DNS_PUSH_FAILED"
	}
	var builder strings.Builder
	for _, char := range strings.ToUpper(code) {
		if (char >= 'A' && char <= 'Z') || (char >= '0' && char <= '9') {
			builder.WriteRune(char)
			continue
		}
		builder.WriteByte('_')
	}
	return "DNS_" + builder.String()
}

func emptyDNSProviderPushData() map[string]any {
	return map[string]any{
		"ignored_entries": []string{},
		"records_after":   []dnshecore.Record{},
		"summary":         dnspush.SummaryMap(dnspush.Summary{}),
		"upload_count":    0,
	}
}

func dnsheErrorCode(err error) string {
	if errors.Is(err, dnspush.ErrCNAMEProtected) {
		return "DNS_CNAME_PROTECTED"
	}
	if code := dnshecore.ErrorCode(err); code != "" {
		return "DNS_" + strings.ToUpper(strings.ReplaceAll(code, "-", "_"))
	}
	return "DNS_PUSH_FAILED"
}

func dnsheSummaryMap(summary dnspush.Summary) map[string]any {
	return dnspush.SummaryMap(summary)
}

func dnsCanaryMinKeepIPs(snapshot map[string]any) int {
	return max(0, intValue(snapshot["__canary_min_keep_ips"], 0))
}

func effectiveProbeDownloadLimit(probeCfg probecore.ProbeConfig) int {
	if probeCfg.DisableDownload {
		return 0
	}
	return probeCfg.DownloadSuccessLimit
}

func dnsEffectiveTargetCount(topN, downloadSuccessLimit, canaryMinKeepIPs int) int {
	if topN > 0 {
		return topN
	}
	if downloadSuccessLimit > 0 {
		return downloadSuccessLimit
	}
	if canaryMinKeepIPs > 0 {
		return canaryMinKeepIPs
	}
	return 0
}

func dnsTargetHalfSuccess(uploadedCount, topN, downloadSuccessLimit, canaryMinKeepIPs int) (int, bool) {
	targetCount := dnsEffectiveTargetCount(topN, downloadSuccessLimit, canaryMinKeepIPs)
	return targetCount, targetCount > 0 && uploadedCount > 0 && uploadedCount < targetCount
}

func dnsProviderTargetStatus(code string, ok bool) string {
	switch {
	case ok && strings.Contains(code, "PARTIAL"):
		return notify.UploadNotificationStatusPartial
	case ok && strings.Contains(code, "HALF_SUCCESS"):
		return notify.UploadNotificationStatusHalfSuccess
	case ok:
		return notify.UploadNotificationStatusCompleted
	case strings.Contains(code, "INPUT_EMPTY"):
		return notify.UploadNotificationStatusSkipped
	default:
		return notify.UploadNotificationStatusFailed
	}
}

func (s *Service) attachManualDNSNotification(payload map[string]any, result CommandResult) CommandResult {
	if notify.UploadNotificationTriggerFromPayload(payload) != notify.UploadNotificationSourceManualPush {
		return result
	}
	config := mapValue(firstNonNil(payload["config"], payload["config_snapshot"], payload["configSnapshot"]))
	notification := notify.BuildUploadNotification(notify.UploadNotificationInput{
		CreatedAt:  s.now(),
		Message:    result.Message,
		Providers:  DNSProviderReportsFromCommandData(result.Data),
		Source:     notify.UploadNotificationSourceManualPush,
		TaskID:     notify.CommandResultTaskID(payload, result),
		TopEntries: s.manualUploadNotificationTopEntries(payload),
	})
	warnings := s.sendUploadNotification(context.Background(), config, notification)
	result.Data = notify.CommandResultDataWithUploadNotification(result.Data, notification)
	result.Warnings = notify.DedupeStrings(append(result.Warnings, warnings...))
	return result
}

// DNSProviderReportsFromCommandData maps an aggregate push result into the
// provider list used by upload notifications.
func DNSProviderReportsFromCommandData(data any) []contracts.UploadProviderResult {
	mapped := notify.CommandResultDataMap(data)
	results := make([]contracts.UploadProviderResult, 0)
	for _, item := range configItemMaps(mapped["providers"]) {
		status := notify.NormalizeUploadNotificationStatus(stringValue(item["status"], ""))
		if status == "" {
			continue
		}
		results = append(results, contracts.UploadProviderResult{
			ID:          stringValue(item["id"], ""),
			Label:       dnsProviderReportLabel(item),
			Provider:    stringValue(item["provider"], ""),
			Status:      status,
			UploadCount: max(0, intValue(item["upload_count"], 0)),
		})
	}
	return results
}

func dnsProviderReportLabel(item map[string]any) string {
	if label := strings.TrimSpace(stringValue(item["label"], "")); label != "" {
		return label
	}
	name := strings.TrimSpace(stringValue(item["record_name"], ""))
	platform := dnsProviderPlatformName(stringValue(item["provider"], ""))
	if name == "" {
		return platform
	}
	return platform + " (" + name + ")"
}

func stringSliceFromAny(value any) []string {
	switch typed := value.(type) {
	case []string:
		return typed
	case []any:
		result := make([]string, 0, len(typed))
		for _, item := range typed {
			if text := strings.TrimSpace(stringValue(item, "")); text != "" {
				result = append(result, text)
			}
		}
		return result
	default:
		return nil
	}
}
