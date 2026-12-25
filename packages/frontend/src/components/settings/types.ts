import type { ColoFilterMode, TelegramRecipientMode } from "../../lib/bridge";
import type { DnsProviderForm } from "../../lib/config/settingsForm";
import { L } from "../../lib/i18n";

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

export type SettingsSectionKey = "about" | "updates" | "viewport" | "appearance" | "storage" | "colo" | "hideUi" | "backup" | "sources" | "cloudflare" | "probe" | "canaryOps" | "export" | "github" | "postPush" | "protection" | "debug" | "telegram" | "tls" | "dns" | "webhook";

export interface SettingsSectionController {
  isOpen: (section: SettingsSectionKey) => boolean;
  isMounted: (section: SettingsSectionKey) => boolean;
  open: (section: SettingsSectionKey) => void;
  syncOpen: (section: SettingsSectionKey, event: Event) => void;
  pinnedHelpSection: string | null;
  toggleHelp: (key: string) => void;
}

export const REQUEST_HEADERS_TEMPLATE = ["Accept: */*", "Accept-Language: zh-CN,zh;q=0.9,en;q=0.8", "Cache-Control: no-cache", "Pragma: no-cache", "DNT: 1", "Sec-Fetch-Dest: empty", "Sec-Fetch-Mode: cors", "Sec-Fetch-Site: none"].join("\n");

export function dohPresets() {
  return [
    { id: "alidns", label: L("阿里 DoH（dns.alidns.com）", "AliDNS DoH (dns.alidns.com)"), url: "https://dns.alidns.com/dns-query" },
    { id: "dohpub", label: L("DoH.pub（sm2.doh.pub）", "DoH.pub (sm2.doh.pub)"), url: "https://sm2.doh.pub/dns-query" },
    { id: "cloudflare", label: L("Cloudflare（cloudflare-dns.com）", "Cloudflare (cloudflare-dns.com)"), url: "https://cloudflare-dns.com/dns-query" },
  ] as const;
}

export function dohPresetShortLabel(id: string): string {
  if (id === "alidns") return L("阿里 DoH", "AliDNS DoH");
  if (id === "cloudflare") return "Cloudflare";
  if (id === "dohpub") return "DoH.pub";
  return L("自定义 DoH", "Custom DoH");
}

export function ttlOptions() {
  return [
    { label: L("1分钟", "1 min"), value: 60 },
    { label: L("5分钟", "5 min"), value: 300 },
    { label: L("10分钟", "10 min"), value: 600 },
  ];
}

export function coloModeLabel(mode: ColoFilterMode) {
  return mode === "deny" ? L("黑名单", "Denylist") : L("白名单", "Allowlist");
}

export function statusText(value: string) {
  const labels: Record<string, string> = {
    aborted: L("熔断/终止", "Aborted"),
    canceled: L("已终止", "Cancelled"),
    cancelled: L("已终止", "Cancelled"),
    completed: L("完成", "Completed"),
    failed: L("失败", "Failed"),
    half_success: L("半成功", "Partial Success"),
    no_results: L("无合格结果", "No Qualified Results"),
    partial: L("部分成功", "Partially Succeeded"),
    running: L("执行中", "Running"),
    skipped: L("跳过", "Skipped"),
    unsupported: L("未接入", "Not Connected"),
  };
  return value ? labels[value] || value : L("未运行", "Idle");
}

export function workflowLabel(value: string) {
  const labels: Record<string, string> = {
    aborted: L("已终止", "Aborted"),
    canary_level1: L("1 级边缘巡检", "Level 1 Edge Check"),
    canary_level2: L("2 级线上测速", "Level 2 Live Speedtest"),
    canary_level3: L("3 级全量补货", "Level 3 Full Replenish"),
    canary_level3_replenish: L("3 级全量补货", "Level 3 Full Replenish"),
    canceled: L("已终止", "Cancelled"),
    cancelled: L("已终止", "Cancelled"),
    completed: L("完成", "Completed"),
    dns: L("推送 DNS 记录", "Push DNS Records"),
    dns_read_failed: L("DNS 读取失败", "DNS Read Failed"),
    draft: L("草稿配置", "Draft Config"),
    draft_preferred: L("草稿优先", "Draft Preferred"),
    formal: L("正式配置", "Saved Config"),
    github: L("导出 GitHub", "Export GitHub"),
    level1: L("1 级（轻量边缘巡检）", "Level 1 (Light Edge Check)"),
    level2: L("2 级（线上 IP 完整测速）", "Level 2 (Live IP Full Probe)"),
    level3: L("3 级（全量补货）", "Level 3 (Full Replenish)"),
    load_config_failed: L("读取配置失败", "Load Config Failed"),
    post_run_source_profiles: L("更新最近运行输入组", "Update Recent Run Profile"),
    probe: L("3 级全量测速", "Level 3 Full Probe"),
    probe_failed: L("测速失败", "Probe Failed"),
    replenish: L("3 级全量补货", "Level 3 Full Replenish"),
    saved: L("正式配置", "Saved Config"),
    scheduled: L("3 级定时任务", "Level 3 Scheduled"),
    skipped: L("跳过", "Skipped"),
    speedtest: L("2 级线上测速", "Level 2 Speedtest"),
    start_failed: L("后台启动被拦截", "Background start blocked"),
    update_recent_run_source_profile: L("更新最近运行输入组", "Update Recent Run Profile"),
    upload_selection_failed: L("上传筛选失败", "Upload Filter Failed"),
  };
  return value ? labels[value] || value : "-";
}

