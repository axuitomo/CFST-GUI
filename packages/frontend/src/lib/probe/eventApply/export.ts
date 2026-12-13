// 结果落盘与系统导出事件处理器（partial / export_completed / export_failed）。
import { asCount, asString } from "../../app/valueCoerce";
import { L } from "../../i18n";
import type { ProbeEventApplyDeps, ProbeEventContext } from "./types";

export function handlePartialExport(ctx: ProbeEventContext, deps: ProbeEventApplyDeps) {
  const { task, taskSessionState, status, summary, taskResultCSVPath, updateHistory, pushProcessTrace } = deps;
  const { event, eventDebugLogPath } = ctx;
  taskSessionState.value = "active_runtime";
  summary.exported = asCount(event.payload.written, summary.exported);
  taskResultCSVPath.value = asString(event.payload.source_path || taskResultCSVPath.value).trim();
  task.exportPath = asString(event.payload.target_path || task.exportPath).trim();
  updateHistory({
    debugLogPath: eventDebugLogPath,
    detail: status.detail,
    exported: summary.exported,
    failureSummary: "",
    targetPath: task.exportPath,
    taskId: task.taskId,
    title: status.title,
    tone: "partial",
    updatedAt: event.ts,
  });
  pushProcessTrace({
    detail: task.exportPath ? L(`已写出 ${summary.exported} 条结果到 ${task.exportPath}。`, `Wrote ${summary.exported} result(s) to ${task.exportPath}.`) : L(`已整理 ${summary.exported} 条结果。`, `Prepared ${summary.exported} result(s).`),
    stage: "export",
    title: L("结果已落盘", "Results Saved"),
    tone: "success",
    ts: event.ts,
  });
}

export function handleExportCompleted(ctx: ProbeEventContext, deps: ProbeEventApplyDeps) {
  const { task, taskSessionState, summary, finishTaskAction, taskResultCSVPath, updateHistory, pushProcessTrace, showToast } = deps;
  const { event, nextTaskState, eventDebugLogPath, eventDebugLogTarget } = ctx;
  finishTaskAction();
  taskSessionState.value = "idle";
  task.active = false;
  summary.exported = asCount(event.payload.written, summary.exported);
  taskResultCSVPath.value = asString(event.payload.source_path || taskResultCSVPath.value).trim();
  task.exportPath = asString(event.payload.target_path || task.exportPath).trim();
  updateHistory({
    debugLogPath: eventDebugLogPath,
    debugLogTarget: eventDebugLogTarget,
    detail: nextTaskState.detail,
    exported: summary.exported,
    failureSummary: "",
    targetPath: task.exportPath,
    taskId: task.taskId,
    title: nextTaskState.title,
    tone: "completed",
    updatedAt: event.ts,
  });
  pushProcessTrace({
    detail: task.exportPath ? L(`Android 系统导出已写出 ${summary.exported} 条结果到 ${task.exportPath}。`, `Android system export wrote ${summary.exported} result(s) to ${task.exportPath}.`) : L(`Android 系统导出已写出 ${summary.exported} 条结果。`, `Android system export wrote ${summary.exported} result(s).`),
    stage: "export",
    title: L("系统导出完成", "System Export Completed"),
    tone: "success",
    ts: event.ts,
  });
  showToast(L("Android 系统导出完成", "Android system export completed"), "success");
}

export function handleExportFailed(ctx: ProbeEventContext, deps: ProbeEventApplyDeps) {
  const { task, taskSessionState, summary, finishTaskAction, updateHistory, pushProcessTrace, showToast } = deps;
  const { event, nextTaskState, eventDebugLogPath, eventDebugLogTarget } = ctx;
  finishTaskAction();
  taskSessionState.value = "idle";
  task.active = false;
  const exportFailureMessage = asString(event.payload.message || nextTaskState.detail).trim() || L("Android 系统导出失败。", "Android system export failed.");
  updateHistory({
    debugLogPath: eventDebugLogPath,
    debugLogTarget: eventDebugLogTarget,
    detail: exportFailureMessage,
    exported: summary.exported,
    failureSummary: "",
    targetPath: task.exportPath,
    taskId: task.taskId,
    title: L("系统导出失败", "System Export Failed"),
    tone: "warning",
    updatedAt: event.ts,
  });
  pushProcessTrace({
    detail: exportFailureMessage,
    stage: "export",
    title: L("系统导出失败", "System Export Failed"),
    tone: "warning",
    ts: event.ts,
  });
  showToast(exportFailureMessage, "error");
}
