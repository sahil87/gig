# gig skill bundle

`gig` is the agent CLI roster for the HexoKit toolkit: the one place that
answers "which agent CLI, model and effort plays this role, here?" It also
knows how each agent CLI is started. Orchestrators such as `fab` and `hexokit`
are meant to ask `gig` instead of each keeping their own answer.

**Status: read path only.** `gig who` and `gig clis` work. Presets, starting an
agent (`gig start`, `gig run`), context hooks, role registration and model
discovery do not exist yet. Do not call them, and keep using `fab agent` to
actually start an agent until this page lists a start command.

## When to use

- You need the CLI, model and effort for a role, or the exact argv that would
  start that agent: `gig who <role> --json`.
- You need to know which agent CLIs exist and where each definition comes from:
  `gig clis`.
- Not for starting or supervising an agent. `gig who` only prints a decision.

## Commands

- `gig who [role] [--cli C] [--model M] [--effort E] [--json]` — print the
  decision for a role. The role defaults to `session`.
- `gig clis [--json]` — list every agent CLI definition, shipped and user,
  sorted by name, with its source.
- `gig clis show <name> [--json]` — one definition, flattened through
  `extends`, placeholders left as written.
- `gig --version`, `gig skill` (this bundle), `gig update [--skip-brew-update]`.

## Roles

Four ship: `session` (who you talk to), `worker` (who does the work), `review`
(who checks the work), `quick` (who does the small stuff). They have no parent
and no strength scale. An unknown role name is accepted: it warns on stderr,
resolves as a `worker` and reports `registered: false`. A name that is not
letters, digits, `_` and `-` (at most 64, not starting with `-`) is a usage error.

## How a role resolves

There are no presets yet, so every lookup uses one built-in assignment: the
preset `claude`, with `session` and `worker` on Claude Code.

1. CLI: `--cli`, else the preset's CLI for the role, else (non-`session`) the
   preset's `worker` CLI, else `claude`.
2. Model and effort, each on its own: the flag, else that CLI's entry for the
   role, else (non-`session`) its `worker` entry, else empty (the CLI's own
   default). A `worker` value never flows to `review` or `quick`: they take
   their own entry first.
3. `--cli` always re-derives model and effort from the new CLI.

Flags are one-launch only; nothing is saved. `--model` and `--effort` pass
through unchecked. `--effort` on a CLI that takes none (agy, kimi) warns and
resolves to empty.

| Role | claude | codex (`--cli codex`) |
|---|---|---|
| session | opus, high | gpt-6-astra, high |
| worker | sonnet, high | gpt-6-astra, high |
| review | opus, high | gpt-5.6-sol, xhigh |
| quick | sonnet, medium | gpt-5.6-luna, low |

`agy` and `kimi` take no effort; kimi ships no model, so its own default applies.

## Output contract

`gig who --json` prints one object on stdout:

```json
{ "schema": 1,
  "result": { "role": "review", "registered": true, "preset": "claude",
    "cli": "codex", "model": "gpt-5.6-sol", "effort": "xhigh",
    "command": { "start": ["codex", "…"], "run": ["codex", "exec", "…"], "prompt": "stdin" },
    "env": {}, "can": { "run": true, "effort": ["low","medium","high","xhigh"],
                        "resume": false, "native": false },
    "skill_prefix": "$" },
  "sources": [ { "layer": "flag", "set": { "cli": "codex" } },
               { "layer": "preset", "name": "claude", "set": { "cli": "claude" } },
               { "layer": "cli", "name": "codex", "set": { "model": "gpt-5.6-sol", "effort": "xhigh" } } ],
  "warnings": [] }
```

- `sources` runs from strongest to weakest layer (`flag`, `preset`, `cli`); the
  first layer that sets a field wins and shadowed values stay listed.
- `command.start` and `command.run` are argv arrays after substitution.
  `command.run` is absent, and `can.run` is false, when the CLI has no headless
  form. `command.prompt` is `stdin`, `argument` or `flag:<name>`.
- `env` holds `$NAME` references, never values. gig stores and prints no secret.
- List commands (`gig clis --json`) put an array in `result` and omit `sources`.
  `clis show --json` puts the whole definition in `result`.
- `warnings` is always an array; each warning also goes to stderr as
  `warning: …`. A skipped invalid user file is a warning, never a failure.
- Without `--json`, `gig who` prints aligned columns (field, value, source) and
  shell-quoted `start` and `run` lines for reading.

## Errors and exit codes

`0` success; `1` operational failure (unknown CLI, `$HOME` unset); `2` usage
error (unknown command, bad flag, wrong argument count, invalid role name). With
`--json` (or `--json=true`) in the arguments a failure also prints
`{ "schema": 1, "error": { "code": "usage" | "operational", "message": "…" } }`
on stdout. A `--json` consumed as another flag's value (`--cli --json`) does not
count. The message always goes to stderr. Stdout is data, stderr is diagnostics.

## Agent CLI definitions

Four ship in the binary: `claude`, `codex`, `agy`, `kimi`. Files in
`~/.config/gig/clis/<name>.yaml` add a CLI, or replace the shipped one of the
same name entirely. A definition has `start` (argv, required), `run`, `prompt`,
`roles`, `can`, `skill_prefix`, and optionally `extends: <cli>` and
`env: { NAME: "$OTHER_VAR" }`.

- `start` and `run` may use only `{model}`, `{effort}`, `{dir}` (name of the
  directory gig was called from) and `{role}`.
- An argument with an empty placeholder value is dropped, and so is a bare flag
  directly before it: empty effort drops `-c` and `model_reasoning_effort={effort}`.
- `extends` flattens child over parent per field; lists are replaced whole; a
  chain is at most 5 long. `env` values must be `$NAME` references.
- An invalid file is skipped with a warning naming it. A CLI whose only
  definition is invalid is an unknown CLI (exit 1).

## Gotchas

- The config root is always `$HOME/.config/gig/`. `$XDG_CONFIG_HOME` is ignored
  and gig reads no preference from environment variables.
- `--preset` does not exist yet and is a usage error.
- Do not read gig's files yourself. Ask `gig`; that is the contract.
