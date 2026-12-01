# Intake: CLI definitions, roles and `gig who` (plan step G1)

**Change**: 261201-k9eh-cli-definitions-roles-who
**Created**: 2026-12-01

## Origin

> Execute step G1 (CLI definitions, roles, `gig who`, `gig clis`, the JSON envelope, one-launch flags)
> of the plan at /home/sahil/code/sahil87/gig/fab/plans/sahil/26-12-01-gig-first-cut.md. Read the whole
> plan first (Decisions and Rules bind you), then implement only the G1 Brief.

One-shot `/fab-new` from the operator queue. The plan's **Decisions** table, **Reference: the contracts**
section and **Rules for the operator** bind this change; where a design study in `docs/wiki/` disagrees
with the plan, the plan wins. Only the **G1 Brief** is in scope: presets (G2), `start`/`run` (G3), hooks
and role registration (G4) and `gig models` (G5) are later steps.

The plan lists two G1 open decisions. Both were asked at intake:

- **Kimi model id** — the user chose **empty** for every role (see "Shipped definitions" below). This
  deliberately deviates from the plan's Reference table, which writes "Kimi 3.1 Pro": `kimi -m` takes a
  model alias from the user's own `~/.kimi-code/config.toml` (on this machine Kimi K3.1 Pro is
  `openrouter/moonshotai/kimi-k3.1-pro`, a managed install uses a `kimi-code/…` alias), so no shipped id
  works everywhere. fab 2.31.1 ships no kimi model for the same reason.
- **Human layout of `gig who`** — the user chose **aligned columns**: field, value, source (layout below).

`skill_prefix` per CLI was taken from fab 2.31.1 `internal/agent/skill_prompt.go` (`$` for `codex`, `/`
for everything else), so it was not asked.

## Why

Agent orchestration keeps asking one question: which agent CLI, model and effort plays this role, and
how is it started. Today fab-kit holds the launch table and roles, hexokit holds where presets apply, and
each reaches into the other (plan § Problem). gig is the single owner of that answer, and this step builds
its read path: the data that describes each agent CLI, the four shipped roles, the resolver, and the two
read commands (`gig who`, `gig clis`) with the versioned JSON envelope every later consumer (fab F1,
hexokit H1/H2) parses.

Without G1 nothing else in the plan can start: G2's presets resolve into CLI definitions, G3's `start`
and `run` execute the commands G1 composes, and fab/hexokit integrate against the `gig who --json`
envelope defined here. Building the read path first, with a fixed built-in assignment and no presets,
keeps the step testable on its own and lets the envelope settle before anything writes config.

## What Changes

All code lives under `src/` (module `github.com/sahil87/gig`, Go 1.25, cobra). Commands are thin
`xxxCmd() *cobra.Command` constructors in `src/cmd/gig/`; logic lives in `src/internal/` (Constitution
VIII). Exit codes come from `src/internal/toolkit/exit.go` (`0` ok, `1` operational, `2` usage).

### 1. Config root (`src/internal/config` or similar)

- `Root()` returns `filepath.Join($HOME, ".config", "gig")`. `$XDG_CONFIG_HOME` is never read and
  `os.UserConfigDir` is never used (toolkit `config-home` standard; plan § Files).
- Unset or empty `$HOME` is an actionable operational error (exit 1), message in the hop style:
  `gig: $HOME is not set; cannot locate config (~/.config/gig)`.
- A binary-level test sets `$XDG_CONFIG_HOME` to a temp dir containing `gig/clis/<x>.yaml` and proves the
  file is **not** read, and another proves unset `$HOME` exits 1 with that message.
- G1 reads only `~/.config/gig/clis/`. No other file under the root is read yet.

### 2. Agent CLI definitions (`src/internal/clis` or similar)

One YAML file per CLI. Shipped files are embedded with `go:embed` (e.g. `src/internal/clis/shipped/*.yaml`);
user files live in `~/.config/gig/clis/<name>.yaml`. Format (plan § An agent CLI definition):

