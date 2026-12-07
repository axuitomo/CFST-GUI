// 主题解析与刷新（重构计划 §4.2）：从 App.vue 原样迁出。
// 解析口径：light/dark 直用；auto_system_time 优先宿主原生系统主题与媒体查询；auto_time 按 UTC 偏移的本地时钟窗口。
// 60s 轮询兜底时钟跨窗；安装/拆卸保持 App 生命周期钩子内的原有语句顺序。
import { getPlatformSystemDarkMode, subscribePlatformSystemTheme } from "../lib/bridge";
import { applySurfaceTheme } from "../lib/app/surfaceTheme";
import type { SettingsForm } from "../lib/config/settingsForm";
import { currentMinutesInUTCOffset } from "../lib/app/time";
import { parseClockMinutes } from "../lib/app/valueCoerce";

const DARK_MEDIA_QUERY = "(prefers-color-scheme: dark)";

type LegacyMediaQueryList = MediaQueryList & {
  addListener?: (listener: (event: MediaQueryListEvent) => void) => void;
  removeListener?: (listener: (event: MediaQueryListEvent) => void) => void;
};

export function useTheme(settings: SettingsForm) {
  let themeMediaQuery: LegacyMediaQueryList | null = null;
  let themeTimer: number | undefined;
  let trackingInstalled = false;
  let nativeSystemDark: boolean | null = null;
  let unsubscribeNativeTheme: (() => void) | null = null;
  let nativeRefreshSeq = 0;

  function currentSystemMediaQuery(): LegacyMediaQueryList | null {
    const query = window.matchMedia?.(DARK_MEDIA_QUERY) as LegacyMediaQueryList | undefined;
    if (!query || query.media === "not all") {
      return null;
    }
    return query;
  }

  function timeFallbackTheme() {
    const current = currentMinutesInUTCOffset(settings.utcOffsetMinutes);
    const lightStart = parseClockMinutes(settings.themeLightStart, 7 * 60);
    const darkStart = parseClockMinutes(settings.themeDarkStart, 19 * 60);
    if (lightStart <= darkStart) {
      return current >= darkStart || current < lightStart ? "dark" : "light";
    }
    return current >= darkStart && current < lightStart ? "dark" : "light";
  }

  function resolvedThemeMode() {
    if (settings.themeMode === "light" || settings.themeMode === "dark") {
      return settings.themeMode;
    }
    if (settings.themeMode === "auto_system_time" && trackingInstalled) {
      if (nativeSystemDark !== null) {
        return nativeSystemDark ? "dark" : "light";
      }
      const liveQuery = currentSystemMediaQuery() ?? (themeMediaQuery && themeMediaQuery.media !== "not all" ? themeMediaQuery : null);
      if (liveQuery) {
        return liveQuery.matches ? "dark" : "light";
      }
    }
    return timeFallbackTheme();
  }

  function applyThemeMode() {
    const mode = resolvedThemeMode();
    document.documentElement.dataset.theme = mode;
    document.documentElement.classList.toggle("dark", mode === "dark");
    applySurfaceTheme(mode, settings.themeMode);
  }

  function syncNativeSystemTheme() {
    if (typeof getPlatformSystemDarkMode !== "function") {
      return;
    }
    const seq = ++nativeRefreshSeq;
    void getPlatformSystemDarkMode()
      .then((dark) => {
        if (!trackingInstalled || seq !== nativeRefreshSeq || dark === null) {
          return;
        }
        if (nativeSystemDark === dark) {
          return;
        }
        nativeSystemDark = dark;
        if (settings.themeMode === "auto_system_time") {
          applyThemeMode();
        }
      })
      .catch(() => undefined);
  }

  function handleMediaQueryChange(event?: MediaQueryListEvent) {
    if (typeof event?.matches === "boolean" && nativeSystemDark !== null) {
      nativeSystemDark = event.matches;
    }
    applyThemeMode();
    syncNativeSystemTheme();
  }

  function handleSystemThemeRefresh() {
    applyThemeMode();
    syncNativeSystemTheme();
  }

  function handleVisibilityChange() {
    if (typeof document !== "undefined" && document.visibilityState === "hidden") {
      return;
    }
    handleSystemThemeRefresh();
  }

  function scheduleThemeRefresh() {
    handleSystemThemeRefresh();
    if (themeTimer !== undefined) {
      window.clearTimeout(themeTimer);
    }
    themeTimer = window.setTimeout(scheduleThemeRefresh, 60_000);
  }

  function detachThemeMediaListener() {
    if (themeMediaQuery?.removeEventListener) {
      themeMediaQuery.removeEventListener("change", handleMediaQueryChange);
    } else {
      themeMediaQuery?.removeListener?.(handleMediaQueryChange);
    }
    window.removeEventListener?.("focus", handleSystemThemeRefresh);
    window.removeEventListener?.("pageshow", handleSystemThemeRefresh);
    if (typeof document !== "undefined") {
      document.removeEventListener?.("visibilitychange", handleVisibilityChange);
    }
    unsubscribeNativeTheme?.();
    unsubscribeNativeTheme = null;
    nativeSystemDark = null;
    nativeRefreshSeq += 1;
    trackingInstalled = false;
  }

  function installThemeTracking() {
    detachThemeMediaListener();
    trackingInstalled = true;
    themeMediaQuery = currentSystemMediaQuery();
    if (themeMediaQuery?.addEventListener) {
      themeMediaQuery.addEventListener("change", handleMediaQueryChange);
    } else {
      themeMediaQuery?.addListener?.(handleMediaQueryChange);
    }
    if (typeof subscribePlatformSystemTheme === "function") {
      unsubscribeNativeTheme = subscribePlatformSystemTheme((dark) => {
        if (!trackingInstalled) {
          return;
        }
        nativeSystemDark = dark;
        if (settings.themeMode === "auto_system_time") {
          applyThemeMode();
        }
      });
    }
    window.addEventListener?.("focus", handleSystemThemeRefresh);
    window.addEventListener?.("pageshow", handleSystemThemeRefresh);
    if (typeof document !== "undefined") {
      document.addEventListener?.("visibilitychange", handleVisibilityChange);
    }
    scheduleThemeRefresh();
  }

  function stopThemeRefreshTimer() {
    if (themeTimer !== undefined) {
      window.clearTimeout(themeTimer);
      themeTimer = undefined;
    }
  }

  return { applyThemeMode, detachThemeMediaListener, installThemeTracking, stopThemeRefreshTimer };
}
