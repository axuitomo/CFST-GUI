<script setup vapor lang="ts">
import { computed } from "vue";
import IconPhCaretDown from "~icons/ph/caret-down";
import IconPhGaugeFill from "~icons/ph/gauge-fill";
import type { AppInfo } from "../../lib/bridge";
import { maxLossRateToPercent, parseClampedInt, parseLossPercentToRate, PROBE_CONCURRENCY_STAGE1_PRESETS, PROBE_SOURCE_POOL_LIMIT_MAX, PROBE_SOURCE_POOL_LIMIT_MIN, PROBE_STAGE1_THREADS_MAX, PROBE_STAGE1_THREADS_MIN, PROBE_TCP_PORT_MAX, PROBE_TCP_PORT_MIN } from "../../lib/config/probeFieldLimits";
import type { SettingsForm } from "../../lib/config/settingsForm";
import { readNumberInput } from "../../lib/app/valueCoerce";
import { currentLocale, L } from "../../lib/i18n";
import type { SettingsSectionController } from "./types";
import SettingsProbeDownloadURLs from "./SettingsProbeDownloadURLs.vue";
import SettingsProbeStage2 from "./SettingsProbeStage2.vue";
import SettingsProbeStage3 from "./SettingsProbeStage3.vue";
import Stage1LatencyAxis from "./Stage1LatencyAxis.vue";
import UiSegmented, { type UiSegmentedOption } from "../ui/UiSegmented.vue";
import UiBadge from "../ui/UiBadge.vue";
import UiChip from "../ui/UiChip.vue";
import UiInput from "../ui/UiInput.vue";

const strategyOptions = computed<UiSegmentedOption[]>(() => [
  { value: "fast", label: L("极速模式", "Fast") },
  { value: "full", label: L("完整模式", "Full") },
]);

const autoManualOptions = computed<UiSegmentedOption[]>(() => [
  { value: "auto", label: L("自动", "Auto") },
  { value: "manual", label: L("手动", "Manual") },
]);

const portPolicyOptions = computed<UiSegmentedOption[]>(() => [
  { value: "fixed_global", label: L("固定测速端口", "Fixed Port") },
  { value: "source_override_global", label: L("输入源端口优先", "Source Port First") },
]);

const props = defineProps<{
  appInfo: AppInfo;
  sections: SettingsSectionController;
  settings: SettingsForm;
}>();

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

// 丢包率在配置里是 0~1 小数，界面按整数百分比展示，转换与抽屉共用同一套限幅/取整规则。
const probeLossPercent = computed(() => maxLossRateToPercent(props.settings.maxLossRate));

function onPoolLimitInput(event: Event) {
  const next = parseClampedInt((event.currentTarget as HTMLInputElement).value, PROBE_SOURCE_POOL_LIMIT_MIN, PROBE_SOURCE_POOL_LIMIT_MAX);
  if (next !== null) props.settings.probeSourcePoolLimit = next;
}

function onStage1PortInput(event: Event) {
  const next = parseClampedInt((event.currentTarget as HTMLInputElement).value, PROBE_TCP_PORT_MIN, PROBE_TCP_PORT_MAX);
  if (next !== null) props.settings.probeTcpPort = next;
}

function onStage1ThreadsInput(event: Event) {
  const next = parseClampedInt((event.currentTarget as HTMLInputElement).value, PROBE_STAGE1_THREADS_MIN, PROBE_STAGE1_THREADS_MAX);
  if (next !== null) props.settings.probeConcurrencyStage1 = next;
}

function onLossPercentInput(event: Event) {
  const next = parseLossPercentToRate((event.currentTarget as HTMLInputElement).value);
  if (next !== null) props.settings.maxLossRate = next;
}

