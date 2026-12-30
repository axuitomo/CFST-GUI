<script setup vapor lang="ts">
import { computed, onBeforeUnmount, ref, watch } from "vue";
import type { SourceProfileStore } from "../../lib/bridge";
import type { CachedSourceProfileChips } from "../../lib/results/dashboardCache";
import {
  maxLossRateToPercent,
  parseClampedInt,
  parseLossPercentToRate,
  parseNonNegativeInt,
  PROBE_CONCURRENCY_STAGE1_PRESETS,
  PROBE_SOURCE_POOL_LIMIT_MAX,
  PROBE_SOURCE_POOL_LIMIT_MIN,
  PROBE_STAGE1_THREADS_MAX,
  PROBE_STAGE1_THREADS_MIN,
  PROBE_STAGE2_THREADS_MAX,
  PROBE_STAGE2_THREADS_MIN,
  PROBE_STAGE3_CONCURRENCY_MAX,
  PROBE_STAGE3_CONCURRENCY_MIN,
  PROBE_TCP_PORT_MAX,
  PROBE_TCP_PORT_MIN,
} from "../../lib/config/probeFieldLimits";
import type { SettingsForm } from "../../lib/config/settingsForm";
import { L } from "../../lib/i18n";
import { FUNNEL_STAGE_ORDER, type FunnelStageKey, type StageFunnelEntry } from "../../lib/probe/stageFunnel";
import { localizeBuiltinSourceProfileName } from "../../lib/sources/groups";
import { coloModeLabel } from "../settings/types";
import RegionTokenInput from "../ui/RegionTokenInput.vue";
import UiButton from "../ui/UiButton.vue";
import UiCard from "../ui/UiCard.vue";
import UiChip from "../ui/UiChip.vue";
import UiInput from "../ui/UiInput.vue";
import UiSegmented, { type UiSegmentedOption } from "../ui/UiSegmented.vue";
import Stage1LatencyAxis from "../settings/Stage1LatencyAxis.vue";
import Stage3SpeedAxis from "../settings/Stage3SpeedAxis.vue";
import Stage3WindowAxis from "../settings/Stage3WindowAxis.vue";
import VisualGuidesPrompt from "../settings/VisualGuidesPrompt.vue";

const props = withDefaults(
  defineProps<{
    cachedProfiles?: CachedSourceProfileChips | null;
    entry: StageFunnelEntry;
    loading?: boolean;
    open?: boolean;
    settings?: SettingsForm | null;
    sourceProfiles?: SourceProfileStore | null;
    stageKey: FunnelStageKey | null;
    taskActive?: boolean;
  }>(),
  {
    cachedProfiles: null,
    loading: false,
    open: false,
    settings: null,
    sourceProfiles: null,
    taskActive: false,
  },
);

const emit = defineEmits<{
  (event: "go-sources"): void;
  (event: "select-stage", key: FunnelStageKey): void;
  (event: "settings-change"): void;
  (event: "switch-source-profile", profileId: string): void;
  (event: "toggle-open"): void;
}>();

const savedFlash = ref(false);
const tablistRef = ref<HTMLElement | null>(null);
const stagePanelId = "pipeline-stage-drawer-panel";
let savedTimer: ReturnType<typeof setTimeout> | null = null;

function stageTabId(key: FunnelStageKey): string {
  return `pipeline-stage-tab-${key}`;
}

function handleStageTabKeydown(event: KeyboardEvent, currentKey: FunnelStageKey) {
  const currentIndex = FUNNEL_STAGE_ORDER.indexOf(currentKey);
  if (currentIndex < 0) return;
  let nextIndex = -1;
  if (event.key === "ArrowRight") nextIndex = (currentIndex + 1) % FUNNEL_STAGE_ORDER.length;
  else if (event.key === "ArrowLeft") nextIndex = (currentIndex - 1 + FUNNEL_STAGE_ORDER.length) % FUNNEL_STAGE_ORDER.length;
  else if (event.key === "Home") nextIndex = 0;
  else if (event.key === "End") nextIndex = FUNNEL_STAGE_ORDER.length - 1;
  if (nextIndex < 0) return;
  event.preventDefault();
  event.stopPropagation();
  const nextKey = FUNNEL_STAGE_ORDER[nextIndex];
  if (!isExpanded.value || props.stageKey !== nextKey) {
    emit("select-stage", nextKey);
  }
  tablistRef.value?.querySelector<HTMLButtonElement>(`#${stageTabId(nextKey)}`)?.focus();
}

