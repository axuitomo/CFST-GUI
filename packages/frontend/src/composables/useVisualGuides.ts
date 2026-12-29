import { computed, ref } from "vue";

export const VISUAL_GUIDES_STORAGE_KEY = "cfst.ui.visualGuides.v1";

export interface VisualGuidesState {
  enabled: boolean;
  prompted: boolean;
}

const DEFAULT_STATE: VisualGuidesState = {
  enabled: false,
  prompted: false,
};

export function readVisualGuidesState(): VisualGuidesState {
  if (typeof window === "undefined") {
    return { ...DEFAULT_STATE };
  }
  try {
    const raw = window.localStorage.getItem(VISUAL_GUIDES_STORAGE_KEY);
    if (!raw) {
      return { ...DEFAULT_STATE };
    }
    const parsed = JSON.parse(raw) as Partial<VisualGuidesState>;
    return {
      enabled: Boolean(parsed?.enabled),
      prompted: Boolean(parsed?.prompted),
    };
  } catch {
    return { ...DEFAULT_STATE };
  }
}

function saveVisualGuidesState(state: VisualGuidesState) {
  if (typeof window === "undefined") {
    return;
  }
  try {
    window.localStorage.setItem(VISUAL_GUIDES_STORAGE_KEY, JSON.stringify(state));
  } catch {
    // 存储不可用时仍保留当前会话内状态。
  }
}

const stateRef = ref<VisualGuidesState>(readVisualGuidesState());

export const visualGuidesEnabled = computed(() => stateRef.value.enabled);
export const visualGuidesPrompted = computed(() => stateRef.value.prompted);

export function setVisualGuidesEnabled(enabled: boolean) {
  const next: VisualGuidesState = {
    enabled: Boolean(enabled),
    prompted: true,
  };
  stateRef.value = next;
  saveVisualGuidesState(next);
}

export function dismissVisualGuidesPrompt() {
  if (stateRef.value.prompted) {
    return;
  }
  const next: VisualGuidesState = {
    enabled: stateRef.value.enabled,
    prompted: true,
  };
  stateRef.value = next;
  saveVisualGuidesState(next);
}

export function syncVisualGuidesFromStorage() {
  stateRef.value = readVisualGuidesState();
}

export function useVisualGuides() {
  return {
    dismissVisualGuidesPrompt,
    setVisualGuidesEnabled,
    visualGuidesEnabled,
    visualGuidesPrompted,
  };
}
