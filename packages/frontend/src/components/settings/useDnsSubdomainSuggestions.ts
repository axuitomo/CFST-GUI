import { computed, ref, watch } from "vue";
import { closePopover, getActivePopoverId, nextPopoverId, openPopover } from "../../composables/usePopoverLayer";
import type { DNSSubdomainSnapshot } from "../../lib/bridge";
import type { DnsProviderForm, SettingsForm } from "../../lib/config/settingsForm";
import { isComposingInputEvent, isImeComposing } from "../../lib/app/ime";
import type { SettingsSectionController } from "./types";

export function useDnsSubdomainSuggestions(props: { dnsSubdomains: Record<string, DNSSubdomainSnapshot[]>; sections: SettingsSectionController; settings: SettingsForm }) {
  const subdomainPopoverId = nextPopoverId("dnshe-subdomain");
  const activePopoverId = getActivePopoverId();
  const activeSubdomainProviderId = ref<string | null>(null);
  const activeSubdomainAnchor = ref<HTMLInputElement | null>(null);
  const highlightedSubdomainIndex = ref(-1);
  const showAllSubdomainOptions = ref(false);

  function dnsSubdomainOptions(providerId: string): DNSSubdomainSnapshot[] {
    return props.dnsSubdomains[providerId] ?? [];
  }

  const activeSubdomainEntry = computed(() => {
    const id = activeSubdomainProviderId.value;
    if (!id) return null;
    return props.settings.dnsProviders.find((entry) => entry.id === id) ?? null;
  });

  const filteredSubdomainOptions = computed<DNSSubdomainSnapshot[]>(() => {
    const entry = activeSubdomainEntry.value;
    if (!entry) return [];
    const options = dnsSubdomainOptions(entry.id);
    const query = entry.subdomain.trim().toLowerCase();
    if (showAllSubdomainOptions.value || !query) return options;
    return options.filter((item) => item.subdomain.toLowerCase().includes(query) || item.full_domain.toLowerCase().includes(query) || item.rootdomain.toLowerCase().includes(query));
  });

  const isSubdomainPopoverOpen = computed(() => Boolean(activeSubdomainEntry.value) && activePopoverId.value === subdomainPopoverId && filteredSubdomainOptions.value.length > 0);

  function isSubdomainPopoverOpenFor(providerId: string) {
    return isSubdomainPopoverOpen.value && activeSubdomainProviderId.value === providerId;
  }

  function subdomainOptionDomId(index: number) {
    return `${subdomainPopoverId}-option-${index}`;
  }

  const activeSubdomainOptionId = computed(() => {
    const idx = highlightedSubdomainIndex.value;
    return idx >= 0 && idx < filteredSubdomainOptions.value.length ? subdomainOptionDomId(idx) : undefined;
  });

  function isSubdomainOptionSelected(entry: DnsProviderForm | null, item: DNSSubdomainSnapshot) {
    if (!entry) return false;
    const value = entry.subdomain.trim().toLowerCase();
    if (!value) return false;
    return item.subdomain.toLowerCase() === value || item.full_domain.toLowerCase() === value;
  }

  function closeSubdomainSuggestions() {
    activeSubdomainProviderId.value = null;
    activeSubdomainAnchor.value = null;
    highlightedSubdomainIndex.value = -1;
    showAllSubdomainOptions.value = false;
    closePopover(subdomainPopoverId);
  }

  function openSubdomainSuggestions(providerId: string, anchorEl: HTMLInputElement | null, showAll = true) {
    activeSubdomainProviderId.value = providerId;
    activeSubdomainAnchor.value = anchorEl;
    showAllSubdomainOptions.value = showAll;
    highlightedSubdomainIndex.value = -1;
    if (filteredSubdomainOptions.value.length > 0) {
      openPopover(subdomainPopoverId);
    } else {
      closePopover(subdomainPopoverId);
    }
  }

  function handleSubdomainInput(providerId: string, anchorEl: HTMLInputElement | null, event?: Event) {
    if (event && isComposingInputEvent(event)) return;
    openSubdomainSuggestions(providerId, anchorEl, false);
  }

  function chooseSubdomainSuggestion(entry: DnsProviderForm | null, item: DNSSubdomainSnapshot) {
    if (!entry) return;
    const inputEl = activeSubdomainAnchor.value;
    entry.subdomain = item.subdomain || item.full_domain;
    closeSubdomainSuggestions();
    inputEl?.dispatchEvent(new Event("change", { bubbles: true }));
  }

  function handleSubdomainKeydown(entry: DnsProviderForm, event: KeyboardEvent) {
    if (isImeComposing(event)) return;
    const options = dnsSubdomainOptions(entry.id);
    if (event.key === "ArrowDown") {
      if (options.length === 0) return;
      event.preventDefault();
      if (!isSubdomainPopoverOpenFor(entry.id)) {
        openSubdomainSuggestions(entry.id, event.currentTarget as HTMLInputElement, true);
      }
      const list = filteredSubdomainOptions.value;
      if (list.length > 0) {
        highlightedSubdomainIndex.value = highlightedSubdomainIndex.value < 0 ? 0 : (highlightedSubdomainIndex.value + 1) % list.length;
      }
      return;
    }
    if (event.key === "ArrowUp") {
      if (options.length === 0) return;
      event.preventDefault();
      if (!isSubdomainPopoverOpenFor(entry.id)) {
        openSubdomainSuggestions(entry.id, event.currentTarget as HTMLInputElement, true);
      }
      const list = filteredSubdomainOptions.value;
      if (list.length > 0) {
        highlightedSubdomainIndex.value = highlightedSubdomainIndex.value <= 0 ? list.length - 1 : highlightedSubdomainIndex.value - 1;
      }
      return;
    }
    if (event.key === "Enter" && isSubdomainPopoverOpenFor(entry.id) && highlightedSubdomainIndex.value >= 0) {
      const selected = filteredSubdomainOptions.value[highlightedSubdomainIndex.value];
      if (selected) {
        event.preventDefault();
        chooseSubdomainSuggestion(entry, selected);
      }
      return;
    }
    if (event.key === "Escape" && isSubdomainPopoverOpenFor(entry.id)) {
      event.preventDefault();
      event.stopPropagation();
      closeSubdomainSuggestions();
      return;
    }
    if (event.key === "Tab" && isSubdomainPopoverOpenFor(entry.id)) {
      closeSubdomainSuggestions();
    }
  }

  watch(filteredSubdomainOptions, (options) => {
    if (!activeSubdomainEntry.value) {
      return;
    }
    if (highlightedSubdomainIndex.value >= options.length) {
      highlightedSubdomainIndex.value = -1;
    }
    if (options.length > 0 && document.activeElement === activeSubdomainAnchor.value) {
      openPopover(subdomainPopoverId);
    } else if (options.length === 0) {
      closePopover(subdomainPopoverId);
    }
  });

  watch(
    () => props.sections.isOpen("cloudflare"),
    (open) => {
      if (!open) {
        closeSubdomainSuggestions();
      }
    },
  );

  return {
    activeSubdomainAnchor,
    activeSubdomainEntry,
    activeSubdomainOptionId,
    activeSubdomainProviderId,
    chooseSubdomainSuggestion,
    closeSubdomainSuggestions,
    dnsSubdomainOptions,
    filteredSubdomainOptions,
    handleSubdomainInput,
    handleSubdomainKeydown,
    highlightedSubdomainIndex,
    isSubdomainOptionSelected,
    isSubdomainPopoverOpen,
    isSubdomainPopoverOpenFor,
    openSubdomainSuggestions,
    showAllSubdomainOptions,
    subdomainOptionDomId,
    subdomainPopoverId,
  };
}
