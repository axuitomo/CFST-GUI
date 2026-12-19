package scheduler

import (
	"strconv"
	"strings"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/contracts"
	configvalue "github.com/axuitomo/CFST-GUI/internal/kernel/domain/config"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/probecore"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
)

const (
	CanaryLevel1 = "level1"
	CanaryLevel2 = "level2"
	CanaryLevel3 = "level3"
)

func SchedulerStageActive(stage string) bool {
	switch strings.TrimSpace(stage) {
	case "canary_level1", "canary_level2", "probe", "post_run_source_profiles", "dns", "github":
		return true
	default:
		return false
	}
}

type SchedulerConfig struct {
	Enabled                    bool     `json:"enabled"`
	IntervalMinutes            int      `json:"interval_minutes"`
	DailyTimes                 []string `json:"daily_times"`
	AutoDNSPush                bool     `json:"auto_dns_push"`
	AutoGitHubExport           bool     `json:"auto_github_export"`
	SkipIfActive               bool     `json:"skip_if_active"`
	ConfigSource               string   `json:"config_source"`
	PostRunSourceProfileAction string   `json:"post_run_source_profile_action"`
}

type CanaryOpsConfig struct {
	Enabled                      bool     `json:"enabled"`
	ProviderIDs                  []string `json:"provider_ids"`
	Level1IntervalMinutes        int      `json:"level1_interval_minutes"`
	Level1FailThreshold          int      `json:"level1_fail_threshold"`
	Level2IntervalMinutes        int      `json:"level2_interval_minutes"`
	Level2DailyTimes             []string `json:"level2_daily_times"`
	Level2MinDownloadMBs         float64  `json:"level2_min_download_mb_s"`
	Level3IntervalMinutes        int      `json:"level3_interval_minutes"`
	Level3DailyTimes             []string `json:"level3_daily_times"`
	DisableLevel3DuringPeakHours bool     `json:"disable_level3_during_peak_hours"`
	MinKeepIPs                   int      `json:"min_keep_ips"`
	CooldownMinutes              int      `json:"cooldown_minutes"`
	AutoDNSPush                  bool     `json:"auto_dns_push"`
	AutoGitHubExport             bool     `json:"auto_github_export"`
	SkipIfActive                 bool     `json:"skip_if_active"`
	ConfigSource                 string   `json:"config_source"`
	PostRunSourceProfileAction   string   `json:"post_run_source_profile_action"`
	UTCOffsetMinutes             *int     `json:"-"`
}

func (c CanaryOpsConfig) HasAnySchedule() bool {
	return c.Level1IntervalMinutes > 0 ||
		c.Level2IntervalMinutes > 0 || len(c.Level2DailyTimes) > 0 ||
		c.Level3IntervalMinutes > 0 || len(c.Level3DailyTimes) > 0
}

func (c CanaryOpsConfig) ToSchedulerConfig() SchedulerConfig {
	return SchedulerConfig{
		Enabled:                    c.Enabled,
		IntervalMinutes:            c.Level3IntervalMinutes,
		DailyTimes:                 append([]string(nil), c.Level3DailyTimes...),
		AutoDNSPush:                c.AutoDNSPush,
		AutoGitHubExport:           c.AutoGitHubExport,
		SkipIfActive:               c.SkipIfActive,
		ConfigSource:               c.ConfigSource,
		PostRunSourceProfileAction: c.PostRunSourceProfileAction,
	}
}

