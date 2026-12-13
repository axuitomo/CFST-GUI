<script setup vapor lang="ts">
import { computed } from "vue";
import { PhArrowSquareOut, PhArrowsClockwise, PhCaretDown, PhDownload, PhEyeSlash, PhGauge, PhGlobeHemisphereWest, PhMoon, PhQuestion } from "@phosphor-icons/vue";
import type { AppInfo, ColoDictionaryStatus } from "../../lib/bridge";
import type { SettingsForm } from "../../lib/config/settingsForm";
import type { ViewportPreset, ViewportSize } from "../../lib/app/types";
import { applyLanguagePreference, L } from "../../lib/i18n";
import type { SettingsSectionController, SettingsTimestampFormatOptions, SettingsUpdateState } from "./types";

const props = defineProps<{
  appInfo: AppInfo;
  coloDictionaryProcessing: boolean;
  coloDictionaryStatus: ColoDictionaryStatus | null;
  coloDictionaryUpdating: boolean;
  formatTimestamp: (value: string, options?: SettingsTimestampFormatOptions) => string;
  loading: boolean;
  platform: "desktop" | "mobile";
  sections: SettingsSectionController;
  settings: SettingsForm;
  updateState: SettingsUpdateState;
  utcOffsetLabel: string;
  viewportAdaptiveActive: boolean;
  viewportPresets: ViewportPreset[];
  viewportRuntimeSupported: boolean;
  viewportSize: ViewportSize;
  viewportSwitching: boolean;
}>();

defineEmits<{
  (event: "apply-viewport-preset", presetId: string): void;
  (event: "check-update"): void;
  (event: "install-update"): void;
  (event: "open-release-page"): void;
  (event: "process-colo-dictionary"): void;
  (event: "refresh-colo-dictionary"): void;
}>();

const isMobileNativeApp = computed(() => props.appInfo.platform === "android" || props.appInfo.platform === "ios");
const updatePlatformUnsupported = computed(() => props.updateState.updateAvailable && !props.updateState.platformSupported);
const updateRequiresManualInstall = computed(() => props.updateState.installMode === "docker_compose" || props.updateState.nextAction === "manual");
const updateRequiresWebUIDeployGuide = computed(() => props.updateState.installMode === "docker_compose");

const updateProgressVisible = computed(() => props.updateState.installing || props.updateState.status === "installing" || (props.updateState.status === "ready" && props.updateState.progressPercent > 0));
const updateProgressIndeterminate = computed(() => props.updateState.installing && props.updateState.totalBytes <= 0 && props.updateState.progressPercent < 0);
const updateProgressPercentLabel = computed(() => (props.updateState.progressPercent >= 0 ? `${props.updateState.progressPercent}%` : L("下载中", "Downloading")));

