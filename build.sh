#!/bin/sh
# build.sh - check deps and build comet.
# usage: ./build.sh [-i386|-arm|-arm64]
#   -i386    build a 32-bit (linux/386) binary named comet32
#   -arm     build a 32-bit ARM (linux/arm) binary named comet-arm
#   -arm64   build a 64-bit ARM (linux/arm64) binary named comet-arm64

set -e

ARCH_ARG=""
OUT="comet"
case "$1" in
  "") ;;
  -i386) ARCH_ARG="GOARCH=386"; OUT="comet32" ;;
  -arm) ARCH_ARG="GOARCH=arm"; OUT="comet-arm" ;;
  -arm64) ARCH_ARG="GOARCH=arm64"; OUT="comet-arm64" ;;
  *) echo "usage: ./build.sh [-i386|-arm|-arm64]" >&2; exit 1 ;;
esac

fail() { echo "build.sh: $1" >&2; exit 1; }

command -v go >/dev/null 2>&1 || fail "go not found on PATH"

echo "building $OUT (CGO_ENABLED=0 $ARCH_ARG)..."
env CGO_ENABLED=0 $ARCH_ARG go build -trimpath -ldflags="-s -w" -o "$OUT" .

echo "running vet..."
env CGO_ENABLED=0 $ARCH_ARG go vet ./...

echo "running tests with the same architecture..."
env CGO_ENABLED=0 $ARCH_ARG go test ./...

echo "done: $OUT"
