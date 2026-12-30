<script setup vapor lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import IconPhArrowsClockwise from "~icons/ph/arrows-clockwise";
import IconPhCaretDown from "~icons/ph/caret-down";
import IconPhCloudFill from "~icons/ph/cloud-fill";
import IconPhEye from "~icons/ph/eye";
import IconPhEyeSlash from "~icons/ph/eye-slash";
import { registerAndroidSubLayer } from "../../composables/useAndroidBackHandler";
import { closePopover, getActivePopoverId, nextPopoverId, openPopover } from "../../composables/usePopoverLayer";
import type { DNSSubdomainSnapshot, ProbeResult } from "../../lib/bridge";
import type { CloudflareRoutingRuleForm, DNSProviderKind, DnsProviderForm, SettingsForm } from "../../lib/config/settingsForm";
import { evaluateRoutingRuleHits } from "../../lib/dns/pushPreview";
import { dnsProviderFormComplete } from "../../lib/dns/providerForm";
import { DNS_PROVIDER_KINDS, dnsProviderCredentialLabels, dnsProviderDefaultTTL, dnsProviderPlatformLabel, dnsProviderRecordNameHint, dnsProviderSpec } from "../../lib/dns/providerRegistry";
import { isComposingInputEvent, isImeComposing } from "../../lib/app/ime";
import { readNumberInput } from "../../lib/app/valueCoerce";
import { L } from "../../lib/i18n";
import AppDialog from "../ui/AppDialog.vue";
import RegionTokenInput from "../ui/RegionTokenInput.vue";
import UiPopover from "../ui/UiPopover.vue";
import UiSegmented, { type UiSegmentedOption } from "../ui/UiSegmented.vue";
import UiBadge, { type UiBadgeTone } from "../ui/UiBadge.vue";
import UiButton from "../ui/UiButton.vue";
import UiChip from "../ui/UiChip.vue";

const filterModeOptions = computed<UiSegmentedOption[]>(() => [
  { value: "allow", label: L("白名单", "Allowlist") },
  { value: "deny", label: L("黑名单", "Denylist") },
]);
import { ttlOptions, type SettingsSectionController } from "./types";

const props = defineProps<{
  dnsSubdomainErrors: Record<string, string>;
  dnsSubdomains: Record<string, DNSSubdomainSnapshot[]>;
  dnsSubdomainsLoading: Record<string, boolean>;
  resultRows?: ProbeResult[];
  sections: SettingsSectionController;
  settings: SettingsForm;
}>();

defineEmits<{
  (event: "load-dns-subdomains", providerId: string): void;
}>();

const collapsedCloudflareRoutingRuleIds = ref(new Set<string>());
const expandedRoutingPreviewRuleIds = ref(new Set<string>());
const expandedDnsProviderIds = ref(new Set<string>());
const detailsRef = ref<HTMLDetailsElement | null>(null);
const pendingDeleteProviderId = ref<string | null>(null);
const pendingDeleteProvider = computed(() => (pendingDeleteProviderId.value ? (props.settings.dnsProviders.find((entry) => entry.id === pendingDeleteProviderId.value) ?? null) : null));
const pendingDeleteMessage = computed(() => {
  const provider = pendingDeleteProvider.value;
  if (!provider) return "";
  const name = dnsProviderTitle(provider, props.settings.dnsProviders.indexOf(provider));
  return L("确定删除「{name}」吗？删除后将立即保存配置，且不再向该平台推送 DNS 记录。", 'Delete "{name}"? This will save immediately and stop pushing DNS records to this provider.', { name });
});

function ruleHitPreview(rule: CloudflareRoutingRuleForm) {
  return evaluateRoutingRuleHits(props.resultRows ?? [], rule);
}

function toggleRoutingPreview(ruleId: string) {
  const next = new Set(expandedRoutingPreviewRuleIds.value);
  if (next.has(ruleId)) next.delete(ruleId);
  else next.add(ruleId);
  expandedRoutingPreviewRuleIds.value = next;
}
const visibleDnsProviderSecrets = ref(new Set<string>());
const subdomainPopoverId = nextPopoverId("dnshe-subdomain");
const activePopoverId = getActivePopoverId();
const activeSubdomainProviderId = ref<string | null>(null);
const activeSubdomainAnchor = ref<HTMLInputElement | null>(null);
const highlightedSubdomainIndex = ref(-1);
const showAllSubdomainOptions = ref(false);

let unregisterBackSubLayer: (() => void) | null = null;
onMounted(() => {
  unregisterBackSubLayer = registerAndroidSubLayer("settings", () => {
    if (!props.sections.isOpen("cloudflare") || expandedDnsProviderIds.value.size === 0) {
      return false;
    }
    const expanded = [...expandedDnsProviderIds.value];
    const lastId = expanded[expanded.length - 1];
    if (lastId) {
      expandedDnsProviderIds.value.delete(lastId);
      return true;
    }
    return false;
  });
});
onBeforeUnmount(() => {
  closeSubdomainSuggestions();
  unregisterBackSubLayer?.();
  unregisterBackSubLayer = null;
});

