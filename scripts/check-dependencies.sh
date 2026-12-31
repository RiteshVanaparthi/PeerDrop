#!/bin/sh
# Network-backed dependency vulnerability checks.
#
# - npm audit (high and critical; fails on findings)
# - Go stdlib-only assertion + govulncheck (when installed, or required via
#   REQUIRE_GOVULNCHECK=1)
set -eu

script_dir=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
root=$(CDPATH= cd -- "$script_dir/.." && pwd)

if ! command -v npm >/dev/null 2>&1; then
  echo "check-dependencies: npm is required." >&2
  exit 1
fi
if ! command -v go >/dev/null 2>&1; then
  echo "check-dependencies: the Go toolchain must be on PATH." >&2
  exit 1
fi

echo "check-dependencies: npm audit --audit-level=high"
(cd "$root/apps/web" && npm audit --audit-level=high)

cd "$root/services/signaling"
modules=$(go list -m all)
if [ "$(printf '%s\n' "$modules" | wc -l | tr -d ' ')" != "1" ]; then
  echo "check-dependencies: unexpected Go module graph (expected standard library only):" >&2
  echo "$modules" >&2
  exit 1
fi

if [ -n "${GOVULNCHECK_BIN:-}" ] && [ -x "${GOVULNCHECK_BIN}" ]; then
  govulncheck_bin=$GOVULNCHECK_BIN
elif command -v govulncheck >/dev/null 2>&1; then
  govulncheck_bin=$(command -v govulncheck)
else
  if [ "${REQUIRE_GOVULNCHECK:-0}" = "1" ]; then
    echo "check-dependencies: govulncheck is required but was not found." >&2
    exit 1
  fi
  echo "check-dependencies: govulncheck SKIPPED (not installed; set REQUIRE_GOVULNCHECK=1 in CI)."
  govulncheck_bin=""
fi

if [ -n "$govulncheck_bin" ]; then
  echo "check-dependencies: govulncheck ./..."
  "$govulncheck_bin" ./...
fi

echo "check-dependencies: OK"