type SchedulerStatus struct {
	Enabled                 bool                             `json:"enabled"`
	NextRunAt               string                           `json:"next_run_at"`
	NextRunLevel            string                           `json:"next_run_level,omitempty"`
	LastRunAt               string                           `json:"last_run_at"`
	LastRunLevel            string                           `json:"last_run_level,omitempty"`
	LastTaskID              string                           `json:"last_task_id"`
	LastProbeStatus         string                           `json:"last_probe_status"`
	LastDNSStatus           string                           `json:"last_dns_status"`
	LastGitHubStatus        string                           `json:"last_github_status"`
	LastMessage             string                           `json:"last_message"`
	WorkflowStage           string                           `json:"workflow_stage"`
	ConfigSource            string                           `json:"config_source"`
	LastSourceProfileAction string                           `json:"last_source_profile_action"`
	UploadInputCount        int                              `json:"upload_input_count"`
	UploadFilteredCount     int                              `json:"upload_filtered_count"`
	CloudflareUploadCount   int                              `json:"cloudflare_upload_count"`
	GitHubUploadCount       int                              `json:"github_upload_count"`
	DNSProviders            []contracts.UploadProviderResult `json:"dns_providers,omitempty"`
	UploadNotification      *contracts.UploadNotification    `json:"upload_notification,omitempty"`
	Level1LastRunAt         string                           `json:"level1_last_run_at,omitempty"`
	Level2LastRunAt         string                           `json:"level2_last_run_at,omitempty"`
	Level3LastRunAt         string                           `json:"level3_last_run_at,omitempty"`
	Level1NextRunAt         string                           `json:"level1_next_run_at,omitempty"`
	Level2NextRunAt         string                           `json:"level2_next_run_at,omitempty"`
	Level3NextRunAt         string                           `json:"level3_next_run_at,omitempty"`
	CooldownUntil           string                           `json:"cooldown_until,omitempty"`
	Level1FailCounts        map[string]int                   `json:"level1_fail_counts,omitempty"`
	LastInspectedCount      int                              `json:"last_inspected_count,omitempty"`
	LastPrunedCount         int                              `json:"last_pruned_count,omitempty"`
	LastWakeupTriggered     bool                             `json:"last_wakeup_triggered,omitempty"`
	LastAlertAt             string                           `json:"last_alert_at,omitempty"`
	LastAlertMessage        string                           `json:"last_alert_message,omitempty"`
}

type SchedulerConfigSelection struct {
	Snapshot map[string]any
	Source   string
}

func SchedulerConfigFromSnapshot(snapshot map[string]any, defaults SchedulerConfig) SchedulerConfig {
	rawCanary, hasCanary := snapshot["canary_ops"].(map[string]any)
	if !hasCanary {
		rawCanary, hasCanary = snapshot["canaryOps"].(map[string]any)
	}
	if hasCanary && len(rawCanary) > 0 {
		return CanaryOpsConfigFromSnapshot(snapshot, defaults).ToSchedulerConfig()
	}
	raw, _ := snapshot["scheduler"].(map[string]any)
	return SchedulerConfig{
		Enabled:                    configvalue.Bool(raw["enabled"], defaults.Enabled),
		IntervalMinutes:            max(0, configvalue.Int(configvalue.FirstNonNil(raw["interval_minutes"], raw["intervalMinutes"]), defaults.IntervalMinutes)),
		DailyTimes:                 schedulerStringSlice(configvalue.FirstNonNil(raw["daily_times"], raw["dailyTimes"]), defaults.DailyTimes),
		AutoDNSPush:                configvalue.Bool(configvalue.FirstNonNil(raw["auto_dns_push"], raw["autoDnsPush"]), defaults.AutoDNSPush),
		AutoGitHubExport:           configvalue.Bool(configvalue.FirstNonNil(raw["auto_github_export"], raw["autoGithubExport"]), defaults.AutoGitHubExport),
		SkipIfActive:               configvalue.Bool(configvalue.FirstNonNil(raw["skip_if_active"], raw["skipIfActive"]), defaults.SkipIfActive),
		ConfigSource:               schedulerString(configvalue.FirstNonNil(raw["config_source"], raw["configSource"]), defaults.ConfigSource),
		PostRunSourceProfileAction: schedulerString(configvalue.FirstNonNil(raw["post_run_source_profile_action"], raw["postRunSourceProfileAction"]), defaults.PostRunSourceProfileAction),
	}
}

