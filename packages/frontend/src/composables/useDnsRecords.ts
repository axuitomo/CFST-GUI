// DNS 记录读取域（重构计划 §4.2）：读取状态/子域名/记录列表/目标标签解析。
// 从 App.vue 原样迁出；跨域回调经 deps 注入。
import { computed, ref, watch } from "vue";
import { listDnsRecords, listDnsSubdomains, normalizeDnsRecords, type DnsRecordSnapshot, type DNSSubdomainSnapshot, type DnsReadProviderOption, type TaskTone } from "../lib/bridge";
import { dnsProviderFormComplete, dnsProviderPlatformLabel } from "../lib/dns/providerForm";
import type { DnsProviderForm, SettingsForm } from "../lib/config/settingsForm";
import { asCount, asRecord, asString } from "../lib/app/valueCoerce";
import { L } from "../lib/i18n";
import type { ToastTone, ViewName } from "../lib/app/types";
import type { buildConfigSnapshot as buildConfigSnapshotFrom } from "../lib/config/snapshotBuild";

export interface DnsRecordsDeps {
  settings: SettingsForm;
  buildConfigSnapshot: () => ReturnType<typeof buildConfigSnapshotFrom>;
  appendLog: (event: string, payload: unknown) => void;
  showToast: (message: string, tone?: ToastTone) => void;
  setStatus: (next: { title: string; detail: string; tone: TaskTone }) => void;
  pushActivity: (title: string, detail: string) => void;
  navigateTo: (view: ViewName) => void;
  selectedView: () => string;
}

