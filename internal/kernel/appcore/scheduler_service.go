package appcore

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/scheduler"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
)

type SchedulerRunRequest struct {
	Config       map[string]any `json:"config"`
	ConfigSource string         `json:"config_source"`
	Level        string         `json:"level,omitempty"`
	TaskID       string         `json:"task_id"`
}

func (s *Service) invokeSchedulerStatus(payloadJSON string) CommandResult {
	if _, err := decodeCommandObject(payloadJSON); err != nil {
		return NewCommandResult("COMMAND_PAYLOAD_INVALID", nil, err.Error(), false, nil, nil)
	}
	status, err := s.CurrentSchedulerStatus()
	if err != nil {
		return NewCommandResult("SCHEDULER_STATUS_READ_FAILED", nil, err.Error(), false, nil, nil)
	}
	return NewCommandResult("SCHEDULER_STATUS_READY", status, i18n.Text("定时任务状态已读取。", "Scheduler status loaded."), true, nil, nil)
}

func (s *Service) invokeSchedulerRefresh(payloadJSON string) CommandResult {
	payload, err := decodeCommandObject(payloadJSON)
	if err != nil {
		return NewCommandResult("SCHEDULER_REFRESH_FAILED", nil, err.Error(), false, nil, nil)
	}
	snapshot := mapValue(firstNonNil(payload["config"], payload["config_snapshot"], payload["configSnapshot"]))
	if len(snapshot) == 0 {
		loaded, loadErr := s.LoadConfig()
		if loadErr != nil {
			return NewCommandResult("SCHEDULER_REFRESH_FAILED", nil, loadErr.Error(), false, nil, nil)
		}
		snapshot = loaded.Snapshot
	} else {
		snapshot = s.sanitizeConfig(snapshot)
	}
	status, err := s.RefreshSchedulerStatus(snapshot)
	if err != nil {
		return NewCommandResult("SCHEDULER_REFRESH_FAILED", nil, err.Error(), false, nil, nil)
	}
	return NewCommandResult("SCHEDULER_REFRESH_OK", status, i18n.Text("定时任务已刷新。", "Scheduler refreshed."), true, nil, nil)
}

func (s *Service) invokeSchedulerRun(payloadJSON string) CommandResult {
	request, err := decodeCommandPayload[SchedulerRunRequest](payloadJSON)
	if err != nil {
		return NewCommandResult("SCHEDULER_RUN_INVALID", nil, err.Error(), false, nil, nil)
	}
	return s.RunScheduledProbe(context.Background(), request)
}

func (s *Service) CurrentSchedulerStatus() (SchedulerStatus, error) {
	status, existed, err := s.LoadSchedulerStatus()
	if err != nil {
		return SchedulerStatus{}, err
	}
	if !existed {
		status.ConfigSource = s.schedulerDefaults().ConfigSource
		status.LastMessage = i18n.Text("定时任务未启用。", "Scheduled task is disabled.")
	}
	return status, nil
}

func (s *Service) RefreshSchedulerStatus(snapshot map[string]any) (SchedulerStatus, error) {
	cfg := s.CanaryOpsConfig(snapshot)
	return s.UpdateSchedulerStatus(func(status *SchedulerStatus) error {
		activeRun := SchedulerStageActive(status.WorkflowStage)
		status.Enabled = cfg.Enabled
		status.ConfigSource = cfg.ConfigSource
		if !cfg.Enabled {
			status.NextRunAt = ""
			status.NextRunLevel = ""
			status.Level1NextRunAt = ""
			status.Level2NextRunAt = ""
			status.Level3NextRunAt = ""
			if !activeRun {
				status.LastMessage = i18n.Text("金丝雀运维未启用。", "Canary ops is disabled.")
			}
			return nil
		}
		plan := ComputeCanarySchedule(s.now(), *status, cfg)
		status.Level1NextRunAt = formatOptionalRFC3339(plan.Level1NextRunAt)
		status.Level2NextRunAt = formatOptionalRFC3339(plan.Level2NextRunAt)
		status.Level3NextRunAt = formatOptionalRFC3339(plan.Level3NextRunAt)
		if plan.NextRunAt.IsZero() {
			status.Enabled = false
			status.NextRunAt = ""
			status.NextRunLevel = ""
			if !activeRun {
				status.LastMessage = i18n.Text("金丝雀运维已启用，但没有可用的间隔或每日时间规则。", "Canary ops is enabled, but no valid interval or daily time rule is configured.")
			}
			return nil
		}
		status.NextRunAt = plan.NextRunAt.Format(time.RFC3339)
		status.NextRunLevel = plan.NextRunLevel
		if !activeRun {
			status.LastMessage = i18n.Text("金丝雀运维已启用。", "Canary ops is enabled.")
		}
		return nil
	})
}

func (s *Service) SchedulerConfig(snapshot map[string]any) SchedulerConfig {
	return scheduler.SchedulerConfigFromSnapshot(snapshot, s.schedulerDefaults())
}

