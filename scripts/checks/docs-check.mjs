#!/usr/bin/env node
// Cross-platform documentation integrity check (links + referenced scripts).
// Run directly via `node scripts/checks/docs-check.mjs` on Windows/macOS/Linux.
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..", "..");
const markdownFiles = [];

function addIfExists(relPath) {
  const full = path.join(root, relPath);
  if (fs.existsSync(full) && fs.statSync(full).isFile()) {
    markdownFiles.push(full);
  }
}

function walk(dir) {
  if (!fs.existsSync(dir)) return;
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    const full = path.join(dir, entry.name);
    if (entry.isDirectory()) walk(full);
    else if (entry.isFile() && /\.(md|MD)$/.test(entry.name)) markdownFiles.push(full);
  }
}

for (const rel of [
  "README.md",
  "README.en.md",
  "AGENTS.MD",
  "apps/probe-worker/README.md",
  "devtools/README.md",
  "scripts/build/templates/webui-bundle/README.md",
]) {
  addIfExists(rel);
}
walk(path.join(root, "docs"));

const historicalRelPrefixes = ["docs/release-notes/"];
const historicalExact = new Set(["CHANGELOG.md"]);

let failures = 0;

function fail(file, line, message) {
  const rel = path.relative(root, file).replaceAll("\\", "/");
  console.error(`${rel}:${line}: ${message}`);
  failures++;
}

for (const file of markdownFiles) {
  const rel = path.relative(root, file).replaceAll("\\", "/");
  const isHistorical =
    historicalExact.has(rel) || historicalRelPrefixes.some((prefix) => rel.startsWith(prefix));
  const text = fs.readFileSync(file, "utf8");
  const lines = text.split(/\r?\n/);

  lines.forEach((lineText, index) => {
    const line = index + 1;
    const linkRe = /\[[^\]]+\]\(([^)]+)\)/g;
    for (const match of lineText.matchAll(linkRe)) {
      const raw = match[1].trim();
      if (!raw || raw.startsWith("#")) continue;
      if (/^(https?:|mailto:|tel:)/i.test(raw)) continue;
      if (/^\$\{/.test(raw)) continue;

      const withoutFragment = raw.split("#")[0];
      if (!withoutFragment) continue;
      const decoded = decodeURIComponent(withoutFragment).replace(/:\d+(?::\d+)?$/, "");
      const target = path.isAbsolute(decoded) ? decoded : path.resolve(path.dirname(file), decoded);
      if (!fs.existsSync(target)) {
        fail(file, line, `broken local markdown link: ${raw}`);
      }
    }

    if (isHistorical) return;

    const scriptRe = /(?:^|[\s`("'])(?:\.\/)?(scripts\/[A-Za-z0-9_./-]+\.(?:sh|ps1|mjs))\b/g;
    for (const match of lineText.matchAll(scriptRe)) {
      const scriptPath = path.join(root, match[1]);
      if (!fs.existsSync(scriptPath)) {
        fail(file, line, `referenced script does not exist: ${match[1]}`);
      }
    }
  });
}

if (failures > 0) {
  console.error(`Documentation checks failed with ${failures} issue(s).`);
  process.exit(1);
}

console.log(`Documentation checks passed for ${markdownFiles.length} markdown file(s).`);
