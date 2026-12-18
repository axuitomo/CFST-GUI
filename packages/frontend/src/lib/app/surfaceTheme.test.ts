import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const nativeSurface = vi.hoisted(() => ({ setNativeSurfaceTheme: vi.fn(async () => undefined) }));

vi.mock("../bridge", () => ({
  setNativeSurfaceTheme: nativeSurface.setNativeSurfaceTheme,
}));

function stubBrowserStorage() {
  const store = new Map<string, string>();
  vi.stubGlobal("window", {
    localStorage: {
      getItem: (key: string) => store.get(key) ?? null,
      setItem: (key: string, value: string) => {
        store.set(key, value);
      },
    },
  });
  return store;
}

describe("applySurfaceTheme", () => {
  beforeEach(() => {
    nativeSurface.setNativeSurfaceTheme.mockClear();
  });

  afterEach(() => {
    vi.unstubAllGlobals();
    vi.resetModules();
  });

  it("caches the resolved mode and notifies the Android surface only on change", async () => {
    const store = stubBrowserStorage();
    const { applySurfaceTheme } = await import("./surfaceTheme");

    applySurfaceTheme("light");
    applySurfaceTheme("light");

    expect(nativeSurface.setNativeSurfaceTheme).toHaveBeenCalledTimes(1);
    expect(nativeSurface.setNativeSurfaceTheme).toHaveBeenCalledWith(false);
    expect(store.get("cfst.surface-theme")).toBe("light");

    applySurfaceTheme("dark");

    expect(nativeSurface.setNativeSurfaceTheme).toHaveBeenCalledTimes(2);
    expect(nativeSurface.setNativeSurfaceTheme).toHaveBeenLastCalledWith(true);
    expect(store.get("cfst.surface-theme")).toBe("dark");
  });

  it("keeps working when the page has no web storage", async () => {
    vi.stubGlobal("window", {});
    const { applySurfaceTheme } = await import("./surfaceTheme");

    applySurfaceTheme("dark");

    expect(nativeSurface.setNativeSurfaceTheme).toHaveBeenCalledWith(true);
  });

  it("records themeMode and passes followSystem flag to Android surface bridge", async () => {
    const store = stubBrowserStorage();
    const { applySurfaceTheme } = await import("./surfaceTheme");

    applySurfaceTheme("dark", "auto_system_time");

    expect(store.get("cfst.surface-theme")).toBe("dark");
    expect(store.get("cfst.theme-mode")).toBe("auto_system_time");
    expect(nativeSurface.setNativeSurfaceTheme).toHaveBeenLastCalledWith(true, true);
  });
});