func CanaryOpsConfigFromSnapshot(snapshot map[string]any, defaults SchedulerConfig) CanaryOpsConfig {
	rawCanary, hasCanary := snapshot["canary_ops"].(map[string]any)
	if !hasCanary {
		rawCanary, hasCanary = snapshot["canaryOps"].(map[string]any)
	}
	legacyFromScheduler := func() CanaryOpsConfig {
		raw, _ := snapshot["scheduler"].(map[string]any)
		legacy := SchedulerConfig{
			Enabled:                    configvalue.Bool(raw["enabled"], defaults.Enabled),
			IntervalMinutes:            max(0, configvalue.Int(configvalue.FirstNonNil(raw["interval_minutes"], raw["intervalMinutes"]), defaults.IntervalMinutes)),
			DailyTimes:                 schedulerStringSlice(configvalue.FirstNonNil(raw["daily_times"], raw["dailyTimes"]), defaults.DailyTimes),
			AutoDNSPush:                configvalue.Bool(configvalue.FirstNonNil(raw["auto_dns_push"], raw["autoDnsPush"]), defaults.AutoDNSPush),
			AutoGitHubExport:           configvalue.Bool(configvalue.FirstNonNil(raw["auto_github_export"], raw["autoGithubExport"]), defaults.AutoGitHubExport),
			SkipIfActive:               configvalue.Bool(configvalue.FirstNonNil(raw["skip_if_active"], raw["skipIfActive"]), defaults.SkipIfActive),
			ConfigSource:               schedulerString(configvalue.FirstNonNil(raw["config_source"], raw["configSource"]), defaults.ConfigSource),
			PostRunSourceProfileAction: schedulerString(configvalue.FirstNonNil(raw["post_run_source_profile_action"], raw["postRunSourceProfileAction"]), defaults.PostRunSourceProfileAction),
		}
		return CanaryOpsConfig{
			Enabled:                    legacy.Enabled,
			Level1FailThreshold:        probecore.DefaultCanaryLevel1FailThreshold,
			Level3IntervalMinutes:      legacy.IntervalMinutes,
			Level3DailyTimes:           legacy.DailyTimes,
			MinKeepIPs:                 probecore.DefaultCanaryMinKeepIPs,
			CooldownMinutes:            probecore.DefaultCanaryCooldownMinutes,
			AutoDNSPush:                legacy.AutoDNSPush,
			AutoGitHubExport:           legacy.AutoGitHubExport,
			SkipIfActive:               legacy.SkipIfActive,
			ConfigSource:               legacy.ConfigSource,
			PostRunSourceProfileAction: legacy.PostRunSourceProfileAction,
		}
	}
	if !hasCanary || len(rawCanary) == 0 {
		return legacyFromScheduler()
	}
	minSpeed := configvalue.Float(configvalue.FirstNonNil(rawCanary["level2_min_download_mb_s"], rawCanary["level2MinDownloadMBs"], rawCanary["level2MinDownloadMbs"]), 0)
	if minSpeed < 0 {
		minSpeed = 0
	}
	parsed := CanaryOpsConfig{
		Enabled:                      configvalue.Bool(rawCanary["enabled"], defaults.Enabled),
		ProviderIDs:                  schedulerStringSlice(configvalue.FirstNonNil(rawCanary["provider_ids"], rawCanary["providerIds"], rawCanary["providerIDs"]), nil),
		Level1IntervalMinutes:        max(0, configvalue.Int(configvalue.FirstNonNil(rawCanary["level1_interval_minutes"], rawCanary["level1IntervalMinutes"]), 0)),
		Level1FailThreshold:          max(1, configvalue.Int(configvalue.FirstNonNil(rawCanary["level1_fail_threshold"], rawCanary["level1FailThreshold"]), probecore.DefaultCanaryLevel1FailThreshold)),
		Level2IntervalMinutes:        max(0, configvalue.Int(configvalue.FirstNonNil(rawCanary["level2_interval_minutes"], rawCanary["level2IntervalMinutes"]), 0)),
		Level2DailyTimes:             schedulerStringSlice(configvalue.FirstNonNil(rawCanary["level2_daily_times"], rawCanary["level2DailyTimes"]), nil),
		Level2MinDownloadMBs:         minSpeed,
		Level3IntervalMinutes:        max(0, configvalue.Int(configvalue.FirstNonNil(rawCanary["level3_interval_minutes"], rawCanary["level3IntervalMinutes"]), defaults.IntervalMinutes)),
		Level3DailyTimes:             schedulerStringSlice(configvalue.FirstNonNil(rawCanary["level3_daily_times"], rawCanary["level3DailyTimes"]), defaults.DailyTimes),
		DisableLevel3DuringPeakHours: configvalue.Bool(configvalue.FirstNonNil(rawCanary["disable_level3_during_peak_hours"], rawCanary["disableLevel3DuringPeakHours"], rawCanary["peak_hours_disable_level3"], rawCanary["peakHoursDisableLevel3"]), false),
		MinKeepIPs:                   max(0, configvalue.Int(configvalue.FirstNonNil(rawCanary["min_keep_ips"], rawCanary["minKeepIps"], rawCanary["minKeepIPs"]), probecore.DefaultCanaryMinKeepIPs)),
		CooldownMinutes:              max(0, configvalue.Int(configvalue.FirstNonNil(rawCanary["cooldown_minutes"], rawCanary["cooldownMinutes"]), probecore.DefaultCanaryCooldownMinutes)),
		AutoDNSPush:                  configvalue.Bool(configvalue.FirstNonNil(rawCanary["auto_dns_push"], rawCanary["autoDnsPush"]), defaults.AutoDNSPush),
		AutoGitHubExport:             configvalue.Bool(configvalue.FirstNonNil(rawCanary["auto_github_export"], rawCanary["autoGithubExport"]), defaults.AutoGitHubExport),
		SkipIfActive:                 configvalue.Bool(configvalue.FirstNonNil(rawCanary["skip_if_active"], rawCanary["skipIfActive"]), defaults.SkipIfActive),
		ConfigSource:                 schedulerString(configvalue.FirstNonNil(rawCanary["config_source"], rawCanary["configSource"]), defaults.ConfigSource),
		PostRunSourceProfileAction:   schedulerString(configvalue.FirstNonNil(rawCanary["post_run_source_profile_action"], rawCanary["postRunSourceProfileAction"]), defaults.PostRunSourceProfileAction),
	}
	if !parsed.Enabled && !parsed.HasAnySchedule() {
		if legacy := legacyFromScheduler(); legacy.Enabled {
			parsed = legacy
		}
	}
	if rawUI, ok := snapshot["ui"].(map[string]any); ok {
		if rawOffset := configvalue.FirstNonNil(rawUI["utc_offset_minutes"], rawUI["utcOffsetMinutes"]); rawOffset != nil {
			offset := configvalue.Int(rawOffset, 480)
			if offset >= -720 && offset <= 840 {
				parsed.UTCOffsetMinutes = &offset
			}
		}
	}
	return parsed
}

