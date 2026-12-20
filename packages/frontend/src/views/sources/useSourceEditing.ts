import { ref } from "vue";
import { isComposingInputEvent } from "../../lib/app/ime";
import { currentLocale, L } from "../../lib/i18n";
import { sourceUrlCdnSwitch } from "../../lib/sources/urls";
import type { SourceEntry } from "./types";

type SourceEditingEmit = {
  (event: "auto-save-pending"): void;
  (event: "detect-source-name", sourceId: string): void;
  (event: "source-name-input", sourceId: string): void;
  (event: "sync-source-name", sourceId: string): void;
};

export function useSourceEditing(props: { pendingEmptySourceIds?: Set<string>; sources: SourceEntry[] }, emit: SourceEditingEmit) {
  const touchedSourceIds = ref(new Set<string>());
  const inlineSummaryCache = new Map<string, { content: string; locale: string; summary: string }>();

  function summarizeInlineContent(sourceId: string, content: string) {
    const locale = currentLocale.value;
    const cached = inlineSummaryCache.get(sourceId);
    if (cached && cached.content === content && cached.locale === locale) {
      return cached.summary;
    }
    let nonEmptyLines = 0;
    let firstLine = "";
    let pos = 0;
    const len = content.length;
    while (pos < len) {
      let nextBreak = content.indexOf("\n", pos);
      if (nextBreak < 0) {
        nextBreak = len;
      }
      const line = content.slice(pos, nextBreak).trim();
      if (line) {
        if (nonEmptyLines === 0) {
          firstLine = line;
        }
        nonEmptyLines += 1;
      }
      pos = nextBreak + 1;
    }
    const summary = nonEmptyLines === 0 ? L("未填写手动输入", "No inline entries") : L("{count} 行：{first}", "{count} lines: {first}", { count: nonEmptyLines, first: firstLine });
    inlineSummaryCache.set(sourceId, { content, locale, summary });
    return summary;
  }

  function sourceTargetSummary(source: SourceEntry) {
    if (source.kind === "inline") {
      return summarizeInlineContent(source.id, source.content);
    }
    if (source.kind === "file") {
      return source.path.trim() || L("未选择文件", "No file selected");
    }
    return source.url.trim() ? "" : L("未填写 URL", "No URL entered");
  }

  function isSourceUntouchedEmpty(source: SourceEntry) {
    const hasPendingFlag = props.pendingEmptySourceIds?.has(source.id) ?? false;
    if (!hasPendingFlag || touchedSourceIds.value.has(source.id)) {
      return false;
    }
    if (source.kind === "inline") return !source.content.trim();
    if (source.kind === "file") return !source.path.trim();
    return !source.url.trim();
  }

  function markSourceTouched(sourceId: string) {
    if (touchedSourceIds.value.has(sourceId)) {
      return;
    }
    const next = new Set(touchedSourceIds.value);
    next.add(sourceId);
    touchedSourceIds.value = next;
  }

  function handleSourceTextInput(source: SourceEntry, event?: Event) {
    if (event && isComposingInputEvent(event)) return;
    const hasText = source.kind === "inline" ? Boolean(source.content.trim()) : source.kind === "file" ? Boolean(source.path.trim()) : Boolean(source.url.trim());
    if (hasText) {
      markSourceTouched(source.id);
    }
    if (source.kind === "url") {
      emit("sync-source-name", source.id);
    }
    if (hasText || !(props.pendingEmptySourceIds?.has(source.id) ?? false)) {
      emit("auto-save-pending");
    }
  }

  function handleSourceNameInput(source: SourceEntry, event?: Event) {
    if (event && isComposingInputEvent(event)) return;
    emit("source-name-input", source.id);
    emit("auto-save-pending");
  }

  function handleSourceNameBlur(source: SourceEntry) {
    if (source.kind === "url" && !source.name.trim()) {
      emit("sync-source-name", source.id);
    }
  }

  function handleSourceKindChange(source: SourceEntry) {
    emit("sync-source-name", source.id);
    emit("auto-save-pending");
  }

  function handleSourceFieldBlur(source: SourceEntry) {
    markSourceTouched(source.id);
    if (source.kind === "url") {
      const trimmed = source.url.trim();
      if (trimmed !== source.url) {
        source.url = trimmed;
      }
      emit("detect-source-name", source.id);
    }
  }

  function sourceCdnSwitch(source: SourceEntry) {
    if (source.kind !== "url") {
      return null;
    }
    return sourceUrlCdnSwitch(source.url);
  }

  function toggleSourceCdn(source: SourceEntry) {
    const next = sourceCdnSwitch(source);
    if (!next) {
      return;
    }
    markSourceTouched(source.id);
    source.url = next.nextUrl;
    emit("detect-source-name", source.id);
    emit("auto-save-pending");
  }

  function toggleSourceEnabled(source: SourceEntry) {
    source.enabled = !source.enabled;
    emit("auto-save-pending");
  }

  function handleSectionFocusOut(event: FocusEvent) {
    const target = event.target;
    if (!(target instanceof HTMLInputElement || target instanceof HTMLTextAreaElement || target instanceof HTMLSelectElement)) {
      return;
    }
    const cardEl = target.closest<HTMLElement>("[data-source-id]");
    const sourceId = cardEl?.dataset.sourceId;
    if (sourceId) {
      const source = props.sources.find((item) => item.id === sourceId);
      if (source && isSourceUntouchedEmpty(source)) {
        return;
      }
    }
    emit("auto-save-pending");
  }

  function pruneInlineSummaryCache(knownIds: Set<string>) {
    for (const cachedId of inlineSummaryCache.keys()) {
      if (!knownIds.has(cachedId)) {
        inlineSummaryCache.delete(cachedId);
      }
    }
  }

  return {
    handleSectionFocusOut,
    handleSourceFieldBlur,
    handleSourceKindChange,
    handleSourceNameBlur,
    handleSourceNameInput,
    handleSourceTextInput,
    isSourceUntouchedEmpty,
    markSourceTouched,
    pruneInlineSummaryCache,
    sourceCdnSwitch,
    sourceTargetSummary,
    toggleSourceCdn,
    toggleSourceEnabled,
    touchedSourceIds,
  };
}
