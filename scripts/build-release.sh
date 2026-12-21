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

mkdir -p "$STAGE/docs"
cp "$ROOT/.env.example" "$STAGE/.env.example"
cp "$ROOT/README.md" "$STAGE/README.md"
cp "$ROOT/docs/DEVELOPMENT.md" "$STAGE/docs/DEVELOPMENT.md"
cp "$ROOT/docs/TROUBLESHOOTING.md" "$STAGE/docs/TROUBLESHOOTING.md"
cp -R "$ROOT/docs/image" "$STAGE/docs/image"

(
  cd "$ROOT"
  CGO_ENABLED=0 GOOS="$GOOS" GOARCH="$GOARCH" \
    go build -trimpath -ldflags="-s -w" -o "$STAGE/ideaops$EXT" ./server
)

mkdir -p "$ROOT/release-assets"
rm -f "$ROOT/release-assets/ideaops_${VERSION}_${GOOS}_${GOARCH}.zip"
(
  cd "$STAGE"
  zip -qr "$ROOT/release-assets/ideaops_${VERSION}_${GOOS}_${GOARCH}.zip" .
)
