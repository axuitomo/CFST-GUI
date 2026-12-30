import { afterEach, describe, expect, it, vi } from "vitest";
import { DASHBOARD_CACHE_STORAGE_KEY, MAX_DASHBOARD_CACHE_BYTES, readDashboardCache, writeDashboardCache, type DashboardCache } from "./dashboardCache";

function stubBrowserStorage() {
  const store = new Map<string, string>();
  vi.stubGlobal("window", {
    localStorage: {
      getItem: (key: string) => store.get(key) ?? null,
      removeItem: (key: string) => store.delete(key),
      setItem: (key: string, value: string) => {
        store.set(key, value);
      },
    },
  });
  return store;
}

const sample: DashboardCache = {
  activityFeed: [{ count: 2, detail: "已恢复最近一次任务快照。", title: "已恢复历史结果", ts: "2026-08-06T00:00:00Z" }],
  status: { detail: "已恢复最近一次任务快照和结果。", title: "已恢复历史结果", tone: "completed" },
  summary: { accepted: 300, exported: 12, failed: 4, filtered: 9, invalid: 2, passed: 12, processed: 300, total: 300 },
  taskSnapshot: { status: "completed", task_id: "task-a", updated_at: "2026-08-06T00:00:00Z" },
  updatedAt: "2026-08-06T00:00:00Z",
};

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("dashboardCache", () => {
  it("round-trips the last known board state including source profile chip summaries", () => {
    stubBrowserStorage();
    const withChips: DashboardCache = {
      ...sample,
      sourceProfileChips: {
        activeProfileId: "original",
        items: [{ count: 2, id: "original", name: "原输入组" }],
      },
    };

    writeDashboardCache(withChips);

    expect(readDashboardCache()).toEqual(withChips);
  });

  it("ignores malformed, foreign and value-less payloads", () => {
    const store = stubBrowserStorage();

    store.set(DASHBOARD_CACHE_STORAGE_KEY, "{not json");
    expect(readDashboardCache()).toBeNull();

    store.set(DASHBOARD_CACHE_STORAGE_KEY, JSON.stringify({ status: { title: "x" } }));
    expect(readDashboardCache()).toBeNull();

    store.set(DASHBOARD_CACHE_STORAGE_KEY, JSON.stringify({ activityFeed: [], status: {}, summary: {}, updatedAt: "2026-08-06T00:00:00Z" }));
    expect(readDashboardCache()).toBeNull();

    store.delete(DASHBOARD_CACHE_STORAGE_KEY);
    expect(readDashboardCache()).toBeNull();
  });

  it("coerces partial payloads into a usable board state", () => {
    const store = stubBrowserStorage();
    store.set(
      DASHBOARD_CACHE_STORAGE_KEY,
      JSON.stringify({
        activityFeed: [{ title: "保留" }, { detail: "" }, "drop", { title: "x", detail: "y", ts: 7 }],
        status: { title: "运行中", tone: "not-a-tone" },
        summary: { processed: 12.9, total: -4, failed: "3" },
        taskSnapshot: { status: "running" },
        updatedAt: "2026-08-06T00:00:00Z",
      }),
    );

    expect(readDashboardCache()).toEqual({
      activityFeed: [
        { count: 1, detail: "", title: "保留", ts: "" },
        { count: 1, detail: "y", title: "x", ts: "" },
      ],
      status: { detail: "", title: "运行中", tone: "idle" },
      summary: { accepted: 0, exported: 0, failed: 3, filtered: 0, invalid: 0, passed: 0, processed: 12, total: 0 },
      taskSnapshot: null,
      updatedAt: "2026-08-06T00:00:00Z",
    });
  });

  it("survives a page without web storage", () => {
    vi.stubGlobal("window", {});

    expect(readDashboardCache()).toBeNull();
    expect(() => writeDashboardCache(sample)).not.toThrow();
  });

  it("prunes malformed or oversized entries and drops bulky taskSnapshot on write", () => {
    const store = stubBrowserStorage();

    store.set(DASHBOARD_CACHE_STORAGE_KEY, "{not json");
    expect(readDashboardCache()).toBeNull();
    expect(store.has(DASHBOARD_CACHE_STORAGE_KEY)).toBe(false);

    store.set(DASHBOARD_CACHE_STORAGE_KEY, "x".repeat(MAX_DASHBOARD_CACHE_BYTES + 1));
    expect(readDashboardCache()).toBeNull();
    expect(store.has(DASHBOARD_CACHE_STORAGE_KEY)).toBe(false);

    writeDashboardCache({
      ...sample,
      taskSnapshot: { status: "completed", task_id: "huge", updated_at: "2026-08-06T00:00:00Z", failure_summary: { message: "b".repeat(MAX_DASHBOARD_CACHE_BYTES) } } as never,
    });
    const saved = readDashboardCache();
    expect(saved?.taskSnapshot).toBeNull();
    expect(saved?.status).toEqual(sample.status);
  });

  it("persists stageFunnel and downgrades stale running status to stopped on read", () => {
    stubBrowserStorage();
    writeDashboardCache({
      ...sample,
      stageFunnel: {
        stage0_pool: { durationMs: 0, failed: 6, input: 96, key: "stage0_pool", passed: 90, processed: 96, reasons: [{ count: 6, label: "过滤" }], skipped: 0, status: "done" },
        stage1_tcp: { durationMs: 0, failed: 61, input: 90, key: "stage1_tcp", passed: 29, processed: 90, reasons: [{ count: 47, label: "TCP 无响应" }], skipped: 0, status: "running" },
        stage2_trace: { durationMs: 0, failed: 0, input: 0, key: "stage2_trace", passed: 0, processed: 0, reasons: [], skipped: 0, status: "idle" },
        stage3_get: { durationMs: 0, failed: 0, input: 0, key: "stage3_get", passed: 0, processed: 0, reasons: [], skipped: 0, status: "idle" },
      },
    });
    const saved = readDashboardCache();
    expect(saved?.stageFunnel?.stage0_pool.passed).toBe(90);
    expect(saved?.stageFunnel?.stage1_tcp.status).toBe("stopped");
    expect(saved?.stageFunnel?.stage1_tcp.reasons).toEqual([{ count: 47, label: "TCP 无响应" }]);
  });
});
