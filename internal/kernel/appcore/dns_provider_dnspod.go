package appcore

import (
	"context"

	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/dns"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/dns/dnshecore"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/dns/dnspodcore"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/probecore"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
)

var dnspodDNSProviderModule = dnsProviderModule{
	aliases:       []string{DNSProviderDNSPod, "dndps", "tencent", "tencentcloud"},
	configProblem: dnspodConfigProblem,
	defaultTTL:    DefaultDNSPodTTL,
	kind:          DNSProviderDNSPod,
	label:         "DNSPod",
	listRecords: func(s *Service, ctx context.Context, provider DNSProviderConfig, target dnsReadTarget, recordType string) ([]dnsRecordSnapshot, string, error) {
		return s.listDNSPodDNSProviderRecords(ctx, provider, target, recordType)
	},
	normalizeTTL: dnspodNormalizeTTL,
	push: func(s *Service, ctx context.Context, provider DNSProviderConfig, snapshot map[string]any, rows []probecore.ProbeRow) CommandResult {
		return s.pushDNSPodDNSRecordsContext(ctx, provider, snapshot, rows)
	},
	selfTest: func(s *Service, provider DNSProviderConfig, testName string, _ *dnshecore.Subdomain) dnsSelfTestAdapter {
		return &dnspodSelfTestAdapter{
			allowCNAME: provider.AllowCNAME,
			client:     s.newDNSPodClient(provider),
			name:       testName,
		}
	},
	ttlPair: dnspodTTLPair,
	canaryClient: func(s *Service, provider DNSProviderConfig) canaryDNSClient {
		client := s.newDNSPodClient(provider)
		lookupFallback := normalizeDNSRecordName(provider.RecordName)
		return &zoneCanaryClient[dnspodcore.Zone]{
			primaryName: provider.RecordName,
			resolveZone: func(ctx context.Context, recordName string) (dnspodcore.Zone, error) {
				target := normalizeDNSRecordName(recordName)
				if target == "" {
					target = lookupFallback
				}
				return client.ResolveZone(ctx, target)
			},
			zoneName: func(zone dnspodcore.Zone) string {
				return normalizeDNSRecordName(zone.Name)
			},
			listAll:   client.ListRecords,
			deleteRec: client.DeleteRecord,
		}
	},
}

func dnspodConfigProblem(provider DNSProviderConfig) string {
	if provider.APIKey == "" || dns.IsMaskedSecret(provider.APIKey) {
		return i18n.Text("缺少完整 DNSPod SecretId", "Missing complete DNSPod SecretId")
	}
	if provider.APISecret == "" || dns.IsMaskedSecret(provider.APISecret) {
		return i18n.Text("缺少完整 DNSPod SecretKey", "Missing complete DNSPod SecretKey")
	}
	if provider.RecordName == "" && !hasUsableRoutingTarget(provider.Routing) {
		return i18n.Text("缺少 DNSPod 记录名称（完整域名）", "Missing DNSPod record name (FQDN)")
	}
	return ""
}

func dnspodDNSConfig(provider DNSProviderConfig) dnspodcore.Config {
	return dnspodcore.Config{
		AllowCNAME: provider.AllowCNAME,
		RecordName: provider.RecordName,
		RecordType: provider.RecordType,
		SecretID:   provider.APIKey,
		SecretKey:  provider.APISecret,
		TTL:        provider.TTL,
	}
}

func (s *Service) listDNSPodDNSProviderRecords(ctx context.Context, provider DNSProviderConfig, target dnsReadTarget, recordType string) ([]dnsRecordSnapshot, string, error) {
	client := s.newDNSPodClient(provider)
	zone, err := client.ResolveZone(ctx, dnsZoneLookupName(provider, target))
	if err != nil {
		return nil, "", err
	}
	records, err := client.ListRecords(ctx, zone)
	if err != nil {
		return nil, "", err
	}
	return filterDNSRecordSnapshots(dnsSnapshotsFromPushRecords(records), target, recordType), normalizeDNSRecordName(zone.Name), nil
}

func dnspodNormalizeTTL(ttl int) int {
	// DNSPod 接受 60 起的秒级 TTL；更小的值在控制台也存不住。
	if ttl < 60 {
		return DefaultDNSPodTTL
	}
	return ttl
}

func dnspodTTLPair(ttl int) (int, int) {
	base := dnspodNormalizeTTL(ttl)
	// 冷启动时配置里可能是 0/1，自检必须先抬到平台下限才能写成功。
	if base < 600 {
		base = 600
	}
	if base <= 600 {
		return base, 1200
	}
	return base, 600
}
