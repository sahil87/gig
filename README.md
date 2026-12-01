# gig

> Part of [HexoKit](https://hexokit.com) — see all projects there.

[![CI](https://github.com/sahil87/gig/actions/workflows/ci.yml/badge.svg)](https://github.com/sahil87/gig/actions/workflows/ci.yml)

The agent CLI roster. `gig` is the one place that answers "which agent CLI,
model and effort plays this role, here?" and knows how to start that agent, so
that orchestrators and people ask the same question the same way.

**Status: scaffold.** The repository is set up to the toolkit standards, but the
role and launch commands are not implemented yet. The design is being worked out
in [`fab/plans/`](https://github.com/sahil87/gig/tree/main/fab/plans).

## Why

Agent orchestration keeps asking one question: which agent for what, and how do
I start it. Today the answer is split. [fab-kit](https://github.com/sahil87/fab-kit)
holds the launch table, roles and presets; [HexoKit](https://github.com/sahil87/hexokit)
holds the per-group and per-workspace choices and has to reach into fab's
config to use them. `gig` takes that question out of both.

## What it will own

- **A table of agent CLIs:** how to start each one, interactively or headless,
  and how it takes a model and an effort level.
- **Roles and presets:** who plays each role, with named presets and overrides
  from the command line, the environment and config.
- **One resolve and one launch command** that other tools call.

## Install

There is no release yet. See [the install guide](docs/site/install.md) to build
from source.

## Commands

Only the toolkit plumbing exists today: `gig --version`, `gig skill` and
`gig update`. Once there is a release, every command and flag will be listed in
the generated [command reference](https://shll.ai/gig/commands/).

## Development

```bash
just build   # bin/gig
just test    # go test ./...
```

## License

MIT
