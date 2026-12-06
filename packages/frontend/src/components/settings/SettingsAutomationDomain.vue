<script setup vapor lang="ts">
import { computed } from "vue";
import { PhArrowSquareOut, PhCaretDown, PhDownload, PhFolderOpen, PhQuestion } from "@phosphor-icons/vue";
import type { AppInfo, SchedulerStatus } from "../../lib/bridge";
import type { SettingsForm } from "../../lib/config/settingsForm";
import type { SettingsSectionController, SettingsTimestampFormatOptions } from "./types";
import SettingsCanaryOpsSection from "./SettingsCanaryOpsSection.vue";

const props = defineProps<{
  appInfo: AppInfo;
  formatTimestamp: (value: string, options?: SettingsTimestampFormatOptions) => string;
  schedulerStatus: SchedulerStatus | null;
  sections: SettingsSectionController;
  settings: SettingsForm;
}>();

defineEmits<{
  (event: "scheduler-daily-times-blur"): void;
  (event: "select-export-target"): void;
}>();

const isAndroidApp = computed(() => props.appInfo.platform === "android");

const postPushSummaryLabel = computed(() => {
  const dns = props.settings.postProbePushCloudflareEnabled;
  const github = props.settings.postProbePushGitHubEnabled;
  if (dns && github) return "DNS + GitHub";
  if (dns) return "已启用 DNS";
  if (github) return "已启用 GitHub";
  return "未启用";
});

const exportTargetDisplay = computed(() => {
  if (props.settings.exportTargetUri.trim()) return `Android SAF 导出目录：${props.settings.exportTargetUri.trim()}`;
  if (props.settings.exportTargetDir.trim()) return `当前导出目录：${props.settings.exportTargetDir.trim()}`;
  return isAndroidApp.value ? "尚未选择 Android SAF 导出目录" : "当前导出目录：应用默认导出目录";
});
</script>

