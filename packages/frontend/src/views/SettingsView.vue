<script setup vapor lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref } from "vue";
import IconPhMagnifyingGlass from "~icons/ph/magnifying-glass";
import IconPhX from "~icons/ph/x";
import "../components/settings/settings-layout.css";
import type { AndroidBatteryStatus, AndroidKeepAliveStatus, AndroidNotificationPermissionStatus, AppInfo, ColoDictionaryStatus, DNSSubdomainSnapshot, ProbeResult, SchedulerStatus, StorageStatus } from "../lib/bridge";
import type { SettingsForm } from "../lib/config/settingsForm";
import type { ViewportPreset, ViewportSize } from "../lib/app/types";
import type { SettingsSectionController, SettingsSectionKey, SettingsTimestampFormatOptions, SettingsUpdateState } from "../components/settings/types";
import { useSettingsSections } from "../components/settings/useSettingsSections";
import { registerAndroidBackHandler, runAndroidSubLayers } from "../composables/useAndroidBackHandler";
import { isImeComposing } from "../lib/app/ime";
import { L } from "../lib/i18n";
import SettingsAboutDomain from "../components/settings/SettingsAboutDomain.vue";
import SettingsAutomationDomain from "../components/settings/SettingsAutomationDomain.vue";
import SettingsGeneralDomain from "../components/settings/SettingsGeneralDomain.vue";
import SettingsNetworkDomain from "../components/settings/SettingsNetworkDomain.vue";
import SettingsNotifyDomain from "../components/settings/SettingsNotifyDomain.vue";
import SettingsSecurityDomain from "../components/settings/SettingsSecurityDomain.vue";
import SettingsStorageDomain from "../components/settings/SettingsStorageDomain.vue";
import UiChip from "../components/ui/UiChip.vue";

const props = defineProps<{
  appInfo: AppInfo;
  checkingStorageHealth?: boolean;
  cleaningStorage?: boolean;
  coloDictionaryProcessing: boolean;
  coloDictionaryStatus: ColoDictionaryStatus | null;
  coloDictionaryUpdating: boolean;
  dnsSubdomainErrors: Record<string, string>;
  dnsSubdomains: Record<string, DNSSubdomainSnapshot[]>;
  dnsSubdomainsLoading: Record<string, boolean>;
  loading: boolean;
  formatTimestamp: (value: string, options?: SettingsTimestampFormatOptions) => string;
  githubTesting: boolean;
  telegramTesting: boolean;
  maskedTokenHint: string;
  platform: "desktop" | "mobile";
  resultRows?: ProbeResult[];
  dohTesting: boolean;
  dohTestResult: { message: string; ok: boolean } | null;
  androidBatteryStatus?: AndroidBatteryStatus | null;
  androidKeepAliveStatus?: AndroidKeepAliveStatus | null;
  androidNotificationStatus?: AndroidNotificationPermissionStatus | null;
  settings: SettingsForm;
  schedulerStatus: SchedulerStatus | null;
  storage: StorageStatus | null;
  updateState: SettingsUpdateState;
  viewportAdaptiveActive: boolean;
  viewportPresets: ViewportPreset[];
  viewportRuntimeSupported: boolean;
  viewportSize: ViewportSize;
  viewportSwitching: boolean;
  timeZoneLabel: string;
  schedulerRunningLevel?: string | null;
}>();

defineEmits<{
  (event: "apply-viewport-preset", presetId: string): void;
  (event: "open-battery-settings", mode: "request" | "settings" | "details"): void;
  (event: "set-keep-alive-enabled", enabled: boolean): void;
  (event: "open-notification-settings"): void;
  (event: "request-notification-permission"): void;
  (event: "backup-config-webdav"): void;
  (event: "check-storage-health"): void;
  (event: "cleanup-storage"): void;
  (event: "check-update"): void;
  (event: "export-config"): void;
  (event: "export-debug-log"): void;
  (event: "export-diagnostic-package"): void;
  (event: "import-config"): void;
  (event: "load-dns-subdomains", providerId: string): void;
  (event: "open-log-directory"): void;
  (event: "open-storage-dir"): void;
  (event: "open-release-page"): void;
  (event: "auto-save"): void;
  (event: "select-export-target"): void;
  (event: "scheduler-daily-times-blur", level?: "level2" | "level3"): void;
  (event: "run-scheduler-level", level: string): void;
  (event: "restore-config-webdav"): void;
  (event: "test-webdav"): void;
  (event: "test-doh"): void;
  (event: "test-github-export"): void;
  (event: "test-telegram-notification"): void;
  (event: "install-update"): void;
  (event: "process-colo-dictionary"): void;
  (event: "refresh-colo-dictionary"): void;
}>();

