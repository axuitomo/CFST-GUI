package appcore

import (
	"context"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/dns/alidnscore"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/dns/cloudflarecore"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/dns/dnshecore"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/dns/dnspush"
)

func (s *Service) newDNSHESelfTestClient(provider DNSProviderConfig) *dnshecore.Client {
	client := s.newDNSHEClient(provider)
	// DNSHE defaults to 30 requests/min; a full staged self-test is longer than
	// that, so space calls out instead of failing midway and leaving residue.
	client.SetRequestInterval(2 * time.Second)
	return client
}

func (s *Service) dnsSelfTestAdapter(provider DNSProviderConfig, testName string, dnsheSubdomain *dnshecore.Subdomain) dnsSelfTestAdapter {
	return dnsProviderModuleOrDefault(provider.Provider).selfTest(s, provider, testName, dnsheSubdomain)
}

type cloudflareSelfTestAdapter struct {
	client *cloudflarecore.Client
	cfg    cloudflarecore.Config
	name   string
}

func (a *cloudflareSelfTestAdapter) Read(ctx context.Context) (dnsSelfTestReadResult, error) {
	all, err := a.client.ListRecordsWithOptions(ctx, a.cfg, cloudflarecore.ListOptions{Name: a.name})
	if err != nil {
		return dnsSelfTestReadResult{}, err
	}
	aRecords, err := a.client.ListRecordsWithOptions(ctx, a.cfg, cloudflarecore.ListOptions{Name: a.name, Type: dnspush.RecordTypeA})
	if err != nil {
		return dnsSelfTestReadResult{}, err
	}
	aaaaRecords, err := a.client.ListRecordsWithOptions(ctx, a.cfg, cloudflarecore.ListOptions{Name: a.name, Type: dnspush.RecordTypeAAAA})
	if err != nil {
		return dnsSelfTestReadResult{}, err
	}
	return dnsSelfTestReadResult{
		All:  cloudflareSelfTestRecords(all),
		A:    cloudflareSelfTestRecords(aRecords),
		AAAA: cloudflareSelfTestRecords(aaaaRecords),
	}, nil
}

func (a *cloudflareSelfTestAdapter) Push(ctx context.Context, ips string, ttl int) (dnspush.Summary, []string, error) {
	cfg := a.cfg
	cfg.TTL = ttl
	result, err := cloudflarecore.PushRecords(ctx, a.client, cfg, ips)
	return result.Summary, result.Warnings, err
}

func (a *cloudflareSelfTestAdapter) CreateCNAME(ctx context.Context, target string, ttl int) (dnsSelfTestRecord, error) {
	created, err := a.client.CreateRecord(ctx, a.cfg, cloudflarecore.Record{
		Comment: dnsSelfTestComment,
		Content: target,
		Name:    a.name,
		Proxied: false,
		TTL:     ttl,
		Type:    dnspush.RecordTypeCNAME,
	})
	if err != nil {
		return dnsSelfTestRecord{}, err
	}
	return dnsSelfTestRecord{
		Content: created.Content,
		ID:      created.ID,
		Name:    created.Name,
		TTL:     created.TTL,
		Type:    created.Type,
	}, nil
}

func (a *cloudflareSelfTestAdapter) Delete(ctx context.Context, record dnsSelfTestRecord) error {
	return a.client.DeleteRecord(ctx, a.cfg, record.ID)
}

func cloudflareSelfTestRecords(records []cloudflarecore.Record) []dnsSelfTestRecord {
	result := make([]dnsSelfTestRecord, 0, len(records))
	for _, record := range records {
		result = append(result, dnsSelfTestRecord{
			Content: record.Content,
			ID:      record.ID,
			Name:    record.Name,
			TTL:     record.TTL,
			Type:    record.Type,
		})
	}
	return result
}

type aliyunSelfTestAdapter struct {
	allowCNAME bool
	client     *alidnscore.Client
	name       string
	zone       alidnscore.Zone
	ready      bool
}

func (a *aliyunSelfTestAdapter) ensureZone(ctx context.Context) error {
	if a.ready {
		return nil
	}
	zone, err := a.client.ResolveZone(ctx, a.name)
	if err != nil {
		return err
	}
	a.zone = zone
	a.ready = true
	return nil
}

func (a *aliyunSelfTestAdapter) Read(ctx context.Context) (dnsSelfTestReadResult, error) {
	if err := a.ensureZone(ctx); err != nil {
		return dnsSelfTestReadResult{}, err
	}
	records, err := a.client.ListRecords(ctx, a.zone)
	if err != nil {
		return dnsSelfTestReadResult{}, err
	}
	all := filterSelfTestRecords(records, a.name)
	return dnsSelfTestReadResult{
		All:  all,
		A:    recordsBySelfTestType(all, dnspush.RecordTypeA),
		AAAA: recordsBySelfTestType(all, dnspush.RecordTypeAAAA),
	}, nil
}

func (a *aliyunSelfTestAdapter) Push(ctx context.Context, ips string, ttl int) (dnspush.Summary, []string, error) {
	result, err := alidnscore.Push(ctx, a.client, alidnscore.Config{
		AllowCNAME: a.allowCNAME,
		RecordName: a.name,
		TTL:        ttl,
	}, ips)
	return result.Summary, result.Warnings, err
}

func (a *aliyunSelfTestAdapter) CreateCNAME(ctx context.Context, target string, ttl int) (dnsSelfTestRecord, error) {
	if err := a.ensureZone(ctx); err != nil {
		return dnsSelfTestRecord{}, err
	}
	created, err := a.client.CreateRecord(ctx, a.zone, dnspush.Record{
		Content: target,
		Name:    a.name,
		TTL:     ttl,
		Type:    dnspush.RecordTypeCNAME,
	})
	if err != nil {
		return dnsSelfTestRecord{}, err
	}
	return dnsSelfTestRecord{Content: created.Content, ID: created.ID, Name: created.Name, TTL: created.TTL, Type: created.Type}, nil
}

func (a *aliyunSelfTestAdapter) Delete(ctx context.Context, record dnsSelfTestRecord) error {
	return a.client.DeleteRecord(ctx, a.zone, dnspush.Record{
		Content: record.Content,
		ID:      record.ID,
		Name:    record.Name,
		TTL:     record.TTL,
		Type:    record.Type,
	})
}
