// 输入源域（重构计划 §4.2）：sources/分组状态、预览、签名与保存基线。
// 从 App.vue 原样迁出；输入组档案签名经 deps 注入（useSourceProfiles 后接线）。
import { computed, reactive, ref, watch } from "vue";
import type { ColoFilterMode, SourceIPMode, SourceKind } from "../lib/bridge";
import { duplicateSourceUrlIds, sourcePreviewKey, type SourceGroupIPMode } from "../lib/sources/groups";
import { L } from "../lib/i18n";
import { snapshotSignature } from "../lib/config/snapshotBuild";
import type { buildConfigSnapshot as buildConfigSnapshotFrom } from "../lib/config/snapshotBuild";
import type { ShowToastOptions } from "./useToasts";
import type { ToastTone } from "../lib/app/types";
import type { SourceDraft } from "../lib/sources/types";
import { createSourceNaming } from "./useSourceNaming";
import { createSourcePreviewController } from "./useSourcePreview";
import { createSourceDropImport } from "./sourceDropImport";
import { createSourceRemoval } from "./sourceRemoval";
import type { SourcePreviewState } from "./useSourcePreview";

export type { SourceDraft };
export type { SourcePreviewState } from "./useSourcePreview";

export interface SourcesDeps {
  appendLog: (event: string, payload: unknown) => void;
  showToast: (message: string, tone?: ToastTone, options?: ShowToastOptions) => void;
  autoDetectSourceName: () => boolean;
  buildConfigSnapshot: () => ReturnType<typeof buildConfigSnapshotFrom>;
  commandDiagnosticPayload: (result: { code?: string; data?: unknown; message?: string; warnings?: string[] }) => unknown;
  currentSourceProfileSignature: () => string;
  activeSourceProfileSourceSignature: () => string;
  onSourceMutated?: (reason: string) => void;
}