const enabledDnsProviderCount = computed(() => props.settings.dnsProviders.filter((entry) => entry.enabled).length);
const cloudflareConfigLabel = computed(() => {
  const total = props.settings.dnsProviders.length;
  if (total === 0) return L("未添加平台", "No providers");
  return L("{enabled}/{total} 个平台启用", "{enabled}/{total} enabled", { enabled: enabledDnsProviderCount.value, total });
});

function toggleCloudflareRoutingRule(id: string) {
  const collapsed = collapsedCloudflareRoutingRuleIds.value;
  if (collapsed.has(id)) collapsed.delete(id);
  else collapsed.add(id);
}

function createCloudflareRoutingRule(provider: DnsProviderForm): CloudflareRoutingRuleForm {
  const index = provider.routingRules.length + 1;
  return {
    enabled: true,
    filterMode: "allow",
    filterTokens: "",
    id: `${provider.id}-route-${Date.now()}-${index}`,
    name: L("分流规则 {index}", "Routing Rule {index}", { index }),
    recordName: "",
    recordType: "ALL",
    topN: 5,
  };
}

function addCloudflareRoutingRule(provider: DnsProviderForm) {
  provider.routingRules.push(createCloudflareRoutingRule(provider));
}

function removeCloudflareRoutingRule(provider: DnsProviderForm, index: number) {
  provider.routingRules.splice(index, 1);
}

function createDnsProviderForm(provider: DNSProviderKind): DnsProviderForm {
  return {
    allowCNAME: false,
    apiKey: "",
    apiSecret: "",
    apiToken: "",
    enabled: true,
    id: `${provider}-${Date.now().toString(36)}`,
    label: dnsProviderPlatformLabel(provider),
    maskedKey: "",
    maskedSecret: "",
    maskedToken: "",
    provider,
    recordName: "",
    recordType: "A",
    routingEnabled: false,
    routingRules: [],
    subdomain: "",
    subdomainId: 0,
    topN: 5,
    ttl: dnsProviderDefaultTTL(provider),
    zoneId: "",
  };
}

function addDnsProvider(provider: DNSProviderKind) {
  const form = createDnsProviderForm(provider);
  props.settings.dnsProviders.push(form);
  expandedDnsProviderIds.value.add(form.id);
}

function requestRemoveDnsProvider(id: string) {
  pendingDeleteProviderId.value = id;
}

function cancelRemoveDnsProvider() {
  pendingDeleteProviderId.value = null;
}

function confirmRemoveDnsProvider() {
  const id = pendingDeleteProviderId.value;
  pendingDeleteProviderId.value = null;
  if (!id) return;
  const index = props.settings.dnsProviders.findIndex((entry) => entry.id === id);
  if (index < 0) return;
  const [removed] = props.settings.dnsProviders.splice(index, 1);
  if (removed) {
    expandedDnsProviderIds.value.delete(removed.id);
    if (removed.id === activeSubdomainProviderId.value) {
      closeSubdomainSuggestions();
    }
    detailsRef.value?.dispatchEvent(new Event("change", { bubbles: true }));
  }
}

function dnsProviderCardExpanded(id: string) {
  return expandedDnsProviderIds.value.has(id);
}

function toggleDnsProviderCard(id: string) {
  const expanded = expandedDnsProviderIds.value;
  if (expanded.has(id)) {
    expanded.delete(id);
    if (id === activeSubdomainProviderId.value) {
      closeSubdomainSuggestions();
    }
  } else expanded.add(id);
}

function dnsProviderStatusText(entry: DnsProviderForm) {
  if (!entry.enabled) return L("已停用", "Disabled");
  return dnsProviderFormComplete(entry) ? L("已就绪", "Ready") : L("待补全", "Incomplete");
}

function dnsProviderStatusTone(entry: DnsProviderForm): UiBadgeTone {
  if (!entry.enabled) return "neutral";
  return dnsProviderFormComplete(entry) ? "success" : "warning";
}

function dnsSubdomainOptions(providerId: string): DNSSubdomainSnapshot[] {
  return props.dnsSubdomains[providerId] ?? [];
}

const activeSubdomainEntry = computed(() => {
  const id = activeSubdomainProviderId.value;
  if (!id) return null;
  return props.settings.dnsProviders.find((entry) => entry.id === id) ?? null;
});

const filteredSubdomainOptions = computed<DNSSubdomainSnapshot[]>(() => {
  const entry = activeSubdomainEntry.value;
  if (!entry) return [];
  const options = dnsSubdomainOptions(entry.id);
  const query = entry.subdomain.trim().toLowerCase();
  if (showAllSubdomainOptions.value || !query) return options;
  return options.filter((item) => item.subdomain.toLowerCase().includes(query) || item.full_domain.toLowerCase().includes(query) || item.rootdomain.toLowerCase().includes(query));
});

const isSubdomainPopoverOpen = computed(() => Boolean(activeSubdomainEntry.value) && activePopoverId.value === subdomainPopoverId && filteredSubdomainOptions.value.length > 0);

function isSubdomainPopoverOpenFor(providerId: string) {
  return isSubdomainPopoverOpen.value && activeSubdomainProviderId.value === providerId;
}

function subdomainOptionDomId(index: number) {
  return `${subdomainPopoverId}-option-${index}`;
}

const activeSubdomainOptionId = computed(() => {
  const idx = highlightedSubdomainIndex.value;
  return idx >= 0 && idx < filteredSubdomainOptions.value.length ? subdomainOptionDomId(idx) : undefined;
});

