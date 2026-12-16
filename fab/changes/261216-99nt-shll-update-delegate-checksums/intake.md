# Intake: Delegate `gig update` to `shll` and Upload Release `checksums.txt`

**Change**: 261216-99nt-shll-update-delegate-checksums
**Created**: 2026-12-16

## Origin

> Execute step U2 (Flip gig update to delegate up to shll update gig + upload checksums.txt in .github/workflows/release.yml) of the plan at /home/sahil/code/sahil87/hexokit/fab/plans/sahil/26-12-16-fast-host-link-and-direct-install.md. Read the whole plan first (Decisions and Rules bind you), then implement only the U2 Brief.

Initiated as **Step U2** of the cross-repo Fast Host Linking, Direct Binary Installs & `tmux >= 3.8` plan (`26-12-16-fast-host-link-and-direct-install.md`), Wave 4 (parallel across `H4` and `U1`–`U6` following `S1`/`RS1`).

Binding decisions already taken in the plan and `shll standards update` (do not reopen):
- **Flipped delegation direction**: `shll` owns direct GitHub Release downloads, SHA256 verification, atomic `rename(2)` swaps into `${XDG_DATA_HOME:-$HOME/.local/share}/shll/`, and legacy Homebrew cleanup. Standalone `gig update` delegates **up** to `shll update gig` when `shll` is on `PATH` and the install is `shll`-managed or Homebrew-installed (so `shll` migrates legacy Homebrew installs off the tap).
- **Standalone Homebrew fallback**: when `shll` is **not** on `PATH` and the resolved executable lives under `/Cellar/`, retain the existing Homebrew fallback (`brew update --quiet`, `brew info --json=v2 sahil87/tap/gig`, `brew upgrade sahil87/tap/gig`) with its generous timeouts and graceful `SIGTERM` handling.
- **Degrade cleanly for dev/manual builds**: outside `shll/` and `/Cellar/`, print manual-update guidance and exit `0` without invoking `shll` or `brew`.
- **Compatibility flag**: keep `--skip-brew-update` (and its `--no-brew-update` alias) visible and accepted in `gig update --help` (no-op when delegating to `shll`; honored in the Homebrew fallback) so older `shll` binaries never fail with an unknown-flag error.
- **Release `checksums.txt`**: `.github/workflows/release.yml` MUST generate and upload `dist/checksums.txt` covering all four platform `.tar.gz` tarballs so `shll`'s fail-closed SHA256 verification works even when GitHub API asset digests are unavailable (`versions.json` fallback).

## Why

1. **Direct installs replace Homebrew as the primary toolkit distribution path.** With `shll` Option 2 (`S1`/`RS1`) live, toolkit binaries are installed under `${XDG_DATA_HOME:-$HOME/.local/share}/shll/` (`libexec/gig/<ver>/gig` with symlinks in `bin/gig`) instead of `/opt/homebrew/Cellar/`. Today's `gig update` only recognizes `/Cellar/` installs — on a direct `shll` install it mistakenly reports `gig <ver> was not installed via Homebrew` and refuses to update, and on a legacy Homebrew install it upgrades through Homebrew instead of letting `shll` migrate it.
2. **Fail-closed direct downloads require `checksums.txt`.** `shll`'s release downloader verifies every tarball's SHA256 digest before extracting or swapping. When GitHub's REST API is rate-limited, `shll` falls back to `versions.json` + the release's `checksums.txt` asset and fails closed if `checksums.txt` is absent. `.github/workflows/release.yml` currently uploads only `dist/*.tar.gz`.
3. **One download/verification engine across the roster.** Delegating `gig update` up to `shll update gig` avoids duplicating HTTP download, retry, SHA256 verification, atomic symlink swap, and legacy Homebrew cleanup logic inside `gig` — and preserves `gig`'s constitutional invariant that its binary never links `net/http` or `crypto/tls`.

## What Changes

### 1. Install-source classification (`src/internal/update/update.go`)

Replace the binary `isBrewInstalled() bool` check with an explicit install-kind classifier (`installKind`: `installShll`, `installBrew`, `installOther`):

