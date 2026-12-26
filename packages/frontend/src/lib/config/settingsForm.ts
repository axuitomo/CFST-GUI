// 设置域共享契约：SettingsForm / DnsProviderForm / CloudflareRoutingRuleForm
// 与设置默认值的唯一来源。App.vue 与 SettingsView.vue 原本各持一份，现统一从这里导入。
// 字段类型与 bridge/types 逐字一致；DNSProviderKind 只 re-export，不新造副本。
import { isMaskedTokenValue } from "../bridge/config";
import type { AppLanguage, ColoFilterMode, CSVEncoding, DebugLogMode, DebugLogVerbosity, DNSProviderKind, DownloadSpeedMetric, ExportPortPolicy, ProbeStrategy, SourceColoFilterPhase, TelegramRecipientMode, TraceColoMode } from "../bridge";

export type { DNSProviderKind } from "../bridge";

export type SchedulerTriggerMode = "disabled" | "interval" | "daily";
export type CanaryLevel1TriggerMode = "disabled" | "interval";
export type CanaryLevel2TriggerMode = "disabled" | "interval" | "daily";

export interface CloudflareRoutingRuleForm {
  enabled: boolean;
  filterMode: "allow" | "deny";
  filterTokens: string;
  id: string;
  name: string;
  recordName: string;
  recordType: "A" | "AAAA" | "ALL";
  topN: number;
}

export interface DnsProviderForm {
  allowCNAME: boolean;
  apiKey: string;
  apiSecret: string;
  apiToken: string;
  enabled: boolean;
  id: string;
  label: string;
  maskedKey: string;
  maskedSecret: string;
  maskedToken: string;
  provider: DNSProviderKind;
  recordName: string;
  recordType: "A" | "AAAA" | "ALL";
  routingEnabled: boolean;
  routingRules: CloudflareRoutingRuleForm[];
  subdomain: string;
  subdomainId: number;
  topN: number;
  ttl: number;
  zoneId: string;
}

