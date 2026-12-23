// 结果推送偏好（Cloudflare 推送记录名/类型/TopN 与 GitHub TopN）的本地持久化。
import { reactive, ref, watch } from "vue";
import { asString, nonNegativeCount, normalizeResultCloudflareRecordType } from "../../app/valueCoerce";
import type { DnsProviderForm, SettingsForm } from "../../config/settingsForm";
import type { ResultCloudflarePushSettings } from "./types";

export const RESULT_CLOUDFLARE_PUSH_SETTINGS_KEY = "cfst.result.cloudflarePushSettings.v1";
export const RESULT_GITHUB_TOP_N_KEY = "cfst.result.githubTopN.v1";

export interface ResultPushSettingsOptions {
  settings: SettingsForm;
  appendLog: (event: string, payload: unknown) => void;
  enabledDNSProviders: () => DnsProviderForm[];
  primaryCloudflareProvider: () => DnsProviderForm | undefined;
}

export function createResultPushSettings(options: ResultPushSettingsOptions) {
  const { settings, appendLog, enabledDNSProviders, primaryCloudflareProvider } = options;

  const resultGitHubTopN = ref(20);
  const resultCloudflarePushSettings = reactive<ResultCloudflarePushSettings>({
    providerId: "",
    recordName: "",
    recordType: "ALL",
    topN: 5,
  });
  let resultCloudflarePushSettingsHydrated = false;
  let lastBaseRecordName = "";
  let lastBaseRecordType = "A";
  let lastBaseTopN = 5;
  let lastBaseGitHubTopN = nonNegativeCount(settings.uploadGitHubTopN, 20);

  function resolveTargetProvider(preferredId?: string) {
    const enabled = enabledDNSProviders();
    const primary = enabled[0] ?? primaryCloudflareProvider();
    const id = preferredId !== undefined ? preferredId.trim() : resultCloudflarePushSettings.providerId.trim();
    return (id ? enabled.find((entry) => entry.id === id) : undefined) ?? primary;
  }

  function applyResultCloudflarePushSettings(input: Partial<ResultCloudflarePushSettings> = {}) {
    const requestedProviderId = asString(input.providerId).trim();
    const target = resolveTargetProvider(requestedProviderId);
    const baseRecordName = target?.recordName.trim() ?? "";
    const baseRecordType = normalizeResultCloudflareRecordType(target?.recordType ?? "ALL");
    const baseTopN = nonNegativeCount(target?.topN, 5);
    const cachedRecordName = asString(input.recordName).trim();
    const sameTarget = target != null && requestedProviderId === target.id;
    const recordNameMatches = sameTarget && asString(input.baseRecordName).trim() === baseRecordName;
    const recordTypeMatches = sameTarget && asString(input.baseRecordType).trim().toUpperCase() === baseRecordType;
    const topNMatches = sameTarget && typeof input.baseTopN === "number" && nonNegativeCount(input.baseTopN, -1) === baseTopN;
    resultCloudflarePushSettings.providerId = target?.id ?? requestedProviderId;
    resultCloudflarePushSettings.recordName = recordNameMatches && cachedRecordName ? cachedRecordName : baseRecordName;
    resultCloudflarePushSettings.recordType = recordTypeMatches && input.recordType ? normalizeResultCloudflareRecordType(input.recordType) : baseRecordType;
    resultCloudflarePushSettings.topN = nonNegativeCount(topNMatches ? input.topN : undefined, baseTopN);
    lastBaseRecordName = baseRecordName;
    lastBaseRecordType = baseRecordType;
    lastBaseTopN = baseTopN;
  }

  function loadResultCloudflarePushSettings() {
    if (typeof window === "undefined") {
      applyResultCloudflarePushSettings();
      return;
    }
    try {
      const raw = window.localStorage.getItem(RESULT_CLOUDFLARE_PUSH_SETTINGS_KEY);
      applyResultCloudflarePushSettings(raw ? (JSON.parse(raw) as Partial<ResultCloudflarePushSettings>) : {});
    } catch (error) {
      appendLog("result.cloudflare_push_settings.load_failed", error instanceof Error ? error.message : String(error));
      applyResultCloudflarePushSettings();
    }
  }

  function saveResultCloudflarePushSettings() {
    if (typeof window === "undefined") {
      return;
    }
    try {
      window.localStorage.setItem(
        RESULT_CLOUDFLARE_PUSH_SETTINGS_KEY,
        JSON.stringify({
          baseRecordName: lastBaseRecordName,
          baseRecordType: lastBaseRecordType,
          baseTopN: lastBaseTopN,
          providerId: resultCloudflarePushSettings.providerId.trim(),
          recordName: resultCloudflarePushSettings.recordName.trim(),
          recordType: normalizeResultCloudflareRecordType(resultCloudflarePushSettings.recordType),
          topN: nonNegativeCount(resultCloudflarePushSettings.topN, 0),
        }),
      );
    } catch (error) {
      appendLog("result.cloudflare_push_settings.save_failed", error instanceof Error ? error.message : String(error));
    }
  }

  function updateResultCloudflarePushSettings(next: Partial<ResultCloudflarePushSettings>) {
    if ("providerId" in next) {
      const nextProviderId = asString(next.providerId).trim();
      const nextTarget = resolveTargetProvider(nextProviderId);
      const resolvedProviderId = nextTarget?.id ?? nextProviderId;
      const changed = resolvedProviderId !== resultCloudflarePushSettings.providerId;
      resultCloudflarePushSettings.providerId = resolvedProviderId;
      if (changed) {
        const nextBase = nextTarget?.recordName.trim() ?? "";
        const nextBaseType = normalizeResultCloudflareRecordType(nextTarget?.recordType ?? "ALL");
        const nextBaseTopN = nonNegativeCount(nextTarget?.topN, 5);
        lastBaseRecordName = nextBase;
        lastBaseRecordType = nextBaseType;
        lastBaseTopN = nextBaseTopN;
        if (!("recordName" in next)) {
          resultCloudflarePushSettings.recordName = nextBase;
        }
        if (!("recordType" in next)) {
          resultCloudflarePushSettings.recordType = nextBaseType;
        }
        if (!("topN" in next) && nextTarget) {
          resultCloudflarePushSettings.topN = nextBaseTopN;
        }
      }
    }
    if ("recordName" in next) {
      resultCloudflarePushSettings.recordName = asString(next.recordName).trim();
    }
    if ("recordType" in next) {
      resultCloudflarePushSettings.recordType = normalizeResultCloudflareRecordType(next.recordType);
    }
    if ("topN" in next) {
      resultCloudflarePushSettings.topN = nonNegativeCount(next.topN, 0);
    }
  }

  function loadResultGitHubTopN() {
    const baseTopN = nonNegativeCount(settings.uploadGitHubTopN, 20);
    lastBaseGitHubTopN = baseTopN;
    if (typeof window === "undefined") {
      resultGitHubTopN.value = baseTopN;
      return;
    }
    try {
      const raw = window.localStorage.getItem(RESULT_GITHUB_TOP_N_KEY);
      if (raw === null) {
        resultGitHubTopN.value = baseTopN;
        return;
      }
      const parsed = JSON.parse(raw) as unknown;
      if (parsed && typeof parsed === "object" && !Array.isArray(parsed)) {
        const entry = parsed as { baseTopN?: unknown; topN?: unknown };
        if (typeof entry.baseTopN === "number" && nonNegativeCount(entry.baseTopN, -1) === baseTopN) {
          resultGitHubTopN.value = nonNegativeCount(entry.topN, baseTopN);
          return;
        }
      }
      resultGitHubTopN.value = baseTopN;
    } catch (error) {
      appendLog("result.github_top_n.load_failed", error instanceof Error ? error.message : String(error));
      resultGitHubTopN.value = baseTopN;
    }
  }

  function saveResultGitHubTopN() {
    if (typeof window === "undefined") {
      return;
    }
    try {
      window.localStorage.setItem(
        RESULT_GITHUB_TOP_N_KEY,
        JSON.stringify({
          baseTopN: lastBaseGitHubTopN,
          topN: nonNegativeCount(resultGitHubTopN.value, 0),
        }),
      );
    } catch (error) {
      appendLog("result.github_top_n.save_failed", error instanceof Error ? error.message : String(error));
    }
  }

  function updateResultGitHubTopN(value: number) {
    resultGitHubTopN.value = nonNegativeCount(value, 0);
    saveResultGitHubTopN();
  }

  watch(
    () => nonNegativeCount(settings.uploadGitHubTopN, 20),
    (nextBase) => {
      if (!resultCloudflarePushSettingsHydrated || lastBaseGitHubTopN === nextBase) {
        return;
      }
      lastBaseGitHubTopN = nextBase;
      resultGitHubTopN.value = nextBase;
    },
  );

  watch(
    () => {
      const target = resolveTargetProvider();
      return `${target?.id ?? ""}\0${target?.recordName.trim() ?? ""}\0${target?.recordType ?? ""}\0${target?.topN ?? ""}`;
    },
    () => {
      if (!resultCloudflarePushSettingsHydrated) {
        return;
      }
      const target = resolveTargetProvider();
      if (!target) {
        return;
      }
      const nextBase = target.recordName.trim();
      const nextBaseType = normalizeResultCloudflareRecordType(target.recordType);
      const nextBaseTopN = nonNegativeCount(target.topN, 5);
      const targetChanged = resultCloudflarePushSettings.providerId !== target.id;
      if (targetChanged || lastBaseRecordName !== nextBase || lastBaseRecordType !== nextBaseType || lastBaseTopN !== nextBaseTopN) {
        resultCloudflarePushSettings.providerId = target.id;
        if (targetChanged || lastBaseRecordName !== nextBase) {
          resultCloudflarePushSettings.recordName = nextBase;
        }
        if (targetChanged || lastBaseRecordType !== nextBaseType) {
          resultCloudflarePushSettings.recordType = nextBaseType;
        }
        if (targetChanged || lastBaseTopN !== nextBaseTopN) {
          resultCloudflarePushSettings.topN = nextBaseTopN;
        }
        lastBaseRecordName = nextBase;
        lastBaseRecordType = nextBaseType;
        lastBaseTopN = nextBaseTopN;
      }
    },
  );

  watch(
    resultCloudflarePushSettings,
    () => {
      if (resultCloudflarePushSettingsHydrated) {
        saveResultCloudflarePushSettings();
      }
    },
    { deep: true },
  );

  function hydrateResultPushSettings() {
    loadResultCloudflarePushSettings();
    loadResultGitHubTopN();
    resultCloudflarePushSettingsHydrated = true;
  }

  return {
    resultCloudflarePushSettings,
    resultGitHubTopN,
    applyResultCloudflarePushSettings,
    loadResultCloudflarePushSettings,
    saveResultCloudflarePushSettings,
    updateResultCloudflarePushSettings,
    loadResultGitHubTopN,
    saveResultGitHubTopN,
    updateResultGitHubTopN,
    hydrateResultPushSettings,
  };
}
