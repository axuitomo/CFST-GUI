<script setup vapor lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from "vue";
import IconPhCaretDown from "~icons/ph/caret-down";
import IconPhCaretUp from "~icons/ph/caret-up";
import IconPhDatabase from "~icons/ph/database";
import IconPhDotsThreeVertical from "~icons/ph/dots-three-vertical";
import IconPhDownloadSimple from "~icons/ph/download-simple";
import IconPhEye from "~icons/ph/eye";
import IconPhFloppyDiskFill from "~icons/ph/floppy-disk-fill";
import IconPhFolderOpen from "~icons/ph/folder-open";
import IconPhShareNetwork from "~icons/ph/share-network";
import IconPhTrash from "~icons/ph/trash";
import { registerAndroidBackHandler } from "../composables/useAndroidBackHandler";
import { requestPrompt } from "../composables/useAppDialog";
import { closePopover, getActivePopoverId, nextPopoverId, openPopover } from "../composables/usePopoverLayer";
import { isComposingInputEvent } from "../lib/app/ime";
import { currentLocale, L } from "../lib/i18n";
import { sourceUrlCdnSwitch } from "../lib/sources/urls";
import type { ColoFilterMode, SourceIPMode, SourceKind } from "../lib/bridge";
import type { SourceGroupIPMode } from "../lib/sources/groups";
import { duplicateSourceUrlIds, localizeBuiltinSourceProfileName, sourceInputIssue } from "../lib/sources/groups";
import { inspectInlineSource } from "../lib/sources/inlineInspect";
import SourceAddMenu from "../components/ui/SourceAddMenu.vue";
import SourceGroupControls from "../components/ui/SourceGroupControls.vue";
import SourceFeedback from "../components/ui/SourceFeedback.vue";
import UiPopover from "../components/ui/UiPopover.vue";
import UiSwitch from "../components/ui/UiSwitch.vue";
import UiBadge from "../components/ui/UiBadge.vue";
import UiButton from "../components/ui/UiButton.vue";
import UiCard from "../components/ui/UiCard.vue";

interface SourceEntry {
  colo_filter: string;
  colo_filter_mode: "allow" | "deny";
  content: string;
  enabled: boolean;
  id: string;
  ip_limit: number;
  ip_mode: "traverse" | "mcis";
  kind: "inline" | "file" | "url";
  last_fetched_at: string;
  last_fetched_count: number;
  name: string;
  path: string;
  status_text: string;
  url: string;
}

interface PreviewState {
  action: string;
  entries: string[];
  invalidCount: number;
  portSummary: Record<string, unknown> | null;
  totalCount: number;
  updatedAt: string;
  warnings: string[];
}

interface SourceProfileItem {
  created_at: string;
  id: string;
  name: string;
  colo_filter: string;
  colo_filter_mode: ColoFilterMode | "";
  ip_mode: SourceGroupIPMode;
  sources: SourceEntry[];
  updated_at: string;
}

interface SourceProfileStore {
  active_profile_id: string;
  items: SourceProfileItem[];
  schema_version: string;
  updated_at: string;
}

interface TimestampFormatOptions {
  fallback?: string;
  includeDate?: boolean;
  includeOffset?: boolean;
  includeSeconds?: boolean;
}

const props = defineProps<{
  accepted: number;
  formatTimestamp: (value: string, options?: TimestampFormatOptions) => string;
  invalid: number;
  pendingEmptySourceIds?: Set<string>;
  platform: "desktop" | "mobile";
  poolLimit?: number;
  preparedCount: number;
  previewStates: Record<string, PreviewState | undefined>;
  requestStates: Record<string, string | undefined>;
  sourceProfiles: SourceProfileStore;
  sources: SourceEntry[];
  groupIpMode: SourceGroupIPMode;
  groupColoFilter: string;
  groupColoFilterMode: ColoFilterMode | "";
  previewErrors: Record<string, string | undefined>;
  selectOverlayOpen?: boolean;
  taskStage: string;
}>();

// 输入源页每次进入都自动收起上次打开的输入组管理与设置面板；清理旧版持久化状态。
const LEGACY_SOURCE_GROUP_EXPANDED_STORAGE_KEY = "cfst-source-group-expanded";
try {
  if (typeof window !== "undefined") {
    window.localStorage.removeItem(LEGACY_SOURCE_GROUP_EXPANDED_STORAGE_KEY);
  }
} catch {
  // Ignore storage failures so source editing remains available.
}
const sourceGroupExpanded = ref(false);
const sourceGroupSummary = computed(() => {
  const mode = props.groupIpMode === "mcis" ? L("MICS 抽样", "MCIS Sampling") : props.groupIpMode ? L("逐个检查", "Check One by One") : L("模式待统一", "Mode Unaligned");
  const filter = props.groupColoFilter.trim();
  const colo = filter ? `${props.groupColoFilterMode === "deny" ? L("黑名单", "Blocklist") : L("白名单", "Allowlist")} ${filter}` : L("不限节点", "Any COLO");
  return L("{mode} · {colo} · {count} 个源", "{mode} · {colo} · {count} sources", { mode, colo, count: props.sources.length });
});
const duplicateSourceIds = computed(() => duplicateSourceUrlIds(props.sources));
const sectionRef = ref<HTMLElement | null>(null);
const sourceProfileNameDraft = ref("");
const sourceProfilesExpanded = ref(false);
const expandedSourceIds = ref(new Set<string>());
const leavingSourceIds = ref(new Set<string>());
const visiblePreviewSourceIds = ref(new Set<string>());
const touchedSourceIds = ref(new Set<string>());
const openMenuId = ref<string | null>(null);
const openMenuAnchor = ref<HTMLElement | null>(null);
const cardMenuRef = ref<HTMLElement | null>(null);
const cardMenuPopoverId = nextPopoverId("source-card-menu");
const activePopoverId = getActivePopoverId();
const dragOverSourceId = ref<string | null>(null);
const inlineDropErrors = ref<Record<string, string>>({});
const MAX_INLINE_DROP_BYTES = 4 * 1024 * 1024;
type InlineInspectionResult = ReturnType<typeof inspectInlineSource>;
const inlineInspectionCache = new Map<string, { content: string; info: InlineInspectionResult; poolLimit: number }>();

const inlineInspectionMap = computed(() => {
  const poolLimit = props.poolLimit ?? 65536;
  const map = new Map<string, InlineInspectionResult>();
  for (const source of props.sources) {
    if (source.kind !== "inline") continue;
    const content = source.content || "";
    const cached = inlineInspectionCache.get(source.id);
    if (cached && cached.content === content && cached.poolLimit === poolLimit) {
      map.set(source.id, cached.info);
    } else {
      const info = inspectInlineSource(content, poolLimit);
      inlineInspectionCache.set(source.id, { content, info, poolLimit });
      map.set(source.id, info);
    }
  }
  return map;
});

function inlineInspection(source: SourceEntry): InlineInspectionResult {
  return inlineInspectionMap.value.get(source.id) ?? inspectInlineSource(source.content || "", props.poolLimit ?? 65536);
}

function clearInlineDropError(sourceId: string) {
  if (!(sourceId in inlineDropErrors.value)) return;
  const next = { ...inlineDropErrors.value };
  delete next[sourceId];
  inlineDropErrors.value = next;
}

function setInlineDropError(sourceId: string, message: string) {
  inlineDropErrors.value = { ...inlineDropErrors.value, [sourceId]: message };
}

function inlinePoolPercent(source: SourceEntry): number {
  const info = inlineInspection(source);
  if (info.poolLimit <= 0) return 0;
  return Math.min(100, Math.round((info.estimatedHosts / info.poolLimit) * 100));
}

function onInlineDragOver(sourceId: string, event: DragEvent) {
  event.preventDefault();
  dragOverSourceId.value = sourceId;
}

function onInlineDragLeave(sourceId: string) {
  if (dragOverSourceId.value === sourceId) {
    dragOverSourceId.value = null;
  }
}

async function onInlineDrop(source: SourceEntry, event: DragEvent) {
  event.preventDefault();
  dragOverSourceId.value = null;
  const file = event.dataTransfer?.files?.[0];
  if (!file) return;
  if (file.size > MAX_INLINE_DROP_BYTES) {
    setInlineDropError(source.id, L("文件过大（超过 4 MiB），请拆分后导入或改用「本地文件」来源。", "File exceeds 4 MiB. Split it or use a Local File source instead."));
    return;
  }
  try {
    const text = await file.text();
    if (text.includes("\0")) {
      setInlineDropError(source.id, L("检测到二进制文件，请拖入纯文本 .txt 或 .csv 列表。", "Binary file detected. Drop a plain-text .txt or .csv list."));
      return;
    }
    clearInlineDropError(source.id);
    source.content = text;
    markSourceTouched(source.id);
    if (!source.name.trim()) {
      source.name = file.name.replace(/\.(txt|csv)$/i, "");
    }
    emit("auto-save-pending");
    handleSourceFieldBlur(source);
  } catch {
    setInlineDropError(source.id, L("无法读取拖入的文件，请检查权限或重试。", "Failed to read the dropped file."));
  }
}
const pendingScrollSourceId = ref<string | null>(null);
const collapseCushionPx = ref(0);
let collapseCushionTimer: ReturnType<typeof setTimeout> | undefined;
let pendingCollapseAnchor: {
  beforeScrollTop: number;
  beforeTop: number;
  scrollParent: HTMLElement;
  sourceId: string;
  wasNearBottom: boolean;
} | null = null;
const inlineSummaryCache = new Map<string, { content: string; locale: string; summary: string }>();
let knownActiveProfileId = props.sourceProfiles.active_profile_id;
let knownSourceIds = new Set(props.sources.map((source) => source.id));
const activeSourceProfile = computed(() => props.sourceProfiles.items.find((profile) => profile.id === props.sourceProfiles.active_profile_id) || null);
const openMenuSource = computed(() => (openMenuId.value ? props.sources.find((source) => source.id === openMenuId.value) || null : null));

