// 任务控制动作（暂停 / 终止 / 继续 / 重启前清理暂停任务）。
import type { ComputedRef, Ref } from "vue";
import { resumeProbe, stopProbe, type TaskTone } from "../lib/bridge";
import { L } from "../lib/i18n";
import { requestConfirm } from "./useAppDialog";
import type { TaskActionKind } from "../lib/app/labels";
import type { ViewName } from "../lib/app/types";
import type { ProbeTaskCoreState } from "./probeTaskDeps";

export interface ProbeTaskControlOptions extends ProbeTaskCoreState {
  loading: Ref<boolean>;
  appendLog: (event: string, payload: unknown) => void;
  setStatus: (next: { title: string; detail: string; tone: TaskTone }) => void;
  showToast: (message: string, tone?: "success" | "error" | "info") => void;
  pushActivity: (title: string, detail: string) => void;
  navigateTo: (view: ViewName) => void;
  reconcileTaskData: (taskId?: string, options?: { switchToResultsOnData?: boolean }) => Promise<void>;
  canCancelTask: ComputedRef<boolean>;
  hasDetachedTaskSnapshot: ComputedRef<boolean>;
  hasPausedTask: ComputedRef<boolean>;
  activeTaskSessionState: ComputedRef<string>;
  taskActionInFlight: ComputedRef<boolean>;
  beginTaskAction: (kind: TaskActionKind, target?: string, taskId?: string) => void;
  finishTaskAction: (kind?: TaskActionKind) => void;
  notifyTaskActionBlocked: (kind: TaskActionKind) => void;
}

