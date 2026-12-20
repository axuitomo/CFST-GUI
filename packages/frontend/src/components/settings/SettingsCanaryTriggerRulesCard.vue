<script setup vapor lang="ts">
import { computed } from "vue";
import type { CanaryLevel1TriggerMode, CanaryLevel2TriggerMode, SchedulerTriggerMode, SettingsForm } from "../../lib/config/settingsForm";
import { formatCanaryInterval } from "../../lib/config/canaryOpsPresets";
import { L } from "../../lib/i18n";
import CanaryTimeListInput from "./CanaryTimeListInput.vue";
import { INTERVAL_CHIPS, LEVEL2_TIME_SUGGESTIONS, LEVEL3_TIME_SUGGESTIONS, clampMinInt } from "./canaryOpsHelpers";

const props = defineProps<{
  settings: SettingsForm;
}>();

defineEmits<{
  (event: "scheduler-daily-times-blur"): void;
}>();

const level1TriggerModeModel = computed({
  get: () => props.settings.canaryLevel1TriggerMode,
  set: (mode: CanaryLevel1TriggerMode) => {
    props.settings.canaryLevel1TriggerMode = mode;
    if (mode === "interval") {
      if (!Number.isFinite(props.settings.canaryLevel1IntervalMinutesDraft) || props.settings.canaryLevel1IntervalMinutesDraft <= 0) {
        props.settings.canaryLevel1IntervalMinutesDraft = props.settings.canaryLevel1IntervalMinutes > 0 ? props.settings.canaryLevel1IntervalMinutes : 5;
      }
      if (!Number.isFinite(props.settings.canaryLevel1IntervalMinutes) || props.settings.canaryLevel1IntervalMinutes <= 0) {
        props.settings.canaryLevel1IntervalMinutes = props.settings.canaryLevel1IntervalMinutesDraft;
      }
      return;
    }
    if (Number.isFinite(props.settings.canaryLevel1IntervalMinutes) && props.settings.canaryLevel1IntervalMinutes > 0) {
      props.settings.canaryLevel1IntervalMinutesDraft = props.settings.canaryLevel1IntervalMinutes;
    }
    props.settings.canaryLevel1IntervalMinutes = 0;
  },
});

const level2TriggerModeModel = computed({
  get: () => props.settings.canaryLevel2TriggerMode,
  set: (mode: CanaryLevel2TriggerMode) => {
    props.settings.canaryLevel2TriggerMode = mode;
    if (mode === "interval") {
      props.settings.canaryLevel2DailyTimes = "";
      if (!Number.isFinite(props.settings.canaryLevel2IntervalMinutesDraft) || props.settings.canaryLevel2IntervalMinutesDraft <= 0) {
        props.settings.canaryLevel2IntervalMinutesDraft = props.settings.canaryLevel2IntervalMinutes > 0 ? props.settings.canaryLevel2IntervalMinutes : 60;
      }
      if (!Number.isFinite(props.settings.canaryLevel2IntervalMinutes) || props.settings.canaryLevel2IntervalMinutes <= 0) {
        props.settings.canaryLevel2IntervalMinutes = props.settings.canaryLevel2IntervalMinutesDraft;
      }
      return;
    }
    if (mode === "disabled") {
      props.settings.canaryLevel2IntervalMinutes = 0;
      props.settings.canaryLevel2DailyTimes = "";
      return;
    }
    if (Number.isFinite(props.settings.canaryLevel2IntervalMinutes) && props.settings.canaryLevel2IntervalMinutes > 0) {
      props.settings.canaryLevel2IntervalMinutesDraft = props.settings.canaryLevel2IntervalMinutes;
    }
    props.settings.canaryLevel2IntervalMinutes = 0;
  },
});