export interface SettingsForm {
  comment: string;
  dnsProviders: DnsProviderForm[];
  postProbePushCloudflareEnabled: boolean;
  postProbePushGitHubEnabled: boolean;
  telegramAPIBaseURL: string;
  telegramBotToken: string;
  telegramChatId: string;
  telegramIncludeTopN: boolean;
  telegramNotificationEnabled: boolean;
  telegramPersonalChatId: string;
  telegramTopNRecipientMode: TelegramRecipientMode;
  telegramTopN: number;
  telegramUploadRecipientMode: TelegramRecipientMode;
  webhookEnabled: boolean;
  webhookURLs: string;
  webhookDingTalkURL: string;
  webhookDingTalkSecret: string;
  webhookWeComURLs: string;
  webhookWeComCorpID: string;
  webhookWeComAgentID: string;
  webhookWeComSecret: string;
  webhookWeComMobiles: string;
  webhookHeadersJSON: string;
  emailEnabled: boolean;
  emailHost: string;
  emailPort: number;
  emailUsername: string;
  emailPassword: string;
  emailFrom: string;
  emailTo: string;
  emailUseTLS: boolean;
  uploadGitHubTopN: number;
  exportFileName: string;
  exportFileNameTemplate: string;
  githubAPIBaseURL: string;
  githubBranch: string;
  githubCSVHeaderTemplate: string;
  githubCSVRowTemplate: string;
  githubCommitMessageTemplate: string;
  githubFormat: "csv" | "txt";
  githubLastExportAt: string;
  githubOwner: string;
  githubPathTemplate: string;
  githubRepo: string;
  githubToken: string;
  githubTXTRowTemplate: string;
  exportCSVEncoding: CSVEncoding;
  exportOverwrite: string;
  exportPortPolicy: ExportPortPolicy;
  exportTargetDir: string;
  exportTargetUri: string;
  fallbackMinDownloadMBs: number;
  maxTcpLatencyMs: number | null;
  maxLossRate: number;
  minDownloadMBs: number;
  minDelayMs: number;
  probeDebug: boolean;
  probeDebugCaptureAddress: string;
  probeDebugCaptureEnabled: boolean;
  probeDebugLogFormat: string;
  probeDebugLogMode: DebugLogMode;
  probeDebugLogVerbosity: DebugLogVerbosity;
  probeDisableDownload: boolean;
  probeConcurrencyStage1: number;
  probeConcurrencyStage2: number;
  probeConcurrencyStage3: number;
  probeMCISBudget: number;
  probeMCISConcurrency: number;
  probeCooldownFailures: number;
  probeCooldownMs: number;
  probeDownloadBufferKB: number;
  probeDownloadSuccessLimit: number;
  probeDownloadGetConcurrency: number;
  probeDownloadHostHeader: string;
  probeDownloadHTTPProtocol: "auto" | "h1" | "h2" | "h3";
  probeDownloadSNI: string;
  probeDownloadSpeedMetric: DownloadSpeedMetric;
  probeDownloadSpeedSampleIntervalMs: number;
  probeDownloadTimeSeconds: number;
  probeDownloadURLRotationOn429: boolean;
  probeDownloadURLs: string[];
  probeDownloadWarmupSeconds: number;
  probeEventThrottleMs: number;
  probeHostHeader: string;
  probeTraceCfColo: string;
  probeTraceCfColoMode: ColoFilterMode;
  probePingTimes: number;
  probeTcpJitterThresholdMs: number;
  probePrintNum: number;
  probePortPolicy: "source_override_global" | "fixed_global";
  probeRetryBackoffMs: number;
  probeRetryMaxAttempts: number;
  probeRequestHeaders: string;
  probeSNI: string;
  probeSourcePoolLimit: number;
  probeVerifyTLSCertificate: boolean;
  probeSourceColoFilterPhase: SourceColoFilterPhase;
  probeStageLimitStage2: number;
  probeStageLimitStage3: number;
  probeStrategy: ProbeStrategy;
  probeTcpPort: number;
  probeTimeoutStage1Ms: number;
  probeTimeoutStage2Ms: number;
  probeTraceColoMode: TraceColoMode;
  probeTraceURL: string;
  probeDoHURL: string;
  probeECH: boolean;
  probeECHConfig: string;
  probeECHDomain: string;
  probeURL: string;
  probeUserAgent: string;
  proxied: boolean;
  canaryCooldownMinutes: number;
  canaryDisableLevel3DuringPeakHours: boolean;
  canaryLevel1FailThreshold: number;
  canaryLevel1IntervalMinutes: number;
  canaryLevel1TriggerMode: CanaryLevel1TriggerMode;
  canaryLevel2DailyTimes: string;
  canaryLevel2IntervalMinutes: number;
  canaryLevel2MinDownloadMBs: number;
  canaryLevel2TriggerMode: CanaryLevel2TriggerMode;
  canaryMinKeepIPs: number;
  canaryProviderIds: string[];
  schedulerAutoDnsPush: boolean;
  schedulerAutoGithubExport: boolean;
  schedulerDailyTimes: string;
  schedulerEnabled: boolean;
  schedulerIntervalMinutes: number;
  schedulerSkipIfActive: boolean;
  schedulerTriggerMode: SchedulerTriggerMode;
  maintenanceCompletedTaskRetentionDays: number;
  maintenanceBackupRetentionDays: number;
  maintenanceBackupMaxFiles: number;
  maintenanceBackupMaxTotalMB: number;
  autoCheckUpdates: boolean;
  hideDnsView: boolean;
  language: AppLanguage;
  skippedUpdateVersion: string;
  sourceAutoDetectName: boolean;
  themeDarkStart: string;
  themeLightStart: string;
  themeMode: "light" | "dark" | "auto_system_time" | "auto_time";
  webdavEnabled: boolean;
  webdavLastBackupAt: string;
  webdavLastRestoreAt: string;
  webdavPassword: string;
  webdavRemotePath: string;
  webdavServerURL: string;
  webdavTimeoutSeconds: number;
  webdavUsername: string;
}

