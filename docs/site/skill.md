# gig skill bundle

`gig` is the agent CLI roster for the HexoKit toolkit: the one place that
answers "which agent CLI, model and effort plays this role, here?" and starts
that agent. Orchestrators such as `fab` and `hexokit` ask `gig` instead.

**Status: lookup, presets and launching.** `who`, `clis`, `preset`, `start` and
`run` work; context hooks, role registration and `models` do not exist yet.

## When to use

- The CLI, model and effort for a role, or the argv that would start it:
  `gig who <role> --json`. Starting it: `gig start`; one headless prompt:
  `gig run`. Presets: `gig preset`. Which CLIs exist: `gig clis`. Not for
  supervising: gig does nothing once the agent has started.

## Commands

- `gig who [role] [--preset P] [--cli C] [--model M] [--effort E] [--json]` —
  the decision for a role (default `session`). Flags are one-launch, never saved.
- `gig start|run [role] [same flags] [-- args…]` — start the agent for a role, or
  run it headless on a prompt from stdin.
- `gig clis [--json]`, `gig clis show <name> [--json]` — agent CLI definitions.
- `gig preset ls|show <name>` — presets with source and the machine default; one
  preset as written. `use <name>` / `use --clear` set or clear the default.
- `gig preset put <name>` — create or replace a user preset from JSON on stdin:
  `{"description"?, "extends"?, "roles"?: {<role>: {"cli"?, "model"?, "effort"?}}}`.
- `gig preset set <name> <field> <value>`, `unset <name> <field>` — edit one
  field (`description`, `extends`, `<role>.cli|model|effort`), creating the preset.
- `gig preset cp <from> <to>`, `mv <from> <to>`, `rm <name>` — copy any preset;
  rename or delete a user preset. All take `--json`.
- Also `gig --version`, `gig skill`, `gig update [--skip-brew-update]`.

## Presets

A preset assigns a CLI, model and effort to roles; it is the only saved
configuration, and a scope stores just its name. One preset is active:

1. `--preset P` (undefined: exit 1, `unknown preset "P" (known: …)`);
2. `preset:` in `~/.config/gig/config.yaml` (the machine default, set by `use`);
3. `preset:` in the nearest `gig.yaml`, from the working directory up to the git
   top level (outside a repo, only the working directory);
4. the built-in `claude`.

An undefined name in config.yaml or gig.yaml is skipped with a warning. Four
presets ship, read-only, names reserved: `claude`, `codex`, `claude-codex`
(session on Claude, the rest on Codex), `claude-kimi`. Yours live in
`~/.config/gig/presets/<name>.yaml`; a repo's `gig.yaml` may also define
`presets:` (never written by gig). A name defined twice resolves yours, then the
repo's, then the shipped one.

```yaml
description: Session on Claude; worker, review and quick on Codex
extends: claude          # one parent, chain of at most 5, no cycles
roles:
  worker: { cli: codex } # each role may set cli, model, effort
```

`extends` merges child over parent per field. Unreadable or broken (missing
parent, cycle, chain over 5) presets are skipped with a warning. Writes are
validated first and atomic; a refused write changes nothing: roles must be
shipped, `cli` defined, `effort` one the CLI offers, `model` one line (≤128),
`extends` a user or shipped preset; `use` takes those only.

## Roles and how they resolve

Four roles ship: `session` (you talk to it), `worker` (does the work), `review`
(checks it), `quick` (small stuff). An unknown role warns, resolves as a `worker`,
`registered: false`. Role and preset names are letters, digits, `_` and `-` (at
most 64, not starting with `-`); any other name is a usage error.

1. CLI: `--cli`, else the preset's `roles.<role>.cli`, else (non-`session`) its
   `roles.worker.cli`, else `claude`.
