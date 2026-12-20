<script setup vapor lang="ts">
import { PhCloud } from "@phosphor-icons/vue";
import { isComposingInputEvent } from "../../lib/app/ime";
import { L } from "../../lib/i18n";
import { inputValue, numberInputValue, selectValue } from "./helpers";
import type { CloudflarePushRecordType, CloudflarePushSettings, DnsPushTarget } from "./types";

const props = defineProps<{
  cloudflarePushDisabled: boolean;
  cloudflarePushPreviewCount: number;
  cloudflarePushSettings: CloudflarePushSettings;
  cloudflarePushing: boolean;
  cloudflareRoutingActive: boolean;
  cloudflareRoutingRuleCount: number;
  dnsPushTargets: DnsPushTarget[];
  platform: "desktop" | "mobile";
  selectedPushTargetLabel: string;
}>();

const emit = defineEmits<{
  (event: "push-cloudflare"): void;
  (event: "update-cloudflare-push-settings", settings: Partial<CloudflarePushSettings>): void;
}>();

function updateCloudflarePushProvider(event: Event) {
  emit("update-cloudflare-push-settings", { providerId: inputValue(event) });
}

function updateCloudflareRecordName(event: Event) {
  if (isComposingInputEvent(event)) return;
  emit("update-cloudflare-push-settings", { recordName: inputValue(event) });
}

function updateCloudflareRecordType(event: Event) {
  emit("update-cloudflare-push-settings", { recordType: selectValue(event) as CloudflarePushRecordType });
}

function updateCloudflareTopN(event: Event) {
  emit("update-cloudflare-push-settings", { topN: numberInputValue(event) });
}
</script>

