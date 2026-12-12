# TinyRTSP

**Ultra-low-memory RTSP live stream viewer and 24×7 background timestamp recorder.**

Built with pure Go (`CGO_ENABLED=0`, `-tags mygo_nowebview`) using the [MyGo 1.0](https://github.com/egoist/mygo) retained GPU UI engine and FFmpeg, styled in the minimalist black-and-white monochrome design language of [ygq-future/tiny-cut](https://github.com/ygq-future/tiny-cut).

---

## Features

- **Single-Connection Fan-Out Architecture** — Pulls the RTSP feed once (zero video re-encoding on ingest) into a Go 188-byte MPEG-TS hub (`TSHub`) with PAT/PMT caching and bounded non-blocking subscriber queues (<300 KB per subscriber).
- **Ultra-Low Memory Footprint** —
  - Triple-buffer zero-allocation `FrameMailbox` handing YUV420P (`I420`) frames straight to MyGo 1.0's GPU `Bitmap.UpdateYUV` shader conversion (1.5 bytes/pixel instead of 4 bytes/pixel RGBA).
  - Automatic background shedding: closing a stream view (or minimizing to the system tray) tears down the preview video/audio decoders and returns buffer memory to the OS while recording keeps running uninterrupted; reconnecting that stream reattaches its still-running recording.
  - Tuned Go GC (`debug.SetGCPercent(50)`) and 64 MiB soft heap cap (`debug.SetMemoryLimit(64 << 20)`), plus bounded 2 MiB rotating logs.
- **Timestamped Recording Modes** —
  - **Burn-in OSD (Default)**: Burns live wall-clock timestamps (`drawtext` `%{localtime}`) into video frames with auto-detected hardware encoders (`h264_nvenc`, `h264_qsv`, `h264_amf`, `h264_videotoolbox`, `h264_vaapi`) or low-memory `libx264` (`-preset ultrafast -tune zerolatency`).
  - **Zero-Transcode Copy + SRT**: Remuxes `-c:v copy` directly to disk with a synchronized companion `.srt` wall-clock subtitle track.
- **Crash-Safe Containers & Segmentation** — Fragmented MP4 (`+frag_keyframe+empty_moov+default_base_moof`) or Matroska (`MKV`) with optional clock-aligned segment rotation (`15m` / `30m` / `60m`) and optional retention cap auto-pruning.
- **Startup Crash Recovery** — Video streams continuously into a crash-safe staging file, so every flushed second survives a crash, power loss or forced kill. On the next launch the leftover staging files are remuxed into playable MP4 (or kept as MKV when FFmpeg cannot remux) and reported with a notification instead of staying invisible.
- **24×7 Resiliency** — 15-second liveness watchdog with bounded exponential backoff reconnect (`1s → 2s → 5s → 10s → 15s`) and graceful stdin flush on stop/quit.
- **Minimalist Monochrome UI & Tray Daemon** — `tiny-cut`-style zinc Dark / Light / System themes with smooth 150ms animations (sliding radio pills, animated switches, animated modals, keyboard shortcut tooltips), bilingual `简体中文` / `English`, saved RTSP presets (with credential masking), recent recordings list, native Windows GUI binary (`-H=windowsgui` with no `cmd` window), embedded `.ico`/`.syso` app icon, and single-instance protection.

---

## Keyboard Shortcuts

| Shortcut | Action |
| --- | --- |
| `Space` | Pause / Resume live preview (recording unaffected) |
| `R` | Start / Stop recording (`REC`) |
| `M` | Mute / Unmute live audio monitor |
| `S` | Save full-resolution PNG snapshot |
| `Ctrl+B` / `Cmd+B` | Toggle sidebar |
| `Ctrl+,` / `Cmd+,` | Open settings dialog |

---

## Requirements

- **FFmpeg** (`ffmpeg` and optionally `ffprobe`) available in `PATH`, `<exe-dir>/bin/`, or `<appdata>/bin/`.
- **Go 1.27.3+** to build from source (`CGO_ENABLED=0`, no C compiler needed).

---

## Build & Test

```bash
# Restore locked dependencies
go mod download

# Build the native Windows GUI binary into out/bin/ (VERSION injected via -ldflags)
go run ./scripts/ctl build

# Run unit, UI, and real FFmpeg integration tests (coverage -> out/coverage/)
go run ./scripts/ctl test

# Regenerate monochrome PNG, ICO, embedded UI assets, and Windows .syso icon resources
go run ./scripts/ctl icons

# Package standalone exe + portable zip + SHA256SUMS into out/dist/
go run ./scripts/ctl pack

# Unified Quality Gate: format, mod, vet, gopls, golangci-lint, tests, build, version parity
go run ./scripts/ctl quality
```

Quality tooling is pinned to `gopls v0.23.0` and `golangci-lint v2.15.0` (see [docs/quality.md](docs/quality.md)). Enable local hooks after cloning:

```bash
git config core.hooksPath .githooks   # pre-commit: full quality gate; commit-msg: Conventional Commits
```

> **Portable Mode**: Place an empty `portable` file next to the `TinyRTSP.exe` executable to store `settings.json`, `logs/`, and `recordings/` inside `<exe-dir>/data/`.
