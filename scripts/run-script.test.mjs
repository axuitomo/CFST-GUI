import assert from "node:assert/strict";
import { existsSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { test } from "node:test";
import { COMMANDS } from "./run-script.mjs";

const repoRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");

test("dispatcher command twins exist", () => {
  for (const [name, spec] of Object.entries(COMMANDS)) {
    assert.ok(existsSync(path.join(repoRoot, spec.ps1[0])), `${name} ps1 twin missing`);
    assert.ok(existsSync(path.join(repoRoot, spec.sh[0])), `${name} sh twin missing`);
  }
});

test("fixed gate and test variants keep platform-specific flags", () => {
  assert.deepEqual(COMMANDS["check:gate"].ps1.slice(1), ["-All"]);
  assert.deepEqual(COMMANDS["check:gate"].sh.slice(1), ["--all"]);
  assert.deepEqual(COMMANDS["check:tests"].ps1.slice(1), ["-TestsOnly"]);
  assert.deepEqual(COMMANDS["check:tests"].sh.slice(1), ["--tests-only"]);
});
