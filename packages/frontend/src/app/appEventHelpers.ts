import { buildConfigSnapshot as buildConfigSnapshotFrom } from "../lib/config/snapshotBuild";
import { dnsProviderSnapshotFromForm } from "../lib/dns/providerForm";
import type { AppRuntime } from "./appContext";
import { asString } from "../lib/app/valueCoerce";
import { summarizeTraceDiagnostics, type ProbeEventEnvelope } from "../lib/bridge";

export function eventDebugLogDisplayPath(payload: Record<string, unknown>) {
  return asString(payload.debug_log_path || payload.debugLogPath).trim();
}

export function eventDebugLogOpenTarget(payload: Record<string, unknown>) {
  return asString(payload.log_uri || payload.logUri || payload.debug_log_path || payload.debugLogPath).trim();
}

export function eventTraceFailureSummary(payload: Record<string, unknown>) {
  return summarizeTraceDiagnostics(payload.trace_diagnostics || payload.traceDiagnostics);
}

// 403 / 1034 淘汰事件的明细：后端把同一合并窗口内的拒绝放进 payload.items，
// 老形态（单条 payload）为了兼容仍然照单条读。
export function edgeRejectedItems(event: ProbeEventEnvelope): Array<Record<string, unknown>> {
  const items = event.payload.items;
  if (Array.isArray(items) && items.length > 0) {
    return items.filter((item): item is Record<string, unknown> => Boolean(item) && typeof item === "object");
  }
  return [event.payload];
}

export function createConfigSnapshotBuilder(runtime: AppRuntime, getSettings: () => any, getPrimaryCloudflareProvider: () => any) {
  return () => {
    const settings = getSettings();
    const primaryCloudflare = getPrimaryCloudflareProvider();
    return buildConfigSnapshotFrom({
      settings,
      dnsProviderSnapshots: settings.dnsProviders.map((entry: any) => dnsProviderSnapshotFromForm(entry)),
      primaryCloudflareSnapshot: primaryCloudflare ? dnsProviderSnapshotFromForm(primaryCloudflare) : null,
      sourceIPMode: runtime.sourceGroupIPMode.value,
      sources: runtime.sourcePayloads.value,
    });
  };
}
