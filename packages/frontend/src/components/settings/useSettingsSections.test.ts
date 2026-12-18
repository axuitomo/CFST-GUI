import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { useSettingsSections } from "./useSettingsSections";

const LEGACY_KEY = "cfst.settings.expandedSections.v1";

describe("useSettingsSections transient expansion", () => {
  const store = new Map<string, string>();
  const removeItem = vi.fn((key: string) => {
    store.delete(key);
  });
  const setItem = vi.fn((key: string, value: string) => {
    store.set(key, value);
  });

  beforeEach(() => {
    store.clear();
    removeItem.mockClear();
    setItem.mockClear();
    vi.stubGlobal("window", {
      localStorage: {
        getItem: (key: string) => store.get(key) ?? null,
        removeItem,
        setItem,
      },
    });
  });

  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("starts every entry collapsed and clears the legacy persisted state", () => {
    store.set(LEGACY_KEY, JSON.stringify({ updates: true }));

    const sections = useSettingsSections();

    expect(sections.isOpen("updates")).toBe(false);
    expect(removeItem).toHaveBeenCalledWith(LEGACY_KEY);
    expect(store.has(LEGACY_KEY)).toBe(false);
  });

  it("keeps expansion local to the current visit without writing it back to storage", () => {
    const firstVisit = useSettingsSections();
    firstVisit.syncOpen("updates", { currentTarget: { open: true } } as unknown as Event);
    expect(firstVisit.isOpen("updates")).toBe(true);
    expect(firstVisit.isMounted("updates")).toBe(true);
    expect(setItem).not.toHaveBeenCalled();

    const secondVisit = useSettingsSections();
    expect(secondVisit.isOpen("updates")).toBe(false);
    expect(secondVisit.isMounted("updates")).toBe(false);
  });
});
