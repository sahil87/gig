# gig skill bundle

`gig` is the agent CLI roster for the HexoKit toolkit: the one place that
answers "which agent CLI, model and effort plays this role, here?" and knows how
to start that agent. Orchestrators such as `fab` and `hexokit` are meant to ask
`gig` instead of each keeping its own answer.

**Status: scaffold.** This build has no role or launch commands yet. Only the
toolkit plumbing below exists. Do not rely on `gig` to choose or start an agent
until this page lists those commands.

## When to use

- Nothing agent-facing yet. Keep using `fab agent` to resolve and start agents.

## Commands

- `gig --version` — print `gig version <v>`.
- `gig skill` — print this bundle.
- `gig update [--skip-brew-update]` — self-update through Homebrew; a build not
  installed by Homebrew says so and exits 0.

## Output and exit codes

Stdout is data and stderr is diagnostics. Exit codes follow the toolkit
convention: `0` success, `1` operational failure, `2` usage error.
