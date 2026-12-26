import type { CloudflareRoutingRuleSnapshot, DNSProviderSnapshot } from "./dns";
import type { AppLanguage, CSVEncoding, DebugLogMode, DebugLogVerbosity, DownloadHTTPProtocol, DownloadSpeedMetric, ExportPortPolicy, ProbeStrategy, SourceColoFilterPhase, SourceIPMode, TelegramRecipientMode, ThemeMode, TraceColoMode } from "./enums";
import type { ProbeNumericTriple, ProbeStageLimits, ProbeThresholds, ProbeTimeouts } from "./probe";
import type { SourceConfig } from "./sources";
import type { UploadNotification } from "./task";

export interface GitHubConfigSnapshot {
  api_base_url?: string;
  branch: string;
  csv_header_template?: string;
  csv_row_template?: string;
  commit_message_template: string;
  enabled: boolean;
  format?: "csv" | "txt" | string;
  last_export_at: string;
  owner: string;
  path_template: string;
  repo: string;
  token: string;
  top_n?: number;
  txt_row_template?: string;
}

export interface SourceProfileItem {
  colo_filter: string;
  colo_filter_mode: "allow" | "deny" | "";
  created_at: string;
  id: string;
  ip_mode: SourceIPMode | "";
  name: string;
  sources: SourceConfig[];
  updated_at: string;
}

export interface SourceProfileStore {
  active_profile_id: string;
  items: SourceProfileItem[];
  schema_version: string;
  updated_at: string;
}

export interface SourceProfileUpdatePayload {
  config_snapshot?: ConfigSnapshot;
  source_profiles: SourceProfileStore;
  sources: SourceConfig[];
}