const schedulerTriggerModeModel = computed({
  get: () => props.settings.schedulerTriggerMode,
  set: (mode: SchedulerTriggerMode) => {
    props.settings.schedulerTriggerMode = mode;
    if (mode === "interval") {
      props.settings.schedulerDailyTimes = "";
      if (!Number.isFinite(props.settings.schedulerIntervalMinutesDraft) || props.settings.schedulerIntervalMinutesDraft <= 0) {
        props.settings.schedulerIntervalMinutesDraft = props.settings.schedulerIntervalMinutes > 0 ? props.settings.schedulerIntervalMinutes : 60;
      }
      if (!Number.isFinite(props.settings.schedulerIntervalMinutes) || props.settings.schedulerIntervalMinutes <= 0) {
        props.settings.schedulerIntervalMinutes = props.settings.schedulerIntervalMinutesDraft;
      }
      return;
    }
    if (mode === "disabled") {
      props.settings.schedulerIntervalMinutes = 0;
      props.settings.schedulerDailyTimes = "";
      return;
    }
    if (Number.isFinite(props.settings.schedulerIntervalMinutes) && props.settings.schedulerIntervalMinutes > 0) {
      props.settings.schedulerIntervalMinutesDraft = props.settings.schedulerIntervalMinutes;
    }
    props.settings.schedulerIntervalMinutes = 0;
  },
});

function setIntervalMinutes(target: "level1" | "level2" | "level3", minutes: number) {
  if (target === "level1") {
    props.settings.canaryLevel1IntervalMinutes = minutes;
    props.settings.canaryLevel1IntervalMinutesDraft = minutes;
    return;
  }
  if (target === "level2") {
    props.settings.canaryLevel2IntervalMinutes = minutes;
    props.settings.canaryLevel2IntervalMinutesDraft = minutes;
    return;
  }
  props.settings.schedulerIntervalMinutes = minutes;
  props.settings.schedulerIntervalMinutesDraft = minutes;
}
</script>

