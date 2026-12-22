#!/bin/bash
set -euo pipefail
version=${1:?Pass a vMAJOR.MINOR.PATCH tag}
[[ "$version" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]] || exit 2
out=${2:-dist}
mkdir -p "$out"
for arch in arm64 amd64; do
  CGO_ENABLED=0 GOOS=darwin GOARCH="$arch" go build -trimpath -buildvcs=false \
    -ldflags "-s -w -X main.version=$version" -o "$out/infisical-rex-darwin-$arch" ./cmd/infisical-rex
done
cd "$out"
shasum -a 256 infisical-rex-darwin-{amd64,arm64} > SHA256SUMS
shasum -a 256 -c SHA256SUMS
