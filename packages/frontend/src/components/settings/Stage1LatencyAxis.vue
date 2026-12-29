<script setup vapor lang="ts">
import { computed } from "vue";
import { L } from "../../lib/i18n";
import { visualGuidesEnabled } from "../../composables/useVisualGuides";
import UiButton from "../ui/UiButton.vue";
import UiInput from "../ui/UiInput.vue";

const props = defineProps<{
  maxLatencyMs: number | null;
  minDelayMs: number;
  timeoutMs: number;
}>();

const emit = defineEmits<{
  (event: "update:maxLatencyMs", value: number | null): void;
  (event: "update:minDelayMs", value: number): void;
  (event: "update:timeoutMs", value: number): void;
}>();

const MAX_AXIS_FLOOR = 1500;
const axisMax = computed(() => Math.max(MAX_AXIS_FLOOR, props.minDelayMs + 200, (props.maxLatencyMs ?? 0) + 300, props.timeoutMs + 200));
const rangeInvalid = computed(() => props.maxLatencyMs !== null && props.maxLatencyMs > 0 && props.minDelayMs >= props.maxLatencyMs);
const timeoutShort = computed(() => props.maxLatencyMs !== null && props.maxLatencyMs > 0 && props.timeoutMs > 0 && props.timeoutMs < props.maxLatencyMs);

const effectiveMax = computed(() => (props.maxLatencyMs !== null && props.maxLatencyMs > 0 ? props.maxLatencyMs : axisMax.value));
const minPct = computed(() => Math.min(100, Math.max(0, (props.minDelayMs / axisMax.value) * 100)));
const maxPct = computed(() => Math.min(100, Math.max(minPct.value, (effectiveMax.value / axisMax.value) * 100)));
const timeoutPct = computed(() => Math.min(100, Math.max(0, (props.timeoutMs / axisMax.value) * 100)));

function parseNum(event: Event): number {
  const num = Number((event.currentTarget as HTMLInputElement).value);
  return Number.isFinite(num) ? Math.max(0, Math.round(num)) : 0;
}

function onMinChange(event: Event) {
  emit("update:minDelayMs", parseNum(event));
}

function onMaxInput(event: Event) {
  const raw = (event.currentTarget as HTMLInputElement).value.trim();
  if (!raw) {
    emit("update:maxLatencyMs", null);
    return;
  }
  const num = Number(raw);
  emit("update:maxLatencyMs", Number.isFinite(num) && num > 0 ? Math.round(num) : null);
}

function onMaxSlider(event: Event) {
  const num = parseNum(event);
  emit("update:maxLatencyMs", num > 0 ? num : null);
}

function onTimeoutChange(event: Event) {
  emit("update:timeoutMs", Math.max(1, parseNum(event)));
}

function syncTimeout() {
  if (props.maxLatencyMs !== null && props.maxLatencyMs > 0) {
    emit("update:timeoutMs", props.maxLatencyMs + 100);
  }
}
</script>

