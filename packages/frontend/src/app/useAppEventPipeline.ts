import { computed } from "vue";

import { applyProbeEventFrom, type ProbeEventApplyDeps } from "../lib/probe/eventApply";
import { createPartialCancelPushHandler } from "../lib/probe/partialCancelPrompt";
import { showAndroidNotification, requestNotificationPermission, type ProbeEventEnvelope } from "../lib/bridge";
import { requestChoice, requestConfirm } from "../composables/useAppDialog";
import { L } from "../lib/i18n";
import { asString } from "../lib/app/valueCoerce";
import { viewportPresets } from "../composables/useViewport";
import { edgeRejectedItems, eventDebugLogDisplayPath, eventDebugLogOpenTarget, eventTraceFailureSummary } from "./appEventHelpers";
import type { AppRuntime } from "./appContext";

export function useAppEventPipeline(runtime: AppRuntime) {
  const {
    task,
    taskSessionState,
    activeTaskSessionState,
    taskSnapshot,
    status,
    summary,
    mcisProgress,
    finishTaskAction,
    downloadSpeedState,
    downloadSpeedRows,
    activeDownloadConcurrency,
    activeDownloadSampleIntervalMs,
    activeDownloadURL,
    activeMinDownloadMBs,
    resetDownloadSpeedState,
    ensureDownloadSpeedRowPruneTimer,
    stopDownloadSpeedRowPruneTimer,
    clearDownloadSpeedTraceEntries,
    updateDownloadSpeedTrace,
    applySourceStatuses,
    resultRows,
    taskResultCSVPath,
    probeWarnings,
    updateHistory,
    shouldRefreshProgressUI,
    updateMCISProgress,
    pushProcessTrace,
    pushWarningTrace,
    summarizeFailureSummary,
    reconcileTaskData,
    isAndroidApp,
    appendLog,
    showToast,
    setStatus,
    pushActivity,
    applyUpdateProgress,
    appInfo,
    androidNotificationStatus,
    settings,
    enabledDNSProviders,
    pushCurrentResultsToCloudflare,
    exportCurrentResultsToGitHub,
    exportCurrentResultsCSV,
    isViewportRuntimeSupported,
    resultPushTargetProvider,
  } = runtime;

  // 结果页按当前选中的推送平台展示分流状态；Cloudflare 只是其中一个平台。
  const activeCloudflareRoutingRuleCount = computed(() => {
    const target = resultPushTargetProvider();
    if (!target?.routingEnabled) {
      return 0;
    }
    return target.routingRules.filter((rule: any) => Boolean(rule.enabled) && rule.recordName.trim()).length;
  });
  const cloudflareRoutingPushActive = computed(() => activeCloudflareRoutingRuleCount.value > 0);
  const viewportRuntimeSupported = computed(() => isViewportRuntimeSupported());
  const localizedViewportPresets = computed(() => viewportPresets());

  function notifyUploadResult(event: ProbeEventEnvelope) {
    if (event.event !== "upload.notification") return;
    const status = asString(event.payload.status) || "completed";
    const body = asString(event.payload.message) || L("上传结论：{status}", "Upload result: {status}", { status });
    if (appInfo.value.platform === "android") {
      void (async () => {
        if (!androidNotificationStatus.value?.granted) {
          const permission = await requestNotificationPermission();
          androidNotificationStatus.value = permission.data || androidNotificationStatus.value;
        }
        if (androidNotificationStatus.value?.granted) await showAndroidNotification(L("CFST 上传结论", "CFST Upload Result"), body);
      })();
      return;
    }
    // 桌面端不在这里发通知：Go 侧在同一个 upload.notification 事件上补发系统通知，
    // 这样主窗口隐藏在托盘时也能收到（见 internal/adapters/desktop/notify.go）。
  }

  const handleCancelledWithPartialResults = createPartialCancelPushHandler({
    reconcileTaskData,
    hasEnabledDNSProviders: () => enabledDNSProviders().length > 0,
    hasGitHubUploadConfigured: () => Boolean(settings.githubOwner.trim() && settings.githubRepo.trim() && settings.githubToken.trim()),
    requestChoice,
    requestConfirm,
    pushDNS: () => pushCurrentResultsToCloudflare(),
    exportGitHub: () => exportCurrentResultsToGitHub(),
    exportCSV: () => exportCurrentResultsCSV(),
  });

  const probeEventApplyDeps: ProbeEventApplyDeps = {
    task,
    taskSessionState,
    activeTaskSessionState,
    taskSnapshot,
    status,
    summary,
    mcisProgress,
    finishTaskAction,
    downloadSpeedState,
    downloadSpeedRows,
    activeDownloadConcurrency,
    activeDownloadSampleIntervalMs,
    activeDownloadURL,
    activeMinDownloadMBs,
    resetDownloadSpeedState,
    ensureDownloadSpeedRowPruneTimer,
    stopDownloadSpeedRowPruneTimer,
    clearDownloadSpeedTraceEntries,
    updateDownloadSpeedTrace,
    applySourceStatuses,
    resultRows,
    taskResultCSVPath,
    probeWarnings,
    updateHistory,
    shouldRefreshProgressUI,
    updateMCISProgress,
    pushProcessTrace,
    pushWarningTrace,
    summarizeFailureSummary,
    edgeRejectedItems,
    notifyUploadResult,
    eventDebugLogDisplayPath,
    eventDebugLogOpenTarget,
    eventTraceFailureSummary,
    reconcileTaskData,
    isAndroidApp: () => isAndroidApp.value,
    appendLog,
    showToast,
    setStatus,
    pushActivity,
    onCancelledWithPartialResults: (info) => {
      void handleCancelledWithPartialResults(info);
    },
    onUpdateProgress: applyUpdateProgress,
  };

  function applyProbeEvent(event: ProbeEventEnvelope) {
    applyProbeEventFrom(event, probeEventApplyDeps);
  }

  Object.assign(runtime, {
    activeCloudflareRoutingRuleCount,
    cloudflareRoutingPushActive,
    viewportRuntimeSupported,
    localizedViewportPresets,
    applyProbeEvent,
    handleCancelledWithPartialResults,
    notifyUploadResult,
    eventDebugLogDisplayPath,
    eventDebugLogOpenTarget,
    eventTraceFailureSummary,
    edgeRejectedItems,
  });
}
