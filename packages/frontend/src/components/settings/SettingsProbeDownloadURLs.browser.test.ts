import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { page } from "vitest/browser";
import { createVaporApp, nextTick, reactive } from "vue";
import SettingsProbeDownloadURLs from "./SettingsProbeDownloadURLs.vue";
import { createDefaultSettingsForm } from "../../lib/config/settingsForm";
import { applyLanguagePreference, setSystemLocaleForTest } from "../../lib/i18n";
import "../../styles.css";

let unmount: (() => void) | undefined;
const host = document.createElement("div");
document.body.append(host);

beforeEach(() => {
  localStorage.clear();
  applyLanguagePreference("auto");
  setSystemLocaleForTest("zh-CN");
});

afterEach(() => {
  unmount?.();
  host.replaceChildren();
  localStorage.clear();
  applyLanguagePreference("auto");
  setSystemLocaleForTest(null);
});

test("reorders keyed DOM elements cleanly without bouncing back across repeated clicks", async () => {
  const settings = reactive(createDefaultSettingsForm());
  const props = reactive({
    isAndroidApp: false,
    settings,
  });
  const onChange = vi.fn();
  host.addEventListener("change", onChange);

  const app = createVaporApp(SettingsProbeDownloadURLs, { $: [() => props] });
  app.mount(host);
  unmount = () => {
    host.removeEventListener("change", onChange);
    app.unmount();
  };

  await nextTick();
  const itemsBefore = Array.from(host.querySelectorAll("ul li"));
  expect(itemsBefore).toHaveLength(3);
  const secondNodeBefore = itemsBefore[1];
  expect(secondNodeBefore.querySelector("p.font-mono")?.textContent?.trim()).toBe("https://st.net24.de5.net/512m");

  // First click on #2 ("设为当前")
  await page.getByRole("button", { name: "设为当前" }).first().click();
  await nextTick();

  const itemsAfterFirst = Array.from(host.querySelectorAll("ul li"));
  expect(itemsAfterFirst[0]).toBe(secondNodeBefore);
  expect(settings.probeURL).toBe("https://st.net24.de5.net/512m");
  expect(itemsAfterFirst[0].textContent).toContain("#1");
  expect(itemsAfterFirst[0].textContent).toContain("当前使用");

  // Wait for the 190ms FLIP transition lock to settle, then click #2 again
  await new Promise((resolve) => setTimeout(resolve, 220));
  await page.getByRole("button", { name: "设为当前" }).first().click();
  await nextTick();
  await new Promise((resolve) => setTimeout(resolve, 220));

  const itemsAfterSecond = Array.from(host.querySelectorAll("ul li"));
  expect(settings.probeURL).toBe("https://speed.cloudflare.com/__down?bytes=99999999");
  expect(itemsAfterSecond[0].querySelector("p.font-mono")?.textContent?.trim()).toBe("https://speed.cloudflare.com/__down?bytes=99999999");
  expect(itemsAfterSecond[0].textContent).toContain("#1");
  expect(itemsAfterSecond[0].textContent).toContain("当前使用");
});

test("renders floating drag ghost and dashed placeholder during pointer drag and commits on drop", async () => {
  const settings = reactive(createDefaultSettingsForm());
  const props = reactive({
    isAndroidApp: false,
    settings,
  });
  const onChange = vi.fn();
  host.addEventListener("change", onChange);

  const app = createVaporApp(SettingsProbeDownloadURLs, { $: [() => props] });
  app.mount(host);
  unmount = () => {
    host.removeEventListener("change", onChange);
    app.unmount();
  };

  await nextTick();
  const rows = Array.from(host.querySelectorAll("ul li"));
  const firstRect = rows[0].getBoundingClientRect();
  const secondHandle = rows[1].querySelector("button[aria-label*='拖动排序']") as HTMLElement;
  const secondRect = secondHandle.getBoundingClientRect();

  const startX = secondRect.left + secondRect.width / 2;
  const startY = secondRect.top + secondRect.height / 2;
  secondHandle.dispatchEvent(new PointerEvent("pointerdown", { bubbles: true, button: 0, clientX: startX, clientY: startY, pointerId: 1, pointerType: "mouse" }));
  window.dispatchEvent(new PointerEvent("pointermove", { bubbles: true, clientX: startX, clientY: Math.max(0, firstRect.top - 4), pointerId: 1, pointerType: "mouse" }));
  await nextTick();

  const ghost = host.querySelector('div[aria-hidden="true"]');
  expect(ghost).not.toBeNull();
  expect(ghost?.textContent).toContain("https://st.net24.de5.net/512m");
  expect(host.querySelector("ul li.border-dashed")).not.toBeNull();
  // Mid-drag does not mutate probeURL before drop
  expect(settings.probeURL).toBe("https://speed.cloudflare.com/__down?bytes=99999999");

  window.dispatchEvent(new PointerEvent("pointerup", { bubbles: true, clientX: startX, clientY: Math.max(0, firstRect.top - 4), pointerId: 1, pointerType: "mouse" }));
  await nextTick();

  expect(host.querySelector('div[aria-hidden="true"]')).toBeNull();
  expect(settings.probeURL).toBe("https://st.net24.de5.net/512m");
  expect(settings.probeDownloadURLs[0]).toBe("https://st.net24.de5.net/512m");
  expect(onChange).toHaveBeenCalledTimes(1);
});

