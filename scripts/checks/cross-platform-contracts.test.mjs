import assert from "node:assert/strict";
import test from "node:test";
import {
  checkLimitConsistency,
  checkMobileImportPaths,
  checkTaskResultsDocConsistency,
  extractLimitSnapshot,
} from "./cross-platform-contracts.mjs";

const BASE_FILES = {
  archiveGo: "const (\n\tMaxConfigArchiveBytes = 32 * 1024 * 1024\n\tMaxConfigArchiveJSONBytes = 32 * 1024 * 1024\n)",
  contractsGo: "const (\n\tMaxSourceContentBytes = 32 * 1024 * 1024\n)",
  defaultsTs:
    "export const MAX_CONFIG_ARCHIVE_BYTES = 32 * 1024 * 1024;\nexport const MAX_CONFIG_JSON_BYTES = 32 * 1024 * 1024;\nexport const MAX_SOURCE_CONTENT_BYTES = 32 * 1024 * 1024;",
  androidFilesKt:
    'internal const val MAX_CONFIG_ARCHIVE_BYTES = 32L * BYTES_PER_MIB\ninternal const val MAX_CONFIG_JSON_BYTES = 32L * BYTES_PER_MIB\nval dir = File(AndroidStorageState.defaultRuntimeDir(context), "imports")',
  iosPluginSwift:
    'private static let maxConfigArchiveBytes = 32 * 1024 * 1024\nprivate static let maxConfigJSONBytes = 32 * 1024 * 1024\nlet importsDir = defaultRuntimeDirectory().appendingPathComponent("imports", isDirectory: true)',
};

test("extractLimitSnapshot and checkLimitConsistency accept aligned limits", () => {
  const extracted = extractLimitSnapshot(BASE_FILES);
  assert.deepEqual(extracted.errors, []);
  assert.deepEqual(checkLimitConsistency(extracted.values), []);
});

test("checkLimitConsistency rejects cross-platform JSON limit drift", () => {
  const extracted = extractLimitSnapshot({
    ...BASE_FILES,
    androidFilesKt: BASE_FILES.androidFilesKt.replace("MAX_CONFIG_JSON_BYTES = 32L", "MAX_CONFIG_JSON_BYTES = 8L"),
  });
  assert.deepEqual(extracted.errors, []);
  const errors = checkLimitConsistency(extracted.values);
  assert.equal(errors.length, 1);
  assert.match(errors[0], /config JSON limit mismatch/);
});

test("checkMobileImportPaths catches Android filesDir regression", () => {
  const errors = checkMobileImportPaths(
    'val dir = File(context.filesDir, "imports")',
    BASE_FILES.iosPluginSwift,
  );
  assert.equal(errors.length, 2);
});

test("checkTaskResultsDocConsistency rejects stale 32 MiB wording", () => {
  assert.equal(checkTaskResultsDocConsistency({ "doc.md": "结果 JSON 超过 32MiB 会失败。" }).length, 1);
  assert.equal(checkTaskResultsDocConsistency({ "doc.md": "结果 JSON 超过 16MiB 会失败。" }).length, 0);
});
