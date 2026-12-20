<script setup vapor lang="ts">
import { computed, ref } from "vue";
import { PhCaretDown } from "@phosphor-icons/vue";
import type { TraceColoMode } from "../../lib/bridge";
import { deriveTraceURL } from "../../lib/config/settingsForm";
import type { SettingsForm } from "../../lib/config/settingsForm";
import { appendRegionPresetCodes, parseRegionCodes } from "../../lib/results/regionPresets";
import { isComposingInputEvent, isImeComposing } from "../../lib/app/ime";
import { L } from "../../lib/i18n";
import RegionPresetChips from "../ui/RegionPresetChips.vue";
import { coloModeLabel } from "./types";

const props = defineProps<{
  settings: SettingsForm;
}>();

const probeRegionDraft = ref("");
const probeRegionCodes = computed(() => parseRegionCodes(props.settings.probeTraceCfColo));

function switchProbeTraceColoMode(mode: TraceColoMode) {
  props.settings.probeTraceColoMode = mode;
  if (mode === "trace_url" && !props.settings.probeTraceURL.trim()) {
    props.settings.probeTraceURL = deriveTraceURL(props.settings.probeURL);
  }
}

// 1034「边缘 IP 受限」是 zone 级响应：Cloudflare 官方 zone（speed.cloudflare.com 等）不会
// 返回它，用官方端点当追踪地址时阶段 2 永远筛不出 1034，必须换成自己的站点。
const probeTraceHost = computed(() => {
  const raw = props.settings.probeTraceURL.trim() || props.settings.probeURL.trim();
  try {
    return new URL(raw).hostname.toLowerCase();
  } catch {
    return "";
  }
});
const probeTraceHostCannotSee1034 = computed(() => probeTraceHost.value === "cloudflare.com" || probeTraceHost.value.endsWith(".cloudflare.com"));

function setProbeRegionCodes(codes: string[]) {
  props.settings.probeTraceCfColo = [...new Set(codes.map((code) => code.trim().toUpperCase()).filter(Boolean))].join(",");
}

function commitProbeRegionDraft(raw = probeRegionDraft.value) {
  const parts = raw.split(/[\s,]+/).filter(Boolean);
  if (!parts.length) return;
  setProbeRegionCodes([...probeRegionCodes.value, ...parts]);
  probeRegionDraft.value = "";
}

function onProbeRegionInput(event: Event) {
  const value = (event.target as HTMLInputElement).value;
  probeRegionDraft.value = value;
  if (isComposingInputEvent(event)) return;
  if (/[\s,]/.test(value)) commitProbeRegionDraft(value);
}

function handleProbeRegionEnter(event: KeyboardEvent) {
  if (isImeComposing(event)) return;
  event.preventDefault();
  commitProbeRegionDraft();
}

function removeProbeRegionCode(code: string) {
  setProbeRegionCodes(probeRegionCodes.value.filter((item) => item !== code));
}

function applyProbeRegionPreset(codes: readonly string[]) {
  props.settings.probeTraceCfColo = appendRegionPresetCodes(props.settings.probeTraceCfColo, codes);
}
</script>

