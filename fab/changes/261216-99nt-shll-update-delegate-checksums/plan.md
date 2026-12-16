# Plan: Delegate `gig update` to `shll` and Upload Release `checksums.txt`

**Change**: 261216-99nt-shll-update-delegate-checksums
**Intake**: `intake.md`

## Requirements

### CLI: Distribution & Self-Update

#### R1: Install-Source Classification
`internal/update` SHALL classify the running `gig` executable into one of three install kinds (`installShll`, `installBrew`, `installOther`) by inspecting both the raw path returned by `os.Executable()` and its symlink-resolved path via `filepath.EvalSymlinks`, normalized with `filepath.ToSlash`:
1. `installShll` MUST match first whenever either path contains `/shll/libexec/` or `/shll/bin/`, OR (when `SHLL_HOME` is non-empty) either path has prefix `<filepath.ToSlash(filepath.Clean(SHLL_HOME))>/libexec/` or `<filepath.ToSlash(filepath.Clean(SHLL_HOME))>/bin/`.
2. `installBrew` MUST match when `GIG_TEST_FORCE_BREW=1` is set OR the symlink-resolved path contains `/Cellar/`.
3. `installOther` MUST match all other paths (dev builds, `just local-install`, `go run`, hand-placed binaries).

- **GIVEN** a `gig` binary symlinked at `~/.local/share/shll/bin/gig` → `../libexec/gig/0.9.0/gig`
- **WHEN** `classifyInstall` evaluates its paths
- **THEN** it returns `installShll`

- **GIVEN** `SHLL_HOME=/tmp/custom-root` and a binary at `/tmp/custom-root/libexec/gig/0.9.0/gig`
- **WHEN** `classifyInstall` evaluates its paths
- **THEN** it returns `installShll`

- **GIVEN** a `gig` binary resolved to `/opt/homebrew/Cellar/gig/0.9.0/bin/gig`
- **WHEN** `classifyInstall` evaluates its paths
- **THEN** it returns `installBrew`

- **GIVEN** a `gig` binary at `~/.local/bin/gig` or `/tmp/go-build/gig`
- **WHEN** `classifyInstall` evaluates its paths
- **THEN** it returns `installOther`

#### R2: Delegate `gig update` Up to `shll update gig`
When the install kind is `installShll` or `installBrew` and `exec.LookPath("shll")` finds `shll` on `PATH`, `update.Run(ctx, skipBrewUpdate, currentVersion, out, errOut)` SHALL execute `exec.CommandContext(ctx, shllPath, "update", "gig")` with `Stdin = nil` (non-interactive `/dev/null`), `Stdout = out`, and `Stderr = errOut`. It MUST NOT pass `--skip-brew-update` or `--no-brew-update` to `shll`, and MUST NOT invoke `brew`. When `shll` exits with code `0`, `gig update` MUST exit `0`. When `shll` exits with non-zero code `N`, `update.Run` SHALL return `*update.ExitError{Code: N}` and `cmd/gig` MUST exit with exact status `N` without printing an extra `gig:` diagnostic line. When the install kind is `installShll` and `shll` is not found on `PATH`, `update.Run` SHALL write a single-line actionable error to `errOut` (`gig update: shll not found on PATH; reinstall via https://hexokit.com/install`) and return `ErrShllNotFound`, which `cmd/gig` MUST map to exit code `1` without duplicate error printing.

- **GIVEN** a `shll`-managed or `/Cellar/`-installed `gig` binary and `shll` on `PATH`
- **WHEN** `gig update` or `gig update --skip-brew-update` runs
- **THEN** `shll update gig` is invoked with stdin disconnected (`/dev/null`), stdout and stderr stream through, `brew` is not invoked, and `gig` exits with `shll`'s exact exit code

- **GIVEN** a `shll`-managed `gig` binary and `shll` absent from `PATH`
- **WHEN** `gig update` runs
- **THEN** stderr contains exactly one actionable error line naming `shll` and `https://hexokit.com/install`, and `gig` exits with code `1`

#### R3: Standalone Homebrew Fallback, Compatibility Flags, and Dev-Build Degradation
When the install kind is `installBrew` and `shll` is absent from `PATH`, `update.Run` SHALL execute the existing Homebrew fallback (`brew update --quiet` unless `skipBrewUpdate` is true, `brew info --json=v2 sahil87/tap/gig`, and unbounded `brew upgrade sahil87/tap/gig`), preserving `brewUpdateTimeout = 5m`, `brewInfoTimeout = 60s`, `brewGraceDelay = 10s`, graceful `SIGTERM` cancellation via `newBoundedBrewCmd`, and single-line `ErrBrewNotFound` handling. When the install kind is `installOther`, `update.Run` MUST NOT invoke `shll` or `brew`; it SHALL print `gig <currentVersion> was not installed via shll or Homebrew.\nUpgrade it however you installed it, or install via https://hexokit.com/install\n` to `out` and return `nil` (exit `0`). `gig update --help` MUST retain `--skip-brew-update` and `--no-brew-update` as visible non-deprecated flags. `internal/update` MUST NOT import `net/http` or `crypto/tls`.