```yaml
description: OpenAI Codex CLI
start: [codex, --dangerously-bypass-approvals-and-sandbox, -m, "{model}", -c, "model_reasoning_effort={effort}"]
run:   [codex, exec, --dangerously-bypass-approvals-and-sandbox, -m, "{model}", -c, "model_reasoning_effort={effort}"]
prompt: stdin              # stdin | argument | flag:<name>
roles:
  session: { model: gpt-6-astra,  effort: high }
  worker:  { model: gpt-6-astra,  effort: high }
  review:  { model: gpt-5.6-sol,  effort: xhigh }
  quick:   { model: gpt-5.6-luna, effort: low }
can: { run: true, effort: [low, medium, high, xhigh], resume: false, native: false }
skill_prefix: "$"
# optional:  extends: <cli>     env: { NAME: "$OTHER_VAR" }
```

Rules:

- **Names** (file stem) match `^[A-Za-z0-9_][A-Za-z0-9_-]{0,63}$`; a file whose stem fails is a
  validation error.
- **Placeholders**: exactly `{model}`, `{effort}`, `{dir}` (basename of the directory gig was called
  from) and `{role}` (the resolved role name). Any other `{…}` in `start` or `run` is a validation error.
- **Empty-placeholder drop**: an argument containing a placeholder whose value is empty is dropped; if the
  argument immediately before it starts with `-` and contains no placeholder of its own, that flag is
  dropped too. Examples: codex with empty effort drops both `-c` and `model_reasoning_effort={effort}`;
  claude with empty model drops `--model` and `{model}`.
- **`run` may be absent**: then `can.run` is reported `false` (regardless of what the file says), and
  `result.command.run` is `null`/absent in JSON. (`gig run` failing on it is G3.)
- **`prompt`**: one of `stdin`, `argument`, `flag:<name>` (e.g. `flag:-p`); anything else is a
  validation error. Default when absent: `stdin`.
- **`env`**: a map of `NAME: "$OTHER"`. Each value MUST be a `$NAME` reference (`^\$[A-Za-z_][A-Za-z0-9_]*$`);
  a literal value is a validation error (Constitution VII — no stored keys). `gig who` reports the
  references verbatim in `result.env`; it never expands them (no secrets printed).
- **`extends: <cli>`**: one parent, resolved by name against the merged (shipped + user) set. Flattening
  is child over parent per field; `roles` merge per role and per field; `env` merges by key; `can`
  merges per field; lists (`start`, `run`, `can.effort`) are replaced whole, not concatenated. A chain
  longer than 5 or a cycle is a validation error.
- **User overrides**: a user file `clis/<name>.yaml` whose name matches a shipped definition replaces the
  shipped one entirely (no implicit merge); a user file with a new name adds a CLI. Source is reported as
  `user` (with the file path) or `shipped`.
- **Invalid user files** fail open (Constitution III): the file is skipped with a warning naming the file
  and the reason; a shipped definition of the same name stays in effect. Resolving a CLI whose only
  definition is invalid is "unknown CLI" (exit 1), and the message names the invalid file.
- **`description`** of each shipped definition records its source, e.g.
  `Claude Code — flags from fab 2.31.1 defaults.yaml (clis.claude), checked against claude 2.1.325`.

#### Shipped definitions (verified at intake against fab v2.31.1 `src/go/fab/defaults.yaml` and the installed CLIs)

fab's `default/doing/review/fast` rows map onto gig's `session/worker/review/quick`.

**claude** (fab `clis.claude`; `claude --help` 2.1.325 confirms `-n/--name`, `--permission-mode`,
`--model`, `--effort <low|medium|high|xhigh|max>`, `-p/--print`):

