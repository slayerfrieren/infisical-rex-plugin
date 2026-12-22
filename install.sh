#!/bin/bash
# Run from a reviewed checkout. The optional --configure flag opts into
# editing the default Rex config after a backup and a Rex syntax check.
set -euo pipefail
umask 077
cd "$(dirname "$0")"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
if [[ ${1:-} == --source ]]; then
  shift
  go build -trimpath -o "$tmp/infisical-rex" ./cmd/infisical-rex
  bin="$tmp/infisical-rex"
else
  [[ $(uname -s) == Darwin ]] || { echo "Prebuilt releases require macOS." >&2; exit 1; }
  case "$(uname -m)" in
    arm64) arch=arm64 ;;
    x86_64) arch=amd64 ;;
    *) echo "Unsupported architecture." >&2; exit 1 ;;
  esac
  base=https://github.com/slayerfrieren/infisical-rex-plugin/releases/latest/download
  if [[ ${1:-} == --tag ]]; then
    [[ ${2:-} =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]] || exit 2
    base="https://github.com/slayerfrieren/infisical-rex-plugin/releases/download/$2"
    shift 2
  fi
  asset="infisical-rex-darwin-$arch"
  for file in SHA256SUMS "$asset"; do
    curl -qfsSL --proto '=https' "$base/$file" -o "$tmp/$file"
  done
  expected=$(awk -v name="$asset" '$2==name{print $1}' "$tmp/SHA256SUMS")
  [[ $expected =~ ^[0-9a-f]{64}$ ]] || exit 1
  (cd "$tmp" && printf '%s  %s\n' "$expected" "$asset" | shasum -a 256 -c -)
  bin="$tmp/$asset"
  chmod 700 "$bin"
fi
"$bin" --install "$@"
