package probecore

import (
	"path/filepath"
	"strings"

	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
)

func applyConfigProbeCompat(snapshot map[string]any, probeSource map[string]any) {
	probe := configSnapshotMap(snapshot["probe"])
	concurrency := configSnapshotMap(probe["concurrency"])
	concurrencySource := configSnapshotMap(firstExistingConfigSnapshotValue(probeSource, "concurrency"))
	setConfigFieldFromLegacy(concurrency, "stage1", concurrencySource, probeSource, "routines")
	setConfigFieldFromLegacy(concurrency, "stage2", concurrencySource, probeSource, "headRoutines")
	setConfigFieldFromLegacy(concurrency, "stage3", concurrencySource, probeSource, "stage3Concurrency")
	probe["concurrency"] = concurrency

	stageLimits := configSnapshotMap(probe["stage_limits"])
	stageLimitsSource := configSnapshotMap(firstExistingConfigSnapshotValue(probeSource, "stage_limits"))
	setConfigFieldFromLegacy(stageLimits, "stage2", stageLimitsSource, probeSource, "stage2_limit", "stage2Limit", "headTestCount")
	setConfigFieldFromLegacy(stageLimits, "stage3", stageLimitsSource, probeSource, "stage3_limit", "stage3Limit", "download_count", "downloadCount", "testCount")
	probe["stage_limits"] = stageLimits

	timeouts := configSnapshotMap(probe["timeouts"])
	timeoutsSource := configSnapshotMap(firstExistingConfigSnapshotValue(probeSource, "timeouts"))
	setConfigFieldFromLegacy(timeouts, "stage1_ms", timeoutsSource, probeSource, "stage1TimeoutMs", "stage1TimeoutMS")
	setConfigFieldFromLegacy(timeouts, "stage2_ms", timeoutsSource, probeSource, "stage2TimeoutMs", "stage2TimeoutMS")
	probe["timeouts"] = timeouts

	thresholds := configSnapshotMap(probe["thresholds"])
	thresholdsSource := configSnapshotMap(firstExistingConfigSnapshotValue(probeSource, "thresholds"))
	setConfigFieldFromLegacy(thresholds, "max_tcp_latency_ms", thresholdsSource, probeSource, "maxDelayMS", "maxDelayMs")
	setConfigFieldFromLegacy(thresholds, "max_tcp_jitter_ms", thresholdsSource, probeSource, "tcpJitterThresholdMs", "tcpJitterThresholdMS", "max_tcp_jitter_ms", "maxTcpJitterMs", "tcp_jitter_ms", "tcpJitterMs")
	setConfigFieldFromLegacy(thresholds, "min_download_mb_s", thresholdsSource, probeSource, "minSpeedMB", "minSpeedMb", "min_download_mbps", "minDownloadMbps")
	probe["thresholds"] = thresholds

	retryPolicy := configSnapshotMap(probe["retry_policy"])
	retrySource := configSnapshotMap(firstExistingConfigSnapshotValue(probeSource, "retry_policy"))
	setConfigFieldFromLegacy(retryPolicy, "max_attempts", retrySource, probeSource, "retryMaxAttempts")
	setConfigFieldFromLegacy(retryPolicy, "backoff_ms", retrySource, probeSource, "retryBackoffMs", "retryBackoffMS")
	probe["retry_policy"] = retryPolicy

	cooldownPolicy := configSnapshotMap(probe["cooldown_policy"])
	cooldownSource := configSnapshotMap(firstExistingConfigSnapshotValue(probeSource, "cooldown_policy"))
	setConfigFieldFromLegacy(cooldownPolicy, "consecutive_failures", cooldownSource, probeSource, "cooldownFailures")
	setConfigFieldFromLegacy(cooldownPolicy, "cooldown_ms", cooldownSource, probeSource, "cooldownMs", "cooldownMS")
	probe["cooldown_policy"] = cooldownPolicy

	// custom_host_sni 总开关已取消（字段非空即生效）。旧配置显式关闭时清空四个字段，
	// 保持"关闭即完全不生效"的既有行为，避免升级后突然开始覆盖 Host/SNI。
	if value, ok := lookupConfigSnapshotValue(probeSource, "custom_host_sni", "customHostSNI"); ok && !configSnapshotBoolValue(value, true) {
		for _, key := range []string{"host_header", "sni", "download_host_header", "download_sni"} {
			probe[key] = ""
		}
	}
	// 旧配置只有 stage3_ms 时按秒迁移到 download_time_seconds；该字段已不再保存。
	if !hasConfigSnapshotField(probeSource, "download_time_seconds") && !hasConfigSnapshotField(probeSource, "downloadTimeSeconds") {
		if ms := configSnapshotIntValue(firstConfigSnapshotNonNil(timeoutsSource["stage3_ms"], timeoutsSource["stage3Ms"]), 0); ms > 0 {
			probe["download_time_seconds"] = ms / 1000
		}
	}
	if !hasConfigSnapshotField(probeSource, "download_speed_sample_interval_ms") {
		if value, ok := lookupConfigSnapshotValue(probeSource, "download_speed_sample_interval_seconds", "downloadSpeedSampleIntervalSeconds"); ok {
			seconds := configSnapshotIntValue(value, 0)
			if seconds > 0 {
				probe["download_speed_sample_interval_ms"] = seconds * 1000
			}
		}
	}
	normalizeSnapshotDownloadURLs(probe)

	snapshot["probe"] = probe
}

