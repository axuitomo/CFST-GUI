<script setup vapor lang="ts">
import { computed } from "vue";
import { parseClampedFallbackSpeed, parseNonNegativeSpeed, PROBE_SPEED_PRESETS } from "../../lib/config/probeFieldLimits";
import { L } from "../../lib/i18n";
import { visualGuidesEnabled } from "../../composables/useVisualGuides";
import UiChip from "../ui/UiChip.vue";
import UiInput from "../ui/UiInput.vue";

const props = withDefaults(
  defineProps<{
    fallbackMbs: number;
    preview?: boolean;
    primaryMbs: number;
    successLimit?: number;
  }>(),
  {
    preview: false,
    successLimit: 0,
  },
);

const showVisualGuide = computed(() => props.preview || visualGuidesEnabled.value);

const emit = defineEmits<{
  (event: "update:fallbackMbs", value: number): void;
  (event: "update:primaryMbs", value: number): void;
}>();

const safePrimary = computed(() => (Number.isFinite(props.primaryMbs) && props.primaryMbs > 0 ? props.primaryMbs : 0));
const safeFallback = computed(() => (Number.isFinite(props.fallbackMbs) && props.fallbackMbs > 0 ? props.fallbackMbs : 0));
const fallbackActive = computed(() => props.successLimit > 0 && safeFallback.value > 0 && safeFallback.value < safePrimary.value);
const fallbackInactiveReason = computed(() => {
  if (safePrimary.value <= 0) {
    return L("第一速度下限为 0 时不可设置第二速度阈值。", "Disabled while the primary speed floor is 0.");
  }
  if (!(safeFallback.value > 0)) return "";
  if (!(props.successLimit > 0)) {
    return L("「达到成功 IP 数后停止」为 0（无限制）时不起效。", "Inactive while Stop After Successes is 0 (unlimited).");
  }
  if (safeFallback.value >= safePrimary.value) {
    return L("第二速度阈值不能高于第一速度下限（{primary} MB/s）；须小于该值才会启用补足。", "Cannot exceed the primary speed floor ({primary} MB/s); must be lower to enable backfill.", { primary: safePrimary.value });
  }
  return "";
});

const fallbackHint = computed(() => {
  if (safePrimary.value <= 0) {
    return fallbackInactiveReason.value;
  }
  if (!(safeFallback.value > 0)) {
    return L("0 为关闭，仅保留达标 IP。", "0 disables backfill; primary floor only.");
  }
  if (fallbackInactiveReason.value) {
    return fallbackInactiveReason.value;
  }
  return L("不足 {limit} 个时按速率补足，并以此提前结束（亦用于线上测速与全量补货）。", "Backfills below {limit}; lowers early-stop floor (also applies to Live Speed Test & Full Replenish).", { limit: props.successLimit });
});

const axisMax = computed(() => {
  const highest = Math.max(safePrimary.value, safeFallback.value);
  if (highest <= 35) return 50;
  return Math.ceil((highest * 1.4) / 10) * 10;
});

const primaryMbps = computed(() => Math.round(safePrimary.value * 8));
const primaryPct = computed(() => Math.min(100, Math.max(0, (safePrimary.value / axisMax.value) * 100)));
const fallbackPct = computed(() => Math.min(100, Math.max(0, (safeFallback.value / axisMax.value) * 100)));

const dropPct = computed(() => {
  if (safePrimary.value <= 0) return 0;
  return fallbackActive.value ? fallbackPct.value : primaryPct.value;
});
const backfillPct = computed(() => (fallbackActive.value ? Math.max(0, primaryPct.value - fallbackPct.value) : 0));
const passPct = computed(() => Math.max(0, 100 - primaryPct.value));

const showFallbackTick = computed(() => safeFallback.value > 0 && fallbackPct.value >= 8 && fallbackPct.value <= 90 && Math.abs(fallbackPct.value - primaryPct.value) >= 12);
const showPrimaryTick = computed(() => safePrimary.value > 0 && primaryPct.value >= 8 && primaryPct.value <= 90);
const showInactiveFallbackMarker = computed(() => safeFallback.value > 0 && !fallbackActive.value);

