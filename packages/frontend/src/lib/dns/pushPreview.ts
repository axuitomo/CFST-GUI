// 只读 DNS 分流命中与推送 Diff 演练计算：不触发任何网络请求，仅基于当前测速结果与线上快照推演。
import { isValidIPv6 } from "../app/ip";
import { nonNegativeCount } from "../app/valueCoerce";
import type { DnsRecordSnapshot, ProbeResult } from "../bridge";
import type { CloudflareRoutingRuleForm, DnsProviderForm } from "../config/settingsForm";
import { matchesRegionTokens } from "../results/regionTokens";
import { resolveDnsProviderRecordName } from "./providerForm";

export type DnsPushDiffKind = "add" | "update" | "delete" | "blocked_cname" | "unchanged";

export interface RoutingRuleHitPreview {
  matches: ProbeResult[];
  totalMatched: number;
  selected: ProbeResult[];
}

export interface DnsPushDiffItem {
  action: DnsPushDiffKind;
  currentContent: string;
  key: string;
  nextContent: string;
  recordName: string;
  recordType: string;
  ruleName: string;
  ttl: number;
}

export interface DnsPushDiffSummary {
  add: number;
  blockedCname: number;
  delete: number;
  items: DnsPushDiffItem[];
  unchanged: number;
  update: number;
}

function isIPv6Address(address: string): boolean {
  return isValidIPv6(address.trim());
}

function recordTypeMatches(address: string, targetType: "A" | "AAAA" | "ALL"): boolean {
  const isV6 = isIPv6Address(address);
  if (targetType === "A") return !isV6;
  if (targetType === "AAAA") return isV6;
  return true;
}

function normalizeDomainName(name: string): string {
  return name.trim().toLowerCase().replace(/\.$/, "");
}

function effectiveProviderRecordName(provider: DnsProviderForm): string {
  return resolveDnsProviderRecordName(provider);
}

export function evaluateRoutingRuleHits(rows: ProbeResult[], rule: Pick<CloudflareRoutingRuleForm, "filterMode" | "filterTokens" | "recordType" | "topN">): RoutingRuleHitPreview {
  const matches = rows.filter((row) => {
    if (!row.address.trim()) return false;
    if (!recordTypeMatches(row.address, rule.recordType)) return false;
    return matchesRegionTokens(row.colo, rule.filterMode, rule.filterTokens);
  });
  const limit = nonNegativeCount(rule.topN, 0);
  const selected = limit > 0 ? matches.slice(0, limit) : matches;
  return {
    matches,
    selected,
    totalMatched: matches.length,
  };
}

interface PlannedTargetRecord {
  addresses: string[];
  recordName: string;
  recordType: "A" | "AAAA";
  ruleName: string;
  ttl: number;
}

function appendTargetPlan(plans: Map<string, PlannedTargetRecord>, recordName: string, recordType: "A" | "AAAA" | "ALL", rows: ProbeResult[], ruleName: string, ttl: number) {
  const cleanName = recordName.trim();
  if (!cleanName) return;
  const types: Array<"A" | "AAAA"> = recordType === "ALL" ? ["A", "AAAA"] : [recordType];
  for (const type of types) {
    const addresses = [...new Set(rows.map((row) => row.address.trim()).filter((addr) => addr && recordTypeMatches(addr, type)))];
    if (addresses.length === 0) continue;
    const key = `${normalizeDomainName(cleanName)}|${type}`;
    const existing = plans.get(key);
    if (existing) {
      existing.addresses = [...new Set([...existing.addresses, ...addresses])];
      if (ruleName && existing.ruleName !== ruleName) {
        existing.ruleName = existing.ruleName ? `${existing.ruleName}, ${ruleName}` : ruleName;
      }
      continue;
    }
    plans.set(key, {
      addresses,
      recordName: cleanName,
      recordType: type,
      ruleName,
      ttl,
    });
  }
}

