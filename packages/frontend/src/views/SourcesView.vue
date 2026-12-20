<script setup vapor lang="ts">
import { ref } from "vue";
import { PhDatabase } from "@phosphor-icons/vue";
import type { ColoFilterMode, SourceIPMode, SourceKind } from "../lib/bridge";
import type { SourceGroupIPMode } from "../lib/sources/groups";
import { sourceInputIssue } from "../lib/sources/groups";
import { L } from "../lib/i18n";
import SourceAddMenu from "../components/ui/SourceAddMenu.vue";
import UiPopover from "../components/ui/UiPopover.vue";
import SourcesDesktopCard from "./sources/SourcesDesktopCard.vue";
import SourcesGroupPanel from "./sources/SourcesGroupPanel.vue";
import SourcesMobileCard from "./sources/SourcesMobileCard.vue";
import type { PreviewState, SourceEntry, SourceProfileStore, TimestampFormatOptions } from "./sources/types";
import { useSourceCards } from "./sources/useSourceCards";
import { useSourceEditing } from "./sources/useSourceEditing";
import { useSourceProfiles } from "./sources/useSourceProfiles";

const props = defineProps<{
  accepted: number;
  formatTimestamp: (value: string, options?: TimestampFormatOptions) => string;
  invalid: number;
  pendingEmptySourceIds?: Set<string>;
  platform: "desktop" | "mobile";
  preparedCount: number;
  previewStates: Record<string, PreviewState | undefined>;
  requestStates: Record<string, string | undefined>;
  sourceProfiles: SourceProfileStore;
  sources: SourceEntry[];
  groupIpMode: SourceGroupIPMode;
  groupColoFilter: string;
  groupColoFilterMode: ColoFilterMode | "";
  previewErrors: Record<string, string | undefined>;
  selectOverlayOpen?: boolean;
  taskStage: string;
}>();

const emit = defineEmits<{
  (event: "add", kind: SourceKind): void;
  (event: "group-mode-change", mode: SourceIPMode): void;
  (event: "copy-current-source-profile"): void;
  (event: "delete-source-profile", profileId: string): void;
  (event: "detect-source-name", sourceId: string): void;
  (event: "sync-source-name", sourceId: string): void;
  (event: "source-name-input", sourceId: string): void;
  (event: "preview", sourceId: string): void;
  (event: "preview-request", sourceId: string): void;
  (event: "remove", sourceId: string): void;
  (event: "group-colo-filter-change", filter: string): void;
  (event: "group-colo-filter-mode-change", mode: ColoFilterMode): void;
  (event: "save-source-profile", name: string, profileId?: string, sources?: SourceEntry[], setActive?: boolean, ipMode?: SourceGroupIPMode, coloFilter?: string, coloFilterMode?: ColoFilterMode | ""): void;
  (event: "auto-save"): void;
  (event: "auto-save-pending"): void;
  (event: "update-current-source-profile"): void;
  (event: "select-file", sourceId: string): void;
  (event: "switch-source-profile", profileId: string): void;
  (event: "share-source-profile", profileId?: string): void;
  (event: "import-source-share", token: string): void;
}>();

const sectionRef = ref<HTMLElement | null>(null);
const editing = useSourceEditing(props, emit);
const cards = useSourceCards(props, emit, { touchedSourceIds: editing.touchedSourceIds, pruneInlineSummaryCache: editing.pruneInlineSummaryCache, markSourceTouched: editing.markSourceTouched }, sectionRef);
const profiles = useSourceProfiles(props, emit);

