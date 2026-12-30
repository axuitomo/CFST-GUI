import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { computed, reactive, ref } from "vue";
import { useStartupSync, type StartupSyncDeps } from "./useStartupSync";

const { getAndroidRuntimeStatus, loadConfig, listenToProbeEvents, readDashboardCache, writeDashboardCache, lifecycle } = vi.hoisted(() => ({
  getAndroidRuntimeStatus: vi.fn(async (): Promise<{ ok: boolean; data?: unknown }> => ({ ok: false })),
  loadConfig: vi.fn(),
  listenToProbeEvents: vi.fn(async () => () => {}),
  readDashboardCache: vi.fn((): unknown => null),
  writeDashboardCache: vi.fn(),
  lifecycle: { capture: false, mounted: [] as Array<() => unknown>, unmounted: [] as Array<() => unknown> },
}));

vi.mock("vue", async (importOriginal) => {
  const actual = await importOriginal<typeof import("vue")>();
  return {
    ...actual,
    onMounted: (fn: () => unknown) => {
      if (lifecycle.capture) lifecycle.mounted.push(fn);
      else actual.onMounted(fn);
    },
    onBeforeUnmount: (fn: () => unknown) => {
      if (lifecycle.capture) lifecycle.unmounted.push(fn);
      else actual.onBeforeUnmount(fn);
    },
  };
});

vi.mock("../lib/bridge", () => ({
  getAndroidRuntimeStatus,
  listTaskSnapshots: vi.fn(async () => ({ ok: true, data: { items: [] } })),
  listenToProbeEvents,
  loadConfig,
  normalizeConfigSnapshot: vi.fn((value: unknown) => value),
  onBridgeRuntimeReady: vi.fn(() => () => {}),
  rebindProbeEventListener: vi.fn(async () => {}),
  subscribeDroppedSources: vi.fn(() => () => {}),
}));
vi.mock("../lib/results/dashboardCache", () => ({ readDashboardCache, writeDashboardCache }));

function makeDeps(overrides: Partial<StartupSyncDeps> = {}) {
  return {
    loading: ref(false),
    probeWarnings: ref<string[]>([]),
    configPath: ref(""),
    appInfo: ref({ platform: "windows" }),
    status: reactive({ title: "", detail: "", tone: "idle" }),
    summary: reactive({ processed: 0, total: 0, succeeded: 0, failed: 0, exported: 0 }),
    task: reactive({ taskId: "", active: false, exportPath: "", stage: "" }),
    taskSnapshot: ref(null),
    startupSyncing: ref(false),
    taskSessionState: ref("idle"),
    hasActiveTask: ref(false),
    finishTaskAction: vi.fn(),
    activityFeed: ref([]),
    pushActivity: vi.fn(),
    showToast: vi.fn(),
    navigateTo: vi.fn(),
    setStatus: vi.fn(),
    appendLog: vi.fn(),
    commandDiagnosticPayload: vi.fn((result: unknown) => result),
    applyTaskSnapshot: vi.fn(),
    refreshTaskData: vi.fn(async () => {}),
    reconcileTaskData: vi.fn(async () => {}),
    summarizeFailureSummary: vi.fn(() => ""),
    applyProbeEvent: vi.fn(),
    handleBeforeUnload: vi.fn(),
    prefetchViews: vi.fn(),
    refreshAppInfo: vi.fn(async () => {}),
    applyStorageStatus: vi.fn(),
    statusDetailWithStorage: vi.fn((message: string) => message),
    storageStatus: ref(null),
    applyConfigSnapshot: vi.fn(),
    maybeRestoreDraft: vi.fn(async () => {}),
    markConfigHydrated: vi.fn(),
    setLastSavedSnapshotSignature: vi.fn(),
    currentSnapshotSignature: vi.fn(() => ""),
    flushPendingSettingsSave: vi.fn(),
    cancelPersistenceTimers: vi.fn(),
    flushDraftSave: vi.fn(async () => {}),
    applySourceProfileStore: vi.fn(),
    markSourceSaveBaselines: vi.fn(),
    refreshDroppedSources: vi.fn(async () => {}),
    updateHistory: vi.fn(),
    hydrateResultPushSettings: vi.fn(),
    migrateResultHistory: vi.fn(async () => {}),
    androidBatteryStatus: ref(null),
    androidKeepAliveStatus: ref(null),
    refreshAndroidBatteryStatus: vi.fn(async () => {}),
    refreshAndroidNotificationStatus: vi.fn(async () => {}),
    refreshAndroidKeepAliveStatus: vi.fn(async () => {}),
    handleAndroidNotificationWindowFocus: vi.fn(),
    handleAndroidNotificationVisibilityChange: vi.fn(),
    refreshColoDictionaryStatus: vi.fn(async () => {}),
    refreshSchedulerStatus: vi.fn(async () => {}),
    ensureAdaptiveViewportOnStartup: vi.fn(async () => {}),
    scheduleViewportSizeRefresh: vi.fn(),
    stopViewportResizeTimer: vi.fn(),
    uninstallAndroidViewportTracking: vi.fn(),
    installThemeTracking: vi.fn(),
    detachThemeMediaListener: vi.fn(),
    stopThemeRefreshTimer: vi.fn(),
    stopDownloadSpeedRowPruneTimer: vi.fn(),
    ...overrides,
  } as unknown as StartupSyncDeps;
}

