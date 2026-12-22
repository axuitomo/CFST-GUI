<script setup vapor lang="ts">
import { computed } from "vue";
import { PhCaretDown, PhCloud, PhFileArrowUp, PhFolderOpen, PhQuestion } from "@phosphor-icons/vue";
import type { StorageStatus } from "../../lib/bridge";
import type { SettingsForm } from "../../lib/config/settingsForm";
import { formatByteSize, storageTierLabel } from "../../lib/app/labels";
import { L } from "../../lib/i18n";
import { formatSettingsTimestamp, type SettingsSectionController, type SettingsTimestampFormatOptions } from "./types";

const props = defineProps<{
  checkingStorageHealth?: boolean;
  cleaningStorage?: boolean;
  formatTimestamp: (value: string, options?: SettingsTimestampFormatOptions) => string;
  loading: boolean;
  sections: SettingsSectionController;
  settings: SettingsForm;
  storage: StorageStatus | null;
}>();

defineEmits<{
  (event: "backup-config-webdav"): void;
  (event: "check-storage-health"): void;
  (event: "cleanup-storage"): void;
  (event: "export-config"): void;
  (event: "import-config"): void;
  (event: "open-storage-dir"): void;
  (event: "restore-config-webdav"): void;
  (event: "test-webdav"): void;
}>();

const storageHealthLabel = computed(() => {
  if (!props.storage) return L("未读取", "Unavailable");
  if (props.storage.permission_ok === false) return L("权限失效", "Permission Lost");
  if ((props.storage.last_sync_error || "").trim()) return L("存储状态异常", "Sync Error");
  if (props.storage.writable) return props.storage.portable_mode ? L("便携可写", "Portable Writable") : L("可写", "Writable");
  return L("不可写", "Read-Only");
});

const storageDisplayPath = computed(() => props.storage?.display_name || props.storage?.current_dir || L("尚未读取应用数据目录", "App data directory not loaded"));

function clampPositive(value: number, fallback: number) {
  return Number.isFinite(value) && value >= 1 ? Math.trunc(value) : fallback;
}

function clampNonNegative(value: number, fallback: number) {
  return Number.isFinite(value) && value >= 0 ? Math.trunc(value) : fallback;
}

const storageTiers = computed(() => (Array.isArray(props.storage?.health?.tiers) ? props.storage.health.tiers : []));

const migrationErrors = computed(() => {
  const raw = props.storage?.health?.migration_errors;
  if (!raw || typeof raw !== "object") {
    return [];
  }
  return Object.entries(raw).filter(([, value]) => Boolean(String(value || "").trim()));
});
</script>