func NextCanaryPeakEnd(now time.Time, cfg CanaryOpsConfig) time.Time {
	localNow := resolveCanaryScheduleNow(now, cfg)
	day := localNow
	if localNow.Hour() >= 19 {
		day = localNow.AddDate(0, 0, 1)
	}
	return time.Date(day.Year(), day.Month(), day.Day(), 1, 0, 0, 0, localNow.Location())
}

// IsCanaryPeakHours reports whether local wall clock at now falls inside
// the daily peak window (19:30 today to 01:00 tomorrow).
func IsCanaryPeakHours(now time.Time, cfg CanaryOpsConfig) bool {
	localNow := resolveCanaryScheduleNow(now, cfg)
	minutesOfDay := localNow.Hour()*60 + localNow.Minute()
	return minutesOfDay >= 19*60+30 || minutesOfDay < 1*60
}

func resolveCanaryScheduleNow(now time.Time, cfg CanaryOpsConfig) time.Time {
	if cfg.UTCOffsetMinutes == nil || *cfg.UTCOffsetMinutes == 0 {
		return now
	}
	if _, offset := now.Zone(); offset != 0 {
		return now
	}
	sign := "+"
	absMin := *cfg.UTCOffsetMinutes
	if absMin < 0 {
		sign = "-"
		absMin = -absMin
	}
	zoneName := "UTC" + sign + strconv.Itoa(absMin/60)
	if rem := absMin % 60; rem > 0 {
		zoneName += ":" + strconv.Itoa(rem)
	}
	return now.In(time.FixedZone(zoneName, (*cfg.UTCOffsetMinutes)*60))
}

