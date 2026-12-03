---
type: memory
description: "gig release and installation through Homebrew, including tag-driven release assets, formula rendering, Homebrew's class-name rule and formula tests. Covers enabling shell completion with gig completion for zsh, Bash and fish."
---
# Distribution

**Domain**: cli

## Overview

gig ships as a Homebrew formula in the `sahil87/homebrew-tap` tap, installed as `sahil87/tap/gig` (the name `gig update` upgrades through, `src/internal/update/update.go`). `just release [patch|minor|major]` (`scripts/release.sh`) computes and pushes the next `vX.Y.Z` tag; `.github/workflows/release.yml` takes over on the tag push. It cross-compiles `gig-{darwin,linux}-{arm64,amd64}.tar.gz` (each holding one `gig` binary stamped with `-X main.version=<tag>`), creates the GitHub Release, then renders the formula and pushes it to the tap as `Formula/gig.rb`. The tap push needs the `HOMEBREW_TAP_TOKEN` secret.

## Requirements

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

### Render the formula through a script both CI and tests run
**Decision**: The release workflow and `formula_test.go` both produce the formula by running `scripts/render-formula.sh`.
**Why**: A test of a re-implemented substitution cannot see drift between the test and what the workflow publishes; the formula is only checkable once rendered, and the class-name defect in v0.1.0 was invisible until `brew install` ran.
**Rejected**: A CI-only grep over the raw template — it checks the template rather than the rendered output and does not run under `just test`.
*Introduced by*: 261202-kyp1-fix-homebrew-formula-class
