import type { ViewName } from "../lib/app/types";

export type AndroidBackTargetView = ViewName;
export type AndroidBackHandler = () => boolean;

declare global {
  interface Window {
    __cfstHandleAndroidBack?: () => boolean;
  }
}

const globalLayers: AndroidBackHandler[] = [];
const viewHandlers = new Map<AndroidBackTargetView, Set<AndroidBackHandler>>();
const subLayers = new Map<AndroidBackTargetView, AndroidBackHandler[]>();

export function registerAndroidGlobalLayer(handler: AndroidBackHandler): () => void {
  globalLayers.push(handler);
  return () => {
    const index = globalLayers.lastIndexOf(handler);
    if (index >= 0) {
      globalLayers.splice(index, 1);
    }
  };
}

export function registerAndroidBackHandler(view: AndroidBackTargetView, handler: AndroidBackHandler): () => void {
  let handlers = viewHandlers.get(view);
  if (!handlers) {
    handlers = new Set();
    viewHandlers.set(view, handlers);
  }
  handlers.add(handler);
  return () => {
    handlers?.delete(handler);
    if (handlers && handlers.size === 0) {
      viewHandlers.delete(view);
    }
  };
}

export function registerAndroidSubLayer(view: AndroidBackTargetView, handler: AndroidBackHandler): () => void {
  let list = subLayers.get(view);
  if (!list) {
    list = [];
    subLayers.set(view, list);
  }
  list.push(handler);
  return () => {
    const current = subLayers.get(view);
    if (!current) {
      return;
    }
    const index = current.lastIndexOf(handler);
    if (index >= 0) {
      current.splice(index, 1);
    }
    if (current.length === 0) {
      subLayers.delete(view);
    }
  };
}

export function runAndroidSubLayers(view: AndroidBackTargetView): boolean {
  const list = subLayers.get(view);
  if (!list || list.length === 0) {
    return false;
  }
  for (let index = list.length - 1; index >= 0; index -= 1) {
    if (list[index]?.()) {
      return true;
    }
  }
  return false;
}

export function dispatchAndroidBack(context: { activeView: ViewName; selectPickerOpen: boolean; closeSelectPicker: () => void }): boolean {
  for (let index = globalLayers.length - 1; index >= 0; index -= 1) {
    if (globalLayers[index]?.()) {
      return true;
    }
  }
  if (context.selectPickerOpen) {
    context.closeSelectPicker();
    return true;
  }
  const handlers = viewHandlers.get(context.activeView);
  if (handlers) {
    for (const handler of [...handlers].reverse()) {
      if (handler()) {
        return true;
      }
    }
  }
  return runAndroidSubLayers(context.activeView);
}

export function installAndroidBackBridge(handler: AndroidBackHandler): () => void {
  if (typeof window === "undefined") {
    return () => {};
  }
  window.__cfstHandleAndroidBack = handler;
  return () => {
    if (window.__cfstHandleAndroidBack === handler) {
      delete window.__cfstHandleAndroidBack;
    }
  };
}
