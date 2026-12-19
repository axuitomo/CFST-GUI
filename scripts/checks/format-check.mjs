#!/usr/bin/env node
// Cross-platform Go (gofmt) and frontend (oxfmt) whole-tree formatting check.

import { spawnSync } from "node:child_process";
import { existsSync, readdirSync, statSync } from "node:fs";
import { dirname, join, relative, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const here = dirname(fileURLToPath(import.meta.url));
const root = resolve(here, "..", "..");
const frontendDir = join(root, "packages", "frontend");

const EXCLUDED_DIRS = new Set([
  "node_modules",
  ".pnpm-store",
  ".codegraph",
  ".git",
  ".tmp",
  ".agents",
  "build",
]);

function walkGoFiles(dir, out) {
  if (!existsSync(dir)) return;
  for (const name of readdirSync(dir)) {
    const full = join(dir, name);
    const r = relative(root, full).split("\\").join("/");
    if (statSync(full).isDirectory()) {
      if (EXCLUDED_DIRS.has(name)) continue;
      if (r === "apps/android/.gradle" || r === "apps/android/app/build" || r === "apps/android/build") continue;
      walkGoFiles(full, out);
    } else if (name.endsWith(".go")) {
      out.push(full);
    }
  }
}

console.log("==> Checking Go formatting");
const goFiles = [];
walkGoFiles(root, goFiles);
if (goFiles.length > 0) {
  const gofmt = spawnSync("gofmt", ["-l", ...goFiles], { cwd: root, encoding: "utf8" });
  if (gofmt.error) throw gofmt.error;
  if (gofmt.status !== 0) {
    if (gofmt.stderr) process.stderr.write(gofmt.stderr);
    process.exit(gofmt.status ?? 1);
  }
  const unformatted = gofmt.stdout.trim();
  if (unformatted) {
    console.error(`Go files require gofmt:\n${unformatted}`);
    process.exit(1);
  }
}

const listed = spawnSync(
  "git",
  ["-C", root, "ls-files", "--cached", "--others", "--exclude-standard", "--", "packages/frontend"],
  { encoding: "utf8" },
);
if (listed.error) throw listed.error;
if (listed.status !== 0) {
  if (listed.stderr) process.stderr.write(listed.stderr);
  process.exit(listed.status ?? 1);
}

const frontendFiles = listed.stdout
  .split(/\r?\n/)
  .map((line) => line.trim())
  .filter(Boolean)
  .map((line) => line.replace(/^packages\/frontend\//, ""))
  .filter((file) => /\.(ts|vue|css|json)$/.test(file));

if (frontendFiles.length === 0) {
  console.log("==> No frontend files selected for oxfmt check");
} else {
  const oxfmtBin = join(frontendDir, "node_modules", "oxfmt", "bin", "oxfmt");
  if (!existsSync(oxfmtBin)) {
    console.error("packages/frontend/node_modules/oxfmt is missing: run pnpm install --frozen-lockfile first");
    process.exit(1);
  }
  console.log("==> Checking frontend formatting (whole tree)");
  const oxfmt = spawnSync(process.execPath, [oxfmtBin, "--check", ...frontendFiles], {
    cwd: frontendDir,
    stdio: "inherit",
  });
  if (oxfmt.error) throw oxfmt.error;
  if (oxfmt.status !== 0) process.exit(oxfmt.status ?? 1);
}

console.log("==> Formatting checks completed");
