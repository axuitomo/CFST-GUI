<script setup vapor lang="ts">
import { computed, defineVaporAsyncComponent, onBeforeUnmount, reactive, ref, watch } from "vue";

import { applyProbeEventFrom, type ProbeEventApplyDeps } from "./lib/probe/eventApply";
import { createPartialCancelPushHandler } from "./lib/probe/partialCancelPrompt";
import { loadConfig, normalizeConfigSnapshot, setAndroidBackIntercept, setNativeIdleTimerDisabled, setNativeLanguage, showAndroidNotification, requestNotificationPermission, setWebUITokenPromptHandler, summarizeTraceDiagnostics, type ProbeEventEnvelope } from "./lib/bridge";
import { requestChoice, requestConfirm, requestPrompt } from "./composables/useAppDialog";
import { asRecord, asString } from "./lib/app/valueCoerce";

import { createDefaultSettingsForm, isGitHubConfigured } from "./lib/config/settingsForm";
import { type ViewName } from "./lib/app/types";
import { useAppTrace } from "./composables/useAppTrace";
import { useProbeTask } from "./composables/useProbeTask";
import { useActivityFeed } from "./composables/useActivityFeed";
import { useToasts } from "./composables/useToasts";
import { useTheme } from "./composables/useTheme";
import { useNavigation } from "./composables/useNavigation";
import { applyLanguagePreference, currentLocale, L } from "./lib/i18n";
import { useViewport, viewportPresets } from "./composables/useViewport";
import { useAndroidSelectPicker } from "./composables/useAndroidSelectPicker";
import { androidBackLayerVersion, canInterceptAndroidBack as canInterceptAndroidBackState, dispatchAndroidBack, installAndroidBackBridge } from "./composables/useAndroidBackHandler";
import { useDownloadSpeed } from "./composables/useDownloadSpeed";
import { useAndroidRuntime } from "./composables/useAndroidRuntime";
import { useSources } from "./composables/useSources";
import { useSourceProfiles } from "./composables/useSourceProfiles";
import { SOURCE_INTERACTION_AUTO_SAVE_DELAY_MS, useSourceAutoSave } from "./composables/useSourceAutoSave";
import { useConfigPersistence } from "./composables/useConfigPersistence";
import { useDnsProviders } from "./composables/useDnsProviders";
import { dnsProviderSnapshotFromForm } from "./lib/dns/providerForm";
import { useDnsRecords } from "./composables/useDnsRecords";
import { useDnsSelfTest } from "./composables/useDnsSelfTest";
import { useResults } from "./composables/useResults";
import { useResultDisplay } from "./composables/useResultDisplay";
import { useTaskSync } from "./composables/useTaskSync";
import { useResultExport } from "./composables/useResultExport";
import { useStorageHealth } from "./composables/useStorageHealth";
import { useColoDictionary } from "./composables/useColoDictionary";
import { useScheduler } from "./composables/useScheduler";
import { useAppUpdate } from "./composables/useAppUpdate";
import { useFileExport } from "./composables/useFileExport";
import { useWebDAV } from "./composables/useWebDAV";
import { useStartupSync } from "./composables/useStartupSync";
import { buildConfigSnapshot as buildConfigSnapshotFrom, snapshotSignature } from "./lib/config/snapshotBuild";
import DesktopShell from "./components/layout/DesktopShell.vue";
import MobileShell from "./components/layout/MobileShell.vue";
import AndroidSelectSheet from "./components/ui/AndroidSelectSheet.vue";
import AppDialog from "./components/ui/AppDialog.vue";
import DesktopSelectPopover from "./components/ui/DesktopSelectPopover.vue";
import ToastStack from "./components/ui/ToastStack.vue";
import ViewLoadingPlaceholder from "./components/ui/ViewLoadingPlaceholder.vue";
import DashboardView from "./views/DashboardView.vue";
// 视图分包：首屏只解析看板，其余视图经 __asyncLoader 在首帧绘制后立即预解析，
// 避免首次切页仍走异步微任务而闪出空白；弱网未就绪时由 ViewLoadingPlaceholder 兜底。
const dnsViewImport = () => import("./views/DnsView.vue");
const resultsViewImport = () => import("./views/ResultsView.vue");
const settingsViewImport = () => import("./views/SettingsView.vue");
const sourcesViewImport = () => import("./views/SourcesView.vue");
const DnsView = defineVaporAsyncComponent({ delay: 0, loader: dnsViewImport, loadingComponent: ViewLoadingPlaceholder });
const ResultsView = defineVaporAsyncComponent({ delay: 0, loader: resultsViewImport, loadingComponent: ViewLoadingPlaceholder });
const SettingsView = defineVaporAsyncComponent({ delay: 0, loader: settingsViewImport, loadingComponent: ViewLoadingPlaceholder });
const SourcesView = defineVaporAsyncComponent({ delay: 0, loader: sourcesViewImport, loadingComponent: ViewLoadingPlaceholder });

type AsyncViewWrapper = { __asyncLoader?: () => Promise<unknown> };
function preloadAsyncView(view: AsyncViewWrapper, fallbackImport: () => Promise<unknown>) {
  return typeof view.__asyncLoader === "function" ? view.__asyncLoader() : fallbackImport();
}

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
const { appendLog, clearDownloadSpeedTraceEntries, clearProcessTrace, commandDiagnosticPayload, formatAppTimestamp, processTrace, pushProcessTrace, pushWarningTrace, setStatus, shouldRefreshProgressUI, summarizeFailureSummary, updateDownloadSpeedTrace, timeZoneLabel } = useAppTrace({
  configPath,
  status: () => status,
  isAndroidApp: () => isAndroidApp.value,
  isIOSApp: () => isIOSApp.value,
});

// 辅助操作（DNS 读取/自检、导出、词典、存储健康）在任务运行期间不覆盖主状态横幅，反馈仍走 toast / 动态。
const setAuxiliaryStatus: typeof setStatus = (next) => {
  if (!task.active) {
    setStatus(next);
  }
};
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
  stageFunnel,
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
  resetDownloadSpeedState: () => resetDownloadSpeedState(),
  captureDownloadSpeedTaskConfig: (config) => captureDownloadSpeedTaskConfig(config),
  clearCurrentTaskResultWorkspace: (options) => clearCurrentTaskResultWorkspace(options),
  clearResultRows: () => {
    resultRows.value = [];
  },
  preparedSources: () => preparedSources.value,
  sourcePayloads: () => sourcePayloads.value,
  applySourceStatuses: (value) => applySourceStatuses(value),
});

