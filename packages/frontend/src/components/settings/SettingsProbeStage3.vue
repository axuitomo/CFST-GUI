<script setup vapor lang="ts">
import { computed } from "vue";
import IconPhCaretDown from "~icons/ph/caret-down";
import type { AppInfo } from "../../lib/bridge";
import { parseClampedInt, parseNonNegativeInt, PROBE_STAGE3_CONCURRENCY_MAX, PROBE_STAGE3_CONCURRENCY_MIN } from "../../lib/config/probeFieldLimits";
import type { SettingsForm } from "../../lib/config/settingsForm";
import { readNumberInput } from "../../lib/app/valueCoerce";
import { L } from "../../lib/i18n";
import Stage3SpeedAxis from "./Stage3SpeedAxis.vue";
import Stage3WindowAxis from "./Stage3WindowAxis.vue";
import VisualGuidesPrompt from "./VisualGuidesPrompt.vue";
import UiSegmented, { type UiSegmentedOption } from "../ui/UiSegmented.vue";
import UiInput from "../ui/UiInput.vue";

const speedMetricOptions = computed<UiSegmentedOption[]>(() => [
  { value: "average", label: L("平均速率", "Average") },
  { value: "max", label: L("最高速率", "Peak") },
]);

const props = defineProps<{
  appInfo: AppInfo;
  settings: SettingsForm;
}>();

function onStage3SuccessLimitInput(event: Event) {
  const next = parseNonNegativeInt((event.currentTarget as HTMLInputElement).value);
  if (next !== null) props.settings.probeDownloadSuccessLimit = next;
}

function onStage3ConcurrencyInput(event: Event) {
  const next = parseClampedInt((event.currentTarget as HTMLInputElement).value, PROBE_STAGE3_CONCURRENCY_MIN, PROBE_STAGE3_CONCURRENCY_MAX);
  if (next !== null) props.settings.probeConcurrencyStage3 = next;
}

function onStage3BufferBlur(event: Event) {
  const clamped = parseClampedInt(String(props.settings.probeDownloadBufferKB), 64, 4096) ?? 64;
  props.settings.probeDownloadBufferKB = clamped;
  const target = event.currentTarget as HTMLInputElement | null;
  if (target && target.value !== String(clamped)) target.value = String(clamped);
}

function onStage3SampleIntervalBlur(event: Event) {
  const clamped = Math.max(1, Math.round(Number.isFinite(props.settings.probeDownloadSpeedSampleIntervalMs) ? props.settings.probeDownloadSpeedSampleIntervalMs : 1));
  props.settings.probeDownloadSpeedSampleIntervalMs = clamped;
  const target = event.currentTarget as HTMLInputElement | null;
  if (target && target.value !== String(clamped)) target.value = String(clamped);
}

function onStage3PrintNumInput(event: Event) {
  const next = parseNonNegativeInt((event.currentTarget as HTMLInputElement).value);
  if (next !== null) props.settings.probePrintNum = next;
}

const isAndroidApp = computed(() => props.appInfo.platform === "android");
const isIOSApp = computed(() => props.appInfo.platform === "ios");
const isLinuxArmHost = computed(() => {
  const platform = props.appInfo.platform.trim().toLowerCase();
  return platform.startsWith("linux/") && (platform.includes("arm64") || platform.endsWith("/arm") || platform.includes("/arm/"));
});

const downloadProtocolHint = computed(() => {
  if (isAndroidApp.value) {
    return L("Android 上 Auto 会回退到 TCP（HTTP/1.1 或 HTTP/2），避免蜂窝网或禁 UDP 网络上的 H3 超时。仍可手动选择 H3。", "On Android, Auto falls back to TCP (HTTP/1.1 or HTTP/2) to avoid H3 timeouts on cellular networks. H3 remains selectable manually.");
  }
  if (isIOSApp.value) {
    return L("iOS 上如遇蜂窝网络或受限 UDP 环境导致 H3 超时，可手动切换为 H2 或 H1.1。", "On iOS, switch to H2 or H1.1 if cellular or restricted UDP causes H3 timeouts.");
  }
  if (isLinuxArmHost.value) {
    return L("当前 Linux ARM 主机上 Auto 会回退到 TCP，降低 H3/UDP 异常；Windows、macOS 和 Linux amd64 仍会先尝试 H3。", "On Linux ARM, Auto falls back to TCP to reduce H3/UDP errors; Windows, macOS, and Linux amd64 try H3 first.");
  }
  return L("Auto 默认先尝试 HTTP/3，失败后回退 TCP 上的 HTTP/1.1/2。Linux ARM 与 Android 上 Auto 会直接使用 TCP。", "Auto tries HTTP/3 first and falls back to HTTP/1.1/2 over TCP (Linux ARM and Android start on TCP).");
});

