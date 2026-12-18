#!/usr/bin/env python3
"""Downloads and extracts verified Debian arm64 decoder .deb packages.

Uses only the Python 3 standard library so macOS and Linux CI unpack the exact
same pinned `.deb` archives without `dpkg-deb` or `ar` incompatibilities,
resolving SONAME symlinks into regular files (Gizlet `.gzl` packages forbid
symlinks).
"""

from __future__ import annotations

import hashlib
import io
import lzma
import os
import sys
import tarfile
import urllib.request
from pathlib import Path


def sha256_file(path: Path) -> str:
    h = hashlib.sha256()
    with path.open("rb") as f:
        for chunk in iter(lambda: f.read(1 << 20), b""):
            h.update(chunk)
    return h.hexdigest()


def download_verified(url: str, dest: Path, expected_sha256: str) -> Path:
    dest.parent.mkdir(parents=True, exist_ok=True)
    if dest.is_file() and sha256_file(dest) == expected_sha256:
        return dest
    part = dest.with_suffix(dest.suffix + ".part")
    req = urllib.request.Request(url, headers={"User-Agent": "gizlet-audiofilus-build/1.0"})
    with urllib.request.urlopen(req, timeout=60) as resp, part.open("wb") as out:
        while True:
            buf = resp.read(1 << 16)
            if not buf:
                break
            out.write(buf)
    got = sha256_file(part)
    if got != expected_sha256:
        part.unlink(missing_ok=True)
        raise RuntimeError(f"checksum mismatch for {url}: got {got}, want {expected_sha256}")
    part.replace(dest)
    return dest


def extract_deb_data_tar(deb_bytes: bytes) -> bytes:
    if deb_bytes[:8] != b"!<arch>\n":
        raise ValueError("not a valid Debian ar archive")
    pos = 8
    while pos + 60 <= len(deb_bytes):
        name = deb_bytes[pos : pos + 16].decode("ascii", errors="replace").strip().rstrip("/")
        size = int(deb_bytes[pos + 48 : pos + 58].decode("ascii").strip())
        body = deb_bytes[pos + 60 : pos + 60 + size]
        pos += 60 + size + (size % 2)
        if name == "data.tar.xz":
            return lzma.decompress(body)
        if name == "data.tar.gz":
            import gzip

            return gzip.decompress(body)
        if name == "data.tar":
            return body
    raise ValueError("data.tar.* member not found in .deb archive")


def extract_soname_and_copyright(
    deb_path: Path, soname: str, lib_out: Path, license_out: Path
) -> None:
    tar_bytes = extract_deb_data_tar(deb_path.read_bytes())
    with tarfile.open(fileobj=io.BytesIO(tar_bytes), mode="r:") as tf:
        members = {m.name.lstrip("./"): m for m in tf.getmembers()}

        # Resolve SONAME (either a regular file or symlink to the versioned .so).
        target_member = None
        for rel, m in members.items():
            if rel.startswith("usr/lib/aarch64-linux-gnu/") and Path(rel).name == soname:
                if m.issym():
                    linked = str((Path(rel).parent / m.linkname).as_posix())
                    target_member = members.get(linked)
                elif m.isfile():
                    target_member = m
                break
        if target_member is None or not target_member.isfile():
            raise RuntimeError(f"{soname} not found in {deb_path.name}")

        lib_out.parent.mkdir(parents=True, exist_ok=True)
        with tf.extractfile(target_member) as src:
            assert src is not None
            lib_out.write_bytes(src.read())
        os.chmod(lib_out, 0o644)

        copyright_member = None
        for rel, m in members.items():
            if rel.startswith("usr/share/doc/") and rel.endswith("/copyright") and m.isfile():
                copyright_member = m
                break
        if copyright_member is None:
            raise RuntimeError(f"copyright file not found in {deb_path.name}")

        license_out.parent.mkdir(parents=True, exist_ok=True)
        with tf.extractfile(copyright_member) as src:
            assert src is not None
            license_out.write_bytes(src.read())
        os.chmod(license_out, 0o644)


def main(argv: list[str]) -> int:
    if len(argv) != 7:
        print(
            "usage: fetch_debs.py <url> <sha256> <cache_dir> <soname> <lib_out> <license_out>",
            file=sys.stderr,
        )
        return 2
    url, expected_sha, cache_dir, soname, lib_out, license_out = argv[1:]
    deb_path = download_verified(url, Path(cache_dir) / Path(url).name, expected_sha)
    extract_soname_and_copyright(deb_path, soname, Path(lib_out), Path(license_out))
    return 0


if __name__ == "__main__":
    raise SystemExit(main(sys.argv))
