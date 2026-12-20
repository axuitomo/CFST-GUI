// Package dnspush implements the provider-agnostic DNS record reconcile loop
// shared by DNS upload backends (Cloudflare, DNSHE, future platforms).
package dnspush

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
)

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
						return want.Type == record.Type && want.Content == record.Content && normalizeName(want.Name) == normalizeName(record.Name)
					})
					if !wasPresent && isDesired {
						created = append(created, record)
					}
				}
				for _, record := range blocking {
					if !slices.ContainsFunc(current, func(now Record) bool {
						return now.Type == record.Type && now.Content == record.Content && normalizeName(now.Name) == normalizeName(record.Name)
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
			byContent[record.Content] = append(byContent[record.Content], record)
		}
		for _, record := range recordsByType(desired, recordType) {
			matches := byContent[record.Content]
			if len(matches) == 0 {
				mutations = append(mutations, reconcileMutation{operation: OperationCreate, record: record})
				continue
			}
			keep := matches[0]
			if !backend.EquivalentRecord(keep, record) {
				mutations = append(mutations, reconcileMutation{operation: OperationUpdate, record: mergeRecord(keep, record)})
			}
			obsolete = append(obsolete, matches[1:]...)
			delete(byContent, record.Content)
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
