#!/bin/sh
# Browser E2E gate. Starts the real Go signaling server and the Vite dev
# server on dedicated ports (18080 and 14173) via Playwright's webServer
# configuration, then runs the Chromium spec.
#
# Requires Go on PATH, frontend dependencies installed, and a Playwright
# Chromium build (`cd apps/web && npx playwright install chromium`).
set -eu

script_dir=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
root=$(CDPATH= cd -- "$script_dir/.." && pwd)

if ! command -v go >/dev/null 2>&1; then
  echo "check-e2e: the Go toolchain must be on PATH (Playwright starts the Go server)." >&2
  exit 1
fi

cd "$root/apps/web"
if [ ! -d node_modules ]; then
  npm ci --no-audit --no-fund
fi
npm run test:e2e
