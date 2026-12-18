import { beforeEach, describe, expect, it, vi } from "vitest";
import { nextTick, ref } from "vue";

const { listDnsRecords, listDnsSubdomains } = vi.hoisted(() => ({ listDnsRecords: vi.fn(), listDnsSubdomains: vi.fn() }));

vi.mock("../lib/bridge", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../lib/bridge")>();
  return { ...actual, listDnsRecords, listDnsSubdomains };
});

import { createDnsProviderForm } from "../lib/dns/providerForm";
import { createDefaultSettingsForm } from "../lib/config/settingsForm";
import { useDnsRecords, type DnsRecordsDeps } from "./useDnsRecords";

function makeDeps(overrides: Partial<DnsRecordsDeps> = {}) {
  const settings = createDefaultSettingsForm();
  settings.dnsProviders = [
    {
      ...createDnsProviderForm("cloudflare", 0),
      id: "cf-1",
      label: "",
      apiToken: "tok",
      zoneId: "zone-1",
      recordName: "probe.example.com",
    },
  ];
  return {
    deps: {
      settings,
      buildConfigSnapshot: () => ({}) as never,
      appendLog: vi.fn(),
      showToast: vi.fn(),
      setStatus: vi.fn(),
      pushActivity: vi.fn(),
      navigateTo: vi.fn(),
      selectedView: () => "dns",
      ...overrides,
    } as DnsRecordsDeps,
    settings,
  };
}