function isSubdomainOptionSelected(entry: DnsProviderForm | null, item: DNSSubdomainSnapshot) {
  if (!entry) return false;
  const value = entry.subdomain.trim().toLowerCase();
  if (!value) return false;
  return item.subdomain.toLowerCase() === value || item.full_domain.toLowerCase() === value;
}

function closeSubdomainSuggestions() {
  activeSubdomainProviderId.value = null;
  activeSubdomainAnchor.value = null;
  highlightedSubdomainIndex.value = -1;
  showAllSubdomainOptions.value = false;
  closePopover(subdomainPopoverId);
}

function openSubdomainSuggestions(providerId: string, anchorEl: HTMLInputElement | null, showAll = true) {
  activeSubdomainProviderId.value = providerId;
  activeSubdomainAnchor.value = anchorEl;
  showAllSubdomainOptions.value = showAll;
  highlightedSubdomainIndex.value = -1;
  if (filteredSubdomainOptions.value.length > 0) {
    openPopover(subdomainPopoverId);
  } else {
    closePopover(subdomainPopoverId);
  }
}

function handleSubdomainInput(providerId: string, anchorEl: HTMLInputElement | null, event?: Event) {
  if (event && isComposingInputEvent(event)) return;
  openSubdomainSuggestions(providerId, anchorEl, false);
}

function chooseSubdomainSuggestion(entry: DnsProviderForm | null, item: DNSSubdomainSnapshot) {
  if (!entry) return;
  const inputEl = activeSubdomainAnchor.value;
  entry.subdomain = item.subdomain || item.full_domain;
  closeSubdomainSuggestions();
  inputEl?.dispatchEvent(new Event("change", { bubbles: true }));
}

function handleSubdomainKeydown(entry: DnsProviderForm, event: KeyboardEvent) {
  if (isImeComposing(event)) return;
  const options = dnsSubdomainOptions(entry.id);
  if (event.key === "ArrowDown") {
    if (options.length === 0) return;
    event.preventDefault();
    if (!isSubdomainPopoverOpenFor(entry.id)) {
      openSubdomainSuggestions(entry.id, event.currentTarget as HTMLInputElement, true);
    }
    const list = filteredSubdomainOptions.value;
    if (list.length > 0) {
      highlightedSubdomainIndex.value = highlightedSubdomainIndex.value < 0 ? 0 : (highlightedSubdomainIndex.value + 1) % list.length;
    }
    return;
  }
  if (event.key === "ArrowUp") {
    if (options.length === 0) return;
    event.preventDefault();
    if (!isSubdomainPopoverOpenFor(entry.id)) {
      openSubdomainSuggestions(entry.id, event.currentTarget as HTMLInputElement, true);
    }
    const list = filteredSubdomainOptions.value;
    if (list.length > 0) {
      highlightedSubdomainIndex.value = highlightedSubdomainIndex.value <= 0 ? list.length - 1 : highlightedSubdomainIndex.value - 1;
    }
    return;
  }
  if (event.key === "Enter" && isSubdomainPopoverOpenFor(entry.id) && highlightedSubdomainIndex.value >= 0) {
    const selected = filteredSubdomainOptions.value[highlightedSubdomainIndex.value];
    if (selected) {
      event.preventDefault();
      chooseSubdomainSuggestion(entry, selected);
    }
    return;
  }
  if (event.key === "Escape" && isSubdomainPopoverOpenFor(entry.id)) {
    event.preventDefault();
    event.stopPropagation();
    closeSubdomainSuggestions();
    return;
  }
  if (event.key === "Tab" && isSubdomainPopoverOpenFor(entry.id)) {
    closeSubdomainSuggestions();
  }
}

watch(filteredSubdomainOptions, (options) => {
  if (!activeSubdomainEntry.value) {
    return;
  }
  if (highlightedSubdomainIndex.value >= options.length) {
    highlightedSubdomainIndex.value = -1;
  }
  if (options.length > 0 && document.activeElement === activeSubdomainAnchor.value) {
    openPopover(subdomainPopoverId);
  } else if (options.length === 0) {
    closePopover(subdomainPopoverId);
  }
});

watch(
  () => props.sections.isOpen("cloudflare"),
  (open) => {
    if (!open) {
      closeSubdomainSuggestions();
    }
  },
);

function dnsSubdomainSelected(entry: DnsProviderForm): DNSSubdomainSnapshot | undefined {
  const value = entry.subdomain.trim().toLowerCase();
  if (!value) return undefined;
  return dnsSubdomainOptions(entry.id).find((item) => item.subdomain.toLowerCase() === value || item.full_domain.toLowerCase() === value);
}

function dnsComposedTarget(entry: DnsProviderForm) {
  if (dnsSubdomainSelected(entry)) return "";
  const value = entry.subdomain.trim();
  const base = entry.recordName.trim().replace(/\.$/, "");
  if (!value || value.includes(".") || !base) return "";
  if (base.toLowerCase().startsWith(`${value.toLowerCase()}.`)) return base;
  return `${value}.${base}`;
}

