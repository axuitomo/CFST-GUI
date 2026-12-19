<script setup vapor lang="ts">
import { L } from "../../lib/i18n";
import { regionCodePresets } from "../../lib/results/regionPresets";

const emit = defineEmits<{
  (event: "select", codes: readonly string[]): void;
}>();
</script>

<template>
  <div class="flex flex-wrap items-center gap-1.5" role="group" :aria-label="L('预置地区码', 'Region presets')">
    <button v-for="preset in regionCodePresets()" :key="preset.label" type="button" class="ui-chip" :title="preset.codes.join(', ')" @click="emit('select', preset.codes)">+ {{ preset.label }}</button>
  </div>
</template>