<template>
  <div v-if="platform === 'desktop'" class="cf-push-panel grid gap-4 border-b px-5 py-4 md:grid-cols-[minmax(0,1fr)_9rem_8rem_auto] md:items-end">
    <div v-if="cloudflareRoutingActive" class="cf-push-routing md:col-span-3 rounded-lg border px-4 py-3 text-sm">
      <span class="cf-push-title block font-semibold">{{ L("目标记录与分流推送", "Target Record & Routing Push") }}</span>
      <span class="cf-push-copy mt-1 block text-xs">{{
        L("会先推送设置页主记录，再按 {count} 条启用分流规则继续推送；阶段测试结果、平台 Top N 和规则 Top N 控制最终数量。", "Pushes the primary record from Settings first, then continues with {count} enabled routing rules; stage results, provider Top N, and rule Top N determine the final count.", {
          count: cloudflareRoutingRuleCount,
        })
      }}</span>
    </div>
    <label v-if="dnsPushTargets.length > 1" class="md:col-span-4">
      <span class="ui-label">{{ L("推送平台", "Push Provider") }}</span>
      <select :value="cloudflarePushSettings.providerId" class="ui-field" @change="updateCloudflarePushProvider">
        <option v-for="target in dnsPushTargets" :key="target.id" :value="target.id">{{ target.label }}</option>
      </select>
    </label>
    <template v-if="!cloudflareRoutingActive">
      <label>
        <span class="ui-label">{{ L("记录名称", "Record Name") }}</span>
        <input :value="cloudflarePushSettings.recordName" type="text" class="ui-field font-mono" placeholder="edge.example.com" @input="updateCloudflareRecordName" />
      </label>
      <label>
        <span class="ui-label">{{ L("记录类型", "Record Type") }}</span>
        <select :value="cloudflarePushSettings.recordType" class="ui-field" @change="updateCloudflareRecordType">
          <option value="ALL">ALL / A + AAAA</option>
          <option value="A">A / IPv4</option>
          <option value="AAAA">AAAA / IPv6</option>
        </select>
      </label>
    </template>
    <label>
      <span class="ui-label">{{ L("推送上限", "Push Limit") }}</span>
      <input :value="cloudflarePushSettings.topN" min="0" type="number" class="ui-field" @input="updateCloudflareTopN" />
    </label>
    <button type="button" class="ui-button ui-button-primary whitespace-nowrap" :disabled="cloudflarePushDisabled" @click="$emit('push-cloudflare')">
      <PhCloud size="16" weight="fill" />
      {{ cloudflarePushing ? L("推送中", "Pushing") : cloudflareRoutingActive ? L("推送目标", "Push Targets") : L("推送 {target}", "Push {target}", { target: selectedPushTargetLabel }) }}
    </button>
    <p class="cf-push-copy md:col-span-4 text-xs">
      <template v-if="cloudflareRoutingActive">{{ L("凭据、TTL 和目标记录名沿用设置页；主目标推送后，当前可见列表会继续交给分流规则筛选。", "Credentials, TTL, and target record name follow Settings; after pushing the primary target, the visible list is filtered by routing rules.") }}</template>
      <template v-else>{{
        L("凭据和 TTL 沿用设置页；本面板只覆盖本次推送目标和数量。0 表示当前可见列表不限数量；本次预计推送 {count} 条。", "Credentials and TTL follow Settings; this panel overrides only this push's target and count. 0 means unlimited for the visible list; estimated {count} records.", {
          count: cloudflarePushPreviewCount,
        })
      }}</template>
    </p>
  </div>

  <div v-else class="cf-push-panel mt-4 grid gap-3 rounded-xl border p-3">
    <div v-if="cloudflareRoutingActive" class="cf-push-routing rounded-lg border px-3 py-2 text-sm">
      <span class="cf-push-title block font-semibold">{{ L("目标记录与分流推送", "Target Record & Routing Push") }}</span>
      <span class="cf-push-copy mt-1 block text-xs">{{ L("先推送设置页主记录，再按 {count} 条启用分流规则继续推送。", "Pushes the primary record from Settings first, then continues with {count} enabled routing rules.", { count: cloudflareRoutingRuleCount }) }}</span>
    </div>
    <label v-if="dnsPushTargets.length > 1">
      <span class="ui-label">{{ L("推送平台", "Push Provider") }}</span>
      <select :value="cloudflarePushSettings.providerId" class="ui-field" @change="updateCloudflarePushProvider">
        <option v-for="target in dnsPushTargets" :key="target.id" :value="target.id">{{ target.label }}</option>
      </select>
    </label>
    <template v-if="!cloudflareRoutingActive">
      <label>
        <span class="ui-label">{{ L("记录名称", "Record Name") }}</span>
        <input :value="cloudflarePushSettings.recordName" type="text" class="ui-field font-mono" placeholder="edge.example.com" @input="updateCloudflareRecordName" />
      </label>
      <div class="grid grid-cols-2 gap-3">
        <label>
          <span class="ui-label">{{ L("记录类型", "Record Type") }}</span>
          <select :value="cloudflarePushSettings.recordType" class="ui-field" @change="updateCloudflareRecordType">
            <option value="ALL">ALL</option>
            <option value="A">A</option>
            <option value="AAAA">AAAA</option>
          </select>
        </label>
      </div>
    </template>
    <label>
      <span class="ui-label">{{ L("推送上限", "Push Limit") }}</span>
      <input :value="cloudflarePushSettings.topN" min="0" type="number" class="ui-field" @input="updateCloudflareTopN" />
    </label>
    <button type="button" class="ui-button ui-button-primary w-full px-3 py-2 text-xs" :disabled="cloudflarePushDisabled" @click="$emit('push-cloudflare')">
      <PhCloud size="14" weight="fill" />
      {{ cloudflarePushing ? L("推送中", "Pushing") : cloudflareRoutingActive ? L("推送目标", "Push Targets") : L("推送 {target}", "Push {target}", { target: selectedPushTargetLabel }) }}
    </button>
    <p class="cf-push-copy text-xs">
      <template v-if="cloudflareRoutingActive">{{ L("凭据、TTL 和目标记录名沿用设置页；主目标推送后继续筛选分流规则。", "Credentials, TTL, and target record name follow Settings; routing rules are filtered after pushing the primary target.") }}</template>
      <template v-else>{{ L("凭据和 TTL 沿用设置页；仅覆盖本次目标和数量。0 表示不限数量；预计推送 {count} 条。", "Credentials and TTL follow Settings; overrides only this push's target and count. 0 means unlimited; estimated {count} records.", { count: cloudflarePushPreviewCount }) }}</template>
    </p>
  </div>
</template>
