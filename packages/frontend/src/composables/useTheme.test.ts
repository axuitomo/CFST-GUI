import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createDefaultSettingsForm } from "../lib/config/settingsForm";

const nativeSurface = vi.hoisted(() => ({
  getPlatformSystemDarkMode: vi.fn(async () => null as boolean | null),
  setAndroidSurfaceTheme: vi.fn(async () => undefined),
  subscribePlatformSystemTheme: vi.fn<(handler: (dark: boolean) => void) => () => void>(() => () => undefined),
}));

vi.mock("../lib/bridge", () => ({
  getPlatformSystemDarkMode: nativeSurface.getPlatformSystemDarkMode,
  setAndroidSurfaceTheme: nativeSurface.setAndroidSurfaceTheme,
  subscribePlatformSystemTheme: nativeSurface.subscribePlatformSystemTheme,
}));

function stubDom(matches: boolean, options: { legacyListenerOnly?: boolean; media?: string } = {}) {
  const toggle = vi.fn();
  const docListeners = new Map<string, Set<() => void>>();
  const winListeners = new Map<string, Set<() => void>>();
  const documentStub = {
    addEventListener: vi.fn((event: string, fn: () => void) => {
      if (!docListeners.has(event)) docListeners.set(event, new Set());
      docListeners.get(event)!.add(fn);
    }),
    documentElement: { classList: { toggle }, dataset: {} as Record<string, string> },
    removeEventListener: vi.fn((event: string, fn: () => void) => {
      docListeners.get(event)?.delete(fn);
    }),
    visibilityState: "visible" as DocumentVisibilityState,
  };
  const mediaQuery: {
    addEventListener?: ReturnType<typeof vi.fn>;
    addListener?: ReturnType<typeof vi.fn>;
    matches: boolean;
    media?: string;
    removeEventListener?: ReturnType<typeof vi.fn>;
    removeListener?: ReturnType<typeof vi.fn>;
  } = {
    matches,
    ...(options.media !== undefined ? { media: options.media } : {}),
    ...(options.legacyListenerOnly ? { addListener: vi.fn(), removeListener: vi.fn() } : { addEventListener: vi.fn(), removeEventListener: vi.fn() }),
  };
  const store = new Map<string, string>();
  const windowStub = {
    addEventListener: vi.fn((event: string, fn: () => void) => {
      if (!winListeners.has(event)) winListeners.set(event, new Set());
      winListeners.get(event)!.add(fn);
    }),
    clearTimeout: (id: number) => clearTimeout(id),
    localStorage: {
      getItem: (key: string) => store.get(key) ?? null,
      setItem: (key: string, value: string) => {
        store.set(key, value);
      },
    },
    matchMedia: vi.fn(() => mediaQuery),
    removeEventListener: vi.fn((event: string, fn: () => void) => {
      winListeners.get(event)?.delete(fn);
    }),
    setTimeout: (fn: () => void, ms: number) => setTimeout(fn, ms),
  };
  vi.stubGlobal("document", documentStub);
  vi.stubGlobal("window", windowStub);
  return {
    dataset: documentStub.documentElement.dataset,
    dispatchDocumentEvent: (event: string) => {
      for (const fn of docListeners.get(event) ?? []) fn();
    },
    dispatchWindowEvent: (event: string) => {
      for (const fn of winListeners.get(event) ?? []) fn();
    },
    documentStub,
    mediaQuery,
    toggle,
  };
}

async function freshTheme() {
  vi.resetModules();
  const { useTheme } = await import("./useTheme");
  return useTheme;
}

