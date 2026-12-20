<script setup vapor lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from "vue";
import { PhCaretDown, PhCloud } from "@phosphor-icons/vue";
import { registerAndroidSubLayer } from "../../composables/useAndroidBackHandler";
import type { DNSSubdomainSnapshot } from "../../lib/bridge";
import type { DNSProviderKind, DnsProviderForm, SettingsForm } from "../../lib/config/settingsForm";
import { DNS_PROVIDER_KINDS, dnsProviderPlatformLabel } from "../../lib/dns/providerRegistry";
import { L } from "../../lib/i18n";
import UiPopover from "../ui/UiPopover.vue";
import SettingsDnsProviderCard from "./SettingsDnsProviderCard.vue";
import { createDnsProviderForm, dnsProviderStatusClass, dnsProviderStatusText, dnsProviderTargetSummary, dnsProviderTitle, dnsSubdomainPreview, dnsSubdomainSelected } from "./dnsProviderSectionHelpers";
import { useDnsSubdomainSuggestions } from "./useDnsSubdomainSuggestions";
import type { SettingsSectionController } from "./types";

const props = defineProps<{
  dnsSubdomainErrors: Record<string, string>;
  dnsSubdomains: Record<string, DNSSubdomainSnapshot[]>;
  dnsSubdomainsLoading: Record<string, boolean>;
  sections: SettingsSectionController;
  settings: SettingsForm;
}>();

defineEmits<{
  (event: "load-dns-subdomains", providerId: string): void;
}>();

const collapsedCloudflareRoutingRuleIds = ref(new Set<string>());
const expandedDnsProviderIds = ref(new Set<string>());
const visibleDnsProviderSecrets = ref(new Set<string>());
const {
  activeSubdomainAnchor,
  activeSubdomainEntry,
  activeSubdomainOptionId,
  activeSubdomainProviderId,
  chooseSubdomainSuggestion,
  closeSubdomainSuggestions,
  dnsSubdomainOptions,
  filteredSubdomainOptions,
  handleSubdomainInput,
  handleSubdomainKeydown,
  highlightedSubdomainIndex,
  isSubdomainOptionSelected,
  isSubdomainPopoverOpen,
  isSubdomainPopoverOpenFor,
  openSubdomainSuggestions,
  subdomainOptionDomId,
  subdomainPopoverId,
} = useDnsSubdomainSuggestions(props);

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

function addDnsProvider(provider: DNSProviderKind) {
  const form = createDnsProviderForm(provider);
  props.settings.dnsProviders.push(form);
  expandedDnsProviderIds.value.add(form.id);
}

