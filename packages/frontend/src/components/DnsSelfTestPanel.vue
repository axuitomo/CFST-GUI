<script setup vapor lang="ts">
import { computed, ref, watch } from "vue";
import IconPhArrowsClockwise from "~icons/ph/arrows-clockwise";
import IconPhCheckCircle from "~icons/ph/check-circle";
import IconPhFlask from "~icons/ph/flask";
import IconPhMinusCircle from "~icons/ph/minus-circle";
import IconPhXCircle from "~icons/ph/x-circle";
import type { DnsSelfTestProviderOption, DnsSelfTestResult, DnsSelfTestStage } from "../lib/bridge";
import { L } from "../lib/i18n";
import UiBadge from "./ui/UiBadge.vue";
import UiButton from "./ui/UiButton.vue";
import UiCard from "./ui/UiCard.vue";
import UiInput from "./ui/UiInput.vue";

const { providers, running, result, compact } = defineProps<{
  providers: DnsSelfTestProviderOption[];
  running: boolean;
  result: DnsSelfTestResult | null;
  compact?: boolean;
}>();

const emit = defineEmits<{
  (event: "run", payload: { providerId: string; testName: string }): void;
}>();

const providerId = ref(providers[0]?.id ?? "");
const testName = ref(defaultTestName(providers[0]));
const lastDefaultName = ref(testName.value);
const confirmed = ref(false);

function defaultTestName(provider: DnsSelfTestProviderOption | undefined) {
  const base = provider?.zoneName.trim().replace(/\.$/, "").toLowerCase() ?? "";
  return base ? `cfst-selftest.${base}` : "";
}

const selectedProvider = computed(() => providers.find((provider) => provider.id === providerId.value));
const normalizedName = computed(() => testName.value.trim().replace(/\.$/, "").toLowerCase());
const baseName = computed(() => selectedProvider.value?.zoneName.trim().replace(/\.$/, "").toLowerCase() ?? "");
const nameProblem = computed(() => {
  if (!selectedProvider.value) {
    return L("请先选择 DNS 推送平台", "Select a DNS push provider first");
  }
  if (!baseName.value) {
    return L("当前平台没有填写推送记录名，无法自检", "Current provider has no push record name configured");
  }
  if (!normalizedName.value) {
    return L("请填写测试记录名", "Enter a test record name");
  }
  if (normalizedName.value === baseName.value) {
    return L("测试记录名不能等于主域名/推送记录名", "Test record name cannot equal the apex or push record name");
  }
  if (!normalizedName.value.endsWith(`.${baseName.value}`)) {
    return L("测试记录名必须是 {zone} 的子域名", "Test record name must be a subdomain of {zone}", { zone: baseName.value });
  }
  if (normalizedName.value.includes("*")) {
    return L("测试记录名不能包含通配符", "Test record name cannot contain wildcards");
  }
  const label = normalizedName.value.slice(0, -(baseName.value.length + 1));
  if (label !== "cfst-selftest" && !label.startsWith("cfst-selftest.")) {
    return L("测试记录名必须以 cfst-selftest 开头，避免误用生产子域名", "Test record name must start with cfst-selftest to avoid affecting production records");
  }
  if (label.endsWith(".")) {
    return L("测试记录名格式无效", "Invalid test record name format");
  }
  return "";
});
const canRun = computed(() => !running && !nameProblem.value && confirmed.value);

watch(
  () => providers.map((provider) => `${provider.id}:${provider.recordName}:${provider.zoneName}`).join("|"),
  () => {
    if (!providers.some((provider) => provider.id === providerId.value)) {
      providerId.value = providers[0]?.id ?? "";
    }
    const nextDefault = defaultTestName(selectedProvider.value);
    // 子域名列表异步加载后主域名可能才变为准确值；只替换仍是默认值的内容，
    // 已经手填的测试记录名保留。
    if (!testName.value || testName.value === lastDefaultName.value) {
      testName.value = nextDefault;
    }
    lastDefaultName.value = nextDefault;
    confirmed.value = false;
  },
);

