<script setup vapor lang="ts">
import { PhArrowsClockwise, PhCaretDown, PhEye, PhEyeSlash } from "@phosphor-icons/vue";
import type { DNSSubdomainSnapshot } from "../../lib/bridge";
import type { DnsProviderForm } from "../../lib/config/settingsForm";
import { dnsProviderCredentialLabels, dnsProviderPlatformLabel, dnsProviderRecordNameHint, dnsProviderSpec } from "../../lib/dns/providerRegistry";
import { appendRegionPresetCodes } from "../../lib/results/regionPresets";
import { L } from "../../lib/i18n";
import RegionPresetChips from "../ui/RegionPresetChips.vue";
import { createCloudflareRoutingRule } from "./dnsProviderSectionHelpers";
import { ttlOptions } from "./types";

const props = defineProps<{
  activeOptionId: string | undefined;
  collapsedRuleIds: Set<string>;
  entry: DnsProviderForm;
  expanded: boolean;
  popoverId: string;
  selectedSubdomain: DNSSubdomainSnapshot | undefined;
  statusClass: string;
  statusText: string;
  subdomainError: string | undefined;
  subdomainOpen: boolean;
  subdomainPreview: string;
  subdomains: DNSSubdomainSnapshot[];
  subdomainsLoading: boolean;
  targetSummary: string;
  title: string;
  visibleSecrets: Set<string>;
}>();

defineEmits<{
  (event: "input-subdomain", payload: { anchor: HTMLInputElement; event: Event }): void;
  (event: "keydown-subdomain", keyboardEvent: KeyboardEvent): void;
  (event: "load-subdomains", providerId: string): void;
  (event: "open-subdomain", anchor: HTMLInputElement | null): void;
  (event: "remove"): void;
  (event: "toggle-card"): void;
}>();

function toggleCloudflareRoutingRule(id: string) {
  const collapsed = props.collapsedRuleIds;
  if (collapsed.has(id)) collapsed.delete(id);
  else collapsed.add(id);
}

function addCloudflareRoutingRule(provider: DnsProviderForm) {
  provider.routingRules.push(createCloudflareRoutingRule(provider));
}

function removeCloudflareRoutingRule(provider: DnsProviderForm, index: number) {
  provider.routingRules.splice(index, 1);
}

function dnsProviderSecretsVisible(key: string) {
  return props.visibleSecrets.has(key);
}

function toggleDnsProviderSecrets(key: string) {
  const visible = props.visibleSecrets;
  if (visible.has(key)) visible.delete(key);
  else visible.add(key);
}
</script>

