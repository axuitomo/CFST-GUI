import { describe, expect, it } from "vitest";
import { isComposingInputEvent, isImeComposing } from "./ime";

function keyEvent(init: { isComposing?: boolean; keyCode?: number }): KeyboardEvent {
  return { isComposing: false, keyCode: 0, ...init } as unknown as KeyboardEvent;
}

describe("isImeComposing", () => {
  it("detects native composition flag and legacy keyCode 229", () => {
    expect(isImeComposing(keyEvent({ isComposing: true }))).toBe(true);
    expect(isImeComposing(keyEvent({ keyCode: 229 }))).toBe(true);
    expect(isImeComposing(keyEvent({}))).toBe(false);
  });
});

describe("isComposingInputEvent", () => {
  it("detects input events emitted during composition", () => {
    expect(isComposingInputEvent({ isComposing: true } as unknown as Event)).toBe(true);
    expect(isComposingInputEvent({ isComposing: false } as unknown as Event)).toBe(false);
    expect(isComposingInputEvent({} as unknown as Event)).toBe(false);
  });
});
