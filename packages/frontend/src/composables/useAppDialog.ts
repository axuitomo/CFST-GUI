import { reactive } from "vue";
import { L } from "../lib/i18n";

export type ChoiceDialogResult = "cancel" | "confirm" | "dismiss" | "secondary";

export interface ChoiceDialogOptions {
  cancelText?: string;
  confirmText?: string;
  message: string;
  secondaryText?: string;
  title?: string;
  tone?: "danger" | "primary" | "warning";
}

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
  defaultValue: string;
  inputType: "password" | "text";
  kind: "choice" | "confirm" | "prompt";
  message: string;
  placeholder: string;
  resolve: (value: boolean | ChoiceDialogResult | string | null) => void;
  secondaryText: string;
  title: string;
  tone: "danger" | "primary" | "warning";
}
const dialogQueue: PendingDialog[] = [];
let dialogHostMounted = false;

export const appDialogState = reactive({
  cancelText: L("取消", "Cancel"),
  confirmText: L("确定", "OK"),
  inputType: "text" as "password" | "text",
  inputValue: "",
  kind: "confirm" as "choice" | "confirm" | "prompt",
  message: "",
  open: false,
  placeholder: "",
  secondaryText: "",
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
  appDialogState.secondaryText = next.secondaryText;
  appDialogState.cancelText = next.cancelText;
  appDialogState.tone = next.tone;
  appDialogState.placeholder = next.placeholder;
  appDialogState.inputType = next.inputType;
  appDialogState.inputValue = next.kind === "prompt" ? next.defaultValue : "";
  appDialogState.open = true;
}

export function setAppDialogMounted(mounted: boolean) {
  dialogHostMounted = mounted;
  if (!mounted && activeDialog) {
    const current = activeDialog;
    activeDialog = null;
    appDialogState.open = false;
    current.resolve(current.kind === "choice" ? "dismiss" : current.kind === "confirm" ? false : null);
    while (dialogQueue.length > 0) {
      const queued = dialogQueue.shift()!;
      queued.resolve(queued.kind === "choice" ? "dismiss" : queued.kind === "confirm" ? false : null);
    }
  }
}

export function resolveAppDialog(accepted: boolean | ChoiceDialogResult) {
  const current = activeDialog;
  if (!current) {
    appDialogState.open = false;
    return;
  }
  activeDialog = null;
  appDialogState.open = false;
  if (current.kind === "choice") {
    const decision: ChoiceDialogResult = accepted === true || accepted === "confirm" ? "confirm" : accepted === "secondary" ? "secondary" : accepted === "cancel" ? "cancel" : "dismiss";
    current.resolve(decision);
  } else if (current.kind === "confirm") {
    current.resolve(Boolean(accepted === true || accepted === "confirm"));
  } else {
    current.resolve(accepted === true || accepted === "confirm" ? appDialogState.inputValue : null);
  }
  appDialogState.inputValue = "";
  flushNextDialog();
}

export function requestChoice(options: ChoiceDialogOptions): Promise<ChoiceDialogResult> {
  if (!dialogHostMounted) {
    if (typeof window !== "undefined" && typeof window.confirm === "function") {
      return Promise.resolve(window.confirm(options.message) ? "confirm" : "cancel");
    }
    return Promise.resolve("cancel");
  }
  return new Promise<ChoiceDialogResult>((resolve) => {
    dialogQueue.push({
      cancelText: options.cancelText || L("取消", "Cancel"),
      confirmText: options.confirmText || L("确定", "OK"),
      defaultValue: "",
      inputType: "text",
      kind: "choice",
      message: options.message,
      placeholder: "",
      resolve: (value) => resolve(value === "confirm" || value === "secondary" || value === "cancel" ? value : "dismiss"),
      secondaryText: options.secondaryText || "",
      title: options.title || L("请选择", "Choose an Action"),
      tone: options.tone || "primary",
    });
    flushNextDialog();
  });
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
      cancelText: options.cancelText || L("取消", "Cancel"),
      confirmText: options.confirmText || L("确定", "OK"),
      defaultValue: "",
      inputType: "text",
      kind: "confirm",
      message: options.message,
      placeholder: "",
      resolve: (value) => resolve(Boolean(value)),
      secondaryText: "",
      title: options.title || L("请确认", "Confirm"),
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
      cancelText: options.cancelText || L("取消", "Cancel"),
      confirmText: options.confirmText || L("确定", "OK"),
      defaultValue: options.defaultValue ?? "",
      inputType: options.inputType || "text",
      kind: "prompt",
      message: options.message || "",
      placeholder: options.placeholder || "",
      resolve: (value) => resolve(typeof value === "string" ? value : null),
      secondaryText: "",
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
