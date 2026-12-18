# Third-Party Notices and Corresponding Sources

This Gizlet OS package distributes an unmodified build of **Audiofilus** alongside a thin Gizlet OS launcher bridge and optional open-source ARM64 audio decoder libraries.

## Audiofilus (Upstream Application)

- **Author**: Juan Villacorta
- **License**: MIT License (`Copyright (c) 2026 Juan Villacorta`)
- **Upstream Source**: https://github.com/juanvillacortac/audiofilus (pinned at tag `v0.26.1`, commit `8b79a6f504a51ca1c8b2cec0efa51f60883d1531`)
- **Bundled License Files**: `licenses/LICENSE.audiofilus.txt`, `licenses/LICENSE.ayumi.txt`, `licenses/LICENSE.pt3player.txt`, `licenses/LICENSE.console-models.txt`, and SIL OFL font notices (`Tiny5`, `FusionPixel`, `Jersey10`, `Caveat`, `Noto`).

## Gizlet OS Packaging & Bridge (`gizlet/audiofilus`)

- **License**: MIT License (`Copyright (c) 2026 Gizlet`)
- **Source**: https://github.com/gizlet/audiofilus
- **Bundled License File**: `licenses/LICENSE.gizlet-audiofilus.txt`

## Bundled Optional ARM64 Audio Decoders

All shared libraries under `lib/` are loaded dynamically via `purego` and verified by SHA-256 in `upstream.env`:

| Library | License | Source & Notes |
| --- | --- | --- |
| `lib/libmpg123.so.0` | LGPL-2.1 | Debian `forky` snapshot `20261208T000000Z` (`libmpg123-0t64` `1.33.7-1`, source package `mpg123` at `https://snapshot.debian.org/archive/debian/20261208T000000Z/pool/main/m/mpg123/`). Notice in `licenses/LICENSE.libmpg123.txt`. |
| `lib/libopusfile.so.0` | BSD-3-Clause | Debian `forky` snapshot `20261208T000000Z` (`libopusfile0` `0.12-4+b4`, source package `opusfile` at `https://snapshot.debian.org/archive/debian/20261208T000000Z/pool/main/o/opusfile/`). Notice in `licenses/LICENSE.libopusfile.txt`. |
| `lib/libxmp.so.4` | LGPL-2.1-or-later | Debian `forky` snapshot `20261208T000000Z` (`libxmp4` `4.7.4-1`, source package `libxmp` at `https://snapshot.debian.org/archive/debian/20261208T000000Z/pool/main/libx/libxmp/`). Notice in `licenses/LICENSE.libxmp.txt`. |
| `lib/libfdk-aac.so.2` | Fraunhofer FDK AAC License | Upstream `audiofilus-portmaster.zip` (`v0.26.1`), built by upstream `tools/fdk-aac/build.sh`. License and upstream source URL in `licenses/LICENSE.fdk-aac.txt`. |
| `lib/libgme.so.0` | LGPL-2.1-or-later | Upstream `audiofilus-portmaster.zip` (`v0.26.1`), built by upstream `tools/libgme/build.sh`. License and upstream source URL in `licenses/LICENSE.libgme.txt`. |
| `lib/libvgmshim.so` | GPL-2.0 (aggregate of BSD-3-Clause / LGPL-2.1+ / GPL-2.0 sound cores) | Upstream `audiofilus-portmaster.zip` (`v0.26.1`), built by upstream `tools/libvgm/build.sh` (`tools/libvgm/shim.cpp` + pinned `ValleyBell/libvgm`). Full per-file license list, GPL-2.0 text, and source pointer in `licenses/LICENSE.libvgm.txt`. |
| `lib/libavshim.so` | LGPL-2.1-or-later | Upstream `audiofilus-portmaster.zip` (`v0.26.1`), built by upstream `tools/ffmpeg/build.sh` (FFmpeg 8.1.3 `--disable-everything` ASF/WMA LGPL-only + `tools/ffmpeg/shim.c`). License and source pointer in `licenses/LICENSE.ffmpeg.txt`. |
