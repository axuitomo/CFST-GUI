<script setup vapor lang="ts">
import { computed } from "vue";
import { L } from "../../lib/i18n";
import { visualGuidesEnabled } from "../../composables/useVisualGuides";
import UiInput from "../ui/UiInput.vue";

const props = defineProps<{
  measureSeconds: number;
  warmupSeconds: number;
}>();

const emit = defineEmits<{
  (event: "update:measureSeconds", value: number): void;
  (event: "update:warmupSeconds", value: number): void;
}>();

const totalSeconds = computed(() => Math.max(1, Math.max(0, props.warmupSeconds) + Math.max(1, props.measureSeconds)));
const warmupPct = computed(() => Math.round((Math.max(0, props.warmupSeconds) / totalSeconds.value) * 100));
const measurePct = computed(() => Math.max(1, 100 - warmupPct.value));

function onWarmup(event: Event) {
  const num = Number((event.currentTarget as HTMLInputElement).value);
  emit("update:warmupSeconds", Number.isFinite(num) ? Math.max(0, Math.round(num)) : 0);
}

function onMeasure(event: Event) {
  const num = Number((event.currentTarget as HTMLInputElement).value);
  emit("update:measureSeconds", Number.isFinite(num) ? Math.max(1, Math.round(num)) : 1);
}
</script>

<template>
  <div class="space-y-3 rounded-card border border-line bg-surface-soft p-3">
    <div class="flex flex-wrap items-center justify-between gap-2 text-xs">
      <span class="font-semibold text-ink-secondary">{{ L("单 IP 测量窗口", "Per-IP Measurement Window") }}</span>
      <span class="tabular-nums text-ink-muted">
        {{ L("总时长 ", "Total ") }}<span class="font-mono tabular-nums">{{ warmupSeconds + measureSeconds }}s</span>{{ L("（预热 ", " (warmup ") }}<span class="font-mono tabular-nums">{{ warmupSeconds }}s</span> → {{ L("计量 ", "measure ") }}<span class="font-mono tabular-nums">{{ measureSeconds }}s</span
        >{{ L("）", ")") }}
      </span>
    </div>

    <div v-if="visualGuidesEnabled" class="flex h-3 w-full overflow-hidden rounded-full bg-surface-hover" aria-hidden="true">
      <div v-if="warmupPct > 0" class="h-full bg-amber-400/80 transition-all" :style="{ width: `${warmupPct}%` }"></div>
      <div class="h-full bg-emerald-500/85 transition-all" :style="{ width: `${measurePct}%` }"></div>
    </div>

    <div class="grid gap-3 sm:grid-cols-2">
      <label class="block space-y-1">
        <span class="flex items-center justify-between text-[11px] font-medium text-ink-muted">
          <span>{{ L("预热（跳过慢启动）", "Warmup (skipped)") }}</span>
          <span v-if="visualGuidesEnabled" class="inline-block h-2 w-2 rounded-full bg-amber-400"></span>
        </span>
        <input v-if="visualGuidesEnabled" type="range" min="0" max="15" step="1" :value="Math.min(warmupSeconds, 15)" class="h-1.5 w-full cursor-pointer accent-amber-500" :aria-label="L('预热时长滑块', 'Warmup slider')" @input="onWarmup" />
        <UiInput :model-value="warmupSeconds" min="0" type="number" size="sm" :unit="L('秒', 's')" @input="onWarmup" />
      </label>

      <label class="block space-y-1">
        <span class="flex items-center justify-between text-[11px] font-medium text-ink-muted">
          <span>{{ L("正式测速（累计计量）", "Measure (counted)") }}</span>
          <span v-if="visualGuidesEnabled" class="inline-block h-2 w-2 rounded-full bg-emerald-500"></span>
        </span>
        <input v-if="visualGuidesEnabled" type="range" min="1" max="30" step="1" :value="Math.min(measureSeconds, 30)" class="h-1.5 w-full cursor-pointer accent-emerald-600" :aria-label="L('正式测速时长滑块', 'Measure slider')" @input="onMeasure" />
        <UiInput :model-value="measureSeconds" min="1" type="number" size="sm" :unit="L('秒', 's')" @input="onMeasure" />
      </label>
    </div>
  </div>
</template>
