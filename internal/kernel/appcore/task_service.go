package appcore

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/contracts"
	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/probe"
	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/taskstate"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/probecore"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
)

// ProbeControlRequest is the transport-independent request for probe lifecycle
// controls. An empty task id targets the currently active or paused task.
type ProbeControlRequest struct {
	TaskID string `json:"task_id"`
}

type TaskQueryRequest struct {
	TaskID string `json:"task_id"`
	Limit  int    `json:"limit"`
}

// ProbeRunner is kept private to the lifecycle wrapper. Probe preparation,
// stage execution, export, and persistence are owned by Service.RunProbe.
type ProbeRunner func(context.Context) (any, error)

func (s *Service) acquireRuntimeProbeSlot(taskID string) (context.Context, bool, string) {
	s.probeInitMu.Lock()
	defer s.probeInitMu.Unlock()
	if s.canaryProbeTaskID != "" {
		return nil, false, s.canaryProbeTaskID
	}
	return s.runtime.Start(taskID)
}

func (s *Service) runProbeWithRunner(taskID string, runner ProbeRunner) (result any, err error) {
	taskID = strings.TrimSpace(taskID)
	if taskID == "" {
		return nil, NewProbeTaskError("PROBE_TASK_ID_REQUIRED", i18n.Text("需要 task_id", "task id is required"))
	}
	ctx, ok, current := s.acquireRuntimeProbeSlot(taskID)
	if !ok {
		return nil, NewProbeTaskError("PROBE_ALREADY_RUNNING", current)
	}
	s.resetProbeEventState(taskID)
	defer s.TriggerRuntimeCleanupAfterTask()
	defer s.runtime.Clear(taskID)
	_ = s.writeTaskSnapshot(taskstate.BuildAcceptedTaskSnapshot(taskID, s.now()))
	if runner == nil {
		return nil, NewProbeTaskError("PROBE_RUNNER_REQUIRED", i18n.Text("缺少探测执行器", "probe runner is required"))
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			err = NewProbeTaskError("PROBE_PANIC", fmt.Sprint(recovered))
		}
	}()
	return runner(ctx)
}

func (s *Service) startProbeWithRunner(taskID string, runner ProbeRunner) CommandResult {
	taskID = strings.TrimSpace(taskID)
	if taskID == "" {
		return NewCommandResult("PROBE_TASK_ID_REQUIRED", nil, i18n.Text("需要 task_id", "task id is required"), false, nil, nil)
	}
	ctx, ok, current := s.acquireRuntimeProbeSlot(taskID)
	if !ok {
		return NewCommandResult("PROBE_ALREADY_RUNNING", nil, i18n.Text("已有测速任务正在运行", "probe task already running"), false, stringPtr(current), nil)
	}
	s.resetProbeEventState(taskID)
	_ = s.writeTaskSnapshot(taskstate.BuildAcceptedTaskSnapshot(taskID, s.now()))
	go func() {
		defer s.TriggerRuntimeCleanupAfterTask()
		defer s.runtime.Clear(taskID)
		defer func() {
			if recovered := recover(); recovered != nil {
				payload := map[string]any{"message": i18n.Text("探测执行器异常退出", "probe runner panic"), "recoverable": false}
				if value, ok := recovered.(error); ok {
					payload["error"] = value.Error()
				} else {
					payload["error"] = recovered
				}
				_ = s.PublishProbeEvent(context.Background(), ProbeEvent{Event: "probe.failed", TaskID: taskID, Payload: payload})
			}
		}()
		if runner == nil {
			payload := map[string]any{"message": i18n.Text("缺少探测执行器", "probe runner is required"), "recoverable": false}
			_ = s.PublishProbeEvent(context.Background(), ProbeEvent{Event: "probe.failed", TaskID: taskID, Payload: payload})
			return
		}
		if _, err := runner(ctx); err != nil {
			payload := map[string]any{"message": err.Error(), "recoverable": false}
			_ = s.PublishProbeEvent(context.Background(), ProbeEvent{Event: "probe.failed", TaskID: taskID, Payload: payload})
		}
	}()
	return NewCommandResult("PROBE_ACCEPTED", map[string]any{
		"accepted":        true,
		"export_path":     "",
		"source_statuses": []contracts.SourceStatus{},
		"task_id":         taskID,
	}, i18n.Text("测速任务已接收", "probe task accepted"), true, stringPtr(taskID), nil)
}

