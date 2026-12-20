import { computed, reactive, ref } from "vue";

import { requestPrompt } from "../composables/useAppDialog";
import { createDefaultSettingsForm } from "../lib/config/settingsForm";
import { type ViewName } from "../lib/app/types";
import { useAppTrace } from "../composables/useAppTrace";
import { useProbeTask } from "../composables/useProbeTask";
import { useActivityFeed } from "../composables/useActivityFeed";
import { useToasts } from "../composables/useToasts";
import { useTheme } from "../composables/useTheme";
import { useNavigation } from "../composables/useNavigation";
import { L } from "../lib/i18n";
import { useDnsProviders } from "../composables/useDnsProviders";
import { useDnsRecords } from "../composables/useDnsRecords";
import { useDnsSelfTest } from "../composables/useDnsSelfTest";
import { useResults } from "../composables/useResults";
import { useResultDisplay } from "../composables/useResultDisplay";
import { useTaskSync } from "../composables/useTaskSync";
import { useResultExport } from "../composables/useResultExport";
import { useAppUpdate } from "../composables/useAppUpdate";
import { setWebUITokenPromptHandler } from "../lib/bridge";
import { createConfigSnapshotBuilder } from "./appEventHelpers";
import type { AppRuntime } from "./appContext";

export function useAppCoreServices(runtime: AppRuntime) {
  const views = computed<Array<{ id: ViewName; title: string; copy: string; shortLabel: string }>>(() => [
    { id: "dashboard", title: L("任务看板", "Dashboard"), copy: L("运行状态、进度条与测试进程", "Run status, progress & live stages"), shortLabel: L("看板", "Dashboard") },
    { id: "results", title: L("当前结果", "Results"), copy: L("本次测速结果、排序与导出位置", "Speed test results, sorting & exports"), shortLabel: L("结果", "Results") },
    { id: "sources", title: L("输入源", "Sources"), copy: L("本次任务要读的输入源、启用状态与 IP 模式", "Input sources, status & IP mode"), shortLabel: L("来源", "Sources") },
    { id: "settings", title: L("系统配置", "Settings"), copy: L("Cloudflare、导出与探测参数", "Cloudflare, export & probe settings"), shortLabel: L("配置", "Settings") },
    { id: "dns", title: L("DNS 读取", "DNS"), copy: L("读取当前域名与子域名记录", "Inspect domain and subdomain records"), shortLabel: "DNS" },
  ]);

  const routeTitles = computed<Record<ViewName, string>>(() => ({
    dashboard: L("任务看板", "Dashboard"),
    dns: L("DNS 记录读取", "DNS Records"),
    results: L("当前测速结果", "Results"),
    settings: L("系统配置", "Settings"),
    sources: L("输入源", "Sources"),
  }));

  const selectedView = ref<ViewName>("dashboard");
  const { activityFeed, pushActivity } = useActivityFeed();
  const configPath = ref("");
  const loading = ref(false);
  const probeWarnings = ref<string[]>([]);
  const settings = reactive(createDefaultSettingsForm());
  const buildConfigSnapshot = createConfigSnapshotBuilder(
    runtime,
    () => settings,
    () => runtime.primaryCloudflareProvider(),
  );
  const { appendLog, clearDownloadSpeedTraceEntries, clearProcessTrace, commandDiagnosticPayload, formatAppTimestamp, processTrace, pushProcessTrace, pushWarningTrace, setStatus, shouldRefreshProgressUI, summarizeFailureSummary, updateDownloadSpeedTrace, timeZoneLabel } = useAppTrace({
    configPath,
    status: () => status,
    isAndroidApp: () => isAndroidApp.value,
    isIOSApp: () => isIOSApp.value,
  });

  const showToken = ref(false);
  // The two shells are CSS-hidden duplicates; mounting only the active one keeps
  // every view (and its DOM) from existing twice.
  const {
    activeTaskSessionState,
    canCancelTask,
    canPauseTask,
    canResumeTask,
    canStartTask,
    dashboardStatusLabel,
    finishTaskAction,
    hasActiveTask,
    mcisProgress,
    progressPercent,
    status,
    summary,
    task,
    taskActionInFlight,
    taskSessionState,
    taskSnapshot,
    startupSyncing,
    launchProbe,
    rerunSingleAddress,
    copyAddress,
    pauseProbe,
    cancelProbe,
    continueProbe,
    updateMCISProgress,
  } = useProbeTask({
    loading,
    probeWarnings,
    pushActivity,
    showToast: (message, tone) => showToast(message, tone),
    navigateTo: (view) => navigateTo(view),
    setStatus,
    appendLog,
    pushProcessTrace,
    pushWarningTrace,
    clearProcessTrace,
    buildConfigSnapshot,
    reconcileTaskData: (taskId, options) => taskSyncApi.reconcileTaskData(taskId, options),
    resetDownloadSpeedState: () => runtime.resetDownloadSpeedState(),
    captureDownloadSpeedTaskConfig: (config) => runtime.captureDownloadSpeedTaskConfig(config),
    clearCurrentTaskResultWorkspace: (options) => clearCurrentTaskResultWorkspace(options),
    clearResultRows: () => {
      resultRows.value = [];
    },
    preparedSources: () => runtime.preparedSources.value,
    sourcePayloads: () => runtime.sourcePayloads.value,
    applySourceStatuses: (value) => runtime.applySourceStatuses(value),
  });

  const { dismissToast, showToast, toasts } = useToasts();
  setWebUITokenPromptHandler(() =>
    requestPrompt({
      cancelText: L("取消", "Cancel"),
      confirmText: L("确认", "Confirm"),
      inputType: "password",
      placeholder: L("访问令牌", "Access Token"),
      title: L("请输入 CFST WebUI 访问令牌", "Enter CFST WebUI Access Token"),
    }),
  );
  const appUpdateApi = useAppUpdate({
    appendLog,
    persistUpdatePreferences: () =>
      runtime.configPersistenceApi.persistCurrentConfig({
        redirectOnMaskedToken: false,
        silentFailure: true,
        silentSuccess: true,
        skipIfUnchanged: false,
      }),
    settings,
    showToast,
  });
  const { appInfo, isAndroidApp, isIOSApp, updateState, refreshAppInfo, applyUpdateProgress, checkOnlineUpdate, autoCheckForUpdatesOnStartup, installOnlineUpdate, openOnlineReleasePage } = appUpdateApi;

  const { maskedTokenHint, applyDNSProvidersFromSnapshot, primaryCloudflareProvider, enabledDNSProviders } = useDnsProviders({ settings });
  const { applyThemeMode, detachThemeMediaListener, installThemeTracking, stopThemeRefreshTimer } = useTheme(settings);
  const { applyNavigation, changeSingleView, navigateTo } = useNavigation({
    autoSaveSettings: (reason) => runtime.configPersistenceApi.autoSaveSettings(reason),
    configHydrated: () => runtime.configPersistenceApi.configHydrated(),
    draftRestoring: () => runtime.configPersistenceApi.draftRestoring(),
    isAndroidApp: () => isAndroidApp.value,
    isViewHidden: (view) => view === "dns" && settings.hideDnsView,
    saveSourcePageBeforeLeave: () => runtime.saveSourcePageBeforeLeave(),
    selectedView,
    sourcePageHasUnsavedChanges: () => runtime.sourcePageHasUnsavedChanges(),
  });
  const visibleViews = computed(() => (settings.hideDnsView ? views.value.filter((view) => view.id !== "dns") : views.value));

  const dnsRecordsApi = useDnsRecords({ settings, buildConfigSnapshot, appendLog, showToast, setStatus, pushActivity, navigateTo, selectedView: () => selectedView.value });
  const { dnsReadName, dnsReadProviderId, dnsReadScope, dnsRecordType, dnsRecords, dnsSubdomainErrors, dnsSubdomainsByProvider, dnsSubdomainsLoading, isLoadingDns, dnsReadProviders, dnsReadZoneName, dnsProviderTargetLabel, dnsProviderResolvedRecordName, fetchDnsRecords, loadDnsProviderSubdomains } = dnsRecordsApi;
  const dnsSelfTestApi = useDnsSelfTest({ settings, buildConfigSnapshot, enabledDNSProviders, targetLabel: dnsProviderTargetLabel, resolvedRecordName: dnsProviderResolvedRecordName, zoneName: dnsRecordsApi.dnsProviderZoneName, probeWarnings, pushWarningTrace, appendLog, showToast, setStatus, pushActivity });
  const { dnsSelfTesting, dnsSelfTestResult, dohTesting, dohTestResult, dnsSelfTestProviders, runDNSSelfTest, testDohConnection } = dnsSelfTestApi;
  const resultsApi = useResults({
    task,
    taskSnapshot,
    buildResultFileFallbackPayload: (exportPath, snapshot) => taskSyncApi.buildResultFileFallbackPayload(exportPath, snapshot),
    refreshTaskData: (taskId) => taskSyncApi.refreshTaskData(taskId),
    appendLog,
    refreshResultHistory: () => {
      void refreshResultHistory();
    },
  });
  const {
    resultIpFilter,
    resultOrder,
    resultRows,
    taskResultCSVPath,
    resultWorkspaceTaskId,
    resultSortBy,
    resultsLoading,
    resultsPageLimit,
    resultsTotalCount,
    resultIpFilterOptions,
    resultSortOptions,
    clearCurrentTaskResultWorkspace,
    applyCurrentTaskResultWorkspace,
    updateResultSort,
    updateResultIpFilter,
    updateResultOrder,
    refreshCurrentTaskData,
    loadMoreResults,
  } = resultsApi;

  const { migrateResultHistory, refreshResultDisplayNow, refreshResultHistory, resultCountryFilter, resultDisplay, resultMergeDuplicates, resultTimeRange, resultViewTotalCount, updateResultCountryFilter, updateResultMergeDuplicates, updateResultTimeRange } = useResultDisplay({
    taskSnapshot,
    resultWorkspaceTaskId,
    resultRows,
    resultIpFilter,
    resultOrder,
    resultSortBy,
    resultsTotalCount,
    appendLog,
  });
  const taskSyncApi = useTaskSync({
    task,
    taskSnapshot,
    taskSessionState,
    summary,
    updateMCISProgress,
    taskResultCSVPath,
    resultsLoading,
    resultWorkspaceTaskId,
    resultRows,
    resultSortBy,
    resultOrder,
    resultIpFilter,
    resultsPageLimit,
    clearCurrentTaskResultWorkspace,
    applyCurrentTaskResultWorkspace,
    navigateTo,
    appendLog,
  });
  const { applyTaskSnapshot, reconcileTaskData, refreshTaskData } = taskSyncApi;
  const resultExportApi = useResultExport({
    settings,
    task,
    isAndroidApp: () => isAndroidApp.value,
    enabledDNSProviders,
    primaryCloudflareProvider,
    dnsProviderTargetLabel,
    buildConfigSnapshot,
    currentVisibleResultRows: () => resultDisplay.value.rows,
    pathLeafName: (rawPath) => runtime.fileExportApi.pathLeafName(rawPath),
    probeWarnings,
    pushWarningTrace,
    navigateTo,
    appendLog,
    showToast,
    setStatus,
    pushActivity,
  });
  const {
    exportHistory,
    resultGitHubTopN,
    resultCloudflarePushSettings,
    csvExporting,
    cloudflarePushing,
    githubExporting,
    githubTesting,
    telegramTesting,
    dnsPushTargets,
    updateHistory,
    updateResultCloudflarePushSettings,
    updateResultGitHubTopN,
    testGitHubExportSettings,
    testTelegramNotificationSettings,
    exportCurrentResultsToGitHub,
    pushCurrentResultsToCloudflare,
    exportCurrentResultsCSV,
    openHistoryTarget,
    hydrateResultPushSettings,
    resultPushTargetProvider,
  } = resultExportApi;
  Object.assign(runtime, {
    routeTitles,
    selectedView,
    activityFeed,
    pushActivity,
    configPath,
    loading,
    probeWarnings,
    settings,
    appendLog,
    clearDownloadSpeedTraceEntries,
    clearProcessTrace,
    commandDiagnosticPayload,
    formatAppTimestamp,
    processTrace,
    pushProcessTrace,
    pushWarningTrace,
    setStatus,
    shouldRefreshProgressUI,
    summarizeFailureSummary,
    updateDownloadSpeedTrace,
    timeZoneLabel,
    showToken,
    activeTaskSessionState,
    canCancelTask,
    canPauseTask,
    canResumeTask,
    canStartTask,
    dashboardStatusLabel,
    finishTaskAction,
    hasActiveTask,
    mcisProgress,
    progressPercent,
    status,
    summary,
    task,
    taskActionInFlight,
    taskSessionState,
    taskSnapshot,
    startupSyncing,
    launchProbe,
    rerunSingleAddress,
    copyAddress,
    pauseProbe,
    cancelProbe,
    continueProbe,
    updateMCISProgress,
    dismissToast,
    showToast,
    toasts,
    appInfo,
    isAndroidApp,
    isIOSApp,
    updateState,
    refreshAppInfo,
    applyUpdateProgress,
    checkOnlineUpdate,
    autoCheckForUpdatesOnStartup,
    installOnlineUpdate,
    openOnlineReleasePage,
    maskedTokenHint,
    applyDNSProvidersFromSnapshot,
    enabledDNSProviders,
    applyThemeMode,
    detachThemeMediaListener,
    installThemeTracking,
    stopThemeRefreshTimer,
    applyNavigation,
    changeSingleView,
    navigateTo,
    visibleViews,
    buildConfigSnapshot,
    dnsReadName,
    dnsReadProviderId,
    dnsReadScope,
    dnsRecordType,
    dnsRecords,
    dnsSubdomainErrors,
    dnsSubdomainsByProvider,
    dnsSubdomainsLoading,
    isLoadingDns,
    dnsReadProviders,
    dnsReadZoneName,
    fetchDnsRecords,
    loadDnsProviderSubdomains,
    dnsSelfTesting,
    dnsSelfTestResult,
    dohTesting,
    dohTestResult,
    dnsSelfTestProviders,
    runDNSSelfTest,
    testDohConnection,
    resultIpFilter,
    resultOrder,
    resultRows,
    taskResultCSVPath,
    resultSortBy,
    resultsLoading,
    resultIpFilterOptions,
    resultSortOptions,
    clearCurrentTaskResultWorkspace,
    updateResultSort,
    updateResultIpFilter,
    updateResultOrder,
    refreshCurrentTaskData,
    loadMoreResults,
    migrateResultHistory,
    refreshResultDisplayNow,
    refreshResultHistory,
    resultCountryFilter,
    resultDisplay,
    resultMergeDuplicates,
    resultTimeRange,
    resultViewTotalCount,
    updateResultCountryFilter,
    updateResultMergeDuplicates,
    updateResultTimeRange,
    applyTaskSnapshot,
    reconcileTaskData,
    refreshTaskData,
    exportHistory,
    resultGitHubTopN,
    resultCloudflarePushSettings,
    csvExporting,
    cloudflarePushing,
    githubExporting,
    githubTesting,
    telegramTesting,
    dnsPushTargets,
    updateHistory,
    updateResultCloudflarePushSettings,
    updateResultGitHubTopN,
    testGitHubExportSettings,
    testTelegramNotificationSettings,
    exportCurrentResultsToGitHub,
    pushCurrentResultsToCloudflare,
    exportCurrentResultsCSV,
    openHistoryTarget,
    hydrateResultPushSettings,
    resultPushTargetProvider,
  });
}
