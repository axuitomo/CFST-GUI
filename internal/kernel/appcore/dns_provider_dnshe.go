package appcore

import (
	"context"
	"strings"

	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/dns"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/dns/dnshecore"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/dns/dnspush"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/probecore"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
)

var dnsheDNSProviderModule = dnsProviderModule{
	aliases:       []string{DNSProviderDNSHE},
	configProblem: dnsheConfigProblem,
	defaultTTL:    DefaultDNSHETTL,
	kind:          DNSProviderDNSHE,
	label:         "DNSHE",
	listRecords: func(s *Service, ctx context.Context, provider DNSProviderConfig, target dnsReadTarget, recordType string) ([]dnsRecordSnapshot, string, error) {
		return s.listDNSHEDNSProviderRecords(ctx, provider, target, recordType)
	},
	normalizeTTL: dnsheNormalizeTTL,
	push: func(s *Service, ctx context.Context, provider DNSProviderConfig, snapshot map[string]any, rows []probecore.ProbeRow) CommandResult {
		return s.pushDNSHERecordsContext(ctx, provider, snapshot, rows)
	},
	selfTest: func(s *Service, provider DNSProviderConfig, testName string, dnsheSubdomain *dnshecore.Subdomain) dnsSelfTestAdapter {
		adapter := &dnsheSelfTestAdapter{
			allowCNAME:    provider.AllowCNAME,
			client:        s.newDNSHESelfTestClient(provider),
			name:          testName,
			sourceName:    provider.RecordName,
			subdomainName: provider.Subdomain,
			subdomainID:   provider.SubdomainID,
		}
		if dnsheSubdomain != nil {
			adapter.subdomain = *dnsheSubdomain
			adapter.ready = true
		}
		return adapter
	},
	ttlPair: dnsheTTLPair,
	canaryClient: func(s *Service, provider DNSProviderConfig) canaryDNSClient {
		return &dnsheCanaryClient{
			client:   s.newDNSHEClient(provider),
			provider: provider,
			subByID:  map[int]dnshecore.Subdomain{},
			recToSub: map[string]dnshecore.Subdomain{},
		}
	},
}

type dnsheCanaryClient struct {
	client      *dnshecore.Client
	provider    DNSProviderConfig
	primaryDone bool
	primarySub  dnshecore.Subdomain
	primaryName string
	subByID     map[int]dnshecore.Subdomain
	recToSub    map[string]dnshecore.Subdomain
}

func (c *dnsheCanaryClient) ensurePrimary(ctx context.Context) (dnshecore.Subdomain, string, error) {
	if c.primaryDone {
		return c.primarySub, c.primaryName, nil
	}
	sub, targetName, err := resolveDNSHETarget(ctx, c.client, c.provider)
	if err != nil {
		return dnshecore.Subdomain{}, "", err
	}
	c.primarySub = sub
	c.primaryName = normalizeDNSRecordName(targetName)
	c.primaryDone = true
	c.subByID[sub.ID] = sub
	return sub, c.primaryName, nil
}

func (c *dnsheCanaryClient) PrimaryRecordName(ctx context.Context) (string, error) {
	if !dnsProviderHasPrimaryTarget(c.provider) {
		return "", nil
	}
	_, name, err := c.ensurePrimary(ctx)
	return name, err
}

func (c *dnsheCanaryClient) subdomainForRecord(ctx context.Context, recordName string) (dnshecore.Subdomain, error) {
	target := normalizeDNSRecordName(recordName)
	if sub, ok := c.recToSub[target]; ok {
		return sub, nil
	}
	if dnsProviderHasPrimaryTarget(c.provider) {
		if sub, _, err := c.ensurePrimary(ctx); err == nil {
			full := normalizeDNSRecordName(sub.FullDomain)
			if target == full || strings.HasSuffix(target, "."+full) {
				c.recToSub[target] = sub
				return sub, nil
			}
		}
	}
	sub, err := c.client.ResolveSubdomain(ctx, target)
	if err != nil {
		return dnshecore.Subdomain{}, err
	}
	c.subByID[sub.ID] = sub
	c.recToSub[target] = sub
	return sub, nil
}

