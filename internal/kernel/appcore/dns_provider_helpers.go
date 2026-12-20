package appcore

import (
	"context"
	"errors"
	"strings"
	"sync"

	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/contracts"
	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/notify"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/dns/alidnscore"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/dns/dnshecore"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/dns/dnspodcore"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/dns/dnspush"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/probecore"
)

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
