import { afterEach, describe, expect, it, vi } from "vitest";
import { formatTimestampLocal } from "./time";

describe("formatTimestampLocal", () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("passes the parsed timestamp date to timezone offset formatting instead of now", () => {
    const target = new Date("2026-07-01T12:00:00Z");
    const spy = vi.spyOn(Date.prototype, "getTimezoneOffset").mockImplementation(function (this: Date) {
      return this.getTime() === target.getTime() ? -480 : 0;
    });
    const formatted = formatTimestampLocal(target.toISOString(), { includeOffset: true });
    expect(formatted.endsWith("UTC+08:00")).toBe(true);
    expect(spy).toHaveBeenCalled();
  });
});