type ProbeTaskError struct {
	Code    string
	Message string
}

func NewProbeTaskError(code, message string) error {
	return &ProbeTaskError{Code: code, Message: message}
}

func (err *ProbeTaskError) Error() string {
	if err == nil {
		return ""
	}
	return err.Message
}

func (s *Service) taskAttachment() taskstate.TaskAttachment {
	state := s.runtime.State()
	return taskstate.TaskAttachment{CurrentTaskID: state.CurrentTaskID, PauseRequested: state.PauseRequested, PausedTaskID: state.PausedTaskID}
}

func (s *Service) taskStoreSnapshot(taskID string) (TaskSnapshot, bool, error) {
	s.mu.RLock()
	store := s.taskStore
	s.mu.RUnlock()
	if store == nil {
		return TaskSnapshot{}, false, nil
	}
	return store.LoadSnapshot(taskID, s.taskAttachment())
}

func (s *Service) writeTaskSnapshot(snapshot TaskSnapshot) error {
	s.mu.RLock()
	store := s.taskStore
	s.mu.RUnlock()
	if store == nil {
		return nil
	}
	return store.WriteSnapshot(snapshot, s.taskAttachment())
}

// taskSnapshotWriteInterval bounds how often repeated progress events rewrite
// the snapshot file; each write is a full-file write plus fsync.
const taskSnapshotWriteInterval = time.Second

func isCoalescableTaskEvent(event string) bool {
	switch event {
	case "probe.progress", "probe.speed", "probe.mcis.progress", "probe.edge_rejected":
		return true
	default:
		return false
	}
}

func (s *Service) recordTaskEvent(taskID, event string, payload map[string]any) error {
	current, _, err := s.taskStoreSnapshot(taskID)
	if err != nil {
		return err
	}
	next := MergeTaskSnapshots(current, TaskSnapshotFromEvent(taskID, event, payload, s.now()))
	if isSharedProbeTerminalEvent(event) {
		defer s.forgetTaskSnapshotWrite(taskID)
	}
	if isCoalescableTaskEvent(event) && !s.claimTaskSnapshotWrite(taskID) {
		return s.cacheTaskSnapshot(next)
	}
	return s.writeTaskSnapshot(next)
}

// claimTaskSnapshotWrite reports whether this event may rewrite the snapshot
// file now, and records the write time for the coalescing window.
func (s *Service) claimTaskSnapshotWrite(taskID string) bool {
	now := s.now()
	s.snapshotWriteMu.Lock()
	defer s.snapshotWriteMu.Unlock()
	if last, ok := s.snapshotWriteAt[taskID]; ok && now.Sub(last) < taskSnapshotWriteInterval {
		return false
	}
	s.snapshotWriteAt[taskID] = now
	return true
}

func (s *Service) forgetTaskSnapshotWrite(taskID string) {
	s.snapshotWriteMu.Lock()
	delete(s.snapshotWriteAt, taskID)
	s.snapshotWriteMu.Unlock()
}

func (s *Service) clearTaskSnapshotWrites() {
	s.snapshotWriteMu.Lock()
	s.snapshotWriteAt = make(map[string]time.Time)
	s.snapshotWriteMu.Unlock()
}

func (s *Service) cacheTaskSnapshot(snapshot TaskSnapshot) error {
	s.mu.RLock()
	store := s.taskStore
	s.mu.RUnlock()
	if store == nil {
		return nil
	}
	store.CacheSnapshot(snapshot, s.taskAttachment())
	return nil
}