export function useSources(deps: SourcesDeps) {
  const { appendLog, showToast, buildConfigSnapshot, commandDiagnosticPayload, currentSourceProfileSignature, activeSourceProfileSourceSignature } = deps;
  const sourceSeed = ref(0);
  const sourcePreviewStates = reactive<Record<string, SourcePreviewState>>({});
  const sourcePreviewErrors = reactive<Record<string, string>>({});
  const sourceRequestStates = reactive<Record<string, string>>({});
  const sourceGroupIPMode = ref<SourceGroupIPMode>("traverse");
  const sourceGroupColoFilter = ref("");
  const sourceGroupColoFilterMode = ref<ColoFilterMode | "">("allow");
  const sources = ref<SourceDraft[]>([]);
  const pendingEmptySourceIds = ref(new Set<string>());
  let lastSavedSourceProfileSignature = "";
  let lastSavedSourceSignature = "";

  const duplicateSourceIds = computed(() => duplicateSourceUrlIds(sources.value));

  const sourceNaming = createSourceNaming({
    autoDetectSourceName: () => deps.autoDetectSourceName(),
    duplicateSourceIds,
    showToast,
    sources,
  });
  const { applyDetectedSourceName, markSourceNameEdited, pruneDeletedSourceNames, registerSourceDraftMeta, sourceNameForPayload, syncDetectedSourceName, syncSourceNameBaseline } = sourceNaming;

  function isPendingEmptySource(sourceId: string) {
    return pendingEmptySourceIds.value.has(sourceId);
  }

  function isUnpersistedEmptySource(source: Pick<SourceDraft, "id" | "content" | "kind" | "path" | "url">) {
    return pendingEmptySourceIds.value.has(source.id) && !hasUsableSourceInput(source);
  }

  function clearPendingEmptySource(sourceId: string) {
    if (!pendingEmptySourceIds.value.has(sourceId)) {
      return;
    }
    const next = new Set(pendingEmptySourceIds.value);
    next.delete(sourceId);
    pendingEmptySourceIds.value = next;
  }

  function clearAllPendingEmptySources() {
    if (pendingEmptySourceIds.value.size > 0) {
      pendingEmptySourceIds.value = new Set();
    }
  }

  const sourcePayloads = computed(() =>
    sources.value
      .filter((source) => !isUnpersistedEmptySource(source))
      .map((source, index) => ({
        colo_filter: sourceGroupColoFilterMode.value ? sourceGroupColoFilter.value.trim() : source.colo_filter.trim(),
        colo_filter_mode: sourceGroupColoFilterMode.value || source.colo_filter_mode,
        content: source.content.trim(),
        enabled: source.enabled,
        id: source.id,
        ip_limit: -1,
        ip_mode: sourceGroupIPMode.value || source.ip_mode,
        kind: source.kind,
        last_fetched_at: source.last_fetched_at,
        last_fetched_count: source.last_fetched_count,
        name: sourceNameForPayload(source, index),
        path: source.path.trim(),
        status_text: source.status_text,
        url: source.url.trim(),
      })),
  );
  const preparedSources = computed(() => sourcePayloads.value.filter((source) => source.enabled && hasUsableSourceInput(source)));
  const noSources = computed(() => preparedSources.value.length === 0);

  const sourcePreview = createSourcePreviewController({
    appendLog,
    applyDetectedSourceName,
    buildConfigSnapshot,
    duplicateSourceIds,
    isUnpersistedEmptySource,
    sourceGroupColoFilter,
    sourceGroupColoFilterMode,
    sourceGroupIPMode,
    sourceNameForPayload,
    sourcePayloads,
    sourcePreviewErrors,
    sourcePreviewStates,
    sourceRequestStates,
    sources,
  });
  const { applySourcePreview, applySourceStatuses, inspectSource } = sourcePreview;

  function createSourceDraft(kind: SourceKind): SourceDraft {
    sourceSeed.value += 1;
    const defaultName = L("输入源 {n}", "Source {n}", { n: sourceSeed.value });
    const id = `source-${Date.now()}-${sourceSeed.value}`;
    registerSourceDraftMeta(id, kind, defaultName);
    return {
      content: "",
      colo_filter: "",
      colo_filter_mode: "allow",
      enabled: true,
      id,
      ip_limit: -1,
      ip_mode: sourceGroupIPMode.value || "traverse",
      kind,
      last_fetched_at: "",
      last_fetched_count: 0,
      name: defaultName,
      path: "",
      status_text: "",
      url: "",
    };
  }

  const { applyDroppedSourcePaths, refreshDroppedSources } = createSourceDropImport({
    appendLog,
    commandDiagnosticPayload,
    createSourceDraft,
    showToast,
    sources,
  });

  function hasUsableSourceInput(source: Pick<SourceDraft, "content" | "kind" | "path" | "url">) {
    if (source.kind === "inline") {
      return Boolean(source.content.trim());
    }

    if (source.kind === "file") {
      return Boolean(source.path.trim());
    }

    return Boolean(source.url.trim());
  }

  function addSource(kind: SourceKind) {
    const draft = createSourceDraft(kind);
    const nextPending = new Set(pendingEmptySourceIds.value);
    nextPending.add(draft.id);
    pendingEmptySourceIds.value = nextPending;
    sources.value.push(draft);
  }

  function setSourceGroupIPMode(mode: SourceIPMode) {
    sourceGroupIPMode.value = mode;
    for (const source of sources.value) source.ip_mode = mode;
  }

  function setSourceGroupColoFilter(filter: string) {
    sourceGroupColoFilter.value = filter;
  }

  function setSourceGroupColoFilterMode(mode: ColoFilterMode) {
    sourceGroupColoFilterMode.value = mode;
  }

  const { removeSource } = createSourceRemoval({
    clearPendingEmptySource,
    hasUsableSourceInput,
    isUnpersistedEmptySource,
    onSourceMutated: deps.onSourceMutated,
    pendingEmptySourceIds,
    showToast,
    sourcePreviewErrors,
    sourcePreviewStates,
    sourceRequestStates,
    sources,
  });

  function currentSourceSignature() {
    return snapshotSignature({ ip_mode: sourceGroupIPMode.value, colo_filter: sourceGroupColoFilter.value, colo_filter_mode: sourceGroupColoFilterMode.value, sources: sourcePayloads.value.map((source) => ({ ...source, status_text: source.status_text.trim() })) });
  }

  function markSourceSaveBaselines() {
    for (const source of sources.value) {
      if (hasUsableSourceInput(source)) {
        clearPendingEmptySource(source.id);
      }
    }
    lastSavedSourceSignature = currentSourceSignature();
    lastSavedSourceProfileSignature = currentSourceProfileSignature();
  }

  function sourcePageHasUnsavedChanges() {
    return currentSourceSignature() !== lastSavedSourceSignature || currentSourceProfileSignature() !== lastSavedSourceProfileSignature || currentSourceSignature() !== activeSourceProfileSourceSignature();
  }

  watch(
    () => sources.value.map((source) => [source.id, hasUsableSourceInput(source)] as const),
    (entries) => {
      const activeIds = new Set<string>();
      entries.forEach(([id, usable], index) => {
        activeIds.add(id);
        const source = sources.value[index];
        if (source) {
          syncSourceNameBaseline(source, index);
        }
        if (usable && pendingEmptySourceIds.value.has(id)) {
          clearPendingEmptySource(id);
        }
      });
      pruneDeletedSourceNames(activeIds);
    },
    { flush: "sync", immediate: true },
  );

  watch(
    () => sources.value.map((source) => [source.id, sourcePreviewKey(source, sourceGroupColoFilter.value, sourceGroupColoFilterMode.value)] as const),
    (current, previous) => {
      const previousKeys = new Map(previous);
      const currentKeys = new Map(current);
      for (const [id, key] of previousKeys) {
        if (currentKeys.get(id) !== key) {
          delete sourcePreviewStates[id];
          delete sourcePreviewErrors[id];
        }
      }
    },
  );

  return {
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
    isPendingEmptySource,
    isUnpersistedEmptySource,
    clearAllPendingEmptySources,
    addSource,
    setSourceGroupIPMode,
    setSourceGroupColoFilter,
    setSourceGroupColoFilterMode,
    removeSource,
    applyDroppedSourcePaths,
    refreshDroppedSources,
    applyDetectedSourceName,
    syncDetectedSourceName,
    markSourceNameEdited,
    applySourceStatuses,
    applySourcePreview,
    inspectSource,
    currentSourceSignature,
    markSourceSaveBaselines,
    sourcePageHasUnsavedChanges,
    lastSavedSourceSignature: () => lastSavedSourceSignature,
    lastSavedSourceProfileSignature: () => lastSavedSourceProfileSignature,
    setLastSavedSourceProfileSignature: (signature: string) => {
      lastSavedSourceProfileSignature = signature;
    },
  };
}