watch(activePopoverId, (id) => {
  if (openMenuId.value && id !== cardMenuPopoverId) {
    openMenuId.value = null;
    openMenuAnchor.value = null;
  }
});

watch(
  () => Boolean(openMenuSource.value),
  async (open) => {
    if (!open) return;
    await nextTick();
    cardMenuRef.value?.querySelector<HTMLButtonElement>('[role="menuitem"]:not(:disabled)')?.focus();
  },
);

function handleCardMenuKeydown(event: KeyboardEvent) {
  if (!cardMenuRef.value) return;
  if (event.key !== "ArrowDown" && event.key !== "ArrowUp" && event.key !== "Home" && event.key !== "End") return;
  const items = Array.from(cardMenuRef.value.querySelectorAll<HTMLButtonElement>('[role="menuitem"]:not(:disabled)'));
  if (items.length === 0) return;
  event.preventDefault();
  const idx = items.indexOf(document.activeElement as HTMLButtonElement);
  if (event.key === "Home") items[0].focus();
  else if (event.key === "End") items[items.length - 1].focus();
  else if (event.key === "ArrowDown") items[idx < 0 ? 0 : (idx + 1) % items.length].focus();
  else items[idx <= 0 ? items.length - 1 : idx - 1].focus();
}

function isActiveSourceProfile(profile: SourceProfileItem) {
  return profile.id === props.sourceProfiles.active_profile_id;
}

function sourceProfileSavedAt(profile: SourceProfileItem) {
  const value = profile.updated_at || profile.created_at;
  return value.trim() ? props.formatTimestamp(value) : L("未记录保存时间", "Save time not recorded");
}

function sourceProfileSourceCount(profile: SourceProfileItem) {
  return L("{count} 个输入源", "{count} sources", { count: profile.sources.length });
}

function sourceProfileSourceNames(profile: SourceProfileItem) {
  if (profile.sources.length === 0) {
    return L("无输入源", "No sources");
  }

  return profile.sources.map((source, index) => source.name.trim() || L("输入源 {index}", "Source {index}", { index: index + 1 })).join(L("、", ", "));
}

function sourceTypeLabel(kind: SourceEntry["kind"]) {
  if (kind === "inline") {
    return L("手动输入", "Inline");
  }
  if (kind === "file") {
    return L("本地文件", "Local File");
  }
  return L("URL 列表", "URL List");
}

function sourceFieldLabel(kind: SourceEntry["kind"]) {
  if (kind === "inline") {
    return L("输入内容", "Content");
  }
  if (kind === "file") {
    return L("文件路径", "File Path");
  }
  return "URL";
}

function summarizeInlineContent(sourceId: string, content: string) {
  const locale = currentLocale.value;
  const cached = inlineSummaryCache.get(sourceId);
  if (cached && cached.content === content && cached.locale === locale) {
    return cached.summary;
  }
  let nonEmptyLines = 0;
  let firstLine = "";
  let pos = 0;
  const len = content.length;
  while (pos < len) {
    let nextBreak = content.indexOf("\n", pos);
    if (nextBreak < 0) {
      nextBreak = len;
    }
    const line = content.slice(pos, nextBreak).trim();
    if (line) {
      if (nonEmptyLines === 0) {
        firstLine = line;
      }
      nonEmptyLines += 1;
    }
    pos = nextBreak + 1;
  }
  const summary = nonEmptyLines === 0 ? L("未填写手动输入", "No inline entries") : L("{count} 行：{first}", "{count} lines: {first}", { count: nonEmptyLines, first: firstLine });
  inlineSummaryCache.set(sourceId, { content, locale, summary });
  return summary;
}

function sourceTargetSummary(source: SourceEntry) {
  if (source.kind === "inline") {
    return summarizeInlineContent(source.id, source.content);
  }
  if (source.kind === "file") {
    return source.path.trim() || L("未选择文件", "No file selected");
  }
  return source.url.trim() ? "" : L("未填写 URL", "No URL entered");
}

function isSourceUntouchedEmpty(source: SourceEntry) {
  const hasPendingFlag = props.pendingEmptySourceIds?.has(source.id) ?? false;
  if (!hasPendingFlag || touchedSourceIds.value.has(source.id)) {
    return false;
  }
  if (source.kind === "inline") return !source.content.trim();
  if (source.kind === "file") return !source.path.trim();
  return !source.url.trim();
}

function markSourceTouched(sourceId: string) {
  if (touchedSourceIds.value.has(sourceId)) {
    return;
  }
  const next = new Set(touchedSourceIds.value);
  next.add(sourceId);
  touchedSourceIds.value = next;
}

function handleSourceTextInput(source: SourceEntry, event?: Event) {
  if (event && isComposingInputEvent(event)) return;
  if (source.kind === "inline") {
    clearInlineDropError(source.id);
  }
  const hasText = source.kind === "inline" ? Boolean(source.content.trim()) : source.kind === "file" ? Boolean(source.path.trim()) : Boolean(source.url.trim());
  if (hasText) {
    markSourceTouched(source.id);
  }
  if (source.kind === "url") {
    emit("sync-source-name", source.id);
  }
  if (hasText || !(props.pendingEmptySourceIds?.has(source.id) ?? false)) {
    emit("auto-save-pending");
  }
}

function handleSourceNameInput(source: SourceEntry, event?: Event) {
  if (event && isComposingInputEvent(event)) return;
  emit("source-name-input", source.id);
  emit("auto-save-pending");
}

function handleSourceNameBlur(source: SourceEntry) {
  if (source.kind === "url" && !source.name.trim()) {
    emit("sync-source-name", source.id);
  }
}

function handleSourceKindChange(source: SourceEntry) {
  emit("sync-source-name", source.id);
  emit("auto-save-pending");
}

function handleSourceFieldBlur(source: SourceEntry) {
  markSourceTouched(source.id);
  if (source.kind === "url") {
    const trimmed = source.url.trim();
    if (trimmed !== source.url) {
      source.url = trimmed;
    }
    emit("detect-source-name", source.id);
  }
}

function sourceCdnSwitch(source: SourceEntry) {
  if (source.kind !== "url") {
    return null;
  }
  return sourceUrlCdnSwitch(source.url);
}

function toggleSourceCdn(source: SourceEntry) {
  const next = sourceCdnSwitch(source);
  if (!next) {
    return;
  }
  markSourceTouched(source.id);
  source.url = next.nextUrl;
  emit("detect-source-name", source.id);
  emit("auto-save-pending");
}

function sourcePreviewSummary(sourceId: string) {
  const preview = sourcePreviewState(sourceId);
  if (!preview) {
    return "";
  }
  const invalid = preview.invalidCount > 0 ? L("，忽略 {count} 条", ", ignored {count}", { count: preview.invalidCount }) : "";
  const portSummary = sourcePortSummaryText(preview);
  return L("预览结果：{total} 条{invalid}{port}", "Preview: {total}{invalid}{port}", {
    total: preview.totalCount,
    invalid,
    port: portSummary ? L("，{summary}", ", {summary}", { summary: portSummary }) : "",
  });
}

function numberArray(value: unknown) {
  return Array.isArray(value) ? value.map((entry) => Number(entry)).filter((entry) => Number.isFinite(entry) && entry > 0) : [];
}

function sourcePortSummaryText(preview: PreviewState) {
  const summary = preview.portSummary || {};
  const policy = String(summary.port_policy || "").trim();
  const globalPort = Number(summary.global_tcp_port);
  const currentPort = Number(summary.current_test_port);
  const sourcePorts = numberArray(summary.source_port_values);
  const groupedPorts = numberArray(summary.grouped_ports);
  if (policy === "fixed_global") {
    if (sourcePorts.length > 0) {
      return L("检测到源端口 {ports}，当前使用固定端口 {global}", "Detected source ports {ports}; using fixed port {global}", {
        ports: sourcePorts.join(" / "),
        global: Number.isFinite(globalPort) && globalPort > 0 ? globalPort : "-",
      });
    }
    return Number.isFinite(globalPort) && globalPort > 0 ? L("当前使用固定端口 {global}", "Using fixed port {global}", { global: globalPort }) : "";
  }
  if (groupedPorts.length > 1) {
    const sourceText = sourcePorts.length > 0 ? L("源端口 {ports}，", "Source ports {ports}, ", { ports: sourcePorts.join(" / ") }) : "";
    return L("{source}按端口分组 {grouped}", "{source}grouped by port {grouped}", {
      source: sourceText,
      grouped: groupedPorts.join(" / "),
    });
  }
  if (sourcePorts.length > 0) {
    return L("源端口 {ports}，当前测试端口 {current}", "Source ports {ports}, active test port {current}", {
      ports: sourcePorts.join(" / "),
      current: Number.isFinite(currentPort) && currentPort > 0 ? currentPort : sourcePorts[0],
    });
  }
  if (Number.isFinite(globalPort) && globalPort > 0) {
    return L("回退全局端口 {global}", "Fallback global port {global}", { global: globalPort });
  }
  return "";
}

function formatTimestampLabel(value: string, options?: TimestampFormatOptions) {
  return props.formatTimestamp(value, options);
}

function sourcePreviewState(sourceId: string) {
  return props.previewStates[sourceId];
}

function sourceRequestState(sourceId: string) {
  return props.requestStates[sourceId] || "";
}

function isSourcePreviewVisible(sourceId: string) {
  return visiblePreviewSourceIds.value.has(sourceId);
}