func (s *Service) RecordProbeEvent(taskID, event string, payload map[string]any) error {
	return s.recordTaskEvent(taskID, event, payload)
}

func (s *Service) LoadTaskSnapshot(taskID string) (TaskSnapshot, bool, error) {
	return s.taskStoreSnapshot(taskID)
}

func (s *Service) WriteTaskSnapshot(snapshot TaskSnapshot) error {
	return s.writeTaskSnapshot(snapshot)
}

func (s *Service) WriteTaskResults(taskID string, rows []contracts.ProbeResultRow) error {
	s.mu.RLock()
	store := s.taskStore
	s.mu.RUnlock()
	if store == nil {
		return nil
	}
	return store.WriteResults(taskID, rows)
}

func (s *Service) now() time.Time {
	s.mu.RLock()
	clock := s.options.Clock
	s.mu.RUnlock()
	if clock == nil {
		return time.Now()
	}
	return clock()
}

func (s *Service) PauseProbe(request ProbeControlRequest) CommandResult {
	transition := s.runtime.Pause(strings.TrimSpace(request.TaskID))
	taskID := transition.TaskID
	if transition.Unavailable {
		return NewCommandResult("PROBE_PAUSE_UNAVAILABLE", nil, i18n.Text("没有可暂停的测速任务", "no pausable probe task is running"), false, stringPtr(taskID), nil)
	}
	payload := map[string]any{"reason": i18n.Text("暂停请求", "Pause requested"), "recoverable": true}
	_ = s.PublishProbeEvent(context.Background(), ProbeEvent{Event: "probe.cooling", TaskID: taskID, Payload: payload})
	return NewCommandResult("PROBE_PAUSE_REQUESTED", nil, i18n.Text("已请求暂停测速", "probe pause requested"), true, stringPtr(taskID), nil)
}

func (s *Service) CancelProbe(request ProbeControlRequest) CommandResult {
	transition := s.runtime.Cancel(strings.TrimSpace(request.TaskID))
	taskID := transition.TaskID
	if transition.Unavailable {
		state := s.runtime.State()
		if state.CurrentTaskID == "" && taskID != "" && s.runtime.QueueCancel(taskID) {
			s.publishProbeCancelled(taskID, "", "")
			return NewCommandResult("PROBE_CANCEL_REQUESTED", nil, i18n.Text("已排队等待终止测速", "probe cancel queued"), true, stringPtr(taskID), nil)
		}
		return NewCommandResult("PROBE_CANCEL_UNAVAILABLE", nil, i18n.Text("没有可终止的测速任务", "no cancellable probe task is running"), false, stringPtr(taskID), nil)
	}
	payload := map[string]any{"reason": i18n.Text("取消请求", "Stop requested"), "recoverable": false}
	_ = s.PublishProbeEvent(context.Background(), ProbeEvent{Event: "probe.cooling", TaskID: taskID, Payload: payload})
	if transition.WasPaused {
		s.mu.RLock()
		timeout := s.options.CancelTimeout
		s.mu.RUnlock()
		if !s.runtime.WaitStopped(taskID, timeout) {
			return NewCommandResult("PROBE_CANCEL_PENDING", nil, i18n.Text("测速终止正在处理中", "probe cancellation is pending"), false, stringPtr(taskID), nil)
		}
	}
	return NewCommandResult("PROBE_CANCEL_REQUESTED", nil, i18n.Text("已请求终止测速", "probe cancellation requested"), true, stringPtr(taskID), nil)
}