func normalizeSnapshotDownloadURLs(probe map[string]any) {
	primaryURL := NormalizeProbeURLInput(configSnapshotStringValue(probe["url"], ""))
	if primaryURL == "" || isLegacyDefaultFileTestURL(primaryURL) {
		primaryURL = DefaultFileTestURL
	}
	rawList := configSnapshotStringSlice(probe["download_urls"])
	normalizedList, _ := normalizeFileTestURLList(primaryURL, rawList)
	probe["url"] = primaryURL
	probe["download_urls"] = normalizedList
}

func applyConfigExportCompat(snapshot map[string]any, snapshotSource map[string]any, probeSource map[string]any) {
	exportConfig := configSnapshotMap(snapshot["export"])
	exportSource := configSnapshotMap(firstExistingConfigSnapshotValue(snapshotSource, "export"))
	setConfigFieldFromLegacy(exportConfig, "csv_encoding", exportSource, probeSource, "csvEncoding")
	if !hasConfigSnapshotField(exportSource, "file_name") {
		if outputFile, ok := lookupConfigSnapshotValue(probeSource, "outputFile"); ok {
			if fileName := strings.TrimSpace(filepath.Base(configSnapshotStringValue(outputFile, ""))); fileName != "" && fileName != "." {
				exportConfig["file_name"] = fileName
			}
		}
	}
	if !hasConfigSnapshotField(exportSource, "overwrite") {
		if appendValue, ok := lookupConfigSnapshotValue(probeSource, "exportAppend"); ok && configSnapshotBoolValue(appendValue, false) {
			exportConfig["overwrite"] = "append"
		}
	}
	githubConfig := configSnapshotMap(exportConfig["github"])
	githubSource := configSnapshotMap(firstExistingConfigSnapshotValue(exportSource, "github"))
	setConfigFieldFromLegacy(githubConfig, "format", githubSource, exportSource, "githubFormat")
	setConfigFieldFromLegacy(githubConfig, "csv_header_template", githubSource, exportSource, "csvHeaderTemplate", "githubCSVHeaderTemplate")
	setConfigFieldFromLegacy(githubConfig, "csv_row_template", githubSource, exportSource, "csvRowTemplate", "githubCSVRowTemplate")
	setConfigFieldFromLegacy(githubConfig, "txt_row_template", githubSource, exportSource, "txtRowTemplate", "githubTXTRowTemplate")
	rootGithub := configSnapshotMap(snapshot["github"])
	rootGithubSource := configSnapshotMap(firstExistingConfigSnapshotValue(snapshotSource, "github"))
	for _, key := range []string{"api_base_url", "branch", "commit_message_template", "csv_header_template", "csv_row_template", "enabled", "format", "last_export_at", "owner", "path_template", "repo", "token", "txt_row_template"} {
		setConfigFieldFromLegacy(rootGithub, key, rootGithubSource, githubConfig, key)
	}
	snapshot["github"] = rootGithub
	exportConfig["github"] = cloneConfigSnapshotMap(rootGithub)
	snapshot["export"] = exportConfig
}

