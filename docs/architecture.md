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

- `internal/app`: resolves portable (`BuildMode=portable` / `portable` marker -> `./data`) vs. standard (`%APPDATA%` / UserConfigDir) paths, acquires the single-instance lock, wires logging/settings/media/UI, owns the MyGo window loop and tray daemon behavior, and opens folders/files via Win32 `IShellWindows` / `SHOpenFolderAndSelectItems` without spawning duplicate Explorer windows.
- `internal/media`: the whole capture domain. `ffmpeg.go` discovers binaries (`PATH` → `<exe-dir>/bin/` → `<appdata>/bin/`) and probes encoders/`-fps_mode`; `session.go` encapsulates one independent RTSP ingest/hub/preview/audio/recorder pipeline; `ingest.go` pulls RTSP once with a 15s liveness watchdog and bounded backoff; `tshub.go` fans 188-byte MPEG-TS packets to bounded subscribers with PAT/PMT caching and keyframe-aligned recorder start; `preview.go` decodes Y4M and fills the triple-buffer `FrameMailbox`; `audio.go` feeds the monitor player; `recorder.go` organizes recordings under `<stream>/<YYYY-MM-DD>/`, records crash-safe Matroska staging files remuxed to `+faststart` MP4, tracks live byte sizes via FFmpeg `-progress` and `filesize_*.go` (`GetFileSizeEx`), and runs retention pruning; `controller.go` coordinates up to 4 concurrent panes, duplicate-click focus-without-reconnect, and 15s grace-period background shedding.
- `internal/settings`: atomic `settings.json` persistence, saved RTSP presets with masked credentials, recording mode/container/segment/retention options.
- `internal/ui`: retained MyGo views. `shell.go` composes titlebar/sidebar/stage and keyboard shortcuts; `state.go` holds observable multi-pane and app state; `pane.go` renders individual video tiles with video-aligned live timestamp overlays and per-pane recording badges; `stage.go` provides drag-and-drop 1/2/4 auto-grid and fixed-anchor transport deck; `sidebar.go` provides animated collapse/expand, draggable presets, edit/delete-confirm modals, and recent recordings; `settings_dialog.go` exposes storage/data directory mode and recording/timestamp options; `theme/theme.go` is the only color/typography/motion token source.
- `internal/applog`, `internal/i18n`: bounded rotating logging and bilingual catalogs.
- `scripts/ctl`: the root-only entrypoint; it must remain the single owner of build, test, quality, packaging (standard standalone + portable zip), and commit validation.

## Core File Map (Quick Navigation)