const stageLabels: Record<FunnelStageKey, { index: string; name: string }> = {
  get stage0_pool() {
    return { index: "0", name: L("IP 池", "IP Pool") };
  },
  get stage1_tcp() {
    return { index: "1", name: L("TCP 筛选", "TCP Filter") };
  },
  get stage2_trace() {
    return { index: "2", name: L("追踪探测", "Trace / COLO") };
  },
  get stage3_get() {
    return { index: "3", name: L("文件测速", "Speed Test") };
  },
};

const coloModeOptions = computed<UiSegmentedOption[]>(() => [
  { value: "allow", label: L("白名单", "Allowlist") },
  { value: "deny", label: L("黑名单", "Denylist") },
]);

const strategyOptions = computed<UiSegmentedOption[]>(() => [
  { value: "fast", label: L("极速（跳过测速）", "Fast (Skip)") },
  { value: "full", label: L("完整测速", "Full") },
]);

const profileChipItems = computed(() => {
  if (props.sourceProfiles && props.sourceProfiles.items.length > 0) {
    return props.sourceProfiles.items.map((profile) => ({
      count: profile.sources.length,
      id: profile.id,
      name: profile.name,
    }));
  }
  return props.cachedProfiles?.items ?? [];
});
const activeProfileId = computed(() => {
  if (props.sourceProfiles && props.sourceProfiles.items.length > 0) {
    return props.sourceProfiles.active_profile_id;
  }
  return props.cachedProfiles?.activeProfileId ?? "";
});
const sourceSwitchDisabled = computed(() => props.loading || props.taskActive);

const isExpanded = computed(() => Boolean(props.open && props.stageKey));
const displayedStageKey = ref<FunnelStageKey>(props.stageKey ?? "stage0_pool");
const displayedEntry = ref<StageFunnelEntry>(props.entry);

watch(
  () => [props.open, props.stageKey, props.entry] as const,
  ([open, key, entry]) => {
    if (open && key) {
      displayedStageKey.value = key;
      displayedEntry.value = entry;
    }
  },
  { flush: "sync" },
);

const isFastSkipped = computed(() => displayedStageKey.value === "stage3_get" && props.settings?.probeStrategy === "fast");
const hasData = computed(() => displayedEntry.value.input > 0 || displayedEntry.value.passed > 0 || displayedEntry.value.failed > 0);
const totalDropped = computed(() => {
  if (displayedEntry.value.failed > 0) return displayedEntry.value.failed;
  const reasonSum = displayedEntry.value.reasons.reduce((sum, item) => sum + item.count, 0);
  if (reasonSum > 0) return reasonSum;
  return Math.max(0, displayedEntry.value.input - displayedEntry.value.passed);
});

const breakdownSummary = computed(() => {
  if (isFastSkipped.value || (displayedEntry.value.status === "skipped" && !hasData.value)) {
    return L("本阶段已跳过", "Stage skipped");
  }
  if (!hasData.value && displayedEntry.value.reasons.length === 0) {
    return L("暂无记录", "No records");
  }
  return L("共淘汰 {count} 条", "{count} dropped", { count: totalDropped.value });
});

const lossPercent = computed(() => maxLossRateToPercent(props.settings?.maxLossRate ?? 0));

function formatDurationMs(ms: number): string {
  if (ms <= 0) return "";
  if (ms < 1000) return `${ms} ms`;
  return `${(ms / 1000).toFixed(ms >= 10_000 ? 0 : 1)} s`;
}

function profileDisplayName(id: string, name: string): string {
  return localizeBuiltinSourceProfileName(id, name) || name || id;
}

function switchProfile(profileId: string) {
  if (!profileId || profileId === activeProfileId.value || sourceSwitchDisabled.value) return;
  emit("switch-source-profile", profileId);
}

onBeforeUnmount(() => {
  if (savedTimer) {
    clearTimeout(savedTimer);
    savedTimer = null;
  }
});

function notifyChange() {
  emit("settings-change");
  savedFlash.value = true;
  if (savedTimer) {
    clearTimeout(savedTimer);
  }
  savedTimer = setTimeout(() => {
    savedFlash.value = false;
    savedTimer = null;
  }, 1500);
}

