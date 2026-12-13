// 输入组档案域（重构计划 §4.2）：sourceProfiles 状态、档案 CRUD 与档案签名。
// 从 App.vue 原样迁出；sources/分组 ref 与跨域回调经 deps 注入。
import { requestConfirm, requestPrompt } from "./useAppDialog";
import { L } from "../lib/i18n";
import { ref, type Ref } from "vue";
import { deleteSourceProfile, normalizeConfigSnapshot, normalizeSourceProfileStore, saveSourceProfile, switchSourceProfile, updateCurrentSourceProfile, type ColoFilterMode, type SourceConfig, type SourceProfileStore } from "../lib/bridge";
import { localizeBuiltinSourceProfileName, resolveSourceGroupIPMode, type SourceGroupIPMode } from "../lib/sources/groups";
import { decodeSourceShareToken, encodeSourceShareToken } from "../lib/sources/shareToken";
import { copyTextToClipboard } from "../lib/app/clipboard";
import { asRecord, asString } from "../lib/app/valueCoerce";
import { snapshotSignature } from "../lib/config/snapshotBuild";
import type { SourceDraft } from "./useSources";
import type { ToastTone } from "../lib/app/types";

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

  async function shareSourceProfile(profileId = "") {
    const targetId = profileId || sourceProfiles.value.active_profile_id;
    const isActive = !profileId || profileId === sourceProfiles.value.active_profile_id;
    const targetProfile = sourceProfiles.value.items.find((profile) => profile.id === targetId);
    const payloadSources: SourceConfig[] = isActive ? deps.sourcePayloads() : (targetProfile?.sources || []).map((source) => ({ ...source }));
    if (payloadSources.length === 0) {
      showToast(L("当前输入组没有可分享的输入源", "No sources to share in this source group"), "error");
      return "";
    }
    const groupName = (targetProfile ? localizeBuiltinSourceProfileName(targetProfile.id, targetProfile.name) : "") || L("当前输入源", "Current Sources");
    const ipMode = isActive ? sourceGroupIPMode.value : targetProfile?.ip_mode || "";
    const coloFilter = isActive ? sourceGroupColoFilter.value : targetProfile?.colo_filter || "";
    const coloFilterMode = isActive ? sourceGroupColoFilterMode.value : targetProfile?.colo_filter_mode || "allow";
    try {
      const token = await encodeSourceShareToken({
        coloFilter,
        coloFilterMode,
        groupName,
        ipMode,
        sources: payloadSources,
      });
      const copied = await copyTextToClipboard(token);
      if (copied) {
        showToast(L("“{name}”分享口令已复制（{len} 字符）", 'Share token for "{name}" copied ({len} chars)', { name: groupName, len: token.length }), "success");
      } else {
        showToast(L("已生成分享口令，请在弹窗中复制", "Share token generated; copy it from the dialog"), "info");
      }
      await requestPrompt({
        cancelText: L("关闭", "Close"),
        confirmText: L("完成", "Done"),
        defaultValue: token,
        message: copied
          ? L("分享口令已生成并自动复制到剪贴板（{len} 字符），可直接粘贴发送给他人：", "Share token generated and copied to clipboard ({len} chars):", { len: token.length })
          : L("当前环境无法自动写入剪贴板，请复制下方无状态分享口令：", "Cannot access clipboard automatically. Copy the stateless share token below:"),
        title: L("分享输入组：{name}", "Share Source Group: {name}", { name: groupName }),
      });
      return token;
    } catch (error) {
      showToast(error instanceof Error ? error.message : L("生成分享口令失败", "Failed to generate share token"), "error");
      return "";
    }
  }

  async function importSharedSourceGroup(rawToken: string) {
    try {
      const decoded = await decodeSourceShareToken(rawToken);
      const baseName = decoded.groupName || L("导入输入组", "Imported Group");
      const existingNames = new Set(sourceProfiles.value.items.map((item) => item.name.trim()));
      let uniqueName = baseName;
      if (existingNames.has(uniqueName)) {
        let suffix = 2;
        while (existingNames.has(`${baseName} (${suffix})`)) {
          suffix += 1;
        }
        uniqueName = `${baseName} (${suffix})`;
      }
      const saved = await saveCurrentSourceProfile(uniqueName, "", decoded.sources, true, decoded.ipMode, decoded.coloFilter, decoded.coloFilterMode);
      if (saved) {
        showToast(L("已导入输入组“{name}”并切换", 'Imported and switched to source group "{name}"', { name: uniqueName }), "success");
      }
      return saved;
    } catch (error) {
      showToast(error instanceof Error ? error.message : L("导入分享口令失败", "Failed to import share token"), "error");
      return false;
    }
  }

  async function copyCurrentSourceProfile() {
    const active = sourceProfiles.value.items.find((profile) => profile.id === sourceProfiles.value.active_profile_id);
    const activeName = (active ? localizeBuiltinSourceProfileName(active.id, active.name) : "") || L("当前输入源", "Current Sources");
    await saveCurrentSourceProfile(
      L("{name} 副本", "{name} Copy", { name: activeName }),
      "",
      deps.sourcePayloads().map((source) => ({ ...source })),
      true,
      sourceGroupIPMode.value,
    );
  }

  async function updateActiveSourceProfile() {
    return enqueueProfileMutation(async () => {
      const requestEpoch = profileEpoch;
      try {
        const active = sourceProfiles.value.items.find((profile) => profile.id === sourceProfiles.value.active_profile_id);
        const submittedSignature = currentSourceSignature();
        const result = await updateCurrentSourceProfile({
          name: active?.name || L("当前输入源", "Current Sources"),
          profile_id: active?.id || "",
          ip_mode: sourceGroupIPMode.value,
          colo_filter: sourceGroupColoFilter.value.trim(),
          colo_filter_mode: sourceGroupColoFilterMode.value,
          sources: deps.sourcePayloads(),
        });
        appendLog("bridge.update_current_source_profile", result);
        if (!result.ok) {
          showToast(result.message || L("更新输入组失败", "Failed to update source group"), "error");
          return false;
        }
        if (profileEpoch !== requestEpoch) {
          return true;
        }
        const changedDuringSave = currentSourceSignature() !== submittedSignature;
        const latestColoFilter = sourceGroupColoFilter.value;
        const latestColoFilterMode = sourceGroupColoFilterMode.value;
        const hasProfileStore = Boolean(result.data?.source_profiles?.active_profile_id || (result.data?.source_profiles?.items?.length ?? 0) > 0);
        if (hasProfileStore) {
          applySourceProfileStore(result.data?.source_profiles);
        }
        if (changedDuringSave) {
          sourceGroupColoFilter.value = latestColoFilter;
          sourceGroupColoFilterMode.value = latestColoFilterMode;
        } else {
          const unpersistedDrafts = deps.isUnpersistedEmptySource ? sources.value.filter((item) => deps.isUnpersistedEmptySource?.(item)) : [];
          const nextSources = result.data?.sources?.length || deps.sourcePayloads().length === 0 ? result.data?.sources : deps.sourcePayloads();
          const hydrated = sourceDraftsFromProfileSources(nextSources || deps.sourcePayloads());
          sources.value = [...hydrated, ...unpersistedDrafts.filter((draft) => !hydrated.some((item) => item.id === draft.id))];
          deps.markSourceSaveBaselines?.();
          deps.syncSavedSnapshotSignature?.();
        }
        deps.setLastSavedSourceProfileSignature(currentSourceProfileSignature());
        showToast(L("输入组已更新并保存", "Source group updated and saved"), "success");
        return true;
      } catch (error) {
        showToast(error instanceof Error ? error.message : L("更新输入组失败", "Failed to update source group"), "error");
        return false;
      }
    });
  }

  async function updateActiveSourceProfileQuietly() {
    return enqueueProfileMutation(async () => {
      const requestEpoch = profileEpoch;
      try {
        const active = sourceProfiles.value.items.find((profile) => profile.id === sourceProfiles.value.active_profile_id);
        const submittedSignature = currentSourceSignature();
        const result = await updateCurrentSourceProfile({
          name: active?.name || L("当前输入源", "Current Sources"),
          profile_id: active?.id || "",
          ip_mode: sourceGroupIPMode.value,
          colo_filter: sourceGroupColoFilter.value.trim(),
          colo_filter_mode: sourceGroupColoFilterMode.value,
          sources: deps.sourcePayloads(),
        });
        appendLog("bridge.update_current_source_profile", result);
        if (!result.ok) {
          appendLog("source.profile_quiet_save.failed", result.message || L("更新输入组失败", "Failed to update source group"));
          return false;
        }
        if (profileEpoch !== requestEpoch) {
          return true;
        }
        const changedDuringSave = currentSourceSignature() !== submittedSignature;
        const latestColoFilter = sourceGroupColoFilter.value;
        const latestColoFilterMode = sourceGroupColoFilterMode.value;
        const hasProfileStore = Boolean(result.data?.source_profiles?.active_profile_id || (result.data?.source_profiles?.items?.length ?? 0) > 0);
        if (hasProfileStore) {
          applySourceProfileStore(result.data?.source_profiles);
        }
        if (changedDuringSave) {
          sourceGroupColoFilter.value = latestColoFilter;
          sourceGroupColoFilterMode.value = latestColoFilterMode;
        } else {
          const unpersistedDrafts = deps.isUnpersistedEmptySource ? sources.value.filter((item) => deps.isUnpersistedEmptySource?.(item)) : [];
          const nextSources = result.data?.sources?.length || deps.sourcePayloads().length === 0 ? result.data?.sources : deps.sourcePayloads();
          const hydrated = sourceDraftsFromProfileSources(nextSources || deps.sourcePayloads());
          sources.value = [...hydrated, ...unpersistedDrafts.filter((draft) => !hydrated.some((item) => item.id === draft.id))];
          deps.markSourceSaveBaselines?.();
          deps.syncSavedSnapshotSignature?.();
        }
        deps.setLastSavedSourceProfileSignature(currentSourceProfileSignature());
        return true;
      } catch (error) {
        appendLog("source.profile_quiet_save.failed", error instanceof Error ? error.message : String(error));
        return false;
      }
    });
  }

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