func applyConfigUploadCompat(snapshot map[string]any, snapshotSource map[string]any) {
	uploadConfig := configSnapshotMap(snapshot["upload"])
	uploadSource := configSnapshotMap(firstExistingConfigSnapshotValue(snapshotSource, "upload"))
	delete(uploadConfig, "shared_filter")
	delete(uploadConfig, "sharedFilter")

	cloudflareCfg := configSnapshotMap(uploadConfig["cloudflare"])
	cloudflareSource := configSnapshotMap(firstExistingConfigSnapshotValue(uploadSource, "cloudflare"))
	setConfigFieldFromLegacy(cloudflareCfg, "routing_enabled", cloudflareSource, uploadSource, "cloudflareRoutingEnabled")
	setConfigFieldFromLegacy(cloudflareCfg, "routing_rules", cloudflareSource, uploadSource, "cloudflareRoutingRules")
	setConfigFieldFromLegacy(cloudflareCfg, "top_n", cloudflareSource, uploadSource, "cloudflareTopN")
	uploadConfig["cloudflare"] = cloudflareCfg
	rootCloudflare := configSnapshotMap(snapshot["cloudflare"])
	rootCloudflareSource := configSnapshotMap(firstExistingConfigSnapshotValue(snapshotSource, "cloudflare"))
	setConfigFieldFromLegacy(rootCloudflare, "enabled", rootCloudflareSource, uploadSource, "cloudflareEnabled")
	setConfigFieldFromLegacy(rootCloudflare, "routing_enabled", rootCloudflareSource, cloudflareCfg, "routing_enabled")
	setConfigFieldFromLegacy(rootCloudflare, "routing_rules", rootCloudflareSource, cloudflareCfg, "routing_rules")
	setConfigFieldFromLegacy(rootCloudflare, "top_n", rootCloudflareSource, cloudflareCfg, "top_n")
	snapshot["cloudflare"] = rootCloudflare

	githubCfg := configSnapshotMap(uploadConfig["github"])
	githubSource := configSnapshotMap(firstExistingConfigSnapshotValue(uploadSource, "github"))
	setConfigFieldFromLegacy(githubCfg, "top_n", githubSource, uploadSource, "githubTopN")
	uploadConfig["github"] = githubCfg
	rootGithub := configSnapshotMap(snapshot["github"])
	rootGithubSource := configSnapshotMap(firstExistingConfigSnapshotValue(snapshotSource, "github"))
	setConfigFieldFromLegacy(rootGithub, "top_n", rootGithubSource, githubCfg, "top_n")
	snapshot["github"] = rootGithub
	exportConfig := configSnapshotMap(snapshot["export"])
	exportConfig["github"] = cloneConfigSnapshotMap(rootGithub)
	snapshot["export"] = exportConfig

	snapshot["upload"] = uploadConfig
}