<template>
  <section class="settings-domain">
    <div class="settings-domain-header">
      <div class="settings-domain-title-wrap" :class="{ pinned: sections.pinnedHelpSection === 'automation' }">
        <h3 class="settings-domain-title flex items-center">
          自动化与导出
          <button type="button" class="settings-help-btn" aria-label="查看说明" @click="sections.toggleHelp('automation')">
            <PhQuestion size="13" />
          </button>
        </h3>
        <p class="settings-domain-copy">配置金丝雀运维、结果导出与 DNS 自动推送。</p>
      </div>
    </div>
    <div class="overflow-hidden rounded-2xl border border-slate-200 bg-white shadow-sm">
      <SettingsCanaryOpsSection :app-info="appInfo" :format-timestamp="formatTimestamp" :scheduler-status="schedulerStatus" :sections="sections" :settings="settings" @scheduler-daily-times-blur="$emit('scheduler-daily-times-blur')" />

      <details :open="sections.isOpen('export')" class="border-b border-slate-200 last:border-b-0" @toggle="sections.syncOpen('export', $event)">
        <summary class="settings-summary flex cursor-pointer items-center justify-between gap-3 bg-slate-50/70 px-4 py-2.5 transition hover:bg-slate-100/70 sm:px-5 sm:py-3 lg:px-5 lg:py-2.5">
          <h3 class="flex min-w-0 items-center text-sm font-semibold text-slate-800 sm:text-lg">
            <PhDownload class="mr-2 shrink-0 text-slate-500" size="20" />
            导出设置
          </h3>
          <div class="flex shrink-0 items-center gap-3">
            <span class="ui-pill ui-pill-subtle">{{ settings.exportOverwrite === "append" ? "追加写入" : "覆盖写出" }}</span>
            <PhCaretDown class="text-slate-400 transition" :class="sections.isOpen('export') ? 'rotate-180' : ''" size="18" />
          </div>
        </summary>
        <div v-if="sections.isMounted('export')" class="grid gap-4 border-t border-slate-100 p-3 sm:p-4 md:grid-cols-2 lg:p-4">
          <label class="md:col-span-2">
            <span class="ui-label">导出目录</span>
            <div class="grid gap-2 sm:grid-cols-[minmax(0,1fr)_auto_auto] sm:gap-3">
              <input v-model="settings.exportTargetDir" type="text" class="ui-field" />
              <button type="button" class="ui-button ui-button-ghost px-4" @click="$emit('select-export-target')">
                <PhFolderOpen size="18" />
                选择目录
              </button>
              <button
                type="button"
                class="ui-button ui-button-ghost px-4"
                @click="
                  settings.exportTargetDir = '';
                  settings.exportTargetUri = '';
                "
              >
                清除
              </button>
            </div>
            <p class="mt-2 break-all text-xs text-slate-500">{{ exportTargetDisplay }}</p>
            <p v-if="isAndroidApp" class="mt-1 text-xs text-slate-500">调试日志和诊断包导出时会单独选择目录，不受此 CSV 导出目录权限影响。</p>
          </label>
          <label>
            <span class="ui-label">文件名</span>
            <input v-model="settings.exportFileName" type="text" class="ui-field" />
          </label>
          <label>
            <span class="ui-label">文件名模板</span>
            <input v-model="settings.exportFileNameTemplate" placeholder="result-{date}-{profile}.csv" type="text" class="ui-field font-mono" />
            <p class="mt-2 text-xs text-slate-500">支持 {date}、{time}、{task_id}、{profile}；填写后优先于固定文件名。</p>
          </label>
          <label class="md:col-span-2">
            <span class="ui-label">覆盖策略</span>
            <select v-model="settings.exportOverwrite" class="ui-field">
              <option value="replace_on_start">启动时覆盖</option>
              <option value="append">追加写入</option>
            </select>
            <p class="mt-2 text-xs text-slate-500">追加写入会复用已有 CSV 表头，空文件会自动补表头。</p>
          </label>
          <label>
            <span class="ui-label">端口策略</span>
            <select v-model="settings.exportPortPolicy" class="ui-field">
              <option value="separate_column">新增一列（独立测速端口列）</option>
              <option value="same_column">与 IP 同列（IP:端口）</option>
            </select>
            <p class="mt-2 text-xs text-slate-500">控制 CSV 导出时测速端口的写入方式；与 IP 同列时 IPv6 自动使用 [IP]:端口。</p>
          </label>
          <label>
            <span class="ui-label">CSV 编码</span>
            <select v-model="settings.exportCSVEncoding" class="ui-field">
              <option value="utf-8">UTF-8</option>
              <option value="utf-8-bom">UTF-8 with BOM</option>
            </select>
            <p class="mt-2 text-xs text-slate-500">BOM 只会写入新文件或空文件，追加到已有 CSV 时不会重复写入。</p>
          </label>
        </div>
      </details>

      <details :open="sections.isOpen('postPush')" class="border-b border-slate-200 last:border-b-0" @toggle="sections.syncOpen('postPush', $event)">
        <summary class="settings-summary flex cursor-pointer items-center justify-between gap-3 bg-slate-50/70 px-4 py-2.5 transition hover:bg-slate-100/70 sm:px-5 sm:py-3 lg:px-5 lg:py-2.5">
          <h3 class="flex min-w-0 items-center text-sm font-semibold text-slate-800 sm:text-lg">
            <PhArrowSquareOut class="mr-2 shrink-0 text-emerald-600" size="20" weight="fill" />
            DNS自动推送
          </h3>
          <div class="flex shrink-0 items-center gap-3">
            <span class="ui-pill ui-pill-subtle">{{ postPushSummaryLabel }}</span>
            <PhCaretDown class="text-slate-400 transition" :class="sections.isOpen('postPush') ? 'rotate-180' : ''" size="18" />
          </div>
        </summary>
        <div v-if="sections.isMounted('postPush')" class="grid gap-4 border-t border-slate-100 p-3 sm:p-4 md:grid-cols-2 lg:p-4">
          <div class="md:col-span-2 text-sm text-slate-500">手动测速完成后按勾选推送；金丝雀运维（3 级）沿用自身调度配置，避免重复。</div>
          <label class="flex items-start gap-3 rounded-xl border border-slate-200 bg-slate-50/70 px-4 py-3">
            <input v-model="settings.postProbePushCloudflareEnabled" type="checkbox" class="mt-1 h-4 w-4 rounded border-slate-300 text-primary focus:ring-primary" />
            <span class="min-w-0">
              <span class="block text-sm font-medium text-slate-700">测速完成后推送 DNS 记录</span>
              <span class="text-xs text-slate-500">按阶段测试通过结果与各平台的记录类型、分流规则及 Top N 写入。</span>
            </span>
          </label>
          <label class="flex items-start gap-3 rounded-xl border border-slate-200 bg-slate-50/70 px-4 py-3">
            <input v-model="settings.postProbePushGitHubEnabled" type="checkbox" class="mt-1 h-4 w-4 rounded border-slate-300 text-primary focus:ring-primary" />
            <span class="min-w-0">
              <span class="block text-sm font-medium text-slate-700">测速完成后推送 GitHub</span>
              <span class="text-xs text-slate-500">需要 GitHub 配置完整；按阶段测试通过结果与 GitHub Top N 导出。</span>
            </span>
          </label>
        </div>
      </details>
    </div>
  </section>
</template>
