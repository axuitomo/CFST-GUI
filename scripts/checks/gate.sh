#!/usr/bin/env bash
set -euo pipefail

# Minimal, deterministic invariant gate decoupled from tests, formatting, bundling, and external networks.

# shellcheck source=scripts/lib/common.sh
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/../lib/common.sh"
cfst_require_bash4

cfst_require_cmd go
cfst_require_cmd node
cfst_require_cmd git

base=""
run_all=0
while (($# > 0)); do
  case "$1" in
    --base) base="${2:-}"; shift ;;
    --all) run_all=1 ;;
    -h|--help) printf 'usage: scripts/checks/gate.sh [--base <ref>] [--all]\n'; exit 0 ;;
    *) printf 'unknown option: %s\n' "$1" >&2; exit 2 ;;
  esac
  shift
done

declare -A timings=()
failures=()
total_start=$(date +%s%N)
tmpdir="$(mktemp -d)"
trap 'rm -rf "$tmpdir"' EXIT

now_ms() { echo $(( ($(date +%s%N) - $1) / 1000000 )); }
record() { timings["$1"]=$(now_ms "$2"); }
fail() {
  failures+=("$1")
  printf '\n[gate] FAILED: %s\n' "$1" >&2
  if [[ -n "${2:-}" ]]; then printf '%s\n' "$2" >&2; fi
}

changed_files=()
if ((run_all == 0)); then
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
fi