function formatUpdateBytes(bytes: number) {
  if (!Number.isFinite(bytes) || bytes <= 0) return "0 B";
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(2)} MB`;
}

const updateProgressBytesLabel = computed(() => {
  if (props.updateState.totalBytes > 0) {
    return `${formatUpdateBytes(props.updateState.bytesDownloaded)} / ${formatUpdateBytes(props.updateState.totalBytes)}`;
  }
  if (props.updateState.bytesDownloaded > 0) {
    return L("已下载 {size}", "Downloaded {size}", { size: formatUpdateBytes(props.updateState.bytesDownloaded) });
  }
  return props.updateState.status === "ready" ? L("下载完成", "Download complete") : L("正在连接下载源...", "Connecting to download source...");
});

const updateStatusLabel = computed(() => {
  const labels: Record<SettingsUpdateState["status"], string> = {
    available: L("发现新版", "Update Available"),
    checking: L("检查中", "Checking"),
    failed: L("检查失败", "Check Failed"),
    idle: L("未检查", "Not Checked"),
    installing: L("下载中", "Downloading"),
    latest: L("已是最新", "Up to Date"),
    ready: updateRequiresManualInstall.value ? L("已下载待部署", "Ready to Deploy") : L("已触发安装", "Installer Started"),
  };
  return labels[props.updateState.status] || L("未检查", "Not Checked");
});

const viewportSummaryLabel = computed(() => {
  if (!props.viewportRuntimeSupported) {
    const label = props.platform === "mobile" ? L("移动端自适应", "Mobile Adaptive") : L("浏览器自适应", "Browser Adaptive");
    return props.viewportSize.cssWidth && props.viewportSize.cssHeight ? `${label} ${props.viewportSize.cssWidth}x${props.viewportSize.cssHeight}` : label;
  }
  if (props.viewportAdaptiveActive) {
    return props.viewportSize.cssWidth && props.viewportSize.cssHeight ? L("自适应 {w}x{h}", "Adaptive {w}x{h}", { h: props.viewportSize.cssHeight, w: props.viewportSize.cssWidth }) : L("自适应", "Adaptive");
  }
  return props.viewportSize.cssWidth && props.viewportSize.cssHeight ? `${props.viewportSize.cssWidth}x${props.viewportSize.cssHeight}` : L("未读取", "Unavailable");
});

const themeSummaryLabel = computed(() => {
  if (props.settings.themeMode === "light") return L("浅色", "Light");
  if (props.settings.themeMode === "dark") return L("深色", "Dark");
  if (props.settings.themeMode === "auto_time") return L("时间自动 · {offset}", "Scheduled · {offset}", { offset: props.utcOffsetLabel });
  return L("系统自动", "System Auto");
});

const coloDictionaryUpdatedAt = computed(() => {
  const value = props.coloDictionaryStatus?.last_updated_at || "";
  return value.trim() ? props.formatTimestamp(value) : L("尚未更新", "Not updated yet");
});

function isViewportPresetActive(preset: ViewportPreset) {
  if (preset.mode === "adaptive") return props.viewportAdaptiveActive;
  if (props.viewportAdaptiveActive) return false;
  const cssMatches = Math.abs(props.viewportSize.cssWidth - preset.width) <= 4 && Math.abs(props.viewportSize.cssHeight - preset.height) <= 4;
  if (cssMatches) return true;
  return Math.abs(props.viewportSize.width - preset.width) <= 4 && Math.abs(props.viewportSize.height - preset.height) <= 4;
}

function viewportPresetShellLabel(preset: ViewportPreset) {
  if (preset.mode === "adaptive") return L("自适应", "Adaptive");
  return preset.shell === "mobile" ? L("移动壳", "Mobile") : L("桌面壳", "Desktop");
}

function viewportPresetDescription(preset: ViewportPreset) {
  if (preset.mode === "adaptive" && !props.viewportRuntimeSupported) {
    return L("跟随当前浏览器或 WebView viewport，作为 WebUI 默认尺寸模式。", "Follows the current browser or WebView viewport as the default WebUI sizing mode.");
  }
  return preset.description;
}

function isViewportPresetDisabled(preset: ViewportPreset) {
  if (props.viewportSwitching) return true;
  return !props.viewportRuntimeSupported && preset.mode !== "adaptive";
}
</script>

<template>
  <section class="settings-domain">
    <div class="settings-domain-header">
      <div class="settings-domain-title-wrap" :class="{ pinned: sections.pinnedHelpSection === 'general' }">
        <h3 class="settings-domain-title flex items-center">
          {{ L("通用设置", "General") }}
          <button type="button" class="settings-help-btn" :aria-label="L('查看说明', 'Show description')" @click="sections.toggleHelp('general')">
            <PhQuestion size="13" />
          </button>
        </h3>
        <p class="settings-domain-copy">{{ L("检查在线更新，调整窗口尺寸、语言与显示主题，管理 COLO 词典与时间显示。", "Check for updates, adjust window size, language and theme, and manage COLO dictionary and time display.") }}</p>
      </div>
    </div>
    <div class="overflow-hidden rounded-2xl border border-slate-200 bg-white shadow-sm">
      <details :open="sections.isOpen('updates')" class="border-b border-slate-200 last:border-b-0" @toggle="sections.syncOpen('updates', $event)">
        <summary class="settings-summary flex cursor-pointer items-center justify-between gap-3 bg-slate-50/70 px-4 py-2.5 transition hover:bg-slate-100/70 sm:px-5 sm:py-3 lg:px-5 lg:py-2.5">
          <div class="min-w-0">
            <h3 class="flex items-center text-sm font-semibold text-slate-800 sm:text-lg">
              <PhArrowsClockwise class="mr-2 shrink-0 text-primary" size="20" weight="bold" />
              {{ L("在线更新", "Updates") }}
            </h3>
            <p class="mt-1 hidden truncate text-xs text-slate-500 sm:block">{{ L("当前版本 {version}", "Current version {version}", { version: appInfo.current_version || "1.0" }) }} · {{ appInfo.platform || "desktop" }}</p>
          </div>
          <div class="flex shrink-0 items-center gap-3">
            <span class="ui-pill ui-pill-subtle">{{ updateStatusLabel }}</span>
            <PhCaretDown class="text-slate-400 transition" :class="sections.isOpen('updates') ? 'rotate-180' : ''" size="18" />
          </div>
        </summary>
        <div v-if="sections.isMounted('updates')" class="grid gap-4 border-t border-slate-100 p-3 sm:p-4 lg:grid-cols-[1fr_auto] lg:items-center lg:p-4">
          <div class="min-w-0">
            <p class="text-sm font-medium text-slate-700">{{ updateState.message }}</p>
            <p v-if="updateState.latestVersion" class="mt-2 text-xs text-slate-500">{{ L("最新版本 {version}", "Latest version {version}", { version: updateState.latestVersion }) }}{{ updateState.assetName ? ` · ${updateState.assetName}` : "" }}</p>
            <p v-if="updateRequiresWebUIDeployGuide && updateState.dockerImage" class="mt-2 break-all font-mono text-xs text-slate-500">{{ updateState.dockerImage }}</p>
            <p v-if="updateState.downloadPath" class="mt-2 break-all font-mono text-xs text-slate-500">{{ updateState.downloadPath }}</p>
            <p v-if="updatePlatformUnsupported" class="mt-2 text-xs text-amber-600">
              {{
                updateState.dockerImage
                  ? L("当前平台未提供可直接下载的安装包，请前往 GitHub 发行页查看或拉取上方 Docker 镜像更新。", "No direct installer is available for this platform. Check GitHub Releases or pull the Docker image above.")
                  : L("当前平台未提供可直接下载的安装包，请前往 GitHub 发行页查看。", "No direct installer is available for this platform. Check GitHub Releases.")
              }}
            </p>
            <p v-else-if="updateRequiresWebUIDeployGuide" class="mt-2 text-xs text-slate-500">{{ L("Linux WebUI 发行包仅提供下载；请解压后按 Docker Compose 或 `run-local.sh` 的方式手动部署。", "Linux WebUI packages are download-only; extract and deploy manually via Docker Compose or `run-local.sh`.") }}</p>
            <p v-else-if="updateRequiresManualInstall" class="mt-2 text-xs text-slate-500">{{ L("当前平台未触发自动覆盖安装；请在下载完成后按系统提示手动安装或替换现有文件。", "Automatic overwrite is not supported on this platform; install or replace the binary manually after download.") }}</p>
            <div v-if="updateProgressVisible" class="mt-3 space-y-1.5">
              <div class="dashboard-progress-track h-2.5 overflow-hidden rounded-full bg-slate-200">
                <div
                  class="h-full rounded-full bg-primary transition-transform duration-200"
                  :class="updateProgressIndeterminate ? 'w-1/2 animate-pulse' : 'w-full origin-left'"
                  :style="updateProgressIndeterminate ? undefined : { transform: `scaleX(${Math.max(0, Math.min(100, updateState.progressPercent)) / 100})` }"
                ></div>
              </div>
              <div class="flex items-center justify-between gap-2 text-xs text-slate-500">
                <span>{{ updateProgressBytesLabel }}</span>
                <span class="font-mono font-medium">{{ updateProgressPercentLabel }}</span>
              </div>
            </div>
          </div>
          <div class="grid gap-2 sm:flex sm:flex-wrap sm:justify-end sm:gap-3">
            <button type="button" class="ui-button ui-button-ghost" :disabled="loading || updateState.status === 'checking'" @click="$emit('check-update')">
              <PhArrowsClockwise size="18" />
              {{ L("检查更新", "Check Updates") }}
            </button>
            <button type="button" class="ui-button ui-button-primary" :disabled="loading || !updateState.updateAvailable || !updateState.platformSupported || updateState.installing" @click="$emit('install-update')">
              <PhDownload size="18" />
              {{ updatePlatformUnsupported ? L("当前平台暂不支持直装", "Unsupported Platform") : updateRequiresManualInstall ? L("下载更新包", "Download Package") : L("下载并安装", "Download & Install") }}
            </button>
            <button type="button" class="ui-button ui-button-ghost" :disabled="loading" @click="$emit('open-release-page')">
              <PhArrowSquareOut size="18" />
              {{ L("发行页", "Releases") }}
            </button>
          </div>
          <div class="lg:col-span-2 grid gap-3 border-t border-slate-100 pt-3 sm:grid-cols-[minmax(0,1fr)_auto] sm:items-center">
            <button type="button" class="flex w-full items-center justify-between gap-4 rounded-xl border border-slate-200 bg-slate-50/70 px-4 py-3 text-left" @click="settings.autoCheckUpdates = !settings.autoCheckUpdates">
              <span class="min-w-0">
                <span class="block text-sm font-medium text-slate-700">{{ L("启动时自动检查更新（仅稳定版本）", "Check for updates on startup (stable only)") }}</span>
                <span class="text-xs text-slate-400">{{ L("发现新的正式发行版时弹窗提醒；自动忽略草稿与预发布版本。", "Prompts when a new stable release is found; ignores drafts and prereleases.") }}</span>
              </span>
              <span class="relative inline-flex h-6 w-11 shrink-0 items-center rounded-full transition" :class="settings.autoCheckUpdates ? 'bg-primary' : 'bg-slate-300'">
                <span class="absolute left-[2px] top-[2px] h-5 w-5 rounded-full bg-white shadow transition" :class="settings.autoCheckUpdates ? 'translate-x-5' : 'translate-x-0'"></span>
              </span>
            </button>
            <div v-if="settings.skippedUpdateVersion.trim()" class="flex items-center justify-between gap-2 rounded-xl border border-slate-200 bg-slate-50 px-3 py-2 text-xs text-slate-600">
              <span>{{ L("已跳过版本：", "Skipped version: ") }}<strong class="font-mono text-slate-800">{{ settings.skippedUpdateVersion }}</strong></span>
              <button type="button" class="ui-button ui-button-ghost px-2 py-1 text-xs" @click="settings.skippedUpdateVersion = ''">{{ L("清除", "Clear") }}</button>
            </div>
          </div>
        </div>
      </details>

      <details v-if="!isMobileNativeApp" :open="sections.isOpen('viewport')" class="border-b border-slate-200 last:border-b-0" @toggle="sections.syncOpen('viewport', $event)">
        <summary class="settings-summary flex cursor-pointer items-center justify-between gap-3 bg-slate-50/70 px-4 py-2.5 transition hover:bg-slate-100/70 sm:px-5 sm:py-3 lg:px-5 lg:py-2.5">
          <div class="min-w-0">
            <h3 class="flex items-center text-sm font-semibold text-slate-800 sm:text-lg">
              <PhGauge class="mr-2 shrink-0 text-primary" size="20" weight="fill" />
              {{ L("UI尺寸设置", "UI Viewport") }}
            </h3>
          </div>
          <div class="flex shrink-0 items-center gap-3">
            <span class="ui-pill ui-pill-subtle">{{ viewportSummaryLabel }}</span>
            <PhCaretDown class="text-slate-400 transition" :class="sections.isOpen('viewport') ? 'rotate-180' : ''" size="18" />
          </div>
        </summary>
        <div v-if="sections.isMounted('viewport')" class="space-y-4 border-t border-slate-100 p-3 sm:p-4 lg:p-4">
          <div class="grid gap-3 md:grid-cols-2 xl:grid-cols-3">
            <button
              v-for="preset in viewportPresets"
              :key="preset.id"
              type="button"
              class="rounded-xl border px-4 py-3 text-left transition disabled:cursor-not-allowed disabled:opacity-60 lg:px-3 lg:py-2.5"
              :class="isViewportPresetActive(preset) ? 'border-primary bg-indigo-50 text-slate-800 shadow-sm' : 'border-slate-200 bg-white text-slate-600 hover:border-slate-300'"
              :disabled="isViewportPresetDisabled(preset)"
              @click="$emit('apply-viewport-preset', preset.id)"
            >
              <span class="flex items-center justify-between gap-3">
                <span class="font-mono text-sm font-semibold">{{ preset.label }}</span>
                <span class="ui-pill ui-pill-subtle">{{ viewportPresetShellLabel(preset) }}</span>
              </span>
              <span class="mt-2 block text-xs text-slate-500">{{ viewportPresetDescription(preset) }}</span>
            </button>
          </div>
        </div>
      </details>

      <details :open="sections.isOpen('appearance')" class="border-b border-slate-200 last:border-b-0" @toggle="sections.syncOpen('appearance', $event)">
        <summary class="settings-summary flex cursor-pointer items-center justify-between gap-3 bg-slate-50/70 px-4 py-2.5 transition hover:bg-slate-100/70 sm:px-5 sm:py-3 lg:px-5 lg:py-2.5">
          <h3 class="flex min-w-0 items-center text-sm font-semibold text-slate-800 sm:text-lg">
            <PhMoon class="mr-2 shrink-0 text-slate-600" size="20" weight="fill" />
            {{ L("外观与自动主题", "Language & Appearance") }}
          </h3>
          <div class="flex shrink-0 items-center gap-3">
            <span class="ui-pill ui-pill-subtle">{{ themeSummaryLabel }}</span>
            <PhCaretDown class="text-slate-400 transition" :class="sections.isOpen('appearance') ? 'rotate-180' : ''" size="18" />
          </div>
        </summary>
        <div v-if="sections.isMounted('appearance')" class="space-y-4 border-t border-slate-100 p-3 sm:p-4 lg:p-4">
          <div class="grid gap-4 md:grid-cols-2">
            <label class="block min-w-0">
              <span class="ui-label">{{ L("界面语言", "Interface Language") }}</span>
              <select v-model="settings.language" class="ui-field" @change="applyLanguagePreference(settings.language)">
                <option value="auto">{{ L("跟随系统", "Auto (System)") }}</option>
                <option value="zh-CN">简体中文</option>
                <option value="en-US">English</option>
              </select>
              <span class="mt-1.5 block text-xs text-slate-500">{{ L("默认跟随操作系统或浏览器语言，也可手动固定。", "Follows your OS or browser language by default, or set manually.") }}</span>
            </label>
            <label class="block min-w-0">
              <span class="ui-label">{{ L("主题模式", "Theme Mode") }}</span>
              <select v-model="settings.themeMode" class="ui-field">
                <option value="auto_system_time">{{ L("跟随系统，失败时按时间", "Follow System, Fallback to Schedule") }}</option>
                <option value="auto_time">{{ L("按本地时间自动切换", "Switch by Local Time") }}</option>
                <option value="light">{{ L("固定浅色", "Always Light") }}</option>
                <option value="dark">{{ L("固定深色", "Always Dark") }}</option>
              </select>
              <span class="mt-1.5 block text-xs text-slate-500">{{ L("“跟随系统”优先监听系统深浅色，失败时按时间兜底。", '"Follow System" listens to OS appearance and falls back to schedule.') }}</span>
            </label>
          </div>
          <div class="grid gap-4 md:grid-cols-3">
            <label class="block min-w-0">
              <span class="ui-label">{{ L("浅色开始时间", "Light Mode Start") }}</span>
              <input v-model="settings.themeLightStart" type="time" class="ui-field" />
            </label>
            <label class="block min-w-0">
              <span class="ui-label">{{ L("深色开始时间", "Dark Mode Start") }}</span>
              <input v-model="settings.themeDarkStart" type="time" class="ui-field" />
            </label>
            <label class="block min-w-0">
              <span class="mb-1 flex items-center justify-between gap-2">
                <span class="ui-label mb-0">{{ L("UTC 偏移（分钟）", "UTC Offset (minutes)") }}</span>
                <span class="font-mono text-xs font-semibold text-slate-600">{{ utcOffsetLabel }}</span>
              </span>
              <input v-model.number="settings.utcOffsetMinutes" min="-720" max="840" step="15" type="number" class="ui-field" />
              <span class="mt-1.5 block text-xs text-slate-500">{{ L("默认 UTC+8 为 480，用于时间显示与定时切换。", "Default UTC+8 is 480; used for timestamps and scheduled switching.") }}</span>
            </label>
          </div>
        </div>
      </details>

      <details :open="sections.isOpen('colo')" class="border-b border-slate-200 last:border-b-0" @toggle="sections.syncOpen('colo', $event)">
        <summary class="settings-summary flex cursor-pointer items-center justify-between gap-3 bg-slate-50/70 px-4 py-2.5 transition hover:bg-slate-100/70 sm:px-5 sm:py-3 lg:px-5 lg:py-2.5">
          <h3 class="flex min-w-0 items-center text-sm font-semibold text-slate-800 sm:text-lg">
            <PhGlobeHemisphereWest class="mr-2 shrink-0 text-slate-600" size="20" />
            {{ L("COLO 词典", "COLO Dictionary") }}
          </h3>
          <div class="flex shrink-0 items-center gap-3">
            <span class="ui-pill ui-pill-subtle">{{ coloDictionaryUpdating ? L("拉取中", "Fetching") : coloDictionaryProcessing ? L("处理中", "Processing") : L("综合 {rows} 行", "Combined {rows} rows", { rows: coloDictionaryStatus?.colo_rows || 0 }) }}</span>
            <PhCaretDown class="text-slate-400 transition" :class="sections.isOpen('colo') ? 'rotate-180' : ''" size="18" />
          </div>
        </summary>
        <div v-if="sections.isMounted('colo')" class="space-y-4 border-t border-slate-100 p-3 sm:p-4 lg:p-4">
          <div class="grid gap-2 sm:flex sm:flex-wrap sm:gap-3">
            <button type="button" class="ui-button ui-button-secondary" :disabled="coloDictionaryUpdating" @click="$emit('refresh-colo-dictionary')">
              <PhArrowsClockwise size="18" />
              {{ coloDictionaryUpdating ? L("拉取中", "Fetching") : L("更新词典", "Update Dictionary") }}
            </button>
            <button type="button" class="ui-button ui-button-primary" :disabled="coloDictionaryProcessing" @click="$emit('process-colo-dictionary')">
              <PhArrowsClockwise size="18" />
              {{ coloDictionaryProcessing ? L("处理中", "Processing") : L("处理词典", "Process Dictionary") }}
            </button>
          </div>
          <p class="text-xs text-slate-500">{{ L("可选功能：更新 Cloudflare 节点名称，用于输入源 COLO 预筛、国家/COLO 筛选和 MICS 抽样。普通测速不需要设置这里。", "Optional: updates Cloudflare colo names for source COLO precheck, region/COLO filtering, and MICS sampling. Not required for normal probing.") }}</p>
          <div class="grid gap-3 rounded-xl border border-slate-200 bg-white p-4 text-sm text-slate-600 sm:grid-cols-3 xl:grid-cols-6">
            <div>
              <p class="text-xs font-semibold text-slate-500">GEOFEED</p>
              <p class="mt-2 text-base font-semibold text-slate-800">{{ coloDictionaryStatus?.geofeed_rows || 0 }}</p>
            </div>
            <div>
              <p class="text-xs font-semibold text-slate-500">{{ L("综合", "Combined") }}</p>
              <p class="mt-2 text-base font-semibold text-slate-800">{{ coloDictionaryStatus?.colo_rows || 0 }}</p>
            </div>
            <div>
              <p class="text-xs font-semibold text-slate-500">IPv4</p>
              <p class="mt-2 text-base font-semibold text-slate-800">{{ coloDictionaryStatus?.colo_ipv4_rows || 0 }}</p>
            </div>
            <div>
              <p class="text-xs font-semibold text-slate-500">IPv6</p>
              <p class="mt-2 text-base font-semibold text-slate-800">{{ coloDictionaryStatus?.colo_ipv6_rows || 0 }}</p>
            </div>
            <div>
              <p class="text-xs font-semibold text-slate-500">{{ L("未覆盖", "Unmatched") }}</p>
              <p class="mt-2 text-base font-semibold text-slate-800">{{ coloDictionaryStatus?.unmatched_rows || 0 }}</p>
            </div>
            <div>
              <p class="text-xs font-semibold text-slate-500">{{ L("更新时间", "Updated At") }}</p>
              <p class="mt-2 break-all text-xs text-slate-700">{{ coloDictionaryUpdatedAt }}</p>
            </div>
          </div>
          <div class="space-y-1 text-xs text-slate-500">
            <p class="break-all">GEOFEED: {{ coloDictionaryStatus?.geofeed_path || "local-ip-ranges.csv" }}</p>
            <p class="break-all">{{ L("综合：", "Combined: ") }}{{ coloDictionaryStatus?.colo_path || "cloudflare-colos.csv" }}</p>
            <p class="break-all">IPv4: {{ coloDictionaryStatus?.colo_ipv4_path || "cloudflare-colos-ipv4.csv" }}</p>
            <p class="break-all">IPv6: {{ coloDictionaryStatus?.colo_ipv6_path || "cloudflare-colos-ipv6.csv" }}</p>
            <p>{{ L("更新词典只拉取原始文件；处理词典会读取本地文件生成综合、IPv4、IPv6 COLO。未覆盖仅表示 GEOFEED 行暂未派生出 COLO，不代表测速失败。", "Update only downloads raw files; Process generates combined, IPv4, and IPv6 COLO CSVs. Unmatched rows do not affect probing.") }}</p>
          </div>
        </div>
      </details>

      <details :open="sections.isOpen('hideUi')" class="border-b border-slate-200 last:border-b-0" @toggle="sections.syncOpen('hideUi', $event)">
        <summary class="settings-summary flex cursor-pointer items-center justify-between gap-3 bg-slate-50/70 px-4 py-2.5 transition hover:bg-slate-100/70 sm:px-5 sm:py-3 lg:px-5 lg:py-2.5">
          <h3 class="flex min-w-0 items-center text-sm font-semibold text-slate-800 sm:text-lg">
            <PhEyeSlash class="mr-2 shrink-0 text-slate-600" size="20" />
            {{ L("隐藏界面", "Visibility") }}
          </h3>
          <div class="flex shrink-0 items-center gap-3">
            <span class="ui-pill ui-pill-subtle">{{ settings.hideDnsView ? L("已隐藏 DNS", "DNS Hidden") : L("全部显示", "All Visible") }}</span>
            <PhCaretDown class="text-slate-400 transition" :class="sections.isOpen('hideUi') ? 'rotate-180' : ''" size="18" />
          </div>
        </summary>
        <div v-if="sections.isMounted('hideUi')" class="border-t border-slate-100 p-3 sm:p-4 lg:p-4">
          <button type="button" class="flex w-full items-center justify-between gap-4 rounded-xl border border-slate-200 bg-slate-50/70 px-4 py-3 text-left" role="switch" :aria-checked="settings.hideDnsView" @click="settings.hideDnsView = !settings.hideDnsView">
            <span class="min-w-0">
              <span class="block text-sm font-medium text-slate-700">{{ L("隐藏 DNS 记录读取页面", "Hide DNS Records Page") }}</span>
              <span class="text-xs text-slate-400">{{ L("开启后从侧边栏与底部导航中隐藏“DNS 读取”页面；可在通用设置随时重新显示。", "Hides the DNS Records tab from sidebar and bottom navigation; re-enable anytime in General settings.") }}</span>
            </span>
            <span class="relative inline-flex h-6 w-11 shrink-0 items-center rounded-full transition" :class="settings.hideDnsView ? 'bg-primary' : 'bg-slate-300'">
              <span class="absolute left-[2px] top-[2px] h-5 w-5 rounded-full bg-white shadow transition" :class="settings.hideDnsView ? 'translate-x-5' : 'translate-x-0'"></span>
            </span>
          </button>
        </div>
      </details>
    </div>
  </section>
</template>
