// 四阶段漏斗状态模型：统一把 stage0_pool / stage1_tcp / stage2_trace / stage3_get 的实时进度与淘汰原因汇总出来。
export type FunnelStageKey = "stage0_pool" | "stage1_tcp" | "stage2_trace" | "stage3_get";
export type FunnelStageStatus = "idle" | "running" | "done" | "skipped" | "empty" | "stopped" | "failed";

export interface FunnelDropReason {
  count: number;
  label: string;
}

export interface StageFunnelEntry {
  durationMs: number;
  failed: number;
  input: number;
  key: FunnelStageKey;
  passed: number;
  processed: number;
  reasons: FunnelDropReason[];
  skipped: number;
  status: FunnelStageStatus;
}

export type StageFunnelState = Record<FunnelStageKey, StageFunnelEntry>;

export const FUNNEL_STAGE_ORDER: readonly FunnelStageKey[] = ["stage0_pool", "stage1_tcp", "stage2_trace", "stage3_get"] as const;

function createEmptyEntry(key: FunnelStageKey): StageFunnelEntry {
  return {
    durationMs: 0,
    failed: 0,
    input: 0,
    key,
    passed: 0,
    processed: 0,
    reasons: [],
    skipped: 0,
    status: "idle",
  };
}

export function createEmptyStageFunnel(): StageFunnelState {
  return {
    stage0_pool: createEmptyEntry("stage0_pool"),
    stage1_tcp: createEmptyEntry("stage1_tcp"),
    stage2_trace: createEmptyEntry("stage2_trace"),
    stage3_get: createEmptyEntry("stage3_get"),
  };
}

export function resetStageFunnel(state: StageFunnelState) {
  for (const key of FUNNEL_STAGE_ORDER) {
    const entry = state[key];
    entry.durationMs = 0;
    entry.failed = 0;
    entry.input = 0;
    entry.passed = 0;
    entry.processed = 0;
    entry.reasons = [];
    entry.skipped = 0;
    entry.status = "idle";
  }
}

export function normalizeFunnelStageKey(raw: string | undefined | null): FunnelStageKey | null {
  const key = (raw || "").trim().toLowerCase();
  if (key === "stage0_pool" || key === "stage0_mcis") return "stage0_pool";
  if (key === "stage1_tcp") return "stage1_tcp";
  if (key === "stage2_head" || key === "stage2_trace") return "stage2_trace";
  if (key === "stage3_get") return "stage3_get";
  return null;
}

export function applyFunnelProgress(state: StageFunnelState, rawStage: string, counts: { failed?: number; input?: number; passed?: number; processed?: number; total?: number }) {
  const key = normalizeFunnelStageKey(rawStage);
  if (!key) return;
  const entry = state[key];
  const total = Math.max(0, Math.trunc(Number(counts.input ?? counts.total ?? entry.input) || 0));
  const processed = Math.max(0, Math.trunc(Number(counts.processed ?? entry.processed) || 0));
  const passed = Math.max(0, Math.trunc(Number(counts.passed ?? entry.passed) || 0));
  const failed = Math.max(0, Math.trunc(Number(counts.failed ?? entry.failed) || 0));
  entry.input = total || entry.input;
  entry.processed = processed;
  entry.passed = passed;
  entry.failed = failed;
  entry.status = "running";
}

export function applyFunnelSummary(state: StageFunnelState, payload: Record<string, unknown>, fallbackStage?: string) {
  const rawStage = String(payload.stage ?? fallbackStage ?? "").trim();
  const key = normalizeFunnelStageKey(rawStage);
  if (!key) return;
  const counts = payload.counts && typeof payload.counts === "object" ? (payload.counts as Record<string, unknown>) : {};
  const toCount = (value: unknown) => {
    const num = Number(value);
    return Number.isFinite(num) && num > 0 ? Math.trunc(num) : 0;
  };
  const total = toCount(counts.total) || toCount(counts.input);
  const input = toCount(counts.input) || total;
  const passed = toCount(counts.passed);
  const hasFailed = counts.failed !== undefined && counts.failed !== null && Number.isFinite(Number(counts.failed));
  const failed = hasFailed ? toCount(counts.failed) : Math.max(0, total - passed);
  const skipped = toCount(counts.skipped);
  const processed = counts.processed !== undefined && counts.processed !== null && Number.isFinite(Number(counts.processed)) ? toCount(counts.processed) : total;
  const rawReasons = Array.isArray(payload.reasons) ? payload.reasons : [];
  const reasons: FunnelDropReason[] = rawReasons
    .map((item) => {
      const rec = item && typeof item === "object" ? (item as Record<string, unknown>) : {};
      const label = String(rec.label ?? rec.reason ?? "").trim();
      const count = toCount(rec.count);
      return label && count > 0 ? { count, label } : null;
    })
    .filter((item): item is FunnelDropReason => Boolean(item))
    .sort((a, b) => b.count - a.count);

  const entry = state[key];
  entry.input = input || entry.input;
  entry.processed = processed;
  entry.passed = passed;
  entry.failed = failed;
  entry.skipped = skipped;
  entry.durationMs = toCount(payload.duration_ms ?? payload.durationMS);
  entry.reasons = reasons;
  entry.status = passed > 0 ? "done" : input === 0 && skipped > 0 ? "skipped" : "empty";
}

export function finalizeStageFunnel(state: StageFunnelState, outcome: "completed" | "cancelled" | "failed" | "no_results") {
  for (const key of FUNNEL_STAGE_ORDER) {
    const entry = state[key];
    if (entry.status !== "running") continue;
    if (outcome === "cancelled") {
      entry.status = "stopped";
    } else if (outcome === "failed") {
      entry.status = "failed";
    } else if (entry.passed > 0) {
      entry.status = "done";
    } else {
      entry.status = "empty";
    }
  }
}
