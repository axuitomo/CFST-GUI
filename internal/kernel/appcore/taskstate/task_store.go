package taskstate

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/contracts"
	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/probe"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/fileio"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
)

const hashedTaskStoragePrefix = "task-hash-"

type TaskAttachment struct {
	CurrentTaskID  string
	PauseRequested bool
	PausedTaskID   string
}

type TaskStore struct {
	mu          sync.Mutex
	root        string
	clock       contracts.Clock
	cache       map[string]TaskSnapshot
	cacheGen    uint64
	resultsPath string
	resultsGen  uint64
	resultsSize int64
	resultsMod  time.Time
	results     []contracts.ProbeResultRow
}

func NewTaskStore(root string, clock contracts.Clock) *TaskStore {
	if clock == nil {
		clock = time.Now
	}
	return &TaskStore{root: root, clock: clock, cache: map[string]TaskSnapshot{}}
}

func (store *TaskStore) SetRoot(root string) {
	store.mu.Lock()
	store.root = root
	store.cache = map[string]TaskSnapshot{}
	store.cacheGen++
	store.resultsPath = ""
	store.resultsGen++
	store.resultsSize = 0
	store.resultsMod = time.Time{}
	store.results = nil
	store.mu.Unlock()
}

func (store *TaskStore) Root() string {
	store.mu.Lock()
	defer store.mu.Unlock()
	return store.root
}

func TaskStorageID(taskID string) string {
	taskID = strings.TrimSpace(taskID)
	if IsSafeTaskStorageID(taskID) {
		return taskID
	}
	sum := sha256.Sum256([]byte(taskID))
	return hashedTaskStoragePrefix + hex.EncodeToString(sum[:])
}

func IsSafeTaskStorageID(taskID string) bool {
	taskID = strings.TrimSpace(taskID)
	if taskID == "" || taskID == "." || taskID == ".." || strings.HasPrefix(taskID, ".") || strings.HasPrefix(taskID, hashedTaskStoragePrefix) {
		return false
	}
	for index := 0; index < len(taskID); index++ {
		char := taskID[index]
		if (char >= 'a' && char <= 'z') || (char >= 'A' && char <= 'Z') || (char >= '0' && char <= '9') || char == '-' || char == '_' || char == '.' {
			continue
		}
		return false
	}
	return true
}

func (store *TaskStore) SnapshotPath(taskID string) string {
	return filepath.Join(store.Root(), TaskStorageID(taskID)+".json")
}

func (store *TaskStore) ResultsPath(taskID string) string {
	return filepath.Join(store.Root(), TaskStorageID(taskID)+"-results.json")
}

func (store *TaskStore) prepareSnapshot(snapshot TaskSnapshot, attachment TaskAttachment) (TaskSnapshot, bool) {
	taskID := strings.TrimSpace(snapshot.TaskID)
	if taskID == "" {
		return TaskSnapshot{}, false
	}
	snapshot.TaskID = taskID
	snapshot.UpdatedAt = store.clock().Format(time.RFC3339)
	normalizeTaskRuntimeAttachment(&snapshot, attachment)
	return snapshot, true
}

func (store *TaskStore) WriteSnapshot(snapshot TaskSnapshot, attachment TaskAttachment) error {
	snapshot, ok := store.prepareSnapshot(snapshot, attachment)
	if !ok {
		return nil
	}

	if err := os.MkdirAll(store.Root(), 0o755); err != nil {
		return err
	}
	raw, err := json.Marshal(snapshot)
	if err != nil {
		return err
	}
	if err := fileio.WriteFileAtomic(store.SnapshotPath(snapshot.TaskID), raw, 0o600); err != nil {
		return err
	}
	store.cacheSnapshot(snapshot)
	return nil
}

// CacheSnapshot refreshes the in-memory snapshot without rewriting the file.
// Progress events use it to keep reads current while skipping the fsync.
func (store *TaskStore) CacheSnapshot(snapshot TaskSnapshot, attachment TaskAttachment) {
	if snapshot, ok := store.prepareSnapshot(snapshot, attachment); ok {
		store.cacheSnapshot(snapshot)
	}
}

func (store *TaskStore) WriteResults(taskID string, rows []contracts.ProbeResultRow) error {
	taskID = strings.TrimSpace(taskID)
	if taskID == "" {
		return nil
	}
	raw, err := json.Marshal(rows)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(store.Root(), 0o755); err != nil {
		return err
	}
	path := store.ResultsPath(taskID)
	if err := fileio.WriteFileAtomic(path, raw, 0o600); err != nil {
		return err
	}
	// Drop the decoded rows explicitly. Relying on size and modtime alone misses
	// same-size rewrites on filesystems with coarse timestamps.
	store.invalidateResultsCache(path)
	return nil
}

