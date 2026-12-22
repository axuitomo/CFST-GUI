package taskstate

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/contracts"
)

func TestTaskStoreKeepsUnsafeIDsInsideRoot(t *testing.T) {
	root := t.TempDir()
	store := NewTaskStore(root, time.Now)
	path := store.SnapshotPath(`..\outside/task`)
	if filepath.Dir(path) != root || !strings.HasPrefix(filepath.Base(path), hashedTaskStoragePrefix) {
		t.Fatalf("unsafe task path escaped root: %q", path)
	}
}

func TestTaskStoreNormalizesDetachedActiveSnapshot(t *testing.T) {
	root := t.TempDir()
	now := time.Date(2026, time.August, 8, 9, 0, 0, 0, time.UTC)
	store := NewTaskStore(root, func() time.Time { return now })
	snapshot := BuildAcceptedTaskSnapshot("task-1", now)
	snapshot.Status = "running"
	if err := store.WriteSnapshot(snapshot, TaskAttachment{CurrentTaskID: "task-1"}); err != nil {
		t.Fatal(err)
	}
	store = NewTaskStore(root, func() time.Time { return now })
	loaded, ok, err := store.LoadSnapshot("task-1", TaskAttachment{})
	if err != nil || !ok {
		t.Fatalf("LoadSnapshot() = %#v, %v, %v", loaded, ok, err)
	}
	if loaded.Status != "failed" || loaded.SessionState != "persisted_only" || loaded.RuntimeAttached {
		t.Fatalf("detached snapshot = %#v", loaded)
	}
}

func TestTaskStoreRoundTripsResults(t *testing.T) {
	store := NewTaskStore(t.TempDir(), time.Now)
	rows := []contracts.ProbeResultRow{{Address: "1.1.1.1", StageStatus: "completed"}}
	if err := store.WriteResults("task-1", rows); err != nil {
		t.Fatal(err)
	}
	loaded, err := store.LoadResults("task-1")
	if err != nil || len(loaded) != 1 || loaded[0].Address != rows[0].Address {
		t.Fatalf("LoadResults() = %#v, %v", loaded, err)
	}
	page, err := store.QueryResults("task-1", contracts.TaskResultsRequest{Limit: 1})
	if err != nil || !page.Found || page.SourceCount != 1 || page.Count != 1 || page.Results[0].Address != rows[0].Address {
		t.Fatalf("QueryResults() = %#v, %v", page, err)
	}
}

func TestTaskStoreQueryResultsPagesWithoutMaterializingAllRowsInResponse(t *testing.T) {
	store := NewTaskStore(t.TempDir(), time.Now)
	fast := 20.0
	slow := 5.0
	rows := []contracts.ProbeResultRow{
		{Address: "2.2.2.2", DownloadMbps: &slow, ExportStatus: "exported", StageStatus: "completed"},
		{Address: "1.1.1.1", DownloadMbps: &fast, ExportStatus: "exported", StageStatus: "completed"},
		{Address: "3.3.3.3", ExportStatus: "pending", StageStatus: "pending"},
	}
	if err := store.WriteResults("paged-task", rows); err != nil {
		t.Fatal(err)
	}
	page, err := store.QueryResults("paged-task", contracts.TaskResultsRequest{
		SortBy: "download", Order: "desc", Filter: "exported", Limit: 1, Offset: 0,
	})
	if err != nil || !page.Found || page.SourceCount != 3 || page.TotalCount != 2 || page.Count != 1 || page.Results[0].Address != "1.1.1.1" {
		t.Fatalf("QueryResults() = %#v, %v", page, err)
	}
}