export const DEFAULT_PROBE_USER_AGENT = "Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:152.0) Gecko/20100101 Firefox/152.0";
export const DEFAULT_FILE_TEST_URL = "https://speed.cloudflare.com/__down?bytes=99999999";
export const DEFAULT_BACKUP_FILE_TEST_URL = "https://st.net24.de5.net/512m";
export const DEFAULT_SECONDARY_BACKUP_FILE_TEST_URL = "https://st.net64.loc.cc/512m";
export const DEFAULT_FILE_TEST_URLS = [DEFAULT_FILE_TEST_URL, DEFAULT_BACKUP_FILE_TEST_URL, DEFAULT_SECONDARY_BACKUP_FILE_TEST_URL] as const;
export const DEFAULT_DOH_URL = "https://dns.alidns.com/dns-query";
export const DEFAULT_ECH_DOMAIN = "cloudflare-ech.com";
export const DEFAULT_DEBUG_LOG_FORMAT = "{ts} [{level}] {event} task={task_id} stage={stage} {message}";
export const DEFAULT_SOURCE_POOL_LIMIT = 65536;
export const MAX_SOURCE_POOL_LIMIT = 1000000;
export const DEFAULT_CLOUDFLARE_TTL = 300;
export const DEFAULT_DNSHE_TTL = 600;
export const DEFAULT_ALIYUN_TTL = 600;
export const DEFAULT_DNSPOD_TTL = 600;
export const MIN_PROBE_PING_TIMES = 2;
export const DEFAULT_MAX_LOSS_RATE = 0.15;
export const MAX_LOSS_RATE = 1;
export { DEFAULT_HTTPING_STATUS_CODE } from "../bridge/config";
// 与后端 task.MaxTraceRoutines / defaultHeadRoutines 对齐：追踪并发上限 100，默认 6。
export const DEFAULT_PROBE_TRACE_THREADS = 6;
export const MAX_PROBE_TRACE_THREADS = 100;

// 与后端 DeriveTraceURL 对齐：把文件测速URL的路径换成 /cdn-cgi/trace。
// 切换「追踪URL」时用它填入标准模式实际使用的端点，避免切过去只剩空地址。
export function deriveTraceURL(rawURL: string) {
  try {
    const url = new URL(rawURL.trim());
    url.pathname = "/cdn-cgi/trace";
    url.search = "";
    url.hash = "";
    return url.toString();
  } catch {
    return "";
  }
}

export function reorderFileTestURLs(urls: readonly string[], fromIndex: number, toIndex: number): string[] {
  if (fromIndex < 0 || toIndex < 0 || fromIndex >= urls.length || toIndex >= urls.length || fromIndex === toIndex) {
    return [...urls];
  }
  const next = [...urls];
  const [moved] = next.splice(fromIndex, 1);
  next.splice(toIndex, 0, moved);
  return next;
}

export function isGitHubConfigured(settings: Pick<SettingsForm, "githubOwner" | "githubRepo" | "githubBranch" | "githubPathTemplate" | "githubToken">) {
  const token = settings.githubToken.trim();
  return Boolean(settings.githubOwner.trim() && settings.githubRepo.trim() && settings.githubBranch.trim() && settings.githubPathTemplate.trim() && token && !isMaskedTokenValue(token));
}

