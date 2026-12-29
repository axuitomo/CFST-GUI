import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { dismissVisualGuidesPrompt, readVisualGuidesState, setVisualGuidesEnabled, syncVisualGuidesFromStorage, VISUAL_GUIDES_STORAGE_KEY, visualGuidesEnabled, visualGuidesPrompted } from "./useVisualGuides";

describe("useVisualGuides", () => {
  const store = new Map<string, string>();

  beforeEach(() => {
    store.clear();
    vi.stubGlobal("window", {
      localStorage: {
        getItem: (key: string) => store.get(key) ?? null,
        removeItem: (key: string) => {
          store.delete(key);
        },
        setItem: (key: string, value: string) => {
          store.set(key, value);
        },
      },
    });
    syncVisualGuidesFromStorage();
  });

  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("defaults to disabled and unprompted when storage is empty or corrupted", () => {
    expect(readVisualGuidesState()).toEqual({ enabled: false, prompted: false });
    expect(visualGuidesEnabled.value).toBe(false);
    expect(visualGuidesPrompted.value).toBe(false);

    store.set(VISUAL_GUIDES_STORAGE_KEY, "{broken-json");
    syncVisualGuidesFromStorage();
    expect(visualGuidesEnabled.value).toBe(false);
    expect(visualGuidesPrompted.value).toBe(false);
  });

  it("marks prompted permanently when user enables, disables, or dismisses", () => {
    setVisualGuidesEnabled(true);
    expect(visualGuidesEnabled.value).toBe(true);
    expect(visualGuidesPrompted.value).toBe(true);
    expect(JSON.parse(store.get(VISUAL_GUIDES_STORAGE_KEY) || "{}")).toEqual({ enabled: true, prompted: true });

    setVisualGuidesEnabled(false);
    expect(visualGuidesEnabled.value).toBe(false);
    expect(visualGuidesPrompted.value).toBe(true);

    store.clear();
    syncVisualGuidesFromStorage();
    expect(visualGuidesPrompted.value).toBe(false);

    dismissVisualGuidesPrompt();
    expect(visualGuidesEnabled.value).toBe(false);
    expect(visualGuidesPrompted.value).toBe(true);
    expect(JSON.parse(store.get(VISUAL_GUIDES_STORAGE_KEY) || "{}")).toEqual({ enabled: false, prompted: true });
  });
});
