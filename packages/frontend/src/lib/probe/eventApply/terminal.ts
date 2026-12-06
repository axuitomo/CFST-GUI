// 任务终态与冷却事件处理器（completed / failed / cancelled / cooling）。
import { coolingReasonLabel } from "../../app/labels";
import { asBoolean, asCount, asString } from "../../app/valueCoerce";
import { clearDownloadSpeedRows } from "../../results/downloadSpeedRows";
import type { ProbeEventApplyDeps, ProbeEventContext } from "./types";

export function handleCompleted(ctx: ProbeEventContext, deps: ProbeEventApplyDeps) {
  const { task, taskSessionState, status, summary, finishTaskAction, resetDownloadSpeedState, resultRows, taskResultCSVPath, probeWarnings, updateHistory, pushProcessTrace, pushWarningTrace, summarizeFailureSummary, reconcileTaskData, isAndroidApp, showToast } = deps;
  const { event, incomingTaskId, eventDebugLogPath, eventDebugLogTarget, traceFailureSummary } = ctx;
  finishTaskAction();
  taskSessionState.value = "idle";
  task.active = false;
  task.completedAt = event.ts;
  resetDownloadSpeedState();
  summary.exported = asCount(event.payload.exported, summary.exported);
  summary.failed = event.payload.failed !== undefined && event.payload.failed !== null ? asCount(event.payload.failed, summary.failed) : summary.failed;
  if (event.payload.total !== undefined && event.payload.total !== null) {
    summary.total = asCount(event.payload.total, summary.total);
  }
  if (event.payload.processed !== undefined && event.payload.processed !== null) {
    summary.processed = asCount(event.payload.processed, summary.processed);
  }
  const resultCount = Math.max(asCount(event.payload.result_count, 0), asCount(event.payload.passed, 0), summary.passed, summary.exported, resultRows.value.length);
  summary.passed = Math.max(summary.passed, resultCount);
  taskResultCSVPath.value = asString(event.payload.source_path || taskResultCSVPath.value).trim();
  task.exportPath = asString(event.payload.target_path || task.exportPath).trim();
  const completedWarnings = Array.isArray(event.payload.warnings) ? event.payload.warnings.map((entry) => asString(entry)).filter(Boolean) : [];
  if (completedWarnings.length > 0) {
    probeWarnings.value = completedWarnings;
    pushWarningTrace(completedWarnings, event.ts);
  }
  const hasResults = resultCount > 0;
  updateHistory({
    debugLogPath: eventDebugLogPath,
    debugLogTarget: eventDebugLogTarget,
    detail: status.detail,
    exported: summary.exported,
    failureSummary: summarizeFailureSummary(event.payload.failure_summary) || traceFailureSummary,
    targetPath: task.exportPath,
    taskId: task.taskId,
    title: status.title,
    tone: hasResults ? "completed" : "no_results",
    updatedAt: event.ts,
  });
  pushProcessTrace({
    detail: hasResults ? `任务完成，可用结果 ${resultCount} 条${task.exportPath ? `，导出路径 ${task.exportPath}` : ""}。` : "任务执行完成，但当前筛选条件下没有可用结果。",
    stage: "completed",
    title: hasResults ? "探测任务完成" : "任务完成但无结果",
    tone: hasResults ? "success" : "warning",
    ts: event.ts,
  });
  void reconcileTaskData(task.taskId || incomingTaskId, {
    switchToResultsOnData: hasResults || isAndroidApp(),
  });
  showToast(hasResults ? "探测任务已完成" : "任务结束但没有可用结果", hasResults ? "success" : "info");
}

export function handleFailed(ctx: ProbeEventContext, deps: ProbeEventApplyDeps) {
  const { task, taskSessionState, activeTaskSessionState, taskSnapshot, status, summary, finishTaskAction, resetDownloadSpeedState, taskResultCSVPath, updateHistory, pushProcessTrace, showToast } = deps;
  const { event, eventDebugLogPath, eventDebugLogTarget, traceFailureSummary } = ctx;
  finishTaskAction();
  taskSessionState.value = activeTaskSessionState.value === "persisted_only" || taskSnapshot.value?.session_state === "persisted_only" ? "persisted_only" : "idle";
  task.active = false;
  task.completedAt = event.ts;
  resetDownloadSpeedState();
  taskResultCSVPath.value = asString(event.payload.source_path || taskResultCSVPath.value).trim();
  task.exportPath = asString(event.payload.target_path || task.exportPath).trim();
  const failureMessage = asString(status.detail || event.payload.message).trim() || "探测任务失败。";
  updateHistory({
    debugLogPath: eventDebugLogPath,
    debugLogTarget: eventDebugLogTarget,
    detail: failureMessage,
    exported: summary.exported,
    failureSummary: traceFailureSummary,
    targetPath: task.exportPath,
    taskId: task.taskId,
    title: status.title,
    tone: "failed",
    updatedAt: event.ts,
  });
  pushProcessTrace({
    detail: failureMessage,
    stage: "failed",
    title: "探测任务失败",
    tone: "error",
    ts: event.ts,
  });
  showToast(failureMessage, "error");
}

