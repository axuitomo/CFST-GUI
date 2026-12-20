<script setup vapor lang="ts">
import { computed } from "vue";
import { PhCaretDown, PhGauge } from "@phosphor-icons/vue";
import type { AppInfo } from "../../lib/bridge";
import type { SettingsForm } from "../../lib/config/settingsForm";
import { currentLocale, L } from "../../lib/i18n";
import type { SettingsSectionController } from "./types";
import SettingsProbeDownloadURLs from "./SettingsProbeDownloadURLs.vue";
import SettingsProbeStage2 from "./SettingsProbeStage2.vue";
import SettingsProbeStage3 from "./SettingsProbeStage3.vue";

const props = defineProps<{
  appInfo: AppInfo;
  sections: SettingsSectionController;
  settings: SettingsForm;
}>();

const PROBE_CONCURRENCY_PRESETS = [128, 200, 384] as const;

const isAndroidApp = computed(() => props.appInfo.platform === "android");
const strategyDescription = computed(() =>
  props.settings.probeStrategy === "full" ? L("按 IP池、TCP、追踪、文件测速四阶段执行，所有追踪通过 IP 都会串行进入文件测速。", "Runs all 4 stages: IP pool, TCP, Trace, and File Speedtest.") : L("按 IP池、TCP、追踪三阶段执行，跳过文件测速。", "Runs 3 stages: IP pool, TCP, and Trace, skipping file download."),
);
const probeConcurrencyHint = computed(() => {
  const platform = props.appInfo.platform.trim().toLowerCase();
  if (platform === "android") {
    return L("Android 推荐 32-128；Wi-Fi 可从 64 开始，蜂窝网络或省电模式建议 16-64。并发过高会增加 NAT、TIME_WAIT 和连接超时。", "Android: 32-128 recommended (64 on Wi-Fi, 16-64 on cellular/power-saver).");
  }
  if (platform === "ios") {
    return L("iOS 推荐 32-96；Wi-Fi 可从 64 开始，蜂窝网络或低电量模式建议 16-48。并发过高会触发系统连接限制或超时。", "iOS: 32-96 recommended (64 on Wi-Fi, 16-48 on cellular/low-power).");
  }
  if (platform.startsWith("windows/")) {
    return L("Windows 推荐 128-384；杀毒软件、VPN 或家庭路由器负载较高时建议从 128 开始。", "Windows: 128-384 recommended (start at 128 behind AV/VPN/home routers).");
  }
  if (platform.startsWith("darwin/")) {
    return L("macOS 推荐 96-256；电池模式或 Wi-Fi 环境建议从 128 开始。", "macOS: 96-256 recommended (start at 128 on battery/Wi-Fi).");
  }
  if (platform.startsWith("linux/")) {
    return L("Linux 推荐 128-768；桌面或软路由建议从 200 开始，服务器需同时观察 fd、conntrack 和 SoftIRQ。", "Linux: 128-768 recommended (start at 200 on desktop/router).");
  }
  return L("跨平台建议：Windows 128-384，Linux 128-768，macOS 96-256，Android 32-128，iOS 32-96。优先从较低值开始。", "Recommended: Windows 128-384, Linux 128-768, macOS 96-256, Android 32-128, iOS 32-96.");
});

// 丢包率在配置里是 0~1 小数，界面按整数百分比展示，转换只发生在这一层。
const probeLossPercent = computed({
  get: () => Math.round(props.settings.maxLossRate * 100),
  set: (percent: number) => {
    const value = Number.isFinite(percent) ? Math.min(100, Math.max(0, Math.round(percent))) : 0;
    props.settings.maxLossRate = value / 100;
  },
});

const probeLatencyRangeInvalid = computed(() => {
  const { minDelayMs, maxTcpLatencyMs } = props.settings;
  return maxTcpLatencyMs != null && maxTcpLatencyMs > 0 && minDelayMs >= maxTcpLatencyMs;
});