export function useDnsRecords(deps: DnsRecordsDeps) {
  const { settings, buildConfigSnapshot, appendLog, showToast, setStatus, pushActivity, navigateTo } = deps;
  const dnsReadName = ref("");
  const dnsReadProviderId = ref("");
  const dnsReadScope = ref<"zone" | "configured" | "routes" | "custom">("zone");
  const dnsRecordType = ref<"all" | "A" | "AAAA">("all");
  const dnsRecords = ref<DnsRecordSnapshot[]>([]);
  const dnsSubdomainErrors = ref<Record<string, string>>({});
  const dnsSubdomainsByProvider = ref<Record<string, DNSSubdomainSnapshot[]>>({});
  const dnsZoneNames = ref<Record<string, string>>({});
  const dnsSubdomainsLoading = ref<Record<string, boolean>>({});
  const isLoadingDns = ref(false);
  let fetchRecordsContextSeq = 0;
  let activeFetchRecordsToken = 0;
  const subdomainSeqByProvider = new Map<string, number>();
  const activeSubdomainTokenByProvider = new Map<string, number>();

  function dnsProviderResolvedRecordName(entry: DnsProviderForm) {
    const recordName = entry.recordName.trim().replace(/\.$/, "");
    const subdomain = entry.subdomain.trim();
    if (entry.provider !== "dnshe" || subdomain === "" || subdomain.includes(".")) {
      return recordName || subdomain;
    }
    const known = dnsSubdomainsByProvider.value[entry.id] ?? [];
    if (known.some((item) => item.subdomain.toLowerCase() === subdomain.toLowerCase() || item.full_domain.toLowerCase() === subdomain.toLowerCase())) {
      return recordName || subdomain;
    }
    if (!recordName) {
      return subdomain;
    }
    if (recordName.toLowerCase().startsWith(`${subdomain.toLowerCase()}.`)) {
      return recordName;
    }
    return `${subdomain}.${recordName}`;
  }

  function dnsProviderZoneName(entry: DnsProviderForm) {
    const target = dnsProviderResolvedRecordName(entry);
    if (entry.provider !== "dnshe") {
      return target;
    }
    const subdomain = entry.subdomain.trim().replace(/\.$/, "");
    if (subdomain.includes(".")) {
      return subdomain.toLowerCase();
    }
    const known = dnsSubdomainsByProvider.value[entry.id] ?? [];
    let best = "";
    for (const item of known) {
      const full = (item.full_domain || `${item.subdomain}.${item.rootdomain}`).trim().replace(/\.$/, "").toLowerCase();
      if (!full) {
        continue;
      }
      if (full === target.toLowerCase() || target.toLowerCase().endsWith(`.${full}`)) {
        if (full.length > best.length) {
          best = full;
        }
      }
    }
    return best || target;
  }

  function dnsProviderTargetLabel(entry: DnsProviderForm) {
    const recordName = entry.recordName.trim();
    if (recordName) {
      return dnsProviderResolvedRecordName(entry);
    }
    if (entry.provider === "dnshe" && entry.subdomain.trim()) {
      return L("子域名 {sub}", "Subdomain {sub}", { sub: entry.subdomain.trim() });
    }
    return "";
  }

  // 当前平台的 Zone 域名：读取成功后由后端回报；DNSHE 的子域名本身就是 Zone。
  const dnsReadZoneName = computed(() => {
    const providerId = dnsReadProviderId.value.trim();
    if (!providerId) {
      return "";
    }
    const cached = dnsZoneNames.value[providerId];
    if (cached) {
      return cached;
    }
    const entry = settings.dnsProviders.find((item) => item.id === providerId);
    return entry?.provider === "dnshe" ? dnsProviderZoneName(entry) : "";
  });

  async function loadDnsProviderSubdomains(providerId: string, silent = false) {
    const provider = settings.dnsProviders.find((entry) => entry.id === providerId);
    if (!provider || provider.provider !== "dnshe") {
      return;
    }
    const requestSeq = (subdomainSeqByProvider.get(providerId) ?? 0) + 1;
    subdomainSeqByProvider.set(providerId, requestSeq);
    activeSubdomainTokenByProvider.set(providerId, requestSeq);
    dnsSubdomainsLoading.value = { ...dnsSubdomainsLoading.value, [providerId]: true };
    dnsSubdomainErrors.value = { ...dnsSubdomainErrors.value, [providerId]: "" };
    try {
      const result = await listDnsSubdomains({
        config: buildConfigSnapshot(),
        provider_id: providerId,
      });
      const currentProvider = settings.dnsProviders.find((entry) => entry.id === providerId);
      if (subdomainSeqByProvider.get(providerId) !== requestSeq || !currentProvider || currentProvider.provider !== "dnshe") {
        return;
      }
      appendLog("bridge.list_dns_subdomains", result);
      if (!result.ok) {
        dnsSubdomainErrors.value = { ...dnsSubdomainErrors.value, [providerId]: result.message || L("读取 DNSHE 子域名失败。", "Failed to load DNSHE subdomains.") };
        if (!silent) {
          showToast(result.message || L("读取 DNSHE 子域名失败", "Failed to load DNSHE subdomains"), "error");
        }
        return;
      }
      const data = asRecord(result.data);
      const items = Array.isArray(data.subdomains)
        ? data.subdomains.map((item) => {
            const record = asRecord(item);
            return {
              full_domain: asString(record.full_domain),
              id: asCount(record.id, 0),
              rootdomain: asString(record.rootdomain),
              status: asString(record.status),
              subdomain: asString(record.subdomain),
            };
          })
        : [];
      dnsSubdomainsByProvider.value = { ...dnsSubdomainsByProvider.value, [providerId]: items };
      if (!silent) {
        showToast(items.length > 0 ? L("已读取 {count} 个 DNSHE 子域名", "Loaded {count} DNSHE subdomains", { count: items.length }) : L("该账号下没有可用子域名", "No subdomains available in this account"), items.length > 0 ? "success" : "info");
      }
    } finally {
      if (activeSubdomainTokenByProvider.get(providerId) === requestSeq) {
        dnsSubdomainsLoading.value = { ...dnsSubdomainsLoading.value, [providerId]: false };
      }
    }
  }

  async function fetchDnsRecords() {
    if (dnsReadScope.value === "custom" && !dnsReadName.value.trim()) {
      void navigateTo("dns");
      showToast(L("请输入要读取的子域名或记录名", "Enter a subdomain or record name to query"), "error");
      return;
    }

    const requestSeq = ++fetchRecordsContextSeq;
    activeFetchRecordsToken = requestSeq;
    const requestProviderId = dnsReadProviderId.value.trim();
    isLoadingDns.value = true;

    try {
      const payload: Record<string, unknown> = {
        config: buildConfigSnapshot(),
        scope: dnsReadScope.value,
      };
      if (requestProviderId) {
        payload.provider_id = requestProviderId;
      }
      if (dnsReadScope.value === "custom") {
        payload.name = dnsReadName.value.trim();
      }
      if (dnsRecordType.value !== "all") {
        payload.record_type = dnsRecordType.value;
      }

      const result = await listDnsRecords(payload);
      if (requestSeq !== fetchRecordsContextSeq || dnsReadProviderId.value.trim() !== requestProviderId || deps.selectedView() !== "dns") {
        return;
      }
      const data = asRecord(result.data);
      appendLog("bridge.list_dns_records", result);
      if (!result.ok) {
        setStatus({
          detail: result.message || L("读取 DNS 记录失败。", "Failed to load DNS records."),
          title: L("DNS 读取失败", "DNS Read Failed"),
          tone: "failed",
        });
        pushActivity(L("读取 DNS 失败", "DNS Read Failed"), result.message || L("未能读取所选平台的 DNS 记录。", "Unable to read DNS records from selected provider."));
        showToast(L("读取 DNS 失败", "Failed to read DNS records"), "error");
        return;
      }

      dnsRecords.value = normalizeDnsRecords(data.records);
      // Zone 名只用于"输入一级子域名自动补全为 test.<ZONE>"的提示，读不到就不提示。
      const zoneName = asString(data.zone_name).trim().toLowerCase().replace(/\.$/, "");
      if (zoneName && requestProviderId) {
        dnsZoneNames.value = { ...dnsZoneNames.value, [requestProviderId]: zoneName };
      }
      pushActivity(L("DNS 已同步", "DNS Synced"), result.message || L("共加载 {count} 条记录。", "Loaded {count} records.", { count: dnsRecords.value.length }));
      showToast(dnsRecords.value.length > 0 ? L("已同步 {count} 条记录", "Synced {count} records", { count: dnsRecords.value.length }) : L("当前没有匹配记录", "No matching records found"), "info");
    } finally {
      if (activeFetchRecordsToken === requestSeq) {
        isLoadingDns.value = false;
      }
    }
  }

  const dnsReadProviders = computed<DnsReadProviderOption[]>(() =>
    settings.dnsProviders.map((entry) => ({
      enabled: entry.enabled,
      id: entry.id,
      label: entry.label.trim() || `${dnsProviderPlatformLabel(entry.provider)}${dnsProviderTargetLabel(entry) ? ` · ${dnsProviderTargetLabel(entry)}` : ""}`,
      provider: entry.provider,
      recordName: dnsProviderResolvedRecordName(entry),
      status: entry.enabled ? (dnsProviderFormComplete(entry) ? L("已就绪", "Ready") : L("待补全", "Incomplete")) : L("已停用", "Disabled"),
    })),
  );

  watch(
    dnsReadProviders,
    (providers) => {
      if (providers.some((provider) => provider.id === dnsReadProviderId.value)) {
        return;
      }
      const ready = providers.find((provider) => provider.enabled && (provider.status === "已就绪" || provider.status === "Ready"));
      dnsReadProviderId.value = ready?.id || providers[0]?.id || "";
    },
    { immediate: true },
  );

  watch(
    () =>
      deps.selectedView() === "dns" || deps.selectedView() === "settings"
        ? settings.dnsProviders
            .filter((entry) => entry.enabled && entry.provider === "dnshe")
            .map((entry) => entry.id)
            .join(",")
        : "",
    (ids) => {
      if (!ids) {
        return;
      }
      for (const id of ids.split(",")) {
        const entry = settings.dnsProviders.find((item) => item.id === id);
        const hasCredentials = Boolean(entry && (entry.apiKey.trim() || entry.maskedKey) && (entry.apiSecret.trim() || entry.maskedSecret));
        if (hasCredentials && !dnsSubdomainsByProvider.value[id] && !dnsSubdomainsLoading.value[id]) {
          void loadDnsProviderSubdomains(id, true);
        }
      }
    },
    { immediate: true },
  );

  watch(dnsReadProviderId, () => {
    fetchRecordsContextSeq += 1;
    dnsRecords.value = [];
  });

  watch(
    () => deps.selectedView(),
    (view) => {
      if (view !== "dns") {
        fetchRecordsContextSeq += 1;
      }
    },
  );

  return {
    dnsReadName,
    dnsReadProviderId,
    dnsReadScope,
    dnsRecordType,
    dnsRecords,
    dnsSubdomainErrors,
    dnsSubdomainsByProvider,
    dnsSubdomainsLoading,
    isLoadingDns,
    dnsReadProviders,
    dnsReadZoneName,
    dnsZoneNames,
    dnsProviderTargetLabel,
    dnsProviderZoneName,
    dnsProviderResolvedRecordName,
    fetchDnsRecords,
    loadDnsProviderSubdomains,
  };
}
