import { commandResult, normalizeCommandResult } from "../../bridge/command";
import { normalizeProbeEvent } from "../../bridge/normalize";
import { isObject, toStringValue } from "../../bridge/values";
import type { PlatformAdapter, PlatformMethodName, ProbeEventSubscriptionOptions } from "../types";
import { downloadBase64File, downloadBlobFile, openWebUIPath, selectWebUIPath } from "./files";
import { ensureWebUIToken, setWebUIAuthRefreshedHandler, setWebUITokenPromptHandler, webUIApp, webUIFetch, webUIJSON } from "./transport";

let lastWebUIEventId = "";
let lastWebUIEventToken = "";

export const webUIAdapter: PlatformAdapter = {
  mode: "webui",

  async invokeCore<T>(command: string, payloadJSON: string) {
    const response = await webUIFetch(`/api/command/${encodeURIComponent(command)}`, {
      body: payloadJSON,
      method: "POST",
    });
    return normalizeCommandResult<T>(await webUIJSON(response));
  },

  async invokePlatform<T>(method: PlatformMethodName, payload?: Record<string, unknown>) {
    return normalizeCommandResult<T>(await webUIApp(method, payload ?? {}));
  },

  async getEventSubscriptionKey() {
    return ensureWebUIToken();
  },

  resetEventCursor() {
    lastWebUIEventId = "";
  },

  downloadExportedFile(fileName: string, content: string, encoding: "utf8" | "base64", mimeType: string) {
    if (encoding === "base64") {
      downloadBase64File(fileName, content, mimeType);
      return;
    }
    downloadBlobFile(fileName, content, mimeType);
  },

  setSessionRefreshHandler(handler: (() => Promise<void>) | null) {
    setWebUIAuthRefreshedHandler(handler);
  },

  setTokenPromptHandler(handler: (() => Promise<string | null>) | null) {
    setWebUITokenPromptHandler(handler);
  },

  async subscribeProbeEvents({ onEvent, onTransportDrift, onTransportOpen }: ProbeEventSubscriptionOptions) {
    const token = await ensureWebUIToken();
    if (token !== lastWebUIEventToken) {
      lastWebUIEventId = "";
      lastWebUIEventToken = token;
    }
    const params = new URLSearchParams();
    if (token) {
      params.set("token", token);
    }
    if (lastWebUIEventId) {
      params.set("last_event_id", lastWebUIEventId);
    }
    const query = params.toString();
    const source = new EventSource(`/api/events/probe${query ? `?${query}` : ""}`);
    source.onopen = () => {
      onTransportOpen?.();
    };
    source.onmessage = (message) => {
      if (message.lastEventId) {
        lastWebUIEventId = message.lastEventId;
      }
      try {
        const event = normalizeProbeEvent(JSON.parse(message.data));
        if (event) {
          onEvent(event);
        }
      } catch {
        // Ignore malformed frames; the next valid event or snapshot reconciliation repairs state.
      }
    };
    source.onerror = () => {
      const closed = typeof EventSource !== "undefined" && typeof EventSource.CLOSED === "number" && source.readyState === EventSource.CLOSED;
      onTransportDrift?.({ closed });
    };
    return () => source.close();
  },

  selectPath(payload: Record<string, unknown>) {
    return selectWebUIPath(payload);
  },

  openPath(targetPath: string) {
    return openWebUIPath(targetPath);
  },

  async openLogDirectory(payload: Record<string, unknown>) {
    return normalizeCommandResult(await webUIApp("OpenLogDirectory", payload));
  },

  async openReleasePage() {
    const result = normalizeCommandResult(await webUIApp("OpenReleasePage"));
    const releaseUrl = toStringValue(isObject(result.data) ? result.data.release_url : "");
    if (releaseUrl) {
      window.open(releaseUrl, "_blank", "noopener,noreferrer");
    }
    return result;
  },

  async consumeDroppedSources() {
    return commandResult<{ paths: string[] }>("SOURCES_DROPPED_EMPTY", { paths: [] });
  },
};