const stage3Summary = computed(() => {
  const primary = Number.isFinite(props.settings.minDownloadMBs) && props.settings.minDownloadMBs > 0 ? props.settings.minDownloadMBs : 0;
  const fallback = Number.isFinite(props.settings.fallbackMinDownloadMBs) && props.settings.fallbackMinDownloadMBs > 0 ? props.settings.fallbackMinDownloadMBs : 0;
  const targetIPs = props.settings.probeDownloadSuccessLimit > 0 ? String(props.settings.probeDownloadSuccessLimit) : L("不限", "Unlimited");
  const displayCount = props.settings.probePrintNum > 0 ? String(props.settings.probePrintNum) : L("不限", "All");
  const primarySpeed = primary > 0 ? L("≥ {speed} MB/s", ">= {speed} MB/s", { speed: primary }) : L("不限", "Unlimited");
  const fallbackActive = primary > 0 && props.settings.probeDownloadSuccessLimit > 0 && fallback > 0 && fallback < primary;
  const secondarySpeed = fallback <= 0 ? L("关闭", "Off") : fallbackActive ? L("≥ {speed} MB/s", ">= {speed} MB/s", { speed: fallback }) : L("{speed} MB/s（未生效）", "{speed} MB/s (inactive)", { speed: fallback });
  return L("并发 {threads} · {seconds}s/IP · {metric} · 目标 IP {target} · 展示数量 {count} · 第一速率 {primary} · 第二速率 {secondary}", "Threads {threads} · {seconds}s/IP · {metric} · Target IPs {target} · Display {count} · Primary {primary} · Secondary {secondary}", {
    count: displayCount,
    metric: props.settings.probeDownloadSpeedMetric === "max" ? L("最高速率", "Peak") : L("平均速率", "Average"),
    primary: primarySpeed,
    secondary: secondarySpeed,
    seconds: props.settings.probeDownloadTimeSeconds,
    target: targetIPs,
    threads: props.settings.probeConcurrencyStage3,
  });
});
</script>

