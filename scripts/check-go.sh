#!/bin/sh
# Go signaling quality gate: formatting, vet, unit tests and a trimmed build.
#
# Usage: sh scripts/check-go.sh [--race]
#   --race  additionally run the race detector (requires CGO and a C compiler)
set -eu

script_dir=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
root=$(CDPATH= cd -- "$script_dir/.." && pwd)
signaling="$root/services/signaling"

if ! command -v go >/dev/null 2>&1; then
  echo "check-go: the Go toolchain (go.mod pins 1.27.5) must be on PATH." >&2
  exit 1
fi

cd "$signaling"

unformatted=$(gofmt -l .)
if [ -n "$unformatted" ]; then
  echo "check-go: gofmt required for:" >&2
  echo "$unformatted" >&2
  exit 1
fi

go vet ./...
go test ./... -count=1

if [ "${1:-}" = "--race" ]; then
  go test -race ./... -count=1
fi

tmp_dir=$(mktemp -d)
trap 'rm -rf "$tmp_dir"' EXIT HUP INT TERM
go build -trimpath -ldflags="-s -w -buildid=" -o "$tmp_dir/server" ./cmd/server
echo "check-go: built signaling server successfully."