export function buildDnsPushDiff(options: { liveRecords: DnsRecordSnapshot[]; provider: DnsProviderForm | null | undefined; rows: ProbeResult[] }): DnsPushDiffSummary {
  const empty: DnsPushDiffSummary = { add: 0, blockedCname: 0, delete: 0, items: [], unchanged: 0, update: 0 };
  const provider = options.provider;
  if (!provider) return empty;

  const plans = new Map<string, PlannedTargetRecord>();
  const primaryName = effectiveProviderRecordName(provider);
  const primaryLimit = nonNegativeCount(provider.topN, 0);
  const primaryRows = (primaryLimit > 0 ? options.rows.slice(0, primaryLimit) : options.rows).filter((row) => row.address.trim());
  if (primaryName) {
    appendTargetPlan(plans, primaryName, provider.recordType, primaryRows, "", provider.ttl);
  }
  if (provider.routingEnabled) {
    for (const rule of provider.routingRules) {
      if (!rule.enabled || !rule.recordName.trim()) continue;
      const preview = evaluateRoutingRuleHits(options.rows, rule);
      appendTargetPlan(plans, rule.recordName, rule.recordType, preview.selected, rule.name.trim() || rule.recordName.trim(), provider.ttl);
    }
  }

  const liveByName = new Map<string, DnsRecordSnapshot[]>();
  for (const rec of options.liveRecords) {
    const nameKey = normalizeDomainName(rec.name);
    if (!nameKey) continue;
    const list = liveByName.get(nameKey);
    if (list) list.push(rec);
    else liveByName.set(nameKey, [rec]);
  }

  const items: DnsPushDiffItem[] = [];
  const handledCnameBlock = new Set<string>();
  const handledCnameDelete = new Set<string>();
  for (const plan of plans.values()) {
    const nameKey = normalizeDomainName(plan.recordName);
    const sameNameLive = liveByName.get(nameKey) ?? [];
    const cnameRecord = sameNameLive.find((rec) => rec.type.toUpperCase() === "CNAME");
    if (cnameRecord && !provider.allowCNAME) {
      if (!handledCnameBlock.has(nameKey)) {
        handledCnameBlock.add(nameKey);
        const plannedSummary = [...plans.values()]
          .filter((entry) => normalizeDomainName(entry.recordName) === nameKey)
          .map((entry) => `${entry.recordType} (${entry.addresses.join(", ")})`)
          .join(" / ");
        items.push({
          action: "blocked_cname",
          currentContent: `CNAME → ${cnameRecord.content}`,
          key: `${nameKey}|CNAME|blocked`,
          nextContent: plannedSummary,
          recordName: plan.recordName,
          recordType: plan.recordType,
          ruleName: plan.ruleName,
          ttl: plan.ttl,
        });
      }
      continue;
    }

    if (cnameRecord && provider.allowCNAME && !handledCnameDelete.has(nameKey)) {
      handledCnameDelete.add(nameKey);
      items.push({
        action: "delete",
        currentContent: cnameRecord.content,
        key: `${nameKey}|CNAME|delete|${cnameRecord.id || cnameRecord.content}`,
        nextContent: "",
        recordName: plan.recordName,
        recordType: "CNAME",
        ruleName: plan.ruleName,
        ttl: cnameRecord.ttl,
      });
    }

    const existingContents = sameNameLive
      .filter((rec) => rec.type.toUpperCase() === plan.recordType)
      .map((rec) => rec.content.trim())
      .filter(Boolean);
    const existingSet = new Set(existingContents);
    const nextSet = new Set(plan.addresses);

    const removed = existingContents.filter((content) => !nextSet.has(content));
    const added = plan.addresses.filter((content) => !existingSet.has(content));
    const kept = plan.addresses.filter((content) => existingSet.has(content));

    for (const content of kept) {
      items.push({
        action: "unchanged",
        currentContent: content,
        key: `${nameKey}|${plan.recordType}|same|${content}`,
        nextContent: content,
        recordName: plan.recordName,
        recordType: plan.recordType,
        ruleName: plan.ruleName,
        ttl: plan.ttl,
      });
    }

    const pairCount = Math.min(removed.length, added.length);
    for (let i = 0; i < pairCount; i += 1) {
      items.push({
        action: "update",
        currentContent: removed[i],
        key: `${nameKey}|${plan.recordType}|upd|${removed[i]}|${added[i]}`,
        nextContent: added[i],
        recordName: plan.recordName,
        recordType: plan.recordType,
        ruleName: plan.ruleName,
        ttl: plan.ttl,
      });
    }
    for (let i = pairCount; i < added.length; i += 1) {
      items.push({
        action: "add",
        currentContent: "",
        key: `${nameKey}|${plan.recordType}|add|${added[i]}`,
        nextContent: added[i],
        recordName: plan.recordName,
        recordType: plan.recordType,
        ruleName: plan.ruleName,
        ttl: plan.ttl,
      });
    }
    for (let i = pairCount; i < removed.length; i += 1) {
      items.push({
        action: "delete",
        currentContent: removed[i],
        key: `${nameKey}|${plan.recordType}|del|${removed[i]}`,
        nextContent: "",
        recordName: plan.recordName,
        recordType: plan.recordType,
        ruleName: plan.ruleName,
        ttl: plan.ttl,
      });
    }
  }

  let add = 0;
  let update = 0;
  let del = 0;
  let blockedCname = 0;
  let unchanged = 0;
  for (const item of items) {
    if (item.action === "add") add += 1;
    else if (item.action === "update") update += 1;
    else if (item.action === "delete") del += 1;
    else if (item.action === "blocked_cname") blockedCname += 1;
    else unchanged += 1;
  }

  return { add, blockedCname, delete: del, items, unchanged, update };
}
