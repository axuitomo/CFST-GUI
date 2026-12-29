<script setup vapor lang="ts">
export interface UiSegmentedOption {
  disabled?: boolean;
  label: string;
  value: string;
}

const props = withDefaults(
  defineProps<{
    ariaLabel?: string;
    block?: boolean;
    modelValue: string;
    options: readonly UiSegmentedOption[];
    size?: "sm" | "md";
  }>(),
  {
    ariaLabel: undefined,
    block: false,
    size: "md",
  },
);

const emit = defineEmits<{
  (event: "update:modelValue", value: string): void;
}>();
</script>

<template>
  <div class="ui-seg-group" :class="[props.size === 'sm' ? 'ui-seg-sm' : '', props.block ? 'ui-seg-block' : '']" role="group" :aria-label="props.ariaLabel">
    <button v-for="option in props.options" :key="option.value" type="button" class="ui-seg-btn" :class="props.modelValue === option.value ? 'is-active' : ''" :aria-pressed="props.modelValue === option.value" :disabled="option.disabled" @click="emit('update:modelValue', option.value)">
      {{ option.label }}
    </button>
  </div>
</template>
