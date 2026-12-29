<script setup vapor lang="ts">
const props = withDefaults(
  defineProps<{
    ariaLabel?: string;
    disabled?: boolean;
    id?: string;
    modelValue: boolean;
  }>(),
  {
    ariaLabel: undefined,
    disabled: false,
    id: undefined,
  },
);

const emit = defineEmits<{
  (event: "update:modelValue", value: boolean): void;
}>();

function toggle() {
  if (props.disabled) return;
  emit("update:modelValue", !props.modelValue);
}
</script>

<template>
  <button :id="props.id" type="button" role="switch" class="ui-switch" :aria-checked="props.modelValue" :aria-label="props.ariaLabel" :disabled="props.disabled" @click="toggle">
    <span class="ui-switch-thumb" aria-hidden="true"></span>
  </button>
</template>
