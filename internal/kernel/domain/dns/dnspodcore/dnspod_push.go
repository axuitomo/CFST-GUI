// Package dnspodcore implements the DNSPod (Tencent Cloud) record upload used by
// the multi-platform DNS push pipeline. Requests use the Tencent Cloud API 3.0
// signature (TC3-HMAC-SHA256) against dnspod.tencentcloudapi.com.
package dnspodcore

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/dns/dnspush"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
)

// Push synchronizes the managed record name with ipsRaw through the shared
// provider-agnostic reconcile loop. It manages A and AAAA from the given pool;
// cfg.RecordType is not consulted, so callers must filter the address family.
func Push(ctx context.Context, client *Client, cfg Config, ipsRaw string) (dnspush.PushResult, error) {
	if client == nil {
		client = NewClient(cfg.SecretID, cfg.SecretKey)
	}
	desired, ipGroups, ignored := dnspush.DesiredRecords(cfg.RecordName, normalizedTTL(cfg.TTL), ipsRaw)
	result := dnspush.PushResult{
		HasInputIPs:    ipGroups.HasIPs(),
		IgnoredEntries: ignored,
		RecordsAfter:   []dnspush.Record{},
		Summary:        dnspush.Summary{Ignored: len(ignored)},
		Warnings:       []string{},
	}
	if !result.HasInputIPs {
		return result, nil
	}

	zone, err := client.ResolveZone(ctx, cfg.RecordName)
	if err != nil {
		return result, &dnspush.OperationError{Operation: dnspush.OperationList, Err: err}
	}
	backend := &pushBackend{client: client, cfg: cfg, zone: zone}
	reconciled, err := dnspush.ReconcileWithOptions(ctx, backend, desired, dnspush.ReconcileOptions{AllowCNAME: cfg.AllowCNAME})
	result.Summary.Created = reconciled.Summary.Created
	result.Summary.Deleted = reconciled.Summary.Deleted
	result.Summary.Updated = reconciled.Summary.Updated
	result.Warnings = append(result.Warnings, reconciled.Warnings...)
	if err != nil {
		return result, err
	}
	recordsAfter, listErr := client.ListRecords(ctx, zone)
	if listErr != nil {
		result.Warnings = append(result.Warnings, i18n.Textf("推送完成但刷新 DNS 记录失败：%v", "Push completed, but refreshing DNS records failed: %v", listErr))
	} else {
		result.RecordsAfter = recordsAfter
	}
	return result, nil
}

type pushBackend struct {
	client *Client
	cfg    Config
	zone   Zone
}

func (b *pushBackend) ListRecords(ctx context.Context) ([]dnspush.Record, error) {
	records, err := b.client.ListRecords(ctx, b.zone)
	if err != nil {
		return nil, err
	}
	name := normalizeDomain(b.cfg.RecordName)
	converted := make([]dnspush.Record, 0, len(records))
	for _, record := range records {
		if normalizeDomain(record.Name) != name {
			continue
		}
		converted = append(converted, record)
	}
	return converted, nil
}

func (b *pushBackend) CreateRecord(ctx context.Context, record dnspush.Record) (dnspush.Record, error) {
	created, err := b.client.CreateRecord(ctx, b.zone, record)
	if err != nil {
		return record, err
	}
	created.Name = record.Name
	return created, nil
}

func (b *pushBackend) UpdateRecord(ctx context.Context, record dnspush.Record) (dnspush.Record, error) {
	updated, err := b.client.UpdateRecord(ctx, b.zone, record)
	if err != nil {
		return record, err
	}
	updated.Name = record.Name
	return updated, nil
}

func (b *pushBackend) DeleteRecord(ctx context.Context, record dnspush.Record) error {
	return b.client.DeleteRecord(ctx, b.zone, record)
}

func (b *pushBackend) EquivalentRecord(existing, desired dnspush.Record) bool {
	return strings.EqualFold(strings.TrimSpace(existing.Type), strings.TrimSpace(desired.Type)) &&
		normalizeDomain(existing.Name) == normalizeDomain(desired.Name) &&
		strings.TrimSpace(existing.Content) == strings.TrimSpace(desired.Content) &&
		existing.TTL == desired.TTL
}

func fromAPIRecord(zone Zone, item apiRecord) dnspush.Record {
	return dnspush.Record{
		Attrs:   map[string]string{"line": strings.TrimSpace(item.Line), "status": strings.TrimSpace(item.Status)},
		Content: strings.TrimSpace(item.Value),
		ID:      strconv.FormatInt(item.RecordID, 10),
		Name:    dnspush.AbsoluteName(zone.Name, item.Name),
		TTL:     item.TTL,
		Type:    strings.ToUpper(strings.TrimSpace(item.Type)),
	}
}

func recordIDNumber(value string) (int64, error) {
	id, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
	if err != nil || id <= 0 {
		return 0, errors.New(i18n.Text("缺少 DNSPod 记录 ID", "Missing DNSPod record ID"))
	}
	return id, nil
}

func relativeName(zone, name string) string {
	return dnspush.RelativeName(zone, name)
}

func normalizedTTL(ttl int) int {
	if ttl <= 0 {
		return DefaultTTL
	}
	return ttl
}

func normalizeDomain(value string) string {
	return strings.ToLower(strings.TrimSuffix(strings.TrimSpace(value), "."))
}
