<script setup vapor lang="ts">
import { computed } from "vue";

const props = withDefaults(
  defineProps<{
    ariaLabel?: string;
    autocomplete?: string;
    disabled?: boolean;
    id?: string;
    inputClass?: string;
    invalid?: boolean;
    max?: number | string;
    min?: number | string;
    modelValue?: string | number | null;
    placeholder?: string;
    size?: "sm" | "md";
    step?: number | string;
    tabular?: boolean;
    type?: "text" | "number" | "password" | "url" | "search" | "email";
    unit?: string;
  }>(),
  {
    ariaLabel: undefined,
    autocomplete: undefined,
    disabled: false,
    id: undefined,
    inputClass: "",
    invalid: false,
    max: undefined,
    min: undefined,
    modelValue: "",
    placeholder: undefined,
    size: "md",
    step: undefined,
    tabular: false,
    type: "text",
    unit: undefined,
  },
);

const emit = defineEmits<{
  (event: "blur", raw: Event): void;
  (event: "change", raw: Event): void;
  (event: "input", raw: Event): void;
  (event: "update:modelValue", value: string): void;
}>();

const fieldClasses = computed(() => ["ui-field", props.size === "sm" ? "ui-field-sm" : "", props.invalid ? "ui-field-invalid" : "", props.tabular || props.type === "number" ? "tabular-nums" : "", props.inputClass]);

function onInput(event: Event) {
  const value = (event.currentTarget as HTMLInputElement).value;
  emit("update:modelValue", value);
  emit("input", event);
}
</script>

<template>
  <span v-if="props.unit !== undefined" class="ui-input-unit">
    <input
      :id="props.id"
      :type="props.type"
      :value="props.modelValue ?? ''"
      :min="props.min"
      :max="props.max"
      :step="props.step"
      :placeholder="props.placeholder"
      :disabled="props.disabled"
      :autocomplete="props.autocomplete"
      :aria-label="props.ariaLabel"
      :aria-invalid="props.invalid || undefined"
      :class="fieldClasses"
      @input="onInput"
      @change="emit('change', $event)"
      @blur="emit('blur', $event)"
    />
    <span v-if="props.unit" class="ui-input-unit-label">{{ props.unit }}</span>
  </span>
  <input
    v-else
    :id="props.id"
    :type="props.type"
    :value="props.modelValue ?? ''"
    :min="props.min"
    :max="props.max"
    :step="props.step"
    :placeholder="props.placeholder"
    :disabled="props.disabled"
    :autocomplete="props.autocomplete"
    :aria-label="props.ariaLabel"
    :aria-invalid="props.invalid || undefined"
    :class="fieldClasses"
    @input="onInput"
    @change="emit('change', $event)"
    @blur="emit('blur', $event)"
  />
</template>