describe("useStartupSync", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    readDashboardCache.mockReturnValue(null);
    vi.stubGlobal("window", {
      setTimeout: (...args: Parameters<typeof setTimeout>) => setTimeout(...args),
      clearTimeout: (...args: Parameters<typeof clearTimeout>) => clearTimeout(...args),
      addEventListener: vi.fn(),
      removeEventListener: vi.fn(),
    });
  });
  afterEach(() => {
    vi.useRealTimers();
    vi.unstubAllGlobals();
  });

  it("fills the first frame from the dashboard cache and keeps actions locked", () => {
    readDashboardCache.mockReturnValue({
      activityFeed: [],
      status: { title: "缓存标题", detail: "缓存详情", tone: "running" },
      summary: { processed: 3, total: 10, succeeded: 2, failed: 1, exported: 0 },
      taskSnapshot: { task_id: "task-cache", status: "running", session_state: "active_runtime", updated_at: "2026-08-06T00:00:00Z" },
      updatedAt: "2026-08-06T00:00:00Z",
    });
    const deps = makeDeps();
    useStartupSync(deps);
    expect(deps.status.title).toBe("缓存标题");
    expect(deps.summary.processed).toBe(3);
    expect(deps.task.taskId).toBe("task-cache");
    expect(deps.startupSyncing.value).toBe(true);
  });

  it("leaves the optimistic period untouched when no cache exists", () => {
    const deps = makeDeps();
    useStartupSync(deps);
    expect(deps.startupSyncing.value).toBe(false);
    expect(deps.status.title).toBe("");
  });

  it("ends the optimistic period and flushes the cache once after finishStartupSync", async () => {
    vi.useFakeTimers();
    const deps = makeDeps({ startupSyncing: ref(true) });
    const api = useStartupSync(deps);
    api.finishStartupSync();
    expect(deps.startupSyncing.value).toBe(false);
    expect(writeDashboardCache).not.toHaveBeenCalled();
    await vi.advanceTimersByTimeAsync(1000);
    expect(writeDashboardCache).toHaveBeenCalledTimes(1);
  });

  it("surfaces a config read failure without leaving the loading flag set", async () => {
    loadConfig.mockResolvedValueOnce({ ok: false, message: "读取配置失败。", warnings: [] });
    const deps = makeDeps();
    const api = useStartupSync(deps);
    await api.refreshConfig();
    expect(deps.showToast).toHaveBeenCalledWith("读取配置失败。", "error");
    expect(deps.loading.value).toBe(false);
    expect(deps.setStatus).toHaveBeenCalledWith(expect.objectContaining({ tone: "failed" }));
  });

  it("preserves non-idle cached status during refreshConfig without emitting a cold-start success toast", async () => {
    loadConfig.mockResolvedValueOnce({ ok: true, data: { config_snapshot: {} }, message: "配置已加载。", warnings: [] });
    const deps = makeDeps({
      startupSyncing: ref(true),
      status: reactive({ title: "已完成", detail: "历史任务", tone: "completed" }) as StartupSyncDeps["status"],
    });
    const api = useStartupSync(deps);
    await api.refreshConfig();
    expect(deps.setStatus).not.toHaveBeenCalled();
    expect(deps.showToast).not.toHaveBeenCalled();
    expect(deps.loading.value).toBe(false);
  });

  it("clears stale active state on Android foreground reconciliation when native service is stopped", async () => {
    vi.useFakeTimers();
    getAndroidRuntimeStatus.mockResolvedValueOnce({
      ok: true,
      data: {
        foreground_service_running: false,
        runtime_attached: false,
        session_state: "idle",
        task_id: "",
        task_snapshot: null,
      },
    });
    const deps = makeDeps({
      appInfo: ref({ platform: "android" }) as StartupSyncDeps["appInfo"],
      hasActiveTask: computed(() => true),
      status: reactive({ title: "测速中", detail: "...", tone: "running" }) as StartupSyncDeps["status"],
      task: reactive({ taskId: "task-1", active: true, exportPath: "", stage: "stage1_tcp", acceptedAt: "" }) as StartupSyncDeps["task"],
      taskSessionState: ref("active_runtime"),
    });
    const api = useStartupSync(deps);
    await api.reconcileAndroidRuntimeOnForeground();

    expect(getAndroidRuntimeStatus).toHaveBeenCalledTimes(1);
    expect(deps.task.active).toBe(false);
    expect(deps.taskSessionState.value).toBe("idle");
    expect(deps.setStatus).toHaveBeenCalledWith(expect.objectContaining({ tone: "warning" }));
    await vi.advanceTimersByTimeAsync(1000);
    expect(writeDashboardCache).toHaveBeenCalled();
  });

  it("skips Android foreground reconciliation during accepted start grace window", async () => {
    const deps = makeDeps({
      appInfo: ref({ platform: "android" }) as StartupSyncDeps["appInfo"],
      hasActiveTask: computed(() => true),
      status: reactive({ title: "任务提交中", detail: "...", tone: "preparing" }) as StartupSyncDeps["status"],
      task: reactive({ taskId: "task-new", active: true, exportPath: "", stage: "accepted", acceptedAt: new Date().toISOString() }) as StartupSyncDeps["task"],
      taskSessionState: ref("active_runtime"),
    });
    const api = useStartupSync(deps);
    await api.reconcileAndroidRuntimeOnForeground();

    expect(getAndroidRuntimeStatus).not.toHaveBeenCalled();
    expect(deps.task.active).toBe(true);
  });

  it("disposes probe listener immediately if unmounted while listenToProbeEvents is pending", async () => {
    const dispose = vi.fn();
    let resolveListen!: (fn: () => void) => void;
    listenToProbeEvents.mockImplementationOnce(
      () =>
        new Promise((resolve) => {
          resolveListen = resolve;
        }),
    );
    vi.stubGlobal("document", { addEventListener: vi.fn(), removeEventListener: vi.fn() });
    lifecycle.capture = true;
    lifecycle.mounted = [];
    lifecycle.unmounted = [];
    try {
      useStartupSync(makeDeps());
      expect(lifecycle.mounted).toHaveLength(1);
      expect(lifecycle.unmounted).toHaveLength(1);
      const mountedTask = lifecycle.mounted[0]();
      await vi.waitFor(() => expect(listenToProbeEvents).toHaveBeenCalledTimes(1));
      lifecycle.unmounted[0]();
      resolveListen(dispose);
      await mountedTask;
      expect(dispose).toHaveBeenCalledTimes(1);
    } finally {
      lifecycle.capture = false;
      lifecycle.mounted = [];
      lifecycle.unmounted = [];
    }
  });
});