- **GIVEN** a `/Cellar/`-installed `gig` binary, no `shll` on `PATH`, and `brew` on `PATH`
- **WHEN** `gig update --skip-brew-update` runs
- **THEN** `brew update` is skipped, `brew info` and `brew upgrade sahil87/tap/gig` run, and exit code is `0`

- **GIVEN** a dev build outside `shll/` and `/Cellar/`, even with `shll` on `PATH`
- **WHEN** `gig update` runs
- **THEN** neither `shll` nor `brew` is invoked, stdout prints `"not installed via shll or Homebrew"` and `"https://hexokit.com/install"`, stderr is empty, and exit code is `0`

- **GIVEN** any build of `gig`
- **WHEN** `gig update --help` runs
- **THEN** stdout contains `--skip-brew-update` and `--no-brew-update` and reflects `shll` delegation with Homebrew fallback

#### R4: Upload `checksums.txt` in Release Workflow
`.github/workflows/release.yml` SHALL generate `dist/checksums.txt` after the `Cross-compile` step using `LC_ALL=C sha256sum gig-*.tar.gz > checksums.txt` executed inside `dist/`, and SHALL attach `dist/checksums.txt` alongside `dist/*.tar.gz` in the `Create GitHub Release` (`softprops/action-gh-release`) step's `files:` input. The existing `Update Homebrew tap` step SHALL remain intact.

- **GIVEN** `.github/workflows/release.yml`
- **WHEN** the release workflow builds the four `dist/gig-{os}-{arch}.tar.gz` tarballs
- **THEN** `dist/checksums.txt` is generated via `LC_ALL=C sha256sum gig-*.tar.gz > checksums.txt` and uploaded with `dist/*.tar.gz` to the GitHub Release

#### R5: Install Documentation and PR Evidence Demo
`docs/site/install.md` SHALL describe direct installation via `shll` and `gig update` delegation to `shll update gig` (noting the Homebrew fallback for legacy `/Cellar/` installs and manual updates for source builds) without describing the toolkit installer as Homebrew-based. A committed `docs/demos/update.demo` transcript SHALL exercise `gig update --help`, dev-build `gig update`, and `shll`-managed delegation inside the isolated `just demo` rig.

- **GIVEN** `docs/site/install.md` and `docs/demos/update.demo`
- **WHEN** a user reads the install guide or runs `just demo update --before`
- **THEN** the install guide reflects direct `shll` installs and `gig update` delegation, and `just demo update --before` produces clean Before/After transcripts

### Design Decisions

#### Delegate `gig update` up to `shll update gig`
**Decision**: `gig update` delegates binary download, SHA256 verification, atomic symlink swap, and legacy Homebrew cleanup to `shll update gig` whenever `shll` is on `PATH` and the binary is `shll`-managed or under `/Cellar/`, falling back to Homebrew only for `/Cellar/` installs when `shll` is absent.
**Why**: Keeps one download/verification engine across the seven-tool roster, migrates legacy Homebrew installs cleanly to `~/.local/share/shll/bin`, and preserves `gig`'s zero-`net/http` binary invariant.
**Rejected**: Implementing direct GitHub Release downloads inside `gig` — duplicates `shll`'s release engine across six sibling repos and would link `net/http`/`crypto/tls` into `gig`.
*Introduced by*: 261216-99nt-shll-update-delegate-checksums

## Tasks

### Phase 1: Failing Tests (TDD — Constitution IX)

- [x] T001 Write failing unit tests in `src/internal/update/update_test.go`, failing binary integration tests in `src/cmd/gig/main_test.go` and `src/cmd/gig/update_test.go`, and a failing release-workflow checksums test in `src/cmd/gig/release_workflow_test.go`, then verify they fail against current code and commit the test-first commit <!-- R1, R2, R3, R4 -->

### Phase 2: Core Implementation

- [x] T002 Implement `installKind` classification (`classifyInstall` / `classifyPaths`), `shll update gig` delegation with `ctx` + `ExitError` + `ErrShllNotFound`, isolated `/Cellar/` Homebrew fallback, and updated dev-build guidance in `src/internal/update/update.go` <!-- R1, R2, R3 -->
- [x] T003 Wire `cmd.Context()`, silent exit-code mapping (`*update.ExitError`, `ErrShllNotFound`, `ErrBrewNotFound` → `&exitCodeError`), and updated `Short`/flag help text (retaining `--skip-brew-update` and `--no-brew-update`) in `src/cmd/gig/update.go` <!-- R2, R3 -->

### Phase 3: Release Workflow & Documentation

- [x] T004 [P] Add `Generate checksums` step (`LC_ALL=C sha256sum gig-*.tar.gz > checksums.txt`) and include `dist/checksums.txt` in `softprops/action-gh-release` `files:` in `.github/workflows/release.yml` <!-- R4 -->
- [x] T005 [P] Update `docs/site/install.md` for direct `shll` installs and `gig update` delegation, add `docs/demos/update.demo`, and verify `just test`, `just build`, and `just demo update --before` <!-- R5 -->

## Acceptance

### Functional Completeness