describe("useDnsRecords", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    listDnsRecords.mockResolvedValue({ ok: true, message: "", warnings: [], data: { records: [{ name: "a.example.com", type: "A", value: "1.2.3.4", ttl: 60 }] } });
    listDnsSubdomains.mockResolvedValue({ ok: true, message: "", warnings: [], data: { subdomains: [] } });
  });

  it("custom 作用域空名称：跳转 DNS 页并提示，不发请求", async () => {
    const { deps } = makeDeps();
    const api = useDnsRecords(deps);
    api.dnsReadScope.value = "custom";
    api.dnsReadName.value = "  ";
    await api.fetchDnsRecords();
    expect(deps.navigateTo).toHaveBeenCalledWith("dns");
    expect(listDnsRecords).not.toHaveBeenCalled();
  });

  it("读取成功：payload 条件字段 + 记录归一 + 条数提示", async () => {
    const { deps } = makeDeps();
    const api = useDnsRecords(deps);
    api.dnsReadScope.value = "custom";
    api.dnsReadName.value = " probe.example.com ";
    api.dnsRecordType.value = "A";
    await api.fetchDnsRecords();
    const payload = listDnsRecords.mock.calls[0][0];
    expect(payload.scope).toBe("custom");
    expect(payload.name).toBe("probe.example.com");
    expect(payload.record_type).toBe("A");
    expect(payload.provider_id).toBe("cf-1"); // watch 回退选中唯一平台
    expect(api.dnsRecords.value.length).toBe(1);
    expect(deps.showToast).toHaveBeenCalledWith("已同步 1 条记录", "info");
    expect(api.isLoadingDns.value).toBe(false);
  });

  it("分流规则读与后端回报的 Zone 域名", async () => {
    const { deps } = makeDeps();
    const api = useDnsRecords(deps);
    listDnsRecords.mockResolvedValue({
      ok: true,
      message: "Read 2 Cloudflare DNS records matching jp.example.com, us.example.com.",
      warnings: [],
      data: { scope: "routes", zone_name: "Example.com.", records: [{ name: "jp.example.com", type: "A", value: "1.1.1.1", ttl: 60 }] },
    });
    api.dnsReadScope.value = "routes";
    await api.fetchDnsRecords();
    const payload = listDnsRecords.mock.calls[0][0];
    expect(payload.scope).toBe("routes");
    expect(payload.name).toBeUndefined();
    expect(api.dnsZoneNames.value["cf-1"]).toBe("example.com");
    expect(api.dnsReadZoneName.value).toBe("example.com");
  });

  it("非 dnshe 平台不触发子域名读取", async () => {
    const { deps } = makeDeps();
    const api = useDnsRecords(deps);
    await api.loadDnsProviderSubdomains("cf-1", true);
    expect(listDnsSubdomains).not.toHaveBeenCalled();
  });

  it("DNSHE 子域名最长根域匹配解析记录名", () => {
    const { deps, settings } = makeDeps();
    settings.dnsProviders = [{ ...createDnsProviderForm("dnshe", 0), id: "he-1", label: "", apiToken: "tok", subdomain: "free.hr", recordName: "ignored" }];
    const api = useDnsRecords(deps);
    api.dnsSubdomainsByProvider.value = {
      "he-1": [
        { full_domain: "a.free.hr", id: 1, rootdomain: "free.hr", status: "active", subdomain: "a" },
        { full_domain: "b.free.hr", id: 2, rootdomain: "free.hr", status: "active", subdomain: "b" },
      ],
    };
    const entry = settings.dnsProviders[0];
    expect(api.dnsProviderZoneName(entry)).toBe("free.hr");
    // 子域名已是完整域名时，记录名以表单 recordName 优先。
    expect(api.dnsProviderResolvedRecordName(entry)).toBe("ignored");
    // DNSHE 无子域名数据时同样回退表单值。
    api.dnsSubdomainsByProvider.value = {};
    expect(api.dnsProviderResolvedRecordName(entry)).toBe("ignored");
  });

  it("读取平台 watch：当前选中失效时回退到首个已就绪平台", () => {
    const { deps, settings } = makeDeps();
    settings.dnsProviders.push({ ...settings.dnsProviders[0], id: "cf-2", enabled: false });
    const api = useDnsRecords(deps);
    expect(api.dnsReadProviderId.value).toBe("cf-1");
  });

  it("fetchDnsRecords：切换平台或切离 dns 页后丢弃过期响应", async () => {
    let resolveFirst!: (value: unknown) => void;
    let resolveSecond!: (value: unknown) => void;
    listDnsRecords
      .mockImplementationOnce(
        () =>
          new Promise((resolve) => {
            resolveFirst = resolve;
          }),
      )
      .mockImplementationOnce(
        () =>
          new Promise((resolve) => {
            resolveSecond = resolve;
          }),
      );

    const currentView = ref("dns");
    const { deps, settings } = makeDeps({ selectedView: () => currentView.value });
    settings.dnsProviders.push({ ...settings.dnsProviders[0], id: "cf-2", recordName: "other.example.com" });
    const api = useDnsRecords(deps);

    const firstFetch = api.fetchDnsRecords();
    api.dnsReadProviderId.value = "cf-2";
    await nextTick();
    resolveFirst({ ok: true, message: "", warnings: [], data: { records: [{ name: "stale.example.com", type: "A", value: "9.9.9.9", ttl: 60 }] } });
    await firstFetch;
    expect(api.dnsRecords.value).toEqual([]);
    expect(api.isLoadingDns.value).toBe(false);

    const secondFetch = api.fetchDnsRecords();
    currentView.value = "dashboard";
    await nextTick();
    resolveSecond({ ok: true, message: "", warnings: [], data: { records: [{ name: "late.example.com", type: "A", value: "8.8.8.8", ttl: 60 }] } });
    await secondFetch;
    expect(api.dnsRecords.value).toEqual([]);
    expect(api.isLoadingDns.value).toBe(false);
  });

  it("loadDnsProviderSubdomains：乱序返回时丢弃旧响应", async () => {
    let resolveFirst!: (value: unknown) => void;
    let resolveSecond!: (value: unknown) => void;
    listDnsSubdomains
      .mockImplementationOnce(
        () =>
          new Promise((resolve) => {
            resolveFirst = resolve;
          }),
      )
      .mockImplementationOnce(
        () =>
          new Promise((resolve) => {
            resolveSecond = resolve;
          }),
      );

    const { deps, settings } = makeDeps({ selectedView: () => "settings" });
    settings.dnsProviders = [{ ...createDnsProviderForm("dnshe", 0), id: "he-1", label: "", apiToken: "tok", subdomain: "a", recordName: "" }];
    const api = useDnsRecords(deps);

    const first = api.loadDnsProviderSubdomains("he-1", true);
    const second = api.loadDnsProviderSubdomains("he-1", true);
    resolveSecond({ ok: true, message: "", warnings: [], data: { subdomains: [{ full_domain: "new.free.hr", id: 2, rootdomain: "free.hr", status: "active", subdomain: "new" }] } });
    await second;
    expect(api.dnsSubdomainsByProvider.value["he-1"]?.map((s) => s.subdomain)).toEqual(["new"]);

    resolveFirst({ ok: true, message: "", warnings: [], data: { subdomains: [{ full_domain: "old.free.hr", id: 1, rootdomain: "free.hr", status: "active", subdomain: "old" }] } });
    await first;
    expect(api.dnsSubdomainsByProvider.value["he-1"]?.map((s) => s.subdomain)).toEqual(["new"]);
    expect(api.dnsSubdomainsLoading.value["he-1"]).toBe(false);
  });

  it("进入 settings 页时对已有凭据的启用 DNSHE 自动拉取子域名，缺少凭据时不发请求", async () => {
    listDnsSubdomains.mockResolvedValue({
      ok: true,
      message: "",
      warnings: [],
      data: { subdomains: [{ full_domain: "alpha.free.hr", id: 1, rootdomain: "free.hr", status: "active", subdomain: "alpha" }] },
    });

    const currentView = ref("dashboard");
    const { deps, settings } = makeDeps({ selectedView: () => currentView.value });
    settings.dnsProviders = [
      { ...createDnsProviderForm("dnshe", 0), id: "he-ready", maskedKey: "cfsd_***", maskedSecret: "***", subdomain: "", recordName: "" },
      { ...createDnsProviderForm("dnshe", 1), id: "he-blank", apiKey: "", apiSecret: "", subdomain: "", recordName: "" },
    ];
    const api = useDnsRecords(deps);
    expect(listDnsSubdomains).not.toHaveBeenCalled();

    currentView.value = "settings";
    await nextTick();
    await vi.waitFor(() => {
      expect(listDnsSubdomains).toHaveBeenCalledTimes(1);
    });
    expect(listDnsSubdomains.mock.calls[0][0].provider_id).toBe("he-ready");
    expect(api.dnsSubdomainsByProvider.value["he-ready"]?.map((s) => s.subdomain)).toEqual(["alpha"]);
    expect(api.dnsSubdomainsByProvider.value["he-blank"]).toBeUndefined();
  });
});
