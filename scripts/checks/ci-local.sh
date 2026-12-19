#!/usr/bin/env bash
set -euo pipefail

# shellcheck source=scripts/lib/common.sh
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/../lib/common.sh"

include_audit=0
while (($# > 0)); do
  case "$1" in
    --with-audit) include_audit=1 ;;
    -h|--help) printf 'usage: scripts/checks/ci-local.sh [--with-audit]\n'; exit 0 ;;
    *) printf 'unknown option: %s\n' "$1" >&2; exit 2 ;;
  esac
  shift
done

cfst_prepare_frontend
export CFST_SKIP_PNPM_INSTALL=1

bash "$ROOT_DIR/scripts/checks/format-check.sh"
bash "$ROOT_DIR/scripts/checks/lint.sh"
bash "$ROOT_DIR/scripts/checks/check.sh"
# check.sh already built packages/frontend/dist; avoid rebuilding a second time in verify-generated.
CFST_SKIP_FRONTEND_BUILD=1 bash "$ROOT_DIR/scripts/checks/verify-generated.sh"
if ((include_audit)); then
  bash "$ROOT_DIR/scripts/dev/audit.sh"
fi

cfst_log "Local CI completed"