type CanarySchedulePlan struct {
	NextRunAt       time.Time
	NextRunLevel    string
	Level1NextRunAt time.Time
	Level2NextRunAt time.Time
	Level3NextRunAt time.Time
}

func ComputeCanarySchedule(now time.Time, status SchedulerStatus, cfg CanaryOpsConfig) CanarySchedulePlan {
	if !cfg.Enabled {
		return CanarySchedulePlan{}
	}
	now = resolveCanaryScheduleNow(now, cfg)
	l1Last := parseTimeRFC3339(status.Level1LastRunAt)
	l2Last := parseTimeRFC3339(status.Level2LastRunAt)
	l3Last := parseTimeRFC3339(status.Level3LastRunAt)
	if l3Last.IsZero() && status.Level1LastRunAt == "" && status.Level2LastRunAt == "" && status.LastRunLevel == "" {
		// Smooth upgrade from legacy scheduler-status.json that only recorded LastRunAt.
		l3Last = parseTimeRFC3339(status.LastRunAt)
	}
	plan := CanarySchedulePlan{
		Level1NextRunAt: NextSchedulerRun(now, l1Last, SchedulerTimingConfig{
			Enabled:         cfg.Level1IntervalMinutes > 0,
			IntervalMinutes: cfg.Level1IntervalMinutes,
		}),
		Level2NextRunAt: NextSchedulerRun(now, l2Last, SchedulerTimingConfig{
			Enabled:         cfg.Level2IntervalMinutes > 0 || len(cfg.Level2DailyTimes) > 0,
			IntervalMinutes: cfg.Level2IntervalMinutes,
			DailyTimes:      cfg.Level2DailyTimes,
		}),
		Level3NextRunAt: NextSchedulerRun(now, l3Last, SchedulerTimingConfig{
			Enabled:         cfg.Level3IntervalMinutes > 0 || len(cfg.Level3DailyTimes) > 0,
			IntervalMinutes: cfg.Level3IntervalMinutes,
			DailyTimes:      cfg.Level3DailyTimes,
		}),
	}
	if cfg.DisableLevel3DuringPeakHours && !plan.Level3NextRunAt.IsZero() && IsCanaryPeakHours(plan.Level3NextRunAt, cfg) {
		plan.Level3NextRunAt = NextCanaryPeakEnd(plan.Level3NextRunAt, cfg)
	}
	candidates := []struct {
		level string
		at    time.Time
	}{
		// Prefer higher level when timestamps tie (L3 > L2 > L1).
		{CanaryLevel3, plan.Level3NextRunAt},
		{CanaryLevel2, plan.Level2NextRunAt},
		{CanaryLevel1, plan.Level1NextRunAt},
	}
	for _, candidate := range candidates {
		if candidate.at.IsZero() {
			continue
		}
		if plan.NextRunAt.IsZero() || candidate.at.Before(plan.NextRunAt) {
			plan.NextRunAt = candidate.at
			plan.NextRunLevel = candidate.level
		}
	}
	return plan
}