const settingsRootRef = ref<HTMLElement | null>(null);
const { clearHelp, closeLatestSection, isMounted, isOpen, open, pinnedHelpSection, syncOpen, toggleHelp } = useSettingsSections({
  isSectionVisible: (section) => !(section === "viewport" && (props.appInfo.platform === "android" || props.appInfo.platform === "ios")),
});
const sections = computed<SettingsSectionController>(() => ({
  isMounted,
  isOpen,
  open,
  pinnedHelpSection: pinnedHelpSection.value,
  syncOpen,
  toggleHelp,
}));

const searchQuery = ref("");
const searchCatalog = computed<Array<{ key: SettingsSectionKey; keywords: string; label: string }>>(() => [
  { key: "updates", label: L("检查更新", "Updates"), keywords: "update version release github 更新 版本" },
  { key: "viewport", label: L("窗口尺寸", "Viewport"), keywords: "viewport window size 窗口 尺寸 分辨率" },
  { key: "appearance", label: L("外观与自动主题", "Appearance & Theme"), keywords: "theme dark light language 外观 主题 深色 浅色 语言 隐藏" },
  { key: "visualGuides", label: L("可视图样", "Visual Guides"), keywords: "visual guide diagram chart axis slider histogram 可视图样 图样 区间 滑块 时间轴 直方图" },
  { key: "colo", label: L("COLO 词典", "COLO Dictionary"), keywords: "colo geofeed dictionary 地区 词典 机场" },
  { key: "hideUi", label: L("界面显示", "UI Visibility"), keywords: "hide dns ui 隐藏 界面" },
  { key: "storage", label: L("储存空间", "Storage"), keywords: "storage disk cleanup 储存 清理 目录" },
  { key: "backup", label: L("配置导入导出与 WebDAV", "Backup & WebDAV"), keywords: "backup zip webdav import export 备份 导入 导出 还原" },
  { key: "dns", label: L("DNS 与 ECH", "DNS & ECH"), keywords: "doh ech dns 解析 加密" },
  { key: "tls", label: L("TLS 证书校验", "TLS Verification"), keywords: "tls ssl cert sni 证书 校验" },
  { key: "sources", label: L("输入源行为", "Source Behavior"), keywords: "source auto detect name 输入源 识别 名称" },
  { key: "probe", label: L("探测策略", "Probe Strategy"), keywords: "probe tcp trace speed 429 mcis mics 1034 colo latency loss 延迟 丢包 抖动 并发 超时 测速 url 轮换" },
  { key: "cloudflare", label: L("DNS 推送平台", "DNS Providers"), keywords: "cloudflare aliyun dnspod dnshe routing cname token zone 分流 推送 域名" },
  { key: "github", label: L("GitHub 配置", "GitHub Export"), keywords: "github pat csv txt repo 仓库" },
  { key: "export", label: L("导出设置", "Export Settings"), keywords: "export csv dir path saf 导出 目录 文件名" },
  { key: "postPush", label: L("测速后自动推送", "Post-probe Auto Push"), keywords: "auto push post probe 自动推送" },
  { key: "canaryOps", label: L("自动运维", "Automation"), keywords: "canary scheduler cron 定时 运维 巡检 补货 高峰" },
  { key: "telegram", label: L("Telegram 通知", "Telegram Notify"), keywords: "telegram bot chat 通知" },
  { key: "webhook", label: L("Webhook / 邮件通知", "Webhook & Email"), keywords: "webhook dingtalk wecom email 钉钉 企业微信 邮件" },
  { key: "protection", label: L("安全与保活", "Security & Keep-Alive"), keywords: "battery keep alive notification 电池 保活 通知 权限" },
  { key: "debug", label: L("调试与日志", "Debug & Logs"), keywords: "debug log diagnostic jsonl 日志 诊断" },
  { key: "about", label: L("关于与许可", "About & License"), keywords: "about license gpl 关于 许可" },
]);

const searchMatches = computed(() => {
  const q = searchQuery.value.trim().toLowerCase();
  if (!q) return [];
  return searchCatalog.value
    .filter((item) => !(item.key === "viewport" && (props.appInfo.platform === "android" || props.appInfo.platform === "ios")))
    .filter((item) => item.label.toLowerCase().includes(q) || item.keywords.toLowerCase().includes(q))
    .slice(0, 8);
});