| Area | File | Responsibility |
| --- | --- | --- |
| Entrypoint | `cmd/tiny-rtsp/main.go` | GC/heap tuning, `--version`, `app.Run()` |
| App Lifecycle | `internal/app/app.go` | Identity, single-instance lock, settings/log/UI bootstrap, tray lifecycle |
| App Paths | `internal/app/paths.go` | Standard vs. portable (`BuildMode` / marker) data, log, and recording paths |
| Explorer Reuse | `internal/app/explorer_*.go` | Reuse open Windows Explorer window/tab (`IShellWindows`) and file highlight |
| Update Handoff | `internal/app/handoff_*.go` | `--wait-pid` / `--cleanup-old` self-update handoff and `.old` cleanup |
| Tray | `internal/app/tray_icon.go` | Monochrome tray icon rendering |
| Logging | `internal/applog/rotating.go` | Size-bounded rotating log writer/logger |
| Localization | `internal/i18n/i18n.go` | `Key` type, locale lookup, `T` / `Tf` |
| Media Control | `internal/media/controller.go` | Multi-pane lifecycle, grace-period shedding, duplicate no-op, metadata rename |
| Stream Session | `internal/media/session.go` | Per-pane ingest, hub, mailbox, preview, audio, and recorder container |
| Ingest | `internal/media/ingest.go` | Single RTSP pull, liveness watchdog, audio resample sync, backoff reconnect |
| TS Fan-Out | `internal/media/tshub.go` | 188-byte TS hub, PAT/PMT cache, bounded queues, keyframe-aligned pipe |
| Preview | `internal/media/preview.go` | Y4M decode into `FrameMailbox` (I420 triple buffer) |
| Audio | `internal/media/audio.go` | Live audio monitor pipeline |
| Recorder | `internal/media/recorder.go` | `<stream>/<date>` folders, burn-in/SRT, faststart MP4 remux, live `-progress`, retention |
| Day Replay | `internal/media/playback.go` | Continuous date-grouped recording index, `ffprobe` duration cache, and coalescing live-scrub `DayPlayer` |
| Self-Updater | `internal/updater/` | GitHub Releases SemVer checker, OS proxy fallback, SHA-256 & `--version` verifier, atomic `.exe` swap + relaunch |
| Live File Size | `internal/media/filesize_*.go` | Windows `GetFileSizeEx` / POSIX `os.Stat` live byte probe |
| FFmpeg Discovery | `internal/media/ffmpeg.go` | `ffmpeg`/`ffprobe` discovery and encoder/`-fps_mode` probing |
| Y4M | `internal/media/y4m.go` | Frame parsing and rate limiting |
| Fonts | `internal/media/font.go` | OSD font discovery |
| Memory Stats | `internal/media/memstat.go` | Process RSS reporting for the UI |
| Settings | `internal/settings/settings.go` | Persistence, presets, masking, defaults |
| UI Shell | `internal/ui/shell.go` | Top-level layout, shortcuts, modals, window loop wiring |
| UI State | `internal/ui/state.go` | Observable multi-pane, modal, clock, and telemetry state |
| UI Stage | `internal/ui/stage.go` | Drag-drop 1/2/4 grid stage and fixed-anchor transport deck |
| UI Pane | `internal/ui/pane.go` | Video tile, live video-aligned timestamp overlay, per-pane REC/Close HUD |
| UI Sidebar | `internal/ui/sidebar.go` | Animated collapsible sidebar, draggable presets, edit/delete-confirm modals |
| UI Titlebar | `internal/ui/titlebar.go` | Custom chrome, multi-REC pill, and window controls |
| UI Settings | `internal/ui/settings_dialog.go` | Settings modal including data directory & mode badge |
| UI Replay | `internal/ui/replay.go` | Continuous day replay stage: stream/date selectors, scrubber, transport |
| UI Updater | `internal/ui/update.go` | Update check/download/apply controller, top banner, About & Updates panel |
| UI Tokens | `internal/ui/theme/theme.go` | Monochrome light/dark palette, typography, motion |
| UI Components | `internal/ui/components/*.go` | Buttons, switches, radio pills, modals, tooltips |
| Root Runner | `scripts/ctl/main.go` | build / test / quality / dual-package pack / commit validation |
| Icon Generation | `scripts/ctl/icons.go` | PNG/ICO/SVG assets and Windows `.syso` |

## Core Invariants

1. **Pure Go / Zero Foreign Runtimes**: Application code, build orchestration, quality checks, and packaging run strictly on the Go toolchain (`CGO_ENABLED=0`, `-tags mygo_nowebview`).
2. **Single Artifact Root (`out/`)**: Binaries (`out/bin/`), coverage (`out/coverage/`), and release archives (`out/dist/`) live only under `out/`.
3. **Version SSOT**: Root `VERSION` is injected into `tiny-rtsp/internal/app.Version` via `-ldflags`; `RELEASE_TAG` parity is enforced by the quality gate.
4. **Single-Connection Fan-Out**: Each connected stream opens exactly one RTSP pull feeding all its consumers (preview, audio, recorder); subscriber queues are bounded and never block ingest.
5. **Zero-Copy Frame Path**: Preview frames stay YUV420P (`I420`) until the GPU shader; no RGBA conversion in Go.
6. **Background Shedding with Grace Window**: Hiding/minimizing silences audio immediately and sheds preview decoders (plus idle non-recording ingests) after a 15s grace window while active recordings continue uninterrupted.
7. **Recording Outlives the View**: Closing a pane (or disconnecting) during a manual recording moves its session to a headless set that keeps the single RTSP ingest and recorder alive; only an explicit stop ends it. Reopening that stream reattaches the same session instead of opening a second pull.
8. **Staging File Is the Progress Record**: MP4 sessions write `*.recording.mkv` continuously and only a clean stop remuxes it away, so a staging file found at startup is an interrupted recording. `media/recovery.go` remuxes it into the final faststart MP4 (falling back to a playable `.mkv`) in the background at startup—new recordings use fresh timestamped names, so they never collide—and the UI reports the salvaged count; no per-second journal is needed because the media file itself carries the footage and its time range.
9. **Monochrome UI Tokens & i18n SSOT**: Colors, typography, spacing, motion, and user-facing strings are centralized; feature views never hardcode them.

