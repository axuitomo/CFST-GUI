import { describe, expect, it } from "vitest";
import { applyFunnelProgress, applyFunnelSummary, createEmptyStageFunnel, finalizeStageFunnel, resetStageFunnel } from "./stageFunnel";

describe("stageFunnel", () => {
  it("tracks running progress and stage summary with sorted drop reasons", () => {
    const state = createEmptyStageFunnel();
    applyFunnelProgress(state, "stage1_tcp", { failed: 10, passed: 20, processed: 30, total: 100 });
    expect(state.stage1_tcp.status).toBe("running");
    expect(state.stage1_tcp.input).toBe(100);

    applyFunnelSummary(state, {
      counts: { failed: 80, input: 100, passed: 20, processed: 100 },
      duration_ms: 1200,
      reasons: [
        { count: 12, label: "丢包超限" },
        { count: 68, label: "超时" },
      ],
      stage: "stage1_tcp",
    });
    expect(state.stage1_tcp.status).toBe("done");
    expect(state.stage1_tcp.reasons.map((item) => item.label)).toEqual(["超时", "丢包超限"]);

    resetStageFunnel(state);
    expect(state.stage1_tcp.status).toBe("idle");
    expect(state.stage1_tcp.input).toBe(0);
  });

  it("finalizes running stage on cancel or failure without leaving pulsing state", () => {
    const state = createEmptyStageFunnel();
    applyFunnelProgress(state, "stage1_tcp", { failed: 20, passed: 10, processed: 30, total: 90 });
    finalizeStageFunnel(state, "cancelled");
    expect(state.stage1_tcp.status).toBe("stopped");

    applyFunnelProgress(state, "stage2_trace", { failed: 5, passed: 0, processed: 5, total: 10 });
    finalizeStageFunnel(state, "failed");
    expect(state.stage2_trace.status).toBe("failed");
  });
});
