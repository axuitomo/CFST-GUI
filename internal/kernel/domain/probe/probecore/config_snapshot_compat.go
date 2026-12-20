package probecore

import (
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/task"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
)

var configSnapshotFieldAliases = map[string][]string{
	"api_token":                         {"apiToken"},
	"api_base_url":                      {"apiBaseUrl", "apiHost"},
	"auto_check_updates":                {"autoCheckUpdates"},
	"auto_detect_source_name":           {"autoDetectSourceName"},
	"hide_dns_view":                     {"hideDnsView"},
	"language":                          {"languageMode", "uiLanguage"},
	"settings_mode":                     {"settingsMode"},
	"skipped_update_version":            {"skippedUpdateVersion"},
	"auto_dns_push":                     {"autoDnsPush"},
	"auto_github_export":                {"autoGithubExport"},
	"canary_ops":                        {"canaryOps"},
	"cooldown_minutes":                  {"cooldownMinutes"},
	"disable_level3_during_peak_hours":  {"disableLevel3DuringPeakHours", "peak_hours_disable_level3", "peakHoursDisableLevel3"},
	"level1_fail_threshold":             {"level1FailThreshold"},
	"level1_interval_minutes":           {"level1IntervalMinutes"},
	"level2_daily_times":                {"level2DailyTimes"},
	"level2_interval_minutes":           {"level2IntervalMinutes"},
	"level2_min_download_mb_s":          {"level2MinDownloadMBs", "level2MinDownloadMbs"},
	"level3_daily_times":                {"level3DailyTimes"},
	"level3_interval_minutes":           {"level3IntervalMinutes"},
	"min_keep_ips":                      {"minKeepIps", "minKeepIPs"},
	"provider_ids":                      {"providerIds", "providerIDs"},
	"bot_token":                         {"botToken"},
	"chat_id":                           {"chatId", "targetChatId", "channelChatId", "groupChatId"},
	"cloudflare_enabled":                {"cloudflareEnabled"},
	"backoff_ms":                        {"backoffMs"},
	"colo_filter":                       {"coloFilter"},
	"colo_filter_mode":                  {"coloFilterMode"},
	"commit_message_template":           {"commitMessageTemplate"},
	"consecutive_failures":              {"consecutiveFailures"},
	"cooldown_ms":                       {"cooldownMs"},
	"cooldown_policy":                   {"cooldownPolicy"},
	"csv_encoding":                      {"csvEncoding"},
	"daily_times":                       {"dailyTimes"},
	"debug_capture_address":             {"debugCaptureAddress"},
	"debug_capture_enabled":             {"debugCaptureEnabled"},
	"debug_log_format":                  {"debugLogFormat"},
	"debug_log_mode":                    {"debugLogMode"},
	"debug_log_verbosity":               {"debugLogVerbosity"},
	"download_buffer_kb":                {"downloadBufferKB"},
	"download_success_limit":            {"downloadSuccessLimit"},
	"download_get_concurrency":          {"downloadGetConcurrency"},
	"download_host_header":              {"downloadHostHeader"},
	"download_http_protocol":            {"downloadHTTPProtocol"},
	"download_sni":                      {"downloadSNI", "downloadSni"},
	"download_speed_metric":             {"downloadSpeedMetric"},
	"download_speed_sample_interval_ms": {"downloadSpeedSampleIntervalMs"},
	"download_time_seconds":             {"downloadTimeSeconds"},
	"download_url_rotation_on_429":      {"downloadUrlRotationOn429", "downloadURLRotationOn429"},
	"download_urls":                     {"downloadUrls", "downloadURLs"},
	"download_warmup_seconds":           {"downloadWarmupSeconds"},
	"event_throttle_ms":                 {"eventThrottleMs"},
	"file_name":                         {"fileName"},
	"file_name_template":                {"fileNameTemplate"},
	"github_enabled":                    {"githubEnabled"},
	"host_header":                       {"hostHeader"},
	"verify_tls_certificate":            {"verifyTLSCertificate"},
	"trace_cf_colo":                     {"traceCfColo", "traceCFColo", "httping_cf_colo", "httpingCfColo", "httpingCFColo"},
	"trace_cf_colo_mode":                {"traceCfColoMode", "traceCFColoMode", "httping_cf_colo_mode", "httpingCfColoMode", "httpingCFColoMode"},
	"trace_status_code":                 {"traceStatusCode", "httping_status_code", "httpingStatusCode"},
	"include_top_n":                     {"includeTopN", "topNEnabled"},
	"interval_minutes":                  {"intervalMinutes"},
	"ip_limit":                          {"ipLimit"},
	"ip_mode":                           {"ipMode"},
	"kind":                              {"type"},
	"last_backup_at":                    {"lastBackupAt"},
	"last_export_at":                    {"lastExportAt"},
	"last_fetched_at":                   {"lastFetchedAt"},
	"last_fetched_count":                {"lastFetchedCount"},
	"last_restore_at":                   {"lastRestoreAt"},
	"completed_task_retention_days":     {"completedTaskRetentionDays"},
	"max_attempts":                      {"maxAttempts"},
	"max_loss_rate":                     {"maxLossRate"},
	"max_tcp_latency_ms":                {"maxTcpLatencyMs"},
	"max_tcp_jitter_ms":                 {"maxTcpJitterMs", "tcp_jitter_ms", "tcpJitterMs"},
	"min_delay_ms":                      {"minDelayMs"},
	"min_download_mb_s":                 {"minDownloadMBs", "minDownloadMbs", "min_download_mbps", "minDownloadMbps"},
	"name":                              {"label"},
	"ip_version":                        {"ipVersion"},
	"path_template":                     {"pathTemplate"},
	"post_probe_push":                   {"postProbePush", "auto_push", "autoPush"},
	"port_policy":                       {"portPolicy"},
	"ping_times":                        {"pingTimes"},
	"print_num":                         {"printNum"},
	"record_name":                       {"recordName"},
	"record_type":                       {"recordType"},
	"recipient_mode":                    {"recipientMode", "targetMode"},
	"remote_path":                       {"remotePath"},
	"request_headers":                   {"requestHeaders"},
	"retry_policy":                      {"retryPolicy"},
	"routing_enabled":                   {"routingEnabled"},
	"routing_rules":                     {"routingRules"},
	"server_url":                        {"serverUrl", "url"},
	"skip_first_latency_sample":         {"skipFirstLatencySample"},
	"skip_if_active":                    {"skipIfActive"},
	"source_colo_filter_phase":          {"sourceColoFilterPhase"},
	"source_pool_limit":                 {"sourcePoolLimit"},
	"doh_url":                           {"dohUrl", "dohURL"},
	"ech":                               {"echEnabled"},
	"ech_config":                        {"echConfig"},
	"ech_domain":                        {"echDomain"},
	"personal_chat_id":                  {"personalChatId", "privateChatId", "userChatId"},
	"stage1_ms":                         {"stage1Ms"},
	"stage2_ms":                         {"stage2Ms"},
	"stage_limits":                      {"stageLimits"},
	"status_text":                       {"statusText"},
	"target_dir":                        {"targetDir"},
	"target_uri":                        {"targetUri"},
	"tcp_port":                          {"tcpPort"},
	"test_all":                          {"testAll"},
	"timeout_seconds":                   {"timeoutSeconds"},
	"telegram":                          {"tg"},
	"top_n_recipient_mode":              {"topNRecipientMode", "topRecipientMode"},
	"trace_colo_mode":                   {"traceColoMode"},
	"trace_url":                         {"traceUrl"},
	"top_n":                             {"topN"},
	"upload_recipient_mode":             {"uploadRecipientMode"},
	"shared_filter":                     {"sharedFilter"},
	"upload":                            {"uploadConfig", "upload_settings"},
	"dingtalk_url":                      {"dingtalkUrl"},
	"dingtalk_secret":                   {"dingtalkSecret"},
	"urls":                              {"url"},
	"use_tls":                           {"useTLS"},
	"user_agent":                        {"userAgent"},
	"zone_id":                           {"zoneId"},
}