func (s *Service) RunScheduledProbe(ctx context.Context, request SchedulerRunRequest) CommandResult {
	if ctx == nil {
		ctx = context.Background()
	}
	s.schedulerRunMu.Lock()
	defer s.schedulerRunMu.Unlock()

	now := s.now()
	taskID := strings.TrimSpace(request.TaskID)
	if taskID == "" {
		taskID = "scheduled-" + now.Format("20060102-150405")
	}
	selection, err := s.selectSchedulerRunConfig(request)
	if err != nil {
		status, _ := s.CurrentSchedulerStatus()
		status.NextRunAt = ""
		status.NextRunLevel = ""
		status.LastRunAt = now.Format(time.RFC3339)
		status.LastTaskID = taskID
		status.LastProbeStatus = "failed"
		status.LastDNSStatus = ""
		status.LastGitHubStatus = ""
		status.LastMessage = i18n.Textf("读取金丝雀运维配置失败：%v", "Failed to load canary ops configuration: %v", err)
		status.WorkflowStage = "load_config_failed"
		status.ConfigSource = selection.Source
		status.LastSourceProfileAction = ""
		clearSchedulerProgress(&status)
		_ = s.SaveSchedulerStatus(status)
		return NewCommandResult("SCHEDULER_RUN_FAILED", status, status.LastMessage, false, &taskID, nil)
	}
	snapshot := selection.Snapshot
	cfg := s.CanaryOpsConfig(snapshot)
	status, _ := s.CurrentSchedulerStatus()
	if !cfg.Enabled {
		status.Enabled = false
		status.NextRunAt = ""
		status.NextRunLevel = ""
		status.LastRunAt = now.Format(time.RFC3339)
		status.LastTaskID = taskID
		status.LastProbeStatus = "skipped"
		status.LastDNSStatus = "skipped"
		status.LastGitHubStatus = "skipped"
		status.LastMessage = i18n.Text("金丝雀运维未启用，本次已跳过。", "Canary ops is disabled; skipped.")
		status.WorkflowStage = "skipped"
		status.ConfigSource = selection.Source
		status.LastSourceProfileAction = ""
		clearSchedulerProgress(&status)
		status = s.commitCanarySchedulerStatus(status, selection.Source, cfg, now, true)
		return NewCommandResult("SCHEDULER_RUN_SKIPPED", status, status.LastMessage, true, &taskID, nil)
	}

	level := ResolveDueCanaryLevel(now, status, cfg, request.Level)
	if level == "" {
		status.LastMessage = i18n.Text("尚未到下次计划执行时间，本次调度唤醒已忽略。", "The next scheduled run time has not arrived; ignored this scheduler wake-up.")
		return NewCommandResult("SCHEDULER_RUN_SKIPPED", status, status.LastMessage, true, &taskID, nil)
	}
	if level == scheduler.CanaryLevel1 || level == scheduler.CanaryLevel2 {
		return s.runCanaryInspection(ctx, level, snapshot, selection.Source, cfg, status, taskID, now)
	}
	return s.runCanaryLevel3(ctx, snapshot, selection.Source, cfg, status, taskID, now, false, nil)
}

func (s *Service) selectSchedulerRunConfig(request SchedulerRunRequest) (scheduler.SchedulerConfigSelection, error) {
	source := strings.TrimSpace(request.ConfigSource)
	if source == "" {
		loaded, err := s.LoadConfig()
		if err != nil {
			return scheduler.SchedulerConfigSelection{Source: s.schedulerDefaults().ConfigSource}, err
		}
		source = s.SchedulerConfig(loaded.Snapshot).ConfigSource
	}
	return s.SelectSchedulerConfig(source, request.Config)
}

func (s *Service) SelectSchedulerConfig(source string, provided map[string]any) (scheduler.SchedulerConfigSelection, error) {
	saved, err := s.LoadConfig()
	if err != nil {
		return scheduler.SchedulerConfigSelection{Source: "saved"}, err
	}
	s.mu.RLock()
	policy := s.options.ConfigPolicy
	s.mu.RUnlock()
	switch strings.ToLower(strings.TrimSpace(source)) {
	case "payload", "provided", "request":
		if len(provided) == 0 {
			return scheduler.SchedulerConfigSelection{Source: "payload"}, errors.New(i18n.Text("需要提供定时任务配置", "scheduler payload config is required"))
		}
		return scheduler.SchedulerConfigSelection{Snapshot: sanitizeServiceConfig(provided, policy), Source: "payload"}, nil
	case "draft":
		draft, draftErr := s.LoadDraft()
		if draftErr != nil {
			return scheduler.SchedulerConfigSelection{Source: "draft"}, draftErr
		}
		if !draft.Existed {
			return scheduler.SchedulerConfigSelection{Source: "draft"}, errors.New(i18n.Text("定时任务草稿配置不存在", "scheduler draft config does not exist"))
		}
		return scheduler.SchedulerConfigSelection{Snapshot: draft.Snapshot, Source: "draft"}, nil
	case "draft_preferred":
		draft, draftErr := s.LoadDraft()
		if draftErr != nil {
			return scheduler.SchedulerConfigSelection{Source: "draft"}, draftErr
		}
		if draft.Existed && (!saved.Existed || saved.SavedAt.IsZero() || draft.SavedAt.After(saved.SavedAt)) {
			return scheduler.SchedulerConfigSelection{Snapshot: draft.Snapshot, Source: "draft"}, nil
		}
	}
	return scheduler.SchedulerConfigSelection{Snapshot: saved.Snapshot, Source: "saved"}, nil
}
