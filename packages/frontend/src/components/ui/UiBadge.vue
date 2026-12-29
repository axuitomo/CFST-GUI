<script setup vapor lang="ts">
import { computed } from "vue";

export type UiBadgeTone = "neutral" | "info" | "success" | "warning" | "danger";

const props = withDefaults(
  defineProps<{
    dot?: boolean;
    pulse?: boolean;
    tone?: UiBadgeTone;
  }>(),
  {
    dot: false,
    pulse: false,
    tone: "neutral",
  },
);

const badgeClasses = computed(() => ["ui-pill", `ui-pill-${props.tone}`, props.dot ? "gap-1.5" : ""]);
</script>

<template>
  <span :class="badgeClasses">
    <span v-if="props.dot" class="ui-dot" :class="props.pulse ? 'ui-pulse-dot' : ''" aria-hidden="true"></span>
    <slot />
  </span>
</template>
