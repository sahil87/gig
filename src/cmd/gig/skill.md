# gig skill bundle

`gig` is the agent CLI roster for the HexoKit toolkit: the one place that
answers "which agent CLI, model and effort plays this role, here?" It also
knows how each agent CLI is started. Orchestrators such as `fab` and `hexokit`
are meant to ask `gig` instead of each keeping their own answer.

**Status: lookup and presets.** `gig who`, `gig clis` and `gig preset` work.
Starting an agent (`gig start`, `gig run`), context hooks, role registration and
model discovery do not exist yet: do not call them, and keep using `fab agent`
to start an agent until this page lists a start command.

## When to use

- The CLI, model and effort for a role, or the argv that would start that
  agent: `gig who <role> --json`.
- Which preset is active, or editing a preset: `gig preset`. Which CLIs exist:
  `gig clis`.
- Not for starting or supervising an agent. `gig who` only prints a decision.

## Commands

- `gig who [role] [--preset P] [--cli C] [--model M] [--effort E] [--json]` —
  the decision for a role (default `session`). Flags are one-launch, never saved.
- `gig clis [--json]`, `gig clis show <name> [--json]` — agent CLI definitions.
- `gig preset ls|show <name>` — list presets with source and the machine
  default; one preset as written (not flattened).
- `gig preset use <name>` / `use --clear` — set or clear the machine default.
- `gig preset put <name>` — create or replace a user preset from a JSON object
  on stdin: `{"description"?, "extends"?, "roles"?: {<role>: {"cli"?, "model"?, "effort"?}}}`.
- `gig preset set <name> <field> <value>`, `unset <name> <field>` — edit one
  field (`description`, `extends`, `<role>.cli|model|effort`); both create the
  preset when missing.
- `gig preset cp <from> <to>`, `mv <from> <to>`, `rm <name>` — copy any preset
  into a new user preset; rename or delete a user preset. All take `--json`.
- Also `gig --version`, `gig skill`, `gig update [--skip-brew-update]`.

## Roles

Four ship: `session` (who you talk to), `worker` (who does the work), `review`
(who checks the work), `quick` (who does the small stuff). An unknown role name
warns, resolves as a `worker` and reports `registered: false`. Role and preset
names are letters, digits, `_` and `-` (at most 64, not starting with `-`); any
other name is a usage error.

## Presets

A preset assigns a CLI, model and effort to roles; it is the only saved
configuration. A scope stores just a preset name. One preset is active:

1. `--preset P` (undefined: exit 1, `unknown preset "P" (known: …)`);
2. `preset:` in `~/.config/gig/config.yaml` (the machine default, set by `use`);
3. `preset:` in the nearest `gig.yaml`, found from the working directory up to
   the git top level (outside a repo, only the working directory);
4. the built-in `claude`.

A name in config.yaml or gig.yaml that is not defined is skipped with a warning.
Four presets ship, read-only, and their names are reserved: `claude`, `codex`,
`claude-codex` (session on Claude, the rest on Codex), `claude-kimi`. Yours live
in `~/.config/gig/presets/<name>.yaml`; a repo's `gig.yaml` may also define
`presets:` (role assignments only; gig never writes that file). A name defined
twice resolves yours, then the repo's, then the shipped one.

```yaml
description: Session on Claude; worker, review and quick on Codex
extends: claude          # one parent, chain of at most 5, no cycles
roles:
  worker: { cli: codex } # each role may set cli, model, effort
```

`extends` merges child over parent per field. Unreadable files and presets with
a missing parent, cycle or over-long chain are skipped with a warning. Writes are
validated first and atomic; a refused write changes nothing. Roles must be shipped, `cli` must have a definition, `effort`
must be one the CLI offers, `model` is one line (≤128), and `extends` must name
a user or shipped preset. `use` accepts user or shipped presets only.

## How a role resolves

1. CLI: `--cli`, else the preset's `roles.<role>.cli`, else (non-`session`) its
   `roles.worker.cli`, else `claude`.
