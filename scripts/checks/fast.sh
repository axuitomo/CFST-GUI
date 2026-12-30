#!/usr/bin/env bash
set -euo pipefail

# 秒级报错闭环（fast.ps1 的 bash 孪生版）。
# 前端三件套直调 node 二进制并行执行；Go 侧 -short。全量门禁仍用 check.sh / CI。

# shellcheck source=scripts/lib/common.sh
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/../lib/common.sh"
cfst_require_bash4

cfst_require_cmd go
cfst_require_cmd node
cfst_require_cmd git

base=""
gate_only=0
tests_only=0
while (($# > 0)); do
  case "$1" in
    --base) base="${2:-}"; shift ;;
    --gate-only) gate_only=1 ;;
    --tests-only) tests_only=1 ;;
    -h|--help) printf 'usage: scripts/checks/fast.sh [--base <ref>] [--gate-only] [--tests-only]\n'; exit 0 ;;
    *) printf 'unknown option: %s\n' "$1" >&2; exit 2 ;;
  esac
  shift
done

if ((gate_only && tests_only)); then
  printf '--gate-only and --tests-only are mutually exclusive\n' >&2
  exit 2
fi
run_gate=$((1 - tests_only))
run_tests=$((1 - gate_only))

declare -A timings=()
failures=()
total_start=$(date +%s%N)
tmpdir="$(mktemp -d)"
trap 'rm -rf "$tmpdir"' EXIT

now_ms() { echo $(( ($(date +%s%N) - $1) / 1000000 )); }

record() { timings["$1"]=$(now_ms "$2"); }

fail() {
  failures+=("$1")
  printf '\n[fast] FAILED: %s\n' "$1" >&2
  if [[ -n "${2:-}" ]]; then printf '%s\n' "$2" >&2; fi
}

run_go() {
  local name="$1"; shift
  local start; start=$(date +%s%N)
  local out code=0
  out="$(cd "$ROOT_DIR" && go "$@" 2>&1)" || code=$?
  record "$name" "$start"
  if ((code != 0)); then fail "$name" "$out"
  elif [[ "$out" == *"no tests to run"* ]]; then fail "$name" "boundary gate ran nothing: $out"
  else printf '[fast] %s ok (%sms)\n' "$name" "${timings[$name]}"
  fi
}

frontend_pids=()
frontend_names=()
frontend_start=0
boundary_pid=""
boundary_start=0

