#!/usr/bin/env python3
"""Generates Gizlet Store art for gizlet/audiofilus.

Produces:
  - store/icon.png    (512x512 opaque full-bleed square, crisp at 64x64)
  - store/cover.png   (1920x1080 16:9 pixel-art key art, crisp at 640x360)
  - store/pattern.png (512x512 seamless transparent tile for shell & header)

Uses Audiofilus's MIT-licensed site/img/icon-256.png and site/img/logo.png
(Copyright (c) 2026 Juan Villacorta) alongside procedural pixel-art elements.
Requires ImageMagick (`magick`) only for crisp nearest-neighbor compositing,
or pure Python standard library for pixel buffers.
"""

from __future__ import annotations

import math
import struct
import subprocess
import sys
import tempfile
import zlib
from pathlib import Path

BAYER4 = [
    [0, 8, 2, 10],
    [12, 4, 14, 6],
    [3, 11, 1, 9],
    [15, 7, 13, 5],
]


def write_png(path: Path, w: int, h: int, rgba: bytes) -> None:
    stride = w * 4
    raw = bytearray((stride + 1) * h)
    for y in range(h):
        raw[y * (stride + 1)] = 0
        raw[y * (stride + 1) + 1 : (y + 1) * (stride + 1)] = rgba[y * stride : (y + 1) * stride]

    def chunk(tag: bytes, data: bytes) -> bytes:
        return struct.pack(">I", len(data)) + tag + data + struct.pack(">I", zlib.crc32(tag + data) & 0xFFFFFFFF)

    ihdr = struct.pack(">IIBBBBB", w, h, 8, 6, 0, 0, 0)
    png = b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", ihdr) + chunk(b"IDAT", zlib.compress(bytes(raw), 9)) + chunk(b"IEND", b"")
    path.write_bytes(png)


def make_icon_bg(out: Path) -> None:
    """128x128 pixel-art midnight backdrop with subtle iridescent aura, upscaled 4x -> 512x512."""
    w, h = 128, 128
    buf = bytearray(w * h * 4)
    for y in range(h):
        for x in range(w):
            dx = (x - 63.5) / 64.0
            dy = (y - 63.5) / 64.0
            dist = math.hypot(dx, dy)
            bayer = (BAYER4[y & 3][x & 3] / 16.0 - 0.5) * 0.08
            # Diagonal vaporwave pink (top-right) to mint cyan (bottom-left) glow
            diag = (dx - dy) * 0.5 + 0.5
            glow = max(0.0, 1.0 - dist * 1.15)
            t = max(0.0, min(1.0, glow + bayer))
            # Base midnight indigo #141322 -> soft violet/pink/mint center
            r0, g0, b0 = 20, 19, 34
            rc = 56 + int(68 * diag)
            gc = 42 + int(64 * (1.0 - diag))
            bc = 92 + int(32 * (1.0 - abs(diag - 0.5)))
            r = int(r0 + (rc - r0) * t * 0.85)
            g = int(g0 + (gc - g0) * t * 0.85)
            b = int(b0 + (bc - b0) * t * 0.85)
            # Subtle pixel grid dots near outer area
            if (x % 8 == 4 and y % 8 == 4) and dist > 0.52:
                r = min(255, r + 14)
                g = min(255, g + 14)
                b = min(255, b + 22)
            # Crisp 2px pixel sparkles
            if (x, y) in ((20, 22), (106, 26), (24, 102), (104, 100)):
                r, g, b = 242, 168, 206
            if (x, y) in ((19, 22), (21, 22), (20, 21), (20, 23), (105, 26), (107, 26), (106, 25), (106, 27)):
                r, g, b = 136, 228, 204
            i = (y * w + x) * 4
            buf[i : i + 4] = bytes((r, g, b, 255))
    write_png(out, w, h, bytes(buf))


