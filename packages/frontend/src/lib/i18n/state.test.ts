import { afterEach, describe, expect, it } from "vitest";
import { applyLanguagePreference, currentLocale, detectSystemLocale, formatTemplate, isEnglish, L, languageMode, normalizeLanguagePreference, resolveLocaleFromTag, setSystemLocaleForTest } from "./state";

describe("i18n state & locale resolution", () => {
  afterEach(() => {
    setSystemLocaleForTest(null);
    applyLanguagePreference("auto");
  });

  it("maps zh* tags to zh-CN and all other tags to en-US", () => {
    expect(resolveLocaleFromTag("zh-CN")).toBe("zh-CN");
    expect(resolveLocaleFromTag("zh_TW")).toBe("zh-CN");
    expect(resolveLocaleFromTag("zh-Hans-CN")).toBe("zh-CN");
    expect(resolveLocaleFromTag("zh")).toBe("zh-CN");
    expect(resolveLocaleFromTag("en-US")).toBe("en-US");
    expect(resolveLocaleFromTag("en-GB")).toBe("en-US");
    expect(resolveLocaleFromTag("ja-JP")).toBe("en-US");
    expect(resolveLocaleFromTag("")).toBe("en-US");
  });

  it("normalizes saved language preferences safely", () => {
    expect(normalizeLanguagePreference("auto")).toBe("auto");
    expect(normalizeLanguagePreference("zh")).toBe("zh-CN");
    expect(normalizeLanguagePreference("zh-CN")).toBe("zh-CN");
    expect(normalizeLanguagePreference("zh_HK")).toBe("zh-CN");
    expect(normalizeLanguagePreference("en")).toBe("en-US");
    expect(normalizeLanguagePreference("en-US")).toBe("en-US");
    expect(normalizeLanguagePreference("fr-FR")).toBe("auto");
    expect(normalizeLanguagePreference(undefined)).toBe("auto");
  });

  it("defaults to zh-CN in non-DOM test environments when no override is set", () => {
    expect(detectSystemLocale()).toBe("zh-CN");
    expect(currentLocale.value).toBe("zh-CN");
    expect(isEnglish.value).toBe(false);
  });

  it("follows system locale in auto mode and honors explicit overrides", () => {
    applyLanguagePreference("auto");
    setSystemLocaleForTest("en-US");
    expect(currentLocale.value).toBe("en-US");
    expect(isEnglish.value).toBe(true);
    expect(L("任务看板", "Dashboard")).toBe("Dashboard");

    applyLanguagePreference("zh-CN");
    expect(languageMode.value).toBe("zh-CN");
    expect(currentLocale.value).toBe("zh-CN");
    expect(isEnglish.value).toBe(false);
    expect(L("任务看板", "Dashboard")).toBe("任务看板");

    setSystemLocaleForTest("zh-CN");
    applyLanguagePreference("en-US");
    expect(currentLocale.value).toBe("en-US");
    expect(L("共 {count} 条", "{count} items", { count: 7 })).toBe("7 items");
  });

  it("formats template placeholders and preserves missing keys", () => {
    expect(formatTemplate("Hello {name}, {count} left", { count: 3, name: "CFST" })).toBe("Hello CFST, 3 left");
    expect(formatTemplate("Keep {unknown}", { name: "ok" })).toBe("Keep {unknown}");
  });
});
