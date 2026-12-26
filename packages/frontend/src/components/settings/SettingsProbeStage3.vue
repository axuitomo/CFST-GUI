<script setup vapor lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from "vue";
import { PhCaretDown } from "@phosphor-icons/vue";
import type { AppInfo } from "../../lib/bridge";
import type { SettingsForm } from "../../lib/config/settingsForm";
import { L } from "../../lib/i18n";
import { registerAndroidSubLayer } from "../../composables/useAndroidBackHandler";

const props = defineProps<{
  appInfo: AppInfo;
  settings: SettingsForm;
}>();

const PROBE_SPEED_PRESETS = [5, 15, 50] as const;
const stageDetailsRef = ref<HTMLDetailsElement | null>(null);
const probeStage3TuningOpen = ref(false);
let unregisterBackSubLayer: (() => void) | null = null;
onMounted(() => {
  unregisterBackSubLayer = registerAndroidSubLayer("settings", () => {
    const stageDetails = stageDetailsRef.value;
    if (!probeStage3TuningOpen.value || !stageDetails?.open || stageDetails.parentElement?.closest("details:not([open])")) {
      return false;
    }
    probeStage3TuningOpen.value = false;
    return true;
  });
});
onBeforeUnmount(() => {
  unregisterBackSubLayer?.();
  unregisterBackSubLayer = null;
});
const probeMinSpeedMbps = computed(() => Math.round(props.settings.minDownloadMBs * 8));
const fallbackSpeedHint = computed(() => {
  const fallback = props.settings.fallbackMinDownloadMBs;
  const primary = props.settings.minDownloadMBs;
  const limit = props.settings.probeDownloadSuccessLimit;
  if (!(fallback > 0)) {
    return L("0 为关闭；仅保留不低于主门槛的 IP。", "0 disables backfill; only IPs meeting the primary threshold pass.");
  }
  if (!(limit > 0)) {
    return L("「达到成功 IP 数后停止」为 0（无限制）时不起效。", "Inactive while Stop After Successes is 0 (unlimited).");
  }
  if (fallback >= primary) {
    return L("须小于主门槛（{primary} MB/s）才会在常规测速生效；若 2 级巡检门槛更高，仍按 2 级实际门槛生效。", "Must be lower than the primary threshold ({primary} MB/s) for normal probes; still applies to Level 2 when its effective floor is higher.", { primary });
  }
  return L("不足 {limit} 个时从 [{fallback}, {primary}) MB/s 按速率补足；同样应用于 2/3 级自动运维（2 级上限取其实际生效门槛）。", "Backfills from [{fallback}, {primary}) MB/s when fewer than {limit} meet the primary floor; also applies to Level 2/3 automation (Level 2 uses its effective floor).", {
    fallback,
    limit,
    primary,
  });
});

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
</script>

