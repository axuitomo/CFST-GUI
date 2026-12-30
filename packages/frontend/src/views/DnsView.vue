<script setup vapor lang="ts">
import IconPhArrowsClockwise from "~icons/ph/arrows-clockwise";
import IconPhFunnel from "~icons/ph/funnel";
import IconPhGlobeHemisphereWest from "~icons/ph/globe-hemisphere-west";
import IconPhMagnifyingGlass from "~icons/ph/magnifying-glass";
import { computed, ref, watch } from "vue";
import type { DnsReadProviderOption, DnsRecordSnapshot, DnsSelfTestProviderOption, DnsSelfTestResult, ProbeResult } from "../lib/bridge";
import type { DnsProviderForm } from "../lib/config/settingsForm";
import { L } from "../lib/i18n";
import DnsPushDiffPanel from "../components/dns/DnsPushDiffPanel.vue";
import DnsSelfTestPanel from "../components/DnsSelfTestPanel.vue";
import UiBadge from "../components/ui/UiBadge.vue";
import UiButton from "../components/ui/UiButton.vue";
import UiCard from "../components/ui/UiCard.vue";
import UiEmptyState from "../components/ui/UiEmptyState.vue";
import UiInput from "../components/ui/UiInput.vue";
import UiSegmented from "../components/ui/UiSegmented.vue";

type DnsReadScope = "zone" | "configured" | "routes" | "custom";
type ConfiguredSource = "record" | "routes";
type DnsRecordTypeFilter = "all" | "A" | "AAAA";

// 当前配置记录的读取来源要跨启动保留：主记录名优先，也可读全部分流规则记录名。
const CONFIGURED_SOURCE_STORAGE_KEY = "cfst-dns-configured-source";

const dnsReadName = defineModel<string>("dnsReadName", { required: true });
const dnsReadProviderId = defineModel<string>("dnsReadProviderId", { required: true });
const dnsReadScope = defineModel<DnsReadScope>("dnsReadScope", { required: true });
const dnsRecordType = defineModel<DnsRecordTypeFilter>("dnsRecordType", { required: true });

const {
  dnsRecords,
  isLoadingDns,
  platform,
  provider = null,
  readProviders,
  readZoneName,
  resultRows = [],
  selfTestProviders,
  selfTestRunning,
  selfTestResult,
} = defineProps<{
  dnsRecords: DnsRecordSnapshot[];
  isLoadingDns: boolean;
  platform: "desktop" | "mobile";
  provider?: DnsProviderForm | null;
  readProviders: DnsReadProviderOption[];
  readZoneName: string;
  resultRows?: ProbeResult[];
  selfTestProviders: DnsSelfTestProviderOption[];
  selfTestRunning: boolean;
  selfTestResult: DnsSelfTestResult | null;
}>();

const emit = defineEmits<{
  (event: "fetch"): void;
  (event: "go-settings"): void;
  (event: "run-selftest", payload: { providerId: string; testName: string }): void;
}>();

const scopeOptions = computed<Array<{ copy: string; label: string; value: DnsReadScope }>>(() => [
  { copy: L("读取当前域名的全部 DNS 记录", "Read all DNS records for the current domain"), label: L("当前域名全部记录", "All Domain Records"), value: "zone" },
  { copy: L("读取所选平台配置里的记录名", "Read record names configured in the selected provider"), label: L("当前配置记录", "Configured Records"), value: "configured" },
  { copy: L("读取你输入的指定子域名记录", "Read records for a custom subdomain you enter"), label: L("指定子域名", "Custom Subdomain"), value: "custom" },
]);

const configuredSourceOptions = computed<Array<{ label: string; value: ConfiguredSource }>>(() => [
  { label: L("主记录名", "Primary Record"), value: "record" },
  { label: L("分流记录名", "Routing Records"), value: "routes" },
]);

const configuredSource = ref<ConfiguredSource>(readConfiguredSource());
watch(configuredSource, (value) => {
  try {
    window.localStorage.setItem(CONFIGURED_SOURCE_STORAGE_KEY, value);
  } catch {
    // 隐私模式或存储被禁用时只保留本次会话的选择。
  }
});

function readConfiguredSource(): ConfiguredSource {
  try {
    return window.localStorage.getItem(CONFIGURED_SOURCE_STORAGE_KEY) === "routes" ? "routes" : "record";
  } catch {
    return "record";
  }
}

