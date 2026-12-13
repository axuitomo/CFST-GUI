import { computed, ref, watch } from "vue";
import type { AppLanguage, ResolvedLocale } from "../bridge/types/enums";

export const STORAGE_LANGUAGE_MODE_KEY = "cfst.language-mode";
export const STORAGE_RESOLVED_LOCALE_KEY = "cfst.resolved-locale";

let testSystemLocaleOverride: ResolvedLocale | null = null;
let languageListenerBound = false;
let languageWatcherBound = false;

export function resolveLocaleFromTag(tag: unknown): ResolvedLocale {
  const normalized = String(tag ?? "")
    .trim()
    .toLowerCase()
    .replace(/_/g, "-");
  return normalized.startsWith("zh") ? "zh-CN" : "en-US";
}

export function normalizeLanguagePreference(value: unknown): AppLanguage {
  const normalized = String(value ?? "")
    .trim()
    .toLowerCase()
    .replace(/_/g, "-");
  if (normalized === "zh" || normalized.startsWith("zh-")) {
    return "zh-CN";
  }
  if (normalized === "en" || normalized.startsWith("en-")) {
    return "en-US";
  }
  return "auto";
}

export function detectSystemLocale(): ResolvedLocale {
  if (testSystemLocaleOverride) {
    return testSystemLocaleOverride;
  }
  if (typeof window === "undefined" || typeof document === "undefined") {
    return "zh-CN";
  }
  const nav = typeof navigator !== "undefined" ? navigator : undefined;
  const preferredList = Array.isArray(nav?.languages) ? nav.languages : [];
  const firstTag = preferredList.find((entry) => typeof entry === "string" && entry.trim().length > 0) ?? nav?.language ?? "";
  if (!firstTag.trim()) {
    return "zh-CN";
  }
  return resolveLocaleFromTag(firstTag);
}

function readCachedLanguageMode(): AppLanguage {
  if (typeof window === "undefined" || typeof document === "undefined") {
    return "auto";
  }
  try {
    const raw = window.localStorage?.getItem(STORAGE_LANGUAGE_MODE_KEY);
    return raw ? normalizeLanguagePreference(raw) : "auto";
  } catch {
    return "auto";
  }
}

export const systemLocale = ref<ResolvedLocale>(detectSystemLocale());
export const languageMode = ref<AppLanguage>(readCachedLanguageMode());
export const currentLocale = computed<ResolvedLocale>(() => (languageMode.value === "auto" ? systemLocale.value : languageMode.value));
export const isEnglish = computed<boolean>(() => currentLocale.value === "en-US");

function persistLanguageCache(mode: AppLanguage, resolved: ResolvedLocale): void {
  if (typeof window === "undefined" || typeof document === "undefined") {
    return;
  }
  try {
    window.localStorage?.setItem(STORAGE_LANGUAGE_MODE_KEY, mode);
    window.localStorage?.setItem(STORAGE_RESOLVED_LOCALE_KEY, resolved);
  } catch {
    // 隐私模式或禁用存储时忽略本地缓存写入。
  }
}

export function syncDocumentLocale(locale: ResolvedLocale = currentLocale.value): void {
  if (typeof document === "undefined" || !document.documentElement) {
    return;
  }
  document.documentElement.lang = locale;
}

export function refreshSystemLocale(): void {
  systemLocale.value = detectSystemLocale();
  persistLanguageCache(languageMode.value, currentLocale.value);
  syncDocumentLocale(currentLocale.value);
}

export function applyLanguagePreference(mode: unknown): void {
  const normalized = normalizeLanguagePreference(mode);
  languageMode.value = normalized;
  systemLocale.value = detectSystemLocale();
  persistLanguageCache(normalized, currentLocale.value);
  syncDocumentLocale(currentLocale.value);
}

export function setSystemLocaleForTest(locale: ResolvedLocale | null): void {
  testSystemLocaleOverride = locale;
  systemLocale.value = detectSystemLocale();
}

export function initI18n(): void {
  refreshSystemLocale();
  if (!languageWatcherBound) {
    languageWatcherBound = true;
    watch(
      currentLocale,
      (locale) => {
        persistLanguageCache(languageMode.value, locale);
        syncDocumentLocale(locale);
      },
      { immediate: true },
    );
  }
  if (!languageListenerBound && typeof window !== "undefined" && typeof window.addEventListener === "function") {
    languageListenerBound = true;
    window.addEventListener("languagechange", refreshSystemLocale);
  }
}

export function formatTemplate(template: string, vars?: Record<string, string | number>): string {
  if (!vars) {
    return template;
  }
  return template.replace(/\{([a-zA-Z0-9_]+)\}/g, (full, key: string) => {
    const value = vars[key];
    return value === undefined || value === null ? full : String(value);
  });
}

export function L(zh: string, en: string, vars?: Record<string, string | number>): string {
  const template = currentLocale.value === "en-US" ? en : zh;
  return formatTemplate(template, vars);
}