<template>
  <details ref="stageDetailsRef" class="probe-stage border-b border-slate-200 last:border-b-0">
    <summary class="settings-summary flex cursor-pointer items-center justify-between gap-3 bg-slate-50/70 px-4 py-2.5 transition hover:bg-slate-100/70 sm:px-5 sm:py-3 lg:px-5 lg:py-2.5">
      <span class="min-w-0">
        <span class="block text-sm font-semibold text-slate-800">{{ L("第三阶段 · 文件测速与结果", "Stage 3 · File Speedtest & Results") }}</span>
        <span v-if="settings.probeStrategy === 'fast'" class="mt-0.5 block text-xs text-slate-500">{{ L("极速模式已跳过", "Skipped in Fast Mode") }}</span>
        <span v-else class="mt-0.5 block truncate text-xs text-slate-500">{{
          L("并发 {threads} · {seconds}s/IP · {metric} · 结果 {count}", "Threads {threads} · {seconds}s/IP · {metric} · Results {count}", {
            count: settings.probePrintNum || L("不限", "All"),
            metric: settings.probeDownloadSpeedMetric === "max" ? L("最高速率", "Peak") : L("平均速率", "Average"),
            seconds: settings.probeDownloadTimeSeconds,
            threads: settings.probeConcurrencyStage3,
          })
        }}</span>
      </span>
      <PhCaretDown class="probe-stage-caret shrink-0 text-slate-400" size="16" />
    </summary>
    <div v-if="settings.probeStrategy === 'full'" class="space-y-4 border-t border-slate-100 p-3 sm:p-4 lg:p-4">
      <section class="space-y-3">
        <p class="text-xs font-semibold text-slate-600">{{ L("核心目标", "Core Targets") }}</p>
        <div class="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
          <div>
            <span class="ui-label">{{ L("最低下载速度", "Minimum Download Speed") }}</span>
            <div class="flex flex-wrap items-center gap-2">
              <span class="ui-input-unit w-28">
                <input v-model.number="settings.minDownloadMBs" min="0" step="0.1" type="number" class="ui-field" />
                <span class="ui-input-unit-label">MB/s</span>
              </span>
              <span class="text-xs text-slate-500">≈ {{ probeMinSpeedMbps }} Mbps</span>
              <button v-for="preset in PROBE_SPEED_PRESETS" :key="preset" type="button" class="probe-chip" :class="settings.minDownloadMBs === preset ? 'probe-chip-active' : ''" @click="settings.minDownloadMBs = preset">
                {{ preset }}
              </button>
            </div>
            <p class="mt-1 text-xs text-slate-400">{{ L("低于该值的 IP 会提前结束测速，不再跑满整个测量窗口。", "IPs below this threshold stop early without waiting for the full window.") }}</p>
          </div>
          <div>
            <span class="ui-label">{{ L("第二速度阈值（补足下限）", "Second Speed Threshold (Backfill Floor)") }}</span>
            <span class="ui-input-unit w-32">
              <input v-model.number="settings.fallbackMinDownloadMBs" min="0" step="0.1" type="number" class="ui-field" :aria-label="L('第二速度阈值（MB/s）', 'Second speed threshold (MB/s)')" />
              <span class="ui-input-unit-label">MB/s</span>
            </span>
            <p class="mt-1 text-xs text-slate-400">{{ fallbackSpeedHint }}</p>
          </div>
          <div>
            <span class="ui-label">{{ L("达到成功 IP 数后停止", "Stop After Successes") }}</span>
            <span class="ui-input-unit">
              <input v-model.number="settings.probeDownloadSuccessLimit" min="0" type="number" class="ui-field" />
              <span v-if="settings.probeDownloadSuccessLimit === 0" class="ui-input-unit-label">{{ L("不限制", "Unlimited") }}</span>
            </span>
            <p class="mt-1 text-xs text-slate-400">{{ L("可小于推送平台目标数量，达到上限或测完后仍会正常自动推送（数量不足目标时通知标为「半成功」）。", "May be smaller than DNS Top N; auto-push still runs and reports Partial Success if fewer results exist.") }}</p>
          </div>
          <div>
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
          <div>
            <span class="ui-label">{{ L("下载速率依据", "Speed Metric") }}</span>
            <div class="inline-flex max-w-full flex-wrap rounded-full border border-slate-200 bg-slate-100 p-1">
              <button type="button" class="rounded-full px-4 py-2 text-sm font-semibold transition lg:px-3 lg:py-1.5 lg:text-xs" :class="settings.probeDownloadSpeedMetric === 'average' ? 'bg-white text-slate-900 shadow-sm' : 'text-slate-500 hover:text-slate-700'" @click="settings.probeDownloadSpeedMetric = 'average'">
                {{ L("平均速率", "Average") }}
              </button>
              <button type="button" class="rounded-full px-4 py-2 text-sm font-semibold transition lg:px-3 lg:py-1.5 lg:text-xs" :class="settings.probeDownloadSpeedMetric === 'max' ? 'bg-white text-slate-900 shadow-sm' : 'text-slate-500 hover:text-slate-700'" @click="settings.probeDownloadSpeedMetric = 'max'">
                {{ L("最高速率", "Peak") }}
              </button>
            </div>
          </div>
          <div>
            <span class="ui-label">{{ L("结果展示数量", "Displayed Results") }}</span>
            <span class="ui-input-unit">
              <input v-model.number="settings.probePrintNum" min="0" type="number" class="ui-field" />
              <span v-if="settings.probePrintNum === 0" class="ui-input-unit-label">{{ L("不限制", "Unlimited") }}</span>
            </span>
          </div>
          <div>
            <span class="ui-label"
              >{{ L("输入上限", "Input Limit") }}
              <details class="probe-hint">
                <summary :aria-label="L('输入上限说明', 'Input limit info')">?</summary>
                <p>{{ L("按 TCP RTT 升序选取进入文件测速的 IP 数。", "Number of lowest-RTT IPs entering download speedtest.") }}</p>
              </details></span
            >
            <input v-model.number="settings.probeStageLimitStage3" min="1" type="number" class="ui-field" />
          </div>
        </div>
      </section>

      <section class="space-y-3 border-t border-slate-100 pt-4">
        <button type="button" class="flex w-full items-center justify-between gap-3 rounded-xl border border-slate-200 bg-slate-50/70 px-3 py-2 text-left" @click="probeStage3TuningOpen = !probeStage3TuningOpen">
          <span class="text-xs font-semibold text-slate-600">{{ L("底层调优", "Advanced Tuning") }}</span>
          <span class="text-xs text-slate-500">{{ probeStage3TuningOpen ? L("收起", "Collapse") : L("展开 6 项", "Expand 6 items") }}</span>
        </button>
        <div v-show="probeStage3TuningOpen" class="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
          <div class="md:col-span-2">
            <span class="ui-label"
              >{{ L("单 IP 测量窗口", "Per-IP Window") }}
              <details class="probe-hint">
                <summary :aria-label="L('测量窗口说明', 'Window info')">?</summary>
                <p>{{ L("每个 IP 先跳过预热时间再开始计量；正式测速时间内遇到短文件结束或断流会自动续连，预热之后的窗口继续累加。", "Skips warmup duration before measuring; automatically reconnects within the measurement window if a file ends early.") }}</p>
              </details></span
            >
            <div class="flex flex-wrap items-center gap-2">
              <span class="text-xs text-slate-500">{{ L("预热", "Warmup") }}</span>
              <span class="ui-input-unit min-w-0 flex-1">
                <input v-model.number="settings.probeDownloadWarmupSeconds" min="0" type="number" class="ui-field" />
                <span class="ui-input-unit-label">{{ L("秒", "s") }}</span>
              </span>
              <span class="shrink-0 text-xs text-slate-400">→</span>
              <span class="text-xs text-slate-500">{{ L("正式测速", "Measure") }}</span>
              <span class="ui-input-unit min-w-0 flex-1">
                <input v-model.number="settings.probeDownloadTimeSeconds" min="1" type="number" class="ui-field" />
                <span class="ui-input-unit-label">{{ L("秒", "s") }}</span>
              </span>
            </div>
          </div>
          <div>
            <span class="ui-label"
              >{{ L("并发测速 IP 数", "Concurrent IPs") }}
              <details class="probe-hint">
                <summary :aria-label="L('并发测速说明', 'Concurrency info')">?</summary>
                <p>{{ L("默认 1 让每个 IP 独占带宽；调大能缩短大列表总耗时，但并发下载会互相抢带宽，测得的速度偏低。", "Default 1 gives each IP full bandwidth; higher concurrency splits bandwidth.") }}</p>
              </details></span
            >
            <input v-model.number="settings.probeConcurrencyStage3" min="1" max="16" type="number" class="ui-field" />
          </div>
          <label>
            <span class="ui-label">{{ L("单 IP GET 分片并发", "Per-IP GET Streams") }}</span>
            <input v-model.number="settings.probeDownloadGetConcurrency" min="1" max="32" type="number" class="ui-field" />
          </label>
          <label>
            <span class="ui-label">{{ L("下载缓冲", "Download Buffer") }}</span>
            <span class="ui-input-unit">
              <input v-model.number="settings.probeDownloadBufferKB" min="64" max="4096" step="64" type="number" class="ui-field" />
              <span class="ui-input-unit-label">KiB</span>
            </span>
          </label>
          <label>
            <span class="ui-label">{{ L("下载测速刷新间隔", "Speed Sample Interval") }}</span>
            <span class="ui-input-unit">
              <input v-model.number="settings.probeDownloadSpeedSampleIntervalMs" min="1" step="100" type="number" class="ui-field" />
              <span class="ui-input-unit-label">ms</span>
            </span>
          </label>
        </div>
      </section>
    </div>
    <p v-else class="border-t border-slate-100 px-4 py-3 text-xs text-slate-500 sm:px-5 lg:px-4">{{ L("极速模式不执行文件测速；切到完整模式后可配置核心目标与底层调优。", "File speedtest is skipped in Fast Mode; switch to Full Mode to configure speed targets and tuning.") }}</p>
  </details>
</template>
