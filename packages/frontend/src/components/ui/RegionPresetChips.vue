<script setup vapor lang="ts">
import { L } from "../../lib/i18n";
import { regionCodePresets } from "../../lib/results/regionPresets";

const emit = defineEmits<{
  (event: "select", codes: readonly string[]): void;
}>();
</script>

<template>
  <div class="flex flex-wrap items-center gap-1.5" role="group" :aria-label="L('预置地区码', 'Region presets')">
    <button v-for="preset in regionCodePresets()" :key="preset.label" type="button" class="ui-region-chip" :title="preset.codes.join(', ')" @click="emit('select', preset.codes)">+ {{ preset.label }}</button>
  </div>
</template>

<style scoped>
.ui-region-chip {
  border: 1px solid var(--border-default);
  border-radius: 9999px;
  background: var(--app-panel-bg);
  padding: 0.25rem 0.6rem;
  font-size: 0.75rem;
  font-weight: 600;
  color: var(--text-muted);
  cursor: pointer;
  transition:
    color 0.15s ease,
    border-color 0.15s ease;
}

.ui-region-chip:hover {
  color: var(--text-secondary);
}
</style>
