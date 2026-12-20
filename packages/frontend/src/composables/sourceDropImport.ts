// 输入源拖放文件导入：把拖放路径转成 file 输入源草稿。
import type { Ref } from "vue";
import { consumeDroppedSources, type SourceKind } from "../lib/bridge";
import type { SourceDraft } from "../lib/sources/types";
import { asRecord, asString } from "../lib/app/valueCoerce";
import { L } from "../lib/i18n";
import type { ToastTone } from "../lib/app/types";
import type { ShowToastOptions } from "./useToasts";

export interface SourceDropImportContext {
  sources: Ref<SourceDraft[]>;
  createSourceDraft: (kind: SourceKind) => SourceDraft;
  showToast: (message: string, tone?: ToastTone, options?: ShowToastOptions) => void;
  appendLog: (event: string, payload: unknown) => void;
  commandDiagnosticPayload: (result: { code?: string; data?: unknown; message?: string; warnings?: string[] }) => unknown;
}

export function createSourceDropImport(ctx: SourceDropImportContext) {
  function applyDroppedSourcePaths(value: unknown) {
    const paths = Array.isArray(value) ? value.map((item) => asString(item)).filter((item) => item !== "") : [];
    let added = 0;
    for (const path of paths) {
      if (ctx.sources.value.some((source) => source.kind === "file" && source.path === path)) {
        continue;
      }
      const draft = ctx.createSourceDraft("file");
      draft.path = path;
      const fileName = path.split(/[\\/]/).pop() || "";
      if (fileName) {
        draft.name = fileName;
      }
      ctx.sources.value.push(draft);
      added += 1;
    }
    if (added > 0) {
      ctx.showToast(L("已把 {count} 个拖放文件加入输入源，保存配置后生效。", "Added {count} dropped file(s) to Sources; save config to apply.", { count: added }), "success");
    }
  }

  async function refreshDroppedSources() {
    try {
      const result = await consumeDroppedSources();
      ctx.appendLog("bridge.consume_dropped_sources", ctx.commandDiagnosticPayload(result));
      if (!result.ok) {
        return;
      }
      applyDroppedSourcePaths(asRecord(result.data).paths);
    } catch (error) {
      ctx.appendLog("bridge.consume_dropped_sources_failed", {
        message: error instanceof Error ? error.message : String(error),
      });
    }
  }

  return {
    applyDroppedSourcePaths,
    refreshDroppedSources,
  };
}