async function jumpToSection(key: SettingsSectionKey) {
  open(key);
  await nextTick();
  const root = settingsRootRef.value;
  if (!root) return;
  const openDetails = root.querySelector<HTMLElement>(`#settings-section-${key}`);
  if (openDetails) {
    openDetails.scrollIntoView({ behavior: "smooth", block: "start" });
    return;
  }
  const label = searchCatalog.value.find((item) => item.key === key)?.label || "";
  const match = Array.from(root.querySelectorAll<HTMLElement>("details > summary")).find((el) => el.textContent?.includes(label));
  match?.scrollIntoView({ behavior: "smooth", block: "start" });
}
function isDetailsVisibleOpen(el: HTMLDetailsElement): boolean {
  if (!el.open) {
    return false;
  }
  return el.parentElement?.closest("details:not([open])") === null;
}

function closeLastOpenDetails(selector: string): boolean {
  const root = settingsRootRef.value;
  if (!root) {
    return false;
  }
  const openDetails = Array.from(root.querySelectorAll<HTMLDetailsElement>(selector)).filter(isDetailsVisibleOpen);
  const target = openDetails[openDetails.length - 1];
  if (!target) {
    return false;
  }
  target.open = false;
  return true;
}

function handleSettingsAndroidBack(): boolean {
  if (clearHelp()) {
    return true;
  }
  if (closeLastOpenDetails("details.probe-hint[open]")) {
    return true;
  }
  if (runAndroidSubLayers("settings")) {
    return true;
  }
  if (closeLastOpenDetails("details.probe-stage[open]")) {
    return true;
  }
  return closeLatestSection();
}

function handleSettingsKeydown(event: KeyboardEvent) {
  if (!isImeComposing(event) && event.key === "Escape" && pinnedHelpSection.value) {
    event.preventDefault();
    clearHelp();
  }
}

function handleSettingsPointerDown(event: PointerEvent) {
  if (!pinnedHelpSection.value) {
    return;
  }
  const target = event.target;
  if (target instanceof Element && target.closest(".settings-domain-title-wrap")) {
    return;
  }
  clearHelp();
}

function handleSettingsScroll() {
  if (pinnedHelpSection.value) {
    clearHelp();
  }
}

let unregisterAndroidBack: (() => void) | null = null;
onMounted(() => {
  window.addEventListener("keydown", handleSettingsKeydown, true);
  window.addEventListener("pointerdown", handleSettingsPointerDown, true);
  window.addEventListener("scroll", handleSettingsScroll, true);
  unregisterAndroidBack = registerAndroidBackHandler("settings", handleSettingsAndroidBack);
});
onBeforeUnmount(() => {
  window.removeEventListener("keydown", handleSettingsKeydown, true);
  window.removeEventListener("pointerdown", handleSettingsPointerDown, true);
  window.removeEventListener("scroll", handleSettingsScroll, true);
  unregisterAndroidBack?.();
  unregisterAndroidBack = null;
});
</script>

