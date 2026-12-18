#!/usr/bin/env python3
"""Deterministic Gizlet `.gzl` packager and verifier for gizlet/audiofilus.

Usage:
  pack.py pack <gizlet.toml> <stage_dir> <dist_dir> [target] [tier]
  pack.py verify <gizlet.toml> <package.gzl>
"""

from __future__ import annotations

import hashlib
import json
import os
import stat
import struct
import sys
import tomllib
import zipfile
from pathlib import Path

FIXED_ZIP_TIME = (2026, 12, 18, 0, 0, 0)
ELF_MAGIC = b"\x7fELF"
ELF_MACHINES = {
    "aarch64-unknown-linux-gnu": 183,   # EM_AARCH64
    "aarch64-unknown-linux-musl": 183,  # EM_AARCH64
    "x86_64-unknown-linux-gnu": 62,     # EM_X86_64
}


def build_manifest(spec: dict, target: str, tier: str) -> dict:
    pkg = None
    for p in spec.get("packages", []):
        if p.get("target") == target and p.get("tier") == tier:
            pkg = p
            break
    if pkg is None:
        raise ValueError(f"package {target}/{tier} not declared in gizlet.toml")

    manifest: dict = {
        "schema": 1,
        "id": spec["id"],
        "name": spec["name"],
    }
    if "names" in spec:
        manifest["names"] = spec["names"]
    manifest["version"] = spec["version"]
    if "description" in spec:
        manifest["description"] = spec["description"]
    if "descriptions" in spec:
        manifest["descriptions"] = spec["descriptions"]
    if "category" in spec:
        manifest["category"] = spec["category"]
    if "color" in spec:
        manifest["color"] = spec["color"]
    if "runtime" in spec:
        manifest["runtime"] = spec["runtime"]
    manifest["target"] = target
    manifest["tier"] = tier
    manifest["entry"] = pkg["entry"]
    if "icon" in spec:
        manifest["icon"] = "icon.png"
    if "background" in spec:
        manifest["background"] = list(spec["background"])
    if "permissions" in spec:
        manifest["permissions"] = list(spec["permissions"])
    return manifest


def write_deterministic_entry(
    archive: zipfile.ZipFile, rel: str, data: bytes, mode: int
) -> str:
    info = zipfile.ZipInfo(filename=rel, date_time=FIXED_ZIP_TIME)
    info.compress_type = zipfile.ZIP_DEFLATED
    info.create_system = 3  # Unix
    info.external_attr = ((stat.S_IFREG | (mode & 0o777)) << 16)
    archive.writestr(info, data, compress_type=zipfile.ZIP_DEFLATED, compresslevel=6)
    digest = hashlib.sha256(data).hexdigest()
    return f"{digest}  {rel}\n"


def pack(toml_path: Path, stage_dir: Path, dist_dir: Path, target: str, tier: str) -> Path:
    spec = tomllib.loads(toml_path.read_text(encoding="utf-8"))
    manifest = build_manifest(spec, target, tier)

    dist_dir.mkdir(parents=True, exist_ok=True)
    out_path = dist_dir / f"{manifest['id']}-{manifest['version']}-{target}-{tier}.gzl"

    manifest_bytes = (json.dumps(manifest, indent=2, ensure_ascii=False) + "\n").encode("utf-8")

    # Collect all regular files in stage_dir (forbid symlinks).
    files: list[tuple[str, bytes, int]] = []
    for path in sorted(stage_dir.rglob("*")):
        if path.is_symlink():
            raise RuntimeError(f"symlink forbidden in .gzl package: {path}")
        if not path.is_file():
            continue
        rel = path.relative_to(stage_dir).as_posix()
        if rel in ("manifest.json", "CHECKSUMS"):
            continue
        st = path.stat()
        mode = 0o755 if (st.st_mode & 0o111) else 0o644
        files.append((rel, path.read_bytes(), mode))

    files.append(("manifest.json", manifest_bytes, 0o644))
    files.sort(key=lambda item: item[0])

    tmp_path = out_path.with_suffix(".gzl.part")
    checksums: list[str] = []
    with zipfile.ZipFile(tmp_path, "w", compression=zipfile.ZIP_DEFLATED, allowZip64=False) as zf:
        for rel, data, mode in files:
            checksums.append(write_deterministic_entry(zf, rel, data, mode))
        checksum_bytes = "".join(checksums).encode("utf-8")
        info = zipfile.ZipInfo(filename="CHECKSUMS", date_time=FIXED_ZIP_TIME)
        info.compress_type = zipfile.ZIP_DEFLATED
        info.create_system = 3
        info.external_attr = ((stat.S_IFREG | 0o644) << 16)
        zf.writestr(info, checksum_bytes, compress_type=zipfile.ZIP_DEFLATED, compresslevel=6)

    tmp_path.replace(out_path)
    return out_path


