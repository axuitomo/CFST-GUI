import { beforeEach, describe, expect, it, vi } from "vitest";
import { setWebUIAuthRefreshedHandler, setWebUITokenPromptHandler, webUIFetch } from "./transport";

const STORAGE_KEY = "cfst-webui-token";

function createMemoryStorage(): Storage {
  const store = new Map<string, string>();
  return {
    get length() {
      return store.size;
    },
    clear: () => store.clear(),
    getItem: (key: string) => store.get(key) ?? null,
    key: (index: number) => Array.from(store.keys())[index] ?? null,
    removeItem: (key: string) => {
      store.delete(key);
    },
    setItem: (key: string, value: string) => {
      store.set(key, String(value));
    },
  };
}

describe("webUIFetch auth refresh", () => {
  beforeEach(() => {
    vi.stubGlobal("localStorage", createMemoryStorage());
    setWebUIAuthRefreshedHandler(null);
    setWebUITokenPromptHandler(null);
    vi.restoreAllMocks();
  });

  function jsonResponse(body: unknown, status = 200) {
    return new Response(JSON.stringify(body), {
      headers: { "content-type": "application/json" },
      status,
    });
  }

  it("does not clear a newly refreshed token on a stale 401 and keeps 200 if handler throws", async () => {
    localStorage.setItem(STORAGE_KEY, "old-token");
    const prompt = vi.fn().mockResolvedValue("new-token");
    setWebUITokenPromptHandler(prompt);
    const refreshed = vi.fn().mockRejectedValueOnce(new Error("boom")).mockResolvedValue(undefined);
    setWebUIAuthRefreshedHandler(refreshed);

    let staleC = true;
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
        if (String(input) === "/api/health") {
          return jsonResponse({ auth_required: true, service: "cfst-webui" });
        }
        const auth = new Headers(init?.headers).get("Authorization");
        if (auth === "Bearer old-token") {
          return jsonResponse({ message: "unauthorized" }, 401);
        }
        if (String(input) === "/api/c" && staleC) {
          staleC = false;
          return jsonResponse({ message: "unauthorized" }, 401);
        }
        return jsonResponse({ ok: true }, 200);
      }),
    );

    const [a, b] = await Promise.all([webUIFetch("/api/a"), webUIFetch("/api/b")]);
    expect(a.status).toBe(200);
    expect(b.status).toBe(200);
    expect(prompt).toHaveBeenCalledTimes(1);
    expect(localStorage.getItem(STORAGE_KEY)).toBe("new-token");
    expect(refreshed).toHaveBeenCalledTimes(1);

    // Next 401 retries the handler because the rejected call reset lastNotifiedToken.
    const c = await webUIFetch("/api/c");
    expect(c.status).toBe(200);
    expect(refreshed).toHaveBeenCalledTimes(2);
  });

  it("passes the single-flight refreshed token directly on retry without re-prompting", async () => {
    localStorage.setItem(STORAGE_KEY, "old-token");
    const prompt = vi.fn().mockResolvedValue("wrong-token");
    setWebUITokenPromptHandler(prompt);

    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: RequestInfo | URL) => {
        if (String(input) === "/api/health") {
          return jsonResponse({ auth_required: true, service: "cfst-webui" });
        }
        return jsonResponse({ message: "unauthorized" }, 401);
      }),
    );

    const results = await Promise.allSettled([webUIFetch("/api/a"), webUIFetch("/api/b")]);
    expect(results.every((entry) => entry.status === "rejected")).toBe(true);
    expect(prompt).toHaveBeenCalledTimes(1);
  });
});
