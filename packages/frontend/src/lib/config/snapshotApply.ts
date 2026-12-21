// 配置快照水合：applyConfigSnapshot 从 App.vue 原样迁出。
// 纯函数化：settings/源 ref/DNS 水合回调/任务态与下载速度捕获经 deps 注入。
import type { Ref } from "vue";
import { normalizeConfigSnapshot, type ConfigSnapshot } from "../bridge";
import type { SourceDraft } from "../sources/types";
import type { SourceGroupIPMode } from "../sources/groups";
import { DEFAULT_DOH_URL, DEFAULT_ECH_DOMAIN, DEFAULT_FILE_TEST_URL, DEFAULT_FILE_TEST_URLS, DEFAULT_MAX_LOSS_RATE, DEFAULT_PROBE_TRACE_THREADS, DEFAULT_PROBE_USER_AGENT, DEFAULT_SOURCE_POOL_LIMIT, MAX_PROBE_TRACE_THREADS, MAX_SOURCE_POOL_LIMIT, MIN_PROBE_PING_TIMES, type SettingsForm } from "./settingsForm";
import { asCount, asNullableNumber, asNumber, boundedCount, nonNegativeCount, positiveCount, schedulerDailyTimesFromText } from "../app/valueCoerce";

function sameStringList(left: readonly string[], right: readonly string[]) {
  return left.length === right.length && left.every((item, index) => item === right[index]);
}

export interface ConfigSnapshotApplyDeps {
  settings: SettingsForm;
  sourceGroupIPMode: Ref<SourceGroupIPMode>;
  sources: Ref<SourceDraft[]>;
  applyDNSProvidersFromSnapshot: (normalized: ConfigSnapshot) => void;
  isTaskActive: () => boolean;
  isDownloadSpeedTaskConfigCaptured: () => boolean;
  captureDownloadSpeedTaskConfig: (snapshot: ConfigSnapshot) => void;
}

