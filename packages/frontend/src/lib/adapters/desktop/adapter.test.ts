import { describe, expect, it } from "vitest";
// @ts-expect-error V3 generator emits JavaScript bindings without .d.ts declarations.
import * as WailsAppBinding from "../../../../bindings/github.com/axuitomo/CFST-GUI/internal/adapters/desktop/app.js";
import type { WailsAppBridge } from "./adapter";

describe("Wails generated desktop app bindings contract", () => {
  it("exports every method and arity expected by WailsAppBridge", () => {
    const expectedArities: Record<keyof WailsAppBridge, number> = {
      CheckForUpdates: 1,
      DownloadAndInstallUpdate: 1,
      GetAppInfo: 0,
      Invoke: 2,
      OpenLogDirectory: 1,
      OpenPath: 1,
      OpenReleasePage: 0,
      SelectPath: 1,
    };

    const bindingRecord = WailsAppBinding as Record<string, unknown>;
    for (const [name, expectedArity] of Object.entries(expectedArities)) {
      const fn = bindingRecord[name];
      expect(typeof fn, `missing Wails binding export ${name}`).toBe("function");
      expect((fn as (...args: unknown[]) => unknown).length, `unexpected arity for ${name}`).toBe(expectedArity);
    }
  });
});
