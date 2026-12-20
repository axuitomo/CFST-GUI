// 输入组档案域（重构计划 §4.2）：sourceProfiles 状态、档案 CRUD 与档案签名。
// 从 App.vue 原样迁出；sources/分组 ref 与跨域回调经 deps 注入。
import { requestConfirm } from "./useAppDialog";
import { L } from "../lib/i18n";
import { ref, type Ref } from "vue";
import { deleteSourceProfile, normalizeConfigSnapshot, normalizeSourceProfileStore, saveSourceProfile, switchSourceProfile, type ColoFilterMode, type SourceConfig, type SourceProfileStore } from "../lib/bridge";
import { resolveSourceGroupIPMode, type SourceGroupIPMode } from "../lib/sources/groups";
import { asRecord, asString } from "../lib/app/valueCoerce";
import { snapshotSignature } from "../lib/config/snapshotBuild";
import type { SourceDraft } from "./useSources";
import type { ToastTone } from "../lib/app/types";
import { createSourceProfileSharing } from "./sourceProfileSharing";
import { createSourceProfileUpdates } from "./sourceProfileUpdates";

export interface SourceProfilesDeps {
  sources: Ref<SourceDraft[]>;
  sourceGroupIPMode: Ref<SourceGroupIPMode>;
  sourceGroupColoFilter: Ref<string>;
  sourceGroupColoFilterMode: Ref<ColoFilterMode | "">;
  sourcePayloads: () => SourceConfig[];
  currentSourceSignature: () => string;
  sourcePageHasUnsavedChanges: () => boolean;
  autoSaveSourcePage: (reason: string) => Promise<boolean>;
  selectedView: () => string;
  configPath: Ref<string>;
  appendLog: (event: string, payload: unknown) => void;
  showToast: (message: string, tone?: ToastTone) => void;
  markSourceSaveBaselines?: () => void;
  setLastSavedSourceProfileSignature: (signature: string) => void;
  syncSavedSnapshotSignature?: () => void;
  confirm?: (message: string) => Promise<boolean>;
  cancelScheduledSourceAutoSave?: () => void;
  clearPendingEmptySources?: () => void;
  isUnpersistedEmptySource?: (source: SourceDraft) => boolean;
}