<template>
  <details class="probe-stage border-b border-slate-200 last:border-b-0">
    <summary class="settings-summary flex cursor-pointer items-center justify-between gap-3 bg-slate-50/70 px-4 py-2.5 transition hover:bg-slate-100/70 sm:px-5 sm:py-3 lg:px-5 lg:py-2.5">
      <span class="min-w-0">
        <span class="block text-sm font-semibold text-slate-800">{{ L("第二阶段 · 追踪与地区码", "Stage 2 · Trace & Region") }}</span>
        <span class="mt-0.5 block truncate text-xs text-slate-500">
          {{ L("并发 {threads} · 状态码 200（固定） · ", "Threads {threads} · Status 200 (fixed) · ", { threads: settings.probeConcurrencyStage2 })
          }}{{ probeRegionCodes.length ? `${settings.probeTraceCfColoMode === "allow" ? L("白名单 ", "Allow ") : L("黑名单 ", "Deny ")}${L("{count} 项", "{count} item(s)", { count: probeRegionCodes.length })}` : L("地区码不限", "All Regions") }}
        </span>
      </span>
      <PhCaretDown class="probe-stage-caret shrink-0 text-slate-400" size="16" />
    </summary>
    <div class="space-y-4 border-t border-slate-100 p-3 sm:p-4 lg:p-4">
      <section class="space-y-3">
        <p class="text-xs font-semibold text-slate-600">{{ L("阶段准入与 COLO 策略", "Admission & COLO Strategy") }}</p>
        <div class="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
          <div>
            <span class="ui-label">{{ L("COLO 获取模式", "COLO Detection Mode") }}</span>
            <div class="inline-flex max-w-full flex-wrap rounded-full border border-slate-200 bg-slate-100 p-1">
              <button type="button" class="rounded-full px-4 py-2 text-sm font-semibold transition lg:px-3 lg:py-1.5 lg:text-xs" :class="settings.probeTraceColoMode === 'standard' ? 'bg-white text-slate-900 shadow-sm' : 'text-slate-500 hover:text-slate-700'" @click="switchProbeTraceColoMode('standard')">
                {{ L("标准", "Standard") }}
              </button>
              <button type="button" class="rounded-full px-4 py-2 text-sm font-semibold transition lg:px-3 lg:py-1.5 lg:text-xs" :class="settings.probeTraceColoMode === 'trace_url' ? 'bg-white text-slate-900 shadow-sm' : 'text-slate-500 hover:text-slate-700'" @click="switchProbeTraceColoMode('trace_url')">
                {{ L("追踪URL", "Trace URL") }}
              </button>
            </div>
            <p class="mt-2 text-xs text-slate-500">{{ L("标准按 IP 逐个直连 /cdn-cgi/trace，追踪 URL 决定 Host/SNI 并作为备用端点；追踪URL 只请求下面的地址，适合自建探针。", "Standard connects directly to each IP's /cdn-cgi/trace; Trace URL requests only the URL below (ideal for self-hosted probes).") }}</p>
          </div>

          <div>
            <span class="ui-label">{{ L("输入源 COLO 筛选时机", "Source COLO Filter Phase") }}</span>
            <div class="inline-flex max-w-full flex-wrap rounded-full border border-slate-200 bg-slate-100 p-1">
              <button
                type="button"
                class="rounded-full px-4 py-2 text-sm font-semibold transition lg:px-3 lg:py-1.5 lg:text-xs"
                :class="settings.probeSourceColoFilterPhase === 'precheck' ? 'bg-white text-slate-900 shadow-sm' : 'text-slate-500 hover:text-slate-700'"
                @click="settings.probeSourceColoFilterPhase = 'precheck'"
              >
                {{ L("预检时筛", "Precheck") }}
              </button>
              <button
                type="button"
                class="rounded-full px-4 py-2 text-sm font-semibold transition lg:px-3 lg:py-1.5 lg:text-xs"
                :class="settings.probeSourceColoFilterPhase === 'stage2' ? 'bg-white text-slate-900 shadow-sm' : 'text-slate-500 hover:text-slate-700'"
                @click="settings.probeSourceColoFilterPhase = 'stage2'"
              >
                {{ L("追踪阶段再筛", "Stage 2") }}
              </button>
            </div>
            <p class="mt-2 text-xs text-slate-500">{{ L("预检按本地 cloudflare-colos 词典提前淘汰非目标地区，省掉无用探测；追踪阶段再筛则先探测、按实际 COLO 淘汰。", "Precheck filters using the local cloudflare-colos dictionary before probing; Stage 2 filters by actual trace COLO.") }}</p>
          </div>

          <div>
            <span class="ui-label"
              >{{ L("输入上限", "Input Limit") }}
              <details class="probe-hint">
                <summary :aria-label="L('输入上限说明', 'Input limit info')">?</summary>
                <p>{{ L("按 TCP RTT 升序选取进入追踪的 IP 数；0 不限制。", "Number of lowest-RTT IPs entering trace; 0 for unlimited.") }}</p>
              </details></span
            >
            <span class="ui-input-unit">
              <input v-model.number="settings.probeStageLimitStage2" min="0" type="number" class="ui-field" />
              <span v-if="settings.probeStageLimitStage2 === 0" class="ui-input-unit-label">{{ L("不限制", "Unlimited") }}</span>
            </span>
          </div>
        </div>
      </section>

      <section class="space-y-3 border-t border-slate-100 pt-4">
        <p class="text-xs font-semibold text-slate-600">{{ L("追踪请求配置", "Trace Request Settings") }}</p>
        <div class="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
          <label>
            <span class="ui-label"
              >{{ L("追踪并发线程", "Trace Threads") }}
              <details class="probe-hint">
                <summary :aria-label="L('追踪并发线程说明', 'Trace threads info')">?</summary>
                <p>{{ L("后端上限 100；调大能缩短大列表的追踪耗时，但更容易触发边缘限流。", "Backend cap 100; higher values speed up large lists but may trigger edge rate limits.") }}</p>
              </details></span
            >
            <input v-model.number="settings.probeConcurrencyStage2" min="1" max="100" type="number" class="ui-field" />
          </label>
          <label>
            <span class="ui-label">{{ L("追踪超时", "Trace Timeout") }}</span>
            <span class="ui-input-unit">
              <input v-model.number="settings.probeTimeoutStage2Ms" min="1" type="number" class="ui-field" />
              <span class="ui-input-unit-label">ms</span>
            </span>
          </label>
          <div>
            <span class="ui-label"
              >{{ L("追踪有效状态码", "Valid Status Code") }}
              <details class="probe-hint">
                <summary :aria-label="L('有效状态码说明', 'Valid status code info')">?</summary>
                <p>{{ L("固定 200；只有正常响应才算一次有效追踪，拦截页与限流页一律淘汰。", "Fixed at 200; blocked or rate-limited responses are dropped.") }}</p>
              </details></span
            >
            <p class="ui-field bg-slate-50 text-slate-600">{{ L("200（固定）", "200 (Fixed)") }}</p>
          </div>
          <label class="md:col-span-2 xl:col-span-3">
            <span class="ui-label">{{ L("追踪 URL（可选）", "Trace URL (Optional)") }}</span>
            <input v-model="settings.probeTraceURL" :placeholder="L('留空时从文件测速URL派生 /cdn-cgi/trace', 'Leave blank to derive /cdn-cgi/trace from Speedtest URL')" type="url" class="ui-field font-mono" />
            <p class="mt-2 text-xs text-slate-500">{{ L("标准模式逐个 IP 直连 /cdn-cgi/trace，用这个地址决定 Host/SNI；选「追踪URL」时只请求该地址，适用于自建探针的 /trace。", "Standard mode connects to each IP's /cdn-cgi/trace using this Host/SNI; Trace URL mode requests this URL directly.") }}</p>
          </label>
          <div v-if="probeTraceHostCannotSee1034" class="rounded-lg border border-amber-200 bg-amber-50 px-3 py-2 text-xs text-amber-700 md:col-span-2 xl:col-span-3">
            {{
              L("追踪域名是 Cloudflare 官方 zone（{host}），它不会返回 1034「边缘 IP 受限」，因此筛不出 1034 IP。要按自己的站点拦截 1034，请把追踪 URL 填成 https://你的域名/cdn-cgi/trace。", "Official Cloudflare zones ({host}) never return HTTP 1034. Use https://your-domain/cdn-cgi/trace to filter 1034 IPs.", {
                host: probeTraceHost,
              })
            }}
          </div>
        </div>
      </section>

      <section class="space-y-3 border-t border-slate-100 pt-4">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <p class="text-xs font-semibold text-slate-600">
            {{ L("最终地区码过滤", "Final Region / COLO Filter") }}
            <details class="probe-hint">
              <summary :aria-label="L('地区码过滤说明', 'Region filter info')">?</summary>
              <p>{{ L("地区码来自追踪响应；白名单只留列表内地区，黑名单排除列表内地区，空列表不限制。结果表展示追踪延迟，CSV 末尾的「备注」列标记被保留的 403 / 1034。", "Parsed from trace responses; allowlist keeps listed regions, denylist excludes them, empty allows all.") }}</p>
            </details>
          </p>
          <div class="flex flex-wrap items-center gap-2">
            <span class="inline-flex rounded-full border border-slate-200 bg-slate-100 p-1">
              <button type="button" class="rounded-full px-3 py-1.5 text-xs font-semibold transition" :class="settings.probeTraceCfColoMode === 'allow' ? 'bg-white text-slate-900 shadow-sm' : 'text-slate-500 hover:text-slate-700'" @click="settings.probeTraceCfColoMode = 'allow'">{{ L("白名单", "Allowlist") }}</button>
              <button type="button" class="rounded-full px-3 py-1.5 text-xs font-semibold transition" :class="settings.probeTraceCfColoMode === 'deny' ? 'bg-white text-slate-900 shadow-sm' : 'text-slate-500 hover:text-slate-700'" @click="settings.probeTraceCfColoMode = 'deny'">{{ L("黑名单", "Denylist") }}</button>
            </span>
            <RegionPresetChips @select="applyProbeRegionPreset" />
          </div>
        </div>
        <div class="probe-tags">
          <span v-for="code in probeRegionCodes" :key="code" class="probe-tag">
            {{ code }}
            <button type="button" :aria-label="L('移除 {code}', 'Remove {code}', { code })" @click="removeProbeRegionCode(code)">×</button>
          </span>
          <input :value="probeRegionDraft" :placeholder="L('输入地区码后回车，或用逗号分隔批量粘贴', 'Type code and press Enter, or paste comma-separated list')" class="probe-tag-input" @input="onProbeRegionInput" @keydown.enter="handleProbeRegionEnter($event)" @blur="commitProbeRegionDraft()" />
        </div>
        <p class="text-xs text-slate-500">{{ L("当前为{mode}模式；国家码遵循 ISO 3166-1 alpha-2，UK 兼容为 GB。", "Current mode: {mode}; ISO 3166-1 alpha-2 (UK maps to GB).", { mode: coloModeLabel(settings.probeTraceCfColoMode) }) }}</p>
      </section>
    </div>
  </details>
</template>
