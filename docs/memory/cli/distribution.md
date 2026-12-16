---
type: memory
description: "gig release assets, direct shll distribution with checksums.txt, gig update delegation to shll with Homebrew /Cellar/ fallback, transition Homebrew formula rendering and tests, and shell completion setup."
---
# Distribution

**Domain**: cli

## Overview

gig ships as prebuilt static Go binaries on GitHub Releases (`gig-{darwin,linux}-{arm64,amd64}.tar.gz` plus `checksums.txt`), installed directly into `${XDG_DATA_HOME:-$HOME/.local/share}/shll/` by `shll` and also published as a transition Homebrew formula (`sahil87/tap/gig` in `sahil87/homebrew-tap`). `just release [patch|minor|major]` (`scripts/release.sh`) computes and pushes the next `vX.Y.Z` tag; `.github/workflows/release.yml` cross-compiles all four platform tarballs stamped with `-X main.version=<tag>`, generates `dist/checksums.txt`, creates the GitHub Release, and renders and pushes `Formula/gig.rb` to the tap using the `HOMEBREW_TAP_TOKEN` secret.

## Requirements

### Requirement: GitHub Releases include `checksums.txt`
`.github/workflows/release.yml` SHALL generate `dist/checksums.txt` immediately after cross-compiling the four `dist/gig-{darwin,linux}-{arm64,amd64}.tar.gz` archives via `(cd dist && LC_ALL=C sha256sum gig-*.tar.gz > checksums.txt)` and SHALL upload `dist/checksums.txt` alongside `dist/*.tar.gz` in the `Create GitHub Release` (`softprops/action-gh-release`) step. `src/cmd/gig/release_workflow_test.go` verifies checksum generation order, release asset upload entries, and retention of the `Update Homebrew tap` step. (99nt)

#### Scenario: Release checksum asset
- **GIVEN** `.github/workflows/release.yml` running on a `vX.Y.Z` tag
- **WHEN** the four platform tarballs finish building in `dist/`
- **THEN** `dist/checksums.txt` holds sorted SHA256 lines for all four `gig-*.tar.gz` archives and attaches to the GitHub Release alongside them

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

### Requirement: The formula is rendered by one script
`scripts/render-formula.sh <version> <sha-darwin-arm64> <sha-darwin-amd64> <sha-linux-arm64> <sha-linux-amd64>` SHALL render `.github/formula-template.rb` to stdout, substituting `VERSION_PLACEHOLDER` (the bare semver, no `v`) and `SHA_DARWIN_ARM64`, `SHA_DARWIN_AMD64`, `SHA_LINUX_ARM64`, `SHA_LINUX_AMD64`. It resolves the repo root from its own path, so it runs from any directory. A wrong argument count prints usage to stderr and exits 2; a placeholder token left after substitution prints an error naming it and exits 1. The release workflow's "Update Homebrew tap" step writes the tap's `Formula/gig.rb` from this script and nothing else.

#### Scenario: Release render
- **GIVEN** a `v0.1.1` tag and the four tarball sha256 values
- **WHEN** the release workflow runs `./scripts/render-formula.sh 0.1.1 <shas…> > Formula/gig.rb`
- **THEN** the formula carries `version "0.1.1"` and each `url` is followed by its own tarball's `sha256`

### Requirement: The formula class matches the file name
The template SHALL define exactly one class, `class Gig < Formula`. Homebrew derives the expected class from the formula's file name (`gig.rb` → `Gig`, CamelCased) and refuses to load a file that defines any other. The formula's `homepage`, `url`s (`https://github.com/sahil87/gig/releases/download/v#{version}/gig-<os>-<arch>.tar.gz`), `link_overwrite "bin/gig"`, `bin.install "gig"` and `test do` block (`gig --version` must contain the version) all name gig.

#### Scenario: brew install
- **GIVEN** the tap's `Formula/gig.rb` rendered from the template
- **WHEN** `brew install sahil87/tap/gig` loads it
- **THEN** Homebrew finds class `Gig` and installs the `gig` binary

### Requirement: The rendered formula is tested
`src/cmd/gig/formula_test.go` SHALL render the formula through `scripts/render-formula.sh` with sample values (version `9.9.9`, four distinct 64-hex shas) from a temp working directory and assert: the single class line is `class Gig < Formula`, derived from the tap file name `Formula/gig.rb`; no whole-word `wt` (case-insensitive); no placeholder left; each sample sha appears once, on the line after its own asset's `url`; gig's `homepage`, `link_overwrite`, `bin.install` and `--version` test block; and the usage error (exit 2, `Usage:` on stderr, empty stdout). When `ruby` is on `PATH` (GitHub's ubuntu runners have it), `ruby -c` on the rendered file must report `Syntax OK`; without ruby that check is skipped with a log line. The tests run under `go test ./...`, so CI's `test` job and `just test` cover them with no extra step.

#### Scenario: A copied template
- **GIVEN** a template that still defines another project's class (e.g. `class Wt`)
- **WHEN** `go test ./cmd/gig/ -run Formula` runs
- **THEN** `TestFormulaClassName` and `TestFormulaHasNoWtLeftovers` fail

### Requirement: Enabling shell completion

`gig completion <shell>` prints Cobra's completion script for the named shell. For zsh, add `source <(gig completion zsh)` to `~/.zshrc` after `compinit`. For Bash, add `source <(gig completion bash)` to `~/.bashrc` with the bash-completion package installed. For fish, create `~/.config/fish/completions/` and write the output of `gig completion fish` to `~/.config/fish/completions/gig.fish`. The commands are in the [installation guide](../../site/install.md#shell-completion).

Gig exposes no `shell-init` command, and `shll shell-install` does not set up gig's completion. See the [shell completion setup decision](/cli/commands.md#shell-completion-setup-uses-cobra-scripts).

## Design Decisions

### Delegate `gig update` up to `shll update gig`
**Decision**: `gig update` delegates binary downloads, SHA256 verification, atomic symlink swaps, and legacy Homebrew cleanup to `shll update gig` whenever `shll` is on `PATH` and the install is `shll`-managed or under `/Cellar/`, keeping Homebrew as a fallback only when `shll` is absent.
**Why**: Shares one direct-release engine across the seven-tool roster, migrates legacy Homebrew installs cleanly to `shll/bin`, and preserves `gig`'s zero-`net/http` binary invariant.
**Rejected**: Implementing direct GitHub Release downloads inside `gig` — duplicates `shll`'s release engine across sibling CLIs and links `net/http`/`crypto/tls` into `gig`.
*Introduced by*: 261216-99nt-shll-update-delegate-checksums

### Render the formula through a script both CI and tests run
**Decision**: The release workflow and `formula_test.go` both produce the formula by running `scripts/render-formula.sh`.
**Why**: A test of a re-implemented substitution cannot see drift between the test and what the workflow publishes; the formula is only checkable once rendered, and the class-name defect in v0.1.0 was invisible until `brew install` ran.
**Rejected**: A CI-only grep over the raw template — it checks the template rather than the rendered output and does not run under `just test`.
*Introduced by*: 261202-kyp1-fix-homebrew-formula-class