full_scope=0
((run_all == 1 || ${#changed_files[@]} == 0)) && full_scope=1

has_go=0 go_all=0 has_frontend=0 has_dns_kind=0
script_files=()
if ((full_scope)); then
  has_go=1; go_all=1; has_frontend=1; has_dns_kind=1
  mapfile -t script_files < <(find "$ROOT_DIR/scripts" -type f -name '*.sh' | sort)
  [[ -f "$ROOT_DIR/.githooks/pre-commit" ]] && script_files+=("$ROOT_DIR/.githooks/pre-commit")
else
  for f in "${changed_files[@]}"; do
    case "$f" in
      go.mod|go.sum) has_go=1; go_all=1 ;;
      *.go) has_go=1 ;;
      packages/frontend/*) has_frontend=1 ;;
      scripts/*.sh|.githooks/pre-commit) script_files+=("$ROOT_DIR/$f") ;;
    esac
    if [[ "$f" =~ ^internal/kernel/(appcore|domain)/dns || "$f" =~ ^packages/frontend/src/lib/(dns|bridge) ]]; then
      has_dns_kind=1
    fi
  done
fi

pids=()
names=()
launch_bg() {
  local name="$1"; shift
  local dir="$1"; shift
  (cd "$dir" && "$@" >"$tmpdir/$name.out" 2>&1) &
  pids+=($!); names+=("$name")
}

bg_start=$(date +%s%N)
if ((has_frontend)); then
  [[ -d "$FRONTEND_DIR/node_modules/@vue/content-mapper" ]] || { printf 'packages/frontend/node_modules missing\n' >&2; exit 1; }
  launch_bg "oxlint" "$FRONTEND_DIR" node node_modules/oxlint/bin/oxlint --deny-warnings src vite.config.ts capacitor.config.ts vitest.config.ts vitest.browser.config.ts
  launch_bg "tsc" "$FRONTEND_DIR" node node_modules/typescript/bin/tsc --runExternalCode --noEmit
  launch_bg "vapor-mode" "$ROOT_DIR" node scripts/checks/vapor-mode.mjs
  launch_bg "ui-consistency" "$ROOT_DIR" node scripts/checks/ui-consistency.mjs
fi
if ((full_scope || has_frontend || has_go || ${#script_files[@]} > 0)); then
  launch_bg "no-string-code" "$ROOT_DIR" node scripts/checks/no-string-code.mjs
fi
if ((has_dns_kind)); then
  launch_bg "dns-provider-kinds" "$ROOT_DIR" node scripts/checks/dns-provider-kinds.mjs
fi
if ((full_scope || has_frontend || has_go || ${#script_files[@]} > 0)); then
  launch_bg "cross-platform-contracts" "$ROOT_DIR" node scripts/checks/cross-platform-contracts.mjs
fi

boundary_pid=""
if ((has_go)); then
  (cd "$ROOT_DIR" && go test ./internal/kernel/appcore/ -count=1 -run \
    'TestSharedCorePackagesDoNotTransitivelyImportPlatform|TestSharedInternalPackagesDoNotImportPlatformAdapters|TestPlatformInvokeDoesNotReimplementSharedCommands' \
    >"$tmpdir/appcore-boundary.out" 2>&1) &
  boundary_pid=$!

  vet_pkgs=()
  if ((go_all)); then
    mapfile -t vet_pkgs < <(cfst_go_packages)
  else
    while IFS= read -r d; do
      [[ -z "$d" ]] && d="."
      [[ "/$d/" == */testdata/* ]] && continue
      if [[ "$d" == "." ]]; then vet_pkgs+=("."); else vet_pkgs+=("./$d"); fi
    done < <(printf '%s\n' "${changed_files[@]}" | while IFS= read -r f; do
      [[ "$f" == *.go ]] || continue
      d="${f%/*}"
      if [[ "$d" == "$f" ]]; then d="."; fi
      printf '%s\n' "$d"
    done | sort -u)
    if ((${#vet_pkgs[@]} > 0)); then
      if listed_raw="$(cd "$ROOT_DIR" && go list -e -f '{{.ImportPath}}|{{if .Error}}{{.Error.Err}}{{end}}' "${vet_pkgs[@]}" 2>/dev/null)"; then
        mapfile -t listed <<< "$listed_raw"
        if ((${#listed[@]} == ${#vet_pkgs[@]})); then
          filtered=()
          for entry in "${listed[@]}"; do
            imp="${entry%%|*}"
            err="${entry#*|}"
            [[ "$err" == *"build constraints exclude all Go files"* ]] && continue
            filtered+=("$imp")
          done
          vet_pkgs=("${filtered[@]}")
        fi
      fi
    fi
  fi
  if ((${#vet_pkgs[@]} > 0)); then
    launch_bg "go-vet" "$ROOT_DIR" go vet "${vet_pkgs[@]}"
  fi
fi

for i in "${!pids[@]}"; do
  code=0
  wait "${pids[$i]}" || code=$?
  if ((code != 0)); then fail "${names[$i]}" "$(cat "$tmpdir/${names[$i]}.out")"
  else printf '[gate] %s ok\n' "${names[$i]}"
  fi
done
record "parallel-invariants" "$bg_start"

if [[ -n "$boundary_pid" ]]; then
  b_start=$(date +%s%N)
  code=0
  wait "$boundary_pid" || code=$?
  record "appcore-boundary" "$b_start"
  out="$(cat "$tmpdir/appcore-boundary.out")"
  if ((code != 0)); then fail "appcore-boundary" "$out"
  elif [[ "$out" == *"no tests to run"* ]]; then fail "appcore-boundary" "boundary gate ran nothing: $out"
  else printf '[gate] appcore-boundary ok\n'
  fi
fi

if ((has_frontend)); then
  fb_start=$(date +%s%N)
  fb_code=0
  bash "$ROOT_DIR/scripts/checks/frontend-boundary.sh" || fb_code=$?
  record "frontend-boundary" "$fb_start"
  ((fb_code == 0)) || fail "frontend-boundary" "see output above"
fi

if ((${#script_files[@]} > 0)); then
  sh_start=$(date +%s%N)
  if command -v shellcheck >/dev/null 2>&1; then
    sh_out="$(cd "$ROOT_DIR" && shellcheck -x "${script_files[@]}" 2>&1)" || fail "shellcheck" "$sh_out"
  else
    for s in "${script_files[@]}"; do
      bash -n "$s" || fail "bash -n $s" ""
    done
  fi
  record "shell-syntax" "$sh_start"
fi

printf '\n==> gate timings\n'
for k in "${!timings[@]}"; do printf '%-30s %6sms\n' "$k" "${timings[$k]}"; done
printf '%-30s %6sms\n' "TOTAL" "$(now_ms "$total_start")"
if ((${#failures[@]} > 0)); then
  printf '\n[gate] FAILED invariants: %s\n' "${failures[*]}" >&2
  exit 1
fi
printf '[gate] all core invariants passed\n'
