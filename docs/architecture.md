# tiny-rtsp Architecture

`tiny-rtsp` is an ultra-low-memory Windows x64 RTSP live stream viewer and 24×7 background timestamp recorder built in pure Go (`github.com/egoist/mygo` native GPU UI) backed by external `ffmpeg` / `ffprobe`.

## Repository Topology

```text
tiny-rtsp/
├── cmd/tiny-rtsp/       # Executable entrypoint (runtime tuning, --version, app bootstrap)
├── internal/
│   ├── app/             # Identity, single-instance lock, path resolution, tray lifecycle, tray icon
│   ├── applog/          # Bounded rotating log writer and leveled logger
│   ├── i18n/            # zh-CN / en-US strongly-typed localization catalogs
│   ├── media/           # FFmpeg discovery, TS hub, RTSP ingest, preview, audio monitor, recorder
│   ├── settings/        # settings.json load/save, RTSP presets, credential masking
│   └── ui/              # MyGo shell, stage, sidebar, titlebar, settings dialog, components, theme, assets
├── scripts/ctl/         # Native Go root runner (build, test, quality, pack, icons, commit validation)
├── docs/                # architecture.md, quality.md, adr/, tasks/
├── .githooks/           # Local Git hook shims (pre-commit, commit-msg)
├── .github/             # CI & Release workflows + release-note template
├── out/                 # [GITIGNORED] Single output root (bin/, coverage/, dist/)
└── VERSION              # Canonical application version SSOT
```

## Module Boundaries

- `internal/app`: resolves portable vs. `%LOCALAPPDATA%` paths, acquires the single-instance lock, wires logging/settings/media/UI, owns the MyGo window loop and tray daemon behavior (background shedding keeps recording alive).
- `internal/media`: the whole capture domain. `ffmpeg.go` discovers binaries (`PATH` → `<exe-dir>/bin/` → `<appdata>/bin/`); `ingest.go` pulls RTSP once with a 15s liveness watchdog and bounded backoff; `tshub.go` fans 188-byte MPEG-TS packets to bounded subscribers with PAT/PMT caching; `preview.go` decodes Y4M and fills the triple-buffer `FrameMailbox`; `audio.go` feeds the monitor player; `recorder.go` drives burn-in (`drawtext`) or copy+SRT recording with fragmented MP4/MKV, segmentation, retention pruning; `controller.go` owns lifecycle and memory shedding.
- `internal/settings`: atomic `settings.json` persistence, saved RTSP presets with masked credentials, recording mode/container/segment/retention options.
- `internal/ui`: retained MyGo views. `shell.go` composes titlebar/sidebar/stage and keyboard shortcuts; `state.go` holds observable UI state; `theme/theme.go` is the only color/typography/motion token source; `components/` holds reusable controls; `assets/` and `icons/` embed images and SVG icons.
- `internal/applog`, `internal/i18n`: bounded rotating logging and bilingual catalogs.
- `scripts/ctl`: the root-only entrypoint; it must remain the single owner of build, test, quality, packaging, and commit validation.

## Core File Map (Quick Navigation)

| Area | File | Responsibility |
| --- | --- | --- |
| Entrypoint | `cmd/tiny-rtsp/main.go` | GC/heap tuning, `--version`, `app.Run()` |
| App Lifecycle | `internal/app/app.go` | Identity, single-instance lock, settings/log/UI bootstrap, tray lifecycle |
| App Paths | `internal/app/paths.go` | Portable-mode data dir vs. AppData, log/recording/settings paths |
| Tray | `internal/app/tray_icon.go` | Monochrome tray icon rendering |
| Logging | `internal/applog/rotating.go` | Size-bounded rotating log writer/logger |
| Localization | `internal/i18n/i18n.go` | `Key` type, locale lookup, `T` / `Tf` |
| Media Control | `internal/media/controller.go` | Ingest/preview/recorder lifecycle and memory shedding |
| Ingest | `internal/media/ingest.go` | Single RTSP pull, liveness watchdog, backoff reconnect |
| TS Fan-Out | `internal/media/tshub.go` | 188-byte TS hub, PAT/PMT cache, bounded subscriber queues |
| Preview | `internal/media/preview.go` | Y4M decode into `FrameMailbox` (I420 triple buffer) |
| Audio | `internal/media/audio.go` | Live audio monitor pipeline |
| Recorder | `internal/media/recorder.go` | Burn-in / copy+SRT recording, segmentation, retention, SRT writer |
| FFmpeg Discovery | `internal/media/ffmpeg.go` | `ffmpeg`/`ffprobe` resolution and capability probing |
| Y4M | `internal/media/y4m.go` | Frame parsing and rate limiting |
| Fonts | `internal/media/font.go` | OSD font discovery |
| Memory Stats | `internal/media/memstat.go` | Process RSS reporting for the UI |
| Settings | `internal/settings/settings.go` | Persistence, presets, masking, defaults |
| UI Shell | `internal/ui/shell.go` | Top-level layout, shortcuts, window loop wiring |
| UI State | `internal/ui/state.go` | Observable app/preview/recording state |
| UI Stage | `internal/ui/stage.go` | Live preview surface and overlays |
| UI Sidebar | `internal/ui/sidebar.go` | Presets, recording controls, recent recordings |
| UI Titlebar | `internal/ui/titlebar.go` | Custom chrome and window controls |
| UI Settings | `internal/ui/settings_dialog.go` | Settings modal |
| UI Tokens | `internal/ui/theme/theme.go` | Monochrome light/dark palette, typography, motion |
| UI Components | `internal/ui/components/*.go` | Buttons, switches, radio pills, modals, tooltips |
| Root Runner | `scripts/ctl/main.go` | build / test / quality / pack / commit validation |
| Icon Generation | `scripts/ctl/icons.go` | PNG/ICO/SVG assets and Windows `.syso` |

## Core Invariants

1. **Pure Go / Zero Foreign Runtimes**: Application code, build orchestration, quality checks, and packaging run strictly on the Go toolchain (`CGO_ENABLED=0`, `-tags mygo_nowebview`).
2. **Single Artifact Root (`out/`)**: Binaries (`out/bin/`), coverage (`out/coverage/`), and release archives (`out/dist/`) live only under `out/`.
3. **Version SSOT**: Root `VERSION` is injected into `tiny-rtsp/internal/app.Version` via `-ldflags`; `RELEASE_TAG` parity is enforced by the quality gate.
4. **Single-Connection Fan-Out**: One RTSP pull feeds all consumers; subscriber queues are bounded and never block ingest.
5. **Zero-Copy Frame Path**: Preview frames stay YUV420P (`I420`) until the GPU shader; no RGBA conversion in Go.
6. **Background Shedding**: Tray/background mode releases preview decoders and buffers while recording keeps running.
7. **Monochrome UI Tokens & i18n SSOT**: Colors, typography, spacing, motion, and user-facing strings are centralized; feature views never hardcode them.