def make_cover_base(out: Path) -> None:
    """480x270 pixel-art canvas (exact 4x -> 1920x1080) with Bayer gradient, EQ bars, and vinyl motif."""
    w, h = 480, 270
    buf = bytearray(w * h * 4)

    def set_px(x: int, y: int, r: int, g: int, b: int, a: int = 255) -> None:
        if 0 <= x < w and 0 <= y < h:
            i = (y * w + x) * 4
            if a == 255:
                buf[i : i + 4] = bytes((r, g, b, 255))
            else:
                inv = 255 - a
                buf[i] = (r * a + buf[i] * inv) // 255
                buf[i + 1] = (g * a + buf[i + 1] * inv) // 255
                buf[i + 2] = (b * a + buf[i + 2] * inv) // 255
                buf[i + 3] = 255

    # 1. Background Bayer-dithered dark synth gradient + subtle scanline/dot texture
    for y in range(h):
        ty = y / float(h - 1)
        for x in range(w):
            tx = x / float(w - 1)
            bayer = (BAYER4[y & 3][x & 3] / 16.0 - 0.5) * 0.06
            # Center spotlight glow
            dx = (tx - 0.5) * 1.4
            dy = (ty - 0.45) * 1.2
            spot = max(0.0, 1.0 - math.hypot(dx, dy))
            t = max(0.0, min(1.0, spot + bayer))
            r = int(16 + 26 * t + 14 * tx * (1.0 - ty))
            g = int(15 + 22 * t + 16 * (1.0 - tx) * ty)
            b = int(30 + 46 * t + 10 * ty)
            if (x % 6 == 0) and (y % 6 == 0):
                r, g, b = min(255, r + 5), min(255, g + 5), min(255, b + 8)
            set_px(x, y, r, g, b)

    # 2. 26-band pixel spectrum equalizer across bottom-center
    heights = [
        4, 6, 9, 12, 10, 15, 13, 18, 16, 11, 14, 17, 15,
        12, 16, 19, 14, 10, 13, 15, 11, 8, 10, 7, 5, 4,
    ]
    bar_w, gap, seg_h, seg_gap = 7, 3, 3, 2
    total_w = len(heights) * (bar_w + gap) - gap
    start_x = (w - total_w) // 2
    base_y = 236
    max_segs = 19
    for idx, lvl in enumerate(heights):
        bx = start_x + idx * (bar_w + gap)
        for seg in range(max_segs):
            sy = base_y - (seg + 1) * (seg_h + seg_gap)
            frac = seg / float(max_segs - 1)
            if seg < lvl:
                if frac < 0.45:
                    # Mint cyan
                    r, g, b = 104, 224, 198
                elif frac < 0.78:
                    # Lavender
                    r, g, b = 178, 164, 242
                else:
                    # Vapor pink peak
                    r, g, b = 244, 138, 184
            else:
                r, g, b = 32, 31, 52
            for yy in range(sy, sy + seg_h):
                for xx in range(bx, bx + bar_w):
                    set_px(xx, yy, r, g, b)

    # 4. Left & right decorative pixel vinyls peeking symmetrically for balanced 16:9 framing
    for cx, cy, flip in ((54, 178, False), (426, 178, True)):
        for dy in range(-44, 45):
            for dx in range(-44, 45):
                dist = math.hypot(dx, dy)
                if dist <= 43:
                    if dist < 6:
                        r, g, b = 18, 17, 32
                    elif dist < 16:
                        r, g, b = (242, 126, 176) if not flip else (112, 222, 196)
                    elif dist > 41:
                        r, g, b = 52, 50, 76
                    else:
                        groove = 1 if int(dist) % 3 == 0 else 0
                        sheen = 12 if (dx * dy > 0 and abs(dx - dy) < 16) else 0
                        base = 24 + groove * 8 + sheen
                        r, g, b = base, base, base + 12
                    set_px(cx + dx, cy + dy, r, g, b)

    # 5. Subtle pixel stars/sparkles in upper area
    sparkles = [(82, 44, (122, 226, 201)), (396, 48, (242, 142, 178)), (418, 92, (194, 176, 250)), (62, 98, (242, 142, 178))]
    for sx, sy, (sr, sg, sb) in sparkles:
        set_px(sx, sy, 255, 255, 255)
        for ox, oy in ((-1, 0), (1, 0), (0, -1), (0, 1)):
            set_px(sx + ox, sy + oy, sr, sg, sb)

    write_png(out, w, h, bytes(buf))


