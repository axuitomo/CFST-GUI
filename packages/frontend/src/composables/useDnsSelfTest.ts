// DNS 自检与 DoH 测试域：从 App.vue 原样迁出。
import { computed, ref, type Ref } from "vue";
import { runDnsSelfTest, testDoH, type DnsSelfTestProviderOption, type DnsSelfTestResult, type TaskTone } from "../lib/bridge";
import { dnsProviderPlatformLabel } from "../lib/dns/providerForm";
import type { DnsProviderForm, SettingsForm } from "../lib/config/settingsForm";
import { asBoolean, asCount, asRecord, asString } from "../lib/app/valueCoerce";
import { L } from "../lib/i18n";
import type { ToastTone } from "../lib/app/types";
import type { buildConfigSnapshot as buildConfigSnapshotFrom } from "../lib/config/snapshotBuild";

export interface DnsSelfTestDeps {
  settings: SettingsForm;
  buildConfigSnapshot: () => ReturnType<typeof buildConfigSnapshotFrom>;
  enabledDNSProviders: () => DnsProviderForm[];
  targetLabel: (entry: DnsProviderForm) => string;
  resolvedRecordName: (entry: DnsProviderForm) => string;
  zoneName: (entry: DnsProviderForm) => string;
  probeWarnings: Ref<string[]>;
  pushWarningTrace: (warnings: string[]) => void;
  appendLog: (event: string, payload: unknown) => void;
  showToast: (message: string, tone?: ToastTone) => void;
  setStatus: (next: { title: string; detail: string; tone: TaskTone }) => void;
  pushActivity: (title: string, detail: string) => void;
}

