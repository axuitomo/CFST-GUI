<script setup vapor lang="ts">
import { computed, ref } from "vue";

export type UiButtonVariant = "primary" | "secondary" | "ghost" | "success" | "warning" | "danger" | "cf";
export type UiButtonSize = "sm" | "md" | "lg";
export interface UiButtonInstance {
  el: HTMLButtonElement | null;
  focus: (options?: FocusOptions) => void;
}

const props = withDefaults(
  defineProps<{
    block?: boolean;
    disabled?: boolean;
    size?: UiButtonSize;
    type?: "button" | "submit" | "reset";
    variant?: UiButtonVariant;
  }>(),
  {
    block: false,
    disabled: false,
    size: "md",
    type: "button",
    variant: "ghost",
  },
);

const el = ref<HTMLButtonElement | null>(null);
const buttonClasses = computed(() => ["ui-button", `ui-button-${props.variant}`, props.size === "sm" ? "ui-button-sm" : props.size === "lg" ? "ui-button-lg" : "", props.block ? "ui-button-block" : ""]);

defineExpose({
  el,
  focus: (options?: FocusOptions) => el.value?.focus(options),
});
</script>

<template>
  <button ref="el" :type="props.type" :disabled="props.disabled" :class="buttonClasses">
    <slot />
  </button>
</template>