2. Model and effort, each on its own: the flag, else the preset's `roles.<role>`
   value (unless `--cli` replaced the preset's CLI), else the CLI's own entry
   for the role, else (non-`session`) its `worker` entry, else empty (the CLI's
   default). A preset's `worker` model never flows to `review` or `quick`.

`--model` and `--effort` pass through unchecked; `--effort` on a CLI that takes
none (agy, kimi) warns and resolves to empty. `gig who --cli <name>` shows each
CLI's defaults.

## Output contract

`gig who --json` prints one object on stdout:

```json
{ "schema": 1,
  "result": { "role": "review", "registered": true, "preset": "claude-codex",
    "cli": "codex", "model": "gpt-5.6-sol", "effort": "xhigh",
    "command": { "start": ["codex", "…"], "run": ["codex", "exec", "…"], "prompt": "stdin" },
    "env": {}, "can": { "run": true, "effort": ["low","medium","high","xhigh"], "resume": false, "native": false }, "skill_prefix": "$" },
  "sources": [ { "layer": "preset", "name": "claude-codex", "set": { "cli": "codex" } },
               { "layer": "cli", "name": "codex", "set": { "model": "gpt-5.6-sol", "effort": "xhigh" } } ], "warnings": [] }
```

- `sources` runs strongest to weakest: `flag`, `config`, `repo`, `preset`, `cli`
  (abridged above); the first layer that sets a field wins, shadowed values stay.
  `config` and `repo` always appear (`set: {}` when nothing is named);
  `repo.path` only when a gig.yaml was found.
- `command.start`/`command.run` are argv arrays; `run` is absent when the CLI
  has no headless form. `env` holds `$NAME` references, never values.
- `gig preset ls --json` puts an array of `{name, source: shipped|user|repo,
  path?, description, extends?, default}` in `result`; `show` and every write
  put the preset as stored `{name, source, path?, default, description, extends?,
  roles}`; `use` gives `{preset}`, `rm` `{name, removed}`; no `sources`.
- `warnings` is always an array and also goes to stderr as `warning: …`. Without
  `--json` commands print aligned text; a write prints one line.

## Errors and exit codes

`0` success; `1` operational failure (unknown CLI or preset, a refused write,
`$HOME` unset); `2` usage error (bad flag, argument count, name, field path or
stdin JSON). `start` and `run` exit with the agent's own code once it runs.
With `--json` a failure also prints `{ "schema": 1, "error": { "code": "usage" |
"operational", "message": "…" } }` on stdout; the message always goes to stderr.
A `--json` that is another flag's value (`--preset --json`) does not count.

## Starting an agent

Both resolve the role exactly as `gig who` does (same flags, default `session`);
everything after `--` is appended to the agent's arguments, never read by gig.
`start` replaces gig with the CLI's `start` command: same PID, stdio and working
directory. `run` reads the prompt from stdin, runs the `run` command, passes its
stdout, stderr and exit code through (128+N if signal N killed it) and forwards
SIGINT, SIGTERM, SIGHUP and SIGQUIT.

- `prompt` sets delivery: `stdin` streams it; `argument` and `flag:<name>` read
  all of stdin, strip trailing newlines and append it (after `<name>`), with the
  agent's stdin empty. A CLI with no `run` fails `gig run` (exit 1).
- gig prints nothing to stdout; warnings go to stderr. `--json` shapes only its
  failures before launch, never the agent's.
- The CLI runs directly from your `PATH`, no shell; for rc exports under a
  non-interactive caller, run `$SHELL -i -c 'gig start …'`. Exit 1 before launch:
  binary not on `PATH`, or an `env` reference (`NAME: "$OTHER"`) whose `$OTHER`
  is unset or empty (named, never its value).

## Agent CLI definitions

Four ship: `claude`, `codex`, `agy`, `kimi`; `~/.config/gig/clis/<name>.yaml`
adds or replaces one. A definition has `start` (argv), `run`, `prompt`, `roles`,
`can`, `skill_prefix`, optional `extends: <cli>`, `env: { NAME: "$OTHER_VAR" }`.
`start`/`run` may use `{model}`, `{effort}`, `{dir}`, `{role}`; an argument with
an empty placeholder is dropped with the bare flag before it. An invalid file is
skipped with a warning.

## Gotchas

- The config root is always `$HOME/.config/gig/` (`$XDG_CONFIG_HOME` ignored; no
  preference read from env). Don't read its files: use `gig preset`, `gig who`.