func (store *TaskStore) LoadSnapshot(taskID string, attachment TaskAttachment) (TaskSnapshot, bool, error) {
	taskID = strings.TrimSpace(taskID)
	if taskID == "" {
		return TaskSnapshot{}, false, nil
	}
	store.mu.Lock()
	snapshot, ok := store.cache[taskID]
	gen := store.cacheGen
	store.mu.Unlock()
	if !ok {
		raw, err := os.ReadFile(store.SnapshotPath(taskID))
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return TaskSnapshot{}, false, nil
			}
			return TaskSnapshot{}, false, err
		}
		if err := json.Unmarshal(raw, &snapshot); err != nil {
			return TaskSnapshot{}, false, err
		}
	}

	changed := normalizeLoadedTaskSnapshot(&snapshot, attachment)
	store.mu.Lock()
	stale := !ok && store.cacheGen != gen
	if !stale {
		if ShouldCacheTaskSnapshot(snapshot.Status) {
			store.cache[snapshot.TaskID] = snapshot
		} else {
			delete(store.cache, snapshot.TaskID)
		}
	} else if fresh, exists := store.cache[snapshot.TaskID]; exists {
		snapshot = fresh
		changed = false
	}
	store.mu.Unlock()
	if changed && !stale {
		if err := store.WriteSnapshot(snapshot, attachment); err != nil {
			return TaskSnapshot{}, false, err
		}
	}
	return snapshot, true, nil
}

func (store *TaskStore) LoadResults(taskID string) ([]contracts.ProbeResultRow, error) {
	page, err := store.QueryResults(taskID, contracts.TaskResultsRequest{})
	if err != nil {
		return nil, err
	}
	if !page.Found {
		return nil, nil
	}
	if page.Results == nil {
		return []contracts.ProbeResultRow{}, nil
	}
	return page.Results, nil
}

func (store *TaskStore) QueryResults(taskID string, request contracts.TaskResultsRequest) (contracts.TaskResultsPage, error) {
	taskID = strings.TrimSpace(taskID)
	if taskID == "" {
		return contracts.TaskResultsPage{}, nil
	}
	path := store.ResultsPath(taskID)
	info, err := os.Stat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return contracts.TaskResultsPage{}, nil
		}
		return contracts.TaskResultsPage{}, err
	}
	if contracts.MaxTaskResultsBytes > 0 && info.Size() > contracts.MaxTaskResultsBytes {
		return contracts.TaskResultsPage{}, errors.New(i18n.Textf("任务结果超过 %d 字节上限", "Task results exceed the %d-byte limit.", contracts.MaxTaskResultsBytes))
	}
	rows, err := store.cachedTaskResultRows(path, info)
	if err != nil {
		return contracts.TaskResultsPage{}, err
	}
	if rows == nil {
		return contracts.TaskResultsPage{}, nil
	}
	page := probe.PageTaskResults(rows, request)
	page.Found = true
	return page, nil
}

// cachedTaskResultRows decodes the results file once and reuses the rows while
// the file is unchanged, so paging does not re-parse and re-sort the whole set.
func (store *TaskStore) cachedTaskResultRows(path string, info os.FileInfo) ([]contracts.ProbeResultRow, error) {
	store.mu.Lock()
	if store.resultsPath == path && store.resultsSize == info.Size() && store.resultsMod.Equal(info.ModTime()) {
		rows := store.results
		store.mu.Unlock()
		return rows, nil
	}
	gen := store.resultsGen
	store.mu.Unlock()

	rows, err := readTaskResultRows(path, contracts.MaxTaskResultsBytes)
	if err != nil || rows == nil {
		return rows, err
	}
	store.mu.Lock()
	if store.resultsGen == gen {
		store.resultsPath = path
		store.resultsSize = info.Size()
		store.resultsMod = info.ModTime()
		store.results = rows
	}
	store.mu.Unlock()
	return rows, nil
}

// invalidateResultsCache drops the decoded rows cached for path.
func (store *TaskStore) invalidateResultsCache(path string) {
	store.mu.Lock()
	store.resultsGen++
	if store.resultsPath == path {
		store.resultsPath = ""
		store.resultsSize = 0
		store.resultsMod = time.Time{}
		store.results = nil
	}
	store.mu.Unlock()
}

func queryTaskResultsFromJSONLimited(path string, request contracts.TaskResultsRequest, limit int64) (contracts.TaskResultsPage, error) {
	rows, err := readTaskResultRows(path, limit)
	if err != nil {
		return contracts.TaskResultsPage{}, err
	}
	if rows == nil {
		return contracts.TaskResultsPage{}, nil
	}
	page := probe.PageTaskResults(rows, request)
	page.Found = true
	return page, nil
}

