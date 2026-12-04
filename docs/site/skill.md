# gig skill bundle

`gig` resolves and starts the agent CLI for each role in the current directory.
People and tools such as `fab` and `hexokit` use the same commands. Generate shell completions with `gig completion <shell>`.

## Commands

- `gig who [role] [-p P] [-c C] [-m M] [-e E] [--json]` —
  the decision for a role (default `session`). Flags are one-launch, never saved.
- `gig who --all [--preset P] [--json]` prints the roster for the current directory,
  with shipped roles first and registered roles by name. Bare `gig` prints the same table.
- `gig start [role]` starts the agent. `gig run [role] [prompt]` takes a prompt argument or stdin.
  Both take lookup flags and `[-- args…]`. For a known role, `gig <role>` is `gig start <role>`. Commands win.
- `gig clis` lists CLI definitions. `INSTALLED` checks the executable using the definition's session defaults.
  JSON includes boolean `installed`. `gig clis show <name>` prints the flattened definition.
- `gig doctor [--json]` checks the local setup and shows how gig picked the session preset.
  The read-only report includes every check. Exit 1 if any check fails, 0 otherwise.
- `gig preset ls|show <name>` — presets with source and the machine default; one
  as written. `use <name>` / `use --clear` set or clear the default. `put <name>`
  creates or replaces one from JSON on stdin; `set <name> <field> <value>`,
  `unset <name> <field>` edit a field (`description`, `extends`,
  `<role>.cli|model|effort`); `cp`, `mv`, `rm`. All take `--json`.
