# AGENTS.md

Rules for coding agents working on `gizlet/audiofilus`. See [README.md](README.md) for architecture, controls, and build commands.

## Core Invariants

- **Never modify upstream Audiofilus code.** Upstream (`https://github.com/juanvillacortac/audiofilus`) is pinned by exact tag and commit SHA in `upstream.env` and compiled unmodified. All Gizlet OS integration lives in `cmd/audiofilus-gizlet/` and `scripts/`.
- **Preserve original author attribution.** Credit **Juan Villacorta** and link to `https://github.com/juanvillacortac/audiofilus` in `README.md`, `store/about.*.md`, `NOTICE.md`, `ASSETS.md`, and `gizlet.toml` (`[links].website`), and keep every upstream license file inside built `.gzl` packages.
- **Keep `background = ["audio"]` consistent** between `gizlet.toml` and `manifest.json` written by `scripts/pack.py`.
- **Keep `version` in `gizlet.toml` plain** (upstream version plus packaging revision, e.g. `0.26.1.1`, with no `-` or `+` suffix). CI (`gizlet/.github/.github/actions/version@latest`) writes the full release version before `./scripts/dev.sh package`.
- **No symlinks inside `.gzl` packages**, and no copyrighted commercial music or album artwork in the repository or Store screenshots.

## Verification

Before committing or pushing:

```sh
./scripts/dev.sh test
./scripts/dev.sh package
./scripts/dev.sh smoke
```

Also run `check-project.py` from `gizlet/skill` against the repository root to verify `gizlet.toml`, Store art dimensions, `background`, and CI workflow rules.

## Updating Upstream Audiofilus

1. Update `AUDIOFILUS_VERSION`, `AUDIOFILUS_COMMIT`, `AUDIOFILUS_PORTMASTER_URL`, and `AUDIOFILUS_PORTMASTER_SHA256` in `upstream.env`.
2. Update `version` in `gizlet.toml` (e.g. `0.27.0.1`) and `README.md` / `NOTICE.md` / `store/about.*.md`.
3. Run `./scripts/dev.sh test`, `./scripts/dev.sh package`, and `./scripts/dev.sh smoke`, and verify reproducibility and device playback.
