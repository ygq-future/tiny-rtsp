# Quality Contract & Gate (`tiny-rtsp`)

## Canonical Quality Gate Command

```powershell
go run ./scripts/ctl quality
```

Single-stage execution (for fast iteration):

```powershell
go run ./scripts/ctl quality --stage <format|mod|vet|lsp|lint|test|build|version>
```

Output follows **quiet-on-success** hygiene: passing stages print one-line `[PASS]` markers; any failure (or `--verbose`) dumps full captured `stdout`/`stderr` and exits nonzero.

---

## Prerequisites & Pinned Toolchain

- **Go**: `go.mod` (`1.27.x`, auto-managed via Go toolchain directive)
- **gopls**: `v0.23.0` (local LSP batch analyzer)
- **golangci-lint**: `v2.15.0` (configured via `.golangci.yml` v2 schema)
- **Local Git Hooks Activation** (after fresh clone):
  ```powershell
  git config core.hooksPath .githooks
  ```

### Version Selection Evidence (Web Search Recorded: 2026-12-12)

| Tool / Dependency | Host Installed | Latest Stable Candidate | Primary Source | Selection & Retention Basis |
| :--- | :--- | :--- | :--- | :--- |
| `github.com/egoist/mygo` | `v1.0.0-beta.11` | `v1.0.0-beta.11` | `go.sum` / https://github.com/egoist/mygo | Declared by `go.mod`; not changed by this quality setup. |
| `gopls` | `v0.23.0` | `v0.25.0` tag (2026-12-11) / `v0.24.0` (2026-10-15) | https://github.com/golang/tools/releases | Retained `v0.23.0` for local/CI parity with the established sibling quality baseline (`tiny-cut`). The `v0.25.0` tag is still labeled "expected Jan 2027" in the official release notes; `v0.24.0` is the concrete upgrade candidate for a dedicated tooling change. |
| `golangci-lint` | `v2.15.0` | `v2.16.0` (2026-12-09) | https://golangci-lint.run/docs/product/changelog / https://github.com/golangci/golangci-lint/releases/tag/v2.16.0 | Retained `v2.15.0` (built with `go1.27.4`) for host/CI parity; `v2.16.0` is a three-day-old release scheduled for the next tooling update. |

---

## Capability Coverage Matrix

| Capability | Provider / Config | Command / Task | Scope | Enforcement Phase / Severity | Status / Evidence |
| :--- | :--- | :--- | :--- | :--- | :--- |
| Formatting check | `gofmt -l` | `ctl quality --stage format` | All owned `*.go` files | Pre-commit & CI / Error (non-mutating) | Verified; failure probe exits 1 |
| Dependency / manifest consistency | `go mod verify` + `go mod tidy -diff` | `ctl quality --stage mod` | `go.mod`, `go.sum` | Pre-commit & CI / Error (non-mutating) | Verified |
| Syntax / compile / type check | Go compiler + `go vet ./...` | `ctl quality --stage vet`, `build` | `./...`, `./cmd/tiny-rtsp` | Pre-commit & CI / Error | Verified; compile-error probe exits 1 |
| Language server (LSP) batch diagnostics | `gopls check -severity=hint` | `ctl quality --stage lsp` | All owned `*.go` files | Pre-commit & CI / Error on any warning/info/hint | Verified; hint probe exits 1 |
| Lint / static analysis / unused / deprecated | `golangci-lint v2` (`.golangci.yml`: standard + bodyclose, contextcheck, errorlint, gocritic, misspell, nilerr, prealloc, revive, unconvert, unparam, wastedassign) | `ctl quality --stage lint` | `./...` | Pre-commit & CI / Error | Verified; unchecked-error probe exits 1 |
| Tests | `go test -count=1 -coverprofile=out/coverage/coverage.out` | `ctl quality --stage test` | `./...` | Pre-commit & CI / Error | Verified; failing-test probe exits 1 |
| Build validation | `go build -tags mygo_nowebview -ldflags "-H=windowsgui -s -w -X …Version=<VERSION>"` | `ctl quality --stage build` | `./cmd/tiny-rtsp` → `out/bin/tiny-rtsp.exe` | Pre-commit & CI / Error | Verified |
| Application version consistency | `VERSION` SSOT + `RELEASE_TAG` + binary `--version` | `ctl quality --stage version` | `VERSION`, `RELEASE_TAG`, built binary | Pre-commit & Release CI / Error | Verified; `RELEASE_TAG=v9.9.9` probe exits 1 |
| Commit message validation | `ctl commit-msg` / `commit-range` (Conventional Commits) | `.githooks/commit-msg` & CI PR job | Commit message / PR range | Commit-msg hook & CI / Error | Verified (`scripts/ctl/main_test.go`); remote CI pending |
| Git hooks | `.githooks/pre-commit`, `.githooks/commit-msg` | `core.hooksPath=.githooks` | Local commits | Local commit | Configured & activated locally |
| CI Quality Gate | `.github/workflows/ci.yml`, `release.yml` | `go run ./scripts/ctl quality` | `windows-latest` | Push/PR/Tag | Configured; remote execution pending push |

---

## Diagnostic Limits & Historical Debt Policy

- **Zero-Suppression Policy**: Never disable linters with `//nolint`, bypass hooks with `--no-verify`, or lower `gopls` severity below `hint`. The only intentional deviation from default lint advice is `context.WithoutCancel(ctx)` in the recorder, which documents why FFmpeg teardown must not inherit cancellation.
- **Historical Debt**: The codebase currently has zero accepted diagnostics in the declared scope; any future unavoidable compatibility exception must be narrowly scoped with reason, owner, and removal condition documented here.
- **Bootstrap Test Note**: All existing unit/UI/FFmpeg integration tests run in the gate. New capabilities and bug fixes must add seam-level behavioral tests before completion.

---

## Verification Evidence

- **Gate run (2026-12-12, `windows/amd64`, Go `1.27.5`)**: `go run ./scripts/ctl quality` → all 8 stages pass (`format`, `mod`, `vet`, `lsp`, `lint`, `test`, `build`, `version`), exit 0; ≈19s warm cache / ≈26s cold cache.
- **Failure probes** (temporary files, removed afterwards): unformatted file → `format` exit 1; type error → `vet` exit 1; modernization hint → `lsp` exit 1; unchecked `os.Mkdir` → `lint` exit 1; failing test → `test` exit 1; `RELEASE_TAG=v9.9.9` → `version` exit 1.
- **Artifacts**: binaries in `out/bin/`, coverage in `out/coverage/coverage.out`, release packages in `out/dist/`; `out/` is gitignored and nothing is emitted at the repository root.
- **Remote CI**: workflows are committed-ready but execution is unverified until pushed (no push performed).
