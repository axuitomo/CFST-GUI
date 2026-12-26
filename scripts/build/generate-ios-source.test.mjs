import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import path from "node:path";
import test from "node:test";
import { fileURLToPath } from "node:url";
import {
  buildIosSource,
  IOS_BUNDLE_ID,
  IOS_MIN_OS_VERSION,
  IOS_SOURCE_IDENTIFIER,
} from "./generate-ios-source.mjs";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "../..");

test("iOS source JSON keeps the real bundle identifier and IPA download URL", () => {
  const config = readFileSync(path.join(root, "packages/frontend/capacitor.config.ts"), "utf8");
  const appIdMatch = config.match(/\bappId:\s*"([^"]+)"/);
  assert.ok(appIdMatch, "packages/frontend/capacitor.config.ts should declare appId");
  assert.equal(appIdMatch[1], IOS_BUNDLE_ID);

  const source = buildIosSource({
    version: "2.3.1",
    releaseTag: "2.3.1-preview.4",
    size: 12345,
    date: "2026-12-18T00:00:00.000Z",
  });

  assert.equal(source.identifier, IOS_SOURCE_IDENTIFIER);
  assert.deepEqual(source.featuredApps, [IOS_BUNDLE_ID]);
  const app = source.apps[0];
  assert.equal(app.bundleIdentifier, IOS_BUNDLE_ID);
  assert.notEqual(app.bundleIdentifier, "cfst-gui-ios-arm64.i");
  const version = app.versions[0];
  assert.equal(version.version, "2.3.1");
  assert.equal(version.date, "2026-12-18T00:00:00.000Z");
  assert.equal(version.size, 12345);
  assert.equal(version.minOSVersion, IOS_MIN_OS_VERSION);
  assert.equal(
    version.downloadURL,
    "https://github.com/axuitomo/CFST-GUI/releases/download/v2.3.1-preview.4/cfst-gui-ios-arm64.ipa",
  );
});
