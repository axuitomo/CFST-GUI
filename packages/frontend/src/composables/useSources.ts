// 输入源域：sources/分组状态、预览、签名与保存基线。
// 从 App.vue 原样迁出；输入组档案签名经 deps 注入（useSourceProfiles 后接线）。
import { computed, reactive, ref, watch } from "vue";
import { consumeDroppedSources, previewSource, type ColoFilterMode, type SourceIPMode, type SourceKind, type SourcePreviewPayload } from "../lib/bridge";
import { duplicateSourceUrlIds, duplicateSourceUrlIssueText, sourceInputIssue, sourcePreviewKey, type SourceGroupIPMode } from "../lib/sources/groups";
import { L } from "../lib/i18n";
import { detectSourceNameFromUrl, isDefaultSourceName } from "../lib/sources/names";
import { asCount, asRecord, asString } from "../lib/app/valueCoerce";
import { buildConfigSnapshot as buildConfigSnapshotFrom, snapshotSignature } from "../lib/config/snapshotBuild";
import type { ShowToastOptions } from "./useToasts";
import type { ToastTone } from "../lib/app/types";
import type { SourceDraft } from "../lib/sources/types";

export type { SourceDraft };

export interface SourcePreviewState {
  action: string;
  entries: string[];
  invalidCount: number;
  portSummary: Record<string, unknown> | null;
  totalCount: number;
  updatedAt: string;
  warnings: string[];
}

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
  const manualSourceNameIds = new Set<string>();
  const autoDetectedNames = new Map<string, string>();
  const defaultSourceNames = new Map<string, string>();
  const lastObservedSourceMeta = new Map<string, { kind: SourceKind; url: string }>();
  let lastSavedSourceProfileSignature = "";
  let lastSavedSourceSignature = "";

  const duplicateSourceIds = computed(() => duplicateSourceUrlIds(sources.value));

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
        content: source.kind === "inline" ? source.content.trim() : "",
        enabled: source.enabled,
        id: source.id,
        ip_limit: -1,
        ip_mode: sourceGroupIPMode.value || source.ip_mode,
        kind: source.kind,
        last_fetched_at: source.last_fetched_at,
        last_fetched_count: source.last_fetched_count,
        name: sourceNameForPayload(source, index),
        path: source.kind === "file" ? source.path.trim() : "",
        status_text: source.status_text,
        url: source.kind === "url" ? source.url.trim() : "",
      })),
  );
  const preparedSources = computed(() => sourcePayloads.value.filter((source) => source.enabled && hasUsableSourceInput(source)));
  const noSources = computed(() => preparedSources.value.length === 0);

  function createSourceDraft(kind: SourceKind): SourceDraft {
    sourceSeed.value += 1;
    const defaultName = L("输入源 {n}", "Source {n}", { n: sourceSeed.value });
    const id = `source-${Date.now()}-${sourceSeed.value}`;
    defaultSourceNames.set(id, defaultName);
    lastObservedSourceMeta.set(id, { kind, url: "" });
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

  function applyDroppedSourcePaths(value: unknown) {
    const paths = Array.isArray(value) ? value.map((item) => asString(item)).filter((item) => item !== "") : [];
    let added = 0;
    for (const path of paths) {
      if (sources.value.some((source) => source.kind === "file" && source.path === path)) {
        continue;
      }
      const draft = createSourceDraft("file");
      draft.path = path;
      const fileName = path.split(/[\\/]/).pop() || "";
      if (fileName) {
        draft.name = fileName;
      }
      sources.value.push(draft);
      added += 1;
    }
    if (added > 0) {
      showToast(L("已把 {count} 个拖放文件加入输入源，保存配置后生效。", "Added {count} dropped file(s) to Sources; save config to apply.", { count: added }), "success");
    }
  }

  async function refreshDroppedSources() {
    try {
      const result = await consumeDroppedSources();
      appendLog("bridge.consume_dropped_sources", commandDiagnosticPayload(result));
      if (!result.ok) {
        return;
      }
      applyDroppedSourcePaths(asRecord(result.data).paths);
    } catch (error) {
      appendLog("bridge.consume_dropped_sources_failed", {
        message: error instanceof Error ? error.message : String(error),
      });
    }
  }

  function syncSourceNameBaseline(source: Pick<SourceDraft, "id" | "kind" | "name" | "url">, index: number) {
    if (lastObservedSourceMeta.has(source.id)) {
      return;
    }
    lastObservedSourceMeta.set(source.id, { kind: source.kind, url: source.url });
    const trimmedName = source.name.trim();
    if (isDefaultSourceName(trimmedName)) {
      defaultSourceNames.set(source.id, trimmedName || L("输入源 {n}", "Source {n}", { n: index + 1 }));
      return;
    }
    if (source.kind === "url") {
      const detected = detectSourceNameFromUrl(source.url);
      if (detected && trimmedName === detected) {
        autoDetectedNames.set(source.id, detected);
        return;
      }
    }
    manualSourceNameIds.add(source.id);
  }

  function markSourceNameEdited(sourceId: string) {
    const index = sources.value.findIndex((entry) => entry.id === sourceId);
    const source = index >= 0 ? sources.value[index] : null;
    if (!source) {
      return;
    }
    if (!lastObservedSourceMeta.has(sourceId)) {
      lastObservedSourceMeta.set(sourceId, { kind: source.kind, url: source.url });
    }
    const trimmed = source.name.trim();
    if (isDefaultSourceName(trimmed)) {
      manualSourceNameIds.delete(sourceId);
      autoDetectedNames.delete(sourceId);
      if (trimmed) {
        defaultSourceNames.set(sourceId, trimmed);
      } else if (!defaultSourceNames.has(sourceId)) {
        defaultSourceNames.set(sourceId, L("输入源 {n}", "Source {n}", { n: index + 1 }));
      }
      return;
    }
    manualSourceNameIds.add(sourceId);
    autoDetectedNames.delete(sourceId);
  }

  function detectedSourceName(source: Pick<SourceDraft, "kind" | "url">) {
    if (source.kind !== "url" || sourceInputIssue({ kind: "url", content: "", path: "", url: source.url }) !== "") {
      return "";
    }
    return detectSourceNameFromUrl(source.url);
  }

  function shouldAutoFillSourceName(source: Pick<SourceDraft, "kind" | "name" | "url">) {
    return deps.autoDetectSourceName() && source.kind === "url" && isDefaultSourceName(source.name) && Boolean(source.url.trim()) && sourceInputIssue({ kind: "url", content: "", path: "", url: source.url }) === "";
  }

  function sourceNameForPayload(source: SourceDraft, index: number) {
    if (shouldAutoFillSourceName(source)) {
      const detected = detectedSourceName(source);
      if (detected) {
        return detected;
      }
    }
    return source.name.trim() || L("输入源 {n}", "Source {n}", { n: index + 1 });
  }

  function applyDetectedSourceName(sourceId: string, options: { showDuplicateToast?: boolean } = {}) {
    const index = sources.value.findIndex((entry) => entry.id === sourceId);
    const source = index >= 0 ? sources.value[index] : null;
    if (!source) {
      return;
    }
    syncSourceNameBaseline(source, index);
    const prevMeta = lastObservedSourceMeta.get(sourceId);
    const urlOrKindChanged = prevMeta ? prevMeta.url !== source.url || prevMeta.kind !== source.kind : false;
    lastObservedSourceMeta.set(sourceId, { kind: source.kind, url: source.url });

    // 链接失焦即“添加/修改完成”的时刻：此刻提示重复，比等到保存被阻止更直接。
    if (options.showDuplicateToast !== false && duplicateSourceIds.value.has(sourceId)) {
      showToast(duplicateSourceUrlIssueText(), "error");
    }

    if (source.kind !== "url") {
      if (!manualSourceNameIds.has(sourceId) && autoDetectedNames.has(sourceId) && source.name.trim() === autoDetectedNames.get(sourceId)) {
        source.name = defaultSourceNames.get(sourceId) || L("输入源 {n}", "Source {n}", { n: index + 1 });
        autoDetectedNames.delete(sourceId);
      }
      return;
    }

    if (!deps.autoDetectSourceName() || manualSourceNameIds.has(sourceId)) {
      return;
    }

    const trimmedUrl = source.url.trim();
    if (!trimmedUrl) {
      if (autoDetectedNames.has(sourceId) && source.name.trim() === autoDetectedNames.get(sourceId)) {
        source.name = defaultSourceNames.get(sourceId) || L("输入源 {n}", "Source {n}", { n: index + 1 });
        autoDetectedNames.delete(sourceId);
      }
      return;
    }

    const detected = detectedSourceName(source);
    if (!detected) {
      return;
    }

    const trimmedName = source.name.trim();
    const matchesTrackedAuto = autoDetectedNames.get(sourceId) === trimmedName;
    const matchesPreviousUrl = Boolean(urlOrKindChanged && prevMeta?.url && detectSourceNameFromUrl(prevMeta.url) === trimmedName);
    if (!isDefaultSourceName(trimmedName) && !(urlOrKindChanged && (matchesTrackedAuto || matchesPreviousUrl))) {
      return;
    }

    source.name = detected;
    autoDetectedNames.set(sourceId, detected);
  }

  function syncDetectedSourceName(sourceId: string) {
    applyDetectedSourceName(sourceId, { showDuplicateToast: false });
  }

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

  function removeSource(sourceId: string): { wasPendingEmpty: boolean } {
    const index = sources.value.findIndex((item) => item.id === sourceId);
    if (index < 0) {
      return { wasPendingEmpty: false };
    }
    const removedSource = sources.value[index];
    const wasPendingEmpty = isUnpersistedEmptySource(removedSource);
    const removedPreview = sourcePreviewStates[sourceId];
    const removedError = sourcePreviewErrors[sourceId];
    const wasTrackedPending = pendingEmptySourceIds.value.has(sourceId);

    clearPendingEmptySource(sourceId);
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
          if (wasTrackedPending && !hasUsableSourceInput(removedSource)) {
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
            deps.onSourceMutated?.("restore_source");
          }
        },
      },
      durationMs: 4500,
    });
    return { wasPendingEmpty };
  }

  function applySourceStatuses(statusesValue: unknown) {
    if (!Array.isArray(statusesValue) || statusesValue.length === 0) {
      return;
    }

    const nextStatusMap = new Map(
      statusesValue
        .map((entry) => {
          const source = asRecord(entry);
          const sourceId = asString(source.id).trim();

          if (!sourceId) {
            return null;
          }

          return [
            sourceId,
            {
              last_fetched_at: asString(source.last_fetched_at || source.lastFetchedAt).trim(),
              last_fetched_count: Math.max(0, asCount(source.last_fetched_count || source.lastFetchedCount, 0)),
              status_text: asString(source.status_text || source.statusText).trim(),
            },
          ] as const;
        })
        .filter((entry): entry is readonly [string, { last_fetched_at: string; last_fetched_count: number; status_text: string }] => Boolean(entry)),
    );

    if (nextStatusMap.size === 0) {
      return;
    }

    sources.value = sources.value.map((source) => {
      const statusEntry = nextStatusMap.get(source.id);
      if (!statusEntry) {
        return source;
      }

      return {
        ...source,
        last_fetched_at: statusEntry.last_fetched_at,
        last_fetched_count: statusEntry.last_fetched_count,
        status_text: statusEntry.status_text,
      };
    });
  }

  function applySourcePreview(sourceId: string, dataValue: unknown, warnings: string[]) {
    const data = asRecord(dataValue);
    const summaryRecord = asRecord(data.summary);
    const entries = Array.isArray(data.preview_entries) ? data.preview_entries.map((entry) => asString(entry).trim()).filter(Boolean) : [];

    sourcePreviewStates[sourceId] = {
      action: asString(summaryRecord.action || L("预览", "Preview")),
      entries,
      invalidCount: asCount(summaryRecord.invalid_count, 0),
      portSummary: Object.keys(asRecord(data.port_summary)).length > 0 ? asRecord(data.port_summary) : null,
      totalCount: asCount(summaryRecord.total_count, entries.length),
      updatedAt: new Date().toISOString(),
      warnings,
    };
  }

  const SOURCE_PREVIEW_TIMEOUT_MS = 15_000;

  async function inspectSource(sourceId: string) {
    if (sourceRequestStates[sourceId]) return;
    applyDetectedSourceName(sourceId);
    const sourceIndex = sources.value.findIndex((entry) => entry.id === sourceId);
    const source = sources.value[sourceIndex];
    if (!source) return;
    const issue = sourceInputIssue(source) || (duplicateSourceIds.value.has(sourceId) ? duplicateSourceUrlIssueText() : "");
    if (issue) {
      sourcePreviewErrors[sourceId] = issue;
      return;
    }
    const inputKey = sourcePreviewKey(source, sourceGroupColoFilter.value, sourceGroupColoFilterMode.value);
    const isCurrent = () => {
      const current = sources.value.find((entry) => entry.id === sourceId);
      return current && sourcePreviewKey(current, sourceGroupColoFilter.value, sourceGroupColoFilterMode.value) === inputKey;
    };
    sourceRequestStates[sourceId] = "preview";
    delete sourcePreviewErrors[sourceId];
    let timeoutId: ReturnType<typeof setTimeout> | undefined;
    try {
      const payloadSource = sourcePayloads.value[sources.value.slice(0, sourceIndex).filter((item) => !isUnpersistedEmptySource(item)).length] || {
        ...source,
        colo_filter: sourceGroupColoFilterMode.value ? sourceGroupColoFilter.value.trim() : source.colo_filter.trim(),
        colo_filter_mode: sourceGroupColoFilterMode.value || source.colo_filter_mode,
        content: source.kind === "inline" ? source.content.trim() : "",
        ip_mode: sourceGroupIPMode.value || source.ip_mode,
        name: sourceNameForPayload(source, sourceIndex),
        path: source.kind === "file" ? source.path.trim() : "",
        url: source.kind === "url" ? source.url.trim() : "",
      };
      const result = await Promise.race([
        previewSource({
          config: buildConfigSnapshot(),
          preview_limit: 16,
          source: {
            ...payloadSource,
            content: source.kind === "inline" ? source.content.trim() : "",
            name: sourceNameForPayload(source, sourceIndex),
            path: source.kind === "file" ? source.path.trim() : "",
            url: source.kind === "url" ? source.url.trim() : "",
          },
        }),
        new Promise<never>((_, reject) => {
          timeoutId = setTimeout(() => reject(new Error(L("输入源检查与预览超时（15 秒），请稍后重试。", "Source preview timed out after 15s. Please try again."))), SOURCE_PREVIEW_TIMEOUT_MS);
        }),
      ]);
      appendLog("bridge.source_preview", result);
      if (!isCurrent()) return;
      if (!result.ok) {
        sourcePreviewErrors[sourceId] = result.message || L("读取来源失败。", "Failed to load source.");
        return;
      }
      applySourcePreview(sourceId, asRecord(result.data as SourcePreviewPayload | null), result.warnings || []);
    } catch (error) {
      if (isCurrent()) sourcePreviewErrors[sourceId] = error instanceof Error ? error.message : L("读取来源失败。", "Failed to load source.");
    } finally {
      if (timeoutId !== undefined) {
        clearTimeout(timeoutId);
      }
      delete sourceRequestStates[sourceId];
    }
  }

  function currentSourceSignature() {
    return snapshotSignature({ ip_mode: sourceGroupIPMode.value, colo_filter: sourceGroupColoFilter.value.trim(), colo_filter_mode: sourceGroupColoFilterMode.value, sources: sourcePayloads.value.map((source) => ({ ...source, status_text: source.status_text.trim() })) });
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

  function stripSourceStatusFieldsFromSignature(signature: string) {
    try {
      const parsed = JSON.parse(signature) as { sources?: Array<Record<string, unknown>> };
      if (!Array.isArray(parsed.sources)) return signature;
      return JSON.stringify({
        ...parsed,
        sources: parsed.sources.map(({ last_fetched_at: _lastFetchedAt, last_fetched_count: _lastFetchedCount, status_text: _statusText, ...rest }) => rest),
      });
    } catch {
      return signature;
    }
  }

  function sourcePageHasUnsavedChanges() {
    const currentContentSignature = stripSourceStatusFieldsFromSignature(currentSourceSignature());
    return currentContentSignature !== stripSourceStatusFieldsFromSignature(lastSavedSourceSignature) || currentSourceProfileSignature() !== lastSavedSourceProfileSignature || currentContentSignature !== stripSourceStatusFieldsFromSignature(activeSourceProfileSourceSignature());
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
      for (const trackedId of lastObservedSourceMeta.keys()) {
        if (!activeIds.has(trackedId)) {
          lastObservedSourceMeta.delete(trackedId);
          autoDetectedNames.delete(trackedId);
          defaultSourceNames.delete(trackedId);
          manualSourceNameIds.delete(trackedId);
        }
      }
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