describe("useTheme", () => {
  beforeEach(() => {
    vi.useFakeTimers();
    nativeSurface.getPlatformSystemDarkMode.mockReset();
    nativeSurface.getPlatformSystemDarkMode.mockResolvedValue(null);
    nativeSurface.setAndroidSurfaceTheme.mockClear();
    nativeSurface.subscribePlatformSystemTheme.mockReset();
    nativeSurface.subscribePlatformSystemTheme.mockReturnValue(() => undefined);
  });
  afterEach(() => {
    vi.useRealTimers();
    vi.unstubAllGlobals();
  });

  it("light/dark 直用并同步 dataset 与 dark class", async () => {
    const { dataset, toggle } = stubDom(false);
    const useTheme = await freshTheme();
    const settings = createDefaultSettingsForm();
    const { applyThemeMode } = useTheme(settings);
    settings.themeMode = "light";
    applyThemeMode();
    expect(dataset.theme).toBe("light");
    expect(toggle).toHaveBeenLastCalledWith("dark", false);
    settings.themeMode = "dark";
    applyThemeMode();
    expect(dataset.theme).toBe("dark");
    expect(toggle).toHaveBeenLastCalledWith("dark", true);
  });

  it("auto_system_time 跟随系统偏好", async () => {
    const { dataset } = stubDom(true);
    const useTheme = await freshTheme();
    const settings = createDefaultSettingsForm();
    settings.themeMode = "auto_system_time";
    const { installThemeTracking } = useTheme(settings);
    installThemeTracking();
    expect(dataset.theme).toBe("dark");
  });

  it("auto_system_time 未安装监听时回退时钟窗口（原 App 行为）", async () => {
    const { dataset } = stubDom(true);
    const useTheme = await freshTheme();
    const settings = createDefaultSettingsForm();
    settings.themeMode = "auto_system_time";
    settings.utcOffsetMinutes = 0;
    const { applyThemeMode } = useTheme(settings);
    vi.setSystemTime(new Date("2026-01-15T12:00:00Z"));
    applyThemeMode();
    expect(dataset.theme).toBe("light");
  });

  it("auto_time 按时钟窗口判定，支持跨午夜窗口", async () => {
    const { dataset } = stubDom(false);
    const useTheme = await freshTheme();
    const settings = createDefaultSettingsForm();
    settings.themeMode = "auto_time";
    settings.utcOffsetMinutes = 0;
    settings.themeLightStart = "07:00";
    settings.themeDarkStart = "19:00";
    const { applyThemeMode } = useTheme(settings);
    vi.setSystemTime(new Date("2026-01-15T12:00:00Z"));
    applyThemeMode();
    expect(dataset.theme).toBe("light");
    vi.setSystemTime(new Date("2026-01-15T20:00:00Z"));
    applyThemeMode();
    expect(dataset.theme).toBe("dark");
    settings.themeLightStart = "22:00";
    settings.themeDarkStart = "06:00";
    vi.setSystemTime(new Date("2026-01-15T12:00:00Z"));
    applyThemeMode();
    expect(dataset.theme).toBe("dark");
  });

  it("install 注册偏好监听并启动 60s 轮询", async () => {
    const { dataset, mediaQuery } = stubDom(false);
    const useTheme = await freshTheme();
    const settings = createDefaultSettingsForm();
    settings.themeMode = "light";
    const { installThemeTracking } = useTheme(settings);
    installThemeTracking();
    expect(mediaQuery.addEventListener).toHaveBeenCalledWith("change", expect.any(Function));
    expect(dataset.theme).toBe("light");
    settings.themeMode = "dark";
    vi.advanceTimersByTime(60_000);
    expect(dataset.theme).toBe("dark");
  });

  it("detach 移除监听，stop 停掉轮询", async () => {
    const { dataset, mediaQuery } = stubDom(false);
    const useTheme = await freshTheme();
    const settings = createDefaultSettingsForm();
    settings.themeMode = "light";
    const { detachThemeMediaListener, installThemeTracking, stopThemeRefreshTimer } = useTheme(settings);
    installThemeTracking();
    detachThemeMediaListener();
    stopThemeRefreshTimer();
    expect(mediaQuery.removeEventListener).toHaveBeenCalledWith("change", expect.any(Function));
    settings.themeMode = "dark";
    vi.advanceTimersByTime(120_000);
    expect(dataset.theme).toBe("light");
  });

  it("auto_system_time 在 matchMedia 不可用 (not all) 时回退时钟窗口", async () => {
    const { dataset } = stubDom(false, { media: "not all" });
    const useTheme = await freshTheme();
    const settings = createDefaultSettingsForm();
    settings.themeMode = "auto_system_time";
    settings.utcOffsetMinutes = 0;
    settings.themeLightStart = "07:00";
    settings.themeDarkStart = "19:00";
    vi.setSystemTime(new Date("2026-01-15T22:00:00Z"));
    const { installThemeTracking } = useTheme(settings);
    installThemeTracking();
    expect(dataset.theme).toBe("dark");
  });

  it("auto_system_time 在 focus 和 visibilitychange 时立即重读系统偏好", async () => {
    const { dataset, dispatchDocumentEvent, dispatchWindowEvent, documentStub, mediaQuery } = stubDom(false);
    const useTheme = await freshTheme();
    const settings = createDefaultSettingsForm();
    settings.themeMode = "auto_system_time";
    const { installThemeTracking } = useTheme(settings);
    installThemeTracking();
    expect(dataset.theme).toBe("light");

    mediaQuery.matches = true;
    dispatchWindowEvent("focus");
    expect(dataset.theme).toBe("dark");

    mediaQuery.matches = false;
    documentStub.visibilityState = "hidden";
    dispatchDocumentEvent("visibilitychange");
    expect(dataset.theme).toBe("dark");

    documentStub.visibilityState = "visible";
    dispatchDocumentEvent("visibilitychange");
    expect(dataset.theme).toBe("light");

    mediaQuery.matches = true;
    dispatchWindowEvent("pageshow");
    expect(dataset.theme).toBe("dark");
  });

  it("auto_system_time 优先响应宿主原生主题查询与推送（即使 matchMedia 为浅色）", async () => {
    const { dataset } = stubDom(false);
    let pushNativeTheme: ((dark: boolean) => void) | undefined;
    const unsubscribe = vi.fn();
    nativeSurface.getPlatformSystemDarkMode.mockResolvedValueOnce(true);
    nativeSurface.subscribePlatformSystemTheme.mockImplementationOnce((handler) => {
      pushNativeTheme = handler;
      return unsubscribe;
    });

    const useTheme = await freshTheme();
    const settings = createDefaultSettingsForm();
    settings.themeMode = "auto_system_time";
    const { applyThemeMode, detachThemeMediaListener, installThemeTracking } = useTheme(settings);
    installThemeTracking();
    await Promise.resolve();
    await Promise.resolve();
    expect(dataset.theme).toBe("dark");
    expect(nativeSurface.setAndroidSurfaceTheme).toHaveBeenLastCalledWith(true, true);

    pushNativeTheme?.(false);
    expect(dataset.theme).toBe("light");
    expect(nativeSurface.setAndroidSurfaceTheme).toHaveBeenLastCalledWith(false, true);

    settings.themeMode = "dark";
    applyThemeMode();
    expect(dataset.theme).toBe("dark");
    pushNativeTheme?.(false);
    expect(dataset.theme).toBe("dark");

    detachThemeMediaListener();
    expect(unsubscribe).toHaveBeenCalledTimes(1);
  });

  it("支持旧版 MediaQueryList addListener/removeListener 回退", async () => {
    const { mediaQuery } = stubDom(false, { legacyListenerOnly: true });
    const useTheme = await freshTheme();
    const settings = createDefaultSettingsForm();
    const { detachThemeMediaListener, installThemeTracking } = useTheme(settings);
    installThemeTracking();
    expect(mediaQuery.addListener).toHaveBeenCalledWith(expect.any(Function));
    detachThemeMediaListener();
    expect(mediaQuery.removeListener).toHaveBeenCalledWith(expect.any(Function));
  });
});
