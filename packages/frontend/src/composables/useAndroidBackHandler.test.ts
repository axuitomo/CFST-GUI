import { describe, expect, it, vi } from "vitest";
import { dispatchAndroidBack, installAndroidBackBridge, registerAndroidBackHandler, registerAndroidSubLayer, runAndroidSubLayers } from "./useAndroidBackHandler";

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
});
