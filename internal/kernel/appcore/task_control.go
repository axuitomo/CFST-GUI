package appcore

import (
	"context"
	"path/filepath"
	"strings"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/contracts"
	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/probe"
	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/taskstate"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
)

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