test("supports consecutive drag-and-drop #1 -> #4 then #4 -> #1 without hitting animating sibling", async () => {
  const settings = reactive(createDefaultSettingsForm());
  settings.probeDownloadURLs = [...settings.probeDownloadURLs, "https://third.example.com/512m"];
  const props = reactive({
    isAndroidApp: false,
    settings,
  });

  const app = createVaporApp(SettingsProbeDownloadURLs, { $: [() => props] });
  app.mount(host);
  unmount = () => {
    app.unmount();
  };

  await nextTick();
  const handles = Array.from(host.querySelectorAll("button[aria-label*='拖动排序']")) as HTMLElement[];
  expect(handles).toHaveLength(4);

  const firstBox = handles[0].getBoundingClientRect();
  const fourthBox = handles[3].getBoundingClientRect();

  // First drag: #1 -> #4 using real Playwright mouse via Vitest browser page/mouse or element events
  const elAtFirst = document.elementFromPoint(firstBox.left + firstBox.width / 2, firstBox.top + firstBox.height / 2);
  expect(elAtFirst?.closest("li")?.dataset.url).toBe("https://speed.cloudflare.com/__down?bytes=99999999");

  elAtFirst!.dispatchEvent(new PointerEvent("pointerdown", { bubbles: true, button: 0, clientX: firstBox.left + firstBox.width / 2, clientY: firstBox.top + firstBox.height / 2, pointerId: 1, pointerType: "mouse" }));
  window.dispatchEvent(new PointerEvent("pointermove", { bubbles: true, clientX: fourthBox.left + fourthBox.width / 2, clientY: fourthBox.bottom + 8, pointerId: 1, pointerType: "mouse" }));
  window.dispatchEvent(new PointerEvent("pointerup", { bubbles: true, clientX: fourthBox.left + fourthBox.width / 2, clientY: fourthBox.bottom + 8, pointerId: 1, pointerType: "mouse" }));
  await nextTick();

  expect(settings.probeDownloadURLs).toEqual(["https://st.net24.de5.net/512m", "https://st.net64.loc.cc/512m", "https://third.example.com/512m", "https://speed.cloudflare.com/__down?bytes=99999999"]);

  // Even while sibling rows are mid-FLIP, hitting the #4 handle targets cloudflare rather than the sliding #3 row
  await new Promise((resolve) => requestAnimationFrame(() => requestAnimationFrame(resolve)));

  const updatedHandles = Array.from(host.querySelectorAll("button[aria-label*='拖动排序']")) as HTMLElement[];
  const updatedFourthBox = updatedHandles[3].getBoundingClientRect();
  const elAtFourth = document.elementFromPoint(updatedFourthBox.left + updatedFourthBox.width / 2, updatedFourthBox.top + updatedFourthBox.height / 2);
  expect(elAtFourth?.closest("li")?.dataset.url).toBe("https://speed.cloudflare.com/__down?bytes=99999999");

  // Wait for FLIP animation to settle before reading the #1 row target box
  await new Promise((resolve) => setTimeout(resolve, 220));
  const settledFirstBox = updatedHandles[0].getBoundingClientRect();

  elAtFourth!.dispatchEvent(new PointerEvent("pointerdown", { bubbles: true, button: 0, clientX: updatedFourthBox.left + updatedFourthBox.width / 2, clientY: updatedFourthBox.top + updatedFourthBox.height / 2, pointerId: 2, pointerType: "mouse" }));
  window.dispatchEvent(new PointerEvent("pointermove", { bubbles: true, clientX: settledFirstBox.left + settledFirstBox.width / 2, clientY: Math.max(0, settledFirstBox.top - 8), pointerId: 2, pointerType: "mouse" }));
  window.dispatchEvent(new PointerEvent("pointerup", { bubbles: true, clientX: settledFirstBox.left + settledFirstBox.width / 2, clientY: Math.max(0, settledFirstBox.top - 8), pointerId: 2, pointerType: "mouse" }));
  await nextTick();

  expect(settings.probeDownloadURLs).toEqual(["https://speed.cloudflare.com/__down?bytes=99999999", "https://st.net24.de5.net/512m", "https://st.net64.loc.cc/512m", "https://third.example.com/512m"]);
});

test("unmounting mid-drag cancels without committing or dispatching change", async () => {
  const settings = reactive(createDefaultSettingsForm());
  const originalURLs = [...settings.probeDownloadURLs];
  const originalPrimary = settings.probeURL;
  const props = reactive({
    isAndroidApp: false,
    settings,
  });
  const onChange = vi.fn();
  host.addEventListener("change", onChange);

  const app = createVaporApp(SettingsProbeDownloadURLs, { $: [() => props] });
  app.mount(host);
  unmount = () => {
    host.removeEventListener("change", onChange);
  };

  await nextTick();
  const rows = Array.from(host.querySelectorAll("ul li"));
  const firstRect = rows[0].getBoundingClientRect();
  const secondHandle = rows[1].querySelector("button[aria-label*='拖动排序']") as HTMLElement;
  const secondRect = secondHandle.getBoundingClientRect();

  const startX = secondRect.left + secondRect.width / 2;
  const startY = secondRect.top + secondRect.height / 2;
  secondHandle.dispatchEvent(new PointerEvent("pointerdown", { bubbles: true, button: 0, clientX: startX, clientY: startY, pointerId: 1, pointerType: "mouse" }));
  window.dispatchEvent(new PointerEvent("pointermove", { bubbles: true, clientX: startX, clientY: Math.max(0, firstRect.top - 4), pointerId: 1, pointerType: "mouse" }));
  await nextTick();

  app.unmount();
  await nextTick();

  expect(settings.probeURL).toBe(originalPrimary);
  expect(settings.probeDownloadURLs).toEqual(originalURLs);
  expect(onChange).not.toHaveBeenCalled();
});
