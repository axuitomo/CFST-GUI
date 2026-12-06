import { afterEach, describe, expect, it, vi } from "vitest";
import { buildCopyQueue, formatResultCopyTarget, normalizeCopyCount, readResultCopySettings, resolveCopyLimit, RESULT_COPY_SETTINGS_KEY, saveResultCopySettings } from "./copy";

describe("resultCopy", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("按档位截取并按展示顺序去重同一 IP，默认附带端口", () => {
    const rows = [
      { address: "1.1.1.1", test_port: 443 },
      { address: "2.2.2.2", source_port: 8443 },
      { address: "1.1.1.1", test_port: 443 },
      { address: "2606:4700::1", test_port: 2053 },
    ];

    expect(buildCopyQueue(rows, { customCount: 10, includePort: true, mode: "all" })).toEqual(["1.1.1.1:443", "2.2.2.2:8443", "[2606:4700::1]:2053"]);
    expect(buildCopyQueue(rows, { customCount: 10, includePort: false, mode: "5" })).toEqual(["1.1.1.1", "2.2.2.2", "2606:4700::1"]);
    expect(buildCopyQueue(rows, { customCount: 2, includePort: true, mode: "custom" })).toEqual(["1.1.1.1:443", "2.2.2.2:8443"]);
    expect(formatResultCopyTarget({ address: "1.1.1.1", source_port: 80, test_port: 443 }, true)).toBe("1.1.1.1:443");
    expect(formatResultCopyTarget({ address: "1.1.1.1", source_port: 80, test_port: null }, true)).toBe("1.1.1.1:80");
    expect(formatResultCopyTarget({ address: "2606:4700::1", test_port: 8443 }, true)).toBe("[2606:4700::1]:8443");
    expect(formatResultCopyTarget({ address: "1.1.1.1:443", test_port: 8443 }, true)).toBe("1.1.1.1:443");
    expect(formatResultCopyTarget({ address: "[2606:4700::1]:443", test_port: 8443 }, true)).toBe("[2606:4700::1]:443");
  });

  it("自定义数量限制在 1 到 9999", () => {
    expect(normalizeCopyCount(0)).toBe(10);
    expect(normalizeCopyCount("abc")).toBe(10);
    expect(normalizeCopyCount(1)).toBe(1);
    expect(normalizeCopyCount(50000)).toBe(9999);
    expect(resolveCopyLimit({ customCount: 9999, includePort: true, mode: "custom" })).toBe(9999);
    expect(resolveCopyLimit({ customCount: 10, includePort: false, mode: "all" })).toBe(0);
  });

  it("档位、自定义数量与带端口开关写入 localStorage 并回显（默认开启带端口）", () => {
    const store: Record<string, string> = {};
    vi.stubGlobal("window", {
      localStorage: {
        getItem: (key: string) => store[key] ?? null,
        setItem: (key: string, value: string) => {
          store[key] = value;
        },
      },
    });

    expect(readResultCopySettings()).toEqual({ customCount: 10, includePort: true, mode: "all" });
    saveResultCopySettings({ customCount: 321, includePort: false, mode: "custom" });
    expect(JSON.parse(store[RESULT_COPY_SETTINGS_KEY])).toEqual({ customCount: 321, includePort: false, mode: "custom" });
    expect(readResultCopySettings()).toEqual({ customCount: 321, includePort: false, mode: "custom" });

    store[RESULT_COPY_SETTINGS_KEY] = "not json";
    expect(readResultCopySettings()).toEqual({ customCount: 10, includePort: true, mode: "all" });
  });
});