function dnsProviderTargetSummary(entry: DnsProviderForm) {
  const composed = dnsProviderSpec(entry.provider).supportsSubdomain ? dnsComposedTarget(entry) : "";
  if (composed) return composed;
  const recordName = entry.recordName.trim();
  if (recordName) return recordName;
  const subdomain = entry.subdomain.trim();
  if (dnsProviderSpec(entry.provider).supportsSubdomain && subdomain) return L("子域名 {subdomain}", "Subdomain {subdomain}", { subdomain });
  return L("尚未填写记录名", "Record name not set");
}

function dnsSubdomainPreview(entry: DnsProviderForm) {
  const selected = dnsSubdomainSelected(entry);
  if (selected) return selected.full_domain;
  const value = entry.subdomain.trim();
  if (value.includes(".")) return value;
  if (value) {
    if (!entry.recordName.trim()) return L("{value}（需填写完整域名）", "{value} (full domain required)", { value });
    return dnsComposedTarget(entry) || L("{value}（保存后解析）", "{value} (resolved on save)", { value });
  }
  return entry.recordName.trim() || L("保存后按账号下的子域名自动匹配", "Auto-matched by subdomain on save");
}

function dnsProviderSecretsVisible(key: string) {
  return visibleDnsProviderSecrets.value.has(key);
}

function toggleDnsProviderSecrets(key: string) {
  const visible = visibleDnsProviderSecrets.value;
  if (visible.has(key)) visible.delete(key);
  else visible.add(key);
}

function dnsProviderTitle(entry: DnsProviderForm, index: number) {
  if (entry.label.trim()) return entry.label.trim();
  const platform = dnsProviderPlatformLabel(entry.provider);
  const target = entry.recordName.trim() || (dnsProviderSpec(entry.provider).supportsSubdomain && entry.subdomain.trim() ? L("子域名 {subdomain}", "Subdomain {subdomain}", { subdomain: entry.subdomain.trim() }) : "");
  return target ? `${platform} · ${target}` : L("{platform} 平台 {index}", "{platform} Provider {index}", { index: index + 1, platform });
}
</script>

