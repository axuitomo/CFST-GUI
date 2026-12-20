package appcore

import (
	"context"
	"net"
	"slices"
	"strings"

	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/dns/dnspush"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
)

type canaryTargetState struct {
	client      canaryDNSClient
	provider    DNSProviderConfig
	recordName  string
	addrRecords []dnspush.Record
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

func canaryWarningSuffix(readFailures, deleteFailures int) string {
	total := readFailures + deleteFailures
	if total <= 0 {
		return ""
	}
	return i18n.Textf("（另有 %d 个目标读取或剔除异常）", " (%d additional targets failed to read or prune)", total)
}