// 当前配置记录卡同时对应 configured（主记录名）和 routes（分流规则记录名）两种读取。
const configuredScopeActive = computed(() => dnsReadScope.value === "configured" || dnsReadScope.value === "routes");
const configuredScopeCopy = computed(() => (configuredSource.value === "routes" ? L("读取所有启用分流规则的记录名", "Read record names of all enabled routing rules") : L("读取所选平台配置里的记录名", "Read record names configured in the selected provider")));

function scopeCardActive(scope: DnsReadScope) {
  return scope === "configured" ? configuredScopeActive.value : dnsReadScope.value === scope;
}

function scopeForConfiguredSource(source: ConfiguredSource): DnsReadScope {
  return source === "routes" ? "routes" : "configured";
}

function selectScope(scope: DnsReadScope) {
  dnsReadScope.value = scope === "configured" ? scopeForConfiguredSource(configuredSource.value) : scope;
}

function selectConfiguredSource(source: string) {
  const next: ConfiguredSource = source === "routes" ? "routes" : "record";
  configuredSource.value = next;
  dnsReadScope.value = scopeForConfiguredSource(next);
}

// 一级子域名按当前 Zone 补全：输入 test 时显示 test.<ZONE>，后端也按该标签模糊匹配。
const customNameCompletion = computed(() => {
  const typed = dnsReadName.value.trim().replace(/\.$/, "").toLowerCase();
  if (!typed || typed.includes(".") || !readZoneName) {
    return "";
  }
  return `${typed}.${readZoneName}`;
});

const typeOptions = computed<Array<{ label: string; value: DnsRecordTypeFilter }>>(() => [
  { label: L("全部类型", "All Types"), value: "all" },
  { label: L("仅 A", "A Only"), value: "A" },
  { label: L("仅 AAAA", "AAAA Only"), value: "AAAA" },
]);

const activeReadProvider = computed(() => readProviders.find((item) => item.id === dnsReadProviderId.value) || null);
const readButtonDisabled = computed(() => isLoadingDns || !activeReadProvider.value || (dnsReadScope.value === "custom" && !dnsReadName.value.trim()));
const providerPlatformLabels = computed<Record<string, string>>(() => ({
  aliyun: L("阿里云 DNS", "Aliyun DNS"),
  cloudflare: "Cloudflare",
  dnshe: "DNSHE",
  dnspod: "DNSPod",
}));
const providerName = computed(() => providerPlatformLabels.value[activeReadProvider.value?.provider || ""] || L("所选平台", "the selected provider"));
</script>

