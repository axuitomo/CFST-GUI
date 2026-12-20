<script setup vapor lang="ts">
import type { TaskSnapshot } from "../../lib/bridge";
import { taskSessionLabel, taskStageLabel, taskStatusLabel } from "../../lib/app/labels";
import { L } from "../../lib/i18n";
import { taskContextNumber, taskContextPorts, taskCurrentPortLabel } from "./helpers";
import type { TaskState, TimestampFormatOptions } from "./types";

defineProps<{
  formatTimestampLabel: (value: string, options?: TimestampFormatOptions) => string;
  task: TaskState;
  taskSnapshot: TaskSnapshot | null;
}>();
</script>

<template>
  <div class="border-b border-slate-200 px-5 py-2.5 text-xs text-slate-500">
    <div class="flex flex-wrap items-center gap-x-4 gap-y-1">
      <span class="overflow-safe">{{ L("状态：{status}", "Status: {status}", { status: taskStatusLabel(taskSnapshot?.status) }) }}</span>
      <span class="overflow-safe">{{ L("阶段：{stage}", "Stage: {stage}", { stage: taskStageLabel(taskSnapshot?.current_stage || task.stage) }) }}</span>
      <span class="overflow-safe">{{ L("更新：{ts}", "Updated: {ts}", { ts: taskSnapshot?.updated_at ? formatTimestampLabel(taskSnapshot.updated_at) : "-" }) }}</span>
    </div>
    <details class="mt-1.5">
      <summary class="cursor-pointer font-medium text-slate-600">{{ L("任务详情", "Task Details") }}</summary>
      <div class="mt-1.5 flex flex-wrap gap-x-4 gap-y-1">
        <span class="overflow-safe">{{ L("任务：{id}", "Task: {id}", { id: task.taskId || L("等待中", "Pending") }) }}</span>
        <span class="overflow-safe">{{ L("会话：{session}", "Session: {session}", { session: taskSessionLabel(taskSnapshot?.session_state || "persisted_only") }) }}</span>
        <span class="overflow-safe">{{ L("全局端口：{port}", "Global port: {port}", { port: taskContextNumber(taskSnapshot, "global_tcp_port") || "-" }) }}</span>
        <span class="overflow-safe">{{ L("输入源端口：{ports}", "Source ports: {ports}", { ports: taskContextPorts(taskSnapshot).join(" / ") || L("未指定", "Not specified") }) }}</span>
        <span class="overflow-safe">{{ L("实际测速端口：{port}", "Active test port: {port}", { port: taskCurrentPortLabel(taskSnapshot) }) }}</span>
        <span class="overflow-safe">{{ L("原始状态：{raw}", "Raw status: {raw}", { raw: taskSnapshot?.status || "-" }) }}</span>
      </div>
    </details>
  </div>
</template>