func ResolveDueCanaryLevel(now time.Time, status SchedulerStatus, cfg CanaryOpsConfig, requestedLevel string) string {
	switch strings.ToLower(strings.TrimSpace(requestedLevel)) {
	case CanaryLevel1, "1":
		return CanaryLevel1
	case CanaryLevel2, "2":
		return CanaryLevel2
	case CanaryLevel3, "3":
		return CanaryLevel3
	}
	l3Next := parseTimeRFC3339(status.Level3NextRunAt)
	l2Next := parseTimeRFC3339(status.Level2NextRunAt)
	l1Next := parseTimeRFC3339(status.Level1NextRunAt)
	if !l3Next.IsZero() && !l3Next.After(now) {
		return CanaryLevel3
	}
	if !l2Next.IsZero() && !l2Next.After(now) {
		return CanaryLevel2
	}
	if !l1Next.IsZero() && !l1Next.After(now) {
		return CanaryLevel1
	}
	if !l3Next.IsZero() || !l2Next.IsZero() || !l1Next.IsZero() {
		// 三级下次执行时间均已计算且都未到期：说明本次唤醒早于计划（如手动试跑后旧的定时器/WorkManager 仍在原时间触发），不应回退执行。
		return ""
	}
	switch status.NextRunLevel {
	case CanaryLevel1, CanaryLevel2, CanaryLevel3:
		return status.NextRunLevel
	}
	if cfg.Level3IntervalMinutes > 0 || len(cfg.Level3DailyTimes) > 0 {
		return CanaryLevel3
	}
	if cfg.Level2IntervalMinutes > 0 || len(cfg.Level2DailyTimes) > 0 {
		return CanaryLevel2
	}
	if cfg.Level1IntervalMinutes > 0 {
		return CanaryLevel1
	}
	return CanaryLevel3
}

func parseTimeRFC3339(raw string) time.Time {
	parsed, _ := time.Parse(time.RFC3339, strings.TrimSpace(raw))
	return parsed
}

type SchedulerTimingConfig struct {
	Enabled         bool
	IntervalMinutes int
	DailyTimes      []string
}

func NextSchedulerRun(now, lastRun time.Time, cfg SchedulerTimingConfig) time.Time {
	if !cfg.Enabled {
		return time.Time{}
	}
	var next time.Time
	if cfg.IntervalMinutes > 0 {
		interval := time.Duration(cfg.IntervalMinutes) * time.Minute
		candidate := now.Add(interval)
		if !lastRun.IsZero() {
			candidate = lastRun.Add(interval)
			for !candidate.After(now) {
				candidate = candidate.Add(interval)
			}
		}
		next = earlierSchedulerTime(next, candidate)
	}
	for _, raw := range cfg.DailyTimes {
		hour, minute, second, ok := ParseDailySchedulerTime(raw)
		if !ok {
			continue
		}
		candidate := time.Date(now.Year(), now.Month(), now.Day(), hour, minute, second, 0, now.Location())
		if !candidate.After(now) {
			candidate = candidate.Add(24 * time.Hour)
		}
		next = earlierSchedulerTime(next, candidate)
	}
	return next
}

func ParseDailySchedulerTime(raw string) (int, int, int, bool) {
	parts := strings.Split(strings.ReplaceAll(strings.TrimSpace(raw), "：", ":"), ":")
	if len(parts) < 2 || len(parts) > 3 {
		return 0, 0, 0, false
	}
	hour := parseSchedulerInt(parts[0], -1)
	minute := parseSchedulerInt(parts[1], -1)
	second := 0
	if len(parts) == 3 {
		second = parseSchedulerInt(parts[2], -1)
	}
	if hour < 0 || hour > 23 || minute < 0 || minute > 59 || second < 0 || second > 59 {
		return 0, 0, 0, false
	}
	return hour, minute, second, true
}

