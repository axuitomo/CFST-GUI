import { beforeEach, describe, expect, it, vi } from "vitest";

const { loadSchedulerStatus, runScheduler } = vi.hoisted(() => ({ loadSchedulerStatus: vi.fn(), runScheduler: vi.fn() }));

vi.mock("../lib/bridge", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../lib/bridge")>();
  return { ...actual, loadSchedulerStatus, runScheduler };
});

import { createDefaultSettingsForm } from "../lib/config/settingsForm";
import { useScheduler, type UseSchedulerDeps } from "./useScheduler";

function makeDeps() {
  const settings = createDefaultSettingsForm();
  const deps: UseSchedulerDeps = {
    settings,
    appendLog: vi.fn(),
    showToast: vi.fn(),
    pushActivity: vi.fn(),
    flushDraftSave: vi.fn(async () => {}),
    persistCurrentConfig: vi.fn(async () => true),
  };
  return { deps, settings };
}

describe("useScheduler", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    loadSchedulerStatus.mockResolvedValue({ ok: true, message: "", warnings: [], data: { enabled: true } });
  });

  it("读取定时状态：成功写入", async () => {
    const { deps } = makeDeps();
    const api = useScheduler(deps);
    await api.refreshSchedulerStatus();
    expect(api.schedulerStatus.value).toEqual({ enabled: true });
  });

  it("SCHEDULER_UNSUPPORTED：静默置空，不推送动态", async () => {
    loadSchedulerStatus.mockResolvedValue({ ok: false, code: "SCHEDULER_UNSUPPORTED", message: "", warnings: [], data: null });
    const { deps } = makeDeps();
    const api = useScheduler(deps);
    await api.refreshSchedulerStatus();
    expect(api.schedulerStatus.value).toBeNull();
    expect(deps.pushActivity).not.toHaveBeenCalled();
  });

  it("每日时间失焦：未启用总开关时也校验并持久化每日时间", async () => {
    const { deps, settings } = makeDeps();
    settings.schedulerEnabled = false;
    settings.canaryLevel2TriggerMode = "daily";
    settings.canaryLevel2DailyTimes = "7:30";
    const api = useScheduler(deps);
    await api.handleSchedulerDailyTimesBlur();
    expect(deps.flushDraftSave).toHaveBeenCalled();
    expect(settings.canaryLevel2DailyTimes).toBe("07:30");
    expect(deps.persistCurrentConfig).toHaveBeenCalled();
  });

  it("每日时间失焦：非法时间拦截，合法时间归一后保存并刷新", async () => {
    const { deps, settings } = makeDeps();
    settings.schedulerEnabled = true;
    settings.schedulerTriggerMode = "daily";
    settings.schedulerDailyTimes = "不是时间";
    const api = useScheduler(deps);
    await api.handleSchedulerDailyTimesBlur();
    expect(deps.showToast).toHaveBeenCalledWith("请填写有效的每日定时时间", "error");
    expect(deps.persistCurrentConfig).not.toHaveBeenCalled();
    expect(deps.flushDraftSave).not.toHaveBeenCalled();
    settings.schedulerDailyTimes = "8:00\n20:00";
    await api.handleSchedulerDailyTimesBlur();
    expect(settings.schedulerDailyTimes).toBe("08:00\n20:00");
    expect(deps.persistCurrentConfig).toHaveBeenCalledWith(expect.objectContaining({ skipIfUnchanged: true, silentSuccess: true }));
    expect(loadSchedulerStatus).toHaveBeenCalled();
  });

  it("立即试跑：按指定级别调用 scheduler.run 并刷新状态", async () => {
    runScheduler.mockResolvedValue({ ok: true, message: "已完成", warnings: [], data: { enabled: true } });
    const { deps } = makeDeps();
    const api = useScheduler(deps);
    await api.runCanaryLevel("level1");
    expect(runScheduler).toHaveBeenCalledWith({ level: "level1" });
    expect(deps.persistCurrentConfig).toHaveBeenCalled();
    expect(api.runningCanaryLevel.value).toBeNull();
    expect(loadSchedulerStatus).toHaveBeenCalled();
  });

  it("立即试跑：Android 异步接收 PROBE_ACCEPTED 时不提前刷新状态并通知 onTaskAccepted", async () => {
    const onTaskAccepted = vi.fn();
    runScheduler.mockResolvedValue({ ok: true, code: "PROBE_ACCEPTED", task_id: "canary-9", message: "已提交前台服务", warnings: [], data: null });
    const { deps } = makeDeps();
    deps.onTaskAccepted = onTaskAccepted;
    const api = useScheduler(deps);
    await api.runCanaryLevel("level1");
    expect(onTaskAccepted).toHaveBeenCalledWith("canary-9");
    expect(deps.showToast).toHaveBeenCalledWith("已提交前台服务");
    expect(loadSchedulerStatus).not.toHaveBeenCalled();
  });

  it("每日时间失焦：按级别独立校验，L3 未填完时不阻塞保存 L2", async () => {
    const { deps, settings } = makeDeps();
    settings.canaryLevel2TriggerMode = "daily";
    settings.canaryLevel2DailyTimes = "6:00";
    settings.schedulerTriggerMode = "daily";
    settings.schedulerDailyTimes = "";
    const api = useScheduler(deps);
    await api.handleSchedulerDailyTimesBlur("level2");
    expect(settings.canaryLevel2DailyTimes).toBe("06:00");
    expect(deps.persistCurrentConfig).toHaveBeenCalled();
  });
});
