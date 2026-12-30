import { describe, expect, it, vi } from "vitest";
import { reactive, ref } from "vue";
import type { ProbeEventEnvelope, ProbeResult, TaskSnapshot, TaskTone } from "../bridge";
import type { DownloadSpeedRow } from "../results/downloadSpeedRows";
import { stageTitle } from "../app/labels";
import { applyProbeEventFrom, type ProbeEventApplyDeps } from "./eventApply";

function makeHarness(overrides: Partial<ProbeEventApplyDeps> = {}) {
  const task = reactive({ active: false, completedAt: "", exportPath: "", lastEvent: "", lastSeq: 0, stage: "idle", taskId: "task-1" });
  const taskSessionState = ref("idle");
  const activeTaskSessionState = ref("idle");
  const taskSnapshot = ref<TaskSnapshot | null>(null);
  const status = reactive({ detail: "就绪", title: "就绪", tone: "idle" as TaskTone });
  const summary = reactive({ accepted: 0, downloadTarget: 0, exported: 0, failed: 0, filtered: 0, invalid: 0, passed: 0, processed: 0, total: 0 });
  const mcisProgress = reactive({ active: false, candidateCount: 0, completed: 0, failed: 0, lastColo: "", lastIP: "", sourceName: "", succeeded: 0, total: 0 });
  const downloadSpeedState = reactive({ active: false, averageSpeedMbS: null as number | null, bytesRead: 0, colo: "", currentSpeedMbS: null as number | null, elapsedMs: 0, ip: "", url: "" });
  const activeDownloadURL = ref("");
  const downloadSpeedRows = reactive<DownloadSpeedRow[]>([]);
  const resultRows = ref<ProbeResult[]>([]);
  const taskResultCSVPath = ref("");
  const probeWarnings = ref<string[]>([]);
  const deps: ProbeEventApplyDeps = {
    task,
    taskSessionState,
    activeTaskSessionState,
    taskSnapshot,
    status,
    summary,
    mcisProgress,
    finishTaskAction: vi.fn(),
    downloadSpeedState,
    downloadSpeedRows,
    activeDownloadConcurrency: ref(1),
    activeDownloadSampleIntervalMs: ref(200),
    activeDownloadURL,
    activeMinDownloadMBs: ref(0),
    resetDownloadSpeedState: vi.fn(),
    ensureDownloadSpeedRowPruneTimer: vi.fn(),
    stopDownloadSpeedRowPruneTimer: vi.fn(),
    clearDownloadSpeedTraceEntries: vi.fn(),
    updateDownloadSpeedTrace: vi.fn(),
    applySourceStatuses: vi.fn(),
    resultRows,
    taskResultCSVPath,
    probeWarnings,
    updateHistory: vi.fn(),
    shouldRefreshProgressUI: () => true,
    updateMCISProgress: vi.fn(),
    pushProcessTrace: vi.fn(),
    pushWarningTrace: vi.fn(),
    summarizeFailureSummary: () => "",
    edgeRejectedItems: (event) => (Array.isArray(event.payload.items) ? event.payload.items : [event.payload]) as Array<Record<string, unknown>>,
    notifyUploadResult: vi.fn(),
    eventDebugLogDisplayPath: () => "",
    eventDebugLogOpenTarget: () => "",
    eventTraceFailureSummary: () => "",
    reconcileTaskData: vi.fn(async () => {}),
    isAndroidApp: () => false,
    appendLog: vi.fn(),
    showToast: vi.fn(),
    setStatus: vi.fn(),
    pushActivity: vi.fn(),
    ...overrides,
  };
  return { deps, task, taskSessionState, activeTaskSessionState, status, summary, mcisProgress, downloadSpeedState, downloadSpeedRows, activeDownloadURL, resultRows, taskResultCSVPath, probeWarnings };
}

const mk = (event: string, payload: Record<string, unknown> = {}, seq = 1): ProbeEventEnvelope => ({ event, payload, schema_version: "1", seq, task_id: "task-1", ts: "2026-11-21T00:00:00Z" });

