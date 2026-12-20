<script setup vapor lang="ts">
import { computed } from "vue";
import type { SettingsForm } from "../../lib/config/settingsForm";
import { applyCanaryOpsPreset, canaryOpsPolicySummary, canaryOpsPresetLabel, canaryOpsPresetOptions, detectCanaryOpsPreset, type CanaryOpsBuiltinPresetId } from "../../lib/config/canaryOpsPresets";
import { L } from "../../lib/i18n";

const props = defineProps<{
  settings: SettingsForm;
}>();

const presetId = computed(() => detectCanaryOpsPreset(props.settings));
const presetLabel = computed(() => canaryOpsPresetLabel(presetId.value));
const presetOptions = computed(() => canaryOpsPresetOptions());
const selectedEnabledProviderCount = computed(() => props.settings.dnsProviders.filter((entry) => entry.enabled && props.settings.canaryProviderIds.includes(entry.id)).length);
const policySummary = computed(() => canaryOpsPolicySummary(props.settings, selectedEnabledProviderCount.value));

function applyPreset(preset: CanaryOpsBuiltinPresetId) {
  applyCanaryOpsPreset(props.settings, preset);
}
</script>

<template>
  <div class="rounded-xl border border-slate-200 bg-slate-50/70 p-3 sm:p-4">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <span class="text-sm font-semibold text-slate-700">{{ L("策略预设", "Strategy Preset") }}</span>
      <span v-if="presetId === 'custom'" class="text-xs text-slate-500">{{ presetLabel }}</span>
    </div>
    <div class="mt-3 inline-flex max-w-full flex-wrap gap-1 rounded-2xl border border-slate-200 bg-slate-100 p-1 text-sm font-semibold lg:text-xs" role="group" :aria-label="L('策略预设', 'Strategy Preset')">
      <button
        v-for="preset in presetOptions"
        :key="preset.id"
        type="button"
        class="min-w-0 max-w-full truncate rounded-full px-4 py-2 transition lg:px-3 lg:py-1.5"
        :class="presetId === preset.id ? 'bg-white text-slate-900 shadow-sm' : 'text-slate-500 hover:text-slate-700'"
        :aria-pressed="presetId === preset.id"
        :title="preset.description"
        @click="applyPreset(preset.id)"
      >
        {{ preset.label }}
      </button>
    </div>
    <p class="mt-2 text-xs text-slate-500">{{ L("选择预设会覆盖下方三级规则与保护参数，可继续手动微调。", "Choosing a preset overwrites the rules and protection values below; you can still tweak them.") }}</p>
    <p class="mt-2 rounded-lg border border-slate-200 bg-white px-3 py-2 text-xs text-slate-600">{{ policySummary }}</p>
  </div>
</template>
