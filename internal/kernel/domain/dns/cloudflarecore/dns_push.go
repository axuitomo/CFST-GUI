package cloudflarecore

import (
	"context"
	"strings"

	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/dns/dnspush"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
)

// PushRecords reconciles cfg.RecordName against the IP pool in ipsRaw. It
// manages both A and AAAA from that pool and deliberately does not consult
// cfg.RecordType: callers are expected to filter the addresses by record type
// before calling, because the filtering rules live with the upload selection.
func PushRecords(ctx context.Context, client *Client, cfg Config, ipsRaw string) (PushResult, error) {
	if client == nil {
		client = NewClient(cfg.APIToken)
	}
	ipGroups, ignored := NormalizePushIPs(ipsRaw)
	result := PushResult{
		HasInputIPs:    ipGroups.HasIPs(),
		IgnoredEntries: ignored,
		RecordsAfter:   []Record{},
		Summary:        PushSummary{Ignored: len(ignored)},
		Warnings:       []string{},
	}
	if !result.HasInputIPs {
		return result, nil
	}

	reconciled, err := dnspush.ReconcileWithOptions(ctx, pushBackend{client: client, cfg: cfg}, desiredRecords(cfg, ipGroups), dnspush.ReconcileOptions{AllowCNAME: cfg.AllowCNAME})
	result.Summary.Created = reconciled.Summary.Created
	result.Summary.Deleted = reconciled.Summary.Deleted
	result.Summary.Updated = reconciled.Summary.Updated
	result.Warnings = append(result.Warnings, reconciled.Warnings...)
	if err != nil {
		return result, err
	}

	recordsAfter, err := client.ListRecords(ctx, cfg)
	if err != nil {
		result.Warnings = append(result.Warnings, i18n.Textf("推送完成但刷新 DNS 记录失败：%v", "Push completed, but refreshing DNS records failed: %v", err))
		result.RecordsAfter = []Record{}
	} else {
		result.RecordsAfter = recordsAfter
	}
	return result, nil
}

type pushBackend struct {
	client *Client
	cfg    Config
}

func (b pushBackend) ListRecords(ctx context.Context) ([]dnspush.Record, error) {
	records, err := b.client.ListRecordsWithOptions(ctx, b.cfg, ListOptions{Name: b.cfg.RecordName})
	if err != nil {
		return nil, err
	}
	converted := make([]dnspush.Record, 0, len(records))
	for _, record := range records {
		converted = append(converted, toPushRecord(record))
	}
	return converted, nil
}

func (b pushBackend) CreateRecord(ctx context.Context, record dnspush.Record) (dnspush.Record, error) {
	created, err := b.client.CreateRecord(ctx, b.cfg, fromPushRecord(record))
	if err != nil {
		return record, err
	}
	return toPushRecord(created), nil
}

func (b pushBackend) UpdateRecord(ctx context.Context, record dnspush.Record) (dnspush.Record, error) {
	updated, err := b.client.UpdateRecord(ctx, b.cfg, record.ID, fromPushRecord(record))
	if err != nil {
		return record, err
	}
	return toPushRecord(updated), nil
}

func (b pushBackend) DeleteRecord(ctx context.Context, record dnspush.Record) error {
	return b.client.DeleteRecord(ctx, b.cfg, record.ID)
}

func (b pushBackend) EquivalentRecord(existing, desired dnspush.Record) bool {
	return sameManagedRecord(fromPushRecord(existing), fromPushRecord(desired))
}

func toPushRecord(record Record) dnspush.Record {
	return dnspush.Record{
		Attrs:   map[string]string{"comment": record.Comment, "proxied": boolAttr(record.Proxied)},
		Content: record.Content,
		ID:      record.ID,
		Name:    record.Name,
		TTL:     record.TTL,
		Type:    record.Type,
	}
}

func fromPushRecord(record dnspush.Record) Record {
	return Record{
		Comment: record.Attrs["comment"],
		Content: record.Content,
		ID:      record.ID,
		Name:    record.Name,
		Proxied: record.Attrs["proxied"] == "true",
		TTL:     record.TTL,
		Type:    record.Type,
	}
}

func boolAttr(value bool) string {
	if value {
		return "true"
	}
	return "false"
}

func desiredRecords(cfg Config, groups PushIPGroups) []dnspush.Record {
	records := make([]dnspush.Record, 0, len(groups.A)+len(groups.AAAA))
	for _, recordType := range []string{RecordTypeA, RecordTypeAAAA} {
		for _, content := range groups.ForType(recordType) {
			records = append(records, toPushRecord(desiredRecord(cfg, recordType, content)))
		}
	}
	return records
}

func desiredRecord(cfg Config, recordType, content string) Record {
	return Record{Comment: cfg.Comment, Content: content, Name: cfg.RecordName, Proxied: cfg.Proxied, TTL: cfg.TTL, Type: recordType}
}

func sameManagedRecord(existing, desired Record) bool {
	return existing.Comment == desired.Comment && existing.Content == desired.Content && existing.Name == desired.Name && existing.Proxied == desired.Proxied && existing.TTL == desired.TTL && strings.EqualFold(existing.Type, desired.Type)
}

func SummaryMap(summary PushSummary) map[string]any {
	return dnspush.SummaryMap(summary)
}

func NormalizePushIPs(raw string) (PushIPGroups, []string) {
	return dnspush.NormalizeIPs(raw)
}
func IsMaskedSecret(value string) bool {
	value = strings.TrimSpace(value)
	return strings.Contains(value, "...") || strings.Contains(value, "***") || strings.Trim(value, "*") == ""
}

func OperationFromError(err error) string {
	return dnspush.OperationFromError(err)
}