function onTcpJitterBlur(event: Event) {
  const clamped = Math.max(1, Math.round(Number.isFinite(props.settings.probeTcpJitterThresholdMs) ? props.settings.probeTcpJitterThresholdMs : 1));
  props.settings.probeTcpJitterThresholdMs = clamped;
  const target = event.currentTarget as HTMLInputElement | null;
  if (target && target.value !== String(clamped)) target.value = String(clamped);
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
  <details id="settings-section-probe" :open="sections.isOpen('probe')" class="border-b border-line last:border-b-0" @toggle="sections.syncOpen('probe', $event)">
    <summary class="settings-summary flex cursor-pointer items-center justify-between gap-3 bg-surface-soft px-4 py-2.5 transition hover:bg-surface-hover sm:px-5 sm:py-3 lg:px-5 lg:py-2.5">
      <h3 class="flex min-w-0 items-center text-sm font-semibold text-ink sm:text-lg">
        <IconPhGaugeFill class="mr-2 shrink-0 text-primary" width="20" height="20" aria-hidden="true" />
        {{ L("探测策略", "Probe Strategy") }}
      </h3>
      <div class="flex shrink-0 items-center gap-3">
        <UiBadge tone="info">{{ settings.probeStrategy === "full" ? L("完整模式", "Full Mode") : L("极速模式", "Fast Mode") }}</UiBadge>
        <IconPhCaretDown class="text-ink-faint transition" :class="sections.isOpen('probe') ? 'rotate-180' : ''" width="18" height="18" aria-hidden="true" />
      </div>
    </summary>
    <div v-if="sections.isMounted('probe')" class="space-y-4 border-t border-line-subtle p-3 sm:p-4 lg:p-4">
      <section class="space-y-3">
        <span class="ui-label">{{ L("策略预设", "Strategy Preset") }}</span>
        <UiSegmented :model-value="settings.probeStrategy" :options="strategyOptions" :aria-label="L('策略预设', 'Strategy Preset')" @update:model-value="settings.probeStrategy = $event === 'full' ? 'full' : 'fast'" />
        <p class="text-sm text-ink-muted">{{ strategyDescription }}</p>
      </section>

      <SettingsProbeDownloadURLs :is-android-app="isAndroidApp" :settings="settings" />

      <div class="overflow-hidden rounded-card border border-line bg-surface">
        <details class="probe-stage border-b border-line last:border-b-0">
          <summary class="settings-summary flex cursor-pointer items-center justify-between gap-3 bg-surface-soft px-4 py-2.5 transition hover:bg-surface-hover sm:px-5 sm:py-3 lg:px-5 lg:py-2.5">
            <span class="min-w-0">
              <span class="block text-sm font-semibold text-ink">{{ L("MICS 抽样 · 仅 MICS 来源", "MCIS Sampling · MCIS Sources Only") }}</span>
              <span class="mt-0.5 block truncate text-xs text-ink-muted">{{ probeMcisSummary }}</span>
            </span>
            <IconPhCaretDown class="probe-stage-caret shrink-0 text-ink-faint" width="16" height="16" aria-hidden="true" />
          </summary>
          <div class="space-y-4 border-t border-line-subtle p-3 sm:p-4 lg:p-4">
            <p class="text-xs text-ink-muted">
              {{ L("输入源的 IP 模式在「输入源」页按输入组统一设置。复用抽样得到的延迟与 COLO、跳过重复 TCP 测速；所有 MICS 来源共享下面的资源上限。", "Source IP mode is unified at the source group level on the Sources page. Reuses sampled latency and COLO to skip duplicate TCP probes across MCIS sources.") }}
            </p>
            <div class="grid gap-4 md:grid-cols-2">
              <div class="min-w-0">
                <span class="ui-label">{{ L("抽样预算", "Sampling Budget") }}</span>
                <div class="flex flex-wrap items-center gap-2.5">
                  <UiSegmented :model-value="settings.probeMCISBudget === 0 ? 'auto' : 'manual'" :options="autoManualOptions" :aria-label="L('抽样预算', 'Sampling Budget')" size="sm" @update:model-value="$event === 'auto' ? setProbeMcisBudgetAuto() : setProbeMcisBudgetManual()" />
                  <p v-show="settings.probeMCISBudget === 0" class="ui-field min-w-40 flex-1 bg-surface-soft text-ink-secondary">{{ L("自动计算：{count}", "Auto: {count}", { count: formatProbeNumber(probeMcisAutoBudget) }) }}</p>
                  <input v-show="settings.probeMCISBudget > 0" :value="settings.probeMCISBudget" min="1" type="number" class="ui-field min-w-40 flex-1" @input="settings.probeMCISBudget = readNumberInput($event, settings.probeMCISBudget)" />
                </div>
                <p class="mt-2 text-xs text-ink-muted">{{ L("自动：第一阶段候选池上限 ×3（当前 {limit}）；手动值不设固定上限，候选空间不足时自动收敛。", "Auto: 3x Stage 1 pool limit (currently {limit}). Manual values have no fixed cap.", { limit: formatProbeNumber(settings.probeSourcePoolLimit) }) }}</p>
              </div>
              <div class="min-w-0">
                <span class="ui-label">{{ L("抽样并发线程", "Sampling Threads") }}</span>
                <div class="flex flex-wrap items-center gap-2.5">
                  <UiSegmented :model-value="settings.probeMCISConcurrency === 0 ? 'auto' : 'manual'" :options="autoManualOptions" :aria-label="L('抽样并发线程', 'Sampling Threads')" size="sm" @update:model-value="$event === 'auto' ? setProbeMcisConcurrencyAuto() : setProbeMcisConcurrencyManual()" />
                  <p v-show="settings.probeMCISConcurrency === 0" class="ui-field min-w-40 flex-1 bg-surface-soft text-ink-secondary">{{ L("自动同步：{count} 线程", "Auto: {count} threads", { count: probeMcisAutoConcurrency }) }}</p>
                  <input v-show="settings.probeMCISConcurrency > 0" :value="settings.probeMCISConcurrency" min="1" type="number" class="ui-field min-w-40 flex-1" @input="settings.probeMCISConcurrency = readNumberInput($event, settings.probeMCISConcurrency)" />
                </div>
                <p class="mt-2 text-xs text-ink-muted">{{ L("自动：与第一阶段的 TCP 并发线程数同步；手动设置不受影响。", "Auto: syncs with Stage 1 TCP threads; manual values remain fixed.") }}</p>
              </div>
            </div>
          </div>
        </details>

        <details class="probe-stage border-b border-line last:border-b-0">
          <summary class="settings-summary flex cursor-pointer items-center justify-between gap-3 bg-surface-soft px-4 py-2.5 transition hover:bg-surface-hover sm:px-5 sm:py-3 lg:px-5 lg:py-2.5">
            <span class="min-w-0">
              <span class="block text-sm font-semibold text-ink">{{ L("第一阶段 · TCP 筛选", "Stage 1 · TCP Filter") }}</span>
              <span class="mt-0.5 block truncate text-xs text-ink-muted">{{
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
            <IconPhCaretDown class="probe-stage-caret shrink-0 text-ink-faint" width="16" height="16" aria-hidden="true" />
          </summary>
          <div class="space-y-4 border-t border-line-subtle p-3 sm:p-4 lg:p-4">
            <div class="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
              <div class="min-w-0">
                <span class="ui-label">{{ L("端口策略", "Port Policy") }}</span>
                <UiSegmented :model-value="settings.probePortPolicy" :options="portPolicyOptions" :aria-label="L('端口策略', 'Port Policy')" @update:model-value="settings.probePortPolicy = $event === 'source_override_global' ? 'source_override_global' : 'fixed_global'" />
                <p class="mt-2 text-xs text-ink-muted">{{ L("输入源声明端口时优先使用，否则回退到固定端口。", "Uses source-declared ports when present, otherwise falls back to the fixed port.") }}</p>
              </div>

              <label class="min-w-0">
                <span class="ui-label">{{ settings.probePortPolicy === "source_override_global" ? L("回退测速端口", "Fallback Port") : L("测速端口", "Probe Port") }}</span>
                <input :value="settings.probeTcpPort" :min="PROBE_TCP_PORT_MIN" :max="PROBE_TCP_PORT_MAX" type="number" class="ui-field" @input="onStage1PortInput" />
              </label>

              <div class="min-w-0">
                <span class="ui-label"
                  >{{ L("候选池上限", "Source Pool Limit") }}
                  <details class="probe-hint">
                    <summary :aria-label="L('候选池上限说明', 'Pool limit info')">?</summary>
                    <p>{{ L("单个输入源最多展开的候选 IP 数，超出会截断并在任务提示里说明。", "Max candidate IPs expanded per source; excess entries are truncated.") }}</p>
                  </details></span
                >
                <input :value="settings.probeSourcePoolLimit" :min="PROBE_SOURCE_POOL_LIMIT_MIN" :max="PROBE_SOURCE_POOL_LIMIT_MAX" type="number" class="ui-field" @input="onPoolLimitInput" />
              </div>
            </div>

            <div class="grid gap-4 border-t border-line-subtle pt-4 md:grid-cols-2 xl:grid-cols-4">
              <div class="min-w-0">
                <span class="ui-label"
                  >{{ L("TCP 并发线程", "TCP Concurrency") }}
                  <details class="probe-hint">
                    <summary :aria-label="L('TCP 并发线程说明', 'TCP concurrency info')">?</summary>
                    <p>{{ probeConcurrencyHint }}</p>
                  </details></span
                >
                <div class="flex flex-wrap items-center gap-2">
                  <input :value="settings.probeConcurrencyStage1" :min="PROBE_STAGE1_THREADS_MIN" :max="PROBE_STAGE1_THREADS_MAX" type="number" class="ui-field w-24" @input="onStage1ThreadsInput" />
                  <UiChip v-for="preset in PROBE_CONCURRENCY_STAGE1_PRESETS" :key="preset" :active="settings.probeConcurrencyStage1 === preset" @click="settings.probeConcurrencyStage1 = preset">
                    {{ preset }}
                  </UiChip>
                </div>
              </div>

              <div class="min-w-0">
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
                <input :value="settings.probePingTimes" min="2" type="number" class="ui-field" @input="settings.probePingTimes = readNumberInput($event, settings.probePingTimes)" />
                <p class="mt-1 text-xs text-ink-muted">{{ L("共发 {sent} 包 / {effective} 个有效样本（丢弃首包）", "{sent} pings sent / {effective} valid samples (first dropped)", { sent: settings.probePingTimes + 1, effective: settings.probePingTimes }) }}</p>
              </div>

              <div class="min-w-0">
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
                <UiInput :model-value="settings.probeTcpJitterThresholdMs" min="1" step="1" type="number" unit="ms" @input="settings.probeTcpJitterThresholdMs = readNumberInput($event, settings.probeTcpJitterThresholdMs)" @blur="onTcpJitterBlur" />
              </div>

              <label class="min-w-0">
                <span class="ui-label">{{ L("TCP 丢包率上限", "Max TCP Loss Rate") }}</span>
                <UiInput :model-value="probeLossPercent" max="100" min="0" step="1" type="number" unit="%" @input="onLossPercentInput" />
              </label>
            </div>

            <div class="border-t border-line-subtle pt-4">
              <Stage1LatencyAxis
                :min-delay-ms="settings.minDelayMs"
                :max-latency-ms="settings.maxTcpLatencyMs"
                :timeout-ms="settings.probeTimeoutStage1Ms"
                @update:min-delay-ms="settings.minDelayMs = $event"
                @update:max-latency-ms="settings.maxTcpLatencyMs = $event"
                @update:timeout-ms="settings.probeTimeoutStage1Ms = $event"
              />
            </div>
          </div>
        </details>

        <SettingsProbeStage2 :settings="settings" />
        <SettingsProbeStage3 :app-info="appInfo" :settings="settings" />
      </div>
    </div>
  </details>
</template>