2. Model and effort, each on its own: the flag, else the preset's
   `roles.<role>` value (unless `--cli` replaced the preset's CLI), else the
   CLI's own entry for the role, else (non-`session`) its `worker` entry, else
   empty (the CLI's default). A preset's `worker` model never flows to `review`
   or `quick`; they take their own entry first.

`--model` and `--effort` pass through unchecked. `--effort` on a CLI that takes
none (agy, kimi) warns and resolves to empty. With `claude`: session opus/high,
worker sonnet/high, review opus/high, quick sonnet/medium; with `--cli codex`:
gpt-6-astra/high for session and worker, gpt-5.6-sol/xhigh review,
gpt-5.6-luna/low quick. Kimi ships no model: its own default applies.

## Output contract

`gig who --json` prints one object on stdout:

```json
{ "schema": 1,
  "result": { "role": "review", "registered": true, "preset": "claude-codex",
    "cli": "codex", "model": "gpt-5.6-sol", "effort": "xhigh",
    "command": { "start": ["codex", "…"], "run": ["codex", "exec", "…"], "prompt": "stdin" },
    "env": {}, "can": { "run": true, "effort": ["low","medium","high","xhigh"],
                        "resume": false, "native": false },
    "skill_prefix": "$" },
  "sources": [ { "layer": "flag", "set": { "preset": "claude-codex" } },
               { "layer": "config", "set": {} },
               { "layer": "repo", "path": "/src/app/gig.yaml", "set": { "preset": "team" } },
               { "layer": "preset", "name": "claude-codex", "set": { "cli": "codex" } },
               { "layer": "cli", "name": "codex", "set": { "model": "gpt-5.6-sol", "effort": "xhigh" } } ],
  "warnings": [] }
```

- `sources` runs strongest to weakest: `flag`, `config`, `repo`, `preset`,
  `cli`. The first layer that sets a field wins; shadowed values stay listed.
  `config` and `repo` always appear (`set` is `{}` when nothing is named);
  `repo.path` only when a gig.yaml was found.
- `command.start`/`command.run` are argv arrays; `run` is absent when the CLI
  has no headless form. `env` holds `$NAME` references, never values.
- `gig preset ls --json` puts an array of `{name, source: shipped|user|repo,
  path?, description, extends?, default}` in `result`; `show` and every write
  put the preset as stored `{name, source, path?, default, description,
  extends?, roles}`; `use` gives `{preset}`, `rm` gives `{name, removed}`.
  List and preset commands omit `sources`.
- `warnings` is always an array and also goes to stderr as `warning: …`.
  Without `--json` commands print aligned text; a write prints one line.

## Errors and exit codes

`0` success; `1` operational failure (unknown CLI or preset, a refused write,
`$HOME` unset); `2` usage error (bad flag, argument count, name, field path or
stdin JSON). With `--json` in the arguments a failure also prints
`{ "schema": 1, "error": { "code": "usage" | "operational", "message": "…" } }`
on stdout; the message always goes to stderr. A `--json` that is another flag's
value (`--preset --json`) does not count.

## Agent CLI definitions

Four ship: `claude`, `codex`, `agy`, `kimi`. Files in
`~/.config/gig/clis/<name>.yaml` add one or replace a shipped one. A definition
has `start` (argv), `run`, `prompt`, `roles`, `can`, `skill_prefix`, optional
`extends: <cli>` and `env: { NAME: "$OTHER_VAR" }`. `start` and `run` may use
`{model}`, `{effort}`, `{dir}` and `{role}`; an argument with an empty
placeholder is dropped with the bare flag before it. An invalid file is skipped
with a warning.

## Gotchas

- The config root is always `$HOME/.config/gig/`. `$XDG_CONFIG_HOME` is ignored
  and gig reads no preference from environment variables.
- Do not read gig's files yourself: use `gig preset` and `gig who --preset <name>`.