export function useSourceProfiles(deps: SourceProfilesDeps) {
  const { sources, sourceGroupIPMode, sourceGroupColoFilter, sourceGroupColoFilterMode, currentSourceSignature, sourcePageHasUnsavedChanges, autoSaveSourcePage, configPath, appendLog, showToast } = deps;
  const sourceProfiles = ref<SourceProfileStore>({
    active_profile_id: "",
    items: [],
    schema_version: "",
    updated_at: "",
  });
  let profileEpoch = 0;
  let profileMutationTail: Promise<unknown> = Promise.resolve();

  function enqueueProfileMutation<T>(task: () => Promise<T>): Promise<T> {
    const run = profileMutationTail.then(task, task);
    profileMutationTail = run.then(
      () => undefined,
      () => undefined,
    );
    return run;
  }

  function sourceDraftsFromProfileSources(value: unknown): SourceDraft[] {
    const nextSources = Array.isArray(value) ? value : [];
    return normalizeConfigSnapshot({ sources: nextSources }).sources.map((source) => ({ ...source }));
  }

  /**
   * keepGroupColoFilter:输入组更新还在写的时候,服务端返回的输入组快照可能落后于
   * 已经写进 config 的组级筛选。此时保留内存里的筛选值,避免用户刚点的筛选模式被旧值弹回去;
   * 后续自动保存会把内存值写回输入组,最终仍然一致。
   */
  function applySourceProfileStore(value: unknown, options: { keepGroupColoFilter?: boolean } = {}) {
    const currentColoFilter = sourceGroupColoFilter.value;
    const currentColoFilterMode = sourceGroupColoFilterMode.value;
    const normalizedStore = normalizeSourceProfileStore(value);
    if (snapshotSignature(normalizedStore) !== snapshotSignature(sourceProfiles.value)) {
      sourceProfiles.value = normalizedStore;
    }
    if (options.keepGroupColoFilter) {
      sourceGroupColoFilter.value = currentColoFilter;
      sourceGroupColoFilterMode.value = currentColoFilterMode;
      return;
    }
    const active = sourceProfiles.value.items.find((profile) => profile.id === sourceProfiles.value.active_profile_id);
    sourceGroupColoFilter.value = active?.colo_filter || "";
    sourceGroupColoFilterMode.value = active ? active.colo_filter_mode : "allow";
  }

  function currentSourceProfileSignature() {
    return snapshotSignature(sourceProfiles.value);
  }

  function activeSourceProfileSourceSignature() {
    const active = sourceProfiles.value.items.find((profile) => profile.id === sourceProfiles.value.active_profile_id);
    const snapshot = normalizeConfigSnapshot({ sources: active?.sources || [], source_ip_mode: active?.ip_mode });
    return snapshotSignature({
      ip_mode: snapshot.source_ip_mode,
      colo_filter: active?.colo_filter || "",
      colo_filter_mode: active?.colo_filter_mode || "",
      sources: snapshot.sources.map((source) => ({ ...source, status_text: source.status_text.trim() })),
    });
  }

  async function saveCurrentSourceProfile(name: string, profileId = "", profileSources?: unknown, setActive = true, ipMode?: SourceGroupIPMode, coloFilter = sourceGroupColoFilter.value, coloFilterMode = sourceGroupColoFilterMode.value) {
    deps.cancelScheduledSourceAutoSave?.();
    if (setActive && profileId !== sourceProfiles.value.active_profile_id && sourcePageHasUnsavedChanges()) {
      if (!(await autoSaveSourcePage("create_source_profile"))) {
        showToast(L("当前输入组保存失败，已取消创建或复制", "Failed to save current source group; create/duplicate cancelled"), "error");
        return false;
      }
    }
    return enqueueProfileMutation(async () => {
      try {
        const requestEpoch = setActive ? ++profileEpoch : profileEpoch;
        const payloadMode = resolveSourceGroupIPMode(ipMode ?? sourceGroupIPMode.value, Array.isArray(profileSources) ? profileSources : sources.value);
        const payloadSources = Array.isArray(profileSources)
          ? profileSources.map((entry, index) => ({
              ...entry,
              name: asString(asRecord(entry).name).trim() || L("输入源 {n}", "Source {n}", { n: index + 1 }),
            }))
          : deps.sourcePayloads();
        const result = await saveSourceProfile({
          name: name.trim() || L("当前输入源", "Current Sources"),
          profile_id: profileId,
          set_active: setActive,
          ip_mode: payloadMode,
          colo_filter: coloFilter.trim(),
          colo_filter_mode: coloFilterMode,
          sources: payloadSources,
        });
        appendLog("bridge.save_source_profile", result);
        if (!result.ok) {
          showToast(result.message || L("保存输入组失败", "Failed to save source group"), "error");
          return false;
        }
        if (profileEpoch !== requestEpoch) {
          return true;
        }
        applySourceProfileStore(result.data);
        if (setActive) {
          deps.clearPendingEmptySources?.();
          sourceGroupIPMode.value = payloadMode;
          sourceGroupColoFilter.value = coloFilter.trim();
          sourceGroupColoFilterMode.value = coloFilterMode;
          sources.value = sourceDraftsFromProfileSources(payloadSources);
          deps.markSourceSaveBaselines?.();
          deps.syncSavedSnapshotSignature?.();
        }
        deps.setLastSavedSourceProfileSignature(currentSourceProfileSignature());
        showToast(L("输入组已保存", "Source group saved"), "success");
        return true;
      } catch (error) {
        showToast(error instanceof Error ? error.message : L("保存输入组失败", "Failed to save source group"), "error");
        return false;
      }
    });
  }

  const { shareSourceProfile, copyCurrentSourceProfile, importSharedSourceGroup } = createSourceProfileSharing({
    saveCurrentSourceProfile,
    showToast,
    sourceGroupColoFilter,
    sourceGroupColoFilterMode,
    sourceGroupIPMode,
    sourcePayloads: () => deps.sourcePayloads(),
    sourceProfiles,
  });

  const { updateActiveSourceProfile, updateActiveSourceProfileQuietly } = createSourceProfileUpdates({
    appendLog,
    applySourceProfileStore,
    currentProfileEpoch: () => profileEpoch,
    currentSourceProfileSignature,
    currentSourceSignature,
    enqueueProfileMutation,
    isUnpersistedEmptySource: deps.isUnpersistedEmptySource ? (source) => Boolean(deps.isUnpersistedEmptySource?.(source)) : undefined,
    markSourceSaveBaselines: deps.markSourceSaveBaselines ? () => deps.markSourceSaveBaselines?.() : undefined,
    setLastSavedSourceProfileSignature: (signature) => deps.setLastSavedSourceProfileSignature(signature),
    showToast,
    sourceDraftsFromProfileSources,
    sourceGroupColoFilter,
    sourceGroupColoFilterMode,
    sourceGroupIPMode,
    sourcePayloads: () => deps.sourcePayloads(),
    sourceProfiles,
    sources,
    syncSavedSnapshotSignature: deps.syncSavedSnapshotSignature ? () => deps.syncSavedSnapshotSignature?.() : undefined,
  });

  async function switchToSourceProfile(profileId: string) {
    deps.cancelScheduledSourceAutoSave?.();
    if (deps.selectedView() === "sources" && sourcePageHasUnsavedChanges()) {
      const saved = await autoSaveSourcePage("switch_source_profile");
      if (!saved) {
        showToast(L("输入源保存失败，已取消切换", "Failed to save sources; switch cancelled"), "error");
        return;
      }
    }
    return enqueueProfileMutation(async () => {
      const requestEpoch = ++profileEpoch;
      try {
        const result = await switchSourceProfile({ profile_id: profileId });
        appendLog("bridge.switch_source_profile", result);
        const data = asRecord(result.data);
        if (!result.ok) {
          showToast(result.message || L("切换输入组失败", "Failed to switch source group"), "error");
          return;
        }
        if (profileEpoch !== requestEpoch) {
          return;
        }
        deps.clearPendingEmptySources?.();
        applySourceProfileStore(data.source_profiles || data.sourceProfiles);
        const nextSources = Array.isArray(data.sources) ? data.sources : [];
        sourceGroupIPMode.value = resolveSourceGroupIPMode(sourceProfiles.value.items.find((profile) => profile.id === sourceProfiles.value.active_profile_id)?.ip_mode, sourceDraftsFromProfileSources(nextSources));
        sources.value = sourceDraftsFromProfileSources(nextSources);
        deps.markSourceSaveBaselines?.();
        deps.setLastSavedSourceProfileSignature(currentSourceProfileSignature());
        deps.syncSavedSnapshotSignature?.();
        if (data.config_snapshot || data.configSnapshot) {
          configPath.value = asString(data.configPath || data.config_path || configPath.value);
        }
        showToast(L("输入组已切换", "Source group switched"), "success");
      } catch (error) {
        showToast(error instanceof Error ? error.message : L("切换输入组失败", "Failed to switch source group"), "error");
      }
    });
  }

  async function removeSourceProfile(profileId: string) {
    const confirmed = deps.confirm
      ? await deps.confirm(L("删除输入组后无法恢复。若删除当前输入组，当前输入源会切换到新的当前输入组。", "Deleting a source group cannot be undone. If it is active, another group will become active."))
      : await requestConfirm({
          cancelText: L("取消", "Cancel"),
          confirmText: L("删除输入组", "Delete Group"),
          message: L("删除输入组后无法恢复。若删除当前输入组，当前输入源会切换到新的当前输入组。", "Deleting a source group cannot be undone. If it is active, another group will become active."),
          title: L("删除输入组", "Delete Source Group"),
          tone: "danger",
        });
    if (!confirmed) {
      return;
    }
    deps.cancelScheduledSourceAutoSave?.();
    const deletedActiveProfile = sourceProfiles.value.active_profile_id === profileId;
    if (deletedActiveProfile && deps.selectedView() === "sources" && sourcePageHasUnsavedChanges()) {
      const saved = await autoSaveSourcePage("delete_active_source_profile");
      if (!saved) {
        showToast(L("输入源保存失败，已取消删除", "Failed to save sources; deletion cancelled"), "error");
        return;
      }
    }
    return enqueueProfileMutation(async () => {
      const requestEpoch = deletedActiveProfile ? ++profileEpoch : profileEpoch;
      try {
        const result = await deleteSourceProfile({ profile_id: profileId });
        appendLog("bridge.delete_source_profile", result);
        if (!result.ok) {
          showToast(result.message || L("删除输入组失败", "Failed to delete source group"), "error");
          return;
        }
        if (profileEpoch !== requestEpoch) {
          return;
        }
        const data = asRecord(result.data);
        const nextStore = normalizeSourceProfileStore(data.source_profiles || data.sourceProfiles || result.data);
        applySourceProfileStore(nextStore);
        if (deletedActiveProfile) {
          deps.clearPendingEmptySources?.();
          const activeProfile = nextStore.items.find((profile) => profile.id === nextStore.active_profile_id) || null;
          const nextSources = Array.isArray(data.sources) ? data.sources : activeProfile?.sources || [];
          sourceGroupIPMode.value = resolveSourceGroupIPMode(activeProfile?.ip_mode, sourceDraftsFromProfileSources(nextSources));
          sources.value = sourceDraftsFromProfileSources(nextSources);
          deps.markSourceSaveBaselines?.();
        }
        deps.setLastSavedSourceProfileSignature(currentSourceProfileSignature());
        if (deletedActiveProfile) {
          deps.syncSavedSnapshotSignature?.();
        }
        showToast(L("输入组已删除", "Source group deleted"), "success");
      } catch (error) {
        showToast(error instanceof Error ? error.message : L("删除输入组失败", "Failed to delete source group"), "error");
      }
    });
  }

  return {
    sourceProfiles,
    applySourceProfileStore,
    sourceDraftsFromProfileSources,
    currentSourceProfileSignature,
    activeSourceProfileSourceSignature,
    saveCurrentSourceProfile,
    copyCurrentSourceProfile,
    shareSourceProfile,
    importSharedSourceGroup,
    updateActiveSourceProfile,
    updateActiveSourceProfileQuietly,
    switchToSourceProfile,
    removeSourceProfile,
  };
}
