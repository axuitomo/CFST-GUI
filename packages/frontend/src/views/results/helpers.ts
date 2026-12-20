import type { TaskSnapshot } from "../../lib/bridge";
import { taskStageLabel } from "../../lib/app/labels";
import { formatColoCountry, type ColoCountryFormat } from "../../lib/results/coloCountry";
import type { ResultDisplayColumns } from "../../lib/results/columns";
import type { ResultDisplayRow } from "../../lib/results/history";
import { L } from "../../lib/i18n";
import type { MobileMetricKey } from "./types";

export function optionLabel<T extends string>(options: Array<{ label: string; value: T }>, value: T) {
  return options.find((option) => option.value === value)?.label || value;
}

export function inputValue(event: Event) {
  return (event.currentTarget as HTMLInputElement).value;
}

export function selectValue(event: Event) {
  return (event.currentTarget as HTMLSelectElement).value;
}

export function numberInputValue(event: Event) {
  const value = Number.parseInt(inputValue(event) || "0", 10);
  return Number.isFinite(value) ? value : 0;
}

export function resultStatusDotClass(stageStatus: string) {
  if (stageStatus.includes("failed")) {
    return "bg-rose-500";
  }

  if (stageStatus.includes("passed") || stageStatus === "completed") {
    return "bg-emerald-500";
  }

  return "bg-slate-400";
}

export function hasMetricValue(value: number | null | undefined): value is number {
  return typeof value === "number" && Number.isFinite(value);
}

export function formatMetricNumber(value: number | null | undefined) {
  return hasMetricValue(value) ? value.toFixed(2) : "-";
}

export function mobileSpeedToneClass(row: ResultDisplayRow) {
  if (!hasMetricValue(row.download_mbps)) {
    return "text-slate-400";
  }

  if (row.stage_status.includes("failed")) {
    return "text-rose-500";
  }

  return "text-cf";
}

export function resultStageStatusLabel(stageStatus: string) {
  const status = stageStatus.trim();
  if (!status) {
    return "-";
  }

  if (status === "pending") {
    return L("待处理", "Pending");
  }

  if (status === "completed") {
    return L("已完成", "Completed");
  }

  if (status.endsWith("_passed")) {
    return L("{stage}通过", "{stage} passed", { stage: taskStageLabel(status.replace(/_passed$/, "")) });
  }

  if (status.endsWith("_failed")) {
    return L("{stage}失败", "{stage} failed", { stage: taskStageLabel(status.replace(/_failed$/, "")) });
  }

  return taskStageLabel(status);
}

export function mobileMetaText(row: ResultDisplayRow, displayColumns: ResultDisplayColumns, countryFormat: ColoCountryFormat) {
  const parts: string[] = [];
  if (displayColumns.sourceDomain && row.source_domain?.trim()) {
    parts.push(row.source_domain.trim());
  }
  const coloPart = displayColumns.colo && row.colo ? row.colo : "";
  const countryPart = displayColumns.country && row.colo ? formatColoCountry(row.colo, countryFormat) : "";
  if (coloPart && countryPart && countryPart !== "-") {
    parts.push(`${coloPart} · ${countryPart}`);
  } else if (coloPart) {
    parts.push(coloPart);
  } else if (countryPart && countryPart !== "-") {
    parts.push(countryPart);
  }
  if (row.note?.trim()) {
    parts.push(row.note.trim());
  }
  if (displayColumns.sourcePort && typeof row.source_port === "number" && Number.isFinite(row.source_port) && row.source_port > 0) {
    parts.push(L("源 {port}", "Src {port}", { port: row.source_port }));
  }
  if (displayColumns.testPort && typeof row.test_port === "number" && Number.isFinite(row.test_port) && row.test_port > 0) {
    parts.push(String(row.test_port));
  }
  if (parts.length === 0) {
    return resultStageStatusLabel(row.stage_status);
  }
  return parts.join(" · ");
}

export function formatMetric(value: number | null | undefined, suffix = "ms") {
  return typeof value === "number" && Number.isFinite(value) ? `${value.toFixed(2)}${suffix}` : "-";
}

export function formatSpeed(value: number | null | undefined) {
  return typeof value === "number" && Number.isFinite(value) ? `${value.toFixed(2)} MB/s` : "-";
}

export function formatPort(value: number | null | undefined) {
  return typeof value === "number" && Number.isFinite(value) && value > 0 ? String(value) : "-";
}

