// 输入源名称域：默认名/自动识别名/手改名追踪与载荷命名。
import type { ComputedRef, Ref } from "vue";
import type { SourceKind } from "../lib/bridge";
import type { ToastTone } from "../lib/app/types";
import { L } from "../lib/i18n";
import { duplicateSourceUrlIssueText, sourceInputIssue } from "../lib/sources/groups";
import { detectSourceNameFromUrl, isDefaultSourceName } from "../lib/sources/names";
import type { SourceDraft } from "../lib/sources/types";
import type { ShowToastOptions } from "./useToasts";

export interface SourceNamingContext {
  sources: Ref<SourceDraft[]>;
  duplicateSourceIds: ComputedRef<Set<string>>;
  autoDetectSourceName: () => boolean;
  showToast: (message: string, tone?: ToastTone, options?: ShowToastOptions) => void;
}

export function createSourceNaming(ctx: SourceNamingContext) {
  const { sources, duplicateSourceIds, showToast } = ctx;
  const manualSourceNameIds = new Set<string>();
  const autoDetectedNames = new Map<string, string>();
  const defaultSourceNames = new Map<string, string>();
  const lastObservedSourceMeta = new Map<string, { kind: SourceKind; url: string }>();

  function registerSourceDraftMeta(id: string, kind: SourceKind, defaultName: string) {
    defaultSourceNames.set(id, defaultName);
    lastObservedSourceMeta.set(id, { kind, url: "" });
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
    return ctx.autoDetectSourceName() && source.kind === "url" && isDefaultSourceName(source.name) && Boolean(source.url.trim()) && sourceInputIssue({ kind: "url", content: "", path: "", url: source.url }) === "";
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

    if (!ctx.autoDetectSourceName() || manualSourceNameIds.has(sourceId)) {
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

  function pruneDeletedSourceNames(activeIds: Set<string>) {
    for (const trackedId of lastObservedSourceMeta.keys()) {
      if (!activeIds.has(trackedId)) {
        lastObservedSourceMeta.delete(trackedId);
        autoDetectedNames.delete(trackedId);
        defaultSourceNames.delete(trackedId);
        manualSourceNameIds.delete(trackedId);
      }
    }
  }

  return {
    registerSourceDraftMeta,
    syncSourceNameBaseline,
    markSourceNameEdited,
    detectedSourceName,
    shouldAutoFillSourceName,
    sourceNameForPayload,
    applyDetectedSourceName,
    syncDetectedSourceName,
    pruneDeletedSourceNames,
  };
}
