#!/usr/bin/env node
// Cross-platform dispatcher for repository check scripts.
// Windows runs the PowerShell twin (pwsh, falling back to Windows PowerShell);
// macOS/Linux run the bash twin, so callers never hardcode a shell.
import { spawnSync } from "node:child_process";
import { copyFileSync, mkdirSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const repoRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");

export const COMMANDS = {
  gate: {
    ps1: ["scripts/checks/gate.ps1"],
    sh: ["scripts/checks/gate.sh"],
  },
  "check:gate": {
    ps1: ["scripts/checks/gate.ps1", "-All"],
    sh: ["scripts/checks/gate.sh", "--all"],
  },
  "check:fast": {
    ps1: ["scripts/checks/fast.ps1"],
    sh: ["scripts/checks/fast.sh"],
  },
  "check:tests": {
    ps1: ["scripts/checks/check.ps1", "-TestsOnly"],
    sh: ["scripts/checks/check.sh", "--tests-only"],
  },
  lint: {
    ps1: ["scripts/checks/lint.ps1"],
    sh: ["scripts/checks/lint.sh"],
  },
};

const NODE_COMMANDS = {
  "ensure-dir": (args) => {
    if (!args[0]) {
      console.error("ensure-dir requires a directory path");
      return 2;
    }
    mkdirSync(path.resolve(repoRoot, args[0]), { recursive: true });
    return 0;
  },
  "go-test": () => {
    const list = spawnSync("go", ["list", "./..."], { cwd: repoRoot, encoding: "utf8" });
    if (list.error) {
      console.error(`Failed to start go: ${list.error.message}`);
      return 1;
    }
    if (list.status !== 0) {
      process.stderr.write(list.stderr ?? "");
      return list.status ?? 1;
    }
    const packages = list.stdout
      .split(/\r?\n/)
      .map((line) => line.trim())
      .filter((line) => line && !/\/node_modules(?:\/|$)/.test(line));
    if (packages.length === 0) {
      console.error("No Go packages found");
      return 1;
    }
    const result = spawnSync("go", ["test", ...packages], { cwd: repoRoot, stdio: "inherit" });
    if (result.error) {
      console.error(`Failed to start go: ${result.error.message}`);
      return 1;
    }
    return result.status ?? 1;
  },
  pgo: () => {
    mkdirSync(path.join(repoRoot, "build"), { recursive: true });
    const result = spawnSync("go", ["run", "./apps/desktop"], {
      cwd: repoRoot,
      env: { ...process.env, CFST_CPU_PROFILE: "build/cpu.pprof" },
      stdio: "inherit",
    });
    if (result.error) {
      console.error(`Failed to start go: ${result.error.message}`);
      return 1;
    }
    if (result.status !== 0) {
      return result.status ?? 1;
    }
    copyFileSync(path.join(repoRoot, "build", "cpu.pprof"), path.join(repoRoot, "default.pgo"));
    console.log("default.pgo 已生成；提交它就是启用 PGO，删除它即回退。");
    return 0;
  },
};

function runScript(command, extraArgs) {
  const spec = COMMANDS[command];
  if (process.platform === "win32") {
    for (const shell of ["pwsh", "powershell.exe"]) {
      const result = spawnSync(shell, ["-NoProfile", "-File", ...spec.ps1, ...extraArgs], {
        cwd: repoRoot,
        stdio: "inherit",
      });
      if (!result.error) {
        return result.status ?? 1;
      }
      if (result.error.code !== "ENOENT") {
        console.error(result.error.message);
        return 1;
      }
    }
    console.error("PowerShell is required on Windows; install PowerShell 7 (pwsh).");
    return 1;
  }
  const result = spawnSync("bash", [...spec.sh, ...extraArgs], { cwd: repoRoot, stdio: "inherit" });
  if (result.error) {
    console.error(`Failed to start bash: ${result.error.message}`);
    return 1;
  }
  return result.status ?? 1;
}

export function main(argv) {
  const [command, ...extraArgs] = argv;
  if (!command || command === "-h" || command === "--help") {
    console.log(`usage: node scripts/run-script.mjs <command> [args...]\ncommands: ${Object.keys(COMMANDS).join(", ")}, ${Object.keys(NODE_COMMANDS).join(", ")}`);
    return command ? 0 : 2;
  }
  if (Object.hasOwn(COMMANDS, command)) {
    return runScript(command, extraArgs);
  }
  if (Object.hasOwn(NODE_COMMANDS, command)) {
    try {
      return NODE_COMMANDS[command](extraArgs);
    } catch (error) {
      console.error(error instanceof Error ? error.message : String(error));
      return 1;
    }
  }
  console.error(`Unknown command: ${command}`);
  return 2;
}

const isDirectRun = process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url);
if (isDirectRun) {
  process.exitCode = main(process.argv.slice(2));
}