// readTaskResultRows decodes the results JSON array and returns nil rows when
// the file does not exist.
func readTaskResultRows(path string, limit int64) ([]contracts.ProbeResultRow, error) {
	file, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if limit > 0 && info.Size() > limit {
		return nil, errors.New(i18n.Textf("任务结果超过 %d 字节上限", "Task results exceed the %d-byte limit.", limit))
	}
	reader := io.Reader(file)
	if limit > 0 {
		reader = io.LimitReader(file, limit+1)
	}
	decoder := json.NewDecoder(reader)
	token, err := decoder.Token()
	if err != nil {
		return nil, err
	}
	delim, ok := token.(json.Delim)
	if !ok || delim != '[' {
		return nil, errors.New(i18n.Text("任务结果不是 JSON 数组", "Task results are not a JSON array."))
	}

	rows := make([]contracts.ProbeResultRow, 0)
	for decoder.More() {
		var row contracts.ProbeResultRow
		if err := decoder.Decode(&row); err != nil {
			return nil, err
		}
		rows = append(rows, row)
	}
	token, err = decoder.Token()
	if err != nil {
		return nil, err
	}
	if delim, ok = token.(json.Delim); !ok || delim != ']' {
		return nil, errors.New(i18n.Text("任务结果 JSON 数组未正确结束", "Task results JSON array did not close properly."))
	}
	if _, err := decoder.Token(); err != io.EOF {
		if err != nil {
			return nil, err
		}
		return nil, errors.New(i18n.Text("任务结果 JSON 存在多余内容", "Task results JSON contains trailing data."))
	}
	return rows, nil
}

func (store *TaskStore) ListSnapshots(limit int) ([]TaskSnapshot, error) {
	return LoadTaskSnapshotsLimit(store.Root(), limit)
}

func (store *TaskStore) cacheSnapshot(snapshot TaskSnapshot) {
	store.mu.Lock()
	defer store.mu.Unlock()
	store.cacheGen++
	if ShouldCacheTaskSnapshot(snapshot.Status) {
		store.cache[snapshot.TaskID] = snapshot
	} else {
		delete(store.cache, snapshot.TaskID)
	}
}

func (store *TaskStore) CacheCount() int {
	store.mu.Lock()
	defer store.mu.Unlock()
	return len(store.cache)
}

func (store *TaskStore) TrimTerminalCache() {
	store.mu.Lock()
	defer store.mu.Unlock()
	for taskID, snapshot := range store.cache {
		if !ShouldCacheTaskSnapshot(snapshot.Status) {
			delete(store.cache, taskID)
		}
	}
}

func normalizeTaskRuntimeAttachment(snapshot *TaskSnapshot, attachment TaskAttachment) {
	if IsTerminalTaskStatus(snapshot.Status) {
		snapshot.RuntimeAttached = false
		snapshot.ResumeCapable = false
		snapshot.SessionState = "persisted_only"
		return
	}
	snapshot.RuntimeAttached = attachment.CurrentTaskID == snapshot.TaskID
	snapshot.ResumeCapable = snapshot.RuntimeAttached && attachment.PauseRequested && attachment.PausedTaskID == snapshot.TaskID
	if snapshot.ResumeCapable {
		snapshot.SessionState = "paused_runtime"
	} else if snapshot.RuntimeAttached {
		snapshot.SessionState = "active_runtime"
	} else if strings.TrimSpace(snapshot.SessionState) == "" {
		snapshot.SessionState = "persisted_only"
	}
}

type snapshotAttachmentFields struct {
	CurrentStage    string
	ResumeCapable   bool
	RuntimeAttached bool
	SessionState    string
	Status          string
}

func taskAttachmentFields(snapshot TaskSnapshot) snapshotAttachmentFields {
	return snapshotAttachmentFields{
		CurrentStage:    snapshot.CurrentStage,
		ResumeCapable:   snapshot.ResumeCapable,
		RuntimeAttached: snapshot.RuntimeAttached,
		SessionState:    snapshot.SessionState,
		Status:          snapshot.Status,
	}
}

func normalizeLoadedTaskSnapshot(snapshot *TaskSnapshot, attachment TaskAttachment) bool {
	if isActiveTaskStatus(snapshot.Status) {
		before := taskAttachmentFields(*snapshot)
		if attachment.CurrentTaskID == snapshot.TaskID {
			normalizeTaskRuntimeAttachment(snapshot, attachment)
		} else {
			snapshot.RuntimeAttached = false
			snapshot.ResumeCapable = false
			snapshot.SessionState = "persisted_only"
			snapshot.Status = "failed"
			if strings.TrimSpace(snapshot.CurrentStage) == "" {
				snapshot.CurrentStage = "recovery_required"
			}
			if snapshot.FailureSummary == nil {
				snapshot.FailureSummary = map[string]any{}
			}
			if _, exists := snapshot.FailureSummary["recovery_status"]; !exists {
				snapshot.FailureSummary["recovery_status"] = "runtime_detached"
			}
		}
		// Only an actual change may rewrite the file: attachment state is derived
		// and is recomputed on every load, so reporting a change here would turn
		// every snapshot read into a full write with fsync.
		return before != taskAttachmentFields(*snapshot)
	}
	if IsTerminalTaskStatus(snapshot.Status) && (snapshot.RuntimeAttached || snapshot.ResumeCapable || strings.TrimSpace(snapshot.SessionState) != "persisted_only") {
		normalizeTaskRuntimeAttachment(snapshot, attachment)
		return true
	}
	return false
}

func isActiveTaskStatus(status string) bool {
	switch status {
	case "running", "preparing", "cooling", "partial":
		return true
	default:
		return false
	}
}

func IsTerminalTaskStatus(status string) bool {
	switch status {
	case "cancelled", "completed", "failed", "no_results":
		return true
	default:
		return false
	}
}
