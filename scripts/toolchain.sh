# Sourced by build and dev scripts: sets root, cache, PYTHON (3.11+) and the
# pinned Go toolchain for this host, verified against upstream.env.
# GIZLET_CACHE chooses the download/build cache (.cache by default).

root=$(cd "$(dirname "$0")/.." && pwd)
. "$root/upstream.env"
cache=${GIZLET_CACHE:-$root/.cache}
mkdir -p "$cache"
cache=$(cd "$cache" && pwd)

die() {
	echo "$(basename "$0"): $*" >&2
	exit 1
}

sha256() {
	if command -v sha256sum >/dev/null 2>&1; then
		sha256sum "$1" | cut -d' ' -f1
	else
		shasum -a 256 "$1" | cut -d' ' -f1
	fi
}

find_python() {
	if [ -n "${PYTHON:-}" ]; then
		"$PYTHON" -c 'import sys; assert sys.version_info >= (3, 11)' 2>/dev/null ||
			die "PYTHON=$PYTHON must be Python 3.11 or newer"
		printf '%s\n' "$PYTHON"
		return 0
	fi
	for cand in python3 python3.13 python3.12 python3.11 /opt/homebrew/bin/python3 /usr/local/bin/python3; do
		if command -v "$cand" >/dev/null 2>&1; then
			if "$cand" -c 'import sys; assert sys.version_info >= (3, 11)' 2>/dev/null; then
				command -v "$cand"
				return 0
			fi
		fi
	done
	die "Python 3.11 or newer is required (set PYTHON=... to override)"
}

PYTHON=$(find_python)
export PYTHON

host_os=$(uname -s | tr '[:upper:]' '[:lower:]')
case $(uname -m) in
x86_64 | amd64) host_arch=amd64 ;;
arm64 | aarch64) host_arch=arm64 ;;
*) die "unsupported host architecture $(uname -m)" ;;
esac

eval "go_sha256=\${GO_SHA256_${host_os}_${host_arch}:-}"
[ -n "$go_sha256" ] || die "no pinned Go toolchain for $host_os/$host_arch"

# Reuse a matching local go toolchain if already installed at exact GO_VERSION,
# otherwise download and verify the pinned archive from go.dev/dl/.
if command -v go >/dev/null 2>&1 && [ "$(GOENV=off GOTOOLCHAIN=local go env GOVERSION 2>/dev/null || true)" = "go$GO_VERSION" ]; then
	goroot=$(GOENV=off GOTOOLCHAIN=local go env GOROOT)
else
	goroot=$cache/go-$GO_VERSION-$host_os-$host_arch
	if [ ! -x "$goroot/bin/go" ]; then
		archive=$cache/go$GO_VERSION.$host_os-$host_arch.tar.gz
		curl -fsSL --retry 3 -o "$archive.part" "https://go.dev/dl/go$GO_VERSION.$host_os-$host_arch.tar.gz"
		[ "$(sha256 "$archive.part")" = "$go_sha256" ] || die "Go archive checksum mismatch"
		rm -rf "$goroot.part"
		mkdir -p "$goroot.part"
		tar -xzf "$archive.part" -C "$goroot.part" --strip-components 1
		rm -f "$archive.part"
		mv "$goroot.part" "$goroot"
	fi
fi

export GOROOT="$goroot"
export PATH="$goroot/bin:$PATH"
export GOTOOLCHAIN=local
export GOFLAGS=-mod=readonly
export GOPATH="$cache/gopath"
export GOMODCACHE="$cache/gopath/pkg/mod"
export GOCACHE="$cache/gocache"
export GOENV=off
export GOWORK=off
export CGO_ENABLED=0
unset GOOS GOARCH GOARM64 GOAMD64 GOEXPERIMENT GOFIPS140 GODEBUG GOPROXY GOSUMDB GONOSUMDB GOPRIVATE GOINSECURE 2>/dev/null || true
[ "$(go env GOVERSION)" = "go$GO_VERSION" ] || die "expected go$GO_VERSION, found $(go env GOVERSION)"
