// 桌面定时任务域：从 App.vue 原样迁出。
import { ref } from "vue";
import { loadSchedulerStatus, runScheduler, type SchedulerStatus } from "../lib/bridge";
import { schedulerDailyTimesFromText } from "../lib/app/valueCoerce";
import { L } from "../lib/i18n";
import type { SettingsForm } from "../lib/config/settingsForm";
import type { ToastTone } from "../lib/app/types";
import type { PersistConfigOptions } from "./useConfigPersistence";
export interface UseSchedulerDeps {
  settings: SettingsForm;
  appendLog: (event: string, payload: unknown) => void;
  showToast: (message: string, tone?: ToastTone) => void;
  pushActivity: (title: string, detail: string) => void;
  flushDraftSave: () => Promise<void>;
  persistCurrentConfig: (options?: PersistConfigOptions) => Promise<boolean>;
  onTaskAccepted?: (taskId: string) => void;
}
export function useScheduler(deps: UseSchedulerDeps) {
  const { settings, appendLog, showToast, pushActivity, flushDraftSave, persistCurrentConfig } = deps;
  const schedulerStatus = ref<SchedulerStatus | null>(null);
  const runningCanaryLevel = ref<string | null>(null);
  let schedulerStatusRequestSeq = 0;

  async function refreshSchedulerStatus() {
    const requestSeq = ++schedulerStatusRequestSeq;
    try {
      const result = await loadSchedulerStatus();
      appendLog("bridge.load_scheduler_status", result);
      if (requestSeq !== schedulerStatusRequestSeq) {
        return;
      }
      if (!result.ok) {
        schedulerStatus.value = null;
        if (result.code !== "SCHEDULER_UNSUPPORTED") {
          pushActivity(L("读取定时任务状态失败", "Failed to Load Scheduler Status"), result.message || L("无法读取桌面定时任务状态。", "Unable to load scheduler status."));
        }
        return;
      }
      schedulerStatus.value = result.data || null;
    } catch (error) {
      if (requestSeq !== schedulerStatusRequestSeq) {
        return;
      }
      schedulerStatus.value = null;
      appendLog("bridge.load_scheduler_status.failed", error instanceof Error ? error.message : String(error));
    }
  }

  async function handleSchedulerDailyTimesBlur(level?: "level2" | "level3") {
    const checkLevel2 = (!level || level === "level2") && settings.canaryLevel2TriggerMode === "daily";
    const checkLevel3 = (!level || level === "level3") && settings.schedulerTriggerMode === "daily";
    if (checkLevel2) {
      const l2DailyTimes = schedulerDailyTimesFromText(settings.canaryLevel2DailyTimes);
      if (l2DailyTimes.length === 0) {
        showToast(L("请填写有效的线上测速每日定时时间", "Please enter valid Live Speed Test daily schedule times"), "error");
        return;
      }
      settings.canaryLevel2DailyTimes = l2DailyTimes.join("\n");
    }
    if (checkLevel3) {
      const dailyTimes = schedulerDailyTimesFromText(settings.schedulerDailyTimes);
      if (dailyTimes.length === 0) {
        showToast(L("请填写有效的每日定时时间", "Please enter valid daily schedule times"), "error");
        return;
      }
      settings.schedulerDailyTimes = dailyTimes.join("\n");
    }
    await flushDraftSave();
    const saved = await persistCurrentConfig({
      redirectOnMaskedToken: false,
      silentFailure: false,
      silentSuccess: true,
      skipIfUnchanged: true,
    });
    if (saved) {
      await refreshSchedulerStatus();
    }
  }

  async function runCanaryLevel(level: string) {
    const normalized = level.trim();
    if (!normalized || runningCanaryLevel.value) return;
    runningCanaryLevel.value = normalized;
    let submittedAsync = false;
    try {
      await flushDraftSave();
      const saved = await persistCurrentConfig({
        redirectOnMaskedToken: false,
        silentFailure: false,
        silentSuccess: true,
        skipIfUnchanged: true,
      });
      if (!saved) return;
      const result = await runScheduler({ level: normalized });
      appendLog("bridge.run_scheduler", result);
      if (!result.ok) {
        showToast(result.message || L("试跑失败。", "Run failed."), "error");
        return;
      }
      submittedAsync = result.code === "PROBE_ACCEPTED";
      if (submittedAsync) {
        const acceptedTaskId = (result.task_id || "").trim();
        if (acceptedTaskId) {
          deps.onTaskAccepted?.(acceptedTaskId);
        }
      }
      showToast(result.message || L("试跑已完成。", "Run completed."));
    } catch (error) {
      appendLog("bridge.run_scheduler.failed", error instanceof Error ? error.message : String(error));
      showToast(L("试跑失败。", "Run failed."), "error");
    } finally {
      runningCanaryLevel.value = null;
      if (!submittedAsync) {
        await refreshSchedulerStatus();
      }
    }
  }

  return { schedulerStatus, runningCanaryLevel, refreshSchedulerStatus, handleSchedulerDailyTimesBlur, runCanaryLevel };
}
