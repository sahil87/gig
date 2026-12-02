# Project Context

## Overview

`gig` is the agent CLI roster for the HexoKit toolkit: the one place that answers "which agent CLI, model and effort plays this role, here?" and knows how to start that agent. It exists so that `fab` (fab-kit) and `hexokit` stop each holding part of that answer. As of 2026-12-01 the repo is a scaffold: only the toolkit plumbing commands exist. The design is settled and the build order is in `fab/plans/sahil/26-12-01-gig-first-cut.md`, whose "Reference: the contracts" section is the specification. Changes are developed tests first (Constitution IX).

## Tech Stack

- **Language**: Go (module root `src/`, module path `github.com/sahil87/gig`)
- **CLI framework**: `github.com/spf13/cobra`
- **Testing**: Go stdlib `testing`; command tests build the binary and run it
- **Build**: `just` recipes that delegate to `scripts/`

## Repository Layout

```
src/
  cmd/gig/          # main.go + one file per subcommand; skill.md is an embedded copy
  internal/
    toolkit/        # help-dump builder, exit codes
    update/         # `gig update` (Homebrew self-update)
docs/
  site/             # published pages: install.md, skill.md (canonical skill bundle)
  specs/            # design intent, human-written
  memory/           # what was built, maintained by fab hydrate
fab/plans/sahil/    # plans for the operator
scripts/            # build.sh, install.sh, release.sh, render-formula.sh, sync-skill.sh
```

## Conventions

- Each command is an `xxxCmd() *cobra.Command` constructor registered in `main.go`; commands return errors from `RunE`.
- Exit codes are the constants in `internal/toolkit/exit.go`.
- `docs/site/skill.md` is the canonical skill bundle. `just sync-skill` copies it to `src/cmd/gig/skill.md` for embedding, and a test fails if the two differ.
- Stdout is data, stderr is diagnostics.

## Commands

- `just build`, `just test`, `just local-install`, `just sync-skill`
- `just release [patch|minor|major]` tags and pushes; CI builds the release and updates the Homebrew tap. No release has been cut yet, and the release workflow's tap token is not configured for this repo.

## Related repos

- `sahil87/fab-kit`: today holds the agent CLI table, roles and presets (`fab agent`, `agent.*`, `agent_presets`, `clis`). These are meant to move here.
- `sahil87/hexokit`: today holds per-group and per-workspace preset choices and the Settings > Agents page.
- `sahil87/shll`: the toolkit manager and the source of the standards this repo follows.