```yaml
start: [claude, --permission-mode, bypassPermissions, -n, "{dir}", --model, "{model}", --effort, "{effort}"]
run:   [claude, -p, --permission-mode, bypassPermissions, --model, "{model}", --effort, "{effort}"]
prompt: stdin
roles:
  session: { model: opus,   effort: high }
  worker:  { model: sonnet, effort: high }
  review:  { model: opus,   effort: high }
  quick:   { model: sonnet, effort: medium }
can: { run: true, effort: [low, medium, high, xhigh, max], resume: false, native: true }
skill_prefix: "/"
```

**codex** (fab `clis.codex`; slugs `gpt-6-astra`, `gpt-5.6-sol`, `gpt-5.6-luna` present in
`~/.codex/models_cache.json` for codex-cli 0.172.0). Exactly the block in the format example above;
`can.effort` stops at `xhigh` (fab: `max` is override-only, `ultra` never shipped).

**agy** (fab `clis.agy`; agy not installed on this machine, so flags are as fab has them). Model ids carry
the effort suffix, so there is no `{effort}` placeholder and no `can.effort`. fab's `sh -c … -p "$(cat)"`
wrapper is replaced by `prompt: flag:-p` (no shell, plan Decision):

```yaml
start: [agy, --dangerously-skip-permissions, --model, "{model}"]
run:   [agy, --dangerously-skip-permissions, --print-timeout, 120m, --model, "{model}"]
prompt: flag:-p
roles:
  session: { model: gemini-3.1-pro-high }
  worker:  { model: gemini-3.1-pro-high }
  review:  { model: gemini-3.1-pro-high }
  quick:   { model: gemini-3.6-flash-low }
can: { run: true, resume: false, native: false }
skill_prefix: "/"
```

**kimi** (fab `clis.kimi`; `kimi --help` 2.7.3 confirms `--auto`, `-m/--model <alias>`, `-p/--prompt`;
`-p` rejects `--yolo/--auto`, so `run` carries no approval flag). **No model for any role** (user
decision at intake): the empty `{model}` drops `-m` and kimi uses the user's `default_model`. No effort.

```yaml
start: [kimi, --auto, -m, "{model}"]
run:   [kimi, -m, "{model}"]
prompt: flag:-p
can: { run: true, resume: false, native: false }
skill_prefix: "/"
```

`resume` is `false` for all four: nothing in gig uses it yet and the plan defines no semantics for it.

### 3. Roles (`src/internal/roles` or similar)

- The four shipped roles: `session` (who you talk to), `worker` (who does the work), `review` (who checks
  the work), `quick` (who does the small stuff). No parent field, no strength scale.
- `Known(name) bool` — G1 knows only the four shipped names (registration is G4).
- An unknown name that passes the name regex is resolved as a worker (step 1 below) with
  `registered: false`. A role argument that fails the name regex is a usage error (exit 2).

### 4. Resolver (`src/internal/resolve` or similar) — plan steps 1, 4, 5, 6

G1 has no presets. Every lookup uses the **built-in assignment**, which is exactly the shipped preset
`claude`: `roles: { session: { cli: claude }, worker: { cli: claude } }`. It is reported as preset
`claude`. (G2 replaces this with the real preset machinery and adds plan steps 2 and 3.)

Given role `R` (default `session` when omitted) and flags `--cli C`, `--model M`, `--effort E`:

1. **Role.** If `R` is not a shipped role, warn on stderr (`warning: role "R" is not registered; resolving it as a worker`), add it to `warnings`, and continue with `registered: false`.
4. **CLI.** `--cli`; else the preset's `roles.R.cli`; else, when `R` is not `session`, the preset's
   `roles.worker.cli`; else `claude`. A CLI with no (valid) definition is an operational error, exit 1:
   `gig: unknown CLI "C" (known: agy, claude, codex, kimi)`.
