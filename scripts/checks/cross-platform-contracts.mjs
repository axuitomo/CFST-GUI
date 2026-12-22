#!/usr/bin/env node
// Cross-platform contract gate:
// 1. Archive/JSON/source byte limits stay identical across Go, Frontend, Android, and iOS.
// 2. Android and iOS import source files inside the runtime root so storage.health/storage.cleanup see them.
// 3. Production Go code stays on compact JSON (no MarshalIndent regressions).
// 4. Active docs do not regress to the stale 32 MiB task.results limit (current limit: 16 MiB).
import { readdirSync, readFileSync, statSync } from "node:fs";
import { dirname, join, relative } from "node:path";
import { fileURLToPath } from "node:url";

const ROOT_DIR = join(dirname(fileURLToPath(import.meta.url)), "..", "..");

const SOURCES = {
  archiveGo: "internal/kernel/domain/archivecore/archive.go",
  contractsGo: "internal/kernel/appcore/contracts/contracts.go",
  defaultsTs: "packages/frontend/src/lib/bridge/config/defaults.ts",
  androidFilesKt: "apps/android/app/src/main/java/io/github/axuitomo/cfstgui/AndroidPrivateFiles.kt",
  iosPluginSwift: "apps/ios/App/App/CfstPlugin.swift",
  androidDoc: "docs/mobile/android-mobile.md",
  guideConfigDoc: "docs/guide/configuration.md",
  refConfigDoc: "docs/reference/configuration-and-data.md",
};

function read(relativePath) {
  return readFileSync(join(ROOT_DIR, relativePath), "utf8");
}

/** Parse "<name> = <N> * 1024 * 1024" or "<N>L * BYTES_PER_MIB" as MiB integer. */
export function parseMiBConstant(source, pattern, label) {
  const match = pattern.exec(source);
  if (!match) {
    return { ok: false, error: `missing constant ${label}` };
  }
  const value = Number.parseInt(match[1], 10);
  if (!Number.isFinite(value) || value <= 0) {
    return { ok: false, error: `invalid MiB value for ${label}: ${match[1]}` };
  }
  return { ok: true, value };
}

export function extractLimitSnapshot(files) {
  const parsed = {
    goArchiveMiB: parseMiBConstant(files.archiveGo, /MaxConfigArchiveBytes\s*=\s*(\d+)\s*\*\s*1024\s*\*\s*1024/, "archivecore.MaxConfigArchiveBytes"),
    goJSONMiB: parseMiBConstant(files.archiveGo, /MaxConfigArchiveJSONBytes\s*=\s*(\d+)\s*\*\s*1024\s*\*\s*1024/, "archivecore.MaxConfigArchiveJSONBytes"),
    goSourceMiB: parseMiBConstant(files.contractsGo, /MaxSourceContentBytes\s*=\s*(\d+)\s*\*\s*1024\s*\*\s*1024/, "contracts.MaxSourceContentBytes"),
    tsArchiveMiB: parseMiBConstant(files.defaultsTs, /MAX_CONFIG_ARCHIVE_BYTES\s*=\s*(\d+)\s*\*\s*1024\s*\*\s*1024/, "defaults.MAX_CONFIG_ARCHIVE_BYTES"),
    tsJSONMiB: parseMiBConstant(files.defaultsTs, /MAX_CONFIG_JSON_BYTES\s*=\s*(\d+)\s*\*\s*1024\s*\*\s*1024/, "defaults.MAX_CONFIG_JSON_BYTES"),
    tsSourceMiB: parseMiBConstant(files.defaultsTs, /MAX_SOURCE_CONTENT_BYTES\s*=\s*(\d+)\s*\*\s*1024\s*\*\s*1024/, "defaults.MAX_SOURCE_CONTENT_BYTES"),
    androidArchiveMiB: parseMiBConstant(files.androidFilesKt, /MAX_CONFIG_ARCHIVE_BYTES\s*=\s*(\d+)L?\s*\*\s*(?:BYTES_PER_MIB|1024L?\s*\*\s*1024L?)/, "AndroidPrivateFiles.MAX_CONFIG_ARCHIVE_BYTES"),
    androidJSONMiB: parseMiBConstant(files.androidFilesKt, /MAX_CONFIG_JSON_BYTES\s*=\s*(\d+)L?\s*\*\s*(?:BYTES_PER_MIB|1024L?\s*\*\s*1024L?)/, "AndroidPrivateFiles.MAX_CONFIG_JSON_BYTES"),
    iosArchiveMiB: parseMiBConstant(files.iosPluginSwift, /maxConfigArchiveBytes\s*=\s*(\d+)\s*\*\s*1024\s*\*\s*1024/, "CfstPlugin.maxConfigArchiveBytes"),
    iosJSONMiB: parseMiBConstant(files.iosPluginSwift, /maxConfigJSONBytes\s*=\s*(\d+)\s*\*\s*1024\s*\*\s*1024/, "CfstPlugin.maxConfigJSONBytes"),
  };
  const errors = [];
  const values = {};
  for (const [key, result] of Object.entries(parsed)) {
    if (!result.ok) {
      errors.push(result.error);
    } else {
      values[key] = result.value;
    }
  }
  return { errors, values };
}