function commitFallbackIfNeeded(nextPrimary: number) {
  if (safeFallback.value > nextPrimary) {
    emit("update:fallbackMbs", nextPrimary);
  }
}

function onPrimaryInput(event: Event) {
  emit("update:primaryMbs", parseNonNegativeSpeed((event.currentTarget as HTMLInputElement).value));
}

function onPrimarySlider(event: Event) {
  const next = parseNonNegativeSpeed((event.currentTarget as HTMLInputElement).value);
  emit("update:primaryMbs", next);
  commitFallbackIfNeeded(next);
}

function onPrimaryPreset(preset: number) {
  emit("update:primaryMbs", preset);
  commitFallbackIfNeeded(preset);
}

function onPrimaryCommit() {
  commitFallbackIfNeeded(safePrimary.value);
}

function onFallbackInput(event: Event) {
  const input = event.currentTarget as HTMLInputElement;
  const raw = input.value.trim();
  const next = parseClampedFallbackSpeed(raw, safePrimary.value);
  if (raw && Number.isFinite(Number(raw)) && Number(raw) > safePrimary.value) {
    input.value = String(next);
  }
  emit("update:fallbackMbs", next);
}
</script>

<template>
  <div class="space-y-3 rounded-card border border-line bg-surface-soft p-3">
    <div class="flex flex-wrap items-center justify-between gap-2 text-xs">
      <span class="font-semibold text-ink-secondary">{{ L("速度阈值区间", "Speed Threshold Zones") }}</span>
      <span class="tabular-nums text-ink-muted">
        <template v-if="safePrimary <= 0">{{ L("不设速度下限（全部保留）", "No speed floor (keep all)") }}</template>
        <template v-else-if="fallbackActive">
          {{ L("淘汰 ", "Drop ") }}<span class="font-mono tabular-nums">&lt; {{ safeFallback }}</span> · {{ L("补足 ", "Backfill ") }}<span class="font-mono tabular-nums">{{ safeFallback }}–{{ safePrimary }}</span> · {{ L("达标 ", "Pass ") }}<span class="font-mono tabular-nums">≥ {{ safePrimary }} MB/s</span>
        </template>
        <template v-else> {{ L("淘汰 ", "Drop ") }}<span class="font-mono tabular-nums">&lt; {{ safePrimary }}</span> · {{ L("达标 ", "Pass ") }}<span class="font-mono tabular-nums">≥ {{ safePrimary }} MB/s</span> </template>
      </span>
    </div>

    <div v-if="showVisualGuide" class="space-y-1.5" aria-hidden="true">
      <div class="relative flex h-3 w-full overflow-hidden rounded-full bg-surface-hover">
        <div v-if="dropPct > 0" class="h-full bg-rose-400/35 transition-all" :style="{ width: `${dropPct}%` }"></div>
        <div v-if="backfillPct > 0" class="h-full bg-amber-400/80 transition-all" :style="{ width: `${backfillPct}%` }"></div>
        <div v-if="passPct > 0" class="h-full bg-emerald-500/85 transition-all" :style="{ width: `${passPct}%` }"></div>
        <div v-if="showInactiveFallbackMarker" class="absolute top-0 bottom-0 w-0.5 -translate-x-1/2 border-l border-dashed border-amber-500/80" :style="{ left: `${fallbackPct}%` }"></div>
      </div>

      <div class="relative h-3.5 text-[11px] font-mono tabular-nums text-ink-muted">
        <span class="absolute left-0 top-0">0</span>
        <span v-if="showFallbackTick" class="absolute top-0 -translate-x-1/2" :style="{ left: `${fallbackPct}%` }">{{ safeFallback }}</span>
        <span v-if="showPrimaryTick" class="absolute top-0 -translate-x-1/2" :style="{ left: `${primaryPct}%` }">{{ safePrimary }}</span>
        <span class="absolute right-0 top-0">∞</span>
      </div>

      <div v-if="safePrimary > 0" class="flex flex-wrap items-center gap-x-3 gap-y-1 text-[11px] text-ink-muted">
        <span class="inline-flex items-center gap-1.5">
          <span class="inline-block h-2 w-2 rounded-full bg-rose-400/60"></span>
          <span>{{ L("提前结束 / 淘汰", "Early-stop / Drop") }}</span>
        </span>
        <span v-if="fallbackActive" class="inline-flex items-center gap-1.5">
          <span class="inline-block h-2 w-2 rounded-full bg-amber-400"></span>
          <span>{{ L("补足区间", "Backfill") }}</span>
        </span>
        <span class="inline-flex items-center gap-1.5">
          <span class="inline-block h-2 w-2 rounded-full bg-emerald-500"></span>
          <span>{{ L("优先达标", "Primary Pass") }}</span>
        </span>
      </div>
    </div>

    <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
      <div class="space-y-1.5">
        <div class="flex items-center justify-between gap-2 text-[11px] font-medium text-ink-muted">
          <span>{{ L("第一速度下限", "Primary Speed Floor") }}</span>
          <span v-if="showVisualGuide" class="inline-block h-2 w-2 shrink-0 rounded-full bg-emerald-500"></span>
        </div>
        <input v-if="showVisualGuide" type="range" min="0" :max="axisMax" step="0.5" :value="Math.min(safePrimary, axisMax)" class="h-1.5 w-full cursor-pointer accent-emerald-600" :aria-label="L('第一速度下限滑块', 'Primary speed floor slider')" @input="onPrimarySlider" />
        <UiInput :model-value="safePrimary" min="0" step="any" type="number" size="sm" unit="MB/s" :aria-label="L('第一速度下限（MB/s）', 'Primary speed floor (MB/s)')" class="w-full" @input="onPrimaryInput" @change="onPrimaryCommit" @blur="onPrimaryCommit" />
        <div class="flex flex-wrap items-center justify-between gap-1.5">
          <div class="flex flex-wrap items-center gap-1">
            <UiChip v-for="preset in PROBE_SPEED_PRESETS" :key="preset" :active="safePrimary === preset" class="tabular-nums" @click="onPrimaryPreset(preset)">
              {{ preset }}
            </UiChip>
          </div>
          <span class="text-[11px] tabular-nums text-ink-muted">≈ {{ primaryMbps }} Mbps</span>
        </div>
      </div>

      <div class="space-y-1.5">
        <div class="flex items-center justify-between gap-2 text-[11px] font-medium text-ink-muted">
          <span>{{ L("第二速度阈值（补足下限）", "Second Speed Threshold (Backfill Floor)") }}</span>
          <span v-if="showVisualGuide" class="inline-block h-2 w-2 shrink-0 rounded-full bg-amber-400"></span>
        </div>
        <input
          v-if="showVisualGuide"
          type="range"
          min="0"
          :max="axisMax"
          step="0.5"
          :value="Math.min(safeFallback, safePrimary, axisMax)"
          :disabled="safePrimary <= 0"
          class="h-1.5 w-full cursor-pointer accent-amber-500 disabled:cursor-not-allowed disabled:opacity-45"
          :aria-label="L('第二速度阈值滑块', 'Second speed threshold slider')"
          @input="onFallbackInput"
        />
        <UiInput :model-value="safeFallback" min="0" :max="safePrimary" :disabled="safePrimary <= 0" step="any" type="number" size="sm" unit="MB/s" :aria-label="L('第二速度阈值（MB/s）', 'Second speed threshold (MB/s)')" class="w-full" @input="onFallbackInput" />
        <p class="text-[11px] leading-snug text-ink-muted">{{ fallbackHint }}</p>
      </div>
    </div>
  </div>
</template>
