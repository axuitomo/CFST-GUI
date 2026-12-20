package taskstate

import (
	"strings"
	"time"
)

type TaskProgressSnapshot struct {
	Failed          int    `json:"failed"`
	Passed          int    `json:"passed"`
	Processed       int    `json:"processed"`
	QualifiedTarget int    `json:"qualified_target,omitempty"`
	Skipped         int    `json:"skipped,omitempty"`
	Stage           string `json:"stage"`
	Total           int    `json:"total,omitempty"`
}

type MCISProgressSnapshot struct {
	CandidateCount int    `json:"candidate_count"`
	Completed      int    `json:"completed"`
	Concurrency    int    `json:"concurrency,omitempty"`
	ElapsedMS      int64  `json:"elapsed_ms,omitempty"`
	Failed         int    `json:"failed"`
	LastColo       string `json:"last_colo,omitempty"`
	LastIP         string `json:"last_ip,omitempty"`
	LastOK         bool   `json:"last_ok"`
	SourceID       string `json:"source_id,omitempty"`
	SourceName     string `json:"source_name,omitempty"`
	Succeeded      int    `json:"succeeded"`
	Total          int    `json:"total"`
}

type ExportRecordSnapshot struct {
	FileName     string `json:"file_name"`
	Format       string `json:"format"`
	LastWriteAt  string `json:"last_write_at,omitempty"`
	SourcePath   string `json:"source_path,omitempty"`
	TargetDir    string `json:"target_dir"`
	TaskID       string `json:"task_id"`
	WrittenCount int    `json:"written_count"`
}

type TaskSnapshot struct {
	CompletedAt     string                `json:"completed_at,omitempty"`
	Archived        bool                  `json:"archived,omitempty"`
	ConfigDigest    string                `json:"config_digest,omitempty"`
	CurrentStage    string                `json:"current_stage,omitempty"`
	ExportRecord    *ExportRecordSnapshot `json:"export_record,omitempty"`
	FailureSummary  map[string]any        `json:"failure_summary,omitempty"`
	MCISProgress    *MCISProgressSnapshot `json:"mcis_progress,omitempty"`
	Progress        *TaskProgressSnapshot `json:"progress,omitempty"`
	ResumeCapable   bool                  `json:"resume_capable,omitempty"`
	RuntimeAttached bool                  `json:"runtime_attached,omitempty"`
	SessionState    string                `json:"session_state,omitempty"`
	StartedAt       string                `json:"started_at,omitempty"`
	Status          string                `json:"status"`
	TaskContext     map[string]any        `json:"task_context,omitempty"`
	TaskID          string                `json:"task_id"`
	UpdatedAt       string                `json:"updated_at"`

	resumeCapableSet   bool
	runtimeAttachedSet bool
}

func BuildAcceptedTaskSnapshot(taskID string, now time.Time) TaskSnapshot {
	timestamp := now.Format(time.RFC3339)
	return TaskSnapshot{
		CurrentStage:       "accepted",
		RuntimeAttached:    true,
		runtimeAttachedSet: true,
		SessionState:       "active_runtime",
		StartedAt:          timestamp,
		Status:             "preparing",
		TaskID:             strings.TrimSpace(taskID),
		UpdatedAt:          timestamp,
	}
}

func ShouldCacheTaskSnapshot(status string) bool {
	switch strings.TrimSpace(status) {
	case "running", "preparing", "cooling", "partial":
		return true
	default:
		return false
	}
}