5. **Model and effort**, each independently: the flag; else the preset's `roles.R` field — **unless**
   `--cli` replaced the CLI the preset chose for `R` (then preset model/effort are not used); else the CLI
   definition's `roles.R` entry; else, when `R` is not `session`, its `roles.worker` entry; else empty
   (the CLI's own default applies). In G1 the built-in preset sets no model or effort, so this reduces to
   flag → CLI `roles.R` → CLI `roles.worker` (non-session) → empty.
6. **Commands.** Substitute `{model}`, `{effort}`, `{dir}`, `{role}` into `start` and `run`, applying the
   empty-placeholder drop rule.

A pinned `worker` model does not flow to `review` or `quick`: each takes its own CLI-definition entry first.

`--model` and `--effort` values pass through verbatim (one line, no validation against `can.effort` on
the one-launch path), consistent with "flags are never saved" and fab's behavior.

When the resolved CLI has no `{effort}` placeholder in `start` or `run` (agy, kimi) and `--effort` was
given, gig adds a warning (`warning: CLI "agy" takes no effort; --effort ignored`) and reports
`effort` as empty.

Expected results on the built-in assignment (the "Behavior to test" table):

| Invocation | cli | model | effort |
|---|---|---|---|
| `gig who` / `gig who session` | claude | opus | high |
| `gig who worker` | claude | sonnet | high |
| `gig who review` | claude | opus | high |
| `gig who quick` | claude | sonnet | medium |
| `gig who session --cli codex` | codex | gpt-6-astra | high |
| `gig who worker --cli codex` | codex | gpt-6-astra | high |
| `gig who review --cli codex` | codex | gpt-5.6-sol | xhigh |
| `gig who quick --cli codex` | codex | gpt-5.6-luna | low |
| `gig who foo` (unknown) | claude | sonnet | high (worker's entry) + warning, `registered: false` |

### 5. The JSON envelope (`src/internal/envelope` or similar)

Every `--json` output is one JSON object on stdout:

```json
{ "schema": 1,
  "result": {
    "role": "review", "registered": true, "preset": "claude",
    "cli": "codex", "model": "gpt-5.6-sol", "effort": "xhigh",
    "command": { "start": ["codex", "…"], "run": ["codex", "exec", "…"], "prompt": "stdin" },
    "env": {}, "can": { "run": true, "effort": ["low","medium","high","xhigh"], "resume": false, "native": false },
    "skill_prefix": "$" },
  "sources": [
    { "layer": "flag",   "set": { "cli": "codex" } },
    { "layer": "preset", "name": "claude", "set": { "cli": "claude" } },
    { "layer": "cli",    "name": "codex", "set": { "model": "gpt-5.6-sol", "effort": "xhigh" } } ],
  "warnings": [] }
```

- `sources` is ordered by precedence; the first layer that sets a field wins; shadowed values stay
  visible (above, the preset's `cli: claude` is shadowed by the flag). G1 emits only the layers that exist
  in G1: `flag`, `preset` (built-in `claude`), `cli`. The `hook`, `config` and `repo` layers are added by
  G2/G4 when those sources exist. A layer appears even when its `set` is empty (`flag` with no flags →
  `"set": {}`).
- The `cli` layer's `set` lists the model and effort it supplied for the role (including the
  worker-entry fallback for non-session roles); fields set by a higher layer are still listed there,
  shadowed.
- `env` is the definition's `env` map (references, never values); `{}` when none. `command.run` is
  omitted/`null` when the definition has no `run`. Arrays are JSON arrays of strings after substitution.
- `warnings` is always present (array of strings; `[]` when none). Warnings also go to stderr.
- **List commands** (`gig clis --json`) put an array in `result` and omit `sources`.
- **Errors with `--json`**: print `{ "schema": 1, "error": { "code": "usage" | "operational", "message": "…" } }`
  on stdout **and** the message on stderr, with exit 2 (`usage`) or 1 (`operational`). This includes
  flag-parse errors raised by cobra before `RunE` (e.g. `gig who --bogus --json`), so `--json` must be
  detected from the raw arguments when parsing fails.

### 6. Commands

`gig who [role] [--cli C] [--model M] [--effort E] [--json]` — print the decision. Exit 0; 1 unknown CLI
(or unset `$HOME`); 2 usage (bad flag, too many args, invalid role name). `--preset` is **not** accepted
in G1 (it is an unknown flag → exit 2); it arrives in G2. Extra arguments after `--` are G3 (start/run).

Human form (user decision: aligned columns — field, value, source). Commands are printed shell-quoted
for reading; empty values print as `-` with source `cli default`:

```
role     review        shipped
preset   claude        built-in
cli      codex         --cli
model    gpt-5.6-sol   cli codex
effort   xhigh         cli codex
prompt   stdin         cli codex
start    codex --dangerously-bypass-approvals-and-sandbox -m gpt-5.6-sol -c model_reasoning_effort=xhigh
run      codex exec --dangerously-bypass-approvals-and-sandbox -m gpt-5.6-sol -c model_reasoning_effort=xhigh
```

Source labels: role → `shipped` | `unregistered`; preset → `built-in`; cli → `--cli` | `preset claude`;
model/effort → `--model`/`--effort` | `cli <name>` | `cli default` (empty). When there is no `run`,
the `run` line reads `run      -        (CLI has no headless form)`. Warnings go to stderr only.

`gig clis [--json]` — list every definition (shipped and user, after overrides), sorted by name. Exit 0;
1 unset `$HOME`. Human form: aligned `NAME  SOURCE  DESCRIPTION` columns. JSON: `result` is an array of
`{ "name", "source": "shipped" | "user", "path"? (user only), "description", "extends"?, "can" }`
(enough to pick a CLI; full detail is `show`); `warnings` lists skipped invalid user files.

`gig clis show <name> [--json]` — show one definition, flattened through `extends`, with its source.
Exit 0; 1 unknown name / unset `$HOME`; 2 usage (missing or extra arg). Human form: the flattened
definition as YAML preceded by `# <name> (shipped)` or `# <name> (user: <path>)`. JSON: `result` is
`{ "name", "source", "path"?, "description", "extends"?, "start", "run"?, "prompt", "roles", "can",
"env", "skill_prefix" }` with placeholders left unsubstituted.

Help text follows the toolkit help standard: short summary first, usage examples after the flags.
Update `main.go`'s `Long` text (it currently says role commands are not implemented).

### 7. Tests first (Constitution IX, plan Rules 5 and 6)

The failing tests are written and committed **first**, in their own commit whose message starts with
`test:`; the implementation follows in later commits. Command tests build the binary (existing
`TestMain` in `src/cmd/gig/main_test.go`) and assert on stdout, stderr and exit code, with `$HOME`
pointed at a `t.TempDir()` (the existing `run` helper inherits the real environment — it must gain a
way to set `HOME`/env per test so no test reads the real `~/.config/gig/`). Unit tests in
`src/internal/...` are welcome for substitution/validation details.

Minimum behaviors to test (the G1 Brief's list):

- `gig who` with no role equals `gig who session`; each shipped role on `claude` and on `--cli codex`
  gives the model and effort in the table in § 4.
- `gig who review --cli codex --json` matches the envelope shape, with `sources` in order (`flag`,
  `preset`, `cli`) and the `cli` layer supplying model and effort.
- `--model` and `--effort` override; `--cli` re-derives model and effort from that CLI.
- An unknown role warns on stderr, resolves as a worker, and reports `registered: false`.
- An unknown CLI exits 1; a bad flag exits 2; with `--json` both print the error envelope on stdout.
- Placeholder rules: `{dir}` and `{role}` substitute; an empty `{effort}` drops its argument and the bare
  flag before it; an unknown placeholder fails validation.
- A user file in `clis/` overrides a shipped definition of the same name and can add a new one;
  `extends` plus `env` works; a literal `env` value is refused.
- `gig clis --json` lists every definition with `source: shipped | user`.
- Config root: `$XDG_CONFIG_HOME` cannot move it; unset `$HOME` is an actionable error.
- Help-dump tree now lists `who` and `clis` (update `TestHelpDump_Envelope`'s expected names).

### 8. Docs with the code (plan Rule 7)

In the same change:

- `docs/site/skill.md`: replace the "scaffold" status with what exists now — `gig who`, `gig clis`,
  `gig clis show`, the envelope, exit codes, the four roles, the built-in assignment, and that presets,
  `start`/`run`, hooks and `models` are not there yet (never describe a command that does not exist).
  Then `just sync-skill` so `src/cmd/gig/skill.md` matches (a test enforces it).
- `README.md`: update Status / Commands / "What it will own" to match (no env-var overrides; presets are
  the only saved choice — the current README wrongly mentions "overrides from … the environment").
- Help-dump expectations in `main_test.go`.
- Memory files are written at hydrate (see Affected Memory).

## Affected Memory

- `cli/commands`: (new) `gig who`, `gig clis`, `gig clis show` — arguments, flags, human and JSON output, exit codes
- `cli/json-envelope`: (new) the `schema: 1` envelope: `result`, `sources` layers and ordering, `warnings`, the error envelope
- `resolution/agent-cli-definitions`: (new) definition file format, placeholders and the empty-drop rule, `extends`, `env`, validation, shipped set and its provenance, user overrides
- `resolution/roles-and-resolver`: (new) the four shipped roles, unknown-role handling, resolver steps 1/4/5/6 on the built-in assignment, config root

## Impact

- **New packages** under `src/internal/`: config root, CLI definitions (+ embedded shipped YAML), roles,
  resolver, envelope. Names are the implementer's choice within Constitution VIII.
- **New command files** in `src/cmd/gig/`: `who.go`, `clis.go`; registered in `main.go`.
- **New dependency**: a YAML parser (`gopkg.in/yaml.v3`) in `src/go.mod`/`go.sum`.
- **Tests**: `src/cmd/gig/main_test.go` (or new `who_test.go`, `clis_test.go`) gains an env-controlled
  run helper; unit tests in the new packages.
- **Docs**: `docs/site/skill.md`, `src/cmd/gig/skill.md` (via `just sync-skill`), `README.md`.
- **No external systems**: nothing installs, restarts, or touches the user's real config (plan Rule 10).
- **Downstream contract**: the envelope shape and `gig clis` output defined here are what fab F1 and
  hexokit H1/H2 parse; later steps add layers and fields as optional, never reshape.

## Open Questions

- None blocking. The two plan-listed G1 questions were answered at intake (kimi: empty model; `gig who`
  human layout: aligned columns).

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Scope is the G1 Brief only; no presets, `--preset`, start/run, hooks, role registration or models | Plan Rule 2 and the user's instruction "implement only the G1 Brief" | S:95 R:85 A:95 D:95 |
| 2 | Certain | Tests committed first in a separate `test:` commit; command tests run the built binary with `$HOME` in a temp dir | Constitution IX, VIII; plan Rules 5 and 6 | S:95 R:70 A:95 D:95 |
| 3 | Certain | Config root `$HOME/.config/gig`, `$XDG_CONFIG_HOME` ignored, unset `$HOME` exits 1 with an actionable message | Plan § Files and G1 Brief; toolkit config-home standard | S:95 R:80 A:95 D:95 |
| 4 | Certain | Kimi ships no model for any role; `-m` drops out and kimi uses the user's default_model | Asked — user chose "Empty" over this machine's openrouter alias or a guessed managed alias; matches fab 2.31.1 | S:95 R:85 A:90 D:90 |
| 5 | Certain | `gig who` human output is aligned columns: field, value, source; commands shell-quoted on `start`/`run` lines | Asked — user chose the aligned-columns layout | S:95 R:90 A:90 D:90 |
| 6 | Certain | `skill_prefix` is `$` for codex and `/` for claude, agy and kimi | Ported from fab 2.31.1 `internal/agent/skill_prompt.go` | S:70 R:85 A:85 D:85 |
| 7 | Certain | Shipped claude/codex/agy flags and models ported from fab v2.31.1 defaults.yaml (fab default/doing/review/fast → session/worker/review/quick), verified against installed claude 2.1.325, codex-cli 0.172.0 and kimi 2.7.3; agy unverified (not installed) | Plan G1 Brief requires porting from fab and recording the source in `description` | S:80 R:80 A:80 D:80 |
| 8 | Certain | agy and kimi drop fab's `sh -c … "$(cat)"` wrapper and use `prompt: flag:-p` with plain argv | Plan Decision "argument lists … and no shell"; Reference table lists `prompt: flag:-p` for both | S:85 R:80 A:85 D:85 |
| 9 | Confident | G1's lookups use a built-in assignment equal to the shipped `claude` preset, reported as `preset: "claude"`, layer `preset` with source label `built-in` | G1 Brief "every lookup uses the built-in assignment"; G2 makes it real without changing the envelope shape | S:80 R:80 A:75 D:75 |
| 10 | Confident | G1 `sources` emits only `flag`, `preset`, `cli` layers; `hook`, `config`, `repo` are added by G2/G4 | Those sources do not exist yet; adding layers later is an additive change under schema 1 | S:70 R:80 A:75 D:70 |
| 11 | Certain | `--preset` is rejected as an unknown flag (exit 2) in G1 | G1 Brief: "`--preset` is accepted in G2" | S:80 R:90 A:80 D:75 |
| 12 | Confident | `extends` flattening for CLI definitions: child over parent per field; `roles`, `env`, `can` merge by key; lists replaced whole; chain ≤ 5, cycle is a validation error | Mirrors the plan's preset `extends` rule ("child over parent, per field", chain of 5); the plan states no list semantics | S:60 R:75 A:70 D:60 |
| 13 | Confident | A user `clis/<name>.yaml` replaces the shipped definition of the same name wholesale (no implicit merge) | Plan: files "override or add"; merging a same-named file would be a second override mechanism next to `extends` | S:65 R:75 A:70 D:65 |
| 14 | Certain | `result.env` shows `$NAME` references verbatim, never expanded values | Constitution VII (never print credentials) | S:75 R:85 A:90 D:85 |
| 15 | Confident | `resume: false` for all four shipped CLIs | Plan's example shows `resume: false`; no gig behavior uses it yet | S:55 R:90 A:65 D:65 |
| 16 | Confident | `gig clis --json` result entries carry name, source, path (user), description, extends, can; `clis show` carries the full flattened definition with placeholders unsubstituted | Plan says only "list or show … and where each comes from"; this is the minimal useful shape for H2 | S:55 R:75 A:70 D:60 |
| 17 | Certain | `--json` error envelope also covers cobra flag-parse errors (detect `--json` in raw args) | Plan § JSON envelope: "a failed command with `--json` prints" the error envelope; Brief tests "a bad flag exits 2 … with `--json` … error envelope" | S:85 R:85 A:80 D:80 |
| 18 | Confident | Add `gopkg.in/yaml.v3` as the YAML parser | Definition files are YAML; yaml.v3 is the de-facto Go choice and the sibling toolkit repos use it | S:60 R:80 A:80 D:80 |
| 19 | Confident | Invalid user definition files are skipped with a warning (shipped of same name stays); a CLI whose only definition is invalid resolves as unknown (exit 1) naming the file | Constitution III (fail-open on optional sources); plan silent on read-time handling of bad user files | S:45 R:75 A:55 D:50 |
| 20 | Confident | One-launch `--model`/`--effort` are not validated against `can.effort`; `--effort` on a CLI with no `{effort}` placeholder warns and resolves empty | Plan defines validation only for preset writes; fab passes values verbatim | S:40 R:80 A:55 D:45 |

20 assumptions (11 certain, 9 confident, 0 tentative, 0 unresolved).
