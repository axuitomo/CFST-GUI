import type { DNSSubdomainSnapshot } from "../../lib/bridge";
import type { CloudflareRoutingRuleForm, DNSProviderKind, DnsProviderForm } from "../../lib/config/settingsForm";
import { dnsProviderFormComplete } from "../../lib/dns/providerForm";
import { dnsProviderDefaultTTL, dnsProviderPlatformLabel, dnsProviderSpec } from "../../lib/dns/providerRegistry";
import { L } from "../../lib/i18n";

export function createDnsProviderForm(provider: DNSProviderKind): DnsProviderForm {
  return {
    allowCNAME: false,
    apiKey: "",
    apiSecret: "",
    apiToken: "",
    enabled: true,
    id: `${provider}-${Date.now().toString(36)}`,
    label: dnsProviderPlatformLabel(provider),
    maskedKey: "",
    maskedSecret: "",
    maskedToken: "",
    provider,
    recordName: "",
    recordType: "A",
    routingEnabled: false,
    routingRules: [],
    subdomain: "",
    subdomainId: 0,
    topN: 5,
    ttl: dnsProviderDefaultTTL(provider),
    zoneId: "",
  };
}

export function createCloudflareRoutingRule(provider: DnsProviderForm): CloudflareRoutingRuleForm {
  const index = provider.routingRules.length + 1;
  return {
    enabled: true,
    filterMode: "allow",
    filterTokens: "",
    id: `${provider.id}-route-${Date.now()}-${index}`,
    name: L("分流规则 {index}", "Routing Rule {index}", { index }),
    recordName: "",
    recordType: "ALL",
    topN: 5,
  };
}

export function dnsProviderStatusText(entry: DnsProviderForm) {
  if (!entry.enabled) return L("已停用", "Disabled");
  return dnsProviderFormComplete(entry) ? L("已就绪", "Ready") : L("待补全", "Incomplete");
}

export function dnsProviderStatusClass(entry: DnsProviderForm) {
  if (!entry.enabled) return "bg-slate-100 text-slate-500";
  return dnsProviderFormComplete(entry) ? "bg-emerald-50 text-emerald-700" : "bg-amber-50 text-amber-700";
}

export function dnsProviderTitle(entry: DnsProviderForm, index: number) {
  if (entry.label.trim()) return entry.label.trim();
  const platform = dnsProviderPlatformLabel(entry.provider);
  const target = entry.recordName.trim() || (dnsProviderSpec(entry.provider).supportsSubdomain && entry.subdomain.trim() ? L("子域名 {subdomain}", "Subdomain {subdomain}", { subdomain: entry.subdomain.trim() }) : "");
  return target ? `${platform} · ${target}` : L("{platform} 平台 {index}", "{platform} Provider {index}", { index: index + 1, platform });
}

export function dnsSubdomainSelected(entry: DnsProviderForm, options: DNSSubdomainSnapshot[]): DNSSubdomainSnapshot | undefined {
  const value = entry.subdomain.trim().toLowerCase();
  if (!value) return undefined;
  return options.find((item) => item.subdomain.toLowerCase() === value || item.full_domain.toLowerCase() === value);
}

export function dnsComposedTarget(entry: DnsProviderForm, selected: DNSSubdomainSnapshot | undefined) {
  if (selected) return "";
  const value = entry.subdomain.trim();
  const base = entry.recordName.trim().replace(/\.$/, "");
  if (!value || value.includes(".") || !base) return "";
  if (base.toLowerCase().startsWith(`${value.toLowerCase()}.`)) return base;
  return `${value}.${base}`;
}

export function dnsProviderTargetSummary(entry: DnsProviderForm, selected: DNSSubdomainSnapshot | undefined) {
  const composed = dnsProviderSpec(entry.provider).supportsSubdomain ? dnsComposedTarget(entry, selected) : "";
  if (composed) return composed;
  const recordName = entry.recordName.trim();
  if (recordName) return recordName;
  const subdomain = entry.subdomain.trim();
  if (dnsProviderSpec(entry.provider).supportsSubdomain && subdomain) return L("子域名 {subdomain}", "Subdomain {subdomain}", { subdomain });
  return L("尚未填写记录名", "Record name not set");
}

export function dnsSubdomainPreview(entry: DnsProviderForm, selected: DNSSubdomainSnapshot | undefined) {
  if (selected) return selected.full_domain;
  const value = entry.subdomain.trim();
  if (value.includes(".")) return value;
  if (value) {
    if (!entry.recordName.trim()) return L("{value}（需填写完整域名）", "{value} (full domain required)", { value });
    return dnsComposedTarget(entry, selected) || L("{value}（保存后解析）", "{value} (resolved on save)", { value });
  }
  return entry.recordName.trim() || L("保存后按账号下的子域名自动匹配", "Auto-matched by subdomain on save");
}
