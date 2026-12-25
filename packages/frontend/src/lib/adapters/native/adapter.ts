import { commandResult, normalizeCommandResult } from "../../bridge/command";
import { normalizeNativePayload, normalizeProbeEvent } from "../../bridge/normalize";
import type { PathSelectionPayload } from "../../bridge/types";
import { toObjectRecord, toStringValue } from "../../bridge/values";
import { L } from "../../i18n";
import type { PlatformAdapter, PlatformMethodName, ProbeEventSubscriptionOptions } from "../types";
import { cfstNative, isNativePlatform, type CapacitorCfstPlugin } from "./plugin";

const BRIDGE_TRACE_ENABLED = true;
let nativeInitPromise: Promise<void> | null = null;

function bridgeTrace(event: string) {
  if (!BRIDGE_TRACE_ENABLED || !isNativePlatform()) {
    return;
  }
  const entry: Record<string, unknown> = { source: "frontend", event };
  cfstNative.Invoke({ command: "bridge.trace", payload_json: JSON.stringify(entry) }).catch(() => {
    // Best-effort trace; never breaks the main flow.
  });
}

export async function ensureNativeBridge() {
  if (!isNativePlatform()) {
    return;
  }
  if (!nativeInitPromise) {
    const currentInit = cfstNative
      .Init({})
      .then((value: unknown) => {
        const result = toObjectRecord(normalizeNativePayload(value));
        if (result.ok !== true) {
          throw new Error(toStringValue(result.message) || L("原生桥初始化失败。", "Native bridge initialization failed."));
        }
      })
      .catch((error: unknown) => {
        if (nativeInitPromise === currentInit) {
          nativeInitPromise = null;
        }
        bridgeTrace("bridge.init_failed");
        throw error;
      });
    nativeInitPromise = currentInit;
  }
  await nativeInitPromise;
}

export const nativeAdapter: PlatformAdapter = {
  mode: "native",

  async invokeCore<T>(command: string, payloadJSON: string) {
    await ensureNativeBridge();
    return normalizeCommandResult<T>(
      normalizeNativePayload(
        await cfstNative.Invoke({
          command,
          payload_json: payloadJSON,
        }),
      ),
    );
  },

  async invokePlatform<T>(method: PlatformMethodName, payload?: Record<string, unknown>) {
    await ensureNativeBridge();
    const fn = cfstNative[method] as (arg?: Record<string, unknown>) => Promise<unknown>;
    return normalizeCommandResult<T>(normalizeNativePayload(payload ? await fn(payload) : await fn()));
  },

  native: {
    async invokeCommand<T>(method: string, args: unknown[] | null, code: string, unsupportedMessage: string) {
      await ensureNativeBridge();
      const fn = cfstNative[method as keyof CapacitorCfstPlugin] as ((...params: unknown[]) => Promise<unknown>) | undefined;
      if (typeof fn === "function") {
        const raw = args ? await fn(...args) : await fn();
        return normalizeCommandResult<T>(normalizeNativePayload(raw));
      }
      return commandResult<T | null>(code, null, { message: unsupportedMessage, ok: false });
    },

    async setBackIntercept(enabled: boolean) {
      await ensureNativeBridge();
      if (typeof cfstNative.SetBackIntercept === "function") {
        await cfstNative.SetBackIntercept({ enabled });
      }
    },

    async setIdleTimerDisabled(enabled: boolean) {
      await ensureNativeBridge();
      if (typeof cfstNative.SetIdleTimerDisabled === "function") {
        await cfstNative.SetIdleTimerDisabled({ enabled });
      }
    },

    async setLanguage(locale: string) {
      await ensureNativeBridge();
      if (typeof cfstNative.SetLanguage === "function") {
        await cfstNative.SetLanguage({ locale });
      }
    },

    async setSurfaceTheme(dark: boolean, followSystem?: boolean) {
      await ensureNativeBridge();
      if (typeof cfstNative.SetSurfaceTheme === "function") {
        await cfstNative.SetSurfaceTheme({ dark, ...(followSystem !== undefined ? { followSystem } : {}) });
      }
    },

    async showNotification(title: string, body: string) {
      await ensureNativeBridge();
      if (typeof cfstNative.ShowNotification === "function") {
        return normalizeCommandResult(normalizeNativePayload(await cfstNative.ShowNotification({ title, body, sound: true })));
      }
      return commandResult("PLATFORM_NOTIFICATION_UNSUPPORTED", null, { message: L("当前环境不支持系统通知。", "System notifications are not supported here."), ok: false });
    },
  },

  async subscribeProbeEvents({ onEvent }: ProbeEventSubscriptionOptions) {
    await ensureNativeBridge();
    const handle = await cfstNative.addListener("probe:event", (payload: unknown) => {
      const event = normalizeProbeEvent(normalizeNativePayload(payload));
      if (event) {
        onEvent(event);
      }
    });
    return () => {
      void handle.remove();
    };
  },

  async selectPath(payload: Record<string, unknown>) {
    await ensureNativeBridge();
    return normalizeCommandResult<PathSelectionPayload>(normalizeNativePayload(await cfstNative.SelectPath(payload)));
  },

  async openPath(targetPath: string) {
    await ensureNativeBridge();
    const result = normalizeCommandResult(normalizeNativePayload(await cfstNative.OpenPath({ targetPath })));
    if (!result.ok) {
      throw new Error(result.message || L("打开路径失败。", "Failed to open path."));
    }
  },

  async openLogDirectory(payload: Record<string, unknown>) {
    await ensureNativeBridge();
    return normalizeCommandResult(normalizeNativePayload(await cfstNative.OpenLogDirectory(payload)));
  },

  async openReleasePage() {
    await ensureNativeBridge();
    return normalizeCommandResult(normalizeNativePayload(await cfstNative.OpenReleasePage()));
  },

  async consumeDroppedSources() {
    return commandResult<{ paths: string[] }>("SOURCES_DROPPED_EMPTY", { paths: [] });
  },

  async getSystemDarkMode() {
    await ensureNativeBridge();
    if (typeof cfstNative.GetSystemTheme !== "function") {
      return null;
    }
    try {
      const result = normalizeCommandResult<{ dark?: boolean }>(normalizeNativePayload(await cfstNative.GetSystemTheme()));
      if (!result.ok || !result.data || typeof result.data.dark !== "boolean") {
        return null;
      }
      return result.data.dark;
    } catch {
      return null;
    }
  },

  subscribeSystemTheme(handler: (dark: boolean) => void) {
    if (!isNativePlatform()) {
      return () => {};
    }
    let disposed = false;
    let listenerHandle: { remove: () => Promise<void> | void } | null = null;
    void ensureNativeBridge()
      .then(() =>
        cfstNative.addListener("system:theme_changed", (payload: unknown) => {
          if (disposed) {
            return;
          }
          const record = toObjectRecord(normalizeNativePayload(payload));
          if (typeof record.dark === "boolean") {
            handler(record.dark);
          }
        }),
      )
      .then((handle) => {
        if (disposed) {
          void handle.remove();
          return;
        }
        listenerHandle = handle;
      })
      .catch(() => undefined);
    return () => {
      disposed = true;
      void listenerHandle?.remove();
    };
  },
};
