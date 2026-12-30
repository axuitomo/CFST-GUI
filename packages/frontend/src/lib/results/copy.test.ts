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
    expect(formatResultCopyTarget({ address: "[2606:4700::1", test_port: 443 }, true)).toBe("[2606:4700::1]:443");
  });

  it("支持端口、速度（最高/平均）、地区码与中文国家备注组合，并按目标地址去重", () => {
    const sample = {
      address: "1.1.1.1",
      colo: "hkg",
      download_mbps: 18.2,
      max_download_mbps: 24.68,
      source_port: 80,
      test_port: 443,
    };

    expect(
      formatResultCopyTarget(sample, {
        includeChineseCountry: true,
        includeColo: true,
        includePort: true,
        includeSpeed: true,
        speedSource: "max",
      }),
    ).toBe("1.1.1.1:443#HKG-中国香港-24.68MB/s");

    expect(
      formatResultCopyTarget(sample, {
        includeChineseCountry: true,
        includeColo: true,
        includePort: false,
        includeSpeed: true,
        speedSource: "avg",
      }),
    ).toBe("1.1.1.1#HKG-中国香港-18.20MB/s");

    expect(
      formatResultCopyTarget(sample, {
        includeChineseCountry: true,
        includeColo: false,
        includePort: true,
        includeSpeed: false,
      }),
    ).toBe("1.1.1.1:443#中国香港");

    expect(
      formatResultCopyTarget(
        { address: "2606:4700::1", colo: "ZZZ", download_mbps: 0, max_download_mbps: null, test_port: 8443 },
        {
          includeChineseCountry: true,
          includeColo: true,
          includePort: true,
          includeSpeed: true,
          speedSource: "max",
        },
      ),
    ).toBe("[2606:4700::1]:8443#ZZZ");

    expect(
      formatResultCopyTarget(
        { address: "2606:4700::1", colo: "N/A", download_mbps: null, max_download_mbps: null, test_port: 8443 },
        {
          includeChineseCountry: true,
          includeColo: true,
          includePort: true,
          includeSpeed: true,
          speedSource: "max",
        },
      ),
    ).toBe("[2606:4700::1]:8443");

    expect(
      buildCopyQueue(
        [
          { address: "1.1.1.1", colo: "HKG", download_mbps: 10, max_download_mbps: 20, test_port: 443 },
          { address: "1.1.1.1", colo: "HKG", download_mbps: 8, max_download_mbps: 15, test_port: 443 },
          { address: "2.2.2.2", colo: "NRT", download_mbps: 12, max_download_mbps: null, source_port: 8443 },
        ],
        {
          customCount: 10,
          includeChineseCountry: true,
          includeColo: true,
          includePort: true,
          includeSpeed: true,
          mode: "all",
          speedSource: "max",
        },
      ),
    ).toEqual(["1.1.1.1:443#HKG-中国香港-20.00MB/s", "2.2.2.2:8443#NRT-日本-12.00MB/s"]);
  });

  it("自定义数量限制在 1 到 9999", () => {
    expect(normalizeCopyCount(0)).toBe(10);
    expect(normalizeCopyCount("abc")).toBe(10);
    expect(normalizeCopyCount(1)).toBe(1);
    expect(normalizeCopyCount(50000)).toBe(9999);
    expect(resolveCopyLimit({ customCount: 9999, mode: "custom" })).toBe(9999);
    expect(resolveCopyLimit({ customCount: 10, mode: "all" })).toBe(0);
  });

  it("档位、自定义数量与复制格式选项写入 localStorage 并兼容旧版配置", () => {
    const store: Record<string, string> = {};
    vi.stubGlobal("window", {
      localStorage: {
        getItem: (key: string) => store[key] ?? null,
        setItem: (key: string, value: string) => {
          store[key] = value;
        },
      },
    });

    expect(readResultCopySettings()).toEqual({
      customCount: 10,
      includeChineseCountry: false,
      includeColo: false,
      includePort: true,
      includeSpeed: false,
      mode: "all",
      speedSource: "max",
    });

    store[RESULT_COPY_SETTINGS_KEY] = JSON.stringify({ customCount: 50, includePort: false, mode: "custom" });
    expect(readResultCopySettings()).toEqual({
      customCount: 50,
      includeChineseCountry: false,
      includeColo: false,
      includePort: false,
      includeSpeed: false,
      mode: "custom",
      speedSource: "max",
    });

    saveResultCopySettings({
      customCount: 321,
      includeChineseCountry: true,
      includeColo: true,
      includePort: false,
      includeSpeed: true,
      mode: "custom",
      speedSource: "avg",
    });
    expect(JSON.parse(store[RESULT_COPY_SETTINGS_KEY])).toEqual({
      customCount: 321,
      includeChineseCountry: true,
      includeColo: true,
      includePort: false,
      includeSpeed: true,
      mode: "custom",
      speedSource: "avg",
    });
    expect(readResultCopySettings()).toEqual({
      customCount: 321,
      includeChineseCountry: true,
      includeColo: true,
      includePort: false,
      includeSpeed: true,
      mode: "custom",
      speedSource: "avg",
    });

    store[RESULT_COPY_SETTINGS_KEY] = "not json";
    expect(readResultCopySettings()).toEqual({
      customCount: 10,
      includeChineseCountry: false,
      includeColo: false,
      includePort: true,
      includeSpeed: false,
      mode: "all",
      speedSource: "max",
    });
  });
});
