import { isWailsDesktopHost, isWailsRuntimeAvailable, waitForWailsRuntime } from "./desktop/detect";
import type { BridgeMode, PlatformAdapter } from "./types";

// WAILS_RUNTIME_WAIT_MS 是等待 Wails 宿主注入运行时的上限：桌面宿主在 navigationCompleted
// 之后立刻 execJS（wails v3 internal/runtime/runtime.go 的 runtimeConfigReady），实测远低于
// 1s，这里只为「宿主比页面脚本晚注入」这一必然发生的竞态留出余量。
const WAILS_RUNTIME_WAIT_MS = 3000;

type TokenPromptHandler = (() => Promise<string | null>) | null;
type SessionRefreshHandler = (() => Promise<void>) | null;

// bridgeFallback 是 resolveBridgeMode 在挂载前定下来的兜底通道（非宿主页面的情况）。
let bridgeFallback: "wails" | "webui" | null = null;
let sessionRefreshHandler: SessionRefreshHandler = null;
let tokenPromptHandler: TokenPromptHandler = null;

// 按宿主按需动态加载平台适配器，使 WebUI/移动端不加载 @wailsio/runtime 及其副作用，
// 桌面端/WebUI 不加载 @capacitor/core，桌面端/移动端不加载 webui 文件与目录选择器。
const loadedAdapters: Partial<Record<BridgeMode, PlatformAdapter>> = {};
const loadingAdapters: Partial<Record<BridgeMode, Promise<PlatformAdapter>>> = {};

function isNativeHost(): boolean {
  if (typeof window === "undefined") {
    return false;
  }
  const win = window as Window & {
    androidBridge?: unknown;
    webkit?: { messageHandlers?: { bridge?: unknown } };
    CapacitorCustomPlatform?: { name?: string };
    Capacitor?: { getPlatform?: () => string };
  };
  if (win.androidBridge || win.webkit?.messageHandlers?.bridge) {
    return true;
  }
  const platform = win.CapacitorCustomPlatform?.name ?? win.Capacitor?.getPlatform?.();
  return platform === "android" || platform === "ios";
}

function hydrateAdapterHandlers(adapter: PlatformAdapter) {
  if (sessionRefreshHandler) {
    adapter.setSessionRefreshHandler?.(sessionRefreshHandler);
  }
  if (tokenPromptHandler) {
    adapter.setTokenPromptHandler?.(tokenPromptHandler);
  }
}

export function loadPlatformAdapter(mode: BridgeMode = currentBridgeMode()): Promise<PlatformAdapter> {
  const cached = loadedAdapters[mode];
  if (cached) {
    return Promise.resolve(cached);
  }
  const inflight = loadingAdapters[mode];
  if (inflight) {
    return inflight;
  }
  const pending = (async () => {
    let adapter: PlatformAdapter;
    if (mode === "native") {
      adapter = (await import("./native/adapter")).nativeAdapter;
    } else if (mode === "wails") {
      adapter = (await import("./desktop/adapter")).desktopAdapter;
    } else {
      adapter = (await import("./webui/adapter")).webUIAdapter;
    }
    hydrateAdapterHandlers(adapter);
    loadedAdapters[mode] = adapter;
    return adapter;
  })().finally(() => {
    delete loadingAdapters[mode];
  });
  loadingAdapters[mode] = pending;
  return pending;
}

// currentBridgeMode 是唯一的通道判定入口：宿主能自己表明身份时（Capacitor 原生壳、
// Wails 运行时已注入、或页面由 Wails 资源服务托管）一律以宿主为准；宿主还没就绪时，
// 才用 resolveBridgeMode 事先定下来的兜底结论。
export function currentBridgeMode(): BridgeMode {
  if (isNativeHost()) {
    return "native";
  }
  if (isWailsRuntimeAvailable() || isWailsDesktopHost()) {
    return "wails";
  }
  return bridgeFallback ?? "webui";
}

export function getPlatformAdapter(mode: BridgeMode = currentBridgeMode()): PlatformAdapter {
  const adapter = loadedAdapters[mode];
  if (!adapter) {
    throw new Error(`Platform adapter "${mode}" is not loaded; await resolveBridgeMode() first.`);
  }
  return adapter;
}

export function getDesktopWindowControls() {
  return currentBridgeMode() === "wails" ? loadedAdapters.wails?.desktop?.windowControls : undefined;
}

export function setWebUITokenPromptHandler(handler: TokenPromptHandler) {
  tokenPromptHandler = handler;
  loadedAdapters.webui?.setTokenPromptHandler?.(handler);
}

export function onBridgeRuntimeReady(handler: () => void): () => void {
  if (isNativeHost()) {
    return () => {};
  }
  return loadedAdapters.wails?.desktop?.onRuntimeReady(handler) ?? (() => {});
}

export function subscribeDroppedSources(handler: () => void): () => void {
  return currentBridgeMode() === "wails" ? (loadedAdapters.wails?.desktop?.subscribeDroppedSources(handler) ?? (() => {})) : () => {};
}

export async function getPlatformSystemDarkMode(): Promise<boolean | null> {
  return (await (await loadPlatformAdapter()).getSystemDarkMode?.()) ?? null;
}

export function subscribePlatformSystemTheme(handler: (dark: boolean) => void): () => void {
  return loadedAdapters[currentBridgeMode()]?.subscribeSystemTheme?.(handler) ?? (() => {});
}

export function onPlatformSessionRefresh(handler: SessionRefreshHandler) {
  sessionRefreshHandler = handler;
  for (const adapter of Object.values(loadedAdapters)) {
    adapter?.setSessionRefreshHandler?.(handler);
  }
}

// resolveBridgeMode 在挂载前把通道定下来并按需加载对应适配器，只按「宿主身份」判断：
//
//   1. Capacitor 原生壳 → native
//   2. Wails 运行时已注入 → wails
//   3. 页面由 Wails 资源服务托管（wails.localhost / wails: 协议）→ 等运行时注入后走 wails
//   4. 其余页面 → webui
//
// 第 3 步的等待必须存在：Wails 桌面宿主的运行时在 navigationCompleted 之后才 execJS 注入
// （wails v3 internal/runtime/runtime.go 的 runtimeConfigReady），页面刚起来时
// isWailsRuntimeAvailable() 必然是 false。
export async function resolveBridgeMode(waitMs = WAILS_RUNTIME_WAIT_MS): Promise<BridgeMode> {
  let mode: BridgeMode;
  if (isNativeHost()) {
    mode = "native";
  } else if (isWailsRuntimeAvailable()) {
    mode = "wails";
  } else if (isWailsDesktopHost()) {
    await waitForWailsRuntime(waitMs);
    mode = currentBridgeMode();
  } else {
    bridgeFallback = "webui";
    mode = bridgeFallback;
  }
  await loadPlatformAdapter(mode);
  return mode;
}
