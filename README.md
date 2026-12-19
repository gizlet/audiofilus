# Audiofilus for Gizlet OS

This repository is the **Gizlet OS packaging distribution** for **[Audiofilus](https://github.com/juanvillacortac/audiofilus)**, the pixel-art handheld music player created by **Juan Villacorta** (MIT License).

**Upstream source code is unmodified.** Every release fetches the exact pinned tag and commit of [`juanvillacortac/audiofilus`](https://github.com/juanvillacortac/audiofilus) declared in [`upstream.env`](upstream.env), compiles it cleanly with `CGO_ENABLED=0` for `linux/arm64`, and wraps it with a thin Gizlet OS launcher and background-audio bridge (`cmd/audiofilus-gizlet`).

- **Original Author**: Juan Villacorta
- **Upstream Repository**: https://github.com/juanvillacortac/audiofilus
- **Upstream Website**: https://juanvillacortac.github.io/audiofilus/
- **Pinned Upstream Version**: `v0.26.1` (`8b79a6f504a51ca1c8b2cec0efa51f60883d1531`)
- **Gizlet Store Page**: https://gizlet.io/github.com/gizlet/audiofilus

## What this wrapper adds for Gizlet OS

- **Native Gizlet OS Background Audio (`background = ["audio"]`)**: Bridges Audiofilus's local control socket to Gizlet OS's `/run/gizlet/app.sock` so **FN → Go Home and Keep Playing**, the Home dock's **Now Playing** page, Bluetooth AVRCP controls, headphone-unplug pause, and automatic audio route switching (speaker, headphones, Bluetooth, USB DAC, Cast) work natively without patching upstream code.
- **Runtime 1 Integration**: Launches upstream `bin/audiofilus` against Gizlet OS Runtime 1 (`bin/gizlet-run`, `libSDL2-2.0.so.0` KMS/DRM + EGL + OpenGL ES 3.0 + PipeWire/ALSA) while bundling pinned ARM64 optional decoders (`libmpg123`, `libopusfile`, `libxmp`, `libfdk-aac`, `libgme`, `libvgmshim`, `libavshim`) under `lib/`.
- **Non-root Portable Storage & Input**: Directs `AUDIOFILUS_HOME` to `$GIZLET_SAVE_DIR`, seeds Gizlet-friendly first-run defaults (`audio_output = "builtin"`, profile language), and resolves controller bindings via `gizlet input resolve --sh` into `SDL_GAMECONTROLLERCONFIG` (honoring `GIZLET_SWAP_AB`).
- **Store-Managed Updates**: Compiles upstream with its default `version="dev"` so the in-app GitHub self-updater stays disabled on read-only Gizlet Store installations.

## Why there is no web package (`wasm32-unknown-emscripten`)

Audiofilus is a two-process Linux handheld music player (`audiofilus` UI + background `audiofilus daemon`) that scans local filesystem directories and TF2 cards, talks over Unix domain sockets, plays audio through ALSA/SDL2, and dynamically loads native C/C++ audio decoders via `purego`. It cannot run inside a browser sandbox, so this repository ships only the Gizlet OS `aarch64-unknown-linux-gnu` package.

## Development & Build Commands

Requirements: POSIX `sh`, `curl`, `git`, `tar`, and Python 3.11+ (`PYTHON=/path/to/python3.12` on macOS if system `python3` is 3.9). The pinned Go toolchain (`1.27.4`) is downloaded and SHA-256 verified automatically into `.cache/` unless already installed locally.

```sh
./scripts/dev.sh test       # Run Go unit/integration tests and Python packer tests
./scripts/dev.sh build      # Build host audiofilus-gizlet and desktop Audiofilus
./scripts/dev.sh run        # Launch desktop Audiofilus locally (saves under .cache/dev-home)
./scripts/dev.sh package    # Reproducibly build dist/io.gizlet.audiofilus-<version>-aarch64-unknown-linux-gnu-lite.gzl
./scripts/dev.sh smoke      # Verify dist/*.gzl manifest.json, CHECKSUMS, ELF headers, and permissions
```

## Controls

| Button | Action |
| --- | --- |
| D-pad | Navigate menus, library, and equalizer |
| A | Confirm, or play/pause on Now Playing |
| B | Go back |
| X | Toggle shuffle or select folder |
| Y | Play/pause, or toggle lyrics on Now Playing |
| L1 / R1 | Previous / next track |
| L2 / R2 | Seek backward / forward |
| Start | Open context menu (More) |
| Select | Switch screens (Player, Library, Radio, Visuals, Settings) |
| FN | Gizlet OS system menu (Go Home and Keep Playing, Volume, Brightness, Quit) |

## Repository Layout

- `upstream.env` — Pinned upstream Audiofilus tag/commit, Go toolchain hashes, and optional ARM64 decoder archive hashes.
- `cmd/audiofilus-gizlet/` — Thin Go standard-library launcher and `/run/gizlet/app.sock` bridge (`bin/launch`) plus unit/lifecycle tests.
- `scripts/` — Reproducible build (`build.sh`, `toolchain.sh`), `.deb` decoder extractor (`fetch_debs.py`), deterministic `.gzl` packager/verifier (`pack.py`), and common entry point (`dev.sh`).
- `store/` — Store listing art, generator script (`art.py`), screenshots, and localized `about.*.md` pages.
- `gizlet.toml` — Gizlet Store metadata (`background = ["audio"]`).
- `NOTICE.md` & `ASSETS.md` — Third-party attribution, licenses, and corresponding source pointers.

## License

The Gizlet packaging scripts and `cmd/audiofilus-gizlet` bridge in this repository are licensed under the [MIT License](LICENSE). Audiofilus itself is © 2026 **Juan Villacorta** under the MIT License; bundled fonts and optional audio decoders retain their respective licenses as documented in [`NOTICE.md`](NOTICE.md) and [`ASSETS.md`](ASSETS.md).
