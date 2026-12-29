#!/usr/bin/env node
// Unified UI consistency ratchet guard.
//
// Prevents UI drift back into competing stylesheets, dark-mode `!important`
// overrides, raw Tailwind palette classes, hardcoded hex colors, and legacy
// console/probe control dialects:
//   - Strict files (new `Ui*.vue` primitives, already-migrated views/modules,
//     and any brand-new `.vue`/`.css` file not in the baseline) must stay at 0.
//   - Legacy unmigrated files carry a per-file ceiling in
//     `scripts/checks/ui-consistency-baseline.json` that may only decrease.
//
// Run `node scripts/checks/ui-consistency.mjs --update-baseline` after a
// migration reduces violations to lock in the lower ceiling.

import { existsSync, readFileSync, readdirSync, statSync, writeFileSync } from "node:fs";
import { dirname, join, relative, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const here = dirname(fileURLToPath(import.meta.url));
const root = resolve(here, "..", "..");
const srcDir = join(root, "packages", "frontend", "src");
const baselinePath = join(here, "ui-consistency-baseline.json");
const updateBaseline = process.argv.includes("--update-baseline");

const rel = (p) => relative(root, p).split("\\").join("/");
const lineAt = (content, index) => content.slice(0, Math.max(0, index)).split("\n").length;

// Files that are permanently strict (ceiling = 0, never allowed in baseline).
// All 58 frontend Vue/CSS files have been migrated; every file defaults to ceiling 0.
const STRICT_PATTERNS = [/^packages\/frontend\/src\/.*\.(?:vue|css)$/];
const UI_PRIMITIVE_FILES = /^packages\/frontend\/src\/components\/ui\/Ui(?:Button|Badge|Card|Chip|Input)\.vue$/;

const RAW_UI_CLASS_RULE = {
  id: "raw-ui-primitive-class",
  re: /(?<![a-z0-9-])(?:ui-button|ui-pill|ui-chip|ui-card|ui-input-unit)(?:-[a-z0-9]+)*/g,
  message: "Use `<UiButton>`, `<UiBadge>`, `<UiChip>`, `<UiCard>`, or `<UiInput>` instead of raw `.ui-*` classes.",
};

function isStrictFile(repoPath) {
  return STRICT_PATTERNS.some((re) => re.test(repoPath));
}

function shouldSkip(repoPath) {
  if (repoPath.includes("/animation-preview/")) return true;
  if (/\.(test|browser\.test|spec)\.(ts|js|mjs)$/.test(repoPath)) return true;
  return false;
}

function walk(dir, cb) {
  if (!existsSync(dir)) return;
  for (const name of readdirSync(dir)) {
    if (name === "node_modules" || name === "dist" || name.startsWith(".")) continue;
    const p = join(dir, name);
    if (statSync(p).isDirectory()) walk(p, cb);
    else cb(p);
  }
}

function stripCssComments(source) {
  return source.replace(/\/\*[\s\S]*?\*\//g, (block) => block.replace(/[^\n]/g, " "));
}

function stripHtmlComments(source) {
  return source.replace(/<!--[\s\S]*?-->/g, (block) => block.replace(/[^\n]/g, " "));
}

const CSS_RULES = [
  {
    id: "important-css",
    re: /!important\b/g,
    message: "Avoid `!important`; use semantic tokens or component layers instead.",
  },
  {
    id: "hardcoded-hex",
    re: /(?<!url\()#(?:[0-9a-fA-F]{8}|[0-9a-fA-F]{6}|[0-9a-fA-F]{4}|[0-9a-fA-F]{3})\b/g,
    message: "Avoid hardcoded hex colors; use semantic CSS variables from styles.css.",
  },
  {
    id: "legacy-console-style",
    re: /--console-|\bconsole-btn\b|\bconsole-seg-(?:group|btn)\b/g,
    message: "Legacy console dialect removed; use global tokens and UiButton / UiSegmented.",
  },
  {
    id: "legacy-probe-chip",
    re: /\bprobe-chip(?:-active)?\b|\bprobe-tags?(?:-input)?\b/g,
    message: "Use shared UiChip / `.ui-chip` and `.ui-tags` instead of `.probe-chip` / `.probe-tags`.",
  },
];

const VUE_RULES = [
  {
    id: "raw-palette-class",
    re: /\b(?:bg-white|border-white|bg-slate-\d+|text-slate-\d+|border-slate-\d+|divide-slate-\d+|bg-gray-\d+|text-gray-\d+|border-gray-\d+|bg-zinc-\d+|text-zinc-\d+|border-zinc-\d+|bg-neutral-\d+|text-neutral-\d+|border-neutral-\d+|bg-(?:amber|emerald|rose|sky|indigo)-(?:50|100)|border-(?:amber|emerald|rose|sky|indigo)-(?:100|200|400)|text-(?:amber|emerald|rose|sky|indigo|red)-(?:500|600|700|800|900))(?:\/\d+)?\b|(?:bg|text|border)-\[#[0-9a-fA-F]{3,8}\]/g,
    message: "Avoid raw Tailwind palette classes or arbitrary hex colors; use semantic tokens (bg-surface, text-ink, border-line, text-warning, bg-success-surface, etc.).",
  },
  {
    id: "legacy-console-style",
    re: /--console-|\bconsole-btn(?:-[a-z]+)?\b|\bconsole-seg-(?:group|btn)\b/g,
    message: "Legacy console dialect removed; use global tokens and UiButton / UiSegmented.",
  },
  {
    id: "legacy-probe-chip",
    re: /\bprobe-chip(?:-active)?\b|\bprobe-tags?(?:-input)?\b/g,
    message: "Use shared UiChip / `.ui-chip` and `.ui-tags` instead of `.probe-chip` / `.probe-tags`.",
  },
  {
    id: "static-inline-color",
    re: /(?<!:)style\s*=\s*"[^"]*\b(?:color|background|background-color|border-color)\s*:/g,
    message: "Avoid static inline color styles; use semantic token classes.",
  },
  {
    id: "radius-drift",
    re: /\b(?:rounded-2xl|rounded-xl)\b/g,
    message: "Use `rounded-card` (12px) or `rounded-control` (8px) instead of `rounded-xl` / `rounded-2xl`.",
  },
  {
    id: "arbitrary-css-var-class",
    re: /\[var\(--[a-z0-9-]+\)\]/g,
    message: "Use semantic Tailwind utilities (`bg-surface`, `text-ink`, `border-line`, `bg-input`, etc.) instead of `[var(--...)]`.",
  },
  {
    id: "hand-rolled-control",
    re: /\bbg-toggle-off\b|inline-flex[^"]*rounded-full border border-line bg-surface-muted p-1/g,
    message: "Use shared `<UiSwitch>` or `<UiSegmented>` instead of hand-rolled switches or pill-toggle groups.",
  },
];

function scanFile(absPath, repoPath) {
  const raw = readFileSync(absPath, "utf8");
  const isCss = repoPath.endsWith(".css");
  const isVue = repoPath.endsWith(".vue");
  const hits = [];

  if (isCss) {
    const clean = stripCssComments(raw);
    for (const rule of CSS_RULES) {
      for (const m of clean.matchAll(rule.re)) {
        hits.push({ line: lineAt(clean, m.index), rule: rule.id, match: m[0], message: rule.message });
      }
    }
    return hits;
  }

  if (isVue) {
    const clean = stripHtmlComments(raw);
    for (const rule of VUE_RULES) {
      for (const m of clean.matchAll(rule.re)) {
        hits.push({ line: lineAt(clean, m.index), rule: rule.id, match: m[0], message: rule.message });
      }
    }
    if (!UI_PRIMITIVE_FILES.test(repoPath)) {
      const templateStart = clean.search(/<template\b[^>]*>/i);
      const templateEnd = clean.lastIndexOf("</template>");
      if (templateStart >= 0 && templateEnd > templateStart) {
        const templateBody = clean.slice(templateStart, templateEnd);
        for (const m of templateBody.matchAll(RAW_UI_CLASS_RULE.re)) {
          if (m[0] === "ui-input-unit-label") continue;
          hits.push({
            line: lineAt(clean, templateStart + m.index),
            rule: RAW_UI_CLASS_RULE.id,
            match: m[0],
            message: RAW_UI_CLASS_RULE.message,
          });
        }
      }
    }
    for (const styleMatch of clean.matchAll(/<style\b[^>]*>([\s\S]*?)<\/style\b[^>]*>/gi)) {
      const styleOffset = styleMatch.index + styleMatch[0].indexOf(styleMatch[1]);
      const cleanStyle = stripCssComments(styleMatch[1]);
      for (const rule of CSS_RULES) {
        for (const m of cleanStyle.matchAll(rule.re)) {
          hits.push({ line: lineAt(clean, styleOffset + m.index), rule: rule.id, match: m[0], message: rule.message });
        }
      }
    }
  }

  return hits;
}

const files = [];
walk(srcDir, (abs) => {
  const repoPath = rel(abs);
  if (!/\.(vue|css)$/.test(repoPath) || shouldSkip(repoPath)) return;
  files.push({ abs, repoPath });
});
files.sort((a, b) => a.repoPath.localeCompare(b.repoPath));

const currentCounts = {};
const fileHits = new Map();
for (const entry of files) {
  const hits = scanFile(entry.abs, entry.repoPath);
  if (hits.length > 0) {
    currentCounts[entry.repoPath] = hits.length;
    fileHits.set(entry.repoPath, hits);
  }
}

if (updateBaseline) {
  const strictViolations = Object.entries(currentCounts).filter(([p]) => isStrictFile(p));
  if (strictViolations.length > 0) {
    console.error("Cannot update baseline while strict files still have violations:\n");
    for (const [p] of strictViolations) {
      for (const hit of fileHits.get(p) ?? []) {
        console.error(`  ${p}:${hit.line}: [${hit.rule}] ${hit.match} — ${hit.message}`);
      }
    }
    process.exit(1);
  }
  const sorted = Object.fromEntries(
    Object.entries(currentCounts).sort(([a], [b]) => a.localeCompare(b)),
  );
  writeFileSync(
    baselinePath,
    `${JSON.stringify({ comment: "Legacy UI consistency ceilings (ratchet: values may only decrease). Strict files are enforced at 0 in ui-consistency.mjs.", files: sorted }, null, 2)}\n`,
    "utf8",
  );
  console.log(`Updated UI consistency baseline: ${Object.keys(sorted).length} legacy file(s), ${Object.values(sorted).reduce((a, b) => a + b, 0)} total violation(s).`);
  process.exit(0);
}

let baseline = {};
if (existsSync(baselinePath)) {
  const parsed = JSON.parse(readFileSync(baselinePath, "utf8"));
  baseline = parsed.files ?? {};
}

const failures = [];
const tightened = [];

for (const entry of files) {
  const count = currentCounts[entry.repoPath] ?? 0;
  const strict = isStrictFile(entry.repoPath);
  const ceiling = strict ? 0 : (baseline[entry.repoPath] ?? 0);

  if (count > ceiling) {
    failures.push({ repoPath: entry.repoPath, count, ceiling, strict, hits: fileHits.get(entry.repoPath) ?? [] });
  } else if (!strict && entry.repoPath in baseline && count < ceiling) {
    tightened.push({ repoPath: entry.repoPath, from: ceiling, to: count });
  }
}

for (const stalePath of Object.keys(baseline)) {
  if (!files.some((f) => f.repoPath === stalePath)) {
    tightened.push({ repoPath: stalePath, from: baseline[stalePath], to: 0 });
  }
}

if (failures.length > 0) {
  console.error(`UI consistency check failed (${failures.length} file(s) over ceiling):\n`);
  for (const f of failures) {
    const label = f.strict ? "strict (ceiling 0)" : `ceiling ${f.ceiling}`;
    console.error(`  ${f.repoPath}: ${f.count} violation(s) [${label}]`);
    for (const hit of f.hits.slice(0, 12)) {
      console.error(`    L${hit.line} [${hit.rule}] ${hit.match} — ${hit.message}`);
    }
    if (f.hits.length > 12) {
      console.error(`    ... and ${f.hits.length - 12} more`);
    }
  }
  console.error("\nSee docs/dev/ui-design-system.md for semantic tokens, Ui* primitives, and migration rules.");
  process.exit(1);
}

const legacyTotal = Object.values(currentCounts).reduce((a, b) => a + b, 0);
console.log(`UI consistency check passed: ${files.length} file(s) scanned, strict files at 0, ${legacyTotal} legacy violation(s) within baseline.`);
if (tightened.length > 0) {
  console.log(`  Ratchet hint: ${tightened.length} file(s) improved below baseline. Run \`node scripts/checks/ui-consistency.mjs --update-baseline\` to lock in the lower ceiling.`);
}