function removeDnsProvider(index: number) {
  const [removed] = props.settings.dnsProviders.splice(index, 1);
  if (removed) {
    expandedDnsProviderIds.value.delete(removed.id);
    if (removed.id === activeSubdomainProviderId.value) {
      closeSubdomainSuggestions();
    }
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

function dnsSubdomainSelectedFor(entry: DnsProviderForm) {
  return dnsSubdomainSelected(entry, dnsSubdomainOptions(entry.id));
}

function dnsProviderTargetSummaryFor(entry: DnsProviderForm) {
  return dnsProviderTargetSummary(entry, dnsSubdomainSelectedFor(entry));
}

function dnsSubdomainPreviewFor(entry: DnsProviderForm) {
  return dnsSubdomainPreview(entry, dnsSubdomainSelectedFor(entry));
}

function handleSubdomainInputFor(entry: DnsProviderForm, payload: { anchor: HTMLInputElement; event: Event }) {
  handleSubdomainInput(entry.id, payload.anchor, payload.event);
}
</script>

<template>
  <details id="settings-section-cloudflare" :open="sections.isOpen('cloudflare')" class="border-b border-slate-200 last:border-b-0" @toggle="sections.syncOpen('cloudflare', $event)">
    <summary class="settings-summary flex cursor-pointer items-center justify-between gap-3 bg-slate-50/70 px-4 py-2.5 transition hover:bg-slate-100/70 sm:px-5 sm:py-3 lg:px-5 lg:py-2.5">
      <h3 class="flex min-w-0 items-center text-sm font-semibold text-slate-800 sm:text-lg">
        <PhCloud class="mr-2 shrink-0 text-cf" size="20" weight="fill" />
        {{ L("域名解析平台配置", "DNS Providers") }}
      </h3>
      <div class="flex shrink-0 items-center gap-3">
        <span class="ui-pill ui-pill-subtle">{{ cloudflareConfigLabel }}</span>
        <PhCaretDown class="text-slate-400 transition" :class="sections.isOpen('cloudflare') ? 'rotate-180' : ''" size="18" />
      </div>
    </summary>
    <div v-if="sections.isMounted('cloudflare')" class="space-y-4 border-t border-slate-100 p-3 sm:p-4 lg:p-4">
      <p class="text-sm text-slate-500">
        {{ L("每个平台独立保存凭据、记录名称、记录类型、TTL 和 Top N。测速后自动推送、定时任务和手动推送都会写入全部已启用平台；凭据与目标完整时自动启用。", "Each provider stores its own credentials, record name, record type, TTL, and Top N. Post-probe, scheduled, and manual pushes write to all enabled providers.") }}
      </p>
      <div class="flex flex-wrap gap-2">
        <button v-for="kind in DNS_PROVIDER_KINDS" :key="kind" type="button" class="ui-button ui-button-secondary" @click="addDnsProvider(kind)">{{ L("添加 {platform} 平台", "Add {platform}", { platform: dnsProviderPlatformLabel(kind) }) }}</button>
      </div>
      <div v-if="settings.dnsProviders.length === 0" class="rounded-xl border border-dashed border-sky-200 bg-sky-50/70 px-4 py-3 text-sm text-slate-500">
        {{ L("还没有 DNS 平台。添加平台并填完整凭据后才会执行自动 DNS 推送。", "No DNS providers yet. Add a provider and complete its credentials to enable DNS push.") }}
      </div>

      <SettingsDnsProviderCard
        v-for="(entry, providerIndex) in settings.dnsProviders"
        :key="entry.id"
        :active-option-id="isSubdomainPopoverOpenFor(entry.id) ? activeSubdomainOptionId : undefined"
        :collapsed-rule-ids="collapsedCloudflareRoutingRuleIds"
        :entry="entry"
        :expanded="dnsProviderCardExpanded(entry.id)"
        :popover-id="subdomainPopoverId"
        :selected-subdomain="dnsSubdomainSelectedFor(entry)"
        :status-class="dnsProviderStatusClass(entry)"
        :status-text="dnsProviderStatusText(entry)"
        :subdomain-error="dnsSubdomainErrors[entry.id]"
        :subdomain-open="isSubdomainPopoverOpenFor(entry.id)"
        :subdomain-preview="dnsSubdomainPreviewFor(entry)"
        :subdomains="dnsSubdomainOptions(entry.id)"
        :subdomains-loading="Boolean(dnsSubdomainsLoading[entry.id])"
        :target-summary="dnsProviderTargetSummaryFor(entry)"
        :title="dnsProviderTitle(entry, providerIndex)"
        :visible-secrets="visibleDnsProviderSecrets"
        @input-subdomain="handleSubdomainInputFor(entry, $event)"
        @keydown-subdomain="handleSubdomainKeydown(entry, $event)"
        @load-subdomains="$emit('load-dns-subdomains', $event)"
        @open-subdomain="openSubdomainSuggestions(entry.id, $event)"
        @remove="removeDnsProvider(providerIndex)"
        @toggle-card="toggleDnsProviderCard(entry.id)"
      />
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
          <span class="block truncate text-xs text-slate-500">{{ item.subdomain }} · {{ item.status }}</span>
        </span>
        <span v-if="isSubdomainOptionSelected(activeSubdomainEntry, item)" class="shrink-0 text-xs font-bold text-primary">✓</span>
      </button>
    </div>
  </UiPopover>
</template>
