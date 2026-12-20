// 输入源删除与撤销恢复。
import type { Ref } from "vue";
import type { SourceDraft } from "../lib/sources/types";
import { L } from "../lib/i18n";
import type { ToastTone } from "../lib/app/types";
import type { ShowToastOptions } from "./useToasts";
import type { SourcePreviewState } from "./useSourcePreview";

export interface SourceRemovalContext {
  sources: Ref<SourceDraft[]>;
  sourcePreviewStates: Record<string, SourcePreviewState>;
  sourcePreviewErrors: Record<string, string>;
  sourceRequestStates: Record<string, string>;
  pendingEmptySourceIds: Ref<Set<string>>;
  isUnpersistedEmptySource: (source: Pick<SourceDraft, "id" | "content" | "kind" | "path" | "url">) => boolean;
  hasUsableSourceInput: (source: Pick<SourceDraft, "content" | "kind" | "path" | "url">) => boolean;
  clearPendingEmptySource: (sourceId: string) => void;
  showToast: (message: string, tone?: ToastTone, options?: ShowToastOptions) => void;
  onSourceMutated?: (reason: string) => void;
}

export function createSourceRemoval(ctx: SourceRemovalContext) {
  const { sources, sourcePreviewStates, sourcePreviewErrors, sourceRequestStates, pendingEmptySourceIds, showToast } = ctx;

  function removeSource(sourceId: string): { wasPendingEmpty: boolean } {
    const index = sources.value.findIndex((item) => item.id === sourceId);
    if (index < 0) {
      return { wasPendingEmpty: false };
    }
    const removedSource = sources.value[index];
    const wasPendingEmpty = ctx.isUnpersistedEmptySource(removedSource);
    const removedPreview = sourcePreviewStates[sourceId];
    const removedError = sourcePreviewErrors[sourceId];
    const wasTrackedPending = pendingEmptySourceIds.value.has(sourceId);

    ctx.clearPendingEmptySource(sourceId);
    sources.value = sources.value.filter((source) => source.id !== sourceId);
    delete sourcePreviewStates[sourceId];
    delete sourceRequestStates[sourceId];
    delete sourcePreviewErrors[sourceId];

    showToast(L("已删除“{name}”", 'Removed "{name}"', { name: removedSource.name || L("未命名输入源", "Untitled source") }), "info", {
      action: {
        label: L("撤销", "Undo"),
        onClick: () => {
          if (sources.value.some((item) => item.id === removedSource.id)) {
            return;
          }
          const nextSources = [...sources.value];
          const insertAt = Math.min(Math.max(0, index), nextSources.length);
          nextSources.splice(insertAt, 0, removedSource);
          sources.value = nextSources;
          if (wasTrackedPending && !ctx.hasUsableSourceInput(removedSource)) {
            const nextPending = new Set(pendingEmptySourceIds.value);
            nextPending.add(removedSource.id);
            pendingEmptySourceIds.value = nextPending;
          }
          if (removedPreview) {
            sourcePreviewStates[removedSource.id] = removedPreview;
          }
          if (removedError) {
            sourcePreviewErrors[removedSource.id] = removedError;
          }
          if (!wasPendingEmpty) {
            ctx.onSourceMutated?.("restore_source");
          }
        },
      },
      durationMs: 4500,
    });
    return { wasPendingEmpty };
  }

  return {
    removeSource,
  };
}