// 设置表单默认值：每次调用返回全新对象，供 reactive() 初始化使用。
export function createDefaultSettingsForm(): SettingsForm {
  return {
    comment: "",
    dnsProviders: [],
    postProbePushCloudflareEnabled: true,
    postProbePushGitHubEnabled: false,
    telegramAPIBaseURL: "",
    telegramBotToken: "",
    telegramChatId: "",
    telegramIncludeTopN: false,
    telegramNotificationEnabled: false,
    telegramPersonalChatId: "",
    telegramTopNRecipientMode: "chat",
    telegramTopN: 5,
    telegramUploadRecipientMode: "chat",
    webhookEnabled: false,
    webhookURLs: "",
    webhookDingTalkURL: "",
    webhookDingTalkSecret: "",
    webhookWeComURLs: "",
    webhookWeComCorpID: "",
    webhookWeComAgentID: "",
    webhookWeComSecret: "",
    webhookWeComMobiles: "",
    webhookHeadersJSON: "{}",
    emailEnabled: false,
    emailHost: "",
    emailPort: 587,
    emailUsername: "",
    emailPassword: "",
    emailFrom: "",
    emailTo: "",
    emailUseTLS: true,
    uploadGitHubTopN: 20,
    exportFileName: "",
    exportFileNameTemplate: "",
    githubAPIBaseURL: "",
    githubBranch: "main",
    githubCSVHeaderTemplate: "",
    githubCSVRowTemplate: "",
    githubCommitMessageTemplate: "CFST results {date} {time}",
    githubFormat: "csv",
    githubLastExportAt: "",
    githubOwner: "",
    githubPathTemplate: "cfst-results/{date}/{time}-{task_id}.csv",
    githubRepo: "",
    githubToken: "",
    githubTXTRowTemplate: "{ip}",
    exportCSVEncoding: "utf-8",
    exportOverwrite: "replace_on_start",
    exportPortPolicy: "separate_column",
    exportTargetDir: "",
    exportTargetUri: "",
    fallbackMinDownloadMBs: 0,
    maxTcpLatencyMs: null,
    maxLossRate: DEFAULT_MAX_LOSS_RATE,
    minDownloadMBs: 0,
    minDelayMs: 0,
    probeDebug: false,
    probeDebugCaptureAddress: "",
    probeDebugCaptureEnabled: false,
    probeDebugLogFormat: "",
    probeDebugLogMode: "structured",
    probeDebugLogVerbosity: "detailed",
    probeDisableDownload: false,
    probeConcurrencyStage1: 200,
    probeConcurrencyStage2: 6,
    probeConcurrencyStage3: 1,
    probeCooldownFailures: 3,
    probeCooldownMs: 250,
    probeDownloadBufferKB: 256,
    probeDownloadSuccessLimit: 0,
    probeDownloadGetConcurrency: 1,
    probeDownloadHostHeader: "",
    probeDownloadHTTPProtocol: "auto",
    probeDownloadSNI: "",
    probeDownloadSpeedMetric: "average",
    probeDownloadSpeedSampleIntervalMs: 1000,
    probeDownloadTimeSeconds: 4,
    probeDownloadURLRotationOn429: true,
    probeDownloadURLs: [...DEFAULT_FILE_TEST_URLS],
    probeDownloadWarmupSeconds: 1,
    probeEventThrottleMs: 100,
    probeHostHeader: "",
    probeTraceCfColo: "",
    probeTraceCfColoMode: "allow",
    probePingTimes: 4,
    probeTcpJitterThresholdMs: 20,
    probePrintNum: 0,
    probePortPolicy: "fixed_global",
    probeRetryBackoffMs: 0,
    probeRetryMaxAttempts: 0,
    probeRequestHeaders: "",
    probeSNI: "",
    probeSourcePoolLimit: DEFAULT_SOURCE_POOL_LIMIT,
    probeVerifyTLSCertificate: false,
    probeSourceColoFilterPhase: "precheck",
    probeStageLimitStage2: 0,
    probeStageLimitStage3: 10,
    probeMCISBudget: 0,
    probeMCISConcurrency: 0,
    probeStrategy: "full",
    probeTcpPort: 443,
    probeTimeoutStage1Ms: 1000,
    probeTimeoutStage2Ms: 1200,
    probeTraceColoMode: "standard",
    probeTraceURL: "",
    probeDoHURL: DEFAULT_DOH_URL,
    probeECH: true,
    probeECHConfig: "",
    probeECHDomain: DEFAULT_ECH_DOMAIN,
    probeURL: DEFAULT_FILE_TEST_URL,
    probeUserAgent: DEFAULT_PROBE_USER_AGENT,
    proxied: false,
    canaryCooldownMinutes: 30,
    canaryDisableLevel3DuringPeakHours: false,
    canaryLevel1FailThreshold: 3,
    canaryLevel1IntervalMinutes: 0,
    canaryLevel1TriggerMode: "disabled",
    canaryLevel2DailyTimes: "",
    canaryLevel2IntervalMinutes: 0,
    canaryLevel2MinDownloadMBs: 0,
    canaryLevel2TriggerMode: "disabled",
    canaryMinKeepIPs: 1,
    canaryProviderIds: [],
    schedulerAutoDnsPush: true,
    schedulerAutoGithubExport: true,
    schedulerDailyTimes: "",
    schedulerEnabled: false,
    schedulerIntervalMinutes: 0,
    schedulerSkipIfActive: true,
    schedulerTriggerMode: "disabled",
    maintenanceCompletedTaskRetentionDays: 7,
    maintenanceBackupRetentionDays: 30,
    maintenanceBackupMaxFiles: 5,
    maintenanceBackupMaxTotalMB: 16,
    autoCheckUpdates: true,
    hideDnsView: false,
    language: "auto",
    skippedUpdateVersion: "",
    sourceAutoDetectName: true,
    themeDarkStart: "19:00",
    themeLightStart: "07:00",
    themeMode: "auto_time",
    webdavEnabled: false,
    webdavLastBackupAt: "",
    webdavLastRestoreAt: "",
    webdavPassword: "",
    webdavRemotePath: "cfst-gui-config.zip",
    webdavServerURL: "",
    webdavTimeoutSeconds: 30,
    webdavUsername: "",
  };
}