func (s *Service) ResumeProbe(request ProbeControlRequest) CommandResult {
	transition := s.runtime.Resume(strings.TrimSpace(request.TaskID))
	taskID := transition.TaskID
	if transition.Unavailable {
		return NewCommandResult("PROBE_RESUME_UNAVAILABLE", nil, i18n.Text("没有可恢复的暂停任务", "no paused probe task is available"), false, stringPtr(taskID), nil)
	}
	snapshot, ok, _ := s.taskStoreSnapshot(taskID)
	if !ok || strings.TrimSpace(snapshot.TaskID) == "" {
		snapshot = taskstate.BuildAcceptedTaskSnapshot(taskID, s.now())
	}
	snapshot.Status = "running"
	snapshot.RuntimeAttached = true
	snapshot.ResumeCapable = false
	snapshot.SessionState = "active_runtime"
	if strings.TrimSpace(snapshot.CurrentStage) == "" || snapshot.CurrentStage == "cooling" {
		if snapshot.Progress != nil && strings.TrimSpace(snapshot.Progress.Stage) != "" {
			snapshot.CurrentStage = strings.TrimSpace(snapshot.Progress.Stage)
		} else {
			snapshot.CurrentStage = "stage1_tcp"
		}
	}
	_ = s.writeTaskSnapshot(snapshot)
	payload := map[string]any{"message": i18n.Text("测速任务已恢复。", "Probe task resumed."), "current_stage": snapshot.CurrentStage, "stage": snapshot.CurrentStage}
	_ = s.PublishProbeEvent(context.Background(), ProbeEvent{Event: "probe.resumed", TaskID: taskID, Payload: payload})
	return NewCommandResult("PROBE_RESUME_REQUESTED", nil, i18n.Text("已请求恢复测速", "probe resume requested"), true, stringPtr(taskID), nil)
}

func (s *Service) GetTask(request TaskQueryRequest) CommandResult {
	taskID := strings.TrimSpace(request.TaskID)
	if taskID == "" {
		state := s.runtime.State()
		if state.CurrentTaskID != "" {
			taskID = state.CurrentTaskID
		} else {
			taskID = state.PausedTaskID
		}
	}
	snapshot, ok, err := s.taskStoreSnapshot(taskID)
	if err != nil {
		return NewCommandResult("TASK_SNAPSHOT_LOAD_FAILED", nil, err.Error(), false, stringPtr(taskID), nil)
	}
	if !ok {
		return NewCommandResult("TASK_NOT_FOUND", nil, i18n.Text("未找到任务", "task not found"), false, stringPtr(taskID), nil)
	}
	return NewCommandResult("TASK_SNAPSHOT", snapshot, i18n.Text("已读取任务快照", "task snapshot loaded"), true, stringPtr(taskID), nil)
}

func (s *Service) ListTasks(request TaskQueryRequest) CommandResult {
	limit := request.Limit
	if limit < 1 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	s.mu.RLock()
	store := s.taskStore
	s.mu.RUnlock()
	if store == nil {
		return NewCommandResult("TASK_SNAPSHOT_LIST", map[string]any{"count": 0, "items": []TaskSnapshot{}}, i18n.Text("已读取任务历史", "task history loaded"), true, nil, nil)
	}
	candidates, err := store.ListSnapshots(limit)
	if err != nil {
		return NewCommandResult("TASK_SNAPSHOT_LIST_FAILED", nil, err.Error(), false, nil, nil)
	}
	items := make([]TaskSnapshot, 0, len(candidates))
	for _, candidate := range candidates {
		snapshot, ok, err := store.LoadSnapshot(candidate.TaskID, s.taskAttachment())
		if err != nil {
			return NewCommandResult("TASK_SNAPSHOT_LIST_FAILED", nil, err.Error(), false, nil, nil)
		}
		if ok {
			items = append(items, snapshot)
		}
	}
	taskstate.SortTaskSnapshotsLatestFirst(items)
	if len(items) > limit {
		items = items[:limit]
	}
	return NewCommandResult("TASK_SNAPSHOT_LIST", map[string]any{"count": len(items), "items": items}, i18n.Text("已读取任务历史", "task history loaded"), true, nil, nil)
}

