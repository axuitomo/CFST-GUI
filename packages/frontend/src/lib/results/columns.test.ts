import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { defaultResultDisplayColumns, isDefaultResultDisplayColumns, normalizeResultDisplayColumns, readResultDisplayColumns, RESULT_DISPLAY_COLUMNS_KEY, saveResultDisplayColumns, visibleResultDisplayColumnCount } from "./columns";

let store: Record<string, string> = {};

describe("resultDisplayColumns", () => {
  beforeEach(() => {
    store = {};
    vi.stubGlobal("window", {
      localStorage: {
        getItem: (key: string) => store[key] ?? null,
        setItem: (key: string, value: string) => {
          store[key] = value;
        },
      },
    });
  });

  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("defaults sourceDomain to hidden and all other 8 columns to visible", () => {
    const defaults = defaultResultDisplayColumns();
    expect(defaults).toEqual({
      avgSpeed: true,
      colo: true,
      country: true,
      maxSpeed: true,
      sourceDomain: false,
      sourcePort: true,
      tcp: true,
      testPort: true,
      trace: true,
    });
    expect(visibleResultDisplayColumnCount(defaults)).toBe(8);
    expect(isDefaultResultDisplayColumns(defaults)).toBe(true);
  });

  it("normalizes partial or invalid persisted values safely", () => {
    store[RESULT_DISPLAY_COLUMNS_KEY] = "{broken json";
    expect(readResultDisplayColumns()).toEqual(defaultResultDisplayColumns());

    const normalized = normalizeResultDisplayColumns({ sourceDomain: true, tcp: false });
    expect(normalized.sourceDomain).toBe(true);
    expect(normalized.tcp).toBe(false);
    expect(normalized.trace).toBe(true);
    expect(isDefaultResultDisplayColumns(normalized)).toBe(false);
    expect(visibleResultDisplayColumnCount(normalized)).toBe(8);
  });

  it("persists and reads back custom column visibility", () => {
    const custom = normalizeResultDisplayColumns({ sourceDomain: true, sourcePort: false, maxSpeed: false });
    saveResultDisplayColumns(custom);
    expect(readResultDisplayColumns()).toEqual(custom);
    expect(visibleResultDisplayColumnCount(custom)).toBe(7);
  });
});
