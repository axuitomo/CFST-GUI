import { reactive } from "vue";

export interface ConfirmDialogOptions {
  cancelText?: string;
  confirmText?: string;
  message: string;
  title?: string;
  tone?: "danger" | "primary" | "warning";
}

export interface PromptDialogOptions {
  cancelText?: string;
  confirmText?: string;
  defaultValue?: string;
  inputType?: "password" | "text";
  message?: string;
  placeholder?: string;
  title: string;
}

interface PendingDialog {
  cancelText: string;
  confirmText: string;
  inputType: "password" | "text";
  kind: "confirm" | "prompt";
  message: string;
  placeholder: string;
  resolve: (value: boolean | string | null) => void;
  title: string;
  tone: "danger" | "primary" | "warning";
}

const dialogQueue: PendingDialog[] = [];
let dialogHostMounted = false;

export const appDialogState = reactive({
  cancelText: "取消",
  confirmText: "确定",
  inputType: "text" as "password" | "text",
  inputValue: "",
  kind: "confirm" as "confirm" | "prompt",
  message: "",
  open: false,
  placeholder: "",
  title: "",
  tone: "primary" as "danger" | "primary" | "warning",
});

let activeDialog: PendingDialog | null = null;

function flushNextDialog() {
  if (activeDialog || dialogQueue.length === 0) {
    return;
  }
  const next = dialogQueue.shift()!;
  activeDialog = next;
  appDialogState.kind = next.kind;
  appDialogState.title = next.title;
  appDialogState.message = next.message;
  appDialogState.confirmText = next.confirmText;
  appDialogState.cancelText = next.cancelText;
  appDialogState.tone = next.tone;
  appDialogState.placeholder = next.placeholder;
  appDialogState.inputType = next.inputType;
  appDialogState.inputValue = next.kind === "prompt" ? next.placeholder : "";
  appDialogState.open = true;
}

export function setAppDialogMounted(mounted: boolean) {
  dialogHostMounted = mounted;
  if (!mounted && activeDialog) {
    const current = activeDialog;
    activeDialog = null;
    appDialogState.open = false;
    current.resolve(current.kind === "confirm" ? false : null);
    while (dialogQueue.length > 0) {
      const queued = dialogQueue.shift()!;
      queued.resolve(queued.kind === "confirm" ? false : null);
    }
  }
}

export function resolveAppDialog(accepted: boolean) {
  const current = activeDialog;
  if (!current) {
    appDialogState.open = false;
    return;
  }
  activeDialog = null;
  appDialogState.open = false;
  if (current.kind === "confirm") {
    current.resolve(accepted);
  } else {
    current.resolve(accepted ? appDialogState.inputValue : null);
  }
  appDialogState.inputValue = "";
  flushNextDialog();
}

export function requestConfirm(options: ConfirmDialogOptions): Promise<boolean> {
  if (!dialogHostMounted) {
    if (typeof window !== "undefined" && typeof window.confirm === "function") {
      return Promise.resolve(window.confirm(options.message));
    }
    return Promise.resolve(false);
  }
  return new Promise<boolean>((resolve) => {
    dialogQueue.push({
      cancelText: options.cancelText || "取消",
      confirmText: options.confirmText || "确定",
      inputType: "text",
      kind: "confirm",
      message: options.message,
      placeholder: "",
      resolve: (value) => resolve(Boolean(value)),
      title: options.title || "请确认",
      tone: options.tone || "primary",
    });
    flushNextDialog();
  });
}

export function requestPrompt(options: PromptDialogOptions): Promise<string | null> {
  if (!dialogHostMounted) {
    if (typeof window !== "undefined" && typeof window.prompt === "function") {
      return Promise.resolve(window.prompt(options.title, options.defaultValue ?? ""));
    }
    return Promise.resolve(null);
  }
  return new Promise<string | null>((resolve) => {
    const entry: PendingDialog = {
      cancelText: options.cancelText || "取消",
      confirmText: options.confirmText || "确定",
      inputType: options.inputType || "text",
      kind: "prompt",
      message: options.message || "",
      placeholder: options.defaultValue ?? "",
      resolve: (value) => resolve(typeof value === "string" ? value : null),
      title: options.title,
      tone: "primary",
    };
    dialogQueue.push(entry);
    if (!activeDialog) {
      flushNextDialog();
      appDialogState.inputValue = options.defaultValue ?? "";
      appDialogState.placeholder = options.placeholder || "";
    }
  });
}