func (s *Service) ListTaskResults(taskID string) ([]contracts.ProbeResultRow, error) {
	s.mu.RLock()
	store := s.taskStore
	s.mu.RUnlock()
	if store == nil {
		return nil, nil
	}
	return store.LoadResults(taskID)
}

func (s *Service) QueryTaskResults(request contracts.TaskResultsRequest) (contracts.TaskResultsPage, error) {
	request.TaskID = strings.TrimSpace(request.TaskID)
	s.mu.RLock()
	store := s.taskStore
	s.mu.RUnlock()
	if store != nil && request.TaskID != "" && request.TaskID != "result-file" {
		page, err := store.QueryResults(request.TaskID, request)
		if err != nil {
			return contracts.TaskResultsPage{}, err
		}
		if page.Found {
			page.SourceKind = "empty_persisted"
			if page.SourceCount > 0 {
				page.SourceKind = "persisted"
			}
			page.SourcePath = store.ResultsPath(request.TaskID)
			return page, nil
		}
	}
	var firstErr error
	for _, path := range s.taskResultCandidatePaths(request) {
		page, err := probe.QueryProbeResultRowsFromCSV(path, request)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		return page, nil
	}
	return contracts.TaskResultsPage{}, firstErr
}

func (s *Service) taskResultCandidatePaths(request contracts.TaskResultsRequest) []string {
	paths := make([]string, 0, 2)
	appendPath := func(path string, resolveRelative bool) {
		path = strings.TrimSpace(path)
		if path == "" || strings.HasPrefix(path, "content://") {
			return
		}
		if resolveRelative && !filepath.IsAbs(path) {
			path = filepath.Join(s.StorageLayout().ExportsRoot(), path)
		}
		for _, existing := range paths {
			if filepath.Clean(existing) == filepath.Clean(path) {
				return
			}
		}
		paths = append(paths, path)
	}
	taskID := strings.TrimSpace(request.TaskID)
	if taskID == "" || taskID == "result-file" {
		appendPath(request.Path, true)
		return paths
	}
	snapshot, ok, err := s.LoadTaskSnapshot(taskID)
	if err == nil && ok && snapshot.ExportRecord != nil {
		appendPath(snapshot.ExportRecord.SourcePath, false)
		targetDir := strings.TrimSpace(snapshot.ExportRecord.TargetDir)
		fileName := strings.TrimSpace(snapshot.ExportRecord.FileName)
		if targetDir != "" && fileName != "" && !strings.HasPrefix(targetDir, "content://") {
			appendPath(filepath.Join(targetDir, fileName), false)
		}
	}
	return paths
}

func (s *Service) InvokeTaskResults(payloadJSON string) CommandResult {
	payload, err := decodeCommandObject(payloadJSON)
	if err != nil {
		return NewCommandResult("RESULT_FILE_PAYLOAD_INVALID", nil, err.Error(), false, nil, nil)
	}
	taskID := strings.TrimSpace(stringValue(firstNonNil(payload["task_id"], payload["taskId"]), ""))
	request := contracts.TaskResultsRequest{
		TaskID:   taskID,
		Path:     strings.TrimSpace(stringValue(firstNonNil(payload["path"], payload["source_path"], payload["sourcePath"], payload["target_path"], payload["targetPath"], payload["export_path"], payload["exportPath"]), "")),
		SortBy:   strings.TrimSpace(stringValue(firstNonNil(payload["sort_by"], payload["sortBy"]), "")),
		Order:    strings.TrimSpace(stringValue(payload["order"], "asc")),
		Filter:   strings.TrimSpace(stringValue(payload["filter"], "all")),
		IPFilter: strings.TrimSpace(stringValue(firstNonNil(payload["ip_filter"], payload["ipFilter"]), "all")),
		Limit:    intValue(firstNonNil(payload["limit"], payload["page_size"], payload["pageSize"]), 0),
		Offset:   intValue(payload["offset"], 0),
	}
	page, err := s.QueryTaskResults(request)
	if err != nil {
		return NewCommandResult("RESULT_FILE_UNAVAILABLE", nil, err.Error(), false, stringPtr(taskID), nil)
	}
	return NewCommandResult("RESULT_FILE_LISTED", map[string]any{
		"count":       page.Count,
		"results":     page.Results,
		"source_kind": page.SourceKind,
		"source_path": page.SourcePath,
		"total_count": page.TotalCount,
	}, i18n.Text("已从结果文件读取当前结果。", "Loaded current results from result file."), true, stringPtr(taskID), nil)
}

