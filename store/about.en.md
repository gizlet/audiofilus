# Audiofilus

**Audiofilus** is a pixel-art music player built for handhelds by **Juan Villacorta** ([github.com/juanvillacortac/audiofilus](https://github.com/juanvillacortac/audiofilus)), packaged for **Gizlet OS** with native background audio integration and unmodified upstream application code.

## Highlights

- **Keep listening while you game**: Start any track, press **FN**, and pick **Go Home and Keep Playing**. Music continues cleanly in the background while you browse the Launcher or play games, with full play/pause, skip, seek, queue, album art, and Bluetooth AVRCP control from the FN menu and Home dock's **Now Playing** page.
- **Wide format support out of the box**: Plays FLAC, MP3 (low-CPU native `libmpg123`), Opus (`libopusfile`), AAC/M4A/M4B (`libfdk-aac`), ALAC, Ogg Vorbis, WAV, AIFF, WMA (`libavshim`), DSD, tracker modules (`libxmp`), C64 SID / AY / YM / PT3, and classic console soundtracks (`libgme` & `libvgm`).
- **Audiophile DSP & visuals**: Gapless playback, 10-band equalizer with AutoEQ profiles, ReplayGain, crossfade, headphone crossfeed, synchronized LRC lyrics, customizable neon cassette deck view, and MilkDrop-style pixel visualizers.
- **Beyond local files**: Browse music on your handheld or TF2 card (`/home/Music`, `/media`), tune in to internet radio and podcasts, connect to Subsonic / Navidrome / Jellyfin servers, cast to Chromecast/DLNA/MPD, or compose in the built-in LSDJ-style tracker.
- **21 interface languages**: Automatically follows your Gizlet OS profile language (including English, Simplified Chinese, Traditional Chinese, Japanese, Spanish, and more).

## Tips for Gizlet OS

- On first launch, choose your music folder (such as `/home/Music` or your TF2 card under `/media`).
- Press **FN → Go Home and Keep Playing** to minimize Audiofilus to the background; open it again from the dock's **Now Playing** icon or the Apps shelf to return immediately.
- Unplugging headphones or disconnecting a Bluetooth speaker automatically pauses playback, and switching between speaker, headphones, Bluetooth, or USB DAC re-routes audio automatically through Gizlet OS.

## Credits & Attribution

- **Original Author & Upstream Project**: **Juan Villacorta** — [github.com/juanvillacortac/audiofilus](https://github.com/juanvillacortac/audiofilus) · [Website](https://juanvillacortac.github.io/audiofilus/) (MIT License)
- **Gizlet OS Packaging**: Unmodified upstream release `v0.26.1` built from source with a thin Gizlet OS background-audio bridge and bundled open-source ARM64 audio decoders. See `NOTICE.md` and `licenses/` inside the package for full license notices.