const { handleSectionFocusOut, handleSourceFieldBlur, handleSourceKindChange, handleSourceNameBlur, handleSourceNameInput, handleSourceTextInput, isSourceUntouchedEmpty, sourceCdnSwitch, sourceTargetSummary, toggleSourceCdn, toggleSourceEnabled } = editing;
const {
  cardMenuPopoverId,
  clearCollapseCushion,
  closeAllSourceMenus,
  collapseCushionPx,
  duplicateSourceIds,
  handleRevealAfterLeave,
  handleRevealBeforeLeave,
  handleRevealLeave,
  handleSourceBodyAfterEnter,
  handleSourceBodyAfterLeave,
  handleSourceBodyBeforeLeave,
  handleSourceBodyLeaveCancelled,
  isSourceBodyLeaving,
  isSourceExpanded,
  isSourcePreviewVisible,
  markSourceBodyLeaving,
  openMenuAnchor,
  openMenuId,
  openMenuSource,
  previewButtonLabel,
  removeSource,
  sourceGroupExpanded,
  sourceProfilesExpanded,
  sourcePreviewState,
  sourcePreviewSummary,
  sourceRequestState,
  toggleSourceExpanded,
  toggleSourceGroupExpanded,
  toggleSourceMenu,
  toggleSourcePreview,
  toggleSourceProfilesExpanded,
} = cards;
const { createBlankSourceProfile, duplicateSourceProfile, promptImportSourceShare, renameSourceProfile, setSourceProfileNameDraft, sourceProfileNameDraft, updateActiveSourceProfile } = profiles;

function formatTimestampLabel(value: string, options?: TimestampFormatOptions) {
  return props.formatTimestamp(value, options);
}

function shareSourceProfile(profileId?: string) {
  if (profileId === undefined) {
    emit("share-source-profile");
    return;
  }
  emit("share-source-profile", profileId);
}
</script>

