// 输入源预览与状态回填：状态映射、预览结果与按需检查。
import type { ComputedRef, Ref } from "vue";
import { previewSource, type ColoFilterMode, type SourceConfig, type SourcePreviewPayload } from "../lib/bridge";
import { duplicateSourceUrlIssueText, sourceInputIssue, sourcePreviewKey, type SourceGroupIPMode } from "../lib/sources/groups";
import type { SourceDraft } from "../lib/sources/types";
import { L } from "../lib/i18n";
import { asCount, asRecord, asString } from "../lib/app/valueCoerce";
import type { buildConfigSnapshot as buildConfigSnapshotFrom } from "../lib/config/snapshotBuild";

export interface SourcePreviewState {
  action: string;
  entries: string[];
  invalidCount: number;
  portSummary: Record<string, unknown> | null;
  totalCount: number;
  updatedAt: string;
  warnings: string[];
}

export interface SourcePreviewContext {
  sources: Ref<SourceDraft[]>;
  sourcePreviewStates: Record<string, SourcePreviewState>;
  sourcePreviewErrors: Record<string, string>;
  sourceRequestStates: Record<string, string>;
  sourceGroupIPMode: Ref<SourceGroupIPMode>;
  sourceGroupColoFilter: Ref<string>;
  sourceGroupColoFilterMode: Ref<ColoFilterMode | "">;
  sourcePayloads: ComputedRef<SourceConfig[]>;
  duplicateSourceIds: ComputedRef<Set<string>>;
  isUnpersistedEmptySource: (source: SourceDraft) => boolean;
  applyDetectedSourceName: (sourceId: string, options?: { showDuplicateToast?: boolean }) => void;
  sourceNameForPayload: (source: SourceDraft, index: number) => string;
  buildConfigSnapshot: () => ReturnType<typeof buildConfigSnapshotFrom>;
  appendLog: (event: string, payload: unknown) => void;
}

export function createSourcePreviewController(ctx: SourcePreviewContext) {
  const { sources, sourcePreviewStates, sourcePreviewErrors, sourceRequestStates, sourceGroupIPMode, sourceGroupColoFilter, sourceGroupColoFilterMode, sourcePayloads, duplicateSourceIds, appendLog } = ctx;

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
    ctx.applyDetectedSourceName(sourceId);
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
      const payloadSource = sourcePayloads.value[sources.value.slice(0, sourceIndex).filter((item) => !ctx.isUnpersistedEmptySource(item)).length] || {
        ...source,
        colo_filter: sourceGroupColoFilterMode.value ? sourceGroupColoFilter.value.trim() : source.colo_filter.trim(),
        colo_filter_mode: sourceGroupColoFilterMode.value || source.colo_filter_mode,
        content: source.content.trim(),
        ip_mode: sourceGroupIPMode.value || source.ip_mode,
        name: ctx.sourceNameForPayload(source, sourceIndex),
        path: source.path.trim(),
        url: source.url.trim(),
      };
      const result = await Promise.race([
        previewSource({
          config: ctx.buildConfigSnapshot(),
          preview_limit: 16,
          source: { ...payloadSource, content: source.content.trim(), name: ctx.sourceNameForPayload(source, sourceIndex), path: source.path.trim(), url: source.url.trim() },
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

  return {
    applySourceStatuses,
    applySourcePreview,
    inspectSource,
  };
}
