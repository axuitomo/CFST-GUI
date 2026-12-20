import type { ColoFilterMode } from "../../lib/bridge";
import type { SourceGroupIPMode } from "../../lib/sources/groups";
import { L } from "../../lib/i18n";
import type { PreviewState, SourceEntry, SourceProfileItem, TimestampFormatOptions } from "./types";

export function sourceTypeLabel(kind: SourceEntry["kind"]) {
  if (kind === "inline") {
    return L("手动输入", "Inline");
  }
  if (kind === "file") {
    return L("本地文件", "Local File");
  }
  return L("URL 列表", "URL List");
}

export function sourceFieldLabel(kind: SourceEntry["kind"]) {
  if (kind === "inline") {
    return L("输入内容", "Content");
  }
  if (kind === "file") {
    return L("文件路径", "File Path");
  }
  return "URL";
}

export function sourceGroupSummaryText(groupIpMode: SourceGroupIPMode, groupColoFilter: string, groupColoFilterMode: ColoFilterMode | "", sourceCount: number) {
  const mode = groupIpMode === "mcis" ? L("MICS 抽样", "MCIS Sampling") : groupIpMode ? L("逐个检查", "Check One by One") : L("模式待统一", "Mode Unaligned");
  const filter = groupColoFilter.trim();
  const colo = filter ? `${groupColoFilterMode === "deny" ? L("黑名单", "Blocklist") : L("白名单", "Allowlist")} ${filter}` : L("不限节点", "Any COLO");
  return L("{mode} · {colo} · {count} 个源", "{mode} · {colo} · {count} sources", { mode, colo, count: sourceCount });
}

export function numberArray(value: unknown) {
  return Array.isArray(value) ? value.map((entry) => Number(entry)).filter((entry) => Number.isFinite(entry) && entry > 0) : [];
}

export function sourcePortSummaryText(preview: PreviewState) {
  const summary = preview.portSummary || {};
  const policy = String(summary.port_policy || "").trim();
  const globalPort = Number(summary.global_tcp_port);
  const currentPort = Number(summary.current_test_port);
  const sourcePorts = numberArray(summary.source_port_values);
  const groupedPorts = numberArray(summary.grouped_ports);
  if (policy === "fixed_global") {
    if (sourcePorts.length > 0) {
      return L("检测到源端口 {ports}，当前使用固定端口 {global}", "Detected source ports {ports}; using fixed port {global}", {
        ports: sourcePorts.join(" / "),
        global: Number.isFinite(globalPort) && globalPort > 0 ? globalPort : "-",
      });
    }
    return Number.isFinite(globalPort) && globalPort > 0 ? L("当前使用固定端口 {global}", "Using fixed port {global}", { global: globalPort }) : "";
  }
  if (groupedPorts.length > 1) {
    const sourceText = sourcePorts.length > 0 ? L("源端口 {ports}，", "Source ports {ports}, ", { ports: sourcePorts.join(" / ") }) : "";
    return L("{source}按端口分组 {grouped}", "{source}grouped by port {grouped}", {
      source: sourceText,
      grouped: groupedPorts.join(" / "),
    });
  }
  if (sourcePorts.length > 0) {
    return L("源端口 {ports}，当前测试端口 {current}", "Source ports {ports}, active test port {current}", {
      ports: sourcePorts.join(" / "),
      current: Number.isFinite(currentPort) && currentPort > 0 ? currentPort : sourcePorts[0],
    });
  }
  if (Number.isFinite(globalPort) && globalPort > 0) {
    return L("回退全局端口 {global}", "Fallback global port {global}", { global: globalPort });
  }
  return "";
}

export function sourcePreviewSummary(preview: PreviewState | undefined) {
  if (!preview) {
    return "";
  }
  const invalid = preview.invalidCount > 0 ? L("，忽略 {count} 条", ", ignored {count}", { count: preview.invalidCount }) : "";
  const portSummary = sourcePortSummaryText(preview);
  return L("预览结果：{total} 条{invalid}{port}", "Preview: {total}{invalid}{port}", {
    total: preview.totalCount,
    invalid,
    port: portSummary ? L("，{summary}", ", {summary}", { summary: portSummary }) : "",
  });
}

export function sourcePreviewButtonLabel(requestState: string, hasPreview: boolean, previewVisible: boolean) {
  if (requestState) {
    return L("加载中", "Loading");
  }

  if (!hasPreview) {
    return L("检查并预览", "Check & Preview");
  }

  return previewVisible ? L("隐藏", "Hide") : L("显示", "Show");
}

export function sourceProfileSourceCount(profile: SourceProfileItem) {
  return L("{count} 个输入源", "{count} sources", { count: profile.sources.length });
}

export function sourceProfileSourceNames(profile: SourceProfileItem) {
  if (profile.sources.length === 0) {
    return L("无输入源", "No sources");
  }

  return profile.sources.map((source, index) => source.name.trim() || L("输入源 {index}", "Source {index}", { index: index + 1 })).join(L("、", ", "));
}

export function sourceProfileSavedAt(profile: SourceProfileItem, formatTimestamp: (value: string, options?: TimestampFormatOptions) => string) {
  const value = profile.updated_at || profile.created_at;
  return value.trim() ? formatTimestamp(value) : L("未记录保存时间", "Save time not recorded");
}