const { clearToastTimers, dismissToast, showToast, toasts } = useToasts();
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
    configPersistenceApi.persistCurrentConfig({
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
  autoSaveSettings: (reason) => configPersistenceApi.autoSaveSettings(reason),
  configHydrated: () => configPersistenceApi.configHydrated(),
  draftRestoring: () => configPersistenceApi.draftRestoring(),
  isAndroidApp: () => isAndroidApp.value,
  isViewHidden: (view) => view === "dns" && settings.hideDnsView,
  saveSourcePageBeforeLeave: () => saveSourcePageBeforeLeave(),
  selectedView,
  sourcePageHasUnsavedChanges: () => sourcePageHasUnsavedChanges(),
});
const visibleViews = computed(() => (settings.hideDnsView ? views.value.filter((view) => view.id !== "dns") : views.value));
const dnsRecordsApi = useDnsRecords({ settings, buildConfigSnapshot, appendLog, showToast, setStatus: setAuxiliaryStatus, pushActivity, navigateTo, selectedView: () => selectedView.value });
const { dnsReadName, dnsReadProviderId, dnsReadScope, dnsRecordType, dnsRecords, dnsSubdomainErrors, dnsSubdomainsByProvider, dnsSubdomainsLoading, isLoadingDns, dnsReadProviders, dnsReadZoneName, dnsProviderTargetLabel, dnsProviderResolvedRecordName, fetchDnsRecords, loadDnsProviderSubdomains } = dnsRecordsApi;
const dnsSelfTestApi = useDnsSelfTest({
  settings,
  buildConfigSnapshot,
  enabledDNSProviders,
  targetLabel: dnsProviderTargetLabel,
  resolvedRecordName: dnsProviderResolvedRecordName,
  zoneName: dnsRecordsApi.dnsProviderZoneName,
  probeWarnings,
  pushWarningTrace,
  appendLog,
  showToast,
  setStatus: setAuxiliaryStatus,
  pushActivity,
});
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
  pathLeafName: (rawPath) => fileExportApi.pathLeafName(rawPath),
  probeWarnings,
  pushWarningTrace,
  navigateTo,
  appendLog,
  showToast,
  setStatus: setAuxiliaryStatus,
  pushActivity,
  isConfigClean: () => currentSnapshotSignature() === lastSavedSnapshotSignature(),
  syncSavedSnapshotSignature: () => setLastSavedSnapshotSignature(currentSnapshotSignature()),
});
const {
  resultCloudflarePushSettings,
  csvExporting,
  cloudflarePushing,
  githubExporting,
  githubTesting,
  telegramTesting,
  dnsPushTargets,
  updateHistory,
  testGitHubExportSettings,
  testTelegramNotificationSettings,
  exportCurrentResultsToGitHub,
  pushCurrentResultsToCloudflare,
  exportCurrentResultsCSV,
  hydrateResultPushSettings,
  resultPushTargetProvider,
} = resultExportApi;
const { applyViewportPreset, desktopLayout, ensureAdaptiveViewportOnStartup, isViewportRuntimeSupported, scheduleViewportSizeRefresh, stopViewportResizeTimer, viewportAdaptiveActive, viewportSize, viewportSwitching } = useViewport({ appendLog, showToast });
const { androidSelectPicker, chooseAndroidSelectOption, chooseDesktopSelectOption, closeAndroidSelectPicker, closeDesktopSelectPicker, desktopSelectPicker, installAndroidViewportTracking, installDesktopSelectTracking, uninstallAndroidViewportTracking, uninstallDesktopSelectTracking } = useAndroidSelectPicker({
  isAndroidApp: () => isAndroidApp.value,
  isIOSApp: () => isIOSApp.value,
});
const {
  activeDownloadConcurrency,
  activeDownloadEnabled,
  activeDownloadSampleIntervalMs,
  activeDownloadURL,
  activeMinDownloadMBs,
  captureDownloadSpeedTaskConfig,
  downloadSpeedRows,
  downloadSpeedState,
  ensureDownloadSpeedRowPruneTimer,
  isDownloadSpeedTaskConfigCaptured,
  resetDownloadSpeedState,
  stopDownloadSpeedRowPruneTimer,
} = useDownloadSpeed({
  clearDownloadSpeedTraceEntries,
});
const {
  androidBatteryStatus,
  androidKeepAliveStatus,
  androidNotificationStatus,
  handleAndroidNotificationVisibilityChange,
  handleAndroidNotificationWindowFocus,
  openAndroidNotificationSettings,
  refreshAndroidBatteryStatus,
  refreshAndroidKeepAliveStatus,
  refreshAndroidNotificationStatus,
  requestAndroidNotificationPermission,
  requestBatteryOptimizationExemption,
  toggleAndroidKeepAlive,
} = useAndroidRuntime({ appendLog, isAndroidApp: () => isAndroidApp.value, showToast });
const sourcesApi = useSources({
  appendLog,
  showToast,
  autoDetectSourceName: () => settings.sourceAutoDetectName,
  buildConfigSnapshot,
  commandDiagnosticPayload,
  currentSourceProfileSignature: () => sourceProfilesApi.currentSourceProfileSignature(),
  activeSourceProfileSourceSignature: () => sourceProfilesApi.activeSourceProfileSourceSignature(),
  onSourceMutated: (reason) => scheduleSourceAutoSave(reason, SOURCE_INTERACTION_AUTO_SAVE_DELAY_MS),
});
const {
  sources,
  sourceGroupIPMode,
  sourceGroupColoFilter,
  sourceGroupColoFilterMode,
  sourcePreviewStates,
  sourcePreviewErrors,
  sourceRequestStates,
  sourcePayloads,
  preparedSources,
  noSources,
  pendingEmptySourceIds,
  isUnpersistedEmptySource,
  clearAllPendingEmptySources,
  addSource,
  setSourceGroupIPMode,
  setSourceGroupColoFilter,
  setSourceGroupColoFilterMode,
  removeSource,
  refreshDroppedSources,
  applyDetectedSourceName,
  syncDetectedSourceName,
  markSourceNameEdited,
  applySourceStatuses,
  inspectSource,
  currentSourceSignature,
  markSourceSaveBaselines,
  sourcePageHasUnsavedChanges,
} = sourcesApi;
const sourceProfilesApi = useSourceProfiles({
  sources,
  sourceGroupIPMode,
  sourceGroupColoFilter,
  sourceGroupColoFilterMode,
  sourcePayloads: () => sourcePayloads.value,
  currentSourceSignature,
  sourcePageHasUnsavedChanges,
  autoSaveSourcePage: (reason) => sourceAutoSaveApi.autoSaveSourcePage(reason),
  selectedView: () => selectedView.value,
  configPath,
  appendLog,
  showToast,
  markSourceSaveBaselines,
  setLastSavedSourceProfileSignature: sourcesApi.setLastSavedSourceProfileSignature,
  syncSavedSnapshotSignature: () => syncSavedSourceSnapshotSignature(),
  cancelScheduledSourceAutoSave: () => sourceAutoSaveApi.cancelScheduledSourceAutoSave(),
  clearPendingEmptySources: clearAllPendingEmptySources,
  isUnpersistedEmptySource,
});
const { sourceProfiles, applySourceProfileStore, saveCurrentSourceProfile, copyCurrentSourceProfile, shareSourceProfile, importSharedSourceGroup, updateActiveSourceProfile, updateActiveSourceProfileQuietly, switchToSourceProfile, removeSourceProfile } = sourceProfilesApi;
const sourceAutoSaveApi = useSourceAutoSave({
  persistConfig: (options) => configPersistenceApi.persistConfig(options),
  currentSourceSignature,
  currentSourceProfileSignature: sourceProfilesApi.currentSourceProfileSignature,
  activeSourceProfileSourceSignature: sourceProfilesApi.activeSourceProfileSourceSignature,
  sourcePageHasUnsavedChanges,
  lastSavedSourceSignature: sourcesApi.lastSavedSourceSignature,
  lastSavedSourceProfileSignature: sourcesApi.lastSavedSourceProfileSignature,
  markSourceSaveBaselines,
  updateActiveSourceProfile,
  updateActiveSourceProfileQuietly,
  configHydrated: () => configPersistenceApi.configHydrated(),
  draftRestoring: () => configPersistenceApi.draftRestoring(),
  appendLog,
  showToast,
  markPending: () => {
    if (saveState.value !== "saving") {
      markSaveState("pending");
    }
  },
  markSaving: () => {
    if (saveState.value !== "saving") {
      markSaveState("saving");
    }
  },
  markSaved: () => {
    if (saveState.value === "saving") {
      markSaveState("saved");
    }
  },
  markError: () => {
    if (saveState.value === "saving") {
      markSaveState("error");
    }
  },
  markIdle: () => {
    if (saveState.value === "pending") {
      markSaveState("idle");
    }
  },
});
const { autoSaveSourcePage, cancelScheduledSourceAutoSave, saveSourcePageBeforeLeave, scheduleSourceAutoSave } = sourceAutoSaveApi;
const storageHealthApi = useStorageHealth({ appendLog, showToast, setStatus: setAuxiliaryStatus, commandDiagnosticPayload });
const { storageStatus, cleaningStorage, checkingStorageHealth, applyStorageStatus, statusDetailWithStorage, checkCurrentStorageHealth, cleanupStorageNow, openStorageDirectory } = storageHealthApi;
function currentStoragePolicy() {
  return {
    task_archive_retention_days: settings.maintenanceCompletedTaskRetentionDays >= 0 ? Math.trunc(settings.maintenanceCompletedTaskRetentionDays) : 7,
    backup_retention_days: settings.maintenanceBackupRetentionDays >= 1 ? Math.trunc(settings.maintenanceBackupRetentionDays) : 30,
    backup_max_files: settings.maintenanceBackupMaxFiles >= 1 ? Math.trunc(settings.maintenanceBackupMaxFiles) : 5,
    backup_max_total_mb: settings.maintenanceBackupMaxTotalMB >= 1 ? Math.trunc(settings.maintenanceBackupMaxTotalMB) : 16,
  };
}
async function handleCheckStorageHealth() {
  await checkCurrentStorageHealth({ ...currentStoragePolicy(), refresh: true });
}
async function cleanupConfigPackageData() {
  await cleanupStorageNow(currentStoragePolicy());
}
const coloDictionaryApi = useColoDictionary({ appendLog, showToast, setStatus: setAuxiliaryStatus });
const { coloDictionaryStatus, coloDictionaryProcessing, coloDictionaryUpdating, refreshColoDictionaryStatus, refreshColoDictionary, processLocalColoDictionary } = coloDictionaryApi;
const schedulerApi = useScheduler({
  settings,
  appendLog,
  showToast,
  pushActivity,
  flushDraftSave: () => configPersistenceApi.flushDraftSave(),
  persistCurrentConfig: (options) => configPersistenceApi.persistCurrentConfig(options),
  onTaskAccepted: (taskId) => {
    if (!task.active && taskId !== task.taskId) {
      task.taskId = taskId;
      task.lastSeq = 0;
      task.completedAt = "";
      task.exportPath = "";
      task.stage = "accepted";
    }
    void reconcileTaskData(taskId);
  },
});
const { schedulerStatus, runningCanaryLevel, refreshSchedulerStatus, handleSchedulerDailyTimesBlur, runCanaryLevel } = schedulerApi;
const configPersistenceApi = useConfigPersistence({
  settings,
  loading,
  probeWarnings,
  configPath,
  sources,
  sourceGroupIPMode,
  buildConfigSnapshot,
  currentSourceSignature,
  markSourceSaveBaselines,
  applySourceProfileStore,
  applyStorageStatus,
  refreshSchedulerStatus,
  applyDNSProvidersFromSnapshot,
  isTaskActive: () => task.active,
  hasActiveTask: () => hasActiveTask.value,
  isDownloadSpeedTaskConfigCaptured,
  captureDownloadSpeedTaskConfig,
  appendLog,
  showToast,
  pushActivity,
  setStatus,
  applyNavigation,
  isUnpersistedEmptySource,
});
const {
  applyConfigSnapshot,
  autoSaveSettings,
  cancelPersistenceTimers,
  currentSnapshotSignature,
  flushBeforeUnload,
  flushDraftSave,
  flushPendingSettingsSave,
  markPersistedFromBackend,
  markSaveState,
  maybeRestoreDraft,
  saveState,
  scheduleDraftSave,
  syncSavedSourceSnapshotSignature,
  markConfigHydrated,
  configHydratedRef,
  setLastSavedSnapshotSignature,
  lastSavedSnapshotSignature,
  lastDraftSnapshotSignature,
} = configPersistenceApi;
const fileExportApi = useFileExport({
  settings,
  sources,
  configPath,
  storageStatus,
  isAndroidApp: () => isAndroidApp.value,
  buildConfigSnapshot,
  applyConfigSnapshot,
  applySourceProfileStore,
  markSourceSaveBaselines,
  applyStorageStatus,
  refreshSchedulerStatus,
  markPersistedFromBackend,
  onExportTargetSelected: () => {
    void autoSaveSettings("export_target");
  },
  onSourceMutated: (reason) => scheduleSourceAutoSave(reason, SOURCE_INTERACTION_AUTO_SAVE_DELAY_MS),
  applyNavigation,
  appendLog,
  showToast,
  setStatus: setAuxiliaryStatus,
});
const { selectSourceFile, selectExportTarget, importConfigFromFile, exportCurrentDebugLog, exportCurrentDiagnosticPackage, openCurrentLogDirectory, exportConfigToFile } = fileExportApi;
const webdavApi = useWebDAV({
  settings,
  buildConfigSnapshot,
  applyConfigSnapshot,
  applyImportedConfigData: fileExportApi.applyImportedConfigData,
  markPersistedFromBackend,
  applyNavigation,
  appendLog,
  showToast,
  flushDraftSave: () => configPersistenceApi.flushDraftSave(),
  validateCanSave: () => configPersistenceApi.validateCanSave({ redirectOnMaskedToken: false }),
  refreshSchedulerStatus,
});
const { testWebDAVSettings, backupToWebDAV, restoreFromWebDAV } = webdavApi;

