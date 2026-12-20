import { describe, expect, it } from "vitest";
import { ANDROID_KEYBOARD_DETECT_THRESHOLD_PX, computeAndroidViewportState, computeVisibleViewportBounds, shouldScrollFocusedControl, type AndroidViewportSample } from "./androidViewport";

function sample(overrides: Partial<AndroidViewportSample>): AndroidViewportSample {
  return { editing: false, innerHeight: 411, innerWidth: 914, visualTop: 0, visualHeight: 411, ...overrides };
}

describe("computeAndroidViewportState", () => {
  it("detects the keyboard when native insetHost shrinks the WebView", () => {
    const state = computeAndroidViewportState({ height: 411, width: 914 }, sample({ editing: true, innerHeight: 124, visualHeight: 124 }));
    expect(state.keyboardOpen).toBe(true);
    expect(state.baselineHeight).toBe(411);
  });

  it("treats a viewport change without a focused text control as rotation, not keyboard", () => {
    const state = computeAndroidViewportState({ height: 914, width: 411 }, sample({ editing: false, innerHeight: 411, innerWidth: 914, visualHeight: 411 }));
    expect(state.keyboardOpen).toBe(false);
    expect(state.baselineHeight).toBe(411);
    expect(state.baselineWidth).toBe(914);
  });

  it("resets baseline when width changes across rotation even while editing", () => {
    const state = computeAndroidViewportState({ height: 914, width: 411 }, sample({ editing: true, innerHeight: 380, innerWidth: 914, visualHeight: 380 }));
    expect(state.keyboardOpen).toBe(false);
    expect(state.baselineHeight).toBe(380);
    expect(state.baselineWidth).toBe(914);
  });

  it("keeps the baseline while editing so the shrink does not become the new normal", () => {
    const open = computeAndroidViewportState({ height: 411, width: 914 }, sample({ editing: true, innerHeight: 124, visualHeight: 124 }));
    const closed = computeAndroidViewportState({ height: open.baselineHeight, width: open.baselineWidth }, sample({ innerHeight: 411, visualHeight: 411 }));
    expect(open.keyboardOpen).toBe(true);
    expect(closed.keyboardOpen).toBe(false);
    expect(closed.baselineHeight).toBe(411);
  });

  it("recovers keyboardOpen to false when WebView grows back while input still retains focus", () => {
    const open = computeAndroidViewportState({ height: 860, width: 411 }, sample({ editing: true, innerHeight: 540, innerWidth: 411, visualHeight: 540 }));
    const closedWhileFocused = computeAndroidViewportState({ height: open.baselineHeight, width: open.baselineWidth }, sample({ editing: true, innerHeight: 860, innerWidth: 411, visualHeight: 860 }));
    expect(open.keyboardOpen).toBe(true);
    expect(closedWhileFocused.keyboardOpen).toBe(false);
    expect(closedWhileFocused.baselineHeight).toBe(860);
  });

  it("follows a taller viewport while editing instead of reporting a keyboard", () => {
    const state = computeAndroidViewportState(411, sample({ editing: true, innerHeight: 914, innerWidth: 411, visualHeight: 914 }));
    expect(state.keyboardOpen).toBe(false);
    expect(state.baselineHeight).toBe(914);
  });

  it("applies the threshold strictly", () => {
    const atThreshold = computeAndroidViewportState({ height: 411, width: 914 }, sample({ editing: true, innerHeight: 411 - ANDROID_KEYBOARD_DETECT_THRESHOLD_PX, visualHeight: 411 - ANDROID_KEYBOARD_DETECT_THRESHOLD_PX }));
    const overThreshold = computeAndroidViewportState({ height: 411, width: 914 }, sample({ editing: true, innerHeight: 411 - ANDROID_KEYBOARD_DETECT_THRESHOLD_PX - 1, visualHeight: 411 - ANDROID_KEYBOARD_DETECT_THRESHOLD_PX - 1 }));
    expect(atThreshold.keyboardOpen).toBe(false);
    expect(overThreshold.keyboardOpen).toBe(true);
  });

  it("does not guess a keyboard on the first sample taken while editing", () => {
    const state = computeAndroidViewportState(0, sample({ editing: true, innerHeight: 124, visualHeight: 124 }));
    expect(state.keyboardOpen).toBe(false);
    expect(state.baselineHeight).toBe(124);
  });
});

describe("shouldScrollFocusedControl", () => {
  const container = { top: 64, bottom: 520 };

  it("returns false when the focused input sits comfortably inside visible bounds", () => {
    expect(shouldScrollFocusedControl({ top: 180, bottom: 224 }, container)).toBe(false);
  });

  it("returns true when the focused input is clipped or covered at the bottom edge", () => {
    expect(shouldScrollFocusedControl({ top: 490, bottom: 534 }, container)).toBe(true);
    expect(shouldScrollFocusedControl({ top: 470, bottom: 510 }, container)).toBe(true);
  });

  it("returns true when the focused input is clipped or hugging the top edge", () => {
    expect(shouldScrollFocusedControl({ top: 50, bottom: 94 }, container)).toBe(true);
    expect(shouldScrollFocusedControl({ top: 70, bottom: 114 }, container)).toBe(true);
  });
});

describe("computeVisibleViewportBounds", () => {
  it("uses visualViewport bounds when the iOS keyboard overlays the WebView", () => {
    expect(computeVisibleViewportBounds({ innerHeight: 844, visualHeight: 500, visualTop: 0 })).toEqual({ top: 0, bottom: 500 });
  });

  it("keeps the full layout viewport when the visual viewport is unavailable", () => {
    expect(computeVisibleViewportBounds({ innerHeight: 844 })).toEqual({ top: 0, bottom: 844 });
  });

  it("accounts for visual viewport offset when the page is panned", () => {
    expect(computeVisibleViewportBounds({ innerHeight: 844, visualHeight: 500, visualTop: 120 })).toEqual({ top: 120, bottom: 620 });
  });

  it("does not exceed the layout viewport bottom", () => {
    expect(computeVisibleViewportBounds({ innerHeight: 500, visualHeight: 500, visualTop: 0 })).toEqual({ top: 0, bottom: 500 });
    expect(computeVisibleViewportBounds({ innerHeight: 500, visualHeight: 400, visualTop: 200 })).toEqual({ top: 200, bottom: 500 });
  });
});
