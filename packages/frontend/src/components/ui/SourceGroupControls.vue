<script setup vapor lang="ts">
import type { ColoFilterMode, SourceIPMode } from "../../lib/bridge";
import type { SourceGroupIPMode } from "../../lib/sources/groups";
import { appendRegionPresetCodes } from "../../lib/results/regionPresets";
import RegionPresetChips from "./RegionPresetChips.vue";

const props = defineProps<{ mode: SourceGroupIPMode; canCopy: boolean; coloFilter: string; coloFilterMode: ColoFilterMode | "" }>();
const emit = defineEmits<{
  (event: "mode-change", mode: SourceIPMode): void;
  (event: "colo-filter-change", filter: string): void;
  (event: "colo-filter-mode-change", mode: ColoFilterMode): void;
  (event: "copy"): void;
  (event: "share"): void;
  (event: "import-share"): void;
}>();
function changeMode(event: Event) {
  const mode = (event.target as HTMLSelectElement).value;
  if (mode === "traverse" || mode === "mcis") emit("mode-change", mode);
}
function changeColoMode(mode: ColoFilterMode) {
  emit("colo-filter-mode-change", mode);
}
function changeColoFilter(event: Event) {
  emit("colo-filter-change", (event.target as HTMLInputElement).value);
}
function applyRegionPreset(codes: readonly string[]) {
  emit("colo-filter-change", appendRegionPresetCodes(props.coloFilter, codes));
}
</script>

<template>
  <div class="grid gap-4 border-t border-slate-100 px-4 py-4 sm:px-5 md:grid-cols-2 md:gap-5">
    <div class="min-w-0 space-y-2">
      <div class="flex items-center md:min-h-[34px]">
        <label for="source-group-ip-mode" class="ui-label mb-0">输入组 IP 模式</label>
      </div>
      <select id="source-group-ip-mode" :value="mode" class="ui-field h-11" @change="changeMode">
        <option v-if="!mode" value="" disabled>旧组含不同模式，请选择统一模式</option>
        <option value="traverse">逐个检查</option>
        <option value="mcis">MICS 抽样</option>
      </select>
      <p v-if="!mode" class="text-xs text-amber-700" role="status">旧配置中的来源模式不同，暂按原设置运行。选择后将统一应用到本组所有来源。</p>
      <p v-else class="text-xs text-slate-500">{{ mode === "mcis" ? "本组所有来源先按 MICS 抽样筛选候选，再进行最终测速。" : "本组所有来源按顺序展开并整理候选 IP。" }} 新增来源自动沿用此模式。</p>
    </div>

    <div class="min-w-0 space-y-2">
      <div class="flex flex-wrap items-center justify-between gap-2 md:min-h-[34px]">
        <label for="source-group-colo-filter" class="ui-label mb-0">节点筛选（可选）</label>
        <div class="flex shrink-0 gap-1 rounded-lg border border-slate-200 bg-slate-100 p-0.5" role="group" aria-label="节点筛选模式">
          <button type="button" class="ui-button h-7 px-2.5 text-xs" :class="coloFilterMode === 'allow' ? 'bg-white text-slate-900 shadow-sm' : 'text-slate-500'" @click="changeColoMode('allow')">白名单</button>
          <button type="button" class="ui-button h-7 px-2.5 text-xs" :class="coloFilterMode === 'deny' ? 'bg-white text-slate-900 shadow-sm' : 'text-slate-500'" @click="changeColoMode('deny')">黑名单</button>
        </div>
      </div>
      <input id="source-group-colo-filter" :value="coloFilter" placeholder="JP,HKG,NRT,US,UK" type="text" class="ui-field h-11 font-mono" @input="changeColoFilter" />
      <RegionPresetChips @select="applyRegionPreset" />
      <p v-if="!coloFilterMode" class="text-xs text-amber-700" role="status">旧组含有来源级筛选；选择模式后会统一为输入组设置。</p>
      <p v-else class="text-xs text-slate-500">空列表不限制；国家码遵循 ISO 3166-1 alpha-2，UK 兼容为 GB。</p>
    </div>

    <div class="flex flex-wrap items-center justify-between gap-2 border-t border-slate-100 pt-3 md:col-span-2">
      <span class="hidden text-xs text-slate-400 md:inline">快捷组操作</span>
      <div class="flex w-full flex-wrap items-center justify-end gap-2 md:w-auto">
        <button type="button" class="ui-button ui-button-secondary h-10 flex-1 whitespace-nowrap md:flex-none" :disabled="!canCopy" @click.stop="emit('share')">分享</button>
        <button type="button" class="ui-button ui-button-secondary h-10 flex-1 whitespace-nowrap md:flex-none" @click.stop="emit('import-share')">导入</button>
        <button type="button" class="ui-button ui-button-ghost h-10 w-full shrink-0 whitespace-nowrap md:w-auto" :disabled="!canCopy" @click.stop="emit('copy')">复制当前组并编辑</button>
      </div>
    </div>
  </div>
</template>