// 结果页按当前选中的推送平台展示分流状态；Cloudflare 只是其中一个平台。
const activeCloudflareRoutingRuleCount = computed(() => {
  const target = resultPushTargetProvider();
  if (!target?.routingEnabled) {
    return 0;
  }
  return target.routingRules.filter((rule) => Boolean(rule.enabled) && rule.recordName.trim()).length;
});
const cloudflareRoutingPushActive = computed(() => activeCloudflareRoutingRuleCount.value > 0);

function handleAddSource(kind: Parameters<typeof addSource>[0]) {
  addSource(kind);
}

function handleRemoveSource(sourceId: string) {
  const { wasPendingEmpty } = removeSource(sourceId);
  if (!wasPendingEmpty) {
    scheduleSourceAutoSave("remove_source", SOURCE_INTERACTION_AUTO_SAVE_DELAY_MS);
  }
}

function handleGroupModeChange(mode: Parameters<typeof setSourceGroupIPMode>[0]) {
  setSourceGroupIPMode(mode);
  scheduleSourceAutoSave("group_mode", SOURCE_INTERACTION_AUTO_SAVE_DELAY_MS);
}

function handleGroupColoFilterChange(filter: string) {
  setSourceGroupColoFilter(filter);
  scheduleSourceAutoSave("group_colo_filter");
}

