#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
mkdir -p "$ROOT_DIR/build"

echo "Building Svelte frontend..."
(cd "$ROOT_DIR/web" && npm run check && npm run build)

echo "Cross-compiling Go binary (linux/arm64)..."
(cd "$ROOT_DIR" && GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -ldflags="-s -w" -o "$ROOT_DIR/build/transmission-ui" .)

ls -lh "$ROOT_DIR/build/transmission-ui"
