package appcore

import (
	"fmt"
	"strings"

	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/dns"
	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/notify"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/dns/cloudflarecore"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/probecore"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
)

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
