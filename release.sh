#!/bin/sh
# release.sh - build every target and stage release artifacts.
# Run on a machine that can cross-compile (any host with Go; pure Go, no cgo).
# Output: dist/comet-<TAG>-<target>.tar.gz + dist/SHA256SUMS
# Then: create the git tag, attach dist/* to the release, done.
#
# The version is read from tui.Version (single source of truth; a mismatch
# between tag and binary version is instantly visible in the TUI title).

set -eu

TAG=$(grep 'const Version' internal/tui/menu.go | grep -o '"[^"]*"' | tr -d '"')
[ -n "$TAG" ] || { echo "release.sh: cannot read version from internal/tui/menu.go" >&2; exit 1; }
echo "packaging comet $TAG"

# Rebuild from a clean state: stale ./comet* binaries must not leak into a release.
for bin in comet comet32 comet-arm comet-arm64; do
	[ -f "$bin" ] && { echo "release.sh: refusing to run over a built $bin (delete it first)" >&2; exit 1; }
done

rm -rf dist
mkdir -p dist

# target: build.sh flag | artifact name
for spec in "=linux-amd64" "-i386=linux-386" "-arm=linux-arm" "-arm64=linux-arm64"; do
	flag=${spec%%=*}
	art=${spec#*=}
	echo "--- $art"
	./build.sh $flag
	dir="comet-$TAG-$art"
	mkdir -p "dist/$dir"
	cp comet "dist/$dir/comet"
	cp README.md "dist/$dir/README.md"
	tar -czf "dist/comet-$TAG-$art.tar.gz" -C dist "$dir"
	rm -rf "dist/$dir"
	rm comet
done

cd dist
sha256sum comet-*.tar.gz > SHA256SUMS
cd ..

echo "staged in dist/:"
ls -l dist
echo
echo "next steps:"
echo "  git tag v$TAG && git push --tags"
echo "  attach dist/* to the release (gh release create v$TAG dist/* --notes ...)"
echo "  check that install.sh in the repo points at USER/comet and TAG docs match"
