import { afterEach, beforeEach, expect, test } from "vitest";
import { page } from "vitest/browser";
import { createVaporApp, nextTick, ref, vaporInteropPlugin } from "vue";
import Stage3SpeedAxis from "./Stage3SpeedAxis.vue";
import VisualGuidesPrompt from "./VisualGuidesPrompt.vue";
import { VISUAL_GUIDES_STORAGE_KEY, syncVisualGuidesFromStorage, visualGuidesEnabled, visualGuidesPrompted } from "../../composables/useVisualGuides";
import { applyLanguagePreference, setSystemLocaleForTest } from "../../lib/i18n";
import "../../styles.css";

let unmount: (() => void) | undefined;
const host = document.createElement("div");
document.body.append(host);

beforeEach(() => {
  localStorage.clear();
  syncVisualGuidesFromStorage();
  applyLanguagePreference("auto");
  setSystemLocaleForTest("zh-CN");
});

afterEach(() => {
  unmount?.();
  unmount = undefined;
  host.replaceChildren();
  localStorage.clear();
  syncVisualGuidesFromStorage();
  applyLanguagePreference("auto");
  setSystemLocaleForTest(null);
});

test("shows one-time prompt with live interactive sample and enables guides permanently", async () => {
  const promptHost = document.createElement("div");
  const realHost = document.createElement("div");
  host.append(promptHost, realHost);

  const primary = ref(15);
  const fallback = ref(0);
  const promptApp = createVaporApp(VisualGuidesPrompt).use(vaporInteropPlugin);
  const realApp = createVaporApp(Stage3SpeedAxis, {
    fallbackMbs: fallback,
    primaryMbs: primary,
    successLimit: 3,
  }).use(vaporInteropPlugin);
  promptApp.mount(promptHost);
  realApp.mount(realHost);
  unmount = () => {
    promptApp.unmount();
    realApp.unmount();
  };

  await expect.element(page.getByRole("region", { name: "可视图样引导" })).toBeVisible();
  expect(promptHost.querySelectorAll('input[type="range"]').length).toBe(2);
  expect(realHost.querySelectorAll('input[type="range"]').length).toBe(0);

  await page.getByRole("button", { name: "开启可视图样" }).click();
  await nextTick();

  expect(visualGuidesEnabled.value).toBe(true);
  expect(visualGuidesPrompted.value).toBe(true);
  expect(JSON.parse(localStorage.getItem(VISUAL_GUIDES_STORAGE_KEY) || "{}")).toEqual({ enabled: true, prompted: true });
  await expect.element(page.getByRole("region", { name: "可视图样引导" })).not.toBeInTheDocument();
  expect(realHost.querySelectorAll('input[type="range"]').length).toBe(2);
});

test("dismisses one-time prompt permanently while keeping compact inputs", async () => {
  const app = createVaporApp(VisualGuidesPrompt).use(vaporInteropPlugin);
  app.mount(host);
  unmount = () => app.unmount();

  await expect.element(page.getByRole("region", { name: "可视图样引导" })).toBeVisible();
  await page.getByRole("button", { name: "保持精简（不再提示）" }).click();
  await nextTick();

  expect(visualGuidesEnabled.value).toBe(false);
  expect(visualGuidesPrompted.value).toBe(true);
  expect(JSON.parse(localStorage.getItem(VISUAL_GUIDES_STORAGE_KEY) || "{}")).toEqual({ enabled: false, prompted: true });
  await expect.element(page.getByRole("region", { name: "可视图样引导" })).not.toBeInTheDocument();
});
