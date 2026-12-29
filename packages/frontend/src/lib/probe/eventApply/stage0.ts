// 探测阶段0（MICS 抽样 / IP 池 / 进度 / 恢复）事件处理器。
import { asCount, asString } from "../../app/valueCoerce";
import { stageTitle } from "../../app/labels";
import { L } from "../../i18n";
import { applyFunnelProgress } from "../stageFunnel";
import type { ProbeEventApplyDeps, ProbeEventContext } from "./types";

export function handleMcisProgress(ctx: ProbeEventContext, deps: ProbeEventApplyDeps) {
  const { task, taskSessionState, mcisProgress, finishTaskAction, resetDownloadSpeedState, updateMCISProgress, pushProcessTrace } = deps;
  const { event, refreshProgressUI } = ctx;
  finishTaskAction("start");
  finishTaskAction("rerun");
  taskSessionState.value = "active_runtime";
  task.stage = "stage0_mcis";
  if (refreshProgressUI) {
    resetDownloadSpeedState();
    updateMCISProgress(event.payload);
    const sourceLabel = mcisProgress.sourceName || L("当前输入源", "Current source");
    const latestLabel = mcisProgress.lastIP ? L(`，最近 ${mcisProgress.lastIP}${mcisProgress.lastColo ? `(${mcisProgress.lastColo})` : ""}`, `, latest ${mcisProgress.lastIP}${mcisProgress.lastColo ? `(${mcisProgress.lastColo})` : ""}`) : "";
    pushProcessTrace({
      detail: L(`{source}，已完成 {done}/{total}，成功 {ok}，失败/超时 {fail}，候选 {cand}{latest}。`, `{source}: done {done}/{total}, ok {ok}, failed/timeout {fail}, candidates {cand}{latest}.`, {
        source: sourceLabel,
        done: mcisProgress.completed,
        total: mcisProgress.total || "-",
        ok: mcisProgress.succeeded,
        fail: mcisProgress.failed,
        cand: mcisProgress.candidateCount,
        latest: latestLabel,
      }),
      key: "progress:stage0_mcis",
      stage: "stage0_mcis",
      title: L("MICS 抽样进行中", "MCIS Sampling in Progress"),
      tone: "running",
      ts: event.ts,
    });
  }
}

export function handlePreprocessed(ctx: ProbeEventContext, deps: ProbeEventApplyDeps) {
  const { task, taskSessionState, summary, mcisProgress, finishTaskAction, resetDownloadSpeedState, applySourceStatuses, pushProcessTrace } = deps;
  const { event } = ctx;
  finishTaskAction("start");
  finishTaskAction("rerun");
  taskSessionState.value = "active_runtime";
  resetDownloadSpeedState();
  mcisProgress.active = false;
  summary.accepted = asCount(event.payload.accepted);
  summary.filtered = asCount(event.payload.filtered);
  summary.invalid = asCount(event.payload.invalid);
  summary.processed = 0;
  summary.passed = 0;
  summary.failed = 0;
  summary.total = asCount(event.payload.total, summary.accepted);
  task.stage = "stage0_pool";
  if (deps.stageFunnel) {
    const pool = deps.stageFunnel.stage0_pool;
    pool.input = summary.total;
    pool.processed = summary.total;
    pool.passed = summary.accepted;
    pool.failed = summary.filtered + summary.invalid;
    pool.reasons = [...(summary.filtered > 0 ? [{ count: summary.filtered, label: L("过滤", "Filtered") }] : []), ...(summary.invalid > 0 ? [{ count: summary.invalid, label: L("非法", "Invalid") }] : [])].sort((a, b) => b.count - a.count);
    pool.status = summary.accepted > 0 ? "done" : "empty";
  }
  applySourceStatuses(event.payload.source_statuses);
  pushProcessTrace({
    detail: L(`候选 ${summary.total} 条，接受 ${summary.accepted} 条，过滤 ${summary.filtered} 条，非法 ${summary.invalid} 条。`, `Candidates ${summary.total}, accepted ${summary.accepted}, filtered ${summary.filtered}, invalid ${summary.invalid}.`),
    stage: "stage0_pool",
    title: L("阶段0 IP池完成", "Stage 0 IP Pool Ready"),
    tone: summary.accepted > 0 ? "success" : "warning",
    ts: event.ts,
  });
}

export function handleProgress(ctx: ProbeEventContext, deps: ProbeEventApplyDeps) {
  const { task, taskSessionState, summary, mcisProgress, downloadSpeedState, activeDownloadURL, finishTaskAction, resetDownloadSpeedState, pushProcessTrace } = deps;
  const { event, refreshProgressUI } = ctx;
  finishTaskAction("start");
  finishTaskAction("rerun");
  finishTaskAction("resume");
  taskSessionState.value = "active_runtime";
  mcisProgress.active = false;
  task.stage = asString(event.payload.stage) || "running";
  const stageURL = asString(event.payload.url).trim();
  if (task.stage === "stage3_get" && stageURL) {
    downloadSpeedState.url = stageURL;
    if (activeDownloadURL) {
      activeDownloadURL.value = stageURL;
    }
  }
  const completed = asCount(event.payload.processed);
  if (refreshProgressUI) {
    summary.failed = asCount(event.payload.failed);
    summary.passed = asCount(event.payload.passed);
    summary.processed = completed;
    summary.total = asCount(event.payload.total, summary.total);
    summary.downloadTarget = asCount(event.payload.qualified_target);
    if (deps.stageFunnel) {
      applyFunnelProgress(deps.stageFunnel, task.stage, {
        failed: summary.failed,
        passed: summary.passed,
        processed: summary.processed,
        total: summary.total,
      });
    }
    if (task.stage !== "stage3_get") {
      resetDownloadSpeedState();
    }
    const progressPrefix = task.stage === "stage3_get" ? L("文件测速", "Download test") : "";
    // 有成功 IP 配额时进度条按配额走，这一行把两个口径都写清楚，免得数字看起来对不上。
    const quotaSuffix = summary.downloadTarget > 0 ? L(`，目标 ${summary.passed}/${summary.downloadTarget}`, `, target ${summary.passed}/${summary.downloadTarget}`) : "";
    pushProcessTrace({
      detail: L(`{prefix}已处理 {processed}/{total}，通过 {passed}，失败 {failed}{quota}。`, `{prefix}Processed {processed}/{total}, passed {passed}, failed {failed}{quota}.`, {
        prefix: progressPrefix ? `${progressPrefix}${L("，", ": ")}` : "",
        processed: summary.processed,
        total: summary.total || "-",
        passed: summary.passed,
        failed: summary.failed,
        quota: quotaSuffix,
      }),
      key: `progress:${task.stage}`,
      stage: task.stage,
      title: L(`${stageTitle(task.stage)}进行中`, `${stageTitle(task.stage)} Running`),
      tone: "running",
      ts: event.ts,
    });
  }
}

export function handleResumed(ctx: ProbeEventContext, deps: ProbeEventApplyDeps) {
  const { task, taskSessionState, finishTaskAction, pushProcessTrace } = deps;
  const { event } = ctx;
  finishTaskAction("resume");
  taskSessionState.value = "active_runtime";
  task.active = true;
  task.stage = asString(event.payload.stage || event.payload.current_stage || task.stage) || task.stage;
  pushProcessTrace({
    detail: asString(event.payload.message || L("任务已恢复执行。", "Task resumed.")),
    stage: task.stage || "running",
    title: L("任务继续执行", "Task Resumed"),
    tone: "running",
    ts: event.ts,
  });
}