export function checkLimitConsistency(values) {
  const errors = [];
  const checkGroup = (label, entries) => {
    const first = entries[0];
    for (const [name, value] of entries.slice(1)) {
      if (value !== first[1]) {
        errors.push(`${label} mismatch: ${first[0]}=${first[1]} MiB vs ${name}=${value} MiB`);
      }
    }
  };
  checkGroup("config archive limit", [
    ["Go", values.goArchiveMiB],
    ["Frontend", values.tsArchiveMiB],
    ["Android", values.androidArchiveMiB],
    ["iOS", values.iosArchiveMiB],
  ]);
  checkGroup("config JSON limit", [
    ["Go", values.goJSONMiB],
    ["Frontend", values.tsJSONMiB],
    ["Android", values.androidJSONMiB],
    ["iOS", values.iosJSONMiB],
  ]);
  checkGroup("source content limit", [
    ["Go", values.goSourceMiB],
    ["Frontend", values.tsSourceMiB],
  ]);
  return errors;
}

export function checkMobileImportPaths(androidFilesKt, iosPluginSwift) {
  const errors = [];
  if (androidFilesKt.includes('File(context.filesDir, "imports")')) {
    errors.push("AndroidPrivateFiles.kt must not write imports under context.filesDir; use AndroidStorageState.defaultRuntimeDir(context)");
  }
  if (!androidFilesKt.includes('File(AndroidStorageState.defaultRuntimeDir(context), "imports")')) {
    errors.push("AndroidPrivateFiles.kt must store SAF imports inside AndroidStorageState.defaultRuntimeDir(context)/imports");
  }
  if (!iosPluginSwift.includes('defaultRuntimeDirectory().appendingPathComponent("imports"')) {
    errors.push("CfstPlugin.swift must store imports inside defaultRuntimeDirectory()/imports");
  }
  return errors;
}

export function checkTaskResultsDocConsistency(docs) {
  const errors = [];
  for (const [name, content] of Object.entries(docs)) {
    if (/结果\s*JSON\s*超过\s*32\s*MiB/.test(content)) {
      errors.push(`${name} still mentions stale 32 MiB task.results limit (expected 16 MiB)`);
    }
  }
  return errors;
}

function findMarshalIndentInGo(rootDir) {
  const hits = [];
  const walk = (dir) => {
    for (const entry of readdirSync(dir)) {
      const full = join(dir, entry);
      const st = statSync(full);
      if (st.isDirectory()) {
        if (entry === "node_modules" || entry === ".git" || entry === "dist" || entry === "build") {
          continue;
        }
        walk(full);
        continue;
      }
      if (!entry.endsWith(".go") || entry.endsWith("_test.go")) {
        continue;
      }
      const text = readFileSync(full, "utf8");
      if (text.includes("json.MarshalIndent(")) {
        hits.push(relative(rootDir, full).replaceAll("\\", "/"));
      }
    }
  };
  for (const sub of ["internal", "apps"]) {
    walk(join(rootDir, sub));
  }
  return hits;
}

function main() {
  const files = {
    archiveGo: read(SOURCES.archiveGo),
    contractsGo: read(SOURCES.contractsGo),
    defaultsTs: read(SOURCES.defaultsTs),
    androidFilesKt: read(SOURCES.androidFilesKt),
    iosPluginSwift: read(SOURCES.iosPluginSwift),
  };
  const docs = {
    [SOURCES.androidDoc]: read(SOURCES.androidDoc),
    [SOURCES.guideConfigDoc]: read(SOURCES.guideConfigDoc),
    [SOURCES.refConfigDoc]: read(SOURCES.refConfigDoc),
  };

  const errors = [];
  const extracted = extractLimitSnapshot(files);
  errors.push(...extracted.errors);
  if (extracted.errors.length === 0) {
    errors.push(...checkLimitConsistency(extracted.values));
  }
  errors.push(...checkMobileImportPaths(files.androidFilesKt, files.iosPluginSwift));
  errors.push(...checkTaskResultsDocConsistency(docs));
  for (const file of findMarshalIndentInGo(ROOT_DIR)) {
    errors.push(`compact JSON regression: json.MarshalIndent( found in ${file}`);
  }

  if (errors.length > 0) {
    console.error("cross-platform-contracts failed:");
    for (const err of errors) {
      console.error(`  - ${err}`);
    }
    return 1;
  }
  const { goArchiveMiB, goJSONMiB, goSourceMiB } = extracted.values;
  console.log(`cross-platform-contracts ok: archive=${goArchiveMiB}MiB json=${goJSONMiB}MiB source=${goSourceMiB}MiB, mobile imports aligned, compact JSON clean`);
  return 0;
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  process.exit(main());
}
