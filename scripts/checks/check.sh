#!/usr/bin/env bash
set -euo pipefail

# shellcheck source=scripts/lib/common.sh
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/../lib/common.sh"
cfst_require_bash4

tests_only=0
skip_build=0
while (($# > 0)); do
  case "$1" in
    --tests-only) tests_only=1 ;;
    --skip-build) skip_build=1 ;;
    -h|--help) printf 'usage: scripts/checks/check.sh [--tests-only] [--skip-build]\n'; exit 0 ;;
    *) printf 'unknown option: %s\n' "$1" >&2; exit 2 ;;
  esac
  shift
done

cfst_generate_wails_module_if_possible

cfst_log "Running Go tests"
mapfile -t go_packages < <(cfst_go_packages)
(cd "$ROOT_DIR" && go test "${go_packages[@]}")

# 确认 desktop 与 webui 两端适配层均能编译并通过测试。
cfst_log "Running Go adapter tests"
(cd "$ROOT_DIR" && go test ./internal/adapters/...)

cfst_prepare_frontend

if ((tests_only == 0)); then
  cfst_log "Running frontend boundary check"
  (cd "$ROOT_DIR" && bash scripts/checks/frontend-boundary.sh)

  cfst_log "Running frontend Vapor mode check"
  (cd "$ROOT_DIR" && node scripts/checks/vapor-mode.mjs)

  cfst_log "Running no-string-code check"
  (cd "$ROOT_DIR" && node scripts/checks/no-string-code.mjs)

  cfst_log "Running DNS provider kind consistency check"
  (cd "$ROOT_DIR" && node scripts/checks/dns-provider-kinds.mjs)

  cfst_log "Running cross-platform contract check"
  (cd "$ROOT_DIR" && node scripts/checks/cross-platform-contracts.mjs)
fi

cfst_log "Running frontend unit tests"
(cd "$FRONTEND_DIR" && pnpm run test)

if ((tests_only || skip_build)); then
  if ((tests_only == 0)); then
    cfst_log "Running frontend typecheck"
    (cd "$FRONTEND_DIR" && pnpm run typecheck)
  fi
else
  # pnpm build already executes tsc --runExternalCode --noEmit && vite build; avoid duplicate typecheck pass.
  cfst_log "Running frontend typecheck and production build"
  (cd "$FRONTEND_DIR" && pnpm run build)
fi

cfst_log "Running Cloudflare probe worker tests"
(cd "$ROOT_DIR" && pnpm run test:worker)

cfst_log "Running script unit tests"
if ((tests_only || skip_build)); then
  # legal-assets.test.mjs verifies packages/frontend/dist/{LICENSE,THIRD-PARTY-NOTICES.md}.
  (cd "$ROOT_DIR" && node --test scripts/run-script.test.mjs scripts/checks/cross-platform-contracts.test.mjs scripts/checks/verify-android-release.test.mjs scripts/build/generate-ios-source.test.mjs scripts/build/inline-license-notices.test.mjs scripts/build/patch-android-gradle-warnings.test.mjs)
else
  (cd "$ROOT_DIR" && pnpm run test:scripts)
fi

cfst_log "Project checks completed"
