<script setup vapor lang="ts">
import { computed, onBeforeUnmount, ref } from "vue";
import { PhCaretDown, PhSlidersHorizontal } from "@phosphor-icons/vue";
import { closePopover, getActivePopoverId, nextPopoverId, togglePopover } from "../composables/usePopoverLayer";
import { L } from "../lib/i18n";
import { formatResultCopyTarget, type ResultCopyFormatOptions, type ResultCopyRow, type ResultCopySpeedSource } from "../lib/results/copy";
import UiPopover from "./ui/UiPopover.vue";

const props = defineProps<{
  copyFormat: ResultCopyFormatOptions;
  sampleRow: ResultCopyRow;
}>();

const emit = defineEmits<{
  (event: "update:copyFormat", value: ResultCopyFormatOptions): void;
}>();

const triggerRef = ref<HTMLButtonElement | null>(null);
const popoverId = nextPopoverId("result-copy-options");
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

const activeOptionCount = computed(() => [props.copyFormat.includePort, props.copyFormat.includeSpeed, props.copyFormat.includeColo, props.copyFormat.includeChineseCountry].filter(Boolean).length);
const optionsHint = computed(() => L("设置复制内容（端口、速度、地区码、中文国家备注）；作用于批量与单条复制，不影响 CSV 导出", "Configure copy fields (port, speed, region code, Chinese country remark); applies to batch and row copy without affecting CSV export"));
const previewText = computed(() => formatResultCopyTarget(props.sampleRow, props.copyFormat));

function updateFormat(patch: Partial<ResultCopyFormatOptions>) {
  emit("update:copyFormat", { ...props.copyFormat, ...patch });
}

function onTogglePort(event: Event) {
  updateFormat({ includePort: (event.currentTarget as HTMLInputElement).checked });
}

function onToggleSpeed(event: Event) {
  updateFormat({ includeSpeed: (event.currentTarget as HTMLInputElement).checked });
}

function setSpeedSource(speedSource: ResultCopySpeedSource) {
  if (props.copyFormat.speedSource !== speedSource) {
    updateFormat({ speedSource });
  }
}

function onToggleColo(event: Event) {
  updateFormat({ includeColo: (event.currentTarget as HTMLInputElement).checked });
}

function onToggleChineseCountry(event: Event) {
  updateFormat({ includeChineseCountry: (event.currentTarget as HTMLInputElement).checked });
}
</script>

<template>
  <button
    ref="triggerRef"
    type="button"
    class="inline-flex h-9 shrink-0 cursor-pointer items-center gap-1 rounded-lg border border-[var(--input-border)] bg-[var(--input-bg)] px-2 font-semibold whitespace-nowrap text-[var(--text-secondary)] transition-colors hover:border-primary/40 hover:text-primary select-none lg:h-8"
    :title="optionsHint"
    :aria-label="L('复制选项', 'Copy options')"
    aria-haspopup="dialog"
    :aria-expanded="isOpen()"
    @click.stop="toggleMenu"
  >
    <PhSlidersHorizontal size="14" />
    <span>{{ L("复制选项", "Options") }}</span>
    <span v-if="activeOptionCount > 0" class="rounded bg-primary/12 px-1 py-0 text-[11px] leading-4 font-bold text-primary tabular-nums">{{ activeOptionCount }}</span>
    <PhCaretDown size="12" class="opacity-70" />
  </button>

  <UiPopover :open="isOpen()" :anchor-el="triggerRef" :popover-id="popoverId" :aria-label="L('复制选项', 'Copy options')" align="end" :min-width="264" role="dialog" @close="closeMenu">
    <div class="space-y-2 p-2 text-xs">
      <p class="text-[11px] text-[var(--text-muted)]">{{ L("作用于批量与单条复制；不影响 CSV 导出", "Applies to batch & row copy; CSV unaffected") }}</p>
      <div class="space-y-1">
        <label class="flex cursor-pointer items-center justify-between gap-2 rounded-lg px-2 py-1.5 font-medium text-[var(--text-primary)] transition-colors hover:bg-[var(--hover-bg)] select-none">
          <span class="inline-flex items-center gap-2">
            <input type="checkbox" class="h-3.5 w-3.5 accent-primary" :checked="copyFormat.includePort" @change="onTogglePort" />
            <span>{{ L("复制带端口", "With Port") }}</span>
          </span>
        </label>

        <div class="flex items-center justify-between gap-2 rounded-lg px-2 py-1.5 transition-colors hover:bg-[var(--hover-bg)]">
          <label class="flex min-w-0 flex-1 cursor-pointer items-center gap-2 font-medium text-[var(--text-primary)] select-none">
            <input type="checkbox" class="h-3.5 w-3.5 accent-primary" :checked="copyFormat.includeSpeed" @change="onToggleSpeed" />
            <span>{{ L("复制带速度", "With Speed") }}</span>
          </label>
          <div class="inline-flex shrink-0 items-center gap-0.5 rounded-md border border-[var(--input-border)] bg-[var(--input-bg)] p-0.5" :class="{ 'opacity-65': !copyFormat.includeSpeed }" role="group" :aria-label="L('速度取值', 'Speed metric')">
            <button
              type="button"
              class="rounded px-1.5 py-0.5 text-[11px] leading-4 font-semibold transition-colors"
              :class="copyFormat.speedSource === 'max' ? 'bg-primary text-white' : 'text-[var(--text-secondary)] hover:bg-[var(--selected-bg)]'"
              :aria-pressed="copyFormat.speedSource === 'max'"
              :aria-label="L('最高速率', 'Peak Speed')"
              @click="setSpeedSource('max')"
            >
              {{ L("最高", "Peak") }}
            </button>
            <button
              type="button"
              class="rounded px-1.5 py-0.5 text-[11px] leading-4 font-semibold transition-colors"
              :class="copyFormat.speedSource === 'avg' ? 'bg-primary text-white' : 'text-[var(--text-secondary)] hover:bg-[var(--selected-bg)]'"
              :aria-pressed="copyFormat.speedSource === 'avg'"
              :aria-label="L('平均速率', 'Avg Speed')"
              @click="setSpeedSource('avg')"
            >
              {{ L("平均", "Avg") }}
            </button>
          </div>
        </div>

        <label class="flex cursor-pointer items-center justify-between gap-2 rounded-lg px-2 py-1.5 font-medium text-[var(--text-primary)] transition-colors hover:bg-[var(--hover-bg)] select-none">
          <span class="inline-flex items-center gap-2">
            <input type="checkbox" class="h-3.5 w-3.5 accent-primary" :checked="copyFormat.includeColo" @change="onToggleColo" />
            <span>{{ L("复制带地区码", "With Region Code") }}</span>
          </span>
        </label>

        <label class="flex cursor-pointer items-center justify-between gap-2 rounded-lg px-2 py-1.5 font-medium text-[var(--text-primary)] transition-colors hover:bg-[var(--hover-bg)] select-none">
          <span class="inline-flex items-center gap-2">
            <input type="checkbox" class="h-3.5 w-3.5 accent-primary" :checked="copyFormat.includeChineseCountry" @change="onToggleChineseCountry" />
            <span>{{ L("复制带备注：中文国家", "With Remark: Chinese Country") }}</span>
          </span>
        </label>
      </div>

      <div class="rounded-lg border border-[var(--border-subtle)] bg-[var(--input-bg)] px-2.5 py-1.5 font-mono text-[11px] break-all text-[var(--text-secondary)]">
        {{ L("示例：{preview}", "Preview: {preview}", { preview: previewText }) }}
      </div>
    </div>
  </UiPopover>
</template>