def make_pattern(out: Path) -> None:
    """Seamless 128x128 pixel-art motif upscaled 4x -> 512x512 transparent tile."""
    w, h = 128, 128
    buf = bytearray(w * h * 4)

    def dot(x: int, y: int, a: int = 38) -> None:
        x %= w
        y %= h
        i = (y * w + x) * 4
        buf[i : i + 4] = bytes((255, 255, 255, a))

    # Draw a tiny pixel eighth note at (ox, oy)
    def draw_note(ox: int, oy: int) -> None:
        pts = [
            (0, 5), (1, 5), (2, 5), (0, 6), (1, 6), (2, 6),
            (2, 1), (2, 2), (2, 3), (2, 4),
            (3, 1), (4, 2), (5, 2),
        ]
        for dx, dy in pts:
            dot(ox + dx, oy + dy, 44)

    # Draw a tiny pixel disc ring at (ox, oy)
    def draw_disc(ox: int, oy: int) -> None:
        for dy in range(-4, 5):
            for dx in range(-4, 5):
                d = math.hypot(dx, dy)
                if 2.8 <= d <= 4.1 or d <= 1.1:
                    dot(ox + dx, oy + dy, 40)

    # Draw a tiny 3-bar equalizer glyph at (ox, oy)
    def draw_eq(ox: int, oy: int) -> None:
        for bx, bh in ((0, 3), (2, 5), (4, 4)):
            for dy in range(bh):
                dot(ox + bx, oy + (5 - dy), 40)

    # Staggered half-drop repeat across 128x128 so 512x512 tiles seamlessly.
    for row in range(2):
        for col in range(2):
            bx = col * 64 + (32 if row == 1 else 0)
            by = row * 64
            draw_disc(bx + 16, by + 16)
            draw_note(bx + 44, by + 18)
            draw_eq(bx + 24, by + 44)
            dot(bx + 54, by + 50, 34)

    write_png(out, w, h, bytes(buf))


def main(argv: list[str]) -> int:
    if len(argv) != 3:
        print("usage: art.py <upstream_audiofilus_dir> <store_dir>", file=sys.stderr)
        return 2
    upstream = Path(argv[1])
    store = Path(argv[2])
    store.mkdir(parents=True, exist_ok=True)

    icon_src = upstream / "site/img/icon-256.png"
    logo_src = upstream / "site/img/logo.png"
    if not icon_src.is_file() or not logo_src.is_file():
        raise FileNotFoundError(f"missing upstream art in {upstream}/site/img/")

    with tempfile.TemporaryDirectory() as tmp:
        t = Path(tmp)

        # 1. store/icon.png (512x512 opaque full-bleed)
        icon_bg = t / "icon-bg.png"
        make_icon_bg(icon_bg)
        subprocess.run(
            [
                "magick",
                str(icon_bg), "-filter", "point", "-resize", "512x512!",
                "(", str(icon_src), "-filter", "point", "-resize", "368x368!", ")",
                "-gravity", "center", "-compose", "Over", "-composite",
                "-alpha", "off", "PNG24:" + str(store / "icon.png"),
            ],
            check=True,
        )

        # 2. store/cover.png (1920x1080 16:9 key art; logo.png already includes the pixel disc)
        cover_base = t / "cover-base.png"
        make_cover_base(cover_base)
        subprocess.run(
            [
                "magick",
                str(cover_base), "-filter", "point", "-resize", "1920x1080!",
                "(", str(logo_src), "-filter", "point", "-resize", "1380x336!", ")",
                "-gravity", "North", "-geometry", "+0+88", "-compose", "Over", "-composite",
                "-alpha", "off", "PNG24:" + str(store / "cover.png"),
            ],
            check=True,
        )

        # 3. store/pattern.png (512x512 seamless transparent tile)
        pat_raw = t / "pattern-128.png"
        make_pattern(pat_raw)
        subprocess.run(
            [
                "magick",
                str(pat_raw), "-filter", "point", "-resize", "512x512!",
                "PNG32:" + str(store / "pattern.png"),
            ],
            check=True,
        )

    print("Generated store/icon.png, store/cover.png, store/pattern.png")
    return 0


if __name__ == "__main__":
    raise SystemExit(main(sys.argv))
