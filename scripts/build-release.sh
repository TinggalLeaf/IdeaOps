#!/usr/bin/env bash
set -euo pipefail

GOOS="${GOOS:?GOOS is required}"
GOARCH="${GOARCH:?GOARCH is required}"
VERSION="${1:-dev}"
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
STAGE="$(mktemp -d)"
trap 'rm -rf "$STAGE"' EXIT

case "$GOOS" in
  windows) EXT=".exe" ;;
  js|wasip1) EXT=".wasm" ;;
  *) EXT="" ;;
esac

# Include all tracked source and deployment files while excluding local secrets and build output.
git -C "$ROOT" archive --format=tar HEAD | tar -x -C "$STAGE"

(
  cd "$ROOT"
  CGO_ENABLED=0 GOOS="$GOOS" GOARCH="$GOARCH" \
    go build -trimpath -ldflags="-s -w" -o "$STAGE/ideaops$EXT" ./server
)

mkdir -p "$ROOT/release-assets"
(
  cd "$STAGE"
  zip -qr "$ROOT/release-assets/ideaops_${VERSION}_${GOOS}_${GOARCH}.zip" .
)