function setSourcePreviewVisible(sourceId: string, visible: boolean) {
  const next = new Set(visiblePreviewSourceIds.value);
  if (visible) {
    next.add(sourceId);
  } else {
    next.delete(sourceId);
  }
  visiblePreviewSourceIds.value = next;
}

function previewButtonLabel(sourceId: string) {
  if (sourceRequestState(sourceId)) {
    return L("加载中", "Loading");
  }

  if (!sourcePreviewState(sourceId)) {
    return L("检查并预览", "Check & Preview");
  }

  return isSourcePreviewVisible(sourceId) ? L("隐藏", "Hide") : L("显示", "Show");
}

function toggleSourcePreview(sourceId: string) {
  markSourceTouched(sourceId);
  if (sourceRequestState(sourceId)) {
    return;
  }

  if (sourcePreviewState(sourceId)) {
    setSourcePreviewVisible(sourceId, !isSourcePreviewVisible(sourceId));
    return;
  }

  setSourcePreviewVisible(sourceId, true);
  emit("preview-request", sourceId);
}

function closeAllSourceMenus() {
  openMenuId.value = null;
  openMenuAnchor.value = null;
  closePopover(cardMenuPopoverId);
}

function toggleSourceMenu(sourceId: string, event: MouseEvent) {
  if (openMenuId.value === sourceId) {
    closeAllSourceMenus();
    return;
  }
  openMenuId.value = sourceId;
  openMenuAnchor.value = event.currentTarget instanceof HTMLElement ? event.currentTarget : null;
  openPopover(cardMenuPopoverId);
}

function toggleSourceGroupExpanded() {
  closeAllSourceMenus();
  sourceGroupExpanded.value = !sourceGroupExpanded.value;
}

function toggleSourceProfilesExpanded() {
  closeAllSourceMenus();
  sourceProfilesExpanded.value = !sourceProfilesExpanded.value;
}

function toggleSourceEnabled(source: SourceEntry) {
  source.enabled = !source.enabled;
  emit("auto-save-pending");
}

function clearCollapseCushion() {
  if (collapseCushionTimer !== undefined) {
    clearTimeout(collapseCushionTimer);
    collapseCushionTimer = undefined;
  }
  collapseCushionPx.value = 0;
}

function findSourceCardElement(sourceId: string): HTMLElement | null {
  const container = sectionRef.value;
  if (!container) {
    return null;
  }
  return Array.from(container.querySelectorAll<HTMLElement>("[data-source-id]")).find((el) => el.dataset.sourceId === sourceId) || null;
}

function captureCollapseAnchor(sourceId: string) {
  const cardEl = findSourceCardElement(sourceId);
  const scrollParent = cardEl?.closest<HTMLElement>(".mobile-main, .desktop-content-scroll") || null;
  if (!cardEl || !scrollParent || scrollParent.scrollTop <= 0) {
    pendingCollapseAnchor = null;
    return;
  }
  const beforeTop = cardEl.getBoundingClientRect().top;
  const beforeScrollTop = scrollParent.scrollTop;
  const wasNearBottom = scrollParent.scrollHeight - (scrollParent.scrollTop + scrollParent.clientHeight) < 120;
  pendingCollapseAnchor = {
    beforeScrollTop,
    beforeTop,
    scrollParent,
    sourceId,
    wasNearBottom,
  };
}

function applyCollapseAnchor() {
  const anchor = pendingCollapseAnchor;
  if (!anchor) {
    return;
  }
  const cardEl = findSourceCardElement(anchor.sourceId);
  if (!cardEl) {
    pendingCollapseAnchor = null;
    return;
  }
  const afterTop = cardEl.getBoundingClientRect().top;
  const drift = afterTop - anchor.beforeTop;
  if (drift > 2) {
    const targetScroll = Math.max(0, anchor.scrollParent.scrollTop + drift);
    const maxScroll = Math.max(0, anchor.scrollParent.scrollHeight - anchor.scrollParent.clientHeight);
    if (targetScroll <= maxScroll) {
      anchor.scrollParent.scrollTop = targetScroll;
    } else if (anchor.wasNearBottom) {
      const cushion = Math.min(480, Math.round(drift));
      collapseCushionPx.value = Math.max(collapseCushionPx.value, cushion);
      if (collapseCushionTimer !== undefined) {
        clearTimeout(collapseCushionTimer);
      }
      collapseCushionTimer = setTimeout(() => {
        clearCollapseCushion();
      }, 1800);
    }
  }
  if (!leavingSourceIds.value.has(anchor.sourceId)) {
    pendingCollapseAnchor = null;
  }
}

function isSourceBodyLeaving(sourceId: string) {
  return leavingSourceIds.value.has(sourceId);
}

function handleRevealBeforeLeave(el: Element) {
  if (!(el instanceof HTMLElement)) {
    return;
  }
  const height = el.getBoundingClientRect().height;
  el.style.height = `${height}px`;
}

function handleRevealLeave(el: Element) {
  if (!(el instanceof HTMLElement)) {
    return;
  }
  void el.offsetHeight;
  window.requestAnimationFrame(() => {
    el.style.height = "";
  });
}

function handleRevealAfterLeave(el: Element) {
  if (el instanceof HTMLElement) {
    el.style.height = "";
  }
}

function handleSourceBodyBeforeLeave(sourceId: string, el: Element) {
  handleRevealBeforeLeave(el);
  markSourceBodyLeaving(sourceId, true);
}

function handleSourceBodyAfterLeave(sourceId: string, el: Element) {
  handleRevealAfterLeave(el);
  markSourceBodyLeaving(sourceId, false);
}

function handleSourceBodyLeaveCancelled(sourceId: string, el: Element) {
  handleRevealAfterLeave(el);
  markSourceBodyLeaving(sourceId, false);
}
function markSourceBodyLeaving(sourceId: string, leaving: boolean) {
  const next = new Set(leavingSourceIds.value);
  if (leaving) {
    next.add(sourceId);
  } else {
    next.delete(sourceId);
  }
  leavingSourceIds.value = next;
  if (!leaving) {
    if (pendingCollapseAnchor?.sourceId === sourceId) {
      applyCollapseAnchor();
      pendingCollapseAnchor = null;
    }
    if (next.size === 0 && pendingScrollSourceId.value) {
      scrollSourceCardIntoView(pendingScrollSourceId.value);
      pendingScrollSourceId.value = null;
    }
  }
}

function scrollSourceCardIntoView(sourceId: string) {
  const target = findSourceCardElement(sourceId);
  if (!target) {
    return;
  }
  const scrollParent = target.closest(".mobile-main, .desktop-content-scroll") as HTMLElement | null;
  const availableHeight = scrollParent ? scrollParent.clientHeight : window.innerHeight;
  const block: ScrollLogicalPosition = target.offsetHeight > availableHeight - 128 ? "start" : "nearest";
  const behavior: ScrollBehavior = window.matchMedia?.("(prefers-reduced-motion: reduce)").matches ? "auto" : "smooth";
  target.scrollIntoView({ behavior, block });
}

function handleSourceBodyAfterEnter(sourceId: string) {
  if (pendingScrollSourceId.value === sourceId) {
    scrollSourceCardIntoView(sourceId);
    pendingScrollSourceId.value = null;
  }
}

function handleSectionFocusOut(event: FocusEvent) {
  const target = event.target;
  if (!(target instanceof HTMLInputElement || target instanceof HTMLTextAreaElement || target instanceof HTMLSelectElement)) {
    return;
  }
  const cardEl = target.closest<HTMLElement>("[data-source-id]");
  const sourceId = cardEl?.dataset.sourceId;
  if (sourceId) {
    const source = props.sources.find((item) => item.id === sourceId);
    if (source && isSourceUntouchedEmpty(source)) {
      return;
    }
  }
  emit("auto-save-pending");
}

function handleWindowScroll(event: Event) {
  const target = event.target;
  if (collapseCushionPx.value > 0 && target instanceof Element && target.matches(".mobile-main, .desktop-content-scroll")) {
    clearCollapseCushion();
  }
}

function closeLastOpenDetails(): boolean {
  const container = sectionRef.value;
  if (!container) {
    return false;
  }
  const openDetails = Array.from(container.querySelectorAll<HTMLDetailsElement>("details[open]"));
  const target = openDetails[openDetails.length - 1];
  if (!target) {
    return false;
  }
  target.open = false;
  return true;
}

let unregisterAndroidBack: (() => void) | null = null;

function handleSourcesAndroidBack(): boolean {
  if (openMenuId.value) {
    closeAllSourceMenus();
    return true;
  }
  if (closeLastOpenDetails()) {
    return true;
  }
  if (expandedSourceIds.value.size > 0) {
    const expandedList = [...expandedSourceIds.value];
    const lastId = expandedList[expandedList.length - 1];
    if (lastId) {
      setSourceExpanded(lastId, false);
      return true;
    }
  }
  if (visiblePreviewSourceIds.value.size > 0) {
    visiblePreviewSourceIds.value = new Set();
    return true;
  }
  if (sourceGroupExpanded.value) {
    sourceGroupExpanded.value = false;
    return true;
  }
  if (sourceProfilesExpanded.value) {
    sourceProfilesExpanded.value = false;
    return true;
  }
  return false;
}

onMounted(() => {
  window.addEventListener("scroll", handleWindowScroll, true);
  unregisterAndroidBack = registerAndroidBackHandler("sources", handleSourcesAndroidBack);
});

onBeforeUnmount(() => {
  unregisterAndroidBack?.();
  unregisterAndroidBack = null;
  clearCollapseCushion();
  closeAllSourceMenus();
  window.removeEventListener("scroll", handleWindowScroll, true);
});

