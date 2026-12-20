<script setup vapor lang="ts">
import { computed } from "vue";
import { PhCaretDown, PhCaretUp, PhDownloadSimple, PhFloppyDisk, PhFolderOpen, PhShareNetwork } from "@phosphor-icons/vue";
import type { ColoFilterMode, SourceIPMode } from "../../lib/bridge";
import type { SourceGroupIPMode } from "../../lib/sources/groups";
import { localizeBuiltinSourceProfileName } from "../../lib/sources/groups";
import SourceGroupControls from "../../components/ui/SourceGroupControls.vue";
import { L } from "../../lib/i18n";
import { sourceGroupSummaryText, sourceProfileSavedAt as sourceProfileSavedAtText, sourceProfileSourceCount, sourceProfileSourceNames } from "./helpers";
import type { SourceProfileItem, SourceProfileStore, TimestampFormatOptions } from "./types";

const props = defineProps<{
  formatTimestampLabel: (value: string, options?: TimestampFormatOptions) => string;
  groupColoFilter: string;
  groupColoFilterMode: ColoFilterMode | "";
  groupIpMode: SourceGroupIPMode;
  platform: "desktop" | "mobile";
  sourceGroupExpanded: boolean;
  sourceProfileNameDraft: string;
  sourceProfiles: SourceProfileStore;
  sourceProfilesExpanded: boolean;
  sourcesCount: number;
}>();

const emit = defineEmits<{
  (event: "colo-filter-change", filter: string): void;
  (event: "colo-filter-mode-change", mode: ColoFilterMode): void;
  (event: "copy-profile"): void;
  (event: "create-blank"): void;
  (event: "delete-profile", profileId: string): void;
  (event: "duplicate-profile", profile: SourceProfileItem): void;
  (event: "import-share"): void;
  (event: "mode-change", mode: SourceIPMode): void;
  (event: "rename-profile", profile: SourceProfileItem): void;
  (event: "reveal-after-leave", el: Element): void;
  (event: "reveal-before-leave", el: Element): void;
  (event: "reveal-leave", el: Element): void;
  (event: "share-profile", profileId?: string): void;
  (event: "switch-profile", profileId: string): void;
  (event: "toggle-group"): void;
  (event: "toggle-profiles"): void;
  (event: "update-active"): void;
  (event: "update-name-draft", value: string): void;
}>();

const activeSourceProfile = computed(() => props.sourceProfiles.items.find((profile) => profile.id === props.sourceProfiles.active_profile_id) || null);
const sourceGroupSummary = computed(() => sourceGroupSummaryText(props.groupIpMode, props.groupColoFilter, props.groupColoFilterMode, props.sourcesCount));

function isActiveSourceProfile(profile: SourceProfileItem) {
  return profile.id === props.sourceProfiles.active_profile_id;
}

function sourceProfileDisplayName(profile: SourceProfileItem) {
  return localizeBuiltinSourceProfileName(profile.id, profile.name);
}

function sourceProfileSavedAt(profile: SourceProfileItem) {
  return sourceProfileSavedAtText(profile, props.formatTimestampLabel);
}

function onNameDraftInput(event: Event) {
  emit("update-name-draft", (event.currentTarget as HTMLInputElement).value);
}

function onRevealBeforeLeave(el: Element) {
  emit("reveal-before-leave", el);
}

function onRevealLeave(el: Element) {
  emit("reveal-leave", el);
}

function onRevealAfterLeave(el: Element) {
  emit("reveal-after-leave", el);
}
</script>

