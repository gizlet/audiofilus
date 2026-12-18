# Audiofilus

**Audiofilus** 是由原作者 **Juan Villacorta**（[github.com/juanvillacortac/audiofilus](https://github.com/juanvillacortac/audiofilus)）打造的像素风掌机音乐播放器。本发行版在不修改上游应用代码的前提下将其打包适配至 **质子 OS（Gizlet OS）**，并原生接入系统后台播放能力。

## 主要特性

- **边玩游戏边听歌（原生后台播放）**：播放任意曲目后，按 **FN** 键选择 **「回主页，继续播放」**，音乐就会在后台持续播放；你可以在桌面 **正在播放（Now Playing）**、FN 系统菜单以及蓝牙耳机按键中直接暂停/继续、切歌、拖动进度、查看队列与专辑封面。
- **开箱即用的全格式解码**：支持 FLAC、MP3（内置原生 `libmpg123` 低功耗解码）、Opus（`libopusfile`）、AAC/M4A/M4B（`libfdk-aac`）、ALAC、Ogg Vorbis、WAV、AIFF、WMA（`libavshim`）、DSD、Tracker 模块（`libxmp`）、C64 SID / AY / YM / PT3 以及经典游戏机原声音乐（`libgme` 与 `libvgm`）。
- **发烧级音效与像素视觉**：无缝切歌（Gapless）、10 段均衡器与耳机 AutoEQ 配置、ReplayGain 响度均衡、淡入淡出、耳机 Crossfeed、同步滚动 LRC 歌词、可自定义霓虹磁带机外观，以及多款 MilkDrop 风格像素可视化效果。
- **本地与网络曲库兼备**：支持浏览机身与 TF2 扩展卡目录（`/home/Music`、`/media`），内置网络电台、播客、Subsonic / Navidrome / Jellyfin 音乐服务器、Chromecast/DLNA/MPD 投送以及 LSDJ 风格像素音序器。
- **原生多语言支持**：自动跟随质子 OS 系统语言（支持简体中文、繁体中文、英语、日语、西班牙语等 21 种语言）。

## 质子 OS 使用小贴士

- 首次打开时，使用方向键与 **A / X** 选择存放音乐的目录（例如 `/home/Music` 或 TF2 卡 `/media` 下的文件夹）。
- 播放时按 **FN → 回主页，继续播放** 即可切入后台；点击主页底栏的「正在播放」或再次打开应用即可无缝回到界面。
- 拔出耳机或断开蓝牙音箱时会自动暂停，在扬声器、有线耳机、蓝牙音箱与 USB DAC 之间切换时音频会自动重连。

## 原作者与版权署名

- **原作者与上游项目**：**Juan Villacorta** — [github.com/juanvillacortac/audiofilus](https://github.com/juanvillacortac/audiofilus) · [项目官网](https://juanvillacortac.github.io/audiofilus/)（MIT License）
- **质子 OS 发行包装**：基于上游 `v0.26.1` 源码零修改构建，外层仅附加轻量 Gizlet OS 后台音频桥接启动器与开源 ARM64 音频解码库。完整第三方许可证与源码来源详见包内 `NOTICE.md` 与 `licenses/` 目录。
