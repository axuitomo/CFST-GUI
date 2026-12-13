<script setup vapor lang="ts">
import { computed, ref, watch } from "vue";
import { PhArrowsClockwise, PhCaretDown, PhDatabase, PhFileArrowUp, PhGlobeHemisphereWest, PhQuestion, PhShieldCheck } from "@phosphor-icons/vue";
import type { AppInfo, DNSSubdomainSnapshot } from "../../lib/bridge";
import type { SettingsForm } from "../../lib/config/settingsForm";
import { L } from "../../lib/i18n";
import { dohPresets, dohPresetShortLabel, formatSettingsTimestamp, isMaskedSecretValue, type SettingsSectionController, type SettingsTimestampFormatOptions } from "./types";
import SettingsDnsProvidersSection from "./SettingsDnsProvidersSection.vue";
import SettingsProbeSection from "./SettingsProbeSection.vue";

const props = defineProps<{
  appInfo: AppInfo;
  dnsSubdomainErrors: Record<string, string>;
  dnsSubdomains: Record<string, DNSSubdomainSnapshot[]>;
  dnsSubdomainsLoading: Record<string, boolean>;
  dohTestResult: { message: string; ok: boolean } | null;
  dohTesting: boolean;
  formatTimestamp: (value: string, options?: SettingsTimestampFormatOptions) => string;
  githubTesting: boolean;
  loading: boolean;
  sections: SettingsSectionController;
  settings: SettingsForm;
}>();

defineEmits<{
  (event: "load-dns-subdomains", providerId: string): void;
  (event: "test-doh"): void;
  (event: "test-github-export"): void;
}>();

function dohPresetForURL(url: string): string {
  return dohPresets().find((preset) => preset.url === url.trim())?.id ?? "custom";
}

const dohPresetId = ref(dohPresetForURL(props.settings.probeDoHURL));
watch(
  () => props.settings.probeDoHURL,
  (url) => {
    dohPresetId.value = dohPresetForURL(url);
  },
);

function selectDohPreset(event: Event) {
  const id = (event.currentTarget as HTMLSelectElement).value;
  dohPresetId.value = id;
  const preset = dohPresets().find((entry) => entry.id === id);
  if (preset) props.settings.probeDoHURL = preset.url;
}

const dohPresetLabel = computed(() => dohPresetShortLabel(dohPresetId.value));
const githubConfigComplete = computed(() => {
  const token = props.settings.githubToken.trim();
  return Boolean(props.settings.githubOwner.trim() && props.settings.githubRepo.trim() && props.settings.githubBranch.trim() && props.settings.githubPathTemplate.trim() && token && !isMaskedSecretValue(token));
});
const githubConfigLabel = computed(() => (githubConfigComplete.value ? L("配置完整", "Configured") : L("配置未完整", "Incomplete")));
</script>

