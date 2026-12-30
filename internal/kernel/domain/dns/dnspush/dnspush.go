// Package dnspush implements the provider-agnostic DNS record reconcile loop
// shared by DNS upload backends (Cloudflare, DNSHE, future platforms).
package dnspush

import (
	"context"
	"errors"
	"fmt"
	"net"
	"slices"
	"strings"
	"sync"
	"time"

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

// CanonicalIP returns the canonical textual form of an IP address (for example
// compressing expanded IPv6 forms) and falls back to the trimmed input for
// non-IP values such as CNAME targets.
func CanonicalIP(value string) string {
	trimmed := strings.TrimSpace(value)
	if ip := net.ParseIP(trimmed); ip != nil {
		return ip.String()
	}
	return trimmed
}

func sameRecordIdentity(left, right Record) bool {
	if !strings.EqualFold(strings.TrimSpace(left.Type), strings.TrimSpace(right.Type)) {
		return false
	}
	if normalizeName(left.Name) != normalizeName(right.Name) {
		return false
	}
	if strings.EqualFold(strings.TrimSpace(left.Type), RecordTypeCNAME) {
		return normalizeName(left.Content) == normalizeName(right.Content)
	}
	return CanonicalIP(left.Content) == CanonicalIP(right.Content)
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
	if opErr, ok := errors.AsType[*OperationError](err); ok {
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

// ReconcileWithOptions makes the platform records of the managed name match
// desired: address records are created, updated in place or deleted, and any
// blocking record type (a CNAME on the same name) is replaced when AllowCNAME
// is true. When AllowCNAME is false, the presence of a CNAME aborts the push
// before any write.
func ReconcileWithOptions(ctx context.Context, backend Backend, desired []Record, options ReconcileOptions) (Result, error) {
	result := Result{Warnings: []string{}}
	existing, err := backend.ListRecords(ctx)
	if err != nil {
		return result, &OperationError{Operation: OperationList, Err: err}
	}

	if blocking := blockingRecords(existing); len(blocking) > 0 {
		if !options.AllowCNAME {
			return result, &OperationError{
				Operation: OperationCreate,
				Err: fmt.Errorf("%w: %s",
					ErrCNAMEProtected,
					i18n.Textf(
						"%s 当前为 %s 记录（%s）；如需替换请启用「允许修改 CNAME」",
						"%s currently has a %s record (%s); enable \"Allow modifying CNAME\" to replace it",
						normalizeName(blocking[0].Name), blocking[0].Type, blocking[0].Content,
					),
				),
			}
		}
		var deleted, created []Record
		rollback := func() {
			rollbackCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 20*time.Second)
			defer cancel()
			// A provider can apply a write before its response is lost; re-read actual state.
			if current, err := backend.ListRecords(rollbackCtx); err != nil {
				result.Warnings = append(result.Warnings, fmt.Sprintf("failed to confirm DNS state for rollback: %v", err))
			} else {
				created, deleted = nil, nil
				for _, record := range current {
					wasPresent := slices.ContainsFunc(existing, func(old Record) bool { return old.ID == record.ID })
					isDesired := slices.ContainsFunc(desired, func(want Record) bool {
						return sameRecordIdentity(want, record)
					})
					if !wasPresent && isDesired {
						created = append(created, record)
					}
				}
				for _, record := range blocking {
					if !slices.ContainsFunc(current, func(now Record) bool {
						return sameRecordIdentity(now, record)
					}) {
						deleted = append(deleted, record)
					}
				}
				result.Summary.Created, result.Summary.Deleted = len(created), len(deleted)
			}
			// Remove new address records before restoring CNAMEs, which cannot coexist.
			for _, record := range created {
				if err := backend.DeleteRecord(rollbackCtx, record); err != nil {
					result.Warnings = append(result.Warnings, fmt.Sprintf("failed to remove new %s %q: %v", record.Type, record.Content, err))
				} else {
					result.Summary.Created--
				}
			}
			for _, record := range deleted {
				record.ID = ""
				if _, err := backend.CreateRecord(rollbackCtx, record); err != nil {
					result.Warnings = append(result.Warnings, fmt.Sprintf("failed to restore previous %s %q: %v", record.Type, record.Content, err))
				} else {
					result.Summary.Deleted--
				}
			}
		}
		for _, record := range blocking {
			if err := backend.DeleteRecord(ctx, record); err != nil {
				rollback()
				return result, &OperationError{Operation: OperationDelete, Err: err}
			}
			deleted = append(deleted, record)
			result.Summary.Deleted++
		}
		for _, record := range desired {
			added, err := backend.CreateRecord(ctx, record)
			if err != nil {
				rollback()
				return result, &OperationError{Operation: OperationCreate, Err: err}
			}
			created = append(created, added)
			result.Summary.Created++
		}
		return result, nil
	}

	type reconcileMutation struct {
		operation string
		record    Record
	}
	mutations := make([]reconcileMutation, 0, len(desired))
	obsolete := make([]Record, 0)
	for _, recordType := range []string{RecordTypeA, RecordTypeAAAA} {
		existingOfType := recordsByType(existing, recordType)
		byContent := make(map[string][]Record, len(existingOfType))
		for _, record := range existingOfType {
			key := CanonicalIP(record.Content)
			byContent[key] = append(byContent[key], record)
		}
		for _, record := range recordsByType(desired, recordType) {
			key := CanonicalIP(record.Content)
			matches := byContent[key]
			if len(matches) == 0 {
				mutations = append(mutations, reconcileMutation{operation: OperationCreate, record: record})
				continue
			}
			keep := matches[0]
			if !backend.EquivalentRecord(keep, record) {
				mutations = append(mutations, reconcileMutation{operation: OperationUpdate, record: mergeRecord(keep, record)})
			}
			obsolete = append(obsolete, matches[1:]...)
			delete(byContent, key)
		}
		for _, matches := range byContent {
			obsolete = append(obsolete, matches...)
		}
	}

	const maxReconcileConcurrency = 4
	if err := runParallelMutations(ctx, maxReconcileConcurrency, len(mutations), func(runCtx context.Context, index int) *OperationError {
		item := mutations[index]
		if item.operation == OperationCreate {
			if _, err := backend.CreateRecord(runCtx, item.record); err != nil {
				return &OperationError{Operation: OperationCreate, Err: err}
			}
			return nil
		}
		if _, err := backend.UpdateRecord(runCtx, item.record); err != nil {
			return &OperationError{Operation: OperationUpdate, Err: err}
		}
		return nil
	}, func(index int) {
		if mutations[index].operation == OperationCreate {
			result.Summary.Created++
		} else {
			result.Summary.Updated++
		}
	}); err != nil {
		return result, err
	}
	if err := runParallelMutations(ctx, maxReconcileConcurrency, len(obsolete), func(runCtx context.Context, index int) *OperationError {
		if err := backend.DeleteRecord(runCtx, obsolete[index]); err != nil {
			return &OperationError{Operation: OperationDelete, Err: err}
		}
		return nil
	}, func(int) {
		result.Summary.Deleted++
	}); err != nil {
		return result, err
	}
	return result, nil
}

func runParallelMutations(parent context.Context, limit, count int, fn func(context.Context, int) *OperationError, onSuccess func(int)) error {
	if count <= 0 {
		return nil
	}
	if count == 1 || limit <= 1 {
		for index := 0; index < count; index++ {
			if opErr := fn(parent, index); opErr != nil {
				return opErr
			}
			onSuccess(index)
		}
		return nil
	}
	runCtx, cancel := context.WithCancel(parent)
	defer cancel()
	workers := min(count, limit)
	jobs := make(chan int, count)
	for index := 0; index < count; index++ {
		jobs <- index
	}
	close(jobs)

	var mu sync.Mutex
	var firstErr *OperationError
	var wg sync.WaitGroup
	wg.Add(workers)
	for worker := 0; worker < workers; worker++ {
		go func() {
			defer wg.Done()
			for index := range jobs {
				if runCtx.Err() != nil {
					return
				}
				opErr := fn(runCtx, index)
				mu.Lock()
				if opErr != nil {
					if firstErr == nil {
						firstErr = opErr
						cancel()
					}
					mu.Unlock()
					return
				}
				onSuccess(index)
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if firstErr != nil {
		return firstErr
	}
	return nil
}

// mergeRecord keeps the platform identity of the existing record while taking
// the desired payload, so backends can address the update request.
func mergeRecord(existing, desired Record) Record {
	merged := desired
	merged.ID = existing.ID
	return merged
}

// blockingRecords returns the records that must be removed before address
// records can exist on the name. Only CNAME conflicts: TXT/MX records coexist
// with A/AAAA and must be left untouched.
func blockingRecords(records []Record) []Record {
	blocking := make([]Record, 0)
	for _, record := range records {
		if strings.EqualFold(strings.TrimSpace(record.Type), RecordTypeCNAME) {
			blocking = append(blocking, record)
		}
	}
	return blocking
}

func recordsByType(records []Record, recordType string) []Record {
	result := make([]Record, 0)
	for _, record := range records {
		if strings.EqualFold(strings.TrimSpace(record.Type), recordType) {
			result = append(result, record)
		}
	}
	return result
}

func NormalizeIPs(raw string) (IPGroups, []string) {
	tokens := strings.FieldsFunc(strings.ReplaceAll(raw, "\r\n", "\n"), func(r rune) bool {
		return r == ',' || r == ';' || r == '\t' || r == ' ' || r == '\n'
	})
	seen := map[string]struct{}{}
	groups := IPGroups{A: make([]string, 0), AAAA: make([]string, 0)}
	ignored := make([]string, 0)
	for _, token := range tokens {
		token = strings.TrimSpace(token)
		if token == "" {
			continue
		}
		ip := net.ParseIP(token)
		if ip == nil {
			ignored = append(ignored, token)
			continue
		}
		normalized := ip.String()
		if _, exists := seen[normalized]; exists {
			ignored = append(ignored, token)
			continue
		}
		seen[normalized] = struct{}{}
		if ip.To4() != nil {
			groups.A = append(groups.A, normalized)
		} else {
			groups.AAAA = append(groups.AAAA, normalized)
		}
	}
	return groups, ignored
}

func (groups IPGroups) HasIPs() bool {
	return len(groups.A) > 0 || len(groups.AAAA) > 0
}

func (groups IPGroups) ForType(recordType string) []string {
	if strings.EqualFold(strings.TrimSpace(recordType), RecordTypeAAAA) {
		return groups.AAAA
	}
	return groups.A
}

func SummaryMap(summary Summary) map[string]any {
	return map[string]any{
		"created": summary.Created,
		"deleted": summary.Deleted,
		"ignored": summary.Ignored,
		"updated": summary.Updated,
	}
}
