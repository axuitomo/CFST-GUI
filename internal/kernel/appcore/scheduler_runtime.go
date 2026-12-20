package appcore

import (
	"strings"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/notify"
	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/scheduler"
)

func (s *Service) schedulerDefaults() SchedulerConfig {
	s.mu.RLock()
	defaults := s.options.SchedulerDefaults
	s.mu.RUnlock()
	if !defaults.Enabled && defaults.IntervalMinutes == 0 && len(defaults.DailyTimes) == 0 &&
		!defaults.AutoDNSPush && !defaults.AutoGitHubExport && !defaults.SkipIfActive &&
		strings.TrimSpace(defaults.ConfigSource) == "" && strings.TrimSpace(defaults.PostRunSourceProfileAction) == "" {
		defaults.AutoDNSPush = true
		defaults.AutoGitHubExport = true
		defaults.SkipIfActive = true
	}
	if strings.TrimSpace(defaults.ConfigSource) == "" {
		defaults.ConfigSource = "saved"
	}
	if strings.TrimSpace(defaults.PostRunSourceProfileAction) == "" {
		defaults.PostRunSourceProfileAction = SchedulerSourceProfileActionUpdate
	}
	return defaults
}

func (s *Service) hasActiveProbeRuntimeUnlocked() bool {
	if s.canaryProbeTaskID != "" {
		return true
	}
	if s.runtime == nil {
		return false
	}
	state := s.runtime.State()
	return strings.TrimSpace(state.CurrentTaskID) != "" || strings.TrimSpace(state.PausedTaskID) != ""
}

func (s *Service) hasActiveProbeRuntime() bool {
	s.probeInitMu.Lock()
	defer s.probeInitMu.Unlock()
	return s.hasActiveProbeRuntimeUnlocked()
}

func schedulerDNSStatus(result CommandResult) string {
	if result.Code == "DNS_PUSH_PARTIAL" {
		return notify.UploadNotificationStatusPartial
	}
	if result.Code == "DNS_PUSH_HALF_SUCCESS" {
		return notify.UploadNotificationStatusHalfSuccess
	}
	if result.OK {
		return "completed"
	}
	if result.Code == "DNS_INPUT_EMPTY" {
		return "skipped"
	}
	return "failed"
}

func schedulerDownstreamStatus(enabled bool) string {
	if enabled {
		return "failed"
	}
	return "skipped"
}

// schedulerAbortedStatus 是探测被终止时的下游状态：启用的渠道没有机会执行，一律按熔断/终止上报。
func schedulerAbortedStatus(enabled bool) string {
	if enabled {
		return notify.UploadNotificationStatusAborted
	}
	return notify.UploadNotificationStatusSkipped
}

func schedulerCompletionMessage(dnsStatus, githubStatus string, cfg SchedulerConfig) string {
	if !cfg.AutoDNSPush {
		dnsStatus = ""
	}
	if !cfg.AutoGitHubExport {
		githubStatus = ""
	}
	return scheduler.SchedulerCompletionMessage("", dnsStatus, githubStatus)
}

func clearSchedulerProgress(status *SchedulerStatus) {
	status.UploadInputCount = 0
	status.UploadFilteredCount = 0
	status.CloudflareUploadCount = 0
	status.GitHubUploadCount = 0
	status.DNSProviders = nil
	status.UploadNotification = nil
}

func parseSchedulerTimestamp(raw string) time.Time {
	parsed, _ := time.Parse(time.RFC3339, strings.TrimSpace(raw))
	return parsed
}