func TestTaskStoreQueryResultsRejectsOversizedFile(t *testing.T) {
	root := t.TempDir()
	store := NewTaskStore(root, time.Now)
	path := store.ResultsPath("oversized")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("[]"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := queryTaskResultsFromJSONLimited(path, contracts.TaskResultsRequest{}, 1)
	if err == nil || !strings.Contains(err.Error(), "上限") {
		t.Fatalf("err = %v, want oversized results error", err)
	}
}

func TestTaskStoreQueryResultsReusesDecodedRowsUntilResultsChange(t *testing.T) {
	store := NewTaskStore(t.TempDir(), time.Now)
	if err := store.WriteResults("cache-task", []contracts.ProbeResultRow{{Address: "1.1.1.1"}, {Address: "2.2.2.2"}}); err != nil {
		t.Fatal(err)
	}
	page, err := store.QueryResults("cache-task", contracts.TaskResultsRequest{})
	if err != nil || page.TotalCount != 2 || page.Results[0].Address != "1.1.1.1" {
		t.Fatalf("QueryResults() = %#v, %v", page, err)
	}

	// Mutating a returned row must not leak into later pages served from the cache.
	page.Results[0].Address = "mutated"
	again, err := store.QueryResults("cache-task", contracts.TaskResultsRequest{})
	if err != nil || again.Results[0].Address != "1.1.1.1" {
		t.Fatalf("cached QueryResults() = %#v, %v", again, err)
	}

	if err := store.WriteResults("cache-task", []contracts.ProbeResultRow{{Address: "3.3.3.3"}}); err != nil {
		t.Fatal(err)
	}
	updated, err := store.QueryResults("cache-task", contracts.TaskResultsRequest{})
	if err != nil || updated.TotalCount != 1 || updated.Results[0].Address != "3.3.3.3" {
		t.Fatalf("refreshed QueryResults() = %#v, %v", updated, err)
	}
}

func TestTaskStoreWriteResultsInvalidatesCacheWithoutRelyingOnStat(t *testing.T) {
	store := NewTaskStore(t.TempDir(), time.Now)
	// Both row sets marshal to the same byte length, so only the write itself can
	// tell the cache that the content changed.
	first := []contracts.ProbeResultRow{{Address: "1.1.1.1"}, {Address: "2.2.2.2"}}
	second := []contracts.ProbeResultRow{{Address: "3.3.3.3"}, {Address: "4.4.4.4"}}
	if err := store.WriteResults("same-size-task", first); err != nil {
		t.Fatal(err)
	}
	path := store.ResultsPath("same-size-task")
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if page, err := store.QueryResults("same-size-task", contracts.TaskResultsRequest{}); err != nil || page.Results[0].Address != "1.1.1.1" {
		t.Fatalf("primed QueryResults() = %#v, %v", page, err)
	}
	if err := store.WriteResults("same-size-task", second); err != nil {
		t.Fatal(err)
	}
	// Pin the old timestamp back on, as a coarse-grained or network filesystem would.
	if err := os.Chtimes(path, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	page, err := store.QueryResults("same-size-task", contracts.TaskResultsRequest{})
	if err != nil || page.TotalCount != 2 || page.Results[0].Address != "3.3.3.3" {
		t.Fatalf("refreshed QueryResults() = %#v, %v", page, err)
	}
}

func TestTaskStoreCompactJSONAndDeleteArchivedRemovesResults(t *testing.T) {
	root := t.TempDir()
	now := time.Date(2026, time.December, 22, 10, 0, 0, 0, time.UTC)
	store := NewTaskStore(root, func() time.Time { return now.Add(-48 * time.Hour) })
	snap := BuildAcceptedTaskSnapshot("arch-1", now.Add(-48*time.Hour))
	snap.Status = "completed"
	snap.Archived = true
	if err := store.WriteSnapshot(snap, TaskAttachment{}); err != nil {
		t.Fatal(err)
	}
	if err := store.WriteResults("arch-1", []contracts.ProbeResultRow{{Address: "1.1.1.1", StageStatus: "completed"}}); err != nil {
		t.Fatal(err)
	}
	rawSnap, err := os.ReadFile(store.SnapshotPath("arch-1"))
	if err != nil || strings.Contains(string(rawSnap), "\n  ") {
		t.Fatalf("expected compact snapshot JSON, err=%v raw=%q", err, string(rawSnap))
	}
	rawRes, err := os.ReadFile(store.ResultsPath("arch-1"))
	if err != nil || strings.Contains(string(rawRes), "\n  ") {
		t.Fatalf("expected compact results JSON, err=%v raw=%q", err, string(rawRes))
	}
	hot := NewFileHotStore(root)
	deleted, err := hot.DeleteArchivedBefore(now.Add(-24*time.Hour), 0)
	if err != nil || deleted != 1 {
		t.Fatalf("DeleteArchivedBefore = (%d, %v), want (1, nil)", deleted, err)
	}
	if _, err := os.Stat(store.ResultsPath("arch-1")); !os.IsNotExist(err) {
		t.Fatalf("expected archived results file removed, err=%v", err)
	}
}