function setPoolLimit(raw: string) {
  if (!props.settings) return;
  const next = parseClampedInt(raw, PROBE_SOURCE_POOL_LIMIT_MIN, PROBE_SOURCE_POOL_LIMIT_MAX);
  if (next !== null) {
    props.settings.probeSourcePoolLimit = next;
    notifyChange();
  }
}

function setStage1Port(raw: string) {
  if (!props.settings) return;
  const next = parseClampedInt(raw, PROBE_TCP_PORT_MIN, PROBE_TCP_PORT_MAX);
  if (next !== null) {
    props.settings.probeTcpPort = next;
    notifyChange();
  }
}

function setLossPercent(raw: string) {
  if (!props.settings) return;
  const next = parseLossPercentToRate(raw);
  if (next !== null) {
    props.settings.maxLossRate = next;
    notifyChange();
  }
}

function setStage1Threads(raw: string) {
  if (!props.settings) return;
  const next = parseClampedInt(raw, PROBE_STAGE1_THREADS_MIN, PROBE_STAGE1_THREADS_MAX);
  if (next !== null) {
    props.settings.probeConcurrencyStage1 = next;
    notifyChange();
  }
}

function setStage2Threads(raw: string) {
  if (!props.settings) return;
  const next = parseClampedInt(raw, PROBE_STAGE2_THREADS_MIN, PROBE_STAGE2_THREADS_MAX);
  if (next !== null) {
    props.settings.probeConcurrencyStage2 = next;
    notifyChange();
  }
}

function setStage3Concurrency(raw: string) {
  if (!props.settings) return;
  const next = parseClampedInt(raw, PROBE_STAGE3_CONCURRENCY_MIN, PROBE_STAGE3_CONCURRENCY_MAX);
  if (next !== null) {
    props.settings.probeConcurrencyStage3 = next;
    notifyChange();
  }
}

function setStage3SuccessLimit(raw: string) {
  if (!props.settings) return;
  const next = parseNonNegativeInt(raw);
  if (next !== null) {
    props.settings.probeDownloadSuccessLimit = next;
    notifyChange();
  }
}

function setColoMode(value: string) {
  if (!props.settings || (value !== "allow" && value !== "deny")) return;
  props.settings.probeTraceCfColoMode = value;
  notifyChange();
}

function setStrategy(value: string) {
  if (!props.settings || (value !== "fast" && value !== "full")) return;
  props.settings.probeStrategy = value;
  notifyChange();
}
</script>