- Inspect both the raw executable path (`os.Executable()`) and its symlink-resolved path (`filepath.EvalSymlinks(self)`), normalized with `filepath.ToSlash`:
  1. **`installShll`**: either path contains `/shll/libexec/` or `/shll/bin/`, OR (when `SHLL_HOME` is non-empty) either path is rooted under `filepath.ToSlash(filepath.Clean(shllHome)) + "/libexec/"` or `.../bin/`.
  2. **`installBrew`**: `os.Getenv("GIG_TEST_FORCE_BREW") == "1"` (retained test seam) OR the resolved path contains `/Cellar/`.
  3. **`installOther`**: anything else (dev builds, `just local-install` into `~/.local/bin`, `go run`, hand-placed binaries).
- Checking `installShll` before `installBrew` ensures a binary inside a `shll` root is always classified as `shll`-managed.

### 2. Delegation up to `shll update gig` and fallback matrix (`src/internal/update/update.go`, `src/cmd/gig/update.go`)

Update `update.Run` signature to accept `ctx context.Context`:

```go
func Run(ctx context.Context, skipBrewUpdate bool, currentVersion string, out, errOut io.Writer) error
```

Handle every combination of `(installKind, exec.LookPath("shll"))`:

| Install kind | `shll` on `PATH` | Behavior | Exit code |
|---|---|---|---|
| `installShll` | Found | Run `exec.CommandContext(ctx, shllPath, "update", "gig")` with `Stdin: nil` (maps to `/dev/null` — strictly prompt-free per `shll standards update`), `Stdout: out`, `Stderr: errOut`. Ignore `skipBrewUpdate` (do not forward it to `shll`). | `shll`'s exit code |
| `installShll` | Missing | Write single-line error to `errOut`: `gig update: shll not found on PATH; reinstall via https://hexokit.com/install` and return `ErrShllNotFound`. | `1` (`toolkit.ExitGeneralError`) |
| `installBrew` | Found | Delegate to `shll update gig` (same as `installShll` + Found) so `shll` migrates the legacy Homebrew install cleanly to `shll/bin` and removes the legacy tap formula. Ignore `skipBrewUpdate`. | `shll`'s exit code |
| `installBrew` | Missing | Run the existing Homebrew fallback (`brew update --quiet` unless `skipBrewUpdate`, `brew info --json=v2 sahil87/tap/gig`, `brew upgrade sahil87/tap/gig`, preserving `brewUpdateTimeout = 5m`, `brewInfoTimeout = 60s`, `brewGraceDelay = 10s`, graceful `SIGTERM` via `newBoundedBrewCmd`, unbounded `brew upgrade`, and single-line `ErrBrewNotFound`). | `0` on success/up-to-date, `1` on failure |
| `installOther` | Present or missing | Do not invoke `shll` or `brew`. Print to `out`: `gig <currentVersion> was not installed via shll or Homebrew.\nUpgrade it however you installed it, or install via https://hexokit.com/install\n` and return `nil`. | `0` |

- **Exact exit-code passthrough without duplicate error formatting**:
  - Define a typed `*ExitError` (e.g. `type ExitError struct { Code int }`) in `internal/update` returned when `shll update gig` exits with an `*exec.ExitError` (preserving `exitErr.ExitCode()`).
  - In `src/cmd/gig/update.go`, pass `cmd.Context()` to `update.Run(...)` and map:
    - `*update.ExitError` → `&exitCodeError{code: exitErr.Code}` (reusing `main.go`'s silent exit handler so `gig` does not append a redundant `gig: exit status N` after `shll`'s own stderr output).
    - `update.ErrShllNotFound` and `update.ErrBrewNotFound` → `&exitCodeError{code: toolkit.ExitGeneralError}` (single-line stderr hint already written by `internal/update`).
- **Command metadata & compatibility flags (`src/cmd/gig/update.go`)**:
  - Update `Short` to `"Update the gig binary via shll (or Homebrew fallback)"`.
  - Retain `--skip-brew-update` and `--no-brew-update` as visible, non-deprecated bool flags so `gig update --help` continues to advertise `--skip-brew-update`. Update the help description to state it is a toolkit compatibility flag (no-op when delegating to `shll`; skips internal `brew update` in the Homebrew fallback).
- **No network dependencies**: `internal/update` continues to use only `os/exec` (no `net/http` or `crypto/tls`).

### 3. Upload `checksums.txt` in `.github/workflows/release.yml`

- After the `Cross-compile` loop builds all four `dist/gig-{darwin,linux}-{arm64,amd64}.tar.gz` archives, generate `dist/checksums.txt` deterministically per `shll standards update`:
  ```yaml
  - name: Generate checksums
    run: (cd dist && LC_ALL=C sha256sum gig-*.tar.gz > checksums.txt)
  ```