func applyConfigCanaryOpsCompat(snapshot map[string]any, snapshotSource map[string]any, options ConfigSnapshotOptions) {
	canary := configSnapshotMap(snapshot["canary_ops"])
	scheduler := configSnapshotMap(snapshot["scheduler"])
	_, hasCanarySource := lookupConfigSnapshotValue(snapshotSource, "canary_ops", "canaryOps")
	if !hasCanarySource {
		// 旧配置只有 scheduler 段时平滑迁移进 canary_ops 的 3 级调度。
		canary["enabled"] = configSnapshotBoolValue(scheduler["enabled"], false)
		canary["level3_interval_minutes"] = max(0, configSnapshotIntValue(scheduler["interval_minutes"], 0))
		canary["level3_daily_times"] = configSnapshotStringSlice(scheduler["daily_times"])
		canary["auto_dns_push"] = configSnapshotBoolValue(scheduler["auto_dns_push"], true)
		canary["auto_github_export"] = configSnapshotBoolValue(scheduler["auto_github_export"], true)
		canary["skip_if_active"] = configSnapshotBoolValue(scheduler["skip_if_active"], true)
		if options.IncludeSchedulerMetadata {
			if cfgSource := strings.TrimSpace(configSnapshotStringValue(scheduler["config_source"], "")); cfgSource != "" {
				canary["config_source"] = cfgSource
			}
			if action := strings.TrimSpace(configSnapshotStringValue(scheduler["post_run_source_profile_action"], "")); action != "" {
				canary["post_run_source_profile_action"] = action
			}
		}
	} else {
		// canary_ops 为权威来源时反向同步 scheduler（第 3 级）以维持向后兼容。
		scheduler["enabled"] = configSnapshotBoolValue(canary["enabled"], false)
		scheduler["interval_minutes"] = max(0, configSnapshotIntValue(canary["level3_interval_minutes"], 0))
		scheduler["daily_times"] = configSnapshotStringSlice(canary["level3_daily_times"])
		scheduler["auto_dns_push"] = configSnapshotBoolValue(canary["auto_dns_push"], true)
		scheduler["auto_github_export"] = configSnapshotBoolValue(canary["auto_github_export"], true)
		scheduler["skip_if_active"] = configSnapshotBoolValue(canary["skip_if_active"], true)
		if options.IncludeSchedulerMetadata {
			if cfgSource := strings.TrimSpace(configSnapshotStringValue(canary["config_source"], "")); cfgSource != "" {
				scheduler["config_source"] = cfgSource
			}
			if action := strings.TrimSpace(configSnapshotStringValue(canary["post_run_source_profile_action"], "")); action != "" {
				scheduler["post_run_source_profile_action"] = action
			}
		}
	}

	canary["level1_interval_minutes"] = max(0, configSnapshotIntValue(canary["level1_interval_minutes"], 0))
	canary["level1_fail_threshold"] = max(1, configSnapshotIntValue(canary["level1_fail_threshold"], DefaultCanaryLevel1FailThreshold))
	canary["level2_interval_minutes"] = max(0, configSnapshotIntValue(canary["level2_interval_minutes"], 0))
	canary["level2_daily_times"] = configSnapshotStringSlice(canary["level2_daily_times"])
	if speed := configSnapshotFloatValue(canary["level2_min_download_mb_s"], 0); speed < 0 {
		canary["level2_min_download_mb_s"] = float64(0)
	} else {
		canary["level2_min_download_mb_s"] = speed
	}
	canary["level3_interval_minutes"] = max(0, configSnapshotIntValue(canary["level3_interval_minutes"], 0))
	canary["level3_daily_times"] = configSnapshotStringSlice(canary["level3_daily_times"])
	canary["min_keep_ips"] = max(0, configSnapshotIntValue(canary["min_keep_ips"], DefaultCanaryMinKeepIPs))
	canary["cooldown_minutes"] = max(0, configSnapshotIntValue(canary["cooldown_minutes"], DefaultCanaryCooldownMinutes))
	canary["provider_ids"] = configSnapshotStringSlice(canary["provider_ids"])

	snapshot["canary_ops"] = canary
	snapshot["scheduler"] = scheduler
}

func applyConfigMaintenanceCompat(snapshot map[string]any) {
	maintenance := configSnapshotMap(snapshot["maintenance"])
	retentionDays := configSnapshotIntValue(maintenance["completed_task_retention_days"], DefaultCompletedTaskRetentionDays)
	if retentionDays < 0 {
		retentionDays = DefaultCompletedTaskRetentionDays
	}
	maintenance["completed_task_retention_days"] = retentionDays
	snapshot["maintenance"] = maintenance
}

func applyConfigUICompat(snapshot map[string]any) {
	ui := configSnapshotMap(snapshot["ui"])
	ui["language"] = i18n.NormalizeLanguageMode(configSnapshotStringValue(ui["language"], DefaultLanguageMode))
	snapshot["ui"] = ui
}

func applyConfigTelegramCompat(snapshot map[string]any, snapshotSource map[string]any) {
	notifications := configSnapshotMap(snapshot["notifications"])
	telegram := configSnapshotMap(notifications["telegram"])
	notificationSource := configSnapshotMap(firstExistingConfigSnapshotValue(snapshotSource, "notifications"))
	telegramSource := configSnapshotMap(firstExistingConfigSnapshotValue(notificationSource, "telegram"))
	if len(telegramSource) == 0 {
		telegramSource = configSnapshotMap(firstExistingConfigSnapshotValue(snapshotSource, "telegram"))
	}
	applyConfigTelegramLegacyRecipientMode(telegram, telegramSource)
	notifications["telegram"] = telegram
	snapshot["notifications"] = notifications
}

func applyConfigTelegramLegacyRecipientMode(telegram map[string]any, telegramSource map[string]any) {
	legacyMode, ok := lookupConfigSnapshotValue(telegramSource, "recipient_mode", "recipientMode", "target_mode", "targetMode")
	if !ok || legacyMode == nil {
		return
	}
	if !hasConfigSnapshotField(telegramSource, "upload_recipient_mode") {
		telegram["upload_recipient_mode"] = legacyMode
	}
	if !hasConfigSnapshotField(telegramSource, "top_n_recipient_mode") {
		telegram["top_n_recipient_mode"] = legacyMode
	}
}
