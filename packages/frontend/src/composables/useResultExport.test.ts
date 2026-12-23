import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { nextTick, reactive, ref } from "vue";

function stubBrowserStorage() {
  const store = new Map<string, string>();
  vi.stubGlobal("window", {
    localStorage: {
      getItem: (key: string) => store.get(key) ?? null,
      removeItem: (key: string) => store.delete(key),
      setItem: (key: string, value: string) => {
        store.set(key, value);
      },
    },
  });
  return store;
}

const mocks = vi.hoisted(() => ({
  exportResultsCSV: vi.fn(),
  exportResultsToGitHub: vi.fn(),
  pushDnsRecords: vi.fn(),
  testGitHubExport: vi.fn(),
  testTelegramNotification: vi.fn(),
  openPath: vi.fn(),
}));

vi.mock("../lib/bridge", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../lib/bridge")>();
  return { ...actual, ...mocks };
});

import type { ProbeResult } from "../lib/bridge";
import type { HistoryEntry } from "../lib/app/types";
import { createDnsProviderForm } from "../lib/dns/providerForm";
import { createDefaultSettingsForm } from "../lib/config/settingsForm";
import { useResultExport, type ResultExportDeps } from "./useResultExport";

const row = (address: string) => ({ address, export_status: "", stage_status: "" }) as ProbeResult;
const hist = (taskId: string, updatedAt: string): HistoryEntry => ({ detail: "", exported: 0, failureSummary: "", targetPath: "", taskId, title: "", tone: "completed", updatedAt });

function makeDeps() {
  const settings = createDefaultSettingsForm();
  settings.dnsProviders = [{ ...createDnsProviderForm("cloudflare", 0), id: "cf-1", label: "", apiToken: "tok", zoneId: "zone-1", recordName: "probe.example.com", topN: 7 }];
  const rows = [row("1.1.1.1"), row("2.2.2.2"), row("3.3.3.3")];
  const deps: ResultExportDeps = {
    settings,
    task: reactive({ exportPath: "C:/out/result.csv", taskId: "task-1" }),
    isAndroidApp: () => false,
    enabledDNSProviders: () => settings.dnsProviders.filter((entry) => entry.enabled),
    primaryCloudflareProvider: () => settings.dnsProviders.find((entry) => entry.provider === "cloudflare"),
    dnsProviderTargetLabel: (entry) => entry.recordName,
    buildConfigSnapshot: () => ({}) as never,
    currentVisibleResultRows: () => [...rows],
    pathLeafName: (rawPath) => rawPath.split("/").pop() || "",
    probeWarnings: ref<string[]>([]),
    pushWarningTrace: vi.fn(),
    navigateTo: vi.fn(),
    appendLog: vi.fn(),
    showToast: vi.fn(),
    setStatus: vi.fn(),
    pushActivity: vi.fn(),
  };
  return { deps, settings, rows };
}

