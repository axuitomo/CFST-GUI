// 配置持久化编排：保存/草稿/自动保存/签名基线。
// 从 App.vue 原样迁出；跨域回调与共享 ref 经 deps 注入。
import { computed, ref, type Ref } from "vue";
import { discardDraft, normalizeConfigSnapshot, saveConfig, saveDraft, type ConfigSnapshot, type TaskTone } from "../lib/bridge";
import { dnsProviderSpec } from "../lib/dns/providerRegistry";
import { createSettingsAutoSaver } from "../lib/config/settingsAutoSave";
import { applyConfigSnapshotFrom } from "../lib/config/snapshotApply";
import { buildConfigSnapshot as buildConfigSnapshotFrom, isValidWebhookHeadersJSON, snapshotSignature } from "../lib/config/snapshotBuild";
import type { SettingsForm } from "../lib/config/settingsForm";
import type { SourceDraft } from "./useSources";
import { duplicateSourceUrlIds, duplicateSourceUrlIssueText, type SourceGroupIPMode } from "../lib/sources/groups";
import { L } from "../lib/i18n";
import { asRecord, asString } from "../lib/app/valueCoerce";
import { requestConfirm } from "./useAppDialog";
import type { ToastTone, ViewName } from "../lib/app/types";

export interface ConfigPersistenceDeps {
  settings: SettingsForm;
  loading: Ref<boolean>;
  probeWarnings: Ref<string[]>;
  configPath: Ref<string>;
  sources: Ref<SourceDraft[]>;
  sourceGroupIPMode: Ref<SourceGroupIPMode>;
  buildConfigSnapshot: () => ReturnType<typeof buildConfigSnapshotFrom>;
  currentSourceSignature: () => string;
  markSourceSaveBaselines: () => void;
  applySourceProfileStore: (value: unknown, options?: { keepGroupColoFilter?: boolean }) => void;
  applyStorageStatus: (value: unknown) => void;
  refreshSchedulerStatus: () => Promise<void>;
  applyDNSProvidersFromSnapshot: (normalized: ConfigSnapshot) => void;
  isTaskActive: () => boolean;
  hasActiveTask: () => boolean;
  isDownloadSpeedTaskConfigCaptured: () => boolean;
  captureDownloadSpeedTaskConfig: (snapshot: ConfigSnapshot) => void;
  appendLog: (event: string, payload: unknown) => void;
  showToast: (message: string, tone?: ToastTone) => void;
  pushActivity: (title: string, detail: string) => void;
  setStatus: (next: { title: string; detail: string; tone: TaskTone }) => void;
  applyNavigation: (view: ViewName) => void;
  confirm?: (message: string) => Promise<boolean>;
  isUnpersistedEmptySource?: (source: SourceDraft) => boolean;
}

export interface PersistConfigOptions {
  redirectOnMaskedToken?: boolean;
  silentFailure?: boolean;
  silentMaskedToken?: boolean;
  silentSuccess?: boolean;
  skipIfUnchanged?: boolean;
}

