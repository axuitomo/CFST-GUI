<script setup vapor lang="ts">
import { computed, ref } from "vue";
import { isComposingInputEvent, isImeComposing } from "../../lib/app/ime";
import { L } from "../../lib/i18n";
import { appendRegionPresetCodes, parseRegionCodes } from "../../lib/results/regionPresets";
import RegionPresetChips from "./RegionPresetChips.vue";

const props = withDefaults(
  defineProps<{
    ariaLabel?: string;
    inputId?: string;
    modelValue: string;
    placeholder?: string;
    showPresets?: boolean;
    tagsClass?: string;
  }>(),
  {
    ariaLabel: "",
    inputId: undefined,
    placeholder: "",
    showPresets: true,
    tagsClass: "",
  },
);

const emit = defineEmits<{
  (event: "update:modelValue", value: string): void;
}>();

const draft = ref("");
const tokens = computed(() => parseRegionCodes(props.modelValue));
const resolvedPlaceholder = computed(() => props.placeholder || L("输入地区码后回车，或逗号分隔批量粘贴", "Type code and press Enter, or paste comma-separated list"));

function commitTokens(codes: string[]) {
  emit("update:modelValue", [...new Set(codes.map((code) => code.trim().toUpperCase()).filter(Boolean))].join(","));
}

function commitDraft(raw = draft.value) {
  const parts = raw.split(/[\s,]+/).filter(Boolean);
  if (!parts.length) return;
  commitTokens([...tokens.value, ...parts]);
  draft.value = "";
}

function onInput(event: Event) {
  const value = (event.target as HTMLInputElement).value;
  draft.value = value;
  if (isComposingInputEvent(event)) return;
  if (/[\s,]/.test(value)) commitDraft(value);
}

function onEnter(event: KeyboardEvent) {
  if (isImeComposing(event)) return;
  event.preventDefault();
  commitDraft();
}

function onBackspace(event: KeyboardEvent) {
  if (draft.value.length > 0 || tokens.value.length === 0) return;
  if (isImeComposing(event)) return;
  commitTokens(tokens.value.slice(0, -1));
}

function removeToken(code: string) {
  commitTokens(tokens.value.filter((item) => item !== code));
}

function applyPreset(codes: readonly string[]) {
  emit("update:modelValue", appendRegionPresetCodes(props.modelValue, codes));
}
</script>

<template>
  <div class="space-y-2">
    <div class="ui-tags" :class="tagsClass">
      <span v-for="code in tokens" :key="code" class="ui-tag">
        {{ code }}
        <button type="button" :aria-label="L('移除 {code}', 'Remove {code}', { code })" @click="removeToken(code)">×</button>
      </span>
      <input
        :id="inputId"
        :value="draft"
        :aria-label="ariaLabel || (inputId ? undefined : L('地区码输入', 'Region code input'))"
        :placeholder="tokens.length === 0 ? resolvedPlaceholder : L('继续添加…', 'Add more...')"
        class="ui-tag-input"
        @input="onInput"
        @keydown.enter="onEnter"
        @keydown.backspace="onBackspace"
        @blur="commitDraft()"
      />
    </div>
    <RegionPresetChips v-if="showPresets" @select="applyPreset" />
  </div>
</template>
