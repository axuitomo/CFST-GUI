// 启动同步编排：兜底计时、生命周期挂载与步骤串联；
// 配置读取、任务恢复与看板缓存分别见 lib/startup/*。
import { onBeforeUnmount, onMounted, ref } from "vue";
import { listenToProbeEvents, onBridgeRuntimeReady, rebindProbeEventListener, subscribeDroppedSources } from "../lib/bridge";
import { L } from "../lib/i18n";
import { createDashboardCacheSync } from "../lib/startup/dashboardCacheSync";
import type { CachedSourceProfileChips } from "../lib/results/dashboardCache";
import { refreshConfig as refreshConfigImpl } from "../lib/startup/configRefresh";
import { restoreAndroidRuntimeState, restoreLatestTaskState } from "../lib/startup/taskRestore";
import type { StartupSyncDeps } from "./startupSyncDeps";

export type { StartupSyncDeps } from "./startupSyncDeps";

export function useStartupSync(deps: StartupSyncDeps) {
  const {
    loading,
    probeWarnings,
    configPath,
    appInfo,
    status,
    summary,
    stageFunnel,
    sourceProfiles,
    task,
    taskSnapshot,
    startupSyncing,
    taskSessionState,
    hasActiveTask,
    finishTaskAction,
    activityFeed,
    pushActivity,
    showToast,
    navigateTo,
    setStatus,
    appendLog,
    commandDiagnosticPayload,
    applyTaskSnapshot,
    refreshTaskData,
    reconcileTaskData,
    summarizeFailureSummary,
    applyProbeEvent,
    handleBeforeUnload,
    prefetchViews,
    refreshAppInfo,
    applyStorageStatus,
    statusDetailWithStorage,
    storageStatus,
    applyConfigSnapshot,
    maybeRestoreDraft,
    markConfigHydrated,
    setLastSavedSnapshotSignature,
    currentSnapshotSignature,
    flushPendingSettingsSave,
    cancelPersistenceTimers,
    flushDraftSave,
    applySourceProfileStore,
    markSourceSaveBaselines,
    refreshDroppedSources,
    updateHistory,
    hydrateResultPushSettings,
    migrateResultHistory,
    androidBatteryStatus,
    androidKeepAliveStatus,
    refreshAndroidBatteryStatus,
    refreshAndroidNotificationStatus,
    refreshAndroidKeepAliveStatus,
    handleAndroidNotificationWindowFocus,
    handleAndroidNotificationVisibilityChange,
    refreshColoDictionaryStatus,
    refreshSchedulerStatus,
    ensureAdaptiveViewportOnStartup,
    scheduleViewportSizeRefresh,
    stopViewportResizeTimer,
    uninstallAndroidViewportTracking,
    installThemeTracking,
    detachThemeMediaListener,
    stopThemeRefreshTimer,
    stopDownloadSpeedRowPruneTimer,
  } = deps;
  let removeProbeListener: (() => void) | null = null;
  let removeDroppedSourcesListener: (() => void) | null = null;
  let removeRuntimeReadyListener: (() => void) | null = null;
  let startupFallbackTimer: number | undefined;
  let unmounted = false;
  let androidRuntimeReconcileInFlight = false;
  let schedulerRefreshInFlight = false;
  let deferredConfigStatus: { detail: string; title: string; tone: typeof status.tone } | null = null;
  const ANDROID_START_GRACE_MS = 5000;
  const cachedSourceProfileChips = ref<CachedSourceProfileChips | null>(null);

  const dashboardCache = createDashboardCacheSync({ activityFeed, cachedSourceProfileChips, sourceProfiles, stageFunnel, status, startupSyncing, summary, task, taskSnapshot });
  const { restoreDashboardCache, scheduleDashboardCacheSave, disposeDashboardCacheTimer } = dashboardCache;

  // 桥调用永久挂起时的兜底：到点就结束乐观期，不留一个永远点不动的界面。
  const startupTimedOut = ref(false);
  const STARTUP_SYNC_TIMEOUT_MS = 8000;

  function clearStartupFallbackTimer() {
    if (startupFallbackTimer !== undefined) {
      window.clearTimeout(startupFallbackTimer);
      startupFallbackTimer = undefined;
    }
  }

  // 启动同步收尾：乐观期结束，任务动作按真实状态重新计算。缓存的展示值不需要在这里清空，
  // 真实状态到达时已经逐项覆盖（状态由配置加载覆盖，任务与统计由任务快照覆盖）。
  // 乐观期内所有变化都被节流写入跳过，这里补一次，让缓存与同步结束后的看板一致。
  function finishStartupSync() {
    clearStartupFallbackTimer();
    deferredConfigStatus = null;
    startupSyncing.value = false;

    scheduleDashboardCacheSave();
  }

  // 启动与手动重试共用同一条兜底：乐观期内到点没结束，就结束乐观期并重新给出重试入口。
  // 乐观期已经正常结束时 startupSyncing 是 false，这次兜底让位，避免同步结束后误报「读取配置时间较长」。
  function armStartupFallback() {
    clearStartupFallbackTimer();
    if (unmounted) {
      return;
    }
    startupFallbackTimer = window.setTimeout(() => {
      startupFallbackTimer = undefined;
      if (unmounted || !startupSyncing.value) {
        return;
      }
      startupTimedOut.value = true;
      finishStartupSync();
      void refreshConfig();
    }, STARTUP_SYNC_TIMEOUT_MS);
  }

  async function retryStartupSync() {
    clearStartupFallbackTimer();
    startupTimedOut.value = false;
    startupSyncing.value = true;
    armStartupFallback();
    await Promise.all([refreshAppInfo(), refreshConfig()]);
    finishStartupSync();
  }

  restoreDashboardCache();

  async function refreshConfig() {
    await refreshConfigImpl({
      appendLog,
      applyConfigSnapshot,
      applySourceProfileStore,
      applyStorageStatus,
      commandDiagnosticPayload,
      configPath,
      currentSnapshotSignature,
      loading,
      markConfigHydrated,
      markSourceSaveBaselines,
      maybeRestoreDraft,
      probeWarnings,
      pushActivity,
      refreshDroppedSources,
      setLastSavedSnapshotSignature,
      setStatus,
      shouldPreserveStatus: () => startupSyncing.value && status.tone !== "idle",
      onDeferredConfigStatus: (next) => {
        deferredConfigStatus = next;
      },
      showToast,
      startupTimedOut,
      statusDetailWithStorage,
      storageStatus,
    });
  }

  // 桌面宿主可能在页面挂载后才延迟注入运行时标记；就绪后重拉一次 appInfo 让版本号等字段
  // 从占位值回填，并把可能误绑到 WebUI SSE 的事件通道校正回桌面事件通道。
  function handleBridgeRuntimeReady() {
    void refreshAppInfo();
    installThemeTracking();
    // 运行时就绪后，若启动竞态使 probe 事件通道误绑到 WebUI SSE，则在此校正回真实的桌面事件通道。
    void rebindProbeEventListener().catch(() => {
      // 重绑失败时保留现有通道；SSE onerror 与下一次就绪事件仍会再次触发校正。
    });
  }

  async function restoreAndroidRuntime(): Promise<boolean> {
    return restoreAndroidRuntimeState({
      androidBatteryStatus,
      androidKeepAliveStatus,
      appInfo,
      appendLog,
      applyTaskSnapshot,
      finishTaskAction,
      navigateTo,
      onDetachedWithoutSnapshot: () => {
        if (hasActiveTask.value || status.tone === "running" || status.tone === "preparing" || taskSessionState.value === "active_runtime") {
          task.active = false;
          task.stage = "idle";
          taskSessionState.value = "idle";
          setStatus({
            detail: L("Android 原生后台服务已停止，当前没有可重连的活动任务。", "Android background service stopped; no active task to reconnect."),
            title: L("后台任务已结束", "Background Task Ended"),
            tone: "warning",
          });
          pushActivity(L("后台任务已结束", "Background Task Ended"), L("Android 前台服务未运行，已清除过期运行态。", "Android foreground service is not running; stale runtime state cleared."));
        }
      },
      pushActivity,
      refreshTaskData,
      setStatus,
      task,
      taskSessionState,
    });
  }

  async function reconcileAndroidRuntimeOnForeground() {
    if (appInfo.value.platform !== "android" || androidRuntimeReconcileInFlight || startupSyncing.value || deps.isTaskActionInFlight?.()) {
      return;
    }
    const frontendThinksActive = hasActiveTask.value || status.tone === "running" || status.tone === "preparing" || taskSessionState.value === "active_runtime";
    if (!frontendThinksActive) {
      return;
    }
    const acceptedMs = Date.parse(task.acceptedAt || "");
    if (task.stage === "accepted" || (Number.isFinite(acceptedMs) && Date.now() - acceptedMs < ANDROID_START_GRACE_MS)) {
      return;
    }
    androidRuntimeReconcileInFlight = true;
    try {
      await restoreAndroidRuntime();
      scheduleDashboardCacheSave();
    } finally {
      androidRuntimeReconcileInFlight = false;
    }
  }

  async function refreshSchedulerOnForeground() {
    if (startupSyncing.value || schedulerRefreshInFlight) {
      return;
    }
    schedulerRefreshInFlight = true;
    try {
      await refreshSchedulerStatus();
    } finally {
      schedulerRefreshInFlight = false;
    }
  }

  function handleAndroidRuntimeVisibilityChange() {
    if (typeof document !== "undefined" && document.visibilityState === "visible") {
      void reconcileAndroidRuntimeOnForeground();
      void refreshSchedulerOnForeground();
    }
  }

  function handleAndroidRuntimeFocus() {
    void reconcileAndroidRuntimeOnForeground();
    void refreshSchedulerOnForeground();
  }

  async function restoreTaskHistory(): Promise<boolean> {
    return restoreLatestTaskState({
      appendLog,
      applyTaskSnapshot,
      finishTaskAction,
      hasActiveTask,
      navigateTo,
      pushActivity,
      reconcileTaskData,
      setStatus,
      summary,
      summarizeFailureSummary,
      task,
      updateHistory,
    });
  }

  async function runStartupStep(label: string, step: () => Promise<void>) {
    try {
      await step();
    } catch (error) {
      const message = error instanceof Error ? error.message : String(error);
      appendLog(`${label}.failed`, message);
      pushActivity(L("启动步骤失败", "Startup Step Failed"), message);
      showToast(message || L("启动步骤失败", "Startup step failed"), "error");
    }
  }

  onMounted(async () => {
    window.addEventListener("resize", scheduleViewportSizeRefresh);
    window.addEventListener("beforeunload", handleBeforeUnload);
    window.addEventListener("pagehide", flushPendingSettingsSave);
    document.addEventListener("visibilitychange", flushPendingSettingsSave);
    window.addEventListener("focus", handleAndroidNotificationWindowFocus);
    window.addEventListener("focus", handleAndroidRuntimeFocus);
    removeRuntimeReadyListener = onBridgeRuntimeReady(handleBridgeRuntimeReady);
    document.addEventListener("visibilitychange", handleAndroidNotificationVisibilityChange);
    document.addEventListener("visibilitychange", handleAndroidRuntimeVisibilityChange);
    installThemeTracking();
    await runStartupStep("viewport.startup", ensureAdaptiveViewportOnStartup);
    if (unmounted) {
      return;
    }
    if (startupSyncing.value) {
      armStartupFallback();
    }
    appendLog("system.boot", { message: L("桌面端调用链已初始化。", "Bridge runtime initialized.") });
    pushActivity(L("应用已启动", "App Started"), L("正在读取配置与任务状态。", "Loading configuration and task status."));
    const subscribeProbeEvents = async () => {
      const dispose = await listenToProbeEvents(applyProbeEvent, {
        onTransportRecovery: () => {
          if (task.taskId.trim()) {
            void reconcileTaskData(task.taskId);
          }
        },
      });
      if (unmounted) {
        dispose();
        return;
      }
      removeProbeListener?.();
      removeProbeListener = dispose;
    };
    await runStartupStep("probe.listen", subscribeProbeEvents);
    if (unmounted) {
      return;
    }
    removeDroppedSourcesListener = subscribeDroppedSources(() => {
      void refreshDroppedSources();
    });
    // 首帧优先：到这里挂载已经完成、探测与拖放监听都已注册，先让出一帧让浏览器画出现有看板，
    // 再并行启动视图分包预取（直接预解析 async wrapper）与配置读取 IPC。
    await new Promise<void>((resolve) => {
      if (typeof window.requestAnimationFrame === "function") {
        window.requestAnimationFrame(() => resolve());
      } else {
        resolve();
      }
    });
    if (unmounted) {
      return;
    }
    prefetchViews();
    await Promise.all([runStartupStep("app_info.refresh", refreshAppInfo), runStartupStep("config.refresh", refreshConfig)]);
    if (unmounted) {
      return;
    }
    if (!removeProbeListener) {
      await runStartupStep("probe.listen.retry", subscribeProbeEvents);
      if (unmounted) {
        return;
      }
    }
    hydrateResultPushSettings();
    // 上面几步决定桥通道与配置，必须先落地。其余启动步骤互不依赖，并行推进：每个结果一到
    // 就更新看板，冷启动的等待时间从「各步耗时之和」变成「最慢的一步」。
    // 任务状态两步保持原有先后顺序，避免快照与原生运行时会话互相覆盖。
    let restoredTask = false;
    const restoreTaskState = async () => {
      await runStartupStep("android_runtime.restore", async () => {
        if (await restoreAndroidRuntime()) {
          restoredTask = true;
        }
      });
      await runStartupStep("task_history.restore", async () => {
        if (await restoreTaskHistory()) {
          restoredTask = true;
        }
      });
    };
    await Promise.all([
      runStartupStep("android_battery.refresh", refreshAndroidBatteryStatus),
      runStartupStep("android_notification.refresh", refreshAndroidNotificationStatus),
      runStartupStep("android_keep_alive.refresh", refreshAndroidKeepAliveStatus),
      restoreTaskState(),
      runStartupStep("colo_dictionary.refresh", refreshColoDictionaryStatus),
      runStartupStep("scheduler.refresh", refreshSchedulerStatus),
      runStartupStep("result_history.migrate", migrateResultHistory),
    ]);
    if (unmounted) {
      return;
    }
    if (!restoredTask && deferredConfigStatus) {
      setStatus(deferredConfigStatus);
    }
    deferredConfigStatus = null;
    finishStartupSync();
    void deps.autoCheckForUpdatesOnStartup?.();
  });

  onBeforeUnmount(() => {
    unmounted = true;
    clearStartupFallbackTimer();
    window.removeEventListener("resize", scheduleViewportSizeRefresh);
    window.removeEventListener("beforeunload", handleBeforeUnload);
    window.removeEventListener("pagehide", flushPendingSettingsSave);
    document.removeEventListener("visibilitychange", flushPendingSettingsSave);
    window.removeEventListener("focus", handleAndroidNotificationWindowFocus);
    window.removeEventListener("focus", handleAndroidRuntimeFocus);
    removeRuntimeReadyListener?.();
    document.removeEventListener("visibilitychange", handleAndroidNotificationVisibilityChange);
    document.removeEventListener("visibilitychange", handleAndroidRuntimeVisibilityChange);
    detachThemeMediaListener();
    stopViewportResizeTimer();
    cancelPersistenceTimers();
    stopThemeRefreshTimer();
    disposeDashboardCacheTimer();
    stopDownloadSpeedRowPruneTimer();
    uninstallAndroidViewportTracking();
    void flushDraftSave();
    removeProbeListener?.();
    removeProbeListener = null;
    removeDroppedSourcesListener?.();
    removeDroppedSourcesListener = null;
  });
  return {
    cachedSourceProfileChips,
    startupTimedOut,
    retryStartupSync,
    refreshConfig,
    reconcileAndroidRuntimeOnForeground,
    scheduleDashboardCacheSave,
    finishStartupSync,
  };
}