export function createProbeTaskControl(options: ProbeTaskControlOptions) {
  const { task, taskSessionState, status, loading, appendLog, setStatus, showToast, pushActivity, navigateTo, reconcileTaskData, canCancelTask, hasDetachedTaskSnapshot, hasPausedTask, activeTaskSessionState, taskActionInFlight, beginTaskAction, finishTaskAction, notifyTaskActionBlocked } = options;

  async function pauseProbe() {
    if (!task.taskId) {
      return;
    }

    if (taskActionInFlight.value) {
      notifyTaskActionBlocked("pause");
      return;
    }

    beginTaskAction("pause", "", task.taskId);

    loading.value = true;

    try {
      const result = await stopProbe({
        mode: "pause",
        task_id: task.taskId,
      });
      appendLog("bridge.stop_probe", result);

      if (!result.ok) {
        finishTaskAction("pause");
        setStatus({
          detail: result.message || L("暂停失败。", "Failed to pause."),
          title: L("暂停失败", "Pause Failed"),
          tone: "failed",
        });
        showToast(L("暂停失败", "Pause failed"), "error");
        return;
      }

      setStatus({
        detail: result.message || L("已请求暂停，等待 cooling 事件确认。", "Pause requested, waiting for cooling event confirmation."),
        title: L("暂停请求已发送", "Pause Requested"),
        tone: "running",
      });
      pushActivity(L("请求暂停", "Pause Requested"), result.message || L("已向桌面端发送暂停请求。", "Sent pause request to backend."));
      showToast(L("已请求暂停", "Pause requested"), "info");
    } catch (error) {
      finishTaskAction("pause");
      const message = error instanceof Error ? error.message : L("暂停失败。", "Failed to pause.");
      setStatus({ detail: message, title: L("暂停失败", "Pause Failed"), tone: "failed" });
      showToast(message, "error");
    } finally {
      if (status.tone === "failed") {
        finishTaskAction("pause");
      }
      loading.value = false;
    }
  }

  async function cancelProbe() {
    if (!task.taskId || !canCancelTask.value) {
      return;
    }
    const confirmed = await requestConfirm({
      cancelText: L("继续测速", "Keep Running"),
      confirmText: L("停止测速", "Stop Probe"),
      message: L("确定要停止这次测速吗？已经得到的结果会保留，但未完成的项目不会继续测速。", "Stop this probe task? Existing results will be kept, and remaining items will not be tested."),
      title: L("停止测速", "Stop Probe"),
      tone: "warning",
    });
    if (!confirmed) {
      return;
    }

    beginTaskAction("cancel", "", task.taskId);
    loading.value = true;

    try {
      const result = await stopProbe({
        mode: "cancel",
        task_id: task.taskId,
      });
      appendLog("bridge.stop_probe.cancel", result);
      const pending = result.code === "PROBE_CANCEL_PENDING";

      if (!result.ok && !pending) {
        finishTaskAction("cancel");
        setStatus({
          detail: result.message || L("终止任务失败。", "Failed to cancel task."),
          title: L("终止失败", "Cancel Failed"),
          tone: "failed",
        });
        showToast(L("终止任务失败", "Failed to cancel task"), "error");
        return;
      }

      setStatus({
        detail: result.message || L("终止请求已发送，正在等待任务退出。", "Cancel requested, waiting for task to exit."),
        title: L("正在终止任务", "Cancelling Task"),
        tone: "warning",
      });
      pushActivity(L("请求终止", "Cancel Requested"), result.message || L("终止请求已发送，正在等待任务退出。", "Cancel requested, waiting for task to exit."));
      showToast(L("已请求终止任务", "Cancel requested"), "info");
    } catch (error) {
      finishTaskAction("cancel");
      const message = error instanceof Error ? error.message : L("终止任务失败。", "Failed to cancel task.");
      setStatus({ detail: message, title: L("终止失败", "Cancel Failed"), tone: "failed" });
      showToast(message, "error");
    } finally {
      loading.value = false;
    }
  }

  async function stopPausedTaskForRestart(reason: string) {
    if (!task.taskId || !hasPausedTask.value) {
      return true;
    }
    if (taskActionInFlight.value) {
      notifyTaskActionBlocked("cancel");
      return false;
    }

    beginTaskAction("cancel", "", task.taskId);
    loading.value = true;

    try {
      const result = await stopProbe({
        mode: "cancel",
        task_id: task.taskId,
      });
      appendLog("bridge.stop_probe.cancel", result);

      if (!result.ok) {
        finishTaskAction("cancel");
        setStatus({
          detail: result.message || L("终止暂停任务失败。", "Failed to stop paused task."),
          title: L("终止失败", "Cancel Failed"),
          tone: "failed",
        });
        showToast(L("终止暂停任务失败", "Failed to stop paused task"), "error");
        return false;
      }

      await reconcileTaskData(task.taskId);
      if (task.active || ["active_runtime", "paused_runtime"].includes(activeTaskSessionState.value)) {
        finishTaskAction("cancel");
        setStatus({
          detail: L("终止请求已发送，但旧任务尚未完全退出，请稍后重试。", "Cancel requested, but the previous task is still exiting. Please retry shortly."),
          title: L("等待旧任务退出", "Waiting for Task Exit"),
          tone: "warning",
        });
        pushActivity(L("终止等待中", "Waiting for Exit"), L("旧任务仍在退出流程中，本次重启已取消。", "Previous task is still exiting; restart cancelled."));
        showToast(L("旧任务仍在退出，请稍后重试", "Previous task is still exiting, retry shortly"), "info");
        return false;
      }

      finishTaskAction("cancel");
      setStatus({
        detail: result.message || reason,
        title: L("已终止暂停任务", "Paused Task Stopped"),
        tone: "warning",
      });
      pushActivity(L("已终止暂停任务", "Paused Task Stopped"), result.message || reason);
      return true;
    } catch (error) {
      finishTaskAction("cancel");
      const message = error instanceof Error ? error.message : L("终止暂停任务失败。", "Failed to stop paused task.");
      setStatus({ detail: message, title: L("终止失败", "Cancel Failed"), tone: "failed" });
      showToast(message, "error");
      return false;
    } finally {
      loading.value = false;
    }
  }

  async function continueProbe() {
    if (!task.taskId) {
      return;
    }

    if (taskActionInFlight.value) {
      notifyTaskActionBlocked("resume");
      return;
    }

    if (hasDetachedTaskSnapshot.value) {
      setStatus({
        detail: L("当前只恢复了历史快照和结果文件，原生运行时会话已经结束，不能直接继续，请重新启动任务。", "Only a historical snapshot and results were restored; the runtime session has ended. Start a new task instead."),
        title: L("无法继续历史快照", "Cannot Resume Snapshot"),
        tone: "warning",
      });
      pushActivity(L("继续被阻止", "Resume Blocked"), L("仅恢复了历史结果，当前没有可继续的运行时会话。", "Only historical results were restored; no active runtime session."));
      showToast(L("历史快照不能直接继续", "Historical snapshots cannot be resumed"), "info");
      void navigateTo("results");
      return;
    }

    beginTaskAction("resume", "", task.taskId);

    loading.value = true;

    try {
      const result = await resumeProbe({
        task_id: task.taskId,
      });
      appendLog("bridge.resume_probe", result);

      if (!result.ok) {
        finishTaskAction("resume");
        setStatus({
          detail: result.message || L("继续失败。", "Failed to resume."),
          title: L("继续失败", "Resume Failed"),
          tone: "failed",
        });
        showToast(L("继续失败", "Resume failed"), "error");
        return;
      }

      setStatus({
        detail: result.message || L("已请求继续，等待新的 progress 事件。", "Resume requested, waiting for progress updates."),
        title: L("继续请求已发送", "Resume Requested"),
        tone: "running",
      });
      taskSessionState.value = "active_runtime";
      task.active = true;
      pushActivity(L("请求继续", "Resume Requested"), result.message || L("已向桌面端发送继续请求。", "Sent resume request to backend."));
      showToast(L("已请求继续", "Resume requested"), "info");
      await reconcileTaskData(task.taskId);
    } catch (error) {
      finishTaskAction("resume");
      const message = error instanceof Error ? error.message : L("继续失败。", "Failed to resume.");
      setStatus({ detail: message, title: L("继续失败", "Resume Failed"), tone: "failed" });
      showToast(message, "error");
    } finally {
      if (status.tone === "failed") {
        finishTaskAction("resume");
      }
      loading.value = false;
    }
  }

  return { pauseProbe, cancelProbe, continueProbe, stopPausedTaskForRestart };
}
