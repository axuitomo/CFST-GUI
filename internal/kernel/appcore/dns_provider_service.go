package appcore

import (
	"context"
	"strings"

	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/export"
	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/notify"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/dns/alidnscore"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/dns/dnshecore"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/dns/dnspodcore"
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
	// provider_id 只用于结果页单平台推送；本地残留的旧 ID 不要变成"什么都不推"。
	matched := false
	for _, provider := range providers {
		if provider.ID == onlyID {
			matched = true
			break
		}
	}
	selectedProviders := make([]DNSProviderConfig, 0, len(providers))
	for _, provider := range providers {
		if len(providerIDSet) > 0 {
			if _, ok := providerIDSet[provider.ID]; !ok {
				continue
			}
		} else if matched && provider.ID != onlyID {
			continue
		}
		if !provider.Enabled {
			continue
		}
		selectedProviders = append(selectedProviders, provider)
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