- [x] A-001 R1: `src/internal/update/update.go` classifies `shll/libexec`, `shll/bin`, and `$SHLL_HOME/{libexec,bin}` as `installShll`, `/Cellar/` (and `GIG_TEST_FORCE_BREW=1`) as `installBrew`, and other paths as `installOther`
- [x] A-002 R2: `gig update` delegates to `shll update gig` with `Stdin: nil`, streaming stdout/stderr and propagating `shll`'s exact exit code for both `installShll` and `installBrew` when `shll` is on `PATH`
- [x] A-003 R3: `gig update` falls back to Homebrew for `/Cellar/` installs when `shll` is absent, degrades with exit `0` and `"not installed via shll or Homebrew"` + `https://hexokit.com/install` for dev builds, and keeps `--skip-brew-update` / `--no-brew-update` visible in `--help`
- [x] A-004 R4: `.github/workflows/release.yml` generates `dist/checksums.txt` via `LC_ALL=C sha256sum gig-*.tar.gz > checksums.txt` and uploads it alongside `dist/*.tar.gz` in `Create GitHub Release` while keeping `Update Homebrew tap`
- [x] A-005 R5: `docs/site/install.md` reflects direct `shll` installs and `gig update` delegation, and `docs/demos/update.demo` runs cleanly via `just demo update --before`

### Behavioral Correctness

- [x] A-006 R2: Passing `--skip-brew-update` or `--no-brew-update` during `shll` delegation is accepted as a no-op and is not forwarded to `shll update gig`, and `brew` is not invoked when `shll` is present
- [x] A-007 R3: Existing Homebrew fallback bounds (`5m`, `60s`, `10s`) and graceful `SIGTERM` cancellation remain intact, and `gig` binary still links neither `net/http` nor `crypto/tls`

### Scenario Coverage

- [x] A-008 R1: Unit tests in `src/internal/update/update_test.go` exercise all `installKind` path shapes (`shll/libexec`, `shll/bin`, custom `SHLL_HOME`, `/Cellar/`, dev)
- [x] A-009 R2: Binary tests in `src/cmd/gig/update_test.go` exercise real symlinked `<tmp>/shll/bin/gig` → `../libexec/gig/<ver>/gig` and `<tmp>/Cellar/gig/<ver>/bin/gig` executables against fake `shll` and fake `brew`
- [x] A-010 R4: `src/cmd/gig/release_workflow_test.go` verifies `.github/workflows/release.yml` checksum generation and release upload entries

### Edge Cases & Error Handling

- [x] A-011 R2: Non-zero exit code from `shll update gig` propagates identically from `gig update` without an extra `gig:` error line on stderr
- [x] A-012 R2: `shll`-managed install with `shll` missing from `PATH` emits exactly one stderr line naming `shll` and `https://hexokit.com/install` and exits `1`
- [x] A-013 R3: Dev build with `shll` on `PATH` does not invoke `shll` or `brew`, writes guidance to stdout, leaves stderr empty, and exits `0`

### Code Quality

- [x] A-014 Pattern consistency: New code follows existing `src/internal/update` and `src/cmd/gig` naming, error handling (`exitCodeError`, sentinel errors), and TDD commit history (Constitution IX)
- [x] A-015 No unnecessary duplication: Shared delegation and path-classification helpers stay concise (<50 lines per function, no magic strings without constants)

## Notes

- Check items as you review: `- [x]`
- All acceptance items must pass before `/fab-continue` (hydrate)
- If an item is not applicable, mark checked and prefix with **N/A**: `- [x] A-NNN **N/A**: {reason}`

## Deletion Candidates

None — this change adds new functionality without making existing code redundant.

## Deferred Findings

- should-fix — `src/internal/update/update.go:106-110` — Guard `exitErr.ExitCode() >= 0` before wrapping in `&ExitError{Code: exitErr.ExitCode()}` inside `runShllUpdate`, so signal-terminated or context-canceled `shll` subprocesses return a wrapped error instead of silently propagating `-1`.
- scope — `README.md:141-148` — `README.md` `## Install` still states the toolkit installer installs `gig` through Homebrew, which is out of sync with the updated `docs/site/install.md`.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Export `classifyPaths` (or unexported pure helper tested in-package) and keep `GIG_TEST_FORCE_BREW=1` alongside real-path binary tests so unit tests and existing brew tests stay deterministic regardless of host `PATH` | Avoids leaking test-only hooks into public API while keeping unit tests fast and exercising real `os.Executable()` + `EvalSymlinks` in `cmd/gig` binary tests (Constitution VIII) | S:90 R:95 A:95 D:90 |
| 2 | Confident | Map `ErrBrewNotFound`, `ErrShllNotFound`, and `*ExitError` to `&exitCodeError{code: ...}` in `src/cmd/gig/update.go` instead of calling `os.Exit` directly inside `RunE` | Reuses `main.go`'s existing `exitCodeError` mechanism cleanly so Cobra exits uniformly without bypassing deferred cleanup | S:75 R:95 A:90 D:85 |

2 assumptions (1 certain, 1 confident, 0 tentative).