function handleGroupColoFilterModeChange(mode: Parameters<typeof setSourceGroupColoFilterMode>[0]) {
  setSourceGroupColoFilterMode(mode);
  scheduleSourceAutoSave("group_colo_mode", SOURCE_INTERACTION_AUTO_SAVE_DELAY_MS);
}

function handleBeforeUnload(event: BeforeUnloadEvent) {
  cancelScheduledSourceAutoSave();
  flushBeforeUnload();
  void autoSaveSourcePage("beforeunload");
  if (currentSnapshotSignature() !== lastSavedSnapshotSignature() && currentSnapshotSignature() !== lastDraftSnapshotSignature()) {
    event.preventDefault();
    event.returnValue = "";
  }
}

const viewportRuntimeSupported = computed(() => isViewportRuntimeSupported());
const localizedViewportPresets = computed(() => viewportPresets());

function buildConfigSnapshot() {
  const primaryCloudflare = primaryCloudflareProvider();
  return buildConfigSnapshotFrom({
    settings,
    dnsProviderSnapshots: settings.dnsProviders.map((entry) => dnsProviderSnapshotFromForm(entry)),
    primaryCloudflareSnapshot: primaryCloudflare ? dnsProviderSnapshotFromForm(primaryCloudflare) : null,
    sourceIPMode: sourceGroupIPMode.value,
    sources: sourcePayloads.value,
  });
}

function eventDebugLogDisplayPath(payload: Record<string, unknown>) {
  return asString(payload.debug_log_path || payload.debugLogPath).trim();
}

function eventDebugLogOpenTarget(payload: Record<string, unknown>) {
  return asString(payload.log_uri || payload.logUri || payload.debug_log_path || payload.debugLogPath).trim();
}

function eventTraceFailureSummary(payload: Record<string, unknown>) {
  return summarizeTraceDiagnostics(payload.trace_diagnostics || payload.traceDiagnostics);
}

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

// 403 / 1034 淘汰事件的明细：后端把同一合并窗口内的拒绝放进 payload.items，
// 老形态（单条 payload）为了兼容仍然照单条读。
function edgeRejectedItems(event: ProbeEventEnvelope): Array<Record<string, unknown>> {
  const items = event.payload.items;
  if (Array.isArray(items) && items.length > 0) {
    return items.filter((item): item is Record<string, unknown> => Boolean(item) && typeof item === "object");
  }
  return [event.payload];
}

const handleCancelledWithPartialResults = createPartialCancelPushHandler({
  reconcileTaskData,
  hasEnabledDNSProviders: () => enabledDNSProviders().length > 0,
  hasGitHubUploadConfigured: () => isGitHubConfigured(settings),
  requestChoice,
  requestConfirm,
  pushDNS: () => pushCurrentResultsToCloudflare({ useSettingsConfig: true }),
  exportGitHub: () => exportCurrentResultsToGitHub({ useSettingsConfig: true }),
  exportCSV: () => exportCurrentResultsCSV(),
});

const probeEventApplyDeps: ProbeEventApplyDeps = {
  task,
  taskSessionState,
  activeTaskSessionState,
  taskSnapshot,
  status,
  summary,
  stageFunnel,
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
  onSchedulerUpdated: () => {
    void refreshSchedulerStatus();
  },
  onConfigUpdated: () => {
    void reloadConfigFromBackendIfClean();
  },
};

