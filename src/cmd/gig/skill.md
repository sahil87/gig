# gig skill bundle

`gig` is the agent CLI roster for the HexoKit toolkit: the one place that answers
"which agent CLI, model and effort plays this role, here?" and starts that agent.
Orchestrators such as `fab` and `hexokit` ask `gig` instead.

**Status: lookup, presets, launching, hooks and roles.** `who`, `clis`, `preset`,
`start`, `run`, `hook` and `role` work; `gig models` does not exist yet.

## When to use

- The CLI, model and effort for a role, or the argv that would start it:
  `gig who <role> --json`. Starting it: `gig start`; one headless prompt:
  `gig run`. Presets: `gig preset`; CLIs: `gig clis`; a caller's context (tab,
  group) picking the preset: `gig hook`; a tool's own roles: `gig role`. Not for
  supervising: gig does nothing once the agent has started.

## Commands

- `gig who [role] [--preset P] [--cli C] [--model M] [--effort E] [--json]` —
  the decision for a role (default `session`). Flags are one-launch, never saved.
- `gig start|run [role] [same flags] [-- args…]` — start the agent for a role, or
  run it headless on a prompt from stdin. `gig clis [show <name>]` — CLI definitions.
- `gig preset ls|show <name>` — presets with source and the machine default; one
  preset as written. `use <name>` / `use --clear` set or clear the default.
- `gig preset put <name>` — create or replace a user preset from JSON on stdin
  (the file shape below); `set <name> <field> <value>`, `unset <name> <field>` —
  edit one field (`description`, `extends`, `<role>.cli|model|effort`); `cp
  <from> <to>`, `mv <from> <to>`, `rm <name>`. All take `--json`.