watch(
  () => props.selectOverlayOpen,
  (open) => {
    if (open) {
      closeAllSourceMenus();
    }
  },
);

function isSourceExpanded(sourceId: string) {
  return expandedSourceIds.value.has(sourceId);
}

function setSourceExpanded(sourceId: string, expanded: boolean) {
  closeAllSourceMenus();
  if (!expanded && expandedSourceIds.value.has(sourceId)) {
    captureCollapseAnchor(sourceId);
  }
  const next = new Set(expandedSourceIds.value);
  if (expanded) {
    clearCollapseCushion();
    next.add(sourceId);
  } else {
    next.delete(sourceId);
  }
  expandedSourceIds.value = next;
  if (!expanded && pendingCollapseAnchor?.sourceId === sourceId) {
    void nextTick().then(() => {
      if (pendingCollapseAnchor?.sourceId === sourceId) {
        applyCollapseAnchor();
      }
    });
  }
}

function toggleSourceExpanded(sourceId: string) {
  setSourceExpanded(sourceId, !isSourceExpanded(sourceId));
}

function removeSource(sourceId: string) {
  closeAllSourceMenus();
  setSourceExpanded(sourceId, false);
  setSourcePreviewVisible(sourceId, false);
  emit("remove", sourceId);
}

watch([() => props.sourceProfiles.active_profile_id, () => props.sources.map((source) => source.id)], async ([activeProfileId, sourceIds]) => {
  const profileSwitched = activeProfileId !== knownActiveProfileId;
  knownActiveProfileId = activeProfileId;
  const nextKnownSourceIds = new Set(sourceIds);
  const nextExpandedSourceIds = new Set(expandedSourceIds.value);
  const addedSourceIds = sourceIds.filter((sourceId) => !knownSourceIds.has(sourceId));
  let newlyAddedId: string | null = null;

  if (!profileSwitched && addedSourceIds.length === 1 && sourceIds.length > knownSourceIds.size) {
    newlyAddedId = addedSourceIds[0];
    nextExpandedSourceIds.add(newlyAddedId);
    pendingScrollSourceId.value = newlyAddedId;
    closeAllSourceMenus();
  }

  for (const sourceId of nextExpandedSourceIds) {
    if (!nextKnownSourceIds.has(sourceId)) {
      nextExpandedSourceIds.delete(sourceId);
    }
  }

  const nextLeavingSourceIds = new Set(leavingSourceIds.value);
  for (const sourceId of nextLeavingSourceIds) {
    if (!nextKnownSourceIds.has(sourceId)) {
      nextLeavingSourceIds.delete(sourceId);
    }
  }

  const nextVisiblePreviewSourceIds = new Set(visiblePreviewSourceIds.value);
  for (const sourceId of nextVisiblePreviewSourceIds) {
    if (!nextKnownSourceIds.has(sourceId)) {
      nextVisiblePreviewSourceIds.delete(sourceId);
    }
  }

  const nextTouchedSourceIds = new Set(touchedSourceIds.value);
  for (const sourceId of nextTouchedSourceIds) {
    if (!nextKnownSourceIds.has(sourceId)) {
      nextTouchedSourceIds.delete(sourceId);
    }
  }

  for (const cachedId of inlineSummaryCache.keys()) {
    if (!nextKnownSourceIds.has(cachedId)) {
      inlineSummaryCache.delete(cachedId);
    }
  }

  for (const cachedId of inlineInspectionCache.keys()) {
    if (!nextKnownSourceIds.has(cachedId)) {
      inlineInspectionCache.delete(cachedId);
      clearInlineDropError(cachedId);
    }
  }

  if (openMenuId.value && !nextKnownSourceIds.has(openMenuId.value)) {
    closeAllSourceMenus();
  }

  knownSourceIds = nextKnownSourceIds;
  expandedSourceIds.value = nextExpandedSourceIds;
  leavingSourceIds.value = nextLeavingSourceIds;
  visiblePreviewSourceIds.value = nextVisiblePreviewSourceIds;
  touchedSourceIds.value = nextTouchedSourceIds;

  if (newlyAddedId) {
    await nextTick();
    scrollSourceCardIntoView(newlyAddedId);
    if (leavingSourceIds.value.size === 0) {
      pendingScrollSourceId.value = null;
    }
  }
});

const emit = defineEmits<{
  (event: "add", kind: SourceKind): void;
  (event: "group-mode-change", mode: SourceIPMode): void;
  (event: "copy-current-source-profile"): void;
  (event: "delete-source-profile", profileId: string): void;
  (event: "detect-source-name", sourceId: string): void;
  (event: "sync-source-name", sourceId: string): void;
  (event: "source-name-input", sourceId: string): void;
  (event: "preview", sourceId: string): void;
  (event: "preview-request", sourceId: string): void;
  (event: "remove", sourceId: string): void;
  (event: "group-colo-filter-change", filter: string): void;
  (event: "group-colo-filter-mode-change", mode: ColoFilterMode): void;
  (event: "save-source-profile", name: string, profileId?: string, sources?: SourceEntry[], setActive?: boolean, ipMode?: SourceGroupIPMode, coloFilter?: string, coloFilterMode?: ColoFilterMode | ""): void;
  (event: "auto-save"): void;
  (event: "auto-save-pending"): void;
  (event: "update-current-source-profile"): void;
  (event: "select-file", sourceId: string): void;
  (event: "switch-source-profile", profileId: string): void;
  (event: "share-source-profile", profileId?: string): void;
  (event: "import-source-share", token: string): void;
}>();

async function promptImportSourceShare() {
  const entered = await requestPrompt({
    cancelText: L("取消", "Cancel"),
    confirmText: L("导入并新建", "Import & Create"),
    defaultValue: "",
    message: L("粘贴无状态输入源分享口令（CFST1:...），导入后将新建输入组并切换为当前组。", "Paste a stateless source share token (CFST1:...) to create and switch to a new source group."),
    placeholder: "CFST1:...",
    title: L("导入输入组分享口令", "Import Source Group Share Token"),
  });
  const token = entered?.trim();
  if (!token) {
    return;
  }
  emit("import-source-share", token);
}

function sourceProfileDisplayName(profile: SourceProfileItem) {
  return localizeBuiltinSourceProfileName(profile.id, profile.name);
}

async function renameSourceProfile(profile: SourceProfileItem) {
  const currentName = sourceProfileDisplayName(profile);
  const entered = await requestPrompt({
    cancelText: L("取消", "Cancel"),
    confirmText: L("保存名称", "Save Name"),
    defaultValue: currentName,
    placeholder: L("输入组名称", "Group name"),
    title: L("重命名输入组", "Rename Source Group"),
  });
  const nextName = entered?.trim();
  if (!nextName || nextName === currentName) {
    return;
  }
  if (isActiveSourceProfile(profile)) {
    emit("save-source-profile", nextName, profile.id, undefined, true);
    return;
  }
  emit("save-source-profile", nextName, profile.id, profile.sources, false, profile.ip_mode, profile.colo_filter, profile.colo_filter_mode);
}

function duplicateSourceProfile(profile: SourceProfileItem) {
  if (isActiveSourceProfile(profile)) {
    emit("copy-current-source-profile");
    return;
  }
  emit("save-source-profile", L("{name} 副本", "{name} Copy", { name: sourceProfileDisplayName(profile) }), "", profile.sources, true, profile.ip_mode, profile.colo_filter, profile.colo_filter_mode);
}

function createBlankSourceProfile() {
  emit("save-source-profile", sourceProfileNameDraft.value, "", [], true, "traverse", "", "allow");
}

function updateActiveSourceProfile() {
  emit("update-current-source-profile");
}
</script>