export function applyConfigSnapshotFrom(snapshot: ConfigSnapshot, deps: ConfigSnapshotApplyDeps) {
  const { settings, sourceGroupIPMode, sources, applyDNSProvidersFromSnapshot, isDownloadSpeedTaskConfigCaptured, captureDownloadSpeedTaskConfig } = deps;
  const normalized = normalizeConfigSnapshot(snapshot);

  // 备注没有独立 UI，随兼容 cloudflare 段原样往返，避免保存时丢字段。
  settings.comment = normalized.cloudflare.comment || "";
  settings.postProbePushCloudflareEnabled = Boolean(normalized.post_probe_push.cloudflare_enabled);
  settings.postProbePushGitHubEnabled = Boolean(normalized.post_probe_push.github_enabled);
  settings.telegramAPIBaseURL = normalized.notifications.telegram.api_base_url;
  settings.telegramBotToken = normalized.notifications.telegram.bot_token;
  settings.telegramChatId = normalized.notifications.telegram.chat_id;
  settings.telegramIncludeTopN = Boolean(normalized.notifications.telegram.include_top_n);
  settings.telegramNotificationEnabled = Boolean(normalized.notifications.telegram.enabled);
  settings.telegramPersonalChatId = normalized.notifications.telegram.personal_chat_id;
  settings.telegramTopNRecipientMode = normalized.notifications.telegram.top_n_recipient_mode;
  settings.telegramTopN = nonNegativeCount(normalized.notifications.telegram.top_n, 5);
  settings.telegramUploadRecipientMode = normalized.notifications.telegram.upload_recipient_mode || normalized.notifications.telegram.recipient_mode;
  settings.webhookEnabled = Boolean(normalized.notifications.webhook.enabled);
  settings.webhookURLs = normalized.notifications.webhook.urls.join("\n");
  settings.webhookDingTalkURL = normalized.notifications.webhook.dingtalk_url;
  settings.webhookDingTalkSecret = normalized.notifications.webhook.dingtalk_secret;
  settings.webhookWeComURLs = normalized.notifications.webhook.wecom_urls.join("\n");
  settings.webhookWeComCorpID = normalized.notifications.webhook.wecom_corp_id;
  settings.webhookWeComAgentID = normalized.notifications.webhook.wecom_agent_id;
  settings.webhookWeComSecret = normalized.notifications.webhook.wecom_secret;
  settings.webhookWeComMobiles = normalized.notifications.webhook.wecom_mobiles.join("\n");
  settings.webhookHeadersJSON = JSON.stringify(normalized.notifications.webhook.headers, null, 2);
  settings.emailEnabled = Boolean(normalized.notifications.email.enabled);
  settings.emailHost = normalized.notifications.email.host;
  settings.emailPort = normalized.notifications.email.port;
  settings.emailUsername = normalized.notifications.email.username;
  settings.emailPassword = normalized.notifications.email.password;
  settings.emailFrom = normalized.notifications.email.from;
  settings.emailTo = normalized.notifications.email.to.join("\n");
  settings.emailUseTLS = Boolean(normalized.notifications.email.use_tls);
  settings.uploadGitHubTopN = normalized.github.top_n ?? 20;
  settings.exportFileName = normalized.export.file_name || "";
  settings.exportFileNameTemplate = normalized.export.file_name_template || "";
  settings.githubAPIBaseURL = normalized.github.api_base_url || "";
  settings.githubBranch = normalized.github.branch || "main";
  settings.githubCSVHeaderTemplate = normalized.github.csv_header_template || "";
  settings.githubCSVRowTemplate = normalized.github.csv_row_template || "";
  settings.githubCommitMessageTemplate = normalized.github.commit_message_template || "CFST results {date} {time}";
  settings.githubExportEnabled = Boolean(normalized.github.enabled);
  settings.githubFormat = normalized.github.format === "txt" ? "txt" : "csv";
  settings.githubLastExportAt = normalized.github.last_export_at || "";
  settings.githubOwner = normalized.github.owner || "";
  settings.githubPathTemplate = normalized.github.path_template || "cfst-results/{date}/{time}-{task_id}.csv";
  settings.githubRepo = normalized.github.repo || "";
  settings.githubToken = normalized.github.token || "";
  settings.githubTXTRowTemplate = normalized.github.txt_row_template || "{ip}";
  settings.exportCSVEncoding = normalized.export.csv_encoding || "utf-8";
  settings.exportOverwrite = normalized.export.overwrite || "replace_on_start";
  settings.exportPortPolicy = normalized.export.port_policy === "same_column" ? "same_column" : "separate_column";
  settings.exportTargetDir = normalized.export.target_dir || "";
  settings.exportTargetUri = normalized.export.target_uri || "";
  settings.maxTcpLatencyMs = asNullableNumber(normalized.probe.thresholds.max_tcp_latency_ms);
  settings.maxLossRate = asNumber(normalized.probe.max_loss_rate, DEFAULT_MAX_LOSS_RATE);
  settings.minDownloadMBs = asNumber(normalized.probe.thresholds.min_download_mb_s, 0);
  settings.minDelayMs = asCount(normalized.probe.min_delay_ms, 0);
  settings.probeDebug = Boolean(normalized.probe.debug);
  settings.probeDebugCaptureAddress = normalized.probe.debug_capture_address || "";
  settings.probeDebugCaptureEnabled = Boolean(normalized.probe.debug_capture_enabled);
  settings.probeDebugLogFormat = normalized.probe.debug_log_format || "";
  settings.probeDebugLogMode = normalized.probe.debug_log_mode || "structured";
  settings.probeDebugLogVerbosity = normalized.probe.debug_log_verbosity || "detailed";
  settings.probeDisableDownload = normalized.probe.strategy === "fast";
  settings.probeConcurrencyStage1 = normalized.probe.concurrency.stage1;
  settings.probeConcurrencyStage2 = positiveCount(normalized.probe.concurrency.stage2, DEFAULT_PROBE_TRACE_THREADS, MAX_PROBE_TRACE_THREADS);
  settings.probeConcurrencyStage3 = positiveCount(normalized.probe.concurrency.stage3, 1, 16);
  settings.probeMCISBudget = normalized.probe.mcis.budget;
  settings.probeMCISConcurrency = normalized.probe.mcis.concurrency;
  settings.probeCooldownFailures = normalized.probe.cooldown_policy.consecutive_failures;
  settings.probeCooldownMs = normalized.probe.cooldown_policy.cooldown_ms;
  settings.probeDownloadBufferKB = normalized.probe.download_buffer_kb;
  settings.probeDownloadSuccessLimit = normalized.probe.download_success_limit;
  settings.probeDownloadGetConcurrency = normalized.probe.download_get_concurrency;
  settings.probeDownloadHostHeader = normalized.probe.download_host_header || "";
  settings.probeDownloadHTTPProtocol = normalized.probe.download_http_protocol;
  settings.probeDownloadSNI = normalized.probe.download_sni || "";
  settings.probeDownloadSpeedMetric = normalized.probe.download_speed_metric;
  settings.probeDownloadSpeedSampleIntervalMs = normalized.probe.download_speed_sample_interval_ms;
  settings.probeDownloadTimeSeconds = normalized.probe.download_time_seconds;
  settings.probeDownloadURLRotationOn429 = normalized.probe.download_url_rotation_on_429;
  settings.probeDownloadURLs = normalized.probe.download_urls.length > 0 ? [...normalized.probe.download_urls] : [...DEFAULT_FILE_TEST_URLS];
  settings.probeDownloadWarmupSeconds = normalized.probe.download_warmup_seconds;
  settings.probeEventThrottleMs = normalized.probe.event_throttle_ms;
  settings.probeHostHeader = normalized.probe.host_header || "";
  settings.probeTraceCfColo = normalized.probe.trace_cf_colo || "";
  settings.probeTraceCfColoMode = normalized.probe.trace_cf_colo_mode || "allow";
  settings.probePingTimes = Math.max(MIN_PROBE_PING_TIMES, normalized.probe.ping_times);
  settings.probeTcpJitterThresholdMs = Math.max(1, normalized.probe.thresholds.max_tcp_jitter_ms);
  settings.probePrintNum = normalized.probe.print_num;
  settings.probePortPolicy = normalized.probe.port_policy === "source_override_global" ? "source_override_global" : "fixed_global";
  settings.probeRetryBackoffMs = normalized.probe.retry_policy.backoff_ms;
  settings.probeRetryMaxAttempts = normalized.probe.retry_policy.max_attempts;
  settings.probeRequestHeaders = normalized.probe.request_headers || "";
  settings.probeSNI = normalized.probe.sni || "";
  settings.probeVerifyTLSCertificate = Boolean(normalized.probe.verify_tls_certificate);
  settings.probeSourceColoFilterPhase = normalized.probe.source_colo_filter_phase;
  settings.probeSourcePoolLimit = boundedCount(normalized.probe.source_pool_limit, DEFAULT_SOURCE_POOL_LIMIT, 1, MAX_SOURCE_POOL_LIMIT);
  settings.probeStageLimitStage2 = normalized.probe.stage_limits.stage2;
  settings.probeStageLimitStage3 = normalized.probe.stage_limits.stage3;
  settings.probeStrategy = normalized.probe.strategy;
  settings.probeTcpPort = normalized.probe.tcp_port;
  settings.probeTimeoutStage1Ms = normalized.probe.timeouts.stage1_ms;
  settings.probeTimeoutStage2Ms = normalized.probe.timeouts.stage2_ms;
  settings.probeTraceColoMode = normalized.probe.trace_colo_mode;
  settings.probeTraceURL = normalized.probe.trace_url || "";
  settings.probeDoHURL = normalized.probe.doh_url || DEFAULT_DOH_URL;
  settings.probeECH = normalized.probe.ech;
  settings.probeECHConfig = normalized.probe.ech_config || "";
  settings.probeECHDomain = normalized.probe.ech_domain || DEFAULT_ECH_DOMAIN;
  settings.probeURL = normalized.probe.url || DEFAULT_FILE_TEST_URL;
  settings.probeUserAgent = normalized.probe.user_agent || DEFAULT_PROBE_USER_AGENT;
  settings.proxied = false;
  settings.maintenanceCompletedTaskRetentionDays = nonNegativeCount(normalized.maintenance.completed_task_retention_days, 7);
  settings.maintenanceBackupRetentionDays = positiveCount(normalized.maintenance.backup_retention_days, 30);
  settings.maintenanceBackupMaxFiles = positiveCount(normalized.maintenance.backup_max_files, 5);
  settings.maintenanceBackupMaxTotalMB = positiveCount(normalized.maintenance.backup_max_total_mb, 16);
  const canary = normalized.canary_ops;
  settings.canaryProviderIds = [...canary.provider_ids];
  settings.canaryLevel1IntervalMinutes = nonNegativeCount(canary.level1_interval_minutes, 0);
  if (canary.level1_interval_minutes > 0) {
    settings.canaryLevel1IntervalMinutesDraft = canary.level1_interval_minutes;
  } else if (!Number.isFinite(settings.canaryLevel1IntervalMinutesDraft) || settings.canaryLevel1IntervalMinutesDraft <= 0) {
    settings.canaryLevel1IntervalMinutesDraft = 5;
  }
  settings.canaryLevel1TriggerMode = canary.level1_interval_minutes > 0 ? "interval" : "disabled";
  settings.canaryLevel1FailThreshold = positiveCount(canary.level1_fail_threshold, 3);
  settings.canaryLevel2IntervalMinutes = nonNegativeCount(canary.level2_interval_minutes, 0);
  if (canary.level2_interval_minutes > 0) {
    settings.canaryLevel2IntervalMinutesDraft = canary.level2_interval_minutes;
  } else if (!Number.isFinite(settings.canaryLevel2IntervalMinutesDraft) || settings.canaryLevel2IntervalMinutesDraft <= 0) {
    settings.canaryLevel2IntervalMinutesDraft = 60;
  }
  if (canary.level2_daily_times.length > 0) {
    if (!(settings.canaryLevel2TriggerMode === "daily" && sameStringList(schedulerDailyTimesFromText(settings.canaryLevel2DailyTimes), canary.level2_daily_times))) {
      settings.canaryLevel2DailyTimes = canary.level2_daily_times.join("\n");
    }
    settings.canaryLevel2TriggerMode = "daily";
  } else if (canary.level2_interval_minutes > 0) {
    settings.canaryLevel2DailyTimes = "";
    settings.canaryLevel2TriggerMode = "interval";
  } else if (settings.canaryLevel2TriggerMode === "daily") {
    // 保留正在编辑中的“每日固定时间”模式与未完草稿文本，避免自动保存把输入框弹回关闭。
    settings.canaryLevel2TriggerMode = "daily";
  } else {
    settings.canaryLevel2DailyTimes = "";
    settings.canaryLevel2TriggerMode = "disabled";
  }
  settings.canaryLevel2MinDownloadMBs = asNumber(canary.level2_min_download_mb_s, 0);
  settings.canaryMinKeepIPs = nonNegativeCount(canary.min_keep_ips, 1);
  settings.canaryCooldownMinutes = nonNegativeCount(canary.cooldown_minutes, 30);
  settings.canaryDisableLevel3DuringPeakHours = canary.disable_level3_during_peak_hours;
  settings.schedulerAutoDnsPush = canary.auto_dns_push;
  settings.schedulerAutoGithubExport = canary.auto_github_export;
  if (canary.level3_daily_times.length > 0) {
    if (!(settings.schedulerTriggerMode === "daily" && sameStringList(schedulerDailyTimesFromText(settings.schedulerDailyTimes), canary.level3_daily_times))) {
      settings.schedulerDailyTimes = canary.level3_daily_times.join("\n");
    }
  } else if (settings.schedulerTriggerMode !== "daily") {
    settings.schedulerDailyTimes = "";
  }
  settings.schedulerEnabled = canary.enabled;
  settings.schedulerIntervalMinutes = canary.level3_interval_minutes;
  if (canary.level3_interval_minutes > 0) {
    settings.schedulerIntervalMinutesDraft = canary.level3_interval_minutes;
  } else if (!Number.isFinite(settings.schedulerIntervalMinutesDraft) || settings.schedulerIntervalMinutesDraft <= 0) {
    settings.schedulerIntervalMinutesDraft = 60;
  }
  settings.schedulerSkipIfActive = canary.skip_if_active;
  if (canary.level3_daily_times.length > 0) {
    settings.schedulerTriggerMode = "daily";
  } else if (canary.level3_interval_minutes > 0) {
    settings.schedulerTriggerMode = "interval";
  } else if (settings.schedulerTriggerMode === "daily") {
    // 保留正在编辑中的“每日固定时间”模式与未完草稿文本，避免自动保存把输入框弹回关闭。
    settings.schedulerTriggerMode = "daily";
  } else {
    settings.schedulerTriggerMode = "disabled";
  }
  settings.autoCheckUpdates = normalized.ui.auto_check_updates;
  settings.sourceAutoDetectName = normalized.ui.auto_detect_source_name;
  settings.hideDnsView = normalized.ui.hide_dns_view;
  settings.language = normalized.ui.language || "auto";
  settings.skippedUpdateVersion = normalized.ui.skipped_update_version || "";
  settings.themeDarkStart = normalized.ui.theme_dark_start || "19:00";
  settings.themeLightStart = normalized.ui.theme_light_start || "07:00";
  settings.themeMode = normalized.ui.theme_mode || "auto_time";
  settings.webdavEnabled = normalized.backup.webdav.enabled;
  settings.webdavLastBackupAt = normalized.backup.webdav.last_backup_at;
  settings.webdavLastRestoreAt = normalized.backup.webdav.last_restore_at;
  settings.webdavPassword = normalized.backup.webdav.password;
  settings.webdavRemotePath = normalized.backup.webdav.remote_path || "cfst-gui-config.zip";
  settings.webdavServerURL = normalized.backup.webdav.server_url;
  settings.webdavTimeoutSeconds = normalized.backup.webdav.timeout_seconds || 30;
  settings.webdavUsername = normalized.backup.webdav.username;
  applyDNSProvidersFromSnapshot(normalized);
  sourceGroupIPMode.value = normalized.source_ip_mode;
  sources.value = normalized.sources.map((source) => ({ ...source }));
  if (!deps.isTaskActive() || !isDownloadSpeedTaskConfigCaptured()) {
    captureDownloadSpeedTaskConfig(normalized);
  }
}
