# AGENTS.md

`tiny-rtsp` is an ultra-low-memory Windows x64 RTSP live viewer and 24×7 timestamp recorder built with pure Go (`github.com/egoist/mygo` native GPU UI) and external `ffmpeg` / `ffprobe`.

## Canonical Commands
- Sync Dependencies: `go mod download`
- Build Binary: `go run ./scripts/ctl build` (outputs to `out/bin/tiny-rtsp.exe`)
- Run Tests: `go run ./scripts/ctl test` (coverage written to `out/coverage/coverage.out`)
- Single Package Test: `go test -count=1 ./internal/<pkg>`
- Single Quality Stage: `go run ./scripts/ctl quality --stage <format|mod|vet|lsp|lint|test|build|version>`
- Package Release Zip: `go run ./scripts/ctl pack` (outputs to `out/dist/`)
- **Unified Quality Gate**: `go run ./scripts/ctl quality`

## Repository Topology & Hard Invariants
- **Root Markdown Policy**: Keep ONLY `README.md` and `AGENTS.md` at the repository root. Place all architecture, quality, ADR, and task docs strictly under `docs/` (`docs/architecture.md`, `docs/quality.md`, `docs/adr/`, `docs/tasks/`). Never create hidden planning dot-directories.
- **Unified `out/` Artifact Root**: Route ALL binaries (`out/bin/`), coverage (`out/coverage/`), and release archives (`out/dist/`) strictly inside `out/`. Never run bare `go build` dropping executables at the root.
- **Zero Foreign Runtimes**: All build, quality, packaging, and commit-validation automation stays in pure Go (`scripts/ctl/`). Never introduce Node, Python, or per-subdirectory `.ps1`/`.bat`/`.sh` scripts.
- **Version SSOT**: Root `VERSION` is the single source of truth; build injects it via `-ldflags` into `tiny-rtsp/internal/app.Version` and `ctl quality --stage version` enforces parity (`RELEASE_TAG`, binary `--version`).
- **Single-Connection Fan-Out**: Ingest the RTSP feed exactly once into `media.TSHub`; preview, audio monitor, and recorder consume bounded non-blocking subscriber queues. Never open a second RTSP pull for a consumer.
- **Zero-Copy Frame Path**: Hand YUV420P (`I420`) frames to MyGo via the triple-buffer `FrameMailbox`; never convert frames to RGBA on the ingest path.
- **Background Shedding**: Closing/minimizing to the tray must tear down preview video/audio decoders while recording continues uninterrupted.
- **UI Tokens, Monochrome Aesthetic & i18n SSOT**: Never hardcode hex colors, typography, spacing, animation durations, or raw user-facing text in feature views. Always consume centralized constants from `internal/ui/theme` and strongly-typed keys from `internal/i18n`. All accents, active states, focus rings, switches, and selections stay strictly monochrome black/white/neutral zinc.

## Code Retrieval (XERJ)
- XERJ prefix: `"trtsp"`
- **Module Navigation**: Before reading source files across a feature, check the Core File Map in [docs/architecture.md](docs/architecture.md) to jump straight to the owning file; keep the map updated when adding core modules or splitting large files.
- **Targeted Reading for Large Files (>500 lines)**: Never read large `.go` files end-to-end in 700–800 line chunks. First use a bare `read` (declarations skeleton) or `xerj_def` / `grep` to locate the target symbol and line range, then read only the specific function/block needed.

## Coding & Completion Gate
- Write behavioral tests at public interfaces/seams for every new capability or bug fix.
- During iteration, run narrow checks (`go test -count=1 ./internal/<pkg>` or `go run ./scripts/ctl quality --stage <name>`) instead of repeating the full Quality Gate after every edit. Run `go run ./scripts/ctl quality` **once** on the final tree before handoff (or let the `pre-commit` hook run it once during commit—do not run it manually right before `git commit` if `pre-commit` already enforces the full gate). See [docs/quality.md](docs/quality.md) for the full coverage matrix and debt policy.
- Re-sync XERJ (`xerj autoindex . --prefix trtsp --no-graph --code-analyzer code --yes`) after edits and execute `post-impl` convergence before yielding. Never suppress diagnostics or use `--no-verify`.
