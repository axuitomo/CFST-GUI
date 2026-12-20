package appcore

import (
	"context"
	"strings"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/notify"
	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/scheduler"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/probecore"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
)

type CanaryOpsHooks struct {
	RunLevel1Trace func(ctx context.Context, snapshot map[string]any, ips []string) (map[string]bool, error)
	RunLevel2Probe func(ctx context.Context, snapshot map[string]any, ips []string, minSpeedMBs float64) (map[string]bool, map[string]bool, error)
}

func (s *Service) CanaryOpsConfig(snapshot map[string]any) CanaryOpsConfig {
	return scheduler.CanaryOpsConfigFromSnapshot(snapshot, s.schedulerDefaults())
}

func (s *Service) NextCanaryRunFromStatus(now time.Time, status SchedulerStatus, cfg CanaryOpsConfig) CanarySchedulePlan {
	return scheduler.ComputeCanarySchedule(now, status, cfg)
}

func (s *Service) sendCanaryFailureAlert(ctx context.Context, snapshot map[string]any, taskID, message string) []string {
	input := notify.TaskFailureNotificationInput{
		CreatedAt: s.now(),
		Message:   message,
		Stage:     "canary_level3_replenish",
		TaskID:    taskID,
	}
	s.mu.RLock()
	client, baseURL := s.options.HTTPClient, s.options.TelegramAPIBaseURL
	s.mu.RUnlock()

	var warnings []string
	if err := notify.SendTelegramTaskFailureNotification(ctx, snapshot, input, client, baseURL); err != nil {
		warnings = append(warnings, i18n.Text("Telegram 失败告警发送失败：", "Telegram failure alert failed: ")+err.Error())
	}
	if err := notify.SendWebhookTaskFailureNotification(ctx, snapshot, input, client); err != nil {
		warnings = append(warnings, i18n.Text("Webhook 失败告警发送失败：", "Webhook failure alert failed: ")+err.Error())
	}
	if err := notify.SendEmailTaskFailureNotification(ctx, snapshot, input); err != nil {
		warnings = append(warnings, i18n.Text("邮件失败告警发送失败：", "Email failure alert failed: ")+err.Error())
	}
	return notify.DedupeStrings(warnings)
}

func effectiveForcedCooldownMinutes(configured int) int {
	if configured > 0 {
		return configured
	}
	return probecore.DefaultCanaryCooldownMinutes
}

func markCanaryLevelOwnLastRun(status *SchedulerStatus, level string, now time.Time) {
	ts := now.Format(time.RFC3339)
	switch level {
	case scheduler.CanaryLevel1:
		status.Level1LastRunAt = ts
	case scheduler.CanaryLevel2:
		status.Level2LastRunAt = ts
	case scheduler.CanaryLevel3:
		status.Level3LastRunAt = ts
	}
}

func markCanaryLevelLastRun(status *SchedulerStatus, level string, cfg CanaryOpsConfig, now time.Time) {
	markCanaryLevelOwnLastRun(status, level, now)
	ts := now.Format(time.RFC3339)
	switch level {
	case scheduler.CanaryLevel2:
		if cfg.Level1IntervalMinutes > 0 {
			status.Level1LastRunAt = ts
		}
	case scheduler.CanaryLevel3:
		if cfg.Level1IntervalMinutes > 0 {
			status.Level1LastRunAt = ts
		}
		if cfg.Level2IntervalMinutes > 0 || len(cfg.Level2DailyTimes) > 0 {
			status.Level2LastRunAt = ts
		}
	}
}

func (s *Service) effectiveRearmCanaryConfig(configSource string, fallback CanaryOpsConfig) CanaryOpsConfig {
	source := strings.ToLower(strings.TrimSpace(configSource))
	if source == "payload" || source == "provided" || source == "request" {
		return fallback
	}
	selection, err := s.SelectSchedulerConfig(configSource, nil)
	if err != nil || len(selection.Snapshot) == 0 {
		return fallback
	}
	return s.CanaryOpsConfig(selection.Snapshot)
}

