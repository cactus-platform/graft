#!/usr/bin/env bash
# Builds the archives of a release, and their checksums, in dist.
# Usage: release/prepare.sh <version>
set -euo pipefail

VERSION="${1:?usage: prepare.sh <version>}"
cd "$(dirname "${BASH_SOURCE[0]}")/.."
# Go wants another module path from 2.0.0 on: such a tag could not be used.
case "$VERSION" in 0.* | 1.*) ;; *) echo "graft $VERSION needs the module path graft/v${VERSION%%.*}" >&2; exit 1 ;; esac
rm -rf dist && mkdir -p dist

for TARGET in darwin/amd64 darwin/arm64 linux/amd64 linux/arm64 windows/amd64; do
  OS="${TARGET%/*}" ARCH="${TARGET#*/}"
  NAME="graft_${VERSION}_${OS}_${ARCH}" BIN=cactus
  [ "$OS" = windows ] && BIN=cactus.exe
  mkdir "dist/$NAME"
  CGO_ENABLED=0 GOOS="$OS" GOARCH="$ARCH" go build -trimpath \
    -ldflags "-s -w -X main.Version=$VERSION" -o "dist/$NAME/$BIN" ./cmd/cactus
  cp LICENSE "dist/$NAME/"
  if [ "$OS" = windows ]; then
    (cd "dist/$NAME" && zip -q "../$NAME.zip" "$BIN" LICENSE)
  else
    tar -czf "dist/$NAME.tar.gz" -C "dist/$NAME" "$BIN" LICENSE
  fi
  rm -r "dist/$NAME"
done
cd dist
if command -v sha256sum >/dev/null; then sha256sum graft_*; else shasum -a 256 graft_*; fi >checksums.txt
