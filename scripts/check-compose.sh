#!/bin/sh
# Validate the production and development Compose models and the Caddyfile.
# Rendering Compose configuration does not require a running Docker daemon;
# Caddyfile validation needs either a local Caddy binary (CADDY_BIN or `caddy`
# on PATH) or a reachable Docker daemon to run the pinned Caddy image.
set -eu

script_dir=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
root=$(CDPATH= cd -- "$script_dir/.." && pwd)

if ! command -v docker >/dev/null 2>&1; then
  echo "check-compose: docker CLI is required." >&2
  exit 1
fi

cd "$root"

echo "check-compose: validating deploy/compose.yaml (example env)"
docker compose --env-file deploy/.env.example -f deploy/compose.yaml config --quiet

echo "check-compose: validating deploy/compose.dev.yaml"
docker compose -f deploy/compose.dev.yaml config --quiet

echo "check-compose: validating deploy/caddy/Caddyfile"
caddy_bin=${CADDY_BIN:-}
if [ -z "$caddy_bin" ] && command -v caddy >/dev/null 2>&1; then
  caddy_bin=$(command -v caddy)
fi

if [ -n "$caddy_bin" ]; then
  PEERDROP_DOMAIN=peerdrop.example.test "$caddy_bin" validate \
    --config "$root/deploy/caddy/Caddyfile" --adapter caddyfile >/dev/null
elif docker info >/dev/null 2>&1; then
  docker run --rm \
    -e PEERDROP_DOMAIN=peerdrop.example.test \
    -v "$root/deploy/caddy/Caddyfile:/etc/caddy/Caddyfile:ro" \
    caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0 \
    caddy validate --config /etc/caddy/Caddyfile --adapter caddyfile >/dev/null
else
  echo "check-compose: cannot validate Caddyfile: install Caddy, set CADDY_BIN, or start Docker." >&2
  exit 1
fi

echo "check-compose: OK"
