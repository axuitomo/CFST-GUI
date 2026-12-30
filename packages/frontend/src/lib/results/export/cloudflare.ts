// DNS 推送（结果页快捷推送，多平台）：目标选择、配置覆盖与结果汇报。
import type { Ref } from "vue";
import { normalizeConfigSnapshot, pushDnsRecords, type ProbeResult, type TaskTone } from "../../bridge";
import { dnsProviderPlatformLabel } from "../../dns/providerForm";
import type { DnsProviderForm } from "../../config/settingsForm";
import { asBoolean, asCount, asRecord, asString, nonNegativeCount, normalizeResultCloudflareRecordType } from "../../app/valueCoerce";
import type { ToastTone, ViewName } from "../../app/types";
import type { buildConfigSnapshot as buildConfigSnapshotFrom } from "../../config/snapshotBuild";
import { L } from "../../i18n";
import { limitRowsForQuickPush } from "./rows";
import type { ResultCloudflarePushSettings } from "./types";

export interface CloudflarePushOptions {
  task: { exportPath: string; taskId: string };
  enabledDNSProviders: () => DnsProviderForm[];
  buildConfigSnapshot: () => ReturnType<typeof buildConfigSnapshotFrom>;
  currentVisibleResultRows: () => ProbeResult[];
  navigateTo: (view: ViewName) => void;
  appendLog: (event: string, payload: unknown) => void;
  showToast: (message: string, tone?: ToastTone) => void;
  setStatus: (next: { title: string; detail: string; tone: TaskTone }) => void;
  pushActivity: (title: string, detail: string) => void;
  probeWarnings: Ref<string[]>;
  pushWarningTrace: (warnings: string[], ts?: string) => void;
  resultCloudflarePushSettings: ResultCloudflarePushSettings;
  saveResultCloudflarePushSettings: () => void;
  cloudflarePushing: Ref<boolean>;
}

export interface CloudflarePushRunOptions {
  useSettingsConfig?: boolean;
}

function hasDnsProviderRouting(entry: DnsProviderForm) {
  return Boolean(entry.routingEnabled && entry.routingRules.some((rule) => rule.enabled && rule.recordName.trim()));
}

function hasDnsProviderTarget(entry: DnsProviderForm) {
  return hasDnsProviderRouting(entry) || Boolean(entry.recordName.trim()) || (entry.provider === "dnshe" && Boolean(entry.subdomain.trim()));
}

export function resultPushTargetProvider(options: CloudflarePushOptions) {
  const enabled = options.enabledDNSProviders();
  return enabled.find((entry) => entry.id === options.resultCloudflarePushSettings.providerId) ?? enabled[0];
}