let configReloadInFlight = false;
function isConfigReloadBlocked() {
  return saveState.value === "saving" || saveState.value === "pending";
}
async function reloadConfigFromBackendIfClean() {
  if (configReloadInFlight || !configPersistenceApi.configHydrated() || configPersistenceApi.draftRestoring() || isConfigReloadBlocked() || hasActiveTask.value || sourcePageHasUnsavedChanges()) {
    return;
  }
  if (currentSnapshotSignature() !== lastSavedSnapshotSignature()) {
    return;
  }
  configReloadInFlight = true;
  try {
    const beforeSig = currentSnapshotSignature();
    const result = await loadConfig();
    if (!result.ok || configPersistenceApi.draftRestoring() || isConfigReloadBlocked() || hasActiveTask.value || sourcePageHasUnsavedChanges()) {
      return;
    }
    if (currentSnapshotSignature() !== beforeSig || currentSnapshotSignature() !== lastSavedSnapshotSignature()) {
      return;
    }
    const data = asRecord(result.data);
    const snapshot = asRecord(data.config_snapshot || data.configSnapshot);
    if (Object.keys(snapshot).length === 0) {
      return;
    }
    const normalized = normalizeConfigSnapshot(snapshot);
    if (snapshotSignature(normalized) !== snapshotSignature(normalizeConfigSnapshot(buildConfigSnapshot()))) {
      applyConfigSnapshot(normalized);
    }
    if (data.source_profiles || data.sourceProfiles) {
      applySourceProfileStore(data.source_profiles || data.sourceProfiles);
    }
    markSourceSaveBaselines();
    markPersistedFromBackend();
    void refreshSchedulerStatus();
  } catch (error) {
    appendLog("config.reload_from_sse.failed", error instanceof Error ? error.message : String(error));
  } finally {
    configReloadInFlight = false;
  }
}

function applyProbeEvent(event: ProbeEventEnvelope) {
  applyProbeEventFrom(event, probeEventApplyDeps);
}

const activeDnsReadProviderForm = computed(() => settings.dnsProviders.find((entry) => entry.id === dnsReadProviderId.value) ?? null);

// 设置页的点击/失焦会连发，逐次保存要重建整份配置快照并稳定化；合并到一次。

watch(
  () => settings.language,
  (mode) => {
    applyLanguagePreference(mode);
  },
  { immediate: true },
);

watch(
  currentLocale,
  (locale) => {
    void setNativeLanguage(locale);
  },
  { immediate: true },
);

watch(
  () => [settings.themeMode, settings.themeLightStart, settings.themeDarkStart],
  () => {
    applyThemeMode();
  },
);

watch(
  [settings, sources, sourceGroupIPMode, sourceGroupColoFilter, sourceGroupColoFilterMode],
  () => {
    scheduleDraftSave();
  },
  { deep: true },
);

let uninstallAndroidBackBridge: (() => void) | null = null;

const canInterceptAndroidBack = computed(() => {
  if (!isAndroidApp.value) {
    return false;
  }
  void androidBackLayerVersion.value;
  return canInterceptAndroidBackState({
    activeView: selectedView.value,
    selectPickerOpen: androidSelectPicker.open,
  });
});

watch(
  canInterceptAndroidBack,
  (enabled) => {
    if (!isAndroidApp.value) {
      return;
    }
    void setAndroidBackIntercept(enabled);
  },
  { immediate: true },
);

watch(
  [isAndroidApp, isIOSApp],
  ([android, ios]) => {
    const mobileNative = android || ios;
    if (!mobileNative) {
      uninstallAndroidViewportTracking();
      uninstallAndroidBackBridge?.();
      uninstallAndroidBackBridge = null;
      installDesktopSelectTracking();
      return;
    }
    uninstallDesktopSelectTracking();
    installAndroidViewportTracking();
    if (!android) {
      uninstallAndroidBackBridge?.();
      uninstallAndroidBackBridge = null;
      return;
    }
    void setAndroidBackIntercept(canInterceptAndroidBack.value);
    if (!uninstallAndroidBackBridge) {
      uninstallAndroidBackBridge = installAndroidBackBridge(() =>
        dispatchAndroidBack({
          activeView: selectedView.value,
          selectPickerOpen: androidSelectPicker.open,
          closeSelectPicker: closeAndroidSelectPicker,
          fallbackToDashboard: () => {
            void navigateTo("dashboard");
          },
        }),
      );
    }
  },
  { immediate: true },
);

watch(
  [() => task.active, isAndroidApp, isIOSApp],
  ([active, android, ios]) => {
    if (!android && !ios) {
      return;
    }
    void setNativeIdleTimerDisabled(active);
  },
  { immediate: true },
);

onBeforeUnmount(() => {
  cancelScheduledSourceAutoSave();
  clearToastTimers();
  setWebUITokenPromptHandler(null);
  uninstallDesktopSelectTracking();
  uninstallAndroidBackBridge?.();
  uninstallAndroidBackBridge = null;
  if (isAndroidApp.value || isIOSApp.value) {
    void setNativeIdleTimerDisabled(false);
  }
});

watch(
  () => settings.hideDnsView,
  (hidden) => {
    if (hidden && selectedView.value === "dns") {
      applyNavigation("dashboard");
    }
  },
);

watch(selectedView, (view, previousView) => {
  if (previousView === "results" && view !== "results") {
    clearCurrentTaskResultWorkspace({ preserveSnapshot: true });
  }
  if (view === "results") {
    refreshResultDisplayNow();
    const activeTaskId = task.taskId.trim() || taskSnapshot.value?.task_id?.trim() || "";
    const needsCurrentRows = resultTimeRange.value === "current" || task.active || summary.passed > 0 || summary.exported > 0;
    if (previousView && previousView !== "results" && resultRows.value.length === 0 && needsCurrentRows && (activeTaskId || task.exportPath.trim())) {
      void refreshTaskData(activeTaskId);
    }
    if (resultTimeRange.value !== "current") {
      void refreshResultHistory();
    }
  }
});

const { cachedSourceProfileChips, startupTimedOut, retryStartupSync } = useStartupSync({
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
  isTaskActionInFlight: () => taskActionInFlight.value,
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
  prefetchViews: () => {
    void Promise.all([preloadAsyncView(ResultsView as AsyncViewWrapper, resultsViewImport), preloadAsyncView(SourcesView as AsyncViewWrapper, sourcesViewImport), preloadAsyncView(DnsView as AsyncViewWrapper, dnsViewImport), preloadAsyncView(SettingsView as AsyncViewWrapper, settingsViewImport)]).catch(() => undefined);
  },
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
  autoCheckForUpdatesOnStartup,
});
</script>

