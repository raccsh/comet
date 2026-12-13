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

# Tests must be *executable* on this host to run. Native and linux/386 work
# (x86_64 CPUs run i386 code natively); other targets need qemu-user.
RUN_TESTS=yes
TEST_EXEC=""
hostarch=$(go env GOHOSTARCH)
case "${ARCH_ARG#GOARCH=}" in
  "") ;;
  386) [ "$hostarch" = "amd64" ] || RUN_TESTS=no ;;
  arm) if command -v qemu-arm >/dev/null 2>&1; then TEST_EXEC="-exec qemu-arm"; else RUN_TESTS=no; fi ;;
  arm64) if command -v qemu-aarch64 >/dev/null 2>&1; then TEST_EXEC="-exec qemu-aarch64"; else RUN_TESTS=no; fi ;;
esac

if [ "$RUN_TESTS" = yes ]; then
  echo "running tests with the same architecture..."
  # shellcheck disable=SC2086
  env CGO_ENABLED=0 $ARCH_ARG go test $TEST_EXEC ./...
else
  echo "tests skipped for this target (test binaries cannot execute here; install qemu-user to run them)"
fi

echo "done: $OUT"