describe("useResultExport", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  beforeEach(() => {
    vi.clearAllMocks();
    stubBrowserStorage();
    mocks.exportResultsToGitHub.mockResolvedValue({ ok: true, message: "", warnings: [], data: { exported_at: "2026-11-21T00:00:00Z", path: "results.csv", html_url: "https://github.com/x" } });
    mocks.exportResultsCSV.mockResolvedValue({ ok: true, message: "", warnings: [], data: { written_count: 3, path: "C:/out/result.csv" } });
    mocks.pushDnsRecords.mockResolvedValue({ ok: true, message: "", warnings: [], data: { providers: [{ summary: { created: 2, updated: 1, deleted: 0, ignored: 0 }, upload_count: 3 }] } });
    mocks.testGitHubExport.mockResolvedValue({ ok: true, message: "", warnings: [], data: null });
    mocks.testTelegramNotification.mockResolvedValue({ ok: true, message: "", warnings: [], data: null });
  });

  it("推送偏好：无缓存时回退主平台默认值，保存后可回读", async () => {
    const { deps } = makeDeps();
    const api = useResultExport(deps);
    api.hydrateResultPushSettings();
    expect(api.resultCloudflarePushSettings.providerId).toBe("cf-1");
    expect(api.resultCloudflarePushSettings.recordName).toBe("probe.example.com");
    expect(api.resultCloudflarePushSettings.topN).toBe(7);
    expect(api.resultGitHubTopN.value).toBe(20);
    api.updateResultCloudflarePushSettings({ recordName: " a.example.com ", topN: 3 });
    api.updateResultGitHubTopN(-5);
    expect(api.resultGitHubTopN.value).toBe(0);
    await nextTick(); // deep watch 异步落盘
    const fresh = useResultExport(makeDeps().deps);
    fresh.hydrateResultPushSettings();
    expect(fresh.resultCloudflarePushSettings.recordName).toBe("a.example.com");
    expect(fresh.resultCloudflarePushSettings.topN).toBe(3);
    expect(fresh.resultGitHubTopN.value).toBe(0);
  });

  it("推送偏好：旧版无绑定缓存与设置页变更后不再覆盖新记录名，切换平台同步目标", async () => {
    window.localStorage.setItem("cfst.result.cloudflarePushSettings.v1", JSON.stringify({ recordName: "test.xyz9923.qzz.io", recordType: "ALL", topN: 2 }));
    const { deps, settings } = makeDeps();
    settings.dnsProviders = [
      { ...createDnsProviderForm("cloudflare", 0), id: "cf-emby", label: "", apiToken: "tok", zoneId: "zone-1", recordName: "emby.666666320.xyz", topN: 5 },
      { ...createDnsProviderForm("cloudflare", 1), id: "cf-alt", label: "", apiToken: "tok", zoneId: "zone-2", recordName: "alt.example.com", topN: 8 },
    ];
    const api = useResultExport(deps);
    api.hydrateResultPushSettings();
    expect(api.resultCloudflarePushSettings.providerId).toBe("cf-emby");
    expect(api.resultCloudflarePushSettings.recordName).toBe("emby.666666320.xyz");
    expect(api.resultCloudflarePushSettings.topN).toBe(5);

    api.updateResultCloudflarePushSettings({ recordName: "custom.666666320.xyz", recordType: "ALL", topN: 9 });
    await nextTick();
    // 设置页保持 recordName 不变、只改 recordType 与 topN 时，重启后对应旧缓存覆盖也会自动失效。
    const changedMeta = makeDeps();
    changedMeta.settings.dnsProviders = [{ ...createDnsProviderForm("cloudflare", 0), id: "cf-emby", label: "", apiToken: "tok", zoneId: "zone-1", recordName: "emby.666666320.xyz", recordType: "AAAA", topN: 4 }];
    const reloadedMeta = useResultExport(changedMeta.deps);
    reloadedMeta.hydrateResultPushSettings();
    expect(reloadedMeta.resultCloudflarePushSettings.recordName).toBe("custom.666666320.xyz");
    expect(reloadedMeta.resultCloudflarePushSettings.recordType).toBe("AAAA");
    expect(reloadedMeta.resultCloudflarePushSettings.topN).toBe(4);
    // 设置页修改主记录名后，旧缓存覆盖自动失效。
    const changed = makeDeps();
    changed.settings.dnsProviders = [{ ...createDnsProviderForm("cloudflare", 0), id: "cf-emby", label: "", apiToken: "tok", zoneId: "zone-1", recordName: "new.666666320.xyz", topN: 4 }];
    const reloaded = useResultExport(changed.deps);
    reloaded.hydrateResultPushSettings();
    expect(reloaded.resultCloudflarePushSettings.recordName).toBe("new.666666320.xyz");
    expect(reloaded.resultCloudflarePushSettings.topN).toBe(4);

    // 切换推送平台同步记录名与 topN；传入未知 ID 时回落到当前有效平台 ID。
    api.updateResultCloudflarePushSettings({ providerId: "cf-alt" });
    expect(api.resultCloudflarePushSettings.providerId).toBe("cf-alt");
    expect(api.resultCloudflarePushSettings.recordName).toBe("alt.example.com");
    expect(api.resultCloudflarePushSettings.topN).toBe(8);
    api.updateResultCloudflarePushSettings({ providerId: "missing-id" });
    expect(api.resultCloudflarePushSettings.providerId).toBe("cf-emby");
    expect(api.resultCloudflarePushSettings.recordName).toBe("emby.666666320.xyz");
    expect(api.resultCloudflarePushSettings.topN).toBe(5);
  });

  it("推送偏好：会话内设置页切换目标平台时同步 recordName、recordType 与 topN", async () => {
    const { deps, settings } = makeDeps();
    const reactiveSettings = reactive(settings);
    deps.settings = reactiveSettings;
    deps.enabledDNSProviders = () => reactiveSettings.dnsProviders.filter((entry) => entry.enabled);
    deps.primaryCloudflareProvider = () => reactiveSettings.dnsProviders.find((entry) => entry.provider === "cloudflare");
    reactiveSettings.dnsProviders = [{ ...createDnsProviderForm("cloudflare", 0), id: "cf-1", label: "", apiToken: "tok", zoneId: "zone-1", recordName: "old.example.com", recordType: "A", topN: 9 }];
    const api = useResultExport(deps);
    api.hydrateResultPushSettings();
    expect(api.resultCloudflarePushSettings.recordType).toBe("A");
    reactiveSettings.dnsProviders = [{ ...createDnsProviderForm("cloudflare", 0), id: "cf-2", label: "", apiToken: "tok", zoneId: "zone-2", recordName: "new.example.com", recordType: "AAAA", topN: 3 }];
    await nextTick();
    expect(api.resultCloudflarePushSettings.providerId).toBe("cf-2");
    expect(api.resultCloudflarePushSettings.recordName).toBe("new.example.com");
    expect(api.resultCloudflarePushSettings.recordType).toBe("AAAA");
    expect(api.resultCloudflarePushSettings.topN).toBe(3);
  });

  it("Cloudflare 推送：useSettingsConfig 使用设置页配置并跳过本地覆盖与落盘，且保留全部候选行", async () => {
    const { deps, settings } = makeDeps();
    settings.dnsProviders = [{ ...createDnsProviderForm("cloudflare", 0), id: "cf-1", label: "", apiToken: "tok", zoneId: "zone-1", recordName: "emby.666666320.xyz", topN: 2 }];
    deps.buildConfigSnapshot = () =>
      ({
        cloudflare: { record_name: "emby.666666320.xyz", record_type: "A", top_n: 2 },
        dns_providers: [{ id: "cf-1", provider: "cloudflare", enabled: true, api_token: "tok", zone_id: "zone-1", record_name: "emby.666666320.xyz", record_type: "A", top_n: 2 }],
        upload: { cloudflare: { record_name: "emby.666666320.xyz", record_type: "A", top_n: 2 } },
      }) as never;
    const api = useResultExport(deps);
    api.hydrateResultPushSettings();
    api.updateResultCloudflarePushSettings({ recordName: "test.xyz9923.qzz.io", topN: 1 });
    await nextTick();
    window.localStorage.removeItem("cfst.result.cloudflarePushSettings.v1");
    await api.pushCurrentResultsToCloudflare({ useSettingsConfig: true });
    const payload = mocks.pushDnsRecords.mock.calls[0][0];
    expect(payload.provider_id).toBe("cf-1");
    expect(payload.results).toHaveLength(3);
    expect(payload.config.cloudflare.record_name).toBe("emby.666666320.xyz");
    expect(payload.config.dns_providers[0].record_name).toBe("emby.666666320.xyz");
    expect(payload.config.cloudflare.top_n).toBe(2);
    expect(window.localStorage.getItem("cfst.result.cloudflarePushSettings.v1")).toBeNull();
  });

  it("DNS 推送：useSettingsConfig 多平台时省略 provider_id 并推送全部启用平台", async () => {
    const { deps, settings } = makeDeps();
    settings.dnsProviders = [
      { ...createDnsProviderForm("cloudflare", 0), id: "cf-1", label: "", apiToken: "tok", zoneId: "zone-1", recordName: "emby.666666320.xyz", topN: 1 },
      { ...createDnsProviderForm("cloudflare", 1), id: "cf-2", label: "", apiToken: "tok", zoneId: "zone-2", recordName: "alt.example.com", topN: 3 },
    ];
    mocks.pushDnsRecords.mockResolvedValue({ ok: true, code: "DNS_PUSH_COMPLETED", message: "DNS 推送完成：成功 2 个平台", warnings: [], data: { failed_targets: 0, half_success: false, providers: [] } });
    const api = useResultExport(deps);
    api.hydrateResultPushSettings();
    await api.pushCurrentResultsToCloudflare({ useSettingsConfig: true });
    const payload = mocks.pushDnsRecords.mock.calls[0][0];
    expect(payload).not.toHaveProperty("provider_id");
    expect(payload.results).toHaveLength(3);
    expect(deps.setStatus).toHaveBeenCalledWith(expect.objectContaining({ title: "DNS 推送完成", tone: "completed" }));
    expect(deps.showToast).toHaveBeenCalledWith("已推送到已启用 DNS 平台", "success");
  });

  it("快捷推送与 GitHub：分流保留全部候选行；旧版 GitHub TopN 缓存失效且 useSettingsConfig 使用设置值", async () => {
    const { deps, settings } = makeDeps();
    settings.uploadGitHubTopN = 15;
    settings.dnsProviders = [
      {
        ...createDnsProviderForm("cloudflare", 0),
        id: "cf-route",
        label: "",
        apiToken: "tok",
        zoneId: "zone-1",
        recordName: "emby.666666320.xyz",
        topN: 1,
        routingEnabled: true,
        routingRules: [{ enabled: true, filterMode: "allow", filterTokens: "JP", id: "r1", name: "JP", recordName: "jp.666666320.xyz", recordType: "ALL", topN: 3 }],
      },
    ];
    window.localStorage.setItem("cfst.result.githubTopN.v1", JSON.stringify(3));
    const api = useResultExport(deps);
    api.hydrateResultPushSettings();
    expect(api.resultGitHubTopN.value).toBe(15);

    api.updateResultGitHubTopN(4);
    expect(api.resultGitHubTopN.value).toBe(4);
    await api.pushCurrentResultsToCloudflare();
    expect(mocks.pushDnsRecords.mock.calls[0][0].results).toHaveLength(3);

    deps.buildConfigSnapshot = () => ({ github: { top_n: 15 }, upload: { github: { top_n: 15 } } }) as never;
    await api.exportCurrentResultsToGitHub({ useSettingsConfig: true });
    expect(mocks.exportResultsToGitHub.mock.calls[0][0].config.github.top_n).toBe(15);
  });

  it("limitRowsForQuickPush：topN=0 全量，正数截断", () => {
    const { deps, rows } = makeDeps();
    const api = useResultExport(deps);
    expect(api.limitRowsForQuickPush(rows, 0)).toHaveLength(3);
    expect(api.limitRowsForQuickPush(rows, 2)).toHaveLength(2);
  });

  it("导出历史：按任务号去重、时间倒序、上限 50", () => {
    const { deps } = makeDeps();
    const api = useResultExport(deps);
    api.updateHistory(hist("t1", "2026-11-20T00:00:00Z"));
    api.updateHistory(hist("t2", "2026-11-21T00:00:00Z"));
    api.updateHistory(hist("t1", "2026-11-22T00:00:00Z"));
    expect(api.exportHistory.value.map((entry) => entry.taskId)).toEqual(["t1", "t2"]);
    for (let i = 0; i < 60; i += 1) {
      api.updateHistory(hist(`bulk-${i}`, `2026-12-${String(i + 1).padStart(2, "0")}T00:00:00Z`));
    }
    expect(api.exportHistory.value.length).toBe(50);
  });

  it("GitHub 导出：空结果拦截；成功写入最近导出时间", async () => {
    const { deps, settings, rows } = makeDeps();
    const api = useResultExport(deps);
    rows.splice(0, rows.length);
    await api.exportCurrentResultsToGitHub();
    expect(mocks.exportResultsToGitHub).not.toHaveBeenCalled();
    expect(deps.navigateTo).toHaveBeenCalledWith("results");
    rows.push(row("1.1.1.1"));
    await api.exportCurrentResultsToGitHub();
    expect(settings.githubLastExportAt).toBe("2026-11-21T00:00:00Z");
    expect(deps.showToast).toHaveBeenCalledWith("已导出到 GitHub", "success");
    expect(api.githubExporting.value).toBe(false);
  });

  it("Cloudflare 推送：无启用平台跳转设置页；成功覆盖记录名与 topN", async () => {
    const { deps, settings } = makeDeps();
    const api = useResultExport(deps);
    settings.dnsProviders = [];
    await api.pushCurrentResultsToCloudflare();
    expect(deps.navigateTo).toHaveBeenCalledWith("settings");
    expect(mocks.pushDnsRecords).not.toHaveBeenCalled();
    settings.dnsProviders = [{ ...createDnsProviderForm("cloudflare", 0), id: "cf-1", label: "", apiToken: "tok", zoneId: "zone-1", recordName: "probe.example.com" }];
    api.hydrateResultPushSettings();
    await api.pushCurrentResultsToCloudflare();
    const payload = mocks.pushDnsRecords.mock.calls[0][0];
    expect(payload.provider_id).toBe("cf-1");
    expect(payload.config.cloudflare.record_name).toBe("probe.example.com");
    expect(payload.config.cloudflare.top_n).toBe(5);
    expect(deps.setStatus).toHaveBeenCalledWith(expect.objectContaining({ title: "Cloudflare 推送完成", tone: "completed" }));
    expect(deps.showToast).toHaveBeenCalledWith("已推送到 Cloudflare", "success");
    expect(api.cloudflarePushing.value).toBe(false);
  });

  it("CSV 导出：Android 未选 SAF 目录时拦截", async () => {
    const { deps } = makeDeps();
    deps.isAndroidApp = () => true;
    const api = useResultExport(deps);
    await api.exportCurrentResultsCSV();
    expect(mocks.exportResultsCSV).not.toHaveBeenCalled();
    expect(deps.showToast).toHaveBeenCalledWith("请先选择 Android SAF 导出目录", "error");
    expect(api.csvExporting.value).toBe(false);
  });

  it("GitHub 连通性测试：失败走错误 toast 与动态", async () => {
    mocks.testGitHubExport.mockResolvedValue({ ok: false, message: "401", warnings: [], data: null });
    const { deps } = makeDeps();
    const api = useResultExport(deps);
    await api.testGitHubExportSettings();
    expect(deps.showToast).toHaveBeenCalledWith("401", "error");
    expect(deps.pushActivity).toHaveBeenCalledWith("GitHub 导出测试失败", "401");
    expect(api.githubTesting.value).toBe(false);
  });

  it("推送平台下拉：label 为空时回退平台名与目标", () => {
    const { deps } = makeDeps();
    const api = useResultExport(deps);
    expect(api.dnsPushTargets.value[0]).toEqual({ id: "cf-1", label: "Cloudflare · probe.example.com", recordTarget: true });
  });

  it("CSV 导出：WebUI 无服务端目录时使用 browser-download，有目录或桌面模式不注入", async () => {
    const { deps, settings } = makeDeps();
    const api = useResultExport(deps);
    await api.exportCurrentResultsCSV();
    expect(mocks.exportResultsCSV.mock.calls[0][0]).toMatchObject({ target_uri: "browser-download:result.csv" });

    vi.clearAllMocks();
    settings.exportTargetDir = "/data/exports";
    await api.exportCurrentResultsCSV();
    expect(mocks.exportResultsCSV.mock.calls[0][0]).toMatchObject({ target_dir: "/data/exports" });
    expect(mocks.exportResultsCSV.mock.calls[0][0]).not.toHaveProperty("target_uri");

    vi.clearAllMocks();
    settings.exportTargetDir = "";
    const wailsWindow = Object.assign({}, globalThis.window, { _wails: { environment: {} } });
    vi.stubGlobal("window", wailsWindow);
    await api.exportCurrentResultsCSV();
    expect(mocks.exportResultsCSV.mock.calls[0][0]).not.toHaveProperty("target_uri");
  });
});
