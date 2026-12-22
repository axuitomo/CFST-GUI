import type { SourceConfig, SourceIPMode } from "../bridge/types";
import { L } from "../i18n";

export type SourceGroupIPMode = SourceIPMode | "";

const BUILTIN_SOURCE_PROFILE_LABELS: Record<string, { zh: string; en: string }> = {
  "source-profile-default-v4": { zh: "默认组V4", en: "Default Group V4" },
  "source-profile-default-v6": { zh: "默认组V6", en: "Default Group V6" },
  "source-profile-recent-run": { zh: "最近运行输入源", en: "Recent Run Sources" },
  "source-profile-default": { zh: "默认输入源", en: "Default Sources" },
};

export function localizeBuiltinSourceProfileName(id: string, rawName: string): string {
  const builtin = BUILTIN_SOURCE_PROFILE_LABELS[id.trim()];
  if (!builtin) {
    return rawName;
  }
  const trimmed = rawName.trim();
  if (!trimmed || trimmed === builtin.zh || trimmed === builtin.en) {
    return L(builtin.zh, builtin.en);
  }
  return rawName;
}

// 空模式只用于保留旧配置里混用的模式；用户明确选择后，全组统一。
export function resolveSourceGroupIPMode(value: unknown, sources: Pick<SourceConfig, "ip_mode">[]): SourceGroupIPMode {
  const explicit = String(value ?? "")
    .trim()
    .toLowerCase();
  if (explicit === "traverse" || explicit === "mcis") return explicit;
  const modes = new Set(sources.map((source) => (source.ip_mode === "mcis" ? "mcis" : "traverse")));
  return modes.size > 1 ? "" : modes.has("mcis") ? "mcis" : "traverse";
}

export function sourceInputIssue(source: Pick<SourceConfig, "kind" | "content" | "path" | "url">): string {
  if (source.kind === "inline") return source.content.trim() ? "" : L("请粘贴 IP、CIDR 或域名，每行一条。", "Paste IPs, CIDRs, or domains, one per line.");
  if (source.kind === "file") return source.path.trim() ? "" : L("请选择文件或填写文件路径。", "Choose a file or enter a file path.");
  const value = source.url.trim();
  if (!value) return L("请填写来源链接，例如 https://example.com/ips.txt。", "Enter a source URL, e.g. https://example.com/ips.txt.");
  if (/^sub:\/\//i.test(value)) {
    return L("sub:// 为节点订阅链接，不提供纯 IP 或域名列表，请改用优选IP或优选域名中的 .txt / API 链接。", "sub:// is a node subscription link and does not provide plain IP/domain lists. Use a .txt or API link instead.");
  }
  try {
    const url = new URL(value.startsWith("//") ? `https:${value}` : value.includes("://") ? value : `https://${value}`);
    if (!["http:", "https:"].includes(url.protocol) || !url.hostname || /\s/.test(value)) {
      return L("链接必须是有效的 HTTP 或 HTTPS 地址。", "URL must be a valid HTTP or HTTPS address.");
    }
    return "";
  } catch {
    return L("链接格式不正确，请检查主机名和地址。", "Invalid URL format; check the hostname and address.");
  }
}

export function duplicateSourceUrlIssueText(): string {
  return L("该链接与其它输入源重复，同一链接只保留一个，请删除或修改其中一个。", "This URL duplicates another source. Remove or edit one of them.");
}

// 同链接判定做常见等价归一：忽略 http(s):// 与 // 前缀、#fragment、路径末尾斜杠与大小写差异。
function sourceUrlKey(value: string): string {
  const trimmed = value.trim();
  if (!trimmed) return "";
  const normalizedInput = trimmed.startsWith("//") ? `https:${trimmed}` : trimmed.includes("://") ? trimmed : `https://${trimmed}`;
  try {
    const url = new URL(normalizedInput);
    if (!["http:", "https:"].includes(url.protocol) || !url.hostname) {
      return trimmed
        .replace(/^(?:https?:)?\/\//i, "")
        .replace(/#.*$/, "")
        .replace(/\/+$/, "")
        .toLowerCase();
    }
    const host = url.host.toLowerCase();
    const path = url.pathname.replace(/\/+$/, "").toLowerCase();
    const search = url.search.toLowerCase();
    return `${host}${path}${search}`;
  } catch {
    return trimmed
      .replace(/^(?:https?:)?\/\//i, "")
      .replace(/#.*$/, "")
      .replace(/\/+$/, "")
      .toLowerCase();
  }
}

// 返回“与前面某个输入源链接相同”的来源 ID；第一个出现的来源保留。
export function duplicateSourceUrlIds(sources: Pick<SourceConfig, "id" | "kind" | "url">[]): Set<string> {
  const seen = new Set<string>();
  const duplicates = new Set<string>();
  for (const source of sources) {
    if (source.kind !== "url") continue;
    const key = sourceUrlKey(source.url);
    if (!key) continue;
    if (seen.has(key)) duplicates.add(source.id);
    else seen.add(key);
  }
  return duplicates;
}
export function sourcePreviewKey(source: SourceConfig, groupColoFilter = "", groupColoFilterMode: "allow" | "deny" | "" = ""): string {
  const activeTarget = source.kind === "inline" ? source.content.trim() : source.kind === "file" ? source.path.trim() : source.url.trim();
  return JSON.stringify([source.kind, activeTarget, source.ip_mode, source.colo_filter.trim(), source.colo_filter_mode, groupColoFilter.trim(), groupColoFilterMode]);
}