export function schedulerMessageText(value?: string) {
  const trimmed = (value || "").trim();
  if (!trimmed) return L("尚无运维记录", "No operations recorded yet");
  if (trimmed === "定时任务未启用。" || trimmed === "定时任务未启用" || trimmed === "Scheduler is disabled.") {
    return L("金丝雀运维未启用。", "Canary Ops is disabled.");
  }
  return trimmed;
}

export function canaryProviderDisplayTitle(entry: DnsProviderForm) {
  const name = entry.label.trim() || entry.provider.toUpperCase();
  const target = entry.recordName.trim() || entry.subdomain.trim();
  return target ? L("{name}（{target}）", "{name} ({target})", { name, target }) : name;
}

export function canaryProviderTags(entry: DnsProviderForm) {
  const hasPrimary = Boolean(entry.recordName.trim()) || (entry.provider === "dnshe" && (Boolean(entry.subdomain.trim()) || entry.subdomainId > 0));
  const routeCount = entry.routingEnabled ? entry.routingRules.filter((rule) => rule.enabled && rule.recordName.trim()).length : 0;
  let scopeLabel = L("未配置目标域名", "No target domain");
  if (hasPrimary && routeCount > 0) {
    scopeLabel = L("主域名 + {count} 分流", "Primary + {count} routing", { count: routeCount });
  } else if (hasPrimary) {
    scopeLabel = L("仅主域名", "Primary only");
  } else if (routeCount > 0) {
    scopeLabel = L("{count} 条分流", "{count} routing rules", { count: routeCount });
  }
  return {
    cnameLabel: entry.allowCNAME ? L("替换 CNAME", "Replace CNAME") : L("跳过 CNAME", "Skip CNAME"),
    cnameOverwrite: entry.allowCNAME,
    scopeLabel,
  };
}

export function canaryProviderScopeSummary(entry: DnsProviderForm) {
  const hasPrimary = Boolean(entry.recordName.trim()) || (entry.provider === "dnshe" && (Boolean(entry.subdomain.trim()) || entry.subdomainId > 0));
  const routeCount = entry.routingEnabled ? entry.routingRules.filter((rule) => rule.enabled && rule.recordName.trim()).length : 0;
  let scopeText = L("未配置目标域名", "No target domain configured");
  if (hasPrimary && routeCount > 0) {
    scopeText = L("主域名 + {count} 条已启用分流规则", "Primary + {count} active routing rule(s)", { count: routeCount });
  } else if (hasPrimary) {
    scopeText = L("仅主域名", "Primary domain only");
  } else if (routeCount > 0) {
    scopeText = L("仅 {count} 条已启用分流规则", "{count} active routing rule(s) only", { count: routeCount });
  }
  const cnameText = entry.allowCNAME ? L("已开启允许修改 CNAME，遇 CNAME 触发 3 级替换", "CNAME overwrite enabled; Level 3 replaces CNAME") : L("未开启允许修改 CNAME，遇 CNAME 跳过", "CNAME overwrite disabled; skips CNAME");
  return `${scopeText} · ${cnameText}`;
}
export function telegramRecipientModeText(mode: TelegramRecipientMode) {
  const labels: Record<TelegramRecipientMode, string> = {
    both: L("个人+群组/频道", "Personal + Group/Channel"),
    chat: L("群组/频道", "Group/Channel"),
    personal: L("仅个人", "Personal Only"),
  };
  return labels[mode] || labels.chat;
}

export function isMaskedSecretValue(value: string) {
  return value.includes("...") || value.includes("***") || /^\*+$/.test(value);
}

export function formatSettingsTimestamp(formatTimestamp: (value: string, options?: SettingsTimestampFormatOptions) => string, value: string, fallback = L("未记录时间", "Not recorded")) {
  return value.trim() ? formatTimestamp(value) : fallback;
}