start_frontend() {
  if [[ ! -d "$FRONTEND_DIR/node_modules/@vue/content-mapper" ]]; then
    printf 'packages/frontend/node_modules missing: run pnpm install --frozen-lockfile from repo root first\n' >&2
    exit 1
  fi
  frontend_start=$(date +%s%N)
  if ((run_gate)); then
    (cd "$FRONTEND_DIR" && node node_modules/oxlint/bin/oxlint --deny-warnings src vite.config.ts capacitor.config.ts vitest.config.ts vitest.browser.config.ts >"$tmpdir/oxlint.out" 2>&1) &
    frontend_pids+=($!); frontend_names+=("oxlint")
    (cd "$FRONTEND_DIR" && node node_modules/typescript/bin/tsc --runExternalCode --noEmit >"$tmpdir/tsc.out" 2>&1) &
    frontend_pids+=($!); frontend_names+=("tsc")
  fi
  if ((run_tests)); then
    local config_changed=0
    local related=()
    local f
    for f in "${frontend_changed_files[@]}"; do
      case "$f" in
        package.json|tsconfig*.json|vitest.config.ts|vite.config.ts) config_changed=1 ;;
      esac
      if [[ "$f" =~ ^src/.*\.(ts|js|vue|css)$ && "$f" != *.browser.test.ts ]]; then
        related+=("$f")
      fi
    done
    if ((${#frontend_changed_files[@]} > 0 && config_changed == 0 && ${#related[@]} <= 24)); then
      if ((${#related[@]} > 0)); then
        (cd "$FRONTEND_DIR" && node node_modules/vitest/vitest.mjs related "${related[@]}" --run >"$tmpdir/vitest.out" 2>&1) &
        frontend_pids+=($!); frontend_names+=("vitest")
      fi
    else
      (cd "$FRONTEND_DIR" && node node_modules/vitest/vitest.mjs run >"$tmpdir/vitest.out" 2>&1) &
      frontend_pids+=($!); frontend_names+=("vitest")
    fi
  fi
}

complete_frontend() {
  local i
  for i in "${!frontend_pids[@]}"; do
    local code=0
    wait "${frontend_pids[$i]}" || code=$?
    if ((code != 0)); then fail "${frontend_names[$i]}" "$(cat "$tmpdir/${frontend_names[$i]}.out")"
    else printf '[fast] %s ok\n' "${frontend_names[$i]}"
    fi
  done
  if ((${#frontend_pids[@]} > 0)); then
    record "frontend(parallel)" "$frontend_start"
  fi

  if ((run_gate)); then
    local start; start=$(date +%s%N)
    local code=0
    (cd "$ROOT_DIR" && node scripts/checks/vapor-mode.mjs) || code=$?
    ((code == 0)) || fail "vapor-mode" "see output above"
    code=0
    (cd "$ROOT_DIR" && node scripts/checks/ui-consistency.mjs) || code=$?
    ((code == 0)) || fail "ui-consistency" "see output above"
    code=0
    bash "$ROOT_DIR/scripts/checks/frontend-boundary.sh" || code=$?
    ((code == 0)) || fail "frontend-boundary" "see output above"
    record "vapor+boundary" "$start"
  fi
}

start_boundary() {
  boundary_start=$(date +%s%N)
  (cd "$ROOT_DIR" && go test ./internal/kernel/appcore/ -count=1 -run \
    'TestSharedCorePackagesDoNotTransitivelyImportPlatform|TestSharedInternalPackagesDoNotImportPlatformAdapters|TestPlatformInvokeDoesNotReimplementSharedCommands' \
    >"$tmpdir/boundary.out" 2>&1) &
  boundary_pid=$!
}

complete_boundary() {
  local code=0
  wait "$boundary_pid" || code=$?
  record "appcore-boundary(parallel)" "$boundary_start"
  local out; out="$(cat "$tmpdir/boundary.out")"
  if ((code != 0)); then fail "appcore-boundary" "$out"
  elif [[ "$out" == *"no tests to run"* ]]; then fail "appcore-boundary" "boundary gate ran nothing: $out"
  else printf '[fast] appcore-boundary ok\n'
  fi
}

# ---- 变更集 ----
changed_files=()
if [[ -n "$base" ]]; then
  mapfile -t -O "${#changed_files[@]}" changed_files < <(git -C "$ROOT_DIR" diff --name-only --diff-filter=ACMR "$base"...HEAD)
fi
mapfile -t -O "${#changed_files[@]}" changed_files < <(
  {
    git -C "$ROOT_DIR" diff --name-only --diff-filter=ACMR HEAD
    git -C "$ROOT_DIR" ls-files --others --exclude-standard
  } | sort -u
)
mapfile -t changed_files < <(printf '%s\n' "${changed_files[@]}" | sort -u | sed '/^$/d')

has_go=0 has_frontend=0 has_scripts=0
go_all=0
frontend_changed_files=()
frontend_format_files=()
for f in "${changed_files[@]}"; do
  case "$f" in
    go.mod|go.sum) has_go=1; go_all=1 ;;
    *.go) has_go=1 ;;
    packages/frontend/*)
      has_frontend=1
      rel_fe="${f#packages/frontend/}"
      frontend_changed_files+=("$rel_fe")
      if [[ "$rel_fe" =~ ^(src/.*|[^/]+\.(ts|json))$ && "$rel_fe" =~ \.(ts|vue|css|json)$ ]]; then
        frontend_format_files+=("$rel_fe")
      fi
      ;;
    scripts/*.sh|.githooks/pre-commit) has_scripts=1 ;;
  esac
done

if ((${#changed_files[@]} == 0)); then
  cfst_log "No changed files: minimal full sweep"
  start_frontend
  if ((run_tests)); then
    mapfile -t go_packages < <(cfst_go_packages)
    run_go "go-test-short(all)" test -short -count=1 "${go_packages[@]}"
  elif ((run_gate)); then
    start_boundary
    complete_boundary
  fi
  complete_frontend
else
  printf '[fast] changed files: %s\n' "${#changed_files[@]}"
  # 前端三件套先启动（非阻塞），与 Go 阶段完全并行。
  ((has_frontend)) && start_frontend
  if ((has_go)); then
    pkgs=()
    if ((go_all)); then
      mapfile -t pkgs < <(cfst_go_packages)
    else
      # 直接按目录映射包路径（省去 go list 全量扫描）；testdata 不是包，跳过。
      while IFS= read -r d; do
        [[ -z "$d" ]] && d="."
        [[ "/$d/" == */testdata/* ]] && continue
        if [[ "$d" == "." ]]; then pkgs+=("."); else pkgs+=("./$d"); fi
      done < <(printf '%s\n' "${changed_files[@]}" | while IFS= read -r f; do
        [[ "$f" == *.go ]] || continue
        d="${f%/*}"
        if [[ "$d" == "$f" ]]; then d="."; fi
        printf '%s\n' "$d"
      done | sort -u)
      if ((${#pkgs[@]} > 0)); then
        # 排除仅含 build tag（如 tools.go、非当前 OS 文件）的目录，避免 go test [setup failed]
        listed_raw=""
        if listed_raw="$(cd "$ROOT_DIR" && go list -e -f '{{.ImportPath}}|{{if .Error}}{{.Error.Err}}{{end}}' "${pkgs[@]}" 2>/dev/null)"; then
          mapfile -t listed <<< "$listed_raw"
          if ((${#listed[@]} == ${#pkgs[@]})); then
            filtered=()
            for entry in "${listed[@]}"; do
              imp="${entry%%|*}"
              err="${entry#*|}"
              [[ "$err" == *"build constraints exclude all Go files"* ]] && continue
              filtered+=("$imp")
            done
            pkgs=("${filtered[@]}")
          fi
        fi
      fi
      if ((${#pkgs[@]} == 0)); then cfst_warn "changed Go files map to no testable package; skipping go test"; fi
    fi
    if ((${#pkgs[@]} > 0)); then
      if ((run_gate)); then
        appcore_hit=0
        for p in "${pkgs[@]}"; do [[ "$p" == *internal/kernel/appcore* ]] && appcore_hit=1; done
        ((appcore_hit == 0)) && start_boundary
      fi
      if ((run_tests)); then
        run_go "go-test-short" test -short -count=1 "${pkgs[@]}"
      elif ((run_gate)); then
        run_go "go-vet" vet "${pkgs[@]}"
      fi
      [[ -n "$boundary_pid" ]] && complete_boundary
    fi
  fi
  ((has_frontend)) && complete_frontend
  if ((run_gate && has_scripts)); then
    start=$(date +%s%N)
    # 有 shellcheck 就跑它：bash -n 只看语法，SC2221/SC2222 这类规则正是发布门禁红过的原因。
    # 本机版本低于 CI 时仍会漏报，scripts/checks/doctor.sh 会按最低版本提示升级。
    if command -v shellcheck >/dev/null 2>&1; then
      lint_name="shellcheck"
      lint_cmd=(shellcheck -x)
    else
      lint_name="bash -n"
      lint_cmd=(bash -n)
    fi
    for s in "${changed_files[@]}"; do
      [[ "$s" == scripts/*.sh ]] || continue
      lint_out="$(cd "$ROOT_DIR" && "${lint_cmd[@]}" "$s" 2>&1)" || fail "$lint_name $s" "$lint_out"
    done
    record "$lint_name" "$start"
  fi
fi

if ((run_gate)); then
  # ---- no-string-code 守卫（词法级全仓扫描） ----
  guard_start=$(date +%s%N)
  guard_code=0
  (cd "$ROOT_DIR" && node scripts/checks/no-string-code.mjs) || guard_code=$?
  ((guard_code == 0)) || fail "no-string-code" "see output above"
  record "no-string-code" "$guard_start"

  # ---- DNS 平台 kind 一致性守卫（Go 常量 / 前端联合类型 / registry 三处必须一致） ----
  kinds_start=$(date +%s%N)
  kinds_code=0
  (cd "$ROOT_DIR" && node scripts/checks/dns-provider-kinds.mjs) || kinds_code=$?
  ((kinds_code == 0)) || fail "dns-provider-kinds" "see output above"
  record "dns-provider-kinds" "$kinds_start"

  # ---- 跨端契约守卫（体积上限 / 移动端 imports 目录 / 紧凑 JSON / 文档一致性） ----
  contracts_start=$(date +%s%N)
  contracts_code=0
  (cd "$ROOT_DIR" && node scripts/checks/cross-platform-contracts.mjs) || contracts_code=$?
  ((contracts_code == 0)) || fail "cross-platform-contracts" "see output above"
  record "cross-platform-contracts" "$contracts_start"
fi

# ---- 仅检查本次改动的前端格式（不阻塞 Go/Android 等无关改动；全量格式由 format-check 负责） ----
if ((gate_only == 0 && tests_only == 0 && ${#frontend_format_files[@]} > 0)); then
  fmt_start=$(date +%s%N)
  fmt_code=0
  (cd "$FRONTEND_DIR" && node node_modules/oxfmt/bin/oxfmt --check "${frontend_format_files[@]}") || fmt_code=$?
  ((fmt_code == 0)) || fail "format" "see output above"
  record "format(changed)" "$fmt_start"
fi


# ---- 汇总 ----
printf '\n==> fast check timings\n'
for k in "${!timings[@]}"; do printf '%-34s %6sms\n' "$k" "${timings[$k]}"; done
printf '%-34s %6sms\n' "TOTAL" "$(now_ms "$total_start")"
if ((${#failures[@]} > 0)); then
  printf '\n[fast] FAILED steps: %s\n' "${failures[*]}" >&2
  exit 1
fi
printf '[fast] all checks passed\n'