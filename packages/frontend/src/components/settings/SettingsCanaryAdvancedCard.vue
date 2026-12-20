<script setup vapor lang="ts">
import { computed } from "vue";
import { PhCaretDown } from "@phosphor-icons/vue";
import type { SettingsForm } from "../../lib/config/settingsForm";
import { formatLocalTimeZoneLabel } from "../../lib/app/time";
import { L } from "../../lib/i18n";
import { clampMinInt, clampMinNumber } from "./canaryOpsHelpers";
import { isMaskedSecretValue } from "./types";

const props = defineProps<{
  settings: SettingsForm;
}>();

const timeZoneLabel = computed(() => formatLocalTimeZoneLabel());

const githubConfigured = computed(() => {
  const s = props.settings;
  const token = s.githubToken.trim();
  return Boolean(s.githubOwner.trim() && s.githubRepo.trim() && s.githubBranch.trim() && s.githubPathTemplate.trim() && token && !isMaskedSecretValue(token));
});

const level2EffectiveMinSpeed = computed(() => Math.max(props.settings.canaryLevel2MinDownloadMBs || 0, props.settings.minDownloadMBs || 0));
</script>

<template>
  <details class="probe-stage rounded-xl border border-slate-200 bg-slate-50/70">
    <summary class="flex cursor-pointer items-center justify-between gap-2 px-3 py-2.5 text-sm font-semibold text-slate-700 sm:px-4 sm:py-3">
      {{ L("高级保护与输出设置", "Advanced Protection & Output") }}
      <PhCaretDown class="probe-stage-caret shrink-0 text-slate-400" size="16" />
    </summary>
    <div class="grid gap-3 border-t border-slate-200 p-3 text-sm sm:p-4 md:grid-cols-2">
      <label class="min-w-0">
        <span class="ui-label">{{ L("连续异常几次后剔除", "Prune After Consecutive Failures") }}</span>
        <input v-model.number="settings.canaryLevel1FailThreshold" min="1" type="number" class="ui-field" @blur="settings.canaryLevel1FailThreshold = clampMinInt(settings.canaryLevel1FailThreshold, 1, 3)" />
        <p class="mt-1 text-xs text-slate-500">{{ L("默认 3 次，避免单次网络抖动误删记录。", "Default 3 to avoid pruning on transient glitches.") }}</p>
      </label>
      <label class="min-w-0">
        <span class="ui-label">{{ L("2 级最低下载速度（MB/s）", "Level 2 Min Download Speed (MB/s)") }}</span>
        <input v-model.number="settings.canaryLevel2MinDownloadMBs" min="0" step="0.5" type="number" class="ui-field" @blur="settings.canaryLevel2MinDownloadMBs = clampMinNumber(settings.canaryLevel2MinDownloadMBs, 0)" />
        <p class="mt-1 text-xs text-slate-500">{{ L("实际生效门槛 = max(此值, 全局测速门槛 {global} MB/s) = {effective} MB/s。", "Effective floor = max(this, global probe floor {global} MB/s) = {effective} MB/s.", { global: settings.minDownloadMBs, effective: level2EffectiveMinSpeed }) }}</p>
      </label>
      <label class="min-w-0">
        <span class="ui-label">{{ L("最低保留有效 IP 数", "Minimum Healthy IPs") }}</span>
        <input v-model.number="settings.canaryMinKeepIPs" min="1" type="number" class="ui-field" @blur="settings.canaryMinKeepIPs = clampMinInt(settings.canaryMinKeepIPs, 1, 1)" />
        <p class="mt-1 text-xs text-slate-500">{{ L("单域名有效 A/AAAA 数量低于此阈值时自动唤醒 3 级补货（默认 1）。", "Triggers Level 3 replenish when a domain's valid A/AAAA count drops below this threshold (default 1).") }}</p>
      </label>
      <label class="min-w-0">
        <span class="ui-label">{{ L("补货后冷静期（分钟）", "Cooldown After Replenish (min)") }}</span>
        <input v-model.number="settings.canaryCooldownMinutes" min="0" type="number" class="ui-field" @blur="settings.canaryCooldownMinutes = clampMinInt(settings.canaryCooldownMinutes, 0, 0)" />
        <p class="mt-1 text-xs text-slate-500">{{ L("补货完成或全量不合格后进入冷却期，防止反复唤醒死循环。", "Cooldown after replenish or zero-pass run to prevent rapid retry loops.") }}</p>
      </label>
      <label class="flex min-w-0 items-start gap-3 rounded-xl border border-slate-200 bg-white px-3 py-2.5 sm:px-4 sm:py-3 md:col-span-2">
        <input v-model="settings.schedulerSkipIfActive" type="checkbox" class="mt-1 h-4 w-4 shrink-0 rounded border-slate-300 text-primary focus:ring-primary" />
        <span class="min-w-0">
          <span class="block text-sm font-medium text-slate-700">{{ L("已有任务运行时自动跳过本次运维任务", "Skip if Another Task Is Running") }}</span>
          <span class="text-xs text-slate-500">{{ L("避免后台运维与手动测速争用同一套任务状态。", "Prevents background runs from colliding with manual probes.") }}</span>
        </span>
      </label>
      <label class="flex min-w-0 items-start gap-3 rounded-xl border border-slate-200 bg-white px-3 py-2.5 sm:px-4 sm:py-3 md:col-span-2">
        <input v-model="settings.canaryDisableLevel3DuringPeakHours" type="checkbox" class="mt-1 h-4 w-4 shrink-0 rounded border-slate-300 text-primary focus:ring-primary" />
        <span class="min-w-0">
          <span class="block text-sm font-medium text-slate-700">{{ L("晚高峰暂停 3 级补货", "Pause Level 3 During Peak Hours") }}</span>
          <span class="text-xs text-slate-500">{{ L("高峰期：每天 19:30 至次日 01:00（本地时间 {zone}）。开启后此时段仅保留 1·2 级巡检与剔除。", "Peak hours: 19:30 to 01:00 next day (local time {zone}). Only Level 1/2 checks and pruning run during this window.", { zone: timeZoneLabel }) }}</span>
        </span>
      </label>
      <label class="flex min-w-0 items-start gap-3 rounded-xl border border-slate-200 bg-white px-3 py-2.5 sm:px-4 sm:py-3">
        <input v-model="settings.schedulerAutoDnsPush" type="checkbox" class="mt-1 h-4 w-4 shrink-0 rounded border-slate-300 text-primary focus:ring-primary" />
        <span class="min-w-0">
          <span class="block text-sm font-medium text-slate-700">{{ L("测速成功后自动推送 DNS 记录", "Auto-Push DNS After Probe") }}</span>
          <span class="text-xs text-slate-500">{{ L("写入上方勾选的托管平台；取消勾选后仅手动推送与 1·2 级自动唤醒的补货会写 DNS。", "Writes to the selected managed providers; when unchecked, only manual pushes and Level 1/2 wake-up replenish write DNS.") }}</span>
        </span>
      </label>
      <label class="flex min-w-0 items-start gap-3 rounded-xl border border-slate-200 bg-white px-3 py-2.5 sm:px-4 sm:py-3" :class="{ 'opacity-60': !githubConfigured }">
        <input v-model="settings.schedulerAutoGithubExport" type="checkbox" class="mt-1 h-4 w-4 shrink-0 rounded border-slate-300 text-primary focus:ring-primary" :disabled="!githubConfigured" />
        <span class="min-w-0">
          <span class="block text-sm font-medium text-slate-700">{{ L("DNS 推送后自动导出 GitHub", "Auto-Export to GitHub After DNS") }}</span>
          <span class="text-xs text-slate-500">{{ githubConfigured ? L("失败仅记录状态，不影响已完成的 DNS 推送结果。", "Failures are logged without affecting completed DNS pushes.") : L("未配置 GitHub（Owner/Repo/Token），暂不可用。", "GitHub is not configured (Owner/Repo/Token); unavailable.") }}</span>
        </span>
      </label>
    </div>
  </details>
</template>