<template>
  <details id="settings-section-cloudflare" ref="detailsRef" :open="sections.isOpen('cloudflare')" class="border-b border-line last:border-b-0" @toggle="sections.syncOpen('cloudflare', $event)">
    <summary class="settings-summary flex cursor-pointer items-center justify-between gap-3 bg-surface-soft px-4 py-2.5 transition hover:bg-surface-hover sm:px-5 sm:py-3 lg:px-5 lg:py-2.5">
      <h3 class="flex min-w-0 items-center text-sm font-semibold text-ink sm:text-lg">
        <IconPhCloudFill class="mr-2 shrink-0 text-cf" width="20" height="20" aria-hidden="true" />
        {{ L("域名解析平台配置", "DNS Providers") }}
      </h3>
      <div class="flex shrink-0 items-center gap-3">
        <UiBadge tone="info">{{ cloudflareConfigLabel }}</UiBadge>
        <IconPhCaretDown class="text-ink-faint transition" :class="sections.isOpen('cloudflare') ? 'rotate-180' : ''" width="18" height="18" aria-hidden="true" />
      </div>
    </summary>
    <div v-if="sections.isMounted('cloudflare')" class="space-y-4 border-t border-line-subtle p-3 sm:p-4 lg:p-4">
      <p class="text-sm text-ink-muted">
        {{ L("每个平台独立保存凭据、记录名称、记录类型、TTL 和 Top N。测速后自动推送、定时任务和手动推送都会写入全部已启用平台；凭据与目标完整时自动启用。", "Each provider stores its own credentials, record name, record type, TTL, and Top N. Post-probe, scheduled, and manual pushes write to all enabled providers.") }}
      </p>
      <div class="flex flex-wrap gap-2">
        <UiButton v-for="kind in DNS_PROVIDER_KINDS" :key="kind" variant="secondary" @click="addDnsProvider(kind)">{{ L("添加 {platform} 平台", "Add {platform}", { platform: dnsProviderPlatformLabel(kind) }) }}</UiButton>
      </div>
      <div v-if="settings.dnsProviders.length === 0" class="rounded-card border border-dashed border-info-line bg-info-surface px-4 py-3 text-sm text-ink-muted">
        {{ L("还没有 DNS 平台。添加平台并填完整凭据后才会执行自动 DNS 推送。", "No DNS providers yet. Add a provider and complete its credentials to enable DNS push.") }}
      </div>

      <div v-for="(entry, providerIndex) in settings.dnsProviders" :key="entry.id" class="rounded-card border border-line bg-surface-soft">
        <div class="flex flex-wrap items-center justify-between gap-3 px-4 py-3">
          <button
            type="button"
            class="flex min-w-0 flex-1 basis-[13rem] items-center gap-2 text-left"
            :aria-expanded="dnsProviderCardExpanded(entry.id)"
            :aria-label="`${dnsProviderCardExpanded(entry.id) ? L('折叠', 'Collapse') : L('展开', 'Expand')} ${dnsProviderTitle(entry, providerIndex)}`"
            @click="toggleDnsProviderCard(entry.id)"
          >
            <span class="min-w-0 flex-1">
              <span class="flex min-w-0 items-center gap-2">
                <span class="min-w-0 truncate text-sm font-semibold text-ink-secondary">{{ dnsProviderTitle(entry, providerIndex) }}</span>
                <UiBadge :tone="dnsProviderStatusTone(entry)" class="shrink-0">{{ dnsProviderStatusText(entry) }}</UiBadge>
              </span>
              <span class="block truncate text-xs text-ink-muted">{{ dnsProviderPlatformLabel(entry.provider) }} · {{ dnsProviderTargetSummary(entry) }}</span>
            </span>
            <IconPhCaretDown class="shrink-0 text-ink-faint transition" :class="dnsProviderCardExpanded(entry.id) ? 'rotate-180' : ''" width="16" height="16" aria-hidden="true" />
          </button>
          <div class="flex shrink-0 items-center gap-4">
            <label class="flex items-center gap-2 text-sm text-ink-secondary">
              <input v-model="entry.enabled" type="checkbox" class="h-4 w-4 rounded border-line-strong text-primary focus:ring-primary" />
              {{ L("启用", "Enabled") }}
            </label>
            <button type="button" class="text-sm font-semibold text-danger hover:text-danger" @click.stop="requestRemoveDnsProvider(entry.id)">{{ L("删除", "Delete") }}</button>
          </div>
        </div>

        <div v-show="dnsProviderCardExpanded(entry.id)" class="space-y-3 border-t border-line p-4">
          <div class="grid gap-3 md:grid-cols-2">
            <label>
              <span class="ui-label">{{ L("平台备注名", "Provider Label") }}</span>
              <input v-model="entry.label" type="text" class="ui-field" :placeholder="L('主域名 / 备用域名', 'Primary / Backup')" />
            </label>
            <label>
              <span class="ui-label">{{ dnsProviderSpec(entry.provider).tokenOnly ? L("记录名称", "Record Name") : L("完整域名", "Full Domain") }}</span>
              <input v-model="entry.recordName" :placeholder="dnsProviderSpec(entry.provider).tokenOnly ? 'edge.example.com' : 'api.example.com'" type="text" class="ui-field font-mono" />
              <p v-if="!dnsProviderSpec(entry.provider).tokenOnly" class="mt-2 text-xs text-ink-muted">{{ dnsProviderRecordNameHint(entry.provider) }}</p>
            </label>

            <template v-if="!dnsProviderSpec(entry.provider).tokenOnly">
              <label>
                <span class="ui-label">{{ dnsProviderCredentialLabels(entry.provider).idLabel }}</span>
                <input v-model="entry.apiKey" :placeholder="entry.maskedKey || dnsProviderCredentialLabels(entry.provider).idPlaceholder" :type="dnsProviderSecretsVisible(entry.id) ? 'text' : 'password'" class="ui-field font-mono" autocomplete="off" />
              </label>
              <label>
                <span class="ui-label">{{ dnsProviderCredentialLabels(entry.provider).secretLabel }}</span>
                <input v-model="entry.apiSecret" :placeholder="entry.maskedSecret || dnsProviderCredentialLabels(entry.provider).secretHint" :type="dnsProviderSecretsVisible(entry.id) ? 'text' : 'password'" class="ui-field font-mono" autocomplete="off" />
              </label>
              <div class="flex justify-end md:col-span-2">
                <UiButton variant="ghost" class="px-4" @click="toggleDnsProviderSecrets(entry.id)">
                  <component :is="dnsProviderSecretsVisible(entry.id) ? IconPhEyeSlash : IconPhEye" width="18" height="18" aria-hidden="true" />
                  {{ dnsProviderSecretsVisible(entry.id) ? L("隐藏凭据", "Hide Credentials") : L("显示凭据", "Show Credentials") }}
                </UiButton>
              </div>
              <div v-if="dnsProviderSpec(entry.provider).supportsSubdomain" class="md:col-span-2">
                <label :for="`dns-provider-subdomain-${entry.id}`" class="ui-label">{{ L("子域名（可选）", "Subdomain (Optional)") }}</label>
                <div class="grid gap-2 sm:grid-cols-[minmax(0,1fr)_auto] sm:gap-3">
                  <input
                    :id="`dns-provider-subdomain-${entry.id}`"
                    v-model="entry.subdomain"
                    autocomplete="off"
                    role="combobox"
                    aria-autocomplete="list"
                    :aria-expanded="isSubdomainPopoverOpenFor(entry.id)"
                    :aria-controls="isSubdomainPopoverOpenFor(entry.id) ? subdomainPopoverId : undefined"
                    :aria-activedescendant="isSubdomainPopoverOpenFor(entry.id) ? activeSubdomainOptionId : undefined"
                    class="ui-field font-mono"
                    placeholder="test"
                    type="text"
                    @focus="openSubdomainSuggestions(entry.id, $event.currentTarget as HTMLInputElement)"
                    @click="openSubdomainSuggestions(entry.id, $event.currentTarget as HTMLInputElement)"
                    @input="handleSubdomainInput(entry.id, $event.currentTarget as HTMLInputElement, $event)"
                    @keydown="handleSubdomainKeydown(entry, $event)"
                  />
                  <UiButton variant="secondary" class="px-4" :disabled="props.dnsSubdomainsLoading[entry.id]" @click="$emit('load-dns-subdomains', entry.id)">
                    <IconPhArrowsClockwise :class="{ 'animate-spin': props.dnsSubdomainsLoading[entry.id] }" width="16" height="16" aria-hidden="true" />
                    {{ props.dnsSubdomainsLoading[entry.id] ? L("读取中", "Loading") : L("读取子域名", "Load Subdomains") }}
                  </UiButton>
                </div>
                <p class="mt-2 text-xs text-ink-muted">
                  {{ L("填子域名标签（如 test）或完整域名；账号下没有同名子域时，标签会解析为 test.<上方完整域名>，留空时按上方完整域名匹配。", "Enter a subdomain label (e.g. test) or full domain; labels resolve as test.<full domain> when needed, or leave blank to match the full domain above.") }}
                </p>
                <div class="mt-2 flex flex-wrap items-center gap-2 text-xs">
                  <span class="text-ink-muted">{{ L("当前目标：", "Target: ") }}</span>
                  <UiBadge tone="info" class="font-mono">{{ dnsSubdomainPreview(entry) }}</UiBadge>
                  <UiBadge v-if="dnsSubdomainSelected(entry)" tone="success">{{ dnsSubdomainSelected(entry)?.status || L("已选择", "Selected") }}</UiBadge>
                </div>
                <p v-if="dnsSubdomainOptions(entry.id).length > 0" class="mt-2 text-xs text-ink-muted">{{ L("已读取 {count} 个子域名，可在输入框中输入标签或从下拉提示中选择。", "Loaded {count} subdomain(s); type a label or pick from the suggestions.", { count: dnsSubdomainOptions(entry.id).length }) }}</p>
                <p v-if="props.dnsSubdomainErrors[entry.id]" class="mt-2 text-xs text-danger">{{ props.dnsSubdomainErrors[entry.id] }}</p>
              </div>
            </template>

            <template v-else>
              <div class="md:col-span-2">
                <label :for="`dns-provider-token-${entry.id}`" class="ui-label">API Token</label>
                <div class="grid gap-2 sm:grid-cols-[minmax(0,1fr)_auto] sm:gap-3">
                  <input :id="`dns-provider-token-${entry.id}`" v-model="entry.apiToken" :placeholder="entry.maskedToken || L('重新输入完整 Token 以保存', 'Enter full Token to save')" :type="dnsProviderSecretsVisible(entry.id) ? 'text' : 'password'" class="ui-field font-mono" autocomplete="off" />
                  <UiButton variant="ghost" class="px-4" @click="toggleDnsProviderSecrets(entry.id)">
                    <component :is="dnsProviderSecretsVisible(entry.id) ? IconPhEyeSlash : IconPhEye" width="18" height="18" aria-hidden="true" />
                    {{ dnsProviderSecretsVisible(entry.id) ? L("隐藏 Token", "Hide Token") : L("显示 Token", "Show Token") }}
                  </UiButton>
                </div>
              </div>
              <label class="md:col-span-2">
                <span class="ui-label">Zone ID</span>
                <input v-model="entry.zoneId" type="text" class="ui-field font-mono" />
              </label>
            </template>

            <div class="grid gap-3 md:col-span-2 md:grid-cols-3">
              <label>
                <span class="ui-label">{{ L("记录类型", "Record Type") }}</span>
                <select v-model="entry.recordType" class="ui-field">
                  <option v-if="dnsProviderSpec(entry.provider).supportsRecordTypeAll" value="ALL">ALL / A + AAAA</option>
                  <option value="A">A / IPv4</option>
                  <option value="AAAA">AAAA / IPv6</option>
                </select>
                <p v-if="dnsProviderSpec(entry.provider).tokenOnly" class="mt-2 text-xs text-ink-muted">{{ L("IPv4 写入 A，IPv6 写入 AAAA；上传固定使用灰色解析。", "IPv4 writes A, IPv6 writes AAAA; records are always DNS-only (unproxied).") }}</p>
              </label>
              <label v-if="dnsProviderSpec(entry.provider).tokenOnly">
                <span class="ui-label">TTL</span>
                <select v-model.number="entry.ttl" class="ui-field">
                  <option v-for="option in ttlOptions()" :key="option.value" :value="option.value">{{ option.label }}</option>
                </select>
              </label>
              <label v-else>
                <span class="ui-label">{{ L("TTL（秒）", "TTL (s)") }}</span>
                <input :value="entry.ttl" min="60" type="number" class="ui-field" @input="entry.ttl = readNumberInput($event, entry.ttl)" />
              </label>
              <label>
                <span class="ui-label">Top N</span>
                <input :value="entry.topN" min="0" type="number" class="ui-field" @input="entry.topN = readNumberInput($event, entry.topN)" />
                <p class="mt-2 text-xs text-ink-muted">{{ L("0 表示不限数量；仅推送阶段测试通过的结果。", "0 means unlimited; pushes only stage-passed results.") }}</p>
              </label>
            </div>
            <label class="flex items-start gap-3 rounded-card border border-warning-line bg-warning-surface px-4 py-3 md:col-span-2">
              <input v-model="entry.allowCNAME" type="checkbox" class="mt-1 h-4 w-4 rounded border-line-strong text-primary focus:ring-primary" />
              <span class="min-w-0">
                <span class="block text-sm font-semibold text-ink">{{ L("允许修改 CNAME", "Allow Overwriting CNAME") }}</span>
                <span class="text-xs text-ink-muted">{{ L("默认关闭。关闭时，目标记录名上存在 CNAME 会拒绝本次推送，不会删除别名；开启后按覆盖语义先删除 CNAME 再写入 A/AAAA。", "Disabled by default. When off, existing CNAME records block the push; when on, CNAME is removed before writing A/AAAA.") }}</span>
              </span>
            </label>
          </div>

          <div class="space-y-3 border-t border-line pt-3">
            <label class="flex items-start gap-3">
              <input v-model="entry.routingEnabled" type="checkbox" class="mt-1 h-4 w-4 rounded border-line-strong text-primary focus:ring-primary" />
              <span class="min-w-0">
                <span class="block text-sm font-semibold text-ink">{{ L("启用分流设置", "Enable Routing Rules") }}</span>
                <span class="text-xs text-ink-muted">{{ L("阶段测试通过的结果按国家/COLO 规则分别覆盖推送到指定 DNS 记录名。所有 DNS 平台都支持。", "Overwrite specific DNS record names per country/COLO rule using stage-passed results. Supported by all providers.") }}</span>
              </span>
            </label>
            <p class="text-xs text-ink-muted">{{ L("国家/COLO 筛选词支持 JP,HKG,NRT,US,UK；国家码遵循 ISO 3166-1 alpha-2，UK 兼容为 GB。", "Country/COLO tokens support JP,HKG,NRT,US,UK; ISO 3166-1 alpha-2 (UK maps to GB).") }}</p>
            <div v-if="entry.routingRules.length > 0" class="space-y-3">
              <div v-for="(rule, ruleIndex) in entry.routingRules" :key="rule.id" class="rounded-card border border-line bg-surface-soft p-4">
                <div class="flex flex-wrap items-center justify-between gap-3">
                  <label class="flex items-center gap-2 text-sm font-semibold text-ink-secondary">
                    <input v-model="rule.enabled" type="checkbox" class="h-4 w-4 rounded border-line-strong text-primary focus:ring-primary" />
                    {{ L("启用规则", "Enable Rule") }}
                  </label>
                  <span v-if="collapsedCloudflareRoutingRuleIds.has(rule.id)" class="min-w-0 truncate text-sm text-ink-secondary">{{ rule.name || L("规则 {index}", "Rule {index}", { index: ruleIndex + 1 }) }}</span>
                  <div class="flex items-center gap-2">
                    <UiChip
                      v-if="(resultRows?.length ?? 0) > 0"
                      class="shrink-0 rounded-full px-2.5 py-0.5 tabular-nums"
                      :class="ruleHitPreview(rule).selected.length > 0 ? 'border-success-line bg-success-surface text-success' : 'border-warning-line bg-warning-surface text-warning'"
                      :title="L('点击预览命中的前 5 条 IP', 'Click to preview matched IPs')"
                      @click="toggleRoutingPreview(rule.id)"
                    >
                      {{ L("命中 {hit} 条", "{hit} hit", { hit: ruleHitPreview(rule).selected.length }) }}
                    </UiChip>
                    <button
                      type="button"
                      class="flex items-center gap-1 text-sm font-medium text-ink-secondary hover:text-ink"
                      :aria-expanded="!collapsedCloudflareRoutingRuleIds.has(rule.id)"
                      :aria-label="collapsedCloudflareRoutingRuleIds.has(rule.id) ? L('展开规则', 'Expand rule') : L('折叠规则', 'Collapse rule')"
                      @click="toggleCloudflareRoutingRule(rule.id)"
                    >
                      <IconPhCaretDown class="transition" :class="collapsedCloudflareRoutingRuleIds.has(rule.id) ? '' : 'rotate-180'" width="16" height="16" aria-hidden="true" />
                      {{ collapsedCloudflareRoutingRuleIds.has(rule.id) ? L("展开", "Expand") : L("折叠", "Collapse") }}
                    </button>
                    <button type="button" class="text-sm font-semibold text-danger hover:text-danger" @click="removeCloudflareRoutingRule(entry, ruleIndex)">{{ L("删除", "Delete") }}</button>
                  </div>
                </div>
                <div v-if="expandedRoutingPreviewRuleIds.has(rule.id) && (resultRows?.length ?? 0) > 0" class="mt-2 rounded-lg border border-line bg-surface-soft px-3 py-2 text-xs">
                  <p v-if="ruleHitPreview(rule).selected.length === 0" class="text-warning">{{ L("当前结果中没有满足该规则的 IP。", "No current probe results match this rule.") }}</p>
                  <div v-else class="flex flex-wrap items-center gap-1.5 font-mono">
                    <span v-for="item in ruleHitPreview(rule).selected.slice(0, 5)" :key="`${rule.id}-${item.address}-${item.test_port}`" class="rounded border border-line bg-surface px-1.5 py-0.5 text-[11px] text-ink-secondary"> {{ item.address }}{{ item.colo ? ` · ${item.colo}` : "" }} </span>
                    <span v-if="ruleHitPreview(rule).selected.length > 5" class="text-[11px] text-ink-muted">+{{ ruleHitPreview(rule).selected.length - 5 }}</span>
                  </div>
                </div>
                <div v-if="!collapsedCloudflareRoutingRuleIds.has(rule.id)" class="mt-3 grid gap-3 md:grid-cols-2">
                  <label>
                    <span class="ui-label">{{ L("规则名称", "Rule Name") }}</span>
                    <input v-model="rule.name" type="text" class="ui-field" :placeholder="L('日本优选', 'Japan Edge')" />
                  </label>
                  <label>
                    <span class="ui-label">{{ L("目标 DNS 记录名", "Target DNS Record") }}</span>
                    <input v-model="rule.recordName" type="text" class="ui-field font-mono" placeholder="jp.example.com" />
                  </label>
                  <label>
                    <span class="ui-label">{{ L("记录类型", "Record Type") }}</span>
                    <select v-model="rule.recordType" class="ui-field w-full max-w-[14rem]">
                      <option value="ALL">ALL / A + AAAA</option>
                      <option value="A">A / IPv4</option>
                      <option value="AAAA">AAAA / IPv6</option>
                    </select>
                  </label>
                  <div>
                    <span class="ui-label">{{ L("白名单/黑名单", "Allowlist / Denylist") }}</span>
                    <UiSegmented :model-value="rule.filterMode" :options="filterModeOptions" :aria-label="L('白名单/黑名单', 'Allowlist / Denylist')" size="sm" @update:model-value="rule.filterMode = $event === 'deny' ? 'deny' : 'allow'" />
                    <p class="mt-2 text-xs text-ink-muted">{{ rule.filterMode === "deny" ? L("黑名单：排除匹配项", "Denylist: exclude matches") : L("白名单：只上传匹配项", "Allowlist: upload matches only") }}</p>
                  </div>
                  <div class="space-y-1.5">
                    <span class="ui-label">{{ L("国家/COLO 筛选词", "Country / COLO Tokens") }}</span>
                    <RegionTokenInput v-model="rule.filterTokens" :aria-label="L('国家/COLO 筛选词', 'Country / COLO Tokens')" placeholder="JP,HKG,NRT,US,UK" />
                  </div>
                  <label>
                    <span class="ui-label">{{ L("规则 Top N", "Rule Top N") }}</span>
                    <input :value="rule.topN" min="0" type="number" class="ui-field" @input="rule.topN = readNumberInput($event, rule.topN)" />
                    <p class="mt-2 text-xs text-ink-muted">{{ L("0 表示该规则不限数量。", "0 means unlimited for this rule.") }}</p>
                  </label>
                </div>
              </div>
            </div>
            <div v-else class="rounded-card border border-dashed border-info-line bg-info-surface px-4 py-3 text-sm text-ink-muted">{{ L("尚未添加分流规则。关闭分流或没有启用规则时，将继续使用单记录名 Top N 推送。", "No routing rules added yet. When disabled or empty, single-record Top N push is used.") }}</div>
            <div class="flex justify-end">
              <UiButton variant="secondary" @click="addCloudflareRoutingRule(entry)">{{ L("新增规则", "Add Rule") }}</UiButton>
            </div>
          </div>
        </div>
      </div>
    </div>
  </details>

  <UiPopover :open="isSubdomainPopoverOpen" :anchor-el="activeSubdomainAnchor" :popover-id="subdomainPopoverId" :aria-label="L('DNSHE 子域名建议', 'DNSHE Subdomain Suggestions')" :match-anchor-width="true" :min-width="220" align="start" role="listbox" @close="closeSubdomainSuggestions">
    <div class="flex flex-col gap-0.5 py-0.5">
      <button
        v-for="(item, index) in filteredSubdomainOptions"
        :id="subdomainOptionDomId(index)"
        :key="item.id || `${item.full_domain}-${item.subdomain}`"
        type="button"
        role="option"
        :aria-selected="isSubdomainOptionSelected(activeSubdomainEntry, item)"
        :data-option-active="isSubdomainOptionSelected(activeSubdomainEntry, item) ? 'true' : undefined"
        class="ui-select-option flex w-full items-center justify-between gap-2 rounded-lg px-2.5 py-2 text-left text-sm transition"
        :class="[isSubdomainOptionSelected(activeSubdomainEntry, item) ? 'ui-select-option-selected font-medium' : '', highlightedSubdomainIndex === index && !isSubdomainOptionSelected(activeSubdomainEntry, item) ? 'ui-select-option-highlighted' : '']"
        @mouseenter="highlightedSubdomainIndex = index"
        @click="chooseSubdomainSuggestion(activeSubdomainEntry, item)"
      >
        <span class="min-w-0 flex-1">
          <span class="block truncate font-mono text-sm">{{ item.full_domain || item.subdomain }}</span>
          <span class="block truncate text-xs text-ink-muted">{{ item.subdomain }} · {{ item.status }}</span>
        </span>
        <span v-if="isSubdomainOptionSelected(activeSubdomainEntry, item)" class="shrink-0 text-xs font-bold text-primary">✓</span>
      </button>
    </div>
  </UiPopover>

  <AppDialog controlled :open="Boolean(pendingDeleteProvider)" tone="danger" :title="L('删除 DNS 平台', 'Delete DNS Provider')" :message="pendingDeleteMessage" :confirm-text="L('删除', 'Delete')" :cancel-text="L('取消', 'Cancel')" @confirm="confirmRemoveDnsProvider" @cancel="cancelRemoveDnsProvider" />
</template>