<template>
  <details class="probe-stage border-b border-line last:border-b-0">
    <summary class="settings-summary flex cursor-pointer items-center justify-between gap-3 bg-surface-soft px-4 py-2.5 transition hover:bg-surface-hover sm:px-5 sm:py-3 lg:px-5 lg:py-2.5">
      <span class="min-w-0">
        <span class="block text-sm font-semibold text-ink">{{ L("第三阶段 · 文件测速与结果", "Stage 3 · File Speedtest & Results") }}</span>
        <span v-if="settings.probeStrategy === 'fast'" class="mt-0.5 block text-xs text-ink-muted">{{ L("极速模式已跳过", "Skipped in Fast Mode") }}</span>
        <span v-else class="mt-0.5 block truncate text-xs text-ink-muted">{{ stage3Summary }}</span>
      </span>
      <IconPhCaretDown class="probe-stage-caret shrink-0 text-ink-faint" width="16" height="16" aria-hidden="true" />
    </summary>
    <div v-if="settings.probeStrategy === 'full'" class="space-y-4 border-t border-line-subtle p-3 sm:p-4 lg:p-4">
      <div class="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
        <div class="min-w-0">
          <span class="ui-label">{{ L("下载速率依据", "Speed Metric") }}</span>
          <UiSegmented :model-value="settings.probeDownloadSpeedMetric" :options="speedMetricOptions" :aria-label="L('下载速率依据', 'Speed Metric')" @update:model-value="settings.probeDownloadSpeedMetric = $event === 'max' ? 'max' : 'average'" />
        </div>

        <div class="min-w-0">
          <span class="ui-label"
            >{{ L("下载 HTTP 协议", "Download HTTP Protocol") }}
            <details class="probe-hint">
              <summary :aria-label="L('下载协议说明', 'Download protocol info')">?</summary>
              <p>{{ downloadProtocolHint }}</p>
            </details></span
          >
          <select v-model="settings.probeDownloadHTTPProtocol" class="ui-field">
            <option value="auto">Auto</option>
            <option value="h1">H1.1</option>
            <option value="h2">H2</option>
            <option value="h3">H3</option>
          </select>
        </div>

        <div class="min-w-0">
          <span class="ui-label"
            >{{ L("输入上限", "Input Limit") }}
            <details class="probe-hint">
              <summary :aria-label="L('输入上限说明', 'Input limit info')">?</summary>
              <p>{{ L("按 TCP RTT 升序选取进入文件测速的 IP 数。", "Number of lowest-RTT IPs entering download speedtest.") }}</p>
            </details></span
          >
          <input :value="settings.probeStageLimitStage3" min="1" type="number" class="ui-field" @input="settings.probeStageLimitStage3 = readNumberInput($event, settings.probeStageLimitStage3)" />
        </div>
      </div>

      <div class="grid gap-4 border-t border-line-subtle pt-4 md:grid-cols-2 xl:grid-cols-4">
        <div class="min-w-0">
          <span class="ui-label"
            >{{ L("并发测速 IP 数", "Concurrent IPs") }}
            <details class="probe-hint">
              <summary :aria-label="L('并发测速说明', 'Concurrency info')">?</summary>
              <p>{{ L("默认 1 让每个 IP 独占带宽；调大能缩短大列表总耗时，但并发下载会互相抢带宽，测得的速度偏低。", "Default 1 gives each IP full bandwidth; higher concurrency splits bandwidth.") }}</p>
            </details></span
          >
          <input :value="settings.probeConcurrencyStage3" :min="PROBE_STAGE3_CONCURRENCY_MIN" :max="PROBE_STAGE3_CONCURRENCY_MAX" type="number" class="ui-field" @input="onStage3ConcurrencyInput" />
        </div>

        <label class="min-w-0">
          <span class="ui-label">{{ L("单 IP GET 分片并发", "Per-IP GET Streams") }}</span>
          <input :value="settings.probeDownloadGetConcurrency" min="1" max="32" type="number" class="ui-field" @input="settings.probeDownloadGetConcurrency = readNumberInput($event, settings.probeDownloadGetConcurrency)" />
        </label>

        <label class="min-w-0">
          <span class="ui-label">{{ L("下载缓冲", "Download Buffer") }}</span>
          <UiInput :model-value="settings.probeDownloadBufferKB" min="64" max="4096" step="64" type="number" unit="KiB" @input="settings.probeDownloadBufferKB = readNumberInput($event, settings.probeDownloadBufferKB)" @blur="onStage3BufferBlur" />
        </label>

        <label class="min-w-0">
          <span class="ui-label">{{ L("下载测速刷新间隔", "Speed Sample Interval") }}</span>
          <UiInput :model-value="settings.probeDownloadSpeedSampleIntervalMs" min="1" step="100" type="number" unit="ms" @input="settings.probeDownloadSpeedSampleIntervalMs = readNumberInput($event, settings.probeDownloadSpeedSampleIntervalMs)" @blur="onStage3SampleIntervalBlur" />
        </label>
      </div>

      <div class="border-t border-line-subtle pt-4">
        <Stage3WindowAxis :warmup-seconds="settings.probeDownloadWarmupSeconds" :measure-seconds="settings.probeDownloadTimeSeconds" @update:warmup-seconds="settings.probeDownloadWarmupSeconds = $event" @update:measure-seconds="settings.probeDownloadTimeSeconds = $event" />
      </div>

      <div class="grid gap-4 border-t border-line-subtle pt-4 md:grid-cols-2">
        <div class="min-w-0">
          <span class="ui-label">{{ L("达到成功 IP 数后停止", "Stop After Successes") }}</span>
          <UiInput :model-value="settings.probeDownloadSuccessLimit" min="0" type="number" :unit="settings.probeDownloadSuccessLimit === 0 ? L('不限制', 'Unlimited') : ''" @input="onStage3SuccessLimitInput" />
          <p class="mt-1 text-xs text-ink-faint">{{ L("可小于推送平台目标数量，达到上限或测完后仍会正常自动推送（数量不足目标时通知标为「半成功」）。", "May be smaller than DNS Top N; auto-push still runs and reports Partial Success if fewer results exist.") }}</p>
        </div>

        <div class="min-w-0">
          <span class="ui-label">{{ L("结果展示数量", "Displayed Results") }}</span>
          <UiInput :model-value="settings.probePrintNum" min="0" type="number" :unit="settings.probePrintNum === 0 ? L('不限制', 'Unlimited') : ''" @input="onStage3PrintNumInput" />
        </div>
      </div>

      <div class="space-y-3 border-t border-line-subtle pt-4">
        <VisualGuidesPrompt />
        <Stage3SpeedAxis :primary-mbs="settings.minDownloadMBs" :fallback-mbs="settings.fallbackMinDownloadMBs" :success-limit="settings.probeDownloadSuccessLimit" @update:primary-mbs="settings.minDownloadMBs = $event" @update:fallback-mbs="settings.fallbackMinDownloadMBs = $event" />
      </div>
    </div>
    <p v-else class="border-t border-line-subtle px-4 py-3 text-xs text-ink-muted sm:px-5 lg:px-4">{{ L("极速模式不执行文件测速；切到完整模式后可配置文件测速与结果参数。", "File speedtest is skipped in Fast Mode; switch to Full Mode to configure speedtest and result parameters.") }}</p>
  </details>
</template>