<template>
  <section v-if="platform === 'desktop'" class="space-y-5">
    <UiCard as="article" padding="none" class="overflow-hidden">
      <div class="border-b border-line bg-surface-soft px-5 py-4">
        <div class="flex flex-wrap items-start justify-between gap-4">
          <div class="min-w-0">
            <h3 class="flex items-center text-base font-semibold text-ink">
              <IconPhGlobeHemisphereWest class="mr-2 text-primary" width="20" height="20" aria-hidden="true" />
              {{ L("DNS 记录读取", "Read DNS Records") }}
            </h3>
            <p class="mt-1 text-sm text-ink-muted">{{ L("读取所选平台当前域名或指定子域名的 DNS 记录。切换平台只影响读取，不会改动推送目标。", "Read DNS records for the selected provider's domain or a custom subdomain. Switching providers here only affects reading and never changes push targets.") }}</p>
          </div>
          <UiButton variant="primary" :disabled="readButtonDisabled" @click="emit('fetch')">
            <IconPhArrowsClockwise width="16" height="16" aria-hidden="true" />
            {{ isLoadingDns ? L("读取中", "Reading") : L("读取记录", "Read Records") }}
          </UiButton>
        </div>
      </div>

      <div class="grid items-start gap-4 p-5 lg:grid-cols-[minmax(0,1fr)_minmax(16rem,0.42fr)]">
        <div class="space-y-4">
          <label class="block">
            <span class="ui-label">{{ L("读取平台", "Provider") }}</span>
            <select v-model="dnsReadProviderId" class="ui-field">
              <option v-for="item in readProviders" :key="item.id" :value="item.id">{{ item.label }}</option>
            </select>
            <p v-if="readProviders.length === 0" class="mt-2 text-xs text-warning">{{ L("还没有保存的 DNS 平台；先去“系统配置”添加并填写凭据。", "No saved DNS providers yet; add one and enter credentials in Settings first.") }}</p>
            <p v-else class="mt-2 text-xs text-ink-muted">{{ L("只影响本次读取，不会改动任何推送记录。", "Affects this read only and does not alter any push records.") }}</p>
          </label>

          <div class="grid gap-3 md:grid-cols-3">
            <div v-for="option in scopeOptions" :key="option.value" class="flex flex-col rounded-card border text-left transition" :class="scopeCardActive(option.value) ? 'border-primary bg-info-surface text-ink' : 'border-line bg-surface text-ink-secondary hover:border-line-strong'" @click="selectScope(option.value)">
              <!-- 整张卡都要能点：容器统一处理点击，切换器自己停掉冒泡；按钮只是键盘语义。 -->
              <button type="button" class="flex flex-1 flex-col items-start justify-start px-4 py-3 text-left" :aria-pressed="scopeCardActive(option.value)" @click.stop="selectScope(option.value)">
                <span class="block text-sm font-semibold">{{ option.label }}</span>
                <span class="mt-1 block text-xs text-ink-muted">{{ option.value === "configured" ? configuredScopeCopy : option.copy }}</span>
              </button>
              <div v-if="option.value === 'configured'" class="mx-4 mb-3" @click.stop>
                <UiSegmented :model-value="configuredSource" :options="configuredSourceOptions" :aria-label="L('当前配置记录的读取来源', 'Source for configured records')" size="sm" block @update:model-value="selectConfiguredSource" />
              </div>
            </div>
          </div>

          <label v-if="dnsReadScope === 'custom'" class="block">
            <span class="ui-label">{{ L("指定子域名 / 记录名", "Subdomain / Record Name") }}</span>
            <div class="relative">
              <IconPhMagnifyingGlass class="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-ink-faint" width="16" height="16" aria-hidden="true" />
              <input v-model="dnsReadName" type="text" class="ui-field pl-9 font-mono" placeholder="sub.example.com" />
            </div>
            <p class="mt-2 text-xs text-ink-muted">
              <template v-if="customNameCompletion">{{ L("一级子域名按当前 Zone 补全：", "Single-label subdomain completed with current Zone: ") }}<span class="font-mono text-ink-secondary">{{ customNameCompletion }}</span></template>
              <template v-else>{{ L("只填一级子域名（如 test）会按当前 Zone 模糊匹配；填完整记录名时精确匹配。", "Entering a single label (e.g., test) matches against the current Zone; a full record name matches exactly.") }}</template>
            </p>
          </label>
        </div>

        <UiCard tone="subtle" padding="md" class="p-4">
          <div class="mb-3 flex items-center gap-2 text-sm font-semibold text-ink-secondary">
            <IconPhFunnel width="17" height="17" aria-hidden="true" />
            {{ L("筛选", "Filter") }}
          </div>
          <label>
            <span class="ui-label">{{ L("记录类型", "Record Type") }}</span>
            <select v-model="dnsRecordType" class="ui-field">
              <option v-for="option in typeOptions" :key="option.value" :value="option.value">{{ option.label }}</option>
            </select>
          </label>
          <p class="mt-3 text-xs text-ink-muted">{{ L("默认读取所有类型；平台支持服务端筛选时直接下推，否则在本地按类型过滤。", "Reads all types by default; uses server-side filtering when supported, otherwise filters locally.") }}</p>
        </UiCard>
      </div>
    </UiCard>

    <UiCard as="article" padding="none" class="overflow-hidden">
      <div class="flex flex-wrap items-center justify-between gap-4 border-b border-line bg-surface-soft px-5 py-3">
        <div class="min-w-0">
          <h3 class="text-base font-semibold text-ink">{{ L("线上记录", "Live Records") }}</h3>
          <p class="mt-1 text-sm text-ink-muted">{{ L("当前读取条件下匹配的 {provider} DNS 记录快照。", "Snapshot of matching {provider} DNS records for the current query.", { provider: providerName }) }}</p>
        </div>
        <UiBadge tone="info">{{ isLoadingDns ? L("同步中...", "Syncing...") : L("{count} 条记录", "{count} records", { count: dnsRecords.length }) }}</UiBadge>
      </div>

      <div class="table-scroll desktop-data-table-scroll">
        <table class="desktop-data-table desktop-dns-table text-sm">
          <thead class="text-left text-ink-muted">
            <tr>
              <th class="px-4 py-2.5 font-semibold">{{ L("类型", "Type") }}</th>
              <th class="px-4 py-2.5 font-semibold">{{ L("名称", "Name") }}</th>
              <th class="px-4 py-2.5 font-semibold">{{ L("内容", "Content") }}</th>
              <th class="px-4 py-2.5 font-semibold">TTL</th>
              <th class="px-4 py-2.5 font-semibold">{{ L("代理", "Proxied") }}</th>
              <th class="px-4 py-2.5 font-semibold">{{ L("备注", "Comment") }}</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-line-subtle">
            <tr v-for="record in dnsRecords" :key="record.id || `${record.type}-${record.name}-${record.content}`" class="desktop-data-row">
              <td class="whitespace-nowrap px-4 py-3 text-ink-secondary">{{ record.type }}</td>
              <td class="max-w-[13rem] truncate px-4 py-3 font-medium text-ink">{{ record.name }}</td>
              <td class="max-w-[13rem] truncate px-4 py-3 font-mono text-xs text-ink-secondary">{{ record.content }}</td>
              <td class="whitespace-nowrap px-4 py-3 tabular-nums text-ink-secondary">{{ record.ttl }}</td>
              <td class="whitespace-nowrap px-4 py-3 text-ink-secondary">{{ record.proxied ? L("是", "Yes") : L("否", "No") }}</td>
              <td class="max-w-[14rem] truncate px-4 py-3 text-ink-secondary">{{ record.comment || "-" }}</td>
            </tr>
            <tr v-if="dnsRecords.length === 0">
              <td colspan="6" class="p-4">
                <UiEmptyState :title="L('还没有记录。', 'No records yet.')" :description="L('先选择平台并在系统配置中补全凭据，再点击上方“读取记录”。', 'Select a provider and complete its credentials in Settings, then click &quot;Read Records&quot; above.')">
                  <template #actions>
                    <UiButton variant="ghost" @click="emit('go-settings')">{{ L("去系统配置", "Go to Settings") }}</UiButton>
                  </template>
                </UiEmptyState>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </UiCard>

    <DnsPushDiffPanel :live-records="dnsRecords" :provider="provider" :result-rows="resultRows" />

    <DnsSelfTestPanel :providers="selfTestProviders" :result="selfTestResult" :running="selfTestRunning" @run="emit('run-selftest', $event)" />
  </section>

  <section v-else class="space-y-4">
    <UiCard as="article" padding="none" class="p-4">
      <div class="mb-4 flex items-start justify-between gap-3">
        <div class="min-w-0">
          <h3 class="flex items-center text-sm font-semibold text-ink">
            <IconPhGlobeHemisphereWest class="mr-2 text-primary" width="18" height="18" aria-hidden="true" />
            {{ L("DNS 记录读取", "Read DNS Records") }}
          </h3>
          <p class="mt-1 text-xs text-ink-muted">{{ L("读取所选平台当前域名或指定子域名的 DNS 记录。", "Read DNS records for the selected provider's domain or a custom subdomain.") }}</p>
        </div>
        <UiButton variant="primary" size="sm" :disabled="readButtonDisabled" @click="emit('fetch')">
          {{ isLoadingDns ? L("读取中", "Reading") : L("读取", "Read") }}
        </UiButton>
      </div>

      <div class="space-y-3">
        <label class="block">
          <span class="ui-label">{{ L("读取平台", "Provider") }}</span>
          <select v-model="dnsReadProviderId" class="ui-field">
            <option v-for="item in readProviders" :key="item.id" :value="item.id">{{ item.label }}</option>
          </select>
          <p v-if="readProviders.length === 0" class="mt-2 text-xs text-warning">{{ L("还没有保存的 DNS 平台；先去“系统配置”添加并填写凭据。", "No saved DNS providers yet; add one and enter credentials in Settings first.") }}</p>
        </label>

        <div v-for="option in scopeOptions" :key="option.value" class="flex flex-col rounded-card border text-left transition" :class="scopeCardActive(option.value) ? 'border-primary bg-info-surface text-ink' : 'border-line bg-surface text-ink-secondary'" @click="selectScope(option.value)">
          <button type="button" class="flex flex-1 flex-col items-start justify-start px-3 py-2.5 text-left" :aria-pressed="scopeCardActive(option.value)" @click.stop="selectScope(option.value)">
            <span class="block text-sm font-semibold">{{ option.label }}</span>
            <span class="mt-1 block text-xs text-ink-muted">{{ option.value === "configured" ? configuredScopeCopy : option.copy }}</span>
          </button>
          <div v-if="option.value === 'configured'" class="mx-3 mb-2.5" @click.stop>
            <UiSegmented :model-value="configuredSource" :options="configuredSourceOptions" :aria-label="L('当前配置记录的读取来源', 'Source for configured records')" size="sm" block @update:model-value="selectConfiguredSource" />
          </div>
        </div>
      </div>

      <label v-if="dnsReadScope === 'custom'" class="mt-4 block">
        <span class="ui-label">{{ L("指定子域名 / 记录名", "Subdomain / Record Name") }}</span>
        <UiInput v-model="dnsReadName" placeholder="sub.example.com" class="font-mono" />
        <p class="mt-2 text-xs text-ink-muted">
          <template v-if="customNameCompletion">{{ L("一级子域名按当前 Zone 补全：", "Single-label subdomain completed with current Zone: ") }}<span class="font-mono text-ink-secondary">{{ customNameCompletion }}</span></template>
          <template v-else>{{ L("只填一级子域名（如 test）会按当前 Zone 模糊匹配；填完整记录名时精确匹配。", "Entering a single label (e.g., test) matches against the current Zone; a full record name matches exactly.") }}</template>
        </p>
      </label>

      <label class="mt-4 block">
        <span class="ui-label">{{ L("记录类型", "Record Type") }}</span>
        <select v-model="dnsRecordType" class="ui-field">
          <option v-for="option in typeOptions" :key="option.value" :value="option.value">{{ option.label }}</option>
        </select>
      </label>
    </UiCard>

    <UiCard as="article" padding="none" class="p-4">
      <div class="mb-4 flex items-center justify-between gap-3">
        <h3 class="text-sm font-semibold text-ink">{{ L("线上记录 ({count})", "Live Records ({count})", { count: dnsRecords.length }) }}</h3>
        <UiBadge tone="info">{{ isLoadingDns ? L("同步中", "Syncing") : L("只读", "Read-only") }}</UiBadge>
      </div>

      <UiEmptyState v-if="dnsRecords.length === 0" :title="L('还没有记录。', 'No records yet.')" :description="L('先选择平台并补齐凭据，再点击“读取”。', 'Select a provider and complete its credentials, then tap &quot;Read&quot;.')">
        <template #actions>
          <UiButton variant="ghost" @click="emit('go-settings')">{{ L("去系统配置", "Go to Settings") }}</UiButton>
        </template>
      </UiEmptyState>

      <div v-else class="space-y-3">
        <UiCard v-for="record in dnsRecords" :key="record.id || `${record.type}-${record.name}-${record.content}`" as="article" tone="subtle" padding="sm">
          <div class="flex items-start justify-between gap-3">
            <div class="min-w-0">
              <p class="break-all font-mono text-sm font-semibold text-ink">{{ record.content }}</p>
              <p class="mt-1 break-all text-xs text-ink-muted">{{ record.name }}</p>
            </div>
            <UiBadge :tone="record.proxied ? 'success' : 'neutral'" class="shrink-0">
              {{ record.proxied ? L("已代理", "Proxied") : L("直连", "DNS Only") }}
            </UiBadge>
          </div>
          <div class="mt-3 flex flex-wrap gap-2 text-xs tabular-nums text-ink-muted">
            <span>{{ record.type }}</span>
            <span>TTL {{ record.ttl }}</span>
            <span class="break-all">{{ record.comment || L("无备注", "No comment") }}</span>
          </div>
        </UiCard>
      </div>
    </UiCard>

    <DnsPushDiffPanel :live-records="dnsRecords" :provider="provider" :result-rows="resultRows" />

    <DnsSelfTestPanel :compact="true" :providers="selfTestProviders" :result="selfTestResult" :running="selfTestRunning" @run="emit('run-selftest', $event)" />
  </section>
</template>
