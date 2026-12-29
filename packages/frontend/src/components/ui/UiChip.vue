<script setup vapor lang="ts">
import { computed } from "vue";

const props = withDefaults(
  defineProps<{
    active?: boolean;
    disabled?: boolean;
    pressed?: boolean;
    size?: "sm" | "md";
  }>(),
  {
    active: false,
    disabled: false,
    pressed: undefined,
    size: "md",
  },
);

const chipClasses = computed(() => ["ui-chip", props.active ? "ui-chip-active" : "", props.size === "sm" ? "ui-chip-sm" : ""]);
</script>

<template>
  <button type="button" :disabled="props.disabled" :aria-pressed="props.pressed ?? props.active" :class="chipClasses">
    <slot />
  </button>
</template>
