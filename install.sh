#!/bin/sh
# comet installer - fetches a release tarball, verifies it, installs the binary.
# Never touches journal data; the only file it ever replaces is its own
# previous binary. Usage:
#
#   curl -fsSL https://raw.githubusercontent.com/raccsh/comet/vTAG/install.sh | sh
#   ...or download and read it first, then:  sh install.sh [TAG]
#
# Env overrides:
#   COMET_REPO    default raccsh/comet
#   COMET_INSTALL target dir, default ~/.local/bin

set -eu

REPO="${COMET_REPO:-raccsh/comet}"
PREFIX="${COMET_INSTALL:-$HOME/.local/bin}"
TAG="${1:-latest}"

# Map machine -> release artifact name. Only linux: the binary is static,
# so the same artifact runs on any libc (alpine/musl, glibc, busybox).
case "$(uname -s)/$(uname -m)" in
Linux/i386 | Linux/i486 | Linux/i586 | Linux/i686) ART=linux-386 ;;
Linux/x86_64) ART=linux-amd64 ;;
Linux/armv*) ART=linux-arm ;;
Linux/aarch64) ART=linux-arm64 ;;
*) echo "install.sh: unsupported system $(uname -s)/$(uname -m)" >&2; exit 1 ;;
esac

if [ "$TAG" = latest ]; then
	# Follow the latest redirect, print the tag it landed on.
	TAG=$(curl -fsSLI -o /dev/null -w '%{url_effective}' "https://github.com/$REPO/releases/latest" | sed 's|.*/tag/||')
	echo "latest release: $TAG"
fi

BASE="https://github.com/$REPO/releases/download/$TAG"
NAME="comet-${TAG}-$ART.tar.gz"
TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT

echo "downloading $NAME"
curl -fsSL -o "$TMP/$NAME" "$BASE/$NAME"
curl -fsSL -o "$TMP/SHA256SUMS" "$BASE/SHA256SUMS"

# Verify before anything is executed or installed.
cd "$TMP"
if ! grep " $NAME\$" SHA256SUMS | sha256sum -c - >/dev/null; then
	echo "install.sh: checksum mismatch for $NAME, aborting (nothing installed)" >&2
	exit 1
fi
echo "checksum ok"

tar xzf "$NAME"
mkdir -p "$PREFIX"
# comet itself never overwrites; an installer is allowed to, but only its
# own binary. Journal data lives in data_path and is not touched.
install -m 755 "comet-$TAG-$ART/comet" "$PREFIX/comet"

echo "installed: $PREFIX/comet"
"$PREFIX/comet" -v
case ":$PATH:" in
*":$PREFIX:"*) ;;
*) echo "note: $PREFIX is not in PATH; add it to your shell profile" ;;
esac
echo "first run: comet -g   (generates a config, then comet starts the menu)"
