<script setup vapor lang="ts">
import type { TaskSnapshot } from "../../lib/bridge";
import { L } from "../../lib/i18n";
import { portPolicyLabel, resolvedGlobalPort as resolveGlobalPort, resolvedPortPolicy as resolvePortPolicy, taskContextPorts as readContextPorts, taskCurrentPortLabel as readCurrentPortLabel } from "./helpers";
import type { ProbeConfigSummary } from "./types";

const props = defineProps<{
  currentSpeedTestUrl: string;
  platform: "desktop" | "mobile";
  probeConfig: ProbeConfigSummary;
  taskSnapshot: TaskSnapshot | null;
}>();

function resolvedGlobalPort() {
  return resolveGlobalPort(props.taskSnapshot, props.probeConfig);
}

function taskContextPorts() {
  return readContextPorts(props.taskSnapshot);
}

function taskCurrentPortLabel() {
  return readCurrentPortLabel(props.taskSnapshot, props.probeConfig);
}

function resolvedPortPolicy() {
  return resolvePortPolicy(props.taskSnapshot, props.probeConfig);
}
</script>

<template>
  <details class="ui-card dashboard-port-card ui-collapse overflow-hidden">
    <summary class="cursor-pointer px-4 py-3 text-sm font-semibold text-slate-700">{{ L("测速端口与策略", "Probe Port & Policy") }}</summary>
    <div class="p-4">
      <div v-if="platform === 'desktop'" class="grid grid-cols-2 gap-3 xl:grid-cols-4">
        <div class="min-w-0">
          <p class="text-sm font-medium text-slate-500">{{ L("全局测速端口", "Global Probe Port") }}</p>
          <strong class="mt-1 block truncate text-base font-semibold text-slate-800">{{ resolvedGlobalPort() || "-" }}</strong>
        </div>
        <div class="min-w-0">
          <p class="text-sm font-medium text-slate-500">{{ L("输入源端口", "Source Ports") }}</p>
          <strong class="mt-1 block truncate text-base font-semibold text-slate-800">{{ taskContextPorts().join(" / ") || L("未指定", "Not specified") }}</strong>
        </div>
        <div class="min-w-0">
          <p class="text-sm font-medium text-slate-500">{{ L("当前测试端口", "Current Test Port") }}</p>
          <strong class="mt-1 block text-base font-semibold text-primary break-words">{{ taskCurrentPortLabel() }}</strong>
        </div>
        <div class="min-w-0">
          <p class="text-sm font-medium text-slate-500">{{ L("端口策略", "Port Policy") }}</p>
          <strong class="mt-1 block truncate text-base font-semibold text-slate-800">{{ portPolicyLabel(resolvedPortPolicy()) }}</strong>
        </div>
        <div class="col-span-2 min-w-0 xl:col-span-4">
          <p class="text-sm font-medium text-slate-500">{{ L("当前测速地址", "Current Download URL") }}</p>
          <strong class="mt-1 block break-all font-mono text-sm font-semibold text-slate-800">{{ currentSpeedTestUrl || "-" }}</strong>
        </div>
      </div>
      <div v-else class="grid grid-cols-2 gap-3">
        <div class="min-w-0">
          <p class="text-xs font-medium text-slate-500">{{ L("全局端口", "Global Port") }}</p>
          <strong class="mt-1 block truncate text-base font-semibold text-slate-800">{{ resolvedGlobalPort() || "-" }}</strong>
        </div>
        <div class="min-w-0">
          <p class="text-xs font-medium text-slate-500">{{ L("实际端口", "Active Port") }}</p>
          <strong class="mt-1 block text-base font-semibold text-primary break-words">{{ taskCurrentPortLabel() }}</strong>
        </div>
        <div class="min-w-0">
          <p class="text-xs font-medium text-slate-500">{{ L("源端口", "Source Ports") }}</p>
          <strong class="mt-1 block truncate text-base font-semibold text-slate-800">{{ taskContextPorts().join(" / ") || L("未指定", "Not specified") }}</strong>
        </div>
        <div class="min-w-0">
          <p class="text-xs font-medium text-slate-500">{{ L("策略", "Policy") }}</p>
          <strong class="mt-1 block truncate text-base font-semibold text-slate-800">{{ portPolicyLabel(resolvedPortPolicy()) }}</strong>
        </div>
        <div class="col-span-2 min-w-0">
          <p class="text-xs font-medium text-slate-500">{{ L("当前测速地址", "Current Download URL") }}</p>
          <strong class="mt-1 block break-all font-mono text-xs font-semibold text-slate-800">{{ currentSpeedTestUrl || "-" }}</strong>
        </div>
      </div>
    </div>
  </details>
</template>