<template>
  <section v-if="platform === 'desktop'" ref="sectionRef" class="space-y-5" :style="collapseCushionPx > 0 ? { paddingBottom: `${collapseCushionPx}px` } : undefined" @focusout="handleSectionFocusOut">
    <SourcesGroupPanel
      platform="desktop"
      :format-timestamp-label="formatTimestampLabel"
      :group-colo-filter="groupColoFilter"
      :group-colo-filter-mode="groupColoFilterMode"
      :group-ip-mode="groupIpMode"
      :source-group-expanded="sourceGroupExpanded"
      :source-profile-name-draft="sourceProfileNameDraft"
      :source-profiles="sourceProfiles"
      :source-profiles-expanded="sourceProfilesExpanded"
      :sources-count="sources.length"
      @colo-filter-change="$emit('group-colo-filter-change', $event)"
      @colo-filter-mode-change="$emit('group-colo-filter-mode-change', $event)"
      @copy-profile="$emit('copy-current-source-profile')"
      @create-blank="createBlankSourceProfile"
      @delete-profile="$emit('delete-source-profile', $event)"
      @duplicate-profile="duplicateSourceProfile"
      @import-share="promptImportSourceShare"
      @mode-change="$emit('group-mode-change', $event)"
      @rename-profile="renameSourceProfile"
      @reveal-after-leave="handleRevealAfterLeave"
      @reveal-before-leave="handleRevealBeforeLeave"
      @reveal-leave="handleRevealLeave"
      @share-profile="shareSourceProfile"
      @switch-profile="$emit('switch-source-profile', $event)"
      @toggle-group="toggleSourceGroupExpanded"
      @toggle-profiles="toggleSourceProfilesExpanded"
      @update-active="updateActiveSourceProfile"
      @update-name-draft="setSourceProfileNameDraft"
    />

    <div v-if="sources.length === 0" class="ui-card flex flex-col items-center gap-3 border-dashed px-5 py-8 text-center">
      <PhDatabase class="text-slate-300" size="40" />
      <p class="text-sm text-slate-500">{{ L("添加链接、文件或手动名单后即可开始测速。IP 模式在输入组中统一设置。", "Add a URL, file, or inline list to begin probing. IP mode is configured for the entire source group.") }}</p>
      <SourceAddMenu @add="$emit('add', $event)" />
    </div>

    <SourcesDesktopCard
      v-for="source in sources"
      :key="source.id"
      :duplicate="duplicateSourceIds.has(source.id)"
      :error="previewErrors[source.id]"
      :expanded="isSourceExpanded(source.id)"
      :format-timestamp-label="formatTimestampLabel"
      :leaving="isSourceBodyLeaving(source.id)"
      :menu-open="openMenuId === source.id"
      :preview-button-label="previewButtonLabel(source.id)"
      :preview-state="sourcePreviewState(source.id)"
      :preview-summary="sourcePreviewSummary(source.id)"
      :preview-visible="isSourcePreviewVisible(source.id)"
      :request-state="sourceRequestState(source.id)"
      :source="source"
      :target-summary="sourceTargetSummary(source)"
      :untouched="isSourceUntouchedEmpty(source)"
      @body-after-enter="handleSourceBodyAfterEnter(source.id)"
      @body-after-leave="(el) => handleSourceBodyAfterLeave(source.id, el)"
      @body-before-leave="(el) => handleSourceBodyBeforeLeave(source.id, el)"
      @body-enter="markSourceBodyLeaving(source.id, false)"
      @body-leave="handleRevealLeave"
      @body-leave-cancelled="(el) => handleSourceBodyLeaveCancelled(source.id, el)"
      @field-blur="handleSourceFieldBlur(source)"
      @kind-change="handleSourceKindChange(source)"
      @name-blur="handleSourceNameBlur(source)"
      @name-input="handleSourceNameInput(source, $event)"
      @pointer-leave="clearCollapseCushion"
      @remove="removeSource(source.id)"
      @select-file="$emit('select-file', source.id)"
      @text-input="handleSourceTextInput(source, $event)"
      @toggle-cdn="toggleSourceCdn(source)"
      @toggle-enabled="toggleSourceEnabled(source)"
      @toggle-expanded="toggleSourceExpanded(source.id)"
      @toggle-menu="toggleSourceMenu(source.id, $event)"
      @toggle-preview="toggleSourcePreview(source.id)"
    />
    <div v-if="sources.length > 0" class="flex justify-end border-t border-slate-200 pt-3">
      <SourceAddMenu @add="$emit('add', $event)" />
    </div>
  </section>

  <section v-else ref="sectionRef" class="space-y-4" :style="collapseCushionPx > 0 ? { paddingBottom: `${collapseCushionPx}px` } : undefined" @focusout="handleSectionFocusOut">
    <SourcesGroupPanel
      platform="mobile"
      :format-timestamp-label="formatTimestampLabel"
      :group-colo-filter="groupColoFilter"
      :group-colo-filter-mode="groupColoFilterMode"
      :group-ip-mode="groupIpMode"
      :source-group-expanded="sourceGroupExpanded"
      :source-profile-name-draft="sourceProfileNameDraft"
      :source-profiles="sourceProfiles"
      :source-profiles-expanded="sourceProfilesExpanded"
      :sources-count="sources.length"
      @colo-filter-change="$emit('group-colo-filter-change', $event)"
      @colo-filter-mode-change="$emit('group-colo-filter-mode-change', $event)"
      @copy-profile="$emit('copy-current-source-profile')"
      @create-blank="createBlankSourceProfile"
      @delete-profile="$emit('delete-source-profile', $event)"
      @duplicate-profile="duplicateSourceProfile"
      @import-share="promptImportSourceShare"
      @mode-change="$emit('group-mode-change', $event)"
      @rename-profile="renameSourceProfile"
      @reveal-after-leave="handleRevealAfterLeave"
      @reveal-before-leave="handleRevealBeforeLeave"
      @reveal-leave="handleRevealLeave"
      @share-profile="shareSourceProfile"
      @switch-profile="$emit('switch-source-profile', $event)"
      @toggle-group="toggleSourceGroupExpanded"
      @toggle-profiles="toggleSourceProfilesExpanded"
      @update-active="updateActiveSourceProfile"
      @update-name-draft="setSourceProfileNameDraft"
    />

    <div v-if="sources.length === 0" class="ui-card border-2 border-dashed p-6 text-center">
      <p class="text-sm text-slate-500">{{ L("暂无输入源。添加链接、文件或手动名单后即可开始测速。", "No sources yet. Add a URL, file, or inline list to start probing.") }}</p>
      <div class="mt-3 flex justify-center">
        <SourceAddMenu @add="$emit('add', $event)" />
      </div>
    </div>

    <SourcesMobileCard
      v-for="source in sources"
      :key="source.id"
      :duplicate="duplicateSourceIds.has(source.id)"
      :error="previewErrors[source.id]"
      :expanded="isSourceExpanded(source.id)"
      :leaving="isSourceBodyLeaving(source.id)"
      :menu-open="openMenuId === source.id"
      :preview-button-label="previewButtonLabel(source.id)"
      :preview-state="sourcePreviewState(source.id)"
      :preview-summary="sourcePreviewSummary(source.id)"
      :preview-visible="isSourcePreviewVisible(source.id)"
      :request-state="sourceRequestState(source.id)"
      :source="source"
      :target-summary="sourceTargetSummary(source)"
      :untouched="isSourceUntouchedEmpty(source)"
      @body-after-enter="handleSourceBodyAfterEnter(source.id)"
      @body-after-leave="(el) => handleSourceBodyAfterLeave(source.id, el)"
      @body-before-leave="(el) => handleSourceBodyBeforeLeave(source.id, el)"
      @body-enter="markSourceBodyLeaving(source.id, false)"
      @body-leave="handleRevealLeave"
      @body-leave-cancelled="(el) => handleSourceBodyLeaveCancelled(source.id, el)"
      @field-blur="handleSourceFieldBlur(source)"
      @kind-change="handleSourceKindChange(source)"
      @name-blur="handleSourceNameBlur(source)"
      @name-input="handleSourceNameInput(source, $event)"
      @pointer-leave="clearCollapseCushion"
      @remove="removeSource(source.id)"
      @select-file="$emit('select-file', source.id)"
      @text-input="handleSourceTextInput(source, $event)"
      @toggle-cdn="toggleSourceCdn(source)"
      @toggle-enabled="toggleSourceEnabled(source)"
      @toggle-expanded="toggleSourceExpanded(source.id)"
      @toggle-menu="toggleSourceMenu(source.id, $event)"
      @toggle-preview="toggleSourcePreview(source.id)"
    />
    <div v-if="sources.length > 0" class="flex justify-end border-t border-slate-200 pt-3">
      <SourceAddMenu @add="$emit('add', $event)" />
    </div>
  </section>

  <UiPopover :open="Boolean(openMenuSource)" :anchor-el="openMenuAnchor" :popover-id="cardMenuPopoverId" :aria-label="L('{name} 更多操作', 'More actions for {name}', { name: openMenuSource?.name || L('输入源', 'Source') })" align="end" :min-width="160" role="menu" @close="closeAllSourceMenus">
    <div v-if="openMenuSource" class="flex flex-col gap-0.5">
      <button
        type="button"
        role="menuitem"
        class="ui-select-option w-full rounded-lg px-3 py-2 text-left text-sm disabled:cursor-not-allowed disabled:opacity-50"
        :disabled="Boolean(sourceRequestState(openMenuSource.id)) || Boolean(sourceInputIssue(openMenuSource)) || duplicateSourceIds.has(openMenuSource.id)"
        @click="
          toggleSourcePreview(openMenuSource.id);
          closeAllSourceMenus();
        "
      >
        {{ previewButtonLabel(openMenuSource.id) }}
      </button>
      <button
        v-if="sourceCdnSwitch(openMenuSource)"
        type="button"
        role="menuitem"
        class="ui-select-option w-full rounded-lg px-3 py-2 text-left text-sm"
        @click="
          toggleSourceCdn(openMenuSource);
          closeAllSourceMenus();
        "
      >
        {{ sourceCdnSwitch(openMenuSource)?.label }}
      </button>
      <button
        v-if="!isSourceExpanded(openMenuSource.id)"
        type="button"
        role="menuitem"
        class="w-full rounded-lg px-3 py-2 text-left text-sm text-rose-600 transition hover:bg-rose-50"
        @click="
          removeSource(openMenuSource.id);
          closeAllSourceMenus();
        "
      >
        {{ L("删除", "Delete") }}
      </button>
    </div>
  </UiPopover>
</template>