export function taskContextNumber(snapshot: TaskSnapshot | null, key: string) {
  const value = snapshot?.task_context?.[key];
  const numeric = Number(value);
  return Number.isFinite(numeric) && numeric > 0 ? numeric : null;
}

export function taskContextPorts(snapshot: TaskSnapshot | null) {
  const value = snapshot?.task_context?.source_port_values;
  if (!Array.isArray(value)) {
    return [];
  }
  return value.map((entry) => Number(entry)).filter((entry) => Number.isFinite(entry) && entry > 0);
}

export function taskGroupedPorts(snapshot: TaskSnapshot | null) {
  const value = snapshot?.task_context?.grouped_ports;
  if (!Array.isArray(value)) {
    return [];
  }
  return value.map((entry) => Number(entry)).filter((entry) => Number.isFinite(entry) && entry > 0);
}

export function taskCurrentPortLabel(snapshot: TaskSnapshot | null) {
  const policy = String(snapshot?.task_context?.port_policy || "").trim();
  const currentPort = taskContextNumber(snapshot, "current_test_port");
  if (currentPort) {
    return String(currentPort);
  }
  const groupedPorts = taskGroupedPorts(snapshot);
  if (groupedPorts.length > 1) {
    return L("按端口分组 {ports}", "Grouped by port {ports}", { ports: groupedPorts.join(" / ") });
  }
  if (groupedPorts.length === 1) {
    return String(groupedPorts[0]);
  }
  if (policy === "source_override_global" && taskContextPorts(snapshot).length > 0) {
    return L("源端口 {ports}", "Source port {ports}", { ports: taskContextPorts(snapshot).join(" / ") });
  }
  const globalPort = taskContextNumber(snapshot, "global_tcp_port");
  return globalPort ? String(globalPort) : "-";
}

// 结果行的 key 必须是复合键：同一 IP 会按输入源端口/实际测速端口出现在不同分组里，
// 只用 address 会在桌面表格里撞 key（Vue 复用错行、切换排序后行内容错位）。
export function resultRowKey(row: ResultDisplayRow, index: number) {
  return [row.address, row.source_port ?? "", row.test_port ?? "", row.stage_status || "", index].join("|");
}

export function visibleMobileMetricKeys(displayColumns: ResultDisplayColumns): MobileMetricKey[] {
  const keys: MobileMetricKey[] = [];
  if (displayColumns.tcp) {
    keys.push("tcp");
  }
  if (displayColumns.trace) {
    keys.push("trace");
  }
  if (displayColumns.avgSpeed) {
    keys.push("avgSpeed");
  }
  if (displayColumns.maxSpeed) {
    keys.push("maxSpeed");
  }
  return keys;
}

export function mobileMetricGridClassFor(metrics: MobileMetricKey[]) {
  const count = metrics.length;
  if (count <= 1) {
    return "mt-3 grid grid-cols-1 border-t border-slate-100";
  }
  if (count === 2) {
    return "mt-3 grid grid-cols-2 border-t border-slate-100 sm:grid-cols-2";
  }
  if (count === 3) {
    return "mt-3 grid grid-cols-2 border-t border-slate-100 sm:grid-cols-3";
  }
  return "mt-3 grid grid-cols-2 border-t border-slate-100 sm:grid-cols-4";
}

export function mobileMetricCellClassFor(metrics: MobileMetricKey[], key: MobileMetricKey) {
  const idx = metrics.indexOf(key);
  const total = metrics.length;
  if (idx < 0 || total <= 1) {
    return "min-w-0 py-2.5";
  }
  const classes = ["min-w-0 py-2.5"];
  if (idx % 2 === 0 && idx + 1 < total) {
    classes.push("border-r border-slate-100 pr-3");
  } else if (idx % 2 === 1) {
    classes.push("pl-3");
  }
  if (total > 2 && idx < 2) {
    classes.push("border-b border-slate-100 sm:border-b-0");
  }
  if (idx < total - 1) {
    classes.push("sm:border-r sm:border-slate-100");
  } else {
    classes.push("sm:border-r-0");
  }
  if (idx === 0) {
    classes.push("sm:pl-0 sm:pr-3");
  } else if (idx === total - 1) {
    classes.push("sm:pl-3 sm:pr-0");
  } else {
    classes.push("sm:px-3");
  }
  return classes.join(" ");
}
