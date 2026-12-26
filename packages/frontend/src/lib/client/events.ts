import { getPlatformAdapter, onPlatformSessionRefresh } from "../adapters/registry";
import type { BridgeMode } from "../adapters/types";
import type { ProbeEventEnvelope } from "../bridge/types";

const WEBUI_RECONNECT_BASE_MS = 2000;
const WEBUI_RECONNECT_MAX_MS = 30000;
const WEBUI_RECONNECT_MAX_ATTEMPTS = 8;

const probeListeners = new Set<(event: ProbeEventEnvelope) => void>();
const probeTransportRecoveryListeners = new Set<() => void>();
let disposeRuntimeProbeListener: (() => void) | null = null;
let runtimeProbeMode: BridgeMode | null = null;
let runtimeProbeSubscriptionKey = "";
let runtimeProbeBindPromise: Promise<void> | null = null;
let runtimeProbeBindGeneration = 0;
let webUIReconnectTimer: ReturnType<typeof globalThis.setTimeout> | null = null;
let webUIReconnectAttempt = 0;
let webUINeedsReconcileOnOpen = false;

export interface ListenToProbeEventsOptions {
  onTransportRecovery?: () => void;
}

function clearWebUIReconnectTimer() {
  if (webUIReconnectTimer === null) {
    return;
  }
  globalThis.clearTimeout(webUIReconnectTimer);
  webUIReconnectTimer = null;
}

function resetWebUIReconnectState() {
  clearWebUIReconnectTimer();
  webUIReconnectAttempt = 0;
  webUINeedsReconcileOnOpen = false;
}

function emitTransportRecovery() {
  probeTransportRecoveryListeners.forEach((listener) => listener());
}

function scheduleWebUIReconnect() {
  if (webUIReconnectTimer !== null || webUIReconnectAttempt >= WEBUI_RECONNECT_MAX_ATTEMPTS) {
    return;
  }
  const delay = Math.min(WEBUI_RECONNECT_BASE_MS * 2 ** webUIReconnectAttempt, WEBUI_RECONNECT_MAX_MS);
  webUIReconnectAttempt += 1;
  webUIReconnectTimer = globalThis.setTimeout(() => {
    webUIReconnectTimer = null;
    if (probeListeners.size === 0 || getPlatformAdapter().mode !== "webui") {
      return;
    }
    void bindRuntimeProbeListener(true)
      .then(() => {
        emitTransportRecovery();
      })
      .catch(() => {
        if (probeListeners.size > 0 && getPlatformAdapter().mode === "webui") {
          scheduleWebUIReconnect();
        }
      });
  }, delay);
}

function buildIdempotentDisposer(dispose: () => void) {
  let disposed = false;
  return () => {
    if (disposed) {
      return;
    }
    disposed = true;
    dispose();
  };
}

function clearProbeRuntimeListener() {
  runtimeProbeBindGeneration += 1;
  runtimeProbeMode = null;
  runtimeProbeSubscriptionKey = "";
  clearWebUIReconnectTimer();
  if (!disposeRuntimeProbeListener) {
    return;
  }
  const dispose = disposeRuntimeProbeListener;
  disposeRuntimeProbeListener = null;
  dispose();
}

function emitProbeEvent(event: ProbeEventEnvelope) {
  probeListeners.forEach((listener) => listener(event));
}

// 绑定（或校正）底层适配器事件通道。通道选择依赖宿主身份（如桌面运行时延迟注入），
// 仅当通道或适配器订阅键（如 WebUI 访问令牌）发生变化时重绑，业务侧监听器集合保持不变。
function bindRuntimeProbeListener(force = false): Promise<void> {
  if (runtimeProbeBindPromise) {
    return runtimeProbeBindPromise.then(() => bindRuntimeProbeListener(force));
  }
  runtimeProbeBindPromise = (async () => {
    const adapter = getPlatformAdapter();
    const mode = adapter.mode;
    const subscriptionKey = adapter.getEventSubscriptionKey ? await adapter.getEventSubscriptionKey() : "";
    if (probeListeners.size === 0) {
      clearProbeRuntimeListener();
      resetWebUIReconnectState();
      return;
    }
    if (!force && disposeRuntimeProbeListener && runtimeProbeMode === mode && runtimeProbeSubscriptionKey === subscriptionKey) {
      return;
    }
    if (runtimeProbeMode !== null && (runtimeProbeMode !== mode || runtimeProbeSubscriptionKey !== subscriptionKey)) {
      adapter.resetEventCursor?.();
    }
    clearProbeRuntimeListener();
    const bindGeneration = runtimeProbeBindGeneration;

    const unsubscribe = await adapter.subscribeProbeEvents({
      onEvent: (event) => {
        if (mode === "webui") {
          clearWebUIReconnectTimer();
          webUIReconnectAttempt = 0;
        }
        emitProbeEvent(event);
      },
      onTransportOpen: () => {
        if (mode !== "webui") {
          return;
        }
        const shouldReconcile = webUINeedsReconcileOnOpen;
        resetWebUIReconnectState();
        if (shouldReconcile) {
          emitTransportRecovery();
        }
      },
      onTransportDrift: (info) => {
        if (getPlatformAdapter().mode !== mode) {
          void bindRuntimeProbeListener();
          return;
        }
        if (mode === "webui" && info?.closed) {
          const firstDrift = !webUINeedsReconcileOnOpen;
          webUINeedsReconcileOnOpen = true;
          scheduleWebUIReconnect();
          if (firstDrift) {
            emitTransportRecovery();
          }
        }
      },
    });
    if (probeListeners.size === 0 || runtimeProbeBindGeneration !== bindGeneration) {
      unsubscribe();
      return;
    }
    disposeRuntimeProbeListener = buildIdempotentDisposer(unsubscribe);
    runtimeProbeMode = mode;
    runtimeProbeSubscriptionKey = subscriptionKey;
  })();

  const currentBind = runtimeProbeBindPromise;
  currentBind
    .catch(() => {
      // 绑定失败（如 WebUI 令牌被取消）时清理半绑定状态，允许后续调用重新绑定。
      clearProbeRuntimeListener();
    })
    .finally(() => {
      if (runtimeProbeBindPromise === currentBind) {
        runtimeProbeBindPromise = null;
      }
    });
  return currentBind;
}

onPlatformSessionRefresh(async () => {
  if (probeListeners.size > 0) {
    resetWebUIReconnectState();
    await bindRuntimeProbeListener();
  }
});

export async function listenToProbeEvents(handler: (event: ProbeEventEnvelope) => void, options?: ListenToProbeEventsOptions) {
  probeListeners.add(handler);
  const recoveryHandler = options?.onTransportRecovery;
  if (recoveryHandler) {
    probeTransportRecoveryListeners.add(recoveryHandler);
  }
  try {
    await bindRuntimeProbeListener();
  } catch (error) {
    probeListeners.delete(handler);
    if (recoveryHandler) {
      probeTransportRecoveryListeners.delete(recoveryHandler);
    }
    throw error;
  }

  return () => {
    probeListeners.delete(handler);
    if (recoveryHandler) {
      probeTransportRecoveryListeners.delete(recoveryHandler);
    }
    if (probeListeners.size === 0) {
      clearProbeRuntimeListener();
      resetWebUIReconnectState();
    }
  };
}

// 在桌面运行时延迟就绪后调用：若启动竞态使事件通道误绑到 WebUI SSE，则在此切回真实的桌面事件通道。
// 幂等，通道无变化时为空操作。
export function rebindProbeEventListener() {
  return bindRuntimeProbeListener();
}
