// 启动配置读取与状态落地，从 useStartupSync 拆出。
import type { Ref } from "vue";
import { loadConfig, normalizeConfigSnapshot, type StorageStatus, type TaskTone } from "../bridge";
import { asRecord, asString } from "../app/valueCoerce";
import { L } from "../i18n";

export interface ConfigRefreshDeps {
  loading: Ref<boolean>;
  probeWarnings: Ref<string[]>;
  configPath: Ref<string>;
  appendLog: (event: string, payload: unknown) => void;
  commandDiagnosticPayload: (result: { code?: string; data?: unknown; message?: string; warnings?: string[] }) => unknown;
  applyStorageStatus: (value: unknown) => void;
  setStatus: (next: { title: string; detail: string; tone: TaskTone }) => void;
  statusDetailWithStorage: (message: string, storage: StorageStatus | null) => string;
  storageStatus: Ref<StorageStatus | null>;
  applyConfigSnapshot: (snapshot: ReturnType<typeof normalizeConfigSnapshot>) => void;
  applySourceProfileStore: (value: unknown) => void;
  markSourceSaveBaselines: () => void;
  maybeRestoreDraft: (draftStatus: unknown) => Promise<void> | void;
  setLastSavedSnapshotSignature: (signature: string) => void;
  currentSnapshotSignature: () => string;
  markConfigHydrated: () => void;
  refreshDroppedSources: () => Promise<void>;
  startupTimedOut: Ref<boolean>;
  pushActivity: (title: string, detail: string) => void;
  showToast: (message: string, tone?: "success" | "error" | "info") => void;
  shouldPreserveStatus?: () => boolean;
  onDeferredConfigStatus?: (status: { detail: string; title: string; tone: TaskTone }) => void;
}

export async function refreshConfig(deps: ConfigRefreshDeps) {
  const {
    loading,
    probeWarnings,
    configPath,
    appendLog,
    commandDiagnosticPayload,
    applyStorageStatus,
    setStatus,
    statusDetailWithStorage,
    storageStatus,
    applyConfigSnapshot,
    applySourceProfileStore,
    markSourceSaveBaselines,
    maybeRestoreDraft,
    setLastSavedSnapshotSignature,
    currentSnapshotSignature,
    markConfigHydrated,
    refreshDroppedSources,
    startupTimedOut,
    pushActivity,
    showToast,
    shouldPreserveStatus,
    onDeferredConfigStatus,
  } = deps;
  loading.value = true;

  try {
    const result = await loadConfig();
    const data = asRecord(result.data);
    appendLog("bridge.load_config", commandDiagnosticPayload(result));
    probeWarnings.value = result.warnings || [];
    applyStorageStatus(data.storage);
    configPath.value = asString(data.configPath || data.config_path || configPath.value);

    if (!result.ok) {
      const failureMessage = result.message || L("读取配置失败。", "Failed to load configuration.");
      setStatus({
        detail: statusDetailWithStorage(failureMessage, storageStatus.value),
        title: storageStatus.value?.permission_ok === false ? L("权限失效", "Permission Lost") : L("读取失败", "Load Failed"),
        tone: "failed",
      });
      pushActivity(L("读取配置失败", "Failed to load configuration"), failureMessage);
      showToast(failureMessage, "error");
      return;
    }

    applyConfigSnapshot(normalizeConfigSnapshot(data.config_snapshot || {}));
    if (data.source_profiles || data.sourceProfiles) {
      applySourceProfileStore(data.source_profiles || data.sourceProfiles);
    }
    markSourceSaveBaselines();
    await maybeRestoreDraft(data.draft_status || data.draftStatus);
    setLastSavedSnapshotSignature(currentSnapshotSignature());
    markConfigHydrated();
    await refreshDroppedSources();
    startupTimedOut.value = false;
    configPath.value = asString(data.configPath || data.config_path || configPath.value);
    const successMessage = result.message || L("配置已加载。", "Configuration loaded.");
    const syncWarning = storageStatus.value?.last_sync_error?.trim() || "";
    const successDetail = syncWarning ? statusDetailWithStorage(L(`${successMessage} 但存储状态异常：${syncWarning}`, `${successMessage} Storage warning: ${syncWarning}`), storageStatus.value) : statusDetailWithStorage(successMessage, storageStatus.value);
    const loadedStatus: { detail: string; title: string; tone: TaskTone } = {
      detail: successDetail,
      title: syncWarning ? L("存储状态异常", "Storage Warning") : L("配置已加载", "Configuration Loaded"),
      tone: syncWarning ? "warning" : "idle",
    };
    if (!syncWarning && shouldPreserveStatus?.()) {
      // 启动乐观期已展示上次任务的非空闲状态时，先不刷回「就绪」，待任务快照恢复完成再覆盖或回落。
      onDeferredConfigStatus?.(loadedStatus);
    } else {
      setStatus(loadedStatus);
    }
    pushActivity(syncWarning ? L("配置已加载（存储状态异常）", "Configuration loaded (storage warning)") : L("配置已加载", "Configuration loaded"), syncWarning || successMessage || L("已读取当前配置快照。", "Loaded current configuration snapshot."));
    // 正常冷启动静默更新状态与动态流，不再弹出覆盖多个页面的成功 toast；仅在存储异常时提示。
    if (syncWarning) {
      showToast(L(`配置已加载，但存储状态异常：${syncWarning}`, `Configuration loaded with storage warning: ${syncWarning}`), "info");
    }
  } finally {
    loading.value = false;
  }
}