<template>
  <section class="settings-domain">
    <div class="settings-domain-header">
      <div class="settings-domain-title-wrap" :class="{ pinned: sections.pinnedHelpSection === 'network' }">
        <h3 class="settings-domain-title flex items-center">
          {{ L("网络与任务", "Network & Tasks") }}
          <button type="button" class="settings-help-btn" :aria-label="L('查看说明', 'Show description')" @click="sections.toggleHelp('network')">
            <PhQuestion size="13" />
          </button>
        </h3>
        <p class="settings-domain-copy">{{ L("设置 DNS 解析与 ECH、输入源行为、测速参数、域名解析平台配置与 GitHub 结果导出。", "Configure DNS resolution & ECH, source behavior, probe parameters, DNS providers, and GitHub export.") }}</p>
      </div>
    </div>
    <div class="overflow-hidden rounded-2xl border border-slate-200 bg-white shadow-sm">
      <details :open="sections.isOpen('dns')" class="border-b border-slate-200 last:border-b-0" @toggle="sections.syncOpen('dns', $event)">
        <summary class="settings-summary flex cursor-pointer items-center justify-between gap-3 bg-slate-50/70 px-4 py-2.5 transition hover:bg-slate-100/70 sm:px-5 sm:py-3 lg:px-5 lg:py-2.5">
          <h3 class="flex min-w-0 items-center text-sm font-semibold text-slate-800 sm:text-lg">
            <PhGlobeHemisphereWest class="mr-2 shrink-0 text-sky-600" size="20" weight="fill" />
            {{ L("DNS 与 ECH", "DNS & ECH") }}
          </h3>
          <div class="flex shrink-0 items-center gap-3">
            <span class="ui-pill ui-pill-subtle">{{ dohPresetLabel }}</span>
            <PhCaretDown class="text-slate-400 transition" :class="sections.isOpen('dns') ? 'rotate-180' : ''" size="18" />
          </div>
        </summary>
        <div v-if="sections.isMounted('dns')" class="space-y-4 border-t border-slate-100 p-3 sm:p-4 lg:p-4">
          <div>
            <span class="ui-label">{{ L("DoH 地址", "DoH Endpoint") }}</span>
            <div class="grid gap-3" :class="dohPresetId === 'custom' ? 'md:grid-cols-2' : ''">
              <select :value="dohPresetId" class="ui-field" @change="selectDohPreset($event)">
                <option v-for="preset in dohPresets()" :key="preset.id" :value="preset.id">{{ preset.label }}</option>
                <option value="custom">{{ L("自定义…", "Custom...") }}</option>
              </select>
              <input v-if="dohPresetId === 'custom'" v-model="settings.probeDoHURL" placeholder="https://example.com/dns-query" type="url" class="ui-field font-mono" />
            </div>
            <p class="mt-2 text-xs text-slate-500">{{ L("解析输入源域名和来源 URL 主机名用；留空或不可用时自动回退系统 DNS。修改会随配置自动保存。", "Resolves source domains and speedtest URL hosts; falls back to system DNS when empty or unreachable.") }}</p>
          </div>

          <div class="space-y-3 border-t border-slate-100 pt-4">
            <label class="flex items-start gap-3 text-sm text-slate-700">
              <input v-model="settings.probeECH" type="checkbox" class="mt-0.5 h-4 w-4 rounded border-slate-300 text-primary focus:ring-primary" />
              <span class="min-w-0 font-medium">{{ L("对来源 URL 请求启用 ECH（加密 Client Hello）", "Enable ECH (Encrypted Client Hello) for source URL requests") }}</span>
            </label>
            <div class="grid gap-4 md:grid-cols-2">
              <label class="block min-w-0">
                <span class="ui-label">{{ L("ECH 域名", "ECH Domain") }}</span>
                <input v-model="settings.probeECHDomain" placeholder="cloudflare-ech.com" type="text" class="ui-field font-mono" />
                <span class="mt-2 block text-xs text-slate-500">{{ L("自动获取 ECH 配置时查询该域名的 HTTPS RR；来源主机自己发布 ech 记录时优先用主机记录。默认 cloudflare-ech.com，也是 ECH 外层 SNI。", "Queried for HTTPS RR when auto-fetching ECH config (defaults to cloudflare-ech.com).") }}</span>
              </label>
              <label class="block min-w-0">
                <span class="ui-label">{{ L("ECH 配置（可选）", "ECH Config (Optional)") }}</span>
                <input v-model="settings.probeECHConfig" :placeholder="L('留空则按 ECH 域名自动获取', 'Leave blank to auto-fetch via ECH domain')" type="text" class="ui-field font-mono" />
                <span class="mt-2 block text-xs text-slate-500">{{ L("base64 ECHConfigList；手填后覆盖 DoH 自动获取，两者都没有时不启用 ECH。仅作用于来源 URL 请求。", "Base64 ECHConfigList; overrides DoH auto-fetch. Applies only to source URL requests.") }}</span>
              </label>
            </div>
          </div>

          <div class="flex flex-col gap-3 border-t border-slate-100 pt-4 sm:flex-row sm:items-center sm:justify-between">
            <p v-if="dohTestResult" class="min-w-0 flex-1 text-xs" :class="dohTestResult.ok ? 'text-emerald-600' : 'text-rose-600'">{{ dohTestResult.message }}</p>
            <p v-else class="min-w-0 flex-1 text-xs text-slate-500">
              {{ L("测试会解析文件测速 URL 的主机，并按手填配置、来源主机、ECH 域名的顺序取 ECH 配置；端点故障不回退系统 DNS，因此能测出坏端点。", "Resolves the speedtest URL host and fetches ECH config without falling back to system DNS so broken endpoints fail visibly.") }}
            </p>
            <button type="button" class="ui-button ui-button-cf w-full shrink-0 sm:w-auto" :disabled="dohTesting" @click="$emit('test-doh')">
              <PhArrowsClockwise size="16" />
              {{ dohTesting ? L("测试中", "Testing") : L("测试 DoH", "Test DoH") }}
            </button>
          </div>
        </div>
      </details>

      <details :open="sections.isOpen('tls')" class="border-b border-slate-200 last:border-b-0" @toggle="sections.syncOpen('tls', $event)">
        <summary class="settings-summary flex cursor-pointer items-center justify-between gap-3 bg-slate-50/70 px-4 py-2.5 transition hover:bg-slate-100/70 sm:px-5 sm:py-3 lg:px-5 lg:py-2.5">
          <h3 class="flex min-w-0 items-center text-sm font-semibold text-slate-800 sm:text-lg">
            <PhShieldCheck class="mr-2 shrink-0 text-emerald-600" size="20" weight="fill" />
            {{ L("TLS 证书校验", "TLS Verification") }}
          </h3>
          <div class="flex shrink-0 items-center gap-3">
            <span class="ui-pill ui-pill-subtle">{{ settings.probeVerifyTLSCertificate ? L("严格校验", "Strict") : L("默认跳过", "Skipped") }}</span>
            <PhCaretDown class="text-slate-400 transition" :class="sections.isOpen('tls') ? 'rotate-180' : ''" size="18" />
          </div>
        </summary>
        <div v-if="sections.isMounted('tls')" class="border-t border-slate-100 p-3 sm:p-4 lg:p-4">
          <button type="button" class="flex w-full items-center justify-between gap-4 rounded-xl border border-slate-200 bg-slate-50/70 px-4 py-3 text-left" role="switch" :aria-checked="settings.probeVerifyTLSCertificate" @click="settings.probeVerifyTLSCertificate = !settings.probeVerifyTLSCertificate">
            <span class="min-w-0">
              <span class="block text-sm font-medium text-slate-700">{{ L("严格校验 TLS 证书与各阶段实际使用的 SNI 域名匹配", "Strictly verify TLS certificates against the effective SNI hostname") }}</span>
              <span class="text-xs text-slate-400">{{ L("默认关闭，作用于追踪、HTTPing 和文件测速；远端来源抓取、更新包和 Cloudflare DNS 始终校验证书。", "Off by default for trace, HTTPing, and speedtest; remote sources, updates, and DNS APIs always verify certificates.") }}</span>
            </span>
            <span class="relative inline-flex h-6 w-11 shrink-0 items-center rounded-full transition" :class="settings.probeVerifyTLSCertificate ? 'bg-primary' : 'bg-slate-300'">
              <span class="absolute left-[2px] top-[2px] h-5 w-5 rounded-full bg-white shadow transition" :class="settings.probeVerifyTLSCertificate ? 'translate-x-5' : 'translate-x-0'"></span>
            </span>
          </button>
        </div>
      </details>

      <details :open="sections.isOpen('sources')" class="border-b border-slate-200 last:border-b-0" @toggle="sections.syncOpen('sources', $event)">
        <summary class="settings-summary flex cursor-pointer items-center justify-between gap-3 bg-slate-50/70 px-4 py-2.5 transition hover:bg-slate-100/70 sm:px-5 sm:py-3 lg:px-5 lg:py-2.5">
          <h3 class="flex min-w-0 items-center text-sm font-semibold text-slate-800 sm:text-lg">
            <PhDatabase class="mr-2 shrink-0 text-slate-600" size="20" weight="fill" />
            {{ L("输入源行为", "Source Behavior") }}
          </h3>
          <div class="flex shrink-0 items-center gap-3">
            <span class="ui-pill ui-pill-subtle">{{ settings.sourceAutoDetectName ? L("自动识别", "Auto Name") : L("手动命名", "Manual Name") }}</span>
            <PhCaretDown class="text-slate-400 transition" :class="sections.isOpen('sources') ? 'rotate-180' : ''" size="18" />
          </div>
        </summary>
        <div v-if="sections.isMounted('sources')" class="border-t border-slate-100 p-3 sm:p-4 lg:p-4">
          <button type="button" class="flex w-full items-center justify-between gap-4 rounded-xl border border-slate-200 bg-slate-50/70 px-4 py-3 text-left" @click="settings.sourceAutoDetectName = !settings.sourceAutoDetectName">
            <span class="min-w-0">
              <span class="block text-sm font-medium text-slate-700">{{ L("自动识别输入源名称", "Auto-Detect Source Names") }}</span>
              <span class="text-xs text-slate-400">{{ L("URL 来源会优先匹配内置来源表（覆盖优选域名、优选IP 与优选网站）并随链接变更自动更新；手动填写过的名称不会被覆盖。", "Matches built-in URL presets (domains, IPs, sites) and updates automatically unless you entered a custom name.") }}</span>
            </span>
            <span class="relative inline-flex h-6 w-11 shrink-0 items-center rounded-full transition" :class="settings.sourceAutoDetectName ? 'bg-primary' : 'bg-slate-300'">
              <span class="absolute left-[2px] top-[2px] h-5 w-5 rounded-full bg-white shadow transition" :class="settings.sourceAutoDetectName ? 'translate-x-5' : 'translate-x-0'"></span>
            </span>
          </button>
        </div>
      </details>

      <SettingsProbeSection :app-info="appInfo" :sections="sections" :settings="settings" />

      <SettingsDnsProvidersSection :dns-subdomain-errors="dnsSubdomainErrors" :dns-subdomains="dnsSubdomains" :dns-subdomains-loading="dnsSubdomainsLoading" :sections="sections" :settings="settings" @load-dns-subdomains="$emit('load-dns-subdomains', $event)" />

      <details :open="sections.isOpen('github')" class="border-b border-slate-200 last:border-b-0" @toggle="sections.syncOpen('github', $event)">
        <summary class="settings-summary flex cursor-pointer items-center justify-between gap-3 bg-slate-50/70 px-4 py-2.5 transition hover:bg-slate-100/70 sm:px-5 sm:py-3 lg:px-5 lg:py-2.5">
          <h3 class="flex min-w-0 items-center text-sm font-semibold text-slate-800 sm:text-lg">
            <PhFileArrowUp class="mr-2 shrink-0 text-slate-500" size="20" />
            {{ L("GitHub 配置", "GitHub Export") }}
          </h3>
          <div class="flex shrink-0 items-center gap-3">
            <span class="ui-pill ui-pill-subtle">{{ githubConfigLabel }}</span>
            <PhCaretDown class="text-slate-400 transition" :class="sections.isOpen('github') ? 'rotate-180' : ''" size="18" />
          </div>
        </summary>
        <div v-if="sections.isMounted('github')" class="grid gap-4 border-t border-slate-100 p-3 sm:p-4 md:grid-cols-2 lg:p-4">
          <div class="md:col-span-2 text-sm text-slate-500">
            {{ L("只写入测速结果文件（支持 CSV / TXT），不提交配置包，避免泄露 Cloudflare Token 或 WebDAV 凭据。必填项完整时自动启用 GitHub 结果导出。", "Exports only result files (CSV/TXT), never config archives or credentials. Enabled automatically once required fields are filled.") }}
          </div>
          <label>
            <span class="ui-label">Owner</span>
            <input v-model="settings.githubOwner" placeholder="axuitomo" type="text" class="ui-field font-mono" />
          </label>
          <label>
            <span class="ui-label">Repo</span>
            <input v-model="settings.githubRepo" placeholder="CFST-GUI" type="text" class="ui-field font-mono" />
          </label>
          <label>
            <span class="ui-label">Branch</span>
            <input v-model="settings.githubBranch" placeholder="main" type="text" class="ui-field font-mono" />
          </label>
          <label>
            <span class="ui-label">PAT Token</span>
            <input v-model="settings.githubToken" type="password" class="ui-field font-mono" autocomplete="off" />
          </label>
          <label class="md:col-span-2">
            <span class="ui-label">API Base URL</span>
            <input v-model="settings.githubAPIBaseURL" placeholder="https://api.github.com" type="text" class="ui-field font-mono" />
            <p class="mt-2 text-xs text-slate-500">{{ L("留空时使用默认官方 API 地址；GitHub Enterprise Server 或反向代理请填写根 API 地址（如 https://github.example.com/api/v3）。", "Leave blank for github.com; enter the root API URL for GitHub Enterprise or a reverse proxy.") }}</p>
          </label>
          <label>
            <span class="ui-label">GitHub Top N</span>
            <input v-model.number="settings.uploadGitHubTopN" min="0" type="number" class="ui-field" />
            <p class="mt-2 text-xs text-slate-500">{{ L("0 表示不限数量；仅导出阶段测试通过的结果。", "0 means unlimited; exports only stage-passed results.") }}</p>
          </label>
          <label>
            <span class="ui-label">{{ L("上传格式", "Upload Format") }}</span>
            <select v-model="settings.githubFormat" class="ui-field">
              <option value="csv">CSV</option>
              <option value="txt">TXT</option>
            </select>
            <p class="mt-2 text-xs text-slate-500">{{ L("不会自动改写路径扩展名，若选择 TXT 请自行把路径模板改成 `.txt`。", "File extension is not rewritten automatically; change the path template to `.txt` when using TXT.") }}</p>
          </label>
          <label class="md:col-span-2">
            <span class="ui-label">{{ L("路径模板", "Path Template") }}</span>
            <input v-model="settings.githubPathTemplate" placeholder="cfst-results/{date}/{time}-{task_id}.csv" type="text" class="ui-field font-mono" />
            <p class="mt-2 text-xs text-slate-500">{{ L("支持 {date}、{time}、{task_id}、{timestamp}；重复路径会先读取 sha 再覆盖。", "Supports {date}, {time}, {task_id}, {timestamp}; existing files are overwritten via SHA.") }}</p>
          </label>
          <label class="md:col-span-2">
            <span class="ui-label">{{ L("提交信息模板", "Commit Message Template") }}</span>
            <input v-model="settings.githubCommitMessageTemplate" placeholder="CFST results {date} {time}" type="text" class="ui-field font-mono" />
          </label>
          <label class="md:col-span-2">
            <span class="ui-label">{{ L("CSV 表头模板", "CSV Header Template") }}</span>
            <input v-model="settings.githubCSVHeaderTemplate" placeholder="IP,COLO,TCP,DOWNLOAD" type="text" class="ui-field font-mono" />
            <p class="mt-2 text-xs text-slate-500">{{ L("留空时沿用默认 CSV 表头；仅在 GitHub 上传生效。", "Leave blank to use the default CSV header (GitHub export only).") }}</p>
          </label>
          <label class="md:col-span-2">
            <span class="ui-label">{{ L("CSV 行模板", "CSV Row Template") }}</span>
            <textarea v-model="settings.githubCSVRowTemplate" rows="3" class="ui-field font-mono" placeholder="{ip},{colo},{tcp_latency_ms},{download_mbps},{source_port},{test_port}"></textarea>
            <p class="mt-2 text-xs text-slate-500">
              {{
                L(
                  "占位符支持 {index}、{ip}、{colo}、{sended}、{received}、{loss_rate}、{tcp_latency_ms}、{trace_latency_ms}、{download_mbps}、{max_download_mbps}、{source_port}、{test_port}。",
                  "Placeholders: {index}, {ip}, {colo}, {sended}, {received}, {loss_rate}, {tcp_latency_ms}, {trace_latency_ms}, {download_mbps}, {max_download_mbps}, {source_port}, {test_port}.",
                )
              }}
            </p>
          </label>
          <label class="md:col-span-2">
            <span class="ui-label">{{ L("TXT 行模板", "TXT Row Template") }}</span>
            <textarea v-model="settings.githubTXTRowTemplate" rows="3" class="ui-field font-mono" placeholder="{ip}"></textarea>
            <p class="mt-2 text-xs text-slate-500">{{ L("TXT 每行渲染一条结果；空值会输出为空字符串。", "Renders one result per line in TXT format; missing fields become empty strings.") }}</p>
          </label>

          <div class="md:col-span-2 grid gap-3 md:grid-cols-[minmax(0,1fr)_auto] md:items-center">
            <p class="break-all text-xs text-slate-500">
              {{ L("最近导出：{time}。推荐使用 fine-grained PAT，仅授予目标仓库 Contents Read and write。", "Last export: {time}. Recommended: fine-grained PAT with Contents Read & Write only.", { time: formatSettingsTimestamp(formatTimestamp, settings.githubLastExportAt, L("尚未导出", "Never")) }) }}
            </p>
            <button type="button" class="ui-button ui-button-secondary" :disabled="loading || githubTesting" @click="$emit('test-github-export')">
              <PhArrowsClockwise size="18" />
              {{ githubTesting ? L("测试中", "Testing") : L("测试 GitHub", "Test GitHub") }}
            </button>
          </div>
        </div>
      </details>
    </div>
  </section>
</template>
