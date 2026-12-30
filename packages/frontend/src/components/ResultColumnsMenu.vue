<script setup vapor lang="ts">
import { computed, onBeforeUnmount, ref } from "vue";
import IconPhCaretDown from "~icons/ph/caret-down";
import IconPhColumns from "~icons/ph/columns";
import { closePopover, getActivePopoverId, nextPopoverId, togglePopover } from "../composables/usePopoverLayer";
import { L } from "../lib/i18n";
import { defaultResultDisplayColumns, isDefaultResultDisplayColumns, resultDisplayColumnOptions, visibleResultDisplayColumnCount, type ResultDisplayColumnKey, type ResultDisplayColumns } from "../lib/results/columns";
import UiPopover from "./ui/UiPopover.vue";

const props = defineProps<{
  displayColumns: ResultDisplayColumns;
}>();

const emit = defineEmits<{
  (event: "update:displayColumns", value: ResultDisplayColumns): void;
}>();

const triggerRef = ref<HTMLButtonElement | null>(null);
const popoverId = nextPopoverId("result-display-columns");
const activePopoverId = getActivePopoverId();

function isOpen() {
  return activePopoverId.value === popoverId;
}

function toggleMenu() {
  togglePopover(popoverId);
}

function closeMenu() {
  closePopover(popoverId);
}

onBeforeUnmount(() => {
  closePopover(popoverId);
});

const columnOptions = computed(() => resultDisplayColumnOptions());
const totalCount = computed(() => columnOptions.value.length);
const visibleCount = computed(() => visibleResultDisplayColumnCount(props.displayColumns));
const isDefault = computed(() => isDefaultResultDisplayColumns(props.displayColumns));
const menuHint = computed(() => L("切换结果列表展示列（域名来源默认隐藏）；不影响 CSV 导出", "Toggle result list columns (Domain Source hidden by default); CSV unaffected"));

function toggleColumn(key: ResultDisplayColumnKey, event: Event) {
  const checked = (event.currentTarget as HTMLInputElement).checked;
  emit("update:displayColumns", { ...props.displayColumns, [key]: checked });
}

function resetColumns() {
  emit("update:displayColumns", defaultResultDisplayColumns());
}
</script>

<template>
  <button
    ref="triggerRef"
    type="button"
    class="inline-flex h-9 shrink-0 cursor-pointer items-center gap-1 rounded-lg border border-input-line bg-input px-2 font-semibold whitespace-nowrap text-ink-secondary transition-colors hover:border-primary/40 hover:text-primary select-none lg:h-8"
    :title="menuHint"
    :aria-label="L('列表显示', 'Columns')"
    aria-haspopup="dialog"
    :aria-expanded="isOpen()"
    @click.stop="toggleMenu"
  >
    <IconPhColumns width="14" height="14" aria-hidden="true" />
    <span>{{ L("列表显示", "Columns") }}</span>
    <span class="rounded bg-primary/12 px-1 py-0 text-[11px] leading-4 font-bold text-primary tabular-nums">{{ visibleCount }}/{{ totalCount }}</span>
    <IconPhCaretDown width="12" height="12" class="opacity-70" aria-hidden="true" />
  </button>

  <UiPopover :open="isOpen()" :anchor-el="triggerRef" :popover-id="popoverId" :aria-label="L('列表显示', 'Columns')" align="start" :min-width="236" role="dialog" @close="closeMenu">
    <div class="space-y-2 p-2 text-xs">
      <div class="flex items-center justify-between gap-2 px-1">
        <p class="text-[11px] text-ink-muted">{{ L("控制结果列表显示列", "Visible result fields") }}</p>
        <button v-if="!isDefault" type="button" class="cursor-pointer rounded px-1.5 py-0.5 text-[11px] font-semibold text-primary transition-colors hover:bg-primary/10" @click="resetColumns">
          {{ L("恢复默认", "Reset") }}
        </button>
      </div>
      <div class="grid grid-cols-1 gap-0.5">
        <label v-for="option in columnOptions" :key="option.key" class="flex cursor-pointer items-center justify-between gap-2 rounded-lg px-2 py-1.5 font-medium text-ink transition-colors hover:bg-surface-hover select-none">
          <span class="inline-flex items-center gap-2">
            <input type="checkbox" class="h-3.5 w-3.5 accent-primary" :checked="displayColumns[option.key]" @change="toggleColumn(option.key, $event)" />
            <span>{{ option.label }}</span>
          </span>
        </label>
      </div>
    </div>
  </UiPopover>
</template>
