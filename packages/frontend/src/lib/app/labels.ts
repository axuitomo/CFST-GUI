import type { TaskTone } from "../bridge/types";
import { L } from "../i18n";

export type TaskActionKind = "cancel" | "pause" | "rerun" | "resume" | "start";

/**
 * 动作词只在这里出现一次。
 * verb 用于句子和移动端按钮（"正在终止任务"、"终止"），button 用于桌面按钮（"终止任务"）。
 */
export const taskActionLabels: Record<TaskActionKind, { button: string; verb: string }> = {
  get start() {
    return { button: L("启动任务", "Start Task"), verb: L("启动", "Start") };
  },
  get pause() {
    return { button: L("暂停任务", "Pause Task"), verb: L("暂停", "Pause") };
  },
  get cancel() {
    return { button: L("终止任务", "Stop Task"), verb: L("终止", "Stop") };
  },
  get resume() {
    return { button: L("继续任务", "Resume Task"), verb: L("继续", "Resume") };
  },
  get rerun() {
    return { button: L("重测", "Rerun"), verb: L("重测", "Rerun") };
  },
};

export function taskActionLabel(kind: TaskActionKind) {
  return taskActionLabels[kind].verb;
}

/**
 * 任务状态统一按 tone 说：看板与结果页读同一张表，同一次任务不会在两个页面得到
 * "部分完成"和"已完成"两种结论。
 */
export const taskToneLabels: Record<TaskTone, string> = {
  get cancelled() {
    return L("已终止", "Stopped");
  },
  get completed() {
    return L("已完成", "Completed");
  },
  get cooling() {
    return L("冷却中", "Cooling down");
  },
  get failed() {
    return L("失败", "Failed");
  },
  get idle() {
    return L("就绪", "Ready");
  },
  get no_results() {
    return L("无结果", "No results");
  },
  get partial() {
    return L("部分完成", "Partial");
  },
  get preparing() {
    return L("准备中", "Preparing");
  },
  get running() {
    return L("运行中", "Running");
  },
  get warning() {
    return L("警告", "Warning");
  },
};

export function taskToneLabel(tone: TaskTone) {
  return taskToneLabels[tone];
}

const statusToneMap: Record<string, TaskTone> = {
  accepted: "preparing",
  cancelled: "cancelled",
  completed: "completed",
  cooling: "cooling",
  failed: "failed",
  idle: "idle",
  no_results: "no_results",
  partial: "partial",
  pending: "preparing",
  preprocessed: "preparing",
  preparing: "preparing",
  recovery_required: "warning",
  running: "running",
  waiting: "preparing",
};

// 未登记的状态原样返回：编一个词会让诊断信息变成误导。
export function taskStatusLabel(status: string | null | undefined) {
  const raw = (status || "").trim();
  if (!raw) {
    return taskToneLabels.idle;
  }
  const tone = statusToneMap[raw];
  return tone ? taskToneLabels[tone] : raw;
}

export function taskStageLabel(stage: string | null | undefined) {
  const raw = (stage || "").trim();
  if (!raw) {
    return "-";
  }
  const labels: Record<string, string> = {
    completed: L("已完成", "Completed"),
    failed: L("失败", "Failed"),
    pending: L("待处理", "Pending"),
    stage0_mcis: L("MICS 抽样", "MCIS Sampling"),
    stage0_pool: L("IP 池", "IP Pool"),
    stage1_tcp: L("TCP 延迟", "TCP Latency"),
    stage2_head: L("追踪探测", "Trace Probe"),
    stage2_trace: L("追踪探测", "Trace Probe"),
    stage3_get: L("文件测速", "Download Speed"),
  };
  return labels[raw] || raw;
}

export function taskSessionLabel(session: string | null | undefined) {
  const raw = (session || "").trim();
  if (!raw) {
    return "-";
  }
  const labels: Record<string, string> = {
    active_runtime: L("运行中", "Running"),
    paused_runtime: L("已暂停", "Paused"),
    persisted_only: L("仅恢复快照", "Snapshot Only"),
  };
  return labels[raw] || raw;
}

export function coolingReasonLabel(reason: string | null | undefined, fallback = L("冷却中", "Cooling down")) {
  const trimmed = (reason || "").trim();
  if (!trimmed) {
    return fallback;
  }
  const labels: Record<string, string> = {
    "cancel requested": L("取消请求", "Stop requested"),
    cancel_requested: L("取消请求", "Stop requested"),
    "pause requested": L("暂停请求", "Pause requested"),
    pause_requested: L("暂停请求", "Pause requested"),
  };
  return labels[trimmed.toLowerCase()] || trimmed;
}