func SanitizeConfigSnapshot(input map[string]any, options ConfigSnapshotOptions) map[string]any {
	options = normalizeConfigSnapshotOptions(options)
	source := configSnapshotMap(input)
	snapshot := sanitizeConfigSnapshotMap(DefaultConfigSnapshot(options), source, options)
	probeSource := configSnapshotMap(source["probe"])
	applyConfigProbeCompat(snapshot, probeSource)
	applyConfigExportCompat(snapshot, source, probeSource)
	applyConfigUploadCompat(snapshot, source)
	applyConfigCanaryOpsCompat(snapshot, source, options)
	applyConfigTelegramCompat(snapshot, source)
	applyConfigMaintenanceCompat(snapshot)
	applyConfigUICompat(snapshot)
	// 追踪有效状态码固定 200：旧配置里的 0/204 读入即归一化并写回，避免升级后仍按旧值筛选。
	configSnapshotMap(snapshot["probe"])["trace_status_code"] = task.DefaultTraceStatusCode
	if !hasConfigSnapshotField(source, "sources") {
		if sourceText := legacyConfigSourceText(source, probeSource); sourceText != "" {
			sourceItem := defaultConfigSourceConfig(0, options)
			sourceItem["kind"] = "inline"
			sourceItem["content"] = sourceText
			sourceItem["name"] = i18n.Text("旧版输入源", "Legacy Source")
			snapshot["sources"] = []map[string]any{sourceItem}
		}
	}
	mode := NormalizeSourceGroupIPMode(configSnapshotStringValue(snapshot["source_ip_mode"], ""))
	snapshot["source_ip_mode"] = mode
	if mode != "" {
		for _, item := range snapshot["sources"].([]map[string]any) {
			item["ip_mode"] = mode
		}
	}
	return snapshot
}

func sanitizeConfigSnapshotMap(schema map[string]any, source map[string]any, options ConfigSnapshotOptions) map[string]any {
	result := make(map[string]any, len(schema))
	for key, defaultValue := range schema {
		value, exists := configSnapshotFieldValue(source, key)
		if !exists || value == nil {
			result[key] = cloneConfigSnapshotValue(defaultValue)
			continue
		}
		switch typedDefault := defaultValue.(type) {
		case map[string]any:
			if len(typedDefault) == 0 {
				// Empty map schemas hold dictionaries such as custom HTTP headers.
				result[key] = cloneConfigSnapshotMap(configSnapshotMap(value))
			} else {
				result[key] = sanitizeConfigSnapshotMap(typedDefault, configSnapshotMap(value), options)
			}
		case []map[string]any:
			if key == "sources" {
				result[key] = sanitizeConfigSnapshotSources(value, options)
			} else {
				result[key] = cloneConfigSnapshotValue(defaultValue)
			}
		case []string:
			result[key] = configSnapshotStringSlice(value)
		default:
			result[key] = value
		}
	}
	return result
}
