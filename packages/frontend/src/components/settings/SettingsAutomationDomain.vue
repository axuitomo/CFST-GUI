<script setup vapor lang="ts">
import { computed } from "vue";
import IconPhArrowSquareOutFill from "~icons/ph/arrow-square-out-fill";
import IconPhCaretDown from "~icons/ph/caret-down";
import IconPhDownload from "~icons/ph/download";
import IconPhFolderOpen from "~icons/ph/folder-open";
import IconPhQuestion from "~icons/ph/question";
import type { AppInfo, SchedulerStatus } from "../../lib/bridge";
import type { SettingsForm } from "../../lib/config/settingsForm";
import { L } from "../../lib/i18n";
import type { SettingsSectionController, SettingsTimestampFormatOptions } from "./types";
import SettingsCanaryOpsSection from "./SettingsCanaryOpsSection.vue";
import UiBadge from "../ui/UiBadge.vue";
import UiButton from "../ui/UiButton.vue";

const props = defineProps<{
  appInfo: AppInfo;
  formatTimestamp: (value: string, options?: SettingsTimestampFormatOptions) => string;
  schedulerRunningLevel?: string | null;
  schedulerStatus: SchedulerStatus | null;
  sections: SettingsSectionController;
  settings: SettingsForm;
}>();

defineEmits<{
  (event: "run-scheduler-level", level: string): void;
  (event: "scheduler-daily-times-blur", level?: "level2" | "level3"): void;
  (event: "select-export-target"): void;
}>();

const isAndroidApp = computed(() => props.appInfo.platform === "android");
const isIOSApp = computed(() => props.appInfo.platform === "ios");

const postPushSummaryLabel = computed(() => {
  const dns = props.settings.postProbePushCloudflareEnabled;
  const github = props.settings.postProbePushGitHubEnabled;
  if (dns && github) return "DNS + GitHub";
  if (dns) return L("已启用 DNS", "DNS Enabled");
  if (github) return L("已启用 GitHub", "GitHub Enabled");
  return L("未启用", "Disabled");
});

const exportTargetPlaceholder = computed(() => {
  if (props.settings.exportTargetUri.trim()) return props.settings.exportTargetUri.trim();
  return L("默认", "Default");
});

const exportTargetDisplay = computed(() => {
  const uri = props.settings.exportTargetUri.trim();
  if (uri) {
    if (isAndroidApp.value) return L("Android SAF 导出目录：{uri}", "Android SAF Export Directory: {uri}", { uri });
    if (isIOSApp.value) return L("已选导出目录：{uri}", "Selected Export Directory: {uri}", { uri });
    return L("导出目录：{uri}", "Export Directory: {uri}", { uri });
  }
  if (props.settings.exportTargetDir.trim()) return L("当前导出目录：{dir}", "Current Export Directory: {dir}", { dir: props.settings.exportTargetDir.trim() });
  return isAndroidApp.value ? L("尚未选择 Android SAF 导出目录", "Android SAF export directory not selected") : L("当前导出目录：应用默认导出目录", "Current Export Directory: Default app export directory");
});
</script>

