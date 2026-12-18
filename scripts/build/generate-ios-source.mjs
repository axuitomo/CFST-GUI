// Copyright (C) 2026 axuitomo
// SPDX-License-Identifier: GPL-3.0-only

// 生成 AltStore / SideStore Source JSON，避免第三方源把 IPA 文件名误填为 bundleIdentifier。
import { mkdirSync, statSync, writeFileSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

export const IOS_BUNDLE_ID = "io.github.axuitomo.cfstgui";
export const IOS_SOURCE_IDENTIFIER = "io.github.axuitomo.cfstgui.source";
export const IOS_MIN_OS_VERSION = "16.0";
export const IOS_IPA_NAME = "cfst-gui-ios-arm64.ipa";
const REPO_URL = "https://github.com/axuitomo/CFST-GUI";
const ICON_URL =
  "https://raw.githubusercontent.com/axuitomo/CFST-GUI/master/apps/ios/App/App/Assets.xcassets/AppIcon.appiconset/AppIcon-512@2x.png";
const TINT_COLOR = "#2563EB";
const SUBTITLE = "Cloudflare CDN 优选 IP 测速工具";
const DESCRIPTION =
  "CFST-GUI 是覆盖 Windows / macOS / Linux WebUI / Android / iOS 的 Cloudflare CDN 优选 IP 测速工具。";

export function buildIosSource({ version, releaseTag, size, date }) {
  if (!version) {
    throw new Error("version is required");
  }
  if (!releaseTag) {
    throw new Error("releaseTag is required");
  }
  if (!Number.isInteger(size) || size <= 0) {
    throw new Error(`invalid IPA size: ${size}`);
  }
  const isoDate = date ?? new Date().toISOString();
  return {
    name: "CFST-GUI",
    identifier: IOS_SOURCE_IDENTIFIER,
    subtitle: SUBTITLE,
    description: DESCRIPTION,
    iconURL: ICON_URL,
    website: REPO_URL,
    tintColor: TINT_COLOR,
    featuredApps: [IOS_BUNDLE_ID],
    apps: [
      {
        name: "CFST-GUI",
        bundleIdentifier: IOS_BUNDLE_ID,
        developerName: "axuitomo",
        subtitle: SUBTITLE,
        localizedDescription: DESCRIPTION,
        iconURL: ICON_URL,
        tintColor: TINT_COLOR,
        category: "utilities",
        screenshots: [],
        versions: [
          {
            version,
            date: isoDate,
            localizedDescription: `CFST-GUI ${version}`,
            downloadURL: `${REPO_URL}/releases/download/v${releaseTag}/${IOS_IPA_NAME}`,
            size,
            minOSVersion: IOS_MIN_OS_VERSION,
          },
        ],
      },
    ],
    news: [],
  };
}

function parseArgs(argv) {
  const args = {};
  for (let i = 0; i < argv.length; i += 1) {
    const key = argv[i];
    if (!key.startsWith("--")) {
      throw new Error(`unexpected argument: ${key}`);
    }
    const value = argv[i + 1];
    if (value === undefined || value.startsWith("--")) {
      throw new Error(`missing value for ${key}`);
    }
    args[key.slice(2)] = value;
    i += 1;
  }
  return args;
}

function main() {
  const args = parseArgs(process.argv.slice(2));
  for (const required of ["version", "release-tag", "ipa", "out"]) {
    if (!args[required]) {
      throw new Error(`missing --${required}`);
    }
  }
  const size = statSync(args.ipa).size;
  const source = buildIosSource({
    version: args.version,
    releaseTag: args["release-tag"],
    size,
    date: args.date,
  });
  mkdirSync(path.dirname(args.out), { recursive: true });
  writeFileSync(args.out, `${JSON.stringify(source, null, 2)}\n`, "utf8");
  console.log(`Generated iOS source JSON: ${args.out}`);
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  main();
}
