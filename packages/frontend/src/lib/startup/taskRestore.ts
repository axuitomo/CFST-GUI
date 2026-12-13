// 启动期任务状态恢复（Android 原生运行时会话 + 最近任务快照），从 useStartupSync 拆出。
import type { Ref } from "vue";
import { getAndroidRuntimeStatus, listTaskSnapshots, type AndroidBatteryStatus, type AndroidKeepAliveStatus, type AppInfo, type TaskSnapshot, type TaskTone } from "../bridge";
import { asString } from "../app/valueCoerce";
import type { HistoryEntry, ViewName } from "../app/types";
import { L } from "../i18n";

export interface AndroidRuntimeRestoreDeps {
  appInfo: Ref<AppInfo>;
  appendLog: (event: string, payload: unknown) => void;
  androidBatteryStatus: Ref<AndroidBatteryStatus | null>;
  androidKeepAliveStatus: Ref<AndroidKeepAliveStatus | null>;
  taskSessionState: Ref<string>;
  applyTaskSnapshot: (snapshot: TaskSnapshot) => void;
  task: { active?: boolean; stage?: string; taskId: string };
  finishTaskAction: () => void;
  setStatus: (next: { title: string; detail: string; tone: TaskTone }) => void;
  pushActivity: (title: string, detail: string) => void;
  navigateTo: (view: ViewName) => void;
  refreshTaskData: (taskId?: string) => Promise<void>;
  onDetachedWithoutSnapshot?: () => void;
}

function terminalStatusFromSnapshot(status: string): { detail: string; title: string; tone: TaskTone } | null {
  switch (status) {
    case "completed":
      return { title: L("测速已完成", "Probe Completed"), detail: L("后台探测任务已结束，可在「结果」页查看明细。", "Background probe task finished; view details on the Results page."), tone: "completed" };
    case "failed":
      return { title: L("测速失败", "Probe Failed"), detail: L("后台探测任务未能完成，请查看日志或重新启动。", "Background probe task failed; check logs or restart."), tone: "failed" };
    case "cancelled":
      return { title: L("任务已终止", "Task Stopped"), detail: L("探测任务已取消或终止。", "Probe task was cancelled or stopped."), tone: "cancelled" };
    case "no_results":
      return { title: L("无合格结果", "No Qualified Results"), detail: L("探测任务已完成，但当前没有符合条件的结果。", "Probe task finished, but no results matched the criteria."), tone: "no_results" };
    default:
      return null;
  }
}

export async function restoreAndroidRuntimeState(deps: AndroidRuntimeRestoreDeps) {
  const { appInfo, appendLog, androidBatteryStatus, androidKeepAliveStatus, taskSessionState, applyTaskSnapshot, task, finishTaskAction, setStatus, pushActivity, navigateTo, refreshTaskData } = deps;
  if (appInfo.value.platform !== "android") {
    return;
  }
  try {
    const result = await getAndroidRuntimeStatus();
    appendLog("bridge.get_android_runtime_status", result);
    if (!result.ok || !result.data) {
      return;
    }
    if (result.data.battery) {
      androidBatteryStatus.value = result.data.battery;
    }
    if (result.data.keep_alive) {
      androidKeepAliveStatus.value = result.data.keep_alive;
    }
    const foregroundRunning = result.data.foreground_service_running === true;
    const runtimeTaskId = asString(result.data.task_id).trim();
    const runtimeSnapshot = result.data.task_snapshot;
    const runtimeAttached = result.data.runtime_attached === true || runtimeSnapshot?.runtime_attached === true;
    taskSessionState.value = asString(result.data.session_state || "idle");
    if (runtimeSnapshot) {
      applyTaskSnapshot(runtimeSnapshot);
      task.taskId = runtimeTaskId || task.taskId;
      const terminal = !runtimeAttached && taskSessionState.value !== "paused_runtime" ? terminalStatusFromSnapshot(asString(runtimeSnapshot.status).trim()) : null;
      if (runtimeAttached || taskSessionState.value === "paused_runtime") {
        finishTaskAction();
        setStatus({
          detail:
            taskSessionState.value === "paused_runtime" ? L("已重新接入暂停中的 Android 探测任务，可以继续执行。", "Reconnected to paused Android probe task; ready to resume.") : L("已重新接入 Android 后台探测任务，界面将继续接收实时进度。", "Reconnected to background Android probe task; live updates will continue."),
          title: taskSessionState.value === "paused_runtime" ? L("任务已恢复", "Task Restored") : L("任务重新接入", "Task Reconnected"),
          tone: taskSessionState.value === "paused_runtime" ? "cooling" : "running",
        });
        pushActivity(L("Android 任务已恢复", "Android Task Restored"), taskSessionState.value === "paused_runtime" ? L("检测到暂停中的原生任务。", "Detected paused native task.") : L("检测到仍在运行的原生任务。", "Detected running native task."));
        void navigateTo("dashboard");
      } else if (terminal) {
        finishTaskAction();
        task.active = false;
        setStatus(terminal);
      } else if (taskSessionState.value === "persisted_only" || !foregroundRunning) {
        finishTaskAction();
        task.active = false;
        if (taskSessionState.value !== "persisted_only") {
          taskSessionState.value = "idle";
        }
        setStatus({
          detail: L("已恢复上次任务快照和结果文件，但原生运行时会话已经结束，需要重新启动任务。可在「结果」页查看已落盘结果。", "Restored the previous task snapshot and results, but the native session has ended. View saved results on the Results page."),
          title: L("已恢复历史结果", "Restored Previous Results"),
          tone: "warning",
        });
        pushActivity(L("恢复到已落盘结果", "Restored Saved Results"), L("已读取 Android 任务快照，但当前没有可重连的原生活动会话。", "Loaded Android task snapshot; no active native session to reconnect."));
      }
      if (runtimeTaskId) {
        await refreshTaskData(runtimeTaskId);
      }
      return;
    }
    if (!foregroundRunning && !runtimeAttached && taskSessionState.value !== "paused_runtime") {
      finishTaskAction();
      deps.onDetachedWithoutSnapshot?.();
    }
  } catch (error) {
    appendLog("bridge.get_android_runtime_status.failed", error instanceof Error ? error.message : String(error));
  }
}

