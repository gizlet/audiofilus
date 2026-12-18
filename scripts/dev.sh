#!/bin/sh
# Common entry point for gizlet/audiofilus:
#   ./scripts/dev.sh run        Run desktop Audiofilus prototype locally
#   ./scripts/dev.sh build      Build the host bridge launcher and upstream Audiofilus
#   ./scripts/dev.sh test       Run Go and Python automated tests (no handheld needed)
#   ./scripts/dev.sh package    Build the Gizlet OS .gzl package into dist/
#   ./scripts/dev.sh smoke      Verify dist/*.gzl manifest, CHECKSUMS, ELF headers, and licenses
set -eu

root=$(cd "$(dirname "$0")/.." && pwd)
cmd=${1:-}
if [ -n "$cmd" ]; then
	shift
fi

. "$root/scripts/toolchain.sh"

fetch_upstream() {
	src=$cache/audiofilus-$AUDIOFILUS_VERSION
	if [ ! -d "$src/.git" ]; then
		rm -rf "$src.part"
		git init -q "$src.part"
		git -C "$src.part" fetch -q --depth 1 "$AUDIOFILUS_REPO" "refs/tags/v$AUDIOFILUS_VERSION:refs/tags/v$AUDIOFILUS_VERSION"
		git -C "$src.part" -c advice.detachedHead=false checkout -q "v$AUDIOFILUS_VERSION"
		mv "$src.part" "$src"
	fi
	[ "$(git -C "$src" rev-parse HEAD)" = "$AUDIOFILUS_COMMIT" ] ||
		die "upstream audiofilus v$AUDIOFILUS_VERSION is not commit $AUDIOFILUS_COMMIT"
}

case "$cmd" in
build)
	fetch_upstream
	mkdir -p "$cache/host-bin"
	(cd "$root" && go build -trimpath -o "$cache/host-bin/audiofilus-gizlet" ./cmd/audiofilus-gizlet)
	(cd "$cache/audiofilus-$AUDIOFILUS_VERSION" && go build -trimpath -o "$cache/host-bin/audiofilus" ./cmd/audiofilus)
	echo "$cache/host-bin/audiofilus-gizlet"
	echo "$cache/host-bin/audiofilus"
	;;
run)
	"$0" build >/dev/null
	dev_home="$cache/dev-home"
	mkdir -p "$dev_home"
	export AUDIOFILUS_HOME="$dev_home"
	exec "$cache/host-bin/audiofilus" "$@"
	;;
test)
	(cd "$root" && go vet ./... && go test -v ./...)
	"$PYTHON" -m unittest discover -s "$root/scripts" -p "test_*.py" -v
	;;
package)
	if [ "$#" -gt 0 ]; then
		for target in "$@"; do
			case "$target" in
			aarch64-unknown-linux-gnu) ;;
			*) die "unsupported package target: $target (only aarch64-unknown-linux-gnu is built)" ;;
			esac
		done
	fi
	"$root/scripts/build.sh" "$root/dist"
	;;
smoke)
	found=0
	for gzl in "$root/dist"/*.gzl; do
		[ -f "$gzl" ] || continue
		found=1
		"$PYTHON" "$root/scripts/pack.py" verify "$root/gizlet.toml" "$gzl"
	done
	[ "$found" -eq 1 ] || die "no .gzl package found in dist/; run ./scripts/dev.sh package first"
	;;
*)
	echo "usage: $0 {run|build|test|package|smoke}" >&2
	exit 2
	;;
esac