export interface ConfigSnapshot {
  backup: {
    webdav: {
      enabled: boolean;
      last_backup_at: string;
      last_restore_at: string;
      password: string;
      remote_path: string;
      server_url: string;
      timeout_seconds: number;
      username: string;
    };
  };
  cloudflare: {
    api_token: string;
    comment: string;
    enabled: boolean;
    proxied: boolean;
    record_name: string;
    record_type?: "A" | "AAAA" | "ALL";
    routing_enabled: boolean;
    routing_rules: CloudflareRoutingRuleSnapshot[];
    top_n: number;
    ttl: number;
    zone_id: string;
  };
  dns_providers: DNSProviderSnapshot[];
  github: GitHubConfigSnapshot;
  maintenance: {
    completed_task_retention_days: number;
    backup_retention_days: number;
    backup_max_files: number;
    backup_max_total_mb: number;
  };
  notifications: {
    telegram: {
      api_base_url: string;
      bot_token: string;
      chat_id: string;
      enabled: boolean;
      include_top_n: boolean;
      personal_chat_id: string;
      recipient_mode: TelegramRecipientMode;
      top_n: number;
      top_n_recipient_mode: TelegramRecipientMode;
      upload_recipient_mode: TelegramRecipientMode;
    };
    webhook: {
      enabled: boolean;
      urls: string[];
      dingtalk_url: string;
      dingtalk_secret: string;
      wecom_urls: string[];
      wecom_corp_id: string;
      wecom_agent_id: string;
      wecom_secret: string;
      wecom_mobiles: string[];
      headers: Record<string, string>;
    };
    email: { enabled: boolean; host: string; port: number; username: string; password: string; from: string; to: string[]; use_tls: boolean };
  };
  post_probe_push: {
    cloudflare_enabled: boolean;
    github_enabled: boolean;
  };
  upload: {
    cloudflare: {
      routing_enabled: boolean;
      routing_rules: CloudflareRoutingRuleSnapshot[];
      top_n: number;
    };
    github: {
      top_n: number;
    };
  };
  export: {
    csv_encoding: CSVEncoding;
    file_name?: string;
    file_name_template?: string;
    format?: string;
    github: GitHubConfigSnapshot;
    overwrite?: string;
    port_policy: ExportPortPolicy;
    target_dir: string;
    target_uri?: string;
  };
  probe: {
    concurrency: ProbeNumericTriple;
    mcis: {
      budget: number;
      concurrency: number;
    };
    cooldown_policy: {
      consecutive_failures: number;
      cooldown_ms: number;
    };
    debug: boolean;
    debug_capture_address: string;
    debug_capture_enabled: boolean;
    debug_log_format: string;
    debug_log_mode: DebugLogMode;
    debug_log_verbosity: DebugLogVerbosity;
    disable_download: boolean;
    download_buffer_kb: number;
    download_success_limit: number;
    download_get_concurrency: number;
    download_host_header: string;
    download_http_protocol: DownloadHTTPProtocol;
    download_sni: string;
    download_speed_metric: DownloadSpeedMetric;
    download_speed_sample_interval_ms: number;
    download_time_seconds: number;
    download_url_rotation_on_429: boolean;
    download_urls: string[];
    download_warmup_seconds: number;
    event_throttle_ms: number;
    host_header: string;
    trace_cf_colo: string;
    trace_cf_colo_mode: "allow" | "deny";
    trace_status_code: number;
    max_loss_rate: number;
    min_delay_ms: number;
    ping_times: number;
    print_num: number;
    retry_policy: {
      backoff_ms: number;
      max_attempts: number;
    };
    request_headers: string;
    skip_first_latency_sample: boolean;
    source_colo_filter_phase: SourceColoFilterPhase;
    source_pool_limit: number;
    stage_limits: ProbeStageLimits;
    port_policy: string;
    strategy: ProbeStrategy;
    sni: string;
    verify_tls_certificate: boolean;
    tcp_port: number;
    test_all: boolean;
    thresholds: ProbeThresholds;
    timeouts: ProbeTimeouts;
    trace_colo_mode: TraceColoMode;
    trace_url: string;
    doh_url: string;
    ech: boolean;
    ech_config: string;
    ech_domain: string;
    url: string;
    user_agent: string;
  };
  source_ip_mode: SourceIPMode | "";
  sources: SourceConfig[];
  canary_ops: {
    auto_dns_push: boolean;
    auto_github_export: boolean;
    config_source: string;
    cooldown_minutes: number;
    disable_level3_during_peak_hours: boolean;
    enabled: boolean;
    level1_fail_threshold: number;
    level1_interval_minutes: number;
    level2_daily_times: string[];
    level2_interval_minutes: number;
    level2_min_download_mb_s: number;
    level3_daily_times: string[];
    level3_interval_minutes: number;
    min_keep_ips: number;
    post_run_source_profile_action: string;
    provider_ids: string[];
    skip_if_active: boolean;
  };
  scheduler: {
    auto_dns_push: boolean;
    auto_github_export: boolean;
    config_source: string;
    daily_times: string[];
    enabled: boolean;
    interval_minutes: number;
    post_run_source_profile_action: string;
    skip_if_active: boolean;
  };
  ui: {
    auto_check_updates: boolean;
    auto_detect_source_name: boolean;
    hide_dns_view: boolean;
    language: AppLanguage;
    settings_mode: "basic" | "advanced";
    skipped_update_version: string;
    theme_dark_start: string;
    theme_light_start: string;
    theme_mode: ThemeMode;
  };
}

export interface SchedulerStatus {
  config_source?: string;
  cloudflare_upload_count?: number;
  cooldown_until?: string;
  enabled: boolean;
  last_alert_at?: string;
  last_alert_message?: string;
  last_dns_status: string;
  last_github_status: string;
  last_inspected_count?: number;
  last_message: string;
  last_probe_status: string;
  last_pruned_count?: number;
  last_run_at: string;
  last_run_level?: string;
  last_source_profile_action?: string;
  last_task_id: string;
  last_wakeup_triggered?: boolean;
  level1_fail_counts?: Record<string, number>;
  level1_last_run_at?: string;
  level1_next_run_at?: string;
  level2_last_run_at?: string;
  level2_next_run_at?: string;
  level3_last_run_at?: string;
  level3_next_run_at?: string;
  level3_wakeup_pending?: boolean;
  next_run_at: string;
  next_run_level?: string;
  github_upload_count?: number;
  upload_notification?: UploadNotification | null;
  upload_filtered_count?: number;
  upload_input_count?: number;
  workflow_stage?: string;
}
