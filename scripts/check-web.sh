#!/bin/sh
# Frontend quality gate: formatting, lint, strict typecheck, unit tests and
# production build. Run from anywhere; paths are resolved from this script.
#
# Usage: sh scripts/check-web.sh [--install]
#   --install  force a clean `npm ci` before running checks
set -eu

script_dir=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
root=$(CDPATH= cd -- "$script_dir/.." && pwd)
web="$root/apps/web"

if ! command -v node >/dev/null 2>&1 || ! command -v npm >/dev/null 2>&1; then
  echo "check-web: Node.js and npm are required (Node 24.13.x, npm 11.x)." >&2
  exit 1
fi

cd "$web"

if [ "${1:-}" = "--install" ] || [ ! -d node_modules ]; then
  npm ci --no-audit --no-fund
fi

npm run format:check
npm run lint
npm run typecheck
npm test -- --reporter=dot
npm run build