<template>
  <section ref="settingsRootRef" class="settings-view-root" :class="platform === 'desktop' ? 'space-y-4' : 'space-y-3'" @change="$emit('auto-save')" @click="$emit('auto-save')" @focusout="$emit('auto-save')">
    <div class="rounded-card border border-line bg-surface p-2.5 shadow-sm transition focus-within:border-primary focus-within:ring-2 focus-within:ring-focus" @click.stop>
      <div class="relative flex items-center">
        <IconPhMagnifyingGlass width="15" height="15" class="pointer-events-none absolute left-3 text-ink-muted" aria-hidden="true" />
        <input
          v-model="searchQuery"
          type="search"
          class="block h-9 w-full min-w-0 border-0 bg-transparent pr-8 pl-9 text-xs text-ink outline-none placeholder:text-ink-faint"
          :placeholder="L('快速定位设置项（例如：429、1034、WebDAV、丢包、TLS、分流）', 'Jump to setting (e.g. 429, 1034, WebDAV, loss, TLS, routing)')"
          :aria-label="L('搜索设置项', 'Search settings')"
        />
        <button v-if="searchQuery" type="button" class="absolute right-2 rounded p-1 text-ink-muted hover:text-ink" :aria-label="L('清空搜索', 'Clear search')" @click="searchQuery = ''">
          <IconPhX width="13" height="13" aria-hidden="true" />
        </button>
      </div>
      <div v-if="searchQuery.trim()" class="mt-2 flex flex-wrap gap-1.5">
        <span v-if="searchMatches.length === 0" class="px-1 text-xs text-ink-muted">{{ L("未找到匹配的设置分区。", "No matching settings sections.") }}</span>
        <UiChip v-for="match in searchMatches" :key="match.key" @click="jumpToSection(match.key)">{{ match.label }}</UiChip>
      </div>
    </div>

    <SettingsGeneralDomain
      :app-info="appInfo"
      :colo-dictionary-processing="coloDictionaryProcessing"
      :colo-dictionary-status="coloDictionaryStatus"
      :colo-dictionary-updating="coloDictionaryUpdating"
      :format-timestamp="formatTimestamp"
      :loading="loading"
      :platform="platform"
      :sections="sections"
      :settings="settings"
      :update-state="updateState"
      :time-zone-label="timeZoneLabel"
      :viewport-adaptive-active="viewportAdaptiveActive"
      :viewport-presets="viewportPresets"
      :viewport-runtime-supported="viewportRuntimeSupported"
      :viewport-size="viewportSize"
      :viewport-switching="viewportSwitching"
      @apply-viewport-preset="$emit('apply-viewport-preset', $event)"
      @check-update="$emit('check-update')"
      @install-update="$emit('install-update')"
      @open-release-page="$emit('open-release-page')"
      @process-colo-dictionary="$emit('process-colo-dictionary')"
      @refresh-colo-dictionary="$emit('refresh-colo-dictionary')"
    />

    <SettingsStorageDomain
      :checking-storage-health="checkingStorageHealth"
      :cleaning-storage="cleaningStorage"
      :format-timestamp="formatTimestamp"
      :loading="loading"
      :sections="sections"
      :settings="settings"
      :storage="storage"
      @backup-config-webdav="$emit('backup-config-webdav')"
      @check-storage-health="$emit('check-storage-health')"
      @cleanup-storage="$emit('cleanup-storage')"
      @export-config="$emit('export-config')"
      @import-config="$emit('import-config')"
      @open-storage-dir="$emit('open-storage-dir')"
      @restore-config-webdav="$emit('restore-config-webdav')"
      @test-webdav="$emit('test-webdav')"
    />

    <SettingsNetworkDomain
      :app-info="appInfo"
      :dns-subdomain-errors="dnsSubdomainErrors"
      :dns-subdomains="dnsSubdomains"
      :dns-subdomains-loading="dnsSubdomainsLoading"
      :doh-test-result="dohTestResult"
      :doh-testing="dohTesting"
      :format-timestamp="formatTimestamp"
      :github-testing="githubTesting"
      :loading="loading"
      :result-rows="resultRows"
      :sections="sections"
      :settings="settings"
      @load-dns-subdomains="$emit('load-dns-subdomains', $event)"
      @test-doh="$emit('test-doh')"
      @test-github-export="$emit('test-github-export')"
    />

    <SettingsAutomationDomain
      :app-info="appInfo"
      :format-timestamp="formatTimestamp"
      :scheduler-running-level="schedulerRunningLevel ?? null"
      :scheduler-status="schedulerStatus"
      :sections="sections"
      :settings="settings"
      @run-scheduler-level="$emit('run-scheduler-level', $event)"
      @scheduler-daily-times-blur="$emit('scheduler-daily-times-blur', $event)"
      @select-export-target="$emit('select-export-target')"
    />

    <SettingsNotifyDomain :loading="loading" :sections="sections" :settings="settings" :telegram-testing="telegramTesting" @test-telegram-notification="$emit('test-telegram-notification')" />

    <SettingsSecurityDomain
      :android-battery-status="androidBatteryStatus"
      :android-keep-alive-status="androidKeepAliveStatus"
      :android-notification-status="androidNotificationStatus"
      :loading="loading"
      :masked-token-hint="maskedTokenHint"
      :platform="platform"
      :sections="sections"
      :settings="settings"
      @export-debug-log="$emit('export-debug-log')"
      @export-diagnostic-package="$emit('export-diagnostic-package')"
      @open-battery-settings="$emit('open-battery-settings', $event)"
      @open-log-directory="$emit('open-log-directory')"
      @open-notification-settings="$emit('open-notification-settings')"
      @request-notification-permission="$emit('request-notification-permission')"
      @set-keep-alive-enabled="$emit('set-keep-alive-enabled', $event)"
    />

    <SettingsAboutDomain :app-info="appInfo" :sections="sections" />
  </section>
</template>
