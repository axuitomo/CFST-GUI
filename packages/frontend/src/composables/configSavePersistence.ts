// 配置持久化核心：保存、合并写入、阻断校验与保存状态。
import { computed, ref, type Ref } from "vue";
import { normalizeConfigSnapshot, saveConfig, type ConfigSnapshot, type TaskTone } from "../lib/bridge";
import type { buildConfigSnapshot as buildConfigSnapshotFrom } from "../lib/config/snapshotBuild";
import { snapshotSignature } from "../lib/config/snapshotBuild";
import type { SettingsForm } from "../lib/config/settingsForm";
import type { SourceDraft } from "../lib/sources/types";
import { duplicateSourceUrlIds, duplicateSourceUrlIssueText } from "../lib/sources/groups";
import { L } from "../lib/i18n";
import { asRecord, asString } from "../lib/app/valueCoerce";
import type { ToastTone, ViewName } from "../lib/app/types";

export interface PersistConfigOptions {
  redirectOnMaskedToken?: boolean;
  silentFailure?: boolean;
  silentMaskedToken?: boolean;
  silentSuccess?: boolean;
  skipIfUnchanged?: boolean;
}

export interface ConfigSavePersistenceDeps {
  settings: SettingsForm;
  loading: Ref<boolean>;
  probeWarnings: Ref<string[]>;
  configPath: Ref<string>;
  sources: Ref<SourceDraft[]>;
  buildConfigSnapshot: () => ReturnType<typeof buildConfigSnapshotFrom>;
  currentSourceSignature: () => string;
  markSourceSaveBaselines: () => void;
  applyConfigSnapshot: (snapshot: ConfigSnapshot) => void;
  applySourceProfileStore: (value: unknown, options?: { keepGroupColoFilter?: boolean }) => void;
  applyStorageStatus: (value: unknown) => void;
  refreshSchedulerStatus: () => Promise<void>;
  appendLog: (event: string, payload: unknown) => void;
  showToast: (message: string, tone?: ToastTone) => void;
  pushActivity: (title: string, detail: string) => void;
  setStatus: (next: { title: string; detail: string; tone: TaskTone }) => void;
  applyNavigation: (view: ViewName) => void;
  isUnpersistedEmptySource?: (source: SourceDraft) => boolean;
  getLastSavedSnapshotSignature: () => string;
  setLastSavedSnapshotSignature: (signature: string) => void;
  clearDraftTimerAfterSave: () => void;
  resetLastDraftSnapshotSignature: () => void;
}

export function createConfigSavePersistence(deps: ConfigSavePersistenceDeps) {
  const { settings, loading, probeWarnings, configPath, sources, buildConfigSnapshot, currentSourceSignature, markSourceSaveBaselines, applyConfigSnapshot, applySourceProfileStore, applyStorageStatus, refreshSchedulerStatus, appendLog, showToast, pushActivity, setStatus, applyNavigation } = deps;
  let configSaveInFlight: Promise<boolean> | null = null;
  let activeSaveOptions: PersistConfigOptions | null = null;
  const saveState = ref<"error" | "idle" | "pending" | "saved" | "saving">("idle");
  let saveStateTimer: number | undefined;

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
      if (entry.provider === "dnshe") {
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
    while (currentSnapshotSignature() !== deps.getLastSavedSnapshotSignature()) {
      const joinedExistingSave = configSaveInFlight !== null;
      const saved = await persistConfig(options);
      if (!saved) {
        if (joinedExistingSave && currentSnapshotSignature() !== deps.getLastSavedSnapshotSignature()) {
          continue;
        }
        return false;
      }
    }
    return true;
  }

  async function persistConfigNow(options: PersistConfigOptions = {}) {
    const snapshot = buildConfigSnapshot();
    const requestedSignature = snapshotSignature(snapshot);
    const requestedSourceSignature = currentSourceSignature();
    if (options.skipIfUnchanged && requestedSignature === deps.getLastSavedSnapshotSignature()) {
      if (saveState.value === "pending") {
        markSaveState("idle");
      }
      return true;
    }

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
      if (currentStillMatchesRequest && normalizedSignature !== requestedSignature) {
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
      deps.clearDraftTimerAfterSave();
      deps.setLastSavedSnapshotSignature(currentStillMatchesRequest ? currentSnapshotSignature() : snapshotSignature(normalizedSnapshot));
      deps.resetLastDraftSnapshotSignature();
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

  function cancelSaveStateTimer() {
    if (saveStateTimer !== undefined) {
      window.clearTimeout(saveStateTimer);
    }
  }

  return {
    saveState,
    markSaveState,
    persistConfig,
    persistCurrentConfig,
    cancelSaveStateTimer,
  };
}
