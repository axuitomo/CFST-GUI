<script setup vapor lang="ts">
import { computed, ref } from "vue";
import IconPhArrowsLeftRight from "~icons/ph/arrows-left-right";
import IconPhCaretDown from "~icons/ph/caret-down";
import type { DnsRecordSnapshot, ProbeResult } from "../../lib/bridge";
import type { DnsProviderForm } from "../../lib/config/settingsForm";
import { buildDnsPushDiff, type DnsPushDiffKind } from "../../lib/dns/pushPreview";
import { L } from "../../lib/i18n";
import UiBadge from "../ui/UiBadge.vue";
import UiCard from "../ui/UiCard.vue";
import UiEmptyState from "../ui/UiEmptyState.vue";

const props = defineProps<{
  liveRecords: DnsRecordSnapshot[];
  provider: DnsProviderForm | null | undefined;
  resultRows: ProbeResult[];
}>();

const open = ref(false);
const diff = computed(() =>
  buildDnsPushDiff({
    liveRecords: props.liveRecords,
    provider: props.provider,
    rows: props.resultRows,
  }),
);

const actionMeta: Record<DnsPushDiffKind, { badge: string; label: string; symbol: string }> = {
  get add() {
    return { badge: "bg-success-surface text-success", label: L("新增", "Add"), symbol: "+" };
  },
  get blocked_cname() {
    return { badge: "bg-warning-surface text-warning", label: L("CNAME 拦截", "CNAME Block"), symbol: "!" };
  },
  get delete() {
    return { badge: "bg-danger-surface text-danger", label: L("移除", "Delete"), symbol: "-" };
  },
  get unchanged() {
    return { badge: "bg-surface-muted text-ink-secondary", label: L("不变", "Keep"), symbol: "=" };
  },
  get update() {
    return { badge: "bg-info-surface text-info", label: L("替换", "Replace"), symbol: "~" };
  },
};
</script>

<template>
  <UiCard as="article" padding="none" class="overflow-hidden">
    <button type="button" class="flex w-full items-center justify-between gap-3 bg-surface-soft px-5 py-3 text-left transition hover:bg-surface-hover" :aria-expanded="open" @click="open = !open">
      <div class="min-w-0">
        <h3 class="flex items-center gap-2 text-sm font-semibold text-ink sm:text-base">
          <IconPhArrowsLeftRight class="shrink-0 text-primary" width="18" height="18" aria-hidden="true" />
          <span>{{ L("演练推送 Diff（只读）", "Push Diff Dry-run (Read-only)") }}</span>
        </h3>
        <p class="mt-0.5 text-xs text-ink-muted">{{ L("基于当前线上快照与最新测速结果本地推演，不会改动线上 DNS。", "Computed locally from live snapshot and current results; never modifies live DNS.") }}</p>
      </div>
      <div class="flex shrink-0 items-center gap-2">
        <UiBadge v-if="diff.add > 0" tone="success">+{{ diff.add }}</UiBadge>
        <UiBadge v-if="diff.update > 0" tone="info">~{{ diff.update }}</UiBadge>
        <UiBadge v-if="diff.delete > 0" tone="danger">-{{ diff.delete }}</UiBadge>
        <UiBadge v-if="diff.blockedCname > 0" tone="warning">!{{ diff.blockedCname }}</UiBadge>
        <IconPhCaretDown class="text-ink-faint transition" :class="open ? 'rotate-180' : ''" width="16" height="16" aria-hidden="true" />
      </div>
    </button>

    <div v-if="open" class="border-t border-line p-4">
      <UiEmptyState v-if="!provider" compact :title="L('当前平台尚未在系统配置中找到对应推送配置。', 'No matching provider configuration found in Settings.')" />
      <UiEmptyState v-else-if="resultRows.length === 0" compact :title="L('还没有可用的测速结果，先运行一次测速再查看推送差异。', 'No probe results yet. Run a probe to preview DNS changes.')" />
      <UiEmptyState v-else-if="diff.items.length === 0" compact :title="L('当前平台未配置主记录名或启用的分流规则，或结果中没有匹配项。', 'No primary record name or active routing rules match the current results.')" />
      <div v-else class="space-y-2">
        <div class="flex flex-wrap items-center gap-2 text-xs text-ink-muted">
          <span>{{ L("目标平台：{name}", "Provider: {name}", { name: provider.label || provider.provider }) }}</span>
          <UiBadge tone="info">{{ L("共 {count} 条变更评估", "{count} entries", { count: diff.items.length }) }}</UiBadge>
          <UiBadge tone="neutral">{{ L("不变 {count}", "Unchanged {count}", { count: diff.unchanged }) }}</UiBadge>
        </div>

        <ul class="divide-y divide-line-subtle rounded-card border border-line">
          <li v-for="item in diff.items" :key="item.key" class="flex flex-wrap items-center justify-between gap-2 px-3 py-2 text-xs">
            <div class="flex min-w-0 flex-1 flex-wrap items-center gap-2">
              <span class="inline-flex h-5 w-5 shrink-0 items-center justify-center rounded-control font-mono font-bold" :class="actionMeta[item.action].badge">{{ actionMeta[item.action].symbol }}</span>
              <span class="rounded-control px-1.5 py-0.5 text-[11px] font-semibold" :class="actionMeta[item.action].badge">{{ actionMeta[item.action].label }}</span>
              <span class="font-mono font-semibold text-ink">{{ item.recordName }}</span>
              <UiBadge tone="info" class="text-[10px]">{{ item.recordType }}</UiBadge>
              <span v-if="item.ruleName" class="text-[11px] text-ink-faint">[{{ item.ruleName }}]</span>
            </div>
            <div class="min-w-0 break-all font-mono text-[11px] text-ink-secondary">
              <template v-if="item.action === 'update'">
                <span class="line-through opacity-60">{{ item.currentContent }}</span>
                <span class="mx-1.5 text-ink-faint">→</span>
                <span class="font-semibold text-info">{{ item.nextContent }}</span>
              </template>
              <template v-else-if="item.action === 'add'">
                <span class="font-semibold text-success">{{ item.nextContent }}</span>
              </template>
              <template v-else-if="item.action === 'delete'">
                <span class="line-through text-danger">{{ item.currentContent }}</span>
              </template>
              <template v-else-if="item.action === 'blocked_cname'">
                <span>{{ item.currentContent }}</span>
                <span class="mx-1.5 text-warning">✕</span>
                <span>{{ item.nextContent }}</span>
              </template>
              <template v-else>
                <span>{{ item.currentContent }}</span>
              </template>
            </div>
          </li>
        </ul>
      </div>
    </div>
  </UiCard>
</template>