export function useConfigPersistence(deps: ConfigPersistenceDeps) {
  const { settings, loading, probeWarnings, configPath, sources, sourceGroupIPMode, buildConfigSnapshot, currentSourceSignature, markSourceSaveBaselines, applySourceProfileStore, applyStorageStatus, refreshSchedulerStatus, appendLog, showToast, pushActivity, setStatus, applyNavigation } = deps;
  let draftSaveTimer: number | undefined;
  const configHydrated = ref(false);
  let draftRestoring = false;
  let configSaveInFlight: Promise<boolean> | null = null;
  let activeSaveOptions: PersistConfigOptions | null = null;
  let lastDraftSnapshotSignature = "";
  let lastSavedSnapshotSignature = "";
  let lastSettingsAutoSaveSkippedSignature = "";
  const saveState = ref<"error" | "idle" | "pending" | "saved" | "saving">("idle");
  let saveStateTimer: number | undefined;

  function applyConfigSnapshot(snapshot: ConfigSnapshot) {
    applyConfigSnapshotFrom(snapshot, {
      settings,
      sourceGroupIPMode,
      sources,
      applyDNSProvidersFromSnapshot: deps.applyDNSProvidersFromSnapshot,
      isTaskActive: deps.isTaskActive,
      isDownloadSpeedTaskConfigCaptured: deps.isDownloadSpeedTaskConfigCaptured,
      captureDownloadSpeedTaskConfig: deps.captureDownloadSpeedTaskConfig,
    });
  }

  function markSaveState(state: "error" | "idle" | "pending" | "saved" | "saving") {
    if (saveStateTimer !== undefined) {
      window.clearTimeout(saveStateTimer);
      saveStateTimer = undefined;
    }
    saveState.value = state;
    if (state === "saved") {
      saveStateTimer = window.setTimeout(() => {
        saveState.value = "idle";
        saveStateTimer = undefined;
      }, 4000);
    }
  }

  const saveBlockedByMaskedToken = computed(() =>
    settings.dnsProviders.some((entry) => {
      if (!dnsProviderSpec(entry.provider).tokenOnly) {
        return Boolean(entry.maskedKey || entry.maskedSecret) && (!entry.apiKey.trim() || !entry.apiSecret.trim());
      }
      return Boolean(entry.maskedToken) && !entry.apiToken.trim();
    }),
  );
  // 同链接输入源只允许存在一个：重复时拒绝保存，避免同一份名单被抓取多次。
  const saveBlockedByDuplicateSourceUrl = computed(() => duplicateSourceUrlIds(sources.value).size > 0);

  function currentSnapshotSignature() {
    return snapshotSignature(buildConfigSnapshot());
  }

  function scheduleDraftSave() {
    if (!configHydrated.value || draftRestoring || deps.hasActiveTask()) {
      return;
    }
    if (draftSaveTimer !== undefined) {
      window.clearTimeout(draftSaveTimer);
    }
    draftSaveTimer = window.setTimeout(() => {
      draftSaveTimer = undefined;
      const signature = currentSnapshotSignature();
      if (signature === lastSavedSnapshotSignature || signature === lastDraftSnapshotSignature) {
        return;
      }
      void saveDraftNow();
    }, 500);
  }

  async function saveDraftNow() {
    if (!configHydrated.value || draftRestoring) {
      return;
    }
    const snapshot = buildConfigSnapshot();
    const signature = snapshotSignature(snapshot);
    if (signature === lastSavedSnapshotSignature || signature === lastDraftSnapshotSignature) {
      return;
    }
    try {
      const result = await saveDraft({ config_snapshot: snapshot });
      appendLog("bridge.save_desktop_draft", result);
      if (result.ok) {
        lastDraftSnapshotSignature = signature;
      }
    } catch (error) {
      appendLog("bridge.save_desktop_draft.failed", error instanceof Error ? error.message : String(error));
    }
  }

  async function flushDraftSave() {
    if (draftSaveTimer !== undefined) {
      window.clearTimeout(draftSaveTimer);
      draftSaveTimer = undefined;
    }
    await saveDraftNow();
  }

  async function maybeRestoreDraft(statusValue: unknown) {
    const statusRecord = asRecord(statusValue);
    if (!statusRecord.exists || !statusRecord.is_newer_than_saved) {
      return;
    }
    const snapshot = asRecord(statusRecord.config_snapshot);
    if (Object.keys(snapshot).length === 0) {
      return;
    }
    const restore = deps.confirm
      ? await deps.confirm(L("检测到比正式配置更新的未保存草稿，是否恢复？取消将保留正式配置并丢弃草稿。", "A newer unsaved draft was found. Restore it? Cancelling keeps the saved config and discards the draft."))
      : await requestConfirm({
          cancelText: L("丢弃草稿", "Discard Draft"),
          confirmText: L("恢复草稿", "Restore Draft"),
          message: L("检测到比正式配置更新的未保存草稿，是否恢复？取消将保留正式配置并丢弃草稿。", "A newer unsaved draft was found. Restore it? Cancelling keeps the saved config and discards the draft."),
          title: L("恢复未保存草稿", "Restore Unsaved Draft"),
          tone: "primary",
        });
    if (!restore) {
      const discarded = await discardDraft();
      appendLog("bridge.discard_desktop_draft", discarded);
      if (discarded.ok) {
        lastDraftSnapshotSignature = "";
      }
      return;
    }
    draftRestoring = true;
    applyConfigSnapshot(normalizeConfigSnapshot(snapshot));
    draftRestoring = false;
    lastDraftSnapshotSignature = currentSnapshotSignature();
    pushActivity(L("草稿已恢复", "Draft Restored"), L("已恢复上次未保存的桌面配置草稿。", "Restored your unsaved configuration draft."));
    showToast(L("已恢复未保存草稿", "Unsaved draft restored"), "success");
  }

  const settingsAutoSaver = createSettingsAutoSaver(() => {
    void runAutoSaveSettings("interaction");
  });

  async function autoSaveSettings(reason: string) {
    if (reason === "interaction") {
      settingsAutoSaver.schedule(reason);
      return true;
    }
    settingsAutoSaver.takePending();
    return runAutoSaveSettings(reason);
  }

  async function runAutoSaveSettings(reason: string) {
    if (!configHydrated.value || draftRestoring) {
      return true;
    }
    while (currentSnapshotSignature() !== lastSavedSnapshotSignature) {
      const saved = await persistConfig({
        redirectOnMaskedToken: false,
        silentFailure: true,
        silentMaskedToken: true,
        silentSuccess: true,
        skipIfUnchanged: true,
      });
      if (!saved) {
        const skippedSignature = currentSnapshotSignature();
        if (skippedSignature !== lastSettingsAutoSaveSkippedSignature) {
          appendLog("settings.auto_save.skipped", { reason });
          lastSettingsAutoSaveSkippedSignature = skippedSignature;
        }
        return false;
      }
    }
    lastSettingsAutoSaveSkippedSignature = "";
    return true;
  }

  function mergeSaveOptions(base: PersistConfigOptions, next: PersistConfigOptions): PersistConfigOptions {
    return {
      redirectOnMaskedToken: base.redirectOnMaskedToken !== false || next.redirectOnMaskedToken !== false,
      silentFailure: base.silentFailure === true && next.silentFailure === true,
      silentMaskedToken: base.silentMaskedToken === true && next.silentMaskedToken === true,
      silentSuccess: base.silentSuccess === true && next.silentSuccess === true,
      skipIfUnchanged: base.skipIfUnchanged === true && next.skipIfUnchanged === true,
    };
  }

  async function persistConfig(options: PersistConfigOptions = {}) {
    if (configSaveInFlight && activeSaveOptions) {
      Object.assign(activeSaveOptions, mergeSaveOptions(activeSaveOptions, options));
      return configSaveInFlight;
    }

    const sharedOptions: PersistConfigOptions = { ...options };
    activeSaveOptions = sharedOptions;
    configSaveInFlight = persistConfigNow(sharedOptions);
    try {
      return await configSaveInFlight;
    } finally {
      configSaveInFlight = null;
      activeSaveOptions = null;
    }
  }

  async function persistCurrentConfig(options: PersistConfigOptions = {}) {
    while (currentSnapshotSignature() !== lastSavedSnapshotSignature) {
      const joinedExistingSave = configSaveInFlight !== null;
      const saved = await persistConfig(options);
      if (!saved) {
        if (joinedExistingSave && currentSnapshotSignature() !== lastSavedSnapshotSignature) {
          continue;
        }
        return false;
      }
    }
    return true;
  }

  function validateCanSave(options: Pick<PersistConfigOptions, "redirectOnMaskedToken" | "silentMaskedToken"> = {}) {
    if (saveBlockedByMaskedToken.value) {
      markSaveState("error");
      if (options.silentMaskedToken) {
        return false;
      }
      setStatus({
        detail: L("当前只拿到了脱敏 Token。请重新输入完整 API Token 后再保存。", "Only a masked API token is present. Re-enter the full API token before saving."),
        title: L("需要完整 Token", "Full Token Required"),
        tone: "failed",
      });
      pushActivity(L("保存被阻止", "Save Blocked"), L("检测到脱敏 Token，占位值不能直接回写。", "Masked token detected; placeholder values cannot be saved back."));
      if (options.redirectOnMaskedToken !== false) {
        applyNavigation("settings");
      }
      showToast(L("需要重新输入完整 Token", "Re-enter full API token"), "error");
      return false;
    }

    if (saveBlockedByDuplicateSourceUrl.value) {
      markSaveState("error");
      // 静默自动保存沿用脱敏 Token 的静默开关：重复项会在输入源页持续提示，
      // 每次按键都弹一次 toast 只会干扰输入。
      if (options.silentMaskedToken) {
        return false;
      }
      setStatus({
        detail: L("存在链接相同的输入源。请到“输入源”删除或修改重复项后再保存。", "Duplicate source URLs found. Remove or edit duplicates in Sources before saving."),
        title: L("保存被阻止", "Save Blocked"),
        tone: "failed",
      });
      pushActivity(L("保存被阻止", "Save Blocked"), L("检测到链接相同的输入源，同一链接只保留一个。", "Duplicate source URLs detected; keep only one source per URL."));
      showToast(duplicateSourceUrlIssueText(), "error");
      return false;
    }

    if (!isValidWebhookHeadersJSON(settings.webhookHeadersJSON)) {
      markSaveState("error");
      if (options.silentMaskedToken) {
        return false;
      }
      setStatus({
        detail: L('Webhook 自定义请求头必须是合法的 JSON 对象（例如 {"Authorization":"Bearer ..."}）。', 'Webhook headers must be a valid JSON object (e.g. {"Authorization":"Bearer ..."}).'),
        title: L("Webhook 请求头格式错误", "Invalid Webhook Headers JSON"),
        tone: "failed",
      });
      pushActivity(L("保存被阻止", "Save Blocked"), L("Webhook 请求头不是合法的 JSON 对象。", "Webhook headers is not a valid JSON object."));
      if (options.redirectOnMaskedToken !== false) {
        applyNavigation("settings");
      }
      showToast(L("Webhook 请求头必须是合法的 JSON 对象", "Webhook headers must be a valid JSON object"), "error");
      return false;
    }
    return true;
  }

  async function persistConfigNow(options: PersistConfigOptions = {}) {
    const snapshot = buildConfigSnapshot();
    const requestedSignature = snapshotSignature(snapshot);
    const normalizedRequestedSignature = snapshotSignature(normalizeConfigSnapshot(snapshot));
    const requestedSourceSignature = currentSourceSignature();
    if (options.skipIfUnchanged && requestedSignature === lastSavedSnapshotSignature) {
      if (saveState.value === "pending") {
        markSaveState("idle");
      }
      return true;
    }

    if (!validateCanSave(options)) {
      return false;
    }

    markSaveState("saving");
    if (!options.silentSuccess) {
      loading.value = true;
    }

    try {
      const result = await saveConfig({
        config_snapshot: snapshot,
      });
      const data = asRecord(result.data);
      appendLog("bridge.save_config", result);
      probeWarnings.value = result.warnings || [];

      if (!result.ok) {
        markSaveState("error");
        if (!options.silentFailure) {
          setStatus({
            detail: result.message || L("保存配置失败。", "Failed to save configuration."),
            title: L("保存失败", "Save Failed"),
            tone: "failed",
          });
          pushActivity(L("保存失败", "Save Failed"), result.message || L("保存配置失败。", "Failed to save configuration."));
          showToast(L("保存配置失败", "Failed to save configuration"), "error");
        }
        return false;
      }

      const normalizedSnapshot = normalizeConfigSnapshot(data.config_snapshot || data.configSnapshot || snapshot);
      const normalizedSignature = snapshotSignature(normalizedSnapshot);
      const currentStillMatchesRequest = currentSnapshotSignature() === requestedSignature && currentSourceSignature() === requestedSourceSignature;
      if (currentStillMatchesRequest && normalizedSignature !== normalizedRequestedSignature) {
        const unpersistedDrafts = deps.isUnpersistedEmptySource ? sources.value.filter((item) => deps.isUnpersistedEmptySource?.(item)) : [];
        applyConfigSnapshot(normalizedSnapshot);
        if (unpersistedDrafts.length > 0) {
          sources.value = [...sources.value, ...unpersistedDrafts.filter((draft) => !sources.value.some((item) => item.id === draft.id))];
        }
      }
      applyStorageStatus(data.storage);
      if (currentStillMatchesRequest) {
        if (data.source_profiles || data.sourceProfiles) {
          // 内存与本次保存一致时,组级筛选以内存为准:响应里的输入组快照可能还没写入新值。
          applySourceProfileStore(data.source_profiles || data.sourceProfiles, { keepGroupColoFilter: true });
        }
      }
      if (draftSaveTimer !== undefined) {
        window.clearTimeout(draftSaveTimer);
        draftSaveTimer = undefined;
      }
      lastSavedSnapshotSignature = currentStillMatchesRequest ? currentSnapshotSignature() : requestedSignature;
      lastDraftSnapshotSignature = "";
      if (currentStillMatchesRequest) {
        markSourceSaveBaselines();
      }
      configPath.value = asString(data.configPath || data.config_path || configPath.value);
      if (!options.silentSuccess) {
        setStatus({
          detail: result.message || L("配置已保存。", "Configuration saved."),
          title: L("配置已保存", "Configuration Saved"),
          tone: "idle",
        });
        pushActivity(L("配置已保存", "Configuration Saved"), result.message || L("设置已保存并可用于后续任务。", "Settings saved for upcoming tasks."));
        showToast(L("配置已保存", "Configuration saved"));
      }
      markSaveState("saved");
      await refreshSchedulerStatus();
      return true;
    } catch (error) {
      const message = error instanceof Error ? error.message : String(error);
      appendLog("bridge.save_config.failed", message);
      markSaveState("error");
      if (!options.silentFailure) {
        setStatus({
          detail: message || L("保存配置失败。", "Failed to save configuration."),
          title: L("保存失败", "Save Failed"),
          tone: "failed",
        });
        pushActivity(L("保存失败", "Save Failed"), message || L("保存配置失败。", "Failed to save configuration."));
        showToast(L("保存配置失败", "Failed to save configuration"), "error");
      }
      return false;
    } finally {
      if (!options.silentSuccess) {
        loading.value = false;
      }
    }
  }
  // Android WebView 未必触发 beforeunload，挂起的合并保存要在 pagehide/隐藏时补发。
  function flushPendingSettingsSave() {
    if (settingsAutoSaver.takePending()) void runAutoSaveSettings("pagehide");
  }

  function markPersistedFromBackend() {
    if (draftSaveTimer !== undefined) {
      window.clearTimeout(draftSaveTimer);
      draftSaveTimer = undefined;
    }
    lastSavedSnapshotSignature = currentSnapshotSignature();
    lastDraftSnapshotSignature = "";
    lastSettingsAutoSaveSkippedSignature = "";
  }

  function syncSavedSourceSnapshotSignature() {
    if (!lastSavedSnapshotSignature) {
      lastSavedSnapshotSignature = currentSnapshotSignature();
      lastDraftSnapshotSignature = "";
      return;
    }
    try {
      const saved = JSON.parse(lastSavedSnapshotSignature) as Record<string, unknown>;
      const current = buildConfigSnapshot();
      saved.sources = current.sources;
      saved.source_ip_mode = current.source_ip_mode;
      lastSavedSnapshotSignature = snapshotSignature(saved);
    } catch {
      lastSavedSnapshotSignature = currentSnapshotSignature();
      lastDraftSnapshotSignature = "";
      return;
    }
    // 后端 source_profiles.* 变更活动输入组会清理 draft.json；若仍有未保存的非输入源设置，
    // 保留 dirty 基线并重新触发草稿保存，避免静默丢失设置改动或被 config.updated 回灌覆盖。
    lastDraftSnapshotSignature = "";
    if (currentSnapshotSignature() !== lastSavedSnapshotSignature) {
      scheduleDraftSave();
    }
  }

  function flushBeforeUnload() {
    if (draftSaveTimer !== undefined) {
      window.clearTimeout(draftSaveTimer);
      draftSaveTimer = undefined;
    }
    if (!configHydrated.value || draftRestoring || currentSnapshotSignature() === lastSavedSnapshotSignature) {
      return;
    }
    if (!validateCanSave({ redirectOnMaskedToken: false, silentMaskedToken: true })) {
      void saveDraftNow();
      return;
    }
    void autoSaveSettings("beforeunload").then((saved) => {
      if (!saved && currentSnapshotSignature() !== lastSavedSnapshotSignature) {
        void saveDraftNow();
      }
    });
  }

  function cancelPersistenceTimers() {
    settingsAutoSaver.takePending();
    if (saveStateTimer !== undefined) {
      window.clearTimeout(saveStateTimer);
      saveStateTimer = undefined;
    }
    if (draftSaveTimer !== undefined) {
      window.clearTimeout(draftSaveTimer);
      draftSaveTimer = undefined;
    }
  }

  return {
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
    persistConfig,
    persistCurrentConfig,
    saveState,
    scheduleDraftSave,
    syncSavedSourceSnapshotSignature,
    validateCanSave,
    configHydratedRef: configHydrated,
    configHydrated: () => configHydrated.value,
    draftRestoring: () => draftRestoring,
    markConfigHydrated: () => {
      configHydrated.value = true;
    },
    lastSavedSnapshotSignature: () => lastSavedSnapshotSignature,
    lastDraftSnapshotSignature: () => lastDraftSnapshotSignature,
    setLastSavedSnapshotSignature: (signature: string) => {
      lastSavedSnapshotSignature = signature;
    },
  };
}
