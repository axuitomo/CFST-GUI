<script setup vapor lang="ts">
import { computed } from "vue";
import type { SettingsForm } from "../../lib/config/settingsForm";
import { L } from "../../lib/i18n";
import { canaryProviderDisplayTitle, canaryProviderTags, type SettingsSectionController } from "./types";

const props = defineProps<{
  sections: SettingsSectionController;
  settings: SettingsForm;
}>();

const enabledDnsProviders = computed(() => props.settings.dnsProviders.filter((entry) => entry.enabled));
const enabledProviderCards = computed(() => enabledDnsProviders.value.map((provider) => ({ provider, tags: canaryProviderTags(provider) })));
const selectedEnabledProviders = computed(() => enabledDnsProviders.value.filter((entry) => isProviderSelected(entry.id)));
const allProvidersSelected = computed(() => enabledDnsProviders.value.length > 0 && selectedEnabledProviders.value.length === enabledDnsProviders.value.length);
const hasCnameSkippedProviders = computed(() => selectedEnabledProviders.value.some((entry) => !entry.allowCNAME));

function isProviderSelected(providerId: string) {
  return props.settings.canaryProviderIds.includes(providerId);
}

function toggleProviderSelection(providerId: string) {
  const index = props.settings.canaryProviderIds.indexOf(providerId);
  if (index >= 0) {
    props.settings.canaryProviderIds.splice(index, 1);
  } else {
    props.settings.canaryProviderIds.push(providerId);
  }
}

function toggleAllProviders() {
  if (allProvidersSelected.value) {
    props.settings.canaryProviderIds = props.settings.canaryProviderIds.filter((id) => !enabledDnsProviders.value.some((entry) => entry.id === id));
    return;
  }
  const next = new Set(props.settings.canaryProviderIds);
  for (const provider of enabledDnsProviders.value) {
    next.add(provider.id);
  }
  props.settings.canaryProviderIds = [...next];
}

function openDnsProviders() {
  props.sections.open("cloudflare");
  if (typeof document === "undefined") return;
  document.getElementById("settings-section-cloudflare")?.scrollIntoView({ behavior: "smooth", block: "start" });
}
</script>

<template>
  <div class="rounded-xl border border-slate-200 bg-slate-50/70 p-3 sm:p-4">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <span class="text-sm font-semibold text-slate-700">{{ L("托管平台（已选 {selected}/{total}）", "Managed Providers ({selected}/{total} selected)", { selected: selectedEnabledProviders.length, total: enabledDnsProviders.length }) }}</span>
      <div class="flex flex-wrap items-center gap-2 text-xs font-semibold">
        <button v-if="enabledDnsProviders.length > 0" type="button" class="ui-chip max-w-full whitespace-nowrap" @click="toggleAllProviders">
          {{ allProvidersSelected ? L("取消全选", "Clear") : L("全选", "Select All") }}
        </button>
        <button type="button" class="ui-chip max-w-full whitespace-nowrap" @click="openDnsProviders">
          {{ L("去管理 DNS 平台", "Manage DNS Providers") }}
        </button>
      </div>
    </div>
    <p class="mt-1 text-xs text-slate-500">{{ L("1·2 级巡检与 3 级补货都只作用于勾选平台的主域名及已启用分流规则。", "Level 1/2 checks and Level 3 replenishment only touch selected providers' primary domains and active routing rules.") }}</p>
    <div v-if="enabledDnsProviders.length === 0" class="mt-3 rounded-lg border border-dashed border-slate-300 bg-white px-3 py-2 text-xs text-slate-500">
      {{ L("暂无已启用的 DNS 解析平台，请先在「网络与任务 → 域名解析平台配置」中启用平台。", "No enabled DNS providers. Enable one under Network & Tasks -> DNS Providers.") }}
    </div>
    <div v-else class="mt-3 grid gap-2 sm:grid-cols-2">
      <label v-for="card in enabledProviderCards" :key="card.provider.id" class="flex min-w-0 items-start gap-3 rounded-xl border border-slate-200 bg-white px-3 py-2.5 text-sm text-slate-700 sm:px-4 sm:py-3">
        <input :checked="isProviderSelected(card.provider.id)" type="checkbox" class="mt-0.5 h-4 w-4 shrink-0 rounded border-slate-300 text-primary focus:ring-primary" @change="toggleProviderSelection(card.provider.id)" />
        <span class="min-w-0">
          <span class="block break-all text-sm font-medium text-slate-700">{{ canaryProviderDisplayTitle(card.provider) }}</span>
          <span class="mt-1 flex flex-wrap gap-1">
            <span class="ui-pill ui-pill-subtle max-w-full">{{ card.tags.scopeLabel }}</span>
            <span class="ui-pill max-w-full" :class="card.tags.cnameOverwrite ? 'ui-pill-warning' : 'ui-pill-subtle'">{{ card.tags.cnameLabel }}</span>
          </span>
        </span>
      </label>
    </div>
    <p v-if="selectedEnabledProviders.length === 0" class="mt-2 text-xs text-amber-600">{{ L("未勾选任何维护平台，1·2 级巡检与 3 级 DNS 写回都不会生效。", "No provider selected; Level 1/2 checks and Level 3 DNS writes will not run.") }}</p>
    <p v-else-if="hasCnameSkippedProviders" class="mt-2 text-xs text-amber-600">{{ L("未开启「允许修改 CNAME」的平台遇到 CNAME 记录会跳过，不会修改。", "Providers without CNAME overwrite skip CNAME records.") }}</p>
  </div>
</template>