<template>
  <article v-if="platform === 'desktop'" class="ui-card overflow-hidden">
    <div class="flex items-center justify-between gap-3 px-4 py-2 sm:px-5" :class="sourceProfilesExpanded || sourceGroupExpanded ? 'border-b border-slate-200' : ''">
      <div class="min-w-0">
        <div class="flex min-w-0 items-center gap-2">
          <span class="text-sm font-semibold text-slate-800">{{ L("输入组", "Source Group") }}</span>
          <span class="truncate text-sm text-slate-600">{{ activeSourceProfile ? sourceProfileDisplayName(activeSourceProfile) : L("未选择输入组", "No group selected") }}</span>
          <span class="ui-pill ui-pill-subtle shrink-0">{{ L("{count} 组", "{count} groups", { count: sourceProfiles.items.length }) }}</span>
        </div>
        <p class="mt-1 truncate text-xs text-slate-500">{{ sourceGroupSummary }}</p>
      </div>
      <div class="flex shrink-0 items-center gap-1.5">
        <button
          type="button"
          class="ui-button ui-button-ghost h-9 w-9 p-0"
          :class="sourceProfilesExpanded ? 'ui-header-toggle-active' : ''"
          :aria-pressed="sourceProfilesExpanded"
          :aria-label="sourceProfilesExpanded ? L('收起输入组管理', 'Collapse group management') : L('展开输入组管理', 'Expand group management')"
          :title="sourceProfilesExpanded ? L('收起输入组管理', 'Collapse group management') : L('展开输入组管理', 'Expand group management')"
          @click.stop="$emit('toggle-profiles')"
        >
          <PhFolderOpen size="16" />
        </button>
        <button
          type="button"
          class="ui-button ui-button-ghost h-9 w-9 p-0"
          :class="sourceGroupExpanded ? 'ui-header-toggle-active' : ''"
          :aria-expanded="sourceGroupExpanded"
          :aria-pressed="sourceGroupExpanded"
          :aria-label="sourceGroupExpanded ? L('折叠输入组设置', 'Collapse group settings') : L('展开输入组设置', 'Expand group settings')"
          :title="sourceGroupExpanded ? L('折叠输入组设置', 'Collapse group settings') : L('展开输入组设置', 'Expand group settings')"
          @click.stop="$emit('toggle-group')"
        >
          <PhCaretUp v-if="sourceGroupExpanded" size="15" /><PhCaretDown v-else size="15" />
        </button>
      </div>
    </div>
    <Transition name="ui-reveal" @before-leave="onRevealBeforeLeave" @leave="onRevealLeave" @after-leave="onRevealAfterLeave" @leave-cancelled="onRevealAfterLeave">
      <div v-if="sourceGroupExpanded" class="source-group-shell overflow-hidden">
        <SourceGroupControls
          :mode="groupIpMode"
          :can-copy="sourcesCount > 0"
          :colo-filter="groupColoFilter"
          :colo-filter-mode="groupColoFilterMode"
          @mode-change="$emit('mode-change', $event)"
          @colo-filter-change="$emit('colo-filter-change', $event)"
          @colo-filter-mode-change="$emit('colo-filter-mode-change', $event)"
          @copy="$emit('copy-profile')"
          @share="$emit('share-profile')"
          @import-share="$emit('import-share')"
        />
      </div>
    </Transition>
    <Transition name="ui-reveal" @before-leave="onRevealBeforeLeave" @leave="onRevealLeave" @after-leave="onRevealAfterLeave" @leave-cancelled="onRevealAfterLeave">
      <div v-if="sourceProfilesExpanded" class="overflow-hidden border-t border-slate-100">
        <div class="space-y-3 p-5">
          <div class="grid gap-3 md:grid-cols-[minmax(0,1fr)_auto] md:items-end">
            <label class="min-w-0">
              <span class="ui-label">{{ L("新建空白输入组", "New Blank Source Group") }}</span>
              <input :value="sourceProfileNameDraft" class="ui-field" :placeholder="L('例如：VPS789 组合 / 自建源', 'e.g. VPS789 Combo / Custom List')" type="text" @input="onNameDraftInput" />
            </label>
            <button type="button" class="ui-button ui-button-primary whitespace-nowrap" @click.stop="$emit('create-blank')">
              <PhFloppyDisk size="18" weight="fill" />
              {{ L("新建空白输入组", "New Blank Group") }}
            </button>
          </div>
          <div class="flex flex-wrap items-center justify-between gap-2 pt-1">
            <button type="button" class="ui-button ui-button-secondary whitespace-nowrap" @click.stop="$emit('update-active')">{{ L("更新并保存当前输入组", "Update & Save Current Group") }}</button>
            <div class="flex flex-wrap items-center gap-2">
              <button type="button" class="ui-button ui-button-secondary whitespace-nowrap" :disabled="sourcesCount === 0" @click.stop="$emit('share-profile')">
                <PhShareNetwork size="16" />
                {{ L("分享当前组", "Share Group") }}
              </button>
              <button type="button" class="ui-button ui-button-secondary whitespace-nowrap" @click.stop="$emit('import-share')">
                <PhDownloadSimple size="16" />
                {{ L("导入口令", "Import Token") }}
              </button>
            </div>
          </div>
        </div>
        <div v-if="sourceProfiles.items.length > 0" class="grid gap-3 border-t border-slate-100 p-5 pt-4 lg:grid-cols-2">
          <div v-for="profile in sourceProfiles.items" :key="profile.id" class="flex flex-col justify-between gap-3 rounded-xl border border-slate-200 bg-slate-50 px-3.5 py-3">
            <div class="min-w-0">
              <div class="flex flex-wrap items-center gap-2">
                <p class="truncate text-sm font-medium text-slate-700">{{ sourceProfileDisplayName(profile) }}</p>
                <span v-if="isActiveSourceProfile(profile)" class="ui-pill ui-pill-success shrink-0">{{ L("当前", "Active") }}</span>
                <span class="ui-pill shrink-0 bg-slate-100 text-slate-600">{{ sourceProfileSourceCount(profile) }}</span>
              </div>
              <p class="mt-1 text-xs text-slate-400">{{ L("保存时间：{ts}", "Saved: {ts}", { ts: sourceProfileSavedAt(profile) }) }}</p>
              <p class="mt-1 truncate text-xs text-slate-500">{{ L("输入源：{names}", "Sources: {names}", { names: sourceProfileSourceNames(profile) }) }}</p>
            </div>
            <div class="flex items-center justify-between gap-2 border-t border-slate-200/70 pt-2.5">
              <button type="button" class="ui-button ui-button-secondary shrink-0 whitespace-nowrap px-3 py-1.5 text-xs" :disabled="isActiveSourceProfile(profile)" @click.stop="$emit('switch-profile', profile.id)">{{ L("切换", "Switch") }}</button>
              <div class="flex flex-wrap justify-end gap-1">
                <button type="button" class="ui-button ui-button-ghost shrink-0 whitespace-nowrap px-2.5 py-1.5 text-xs" @click.stop="$emit('rename-profile', profile)">{{ L("重命名", "Rename") }}</button>
                <button type="button" class="ui-button ui-button-ghost shrink-0 whitespace-nowrap px-2.5 py-1.5 text-xs" @click.stop="$emit('duplicate-profile', profile)">{{ L("复制", "Duplicate") }}</button>
                <button type="button" class="ui-button ui-button-ghost shrink-0 whitespace-nowrap px-2.5 py-1.5 text-xs" :disabled="profile.sources.length === 0" @click.stop="$emit('share-profile', profile.id)">{{ L("分享", "Share") }}</button>
                <button type="button" class="ui-button ui-button-ghost shrink-0 whitespace-nowrap px-2.5 py-1.5 text-xs" @click.stop="$emit('delete-profile', profile.id)">{{ L("删除", "Delete") }}</button>
              </div>
            </div>
          </div>
        </div>
      </div>
    </Transition>
  </article>

  <article v-else class="ui-card overflow-hidden">
    <div class="flex items-center justify-between gap-3 px-3 py-2" :class="sourceProfilesExpanded || sourceGroupExpanded ? 'border-b border-slate-100' : ''">
      <div class="min-w-0">
        <div class="flex min-w-0 items-center gap-1.5">
          <h3 class="shrink-0 text-sm font-semibold text-slate-800">{{ L("输入组", "Source Group") }}</h3>
          <span class="truncate text-sm text-slate-600">{{ activeSourceProfile ? sourceProfileDisplayName(activeSourceProfile) : L("未选择", "None") }}</span>
          <span class="ui-pill ui-pill-subtle shrink-0">{{ L("{count} 组", "{count} groups", { count: sourceProfiles.items.length }) }}</span>
        </div>
        <p class="mt-1 truncate text-xs text-slate-500">{{ sourceGroupSummary }}</p>
      </div>
      <div class="flex shrink-0 items-center gap-1.5">
        <button
          type="button"
          class="ui-button ui-button-ghost h-9 w-9 p-0"
          :class="sourceProfilesExpanded ? 'ui-header-toggle-active' : ''"
          :aria-pressed="sourceProfilesExpanded"
          :aria-label="sourceProfilesExpanded ? L('收起输入组管理', 'Collapse group management') : L('展开输入组管理', 'Expand group management')"
          :title="sourceProfilesExpanded ? L('收起输入组管理', 'Collapse group management') : L('展开输入组管理', 'Expand group management')"
          @click.stop="$emit('toggle-profiles')"
        >
          <PhFolderOpen size="16" />
        </button>
        <button
          type="button"
          class="ui-button ui-button-ghost h-9 w-9 p-0"
          :class="sourceGroupExpanded ? 'ui-header-toggle-active' : ''"
          :aria-expanded="sourceGroupExpanded"
          :aria-pressed="sourceGroupExpanded"
          :aria-label="sourceGroupExpanded ? L('折叠输入组设置', 'Collapse group settings') : L('展开输入组设置', 'Expand group settings')"
          :title="sourceGroupExpanded ? L('折叠输入组设置', 'Collapse group settings') : L('展开输入组设置', 'Expand group settings')"
          @click.stop="$emit('toggle-group')"
        >
          <PhCaretUp v-if="sourceGroupExpanded" size="14" /><PhCaretDown v-else size="14" />
        </button>
      </div>
    </div>
    <Transition name="ui-reveal" @before-leave="onRevealBeforeLeave" @leave="onRevealLeave" @after-leave="onRevealAfterLeave" @leave-cancelled="onRevealAfterLeave">
      <div v-if="sourceGroupExpanded" class="source-group-shell overflow-hidden">
        <SourceGroupControls
          :mode="groupIpMode"
          :can-copy="sourcesCount > 0"
          :colo-filter="groupColoFilter"
          :colo-filter-mode="groupColoFilterMode"
          @mode-change="$emit('mode-change', $event)"
          @colo-filter-change="$emit('colo-filter-change', $event)"
          @colo-filter-mode-change="$emit('colo-filter-mode-change', $event)"
          @copy="$emit('copy-profile')"
          @share="$emit('share-profile')"
          @import-share="$emit('import-share')"
        />
      </div>
    </Transition>
    <Transition name="ui-reveal" @before-leave="onRevealBeforeLeave" @leave="onRevealLeave" @after-leave="onRevealAfterLeave" @leave-cancelled="onRevealAfterLeave">
      <div v-if="sourceProfilesExpanded" class="space-y-3 overflow-hidden border-t border-slate-100 p-4">
        <div class="flex gap-2">
          <input :value="sourceProfileNameDraft" class="ui-field h-11 min-w-0 flex-1" :placeholder="L('输入组名称', 'Group name')" type="text" @input="onNameDraftInput" />
          <button type="button" class="ui-button ui-button-primary h-11 shrink-0 whitespace-nowrap px-3" @click.stop="$emit('create-blank')">{{ L("新建空白", "New Blank") }}</button>
        </div>
        <button type="button" class="ui-button ui-button-secondary h-10 w-full whitespace-nowrap" @click.stop="$emit('update-active')">{{ L("更新并保存当前输入组", "Update & Save Current Group") }}</button>
        <div class="grid grid-cols-2 gap-2">
          <button type="button" class="ui-button ui-button-secondary h-10 whitespace-nowrap px-2.5 text-xs" :disabled="sourcesCount === 0" @click.stop="$emit('share-profile')">
            <PhShareNetwork size="15" />
            {{ L("分享当前组", "Share Group") }}
          </button>
          <button type="button" class="ui-button ui-button-secondary h-10 whitespace-nowrap px-2.5 text-xs" @click.stop="$emit('import-share')">
            <PhDownloadSimple size="15" />
            {{ L("导入口令", "Import Token") }}
          </button>
        </div>
        <div v-if="sourceProfiles.items.length > 0" class="space-y-2">
          <div v-for="profile in sourceProfiles.items" :key="profile.id" class="ui-card-subtle px-3 py-3">
            <div class="flex items-start justify-between gap-2">
              <div class="min-w-0 flex-1">
                <div class="flex flex-wrap items-center gap-1.5">
                  <p class="truncate text-sm font-medium text-slate-700">{{ sourceProfileDisplayName(profile) }}</p>
                  <span v-if="isActiveSourceProfile(profile)" class="ui-pill ui-pill-success shrink-0">{{ L("当前", "Active") }}</span>
                </div>
                <p class="mt-1 truncate text-xs text-slate-400">{{ L("保存时间：{ts}", "Saved: {ts}", { ts: sourceProfileSavedAt(profile) }) }}</p>
                <p class="mt-1 truncate text-xs text-slate-500">{{ sourceProfileSourceCount(profile) }} · {{ sourceProfileSourceNames(profile) }}</p>
              </div>
              <button type="button" class="ui-button ui-button-secondary h-9 shrink-0 whitespace-nowrap px-3 text-xs" :disabled="isActiveSourceProfile(profile)" @click.stop="$emit('switch-profile', profile.id)">{{ L("切换", "Switch") }}</button>
            </div>
            <div class="mt-3 grid grid-cols-4 gap-1.5 border-t border-slate-200/70 pt-2.5">
              <button type="button" class="ui-button ui-button-ghost h-9 whitespace-nowrap px-1.5 text-xs" @click.stop="$emit('rename-profile', profile)">{{ L("重命名", "Rename") }}</button>
              <button type="button" class="ui-button ui-button-ghost h-9 whitespace-nowrap px-1.5 text-xs" @click.stop="$emit('duplicate-profile', profile)">{{ L("复制", "Duplicate") }}</button>
              <button type="button" class="ui-button ui-button-ghost h-9 whitespace-nowrap px-1.5 text-xs" :disabled="profile.sources.length === 0" @click.stop="$emit('share-profile', profile.id)">{{ L("分享", "Share") }}</button>
              <button type="button" class="ui-button ui-button-ghost h-9 whitespace-nowrap px-1.5 text-xs" @click.stop="$emit('delete-profile', profile.id)">{{ L("删除", "Delete") }}</button>
            </div>
          </div>
        </div>
      </div>
    </Transition>
  </article>
</template>
