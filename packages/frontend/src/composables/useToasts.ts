// Toast 队列：从 App.vue 原样迁出，3200ms 自动消失，id 单调递增。
import { ref } from "vue";
import type { ToastAction, ToastEntry, ToastTone } from "../lib/app/types";

export interface ShowToastOptions {
  action?: ToastAction;
  durationMs?: number;
}

export function useToasts() {
  const toasts = ref<ToastEntry[]>([]);
  const timers = new Map<number, ReturnType<typeof setTimeout>>();
  let toastId = 0;

  function dismissToast(id: number) {
    const timer = timers.get(id);
    if (timer !== undefined) {
      clearTimeout(timer);
      timers.delete(id);
    }
    toasts.value = toasts.value.filter((toast) => toast.id !== id);
  }

  function showToast(message: string, tone: ToastTone = "success", options?: ShowToastOptions) {
    const nextId = toastId;
    toastId += 1;
    toasts.value.push({
      action: options?.action,
      id: nextId,
      message,
      tone,
    });
    const timer = setTimeout(() => {
      dismissToast(nextId);
    }, options?.durationMs ?? 3200);
    timers.set(nextId, timer);
    return nextId;
  }

  function clearToastTimers() {
    for (const timer of timers.values()) {
      clearTimeout(timer);
    }
    timers.clear();
  }

  return { clearToastTimers, dismissToast, showToast, toasts };
}