def verify_elf(data: bytes, target: str, label: str) -> None:
    want_machine = ELF_MACHINES.get(target)
    if want_machine is None:
        return
    if len(data) < 20 or data[:4] != ELF_MAGIC:
        raise RuntimeError(f"{label} is not an ELF binary")
    e_type, e_machine = struct.unpack_from("<HH", data, 16)
    if e_type not in (2, 3):  # ET_EXEC, ET_DYN
        raise RuntimeError(f"{label} has unexpected ELF type {e_type}")
    if e_machine != want_machine:
        raise RuntimeError(f"{label} ELF machine is {e_machine}, expected {want_machine} for {target}")


def verify(toml_path: Path, gzl_path: Path) -> None:
    spec = tomllib.loads(toml_path.read_text(encoding="utf-8"))
    with zipfile.ZipFile(gzl_path, "r") as zf:
        infos = {i.filename: i for i in zf.infolist()}
        if "manifest.json" not in infos or "CHECKSUMS" not in infos:
            raise RuntimeError(f"{gzl_path.name} missing manifest.json or CHECKSUMS")

        for info in zf.infolist():
            mode = (info.external_attr >> 16) & 0o170000
            if mode == stat.S_IFLNK:
                raise RuntimeError(f"{gzl_path.name} contains forbidden symlink {info.filename}")

        manifest = json.loads(zf.read("manifest.json").decode("utf-8"))
        expected = build_manifest(spec, manifest["target"], manifest["tier"])
        if manifest != expected:
            raise RuntimeError(
                f"manifest.json mismatch:\n  got:  {manifest}\n  want: {expected}"
            )

        want_name = f"{manifest['id']}-{manifest['version']}-{manifest['target']}-{manifest['tier']}.gzl"
        if gzl_path.name != want_name:
            raise RuntimeError(f"package filename {gzl_path.name!r} != expected {want_name!r}")

        # Verify CHECKSUMS covers every file except CHECKSUMS itself.
        checksums_text = zf.read("CHECKSUMS").decode("utf-8")
        recorded: dict[str, str] = {}
        for line in checksums_text.splitlines():
            digest, _, rel = line.partition("  ")
            if len(digest) != 64 or not rel:
                raise RuntimeError(f"malformed CHECKSUMS line: {line!r}")
            recorded[rel] = digest

        actual_files = {name for name in infos if name != "CHECKSUMS" and not name.endswith("/")}
        if set(recorded) != actual_files:
            raise RuntimeError(
                f"CHECKSUMS file set mismatch: extra={set(recorded)-actual_files} missing={actual_files-set(recorded)}"
            )
        for rel, want_hash in recorded.items():
            got_hash = hashlib.sha256(zf.read(rel)).hexdigest()
            if got_hash != want_hash:
                raise RuntimeError(f"checksum mismatch for {rel}: {got_hash} != {want_hash}")

        entry = manifest["entry"]
        if entry not in infos:
            raise RuntimeError(f"missing entry {entry!r}")
        entry_mode = (infos[entry].external_attr >> 16) & 0o777
        if not (entry_mode & 0o111):
            raise RuntimeError(f"entry {entry!r} is not executable (mode {oct(entry_mode)})")
        verify_elf(zf.read(entry), manifest["target"], entry)

        if "bin/audiofilus" not in infos:
            raise RuntimeError("missing upstream bin/audiofilus binary")
        af_mode = (infos["bin/audiofilus"].external_attr >> 16) & 0o777
        if not (af_mode & 0o111):
            raise RuntimeError(f"bin/audiofilus is not executable (mode {oct(af_mode)})")
        verify_elf(zf.read("bin/audiofilus"), manifest["target"], "bin/audiofilus")

        for name in sorted(actual_files):
            if name.startswith("lib/") and ".so" in name:
                verify_elf(zf.read(name), manifest["target"], name)


def main(argv: list[str]) -> int:
    if len(argv) < 2:
        print("usage: pack.py pack|verify ...", file=sys.stderr)
        return 2
    cmd = argv[1]
    if cmd == "pack":
        if len(argv) not in (5, 7):
            print("usage: pack.py pack <gizlet.toml> <stage_dir> <dist_dir> [target tier]", file=sys.stderr)
            return 2
        toml_path, stage_dir, dist_dir = Path(argv[2]), Path(argv[3]), Path(argv[4])
        target = argv[5] if len(argv) == 7 else "aarch64-unknown-linux-gnu"
        tier = argv[6] if len(argv) == 7 else "lite"
        out = pack(toml_path, stage_dir, dist_dir, target, tier)
        print(out)
        return 0
    if cmd == "verify":
        if len(argv) != 4:
            print("usage: pack.py verify <gizlet.toml> <package.gzl>", file=sys.stderr)
            return 2
        verify(Path(argv[2]), Path(argv[3]))
        print(f"OK: {argv[3]}")
        return 0
    print(f"unknown subcommand: {cmd}", file=sys.stderr)
    return 2


if __name__ == "__main__":
    raise SystemExit(main(sys.argv))
