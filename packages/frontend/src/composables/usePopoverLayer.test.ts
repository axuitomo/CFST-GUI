import { describe, expect, it } from "vitest";
import { computePopoverLayout } from "./usePopoverLayer";

function rect(left: number, top: number, right: number, bottom: number): DOMRect {
  return {
    bottom,
    height: bottom - top,
    left,
    right,
    top,
    width: right - left,
    x: left,
    y: top,
    toJSON: () => ({}),
  } as DOMRect;
}

describe("computePopoverLayout", () => {
  it("clamps within the default viewport margin", () => {
    const layout = computePopoverLayout(rect(0, 10, 80, 40), 200, 120, { align: "start", viewportHeight: 600, viewportWidth: 400 });
    expect(layout.left).toBe(8);
    expect(layout.top).toBe(46);
    expect(layout.maxHeight).toBe(546);
    expect(layout.placement).toBe("bottom");
  });

  it("keeps popovers out of side and bottom safe areas", () => {
    const safeArea = { bottom: 21, left: 44, right: 44, top: 24 };
    const start = computePopoverLayout(rect(0, 100, 80, 130), 300, 120, {
      align: "start",
      safeArea,
      viewportHeight: 390,
      viewportWidth: 844,
    });
    expect(start.left).toBe(44);
    const end = computePopoverLayout(rect(700, 100, 844, 130), 300, 120, {
      align: "end",
      safeArea,
      viewportHeight: 390,
      viewportWidth: 844,
    });
    expect(end.left).toBe(500);
  });

  it("subtracts the bottom safe area from the available height", () => {
    const layout = computePopoverLayout(rect(100, 10, 200, 40), 200, 500, {
      safeArea: { bottom: 21, left: 44, right: 44, top: 24 },
      viewportHeight: 600,
      viewportWidth: 844,
    });
    expect(layout.placement).toBe("bottom");
    expect(layout.maxHeight).toBe(600 - 21 - 46);
  });

  it("respects the top safe area and visual viewport offset when placing above", () => {
    const withSafeTop = computePopoverLayout(rect(100, 500, 200, 540), 200, 100, {
      preferredPlacement: "top",
      safeArea: { top: 24 },
      viewportHeight: 700,
      viewportWidth: 400,
    });
    expect(withSafeTop.placement).toBe("top");
    expect(withSafeTop.top).toBe(500 - 6 - 100);
    expect(withSafeTop.maxHeight).toBe(500 - 6 - 24);

    const topClamped = computePopoverLayout(rect(100, 200, 200, 240), 200, 100, {
      preferredPlacement: "top",
      viewportHeight: 300,
      viewportTop: 120,
      viewportWidth: 400,
    });
    expect(topClamped.placement).toBe("top");
    expect(topClamped.top).toBe(128);
    expect(topClamped.maxHeight).toBe(120);
  });
});
