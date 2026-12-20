import { nextTick, ref } from "vue";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const { queryResultHistory, migrateLegacyResultHistory } = vi.hoisted(() => ({
  queryResultHistory: vi.fn(),
  migrateLegacyResultHistory: vi.fn(),
}));

vi.mock("../lib/bridge", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../lib/bridge")>();
  return { ...actual, queryResultHistory };
});
vi.mock("../lib/results/history", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../lib/results/history")>();
  return { ...actual, migrateLegacyResultHistory };
});

import type { ProbeResult } from "../lib/bridge";
import type { ResultHistoryRecord } from "../lib/results/history";
import { useResultDisplay, type ResultDisplayDeps } from "./useResultDisplay";

const NOW = Date.UTC(2026, 0, 20, 12, 0, 0);

function row(address: string, colo: string): ProbeResult {
  return { address, colo, export_status: "", stage_status: "completed" };
}

function historyRecord(address: string, colo: string): ResultHistoryRecord {
  return {
    address,
    batch_id: "batch-old",
    colo,
    download_mbps: null,
    max_download_mbps: null,
    source_port: null,
    stage_status: "completed",
    tcp_latency_ms: 20,
    test_port: null,
    timestamp: NOW - 60_000,
    trace_latency_ms: null,
  };
}

function makeDeps(): ResultDisplayDeps {
  return {
    taskSnapshot: ref(null),
    resultWorkspaceTaskId: ref("batch-now"),
    resultRows: ref([]),
    resultIpFilter: ref("all"),
    resultOrder: ref("asc"),
    resultSortBy: ref("tcp"),
    resultsTotalCount: ref(0),
    appendLog: vi.fn(),
  };
}

async function flush() {
  for (let i = 0; i < 6; i += 1) {
    await Promise.resolve();
  }
  await nextTick();
}

describe("useResultDisplay", () => {
  beforeEach(() => {
    vi.useFakeTimers();
    vi.setSystemTime(NOW);
    vi.clearAllMocks();
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  it("coalesces concurrent history refreshes into one follow-up query", async () => {
    let resolveFirst: ((value: unknown) => void) | undefined;
    const first = new Promise((resolve) => {
      resolveFirst = resolve;
    });
    queryResultHistory.mockReturnValueOnce(first).mockResolvedValueOnce({ ok: true, data: { records: [historyRecord("2.2.2.2", "LAX")] } });

    const display = useResultDisplay(makeDeps());
    display.updateResultTimeRange("7d");
    display.updateResultTimeRange("30d");

    expect(queryResultHistory).toHaveBeenCalledTimes(1);
    resolveFirst?.({ ok: true, data: { records: [historyRecord("1.1.1.1", "HKG")] } });
    await flush();

    expect(queryResultHistory).toHaveBeenCalledTimes(2);
    expect(display.resultDisplay.value.rows.map((entry) => entry.address)).toEqual(["2.2.2.2"]);
  });

  it("clears the country filter when the selected country disappears", async () => {
    const deps = makeDeps();
    deps.resultRows.value = [row("1.1.1.1", "LAX")];
    const display = useResultDisplay(deps);
    await nextTick();

    display.updateResultCountryFilter("US");
    deps.resultRows.value = [row("2.2.2.2", "SIN")];
    await nextTick();

    expect(display.resultCountryFilter.value).toBe("");
    expect(display.resultDisplay.value.rows.map((entry) => entry.address)).toEqual(["2.2.2.2"]);
  });
});
