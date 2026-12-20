<script setup vapor lang="ts">
import { computed, nextTick, ref, watch } from "vue";
import type { AndroidSelectOption } from "../../composables/useAndroidSelectPicker";
import { isImeComposing } from "../../lib/app/ime";
import UiPopover from "./UiPopover.vue";

const props = defineProps<{
  anchorEl: HTMLElement | null;
  open: boolean;
  options: AndroidSelectOption[];
  popoverId: string;
  title: string;
  value: string;
}>();

const emit = defineEmits<{
  (event: "choose", option: AndroidSelectOption): void;
  (event: "close"): void;
}>();

const activeIndex = ref(-1);
const listRef = ref<HTMLElement | null>(null);

const selectableIndices = computed(() => props.options.map((opt, idx) => (!opt.disabled ? idx : -1)).filter((idx) => idx >= 0));

function isOptionSelected(option: AndroidSelectOption) {
  return !option.disabled && (option.selected || (props.value !== "" && option.value === props.value));
}

watch(
  () => props.open,
  async (open) => {
    if (!open) {
      activeIndex.value = -1;
      return;
    }
    const selectedIdx = props.options.findIndex((opt) => isOptionSelected(opt));
    activeIndex.value = selectedIdx >= 0 ? selectedIdx : (selectableIndices.value[0] ?? -1);
    await nextTick();
    const activeButton = listRef.value?.querySelector<HTMLButtonElement>("[data-option-active='true']");
    activeButton?.scrollIntoView({ block: "nearest" });
  },
);

function moveHighlight(step: 1 | -1) {
  const valid = selectableIndices.value;
  if (valid.length === 0) {
    return;
  }
  const currentPos = valid.indexOf(activeIndex.value);
  const nextPos = currentPos < 0 ? 0 : (currentPos + step + valid.length) % valid.length;
  activeIndex.value = valid[nextPos] ?? -1;
}

function handleKeydown(event: KeyboardEvent) {
  if (!props.open || isImeComposing(event)) {
    return;
  }
  if (event.key === "ArrowDown") {
    event.preventDefault();
    moveHighlight(1);
  } else if (event.key === "ArrowUp") {
    event.preventDefault();
    moveHighlight(-1);
  } else if (event.key === "Enter" && activeIndex.value >= 0) {
    event.preventDefault();
    const option = props.options[activeIndex.value];
    if (option && !option.disabled) {
      emit("choose", option);
    }
  }
}
</script>

<template>
  <UiPopover :open="open" :anchor-el="anchorEl" :popover-id="popoverId" :aria-label="title" :match-anchor-width="true" :min-width="140" align="start" role="listbox" @close="emit('close')">
    <div ref="listRef" class="flex flex-col gap-0.5 py-0.5" tabindex="-1" @keydown="handleKeydown">
      <button
        v-for="(option, index) in options"
        :key="`${option.value}:${option.label}`"
        type="button"
        role="option"
        :disabled="option.disabled"
        :aria-selected="isOptionSelected(option)"
        :data-option-active="isOptionSelected(option) ? 'true' : undefined"
        class="ui-select-option flex w-full items-center justify-between gap-2 rounded-lg px-2.5 py-2 text-left text-sm transition"
        :class="[isOptionSelected(option) ? 'ui-select-option-selected font-medium' : '', activeIndex === index && !isOptionSelected(option) ? 'ui-select-option-highlighted' : '']"
        @mouseenter="activeIndex = option.disabled ? activeIndex : index"
        @click="emit('choose', option)"
      >
        <span class="min-w-0 flex-1 truncate">{{ option.label }}</span>
        <span v-if="isOptionSelected(option)" class="shrink-0 text-xs font-bold text-primary">✓</span>
      </button>
    </div>
  </UiPopover>
</template>