- Update the `Create GitHub Release` (`softprops/action-gh-release`) step `files:` input to upload both the tarballs and `checksums.txt`:
  ```yaml
  files: |
    dist/*.tar.gz
    dist/checksums.txt
  ```
- Keep the `Update Homebrew tap` step intact during the transition window so standalone Homebrew-only installs continue receiving formula updates.

### 4. Tests & PR Evidence (TDD — Constitution VIII & IX)

- **Unit tests (`src/internal/update/update_test.go`)**:
  - Install-kind detection across `shll/libexec`, `shll/bin`, custom `SHLL_HOME`, `/Cellar/`, and dev paths (using pure path classification helper tests alongside `Run` tests).
  - Delegation to fake `shll` on `PATH` for both `installShll` and `installBrew`: verifies exact argv (`update gig`), no `--skip-brew-update` forwarded, stdout/stderr streaming, exit `0`, and non-zero exit code propagation (`*ExitError{Code: N}`), and that fake `brew` is NOT invoked when `shll` is present.
  - `installShll` with no `shll` on `PATH`: verifies `ErrShllNotFound` and single-line stderr hint.
  - `installBrew` with no `shll` on `PATH`: existing `TestRunSkipBrewUpdate`, `TestBrewBoundsAreGenerous`, `TestNewBoundedBrewCmd_GracefulSIGTERM` continue to pass (ensuring isolated `PATH` without `shll` so they deterministically exercise the Homebrew fallback even on machines where real `shll` is installed!).
  - `installOther` (dev build) even when fake `shll` is on `PATH`: prints manual-update guidance (`not installed via shll or Homebrew`, `https://hexokit.com/install`), does not invoke `shll` or `brew`, returns `nil`.
- **Binary integration tests (`src/cmd/gig/main_test.go` / `src/cmd/gig/update_test.go`)**:
  - Update `TestUpdate_Contract` for the new dev-build message (`not installed via shll or Homebrew`) and verify `--skip-brew-update` and `--no-brew-update` stay in `gig update --help`.
  - Exercise the real built `gig` binary placed in:
    - `<tmp>/shll/bin/gig` symlinked to `../libexec/gig/0.1.0/gig` with fake `shll` on `PATH` (exit `0` and non-zero exit propagation without extra `gig:` stderr line) and without `shll` on `PATH` (exit `1`, single-line stderr).
    - `<tmp>/Cellar/gig/0.1.0/bin/gig` with fake `shll` on `PATH` (delegates to `shll`, skips `brew`) and without `shll` on `PATH` (falls back to fake `brew`, honors `--skip-brew-update`).
- **Release workflow test (`src/cmd/gig/formula_test.go` or `src/cmd/gig/release_workflow_test.go`)**:
  - Assert `.github/workflows/release.yml` runs `sha256sum` over `gig-*.tar.gz` into `checksums.txt` and attaches `dist/checksums.txt` in `softprops/action-gh-release`.
- **PR Evidence (`docs/demos/update.demo`)**:
  - Commit a `docs/demos/update.demo` transcript demonstrating `gig update --help`, dev-build `gig update`, and `shll`-managed `gig update` delegation (via a fake `shll` inside the isolated demo rig), and run `just demo update --before`.

### 5. Install Documentation (`docs/site/install.md`)

- Update `docs/site/install.md` so the preferred installer and `## Updating` sections describe direct installs via `shll` (removing stale "through Homebrew, handling tap trust for you" / "Upgrades a Homebrew-installed gig" phrasing) and note that `gig update` delegates to `shll update gig` (with a Homebrew fallback for legacy `/Cellar/` installs) while source installs print manual-update guidance.

## Affected Memory

- `cli/distribution`: (modify) Document direct GitHub Release distribution with `checksums.txt` in `.github/workflows/release.yml` alongside the transition Homebrew tap formula, and document `gig update`'s delegation to `shll update gig`, `/Cellar/` Homebrew fallback, and dev-build degradation.

## Impact