func SchedulerCompletionMessage(prefix, dnsStatus, githubStatus string) string {
	base := ""
	if strings.TrimSpace(prefix) != "" {
		base = strings.TrimSpace(prefix) + " "
	}
	switch githubStatus {
	case "completed":
		switch dnsStatus {
		case "completed":
			return base + i18n.Text("定时测速、DNS 推送与 GitHub 导出流程已完成。", "Scheduled speed test, DNS push, and GitHub export completed.")
		case "half_success":
			return base + i18n.Text("定时测速与 GitHub 导出流程已完成，DNS 推送半成功。", "Scheduled speed test and GitHub export completed; DNS push partially succeeded.")
		case "partial":
			return base + i18n.Text("定时测速与 GitHub 导出流程已完成，DNS 推送部分完成。", "Scheduled speed test and GitHub export completed; DNS push partially completed.")
		case "failed":
			return base + i18n.Text("定时测速与 GitHub 导出流程已完成，DNS 推送失败。", "Scheduled speed test and GitHub export completed; DNS push failed.")
		case "skipped":
			return base + i18n.Text("定时测速与 GitHub 导出流程已完成，DNS 推送已跳过。", "Scheduled speed test and GitHub export completed; DNS push skipped.")
		default:
			return base + i18n.Text("定时测速与 GitHub 导出流程已完成。", "Scheduled speed test and GitHub export completed.")
		}
	case "half_success":
		switch dnsStatus {
		case "completed":
			return base + i18n.Text("定时测速与 DNS 推送流程已完成，GitHub 导出半成功。", "Scheduled speed test and DNS push completed; GitHub export partially succeeded.")
		case "half_success":
			return base + i18n.Text("定时测速已完成，DNS 推送与 GitHub 导出半成功。", "Scheduled speed test completed; DNS push and GitHub export partially succeeded.")
		case "partial":
			return base + i18n.Text("定时测速已完成，DNS 推送部分完成，GitHub 导出半成功。", "Scheduled speed test completed; DNS push partially completed and GitHub export partially succeeded.")
		case "failed":
			return base + i18n.Text("定时测速已完成，DNS 推送失败，GitHub 导出半成功。", "Scheduled speed test completed; DNS push failed and GitHub export partially succeeded.")
		case "skipped":
			return base + i18n.Text("定时测速已完成，DNS 推送已跳过，GitHub 导出半成功。", "Scheduled speed test completed; DNS push skipped and GitHub export partially succeeded.")
		default:
			return base + i18n.Text("定时测速已完成，GitHub 导出半成功。", "Scheduled speed test completed; GitHub export partially succeeded.")
		}
	case "failed":
		switch dnsStatus {
		case "completed":
			return base + i18n.Text("定时测速与 DNS 推送流程已完成，GitHub 导出失败。", "Scheduled speed test and DNS push completed; GitHub export failed.")
		case "half_success":
			return base + i18n.Text("定时测速流程已完成，DNS 推送半成功，GitHub 导出失败。", "Scheduled speed test completed; DNS push partially succeeded and GitHub export failed.")
		case "partial":
			return base + i18n.Text("定时测速流程已完成，DNS 推送部分完成，GitHub 导出失败。", "Scheduled speed test completed; DNS push partially completed and GitHub export failed.")
		case "failed":
			return base + i18n.Text("定时测速流程已完成，DNS 推送与 GitHub 导出失败。", "Scheduled speed test completed; DNS push and GitHub export failed.")
		case "skipped":
			return base + i18n.Text("定时测速流程已完成，DNS 推送已跳过，GitHub 导出失败。", "Scheduled speed test completed; DNS push skipped and GitHub export failed.")
		default:
			return base + i18n.Text("定时测速流程已完成，GitHub 导出失败。", "Scheduled speed test completed; GitHub export failed.")
		}
	case "skipped":
		switch dnsStatus {
		case "completed":
			return base + i18n.Text("定时测速与 DNS 推送流程已完成，GitHub 导出已跳过。", "Scheduled speed test and DNS push completed; GitHub export skipped.")
		case "half_success":
			return base + i18n.Text("定时测速流程已完成，DNS 推送半成功，GitHub 导出已跳过。", "Scheduled speed test completed; DNS push partially succeeded and GitHub export skipped.")
		case "partial":
			return base + i18n.Text("定时测速流程已完成，DNS 推送部分完成，GitHub 导出已跳过。", "Scheduled speed test completed; DNS push partially completed and GitHub export skipped.")
		case "failed":
			return base + i18n.Text("定时测速流程已完成，DNS 推送失败，GitHub 导出已跳过。", "Scheduled speed test completed; DNS push failed and GitHub export skipped.")
		case "skipped":
			return base + i18n.Text("定时测速流程已完成，DNS 推送与 GitHub 导出已跳过。", "Scheduled speed test completed; DNS push and GitHub export skipped.")
		default:
			return base + i18n.Text("定时测速流程已完成，GitHub 导出已跳过。", "Scheduled speed test completed; GitHub export skipped.")
		}
	default:
		switch dnsStatus {
		case "completed":
			return base + i18n.Text("定时测速与 DNS 推送流程已完成。", "Scheduled speed test and DNS push completed.")
		case "half_success":
			return base + i18n.Text("定时测速流程已完成，DNS 推送半成功。", "Scheduled speed test completed; DNS push partially succeeded.")
		case "partial":
			return base + i18n.Text("定时测速流程已完成，DNS 推送部分完成。", "Scheduled speed test completed; DNS push partially completed.")
		case "failed":
			return base + i18n.Text("定时测速流程已完成，DNS 推送失败。", "Scheduled speed test completed; DNS push failed.")
		default:
			return base + i18n.Text("定时测速流程已完成。", "Scheduled speed test completed.")
		}
	}
}