export function useDnsSelfTest(deps: DnsSelfTestDeps) {
  const { settings, buildConfigSnapshot, enabledDNSProviders, probeWarnings, pushWarningTrace, appendLog, showToast, setStatus, pushActivity } = deps;
  const dnsSelfTesting = ref(false);
  const dnsSelfTestResult = ref<DnsSelfTestResult | null>(null);
  const dohTesting = ref(false);
  const dohTestResult = ref<{ message: string; ok: boolean } | null>(null);

  function normalizeDnsSelfTestStatus(value: unknown): "passed" | "failed" | "skipped" {
    const status = asString(value).trim();
    return status === "passed" || status === "failed" ? status : "skipped";
  }

  function normalizeDnsSelfTestResult(data: Record<string, unknown>): DnsSelfTestResult {
    const stages = Array.isArray(data.stages)
      ? data.stages.map((item) => {
          const stage = asRecord(item);
          return {
            details: asRecord(stage.details),
            duration_ms: asCount(stage.duration_ms),
            id: asString(stage.id),
            message: asString(stage.message),
            status: normalizeDnsSelfTestStatus(stage.status),
            title: asString(stage.title),
          };
        })
      : [];
    return {
      alt_ttl: asCount(data.alt_ttl),
      base_ttl: asCount(data.base_ttl),
      cleanup_ok: asBoolean(data.cleanup_ok, false),
      failed: asCount(data.failed),
      passed: asCount(data.passed),
      provider: asString(data.provider),
      provider_id: asString(data.provider_id),
      record_name: asString(data.record_name),
      skipped: asCount(data.skipped),
      stages,
      test_name: asString(data.test_name),
      warnings: Array.isArray(data.warnings) ? data.warnings.map((warning) => asString(warning)).filter(Boolean) : [],
      wrote_records: asBoolean(data.wrote_records, false),
    };
  }

  async function runDNSSelfTest(payload: { providerId: string; testName: string }) {
    if (dnsSelfTesting.value) {
      return;
    }
    const provider = enabledDNSProviders().find((entry) => entry.id === payload.providerId);
    if (!provider) {
      showToast(L("请先在设置页添加并启用 DNS 推送平台", "Please add and enable a DNS provider in Settings first"), "error");
      return;
    }
    const platformLabel = dnsProviderPlatformLabel(provider.provider);

    dnsSelfTesting.value = true;
    dnsSelfTestResult.value = null;
    try {
      const result = await runDnsSelfTest({
        config: buildConfigSnapshot(),
        provider_id: payload.providerId,
        test_name: payload.testName,
      });
      appendLog("bridge.dns_selftest", result);
      const rawData = asRecord(result.data);
      const normalized = Object.keys(rawData).length > 0 ? normalizeDnsSelfTestResult(rawData) : null;
      dnsSelfTestResult.value = normalized;
      probeWarnings.value = result.warnings || [];
      pushWarningTrace(probeWarnings.value);

      if (!result.ok) {
        const detail = result.message || L("{platform} 自检未通过。", "{platform} self-test failed.", { platform: platformLabel });
        setStatus({
          detail,
          title: L("{platform} 自检失败", "{platform} Self-Test Failed", { platform: platformLabel }),
          tone: "failed",
        });
        pushActivity(L("{platform} 自检失败", "{platform} Self-Test Failed", { platform: platformLabel }), detail);
        showToast(L("{platform} 自检失败", "{platform} self-test failed", { platform: platformLabel }), "error");
        return;
      }

      const detail = result.message || L("{platform} 自检通过。", "{platform} self-test passed.", { platform: platformLabel });
      const isPartial = Boolean(normalized && normalized.skipped > 0);
      setStatus({
        detail,
        title: isPartial ? L("{platform} 自检部分通过", "{platform} Self-Test Partial", { platform: platformLabel }) : L("{platform} 自检通过", "{platform} Self-Test Passed", { platform: platformLabel }),
        tone: "completed",
      });
      pushActivity(isPartial ? L("{platform} 自检部分通过", "{platform} Self-Test Partial", { platform: platformLabel }) : L("{platform} 自检通过", "{platform} Self-Test Passed", { platform: platformLabel }), detail);
      showToast(isPartial ? L("{platform} 自检部分通过", "{platform} self-test partial", { platform: platformLabel }) : L("{platform} 自检通过", "{platform} self-test passed", { platform: platformLabel }), "success");
    } catch (error) {
      const message = error instanceof Error ? error.message : L("DNS 自检失败", "DNS self-test failed");
      setStatus({ detail: message, title: L("{platform} 自检失败", "{platform} Self-Test Failed", { platform: platformLabel }), tone: "failed" });
      pushActivity(L("{platform} 自检失败", "{platform} Self-Test Failed", { platform: platformLabel }), message);
      showToast(L("{platform} 自检失败", "{platform} self-test failed", { platform: platformLabel }), "error");
    } finally {
      dnsSelfTesting.value = false;
    }
  }

  function probeURLHostName() {
    const raw = settings.probeURL.trim();
    if (!raw) {
      return "";
    }
    try {
      return new URL(raw).hostname;
    } catch {
      return "";
    }
  }

  async function testDohConnection() {
    if (dohTesting.value) {
      return;
    }
    dohTesting.value = true;
    try {
      const result = await testDoH({
        doh_url: settings.probeDoHURL.trim(),
        ech: settings.probeECH,
        ech_config: settings.probeECHConfig.trim(),
        ech_domain: settings.probeECHDomain.trim(),
        host: probeURLHostName(),
      });
      appendLog("bridge.doh_test", result);
      const warnings = (result.warnings || []).join(" ");
      dohTestResult.value = {
        message: [result.message || (result.ok ? L("DoH 可用。", "DoH is reachable.") : L("DoH 测试失败。", "DoH test failed.")), warnings].filter(Boolean).join(" "),
        ok: result.ok,
      };
      if (!result.ok) {
        setStatus({ detail: result.message || L("DoH 端点没有返回有效答案。", "DoH endpoint returned no valid answers."), title: L("DoH 测试失败", "DoH Test Failed"), tone: "failed" });
        pushActivity(L("DoH 测试失败", "DoH Test Failed"), result.message || L("DoH 端点没有返回有效答案。", "DoH endpoint returned no valid answers."));
        showToast(L("DoH 测试失败", "DoH test failed"), "error");
        return;
      }
      pushActivity(L("DoH 测试通过", "DoH Test Passed"), result.message || L("DoH 端点可用。", "DoH endpoint is reachable."));
      showToast(L("DoH 测试通过", "DoH test passed"), "info");
    } catch (error) {
      const message = error instanceof Error ? error.message : L("DoH 测试失败", "DoH test failed");
      dohTestResult.value = { message, ok: false };
      showToast(message, "error");
    } finally {
      dohTesting.value = false;
    }
  }

  const dnsSelfTestProviders = computed<DnsSelfTestProviderOption[]>(() =>
    enabledDNSProviders().map((entry) => ({
      id: entry.id,
      label: entry.label.trim() || `${dnsProviderPlatformLabel(entry.provider)}${deps.targetLabel(entry) ? ` · ${deps.targetLabel(entry)}` : ""}`,
      provider: entry.provider,
      recordName: deps.resolvedRecordName(entry),
      zoneName: deps.zoneName(entry),
    })),
  );

  return {
    dnsSelfTesting,
    dnsSelfTestResult,
    dohTesting,
    dohTestResult,
    dnsSelfTestProviders,
    runDNSSelfTest,
    testDohConnection,
  };
}
