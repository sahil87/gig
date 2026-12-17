---
type: memory
description: "gig release assets, direct shll distribution with checksums.txt, gig update delegation to shll with standalone Homebrew /Cellar/ fallback, and shell completion setup."
---
# Distribution

**Domain**: cli

## Overview

gig ships as prebuilt static Go binaries on GitHub Releases (`gig-{darwin,linux}-{arm64,amd64}.tar.gz` plus `checksums.txt`), installed directly into `${XDG_DATA_HOME:-$HOME/.local/share}/shll/` by `shll`. `just release [patch|minor|major]` (`scripts/release.sh`) computes and pushes the next `vX.Y.Z` tag; `.github/workflows/release.yml` cross-compiles all four platform tarballs stamped with `-X main.version=<tag>`, generates `dist/checksums.txt`, and publishes the GitHub Release.

## Requirements

### Requirement: GitHub Releases include `checksums.txt` and omit Homebrew tap pushes
`.github/workflows/release.yml` SHALL generate `dist/checksums.txt` immediately after cross-compiling the four `dist/gig-{darwin,linux}-{arm64,amd64}.tar.gz` archives via `(cd dist && LC_ALL=C sha256sum gig-*.tar.gz > checksums.txt)` and SHALL upload `dist/checksums.txt` alongside `dist/*.tar.gz` in the `Create GitHub Release` (`softprops/action-gh-release`) step. The workflow MUST NOT contain an `Update Homebrew tap` step or reference `HOMEBREW_TAP_TOKEN` or `render-formula.sh`. `src/cmd/gig/release_workflow_test.go` verifies checksum generation order, release asset upload entries, and absence of Homebrew tap publishing. (99nt, ys8m)

#### Scenario: Release checksum asset
- **GIVEN** `.github/workflows/release.yml` running on a `vX.Y.Z` tag
- **WHEN** the four platform tarballs finish building in `dist/`
- **THEN** `dist/checksums.txt` holds sorted SHA256 lines for all four `gig-*.tar.gz` archives, attaches to the GitHub Release alongside them, and no Homebrew tap step executes

### Requirement: `gig update` delegates up to `shll update gig`
`src/internal/update/update.go` SHALL classify the running executable (`os.Executable()` and `filepath.EvalSymlinks`, normalized with `filepath.ToSlash`) into three install kinds:
- `installShll`: either path contains `/shll/libexec/` or `/shll/bin/`, or (when `SHLL_HOME` is non-empty) starts with `<clean(SHLL_HOME)>/libexec/` or `<clean(SHLL_HOME)>/bin/`.
- `installBrew`: the resolved path contains `/Cellar/` (or `GIG_TEST_FORCE_BREW=1` in tests when not `installShll`).
- `installOther`: all other paths (dev builds, `just local-install`, hand-placed binaries).

`update.Run(ctx, skipBrewUpdate, currentVersion, out, errOut)` SHALL follow this dispatch matrix:
- `installShll` or `installBrew` with `shll` on `PATH`: run `exec.CommandContext(ctx, shllPath, "update", "gig")` with `Stdin = nil` (non-interactive `/dev/null`), `Stdout = out`, and `Stderr = errOut`, ignoring `skipBrewUpdate` and never invoking `brew`. A non-zero exit returns `*update.ExitError{Code}`, which `src/cmd/gig/update.go` maps to `&exitCodeError{code}` so `gig` exits with `shll`'s exact status without duplicate error output.
- `installShll` without `shll` on `PATH`: write one line to `errOut` (`gig update: shll not found on PATH; reinstall via https://hexokit.com/install`) and return `update.ErrShllNotFound`, mapped to exit `1`.
- `installBrew` without `shll` on `PATH`: run the standalone Homebrew fallback (`brew update --quiet` unless `skipBrewUpdate`, `brew info --json=v2 sahil87/tap/gig`, and unbounded `brew upgrade sahil87/tap/gig` with `Stdin = nil`), keeping generous metadata bounds (`5m`, `60s`, `10s`) and graceful `SIGTERM` cancellation via `newBoundedBrewCmd`, and returning `update.ErrBrewNotFound` (exit `1`) when `brew` is absent.
- `installOther`: write `gig <version> was not installed via shll or Homebrew.\nUpgrade it however you installed it, or install via https://hexokit.com/install\n` to `out` and exit `0` without invoking `shll` or `brew`.

`gig update --help` SHALL retain `--skip-brew-update` and `--no-brew-update` as visible compatibility flags. `internal/update` SHALL NOT import `net/http` or `crypto/tls`. (99nt)

#### Scenario: Direct shll install and legacy Homebrew migration
- **GIVEN** a `gig` binary under `~/.local/share/shll/` or `/opt/homebrew/Cellar/` with `shll` on `PATH`
- **WHEN** `gig update` or `gig update --skip-brew-update` runs
- **THEN** `shll update gig` runs with stdin disconnected, stdout and stderr stream through, `brew` does not run, and `gig` returns `shll`'s exact exit code

#### Scenario: Standalone Homebrew fallback without `shll`
- **GIVEN** a `gig` binary under `/Cellar/` with `brew` on `PATH` and no `shll` on `PATH`
- **WHEN** `gig update --skip-brew-update` runs
- **THEN** `brew update` is skipped while `brew info` and `brew upgrade sahil87/tap/gig` run

### Requirement: Enabling shell completion

`gig completion <shell>` prints Cobra's completion script for the named shell. For zsh, add `source <(gig completion zsh)` to `~/.zshrc` after `compinit`. For Bash, add `source <(gig completion bash)` to `~/.bashrc` with the bash-completion package installed. For fish, create `~/.config/fish/completions/` and write the output of `gig completion fish` to `~/.config/fish/completions/gig.fish`. The commands are in the [installation guide](../../site/install.md#shell-completion).

Gig exposes no `shell-init` command, and `shll shell-install` does not set up gig's completion. See the [shell completion setup decision](/cli/commands.md#shell-completion-setup-uses-cobra-scripts).

## Design Decisions

### Delegate `gig update` up to `shll update gig`
**Decision**: `gig update` delegates binary downloads, SHA256 verification, atomic symlink swaps, and legacy Homebrew cleanup to `shll update gig` whenever `shll` is on `PATH` and the install is `shll`-managed or under `/Cellar/`, keeping Homebrew as a fallback only when `shll` is absent.
**Why**: Shares one direct-release engine across the seven-tool roster, migrates legacy Homebrew installs cleanly to `shll/bin`, and preserves `gig`'s zero-`net/http` binary invariant.
**Rejected**: Implementing direct GitHub Release downloads inside `gig` — duplicates `shll`'s release engine across sibling CLIs and links `net/http`/`crypto/tls` into `gig`.
*Introduced by*: 261216-99nt-shll-update-delegate-checksums

### Publish releases to GitHub Releases only (no Homebrew tap push)
**Decision**: `.github/workflows/release.yml` publishes platform tarballs and `checksums.txt` to GitHub Releases without rendering or pushing a Homebrew formula to `sahil87/homebrew-tap`.
**Why**: `shll` installs and upgrades directly from GitHub Releases and `sahil87/homebrew-tap` serves only as a frozen migration bridge, so dropping per-release tap pushes removes cross-repo push contention and `HOMEBREW_TAP_TOKEN` secret management across the toolkit.
**Rejected**: Continuing to push `Formula/gig.rb` on every release — maintains unused formula templates, render scripts, and cross-repo write tokens with no user benefit.
*Introduced by*: 261217-ys8m-retire-homebrew-tap-ci