<template>
  <DesktopShell v-if="desktopLayout" :current-version="appInfo.current_version" :route-title="routeTitles[selectedView]" :save-state="saveState" :selected-view="selectedView" :views="visibleViews" @change-view="changeSingleView">
    <DashboardView
      v-if="selectedView === 'dashboard'"
      :can-cancel-task="canCancelTask"
      :can-pause-task="canPauseTask"
      :can-resume-task="canResumeTask"
      :can-start-task="canStartTask"
      :download-speed-concurrency="activeDownloadConcurrency"
      :download-speed-enabled="activeDownloadEnabled"
      :download-speed-rows="downloadSpeedRows"
      :download-speed-state="downloadSpeedState"
      :activeDownloadURL="activeDownloadURL"
      :format-timestamp="formatAppTimestamp"
      :has-active-task="hasActiveTask"
      :startup-timed-out="startupTimedOut"
      :cached-source-profile-chips="cachedSourceProfileChips"
      :loading="loading || !configHydratedRef"
      :mcis-progress="mcisProgress"
      :no-sources="configHydratedRef && noSources"
      platform="desktop"
      :process-trace="processTrace"
      :probe-config="{ portPolicy: settings.probePortPolicy, tcpPort: settings.probeTcpPort, url: settings.probeURL }"
      :progress-percent="progressPercent"
      :settings="settings"
      :source-profiles="sourceProfiles"
      :stage-funnel="stageFunnel"
      :status-label="dashboardStatusLabel"
      :status-tone="status.tone"
      :summary="summary"
      :task="task"
      :task-snapshot="taskSnapshot"
      @clear-process="clearProcessTrace"
      @cancel="cancelProbe"
      @pause="pauseProbe"
      @resume="continueProbe"
      @start="launchProbe"
      @go-sources="navigateTo('sources')"
      @retry-startup="retryStartupSync"
      @settings-change="autoSaveSettings('interaction')"
      @switch-source-profile="switchToSourceProfile"
    />

    <ResultsView
      v-else-if="selectedView === 'results'"
      :can-rerun-task="canStartTask"
      :has-active-task="hasActiveTask"
      :loading="loading"
      :format-timestamp="formatAppTimestamp"
      platform="desktop"
      :result-ip-filter="resultIpFilter"
      :result-ip-filter-options="resultIpFilterOptions"
      :result-order="resultOrder"
      :result-rows="resultDisplay.rows"
      :loaded-results-count="resultRows.length"
      :results-total-count="resultViewTotalCount"
      :result-sort-by="resultSortBy"
      :result-sort-options="resultSortOptions"
      :result-country-filter="resultCountryFilter"
      :result-country-filter-options="resultDisplay.countryOptions"
      :result-time-range="resultTimeRange"
      :merge-duplicate-ips="resultMergeDuplicates"
      :results-loading="resultsLoading"
      :csv-exporting="csvExporting"
      :cloudflare-pushing="cloudflarePushing"
      :github-exporting="githubExporting"
      :cloudflare-push-settings="resultCloudflarePushSettings"
      :dns-push-targets="dnsPushTargets"
      :cloudflare-routing-active="cloudflareRoutingPushActive"
      :summary="summary"
      :task="task"
      :task-snapshot="taskSnapshot"
      @copy-address="copyAddress"
      @export-current-results-csv="exportCurrentResultsCSV"
      @go-sources="navigateTo('sources')"
      @push-cloudflare="pushCurrentResultsToCloudflare"
      @load-more-results="loadMoreResults"
      @refresh-results="refreshCurrentTaskData"
      @rerun-address="rerunSingleAddress"
      @update-ip-filter="updateResultIpFilter"
      @update-order="updateResultOrder"
      @update-sort="updateResultSort"
      @update-country-filter="updateResultCountryFilter"
      @update-merge-duplicates="updateResultMergeDuplicates"
      @update-time-range="updateResultTimeRange"
    />

    <SourcesView
      v-else-if="selectedView === 'sources'"
      :accepted="summary.accepted"
      :invalid="summary.invalid"
      :format-timestamp="formatAppTimestamp"
      :pool-limit="settings.probeSourcePoolLimit"
      platform="desktop"
      :prepared-count="preparedSources.length"
      :preview-states="sourcePreviewStates"
      :request-states="sourceRequestStates"
      :source-profiles="sourceProfiles"
      :group-ip-mode="sourceGroupIPMode"
      :group-colo-filter="sourceGroupColoFilter"
      :group-colo-filter-mode="sourceGroupColoFilterMode"
      :preview-errors="sourcePreviewErrors"
      :pending-empty-source-ids="pendingEmptySourceIds"
      :select-overlay-open="androidSelectPicker.open || desktopSelectPicker.open"
      @group-mode-change="handleGroupModeChange"
      @group-colo-filter-change="handleGroupColoFilterChange"
      @group-colo-filter-mode-change="handleGroupColoFilterModeChange"
      @copy-current-source-profile="copyCurrentSourceProfile"
      @share-source-profile="shareSourceProfile"
      @import-source-share="importSharedSourceGroup"
      :sources="sources"
      :task-stage="task.stage"
      @add="handleAddSource"
      @auto-save="autoSaveSourcePage('interaction')"
      @auto-save-pending="scheduleSourceAutoSave('input')"
      @delete-source-profile="removeSourceProfile"
      @detect-source-name="applyDetectedSourceName"
      @sync-source-name="syncDetectedSourceName"
      @source-name-input="markSourceNameEdited"
      @preview="inspectSource($event)"
      @preview-request="inspectSource($event)"
      @remove="handleRemoveSource"
      @save-source-profile="saveCurrentSourceProfile"
      @select-file="selectSourceFile"
      @switch-source-profile="switchToSourceProfile"
      @update-current-source-profile="updateActiveSourceProfile"
    />

    <SettingsView
      v-else-if="selectedView === 'settings'"
      :loading="loading"
      :app-info="appInfo"
      :colo-dictionary-processing="coloDictionaryProcessing"
      :colo-dictionary-status="coloDictionaryStatus"
      :colo-dictionary-updating="coloDictionaryUpdating"
      :android-battery-status="androidBatteryStatus"
      :android-keep-alive-status="androidKeepAliveStatus"
      :android-notification-status="androidNotificationStatus"
      :format-timestamp="formatAppTimestamp"
      :masked-token-hint="maskedTokenHint"
      :result-rows="resultDisplay.rows"
      :time-zone-label="timeZoneLabel()"
      platform="desktop"
      :settings="settings"
      :dns-subdomain-errors="dnsSubdomainErrors"
      :dns-subdomains="dnsSubdomainsByProvider"
      :dns-subdomains-loading="dnsSubdomainsLoading"
      :github-testing="githubTesting"
      :telegram-testing="telegramTesting"
      :doh-testing="dohTesting"
      :doh-test-result="dohTestResult"
      :scheduler-status="schedulerStatus"
      :storage="storageStatus"
      :checking-storage-health="checkingStorageHealth"
      :cleaning-storage="cleaningStorage"
      :update-state="updateState"
      :viewport-adaptive-active="viewportAdaptiveActive"
      :viewport-presets="localizedViewportPresets"
      :viewport-runtime-supported="viewportRuntimeSupported"
      :viewport-size="viewportSize"
      :viewport-switching="viewportSwitching"
      @auto-save="autoSaveSettings('interaction')"
      @load-dns-subdomains="loadDnsProviderSubdomains"
      @apply-viewport-preset="applyViewportPreset"
      @open-battery-settings="requestBatteryOptimizationExemption"
      @set-keep-alive-enabled="toggleAndroidKeepAlive"
      @open-notification-settings="openAndroidNotificationSettings"
      @request-notification-permission="requestAndroidNotificationPermission"
      @backup-config-webdav="backupToWebDAV"
      @check-storage-health="handleCheckStorageHealth"
      @cleanup-storage="cleanupConfigPackageData"
      @check-update="checkOnlineUpdate"
      @export-config="exportConfigToFile"
      @export-diagnostic-package="exportCurrentDiagnosticPackage"
      @export-debug-log="exportCurrentDebugLog"
      @import-config="importConfigFromFile"
      @open-log-directory="openCurrentLogDirectory"
      @process-colo-dictionary="processLocalColoDictionary"
      @refresh-colo-dictionary="refreshColoDictionary"
      @open-storage-dir="openStorageDirectory"
      @open-release-page="openOnlineReleasePage"
      :scheduler-running-level="runningCanaryLevel"
      @run-scheduler-level="runCanaryLevel"
      @scheduler-daily-times-blur="handleSchedulerDailyTimesBlur"
      @select-export-target="selectExportTarget"
      @restore-config-webdav="restoreFromWebDAV"
      @install-update="installOnlineUpdate"
      @test-github-export="testGitHubExportSettings"
      @test-telegram-notification="testTelegramNotificationSettings"
      @test-doh="testDohConnection"
      @test-webdav="testWebDAVSettings"
    />

    <DnsView
      v-else
      :dns-records="dnsRecords"
      :read-zone-name="dnsReadZoneName"
      :read-providers="dnsReadProviders"
      :is-loading-dns="isLoadingDns"
      :provider="activeDnsReadProviderForm"
      :result-rows="resultDisplay.rows"
      platform="desktop"
      :self-test-providers="dnsSelfTestProviders"
      :self-test-result="dnsSelfTestResult"
      :self-test-running="dnsSelfTesting"
      v-model:dns-read-name="dnsReadName"
      v-model:dns-read-provider-id="dnsReadProviderId"
      v-model:dns-read-scope="dnsReadScope"
      v-model:dns-record-type="dnsRecordType"
      @fetch="fetchDnsRecords"
      @go-settings="navigateTo('settings')"
      @run-selftest="runDNSSelfTest"
    />
  </DesktopShell>

  <MobileShell v-else :route-title="routeTitles[selectedView]" :save-state="saveState" :selected-view="selectedView" :views="visibleViews" @change-view="changeSingleView">
    <DashboardView
      v-if="selectedView === 'dashboard'"
      :can-cancel-task="canCancelTask"
      :can-pause-task="canPauseTask"
      :can-resume-task="canResumeTask"
      :can-start-task="canStartTask"
      :download-speed-concurrency="activeDownloadConcurrency"
      :download-speed-enabled="activeDownloadEnabled"
      :download-speed-rows="downloadSpeedRows"
      :download-speed-state="downloadSpeedState"
      :activeDownloadURL="activeDownloadURL"
      :format-timestamp="formatAppTimestamp"
      :has-active-task="hasActiveTask"
      :startup-timed-out="startupTimedOut"
      :cached-source-profile-chips="cachedSourceProfileChips"
      :loading="loading || !configHydratedRef"
      :mcis-progress="mcisProgress"
      :no-sources="configHydratedRef && noSources"
      platform="mobile"
      :process-trace="processTrace"
      :probe-config="{ portPolicy: settings.probePortPolicy, tcpPort: settings.probeTcpPort, url: settings.probeURL }"
      :progress-percent="progressPercent"
      :settings="settings"
      :source-profiles="sourceProfiles"
      :stage-funnel="stageFunnel"
      :status-label="dashboardStatusLabel"
      :status-tone="status.tone"
      :summary="summary"
      :task="task"
      :task-snapshot="taskSnapshot"
      @clear-process="clearProcessTrace"
      @cancel="cancelProbe"
      @pause="pauseProbe"
      @resume="continueProbe"
      @start="launchProbe"
      @go-sources="navigateTo('sources')"
      @retry-startup="retryStartupSync"
      @settings-change="autoSaveSettings('interaction')"
      @switch-source-profile="switchToSourceProfile"
    />

    <ResultsView
      v-else-if="selectedView === 'results'"
      :can-rerun-task="canStartTask"
      :has-active-task="hasActiveTask"
      :loading="loading"
      :format-timestamp="formatAppTimestamp"
      platform="mobile"
      :result-ip-filter="resultIpFilter"
      :result-ip-filter-options="resultIpFilterOptions"
      :result-order="resultOrder"
      :result-rows="resultDisplay.rows"
      :loaded-results-count="resultRows.length"
      :results-total-count="resultViewTotalCount"
      :result-sort-by="resultSortBy"
      :result-sort-options="resultSortOptions"
      :result-country-filter="resultCountryFilter"
      :result-country-filter-options="resultDisplay.countryOptions"
      :result-time-range="resultTimeRange"
      :merge-duplicate-ips="resultMergeDuplicates"
      :results-loading="resultsLoading"
      :csv-exporting="csvExporting"
      :cloudflare-pushing="cloudflarePushing"
      :github-exporting="githubExporting"
      :cloudflare-push-settings="resultCloudflarePushSettings"
      :dns-push-targets="dnsPushTargets"
      :cloudflare-routing-active="cloudflareRoutingPushActive"
      :summary="summary"
      :task="task"
      :task-snapshot="taskSnapshot"
      @copy-address="copyAddress"
      @export-current-results-csv="exportCurrentResultsCSV"
      @go-sources="navigateTo('sources')"
      @push-cloudflare="pushCurrentResultsToCloudflare"
      @load-more-results="loadMoreResults"
      @refresh-results="refreshCurrentTaskData"
      @rerun-address="rerunSingleAddress"
      @update-ip-filter="updateResultIpFilter"
      @update-order="updateResultOrder"
      @update-sort="updateResultSort"
      @update-country-filter="updateResultCountryFilter"
      @update-merge-duplicates="updateResultMergeDuplicates"
      @update-time-range="updateResultTimeRange"
    />

    <SourcesView
      v-else-if="selectedView === 'sources'"
      :accepted="summary.accepted"
      :invalid="summary.invalid"
      :format-timestamp="formatAppTimestamp"
      :pool-limit="settings.probeSourcePoolLimit"
      platform="mobile"
      :prepared-count="preparedSources.length"
      :preview-states="sourcePreviewStates"
      :request-states="sourceRequestStates"
      :source-profiles="sourceProfiles"
      :group-ip-mode="sourceGroupIPMode"
      :group-colo-filter="sourceGroupColoFilter"
      :group-colo-filter-mode="sourceGroupColoFilterMode"
      :preview-errors="sourcePreviewErrors"
      :pending-empty-source-ids="pendingEmptySourceIds"
      :select-overlay-open="androidSelectPicker.open || desktopSelectPicker.open"
      @group-mode-change="handleGroupModeChange"
      @group-colo-filter-change="handleGroupColoFilterChange"
      @group-colo-filter-mode-change="handleGroupColoFilterModeChange"
      @copy-current-source-profile="copyCurrentSourceProfile"
      @share-source-profile="shareSourceProfile"
      @import-source-share="importSharedSourceGroup"
      :sources="sources"
      :task-stage="task.stage"
      @add="handleAddSource"
      @auto-save="autoSaveSourcePage('interaction')"
      @auto-save-pending="scheduleSourceAutoSave('input')"
      @delete-source-profile="removeSourceProfile"
      @detect-source-name="applyDetectedSourceName"
      @sync-source-name="syncDetectedSourceName"
      @source-name-input="markSourceNameEdited"
      @preview="inspectSource($event)"
      @preview-request="inspectSource($event)"
      @remove="handleRemoveSource"
      @save-source-profile="saveCurrentSourceProfile"
      @select-file="selectSourceFile"
      @switch-source-profile="switchToSourceProfile"
      @update-current-source-profile="updateActiveSourceProfile"
    />

    <SettingsView
      v-else-if="selectedView === 'settings'"
      :loading="loading"
      :app-info="appInfo"
      :colo-dictionary-processing="coloDictionaryProcessing"
      :colo-dictionary-status="coloDictionaryStatus"
      :colo-dictionary-updating="coloDictionaryUpdating"
      :android-battery-status="androidBatteryStatus"
      :android-keep-alive-status="androidKeepAliveStatus"
      :android-notification-status="androidNotificationStatus"
      :format-timestamp="formatAppTimestamp"
      :masked-token-hint="maskedTokenHint"
      :result-rows="resultDisplay.rows"
      :time-zone-label="timeZoneLabel()"
      platform="mobile"
      :settings="settings"
      :dns-subdomain-errors="dnsSubdomainErrors"
      :dns-subdomains="dnsSubdomainsByProvider"
      :dns-subdomains-loading="dnsSubdomainsLoading"
      :github-testing="githubTesting"
      :telegram-testing="telegramTesting"
      :doh-testing="dohTesting"
      :doh-test-result="dohTestResult"
      :scheduler-status="schedulerStatus"
      :storage="storageStatus"
      :checking-storage-health="checkingStorageHealth"
      :cleaning-storage="cleaningStorage"
      :update-state="updateState"
      :viewport-adaptive-active="viewportAdaptiveActive"
      :viewport-presets="localizedViewportPresets"
      :viewport-runtime-supported="viewportRuntimeSupported"
      :viewport-size="viewportSize"
      :viewport-switching="viewportSwitching"
      @auto-save="autoSaveSettings('interaction')"
      @load-dns-subdomains="loadDnsProviderSubdomains"
      @apply-viewport-preset="applyViewportPreset"
      @open-battery-settings="requestBatteryOptimizationExemption"
      @set-keep-alive-enabled="toggleAndroidKeepAlive"
      @open-notification-settings="openAndroidNotificationSettings"
      @request-notification-permission="requestAndroidNotificationPermission"
      @backup-config-webdav="backupToWebDAV"
      @check-storage-health="handleCheckStorageHealth"
      @cleanup-storage="cleanupConfigPackageData"
      @check-update="checkOnlineUpdate"
      @export-config="exportConfigToFile"
      @export-diagnostic-package="exportCurrentDiagnosticPackage"
      @export-debug-log="exportCurrentDebugLog"
      @import-config="importConfigFromFile"
      @open-log-directory="openCurrentLogDirectory"
      @process-colo-dictionary="processLocalColoDictionary"
      @refresh-colo-dictionary="refreshColoDictionary"
      @open-storage-dir="openStorageDirectory"
      @open-release-page="openOnlineReleasePage"
      :scheduler-running-level="runningCanaryLevel"
      @run-scheduler-level="runCanaryLevel"
      @scheduler-daily-times-blur="handleSchedulerDailyTimesBlur"
      @select-export-target="selectExportTarget"
      @restore-config-webdav="restoreFromWebDAV"
      @install-update="installOnlineUpdate"
      @test-github-export="testGitHubExportSettings"
      @test-telegram-notification="testTelegramNotificationSettings"
      @test-doh="testDohConnection"
      @test-webdav="testWebDAVSettings"
    />

    <DnsView
      v-else
      :dns-records="dnsRecords"
      :read-zone-name="dnsReadZoneName"
      :read-providers="dnsReadProviders"
      :is-loading-dns="isLoadingDns"
      :provider="activeDnsReadProviderForm"
      :result-rows="resultDisplay.rows"
      platform="mobile"
      :self-test-providers="dnsSelfTestProviders"
      :self-test-result="dnsSelfTestResult"
      :self-test-running="dnsSelfTesting"
      v-model:dns-read-name="dnsReadName"
      v-model:dns-read-provider-id="dnsReadProviderId"
      v-model:dns-read-scope="dnsReadScope"
      v-model:dns-record-type="dnsRecordType"
      @fetch="fetchDnsRecords"
      @go-settings="navigateTo('settings')"
      @run-selftest="runDNSSelfTest"
    />
  </MobileShell>

  <AndroidSelectSheet :open="androidSelectPicker.open" :options="androidSelectPicker.options" :title="androidSelectPicker.title" :value="androidSelectPicker.value" @choose="chooseAndroidSelectOption" @close="closeAndroidSelectPicker" />

  <DesktopSelectPopover
    :open="desktopSelectPicker.open"
    :anchor-el="desktopSelectPicker.anchorEl"
    :options="desktopSelectPicker.options"
    :popover-id="desktopSelectPicker.popoverId"
    :title="desktopSelectPicker.title"
    :value="desktopSelectPicker.value"
    @choose="chooseDesktopSelectOption"
    @close="closeDesktopSelectPicker"
  />

  <AppDialog />

  <ToastStack :toasts="toasts" @dismiss="dismissToast" />
</template>