export function handleCancelled(ctx: ProbeEventContext, deps: ProbeEventApplyDeps) {
  const { task, taskSessionState, summary, finishTaskAction, resetDownloadSpeedState, taskResultCSVPath, probeWarnings, updateHistory, pushProcessTrace, pushWarningTrace, reconcileTaskData, showToast, onCancelledWithPartialResults } = deps;
  const { event, incomingTaskId, nextTaskState, eventDebugLogPath, eventDebugLogTarget } = ctx;
  finishTaskAction();
  const resultCount = Math.max(asCount(event.payload.result_count, 0), asCount(event.payload.passed, 0));
  const hasPartialResults = asBoolean(event.payload.has_partial_results, false) && resultCount > 0;
  taskSessionState.value = hasPartialResults ? "idle" : "persisted_only";
  task.active = false;
  task.completedAt = event.ts;
  resetDownloadSpeedState();
  if (hasPartialResults) {
    summary.exported = asCount(event.payload.exported, summary.exported);
    summary.failed = event.payload.failed !== undefined && event.payload.failed !== null ? asCount(event.payload.failed, summary.failed) : summary.failed;
    if (event.payload.total !== undefined && event.payload.total !== null) {
      summary.total = asCount(event.payload.total, summary.total);
    }
    if (event.payload.processed !== undefined && event.payload.processed !== null) {
      summary.processed = asCount(event.payload.processed, summary.processed);
    }
    summary.passed = Math.max(summary.passed, resultCount);
    taskResultCSVPath.value = asString(event.payload.source_path || taskResultCSVPath.value).trim();
    task.exportPath = asString(event.payload.target_path || task.exportPath).trim();
    const cancelledWarnings = Array.isArray(event.payload.warnings) ? event.payload.warnings.map((entry) => asString(entry)).filter(Boolean) : [];
    if (cancelledWarnings.length > 0) {
      probeWarnings.value = cancelledWarnings;
      pushWarningTrace(cancelledWarnings, event.ts);
    }
  }
  const cancelMessage = asString(event.payload.message || nextTaskState.detail).trim() || "测速任务已终止。";
  updateHistory({
    debugLogPath: eventDebugLogPath,
    debugLogTarget: eventDebugLogTarget,
    detail: cancelMessage,
    exported: summary.exported,
    failureSummary: "",
    targetPath: task.exportPath,
    taskId: task.taskId,
    title: hasPartialResults ? "任务提前终止（已导出部分结果）" : "任务已终止",
    tone: "cancelled",
    updatedAt: event.ts,
  });
  pushProcessTrace({
    detail: hasPartialResults && task.exportPath ? `${cancelMessage} 导出路径 ${task.exportPath}` : cancelMessage,
    stage: "cancelled",
    title: hasPartialResults ? "探测提前终止并保留结果" : "探测任务已终止",
    tone: "warning",
    ts: event.ts,
  });
  if (hasPartialResults) {
    const resolvedTaskId = task.taskId || incomingTaskId;
    const reconcilePromise = reconcileTaskData(resolvedTaskId, { switchToResultsOnData: true });
    onCancelledWithPartialResults?.({
      exportPath: task.exportPath,
      payload: event.payload,
      reconcilePromise,
      resultCount,
      taskId: resolvedTaskId,
    });
    showToast(`探测已提前终止，已保留 ${resultCount} 条第三阶段下载结果`, "info");
    return;
  }
  showToast("探测任务已终止", "info");
}

export function handleCooling(ctx: ProbeEventContext, deps: ProbeEventApplyDeps) {
  const { task, taskSessionState, finishTaskAction, downloadSpeedState, downloadSpeedRows, stopDownloadSpeedRowPruneTimer, pushProcessTrace } = deps;
  const { event } = ctx;
  const recoverable = asBoolean(event.payload.recoverable, true);
  if (recoverable) {
    finishTaskAction("pause");
    taskSessionState.value = "paused_runtime";
  } else {
    taskSessionState.value = "active_runtime";
  }
  task.active = true;
  task.stage = "cooling";
  downloadSpeedState.active = false;
  clearDownloadSpeedRows(downloadSpeedRows);
  stopDownloadSpeedRowPruneTimer();
  pushProcessTrace({
    detail: coolingReasonLabel(asString(event.payload.reason), "当前任务进入冷却阶段。"),
    stage: "cooling",
    title: "任务进入冷却",
    tone: "warning",
    ts: event.ts,
  });
}
