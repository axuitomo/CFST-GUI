#!/usr/bin/env node
// Frontend platform-convergence boundary guard.
//
// Platform switching is only allowed under packages/frontend/src/lib/adapters/, per
// docs/dev/architecture-constraints.md:
//
//   1) platform runtime references: @wailsio / window.wails / _wails /
//      wailsjs/ / @capacitor/ / Capacitor
//   2) platform channel references: '/api/...' literals or templates, Wails host address
//      (wails.localhost, protocol === "wails:")
//
// Comments outside packages/frontend/src/lib/adapters/ (and unit tests) must avoid these tokens too.
// Views, components, composables, and shared bridge core must route through lib/bridge.ts.

import { spawnSync } from "node:child_process";
import { existsSync, readFileSync, readdirSync, statSync } from "node:fs";
import { dirname, join, relative, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const here = dirname(fileURLToPath(import.meta.url));
const root = resolve(here, "..", "..");
const srcDir = join(root, "packages", "frontend", "src");

const runtimePattern = /@wailsio|window\.wails|window\[['"]wails['"]\]|_wails|wailsjs\/|@capacitor\/|Capacitor/;
const channelPattern = /['"`]\/api\/|wails\.localhost|protocol\s*===\s*['"]wails:/;

const rel = (p) => relative(root, p).split("\\").join("/");

function walk(dir, cb) {
  if (!existsSync(dir)) return;
  for (const name of readdirSync(dir)) {
    if (name === "node_modules" || name === "dist" || name.startsWith(".")) continue;
    const p = join(dir, name);
    if (statSync(p).isDirectory()) walk(p, cb);
    else cb(p);
  }
}

console.log("==> Checking frontend platform-convergence boundary");

const violations = [];
walk(srcDir, (abs) => {
  const r = rel(abs);
  if (!/\.(ts|vue|js)$/.test(r)) return;
  if (r.startsWith("packages/frontend/src/lib/adapters/")) return;
  if (/\.(?:test|browser\.test)\.ts$/.test(r)) return;

  const lines = readFileSync(abs, "utf8").split(/\r?\n/);
  for (let idx = 0; idx < lines.length; idx++) {
    const line = lines[idx];
    if (runtimePattern.test(line) || channelPattern.test(line)) {
      violations.push(`${r}:${idx + 1}: ${line.trim()}`);
    }
  }
});

if (violations.length > 0) {
  violations.sort();
  console.error("Frontend boundary check failed: platform switching must stay inside packages/frontend/src/lib/adapters/.");
  console.error("  - runtime references: @wailsio / window.wails / _wails / wailsjs/ / @capacitor / Capacitor");
  console.error('  - channel references: /api/... literals or templates / wails.localhost / protocol === "wails:"');
  for (const v of violations) console.error(v);
  console.error("Route platform capabilities through lib/bridge.ts and lib/adapters/. See docs/dev/architecture-constraints.md.");
  process.exit(1);
}

const arch = spawnSync(process.execPath, [join(here, "frontend-architecture.mjs")], {
  cwd: root,
  stdio: "inherit",
});
if (arch.error) throw arch.error;
if (arch.status !== 0) process.exit(arch.status ?? 1);

console.log("==> Frontend boundary check completed");
