import io
import json
import lzma
import struct
import tarfile
import tempfile
import unittest
import zipfile
from pathlib import Path

import fetch_debs
import pack


def fake_aarch64_elf() -> bytes:
    # Minimal 64-byte ELF64 header with ET_EXEC (2) and EM_AARCH64 (183).
    hdr = bytearray(64)
    hdr[0:4] = b"\x7fELF"
    hdr[4] = 2  # 64-bit
    hdr[5] = 1  # little-endian
    hdr[6] = 1  # version
    struct.pack_into("<HH", hdr, 16, 2, 183)
    return bytes(hdr)


def make_fake_deb(soname: str, real_name: str, so_bytes: bytes, copyright_bytes: bytes) -> bytes:
    tar_buf = io.BytesIO()
    with tarfile.open(fileobj=tar_buf, mode="w:") as tf:
        info = tarfile.TarInfo(f"./usr/lib/aarch64-linux-gnu/{real_name}")
        info.size = len(so_bytes)
        tf.addfile(info, io.BytesIO(so_bytes))

        link = tarfile.TarInfo(f"./usr/lib/aarch64-linux-gnu/{soname}")
        link.type = tarfile.SYMTYPE
        link.linkname = real_name
        tf.addfile(link)

        doc = tarfile.TarInfo("./usr/share/doc/testpkg/copyright")
        doc.size = len(copyright_bytes)
        tf.addfile(doc, io.BytesIO(copyright_bytes))

    xz_bytes = lzma.compress(tar_buf.getvalue())
    header = (
        f"{'data.tar.xz':<16}"
        f"{'0':<12}"
        f"{'0':<6}"
        f"{'0':<6}"
        f"{'100644':<8}"
        f"{len(xz_bytes):<10}"
        "`\n"
    ).encode("ascii")
    out = b"!<arch>\n" + header + xz_bytes
    if len(xz_bytes) % 2 == 1:
        out += b"\n"
    return out


class TestPackaging(unittest.TestCase):
    def test_pack_and_verify_deterministic(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            toml_path = root / "gizlet.toml"
            toml_path.write_text(
                '\n'.join(
                    [
                        'id = "io.gizlet.audiofilus"',
                        'name = "Audiofilus"',
                        'version = "0.26.1.1"',
                        'kind = "app"',
                        'category = "app"',
                        'subcategories = ["media"]',
                        'description = "Pixel-art music player by Juan Villacorta with background audio support."',
                        'color = "#1A192C"',
                        'license = "MIT"',
                        'runtime = 1',
                        'icon = "store/icon.png"',
                        'background = ["audio"]',
                        '',
                        '[[packages]]',
                        'target = "aarch64-unknown-linux-gnu"',
                        'tier = "lite"',
                        'entry = "bin/launch"',
                    ]
                )
                + "\n",
                encoding="utf-8",
            )

            stage = root / "stage"
            (stage / "bin").mkdir(parents=True)
            (stage / "lib").mkdir(parents=True)
            elf = fake_aarch64_elf()
            for name in ("bin/launch", "bin/audiofilus"):
                p = stage / name
                p.write_bytes(elf)
                p.chmod(0o755)
            (stage / "lib/libmpg123.so.0").write_bytes(elf)
            (stage / "icon.png").write_bytes(b"\x89PNG\r\n\x1a\n")

            dist1 = root / "dist1"
            dist2 = root / "dist2"
            gzl1 = pack.pack(toml_path, stage, dist1, "aarch64-unknown-linux-gnu", "lite")
            gzl2 = pack.pack(toml_path, stage, dist2, "aarch64-unknown-linux-gnu", "lite")
            self.assertEqual(gzl1.read_bytes(), gzl2.read_bytes())

            pack.verify(toml_path, gzl1)
            with zipfile.ZipFile(gzl1, "r") as zf:
                manifest = json.loads(zf.read("manifest.json"))
                self.assertEqual(manifest["background"], ["audio"])
                self.assertEqual(manifest["entry"], "bin/launch")

    def test_extract_deb_resolves_symlink(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            deb = root / "libmpg123.deb"
            elf = fake_aarch64_elf()
            deb.write_bytes(make_fake_deb("libmpg123.so.0", "libmpg123.so.0.49.4", elf, b"LGPL-2.1"))
            lib_out = root / "out/libmpg123.so.0"
            lic_out = root / "out/LICENSE.libmpg123.txt"
            fetch_debs.extract_soname_and_copyright(deb, "libmpg123.so.0", lib_out, lic_out)
            self.assertEqual(lib_out.read_bytes(), elf)
            self.assertEqual(lic_out.read_bytes(), b"LGPL-2.1")


if __name__ == "__main__":
    unittest.main()