func (s *Service) commitCanarySchedulerStatus(runStatus SchedulerStatus, configSource string, fallbackCfg CanaryOpsConfig, now time.Time, rearm bool) SchedulerStatus {
	effectiveCfg := fallbackCfg
	if rearm {
		effectiveCfg = s.effectiveRearmCanaryConfig(configSource, fallbackCfg)
	}
	updated, err := s.UpdateSchedulerStatus(func(disk *SchedulerStatus) error {
		disk.LastRunAt = runStatus.LastRunAt
		disk.LastRunLevel = runStatus.LastRunLevel
		disk.LastTaskID = runStatus.LastTaskID
		disk.LastProbeStatus = runStatus.LastProbeStatus
		disk.LastDNSStatus = runStatus.LastDNSStatus
		disk.LastGitHubStatus = runStatus.LastGitHubStatus
		disk.LastMessage = runStatus.LastMessage
		disk.WorkflowStage = runStatus.WorkflowStage
		disk.LastSourceProfileAction = runStatus.LastSourceProfileAction
		disk.UploadInputCount = runStatus.UploadInputCount
		disk.UploadFilteredCount = runStatus.UploadFilteredCount
		disk.CloudflareUploadCount = runStatus.CloudflareUploadCount
		disk.GitHubUploadCount = runStatus.GitHubUploadCount
		disk.DNSProviders = runStatus.DNSProviders
		disk.UploadNotification = runStatus.UploadNotification
		if runStatus.Level1LastRunAt != "" {
			disk.Level1LastRunAt = runStatus.Level1LastRunAt
		}
		if runStatus.Level2LastRunAt != "" {
			disk.Level2LastRunAt = runStatus.Level2LastRunAt
		}
		if runStatus.Level3LastRunAt != "" {
			disk.Level3LastRunAt = runStatus.Level3LastRunAt
		}
		disk.CooldownUntil = runStatus.CooldownUntil
		disk.Level1FailCounts = runStatus.Level1FailCounts
		disk.LastInspectedCount = runStatus.LastInspectedCount
		disk.LastPrunedCount = runStatus.LastPrunedCount
		disk.LastWakeupTriggered = runStatus.LastWakeupTriggered
		disk.LastAlertAt = runStatus.LastAlertAt
		disk.LastAlertMessage = runStatus.LastAlertMessage
		if rearm {
			disk.Enabled = effectiveCfg.Enabled
			disk.ConfigSource = effectiveCfg.ConfigSource
			if !effectiveCfg.Enabled {
				disk.NextRunAt = ""
				disk.NextRunLevel = ""
				disk.Level1NextRunAt = ""
				disk.Level2NextRunAt = ""
				disk.Level3NextRunAt = ""
			} else {
				rearmCanarySchedulerStatus(disk, effectiveCfg, now)
				if disk.NextRunAt == "" {
					disk.Enabled = false
				}
			}
		} else {
			if strings.TrimSpace(disk.ConfigSource) == "" {
				disk.ConfigSource = runStatus.ConfigSource
			}
			if !scheduler.SchedulerStageActive(disk.WorkflowStage) {
				disk.Enabled = effectiveCfg.Enabled
			}
		}
		return nil
	})
	if err != nil {
		if rearm {
			runStatus.Enabled = effectiveCfg.Enabled
			rearmCanarySchedulerStatus(&runStatus, effectiveCfg, now)
		}
		return runStatus
	}
	return updated
}

func rearmCanarySchedulerStatus(status *SchedulerStatus, cfg CanaryOpsConfig, now time.Time) {
	plan := scheduler.ComputeCanarySchedule(now, *status, cfg)
	if plan.NextRunAt.IsZero() {
		status.NextRunAt = ""
		status.NextRunLevel = ""
	} else {
		status.NextRunAt = plan.NextRunAt.Format(time.RFC3339)
		status.NextRunLevel = plan.NextRunLevel
	}
	status.Level1NextRunAt = formatOptionalRFC3339(plan.Level1NextRunAt)
	status.Level2NextRunAt = formatOptionalRFC3339(plan.Level2NextRunAt)
	status.Level3NextRunAt = formatOptionalRFC3339(plan.Level3NextRunAt)
}

func formatOptionalRFC3339(ts time.Time) string {
	if ts.IsZero() {
		return ""
	}
	return ts.Format(time.RFC3339)
}

func canaryLevelLabel(level string) string {
	switch level {
	case scheduler.CanaryLevel1:
		return i18n.Text("1 级（轻量边缘巡检）", "Level 1 (Light Edge Check)")
	case scheduler.CanaryLevel2:
		return i18n.Text("2 级（线上 IP 完整测速）", "Level 2 (Full Live IP Probe)")
	default:
		return i18n.Text("3 级（全量补货）", "Level 3 (Full Replenish)")
	}
}

func cloneCanaryFailCounts(source map[string]int) map[string]int {
	if len(source) == 0 {
		return map[string]int{}
	}
	cloned := make(map[string]int, len(source))
	for k, v := range source {
		if v > 0 {
			cloned[k] = v
		}
	}
	return cloned
}