const probeStage1TimeoutShort = computed(() => {
  const { probeTimeoutStage1Ms, maxTcpLatencyMs } = props.settings;
  return maxTcpLatencyMs != null && maxTcpLatencyMs > 0 && probeTimeoutStage1Ms < maxTcpLatencyMs;
});

function syncProbeStage1Timeout() {
  const ceiling = props.settings.maxTcpLatencyMs ?? 0;
  if (ceiling > 0) props.settings.probeTimeoutStage1Ms = ceiling + 100;
}

const probeMcisAutoBudget = computed(() => props.settings.probeSourcePoolLimit * 3);
const probeMcisAutoConcurrency = computed(() => props.settings.probeConcurrencyStage1);
const formatProbeNumber = (value: number) => value.toLocaleString(currentLocale.value);

function setProbeMcisBudgetAuto() {
  props.settings.probeMCISBudget = 0;
}
function setProbeMcisBudgetManual() {
  if (props.settings.probeMCISBudget <= 0) props.settings.probeMCISBudget = probeMcisAutoBudget.value;
}
function setProbeMcisConcurrencyAuto() {
  props.settings.probeMCISConcurrency = 0;
}
function setProbeMcisConcurrencyManual() {
  if (props.settings.probeMCISConcurrency <= 0) props.settings.probeMCISConcurrency = probeMcisAutoConcurrency.value;
}

const probeMcisSummary = computed(() => {
  const budget = props.settings.probeMCISBudget > 0 ? L("手动({value})", "Manual ({value})", { value: props.settings.probeMCISBudget }) : L("自动", "Auto");
  const concurrency = props.settings.probeMCISConcurrency > 0 ? L("手动({value})", "Manual ({value})", { value: props.settings.probeMCISConcurrency }) : L("自动", "Auto");
  return L("预算 {budget} · 并发 {concurrency}", "Budget {budget} · Threads {concurrency}", { budget, concurrency });
});
</script>