export async function pushCurrentResultsToCloudflare(options: CloudflarePushOptions, runOptions?: CloudflarePushRunOptions) {
  const { task, buildConfigSnapshot, currentVisibleResultRows, navigateTo, appendLog, showToast, setStatus, pushActivity, probeWarnings, pushWarningTrace, resultCloudflarePushSettings, saveResultCloudflarePushSettings, cloudflarePushing } = options;
  if (cloudflarePushing.value) {
    return;
  }
  const useSettingsConfig = Boolean(runOptions?.useSettingsConfig);
  const visibleRows = currentVisibleResultRows();
  if (visibleRows.length === 0) {
    void navigateTo("results");
    showToast(L("没有可推送的测速结果", "No probe results to push"), "error");
    return;
  }

  const enabledProviders = options.enabledDNSProviders();
  const target = resultPushTargetProvider(options);
  if (!target) {
    void navigateTo("settings");
    showToast(L("请先在设置页添加并启用 DNS 推送平台", "Add and enable a DNS provider in Settings first"), "error");
    return;
  }
  const multiProviderPush = useSettingsConfig && enabledProviders.length > 1;
  const platformLabel = dnsProviderPlatformLabel(target.provider);
  const routingActive = hasDnsProviderRouting(target);
  const recordName = useSettingsConfig ? target.recordName.trim() : resultCloudflarePushSettings.recordName.trim() || target.recordName.trim();
  const targetReady = multiProviderPush ? enabledProviders.some(hasDnsProviderTarget) : useSettingsConfig ? hasDnsProviderTarget(target) : routingActive || Boolean(recordName) || (target.provider === "dnshe" && Boolean(target.subdomain.trim()));
  if (!targetReady) {
    void navigateTo("results");
    showToast(L("请先填写 DNS 记录名称", "Enter a DNS record name first"), "error");
    return;
  }

  const topN = useSettingsConfig ? nonNegativeCount(target.topN, 0) : nonNegativeCount(resultCloudflarePushSettings.topN, 0);
  // 使用设置页配置或启用分流规则时保留全部候选行，由后端按各平台及分流规则各自的 top_n 筛选，避免提前截断。
  const selectedRows = useSettingsConfig || routingActive ? visibleRows : limitRowsForQuickPush(visibleRows, topN);
  if (selectedRows.length === 0) {
    void navigateTo("results");
    showToast(L("当前筛选结果没有可推送 IP", "No IPs available to push in the current filter"), "error");
    return;
  }

  if (!useSettingsConfig) {
    resultCloudflarePushSettings.providerId = target.id;
    saveResultCloudflarePushSettings();
  }
  cloudflarePushing.value = true;
  try {
    const config = normalizeConfigSnapshot(buildConfigSnapshot());
    if (!useSettingsConfig) {
      const entry = config.dns_providers.find((item) => item.id === target.id);
      if (entry) {
        entry.top_n = topN;
        if (!routingActive) {
          entry.record_name = recordName;
          entry.record_type = normalizeResultCloudflareRecordType(resultCloudflarePushSettings.recordType);
          entry.routing_enabled = false;
          entry.routing_rules = [];
        }
      }
      if (target.provider === "cloudflare") {
        config.cloudflare.top_n = topN;
        config.upload.cloudflare.top_n = topN;
        if (!routingActive) {
          config.cloudflare.record_name = recordName;
          config.cloudflare.record_type = normalizeResultCloudflareRecordType(resultCloudflarePushSettings.recordType);
          config.cloudflare.routing_enabled = false;
          config.cloudflare.routing_rules = [];
          config.upload.cloudflare.routing_enabled = false;
          config.upload.cloudflare.routing_rules = [];
        }
      }
    }

    const result = await pushDnsRecords({
      config,
      notification_trigger: "manual_push",
      ...(multiProviderPush ? {} : { provider_id: target.id }),
      results: selectedRows,
      task_id: task.taskId,
    });
    const data = asRecord(result.data);
    const providerReport = Array.isArray(data.providers) ? asRecord((data.providers as unknown[])[0]) : {};
    appendLog("bridge.push_results_dns", result);
    probeWarnings.value = result.warnings || [];
    pushWarningTrace(probeWarnings.value);
    if (!result.ok) {
      const failTitle = multiProviderPush ? L("DNS 推送失败", "DNS push failed") : L("{platform} 推送失败", "{platform} push failed", { platform: platformLabel });
      setStatus({
        detail: result.message || (multiProviderPush ? L("当前结果推送到已启用 DNS 平台失败。", "Failed to push current results to enabled DNS providers.") : L("当前结果推送到 {platform} 失败。", "Failed to push current results to {platform}.", { platform: platformLabel })),
        title: failTitle,
        tone: "failed",
      });
      pushActivity(failTitle, result.message || L("未能覆盖目标 DNS 记录。", "Could not update target DNS records."));
      showToast(failTitle, "error");
      return;
    }

    if (multiProviderPush) {
      const partial = asCount(data.failed_targets) > 0 || result.code === "DNS_PUSH_PARTIAL";
      const halfSuccess = !partial && (asBoolean(data.half_success, false) || result.code === "DNS_PUSH_HALF_SUCCESS");
      const title = partial ? L("DNS 推送部分完成", "DNS push partially completed") : halfSuccess ? L("DNS 推送半成功", "DNS push partial success") : L("DNS 推送完成", "DNS push completed");
      const detail = result.message || L("已向 {count} 个已启用 DNS 平台推送结果。", "Pushed results to {count} enabled DNS provider(s).", { count: enabledProviders.length });
      setStatus({
        detail,
        title,
        tone: partial || halfSuccess ? "partial" : "completed",
      });
      pushActivity(title, detail);
      showToast(partial ? L("部分 DNS 平台推送完成", "Some DNS providers pushed") : halfSuccess ? L("DNS 推送半成功", "DNS push partial success") : L("已推送到已启用 DNS 平台", "Pushed to enabled DNS providers"), partial || halfSuccess ? "info" : "success");
      return;
    }

    if (asBoolean(providerReport.routing_enabled || data.routing_enabled || data.routingEnabled, false)) {
      const detail = asString(providerReport.message) || result.message || L("{platform} 分流推送完成。", "{platform} routed push completed.", { platform: platformLabel });
      const providerStatus = asString(providerReport.status);
      const partial = providerStatus === "partial";
      const halfSuccess = providerStatus === "half_success";
      const title = partial ? L("{platform} 推送部分完成", "{platform} push partially completed", { platform: platformLabel }) : halfSuccess ? L("{platform} 推送半成功", "{platform} push partial success", { platform: platformLabel }) : L("{platform} 推送完成", "{platform} push completed", { platform: platformLabel });
      setStatus({
        detail,
        title,
        tone: partial || halfSuccess ? "partial" : "completed",
      });
      pushActivity(title, detail);
      showToast(
        partial ? L("{platform} 部分目标推送完成", "Some {platform} targets pushed", { platform: platformLabel }) : halfSuccess ? L("{platform} 推送半成功", "{platform} push partial success", { platform: platformLabel }) : L("已推送到 {platform}", "Pushed to {platform}", { platform: platformLabel }),
        partial || halfSuccess ? "info" : "success",
      );
      return;
    }

    const halfSuccess = asBoolean(providerReport.status === "half_success" || data.half_success, false);
    const summaryRecord = asRecord(providerReport.summary ?? data.summary);
    const created = asCount(summaryRecord.created);
    const updated = asCount(summaryRecord.updated);
    const deleted = asCount(summaryRecord.deleted);
    const ignored = asCount(summaryRecord.ignored);
    const uploadCount = asCount(providerReport.upload_count || data.upload_count || data.uploadCount, selectedRows.length);
    const detail = L("已推送 {count} 条到 {platform} {record}：创建 {created}、更新 {updated}、删除 {deleted}、忽略 {ignored}。", "Pushed {count} record(s) to {platform} {record}: created {created}, updated {updated}, deleted {deleted}, ignored {ignored}.", {
      count: uploadCount,
      platform: platformLabel,
      record: recordName || target.subdomain.trim(),
      created,
      updated,
      deleted,
      ignored,
    });
    const title = halfSuccess ? L("{platform} 推送半成功", "{platform} push partial success", { platform: platformLabel }) : L("{platform} 推送完成", "{platform} push completed", { platform: platformLabel });
    setStatus({
      detail,
      title,
      tone: halfSuccess ? "partial" : "completed",
    });
    pushActivity(title, result.message || detail);
    showToast(halfSuccess ? L("{platform} 推送半成功", "{platform} push partial success", { platform: platformLabel }) : L("已推送到 {platform}", "Pushed to {platform}", { platform: platformLabel }), halfSuccess ? "info" : "success");
  } finally {
    cloudflarePushing.value = false;
  }
}
