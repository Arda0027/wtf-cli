#!/usr/bin/env sh
set -eu

VERSION="${VERSION:-0.4.0}"
COMMIT="${COMMIT:-dev}"
LDFLAGS="-s -w -X github.com/wtf-cli/wtf-cli/internal/cli.Version=${VERSION} -X github.com/wtf-cli/wtf-cli/internal/cli.Commit=${COMMIT}"

mkdir -p dist

targets="
linux/amd64
linux/arm64
darwin/amd64
darwin/arm64
windows/amd64
windows/arm64
"

for target in $targets; do
  GOOS="${target%/*}"
  GOARCH="${target#*/}"
  ext=""
  if [ "$GOOS" = "windows" ]; then
    ext=".exe"
  fi
  out="dist/wtf-${VERSION}-${GOOS}-${GOARCH}${ext}"
  echo "Building $out ..."
  GOOS="$GOOS" GOARCH="$GOARCH" CGO_ENABLED=0 go build -ldflags "$LDFLAGS" -o "$out" ./cmd/wtf
done

echo "All release binaries built in dist/."
