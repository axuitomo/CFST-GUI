// 当前输入组的保存/静默保存（含保存期间输入变更保护）。
import type { Ref } from "vue";
import { L } from "../lib/i18n";
import { updateCurrentSourceProfile, type ColoFilterMode, type SourceConfig, type SourceProfileStore } from "../lib/bridge";
import type { SourceGroupIPMode } from "../lib/sources/groups";
import type { SourceDraft } from "../lib/sources/types";
import type { ToastTone } from "../lib/app/types";

export interface SourceProfileUpdateContext {
  sourceProfiles: Ref<SourceProfileStore>;
  sources: Ref<SourceDraft[]>;
  sourceGroupIPMode: Ref<SourceGroupIPMode>;
  sourceGroupColoFilter: Ref<string>;
  sourceGroupColoFilterMode: Ref<ColoFilterMode | "">;
  sourcePayloads: () => SourceConfig[];
  currentSourceSignature: () => string;
  currentSourceProfileSignature: () => string;
  currentProfileEpoch: () => number;
  enqueueProfileMutation: <T>(task: () => Promise<T>) => Promise<T>;
  applySourceProfileStore: (value: unknown, options?: { keepGroupColoFilter?: boolean }) => void;
  sourceDraftsFromProfileSources: (value: unknown) => SourceDraft[];
  appendLog: (event: string, payload: unknown) => void;
  showToast: (message: string, tone?: ToastTone) => void;
  markSourceSaveBaselines?: () => void;
  setLastSavedSourceProfileSignature: (signature: string) => void;
  syncSavedSnapshotSignature?: () => void;
  isUnpersistedEmptySource?: (source: SourceDraft) => boolean;
}

export function createSourceProfileUpdates(ctx: SourceProfileUpdateContext) {
  const { sourceProfiles, sources, sourceGroupIPMode, sourceGroupColoFilter, sourceGroupColoFilterMode, appendLog, showToast } = ctx;

  async function updateActiveSourceProfile() {
    return ctx.enqueueProfileMutation(async () => {
      const requestEpoch = ctx.currentProfileEpoch();
      try {
        const active = sourceProfiles.value.items.find((profile) => profile.id === sourceProfiles.value.active_profile_id);
        const submittedSignature = ctx.currentSourceSignature();
        const result = await updateCurrentSourceProfile({
          name: active?.name || L("当前输入源", "Current Sources"),
          profile_id: active?.id || "",
          ip_mode: sourceGroupIPMode.value,
          colo_filter: sourceGroupColoFilter.value.trim(),
          colo_filter_mode: sourceGroupColoFilterMode.value,
          sources: ctx.sourcePayloads(),
        });
        appendLog("bridge.update_current_source_profile", result);
        if (!result.ok) {
          showToast(result.message || L("更新输入组失败", "Failed to update source group"), "error");
          return false;
        }
        if (ctx.currentProfileEpoch() !== requestEpoch) {
          return true;
        }
        const changedDuringSave = ctx.currentSourceSignature() !== submittedSignature;
        const latestColoFilter = sourceGroupColoFilter.value;
        const latestColoFilterMode = sourceGroupColoFilterMode.value;
        const hasProfileStore = Boolean(result.data?.source_profiles?.active_profile_id || (result.data?.source_profiles?.items?.length ?? 0) > 0);
        if (hasProfileStore) {
          ctx.applySourceProfileStore(result.data?.source_profiles);
        }
        if (changedDuringSave) {
          sourceGroupColoFilter.value = latestColoFilter;
          sourceGroupColoFilterMode.value = latestColoFilterMode;
        } else {
          const unpersistedDrafts = ctx.isUnpersistedEmptySource ? sources.value.filter((item) => ctx.isUnpersistedEmptySource?.(item)) : [];
          const nextSources = result.data?.sources?.length || ctx.sourcePayloads().length === 0 ? result.data?.sources : ctx.sourcePayloads();
          const hydrated = ctx.sourceDraftsFromProfileSources(nextSources || ctx.sourcePayloads());
          sources.value = [...hydrated, ...unpersistedDrafts.filter((draft) => !hydrated.some((item) => item.id === draft.id))];
          ctx.markSourceSaveBaselines?.();
          ctx.syncSavedSnapshotSignature?.();
        }
        ctx.setLastSavedSourceProfileSignature(ctx.currentSourceProfileSignature());
        showToast(L("输入组已更新并保存", "Source group updated and saved"), "success");
        return true;
      } catch (error) {
        showToast(error instanceof Error ? error.message : L("更新输入组失败", "Failed to update source group"), "error");
        return false;
      }
    });
  }

  async function updateActiveSourceProfileQuietly() {
    return ctx.enqueueProfileMutation(async () => {
      const requestEpoch = ctx.currentProfileEpoch();
      try {
        const active = sourceProfiles.value.items.find((profile) => profile.id === sourceProfiles.value.active_profile_id);
        const submittedSignature = ctx.currentSourceSignature();
        const result = await updateCurrentSourceProfile({
          name: active?.name || L("当前输入源", "Current Sources"),
          profile_id: active?.id || "",
          ip_mode: sourceGroupIPMode.value,
          colo_filter: sourceGroupColoFilter.value.trim(),
          colo_filter_mode: sourceGroupColoFilterMode.value,
          sources: ctx.sourcePayloads(),
        });
        appendLog("bridge.update_current_source_profile", result);
        if (!result.ok) {
          appendLog("source.profile_quiet_save.failed", result.message || L("更新输入组失败", "Failed to update source group"));
          return false;
        }
        if (ctx.currentProfileEpoch() !== requestEpoch) {
          return true;
        }
        const changedDuringSave = ctx.currentSourceSignature() !== submittedSignature;
        const latestColoFilter = sourceGroupColoFilter.value;
        const latestColoFilterMode = sourceGroupColoFilterMode.value;
        const hasProfileStore = Boolean(result.data?.source_profiles?.active_profile_id || (result.data?.source_profiles?.items?.length ?? 0) > 0);
        if (hasProfileStore) {
          ctx.applySourceProfileStore(result.data?.source_profiles);
        }
        if (changedDuringSave) {
          sourceGroupColoFilter.value = latestColoFilter;
          sourceGroupColoFilterMode.value = latestColoFilterMode;
        } else {
          const unpersistedDrafts = ctx.isUnpersistedEmptySource ? sources.value.filter((item) => ctx.isUnpersistedEmptySource?.(item)) : [];
          const nextSources = result.data?.sources?.length || ctx.sourcePayloads().length === 0 ? result.data?.sources : ctx.sourcePayloads();
          const hydrated = ctx.sourceDraftsFromProfileSources(nextSources || ctx.sourcePayloads());
          sources.value = [...hydrated, ...unpersistedDrafts.filter((draft) => !hydrated.some((item) => item.id === draft.id))];
          ctx.markSourceSaveBaselines?.();
          ctx.syncSavedSnapshotSignature?.();
        }
        ctx.setLastSavedSourceProfileSignature(ctx.currentSourceProfileSignature());
        return true;
      } catch (error) {
        appendLog("source.profile_quiet_save.failed", error instanceof Error ? error.message : String(error));
        return false;
      }
    });
  }

  return {
    updateActiveSourceProfile,
    updateActiveSourceProfileQuietly,
  };
}
