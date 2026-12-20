package taskstate

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/contracts"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/fileio"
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
	resultsPath string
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
	store.resultsPath = ""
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
	raw, err := json.MarshalIndent(snapshot, "", "  ")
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
	raw, err := json.MarshalIndent(rows, "", "  ")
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
	store.cacheSnapshot(snapshot)
	if changed {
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
