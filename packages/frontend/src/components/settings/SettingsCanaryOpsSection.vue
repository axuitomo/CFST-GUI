<script setup vapor lang="ts">
import { PhCaretDown, PhGauge } from "@phosphor-icons/vue";
import type { AppInfo, SchedulerStatus } from "../../lib/bridge";
import type { SettingsForm } from "../../lib/config/settingsForm";
import { L } from "../../lib/i18n";
import SettingsCanaryAdvancedCard from "./SettingsCanaryAdvancedCard.vue";
import SettingsCanaryPresetCard from "./SettingsCanaryPresetCard.vue";
import SettingsCanaryProvidersCard from "./SettingsCanaryProvidersCard.vue";
import SettingsCanaryRuntimeCard from "./SettingsCanaryRuntimeCard.vue";
import SettingsCanaryTriggerRulesCard from "./SettingsCanaryTriggerRulesCard.vue";
import { useCanarySchedulerShell } from "./useCanaryOpsSection";
import type { SettingsSectionController, SettingsTimestampFormatOptions } from "./types";

const props = defineProps<{
  appInfo: AppInfo;
  formatTimestamp: (value: string, options?: SettingsTimestampFormatOptions) => string;
  runningLevel?: string | null;
  schedulerStatus: SchedulerStatus | null;
  sections: SettingsSectionController;
  settings: SettingsForm;
}>();

defineEmits<{
  (event: "run-scheduler-level", level: string): void;
  (event: "scheduler-daily-times-blur"): void;
}>();

const { alertActive, schedulerAvailable, schedulerPlatformHint, statusPill, statusPillTone, toggleSchedulerEnabled } = useCanarySchedulerShell(props);
</script>

<template>
  <details v-if="schedulerAvailable" :open="sections.isOpen('canaryOps')" class="border-b border-slate-200 last:border-b-0" @toggle="sections.syncOpen('canaryOps', $event)">
    <summary class="settings-summary flex cursor-pointer items-center justify-between gap-3 bg-slate-50/70 px-4 py-2.5 transition hover:bg-slate-100/70 sm:px-5 sm:py-3 lg:px-5 lg:py-2.5">
      <h3 class="flex shrink-0 items-center whitespace-nowrap text-sm font-semibold text-slate-800 sm:text-lg">
        <PhGauge class="mr-2 shrink-0 text-cf" size="20" />
        {{ L("自动运维", "Automation") }}
      </h3>
      <div class="flex min-w-0 items-center gap-2 sm:gap-3">
        <span class="ui-pill" :class="statusPillTone">{{ statusPill }}</span>
        <PhCaretDown class="shrink-0 text-slate-400 transition" :class="sections.isOpen('canaryOps') ? 'rotate-180' : ''" size="18" />
      </div>
    </summary>
    <div v-if="sections.isMounted('canaryOps')" class="space-y-3 border-t border-slate-100 p-3 sm:space-y-4 sm:p-4 lg:space-y-3 lg:p-4">
      <button type="button" class="flex w-full items-center justify-between gap-4 rounded-xl border border-slate-200 bg-slate-50/70 px-3 py-2.5 text-left sm:px-4 sm:py-3" role="switch" :aria-checked="settings.schedulerEnabled" @click="toggleSchedulerEnabled">
        <span class="min-w-0">
          <span class="block text-sm font-medium text-slate-700">{{ L("开启自动运维（健康巡检 + 定时更新）", "Enable Automation (health checks + scheduled updates)") }}</span>
          <span class="text-xs text-slate-500">{{ schedulerPlatformHint }}</span>
        </span>
        <span class="relative inline-flex h-6 w-11 shrink-0 items-center rounded-full transition" :class="settings.schedulerEnabled ? 'bg-primary' : 'bg-slate-300'">
          <span class="absolute left-[2px] top-[2px] h-5 w-5 rounded-full bg-white shadow transition" :class="settings.schedulerEnabled ? 'translate-x-5' : 'translate-x-0'"></span>
        </span>
      </button>

      <div v-if="schedulerStatus?.last_alert_message" class="break-words rounded-xl border px-3 py-2.5 text-xs sm:px-4 sm:py-3" :class="alertActive ? 'border-rose-200 bg-rose-50 text-rose-700' : 'border-slate-200 bg-slate-50 text-slate-600'">
        <span class="font-medium">{{ L("最近告警：", "Last alert: ") }}</span>{{ schedulerStatus.last_alert_message }}
        <span v-if="schedulerStatus.last_alert_at" class="ml-1 text-slate-400">· {{ formatTimestamp(schedulerStatus.last_alert_at) }}</span>
      </div>

      <template v-if="settings.schedulerEnabled">
        <SettingsCanaryProvidersCard :sections="sections" :settings="settings" />
        <SettingsCanaryPresetCard :settings="settings" />
        <SettingsCanaryTriggerRulesCard :settings="settings" @scheduler-daily-times-blur="$emit('scheduler-daily-times-blur')" />
        <SettingsCanaryRuntimeCard :format-timestamp="formatTimestamp" :running-level="runningLevel" :scheduler-status="schedulerStatus" :settings="settings" @run-scheduler-level="$emit('run-scheduler-level', $event)" />
        <SettingsCanaryAdvancedCard :settings="settings" />
      </template>
    </div>
  </details>
</template>
