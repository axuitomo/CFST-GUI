package appcore

import (
	"context"
	"fmt"
	"strings"

	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/contracts"
	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/taskstate"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
)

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
