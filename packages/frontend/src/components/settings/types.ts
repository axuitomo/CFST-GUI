import type { ColoFilterMode, TelegramRecipientMode } from "../../lib/bridge";
import type { DnsProviderForm } from "../../lib/config/settingsForm";

export interface SettingsUpdateState {
  assetName: string;
  bytesDownloaded: number;
  checkedAt: string;
  dockerImage: string;
  downloadPath: string;
  installStarted: boolean;
  installMode: string;
  installing: boolean;
  latestVersion: string;
  message: string;
  nextAction: string;
  platformSupported: boolean;
  progressPercent: number;
  releaseUrl: string;
  status: "idle" | "checking" | "available" | "latest" | "installing" | "ready" | "failed";
  totalBytes: number;
  updateAvailable: boolean;
}

export interface SettingsTimestampFormatOptions {
  fallback?: string;
  includeDate?: boolean;
  includeOffset?: boolean;
  includeSeconds?: boolean;
}

export type SettingsSectionKey = "updates" | "viewport" | "appearance" | "storage" | "colo" | "hideUi" | "backup" | "sources" | "cloudflare" | "probe" | "canaryOps" | "export" | "github" | "postPush" | "protection" | "debug" | "telegram" | "tls" | "dns" | "webhook";

export interface SettingsSectionController {
  isOpen: (section: SettingsSectionKey) => boolean;
  isMounted: (section: SettingsSectionKey) => boolean;
  syncOpen: (section: SettingsSectionKey, event: Event) => void;
  pinnedHelpSection: string | null;
  toggleHelp: (key: string) => void;
}

export const REQUEST_HEADERS_TEMPLATE = ["Accept: */*", "Accept-Language: zh-CN,zh;q=0.9,en;q=0.8", "Cache-Control: no-cache", "Pragma: no-cache", "DNT: 1", "Sec-Fetch-Dest: empty", "Sec-Fetch-Mode: cors", "Sec-Fetch-Site: none"].join("\n");

export const DOH_PRESETS = [
  { id: "alidns", label: "阿里 DoH（dns.alidns.com）", url: "https://dns.alidns.com/dns-query" },
  { id: "dohpub", label: "DoH.pub（sm2.doh.pub）", url: "https://sm2.doh.pub/dns-query" },
  { id: "cloudflare", label: "Cloudflare（cloudflare-dns.com）", url: "https://cloudflare-dns.com/dns-query" },
] as const;

export const DOH_PRESET_SHORT_LABELS: Record<string, string> = { alidns: "阿里 DoH", cloudflare: "Cloudflare", dohpub: "DoH.pub" };

export const TTL_OPTIONS = [
  { label: "1分钟", value: 60 },
  { label: "5分钟", value: 300 },
  { label: "10分钟", value: 600 },
];

export function coloModeLabel(mode: ColoFilterMode) {
  return mode === "deny" ? "黑名单" : "白名单";
}

export function statusText(value: string) {
  const labels: Record<string, string> = {
    aborted: "熔断/终止",
    canceled: "已终止",
    cancelled: "已终止",
    completed: "完成",
    failed: "失败",
    half_success: "半成功",
    no_results: "无合格结果",
    partial: "部分成功",
    running: "执行中",
    skipped: "跳过",
    unsupported: "未接入",
  };
  return value ? labels[value] || value : "未运行";
}

export function workflowLabel(value: string) {
  const labels: Record<string, string> = {
    aborted: "已终止",
    canary_level1: "1 级边缘巡检",
    canary_level2: "2 级线上测速",
    canary_level3: "3 级全量补货",
    canary_level3_replenish: "3 级全量补货",
    canceled: "已终止",
    cancelled: "已终止",
    completed: "完成",
    dns: "推送 DNS 记录",
    dns_read_failed: "DNS 读取失败",
    draft: "草稿配置",
    draft_preferred: "草稿优先",
    formal: "正式配置",
    github: "导出 GitHub",
    level1: "1 级（轻量边缘巡检）",
    level2: "2 级（线上 IP 完整测速）",
    level3: "3 级（全量补货）",
    load_config_failed: "读取配置失败",
    post_run_source_profiles: "更新最近运行输入组",
    probe: "3 级全量测速",
    probe_failed: "测速失败",
    replenish: "3 级全量补货",
    saved: "正式配置",
    scheduled: "3 级定时任务",
    skipped: "跳过",
    speedtest: "2 级线上测速",
    update_recent_run_source_profile: "更新最近运行输入组",
    upload_selection_failed: "上传筛选失败",
  };
  return value ? labels[value] || value : "-";
}

export function schedulerMessageText(value?: string) {
  const trimmed = (value || "").trim();
  if (!trimmed) return "尚无运维记录";
  if (trimmed === "定时任务未启用。" || trimmed === "定时任务未启用") {
    return "金丝雀运维未启用。";
  }
  return trimmed;
}

export function canaryProviderDisplayTitle(entry: DnsProviderForm) {
  const name = entry.label.trim() || entry.provider.toUpperCase();
  const target = entry.recordName.trim() || entry.subdomain.trim();
  return target ? `${name}（${target}）` : name;
}

export function canaryProviderScopeSummary(entry: DnsProviderForm) {
  const hasPrimary = Boolean(entry.recordName.trim()) || (entry.provider === "dnshe" && (Boolean(entry.subdomain.trim()) || entry.subdomainId > 0));
  const routeCount = entry.routingEnabled ? entry.routingRules.filter((rule) => rule.enabled && rule.recordName.trim()).length : 0;
  let scopeText = "未配置目标域名";
  if (hasPrimary && routeCount > 0) {
    scopeText = `主域名 + ${routeCount} 条已启用分流规则`;
  } else if (hasPrimary) {
    scopeText = "仅主域名";
  } else if (routeCount > 0) {
    scopeText = `仅 ${routeCount} 条已启用分流规则`;
  }
  const cnameText = entry.allowCNAME ? "已开启允许修改 CNAME，遇 CNAME 触发 3 级替换" : "未开启允许修改 CNAME，遇 CNAME 跳过";
  return `${scopeText} · ${cnameText}`;
}

export function telegramRecipientModeText(mode: TelegramRecipientMode) {
  const labels: Record<TelegramRecipientMode, string> = {
    both: "个人+群组/频道",
    chat: "群组/频道",
    personal: "仅个人",
  };
  return labels[mode] || labels.chat;
}

export function isMaskedSecretValue(value: string) {
  return value.includes("...") || value.includes("***") || /^\*+$/.test(value);
}

export function formatSettingsTimestamp(formatTimestamp: (value: string, options?: SettingsTimestampFormatOptions) => string, value: string, fallback = "未记录时间") {
  return value.trim() ? formatTimestamp(value) : fallback;
}
