import { describe, expect, it, vi } from "vitest";
import { canInterceptAndroidBack, dispatchAndroidBack, installAndroidBackBridge, registerAndroidBackHandler, registerAndroidGlobalLayer, registerAndroidSubLayer, runAndroidSubLayers } from "./useAndroidBackHandler";

describe("useAndroidBackHandler", () => {
  it("closes select picker before view handlers", () => {
    const closeSelectPicker = vi.fn();
    const sourcesHandler = vi.fn(() => true);
    const unregister = registerAndroidBackHandler("sources", sourcesHandler);
    try {
      expect(dispatchAndroidBack({ activeView: "sources", selectPickerOpen: true, closeSelectPicker })).toBe(true);
      expect(closeSelectPicker).toHaveBeenCalledTimes(1);
      expect(sourcesHandler).not.toHaveBeenCalled();
    } finally {
      unregister();
    }
  });

  it("runs global layers before select picker and supports results view", () => {
    const closeSelectPicker = vi.fn();
    const resultsHandler = vi.fn(() => true);
    const globalHandler = vi.fn(() => true);
    const unregisterView = registerAndroidBackHandler("results", resultsHandler);
    const unregisterGlobal = registerAndroidGlobalLayer(globalHandler);
    try {
      expect(dispatchAndroidBack({ activeView: "results", selectPickerOpen: true, closeSelectPicker })).toBe(true);
      expect(globalHandler).toHaveBeenCalledTimes(1);
      expect(closeSelectPicker).not.toHaveBeenCalled();
      expect(resultsHandler).not.toHaveBeenCalled();
    } finally {
      unregisterGlobal();
    }
    try {
      expect(dispatchAndroidBack({ activeView: "results", selectPickerOpen: false, closeSelectPicker })).toBe(true);
      expect(resultsHandler).toHaveBeenCalledTimes(1);
    } finally {
      unregisterView();
    }
  });

  it("dispatches only on sources and settings views", () => {
    const closeSelectPicker = vi.fn();
    const sourcesHandler = vi.fn(() => true);
    const unregister = registerAndroidBackHandler("sources", sourcesHandler);
    try {
      expect(dispatchAndroidBack({ activeView: "dashboard", selectPickerOpen: false, closeSelectPicker })).toBe(false);
      expect(dispatchAndroidBack({ activeView: "sources", selectPickerOpen: false, closeSelectPicker })).toBe(true);
      expect(sourcesHandler).toHaveBeenCalledTimes(1);
    } finally {
      unregister();
    }
  });

  it("runs sublayers in LIFO order and installs global bridge", () => {
    const stubWindow: Record<string, unknown> = {};
    vi.stubGlobal("window", stubWindow);
    const order: string[] = [];
    const unregisterFirst = registerAndroidSubLayer("settings", () => {
      order.push("first");
      return true;
    });
    const unregisterSecond = registerAndroidSubLayer("settings", () => {
      order.push("second");
      return true;
    });
    const uninstall = installAndroidBackBridge(() => runAndroidSubLayers("settings"));
    try {
      const bridge = stubWindow.__cfstHandleAndroidBack as (() => boolean) | undefined;
      expect(bridge?.()).toBe(true);
      expect(order).toEqual(["second"]);
    } finally {
      uninstall();
      unregisterSecond();
      unregisterFirst();
      expect(stubWindow.__cfstHandleAndroidBack).toBeUndefined();
      vi.unstubAllGlobals();
    }
  });

  it("canInterceptAndroidBack tracks overlays and non-dashboard tabs, and falls back to dashboard", () => {
    expect(canInterceptAndroidBack({ activeView: "dashboard", selectPickerOpen: false })).toBe(false);
    expect(canInterceptAndroidBack({ activeView: "dashboard", selectPickerOpen: true })).toBe(true);
    expect(canInterceptAndroidBack({ activeView: "settings", selectPickerOpen: false })).toBe(true);

    const unregisterGlobal = registerAndroidGlobalLayer(() => false);
    try {
      expect(canInterceptAndroidBack({ activeView: "dashboard", selectPickerOpen: false })).toBe(true);
    } finally {
      unregisterGlobal();
    }
    expect(canInterceptAndroidBack({ activeView: "dashboard", selectPickerOpen: false })).toBe(false);

    const fallbackToDashboard = vi.fn();
    expect(dispatchAndroidBack({ activeView: "results", selectPickerOpen: false, closeSelectPicker: vi.fn(), fallbackToDashboard })).toBe(true);
    expect(fallbackToDashboard).toHaveBeenCalledTimes(1);
  });
});
