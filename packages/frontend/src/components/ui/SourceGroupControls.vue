<script setup vapor lang="ts">
import { computed } from "vue";
import type { ColoFilterMode, SourceIPMode } from "../../lib/bridge";
import { L } from "../../lib/i18n";
import type { SourceGroupIPMode } from "../../lib/sources/groups";
import RegionTokenInput from "./RegionTokenInput.vue";
import UiButton from "./UiButton.vue";
import UiSegmented, { type UiSegmentedOption } from "./UiSegmented.vue";

const props = defineProps<{ mode: SourceGroupIPMode; canCopy: boolean; coloFilter: string; coloFilterMode: ColoFilterMode | "" }>();
const emit = defineEmits<{
  (event: "mode-change", mode: SourceIPMode): void;
  (event: "colo-filter-change", filter: string): void;
  (event: "colo-filter-mode-change", mode: ColoFilterMode): void;
  (event: "copy"): void;
  (event: "share"): void;
  (event: "import-share"): void;
}>();

const coloModeOptions = computed<UiSegmentedOption[]>(() => [
  { value: "allow", label: L("白名单", "Allowlist") },
  { value: "deny", label: L("黑名单", "Denylist") },
]);

function changeMode(event: Event) {
  const mode = (event.target as HTMLSelectElement).value;
  if (mode === "traverse" || mode === "mcis") emit("mode-change", mode);
}
function changeColoMode(mode: string) {
  if (mode === "allow" || mode === "deny") emit("colo-filter-mode-change", mode);
}
function changeColoFilter(value: string) {
  emit("colo-filter-change", value);
}
</script>

<template>
  <div class="grid gap-4 border-t border-line-subtle px-4 py-4 sm:px-5 md:grid-cols-2 md:gap-5">
    <div class="min-w-0 space-y-2">
      <div class="flex items-center md:min-h-[34px]">
        <label for="source-group-ip-mode" class="ui-label mb-0">{{ L("输入组 IP 模式", "Source Group IP Mode") }}</label>
      </div>
      <select id="source-group-ip-mode" :value="mode" class="ui-field h-11" @change="changeMode">
        <option v-if="!mode" value="" disabled>{{ L("旧组含不同模式，请选择统一模式", "Mixed modes in legacy group; choose a unified mode") }}</option>
        <option value="traverse">{{ L("逐个检查", "Check All (Traverse)") }}</option>
        <option value="mcis">{{ L("MICS 抽样", "MCIS Sampling") }}</option>
      </select>
      <p v-if="!mode" class="text-xs text-warning" role="status">{{ L("旧配置中的来源模式不同，暂按原设置运行。选择后将统一应用到本组所有来源。", "Legacy sources use different modes; running as-is. Selecting one applies to all sources in this group.") }}</p>
      <p v-else class="text-xs text-ink-muted">
        {{ mode === "mcis" ? L("本组所有来源先按 MICS 抽样筛选候选，再进行最终测速。", "All sources in this group are sampled by MCIS before final speed testing.") : L("本组所有来源按顺序展开并整理候选 IP。", "All sources in this group are expanded in order.") }}
        {{ L("新增来源自动沿用此模式。", "New sources inherit this mode.") }}
      </p>
    </div>

    <div class="min-w-0 space-y-2">
      <div class="flex flex-wrap items-center justify-between gap-2 md:min-h-[34px]">
        <label for="source-group-colo-filter" class="ui-label mb-0">{{ L("节点筛选（可选）", "Colo Filter (Optional)") }}</label>
        <UiSegmented :model-value="coloFilterMode" :options="coloModeOptions" :aria-label="L('节点筛选模式', 'Colo filter mode')" size="sm" @update:model-value="changeColoMode" />
      </div>
      <RegionTokenInput input-id="source-group-colo-filter" tags-class="min-h-11" :model-value="coloFilter" placeholder="JP,HKG,NRT,US,UK" @update:model-value="changeColoFilter" />
      <p v-if="!coloFilterMode" class="text-xs text-warning" role="status">{{ L("旧组含有来源级筛选；选择模式后会统一为输入组设置。", "Legacy group has per-source filters; choosing a mode unifies them at the group level.") }}</p>
      <p v-else class="text-xs text-ink-muted">{{ L("空列表不限制；国家码遵循 ISO 3166-1 alpha-2，UK 兼容为 GB。", "Empty means no restriction; country codes follow ISO 3166-1 alpha-2 (UK maps to GB).") }}</p>
    </div>

    <div class="flex flex-wrap items-center justify-between gap-2 border-t border-line-subtle pt-3 md:col-span-2">
      <span class="hidden text-xs text-ink-faint md:inline">{{ L("快捷组操作", "Quick Group Actions") }}</span>
      <div class="flex w-full flex-wrap items-center justify-end gap-2 md:w-auto">
        <UiButton variant="secondary" class="h-10 flex-1 md:flex-none" :disabled="!canCopy" @click.stop="emit('share')">{{ L("分享", "Share") }}</UiButton>
        <UiButton variant="secondary" class="h-10 flex-1 md:flex-none" @click.stop="emit('import-share')">{{ L("导入", "Import") }}</UiButton>
        <UiButton variant="ghost" class="h-10 w-full shrink-0 md:w-auto" :disabled="!canCopy" @click.stop="emit('copy')">{{ L("复制当前组并编辑", "Duplicate & Edit") }}</UiButton>
      </div>
    </div>
  </div>
</template>
