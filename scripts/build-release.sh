#!/usr/bin/env bash
# Cross-compile notifier release binaries for all supported platforms.
# Usage: scripts/build-release.sh [version]
# Produces static binaries under dist/.
set -euo pipefail

VERSION="${1:-$(git describe --tags --always --dirty 2>/dev/null || echo dev)}"
PKG="github.com/kevinafarrow/notifier/internal/cli"
OUT="dist"

rm -rf "$OUT"
mkdir -p "$OUT"

# platform/arch pairs to build.
targets=(
  "linux/amd64"
  "linux/arm64"
  "darwin/amd64"
  "darwin/arm64"
  "windows/amd64"
  "windows/arm64"
)

echo "building notifier $VERSION"
for t in "${targets[@]}"; do
  os="${t%/*}"
  arch="${t#*/}"
  name="notifier-${os}-${arch}"
  ext=""
  [ "$os" = "windows" ] && ext=".exe"
  echo "  -> $name$ext"
  CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" \
    go build -trimpath \
    -ldflags "-s -w -X ${PKG}.Version=${VERSION}" \
    -o "$OUT/${name}${ext}" .
done

# checksums for the install script / release verification.
( cd "$OUT" && shasum -a 256 * > SHA256SUMS 2>/dev/null || sha256sum * > SHA256SUMS )
echo "done. artifacts in $OUT/"