describe("applyProbeEventFrom 特征测试", () => {
  it("外来任务事件：只记 ignored 日志，不改状态", () => {
    const h = makeHarness();
    applyProbeEventFrom({ ...mk("probe.progress"), task_id: "other" }, h.deps);
    expect(h.deps.appendLog).toHaveBeenCalledWith("probe.progress.ignored", expect.anything());
    expect(h.deps.pushActivity).not.toHaveBeenCalled();
    expect(h.task.lastSeq).toBe(0);
  });

  it("非活跃状态下收到新任务的 probe.preprocessed 会切换 taskId 并重置 lastSeq", () => {
    const h = makeHarness();
    h.task.active = false;
    h.task.taskId = "task-old";
    h.task.lastSeq = 12;
    h.task.completedAt = "2026-11-20T00:00:00Z";
    h.task.exportPath = "C:/old.csv";
    applyProbeEventFrom({ ...mk("probe.preprocessed", { accepted: 5, filtered: 0, invalid: 0, total: 5 }, 1), task_id: "canary-2", ts: "2026-11-21T00:00:00Z" }, h.deps);
    expect(h.task.taskId).toBe("canary-2");
    expect(h.task.lastSeq).toBe(1);
    expect(h.task.active).toBe(true);
    expect(h.task.exportPath).toBe("");
    expect(h.summary.accepted).toBe(5);
  });

  it("非活跃状态下早于 completedAt 的旧任务 start 事件仍会被忽略", () => {
    const h = makeHarness();
    h.task.active = false;
    h.task.taskId = "task-new";
    h.task.lastSeq = 4;
    h.task.completedAt = "2026-11-21T01:00:00Z";
    applyProbeEventFrom({ ...mk("probe.preprocessed", { accepted: 5, total: 5 }, 1), task_id: "task-stale", ts: "2026-11-21T00:00:00Z" }, h.deps);
    expect(h.deps.appendLog).toHaveBeenCalledWith("probe.preprocessed.ignored", expect.anything());
    expect(h.task.taskId).toBe("task-new");
    expect(h.task.lastSeq).toBe(4);
  });

  it("probe.completed 的 result_count 作为权威结果数覆盖陈旧 summary.passed 与 resultRows", () => {
    const h = makeHarness();
    h.summary.passed = 25;
    h.resultRows.value = [{ address: "1.1.1.1", export_status: "", stage_status: "passed" }];
    applyProbeEventFrom(mk("probe.completed", { result_count: 0, passed: 25, exported: 0 }), h.deps);
    expect(h.summary.passed).toBe(0);
    expect(h.deps.updateHistory).toHaveBeenCalledWith(expect.objectContaining({ tone: "no_results" }));
    expect(h.deps.showToast).toHaveBeenCalledWith("任务结束但没有可用结果", "info");
  });

  it("重复序号：只记 duplicate 日志", () => {
    const h = makeHarness();
    h.task.lastSeq = 3;
    applyProbeEventFrom(mk("probe.progress", {}, 2), h.deps);
    expect(h.deps.appendLog).toHaveBeenCalledWith("probe.progress.duplicate", expect.anything());
    expect(h.deps.pushActivity).not.toHaveBeenCalled();
  });

  it("序号缺口：记日志并触发对账，事件继续应用", () => {
    const h = makeHarness();
    h.task.lastSeq = 1;
    applyProbeEventFrom(mk("probe.preprocessed", { accepted: 10, filtered: 2, invalid: 1, total: 13 }, 5), h.deps);
    expect(h.deps.appendLog).toHaveBeenCalledWith("probe.preprocessed.sequence_gap", expect.anything());
    expect(h.deps.reconcileTaskData).toHaveBeenCalledWith("task-1");
    expect(h.summary.accepted).toBe(10);
  });

  it("probe.speed 不占移动端节流槽且 seq=0 不覆盖 task.lastSeq", () => {
    const h = makeHarness();
    const shouldRefreshProgressUI = vi.fn(h.deps.shouldRefreshProgressUI);
    h.deps.shouldRefreshProgressUI = shouldRefreshProgressUI;
    h.task.lastSeq = 7;
    applyProbeEventFrom(mk("probe.speed", { stage: "stage3_get", current_speed_mb_s: 12 }, 0), h.deps);
    expect(shouldRefreshProgressUI).not.toHaveBeenCalled();
    expect(h.task.lastSeq).toBe(7);
  });

  it("probe.preprocessed：写入 IP 池统计并推送阶段 trace", () => {
    const h = makeHarness();
    applyProbeEventFrom(mk("probe.preprocessed", { accepted: 10, filtered: 2, invalid: 1, total: 13, source_statuses: [] }), h.deps);
    expect(h.summary).toMatchObject({ accepted: 10, filtered: 2, invalid: 1, total: 13, processed: 0, passed: 0, failed: 0 });
    expect(h.task.stage).toBe("stage0_pool");
    expect(h.taskSessionState.value).toBe("active_runtime");
    expect(h.deps.applySourceStatuses).toHaveBeenCalledWith([]);
    expect(h.deps.finishTaskAction).toHaveBeenCalledWith("start");
    expect(h.deps.finishTaskAction).toHaveBeenCalledWith("rerun");
    expect(h.deps.pushProcessTrace).toHaveBeenCalledWith(expect.objectContaining({ title: "阶段0 IP池完成", stage: "stage0_pool" }));
    expect(h.task.lastSeq).toBe(1);
    expect(h.task.lastEvent).toBe("probe.preprocessed");
  });

  it("probe.progress：按 payload 更新统计与阶段", () => {
    const h = makeHarness();
    applyProbeEventFrom(mk("probe.progress", { stage: "stage1_tcp", processed: 5, passed: 4, failed: 1, total: 10 }), h.deps);
    expect(h.summary).toMatchObject({ processed: 5, passed: 4, failed: 1, total: 10 });
    expect(h.task.stage).toBe("stage1_tcp");
    expect(h.deps.pushProcessTrace).toHaveBeenCalledWith(expect.objectContaining({ title: `${stageTitle("stage1_tcp")}进行中` }));
  });

  it("probe.progress：文件测速带成功配额时记录配额并写进日志文案", () => {
    const h = makeHarness();
    applyProbeEventFrom(mk("probe.progress", { stage: "stage3_get", processed: 12, passed: 2, failed: 10, total: 2000, qualified_target: 5 }), h.deps);
    expect(h.summary).toMatchObject({ processed: 12, passed: 2, downloadTarget: 5, total: 2000 });
    expect(h.deps.pushProcessTrace).toHaveBeenCalledWith(expect.objectContaining({ key: "progress:stage3_get", detail: expect.stringContaining("目标 2/5") }));
    applyProbeEventFrom(mk("probe.progress", { stage: "stage1_tcp", processed: 3, passed: 3, failed: 0, total: 10 }, 2), h.deps);
    expect(h.summary.downloadTarget).toBe(0);
  });

  it("probe.stage_summary：每条阶段结束写一条汇总，并用最终计数对齐看板", () => {
    const h = makeHarness();
    applyProbeEventFrom(
      mk("probe.stage_summary", {
        counts: { failed: 6, input: 10, passed: 4, total: 10 },
        duration_ms: 12500,
        reasons: [
          { count: 5, label: "TCP 无响应", reason: "tcp_no_response" },
          { count: 1, label: "TCP 丢包超上限", reason: "tcp_loss_above_limit" },
        ],
        stage: "stage1_tcp",
      }),
      h.deps,
    );
    expect(h.task.stage).toBe("stage1_tcp");
    expect(h.summary).toMatchObject({ failed: 6, passed: 4, processed: 10, total: 10 });
    expect(h.deps.pushProcessTrace).toHaveBeenCalledWith(
      expect.objectContaining({
        detail: "输入 10 → 通过 4 / 淘汰 6（TCP 无响应 5、TCP 丢包超上限 1），耗时 13 秒",
        stage: "stage1_tcp",
        title: `${stageTitle("stage1_tcp")}汇总`,
        tone: "success",
      }),
    );
  });

  it("probe.stage_summary：阶段 3 达到成功上限提前结束时保留 0 失败与未测数，且 probe.completed 对账不回退", () => {
    const h = makeHarness();
    applyProbeEventFrom(
      mk(
        "probe.stage_summary",
        {
          counts: { failed: 0, input: 100, passed: 15, processed: 15, skipped: 85, total: 100 },
          duration_ms: 4200,
          stage: "stage3_get",
        },
        1,
      ),
      h.deps,
    );
    expect(h.summary).toMatchObject({ failed: 0, passed: 15, processed: 15, total: 100 });
    expect(h.deps.pushProcessTrace).toHaveBeenCalledWith(
      expect.objectContaining({
        detail: "输入 100 → 通过 15 / 淘汰 0 / 未测 85，耗时 4 秒",
        stage: "stage3_get",
        tone: "success",
      }),
    );

    applyProbeEventFrom(
      mk(
        "probe.completed",
        {
          exported: 15,
          failed: 0,
          passed: 15,
          processed: 15,
          result_count: 15,
          skipped: 85,
          total: 100,
        },
        2,
      ),
      h.deps,
    );
    expect(h.summary).toMatchObject({ exported: 15, failed: 0, passed: 15, processed: 15, total: 100 });
  });

  it("probe.speed 初始空采样：提前返回，不推进面板与动态", () => {
    const h = makeHarness();
    applyProbeEventFrom(mk("probe.speed", { ip: "1.1.1.1", elapsed_ms: 0, bytes_read: 0, current_ready: false, average_ready: false, current_speed_mb_s: 0, average_speed_mb_s: 0 }), h.deps);
    expect(h.downloadSpeedRows.length).toBe(0);
    expect(h.downloadSpeedState.active).toBe(false);
    expect(h.deps.pushActivity).not.toHaveBeenCalled();
    expect(h.task.lastSeq).toBe(1); // 序号仍推进
  });

  it("probe.speed 正常采样：面板、实时行、trace 与动态全更新", () => {
    const h = makeHarness();
    applyProbeEventFrom(mk("probe.speed", { ip: "1.1.1.1", port: 443, colo: "SJC", current_speed_mb_s: 10, average_speed_mb_s: 8, bytes_read: 1000, elapsed_ms: 500, current_ready: true, average_ready: true }), h.deps);
    expect(h.downloadSpeedState).toMatchObject({ active: true, ip: "1.1.1.1", port: 443, colo: "SJC", currentSpeedMbS: 10, averageSpeedMbS: 8, bytesRead: 1000, elapsedMs: 500 });
    expect(h.downloadSpeedRows.length).toBe(1);
    expect(h.deps.updateDownloadSpeedTrace).toHaveBeenCalledWith("1.1.1.1", "SJC", "2026-11-21T00:00:00Z", { port: 443, speedMbS: 10 });
    expect(h.deps.ensureDownloadSpeedRowPruneTimer).toHaveBeenCalled();
    expect(h.deps.pushActivity).toHaveBeenCalled();
  });

  it("probe.speed 低于最低速度一半时不写入实时进程详情，达到一半即显示", () => {
    const h = makeHarness({ activeMinDownloadMBs: ref(10) });
    applyProbeEventFrom(mk("probe.speed", { ip: "1.1.1.1", port: 443, colo: "NRT", current_speed_mb_s: 4.9, bytes_read: 500, elapsed_ms: 500 }, 1), h.deps);
    expect(h.deps.updateDownloadSpeedTrace).not.toHaveBeenCalled();
    applyProbeEventFrom(mk("probe.speed", { ip: "1.1.1.1", port: 443, colo: "NRT", current_speed_mb_s: 5, bytes_read: 1000, elapsed_ms: 1000 }, 2), h.deps);
    expect(h.deps.updateDownloadSpeedTrace).toHaveBeenCalledWith("1.1.1.1", "NRT", "2026-11-21T00:00:00Z", { port: 443, speedMbS: 5 });
  });

  it("probe.speed 并发采样落在进度节流窗口内时仍保留达标实时详情", () => {
    const h = makeHarness({ activeMinDownloadMBs: ref(10), shouldRefreshProgressUI: () => false });
    applyProbeEventFrom(mk("probe.speed", { ip: "2.2.2.2", port: 8443, colo: "HKG", current_speed_mb_s: 8, bytes_read: 1000, elapsed_ms: 500 }, 1), h.deps);
    expect(h.deps.updateDownloadSpeedTrace).toHaveBeenCalledWith("2.2.2.2", "HKG", "2026-11-21T00:00:00Z", { port: 8443, speedMbS: 8 });
  });

  it("probe.cancelled 含第三阶段部分结果时触发对账与提前推送回调", () => {
    const onCancelledWithPartialResults = vi.fn();
    const h = makeHarness({ onCancelledWithPartialResults });
    applyProbeEventFrom(
      mk("probe.cancelled", {
        exported: 2,
        has_partial_results: true,
        message: "提前终止，保留 2 条结果",
        passed: 2,
        result_count: 2,
        stage: "stage3_get",
        target_path: "C:/partial.csv",
      }),
      h.deps,
    );
    expect(h.taskSessionState.value).toBe("idle");
    expect(h.summary.passed).toBe(2);
    expect(h.task.exportPath).toBe("C:/partial.csv");
    expect(h.deps.reconcileTaskData).toHaveBeenCalledWith("task-1", { switchToResultsOnData: true });
    expect(onCancelledWithPartialResults).toHaveBeenCalledWith(expect.objectContaining({ exportPath: "C:/partial.csv", resultCount: 2, taskId: "task-1" }));
  });

  it("probe.speed 单并发换 IP：重置面板", () => {
    const h = makeHarness();
    h.downloadSpeedState.ip = "9.9.9.9";
    applyProbeEventFrom(mk("probe.speed", { ip: "1.1.1.1", current_speed_mb_s: 5, average_speed_mb_s: 5, bytes_read: 10, elapsed_ms: 100 }), h.deps);
    expect(h.deps.resetDownloadSpeedState).toHaveBeenCalled();
  });

  it("probe.completed 有结果：统计取最大值、历史 completed、对账并跳转", () => {
    const h = makeHarness();
    applyProbeEventFrom(mk("probe.completed", { exported: 3, passed: 3, result_count: 3, target_path: "C:/r.csv", source_path: "C:/s.csv", warnings: ["w"] }), h.deps);
    expect(h.summary.exported).toBe(3);
    expect(h.summary.passed).toBe(3);
    expect(h.taskResultCSVPath.value).toBe("C:/s.csv");
    expect(h.task.exportPath).toBe("C:/r.csv");
    expect(h.probeWarnings.value).toEqual(["w"]);
    expect(h.deps.pushWarningTrace).toHaveBeenCalledWith(["w"], "2026-11-21T00:00:00Z");
    expect(h.deps.updateHistory).toHaveBeenCalledWith(expect.objectContaining({ tone: "completed", targetPath: "C:/r.csv" }));
    expect(h.deps.reconcileTaskData).toHaveBeenCalledWith("task-1", { switchToResultsOnData: true });
    expect(h.deps.showToast).toHaveBeenCalledWith("探测任务已完成", "success");
    expect(h.taskSessionState.value).toBe("idle");
    expect(h.task.active).toBe(false);
  });

  it("probe.completed 无结果：历史 no_results，提示 info", () => {
    const h = makeHarness();
    applyProbeEventFrom(mk("probe.completed"), h.deps);
    expect(h.deps.updateHistory).toHaveBeenCalledWith(expect.objectContaining({ tone: "no_results" }));
    expect(h.deps.showToast).toHaveBeenCalledWith("任务结束但没有可用结果", "info");
    expect(h.deps.reconcileTaskData).toHaveBeenCalledWith("task-1", { switchToResultsOnData: false });
  });

  it("probe.failed：persisted_only 会话态保留", () => {
    const h = makeHarness();
    h.activeTaskSessionState.value = "persisted_only";
    applyProbeEventFrom(mk("probe.failed", { message: "上游超时" }), h.deps);
    expect(h.taskSessionState.value).toBe("persisted_only");
    expect(h.deps.updateHistory).toHaveBeenCalledWith(expect.objectContaining({ tone: "failed" }));
    expect(h.deps.showToast).toHaveBeenCalledWith(expect.any(String), "error");
    expect(h.task.active).toBe(false);
  });

  it("probe.cancelled：会话转 persisted_only，历史 cancelled", () => {
    const h = makeHarness();
    applyProbeEventFrom(mk("probe.cancelled"), h.deps);
    expect(h.taskSessionState.value).toBe("persisted_only");
    expect(h.deps.updateHistory).toHaveBeenCalledWith(expect.objectContaining({ tone: "cancelled", title: "任务已终止" }));
    expect(h.deps.showToast).toHaveBeenCalledWith("探测任务已终止", "info");
  });

  it("scheduler.updated：仅通知刷新调度状态，不扰动当前任务态", () => {
    const h = makeHarness();
    const onSchedulerUpdated = vi.fn();
    h.deps.onSchedulerUpdated = onSchedulerUpdated;
    applyProbeEventFrom({ event: "scheduler.updated", payload: {}, schema_version: "cfst-gui-event-v2", seq: 9, task_id: "", ts: "" }, h.deps);
    expect(onSchedulerUpdated).toHaveBeenCalledTimes(1);
    expect(h.task.lastSeq).toBe(0);
    expect(h.task.taskId).toBe("task-1");
  });

  it("probe.cooling 可恢复：暂停动作收尾、清测速表并保留进程中的实时测速详情", () => {
    const h = makeHarness();
    applyProbeEventFrom(mk("probe.cooling", { recoverable: true, reason: "限速" }), h.deps);
    expect(h.deps.finishTaskAction).toHaveBeenCalledWith("pause");
    expect(h.taskSessionState.value).toBe("paused_runtime");
    expect(h.task.stage).toBe("cooling");
    expect(h.downloadSpeedState.active).toBe(false);
    expect(h.deps.stopDownloadSpeedRowPruneTimer).toHaveBeenCalled();
    expect(h.deps.clearDownloadSpeedTraceEntries).not.toHaveBeenCalled();
    expect(h.deps.pushProcessTrace).toHaveBeenCalledWith(expect.objectContaining({ title: "任务进入冷却", detail: "限速" }));
  });

  it("probe.cooling 将 cancel requested 映射为中文取消请求", () => {
    const h = makeHarness();
    applyProbeEventFrom(mk("probe.cooling", { recoverable: false, reason: "cancel requested" }), h.deps);
    expect(h.deps.pushProcessTrace).toHaveBeenCalledWith(expect.objectContaining({ title: "任务进入冷却", detail: "取消请求" }));
    expect(h.deps.setStatus).toHaveBeenCalledWith(expect.objectContaining({ title: "任务进入冷却", detail: "取消请求" }));
  });

  it("probe.partial_export：累计导出数并记 partial 历史", () => {
    const h = makeHarness();
    applyProbeEventFrom(mk("probe.partial_export", { written: 2, source_path: "C:/s.csv", target_path: "C:/r.csv" }), h.deps);
    expect(h.summary.exported).toBe(2);
    expect(h.taskResultCSVPath.value).toBe("C:/s.csv");
    expect(h.task.exportPath).toBe("C:/r.csv");
    expect(h.taskSessionState.value).toBe("active_runtime");
    expect(h.deps.updateHistory).toHaveBeenCalledWith(expect.objectContaining({ tone: "partial" }));
  });

  it("probe.export_completed：系统导出完成提示与历史", () => {
    const h = makeHarness();
    applyProbeEventFrom(mk("probe.export_completed", { written: 4 }), h.deps);
    expect(h.summary.exported).toBe(4);
    expect(h.taskSessionState.value).toBe("idle");
    expect(h.deps.updateHistory).toHaveBeenCalledWith(expect.objectContaining({ tone: "completed" }));
    expect(h.deps.showToast).toHaveBeenCalledWith("Android 系统导出完成", "success");
  });

  it("probe.edge_rejected：1034 与 403 分别落 trace", () => {
    const h = makeHarness();
    applyProbeEventFrom(mk("probe.edge_rejected", { items: [{ ip: "1.2.3.4", note: "1034", message: "", stage: "stage3_get" }] }), h.deps);
    expect(h.deps.pushProcessTrace).toHaveBeenCalledWith(expect.objectContaining({ title: "边缘 IP 受限 1034", tone: "warning" }));
  });

  it("probe.url_rotated：更新当前测速地址并写入进程日志", () => {
    const h = makeHarness();
    applyProbeEventFrom(
      mk("probe.url_rotated", {
        from_url: "https://speed.cloudflare.com/__down?bytes=99999999",
        to_url: "https://st.net24.de5.net/512m",
        url: "https://st.net24.de5.net/512m",
        stage: "stage3_get",
      }),
      h.deps,
    );
    expect(h.downloadSpeedState.url).toBe("https://st.net24.de5.net/512m");
    expect(h.activeDownloadURL.value).toBe("https://st.net24.de5.net/512m");
    expect(h.deps.pushProcessTrace).toHaveBeenCalledWith(expect.objectContaining({ title: "测速地址轮换", stage: "stage3_get", tone: "warning" }));
  });

  it("进度节流：不刷新状态与 trace，但序号与动态照常", () => {
    const h = makeHarness({ shouldRefreshProgressUI: () => false });
    applyProbeEventFrom(mk("probe.progress", { stage: "stage1_tcp", processed: 5, passed: 4, failed: 1, total: 10 }), h.deps);
    expect(h.deps.setStatus).not.toHaveBeenCalled();
    expect(h.deps.pushProcessTrace).not.toHaveBeenCalled();
    expect(h.summary.processed).toBe(0);
    expect(h.task.lastSeq).toBe(1);
    expect(h.deps.pushActivity).toHaveBeenCalled();
  });
});