func ShouldOverwriteSchedulerDNSMessage(dnsStatus, githubStatus string, autoDNSPush, autoGitHubExport bool) bool {
	if !autoDNSPush || (dnsStatus != "failed" && dnsStatus != "partial" && dnsStatus != "half_success") {
		return true
	}
	return autoGitHubExport && githubStatus == "failed"
}

func earlierSchedulerTime(current, candidate time.Time) time.Time {
	if candidate.IsZero() {
		return current
	}
	if current.IsZero() || candidate.Before(current) {
		return candidate
	}
	return current
}

func parseSchedulerInt(raw string, fallback int) int {
	value, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil {
		return fallback
	}
	return value
}

func schedulerString(value any, fallback string) string {
	text, ok := value.(string)
	if !ok || strings.TrimSpace(text) == "" {
		return fallback
	}
	return strings.TrimSpace(text)
}

func schedulerStringSlice(value any, fallback []string) []string {
	values := make([]string, 0)
	switch typed := value.(type) {
	case []string:
		for _, item := range typed {
			values = append(values, splitSchedulerList(item)...)
		}
	case []any:
		for _, item := range typed {
			if text, ok := item.(string); ok {
				values = append(values, splitSchedulerList(text)...)
			}
		}
	case string:
		values = append(values, splitSchedulerList(typed)...)
	}
	if len(values) == 0 && value == nil {
		return append([]string(nil), fallback...)
	}
	return values
}

func splitSchedulerList(value string) []string {
	fields := strings.FieldsFunc(value, func(r rune) bool {
		return r == ',' || r == ';' || r == '，' || r == '；' || r == '、' || r == '\n' || r == '\r' || r == '\t' || r == ' '
	})
	result := make([]string, 0, len(fields))
	for _, field := range fields {
		if text := strings.TrimSpace(field); text != "" {
			result = append(result, text)
		}
	}
	return result
}