- `src/internal/update/update.go` — install-kind classifier, `shll update gig` delegation, `ErrShllNotFound`, `ExitError`, `ctx` parameter, updated non-managed message.
- `src/internal/update/update_test.go` — unit tests for install classification, `shll` delegation, exit-code propagation, missing-`shll` error, isolated Homebrew fallback, and dev-build no-op.
- `src/cmd/gig/update.go` — pass `cmd.Context()`, map `*update.ExitError` / `ErrShllNotFound` / `ErrBrewNotFound` to `&exitCodeError`, refresh `Short` and flag descriptions while keeping `--skip-brew-update` and `--no-brew-update`.
- `src/cmd/gig/main_test.go` (and/or `src/cmd/gig/update_test.go`, `release_workflow_test.go`) — binary integration tests for `shll` delegation, Homebrew migration/fallback, dev build, and release workflow `checksums.txt` check.
- `.github/workflows/release.yml` — generate `dist/checksums.txt` (`LC_ALL=C sha256sum gig-*.tar.gz > checksums.txt`) and include `dist/checksums.txt` in `softprops/action-gh-release` `files:`.
- `docs/site/install.md` — align install and update prose with direct `shll` installs.
- `docs/demos/update.demo` — committed CLI transcript for Before/After PR evidence (`just demo update --before`).
- `docs/memory/cli/distribution.md` — hydrated post-implementation.

## Open Questions

None — all behavioral contracts are fixed by step U2 of `26-12-16-fast-host-link-and-direct-install.md` and `shll standards update` / `shll standards install-composition`.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Delegate `gig update` up to `shll update gig` whenever `shll` is on `PATH` and the install is `shll`-managed or `/Cellar/` Homebrew-installed, falling back to `brew` only for `/Cellar/` when `shll` is absent | Explicitly mandated by plan `26-12-16-fast-host-link-and-direct-install.md` (Decisions + U1–U6 Brief) and `shll standards update` | S:95 R:90 A:95 D:95 |
| 2 | Certain | Detect `shll`-managed installs via `/shll/libexec/` or `/shll/bin/` on raw or symlink-resolved executable path, plus `SHLL_HOME` (`<SHLL_HOME>/libexec/` or `<SHLL_HOME>/bin/`) when set | Matches `shll standards update` (`shll/libexec` or `shll/bin`) and `shll standards install-composition` (`SHLL_HOME` override) | S:85 R:90 A:90 D:85 |
| 3 | Certain | Run `exec.CommandContext(ctx, shllPath, "update", "gig")` with `Stdin: nil` (`/dev/null`), streaming `Stdout`/`Stderr` to `out`/`errOut`, and propagate `shll`'s exact exit code silently via `main.go`'s `exitCodeError` | Required by `shll standards update` (§ Prompt-free, § Invocation contract) and reuses existing `exitCodeError` in `src/cmd/gig/main.go` | S:90 R:90 A:95 D:90 |
| 4 | Confident | When a binary is `shll`-managed (`shll/libexec` or `shll/bin`) but `shll` is not on `PATH`, write a single-line error to stderr (`ErrShllNotFound`) and exit `1` rather than treating it as a dev build | `shll standards update` requires exiting non-zero on genuine upgrade failure; a `shll`-managed install missing `shll` cannot self-update and needs an actionable recovery hint | S:60 R:90 A:80 D:75 |
| 5 | Certain | Update the dev/manual-build message to `"not installed via shll or Homebrew"` with `https://hexokit.com/install` instead of `brew install sahil87/tap/gig`, and exit `0` | Matches `shll standards update` (§ Invocation contract) and `shll standards install-composition` Policy B (no per-formula `brew install` instructions) | S:85 R:95 A:95 D:90 |
| 6 | Certain | Retain `--skip-brew-update` and `--no-brew-update` as visible flags (no-op when delegating to `shll`, honored in `/Cellar/` Homebrew fallback) | Explicitly mandated by plan U2 brief and `shll standards update` § Compatibility flag | S:95 R:95 A:95 D:95 |
| 7 | Certain | Generate `dist/checksums.txt` via `(cd dist && LC_ALL=C sha256sum gig-*.tar.gz > checksums.txt)` and attach it alongside `dist/*.tar.gz` in `.github/workflows/release.yml`, keeping the Homebrew tap update step intact | Explicitly mandated by plan U2 brief and `shll standards update` § Release artifacts & `checksums.txt` | S:95 R:95 A:95 D:95 |
| 8 | Confident | Update `docs/site/install.md` to reflect direct `shll` installs and add `docs/demos/update.demo` for `just demo update --before` PR evidence | Constitution § Toolkit Standards and § PR Evidence require docs and a committed `.demo` transcript when CLI output/help changes | S:60 R:95 A:80 D:70 |

8 assumptions (6 certain, 2 confident, 0 tentative, 0 unresolved).