<template>
  <div class="space-y-3 rounded-card border border-line bg-surface-soft p-3">
    <div class="flex flex-wrap items-center justify-between gap-2 text-xs">
      <span class="font-semibold text-ink-secondary">{{ L("延迟区间与超时时间轴", "Latency Range & Timeout Axis") }}</span>
      <span class="tabular-nums text-ink-muted">
        <span class="font-mono tabular-nums">{{ minDelayMs }} ms</span>
        —
        <span v-if="maxLatencyMs && maxLatencyMs > 0" class="font-mono tabular-nums">{{ maxLatencyMs }} ms</span>
        <span v-else>{{ L("不限", "∞") }}</span>
        ·
        {{ L("超时", "Timeout") }}
        <span class="font-mono tabular-nums">{{ timeoutMs }} ms</span>
      </span>
    </div>

    <div v-if="visualGuidesEnabled" class="relative h-6 select-none" aria-hidden="true">
      <div class="absolute top-1/2 right-0 left-0 h-2 -translate-y-1/2 rounded-full bg-surface-hover"></div>
      <div class="absolute top-1/2 h-2 -translate-y-1/2 rounded-full transition-all" :class="rangeInvalid ? 'bg-rose-500/75' : 'bg-primary/70'" :style="{ left: `${minPct}%`, width: `${Math.max(0, maxPct - minPct)}%` }"></div>
      <div class="absolute top-0 bottom-0 w-0.5 -translate-x-1/2 rounded-full transition-all" :class="timeoutShort ? 'bg-amber-500' : 'bg-emerald-500'" :style="{ left: `${timeoutPct}%` }">
        <span class="absolute -top-0.5 left-1/2 h-2 w-2 -translate-x-1/2 rounded-full" :class="timeoutShort ? 'bg-amber-500' : 'bg-emerald-500'"></span>
      </div>
      <span class="absolute top-1/2 h-3.5 w-3.5 -translate-x-1/2 -translate-y-1/2 rounded-full border-2 border-surface bg-primary shadow" :style="{ left: `${minPct}%` }"></span>
      <span v-if="maxLatencyMs && maxLatencyMs > 0" class="absolute top-1/2 h-3.5 w-3.5 -translate-x-1/2 -translate-y-1/2 rounded-full border-2 border-surface bg-primary shadow" :style="{ left: `${maxPct}%` }"></span>
    </div>

    <div class="grid gap-2.5 sm:grid-cols-3">
      <label class="block space-y-1">
        <span class="block text-[11px] font-medium text-ink-muted">{{ L("延迟下限", "Min Delay") }}</span>
        <input v-if="visualGuidesEnabled" type="range" min="0" :max="axisMax" step="10" :value="Math.min(minDelayMs, axisMax)" class="h-1.5 w-full cursor-pointer accent-primary" :aria-label="L('延迟下限滑块', 'Min delay slider')" @input="onMinChange" />
        <UiInput :model-value="minDelayMs" min="0" type="number" size="sm" unit="ms" @input="onMinChange" />
      </label>

      <label class="block space-y-1">
        <span class="block text-[11px] font-medium text-ink-muted">{{ L("延迟上限（留空不限）", "Max Latency") }}</span>
        <input v-if="visualGuidesEnabled" type="range" min="0" :max="axisMax" step="10" :value="maxLatencyMs && maxLatencyMs > 0 ? Math.min(maxLatencyMs, axisMax) : axisMax" class="h-1.5 w-full cursor-pointer accent-primary" :aria-label="L('延迟上限滑块', 'Max latency slider')" @input="onMaxSlider" />
        <UiInput :model-value="maxLatencyMs ?? ''" min="1" :placeholder="L('不限', 'Unlimited')" type="number" size="sm" unit="ms" :invalid="rangeInvalid" @input="onMaxInput" />
      </label>

      <label class="block space-y-1">
        <span class="block text-[11px] font-medium text-ink-muted">{{ L("阶段 1 超时", "Stage 1 Timeout") }}</span>
        <input v-if="visualGuidesEnabled" type="range" min="100" :max="axisMax" step="50" :value="Math.min(timeoutMs, axisMax)" class="h-1.5 w-full cursor-pointer accent-emerald-600" :aria-label="L('阶段1超时滑块', 'Stage 1 timeout slider')" @input="onTimeoutChange" />
        <UiInput :model-value="timeoutMs" min="1" type="number" size="sm" unit="ms" :input-class="timeoutShort ? 'border-warning' : ''" @input="onTimeoutChange" />
      </label>
    </div>

    <p v-if="rangeInvalid" class="text-xs text-danger">{{ L("下限必须小于上限，否则没有 IP 能通过。", "Minimum delay must be less than maximum latency.") }}</p>
    <div v-else-if="timeoutShort" class="flex flex-wrap items-center justify-between gap-2 rounded-control border border-warning-line bg-warning-surface px-2.5 py-1.5 text-xs text-warning">
      <span class="min-w-0">{{ L("超时（{timeout} ms）低于延迟上限（{max} ms）：建议略高于上限。", "Timeout ({timeout} ms) is below max latency ({max} ms).", { max: maxLatencyMs ?? 0, timeout: timeoutMs }) }}</span>
      <UiButton variant="ghost" size="sm" class="h-7 shrink-0 px-2.5" @click="syncTimeout">{{ L("吸附为上限 + 100 ms", "Snap to Max + 100 ms") }}</UiButton>
    </div>
  </div>
</template>
