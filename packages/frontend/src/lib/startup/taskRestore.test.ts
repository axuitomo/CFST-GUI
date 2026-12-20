import { describe, expect, it, vi } from "vitest";
import { ref } from "vue";
import { restoreLatestTaskState } from "./taskRestore";

const { listTaskSnapshots } = vi.hoisted(() => ({
  listTaskSnapshots: vi.fn(),
}));

vi.mock("../bridge", () => ({
  getAndroidRuntimeStatus: vi.fn(async () => ({ ok: false })),
  listTaskSnapshots,
}));

describe("restoreLatestTaskState", () => {
  it("applies the backend snapshot even when the dashboard cache already filled the same task id", async () => {
    const latest = {
      task_id: "task-1",
      status: "completed",
      session_state: "completed",
      updated_at: "2026-08-06T01:00:00Z",
    };
    listTaskSnapshots.mockResolvedValueOnce({ ok: true, data: { items: [latest] } });
    const applyTaskSnapshot = vi.fn();
    const setStatus = vi.fn();
    const reconcileTaskData = vi.fn(async () => {});
    const deps = {
      task: { taskId: "task-1", exportPath: "" },
      hasActiveTask: ref(false),
      finishTaskAction: vi.fn(),
      applyTaskSnapshot,
      summarizeFailureSummary: vi.fn(() => ""),
      setStatus,
      pushActivity: vi.fn(),
      updateHistory: vi.fn(),
      summary: { exported: 0 },
      reconcileTaskData,
      navigateTo: vi.fn(),
      appendLog: vi.fn(),
    };

    await restoreLatestTaskState(deps as never);

    expect(applyTaskSnapshot).toHaveBeenCalledWith(latest);
    expect(setStatus).toHaveBeenCalledWith(expect.objectContaining({ tone: "completed" }));
    expect(reconcileTaskData).toHaveBeenCalledWith("task-1", { switchToResultsOnData: false });
  });
});
