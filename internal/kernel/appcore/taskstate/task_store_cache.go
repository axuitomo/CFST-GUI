package taskstate

import (
	"strings"
)

func (store *TaskStore) ListSnapshots(limit int) ([]TaskSnapshot, error) {
	return LoadTaskSnapshotsLimit(store.Root(), limit)
}

func (store *TaskStore) cacheSnapshot(snapshot TaskSnapshot) {
	store.mu.Lock()
	defer store.mu.Unlock()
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