func TaskSnapshotFromEvent(taskID, event string, payload map[string]any, now time.Time) TaskSnapshot {
	taskID = strings.TrimSpace(taskID)
	timestamp := now.Format(time.RFC3339)
	snapshot := TaskSnapshot{
		Status:    taskSnapshotStatusForEvent(event, payload),
		TaskID:    taskID,
		UpdatedAt: timestamp,
	}
	if startedAt := strings.TrimSpace(taskSnapshotString(payload["started_at"])); startedAt != "" {
		snapshot.StartedAt = startedAt
	}
	if completedAt := strings.TrimSpace(taskSnapshotString(payload["completed_at"])); completedAt != "" {
		snapshot.CompletedAt = completedAt
	}
	if stage := strings.TrimSpace(taskSnapshotString(taskSnapshotFirst(payload["stage"], payload["current_stage"]))); stage != "" {
		snapshot.CurrentStage = stage
	}
	if taskContext, ok := payload["task_context"].(map[string]any); ok && len(taskContext) > 0 {
		snapshot.TaskContext = taskContext
	}
	if failureSummary, ok := payload["failure_summary"].(map[string]any); ok && len(failureSummary) > 0 {
		snapshot.FailureSummary = failureSummary
	}
	snapshot.Progress = taskProgressSnapshotFromEvent(event, payload)
	snapshot.MCISProgress = mcisProgressSnapshotFromEvent(event, payload)
	snapshot.ExportRecord = exportRecordSnapshotFromEvent(taskID, event, payload, now)
	if event == "probe.cooling" {
		recoverable := taskSnapshotBool(payload["recoverable"], true)
		snapshot.ResumeCapable = recoverable
		snapshot.RuntimeAttached = recoverable
		snapshot.resumeCapableSet = true
		snapshot.runtimeAttachedSet = true
		if recoverable {
			snapshot.SessionState = "paused_runtime"
		} else {
			snapshot.SessionState = "idle"
		}
	}
	if event == "probe.resumed" {
		snapshot.ResumeCapable = false
		snapshot.RuntimeAttached = true
		snapshot.resumeCapableSet = true
		snapshot.runtimeAttachedSet = true
		snapshot.SessionState = "active_runtime"
	}
	if isTerminalTaskSnapshotStatus(snapshot.Status) {
		snapshot.CompletedAt = timestamp
		snapshot.ResumeCapable = false
		snapshot.RuntimeAttached = false
		snapshot.resumeCapableSet = true
		snapshot.runtimeAttachedSet = true
		snapshot.SessionState = "persisted_only"
	}
	return snapshot
}

func MergeTaskSnapshots(base, next TaskSnapshot) TaskSnapshot {
	if strings.TrimSpace(next.TaskID) == "" {
		next.TaskID = base.TaskID
	}
	if strings.TrimSpace(next.StartedAt) == "" {
		next.StartedAt = base.StartedAt
	}
	if strings.TrimSpace(next.CompletedAt) == "" {
		next.CompletedAt = base.CompletedAt
	}
	if strings.TrimSpace(next.CurrentStage) == "" {
		next.CurrentStage = base.CurrentStage
	}
	if strings.TrimSpace(next.Status) == "" {
		next.Status = base.Status
	}
	if next.Progress == nil {
		next.Progress = base.Progress
	} else if base.Progress != nil && next.Progress.QualifiedTarget == 0 && (next.Progress.Stage == base.Progress.Stage || next.Progress.Stage == "completed") {
		merged := *next.Progress
		merged.QualifiedTarget = base.Progress.QualifiedTarget
		next.Progress = &merged
	}
	if next.MCISProgress == nil {
		next.MCISProgress = base.MCISProgress
	}
	if next.ExportRecord == nil {
		next.ExportRecord = base.ExportRecord
	}
	if len(next.TaskContext) == 0 {
		next.TaskContext = base.TaskContext
	}
	if len(next.FailureSummary) == 0 {
		next.FailureSummary = base.FailureSummary
	}
	if strings.TrimSpace(next.ConfigDigest) == "" {
		next.ConfigDigest = base.ConfigDigest
	}
	if strings.TrimSpace(next.SessionState) == "" {
		next.SessionState = base.SessionState
	}
	if !next.resumeCapableSet {
		next.ResumeCapable = base.ResumeCapable
	}
	if !next.runtimeAttachedSet {
		next.RuntimeAttached = base.RuntimeAttached
	}
	return next
}