<template>
  <section class="settings-domain">
    <div class="settings-domain-header">
      <div class="settings-domain-title-wrap" :class="{ pinned: sections.pinnedHelpSection === 'storage' }">
        <h3 class="settings-domain-title flex items-center">
          {{ L("数据与存储", "Data & Storage") }}
          <button type="button" class="settings-help-btn" :aria-label="L('查看说明', 'Show description')" @click="sections.toggleHelp('storage')">
            <PhQuestion size="13" />
          </button>
        </h3>
        <p class="settings-domain-copy">{{ L("查看应用数据目录，管理配置导入导出和 WebDAV 手动备份。", "Inspect the app data directory, import/export config packages, and manage WebDAV backups.") }}</p>
      </div>
    </div>
    <div class="overflow-hidden rounded-2xl border border-slate-200 bg-white shadow-sm">
      <details :open="sections.isOpen('storage')" class="border-b border-slate-200 last:border-b-0" @toggle="sections.syncOpen('storage', $event)">
        <summary class="settings-summary flex cursor-pointer items-center justify-between gap-3 bg-slate-50/70 px-4 py-2.5 transition hover:bg-slate-100/70 sm:px-5 sm:py-3 lg:px-5 lg:py-2.5">
          <h3 class="flex min-w-0 items-center text-sm font-semibold text-slate-800 sm:text-lg">
            <PhFolderOpen class="mr-2 shrink-0 text-slate-600" size="20" />
            {{ L("应用数据目录", "App Data Directory") }}
          </h3>
          <div class="flex shrink-0 items-center gap-3">
            <span class="ui-pill ui-pill-subtle">{{ storageHealthLabel }}</span>
            <PhCaretDown class="text-slate-400 transition" :class="sections.isOpen('storage') ? 'rotate-180' : ''" size="18" />
          </div>
        </summary>
        <div v-if="sections.isMounted('storage')" class="space-y-4 border-t border-slate-100 p-3 sm:p-4 lg:p-4">
          <div>
            <span class="ui-label">{{ L("固定目录", "Directory") }}</span>
            <p class="break-all rounded-xl border border-slate-200 bg-slate-50 px-3 py-3 font-mono text-xs text-slate-600">
              {{ storageDisplayPath }}
            </p>
            <p v-if="storage?.runtime_dir && storage.runtime_dir !== storage.current_dir" class="mt-2 break-all text-xs text-slate-500">{{ L("运行时目录：", "Runtime Directory: ") }}{{ storage.runtime_dir }}</p>
            <p v-if="storage?.last_sync_error" class="mt-2 text-xs text-amber-600">{{ L("最近同步：", "Last Sync: ") }}{{ storage.last_sync_error }}</p>
            <p v-if="storage?.health?.message" class="mt-2 text-xs text-slate-500">{{ storage.health.message }}</p>
            <div v-if="migrationErrors.length > 0" class="mt-3 rounded-xl border border-amber-200 bg-amber-50 px-3 py-2 text-xs text-amber-700">
              <p class="font-medium">{{ L("检测到存储迁移异常：", "Storage migration errors detected:") }}</p>
              <ul class="mt-1 list-disc space-y-0.5 pl-4 font-mono">
                <li v-for="[key, message] in migrationErrors" :key="key" class="break-all">{{ key }}: {{ message }}</li>
              </ul>
            </div>
            <div v-if="storageTiers.length > 0" class="mt-3 rounded-xl border border-slate-200 bg-slate-50/70 p-3 text-xs text-slate-600">
              <div class="flex flex-wrap items-center justify-between gap-2 font-medium text-slate-700">
                <span>{{ L("目录占用合计：", "Total usage: ") }}{{ formatByteSize(storage?.health?.total_used_bytes) }}</span>
                <span class="text-slate-500">{{ L("预计可回收：", "Estimated reclaimable: ") }}{{ formatByteSize(storage?.health?.estimated_reclaimable_bytes) }}</span>
              </div>
              <div class="mt-2 grid grid-cols-2 gap-x-4 gap-y-1 sm:grid-cols-3 lg:grid-cols-4">
                <div v-for="item in storageTiers" :key="item.tier" :title="item.path" class="flex items-center justify-between gap-2">
                  <span class="truncate text-slate-500">{{ storageTierLabel(item.tier) }}</span>
                  <span class="shrink-0 font-mono">{{ formatByteSize(item.used_bytes) }}</span>
                </div>
              </div>
            </div>
          </div>
          <div class="grid gap-2 sm:flex sm:flex-wrap sm:gap-3">
            <button type="button" class="ui-button ui-button-ghost" :disabled="loading || cleaningStorage || checkingStorageHealth" @click="$emit('open-storage-dir')">{{ L("打开目录", "Open Folder") }}</button>
            <button type="button" class="ui-button ui-button-ghost" :disabled="loading || cleaningStorage || checkingStorageHealth" @click="$emit('check-storage-health')">{{ checkingStorageHealth ? L("检查中...", "Checking...") : L("健康检查", "Health Check") }}</button>
            <button type="button" class="ui-button ui-button-secondary" :disabled="loading || cleaningStorage || checkingStorageHealth" @click="$emit('cleanup-storage')">{{ cleaningStorage ? L("整理中...", "Cleaning...") : L("立即整理配置包数据", "Clean Config Data Now") }}</button>
          </div>
          <p class="text-xs text-slate-500">{{ L("存储目录不再支持自定义；导出 CSV 和测速文件请在“结果导出”里设置目录。Android 的调试日志和诊断包会在导出时单独选择 SAF 目录。", "Data directory cannot be customized; set CSV export directory under Export Settings. Android logs/diagnostics prompt separately.") }}</p>
          <div class="grid gap-3 sm:grid-cols-2">
            <label class="block">
              <span class="ui-label">{{ L("任务保留天数", "Task Retention (days)") }}</span>
              <input v-model.number="settings.maintenanceCompletedTaskRetentionDays" min="0" type="number" class="ui-field" @blur="settings.maintenanceCompletedTaskRetentionDays = clampNonNegative(settings.maintenanceCompletedTaskRetentionDays, 7)" />
              <p class="mt-1 text-xs text-slate-500">{{ L("自动清理超过保留天数的已完成终态任务（默认 7 天，填 0 表示不自动清理）。", "Automatically removes completed tasks older than this many days (default 7; 0 disables auto-prune).") }}</p>
            </label>
            <label class="block">
              <span class="ui-label">{{ L("备份保留天数", "Backup Retention (days)") }}</span>
              <input v-model.number="settings.maintenanceBackupRetentionDays" min="1" type="number" class="ui-field" @blur="settings.maintenanceBackupRetentionDays = clampPositive(settings.maintenanceBackupRetentionDays, 30)" />
              <p class="mt-1 text-xs text-slate-500">{{ L("自动清理超过保留天数的本地配置备份（默认 30 天）。", "Automatically removes local config backups older than this many days (default 30).") }}</p>
            </label>
            <label class="block">
              <span class="ui-label">{{ L("最多保留备份份数", "Max Backup Files") }}</span>
              <input v-model.number="settings.maintenanceBackupMaxFiles" min="1" type="number" class="ui-field" @blur="settings.maintenanceBackupMaxFiles = clampPositive(settings.maintenanceBackupMaxFiles, 5)" />
              <p class="mt-1 text-xs text-slate-500">{{ L("超出份数时自动删除较旧备份（默认 5 份）。", "Prunes oldest backups when count exceeds this limit (default 5).") }}</p>
            </label>
            <label class="block">
              <span class="ui-label">{{ L("备份总量上限（MiB）", "Backup Size Cap (MiB)") }}</span>
              <input v-model.number="settings.maintenanceBackupMaxTotalMB" min="1" type="number" class="ui-field" @blur="settings.maintenanceBackupMaxTotalMB = clampPositive(settings.maintenanceBackupMaxTotalMB, 16)" />
              <p class="mt-1 text-xs text-slate-500">{{ L("至少保留最新 1 份未过期备份（默认 16 MiB）。", "Always keeps at least the newest non-expired backup (default 16 MiB).") }}</p>
            </label>
          </div>
          <p class="text-xs text-slate-500">
            {{
              L(
                "立即整理会按上述策略清理过期备份、已归档任务、无引用且超宽限期的上传输入源（imports/）、临时上传/更新残留、失效草稿与过期本地缓存，并压紧可缩减的配置/输入组文件。",
                "Clean Config Data Now prunes expired backups, archived tasks, unreferenced uploaded source files past the grace period (imports/), stale upload/update temps, obsolete drafts, and stale browser caches, and compacts shrinkable config/source-profile files.",
              )
            }}
          </p>
        </div>
      </details>

      <details :open="sections.isOpen('backup')" class="border-b border-slate-200 last:border-b-0" @toggle="sections.syncOpen('backup', $event)">
        <summary class="settings-summary flex cursor-pointer items-center justify-between gap-3 bg-slate-50/70 px-4 py-2.5 transition hover:bg-slate-100/70 sm:px-5 sm:py-3 lg:px-5 lg:py-2.5">
          <h3 class="flex min-w-0 items-center text-sm font-semibold text-slate-800 sm:text-lg">
            <PhCloud class="mr-2 shrink-0 text-cf" size="20" weight="fill" />
            {{ L("配置备份与同步", "Backup & Sync") }}
          </h3>
          <div class="flex shrink-0 items-center gap-3">
            <span class="ui-pill ui-pill-subtle">WebDAV {{ settings.webdavEnabled ? L("已启用", "Enabled") : L("未启用", "Disabled") }}</span>
            <PhCaretDown class="text-slate-400 transition" :class="sections.isOpen('backup') ? 'rotate-180' : ''" size="18" />
          </div>
        </summary>
        <div v-if="sections.isMounted('backup')" class="grid gap-4 border-t border-slate-100 p-3 sm:p-4 md:grid-cols-2 lg:p-4">
          <div class="md:col-span-2 grid gap-2 sm:grid-cols-2">
            <button type="button" class="ui-button ui-button-ghost" :disabled="loading" @click="$emit('export-config')">
              <PhFileArrowUp size="18" />
              {{ L("导出配置包", "Export Config") }}
            </button>
            <button type="button" class="ui-button ui-button-ghost" :disabled="loading" @click="$emit('import-config')">
              <PhFileArrowUp size="18" />
              {{ L("加载配置包", "Import Config") }}
            </button>
          </div>

          <label class="md:col-span-2">
            <span class="ui-label">{{ L("WebDAV 地址", "WebDAV URL") }}</span>
            <input v-model="settings.webdavServerURL" placeholder="https://example.com/dav/backups/" type="url" class="ui-field font-mono" />
          </label>
          <label>
            <span class="ui-label">{{ L("用户名", "Username") }}</span>
            <input v-model="settings.webdavUsername" type="text" class="ui-field" autocomplete="username" />
          </label>
          <label>
            <span class="ui-label">{{ L("密码 / Token", "Password / Token") }}</span>
            <input v-model="settings.webdavPassword" type="password" class="ui-field" autocomplete="current-password" />
          </label>
          <label>
            <span class="ui-label">{{ L("远端文件", "Remote File") }}</span>
            <input v-model="settings.webdavRemotePath" placeholder="cfst-gui-config.zip" type="text" class="ui-field font-mono" />
          </label>
          <label>
            <span class="ui-label">{{ L("超时（秒）", "Timeout (s)") }}</span>
            <input v-model.number="settings.webdavTimeoutSeconds" min="1" type="number" class="ui-field" />
          </label>

          <button type="button" class="md:col-span-2 flex items-center justify-between gap-4 rounded-xl border border-slate-200 bg-slate-50/70 px-4 py-3 text-left" @click="settings.webdavEnabled = !settings.webdavEnabled">
            <span class="min-w-0">
              <span class="block text-sm font-medium text-slate-700">{{ L("启用 WebDAV 备份配置", "Enable WebDAV Backup") }}</span>
              <span class="text-xs text-slate-500">{{ L("只影响手动测试、备份和还原，不会自动同步。", "Applies only to manual test, backup, and restore; does not sync automatically.") }}</span>
            </span>
            <span class="relative inline-flex h-6 w-11 shrink-0 items-center rounded-full transition" :class="settings.webdavEnabled ? 'bg-primary' : 'bg-slate-300'">
              <span class="absolute left-[2px] top-[2px] h-5 w-5 rounded-full bg-white shadow transition" :class="settings.webdavEnabled ? 'translate-x-5' : 'translate-x-0'"></span>
            </span>
          </button>

          <div class="md:col-span-2 grid gap-2 sm:grid-cols-3">
            <button type="button" class="ui-button ui-button-ghost" :disabled="loading" @click="$emit('test-webdav')">{{ L("测试 WebDAV", "Test WebDAV") }}</button>
            <button type="button" class="ui-button ui-button-primary" :disabled="loading || !settings.webdavEnabled" @click="$emit('backup-config-webdav')">{{ L("备份到 WebDAV", "Backup to WebDAV") }}</button>
            <button type="button" class="ui-button ui-button-secondary" :disabled="loading || !settings.webdavEnabled" @click="$emit('restore-config-webdav')">{{ L("从 WebDAV 还原", "Restore from WebDAV") }}</button>
          </div>

          <div class="md:col-span-2 rounded-xl border border-amber-200 bg-amber-50 px-4 py-3 text-xs text-amber-700">
            {{
              L("配置包完整包含 Cloudflare Token 和 WebDAV 凭据。最近 WebDAV 备份：{backup}；最近还原：{restore}。", "Config archives include API tokens and WebDAV credentials. Last backup: {backup}; last restore: {restore}.", {
                backup: formatSettingsTimestamp(formatTimestamp, settings.webdavLastBackupAt, L("无", "None")),
                restore: formatSettingsTimestamp(formatTimestamp, settings.webdavLastRestoreAt, L("无", "None")),
              })
            }}
          </div>
        </div>
      </details>
    </div>
  </section>
</template>
