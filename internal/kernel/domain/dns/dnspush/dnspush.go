// Package dnspush implements the provider-agnostic DNS record reconcile loop
// shared by DNS upload backends (Cloudflare, DNSHE, future platforms).
package dnspush

import (
	"context"
	"errors"
	"strings"

	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
)

const (
	RecordTypeA     = "A"
	RecordTypeAAAA  = "AAAA"
	RecordTypeCNAME = "CNAME"

	OperationList   = "list"
	OperationCreate = "create"
	OperationUpdate = "update"
	OperationDelete = "delete"
)

type cnameProtectedError struct{}

func (cnameProtectedError) Error() string {
	return i18n.Text("目标记录名存在 CNAME，已拒绝覆盖", "Target record name has a CNAME record; overwrite rejected")
}

// ErrCNAMEProtected is returned when a managed name already holds a CNAME and
// the caller did not opt into replacing it. Callers can test it with errors.Is.
var ErrCNAMEProtected error = cnameProtectedError{}

// Record is the smallest common shape every supported DNS platform exposes.
// Attrs carries platform specific fields that must survive a reconcile (for
// example Cloudflare comment/proxied); backends compare them in EquivalentRecord.
type Record struct {
	Attrs   map[string]string `json:"attrs,omitempty"`
	Content string            `json:"content"`
	ID      string            `json:"id"`
	Name    string            `json:"name"`
	TTL     int               `json:"ttl"`
	Type    string            `json:"type"`
}

type Backend interface {
	ListRecords(ctx context.Context) ([]Record, error)
	CreateRecord(ctx context.Context, record Record) (Record, error)
	UpdateRecord(ctx context.Context, record Record) (Record, error)
	DeleteRecord(ctx context.Context, record Record) error
	EquivalentRecord(existing, desired Record) bool
}

type Summary struct {
	Created int `json:"created"`
	Deleted int `json:"deleted"`
	Ignored int `json:"ignored"`
	Updated int `json:"updated"`
}

type Result struct {
	Summary  Summary
	Warnings []string
}

// PushResult is the outcome shared by zone-scoped provider pushes: what was
// submitted, what the reconcile changed, and the records left on the name.
type PushResult struct {
	HasInputIPs    bool
	IgnoredEntries []string
	RecordsAfter   []Record
	Summary        Summary
	Warnings       []string
}

type IPGroups struct {
	A    []string
	AAAA []string
}

// ReconcileOptions controls behavior that used to be implicit in Reconcile.
// AllowCNAME defaults to false at the product layer: a CNAME on the target name
// is refused instead of being deleted and replaced by A/AAAA records.
type ReconcileOptions struct {
	AllowCNAME bool
}

// DesiredRecords expands one managed record name into the A/AAAA records a
// zone-scoped backend should hold for ipsRaw. record type is intentionally not
// an input: the caller filters the address family before building the pool.
func DesiredRecords(name string, ttl int, ipsRaw string) ([]Record, IPGroups, []string) {
	groups, ignored := NormalizeIPs(ipsRaw)
	desired := make([]Record, 0, len(groups.A)+len(groups.AAAA))
	for _, recordType := range []string{RecordTypeA, RecordTypeAAAA} {
		for _, content := range groups.ForType(recordType) {
			desired = append(desired, Record{Content: content, Name: name, TTL: ttl, Type: recordType})
		}
	}
	return desired, groups, ignored
}

// RelativeName turns a full record name into the label a zone-scoped provider
// expects: "@" for the zone apex, the leading label(s) otherwise.
func RelativeName(zone, name string) string {
	zone = normalizeName(zone)
	name = normalizeName(name)
	if zone == "" || name == "" || name == zone {
		return "@"
	}
	if strings.HasSuffix(name, "."+zone) {
		if prefix := strings.TrimSuffix(name, "."+zone); prefix != "" {
			return prefix
		}
	}
	return "@"
}

// AbsoluteName expands a provider-returned name ("@", a label, or a full
// domain) into the absolute record name inside zone. Multi-label relative names
// such as "a.b" must not be mistaken for absolute ones.
func AbsoluteName(zone, name string) string {
	zone = normalizeName(zone)
	normalized := normalizeName(name)
	switch {
	case normalized == "" || normalized == "@":
		return zone
	case normalized == zone:
		return zone
	case zone != "" && strings.HasSuffix(normalized, "."+zone):
		return normalized
	case zone == "":
		return normalized
	default:
		return normalized + "." + zone
	}
}

// MatchZone picks the zone that owns fullName, preferring the longest suffix so
// nested zones win over their parent.
func MatchZone(zones []string, fullName string) (string, bool) {
	fullName = normalizeName(fullName)
	best := ""
	for _, zone := range zones {
		zone = normalizeName(zone)
		if zone == "" {
			continue
		}
		if fullName != zone && !strings.HasSuffix(fullName, "."+zone) {
			continue
		}
		if len(zone) > len(best) {
			best = zone
		}
	}
	return best, best != ""
}

func normalizeName(value string) string {
	return strings.ToLower(strings.TrimSuffix(strings.TrimSpace(value), "."))
}

type OperationError struct {
	Operation string
	Err       error
}

func (e *OperationError) Error() string {
	if e == nil || e.Err == nil {
		return ""
	}
	return e.Err.Error()
}

func (e *OperationError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

func OperationFromError(err error) string {
	var opErr *OperationError
	if errors.As(err, &opErr) {
		return opErr.Operation
	}
	return ""
}

// Reconcile keeps the historical behavior (CNAME replacement allowed) for
// direct callers and tests. Product push paths should use ReconcileWithOptions
// with the provider's allow_cname setting.
func Reconcile(ctx context.Context, backend Backend, desired []Record) (Result, error) {
	return ReconcileWithOptions(ctx, backend, desired, ReconcileOptions{AllowCNAME: true})
}
