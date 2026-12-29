import { ref } from "vue";
import type { SettingsSectionKey } from "./types";

const LEGACY_EXPANDED_SECTIONS_STORAGE_KEY = "cfst.settings.expandedSections.v1";

function createCollapsedSections(): Record<SettingsSectionKey, boolean> {
  return {
    about: false,
    appearance: false,
    visualGuides: false,
    backup: false,
    canaryOps: false,
    cloudflare: false,
    debug: false,
    dns: false,
    export: false,
    github: false,
    postPush: false,
    probe: false,
    protection: false,
    sources: false,
    colo: false,
    hideUi: false,
    storage: false,
    telegram: false,
    tls: false,
    updates: false,
    viewport: false,
    webhook: false,
  };
}

function clearLegacyExpandedSections() {
  if (typeof window === "undefined") {
    return;
  }
  try {
    window.localStorage.removeItem(LEGACY_EXPANDED_SECTIONS_STORAGE_KEY);
  } catch {
    // 存储不可用时不影响设置页使用。
  }
}

export interface SettingsSectionsOptions {
  isSectionVisible?: (section: SettingsSectionKey) => boolean;
}

export function useSettingsSections(options: SettingsSectionsOptions = {}) {
  // 展开状态不跨导航保存：设置页每次进入都自动收起上次打开的分区。
  clearLegacyExpandedSections();
  const expandedSections = ref<Record<SettingsSectionKey, boolean>>(createCollapsedSections());

  // 折叠的分区不构建表单内容：进入设置页只挂摘要，首次展开才创建，之后保持挂载。
  const mountedSections = ref(new Set<SettingsSectionKey>());
  const openOrder = ref<SettingsSectionKey[]>((Object.keys(expandedSections.value) as SettingsSectionKey[]).filter((key) => expandedSections.value[key]));
  const pinnedHelpSection = ref<string | null>(null);

  function toggleHelp(key: string) {
    pinnedHelpSection.value = pinnedHelpSection.value === key ? null : key;
  }

  function clearHelp() {
    if (pinnedHelpSection.value === null) {
      return false;
    }
    pinnedHelpSection.value = null;
    return true;
  }

  function isOpen(section: SettingsSectionKey) {
    return expandedSections.value[section];
  }

  function isMounted(section: SettingsSectionKey) {
    return mountedSections.value.has(section) || expandedSections.value[section];
  }
  function open(section: SettingsSectionKey) {
    mountedSections.value.add(section);
    openOrder.value = [...openOrder.value.filter((item) => item !== section), section];
    expandedSections.value[section] = true;
  }

  function syncOpen(section: SettingsSectionKey, event: Event) {
    const element = event.currentTarget as HTMLDetailsElement;
    const open = element.open;
    if (open === expandedSections.value[section]) {
      // 挂载时浏览器会把已恢复的 open 属性再回放一次 toggle，那不是用户操作。
      return;
    }
    if (open) {
      mountedSections.value.add(section);
      openOrder.value = [...openOrder.value.filter((item) => item !== section), section];
    } else {
      openOrder.value = openOrder.value.filter((item) => item !== section);
    }
    expandedSections.value[section] = open;
  }

  function isSectionVisible(section: SettingsSectionKey) {
    return options.isSectionVisible ? options.isSectionVisible(section) : true;
  }

  function closeLatestSection() {
    for (let index = openOrder.value.length - 1; index >= 0; index -= 1) {
      const key = openOrder.value[index];
      if (!isSectionVisible(key)) {
        openOrder.value.splice(index, 1);
        continue;
      }
      if (expandedSections.value[key]) {
        expandedSections.value[key] = false;
        openOrder.value.splice(index, 1);
        return true;
      }
    }
    for (const key of (Object.keys(expandedSections.value) as SettingsSectionKey[]).reverse()) {
      if (isSectionVisible(key) && expandedSections.value[key]) {
        expandedSections.value[key] = false;
        return true;
      }
    }
    return false;
  }

  return {
    clearHelp,
    closeLatestSection,
    isMounted,
    isOpen,
    pinnedHelpSection,
    open,
    syncOpen,
    toggleHelp,
  };
}