watch(providerId, () => {
  testName.value = defaultTestName(selectedProvider.value);
  lastDefaultName.value = testName.value;
  confirmed.value = false;
});

function runSelfTest() {
  if (!canRun.value || !selectedProvider.value) {
    return;
  }
  emit("run", { providerId: providerId.value, testName: normalizedName.value });
}

function stageClass(stage: DnsSelfTestStage) {
  switch (stage.status) {
    case "passed":
      return "border-success-line bg-success-surface";
    case "failed":
      return "border-danger-line bg-danger-surface";
    default:
      return "border-line bg-surface-soft";
  }
}

function stageIconClass(stage: DnsSelfTestStage) {
  switch (stage.status) {
    case "passed":
      return "text-success";
    case "failed":
      return "text-danger";
    default:
      return "text-ink-faint";
  }
}

function statusLabel(stage: DnsSelfTestStage) {
  switch (stage.status) {
    case "passed":
      return L("通过", "Passed");
    case "failed":
      return L("失败", "Failed");
    default:
      return L("跳过", "Skipped");
  }
}
</script>

<template>
  <UiCard as="article" padding="none" class="overflow-hidden">
    <div class="border-b border-line bg-surface-soft px-5 py-4">
      <div class="flex flex-wrap items-start justify-between gap-4">
        <div class="min-w-0">
          <h3 class="flex items-center text-base font-semibold text-ink">
            <IconPhFlask class="mr-2 text-primary" width="20" height="20" aria-hidden="true" />
            {{ L("DNS 平台自检", "DNS Provider Self-Test") }}
          </h3>
          <p class="mt-1 text-sm text-ink-muted">{{ L("读取、上传、幂等、换血、属性更新与 CNAME 拦截/替换，全部只落在测试记录名上，跑完自动清理。", "Read, upload, idempotency, replacement, attribute update, and CNAME handling run strictly on the test record and clean up afterward.") }}</p>
        </div>
        <UiBadge tone="info">{{ running ? L("执行中", "Running") : L("不会触碰推送记录名", "Push record untouched") }}</UiBadge>
      </div>
    </div>

    <div class="space-y-4 p-5">
      <div class="grid gap-3" :class="compact ? '' : 'md:grid-cols-2'">
        <label class="block">
          <span class="ui-label">{{ L("测试平台", "Provider") }}</span>
          <select v-model="providerId" class="ui-field" :disabled="running || providers.length === 0">
            <option v-for="provider in providers" :key="provider.id" :value="provider.id">{{ provider.label }}</option>
          </select>
        </label>
        <label class="block">
          <span class="ui-label">{{ L("测试记录名", "Test Record Name") }}</span>
          <UiInput v-model="testName" :disabled="running" placeholder="cfst-selftest.example.com" class="font-mono" />
        </label>
      </div>

      <p v-if="selectedProvider?.provider === 'dnshe'" class="text-xs text-ink-muted">{{ L("DNSHE 固定使用主域名 {zone} 下的 cfst-selftest 子域自检，不跟随推送记录名。", "DNSHE always tests under cfst-selftest.{zone}, independent of the push record name.", { zone: baseName }) }}</p>

      <p v-if="nameProblem" class="text-xs text-warning">{{ nameProblem }}</p>
      <p v-else class="text-xs text-ink-muted">{{ L("只在 {name} 上写入 A / AAAA / CNAME；TXT、MX 等非托管记录与同 zone 其它名字不会被改动。", "Only writes A / AAAA / CNAME on {name}; unmanaged records and other names in the zone remain untouched.", { name: normalizedName }) }}</p>

      <UiCard tone="warning" padding="sm" class="px-4 py-3 text-xs leading-relaxed text-warning">
        {{
          L(
            "自检会真实调用平台 API，并临时写入、更新、删除上述测试记录名下的记录。若中途失败，会在阶段详情里列出残留记录，按 id 手动清理即可。",
            "Self-test calls the real provider API to temporarily create, update, and delete records on the test subdomain. Any leftover record IDs on failure will be listed in stage details.",
          )
        }}
      </UiCard>

      <div class="flex flex-wrap items-center justify-between gap-3">
        <label class="flex min-w-0 items-center gap-2 text-sm text-ink-secondary">
          <input v-model="confirmed" type="checkbox" class="h-4 w-4 accent-primary" :disabled="running" />
          {{ L("我确认在测试记录名上执行真实写入", "I confirm running live writes on the test record") }}
        </label>
        <UiButton variant="primary" :disabled="!canRun" @click="runSelfTest">
          <IconPhArrowsClockwise v-if="running" class="animate-spin" width="16" height="16" aria-hidden="true" />
          <IconPhFlask v-else width="16" height="16" aria-hidden="true" />
          {{ running ? L("自检执行中", "Running Self-Test") : L("开始自检", "Start Self-Test") }}
        </UiButton>
      </div>

      <div v-if="result" class="space-y-3 border-t border-line pt-4">
        <div class="flex flex-wrap items-center gap-2 text-sm">
          <span class="font-semibold text-ink">{{ result.test_name }}</span>
          <UiBadge tone="success">{{ L("通过 {count}", "Passed {count}", { count: result.passed }) }}</UiBadge>
          <UiBadge v-if="result.failed > 0" tone="danger">{{ L("失败 {count}", "Failed {count}", { count: result.failed }) }}</UiBadge>
          <UiBadge v-if="result.skipped > 0" tone="neutral">{{ L("跳过 {count}", "Skipped {count}", { count: result.skipped }) }}</UiBadge>
          <UiBadge :tone="result.wrote_records ? (result.cleanup_ok ? 'info' : 'danger') : 'neutral'">
            {{ result.wrote_records ? (result.cleanup_ok ? L("已清理测试记录", "Test records cleaned up") : L("测试记录可能残留", "Test records may remain")) : L("未写入测试记录", "No records written") }}
          </UiBadge>
        </div>

        <div class="space-y-2">
          <div v-for="stage in result.stages" :key="stage.id" class="rounded-card border px-3 py-2.5" :class="stageClass(stage)">
            <div class="flex items-start gap-2.5">
              <IconPhCheckCircle v-if="stage.status === 'passed'" class="mt-0.5 shrink-0" :class="stageIconClass(stage)" width="18" height="18" aria-hidden="true" />
              <IconPhXCircle v-else-if="stage.status === 'failed'" class="mt-0.5 shrink-0" :class="stageIconClass(stage)" width="18" height="18" aria-hidden="true" />
              <IconPhMinusCircle v-else class="mt-0.5 shrink-0" :class="stageIconClass(stage)" width="18" height="18" aria-hidden="true" />
              <div class="min-w-0 flex-1">
                <div class="flex flex-wrap items-center gap-2">
                  <span class="text-sm font-semibold text-ink">{{ stage.title }}</span>
                  <span class="text-xs text-ink-muted">{{ statusLabel(stage) }}</span>
                  <span v-if="stage.duration_ms > 0" class="text-xs tabular-nums text-ink-faint">{{ stage.duration_ms }} ms</span>
                </div>
                <p class="mt-1 break-words text-xs leading-relaxed text-ink-secondary">{{ stage.message }}</p>
              </div>
            </div>
          </div>
        </div>

        <UiCard v-if="result.warnings.length > 0" tone="subtle" padding="sm" class="px-4 py-3">
          <p class="text-xs font-semibold text-ink-secondary">{{ L("警告", "Warnings") }}</p>
          <ul class="mt-1 space-y-1 text-xs text-ink-secondary">
            <li v-for="warning in result.warnings" :key="warning" class="break-words">· {{ warning }}</li>
          </ul>
        </UiCard>

        <p v-if="result.wrote_records && result.failed > 0 && !result.cleanup_ok" class="text-xs text-danger">
          {{ L("清理未完成，测试记录可能仍在线上；请按失败阶段里的记录 id 手动删除，避免留下测试解析。", "Cleanup incomplete; test records may still exist. Delete them manually using the IDs listed in the failed stage.") }}
        </p>
      </div>
    </div>
  </UiCard>
</template>