func (c *dnsheCanaryClient) ListTargetRecords(ctx context.Context, recordName string) ([]dnspush.Record, error) {
	target := normalizeDNSRecordName(recordName)
	if target == "" {
		return nil, nil
	}
	sub, err := c.subdomainForRecord(ctx, target)
	if err != nil {
		return nil, err
	}
	records, err := c.client.ListRecords(ctx, sub.ID)
	if err != nil {
		return nil, err
	}
	out := make([]dnspush.Record, 0)
	for _, rec := range records {
		full := dnsheSelfTestFullName(sub.FullDomain, rec.Name)
		if normalizeDNSRecordName(full) != target {
			continue
		}
		out = append(out, dnspush.Record{
			Attrs: map[string]string{
				"provider_record_id": rec.ProviderRecordID,
				"subdomain_full":     sub.FullDomain,
			},
			Content: rec.Content,
			ID:      rec.ID,
			Name:    full,
			TTL:     rec.TTL,
			Type:    rec.Type,
		})
	}
	return out, nil
}

func (c *dnsheCanaryClient) DeleteRecord(ctx context.Context, record dnspush.Record) error {
	subFull := record.Attrs["subdomain_full"]
	if subFull == "" {
		if sub, err := c.subdomainForRecord(ctx, record.Name); err == nil {
			subFull = sub.FullDomain
		}
	}
	return c.client.DeleteRecord(ctx, dnshecore.Record{
		Content:          record.Content,
		ID:               record.ID,
		Name:             dnspush.RelativeName(subFull, record.Name),
		ProviderRecordID: record.Attrs["provider_record_id"],
		TTL:              record.TTL,
		Type:             record.Type,
	})
}

func dnsheConfigProblem(provider DNSProviderConfig) string {
	if provider.APIKey == "" || dns.IsMaskedSecret(provider.APIKey) {
		return i18n.Text("缺少完整 DNSHE API Key", "Missing complete DNSHE API Key")
	}
	if provider.APISecret == "" || dns.IsMaskedSecret(provider.APISecret) {
		return i18n.Text("缺少完整 DNSHE API Secret", "Missing complete DNSHE API Secret")
	}
	if provider.RecordName == "" && strings.TrimSpace(provider.Subdomain) == "" && provider.SubdomainID <= 0 && !hasUsableRoutingTarget(provider.Routing) {
		return i18n.Text("缺少 DNSHE 记录名称（完整域名或子域名）", "Missing DNSHE record name (FQDN or subdomain)")
	}
	return ""
}

func dnsheDNSConfig(provider DNSProviderConfig) dnshecore.Config {
	return dnshecore.Config{
		APIKey:      provider.APIKey,
		APISecret:   provider.APISecret,
		AllowCNAME:  provider.AllowCNAME,
		RecordName:  provider.RecordName,
		RecordType:  provider.RecordType,
		Subdomain:   provider.Subdomain,
		SubdomainID: provider.SubdomainID,
		TTL:         provider.TTL,
	}
}

func (s *Service) listDNSHEDNSProviderRecords(ctx context.Context, provider DNSProviderConfig, target dnsReadTarget, recordType string) ([]dnsRecordSnapshot, string, error) {
	client := s.newDNSHEClient(provider)
	subdomain, targetName, err := resolveDNSHETarget(ctx, client, provider)
	if err != nil {
		return nil, "", err
	}
	// An empty target is the page's whole-zone scope; the configured target and a
	// bare subdomain label both map onto the resolved record name.
	resolved := normalizeDNSRecordName(targetName)
	if len(target.Names) == 1 && target.Names[0] == normalizeDNSRecordName(provider.RecordName) {
		target = dnsReadTarget{Names: []string{resolved}, Scope: target.Scope}
	} else if len(target.Labels) == 1 && target.Labels[0] == normalizeDNSRecordName(provider.Subdomain) {
		target = dnsReadTarget{Names: []string{resolved}, Scope: target.Scope}
	}
	records, err := client.ListRecords(ctx, subdomain.ID)
	if err != nil {
		return nil, "", err
	}
	snapshots := make([]dnsRecordSnapshot, 0, len(records))
	for _, record := range records {
		snapshots = append(snapshots, dnsRecordSnapshot{
			Content: record.Content,
			ID:      record.ID,
			Name:    dnspush.AbsoluteName(subdomain.FullDomain, record.Name),
			TTL:     record.TTL,
			Type:    record.Type,
		})
	}
	return filterDNSRecordSnapshots(snapshots, target, recordType), normalizeDNSRecordName(subdomain.FullDomain), nil
}

func dnsheNormalizeTTL(ttl int) int {
	if ttl <= 0 {
		return DefaultDNSHETTL
	}
	return ttl
}

func dnsheTTLPair(ttl int) (int, int) {
	base := dnsheNormalizeTTL(ttl)
	// DNSHE rejects TTLs below 600, so a low configured value would fail the
	// upload before it could test anything.
	if base < 600 {
		base = 600
	}
	if base <= 600 {
		return base, 1200
	}
	return base, 600
}