<template>
  <section v-if="platform === 'desktop'" ref="sectionRef" class="space-y-5" :style="collapseCushionPx > 0 ? { paddingBottom: `${collapseCushionPx}px` } : undefined" @focusout="handleSectionFocusOut">
    <UiCard as="article" padding="none" class="overflow-hidden">
      <div class="flex items-center justify-between gap-3 px-4 py-2 sm:px-5" :class="sourceProfilesExpanded || sourceGroupExpanded ? 'border-b border-line' : ''">
        <div class="min-w-0">
          <div class="flex min-w-0 items-center gap-2">
            <span class="text-sm font-semibold text-ink">{{ L("输入组", "Source Group") }}</span>
            <span class="truncate text-sm text-ink-secondary">{{ activeSourceProfile ? sourceProfileDisplayName(activeSourceProfile) : L("未选择输入组", "No group selected") }}</span>
            <UiBadge tone="info" class="shrink-0">{{ L("{count} 组", "{count} groups", { count: sourceProfiles.items.length }) }}</UiBadge>
          </div>
          <p class="mt-1 truncate text-xs text-ink-muted">{{ sourceGroupSummary }}</p>
        </div>
        <div class="flex shrink-0 items-center gap-1.5">
          <UiButton
            variant="ghost"
            class="h-9 w-9 p-0"
            :class="sourceProfilesExpanded ? 'ui-header-toggle-active' : ''"
            :aria-pressed="sourceProfilesExpanded"
            :aria-label="sourceProfilesExpanded ? L('收起输入组管理', 'Collapse group management') : L('展开输入组管理', 'Expand group management')"
            :title="sourceProfilesExpanded ? L('收起输入组管理', 'Collapse group management') : L('展开输入组管理', 'Expand group management')"
            @click.stop="toggleSourceProfilesExpanded"
          >
            <IconPhFolderOpen width="16" height="16" aria-hidden="true" />
          </UiButton>
          <UiButton
            variant="ghost"
            class="h-9 w-9 p-0"
            :class="sourceGroupExpanded ? 'ui-header-toggle-active' : ''"
            :aria-expanded="sourceGroupExpanded"
            :aria-pressed="sourceGroupExpanded"
            :aria-label="sourceGroupExpanded ? L('折叠输入组设置', 'Collapse group settings') : L('展开输入组设置', 'Expand group settings')"
            :title="sourceGroupExpanded ? L('折叠输入组设置', 'Collapse group settings') : L('展开输入组设置', 'Expand group settings')"
            @click.stop="toggleSourceGroupExpanded"
          >
            <IconPhCaretUp v-if="sourceGroupExpanded" width="15" height="15" aria-hidden="true" /><IconPhCaretDown v-else width="15" height="15" aria-hidden="true" />
          </UiButton>
        </div>
      </div>
      <Transition name="ui-reveal" @before-leave="handleRevealBeforeLeave" @leave="handleRevealLeave" @after-leave="handleRevealAfterLeave" @leave-cancelled="handleRevealAfterLeave">
        <div v-if="sourceGroupExpanded" class="source-group-shell overflow-hidden">
          <SourceGroupControls
            :mode="groupIpMode"
            :can-copy="sources.length > 0"
            :colo-filter="groupColoFilter"
            :colo-filter-mode="groupColoFilterMode"
            @mode-change="emit('group-mode-change', $event)"
            @colo-filter-change="emit('group-colo-filter-change', $event)"
            @colo-filter-mode-change="emit('group-colo-filter-mode-change', $event)"
            @copy="emit('copy-current-source-profile')"
            @share="emit('share-source-profile')"
            @import-share="promptImportSourceShare"
          />
        </div>
      </Transition>
      <Transition name="ui-reveal" @before-leave="handleRevealBeforeLeave" @leave="handleRevealLeave" @after-leave="handleRevealAfterLeave" @leave-cancelled="handleRevealAfterLeave">
        <div v-if="sourceProfilesExpanded" class="overflow-hidden border-t border-line-subtle">
          <div class="space-y-3 p-5">
            <div class="grid gap-3 md:grid-cols-[minmax(0,1fr)_auto] md:items-end">
              <label class="min-w-0">
                <span class="ui-label">{{ L("新建空白输入组", "New Blank Source Group") }}</span>
                <input v-model="sourceProfileNameDraft" class="ui-field" :placeholder="L('例如：VPS789 组合 / 自建源', 'e.g. VPS789 Combo / Custom List')" type="text" />
              </label>
              <UiButton variant="primary" @click.stop="createBlankSourceProfile">
                <IconPhFloppyDiskFill width="18" height="18" aria-hidden="true" />
                {{ L("新建空白输入组", "New Blank Group") }}
              </UiButton>
            </div>
            <div class="flex flex-wrap items-center justify-between gap-2 pt-1">
              <UiButton variant="secondary" @click.stop="updateActiveSourceProfile">{{ L("更新并保存当前输入组", "Update & Save Current Group") }}</UiButton>
              <div class="flex flex-wrap items-center gap-2">
                <UiButton variant="secondary" :disabled="sources.length === 0" @click.stop="emit('share-source-profile')">
                  <IconPhShareNetwork width="16" height="16" aria-hidden="true" />
                  {{ L("分享当前组", "Share Group") }}
                </UiButton>
                <UiButton variant="secondary" @click.stop="promptImportSourceShare">
                  <IconPhDownloadSimple width="16" height="16" aria-hidden="true" />
                  {{ L("导入口令", "Import Token") }}
                </UiButton>
              </div>
            </div>
          </div>
          <div v-if="sourceProfiles.items.length > 0" class="grid gap-3 border-t border-line-subtle p-5 pt-4 lg:grid-cols-2">
            <div v-for="profile in sourceProfiles.items" :key="profile.id" class="flex flex-col justify-between gap-3 rounded-card border border-line bg-surface-soft px-3.5 py-3">
              <div class="min-w-0">
                <div class="flex flex-wrap items-center gap-2">
                  <p class="truncate text-sm font-medium text-ink-secondary">{{ sourceProfileDisplayName(profile) }}</p>
                  <UiBadge v-if="isActiveSourceProfile(profile)" tone="success" class="shrink-0">{{ L("当前", "Active") }}</UiBadge>
                  <UiBadge tone="neutral" class="shrink-0">{{ sourceProfileSourceCount(profile) }}</UiBadge>
                </div>
                <p class="mt-1 text-xs text-ink-faint">{{ L("保存时间：{ts}", "Saved: {ts}", { ts: sourceProfileSavedAt(profile) }) }}</p>
                <p class="mt-1 truncate text-xs text-ink-muted">{{ L("输入源：{names}", "Sources: {names}", { names: sourceProfileSourceNames(profile) }) }}</p>
              </div>
              <div class="flex items-center justify-between gap-2 border-t border-line pt-2.5">
                <UiButton variant="secondary" size="sm" class="shrink-0" :disabled="isActiveSourceProfile(profile)" @click.stop="emit('switch-source-profile', profile.id)">{{ L("切换", "Switch") }}</UiButton>
                <div class="flex flex-wrap justify-end gap-1">
                  <UiButton variant="ghost" size="sm" class="shrink-0" @click.stop="renameSourceProfile(profile)">{{ L("重命名", "Rename") }}</UiButton>
                  <UiButton variant="ghost" size="sm" class="shrink-0" @click.stop="duplicateSourceProfile(profile)">{{ L("复制", "Duplicate") }}</UiButton>
                  <UiButton variant="ghost" size="sm" class="shrink-0" :disabled="profile.sources.length === 0" @click.stop="emit('share-source-profile', profile.id)">{{ L("分享", "Share") }}</UiButton>
                  <UiButton variant="ghost" size="sm" class="shrink-0" @click.stop="emit('delete-source-profile', profile.id)">{{ L("删除", "Delete") }}</UiButton>
                </div>
              </div>
            </div>
          </div>
        </div>
      </Transition>
    </UiCard>

    <UiCard v-if="sources.length === 0" padding="none" class="flex flex-col items-center gap-3 border-dashed px-5 py-8 text-center">
      <IconPhDatabase class="text-ink-faint" width="40" height="40" aria-hidden="true" />
      <p class="text-sm text-ink-muted">{{ L("添加链接、文件或手动名单后即可开始测速。IP 模式在输入组中统一设置。", "Add a URL, file, or inline list to begin probing. IP mode is configured for the entire source group.") }}</p>
      <SourceAddMenu @add="emit('add', $event)" />
    </UiCard>

    <UiCard v-for="source in sources" :key="source.id" as="article" padding="none" :data-source-id="source.id" class="source-card-scroll-target p-4" @pointerleave="clearCollapseCushion">
      <div class="flex min-h-9 items-center gap-2">
        <div class="flex min-w-0 flex-1 items-center gap-2">
          <h3 class="max-w-[12rem] truncate text-sm font-semibold text-ink">{{ source.name || L("未命名输入源", "Untitled Source") }}</h3>
          <UiBadge tone="info" class="shrink-0">{{ sourceTypeLabel(source.kind) }}</UiBadge>
          <span v-if="!isSourceExpanded(source.id) && sourceTargetSummary(source)" class="min-w-0 flex-1 truncate font-mono text-xs text-ink-muted">{{ sourceTargetSummary(source) }}</span>
        </div>
        <div class="flex shrink-0 items-center gap-2">
          <UiSwitch :model-value="source.enabled" :aria-label="source.enabled ? L('停用输入源', 'Disable source') : L('启用输入源', 'Enable source')" @update:model-value="toggleSourceEnabled(source)" />
          <UiButton variant="ghost" class="h-9 w-9 p-0" :aria-expanded="isSourceExpanded(source.id)" :aria-label="isSourceExpanded(source.id) ? L('收起', 'Collapse') : L('展开', 'Expand')" :title="isSourceExpanded(source.id) ? L('收起', 'Collapse') : L('展开', 'Expand')" @click.stop="toggleSourceExpanded(source.id)">
            <IconPhCaretUp v-if="isSourceExpanded(source.id)" width="16" height="16" aria-hidden="true" />
            <IconPhCaretDown v-else width="16" height="16" aria-hidden="true" />
          </UiButton>
          <UiButton variant="ghost" class="h-9 w-9 p-0" :aria-label="L('{name} 更多操作', 'More actions for {name}', { name: source.name || L('输入源', 'Source') })" :aria-expanded="openMenuId === source.id" :title="L('更多操作', 'More actions')" @click.stop="toggleSourceMenu(source.id, $event)">
            <IconPhDotsThreeVertical width="20" height="20" aria-hidden="true" />
          </UiButton>
        </div>
      </div>

      <div v-if="!isSourceExpanded(source.id) && !isSourceBodyLeaving(source.id) && sourcePreviewState(source.id) && isSourcePreviewVisible(source.id)" class="mt-2 min-w-0 rounded-lg border border-line bg-surface-soft px-3 py-2 text-sm text-ink-secondary">
        <p>{{ sourcePreviewSummary(source.id) }}</p>
        <p class="mt-1 truncate font-mono text-xs text-ink-muted">{{ (sourcePreviewState(source.id)?.entries || []).join(", ") }}</p>
      </div>

      <Transition
        name="ui-reveal"
        @before-leave="(el) => handleSourceBodyBeforeLeave(source.id, el)"
        @leave="handleRevealLeave"
        @after-leave="(el) => handleSourceBodyAfterLeave(source.id, el)"
        @leave-cancelled="(el) => handleSourceBodyLeaveCancelled(source.id, el)"
        @enter="markSourceBodyLeaving(source.id, false)"
        @after-enter="handleSourceBodyAfterEnter(source.id)"
      >
        <div v-if="isSourceExpanded(source.id)" class="mt-3 overflow-hidden">
          <div class="border-t border-line-subtle pt-3">
            <div class="min-w-0">
              <label class="ui-label">{{ L("名称（可选）", "Name (Optional)") }}</label>
              <input v-model="source.name" type="text" :placeholder="L('例如：优选远程源 / 自建名单', 'e.g. Remote List / Custom IPs')" class="ui-field" @input="handleSourceNameInput(source, $event)" @blur="handleSourceNameBlur(source)" />
            </div>

            <div class="mt-4">
              <label class="ui-label">{{ sourceFieldLabel(source.kind) }}</label>
              <div v-if="source.kind === 'inline'" class="space-y-2">
                <textarea
                  v-model="source.content"
                  rows="6"
                  :placeholder="L('# 支持注释和域名（也可直接拖入 .txt/.csv）\n1.1.1.1 # inline note\n104.16.0.0/16\nexample.com', '# Supports comments and hostnames (or drop .txt/.csv)\n1.1.1.1 # inline note\n104.16.0.0/16\nexample.com')"
                  class="ui-field min-h-32 font-mono transition"
                  :class="dragOverSourceId === source.id ? 'border-primary ring-2 ring-primary/25' : ''"
                  @input="handleSourceTextInput(source, $event)"
                  @blur="handleSourceFieldBlur(source)"
                  @dragover="onInlineDragOver(source.id, $event)"
                  @dragleave="onInlineDragLeave(source.id)"
                  @drop="onInlineDrop(source, $event)"
                />
                <p v-if="inlineDropErrors[source.id]" role="alert" class="text-xs text-danger">{{ inlineDropErrors[source.id] }}</p>
                <div v-if="source.content.trim()" class="space-y-1.5 rounded-lg border border-line-subtle bg-surface-soft px-2.5 py-2 text-[11px]">
                  <div class="flex flex-wrap items-center justify-between gap-2 text-ink-secondary">
                    <span class="tabular-nums">
                      {{
                        L("已识别：IP {ip} · CIDR {cidr} · 域名 {domain}", "Detected: IP {ip} · CIDR {cidr} · Domain {domain}", {
                          cidr: inlineInspection(source).cidrCount,
                          domain: inlineInspection(source).domainCount,
                          ip: inlineInspection(source).ipCount,
                        })
                      }}
                    </span>
                    <span class="font-mono tabular-nums" :class="inlineInspection(source).overLimit ? 'font-semibold text-warning' : 'text-ink-muted'">
                      {{ L("约 {est} / {limit}", "~{est} / {limit}", { est: inlineInspection(source).estimatedHosts.toLocaleString(), limit: inlineInspection(source).poolLimit.toLocaleString() }) }}
                    </span>
                  </div>
                  <div class="h-1.5 w-full overflow-hidden rounded-full bg-surface-hover" aria-hidden="true">
                    <div class="h-full rounded-full transition-all" :class="inlineInspection(source).overLimit ? 'bg-amber-500' : 'bg-primary/70'" :style="{ width: `${inlinePoolPercent(source)}%` }"></div>
                  </div>
                  <p v-if="inlineInspection(source).invalidLines.length > 0" class="text-danger">
                    {{
                      L("检测到 {count} 行格式异常（首处：第 {line} 行 {text}）", "{count} invalid line(s) (first: L{line} {text})", {
                        count: inlineInspection(source).invalidLines.length,
                        line: inlineInspection(source).invalidLines[0].line,
                        text: inlineInspection(source).invalidLines[0].text,
                      })
                    }}
                  </p>
                </div>
              </div>
              <div v-else-if="source.kind === 'file'" class="space-y-1.5">
                <div class="flex flex-col gap-3 sm:flex-row">
                  <input v-model="source.path" type="text" placeholder="/data/cfips/ip.txt" class="ui-field h-10 min-w-0 flex-1 font-mono" @input="handleSourceTextInput(source, $event)" @blur="handleSourceFieldBlur(source)" />
                  <UiButton variant="ghost" class="px-4" @click="$emit('select-file', source.id)">
                    <IconPhFolderOpen width="18" height="18" aria-hidden="true" />
                    {{ L("选择文件", "Choose File") }}
                  </UiButton>
                </div>
                <p v-if="source.status_text.trim()" class="break-all text-xs text-ink-muted">{{ source.status_text }}</p>
              </div>
              <div v-else class="flex flex-col gap-2 sm:flex-row">
                <input
                  v-model="source.url"
                  type="text"
                  :placeholder="L('https://example.com/ips.txt 或 example.com/ips.txt', 'https://example.com/ips.txt or example.com/ips.txt')"
                  class="ui-field h-10 min-w-0 flex-1 font-mono"
                  @input="handleSourceTextInput(source, $event)"
                  @blur="handleSourceFieldBlur(source)"
                  @change="handleSourceFieldBlur(source)"
                />
                <UiButton v-if="sourceCdnSwitch(source)" variant="ghost" class="h-10 px-3" @click="toggleSourceCdn(source)">
                  {{ sourceCdnSwitch(source)?.label }}
                </UiButton>
              </div>
            </div>

            <details class="ui-collapse mt-3 rounded-card border border-line bg-surface-soft px-3 py-3">
              <summary class="cursor-pointer text-sm text-ink-secondary">{{ L("更多设置（类型）", "More Settings (Type)") }}</summary>
              <label class="mt-3 block">
                <span class="ui-label">{{ L("输入源类型", "Source Type") }}</span>
                <select v-model="source.kind" class="ui-field h-11" @change="handleSourceKindChange(source)">
                  <option value="inline">{{ L("手动输入", "Inline") }}</option>
                  <option value="url">{{ L("URL 列表", "URL List") }}</option>
                  <option value="file">{{ L("本地文件", "Local File") }}</option>
                </select>
              </label>
            </details>

            <div class="mt-3 flex flex-wrap items-center justify-between gap-2">
              <UiButton variant="ghost" class="px-3" :disabled="Boolean(sourceRequestState(source.id)) || Boolean(sourceInputIssue(source)) || duplicateSourceIds.has(source.id)" @click="toggleSourcePreview(source.id)">
                <IconPhEye width="16" height="16" aria-hidden="true" />
                {{ previewButtonLabel(source.id) }}
              </UiButton>
              <UiButton :aria-label="L('删除输入源', 'Delete source')" :title="L('删除输入源', 'Delete source')" variant="ghost" class="px-3" @click.stop="removeSource(source.id)">
                <IconPhTrash width="18" height="18" aria-hidden="true" />
              </UiButton>
            </div>

            <div v-if="sourcePreviewState(source.id) && isSourcePreviewVisible(source.id)" class="mt-3 rounded-card border border-line bg-surface px-3 py-3">
              <div class="flex flex-wrap items-center justify-between gap-3">
                <div class="min-w-0">
                  <p class="text-xs font-semibold text-ink-muted">{{ L("预览结果", "Preview Results") }}</p>
                  <p class="mt-1 text-sm text-ink-secondary">
                    {{ L("共 {count} 条候选", "{count} candidates", { count: sourcePreviewState(source.id)?.totalCount || 0 }) }}
                    <span v-if="(sourcePreviewState(source.id)?.invalidCount || 0) > 0">{{ L("，忽略 {count} 条非法输入", ", ignored {count} invalid", { count: sourcePreviewState(source.id)?.invalidCount || 0 }) }}</span>
                  </p>
                </div>
                <p class="break-all text-xs text-ink-muted">{{ sourcePreviewState(source.id)?.updatedAt ? formatTimestampLabel(sourcePreviewState(source.id)?.updatedAt || "") : "" }}</p>
              </div>

              <div class="mt-3 flex flex-wrap gap-2">
                <code v-for="entry in sourcePreviewState(source.id)?.entries || []" :key="entry" class="break-all rounded-lg border border-line bg-surface-soft px-2 py-1 text-xs text-ink-secondary">
                  {{ entry }}
                </code>
              </div>

              <div v-if="(sourcePreviewState(source.id)?.warnings || []).length > 0" class="mt-3 space-y-1 text-xs text-warning">
                <p v-for="warning in sourcePreviewState(source.id)?.warnings || []" :key="warning" class="break-all">{{ warning }}</p>
              </div>
            </div>
          </div>
        </div>
      </Transition>
      <SourceFeedback :source="source" :collapsed="!isSourceExpanded(source.id)" :untouched="isSourceUntouchedEmpty(source)" :duplicate="duplicateSourceIds.has(source.id)" :busy="Boolean(sourceRequestState(source.id))" :error="previewErrors[source.id]" :preview="sourcePreviewState(source.id)" />
    </UiCard>
    <div v-if="sources.length > 0" class="flex justify-end border-t border-line pt-3">
      <SourceAddMenu @add="emit('add', $event)" />
    </div>
  </section>

  <section v-else ref="sectionRef" class="space-y-4" :style="collapseCushionPx > 0 ? { paddingBottom: `${collapseCushionPx}px` } : undefined" @focusout="handleSectionFocusOut">
    <UiCard as="article" padding="none" class="overflow-hidden">
      <div class="flex items-center justify-between gap-3 px-3 py-2" :class="sourceProfilesExpanded || sourceGroupExpanded ? 'border-b border-line-subtle' : ''">
        <div class="min-w-0">
          <div class="flex min-w-0 items-center gap-1.5">
            <h3 class="shrink-0 text-sm font-semibold text-ink">{{ L("输入组", "Source Group") }}</h3>
            <span class="truncate text-sm text-ink-secondary">{{ activeSourceProfile ? sourceProfileDisplayName(activeSourceProfile) : L("未选择", "None") }}</span>
            <UiBadge tone="info" class="shrink-0">{{ L("{count} 组", "{count} groups", { count: sourceProfiles.items.length }) }}</UiBadge>
          </div>
          <p class="mt-1 truncate text-xs text-ink-muted">{{ sourceGroupSummary }}</p>
        </div>
        <div class="flex shrink-0 items-center gap-1.5">
          <UiButton
            variant="ghost"
            class="h-9 w-9 p-0"
            :class="sourceProfilesExpanded ? 'ui-header-toggle-active' : ''"
            :aria-pressed="sourceProfilesExpanded"
            :aria-label="sourceProfilesExpanded ? L('收起输入组管理', 'Collapse group management') : L('展开输入组管理', 'Expand group management')"
            :title="sourceProfilesExpanded ? L('收起输入组管理', 'Collapse group management') : L('展开输入组管理', 'Expand group management')"
            @click.stop="toggleSourceProfilesExpanded"
          >
            <IconPhFolderOpen width="16" height="16" aria-hidden="true" />
          </UiButton>
          <UiButton
            variant="ghost"
            class="h-9 w-9 p-0"
            :class="sourceGroupExpanded ? 'ui-header-toggle-active' : ''"
            :aria-expanded="sourceGroupExpanded"
            :aria-pressed="sourceGroupExpanded"
            :aria-label="sourceGroupExpanded ? L('折叠输入组设置', 'Collapse group settings') : L('展开输入组设置', 'Expand group settings')"
            :title="sourceGroupExpanded ? L('折叠输入组设置', 'Collapse group settings') : L('展开输入组设置', 'Expand group settings')"
            @click.stop="toggleSourceGroupExpanded"
          >
            <IconPhCaretUp v-if="sourceGroupExpanded" width="14" height="14" aria-hidden="true" /><IconPhCaretDown v-else width="14" height="14" aria-hidden="true" />
          </UiButton>
        </div>
      </div>
      <Transition name="ui-reveal" @before-leave="handleRevealBeforeLeave" @leave="handleRevealLeave" @after-leave="handleRevealAfterLeave" @leave-cancelled="handleRevealAfterLeave">
        <div v-if="sourceGroupExpanded" class="source-group-shell overflow-hidden">
          <SourceGroupControls
            :mode="groupIpMode"
            :can-copy="sources.length > 0"
            :colo-filter="groupColoFilter"
            :colo-filter-mode="groupColoFilterMode"
            @mode-change="emit('group-mode-change', $event)"
            @colo-filter-change="emit('group-colo-filter-change', $event)"
            @colo-filter-mode-change="emit('group-colo-filter-mode-change', $event)"
            @copy="emit('copy-current-source-profile')"
            @share="emit('share-source-profile')"
            @import-share="promptImportSourceShare"
          />
        </div>
      </Transition>
      <Transition name="ui-reveal" @before-leave="handleRevealBeforeLeave" @leave="handleRevealLeave" @after-leave="handleRevealAfterLeave" @leave-cancelled="handleRevealAfterLeave">
        <div v-if="sourceProfilesExpanded" class="space-y-3 overflow-hidden border-t border-line-subtle p-4">
          <div class="flex gap-2">
            <input v-model="sourceProfileNameDraft" class="ui-field h-11 min-w-0 flex-1" :placeholder="L('输入组名称', 'Group name')" type="text" />
            <UiButton variant="primary" class="h-11 shrink-0 px-3" @click.stop="createBlankSourceProfile">{{ L("新建空白", "New Blank") }}</UiButton>
          </div>
          <UiButton variant="secondary" block class="h-10" @click.stop="updateActiveSourceProfile">{{ L("更新并保存当前输入组", "Update & Save Current Group") }}</UiButton>
          <div class="grid grid-cols-2 gap-2">
            <UiButton variant="secondary" size="sm" class="h-10 px-2.5" :disabled="sources.length === 0" @click.stop="emit('share-source-profile')">
              <IconPhShareNetwork width="15" height="15" aria-hidden="true" />
              {{ L("分享当前组", "Share Group") }}
            </UiButton>
            <UiButton variant="secondary" size="sm" class="h-10 px-2.5" @click.stop="promptImportSourceShare">
              <IconPhDownloadSimple width="15" height="15" aria-hidden="true" />
              {{ L("导入口令", "Import Token") }}
            </UiButton>
          </div>
          <div v-if="sourceProfiles.items.length > 0" class="space-y-2">
            <UiCard v-for="profile in sourceProfiles.items" :key="profile.id" tone="subtle" padding="none" class="px-3 py-3">
              <div class="flex items-start justify-between gap-2">
                <div class="min-w-0 flex-1">
                  <div class="flex flex-wrap items-center gap-1.5">
                    <p class="truncate text-sm font-medium text-ink-secondary">{{ sourceProfileDisplayName(profile) }}</p>
                    <UiBadge v-if="isActiveSourceProfile(profile)" tone="success" class="shrink-0">{{ L("当前", "Active") }}</UiBadge>
                  </div>
                  <p class="mt-1 truncate text-xs text-ink-faint">{{ L("保存时间：{ts}", "Saved: {ts}", { ts: sourceProfileSavedAt(profile) }) }}</p>
                  <p class="mt-1 truncate text-xs text-ink-muted">{{ sourceProfileSourceCount(profile) }} · {{ sourceProfileSourceNames(profile) }}</p>
                </div>
                <UiButton variant="secondary" size="sm" class="h-9 shrink-0 px-3" :disabled="isActiveSourceProfile(profile)" @click.stop="emit('switch-source-profile', profile.id)">{{ L("切换", "Switch") }}</UiButton>
              </div>
              <div class="mt-3 grid grid-cols-4 gap-1.5 border-t border-line pt-2.5">
                <UiButton variant="ghost" size="sm" class="h-9 px-1.5" @click.stop="renameSourceProfile(profile)">{{ L("重命名", "Rename") }}</UiButton>
                <UiButton variant="ghost" size="sm" class="h-9 px-1.5" @click.stop="duplicateSourceProfile(profile)">{{ L("复制", "Duplicate") }}</UiButton>
                <UiButton variant="ghost" size="sm" class="h-9 px-1.5" :disabled="profile.sources.length === 0" @click.stop="emit('share-source-profile', profile.id)">{{ L("分享", "Share") }}</UiButton>
                <UiButton variant="ghost" size="sm" class="h-9 px-1.5" @click.stop="emit('delete-source-profile', profile.id)">{{ L("删除", "Delete") }}</UiButton>
              </div>
            </UiCard>
          </div>
        </div>
      </Transition>
    </UiCard>

    <UiCard v-if="sources.length === 0" padding="none" class="border-2 border-dashed p-6 text-center">
      <p class="text-sm text-ink-muted">{{ L("暂无输入源。添加链接、文件或手动名单后即可开始测速。", "No sources yet. Add a URL, file, or inline list to start probing.") }}</p>
      <div class="mt-3 flex justify-center">
        <SourceAddMenu @add="emit('add', $event)" />
      </div>
    </UiCard>

    <UiCard v-for="source in sources" :key="source.id" as="article" padding="none" :data-source-id="source.id" class="source-card-scroll-target p-4" @pointerleave="clearCollapseCushion">
      <div class="flex min-h-10 items-center gap-2">
        <div class="flex min-w-0 flex-1 items-center gap-2">
          <h3 class="max-w-[7rem] truncate text-sm font-semibold text-ink">{{ source.name || L("未命名输入源", "Untitled Source") }}</h3>
          <UiBadge tone="info" class="shrink-0">{{ sourceTypeLabel(source.kind) }}</UiBadge>
          <span v-if="!isSourceExpanded(source.id) && sourceTargetSummary(source)" class="min-w-0 flex-1 truncate font-mono text-xs text-ink-muted">{{ sourceTargetSummary(source) }}</span>
        </div>
        <div class="flex shrink-0 items-center gap-2.5">
          <span class="inline-flex h-10 w-12 shrink-0 cursor-pointer items-center justify-center" @click="toggleSourceEnabled(source)">
            <UiSwitch :model-value="source.enabled" :aria-label="source.enabled ? L('停用输入源', 'Disable source') : L('启用输入源', 'Enable source')" @click.stop @update:model-value="toggleSourceEnabled(source)" />
          </span>
          <UiButton variant="ghost" class="h-10 w-10 p-0" :aria-expanded="isSourceExpanded(source.id)" :aria-label="isSourceExpanded(source.id) ? L('收起', 'Collapse') : L('展开', 'Expand')" :title="isSourceExpanded(source.id) ? L('收起', 'Collapse') : L('展开', 'Expand')" @click.stop="toggleSourceExpanded(source.id)">
            <IconPhCaretUp v-if="isSourceExpanded(source.id)" width="16" height="16" aria-hidden="true" />
            <IconPhCaretDown v-else width="16" height="16" aria-hidden="true" />
          </UiButton>
          <UiButton variant="ghost" class="h-10 w-10 p-0" :aria-label="L('{name} 更多操作', 'More actions for {name}', { name: source.name || L('输入源', 'Source') })" :aria-expanded="openMenuId === source.id" :title="L('更多操作', 'More actions')" @click.stop="toggleSourceMenu(source.id, $event)">
            <IconPhDotsThreeVertical width="20" height="20" aria-hidden="true" />
          </UiButton>
        </div>
      </div>

      <div v-if="!isSourceExpanded(source.id) && !isSourceBodyLeaving(source.id) && sourcePreviewState(source.id) && isSourcePreviewVisible(source.id)" class="mt-2 rounded-lg border border-line bg-surface-soft px-3 py-2 text-sm text-ink-secondary">
        <p>{{ sourcePreviewSummary(source.id) }}</p>
        <p class="mt-1 truncate font-mono text-xs text-ink-muted">{{ (sourcePreviewState(source.id)?.entries || []).join(", ") }}</p>
      </div>

      <Transition
        name="ui-reveal"
        @before-leave="(el) => handleSourceBodyBeforeLeave(source.id, el)"
        @leave="handleRevealLeave"
        @after-leave="(el) => handleSourceBodyAfterLeave(source.id, el)"
        @leave-cancelled="(el) => handleSourceBodyLeaveCancelled(source.id, el)"
        @enter="markSourceBodyLeaving(source.id, false)"
        @after-enter="handleSourceBodyAfterEnter(source.id)"
      >
        <div v-if="isSourceExpanded(source.id)" class="mt-3 overflow-hidden">
          <div class="border-t border-line-subtle pt-3">
            <div class="min-w-0">
              <label class="block text-xs text-ink-muted">{{ L("名称（可选）", "Name (Optional)") }}</label>
              <input v-model="source.name" type="text" :placeholder="L('输入源名称', 'Source name')" class="ui-field mt-1 h-11" @input="handleSourceNameInput(source, $event)" @blur="handleSourceNameBlur(source)" />
            </div>

            <div class="mt-4">
              <label class="block text-xs text-ink-muted">{{ sourceFieldLabel(source.kind) }}</label>
              <div v-if="source.kind === 'inline'" class="mt-1 space-y-2">
                <textarea
                  v-model="source.content"
                  rows="5"
                  :placeholder="L('# 支持注释和域名\n1.1.1.1 # inline note\nexample.com', '# Supports comments and hostnames\n1.1.1.1 # inline note\nexample.com')"
                  class="ui-field min-h-28 font-mono"
                  @input="handleSourceTextInput(source, $event)"
                  @blur="handleSourceFieldBlur(source)"
                />
                <p v-if="inlineDropErrors[source.id]" role="alert" class="text-xs text-danger">{{ inlineDropErrors[source.id] }}</p>
                <div v-if="source.content.trim()" class="space-y-1 rounded-lg border border-line-subtle bg-surface-soft px-2.5 py-1.5 text-[11px]">
                  <div class="flex flex-wrap items-center justify-between gap-1 text-ink-secondary">
                    <span class="tabular-nums">{{ L("IP {ip} · CIDR {cidr} · 域名 {domain}", "IP {ip} · CIDR {cidr} · Domain {domain}", { cidr: inlineInspection(source).cidrCount, domain: inlineInspection(source).domainCount, ip: inlineInspection(source).ipCount }) }}</span>
                    <span class="font-mono tabular-nums" :class="inlineInspection(source).overLimit ? 'font-semibold text-warning' : 'text-ink-muted'">~{{ inlineInspection(source).estimatedHosts.toLocaleString() }}</span>
                  </div>
                  <p v-if="inlineInspection(source).invalidLines.length > 0" class="text-danger">
                    {{ L("异常 {count} 行（L{line} {text}）", "{count} invalid (L{line} {text})", { count: inlineInspection(source).invalidLines.length, line: inlineInspection(source).invalidLines[0].line, text: inlineInspection(source).invalidLines[0].text }) }}
                  </p>
                </div>
              </div>
              <div v-else-if="source.kind === 'file'" class="mt-1 space-y-1.5">
                <div class="flex gap-2">
                  <input v-model="source.path" type="text" placeholder="/data/cfips/ip.txt" class="ui-field h-11 min-w-0 flex-1 font-mono" @input="handleSourceTextInput(source, $event)" @blur="handleSourceFieldBlur(source)" />
                  <UiButton variant="ghost" class="h-11 px-3" @click="$emit('select-file', source.id)">
                    <IconPhFolderOpen width="18" height="18" aria-hidden="true" />
                    {{ L("选择", "Choose") }}
                  </UiButton>
                </div>
                <p v-if="source.status_text.trim()" class="break-all text-xs text-ink-muted">{{ source.status_text }}</p>
              </div>
              <div v-else class="mt-1 flex flex-col gap-2 sm:flex-row">
                <input
                  v-model="source.url"
                  type="text"
                  :placeholder="L('https://example.com/ips.txt 或 example.com/ips.txt', 'https://example.com/ips.txt or example.com/ips.txt')"
                  class="ui-field h-11 min-w-0 flex-1 font-mono"
                  @input="handleSourceTextInput(source, $event)"
                  @blur="handleSourceFieldBlur(source)"
                  @change="handleSourceFieldBlur(source)"
                />
                <UiButton v-if="sourceCdnSwitch(source)" variant="ghost" class="h-11 px-3" @click="toggleSourceCdn(source)">
                  {{ sourceCdnSwitch(source)?.label }}
                </UiButton>
              </div>
            </div>

            <details class="ui-collapse mt-4 rounded-card border border-line bg-surface-soft px-3 py-3">
              <summary class="cursor-pointer text-sm text-ink-secondary">{{ L("更多设置（类型）", "More Settings (Type)") }}</summary>
              <label class="mt-3 block">
                <span class="ui-label">{{ L("输入源类型", "Source Type") }}</span>
                <select v-model="source.kind" class="ui-field h-11" @change="handleSourceKindChange(source)">
                  <option value="inline">{{ L("手动输入", "Inline") }}</option>
                  <option value="url">{{ L("URL 列表", "URL List") }}</option>
                  <option value="file">{{ L("本地文件", "Local File") }}</option>
                </select>
              </label>
            </details>

            <div class="mt-4 flex items-center justify-between gap-2">
              <UiButton variant="ghost" class="flex-1 px-3" :disabled="Boolean(sourceRequestState(source.id)) || Boolean(sourceInputIssue(source)) || duplicateSourceIds.has(source.id)" @click="toggleSourcePreview(source.id)">
                <IconPhEye width="16" height="16" aria-hidden="true" />
                {{ previewButtonLabel(source.id) }}
              </UiButton>
              <UiButton :aria-label="L('删除输入源', 'Delete source')" :title="L('删除输入源', 'Delete source')" variant="ghost" class="h-11 w-11 shrink-0 p-0" @click.stop="removeSource(source.id)">
                <IconPhTrash width="18" height="18" aria-hidden="true" />
              </UiButton>
            </div>

            <div v-if="sourcePreviewState(source.id) && isSourcePreviewVisible(source.id)" class="mt-4 rounded-card border border-line bg-surface px-3 py-3">
              <p class="text-xs text-ink-muted">{{ L("预览结果 · 共 {count} 条", "Preview · {count} items", { count: sourcePreviewState(source.id)?.totalCount || 0 }) }}</p>
              <div class="mt-3 flex flex-wrap gap-2">
                <code v-for="entry in sourcePreviewState(source.id)?.entries || []" :key="entry" class="break-all rounded-lg border border-line bg-surface-soft px-2 py-1 text-xs text-ink-secondary">
                  {{ entry }}
                </code>
              </div>
              <div v-if="(sourcePreviewState(source.id)?.warnings || []).length > 0" class="mt-3 space-y-1 text-xs text-warning">
                <p v-for="warning in sourcePreviewState(source.id)?.warnings || []" :key="warning" class="break-all">{{ warning }}</p>
              </div>
            </div>

            <p class="mt-3 text-xs text-ink-muted">{{ source.enabled ? L("任务启动时参与读取", "Included when task starts") : L("任务启动时跳过", "Skipped when task starts") }}</p>
          </div>
        </div>
      </Transition>
      <SourceFeedback :source="source" :collapsed="!isSourceExpanded(source.id)" :untouched="isSourceUntouchedEmpty(source)" :duplicate="duplicateSourceIds.has(source.id)" :busy="Boolean(sourceRequestState(source.id))" :error="previewErrors[source.id]" :preview="sourcePreviewState(source.id)" />
    </UiCard>
    <div v-if="sources.length > 0" class="flex justify-end border-t border-line pt-3">
      <SourceAddMenu @add="emit('add', $event)" />
    </div>
  </section>

  <UiPopover :open="Boolean(openMenuSource)" :anchor-el="openMenuAnchor" :popover-id="cardMenuPopoverId" :aria-label="L('{name} 更多操作', 'More actions for {name}', { name: openMenuSource?.name || L('输入源', 'Source') })" align="end" :min-width="160" role="menu" @close="closeAllSourceMenus">
    <div v-if="openMenuSource" ref="cardMenuRef" class="flex flex-col gap-0.5" @keydown="handleCardMenuKeydown">
      <button
        type="button"
        role="menuitem"
        class="ui-select-option w-full rounded-lg px-3 py-2 text-left text-sm disabled:cursor-not-allowed disabled:opacity-50"
        :disabled="Boolean(sourceRequestState(openMenuSource.id)) || Boolean(sourceInputIssue(openMenuSource)) || duplicateSourceIds.has(openMenuSource.id)"
        @click="
          toggleSourcePreview(openMenuSource.id);
          closeAllSourceMenus();
        "
      >
        {{ previewButtonLabel(openMenuSource.id) }}
      </button>
      <button
        v-if="sourceCdnSwitch(openMenuSource)"
        type="button"
        role="menuitem"
        class="ui-select-option w-full rounded-lg px-3 py-2 text-left text-sm"
        @click="
          toggleSourceCdn(openMenuSource);
          closeAllSourceMenus();
        "
      >
        {{ sourceCdnSwitch(openMenuSource)?.label }}
      </button>
      <button
        v-if="!isSourceExpanded(openMenuSource.id)"
        type="button"
        role="menuitem"
        class="w-full rounded-lg px-3 py-2 text-left text-sm text-danger transition hover:bg-danger-surface"
        @click="
          removeSource(openMenuSource.id);
          closeAllSourceMenus();
        "
      >
        {{ L("删除", "Delete") }}
      </button>
    </div>
  </UiPopover>
</template>
