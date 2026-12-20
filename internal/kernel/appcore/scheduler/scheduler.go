package scheduler

import (
	"strings"

	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/contracts"
	configvalue "github.com/axuitomo/CFST-GUI/internal/kernel/domain/config"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/probecore"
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
	return parsed
}