- `gig role ls|add <name> --by <tool> [--about T]|rm <name> --by <tool>` — list
  roles; register or remove a tool's role. `gig hook ls|add <name> -- <argv…>|rm
  <name>` — list, register or remove context hooks. All take `--json`.
- `gig models [cli] [--refresh] [--json]` — a summary row per CLI; `gig models <cli>` or `--json` lists models and efforts.

## Presets

A preset assigns a CLI, model and effort to roles; it is the only saved
configuration, and a scope stores just its name. The active preset is the first
of: `--preset P` (undefined: exit 1); a context hook's answer (none runs with
`--preset`); `preset:` in `~/.config/gig/config.yaml` (the machine default, set
by `use`); `preset:` in the nearest `gig.yaml` (working directory up to the git
top level; outside a repo, only the working directory); the built-in `claude`. An
undefined name from a hook, config.yaml or gig.yaml is skipped with a warning.

The read-only presets are `claude`, `codex`, `claude-codex` and `claude-kimi`.
Both hybrid presets use Claude for `session` and `orchestrator`. gig looks for
your `~/.config/gig/presets/<name>.yaml`, then the repo's `gig.yaml` presets,
then the shipped one. Shipped preset names are reserved.

A preset file holds `description`, `extends` (one parent, chain of at most 5, no
cycles; the child wins per field) and `roles: {<role>: {cli, model, effort}}`;
broken ones are skipped with a warning. Atomic writes check role and CLI names, one-line models
(≤128 characters), and user or shipped presets for `extends` and `use`. If the CLI lists efforts,
a write accepts those and any in the cached model list (`gig models`) for the role's model.

## Roles and how they resolve

gig ships `session` (you talk to it), `orchestrator` (coordinates the work), `worker` (does
the work), `review` (checks it) and `quick` (small stuff). A near miss of a known role is a
usage error with a suggestion; others warn and resolve as a `worker` (`registered: false`).

1. Use `--cli`, then the preset's `roles.<role>.cli`, then its parent role's
   CLI, then `claude`. `orchestrator` follows `session`, which has no parent.
   `review`, `quick` and other role names use the `worker` fallback.
2. For model and effort separately, use the flag, then the preset's own value
   for the role if `--cli` did not change the CLI, then the CLI definition's role
   entry (its parent's entry if absent). Empty fields use CLI defaults.

`--model` passes through. `--effort` passes through on a CLI that takes effort. Gig warns on
unlisted values only if the CLI lists effort levels. A CLI that takes no effort ignores the flag and warns.

## Context hooks and roles

`gig hook add <name> -- <argv…>` writes `~/.config/gig/hooks.d/<name>.yaml`.
Without `--preset`, lookups and launches ask hooks in name order once per role.
Hooks run directly in your directory and environment with
`{"role":"<role>","cwd":"<dir>"}` plus a newline on stdin. A hook prints
`{"preset":"<name>","source":"<one line>"}`; the first usable answer wins. Each
gets 300 ms, then its process group is killed. One with nothing to say is silent;
one that fails, times out, is missing or answers badly is skipped with a warning.

`gig role add <name> --by <tool>` writes `~/.config/gig/roles.d/<tool>.yaml`
(`roles: {<name>: {about?}}`). A role stays known until every tool removes it. A shipped
role name or gig command name is refused (exit 1). Unreadable files warn and are skipped.

## Model discovery

A definition's `discover:` key says how a CLI's models are found: `{reader:
claude|codex|kimi}` (its settings, or `codex debug models`) or `{argv: [cmd,
args…]}` (no shell or placeholders, 3 s limit, prints a JSON array of `{id,
label?, efforts?, default?}`); `extends` inherits it, `{}` switches it off.
`gig models` caches each answer 24 h in `$XDG_STATE_HOME/gig/models/` (absolute
only, else `~/.local/state/gig/`); `--refresh` or a changed `discover` asks again.
A definition's `roles` models are always listed; with no `discover`, or when it
fails (a warning; an older cache entry is served if any), they are all it lists.
Exit 0 if any CLI answered, else 1. `who`, `start`, `run` never discover.

## Output contract

`gig who --json` prints `{"schema": 1, "result", "sources", "warnings"}`.
`result`: `role`, `registered`, `preset`, `cli`, `model`, `effort`, `command`
(`start` and `run` argv arrays, `run` absent without a headless form; `prompt`),
`env` (`$NAME` references, never values), `can`, `skill_prefix`.

- `gig who --all --json` puts the `who` results in a `result` array with `sources`
  inside each entry. It omits top-level `sources` and lists each warning once.
- `sources` runs strongest to weakest: `flag`, `hook`, `config`, `repo`, `preset`,
  `cli`; the first layer that sets a field wins, shadowed values stay. `hook`,
  `config` and `repo` always appear (`set: {}` if nothing is named); `hook` has
  `name`, `detail` (its `source` text), `set.preset`; `repo.path` needs a gig.yaml.
- `gig preset ls --json` puts an array of `{name, source: shipped|user|repo,
  path?, description, extends?, default}` in `result`; `show` and every write put
  the preset as stored (plus `roles`); `use` gives `{preset}`, `rm` `{name,
  removed}`. `role ls` gives `[{name, source: shipped|registered, by, about}]`
  (`add` the entry, `rm` `{name, by, removed}`); `hook ls` and `add` give `{name,
  argv, path}` (`rm` `{name, removed}`). None of these has `sources`.
- `gig models --json` puts an array of `{cli, discovery, from: discovered|cache|
  stale-cache|definition, fetched_at?, models: [{id, label, efforts, default,
  source: tool|alias|definition}]}` in `result`; no `sources`.
- `warnings` is an array and typically also goes to stderr as `warning: …`. Doctor reports warnings in its checks.
- Without `--json`, commands print aligned text. A write prints one line.

## Errors and exit codes

`0` success. `1` operational failure (unknown CLI or preset, refused write, reserved
role name, no CLI answering `gig models`, `$HOME` unset). `2` usage error (bad flag,
argument count, field path, stdin JSON, invalid name or near-miss role).
An unknown top-level command or preset can get a near-miss suggestion. Command
suggestions include known roles. An unknown first word is a usage error with no worker fallback.
Names use 1–64 letters, digits, `_` or `-` and start with a letter, digit or `_`.
`start` and `run` return the agent's code. Gig errors go to stderr. A `--json` flag before `--` also
prints `{"schema":1,"error":{"code":"usage"|"operational","message":"…"}}` on stdout.
Failed checks in `gig doctor --json` cause exit 1 with the normal result envelope and empty stderr.
`here` is `null` on a `config-root` failure for missing `$HOME` or a `working-directory` failure.

## Starting an agent

Both resolve the role as `gig who` does, hooks included. Everything after `--`
goes to the agent. `start` replaces gig with the CLI's `start` command (same PID,
stdio, directory). `run` takes the prompt as a second argument after the role or
from stdin. It passes through stdout, stderr and the exit code (128+N if signal N
killed it) and forwards SIGINT, SIGTERM, SIGHUP and SIGQUIT. `stdin` sends the
prompt on the agent's stdin. `argument` and `flag:<name>` append it to the agent's
arguments, after `<name>` in flag mode. They trim trailing newlines only from a
prompt read from stdin. The CLI runs directly from `PATH`. For rc exports, use
`$SHELL -i -c 'gig start …'`. A missing binary, an unset or empty `env` reference
(`NAME: "$OTHER"`), or a missing headless command gives exit 1 before launch.
An `env` reference error names the variable.

## Gotchas

- `~/.config/gig/clis/<name>.yaml` adds a CLI or replaces a shipped one (`claude`,
  `codex`, `agy`, `kimi`); `start`/`run` take `{model}`, `{effort}`, `{dir}`,
  `{role}` (an empty one drops its argument and the bare flag before it).
- The config root is always `$HOME/.config/gig/` (`$XDG_CONFIG_HOME` ignored; no
  preference read from env; only the model cache honors `$XDG_STATE_HOME`). Don't
  read its files: use `gig preset`, `gig who`.