<template>
  <div class="rounded-xl border border-slate-200 bg-slate-50/70">
    <div class="flex flex-wrap items-center justify-between gap-3 px-4 py-3">
      <button type="button" class="flex min-w-0 flex-1 basis-[13rem] items-center gap-2 text-left" :aria-expanded="expanded" :aria-label="`${expanded ? L('折叠', 'Collapse') : L('展开', 'Expand')} ${title}`" @click="$emit('toggle-card')">
        <span class="min-w-0 flex-1">
          <span class="flex min-w-0 items-center gap-2">
            <span class="min-w-0 truncate text-sm font-semibold text-slate-700">{{ title }}</span>
            <span class="ui-pill shrink-0" :class="statusClass">{{ statusText }}</span>
          </span>
          <span class="block truncate text-xs text-slate-500">{{ dnsProviderPlatformLabel(entry.provider) }} · {{ targetSummary }}</span>
        </span>
        <PhCaretDown class="shrink-0 text-slate-400 transition" :class="expanded ? 'rotate-180' : ''" size="16" />
      </button>
      <div class="flex shrink-0 items-center gap-4">
        <label class="flex items-center gap-2 text-sm text-slate-600">
          <input v-model="entry.enabled" type="checkbox" class="h-4 w-4 rounded border-slate-300 text-primary focus:ring-primary" />
          {{ L("启用", "Enabled") }}
        </label>
        <button type="button" class="text-sm font-semibold text-rose-600 hover:text-rose-700" @click="$emit('remove')">{{ L("删除", "Delete") }}</button>
      </div>
    </div>

    <div v-show="expanded" class="space-y-3 border-t border-slate-200 p-4">
      <div class="grid gap-3 md:grid-cols-2">
        <label>
          <span class="ui-label">{{ L("平台备注名", "Provider Label") }}</span>
          <input v-model="entry.label" type="text" class="ui-field" :placeholder="L('主域名 / 备用域名', 'Primary / Backup')" />
        </label>
        <label>
          <span class="ui-label">{{ dnsProviderSpec(entry.provider).tokenOnly ? L("记录名称", "Record Name") : L("完整域名", "Full Domain") }}</span>
          <input v-model="entry.recordName" :placeholder="dnsProviderSpec(entry.provider).tokenOnly ? 'edge.example.com' : 'api.example.com'" type="text" class="ui-field font-mono" />
          <p v-if="!dnsProviderSpec(entry.provider).tokenOnly" class="mt-2 text-xs text-slate-500">{{ dnsProviderRecordNameHint(entry.provider) }}</p>
        </label>

        <template v-if="!dnsProviderSpec(entry.provider).tokenOnly">
          <label>
            <span class="ui-label">{{ dnsProviderCredentialLabels(entry.provider).idLabel }}</span>
            <input v-model="entry.apiKey" :placeholder="entry.maskedKey || dnsProviderCredentialLabels(entry.provider).idPlaceholder" :type="dnsProviderSecretsVisible(entry.id) ? 'text' : 'password'" class="ui-field font-mono" autocomplete="off" />
          </label>
          <label>
            <span class="ui-label">{{ dnsProviderCredentialLabels(entry.provider).secretLabel }}</span>
            <input v-model="entry.apiSecret" :placeholder="entry.maskedSecret || dnsProviderCredentialLabels(entry.provider).secretHint" :type="dnsProviderSecretsVisible(entry.id) ? 'text' : 'password'" class="ui-field font-mono" autocomplete="off" />
          </label>
          <div class="flex justify-end md:col-span-2">
            <button type="button" class="ui-button ui-button-ghost px-4" @click="toggleDnsProviderSecrets(entry.id)">
              <component :is="dnsProviderSecretsVisible(entry.id) ? PhEyeSlash : PhEye" :size="18" />
              {{ dnsProviderSecretsVisible(entry.id) ? L("隐藏凭据", "Hide Credentials") : L("显示凭据", "Show Credentials") }}
            </button>
          </div>
          <div v-if="dnsProviderSpec(entry.provider).supportsSubdomain" class="md:col-span-2">
            <label :for="`dns-provider-subdomain-${entry.id}`" class="ui-label">{{ L("子域名（可选）", "Subdomain (Optional)") }}</label>
            <div class="grid gap-2 sm:grid-cols-[minmax(0,1fr)_auto] sm:gap-3">
              <input
                :id="`dns-provider-subdomain-${entry.id}`"
                v-model="entry.subdomain"
                autocomplete="off"
                role="combobox"
                aria-autocomplete="list"
                :aria-expanded="subdomainOpen"
                :aria-controls="subdomainOpen ? popoverId : undefined"
                :aria-activedescendant="subdomainOpen ? activeOptionId : undefined"
                class="ui-field font-mono"
                placeholder="test"
                type="text"
                @focus="$emit('open-subdomain', $event.currentTarget as HTMLInputElement)"
                @click="$emit('open-subdomain', $event.currentTarget as HTMLInputElement)"
                @input="$emit('input-subdomain', { anchor: $event.currentTarget as HTMLInputElement, event: $event })"
                @keydown="$emit('keydown-subdomain', $event)"
              />
              <button type="button" class="ui-button ui-button-secondary px-4" :disabled="subdomainsLoading" @click="$emit('load-subdomains', entry.id)">
                <PhArrowsClockwise :class="{ 'animate-spin': subdomainsLoading }" size="16" />
                {{ subdomainsLoading ? L("读取中", "Loading") : L("读取子域名", "Load Subdomains") }}
              </button>
            </div>
            <p class="mt-2 text-xs text-slate-500">
              {{ L("填子域名标签（如 test）或完整域名；账号下没有同名子域时，标签会解析为 test.<上方完整域名>，留空时按上方完整域名匹配。", "Enter a subdomain label (e.g. test) or full domain; labels resolve as test.<full domain> when needed, or leave blank to match the full domain above.") }}
            </p>
            <div class="mt-2 flex flex-wrap items-center gap-2 text-xs">
              <span class="text-slate-500">{{ L("当前目标：", "Target: ") }}</span>
              <span class="ui-pill bg-sky-50 font-mono text-sky-700">{{ subdomainPreview }}</span>
              <span v-if="selectedSubdomain" class="ui-pill bg-emerald-50 text-emerald-700">{{ selectedSubdomain.status || L("已选择", "Selected") }}</span>
            </div>
            <p v-if="subdomains.length > 0" class="mt-2 text-xs text-slate-500">{{ L("已读取 {count} 个子域名，可在输入框中输入标签或从下拉提示中选择。", "Loaded {count} subdomain(s); type a label or pick from the suggestions.", { count: subdomains.length }) }}</p>
            <p v-if="subdomainError" class="mt-2 text-xs text-rose-600">{{ subdomainError }}</p>
          </div>
        </template>

        <template v-else>
          <div class="md:col-span-2">
            <label :for="`dns-provider-token-${entry.id}`" class="ui-label">API Token</label>
            <div class="grid gap-2 sm:grid-cols-[minmax(0,1fr)_auto] sm:gap-3">
              <input :id="`dns-provider-token-${entry.id}`" v-model="entry.apiToken" :placeholder="entry.maskedToken || L('重新输入完整 Token 以保存', 'Enter full Token to save')" :type="dnsProviderSecretsVisible(entry.id) ? 'text' : 'password'" class="ui-field font-mono" autocomplete="off" />
              <button type="button" class="ui-button ui-button-ghost px-4" @click="toggleDnsProviderSecrets(entry.id)">
                <component :is="dnsProviderSecretsVisible(entry.id) ? PhEyeSlash : PhEye" :size="18" />
                {{ dnsProviderSecretsVisible(entry.id) ? L("隐藏 Token", "Hide Token") : L("显示 Token", "Show Token") }}
              </button>
            </div>
          </div>
          <label class="md:col-span-2">
            <span class="ui-label">Zone ID</span>
            <input v-model="entry.zoneId" type="text" class="ui-field font-mono" />
          </label>
        </template>

        <div class="grid gap-3 md:col-span-2 md:grid-cols-3">
          <label>
            <span class="ui-label">{{ L("记录类型", "Record Type") }}</span>
            <select v-model="entry.recordType" class="ui-field">
              <option v-if="dnsProviderSpec(entry.provider).supportsRecordTypeAll" value="ALL">ALL / A + AAAA</option>
              <option value="A">A / IPv4</option>
              <option value="AAAA">AAAA / IPv6</option>
            </select>
            <p v-if="dnsProviderSpec(entry.provider).tokenOnly" class="mt-2 text-xs text-slate-500">{{ L("IPv4 写入 A，IPv6 写入 AAAA；上传固定使用灰色解析。", "IPv4 writes A, IPv6 writes AAAA; records are always DNS-only (unproxied).") }}</p>
          </label>
          <label v-if="dnsProviderSpec(entry.provider).tokenOnly">
            <span class="ui-label">TTL</span>
            <select v-model.number="entry.ttl" class="ui-field">
              <option v-for="option in ttlOptions()" :key="option.value" :value="option.value">{{ option.label }}</option>
            </select>
          </label>
          <label v-else>
            <span class="ui-label">{{ L("TTL（秒）", "TTL (s)") }}</span>
            <input v-model.number="entry.ttl" min="60" type="number" class="ui-field" />
          </label>
          <label>
            <span class="ui-label">Top N</span>
            <input v-model.number="entry.topN" min="0" type="number" class="ui-field" />
            <p class="mt-2 text-xs text-slate-500">{{ L("0 表示不限数量；仅推送阶段测试通过的结果。", "0 means unlimited; pushes only stage-passed results.") }}</p>
          </label>
        </div>
        <label class="flex items-start gap-3 rounded-xl border border-amber-200 bg-amber-50/60 px-4 py-3 md:col-span-2">
          <input v-model="entry.allowCNAME" type="checkbox" class="mt-1 h-4 w-4 rounded border-slate-300 text-primary focus:ring-primary" />
          <span class="min-w-0">
            <span class="block text-sm font-semibold text-slate-800">{{ L("允许修改 CNAME", "Allow Overwriting CNAME") }}</span>
            <span class="text-xs text-slate-500">{{ L("默认关闭。关闭时，目标记录名上存在 CNAME 会拒绝本次推送，不会删除别名；开启后按覆盖语义先删除 CNAME 再写入 A/AAAA。", "Disabled by default. When off, existing CNAME records block the push; when on, CNAME is removed before writing A/AAAA.") }}</span>
          </span>
        </label>
      </div>

      <div class="space-y-3 border-t border-slate-200 pt-3">
        <label class="flex items-start gap-3">
          <input v-model="entry.routingEnabled" type="checkbox" class="mt-1 h-4 w-4 rounded border-slate-300 text-primary focus:ring-primary" />
          <span class="min-w-0">
            <span class="block text-sm font-semibold text-slate-800">{{ L("启用分流设置", "Enable Routing Rules") }}</span>
            <span class="text-xs text-slate-500">{{ L("阶段测试通过的结果按国家/COLO 规则分别覆盖推送到指定 DNS 记录名。所有 DNS 平台都支持。", "Overwrite specific DNS record names per country/COLO rule using stage-passed results. Supported by all providers.") }}</span>
          </span>
        </label>
        <p class="text-xs text-slate-500">{{ L("国家/COLO 筛选词支持 JP,HKG,NRT,US,UK；国家码遵循 ISO 3166-1 alpha-2，UK 兼容为 GB。", "Country/COLO tokens support JP,HKG,NRT,US,UK; ISO 3166-1 alpha-2 (UK maps to GB).") }}</p>
        <div v-if="entry.routingRules.length > 0" class="space-y-3">
          <div v-for="(rule, ruleIndex) in entry.routingRules" :key="rule.id" class="rounded-xl border border-slate-200 bg-white/70 p-4">
            <div class="flex flex-wrap items-center justify-between gap-3">
              <label class="flex items-center gap-2 text-sm font-semibold text-slate-700">
                <input v-model="rule.enabled" type="checkbox" class="h-4 w-4 rounded border-slate-300 text-primary focus:ring-primary" />
                {{ L("启用规则", "Enable Rule") }}
              </label>
              <span v-if="collapsedRuleIds.has(rule.id)" class="min-w-0 truncate text-sm text-slate-600">{{ rule.name || L("规则 {index}", "Rule {index}", { index: ruleIndex + 1 }) }}</span>
              <div class="flex items-center gap-3">
                <button
                  type="button"
                  class="flex items-center gap-1 text-sm font-medium text-slate-600 hover:text-slate-800"
                  :aria-expanded="!collapsedRuleIds.has(rule.id)"
                  :aria-label="collapsedRuleIds.has(rule.id) ? L('展开规则', 'Expand rule') : L('折叠规则', 'Collapse rule')"
                  @click="toggleCloudflareRoutingRule(rule.id)"
                >
                  <PhCaretDown class="transition" :class="collapsedRuleIds.has(rule.id) ? '' : 'rotate-180'" size="16" />
                  {{ collapsedRuleIds.has(rule.id) ? L("展开", "Expand") : L("折叠", "Collapse") }}
                </button>
                <button type="button" class="text-sm font-semibold text-rose-600 hover:text-rose-700" @click="removeCloudflareRoutingRule(entry, ruleIndex)">{{ L("删除", "Delete") }}</button>
              </div>
            </div>
            <div v-if="!collapsedRuleIds.has(rule.id)" class="mt-3 grid gap-3 md:grid-cols-2">
              <label>
                <span class="ui-label">{{ L("规则名称", "Rule Name") }}</span>
                <input v-model="rule.name" type="text" class="ui-field" :placeholder="L('日本优选', 'Japan Edge')" />
              </label>
              <label>
                <span class="ui-label">{{ L("目标 DNS 记录名", "Target DNS Record") }}</span>
                <input v-model="rule.recordName" type="text" class="ui-field font-mono" placeholder="jp.example.com" />
              </label>
              <label>
                <span class="ui-label">{{ L("记录类型", "Record Type") }}</span>
                <select v-model="rule.recordType" class="ui-field w-full max-w-[14rem]">
                  <option value="ALL">ALL / A + AAAA</option>
                  <option value="A">A / IPv4</option>
                  <option value="AAAA">AAAA / IPv6</option>
                </select>
              </label>
              <div>
                <span class="ui-label">{{ L("白名单/黑名单", "Allowlist / Denylist") }}</span>
                <div class="inline-flex max-w-full flex-wrap rounded-full border border-slate-200 bg-slate-100 p-1" role="group" :aria-label="L('白名单/黑名单', 'Allowlist / Denylist')">
                  <button
                    type="button"
                    class="rounded-full px-4 py-2 text-sm font-semibold transition lg:px-3 lg:py-1.5 lg:text-xs"
                    :class="rule.filterMode === 'allow' ? 'bg-white text-slate-900 shadow-sm' : 'text-slate-500 hover:text-slate-700'"
                    :aria-pressed="rule.filterMode === 'allow'"
                    @click="rule.filterMode = 'allow'"
                  >
                    {{ L("白名单", "Allowlist") }}
                  </button>
                  <button
                    type="button"
                    class="rounded-full px-4 py-2 text-sm font-semibold transition lg:px-3 lg:py-1.5 lg:text-xs"
                    :class="rule.filterMode === 'deny' ? 'bg-white text-slate-900 shadow-sm' : 'text-slate-500 hover:text-slate-700'"
                    :aria-pressed="rule.filterMode === 'deny'"
                    @click="rule.filterMode = 'deny'"
                  >
                    {{ L("黑名单", "Denylist") }}
                  </button>
                </div>
                <p class="mt-2 text-xs text-slate-500">{{ rule.filterMode === "deny" ? L("黑名单：排除匹配项", "Denylist: exclude matches") : L("白名单：只上传匹配项", "Allowlist: upload matches only") }}</p>
              </div>
              <div class="space-y-2">
                <label class="block">
                  <span class="ui-label">{{ L("国家/COLO 筛选词", "Country / COLO Tokens") }}</span>
                  <input v-model="rule.filterTokens" type="text" class="ui-field font-mono" placeholder="JP,HKG,NRT,US,UK" />
                </label>
                <RegionPresetChips @select="rule.filterTokens = appendRegionPresetCodes(rule.filterTokens, $event)" />
              </div>
              <label>
                <span class="ui-label">{{ L("规则 Top N", "Rule Top N") }}</span>
                <input v-model.number="rule.topN" min="0" type="number" class="ui-field" />
                <p class="mt-2 text-xs text-slate-500">{{ L("0 表示该规则不限数量。", "0 means unlimited for this rule.") }}</p>
              </label>
            </div>
          </div>
        </div>
        <div v-else class="rounded-xl border border-dashed border-sky-200 bg-sky-50/70 px-4 py-3 text-sm text-slate-500">{{ L("尚未添加分流规则。关闭分流或没有启用规则时，将继续使用单记录名 Top N 推送。", "No routing rules added yet. When disabled or empty, single-record Top N push is used.") }}</div>
        <div class="flex justify-end">
          <button type="button" class="ui-button ui-button-secondary" @click="addCloudflareRoutingRule(entry)">{{ L("新增规则", "Add Rule") }}</button>
        </div>
      </div>
    </div>
  </div>
</template>
