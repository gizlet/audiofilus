#!/bin/sh
# scripts/build.sh [--clean-cache] [OUT]
#
# Reproducibly builds the Gizlet OS package for Audiofilus
# (aarch64-unknown-linux-gnu, lite) into OUT (dist by default):
#   1. Fetches and verifies upstream juanvillacortac/audiofilus at the pinned
#      tag and commit in upstream.env (zero modifications to upstream code).
#   2. Cross-compiles upstream ./cmd/audiofilus with CGO_ENABLED=0 for arm64
#      (keeping default version="dev" so the in-app GitHub self-updater stays
#      off on read-only Gizlet Store installations).
#   3. Cross-compiles this repository's thin Gizlet bridge launcher
#      (./cmd/audiofilus-gizlet) as bin/launch.
#   4. Extracts pinned ARM64 optional decoders and all license notices from the
#      verified upstream PortMaster release and pinned Debian forky snapshot.
#   5. Packs and verifies dist/io.gizlet.audiofilus-<version>-aarch64-unknown-linux-gnu-lite.gzl.
set -eu

clean_cache=false
if [ "${1:-}" = "--clean-cache" ]; then
	clean_cache=true
	shift
fi
out=${1:-dist}
case $out in /*) ;; *) out=$PWD/$out ;; esac

. "$(dirname "$0")/toolchain.sh"
mkdir -p "$out"

# Fetch upstream Audiofilus at the pinned tag and commit.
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
[ -z "$(git -C "$src" status --porcelain --untracked-files=all --ignored)" ] ||
	die "upstream audiofilus checkout in $src is dirty; remove it to refetch"

# Fetch and verify upstream PortMaster release zip for prebuilt ARM64 optional
# decoders (libfdk-aac, libgme, libvgmshim, libavshim) and upstream license files.
pm_zip=$cache/audiofilus-portmaster-$AUDIOFILUS_VERSION.zip
if [ ! -f "$pm_zip" ] || [ "$(sha256 "$pm_zip")" != "$AUDIOFILUS_PORTMASTER_SHA256" ]; then
	curl -fsSL --retry 3 -o "$pm_zip.part" "$AUDIOFILUS_PORTMASTER_URL"
	[ "$(sha256 "$pm_zip.part")" = "$AUDIOFILUS_PORTMASTER_SHA256" ] ||
		die "audiofilus-portmaster.zip checksum mismatch"
	mv "$pm_zip.part" "$pm_zip"
fi

stage=$(mktemp -d)
if $clean_cache; then
	GOCACHE=$(mktemp -d)
	export GOCACHE
fi
trap 'rm -rf "$stage"; if $clean_cache; then chmod -R u+w "$GOCACHE"; rm -rf "$GOCACHE"; fi' EXIT

mkdir -p "$stage/bin" "$stage/lib" "$stage/licenses"

# 1. Build unmodified upstream Audiofilus for Linux ARM64 (no cgo).
(
	cd "$src"
	GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build \
		-trimpath -buildvcs=false -ldflags="-s -w" \
		-o "$stage/bin/audiofilus" ./cmd/audiofilus
)
chmod 0755 "$stage/bin/audiofilus"

# 2. Build this repository's thin Gizlet OS bridge launcher (static ARM64 ELF).
(
	cd "$root"
	GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build \
		-trimpath -buildvcs=false -ldflags="-s -w" \
		-o "$stage/bin/launch" ./cmd/audiofilus-gizlet
)
chmod 0755 "$stage/bin/launch"

# 3. Extract pinned ARM64 optional decoder libraries and upstream licenses.
"$PYTHON" - "$pm_zip" "$stage" <<'PY'
import os, sys, zipfile
from pathlib import Path

pm_zip, stage = Path(sys.argv[1]), Path(sys.argv[2])
want_libs = {
    "audiofilus/libs.aarch64/libfdk-aac.so.2": "lib/libfdk-aac.so.2",
    "audiofilus/libs.aarch64/libgme.so.0": "lib/libgme.so.0",
    "audiofilus/libs.aarch64/libvgmshim.so": "lib/libvgmshim.so",
    "audiofilus/libs.aarch64/libavshim.so": "lib/libavshim.so",
}
with zipfile.ZipFile(pm_zip, "r") as zf:
    for src_name, dst_rel in want_libs.items():
        dst = stage / dst_rel
        dst.write_bytes(zf.read(src_name))
        os.chmod(dst, 0o644)
    for name in sorted(zf.namelist()):
        if name.startswith("audiofilus/licenses/") and not name.endswith("/"):
            dst = stage / "licenses" / Path(name).name
            dst.write_bytes(zf.read(name))
            os.chmod(dst, 0o644)
PY

# 4. Extract pinned Debian forky ARM64 decoders (libmpg123, libopusfile, libxmp).
deb_cache=$cache/debs
"$PYTHON" "$root/scripts/fetch_debs.py" \
	"$DEBIAN_SNAPSHOT/$LIBMPG123_DEB" "$LIBMPG123_SHA256" "$deb_cache" \
	libmpg123.so.0 "$stage/lib/libmpg123.so.0" "$stage/licenses/LICENSE.libmpg123.txt"
"$PYTHON" "$root/scripts/fetch_debs.py" \
	"$DEBIAN_SNAPSHOT/$LIBOPUSFILE_DEB" "$LIBOPUSFILE_SHA256" "$deb_cache" \
	libopusfile.so.0 "$stage/lib/libopusfile.so.0" "$stage/licenses/LICENSE.libopusfile.txt"
"$PYTHON" "$root/scripts/fetch_debs.py" \
	"$DEBIAN_SNAPSHOT/$LIBXMP_DEB" "$LIBXMP_SHA256" "$deb_cache" \
	libxmp.so.4 "$stage/lib/libxmp.so.4" "$stage/licenses/LICENSE.libxmp.txt"

# 5. Copy Store icon and packaging notices.
cp "$root/store/icon.png" "$stage/icon.png"
cp "$root/LICENSE" "$stage/licenses/LICENSE.gizlet-audiofilus.txt"
cp "$root/NOTICE.md" "$stage/NOTICE.md"

# 6. Pack and verify the .gzl package.
pkg=$("$PYTHON" "$root/scripts/pack.py" pack "$root/gizlet.toml" "$stage" "$out" aarch64-unknown-linux-gnu lite)
"$PYTHON" "$root/scripts/pack.py" verify "$root/gizlet.toml" "$pkg"
echo "$pkg"