// 探测过程轨迹的 stage 标题：与 taskStageLabel 是两套展示口径（措辞不同），各自独立。
export function stageTitle(stage: string) {
  const labels: Record<string, string> = {
    stage0_pool: L("IP池", "IP Pool"),
    stage0_mcis: L("MICS 抽样", "MCIS Sampling"),
    stage1_tcp: L("第一阶段", "Stage 1"),
    stage2_head: L("第二阶段", "Stage 2"),
    stage2_trace: L("第二阶段", "Stage 2"),
    stage3_get: L("第三阶段", "Stage 3"),
    post_probe_push: L("自动推送", "Auto Push"),
  };

  return labels[stage] || stage || L("探测", "Probe");
}

function summaryCount(source: Record<string, unknown>, key: string) {
  const value = Number(source[key]);
  return Number.isFinite(value) && value > 0 ? Math.trunc(value) : 0;
}

function summaryDurationLabel(durationMS: number) {
  const seconds = Math.max(0, Math.round(durationMS / 1000));
  if (seconds < 60) {
    return L(`${seconds} 秒`, `${seconds}s`);
  }
  const minutes = Math.floor(seconds / 60);
  return minutes < 60 ? L(`${minutes} 分 ${seconds % 60} 秒`, `${minutes}m ${seconds % 60}s`) : L(`${Math.floor(minutes / 60)} 时 ${minutes % 60} 分`, `${Math.floor(minutes / 60)}h ${minutes % 60}m`);
}

/**
 * 阶段汇总文案：后端把淘汰原因翻译后下发（reasons[].label），
 * 这里只负责排版，保证进程面板与状态行说的是同一句话。
 */
export function stageSummaryDetail(payload: Record<string, unknown>) {
  const counts = payload.counts && typeof payload.counts === "object" ? (payload.counts as Record<string, unknown>) : {};
  const total = summaryCount(counts, "total") || summaryCount(counts, "input");
  const input = summaryCount(counts, "input") || total;
  const passed = summaryCount(counts, "passed");
  const hasFailed = counts.failed !== undefined && counts.failed !== null && Number.isFinite(Number(counts.failed));
  const failed = hasFailed ? summaryCount(counts, "failed") : Math.max(0, total - passed);
  const skipped = summaryCount(counts, "skipped");
  const reasons = Array.isArray(payload.reasons) ? payload.reasons : [];
  const reasonEntries = reasons
    .map((entry) => {
      const record = entry && typeof entry === "object" ? (entry as Record<string, unknown>) : {};
      const label = String(record.label ?? record.reason ?? "").trim();
      const count = summaryCount(record, "count");
      return label && count > 0 ? `${label} ${count}` : "";
    })
    .filter(Boolean);
  // 一行放不下所有原因:只列前四项,其余用「等 N 项」表示还有内容。
  const sep = L("、", ", ");
  const moreSuffix = reasonEntries.length > 4 ? L(` 等 ${reasonEntries.length} 项`, ` +${reasonEntries.length - 4} more`) : "";
  const reasonText = reasonEntries.slice(0, 4).join(sep) + moreSuffix;
  const durationMS = Number(payload.duration_ms ?? payload.durationMS);

  let line = L(`输入 ${input || "-"} → 通过 ${passed} / 淘汰 ${failed}`, `In ${input || "-"} → Pass ${passed} / Drop ${failed}`);
  if (skipped > 0) {
    line += L(` / 未测 ${skipped}`, ` / Skipped ${skipped}`);
  }
  if (reasonText) {
    line += L(`（${reasonText}）`, ` (${reasonText})`);
  }
  if (Number.isFinite(durationMS) && durationMS > 0) {
    line += L(`，耗时 ${summaryDurationLabel(durationMS)}`, `, took ${summaryDurationLabel(durationMS)}`);
  }
  return line;
}

export function formatByteSize(bytes: number | undefined): string {
  const value = Number(bytes || 0);
  if (!Number.isFinite(value) || value <= 0) {
    return "0 B";
  }
  if (value < 1024) {
    return `${Math.trunc(value)} B`;
  }
  if (value < 1024 * 1024) {
    return `${(value / 1024).toFixed(1)} KB`;
  }
  return `${(value / (1024 * 1024)).toFixed(2)} MB`;
}

export function storageTierLabel(tier: string): string {
  const key = (tier || "").trim().toLowerCase();
  const labels: Record<string, string> = {
    root: L("根目录", "Root"),
    warm: L("热配置", "Config"),
    tasks: L("任务记录", "Tasks"),
    logs: L("运行日志", "Logs"),
    backups: L("本地备份", "Backups"),
    exports: L("导出文件", "Exports"),
    imports: L("上传输入源", "Imports"),
    updates: L("更新缓存", "Updates"),
    diagnostics: L("诊断包", "Diagnostics"),
  };
  return labels[key] || tier;
}
