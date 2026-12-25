import { isObject, toStringValue } from "../../bridge/values";
import { L } from "../../i18n";

// WEBUI_HEALTH_TIMEOUT_MS 是 /api/health 探测的上限：探测只在首个 WebUI 请求前发生，
// 但没有上限时，「接受连接却不回包」的代理或负载均衡会让它永久挂起，界面停在加载中且
// 没有任何提示（fetch 默认不带超时）。
const WEBUI_HEALTH_TIMEOUT_MS = 3000;
const WEBUI_TOKEN_STORAGE_KEY = "cfst-webui-token";

let webUIAuthRequiredPromise: Promise<boolean> | null = null;
let tokenRefreshPromise: Promise<string> | null = null;
let lastNotifiedToken = "";
let authRefreshedHandler: (() => Promise<void>) | null = null;
let tokenPromptHandler: (() => Promise<string | null>) | null = null;

export class WebUIRequestError extends Error {
  status: number;

  constructor(message: string, status: number) {
    super(message);
    this.name = "WebUIRequestError";
    this.status = status;
  }
}

export function setWebUIAuthRefreshedHandler(handler: (() => Promise<void>) | null) {
  authRefreshedHandler = handler;
}

export function setWebUITokenPromptHandler(handler: (() => Promise<string | null>) | null) {
  tokenPromptHandler = handler;
}

// webUIAuthRequired 判断「这个页面是不是 CFST WebUI 服务托管的，并且要求访问令牌」：只有
// /api/health 返回 JSON 且带服务自述字段 service=cfst-webui 才算。静态兜底页不能算：只看
// HTTP 状态会在普通静态托管或 dev 代理下给出错误的令牌结论。
function webUIAuthRequired() {
  if (!webUIAuthRequiredPromise) {
    const pending = fetch("/api/health", {
      cache: "no-store",
      signal: AbortSignal.timeout(WEBUI_HEALTH_TIMEOUT_MS),
    })
      .then(async (response) => {
        if (response.status >= 500) {
          throw new Error(`health check failed with ${response.status}`);
        }
        if (!response.ok || !response.headers.get("content-type")?.includes("application/json")) {
          return false;
        }
        const payload = await response.json();
        return isObject(payload) && payload.service === "cfst-webui" && Boolean(payload.auth_required);
      })
      .catch(() => {
        if (webUIAuthRequiredPromise === pending) {
          webUIAuthRequiredPromise = null;
        }
        return false;
      });
    webUIAuthRequiredPromise = pending;
  }
  return webUIAuthRequiredPromise;
}

function refreshWebUITokenSingleFlight(rejectedToken: string): Promise<string> {
  if (!tokenRefreshPromise) {
    const pending = (async () => {
      const currentToken = (localStorage.getItem(WEBUI_TOKEN_STORAGE_KEY) || "").trim();
      if (currentToken && currentToken !== rejectedToken) {
        return currentToken;
      }
      localStorage.removeItem(WEBUI_TOKEN_STORAGE_KEY);
      lastNotifiedToken = "";
      // 令牌被拒时重探一次：首次探测可能失败过，或服务端刚开启令牌要求。
      webUIAuthRequiredPromise = null;
      return ensureWebUIToken();
    })().finally(() => {
      if (tokenRefreshPromise === pending) {
        tokenRefreshPromise = null;
      }
    });
    tokenRefreshPromise = pending;
  }
  return tokenRefreshPromise;
}

export async function ensureWebUIToken() {
  if (!(await webUIAuthRequired())) {
    return "";
  }
  let token = localStorage.getItem(WEBUI_TOKEN_STORAGE_KEY) || "";
  while (!token.trim()) {
    const entered = tokenPromptHandler ? await tokenPromptHandler() : typeof window !== "undefined" && typeof window.prompt === "function" ? window.prompt(L("请输入 CFST WebUI 访问令牌", "Enter CFST WebUI access token")) : null;
    token = entered || "";
    if (!token.trim()) {
      throw new Error(L("缺少 WebUI 访问令牌。", "Missing WebUI access token."));
    }
  }
  localStorage.setItem(WEBUI_TOKEN_STORAGE_KEY, token.trim());
  return token.trim();
}

export async function webUIFetch(path: string, init: RequestInit = {}, retry = true, tokenOverride?: string): Promise<Response> {
  const headers = new Headers(init.headers || {});
  if (!headers.has("Content-Type") && init.body) {
    headers.set("Content-Type", "application/json");
  }
  const token = tokenOverride !== undefined ? tokenOverride : await ensureWebUIToken();
  if (token) {
    headers.set("Authorization", `Bearer ${token}`);
  }
  const response = await fetch(path, {
    ...init,
    headers,
  });
  if (response.status === 401 && retry) {
    const refreshedToken = await refreshWebUITokenSingleFlight(token);
    const retried = await webUIFetch(path, init, false, refreshedToken);
    if (authRefreshedHandler && refreshedToken && lastNotifiedToken !== refreshedToken) {
      lastNotifiedToken = refreshedToken;
      try {
        await authRefreshedHandler();
      } catch {
        lastNotifiedToken = "";
      }
    }
    return retried;
  }
  if (!response.ok) {
    if (response.status === 401 && token && localStorage.getItem(WEBUI_TOKEN_STORAGE_KEY) === token) {
      localStorage.removeItem(WEBUI_TOKEN_STORAGE_KEY);
      lastNotifiedToken = "";
    }
    let message = L(`WebUI 请求失败 (${response.status})`, `WebUI request failed (${response.status})`);
    try {
      const body = await response.json();
      if (isObject(body) && body.message) {
        message = toStringValue(body.message);
      }
    } catch {
      // Keep the status-based message when the response is not JSON.
    }
    throw new WebUIRequestError(message, response.status);
  }
  return response;
}

export async function webUIJSON<T>(response: Response): Promise<T> {
  const contentType = response.headers.get("content-type") || "";
  if (!contentType.includes("application/json")) {
    throw new Error(L("WebUI 返回了非 JSON 响应，请检查 API 地址和服务版本。", "WebUI returned a non-JSON response; check API URL and server version."));
  }
  return (await response.json()) as T;
}

export async function webUIApp<T = unknown>(method: string, payload: Record<string, unknown> = {}) {
  const response = await webUIFetch(`/api/platform/${encodeURIComponent(method)}`, {
    body: JSON.stringify(payload),
    method: "POST",
  });
  return await webUIJSON<T>(response);
}
