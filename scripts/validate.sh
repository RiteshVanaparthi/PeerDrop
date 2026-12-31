#!/bin/sh
# Run every local quality gate for the Day 1 foundation.
#
# Usage: sh scripts/validate.sh [--audit]
#   --audit  also run network-backed dependency vulnerability checks
#
# Prerequisites: Node 24.13.x/npm 11.x, Go 1.27.5, Docker CLI. Caddyfile
# validation uses CADDY_BIN, a `caddy` on PATH, or the pinned Docker image.
set -eu

script_dir=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
root=$(CDPATH= cd -- "$script_dir/.." && pwd)

sh "$script_dir/check-web.sh"
sh "$script_dir/check-go.sh"
node "$script_dir/check-licenses.mjs"
sh "$script_dir/check-compose.sh"

if [ "${1:-}" = "--audit" ]; then
  sh "$script_dir/check-dependencies.sh"
fi

echo "validate: all selected checks passed."
