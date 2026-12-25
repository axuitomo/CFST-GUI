<script setup vapor lang="ts">
import { computed, ref } from "vue";
import { PhPlus, PhX } from "@phosphor-icons/vue";
import { schedulerDailyTimesFromText } from "../../lib/app/valueCoerce";
import { L } from "../../lib/i18n";

const props = defineProps<{
  modelValue: string;
  suggestions?: string[];
}>();

const emit = defineEmits<{
  (event: "update:modelValue", value: string): void;
  (event: "blur"): void;
}>();

const draft = ref("");

const times = computed(() => schedulerDailyTimesFromText(props.modelValue));
const unusedSuggestions = computed(() => (props.suggestions || []).filter((entry) => !times.value.includes(entry)));

function write(next: string[]) {
  emit("update:modelValue", next.join("\n"));
}

function addTime(value: string) {
  const normalized = schedulerDailyTimesFromText(value)[0] || "";
  if (!normalized || times.value.includes(normalized)) return;
  write([...times.value, normalized]);
  emit("blur");
}

function handleBlur() {
  if (draft.value) emit("blur");
}

function addDraft() {
  if (!draft.value) return;
  addTime(draft.value);
  draft.value = "";
}

function removeTime(value: string) {
  const next = times.value.filter((entry) => entry !== value);
  write(next);
  if (next.length > 0) {
    emit("blur");
  }
}
</script>

<template>
  <div class="space-y-2">
    <div v-if="times.length > 0" class="flex flex-wrap gap-2">
      <span v-for="time in times" :key="time" class="inline-flex max-w-full items-center gap-1 rounded-full border border-slate-200 bg-slate-100 px-2 py-0.5 font-mono text-xs font-semibold text-slate-600">
        {{ time }}
        <button type="button" class="shrink-0 text-slate-400 transition hover:text-rose-500" :aria-label="L('移除 {time}', 'Remove {time}', { time })" @click="removeTime(time)">
          <PhX size="12" />
        </button>
      </span>
    </div>
    <div class="flex flex-wrap items-center gap-2">
      <span class="block text-sm">
        <input v-model="draft" type="time" class="ui-field w-auto min-w-32" :aria-label="L('添加每日固定时间', 'Add daily time')" @change="addDraft" @blur="handleBlur" />
      </span>
      <div class="flex flex-wrap items-center gap-1.5 text-xs font-semibold">
        <button type="button" class="ui-button ui-button-ghost whitespace-nowrap px-4 py-2 text-sm lg:px-3 lg:py-1.5 lg:text-xs" :disabled="!draft" @click="addDraft">
          <PhPlus size="14" />
          {{ L("添加", "Add") }}
        </button>
        <button v-for="suggestion in unusedSuggestions" :key="suggestion" type="button" class="ui-chip whitespace-nowrap font-mono" @click="addTime(suggestion)">+ {{ suggestion }}</button>
      </div>
    </div>
    <p v-if="times.length === 0" class="text-xs text-amber-600">{{ L("尚未添加任何时间点。", "No time added yet.") }}</p>
  </div>
</template>
