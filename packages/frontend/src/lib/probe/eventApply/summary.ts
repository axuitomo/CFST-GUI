// 阶段汇总事件处理器（probe.stage_summary）：每个阶段结束时把漏斗与淘汰原因落到进程面板。
import { stageSummaryDetail, stageTitle } from "../../app/labels";
import { asCount, asString } from "../../app/valueCoerce";
import { L } from "../../i18n";
import { applyFunnelSummary } from "../stageFunnel";
import type { ProbeEventApplyDeps, ProbeEventContext } from "./types";

export function handleStageSummary(ctx: ProbeEventContext, deps: ProbeEventApplyDeps) {
  const { task, summary, pushProcessTrace } = deps;
  const { event } = ctx;
  const stage = asString(event.payload.stage).trim() || task.stage;
  const counts = event.payload.counts && typeof event.payload.counts === "object" ? (event.payload.counts as Record<string, unknown>) : {};
  const total = asCount(counts.total) || asCount(counts.input);
  const hasProcessed = counts.processed !== undefined && counts.processed !== null && Number.isFinite(Number(counts.processed));
  const processed = hasProcessed ? asCount(counts.processed) : total;
  const passed = asCount(counts.passed);
  const hasFailed = counts.failed !== undefined && counts.failed !== null && Number.isFinite(Number(counts.failed));
  const failed = hasFailed ? asCount(counts.failed) : Math.max(0, processed - passed);

  // 对齐看板数字：进度事件被节流时，阶段汇总才是该阶段的最终计数。
  task.stage = stage || task.stage;
  if (total > 0) {
    summary.total = total;
    summary.processed = processed;
  }
  summary.passed = passed;
  summary.failed = failed;
  if (deps.stageFunnel) {
    applyFunnelSummary(deps.stageFunnel, event.payload, stage);
  }

  pushProcessTrace({
    detail: stageSummaryDetail(event.payload),
    stage,
    title: L(`${stageTitle(stage)}汇总`, `${stageTitle(stage)} Summary`),
    tone: passed > 0 ? "success" : "warning",
    ts: event.ts,
  });
}