func (s *Service) PersistProbeResults(taskID string, rows []probecore.ProbeRow) error {
	s.mu.RLock()
	store := s.taskStore
	s.mu.RUnlock()
	if store == nil {
		return nil
	}
	return store.WriteResults(taskID, probe.ProbeRowsToResultRows(rows))
}

func (s *Service) PersistCancelledProbe(taskID string, result contracts.ProbeRunResult) error {
	if err := s.PersistProbeResults(taskID, result.Results); err != nil {
		return err
	}
	exported := 0
	if strings.TrimSpace(result.OutputFile) != "" && len(result.Results) > 0 {
		exported = len(result.Results)
	}
	payload := map[string]any{
		"completed_at":        s.now().Format(time.RFC3339),
		"current_stage":       result.FailureStage,
		"exported":            exported,
		"failed":              result.Summary.Failed,
		"failure_summary":     map[string]any{},
		"has_partial_results": len(result.Results) > 0,
		"passed":              result.Summary.Passed,
		"processed":           result.Summary.Processed,
		"result_count":        len(result.Results),
		"skipped":             result.Summary.Skipped,
		"started_at":          result.StartedAt,
		"target_path":         result.OutputFile,
		"task_context":        structToMap(result.TaskContext),
		"total":               result.Summary.Total,
	}
	snapshot := MergeTaskSnapshots(TaskSnapshot{}, TaskSnapshotFromEvent(taskID, "probe.cancelled", payload, s.now()))
	return s.writeTaskSnapshot(snapshot)
}

func (s *Service) PersistCompletedProbe(taskID string, result contracts.ProbeRunResult) error {
	if err := s.PersistProbeResults(taskID, result.Results); err != nil {
		return err
	}
	payload := map[string]any{
		"completed_at":    s.now().Format(time.RFC3339),
		"current_stage":   "completed",
		"exported":        len(result.Results),
		"failed":          result.Summary.Failed,
		"failure_summary": map[string]any{},
		"passed":          result.Summary.Passed,
		"processed":       result.Summary.Processed,
		"result_count":    len(result.Results),
		"skipped":         result.Summary.Skipped,
		"started_at":      result.StartedAt,
		"target_path":     result.OutputFile,
		"task_context":    structToMap(result.TaskContext),
		"total":           result.Summary.Total,
	}
	snapshot := MergeTaskSnapshots(TaskSnapshot{}, TaskSnapshotFromEvent(taskID, "probe.completed", payload, s.now()))
	return s.writeTaskSnapshot(snapshot)
}

func structToMap(value any) map[string]any {
	raw, err := json.Marshal(value)
	if err != nil {
		return nil
	}
	var result map[string]any
	if err := json.Unmarshal(raw, &result); err != nil {
		return nil
	}
	return result
}

func stringPtr(value string) *string {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	return &value
}

func decodeProbeControlRequest(raw []byte) (ProbeControlRequest, error) {
	var request ProbeControlRequest
	if len(raw) == 0 {
		raw = []byte("{}")
	}
	if err := json.Unmarshal(raw, &request); err != nil {
		return ProbeControlRequest{}, err
	}
	return request, nil
}
