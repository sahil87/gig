# gig

> Part of [HexoKit](https://hexokit.com) — see all projects there.

[![CI](https://github.com/sahil87/gig/actions/workflows/ci.yml/badge.svg)](https://github.com/sahil87/gig/actions/workflows/ci.yml)

The agent CLI roster. `gig` is the one place that answers "which agent CLI,
model and effort plays this role, here?" and knows how to start that agent, so
that orchestrators and people ask the same question the same way.

**Status: lookup, presets, launching, hooks and roles.** `gig who` answers the
question, `gig clis` lists the agent CLIs it knows, `gig preset` manages the
presets that assign them to roles, `gig start` and `gig run` launch the agent,
`gig hook` registers the context hooks that name a preset for where you are,
and `gig role` lets a tool register the roles it uses. Model discovery is not
implemented yet; the design is in
[`fab/plans/`](https://github.com/sahil87/gig/tree/main/fab/plans).

## Why

Agent orchestration keeps asking one question: which agent for what, and how do
I start it. Today the answer is split. [fab-kit](https://github.com/sahil87/fab-kit)
holds the launch table, roles and presets; [HexoKit](https://github.com/sahil87/hexokit)
holds the per-group and per-workspace choices and has to reach into fab's
config to use them. `gig` takes that question out of both.

## What it owns

Built so far:

- **A table of agent CLIs:** how to start each one, interactively or headless,
  and how it takes a model and an effort level. Four ship in the binary
  (`claude`, `codex`, `agy`, `kimi`); files in `~/.config/gig/clis/` add more or
  replace a shipped one.
- **Roles:** `session`, `worker`, `review` and `quick`, each with a default
  model and effort per CLI. A tool registers more with `gig role add <name> --by
  <tool>` (stored in `~/.config/gig/roles.d/<tool>.yaml`); a registered role may
  be assigned in presets and resolves without a warning.
- **Presets, the only saved choice:** a preset assigns a CLI, model and effort
  to roles and may `extends` another. Four ship (`claude`, `codex`,
  `claude-codex`, `claude-kimi`); yours live in `~/.config/gig/presets/`. A scope
  stores just a preset name: `~/.config/gig/config.yaml` for the machine, and a
  repo's `gig.yaml` (which may also define presets). The order is `--preset`,
  then a context hook, then `config.yaml`, then `gig.yaml`, then the built-in
  `claude`.
- **Context hooks:** `gig hook add <name> -- <command> [args...]` registers a
  command (`~/.config/gig/hooks.d/<name>.yaml`) that `gig who`, `start` and `run`
  run when no `--preset` is given. It reads `{"role", "cwd"}` as JSON on stdin and
  prints `{"preset": "<name>", "source": "<one line>"}`; hooks run in name order,
  the first usable answer wins, and each gets 300 ms. A hook that fails, times out
  or prints nothing usable is skipped (with a warning, except when it has nothing
  to say), so a hook can never stop an agent from starting.
- **One lookup that other tools call:** `gig who <role> --json` prints a
  versioned JSON envelope with the CLI, model, effort, the start and run
  commands, and where each value came from.
- **Launching:** `gig start [role]` replaces the gig process with the agent's
  interactive command, in the current directory. `gig run [role]` reads a prompt
  from stdin, runs the headless command and passes its output and exit code
  through. Both resolve exactly as `gig who` does, take the same flags, and
  append everything after `--` to the agent's arguments. gig runs the CLI
  directly from your `PATH`, with no shell; a non-interactive caller that needs
  your rc exports runs gig under `$SHELL -i -c`. A definition's `env` references
  (`NAME: "$OTHER"`) are read from your environment, and an unset one fails the
  launch, naming the variable.
- **Validated writes for tools and people:** `gig preset put` replaces a whole
  preset from JSON on stdin; `gig preset set` edits one field. Every write is
  checked first and replaces the file atomically.

Still to come: `gig models`. `gig` reads no preference from environment
variables; one-launch overrides are the `--preset`, `--cli`, `--model` and
`--effort` flags.

## Install

There is no release yet. See [the install guide](docs/site/install.md) to build
from source.

## Commands

```bash
gig who                      # the session role: CLI, model, effort and where each came from
gig who review --cli codex   # one-launch override; nothing is saved
gig who worker --preset claude-codex   # resolve against a preset for this lookup
gig who worker --json        # schema-1 JSON envelope for tools
gig start                    # replace gig with the session agent, interactive
gig start worker --preset claude-codex -- --resume   # extra args after -- go to the agent
echo "fix the typo" | gig run quick   # headless: prompt on stdin, the agent's output and exit code out
gig clis                     # every agent CLI definition, shipped and user
gig clis show codex          # one definition, flattened through extends
gig preset ls                # every preset, its source, and the machine default
gig preset use codex         # make a preset the machine default (use --clear to unset)
gig preset cp claude-codex mine && gig preset set mine review.cli claude
gig preset show mine         # one preset as written
gig preset mv mine team      # also: put, unset, rm
gig role ls                  # shipped roles, then the ones tools registered
gig role add triage --by fab # register a role for a tool (rm removes it)
gig hook add hexokit -- xk gig-context   # a context hook: argv after --
gig hook ls                  # hooks in the order they run (also: rm)
```

Also `gig --version`, `gig skill` and `gig update`. Exit codes: `0` success, `1`
operational failure, `2` usage error; `start` and `run` exit with the agent's
own code once it runs. Once there is a release, every command
and flag will be listed in the generated
[command reference](https://shll.ai/gig/commands/).

## Development

```bash
just build   # bin/gig
just test    # go test ./...
```

## License

MIT
