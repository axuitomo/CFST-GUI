import { describe, expect, it } from "vitest";
import { createDnsProviderForm } from "../../lib/dns/providerForm";
import { canaryProviderDisplayTitle, canaryProviderScopeSummary, schedulerMessageText, statusText, workflowLabel } from "./types";

describe("settings status & workflow formatters", () => {
  it("maps scheduler workflow stages and levels to Chinese labels", () => {
    expect(workflowLabel("canary_level1")).toBe("1 级边缘巡检");
    expect(workflowLabel("canary_level2")).toBe("2 级线上测速");
    expect(workflowLabel("probe")).toBe("3 级全量测速");
    expect(workflowLabel("dns")).toBe("推送 DNS 记录");
    expect(workflowLabel("github")).toBe("导出 GitHub");
    expect(workflowLabel("probe_failed")).toBe("测速失败");
    expect(workflowLabel("start_failed")).toBe("后台启动被拦截");
    expect(workflowLabel("")).toBe("-");
  });

  it("maps execution statuses to Chinese labels", () => {
    expect(statusText("completed")).toBe("完成");
    expect(statusText("half_success")).toBe("半成功");
    expect(statusText("skipped")).toBe("跳过");
    expect(statusText("aborted")).toBe("熔断/终止");
    expect(statusText("canceled")).toBe("已终止");
    expect(statusText("")).toBe("未运行");
  });

  it("normalizes legacy scheduler disabled message", () => {
    expect(schedulerMessageText("定时任务未启用。")).toBe("金丝雀运维未启用。");
    expect(schedulerMessageText("定时任务未启用")).toBe("金丝雀运维未启用。");
    expect(schedulerMessageText("")).toBe("尚无运维记录");
    expect(schedulerMessageText("金丝雀 1 级巡检完成")).toBe("金丝雀 1 级巡检完成");
  });

  it("formats canary provider title and scope summary with routing and allowCNAME", () => {
    const provider = createDnsProviderForm("cloudflare", 0);
    provider.label = "Cloudflare";
    provider.recordName = "emby.example.com";
    expect(canaryProviderDisplayTitle(provider)).toBe("Cloudflare（emby.example.com）");
    expect(canaryProviderScopeSummary(provider)).toBe("仅主域名 · 未开启允许修改 CNAME，遇 CNAME 跳过");

    provider.allowCNAME = true;
    provider.routingEnabled = true;
    provider.routingRules = [
      { id: "r1", name: "JP", enabled: true, filterMode: "allow", filterTokens: "JP", recordName: "jp.example.com", recordType: "ALL", topN: 2 },
      { id: "r2", name: "US", enabled: false, filterMode: "allow", filterTokens: "US", recordName: "us.example.com", recordType: "A", topN: 2 },
    ];
    expect(canaryProviderScopeSummary(provider)).toBe("主域名 + 1 条已启用分流规则 · 已开启允许修改 CNAME，遇 CNAME 触发 3 级替换");
  });
});