<template>
  <section class="settings-domain">
    <div class="settings-domain-header">
      <div class="settings-domain-title-wrap" :class="{ pinned: sections.pinnedHelpSection === 'automation' }">
        <h3 class="settings-domain-title flex items-center">
          {{ L("自动化与导出", "Automation & Export") }}
          <button type="button" class="settings-help-btn" :aria-label="L('查看说明', 'Show description')" @click="sections.toggleHelp('automation')">
            <IconPhQuestion width="13" height="13" aria-hidden="true" />
          </button>
        </h3>
        <p class="settings-domain-copy">{{ L("配置自动运维、结果导出与 DNS 自动推送。", "Configure automation, result export, and automatic DNS push.") }}</p>
      </div>
    </div>
    <div class="overflow-hidden rounded-card border border-line bg-surface shadow-sm">
      <SettingsCanaryOpsSection
        :app-info="appInfo"
        :format-timestamp="formatTimestamp"
        :running-level="schedulerRunningLevel ?? null"
        :scheduler-status="schedulerStatus"
        :sections="sections"
        :settings="settings"
        @run-scheduler-level="$emit('run-scheduler-level', $event)"
        @scheduler-daily-times-blur="$emit('scheduler-daily-times-blur', $event)"
      />
      <details id="settings-section-export" :open="sections.isOpen('export')" class="border-b border-line last:border-b-0" @toggle="sections.syncOpen('export', $event)">
        <summary class="settings-summary flex cursor-pointer items-center justify-between gap-3 bg-surface-soft px-4 py-2.5 transition hover:bg-surface-hover sm:px-5 sm:py-3 lg:px-5 lg:py-2.5">
          <h3 class="flex min-w-0 items-center text-sm font-semibold text-ink sm:text-lg">
            <IconPhDownload class="mr-2 shrink-0 text-ink-muted" width="20" height="20" aria-hidden="true" />
            {{ L("导出设置", "Export Settings") }}
          </h3>
          <div class="flex shrink-0 items-center gap-3">
            <UiBadge tone="info">{{ settings.exportOverwrite === "append" ? L("追加写入", "Append") : L("覆盖写出", "Overwrite") }}</UiBadge>
            <IconPhCaretDown class="text-ink-faint transition" :class="sections.isOpen('export') ? 'rotate-180' : ''" width="18" height="18" aria-hidden="true" />
          </div>
        </summary>
        <div v-if="sections.isMounted('export')" class="grid gap-4 border-t border-line-subtle p-3 sm:p-4 md:grid-cols-2 lg:p-4">
          <label class="md:col-span-2">
            <span class="ui-label">{{ L("导出目录", "Export Directory") }}</span>
            <div class="grid gap-2 sm:grid-cols-[minmax(0,1fr)_auto_auto] sm:gap-3">
              <input v-model="settings.exportTargetDir" :placeholder="exportTargetPlaceholder" type="text" class="ui-field" />
              <UiButton variant="ghost" class="px-4" @click.stop="$emit('select-export-target')">
                <IconPhFolderOpen width="18" height="18" aria-hidden="true" />
                {{ L("选择目录", "Browse") }}
              </UiButton>
              <UiButton
                variant="ghost"
                class="px-4"
                @click="
                  settings.exportTargetDir = '';
                  settings.exportTargetUri = '';
                "
              >
                {{ L("清除", "Clear") }}
              </UiButton>
            </div>
            <p class="mt-2 break-all text-xs text-ink-muted">{{ exportTargetDisplay }}</p>
            <p v-if="isAndroidApp" class="mt-1 text-xs text-ink-muted">{{ L("调试日志和诊断包导出时会单独选择目录，不受此 CSV 导出目录权限影响。", "Debug logs and diagnostic packages prompt separately and are unaffected by this directory.") }}</p>
          </label>
          <label>
            <span class="ui-label">{{ L("文件名", "File Name") }}</span>
            <input v-model="settings.exportFileName" type="text" class="ui-field" />
          </label>
          <label>
            <span class="ui-label">{{ L("文件名模板", "File Name Template") }}</span>
            <input v-model="settings.exportFileNameTemplate" placeholder="result-{date}-{profile}.csv" type="text" class="ui-field font-mono" />
            <p class="mt-2 text-xs text-ink-muted">{{ L("支持 {date}、{time}、{task_id}、{profile}；填写后优先于固定文件名。", "Supports {date}, {time}, {task_id}, {profile}; overrides fixed file name when set.") }}</p>
          </label>
          <label class="md:col-span-2">
            <span class="ui-label">{{ L("覆盖策略", "Overwrite Policy") }}</span>
            <select v-model="settings.exportOverwrite" class="ui-field">
              <option value="replace_on_start">{{ L("启动时覆盖", "Overwrite on Start") }}</option>
              <option value="append">{{ L("追加写入", "Append") }}</option>
            </select>
            <p class="mt-2 text-xs text-ink-muted">{{ L("追加写入会复用已有 CSV 表头，空文件会自动补表头。", "Append reuses existing CSV headers and writes a header for empty files.") }}</p>
          </label>
          <label>
            <span class="ui-label">{{ L("端口策略", "Port Column Policy") }}</span>
            <select v-model="settings.exportPortPolicy" class="ui-field">
              <option value="separate_column">{{ L("新增一列（独立测速端口列）", "Separate Port Column") }}</option>
              <option value="same_column">{{ L("与 IP 同列（IP:端口）", "Combine with IP (IP:Port)") }}</option>
            </select>
            <p class="mt-2 text-xs text-ink-muted">{{ L("控制 CSV 导出时测速端口的写入方式；与 IP 同列时 IPv6 自动使用 [IP]:端口。", "Controls how probe ports are exported to CSV; IPv6 uses [IP]:port when combined.") }}</p>
          </label>
          <label>
            <span class="ui-label">{{ L("CSV 编码", "CSV Encoding") }}</span>
            <select v-model="settings.exportCSVEncoding" class="ui-field">
              <option value="utf-8">UTF-8</option>
              <option value="utf-8-bom">UTF-8 with BOM</option>
            </select>
            <p class="mt-2 text-xs text-ink-muted">{{ L("BOM 只会写入新文件或空文件，追加到已有 CSV 时不会重复写入。", "BOM is written only to new or empty files, never when appending.") }}</p>
          </label>
        </div>
      </details>

      <details id="settings-section-postPush" :open="sections.isOpen('postPush')" class="border-b border-line last:border-b-0" @toggle="sections.syncOpen('postPush', $event)">
        <summary class="settings-summary flex cursor-pointer items-center justify-between gap-3 bg-surface-soft px-4 py-2.5 transition hover:bg-surface-hover sm:px-5 sm:py-3 lg:px-5 lg:py-2.5">
          <h3 class="flex min-w-0 items-center text-sm font-semibold text-ink sm:text-lg">
            <IconPhArrowSquareOutFill class="mr-2 shrink-0 text-success" width="20" height="20" aria-hidden="true" />
            {{ L("手动测速后推送", "Push After Manual Probe") }}
          </h3>
          <div class="flex shrink-0 items-center gap-3">
            <UiBadge tone="info">{{ postPushSummaryLabel }}</UiBadge>
            <IconPhCaretDown class="text-ink-faint transition" :class="sections.isOpen('postPush') ? 'rotate-180' : ''" width="18" height="18" aria-hidden="true" />
          </div>
        </summary>
        <div v-if="sections.isMounted('postPush')" class="grid gap-4 border-t border-line-subtle p-3 sm:p-4 md:grid-cols-2 lg:p-4">
          <div class="md:col-span-2 text-sm text-ink-muted">{{ L("手动测速完成后按勾选推送；自动运维的 DNS 推送由「自动运维」卡片控制，避免重复。", "Applies after manual probes; DNS push for scheduled automation is controlled by the Automation card.") }}</div>
          <label class="flex items-start gap-3 rounded-card border border-line bg-surface-soft px-4 py-3">
            <input v-model="settings.postProbePushCloudflareEnabled" type="checkbox" class="mt-1 h-4 w-4 rounded border-line-strong text-primary focus:ring-primary" />
            <span class="min-w-0">
              <span class="block text-sm font-medium text-ink-secondary">{{ L("测速完成后推送 DNS 记录", "Push DNS Records After Probe") }}</span>
              <span class="text-xs text-ink-muted">{{ L("按阶段测试通过结果与各平台的记录类型、分流规则及 Top N 写入。", "Writes stage-passed results using each provider's record type, routing rules, and Top N.") }}</span>
            </span>
          </label>
          <label class="flex items-start gap-3 rounded-card border border-line bg-surface-soft px-4 py-3">
            <input v-model="settings.postProbePushGitHubEnabled" type="checkbox" class="mt-1 h-4 w-4 rounded border-line-strong text-primary focus:ring-primary" />
            <span class="min-w-0">
              <span class="block text-sm font-medium text-ink-secondary">{{ L("测速完成后推送 GitHub", "Push to GitHub After Probe") }}</span>
              <span class="text-xs text-ink-muted">{{ L("需要 GitHub 配置完整；按阶段测试通过结果与 GitHub Top N 导出。", "Requires complete GitHub configuration; exports stage-passed results up to GitHub Top N.") }}</span>
            </span>
          </label>
        </div>
      </details>
    </div>
  </section>
</template>