<template>
  <details :open="sections.isOpen('probe')" class="border-b border-slate-200 last:border-b-0" @toggle="sections.syncOpen('probe', $event)">
    <summary class="settings-summary flex cursor-pointer items-center justify-between gap-3 bg-slate-50/70 px-4 py-2.5 transition hover:bg-slate-100/70 sm:px-5 sm:py-3 lg:px-5 lg:py-2.5">
      <h3 class="flex min-w-0 items-center text-sm font-semibold text-slate-800 sm:text-lg">
        <PhGauge class="mr-2 shrink-0 text-primary" size="20" weight="fill" />
        {{ L("探测策略", "Probe Strategy") }}
      </h3>
      <div class="flex shrink-0 items-center gap-3">
        <span class="ui-pill ui-pill-subtle">{{ settings.probeStrategy === "full" ? L("完整模式", "Full Mode") : L("极速模式", "Fast Mode") }}</span>
        <PhCaretDown class="text-slate-400 transition" :class="sections.isOpen('probe') ? 'rotate-180' : ''" size="18" />
      </div>
    </summary>
    <div v-if="sections.isMounted('probe')" class="space-y-4 border-t border-slate-100 p-3 sm:p-4 lg:p-4">
      <section class="space-y-3">
        <span class="ui-label">{{ L("策略预设", "Strategy Preset") }}</span>
        <div class="inline-flex max-w-full flex-wrap rounded-full border border-slate-200 bg-slate-100 p-1">
          <button type="button" class="rounded-full px-4 py-2 text-sm font-semibold transition lg:px-3 lg:py-1.5 lg:text-xs" :class="settings.probeStrategy === 'fast' ? 'bg-white text-slate-900 shadow-sm' : 'text-slate-500 hover:text-slate-700'" @click="settings.probeStrategy = 'fast'">
            {{ L("极速模式", "Fast") }}
          </button>
          <button type="button" class="rounded-full px-4 py-2 text-sm font-semibold transition lg:px-3 lg:py-1.5 lg:text-xs" :class="settings.probeStrategy === 'full' ? 'bg-white text-slate-900 shadow-sm' : 'text-slate-500 hover:text-slate-700'" @click="settings.probeStrategy = 'full'">
            {{ L("完整模式", "Full") }}
          </button>
        </div>
        <p class="text-sm text-slate-500">{{ strategyDescription }}</p>
      </section>

      <SettingsProbeDownloadURLs :is-android-app="isAndroidApp" :settings="settings" />

      <div class="overflow-hidden rounded-2xl border border-slate-200 bg-white">
        <details class="probe-stage border-b border-slate-200 last:border-b-0">
          <summary class="settings-summary flex cursor-pointer items-center justify-between gap-3 bg-slate-50/70 px-4 py-2.5 transition hover:bg-slate-100/70 sm:px-5 sm:py-3 lg:px-5 lg:py-2.5">
            <span class="min-w-0">
              <span class="block text-sm font-semibold text-slate-800">{{ L("MICS 抽样 · 仅 MICS 来源", "MICS Sampling · MICS Sources Only") }}</span>
              <span class="mt-0.5 block truncate text-xs text-slate-500">{{ probeMcisSummary }}</span>
            </span>
            <PhCaretDown class="probe-stage-caret shrink-0 text-slate-400" size="16" />
          </summary>
          <div class="space-y-4 border-t border-slate-100 p-3 sm:p-4 lg:p-4">
            <p class="text-xs text-slate-500">
              {{ L("输入源的 IP 模式仍在「输入源」页按来源选择。复用抽样得到的延迟与 COLO、跳过重复 TCP 测速；所有 MICS 来源共享下面的资源上限。", "Per-source IP mode is selected on the Sources page. Reuses sampled latency and COLO to skip duplicate TCP probes across MICS sources.") }}
            </p>
            <div class="grid gap-4 md:grid-cols-2">
              <div class="min-w-0">
                <span class="ui-label">{{ L("抽样预算", "Sampling Budget") }}</span>
                <div class="flex flex-wrap items-center gap-2.5">
                  <div class="inline-flex shrink-0 rounded-full border border-slate-200 bg-slate-100 p-1">
                    <button type="button" class="rounded-full px-3 py-1.5 text-xs font-semibold transition" :class="settings.probeMCISBudget === 0 ? 'bg-white text-emerald-700 shadow-sm' : 'text-slate-500 hover:text-slate-700'" @click="setProbeMcisBudgetAuto">{{ L("自动", "Auto") }}</button>
                    <button type="button" class="rounded-full px-3 py-1.5 text-xs font-semibold transition" :class="settings.probeMCISBudget > 0 ? 'bg-white text-amber-700 shadow-sm' : 'text-slate-500 hover:text-slate-700'" @click="setProbeMcisBudgetManual">{{ L("手动", "Manual") }}</button>
                  </div>
                  <p v-show="settings.probeMCISBudget === 0" class="ui-field min-w-40 flex-1 bg-slate-50 text-slate-600">{{ L("自动计算：{count}", "Auto: {count}", { count: formatProbeNumber(probeMcisAutoBudget) }) }}</p>
                  <input v-show="settings.probeMCISBudget > 0" v-model.number="settings.probeMCISBudget" min="1" type="number" class="ui-field min-w-40 flex-1" />
                </div>
                <p class="mt-2 text-xs text-slate-500">{{ L("自动：第一阶段候选池上限 ×3（当前 {limit}）；手动值不设固定上限，候选空间不足时自动收敛。", "Auto: 3x Stage 1 pool limit (currently {limit}). Manual values have no fixed cap.", { limit: formatProbeNumber(settings.probeSourcePoolLimit) }) }}</p>
              </div>
              <div class="min-w-0">
                <span class="ui-label">{{ L("抽样并发线程", "Sampling Threads") }}</span>
                <div class="flex flex-wrap items-center gap-2.5">
                  <div class="inline-flex shrink-0 rounded-full border border-slate-200 bg-slate-100 p-1">
                    <button type="button" class="rounded-full px-3 py-1.5 text-xs font-semibold transition" :class="settings.probeMCISConcurrency === 0 ? 'bg-white text-emerald-700 shadow-sm' : 'text-slate-500 hover:text-slate-700'" @click="setProbeMcisConcurrencyAuto">{{ L("自动", "Auto") }}</button>
                    <button type="button" class="rounded-full px-3 py-1.5 text-xs font-semibold transition" :class="settings.probeMCISConcurrency > 0 ? 'bg-white text-amber-700 shadow-sm' : 'text-slate-500 hover:text-slate-700'" @click="setProbeMcisConcurrencyManual">{{ L("手动", "Manual") }}</button>
                  </div>
                  <p v-show="settings.probeMCISConcurrency === 0" class="ui-field min-w-40 flex-1 bg-slate-50 text-slate-600">{{ L("自动同步：{count} 线程", "Auto: {count} threads", { count: probeMcisAutoConcurrency }) }}</p>
                  <input v-show="settings.probeMCISConcurrency > 0" v-model.number="settings.probeMCISConcurrency" min="1" type="number" class="ui-field min-w-40 flex-1" />
                </div>
                <p class="mt-2 text-xs text-slate-500">{{ L("自动：与第一阶段的 TCP 并发线程数同步；手动设置不受影响。", "Auto: syncs with Stage 1 TCP threads; manual values remain fixed.") }}</p>
              </div>
            </div>
          </div>
        </details>

        <details class="probe-stage border-b border-slate-200 last:border-b-0">
          <summary class="settings-summary flex cursor-pointer items-center justify-between gap-3 bg-slate-50/70 px-4 py-2.5 transition hover:bg-slate-100/70 sm:px-5 sm:py-3 lg:px-5 lg:py-2.5">
            <span class="min-w-0">
              <span class="block text-sm font-semibold text-slate-800">{{ L("第一阶段 · TCP 筛选", "Stage 1 · TCP Filter") }}</span>
              <span class="mt-0.5 block truncate text-xs text-slate-500">{{
                L("端口 {port} · 并发 {threads} · 延迟 {min}–{max} ms · 抖动 ≤ {jitter} ms · 丢包 ≤ {loss}%", "Port {port} · Threads {threads} · Latency {min}-{max} ms · Jitter <= {jitter} ms · Loss <= {loss}%", {
                  jitter: settings.probeTcpJitterThresholdMs,
                  loss: probeLossPercent,
                  max: settings.maxTcpLatencyMs || "∞",
                  min: settings.minDelayMs,
                  port: settings.probeTcpPort,
                  threads: settings.probeConcurrencyStage1,
                })
              }}</span>
            </span>
            <PhCaretDown class="probe-stage-caret shrink-0 text-slate-400" size="16" />
          </summary>
          <div class="grid gap-4 border-t border-slate-100 p-3 sm:p-4 md:grid-cols-2 xl:grid-cols-3 lg:p-4">
            <label>
              <span class="ui-label">{{ settings.probePortPolicy === "source_override_global" ? L("回退测速端口", "Fallback Port") : L("测速端口", "Probe Port") }}</span>
              <input v-model.number="settings.probeTcpPort" min="1" max="65535" type="number" class="ui-field" />
            </label>

            <div>
              <span class="ui-label">{{ L("端口策略", "Port Policy") }}</span>
              <div class="inline-flex max-w-full flex-wrap rounded-full border border-slate-200 bg-slate-100 p-1">
                <button type="button" class="rounded-full px-4 py-2 text-sm font-semibold transition lg:px-3 lg:py-1.5 lg:text-xs" :class="settings.probePortPolicy === 'fixed_global' ? 'bg-white text-slate-900 shadow-sm' : 'text-slate-500 hover:text-slate-700'" @click="settings.probePortPolicy = 'fixed_global'">
                  {{ L("固定测速端口", "Fixed Port") }}
                </button>
                <button
                  type="button"
                  class="rounded-full px-4 py-2 text-sm font-semibold transition lg:px-3 lg:py-1.5 lg:text-xs"
                  :class="settings.probePortPolicy === 'source_override_global' ? 'bg-white text-slate-900 shadow-sm' : 'text-slate-500 hover:text-slate-700'"
                  @click="settings.probePortPolicy = 'source_override_global'"
                >
                  {{ L("输入源端口优先", "Source Port First") }}
                </button>
              </div>
              <p class="mt-2 text-xs text-slate-500">{{ L("输入源声明端口时优先使用，否则回退到固定端口。", "Uses source-declared ports when present, otherwise falls back to the fixed port.") }}</p>
            </div>

            <div>
              <span class="ui-label"
                >{{ L("TCP 发包策略", "TCP Ping Strategy") }}
                <details class="probe-hint">
                  <summary :aria-label="L('发包策略说明', 'Ping strategy info')">?</summary>
                  <p>
                    {{
                      L("共发 {sent} 包：先丢弃 1 个首包，再用剩余 {effective} 个有效样本计算平均延迟和丢包率；次数越多越稳，单 IP 耗时越长。", "Sends {sent} pings: drops 1 warmup ping, then uses the remaining {effective} valid samples for average latency and loss. More pings increase accuracy and total duration.", {
                        sent: settings.probePingTimes + 1,
                        effective: settings.probePingTimes,
                      })
                    }}
                  </p>
                </details></span
              >
              <input v-model.number="settings.probePingTimes" min="2" type="number" class="ui-field" />
              <p class="mt-1 text-xs text-slate-500">{{ L("共发 {sent} 包 / {effective} 个有效样本（丢弃首包）", "{sent} pings sent / {effective} valid samples (first dropped)", { sent: settings.probePingTimes + 1, effective: settings.probePingTimes }) }}</p>
            </div>

            <div>
              <span class="ui-label"
                >{{ L("TCP 单次抖动阈值", "TCP Jitter Threshold") }}
                <details class="probe-hint">
                  <summary :aria-label="L('单次抖动阈值说明', 'Jitter threshold info')">?</summary>
                  <p>
                    {{
                      L(
                        "按单个成功样本相对平均延迟的偏差判定；任一成功样本偏差超过此值即淘汰该 IP，不进入追踪阶段。只用于单次样本判定，不参与整体汇总统计。",
                        "Measures each successful sample's deviation from the average latency; any sample above this threshold eliminates the IP before the trace stage. Not used for aggregate jitter statistics.",
                      )
                    }}
                  </p>
                </details></span
              >
              <span class="ui-input-unit">
                <input v-model.number="settings.probeTcpJitterThresholdMs" min="1" step="1" type="number" class="ui-field" />
                <span class="ui-input-unit-label">ms</span>
              </span>
            </div>

            <div class="md:col-span-2">
              <span class="ui-label"
                >{{ L("TCP 延迟区间", "TCP Latency Range") }}
                <details class="probe-hint">
                  <summary :aria-label="L('延迟区间说明', 'Latency range info')">?</summary>
                  <p>{{ L("下限剔除过近的可疑节点，上限淘汰高延迟；上限留空表示不限制。平均值只统计跳过后首包后的成功样本。", "Lower bound filters suspiciously low RTTs; upper bound drops slow nodes (leave blank for no limit).") }}</p>
                </details></span
              >
              <div class="flex flex-wrap items-center gap-2">
                <span class="ui-input-unit min-w-0 flex-1">
                  <input v-model.number="settings.minDelayMs" min="0" type="number" class="ui-field" :class="probeLatencyRangeInvalid ? 'border-rose-400' : ''" />
                  <span class="ui-input-unit-label">ms</span>
                </span>
                <span class="shrink-0 text-xs text-slate-400">—</span>
                <span class="ui-input-unit min-w-0 flex-1">
                  <input v-model.number="settings.maxTcpLatencyMs" min="1" :placeholder="L('不限', 'Unlimited')" type="number" class="ui-field" :class="probeLatencyRangeInvalid ? 'border-rose-400' : ''" />
                  <span class="ui-input-unit-label">ms</span>
                </span>
              </div>
              <p v-if="probeLatencyRangeInvalid" class="mt-1 text-xs text-rose-600">{{ L("下限必须小于上限，否则没有 IP 能通过。", "Minimum delay must be less than maximum latency.") }}</p>
            </div>

            <label>
              <span class="ui-label">{{ L("TCP 丢包率上限", "Max TCP Loss Rate") }}</span>
              <span class="ui-input-unit">
                <input v-model.number="probeLossPercent" max="100" min="0" step="1" type="number" class="ui-field" />
                <span class="ui-input-unit-label">%</span>
              </span>
            </label>

            <label>
              <span class="ui-label">{{ L("第一阶段 TCP 超时", "Stage 1 TCP Timeout") }}</span>
              <span class="ui-input-unit">
                <input v-model.number="settings.probeTimeoutStage1Ms" min="1" type="number" class="ui-field" />
                <span class="ui-input-unit-label">ms</span>
              </span>
            </label>

            <div>
              <span class="ui-label"
                >{{ L("候选池上限", "Source Pool Limit") }}
                <details class="probe-hint">
                  <summary :aria-label="L('候选池上限说明', 'Pool limit info')">?</summary>
                  <p>{{ L("单个输入源最多展开的候选 IP 数，超出会截断并在任务提示里说明。", "Max candidate IPs expanded per source; excess entries are truncated.") }}</p>
                </details></span
              >
              <input v-model.number="settings.probeSourcePoolLimit" min="1" max="1000000" type="number" class="ui-field" />
            </div>

            <div>
              <span class="ui-label"
                >{{ L("TCP 并发线程", "TCP Concurrency") }}
                <details class="probe-hint">
                  <summary :aria-label="L('TCP 并发线程说明', 'TCP concurrency info')">?</summary>
                  <p>{{ probeConcurrencyHint }}</p>
                </details></span
              >
              <div class="flex flex-wrap items-center gap-2">
                <input v-model.number="settings.probeConcurrencyStage1" min="1" max="1000" type="number" class="ui-field w-24" />
                <button v-for="preset in PROBE_CONCURRENCY_PRESETS" :key="preset" type="button" class="probe-chip" :class="settings.probeConcurrencyStage1 === preset ? 'probe-chip-active' : ''" @click="settings.probeConcurrencyStage1 = preset">
                  {{ preset }}
                </button>
              </div>
            </div>

            <div v-if="probeStage1TimeoutShort" class="flex flex-wrap items-center gap-3 rounded-lg border border-amber-200 bg-amber-50 px-3 py-2 text-xs text-amber-700 md:col-span-2 xl:col-span-3">
              <span class="min-w-0">{{ L("超时（{timeout} ms）小于延迟上限（{max} ms）：超过上限的 IP 要等满超时才被淘汰。", "Timeout ({timeout} ms) is lower than max latency ({max} ms): slower IPs wait for full timeout.", { max: settings.maxTcpLatencyMs ?? 0, timeout: settings.probeTimeoutStage1Ms }) }}</span>
              <button type="button" class="ui-button ui-button-ghost px-3 py-1 text-xs" @click="syncProbeStage1Timeout">{{ L("同步为上限 + 100 ms", "Sync to Max + 100 ms") }}</button>
            </div>
          </div>
        </details>

        <SettingsProbeStage2 :settings="settings" />
        <SettingsProbeStage3 :app-info="appInfo" :settings="settings" />
      </div>
    </div>
  </details>
</template>