- `gig role ls|add <name> --by <tool> [--about T]|rm <name> --by <tool>` — list
  roles; register or remove a tool's role. `gig hook ls|add <name> -- <argv…>|rm
  <name>` — list, register or remove context hooks. All take `--json`.
- Also `gig --version`, `gig skill`, `gig update`.

## Presets

A preset assigns a CLI, model and effort to roles; it is the only saved
configuration, and a scope stores just its name. The active preset is:

1. `--preset P` (undefined: exit 1, `unknown preset "P" (known: …)`);
2. a context hook's answer (see Context hooks; none runs with `--preset`);
3. `preset:` in `~/.config/gig/config.yaml` (the machine default, set by `use`);
4. `preset:` in the nearest `gig.yaml`, from the working directory up to the git
   top level (outside a repo, only the working directory);
5. the built-in `claude`.

An undefined name from a hook, config.yaml or gig.yaml is skipped with a warning.
Four presets ship, read-only, names reserved: `claude`, `codex`, `claude-codex`
(session on Claude, the rest on Codex), `claude-kimi`. Yours live in
`~/.config/gig/presets/<name>.yaml`; a repo's `gig.yaml` may also define
`presets:` (never written by gig). A name defined twice resolves yours, then the
repo's, then the shipped one.

A preset file holds `description`, `extends` (one parent, chain of at most 5, no
cycles; the child wins per field) and `roles: {<role>: {cli, model, effort}}`;
broken ones are skipped with a warning. Writes are validated and atomic; a
refused one changes nothing: roles must be known (shipped or registered), `cli`
defined, `effort` one the CLI offers, `model` one line (≤128), `extends` a user
or shipped preset; `use` takes those only.

## Roles and how they resolve

Four roles ship: `session` (you talk to it), `worker` (does the work), `review`
(checks it), `quick` (small stuff); tools register more. An unknown role warns,
resolves as a `worker`, `registered: false`; a registered one resolves the same
without the warning. Role, preset, hook and tool names are letters, digits, `_`
and `-` (at most 64, not starting with `-`); any other name is a usage error.

1. CLI: `--cli`, else the preset's `roles.<role>.cli`, else (non-`session`) its
   `roles.worker.cli`, else `claude`.
2. Model and effort, each on its own: the flag, else the preset's `roles.<role>`
   value (unless `--cli` replaced the preset's CLI), else the CLI's own entry
   for the role, else (non-`session`) its `worker` entry, else empty (the CLI's
   default). A preset's `worker` model never flows to `review` or `quick`.

`--model` and `--effort` pass through unchecked; `--effort` on a CLI that takes
none (agy, kimi) warns and resolves to empty.

## Context hooks and roles

`gig hook add <name> -- <argv…>` writes `~/.config/gig/hooks.d/<name>.yaml`
(`argv: [cmd, args…]`). `who`, `start` and `run` without `--preset` run each hook
in name order, no cache: directly (no shell), in your directory, with your
environment and `{"role":"<role>","cwd":"<dir>"}` plus a newline on stdin. The
hook prints `{"preset":"<name>","source":"<one line>"}`; the first usable answer
wins. Each gets 300 ms, then its process group is killed. No output, or no
`preset`, is silent; a non-zero exit, other output, a bad or undefined preset
(the next hook is tried), a missing binary or a timeout skips it with a warning.

`gig role add <name> --by <tool>` writes `~/.config/gig/roles.d/<tool>.yaml`
(`roles: {<name>: {about?}}`). A role stays known until every tool removes it; a
shipped name is refused (exit 1); `rm` warns when presets still assign a role
no longer known. Unreadable hook or role files are skipped with a warning; no
lookup ever fails because of them.

## Output contract

`gig who --json` prints `{"schema": 1, "result", "sources", "warnings"}`.
`result`: `role`, `registered`, `preset`, `cli`, `model`, `effort`, `command`
(`start` and `run` argv arrays, `run` absent without a headless form; `prompt`),
`env` (`$NAME` references, never values), `can`, `skill_prefix`.

- `sources` runs strongest to weakest: `flag`, `hook`, `config`, `repo`, `preset`,
  `cli`; the first layer that sets a field wins, shadowed values stay. `hook`,
  `config` and `repo` always appear (`set: {}` when nothing is named); `hook`
  carries `name`, `detail` (its `source` text) and `set.preset`, also for a hook
  that named an undefined preset; `repo.path` only with a gig.yaml.
- `gig preset ls --json` puts an array of `{name, source: shipped|user|repo,
  path?, description, extends?, default}` in `result`; `show` and every write
  put the preset as stored `{name, source, path?, default, description, extends?,
  roles}`; `use` gives `{preset}`, `rm` `{name, removed}`; no `sources`.
  `role ls` gives `[{name, source: shipped|registered, by: [tools], about}]`
  (`add` the entry, `rm` `{name, by, removed}`); `hook ls` and `add` give
  `{name, argv, path}` (`rm` `{name, removed}`).
- `warnings` is always an array and also goes to stderr as `warning: …`. Without
  `--json` commands print aligned text; a write prints one line.

## Errors and exit codes

`0` success; `1` operational failure (unknown CLI or preset, a refused write or
shipped role name, `$HOME` unset); `2` usage error (bad flag, argument count,
name, field path, stdin JSON). `start` and `run` exit with the agent's own code.
With `--json` a failure also prints `{ "schema": 1, "error": { "code": "usage" |
"operational", "message": "…" } }` on stdout; the message always goes to stderr.
A `--json` that is another flag's value (`--preset --json`) or follows `--` does
not count.

## Starting an agent

Both resolve the role as `gig who` does, hooks included (same flags, default
`session`); everything after `--` is appended to the agent's arguments, never
read by gig. `start` replaces gig with the CLI's `start` command: same
PID, stdio and directory. `run` reads the prompt from stdin, runs the `run`
command, passes its stdout, stderr and exit code through (128+N if signal N
killed it) and forwards SIGINT, SIGTERM, SIGHUP and SIGQUIT.

- `prompt` sets delivery: `stdin` streams it; `argument` and `flag:<name>` read
  all of stdin, strip trailing newlines and append it (after `<name>`). A CLI
  with no `run` fails `gig run` (exit 1). gig itself prints nothing to stdout.
- The CLI runs from your `PATH`, no shell (for rc exports, `$SHELL -i -c 'gig
  start …'`). Exit 1 before launch: binary not on `PATH`, or an `env` reference
  (`NAME: "$OTHER"`) whose `$OTHER` is unset or empty (named, never its value).

## Gotchas

- Four agent CLIs ship (`claude`, `codex`, `agy`, `kimi`); `~/.config/gig/clis/<name>.yaml`
  adds or replaces one. `start`/`run` may use `{model}`, `{effort}`, `{dir}`,
  `{role}`; an argument with an empty placeholder is dropped, bare flag too.
- The config root is always `$HOME/.config/gig/` (`$XDG_CONFIG_HOME` ignored; no
  preference read from env). Don't read its files: use `gig preset`, `gig who`.