<template>
  <UiCard as="section" padding="none" class="console-drawer console-t-smooth" :aria-label="L('诊断与参数', 'Diagnostics & Parameters')">
    <!-- 顶部阶段标签栏：点击标题栏空白处或重复点击当前阶段可收起 -->
    <div class="console-drawer-header console-t-smooth flex min-h-[44px] cursor-pointer select-none items-stretch justify-between gap-2 px-3 md:px-4" @click="emit('toggle-open')">
      <div class="flex min-w-0 flex-1 items-stretch gap-1">
        <button
          type="button"
          class="console-t-smooth my-auto inline-flex h-6 w-6 shrink-0 items-center justify-center rounded-control text-ink hover:opacity-80 focus-visible:outline-2 focus-visible:outline-primary"
          :aria-expanded="isExpanded"
          :aria-label="isExpanded ? L('收起诊断与参数', 'Collapse diagnostics and parameters') : L('展开诊断与参数', 'Expand diagnostics and parameters')"
          @click.stop="emit('toggle-open')"
        >
          <svg viewBox="0 0 10 10" class="console-t-smooth h-[10px] w-[10px]" :class="isExpanded ? 'rotate-90' : ''" aria-hidden="true">
            <polygon points="2,1 9,5 2,9" fill="currentColor" />
          </svg>
        </button>

        <div ref="tablistRef" class="no-scrollbar flex min-w-0 flex-1 items-stretch gap-0.5 overflow-x-auto sm:gap-1" role="tablist" :aria-label="L('阶段诊断与参数切换', 'Stage diagnostics and parameters')">
          <button
            v-for="key in FUNNEL_STAGE_ORDER"
            :id="stageTabId(key)"
            :key="key"
            type="button"
            role="tab"
            :aria-selected="isExpanded && stageKey === key"
            :aria-controls="stagePanelId"
            class="console-drawer-tab console-t-smooth"
            :class="isExpanded && stageKey === key ? 'is-active' : ''"
            @click.stop="emit('select-stage', key)"
            @keydown="handleStageTabKeydown($event, key)"
          >
            <span class="font-mono text-[11px] tabular-nums text-ink-muted sm:text-[12px]">{{ stageLabels[key].index }}</span>
            <span>{{ stageLabels[key].name }}</span>
          </button>
        </div>
      </div>

      <div v-if="isExpanded && (formatDurationMs(displayedEntry.durationMs) || (settings && savedFlash))" class="hidden shrink-0 items-center gap-2.5 pr-1 text-[12px] sm:flex">
        <span v-if="formatDurationMs(displayedEntry.durationMs)" class="font-mono tabular-nums text-ink-muted">{{ formatDurationMs(displayedEntry.durationMs) }}</span>
        <span v-if="settings && savedFlash" class="console-t-smooth font-medium text-success">{{ L("已应用", "Applied") }}</span>
      </div>
    </div>

    <!-- 紧凑非对称双栏：复用测速端口与策略的 ui-collapse 高度过渡，关闭时保留上次阶段内容避免闪切 -->
    <div :id="stagePanelId" role="tabpanel" :aria-labelledby="stageTabId(displayedStageKey)" class="ui-collapse-panel" :class="isExpanded ? 'is-open' : ''" :aria-hidden="!isExpanded" :inert="!isExpanded">
      <div class="grid grid-cols-1 border-t border-line" :class="settings ? 'lg:grid-cols-[minmax(15rem,18rem)_minmax(0,1fr)]' : ''">
        <!-- 左：阶段淘汰明细 -->
        <div class="p-4" :class="settings ? 'border-b border-line lg:border-r lg:border-b-0' : ''">
          <div class="mb-2.5 flex items-center justify-between gap-2">
            <span class="text-[13px] font-medium text-ink-secondary">{{ L("阶段淘汰明细", "Elimination Breakdown") }}</span>
            <span class="flex shrink-0 items-center gap-2 text-[12px] tabular-nums text-ink-muted">
              <span v-if="formatDurationMs(displayedEntry.durationMs)" class="font-mono sm:hidden">{{ formatDurationMs(displayedEntry.durationMs) }}</span>
              <span>{{ breakdownSummary }}</span>
            </span>
          </div>

          <ul class="space-y-1.5 text-[13px]">
            <li v-if="isFastSkipped" class="flex items-center justify-between gap-2">
              <span class="text-ink-secondary">{{ L("当前极速模式未启用文件测速", "Speed test is disabled in Fast mode") }}</span>
              <span class="font-mono tabular-nums text-ink">0</span>
            </li>
            <template v-else>
              <li v-for="reason in displayedEntry.reasons" :key="reason.label" class="flex items-center justify-between gap-2">
                <span class="min-w-0 truncate text-ink-secondary" :title="reason.label">{{ reason.label }}</span>
                <span class="shrink-0 font-mono tabular-nums text-ink">{{ reason.count }}</span>
              </li>
              <li v-if="displayedEntry.skipped > 0" class="flex items-center justify-between gap-2">
                <span class="text-ink-secondary">{{ L("未测 / 跳过", "Untested / Skipped") }}</span>
                <span class="shrink-0 font-mono tabular-nums text-ink">{{ displayedEntry.skipped }}</span>
              </li>
              <li v-if="displayedEntry.reasons.length === 0 && displayedEntry.skipped === 0" class="text-[12px] text-ink-muted">
                {{ hasData && totalDropped === 0 ? L("本阶段全部通过，无淘汰项。", "All entries passed this stage.") : L("暂无淘汰明细记录。", "No elimination details recorded yet.") }}
              </li>
            </template>
          </ul>

          <p v-if="hasData" class="mt-3 border-t border-line pt-2 text-[12px] tabular-nums text-ink-muted">{{ L("输入 ", "In ") }}<span class="font-mono tabular-nums">{{ displayedEntry.input || "-" }}</span> · {{ L("通过 ", "Passed ") }}<span class="font-mono tabular-nums">{{ displayedEntry.passed }}</span></p>
        </div>

        <!-- 右：阶段运行参数（即时保存，对下次启动的任务生效） -->
        <div v-if="settings" class="min-w-0 p-4 md:px-5">
          <div v-if="displayedStageKey === 'stage0_pool'" class="space-y-3">
            <div v-if="profileChipItems.length > 0" class="space-y-1.5">
              <div class="flex flex-wrap items-center justify-between gap-2">
                <span class="text-[13px] text-ink-secondary">{{ L("快捷切换输入源组", "Quick Switch Source Group") }}</span>
                <span v-if="taskActive" class="text-[12px] text-ink-muted">{{ L("任务运行中暂不可切换", "Disabled while task is running") }}</span>
              </div>
              <div class="flex flex-wrap items-center gap-1.5" role="group" :aria-label="L('快捷切换输入源组', 'Quick Switch Source Group')">
                <UiChip v-for="profile in profileChipItems" :key="profile.id" :active="profile.id === activeProfileId" :disabled="sourceSwitchDisabled" @click="switchProfile(profile.id)">
                  <span class="max-w-[14rem] truncate">{{ profileDisplayName(profile.id, profile.name) }}</span>
                  <span class="text-[11px] tabular-nums" :class="profile.id === activeProfileId ? 'opacity-90' : 'opacity-75'">({{ profile.count }})</span>
                </UiChip>
              </div>
            </div>

            <div class="flex flex-wrap items-end justify-between gap-3">
              <label class="block w-full max-w-xs space-y-1">
                <span class="block text-[13px] text-ink-secondary">{{ L("候选池上限", "Source Pool Limit") }}</span>
                <UiInput :model-value="settings.probeSourcePoolLimit" :min="PROBE_SOURCE_POOL_LIMIT_MIN" :max="PROBE_SOURCE_POOL_LIMIT_MAX" type="number" @update:model-value="setPoolLimit" />
              </label>
              <UiButton variant="primary" @click="emit('go-sources')">{{ L("管理输入源与 IP 模式", "Manage Sources & Mode") }}</UiButton>
            </div>
          </div>

          <div v-else-if="displayedStageKey === 'stage1_tcp'" class="space-y-3">
            <Stage1LatencyAxis
              :min-delay-ms="settings.minDelayMs"
              :max-latency-ms="settings.maxTcpLatencyMs"
              :timeout-ms="settings.probeTimeoutStage1Ms"
              @update:min-delay-ms="
                settings.minDelayMs = $event;
                notifyChange();
              "
              @update:max-latency-ms="
                settings.maxTcpLatencyMs = $event;
                notifyChange();
              "
              @update:timeout-ms="
                settings.probeTimeoutStage1Ms = $event;
                notifyChange();
              "
            />
            <div class="grid grid-cols-1 gap-3 sm:grid-cols-2 xl:grid-cols-[minmax(0,1fr)_minmax(0,1fr)_auto]">
              <label class="block space-y-1">
                <span class="block text-[13px] text-ink-secondary">{{ settings.probePortPolicy === "source_override_global" ? L("回退测速端口", "Fallback Port") : L("测速端口", "Probe Port") }}</span>
                <UiInput :model-value="settings.probeTcpPort" :min="PROBE_TCP_PORT_MIN" :max="PROBE_TCP_PORT_MAX" type="number" @update:model-value="setStage1Port" />
              </label>
              <label class="block space-y-1">
                <span class="block text-[13px] text-ink-secondary">{{ L("丢包率上限", "Max Loss") }}</span>
                <UiInput :model-value="lossPercent" min="0" max="100" step="1" type="number" unit="%" @update:model-value="setLossPercent" />
              </label>
              <div class="space-y-1 sm:col-span-2 xl:col-span-1">
                <span class="block text-[13px] text-ink-secondary">{{ L("TCP 并发线程", "TCP Concurrency") }}</span>
                <div class="flex flex-wrap items-center gap-1.5">
                  <div class="w-24">
                    <UiInput :model-value="settings.probeConcurrencyStage1" :min="PROBE_STAGE1_THREADS_MIN" :max="PROBE_STAGE1_THREADS_MAX" type="number" :aria-label="L('TCP 并发线程', 'TCP Concurrency')" @update:model-value="setStage1Threads" />
                  </div>
                  <UiChip
                    v-for="preset in PROBE_CONCURRENCY_STAGE1_PRESETS"
                    :key="preset"
                    :active="settings.probeConcurrencyStage1 === preset"
                    class="tabular-nums"
                    @click="
                      settings.probeConcurrencyStage1 = preset;
                      notifyChange();
                    "
                  >
                    {{ preset }}
                  </UiChip>
                </div>
              </div>
            </div>
          </div>

          <div v-else-if="displayedStageKey === 'stage2_trace'" class="space-y-3">
            <div class="flex flex-wrap items-end gap-4">
              <label class="block w-36 space-y-1">
                <span class="block text-[13px] text-ink-secondary">{{ L("追踪并发线程", "Trace Threads") }}</span>
                <UiInput :model-value="settings.probeConcurrencyStage2" :min="PROBE_STAGE2_THREADS_MIN" :max="PROBE_STAGE2_THREADS_MAX" type="number" @update:model-value="setStage2Threads" />
              </label>
              <div class="space-y-1">
                <span class="block text-[13px] text-ink-secondary">{{ L("地区筛选模式", "Region Filter Mode") }}</span>
                <UiSegmented :model-value="settings.probeTraceCfColoMode" :options="coloModeOptions" :aria-label="L('地区筛选模式', 'Region Filter Mode')" @update:model-value="setColoMode" />
              </div>
            </div>
            <div class="space-y-1">
              <span class="block text-[13px] text-ink-secondary">{{ L("最终地区码过滤", "Final Region Filter") }}</span>
              <RegionTokenInput
                :model-value="settings.probeTraceCfColo"
                @update:model-value="
                  settings.probeTraceCfColo = $event;
                  notifyChange();
                "
              />
              <p class="text-[12px] text-ink-muted">{{ L("当前为{mode}模式；国家码遵循 ISO 3166-1 alpha-2，UK 兼容为 GB。", "Current mode: {mode}; ISO 3166-1 alpha-2 (UK maps to GB).", { mode: coloModeLabel(settings.probeTraceCfColoMode) }) }}</p>
            </div>
          </div>

          <div v-else-if="displayedStageKey === 'stage3_get'" class="space-y-3">
            <div class="flex flex-wrap items-end justify-between gap-3">
              <div class="space-y-1">
                <span class="block text-[13px] text-ink-secondary">{{ L("策略模式", "Strategy Mode") }}</span>
                <UiSegmented :model-value="settings.probeStrategy" :options="strategyOptions" :aria-label="L('策略模式', 'Strategy Mode')" @update:model-value="setStrategy" />
              </div>

              <div v-if="settings.probeStrategy === 'full'" class="flex flex-wrap items-end gap-3">
                <label class="block w-36 space-y-1">
                  <span class="block text-[13px] text-ink-secondary">{{ L("达到成功 IP 数后停止", "Stop After Successes") }}</span>
                  <UiInput :model-value="settings.probeDownloadSuccessLimit" min="0" type="number" :unit="settings.probeDownloadSuccessLimit === 0 ? L('不限制', 'Unlimited') : ''" @update:model-value="setStage3SuccessLimit" />
                </label>
                <label class="block w-28 space-y-1">
                  <span class="block text-[13px] text-ink-secondary">{{ L("并发测速 IP 数", "Concurrent IPs") }}</span>
                  <UiInput :model-value="settings.probeConcurrencyStage3" :min="PROBE_STAGE3_CONCURRENCY_MIN" :max="PROBE_STAGE3_CONCURRENCY_MAX" type="number" @update:model-value="setStage3Concurrency" />
                </label>
              </div>
            </div>

            <VisualGuidesPrompt v-if="settings.probeStrategy === 'full'" />

            <div v-if="settings.probeStrategy === 'full'" class="grid grid-cols-1 gap-3 2xl:grid-cols-2">
              <Stage3SpeedAxis
                :primary-mbs="settings.minDownloadMBs"
                :fallback-mbs="settings.fallbackMinDownloadMBs"
                :success-limit="settings.probeDownloadSuccessLimit"
                @update:primary-mbs="
                  settings.minDownloadMBs = $event;
                  notifyChange();
                "
                @update:fallback-mbs="
                  settings.fallbackMinDownloadMBs = $event;
                  notifyChange();
                "
              />

              <Stage3WindowAxis
                :warmup-seconds="settings.probeDownloadWarmupSeconds"
                :measure-seconds="settings.probeDownloadTimeSeconds"
                @update:warmup-seconds="
                  settings.probeDownloadWarmupSeconds = $event;
                  notifyChange();
                "
                @update:measure-seconds="
                  settings.probeDownloadTimeSeconds = $event;
                  notifyChange();
                "
              />
            </div>
          </div>
        </div>
      </div>
    </div>
  </UiCard>
</template>