<template>
  <div class="space-y-3 rounded-xl border border-slate-200 bg-slate-50/70 p-3 sm:p-4">
    <span class="block text-sm font-semibold text-slate-700">{{ L("触发规则", "Trigger Rules") }}</span>

    <div class="rounded-xl border border-slate-200 bg-white p-3">
      <label class="flex min-w-0 items-start gap-2 text-sm font-medium text-slate-700 sm:items-center">
        <input :checked="settings.canaryLevel1TriggerMode === 'interval'" type="checkbox" class="mt-0.5 h-4 w-4 shrink-0 rounded border-slate-300 text-primary focus:ring-primary sm:mt-0" @change="level1TriggerModeModel = settings.canaryLevel1TriggerMode === 'interval' ? 'disabled' : 'interval'" />
        <span>{{ L("快速巡检（仅检查是否被拦截，不测速）", "Fast Check (interception only, no speed test)") }}</span>
      </label>
      <div v-if="settings.canaryLevel1TriggerMode === 'interval'" class="mt-2 flex flex-wrap items-center gap-2">
        <span class="text-xs text-slate-500">{{ L("间隔", "Every") }}</span>
        <span class="ui-input-unit w-32 shrink-0 text-sm">
          <input
            v-model.number="settings.canaryLevel1IntervalMinutes"
            min="1"
            type="number"
            class="ui-field"
            :aria-label="L('1 级巡检间隔（分钟）', 'Level 1 interval (min)')"
            @blur="settings.canaryLevel1IntervalMinutes = clampMinInt(settings.canaryLevel1IntervalMinutes, 1, settings.canaryLevel1IntervalMinutesDraft || 5)"
          />
          <span class="ui-input-unit-label">{{ L("分钟", "min") }}</span>
        </span>
        <div class="grid w-full grid-cols-3 gap-1 rounded-2xl border border-slate-200 bg-slate-100 p-1 text-sm font-semibold sm:inline-flex sm:w-auto sm:max-w-full sm:flex-wrap lg:text-xs" role="group" :aria-label="L('快速巡检间隔预设', 'Fast check interval presets')">
          <button
            v-for="minutes in INTERVAL_CHIPS"
            :key="minutes"
            type="button"
            class="min-w-0 max-w-full truncate rounded-full px-2 py-2 text-center transition sm:px-3 lg:py-1.5"
            :class="settings.canaryLevel1IntervalMinutes === minutes ? 'bg-white text-slate-900 shadow-sm' : 'text-slate-500 hover:text-slate-700'"
            :aria-pressed="settings.canaryLevel1IntervalMinutes === minutes"
            @click="setIntervalMinutes('level1', minutes)"
          >
            {{ formatCanaryInterval(minutes) }}
          </button>
        </div>
      </div>
    </div>

    <div class="rounded-xl border border-slate-200 bg-white p-3">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <label class="flex min-w-0 items-start gap-2 text-sm font-medium text-slate-700 sm:items-center">
          <input :checked="settings.canaryLevel2TriggerMode !== 'disabled'" type="checkbox" class="mt-0.5 h-4 w-4 shrink-0 rounded border-slate-300 text-primary focus:ring-primary sm:mt-0" @change="level2TriggerModeModel = settings.canaryLevel2TriggerMode === 'disabled' ? 'interval' : 'disabled'" />
          <span>{{ L("线上测速（淘汰变慢或失效的线上 IP）", "Live Speed Test (prune slow or dead live IPs)") }}</span>
        </label>
        <span v-if="settings.canaryLevel2TriggerMode !== 'disabled'" class="block w-full shrink-0 text-sm sm:w-auto">
          <select v-model="level2TriggerModeModel" class="ui-field w-full sm:w-auto" :aria-label="L('2 级触发方式', 'Level 2 trigger')">
            <option value="interval">{{ L("固定间隔", "Fixed Interval") }}</option>
            <option value="daily">{{ L("每日固定时间", "Daily Times") }}</option>
          </select>
        </span>
      </div>
      <div v-if="settings.canaryLevel2TriggerMode === 'interval'" class="mt-2 flex flex-wrap items-center gap-2">
        <span class="text-xs text-slate-500">{{ L("间隔", "Every") }}</span>
        <span class="ui-input-unit w-32 shrink-0 text-sm">
          <input
            v-model.number="settings.canaryLevel2IntervalMinutes"
            min="1"
            type="number"
            class="ui-field"
            :aria-label="L('2 级执行间隔（分钟）', 'Level 2 interval (min)')"
            @blur="settings.canaryLevel2IntervalMinutes = clampMinInt(settings.canaryLevel2IntervalMinutes, 1, settings.canaryLevel2IntervalMinutesDraft || 60)"
          />
          <span class="ui-input-unit-label">{{ L("分钟", "min") }}</span>
        </span>
        <div class="grid w-full grid-cols-3 gap-1 rounded-2xl border border-slate-200 bg-slate-100 p-1 text-sm font-semibold sm:inline-flex sm:w-auto sm:max-w-full sm:flex-wrap lg:text-xs" role="group" :aria-label="L('线上测速间隔预设', 'Live speed test interval presets')">
          <button
            v-for="minutes in INTERVAL_CHIPS"
            :key="minutes"
            type="button"
            class="min-w-0 max-w-full truncate rounded-full px-2 py-2 text-center transition sm:px-3 lg:py-1.5"
            :class="settings.canaryLevel2IntervalMinutes === minutes ? 'bg-white text-slate-900 shadow-sm' : 'text-slate-500 hover:text-slate-700'"
            :aria-pressed="settings.canaryLevel2IntervalMinutes === minutes"
            @click="setIntervalMinutes('level2', minutes)"
          >
            {{ formatCanaryInterval(minutes) }}
          </button>
        </div>
      </div>
      <div v-else-if="settings.canaryLevel2TriggerMode === 'daily'" class="mt-2">
        <CanaryTimeListInput :model-value="settings.canaryLevel2DailyTimes" :suggestions="LEVEL2_TIME_SUGGESTIONS" @update:model-value="settings.canaryLevel2DailyTimes = $event" @blur="$emit('scheduler-daily-times-blur')" />
      </div>
    </div>

    <div class="rounded-xl border border-slate-200 bg-white p-3">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <label class="flex min-w-0 items-start gap-2 text-sm font-medium text-slate-700 sm:items-center">
          <input :checked="settings.schedulerTriggerMode !== 'disabled'" type="checkbox" class="mt-0.5 h-4 w-4 shrink-0 rounded border-slate-300 text-primary focus:ring-primary sm:mt-0" @change="schedulerTriggerModeModel = settings.schedulerTriggerMode === 'disabled' ? 'interval' : 'disabled'" />
          <span>{{ L("全量补货（重测 IP 池并更新 DNS）", "Full Replenish (re-probe IP pool and update DNS)") }}</span>
        </label>
        <span v-if="settings.schedulerTriggerMode !== 'disabled'" class="block w-full shrink-0 text-sm sm:w-auto">
          <select v-model="schedulerTriggerModeModel" class="ui-field w-full sm:w-auto" :aria-label="L('3 级触发方式', 'Level 3 trigger')">
            <option value="interval">{{ L("固定间隔", "Fixed Interval") }}</option>
            <option value="daily">{{ L("每日固定时间", "Daily Times") }}</option>
          </select>
        </span>
      </div>
      <p v-if="settings.schedulerTriggerMode === 'disabled'" class="mt-1 text-xs text-slate-500">{{ L("仅当有效 IP 低于保留阈值时由 1·2 级自动唤醒。", "Only woken up by Level 1/2 when healthy IPs drop below the keep threshold.") }}</p>
      <div v-if="settings.schedulerTriggerMode === 'interval'" class="mt-2 flex flex-wrap items-center gap-2">
        <span class="text-xs text-slate-500">{{ L("间隔", "Every") }}</span>
        <span class="ui-input-unit w-32 shrink-0 text-sm">
          <input v-model.number="settings.schedulerIntervalMinutes" min="1" type="number" class="ui-field" :aria-label="L('3 级执行间隔（分钟）', 'Level 3 interval (min)')" @blur="settings.schedulerIntervalMinutes = clampMinInt(settings.schedulerIntervalMinutes, 1, settings.schedulerIntervalMinutesDraft || 60)" />
          <span class="ui-input-unit-label">{{ L("分钟", "min") }}</span>
        </span>
        <span v-if="settings.schedulerIntervalMinutes >= 60" class="text-xs text-slate-500">= {{ formatCanaryInterval(settings.schedulerIntervalMinutes) }}</span>
        <div class="grid w-full grid-cols-3 gap-1 rounded-2xl border border-slate-200 bg-slate-100 p-1 text-sm font-semibold sm:inline-flex sm:w-auto sm:max-w-full sm:flex-wrap lg:text-xs" role="group" :aria-label="L('全量补货间隔预设', 'Full replenish interval presets')">
          <button
            v-for="minutes in INTERVAL_CHIPS"
            :key="minutes"
            type="button"
            class="min-w-0 max-w-full truncate rounded-full px-2 py-2 text-center transition sm:px-3 lg:py-1.5"
            :class="settings.schedulerIntervalMinutes === minutes ? 'bg-white text-slate-900 shadow-sm' : 'text-slate-500 hover:text-slate-700'"
            :aria-pressed="settings.schedulerIntervalMinutes === minutes"
            @click="setIntervalMinutes('level3', minutes)"
          >
            {{ formatCanaryInterval(minutes) }}
          </button>
        </div>
      </div>
      <div v-else-if="settings.schedulerTriggerMode === 'daily'" class="mt-2">
        <CanaryTimeListInput :model-value="settings.schedulerDailyTimes" :suggestions="LEVEL3_TIME_SUGGESTIONS" @update:model-value="settings.schedulerDailyTimes = $event" @blur="$emit('scheduler-daily-times-blur')" />
      </div>
    </div>
  </div>
</template>
