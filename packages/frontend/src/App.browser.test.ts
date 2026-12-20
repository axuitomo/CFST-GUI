import { createVaporApp, vaporInteropPlugin } from "vue";
import { afterEach, expect, test } from "vitest";
import App from "./App.vue";
import { resolveBridgeMode } from "./lib/bridge";

let mounted: ReturnType<typeof createVaporApp> | null = null;

afterEach(() => {
  mounted?.unmount();
  mounted = null;
  document.body.replaceChildren();
});

test("mounts the app shell instead of a blank screen", async () => {
  const root = document.createElement("div");
  root.id = "app";
  document.body.append(root);
  await resolveBridgeMode(10);
  mounted = createVaporApp(App);
  mounted.use(vaporInteropPlugin);
  mounted.mount(root);
  await Promise.resolve();
  expect(root.textContent?.trim().length ?? 0).toBeGreaterThan(20);
  expect(root.querySelectorAll("button").length).toBeGreaterThan(0);
});
