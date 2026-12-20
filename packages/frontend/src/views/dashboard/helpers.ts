import type { TaskSnapshot, TaskTone } from "../../lib/bridge";
import { L } from "../../lib/i18n";
import type { MCISProgressState } from "../../composables/useProbeTask";
import type { ProbeConfigSummary } from "./types";

export function toneDotClass(tone: TaskTone) {
  if (tone === "completed" || tone === "partial") {
    return "bg-emerald-500";
  }

  if (tone === "failed") {
    return "bg-rose-500";
  }

  if (tone === "cooling" || tone === "warning") {
    return "bg-amber-400";
  }

  if (tone === "running" || tone === "preparing") {
    return "bg-primary";
  }

  return "bg-slate-400";
}

/** 不可用的动作降为 ghost：四个饱和色按钮并排时，唯一的可用项反而要靠用户自己找。 */
export function actionButtonClass(enabled: boolean, variant: string) {
  return enabled ? `ui-button ${variant}` : "ui-button ui-button-ghost";
}

export function formatSpeed(value: number | null) {
  return typeof value === "number" && Number.isFinite(value) ? `${value.toFixed(2)} MB/s` : "-";
}

export function formatDuration(milliseconds: number) {
  const totalSeconds = Math.max(0, Math.round(milliseconds / 1000));
  const minutes = Math.floor(totalSeconds / 60);
  const seconds = totalSeconds % 60;
  return `${String(minutes).padStart(2, "0")}:${String(seconds).padStart(2, "0")}`;
}

export function mcisEstimatedRemainingMS(mcisProgress: MCISProgressState) {
  if (mcisProgress.completed <= 0 || mcisProgress.total <= mcisProgress.completed || mcisProgress.elapsedMs <= 0) {
    return 0;
  }
  return Math.round((mcisProgress.elapsedMs / mcisProgress.completed) * (mcisProgress.total - mcisProgress.completed));
}

export function taskContextNumber(taskSnapshot: TaskSnapshot | null, key: string) {
  const value = taskSnapshot?.task_context?.[key];
  const numeric = Number(value);
  return Number.isFinite(numeric) && numeric > 0 ? numeric : null;
}

export function taskContextString(taskSnapshot: TaskSnapshot | null, key: string) {
  const value = taskSnapshot?.task_context?.[key];
  return typeof value === "string" && value.trim() ? value.trim() : "";
}

export function taskContextPorts(taskSnapshot: TaskSnapshot | null) {
  const value = taskSnapshot?.task_context?.source_port_values;
  if (!Array.isArray(value)) {
    return [];
  }
  return value.map((entry) => Number(entry)).filter((entry) => Number.isFinite(entry) && entry > 0);
}

export function taskGroupedPorts(taskSnapshot: TaskSnapshot | null) {
  const value = taskSnapshot?.task_context?.grouped_ports;
  if (!Array.isArray(value)) {
    return [];
  }
  return value.map((entry) => Number(entry)).filter((entry) => Number.isFinite(entry) && entry > 0);
}

export function normalizedPositivePort(value: number | null | undefined) {
  const numeric = Number(value);
  return Number.isFinite(numeric) && numeric > 0 ? numeric : null;
}

export function resolvedGlobalPort(taskSnapshot: TaskSnapshot | null, probeConfig: ProbeConfigSummary) {
  return taskContextNumber(taskSnapshot, "global_tcp_port") || normalizedPositivePort(probeConfig.tcpPort);
}

export function resolvedPortPolicy(taskSnapshot: TaskSnapshot | null, probeConfig: ProbeConfigSummary) {
  const policy = taskContextString(taskSnapshot, "port_policy");
  return policy || probeConfig.portPolicy || "fixed_global";
}

export function taskCurrentPortLabel(taskSnapshot: TaskSnapshot | null, probeConfig: ProbeConfigSummary) {
  const policy = resolvedPortPolicy(taskSnapshot, probeConfig);
  const currentPort = taskContextNumber(taskSnapshot, "current_test_port");
  if (currentPort) {
    return String(currentPort);
  }
  const groupedPorts = taskGroupedPorts(taskSnapshot);
  if (groupedPorts.length > 1) {
    return L("按端口分组 {ports}", "Grouped by port {ports}", { ports: groupedPorts.join(" / ") });
  }
  if (groupedPorts.length === 1) {
    return String(groupedPorts[0]);
  }
  if (policy === "source_override_global" && taskContextPorts(taskSnapshot).length > 0) {
    return L("源端口 {ports}", "Source port {ports}", { ports: taskContextPorts(taskSnapshot).join(" / ") });
  }
  const globalPort = resolvedGlobalPort(taskSnapshot, probeConfig);
  return globalPort ? String(globalPort) : "-";
}

export function portPolicyLabel(policy: string) {
  if (policy === "fixed_global") {
    return L("固定测速端口", "Fixed Probe Port");
  }
  return policy === "source_override_global" ? L("输入源端口优先", "Prefer Source Port") : policy || "-";
}
