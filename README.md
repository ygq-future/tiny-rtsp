<div align="center">

<img src="assets/icons/icon-256.png" width="104" alt="TinyRTSP application icon">

# TinyRTSP

**An ultra-low-memory RTSP live viewer and 24×7 timestamped recorder for Windows, Linux and macOS.**

One RTSP pull, three consumers, zero re-encoding on ingest — built in pure Go on the
[MyGo 1.0](https://github.com/egoist/mygo) retained GPU UI engine with a minimalist
monochrome interface.

[![Release](https://img.shields.io/github/v/release/ygq-future/tiny-rtsp?sort=semver&label=release&color=111)](https://github.com/ygq-future/tiny-rtsp/releases/latest)
[![Downloads](https://img.shields.io/github/downloads/ygq-future/tiny-rtsp/total?label=downloads&color=111)](https://github.com/ygq-future/tiny-rtsp/releases)
[![License](https://img.shields.io/github/license/ygq-future/tiny-rtsp?label=license&color=111)](LICENSE)
[![Go](https://img.shields.io/github/go-mod/go-version/ygq-future/tiny-rtsp?label=go&color=111)](#tech-stack)
[![UI Engine](https://img.shields.io/badge/UI-MyGo%201.0-111?link=https%3A%2F%2Fgithub.com%2Fegoist%2Fmygo)](https://github.com/egoist/mygo)

</div>

---

## Table of contents

- [Overview](#overview)
- [Highlights](#highlights)
- [Architecture](#architecture)
- [Download & install](#download--install)
- [Usage](#usage)
- [Tech stack](#tech-stack)
- [Build from source](#build-from-source)
- [Quality gates](#quality-gates)
- [Project layout](#project-layout)
- [License](#license)
- [Acknowledgements](#acknowledgements)

---

## Overview

TinyRTSP connects to RTSP cameras or NVRs, previews up to four streams in a drag-and-drop
1 / 2 / 4 grid, and records them around the clock with a wall-clock timestamp burned into
the picture or written as a synchronised subtitle track.

The design goal is constant memory under sustained load: the RTSP feed is pulled **once**
per stream, fanned out inside a bounded MPEG-TS hub, and preview frames are handed to the
GPU as YUV420P (`I420`) — no RGBA conversion and no frame copies on the ingest path. Closing
the window to the tray or minimising it sheds the preview decoders while recording keeps
running, so a 24×7 session does the work of a recorder, not of a player.

> **Portable and standard modes.** Standard mode keeps `settings.json`, `logs/` and
> `recordings/` under `%APPDATA%\tiny-rtsp`. Drop an empty file named `portable` next to
> `TinyRTSP.exe` (the portable package already contains it) to keep everything inside
> `<exe-dir>\data\` instead.

## Highlights

| Capability | Behaviour |
| --- | --- |
| **Single-connection fan-out** | Each stream opens exactly one RTSP pull feeding preview, audio monitor and recorder through bounded non-blocking subscriber queues (< 300 KB per subscriber) with PAT/PMT caching. |
| **Zero-copy preview path** | Decoded Y4M frames are written into a triple-buffer `FrameMailbox` and uploaded as `I420` by the MyGo GPU shader — 1.5 bytes per pixel instead of 4. |
| **Background shedding** | Hiding or minimising the window silences audio immediately and tears down preview decoders (plus idle ingests) after a grace window; active recordings continue uninterrupted. |
| **Recording outlives the view** | Closing a pane during a manual recording moves the session to a headless set; the ingest and recorder stay alive, and reopening the stream reattaches the same session instead of opening a second pull. |
| **Two timestamp modes** | **Burn-in OSD** draws live `%{localtime}` text with an auto-detected hardware encoder (`h264_nvenc`, `h264_qsv`, `h264_amf`, `h264_videotoolbox`, `h264_vaapi`) or low-memory `libx264 -preset ultrafast -tune zerolatency`. **Copy + SRT** remuxes the stream untouched (`-c:v copy`) and writes a synchronised `.srt` wall-clock track. |
| **Crash-safe containers** | Fragmented MP4 (`+frag_keyframe+empty_moov+default_base_moof`) or Matroska, with optional clock-aligned segment rotation (15 / 30 / 60 min) and an optional retention cap that prunes the oldest files. |
| **Startup crash recovery** | Video streams continuously into a staging file, so every flushed second survives a crash, power loss or forced kill. The next launch remuxes leftovers into playable faststart MP4 (or keeps MKV when FFmpeg cannot remux) and reports the salvaged count. |
| **24×7 resiliency** | A 15-second liveness watchdog reconnects with bounded exponential backoff (`1s → 2s → 5s → 10s → 15s`) and flushes gracefully on stop or quit. |
| **Tuned footprint** | `debug.SetGCPercent(50)`, a 64 MiB soft heap cap, and a bounded 2 MiB rotating log keep steady-state RSS low. |
| **Continuous day replay** | Finished recordings are indexed per stream and date, probed with `ffprobe` (cached), and played as one continuous day timeline with a draggable scrubber that renders live frames while you drag, plus 1× / 2× / 4× speed and segment stepping. |
| **Self-updating** | Optional startup check against GitHub Releases, SHA-256 and `--version` verification of the download, then an atomic executable swap with `.old` backup, `--wait-pid` handoff and relaunch. Updates are refused while a recording is active. |
| **Monochrome UI & tray daemon** | Zinc dark / light / system themes, 150 ms motion, bilingual `简体中文` / `English`, saved RTSP presets with credential masking, recent recordings, native `windowsgui` binary with a custom titlebar, embedded `.ico` app icon and single-instance protection. |

## Architecture

Each stream owns one session: `ingest → TSHub → {preview, audio, recorder}`. Nothing
downstream can block the network pull, and no consumer ever opens a second RTSP connection.

```mermaid
flowchart LR
  cam["RTSP camera / NVR<br/>H.264 · H.265 · audio"] --> ingest["Ingest<br/>single pull + 15s watchdog"]
  ingest --> hub["TSHub<br/>188-byte MPEG-TS fan-out<br/>PAT/PMT cache"]
  hub --> preview["Preview decoder<br/>Y4M"]
  preview --> mailbox["FrameMailbox<br/>I420 triple buffer"]
  mailbox --> gpu["MyGo GPU<br/>Bitmap.UpdateYUV"]
  hub --> audio["Audio monitor"]
  hub --> recorder["Recorder<br/>FFmpeg"]
  recorder --> disk["faststart MP4 / MKV<br/>burn-in OSD or .srt"]
  hub -.->|"bounded queue · drop, never block"| preview
  hub -.->|"bounded queue · drop, never block"| audio
  hub -.->|"bounded queue"| recorder
```

Deeper detail — module boundaries, the core file map and the enforced invariants — lives in
[docs/architecture.md](docs/architecture.md).

## Download & install

Every release is a set of self-contained binaries compiled with `CGO_ENABLED=0`, so there is
no runtime to install and no C toolchain needed. Windows is the primary target; Linux and
macOS builds ship from the same commit.

| Artifact | Platform | Notes |
| --- | --- | --- |
| [`TinyRTSP-v1.1.0-windows-amd64.exe`](https://github.com/ygq-future/tiny-rtsp/releases/latest/download/TinyRTSP-v1.1.0-windows-amd64.exe) | Windows x64 | Standalone binary; data lives in `%APPDATA%\tiny-rtsp`. |
| [`TinyRTSP-v1.1.0-windows-amd64-portable.zip`](https://github.com/ygq-future/tiny-rtsp/releases/latest/download/TinyRTSP-v1.1.0-windows-amd64-portable.zip) | Windows x64 | The same binary plus the `portable` marker, so data stays beside the executable. |
| [`TinyRTSP-v1.1.0-linux-amd64.tar.gz`](https://github.com/ygq-future/tiny-rtsp/releases/latest/download/TinyRTSP-v1.1.0-linux-amd64.tar.gz) | Linux x64 | Contains `TinyRTSP` (mode 0755). |
| [`TinyRTSP-v1.1.0-linux-arm64.tar.gz`](https://github.com/ygq-future/tiny-rtsp/releases/latest/download/TinyRTSP-v1.1.0-linux-arm64.tar.gz) | Linux arm64 | Contains `TinyRTSP` (mode 0755). |
| [`TinyRTSP-v1.1.0-darwin-arm64.tar.gz`](https://github.com/ygq-future/tiny-rtsp/releases/latest/download/TinyRTSP-v1.1.0-darwin-arm64.tar.gz) | macOS Apple silicon | Contains `TinyRTSP` (mode 0755). |
| [`TinyRTSP-v1.1.0-darwin-amd64.tar.gz`](https://github.com/ygq-future/tiny-rtsp/releases/latest/download/TinyRTSP-v1.1.0-darwin-amd64.tar.gz) | macOS Intel | Contains `TinyRTSP` (mode 0755). |
| [`SHA256SUMS.txt`](https://github.com/ygq-future/tiny-rtsp/releases/latest/download/SHA256SUMS.txt) | — | Checksums for every artifact. |

Verify a download before running it:

```powershell
# Windows
Get-FileHash -Algorithm SHA256 .\TinyRTSP-v1.1.0-windows-amd64.exe
```

```bash
# Linux / macOS
sha256sum -c SHA256SUMS.txt --ignore-missing    # Linux
shasum -a 256 -c SHA256SUMS.txt                 # macOS
```

Extract a POSIX build and run it:

```bash
tar -xzf TinyRTSP-v1.1.0-linux-amd64.tar.gz
./TinyRTSP
```

> macOS builds are not code-signed or notarized, so Gatekeeper may require
> `xattr -d com.apple.quarantine ./TinyRTSP` (or right-click → Open).

**FFmpeg is required.** Place `ffmpeg` (and optionally `ffprobe`) in one of these, in order
of precedence:

1. `PATH`
2. `<exe-dir>/bin/`
3. `<appdata>/bin/`

## Usage

1. Launch `TinyRTSP.exe` — no console window appears.
2. Add an RTSP URL (`rtsp://<user>:<password>@<host>:554/stream`) to the sidebar and connect.
   Streams can also be dragged onto the stage to auto-arrange a 1 / 2 / 4 grid.
3. Press `R` (or the `REC` control) to start a timestamped recording. Recording settings —
   mode, container, segment length and retention cap — live in the settings dialog.
4. Click the replay icon in the titlebar to browse finished recordings by stream and date, then
   scrub or step through a whole day; **Back to Live** returns to the grid.
5. Closing the window keeps the process alive in the system tray so recordings continue;
   quit from the tray menu to stop everything.

Settings → **About & Updates** checks GitHub Releases for a newer version and can download,
verify and install it in place (refused while a recording is running).

| Shortcut | Action |
| --- | --- |
| `Space` | Pause / resume live preview, or play / pause day replay when replay is open |
| `R` | Start / stop recording (`REC`) |
| `M` | Mute / unmute the audio monitor |
| `S` | Save a full-resolution PNG snapshot |
| `Ctrl+B` / `Cmd+B` | Toggle the sidebar |
| `Ctrl+,` / `Cmd+,` | Open settings |

Recordings are organised as `<stream>\<YYYY-MM-DD>\` and can be opened from the sidebar's
recent-recordings list. Credentials are masked everywhere they are displayed.

## Tech stack

| Layer | Choice |
| --- | --- |
| Language | Go 1.27.3, `CGO_ENABLED=0`, `-tags mygo_nowebview` |
| UI engine | [MyGo 1.0](https://github.com/egoist/mygo) retained-mode GPU UI (`v1.0.0-beta.11`) |
| Media | External `ffmpeg` / `ffprobe` (hardware encoders auto-probed) |
| Localisation | Strongly-typed `zh-CN` / `en-US` catalogs (`internal/i18n`) |
| Design tokens | Single monochrome token source (`internal/ui/theme`) |
| Build & packaging | Pure-Go runner `scripts/ctl` (`build`, `test`, `quality`, `pack`, `icons`) |
| CI / release | GitHub Actions on `windows-latest` |

## Build from source

Requires Go 1.27.3+ (no C compiler).

```bash
go mod download                                   # restore locked dependencies
go run ./scripts/ctl build                        # out/bin/TinyRTSP.exe (VERSION injected)
go run ./scripts/ctl test                         # tests + coverage -> out/coverage/
go run ./scripts/ctl icons                        # regenerate PNG/ICO/SVG + Windows .syso resources
go run ./scripts/ctl pack                         # standalone exe + portable zip + SHA256SUMS -> out/dist/
go run ./scripts/ctl quality                      # unified gate: format, mod, vet, lsp, lint, test, build, version
```

Enable the local hooks after cloning:

```bash
git config core.hooksPath .githooks   # pre-commit: full quality gate · commit-msg: Conventional Commits
```

## Quality gates

The single quality gate is the contract for every change, and CI runs the same stages on
`windows-latest` for both pull requests and release tags:

| Stage | Enforcement |
| --- | --- |
| `format` | `gofmt` clean |
| `mod` | `go.mod` / `go.sum` tidy and consistent |
| `vet` | `go vet` |
| `lsp` | `gopls v0.23.0` diagnostics |
| `lint` | `golangci-lint v2.15.0` |
| `test` | unit, UI and real-FFmpeg integration tests with coverage |
| `build` | native Windows GUI build (`windowsgui`) |
| `version` | `VERSION`, `RELEASE_TAG` and binary `--version` parity |

See [docs/quality.md](docs/quality.md) for the coverage matrix and debt policy.

## Project layout

```text
tiny-rtsp/
├── cmd/tiny-rtsp/     # entrypoint: runtime tuning, --version, app bootstrap
├── internal/
│   ├── app/           # identity, single-instance lock, paths, tray, explorer integration
│   ├── applog/        # bounded rotating log writer
│   ├── i18n/          # zh-CN / en-US catalogs
│   ├── media/         # FFmpeg discovery, ingest, TS hub, preview, audio, recorder, day replay
│   ├── settings/      # settings.json, presets, credential masking
│   ├── updater/       # GitHub Releases check, SHA-256 verify, atomic self-replace
│   └── ui/            # shell, stage, panes, sidebar, dialogs, components, theme, assets
├── scripts/ctl/       # pure-Go build / test / quality / packaging runner
├── docs/              # architecture, quality, ADR and task notes
├── out/               # [gitignored] bin/, coverage/, dist/
└── VERSION            # canonical version SSOT
```

## License

Released under the [MIT License](LICENSE). Copyright © 2026 ygq-future.

## Acknowledgements

- [MyGo](https://github.com/egoist/mygo) — pure-Go retained GPU UI engine.
- [FFmpeg](https://ffmpeg.org/) — ingest, encoding, remuxing and OSD rendering.
- [tiny-cut](https://github.com/ygq-future/tiny-cut) — the minimalist monochrome design language this interface follows.
