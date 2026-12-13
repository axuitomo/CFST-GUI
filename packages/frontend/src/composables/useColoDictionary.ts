// COLO 词典域（重构计划 §4.2）：从 App.vue 原样迁出。
import { ref } from "vue";
import { loadColoDictionaryStatus, processColoDictionary, updateColoDictionary, type ColoDictionaryStatus, type TaskTone } from "../lib/bridge";
import type { ToastTone } from "../lib/app/types";
import { L } from "../lib/i18n";
export interface UseColoDictionaryDeps {
  appendLog: (event: string, payload: unknown) => void;
  showToast: (message: string, tone?: ToastTone) => void;
  setStatus: (next: { title: string; detail: string; tone: TaskTone }) => void;
}
export function useColoDictionary(deps: UseColoDictionaryDeps) {
  const { appendLog, showToast, setStatus } = deps;
  const coloDictionaryStatus = ref<ColoDictionaryStatus | null>(null);

  const coloDictionaryProcessing = ref(false);

  const coloDictionaryUpdating = ref(false);

  async function refreshColoDictionaryStatus() {
    try {
      const result = await loadColoDictionaryStatus();
      appendLog("bridge.load_colo_dictionary_status", result);
      if (!result.ok) {
        showToast(result.message || L("读取 COLO 词典状态失败", "Failed to load COLO dictionary status"), "error");
        return;
      }
      coloDictionaryStatus.value = result.data || null;
    } catch (error) {
      showToast(error instanceof Error ? error.message : L("读取 COLO 词典状态失败", "Failed to load COLO dictionary status"), "error");
    }
  }

  async function refreshColoDictionary() {
    coloDictionaryUpdating.value = true;
    try {
      const result = await updateColoDictionary({});
      appendLog("bridge.update_colo_dictionary", result);
      if (!result.ok) {
        setStatus({
          detail: result.message || L("拉取 COLO 原始词典失败。", "Failed to fetch raw COLO dictionary."),
          title: L("词典拉取失败", "Dictionary Fetch Failed"),
          tone: "failed",
        });
        showToast(L("拉取 COLO 原始词典失败", "Failed to fetch raw COLO dictionary"), "error");
        return;
      }
      coloDictionaryStatus.value = result.data || null;
      setStatus({
        detail: result.message || L("COLO 原始词典已拉取，可继续本地处理。", "Raw COLO dictionary fetched; ready for local processing."),
        title: L("COLO 原始词典已拉取", "Raw COLO Dictionary Fetched"),
        tone: "idle",
      });
      showToast(L("COLO 原始词典已拉取", "Raw COLO dictionary fetched"), "success");
    } catch (error) {
      showToast(error instanceof Error ? error.message : L("拉取 COLO 原始词典失败", "Failed to fetch raw COLO dictionary"), "error");
    } finally {
      coloDictionaryUpdating.value = false;
    }
  }

  async function processLocalColoDictionary() {
    coloDictionaryProcessing.value = true;
    try {
      const result = await processColoDictionary({});
      appendLog("bridge.process_colo_dictionary", result);
      if (!result.ok) {
        setStatus({
          detail: result.message || L("处理 COLO 词典失败。", "Failed to process COLO dictionary."),
          title: L("词典处理失败", "Dictionary Processing Failed"),
          tone: "failed",
        });
        showToast(L("处理 COLO 词典失败", "Failed to process COLO dictionary"), "error");
        return;
      }
      coloDictionaryStatus.value = result.data || null;
      setStatus({
        detail: result.message || L("COLO 词典已本地处理。", "COLO dictionary processed locally."),
        title: L("COLO 词典已处理", "COLO Dictionary Processed"),
        tone: "idle",
      });
      showToast(L("COLO 词典已处理", "COLO dictionary processed"), "success");
    } catch (error) {
      showToast(error instanceof Error ? error.message : L("处理 COLO 词典失败", "Failed to process COLO dictionary"), "error");
    } finally {
      coloDictionaryProcessing.value = false;
    }
  }

  return { coloDictionaryStatus, coloDictionaryProcessing, coloDictionaryUpdating, refreshColoDictionaryStatus, refreshColoDictionary, processLocalColoDictionary };
}