export interface LatestTaskRestoreDeps {
  task: { taskId: string; exportPath: string };
  taskSnapshot: Ref<TaskSnapshot | null>;
  hasActiveTask: Ref<boolean>;
  finishTaskAction: () => void;
  applyTaskSnapshot: (snapshot: TaskSnapshot) => void;
  summarizeFailureSummary: (summaryValue: unknown) => string;
  setStatus: (next: { title: string; detail: string; tone: TaskTone }) => void;
  pushActivity: (title: string, detail: string) => void;
  updateHistory: (entry: HistoryEntry) => void;
  summary: { exported: number };
  reconcileTaskData: (taskId?: string, options?: { switchToResultsOnData?: boolean }) => Promise<void>;
  navigateTo: (view: ViewName) => void;
  appendLog: (event: string, payload: unknown) => void;
}

export async function restoreLatestTaskState(deps: LatestTaskRestoreDeps) {
  const { task, taskSnapshot, hasActiveTask, finishTaskAction, applyTaskSnapshot, summarizeFailureSummary, setStatus, pushActivity, updateHistory, summary, reconcileTaskData, navigateTo, appendLog } = deps;
  const result = await listTaskSnapshots(1);
  appendLog("bridge.list_task_snapshots", result);
  const latest = result.ok && result.data && Array.isArray(result.data.items) ? result.data.items[0] : null;
  if (!latest?.task_id) {
    return;
  }
  if (task.taskId === latest.task_id && taskSnapshot.value) {
    return;
  }
  if (hasActiveTask.value && task.taskId && task.taskId !== latest.task_id) {
    return;
  }

  finishTaskAction();
  applyTaskSnapshot(latest);
  const sessionState = asString(latest.session_state || "idle").trim();
  const snapshotStatus = asString(latest.status || "").trim();
  const failureSummary = summarizeFailureSummary(latest.failure_summary);
  let restoredStatus: { detail: string; title: string; tone: TaskTone };
  if (sessionState === "active_runtime" || sessionState === "paused_runtime") {
    restoredStatus = {
      detail: sessionState === "paused_runtime" ? L("已重新接入暂停中的探测任务，可以继续执行。", "Reconnected to paused probe task; ready to resume.") : L("已重新接入仍在运行的探测任务，界面将继续接收实时进度。", "Reconnected to running probe task; live updates will continue."),
      title: sessionState === "paused_runtime" ? L("任务已恢复", "Task Restored") : L("任务重新接入", "Task Reconnected"),
      tone: sessionState === "paused_runtime" ? "cooling" : "running",
    };
  } else {
    const tone = (["cancelled", "completed", "failed", "no_results"] as TaskTone[]).includes(snapshotStatus as TaskTone) ? (snapshotStatus as TaskTone) : "warning";
    restoredStatus = {
      detail: failureSummary || (snapshotStatus === "completed" ? L("已恢复最近一次任务快照和结果。", "Restored latest task snapshot and results.") : L("已恢复最近一次任务快照；原运行会话已结束，不能直接继续。", "Restored latest task snapshot; previous session ended and cannot be resumed.")),
      title: snapshotStatus === "completed" ? L("已恢复历史结果", "Restored Previous Results") : L("已恢复历史任务", "Restored Previous Task"),
      tone,
    };
  }
  setStatus(restoredStatus);
  pushActivity(restoredStatus.title, restoredStatus.detail);
  updateHistory({
    detail: restoredStatus.detail,
    exported: summary.exported,
    failureSummary,
    targetPath: task.exportPath,
    taskId: latest.task_id,
    title: restoredStatus.title,
    tone: restoredStatus.tone,
    updatedAt: latest.updated_at || latest.completed_at || latest.started_at || new Date().toISOString(),
  });
  await reconcileTaskData(latest.task_id, {
    // 冷启动落在任务看板：结果行仍会随 reconcileTaskData 读进来，但不自动切到结果页。
    switchToResultsOnData: false,
  });
  if (sessionState === "active_runtime" || sessionState === "paused_runtime") {
    void navigateTo("dashboard");
  }
}
