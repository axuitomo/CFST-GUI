import { afterEach, describe, expect, it, vi } from "vitest";
import { copyTextToClipboard } from "./clipboard";

describe("copyTextToClipboard", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("falls back to execCommand when navigator.clipboard is unavailable", async () => {
    const textarea = {
      value: "",
      style: {} as CSSStyleDeclaration,
      setAttribute: vi.fn(),
      focus: vi.fn(),
      select: vi.fn(),
      setSelectionRange: vi.fn(),
      remove: vi.fn(),
    };
    const execCommand = vi.fn(() => true);
    const appendChild = vi.fn();

    vi.stubGlobal("navigator", {});
    vi.stubGlobal("document", {
      body: { appendChild },
      createElement: vi.fn(() => textarea),
      execCommand,
    });

    await expect(copyTextToClipboard("1.2.3.4")).resolves.toBe(true);
    expect(appendChild).toHaveBeenCalledWith(textarea);
    expect(textarea.value).toBe("1.2.3.4");
    expect(execCommand).toHaveBeenCalledWith("copy");
    expect(textarea.remove).toHaveBeenCalled();
  });
});
