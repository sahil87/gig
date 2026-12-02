# gig, first cut — one owner for "which agent for what, and how to start it"

> Plan doc, written 2026-12-01 from a `/fab-discuss` session in hexokit. Design studies, all in this
> repo: `docs/wiki/gig-design-options.html`, `docs/wiki/gig-default-roles.html`,
> `docs/wiki/gig-contract-options.html`. Where a study and this plan disagree, this plan wins. Facts
> about fab-kit and hexokit were verified against fab 2.31.1 and hexokit `main` between 2026-11-23 and
> 2026-12-01.

**Your involvement.** Three releases (**R1** gig, **R2** fab-kit, **R3** final) and one secret on the
gig repo. Everything else is merged under whatever queue mode you confirm with the operator.

**Problem.** Agent orchestration keeps asking one question: which agent CLI, model and effort for this
role, and how do I start it. Today the answer is split.

1. **fab-kit holds how to launch**: `fab agent`, the `clis` table, `agent.session`, `agent.workers`,
   `agent.profiles`, `agent.preset`, `agent_presets`.
2. **hexokit holds where it applies**: group and workspace presets in tmux options, handed to fab through
   `FAB_AGENT_PRESET`, but only on tabs hexokit spawns.
3. **Each reaches into the other.** hexokit calls `fab agent` to start an agent even in a repo without
   fab, and its Settings > Agents page edits fab's file through fab's CLI.
4. **The seam leaks.** `fab agent` typed in a shell you opened yourself ignores the group's preset.

---

## Goal

```
            ┌──────────── gig ────────────┐
 fab  ────▶ │ agent CLI definitions       │ ◀──── hexokit
 (stages    │ roles · presets             │       (tab, group, workspace
  → roles)  │ who · start · run           │        presets; Settings UI)
            └─────────────────────────────┘
                     ▲
                 you, in any shell
```

`gig` owns the agent CLI definitions, the roles, the presets and the lookup. fab and hexokit ask it.
Starting an agent by hand gets the same answer an orchestrator would get in that place.

---

## Decisions (do not reopen at intake)

| Decision | Choice |
|---|---|
| Tool | Its own repo and Go binary, `gig`, a shll toolkit tool. The CLI and its JSON are the only contract |
| Commands | `gig who [role]` prints the decision; `gig start [role]` starts the agent interactively; `gig run [role]` runs it headless with the prompt on stdin. Resolving never starts anything. The role is positional; omitted means `session` |
| Roles | Four shipped: `session` (who you talk to), `worker` (who does the work), `review` (who checks the work), `quick` (who does the small stuff). Session and worker are kinds of agent, not launch modes: `gig start worker` is a worker you can talk to. Tools may register more. No parent field and no strength scale |
| Unset roles | Every role other than `session` takes `worker`'s CLI when it has none of its own. An unregistered role name is treated the same way, with a warning |
| Presets | The only saved configuration. A scope stores a preset name; one preset is active; the nearest scope wins; presets never merge. A preset may `extends` another. No per-role settings are saved outside a preset |
| Lookup order | `--preset` flag, then the context hook, then the user's `config.yaml`, then the repo's `gig.yaml`, then the built-in preset `claude` |
| No environment overrides | gig reads no preference from environment variables (toolkit config-home standard). Scoped overrides come from the context hook |
| One-launch overrides | `--cli`, `--model`, `--effort` on `who`, `start` and `run`. Never saved. Extra arguments pass through after `--` |
| Context hook | A registered command, run on every lookup that has no `--preset`. 300 ms limit. Prints a preset name. No output, a failure or a timeout means skipped. No cache |
| Repo file | `gig.yaml` at the repo root, ranked below the user's config. It may name a preset and define presets. Role assignments only; anything else is ignored with a warning |
| Agent CLI definitions | Data files, one per CLI, argument lists with placeholders and no shell. The shipped set is embedded in the binary; files under `~/.config/gig/clis/` override or add |
| One model through several CLIs | A CLI definition may `extends` another and add `env` entries whose values name environment variables, so no key is stored |
| JSON | Every `--json` output is `{ "schema": 1, "result": …, "sources": … }` |
| Writes | Whole-preset writes for tools (`gig preset put`), field edits for people (`gig preset set`). All writes validate first and replace the file atomically |
| fab without gig | fab falls back to Claude Code with its default model for every role and says once that gig is missing |
| Migration | None. A later fab-kit step deletes the old agent keys and moves fab's machine config to `~/.config/fab-kit/` |

---

## Reference: the contracts

Every step builds part of this. It is the specification the tests are written from.

### Files

```
~/.config/gig/                    fixed root; $XDG_CONFIG_HOME is not honored; unset $HOME is an error
  config.yaml                     preset: <name>          (the only key)
  presets/<name>.yaml             one preset per file
  clis/<name>.yaml                one agent CLI definition per file
  roles.d/<tool>.yaml             roles registered by one tool
  hooks.d/<name>.yaml             one context hook per file
<repo root>/gig.yaml              preset: <name>  and/or  presets: { <name>: <preset> }
```

Names of presets, CLIs, roles, tools and hooks match `^[A-Za-z0-9_][A-Za-z0-9_-]{0,63}$`.

### A preset

```yaml
description: Session on Claude; worker, review and quick on Codex
extends: claude            # optional; one parent; a chain may be at most 5 long; a cycle is an error
roles:
  worker: { cli: codex }   # each role may set cli, model, effort; all optional
```

Shipped presets, embedded in the binary and read-only:

| Preset | Contents |
|---|---|
| `claude` | `roles: { session: { cli: claude }, worker: { cli: claude } }`. The built-in default |
| `codex` | `roles: { session: { cli: codex }, worker: { cli: codex } }` |
| `claude-codex` | `extends: claude`, `roles: { worker: { cli: codex } }` |
| `claude-kimi` | `extends: claude`, `roles: { worker: { cli: kimi } }` |

A user preset may not take a shipped preset's name. When the same name is defined in more than one
place, the order is user `presets/`, then the repo's `gig.yaml`, then shipped.

### An agent CLI definition

```yaml
description: OpenAI Codex CLI
start: [codex, --dangerously-bypass-approvals-and-sandbox, -m, "{model}", -c, "model_reasoning_effort={effort}"]
run:   [codex, exec, --dangerously-bypass-approvals-and-sandbox, -m, "{model}", -c, "model_reasoning_effort={effort}"]
prompt: stdin              # stdin | argument (appended as the last argument) | flag:<name> (e.g. flag:-p)
roles:
  session: { model: gpt-6-astra,  effort: high }
  worker:  { model: gpt-6-astra,  effort: high }
  review:  { model: gpt-5.6-sol,  effort: xhigh }
  quick:   { model: gpt-5.6-luna, effort: low }
can: { run: true, effort: [low, medium, high, xhigh], resume: false, native: false }
skill_prefix: "$"
# optional:  extends: <cli>     env: { NAME: "$OTHER_VAR" }
```

- Placeholders: exactly `{model}`, `{effort}`, `{dir}` (the name of the directory gig was called from)
  and `{role}`. Anything else in braces is a validation error.
- An argument that contains a placeholder whose value is empty is dropped. If the argument before it is
  a flag (starts with `-`) and contains no placeholder of its own, that flag is dropped too.
- `run` may be absent; then `can.run` is false and `gig run` fails for that CLI with exit 1.
- `env` values must be `$NAME` references. A literal value is a validation error.

Shipped definitions, ported from fab 2.31.1's `defaults.yaml` (flags as fab has them at intake; verify
each against the installed CLI):

| CLI | session | worker | review | quick | Notes |
|---|---|---|---|---|---|
| `claude` | opus, high | sonnet, high | opus, high | sonnet, medium | `start` names the session with `-n {dir}`; `prompt: stdin`; `can.native: true` |
| `codex` | gpt-6-astra, high | gpt-6-astra, high | gpt-5.6-sol, xhigh | gpt-5.6-luna, low | `prompt: stdin` |
| `agy` | gemini-3.1-pro-high | gemini-3.1-pro-high | gemini-3.1-pro-high | gemini-3.6-flash-low | No effort; `prompt: flag:-p`; run adds `--print-timeout 120m` |
| `kimi` | Kimi 3.1 Pro | Kimi 3.1 Pro | Kimi 3.1 Pro | Kimi 3.1 Pro | No effort; `prompt: flag:-p`; the exact model id is confirmed from the `kimi` CLI at intake |

### How a role is resolved

Given a role `R` and optional flags:

1. **Role.** If `R` is not shipped or registered, warn on stderr and continue.
2. **Preset.** The first of: `--preset`; the first context hook that answers; `config.yaml`; the
   nearest `gig.yaml` from the working directory up to the git top level; `claude`. A name that is not
   defined is skipped with a warning, and the next source is tried.
3. **Flatten** the preset through `extends`, child over parent, per field.
4. **CLI.** `--cli`; else the preset's `roles.R.cli`; else, when `R` is not `session`, the preset's
   `roles.worker.cli`; else `claude`. A CLI that has no definition is an error (exit 1).
5. **Model and effort**, each on its own: the flag; else the preset's `roles.R` field, unless `--cli`
   replaced the CLI the preset chose for `R`; else the CLI definition's `roles.R` entry; else, when
   `R` is not `session`, its `roles.worker` entry; else empty. Empty means the CLI's own default
   applies.
6. **Commands.** Substitute placeholders into `start` and `run`.

A pinned `worker` model does not flow to `review` or `quick`: they take their own entry from the CLI
definition.

### The JSON envelope

```json
{ "schema": 1,
  "result": {
    "role": "review", "registered": true, "preset": "claude-codex",
    "cli": "codex", "model": "gpt-5.6-sol", "effort": "xhigh",
    "command": { "start": ["codex", "…"], "run": ["codex", "exec", "…"], "prompt": "stdin" },
    "env": {}, "can": { "run": true, "effort": ["low","medium","high","xhigh"], "resume": false, "native": false },
    "skill_prefix": "$" },
  "sources": [
    { "layer": "flag",   "set": {} },
    { "layer": "hook",   "name": "hexokit", "detail": "group hexokit", "set": { "preset": "claude-codex" } },
    { "layer": "config", "set": { "preset": "claude" } },
    { "layer": "repo",   "path": "/src/app/gig.yaml", "set": {} },
    { "layer": "preset", "name": "claude-codex", "set": { "cli": "codex" } },
    { "layer": "cli",    "name": "codex", "set": { "model": "gpt-5.6-sol", "effort": "xhigh" } } ],
  "warnings": [] }
```

`sources` is ordered by precedence; the first layer that sets a field wins, and shadowed values stay
visible. List commands put an array in `result` and omit `sources`. A failed command with `--json`
prints `{ "schema": 1, "error": { "code": "usage" | "operational", "message": "…" } }` on stdout as well
as the message on stderr.

### Commands

| Command | Does | Exit codes |
|---|---|---|
| `gig who [role] [--preset P] [--cli C] [--model M] [--effort E] [--json]` | Print the decision. Human form: one line per field with its source | 0; 1 unknown CLI; 2 usage |
| `gig start [role] [same flags] [-- args…]` | Replace the gig process with the `start` command, in the current directory, extra args appended | the agent's; 1; 2 |
| `gig run [role] [same flags] [-- args…]` | Read the prompt from stdin, run the `run` command, pass its output and exit code through | the agent's; 1 when the CLI cannot run headless; 2 |
| `gig clis [--json]`, `gig clis show <name> [--json]` | List or show CLI definitions and where each comes from (shipped or user) | 0; 1 |
| `gig models [cli] [--json] [--refresh]` | Models each CLI offers, from a cache. Never used by `who`, `start` or `run` | 0; 1 |
| `gig preset ls`, `show <name>` (`--json`) | List or show presets, with source and whether each is the machine default | 0; 1 |
| `gig preset use <name>`, `use --clear` | Set or clear the machine default in `config.yaml` | 0; 1; 2 |
| `gig preset put <name> [--json]` | Create or replace a user preset from a JSON preset on stdin | 0; 1; 2 |
| `gig preset set <name> <role>.<cli\|model\|effort> <value>`, `unset <name> <role>.<field>`, `set <name> description <text>`, `set <name> extends <parent>` | Edit one field of a user preset, creating the preset if it does not exist | 0; 1; 2 |
| `gig preset cp <from> <to>`, `mv <from> <to>`, `rm <name>` | Copy (any preset), rename or delete (user presets only) | 0; 1; 2 |
| `gig role ls [--json]`, `role add <name> --by <tool> [--about <text>]`, `role rm <name> --by <tool>` | List roles; register or remove one in `roles.d/<tool>.yaml`. `add` is idempotent | 0; 1; 2 |
| `gig hook ls [--json]`, `hook add <name> -- <argv…>`, `hook rm <name>` | Manage context hooks. `add` replaces a hook of the same name | 0; 1; 2 |

Validation on every preset write: the name rule; not a shipped name; role keys are shipped or
registered roles; `cli` has a definition; `effort` is in that CLI's `can.effort` when the list exists;
`model` is one line, at most 128 characters; `extends` names an existing preset and makes no cycle.
A refused write changes nothing.

### The context hook

`hooks.d/<name>.yaml` holds `argv: [..]`. On a lookup with no `--preset`, gig runs each hook in name
order: the argv directly (no shell), with the caller's environment and working directory, and
`{"role": "<R>", "cwd": "<dir>"}` on stdin. A hook answers with `{"preset": "<name>", "source":
"<text>"}` on stdout. Exit 0 with empty output means "nothing to say". A non-zero exit, invalid JSON
or more than 300 ms means skipped, with a warning. The first answer wins.

---

## Rules for the operator executing this plan

1. **Plan path.** Workers read this file from the gig main checkout:
   `/home/sahil/code/sahil87/gig/fab/plans/sahil/26-12-01-gig-first-cut.md`. Use that absolute path in
   every entry's task, including the fab-kit and hexokit steps. If it is not on gig's `main`, stop and
   tell the user.
2. **Repos.** `gig` = `/home/sahil/code/sahil87/gig`, `fab-kit` = `/home/sahil/code/sahil87/fab-kit`,
   `hexokit` = `/home/sahil/code/sahil87/hexokit`, `shll` = `/home/sahil/code/sahil87/shll`. One fab
   change per code step, started with `/fab-new` in a fresh worktree off `main`, using the step's Brief.
3. **Queue calls.** A step whose dependency is marked *released* cannot be verified by the engine, so
   hold it out and queue it when the user confirms the release:
   - Call 1: G1, G2, G3, G4, G5 (each depends on the one before).
   - After **R1**: S1 and F1.
   - After **R2**: H1, then H2 (depends on H1), then F2 (depends on H2).
   - **R3** is the user's. Record a `note` item for each of R1, R2 and R3 when it becomes the next thing.
4. **Check before queueing a held step.** After R1, `gig who --json` must print a `schema: 1` envelope
   on this machine. After R2, `fab --version` must be the release that contains F1. If not, say so and
   do not queue.
5. **Tests first, visibly.** Every code step writes its failing tests before the code and commits them
   separately, first, with a message starting `test:`. The implementation follows in later commits.
   The Brief's "Behavior to test" list is the minimum set. Review rejects a step whose tests arrive in
   the same commit as the code they cover, or whose listed behaviors lack a test. This is gig's
   Constitution IX and applies to the fab-kit, shll and hexokit steps of this plan too.
6. **Tests run the binary.** In gig, command tests build the binary and assert on stdout, stderr and
   the exit code, with `$HOME` pointed at a temporary directory. No test reads or writes the real
   `~/.config/gig/`, `~/.fab-kit/` or a live hexokit.
7. **Docs with the code.** Each step updates `docs/site/skill.md` (then `just sync-skill`), `README.md`,
   the help-dump expectations and the memory files it touches, in the same change. The skill page must
   never describe a command that does not exist yet.
8. **Merge mode** is not set by this plan. Resolve it the usual way and confirm it with the user.
9. **hexokit PR evidence.** H1 and H2 follow hexokit's constitution: Playwright verification and
   before/after `just demo` recordings on desktop and mobile where the UI changes.
10. **Nothing installs or restarts.** No step installs a binary, restarts a daemon, or edits the user's
    real config. Releases are the user's.

---

## Steps and dependencies

| ID | Repo | Step | Depends on | Size | Gate |
|---|---|---|---|---|---|
| **G1** | gig | CLI definitions, roles, `gig who`, `gig clis`, the JSON envelope, one-launch flags | — | L | — |
| **G2** | gig | Presets: shipped set, `extends`, `config.yaml`, the repo's `gig.yaml`, every `gig preset` command | G1 | L | — |
| **G3** | gig | `gig start` and `gig run` | G2 | M | — |
| **G4** | gig | Context hooks and role registration | G3 | M | — |
| **G5** | gig | `gig models`: discovery with a cache | G4 | M | — |
| **R1** | — | Add the `HOMEBREW_TAP_TOKEN` secret to the gig repo; release gig; install it | G5 merged | S | **user action** |
| **S1** | shll | Register gig as a toolkit tool | R1 released | S | — |
| **F1** | fab-kit | fab resolves and starts agents through gig | R1 released | L | — |
| **R2** | — | Release fab-kit; update the installed `fab` | F1 merged | S | **user action** |
| **H1** | hexokit | Spawn path, operator and tab naming call gig; the context hook; tab-level preset storage | R2 released | L | — |
| **H2** | hexokit | Settings > Agents and the preset choosers read and write through gig; tab-level preset UI | H1 | L | — |
| **F2** | fab-kit | Replace `fab agent -o yaml` with `fab dispatch resolve`; remove the `fab agent` launcher and fab's agent config keys; move fab's machine config to `~/.config/fab-kit/` | H2 | L | — |
| **R3** | — | Release hexokit and fab-kit | H2, F2 merged | S | **user action** |

```
G1 ─ G2 ─ G3 ─ G4 ─ G5 ─ R1 ─┬─ S1
                             └─ F1 ─ R2 ─ H1 ─ H2 ─ F2 ─ R3
```

H1 waits for R2 on purpose: once hexokit stops passing `FAB_AGENT_PRESET`, fab's dispatched workers
only follow a group's preset if fab is already asking gig.

---

## Briefs

### G1 — Definitions, roles and `gig who` (gig)

Build the read path with no presets yet: every lookup uses the built-in assignment (`session` and
`worker` on `claude`).

- Packages under `src/internal/`: CLI definitions (embedded shipped set, user overrides from
  `~/.config/gig/clis/`, `extends`, `env`, placeholder substitution, validation), roles (the four
  shipped names), the resolver (steps 1, 4, 5 and 6 of "How a role is resolved"), and the envelope.
- The config root follows the config-home standard, with a test proving `$XDG_CONFIG_HOME` cannot move
  it and that an unset `$HOME` is an actionable error.
- Commands: `gig who`, `gig clis`, `gig clis show`. `--cli`, `--model`, `--effort`. `--preset` is
  accepted in G2.
- Ship the four CLI definitions from the Reference table. Confirm each flag against fab 2.31.1's
  `defaults.yaml` and record the source in the definition's `description`.

Behavior to test:
- `gig who` with no role equals `gig who session`; each shipped role on `claude` and on `--cli codex`
  gives the model and effort in the Reference table.
- `gig who review --cli codex --json` matches the envelope shape, with `sources` in order and the
  `cli` layer supplying model and effort.
- `--model` and `--effort` override; `--cli` re-derives model and effort from that CLI.
- An unknown role warns on stderr, resolves as a worker, and reports `registered: false`.
- An unknown CLI exits 1; a bad flag exits 2; with `--json` both print the error envelope.
- Placeholder rules: `{dir}` and `{role}` substitute; an empty `{effort}` drops its argument and the
  bare flag before it; an unknown placeholder fails validation.
- A user file in `clis/` overrides a shipped definition of the same name and can add a new one;
  `extends` plus `env` works; a literal `env` value is refused.
- `gig clis --json` lists every definition with `source: shipped | user`.

### G2 — Presets (gig)

- Shipped presets embedded; user presets in `presets/`; `config.yaml`; discovery of the nearest
  `gig.yaml` up to the git top level; `extends` flattening; resolver steps 2 and 3.
- Every `gig preset` command in the Commands table, with the validation rules and atomic writes.
- `--preset` on `who`.

Behavior to test:
- The four shipped presets resolve every role as their definitions say, including `claude-codex` giving
  `review` Codex's review model and `session` staying on Claude.
- Lookup order: `--preset` beats `config.yaml`, which beats the repo's `gig.yaml`, which beats
  `claude`; each shows in `sources`.
- An undefined preset name in `config.yaml` or `gig.yaml` warns and falls through; in `--preset` it
  exits 1.
- `extends`: child fields win; a chain of five works; a longer chain or a cycle is refused on write
  and warned about on read.
- A repo `gig.yaml` may define and select a preset; a key other than `preset` and `presets` is ignored
  with a warning; a user preset of the same name wins over the repo's.
- `put` creates and replaces from stdin JSON and refuses each validation failure without changing the
  file; `set` and `unset` edit one field and create the preset when missing; `cp` copies a shipped
  preset into an editable one; `mv` and `rm` refuse shipped presets; `use` and `use --clear` write
  `config.yaml`.
- A pinned `worker` model does not flow to `review`.
- `gig preset ls --json` marks the machine default and each preset's source.

### G3 — `gig start` and `gig run` (gig)

- `start` replaces the process with the resolved `start` command (same working directory, the
  definition's `env` references resolved from the caller's environment, extra args appended).
- `run` reads the prompt from stdin and delivers it per the definition's `prompt` mode, streams the
  agent's stdout and stderr, and exits with its code.
- Tests use fake agent CLIs: small scripts placed on `PATH` in a temp directory and matching user
  definitions in the temp config, which record their arguments, environment and stdin.

Behavior to test:
- `gig start worker --preset claude-codex -- --foo` runs the Codex `start` arguments with `--foo` last,
  in the caller's directory.
- `gig run quick` delivers the prompt by stdin, by last argument and by flag, for definitions using
  each `prompt` mode; output and exit code pass through.
- `gig run` on a definition without `run` exits 1 with a message naming the CLI.
- An agent binary that is not on `PATH` exits 1 with an actionable message.
- `env` references are passed to the agent; nothing is written to gig's stdout before the agent starts.

### G4 — Context hooks and role registration (gig)

- `hooks.d/`, `gig hook ls | add | rm`, and resolver step 2's hook stage with the contract in the
  Reference.
- `roles.d/`, `gig role ls | add | rm`. Registered roles count as known roles for preset validation.

Behavior to test:
- A hook that answers sets the preset and appears in `sources` with its name and `source` text;
  `--preset` skips hooks entirely.
- A hook that prints nothing, exits non-zero, prints invalid JSON or sleeps past 300 ms is skipped
  with a warning, and the lookup still succeeds from the next source.
- Two hooks run in name order and the first answer wins.
- The hook receives the caller's environment, working directory and the role on stdin.
- A hook naming an undefined preset warns and falls through.
- `role add` is idempotent, writes only its tool's file, and makes the role valid in a preset;
  `role rm` removes it; `role ls --json` lists shipped and registered roles with their owner.

### G5 — `gig models` (gig)

Port model discovery from fab-kit (`src/go/fab/internal/agentmodels`) so a settings page can offer
model choices.

- `gig models [cli] --json` returns, per CLI, the models it offers and the efforts each accepts, from
  a cache under the state directory (`$XDG_STATE_HOME/gig/`, default `~/.local/state/gig/`).
  `--refresh` re-runs discovery. A CLI with no discovery returns the models named in its definition.
- Discovery failures are warnings in the envelope, never a non-zero exit when any CLI succeeded.
- Assert that `who`, `start` and `run` never trigger discovery or read the cache.

Behavior to test: cache hit and miss; `--refresh`; a failing or slow discovery for one CLI still
returns the others with a warning; the fallback to definition models; the no-discovery-on-resolve
guarantee.

### R1 — Release gig (user action)

Add the `HOMEBREW_TAP_TOKEN` secret to `sahil87/gig`, run `just release minor`, and install the
result. Done when `gig who --json` prints a `schema: 1` envelope on this machine. Tell the operator.

### S1 — Register gig with shll (shll)

Add gig to the toolkit's tool list so `shll install gig`, `shll skill gig`, `shll update` and the
standards probes cover it, following how `wt` or `hop` is registered. Find the registry at intake.
Tests first, per the shll repo's conventions.

### F1 — fab resolves through gig (fab-kit)

- Wherever fab resolves a role today (`fab agent`, `fab dispatch start`, `fab batch`, the harness
  adapters' model seam), ask `gig who <role> --json` instead and use `result.command`,
  `result.model`, `result.effort`, `result.can` and `result.skill_prefix`.
- Stage → role: `intake` → `session`, `apply` and `review-pr` → `worker`, `review` → `review`,
  `hydrate` → `worker`, `ship` → `quick`. fab's own role names `default`, `doing`, `fast` and `hydrate`
  stay accepted on `fab agent` as aliases for one release.
- `fab agent [role] [-- args]` becomes `gig start <role> …`; `fab agent --headless` uses `gig run`.
  `fab agent -o yaml` keeps printing its current shape, built from gig's answer, until F2: hexokit
  still reads it until H1 lands.
- `fab agent presets` and `fab agent models` print a notice pointing at `gig preset ls` and
  `gig models`, and delegate.
- When `gig` is not on `PATH`: resolve every role to Claude Code with no model or effort flags, and
  print one notice per process. fab's old `agent.*`, `agent_presets` and `clis` keys are no longer
  read; if any are present, say once that they are ignored and that `gig preset` replaces them.
- `dispatch.*` is untouched.

Behavior to test (with a fake `gig` on `PATH` that records its arguments and returns canned envelopes):
- Each stage asks for the mapped role and launches the returned command.
- The native dispatch arm uses `result.model` and `result.effort`; a CLI whose `can.native` is false
  takes the pane or headless arm as today.
- `fab agent -o yaml` output is unchanged in shape for the default role.
- gig missing: the fallback command, and exactly one notice.
- Old agent keys present: ignored, one notice, no error.
- A gig error (exit 1) surfaces as fab's error with gig's message.

### R2 — Release fab-kit (user action)

Release fab-kit with F1 and update the installed `fab`. Tell the operator.

### H1 — hexokit asks gig (hexokit)

- **Spawn path.** `internal/riff` resolves the launcher from `gig who <role> --json` instead of
  `fab agent`, for interactive and headless starts. Remove `FAB_AGENT_PRESET` from the launcher
  resolution, the tab's `new-window`, the operator window and the operator run. When gig is missing,
  fall back to the default launcher hexokit already has.
- **Roles.** Spawned agent tabs use `session`; the operator chat uses `session`; the operator's
  unattended runs and tab auto-naming use `quick`. The spawn dialog's Agent Tier field lists
  `gig role ls` instead of fab's tiers.
- **Tab-level preset.** A window option `@rk_win_agent_preset`, added to the option registry, the
  setters in `internal/tmux`, the state the UI receives, and layout snapshots. A one-off pick in the
  spawn dialog is written to the new tab's option instead of an environment variable.
- **The hook.** A hidden command `xk gig-context` that reads `$TMUX_PANE`, then returns the tab's
  preset, else the group's (`@rk_ses_agent_preset`), else the workspace's (`@rk_srv_agent_preset`), as
  `{ "preset": …, "source": "tab <name>" | "group <name>" | "workspace <name>" }`, and prints nothing
  outside tmux or when none is set. It must answer well inside 300 ms and must not call the daemon.
  `rk agent setup` registers it with `gig hook add hexokit -- xk gig-context`, and `rk doctor` gains a
  row for it.
- **Old names.** A stored preset name that gig does not define shows as unknown, as today. The shipped
  names changed (`codex-review` and `codex-workers` are gone), so note this in the PR.

Behavior to test: the hook's tab, group, workspace order and its silence outside tmux; a spawn with a
one-off pick stamps the tab option and passes no environment variable; each role mapping; the gig
missing fallback; snapshot round trip of the tab option; the doctor row's states. Use a fake `gig`
for Go tests.

### H2 — Settings and choosers through gig (hexokit)

- **Settings > Agents.** "Use a preset" reads and writes the machine default with
  `gig preset use`. "Presets" lists with `gig preset ls --json`, edits with `gig preset put`,
  duplicates with `cp`, renames with `mv`, deletes with `rm`. The editor shows the four roles plus any
  registered ones; an unset field shows what applies, taken from `gig who <role> --preset <name>
  --json`. Model choices come from `gig models --json`. Shipped presets are read-only. Remove the
  leftover-settings box and every read or write of fab's `agent.*`, `agent_presets` and `clis`.
  The Dispatch section keeps using `fab config`.
- **Tab-level UI.** The same experience as groups: the tab's flyout card gets the always-present
  preset line and "Agent preset…" row, opening the same chooser with `inherit` resolving to group, then
  workspace, then machine default. Palette actions to set and clear a tab's preset. The tab row shows
  the preset name when the tab has its own.
- **Rename and delete** repoint or clear tab options as well as group and workspace ones.
- **gig missing.** The Agents tab says gig is not installed and how to install it; the choosers hide.

Behavior to test: each Settings action issues the right gig command and re-reads; a refused write
shows gig's message and changes nothing; the tab chooser's set, inherit and clear; rename and delete
with a tab, a group and a workspace using the preset; the gig-missing states. E2E and demo recordings
on desktop and mobile.

### F2 — Remove fab's agent config (fab-kit)

- **Replace `fab agent <stage> -o yaml`, do not just delete it.** fab's pipeline skills call it at every
  dispatch site (eight files under `src/kit/skills/` on fab-kit `main`, 2026-12-02) to decide how to
  dispatch a stage: it returns the role's CLI, model and effort, the `skill_prefix`, and a `dispatch`
  block with the rung (pane, native or headless) and command. The rung is fab's decision, made from
  `dispatch.mode` and the CLI's capabilities, so that query stays in fab. Add
  `fab dispatch resolve <stage> [-o yaml]` returning the stage's gig role, gig's answer for it
  (`result` from `gig who <role> --json`) and fab's `dispatch` block; move every skill, spec and memory
  reference to it in the same change; then delete `fab agent -o yaml`.
- Remove the `fab agent` launcher itself. `fab agent …` exits 2 with a pointer to `gig start`.
- Delete the `agent.session`, `agent.workers`, `agent.profiles`, `agent.preset`, `agent_presets` and
  `clis` registry rows, their resolver code, the role aliases, and `fab agent presets | models`.
- A fab migration removes those keys from the project file and the machine file, and moves the machine
  file from `~/.fab-kit/config.yaml` to `~/.config/fab-kit/config.yaml` (config-home standard). fab
  reads the old location for one release when the new one is absent, and says so.
- Update `docs/specs/config.md`, `stage-models.md`, `_cli-fab.md` and the config reference fence.

Behavior to test: the migration on a file with all the old keys, on one with none, and run twice; the
machine file move, including when both locations exist; fab with only `dispatch.*` left in its machine
config; the removed commands exit 2 with a pointer to gig; `fab dispatch resolve` for each stage, with
a fake `gig`, returns the mapped role, gig's fields and the right rung for a CLI with and without
`can.native`; no file under `src/kit/skills/` still mentions `fab agent`.

### R3 — Final releases (user action)

Release hexokit and fab-kit. Then, on this machine: set a group preset in hexokit, open a plain shell
tab in that group, and confirm `gig who worker` and `fab agent` both follow it.

---

## Open decisions (resolve at each step's intake)

| Step | Question |
|---|---|
| G1 | The exact `kimi` model id for Kimi 3.1 Pro, and each CLI's `skill_prefix` |
| G1 | The human (non-JSON) layout of `gig who` |
| G3 | Whether `gig start` should run the agent through the user's interactive shell, as fab does today so that rc-file exports are present, or leave that to the caller |
| G5 | Cache lifetime for `gig models` |
| S1 | Where shll keeps its tool registry |
| H1 | Where `gig hook add` is run from: `rk agent setup`, daemon start, or both |
| H2 | Whether a tab's preset is shown in the spawn dialog as the pick's default |

## Non-goals

- Running or supervising agents after they start.
- Any knowledge of tmux, panes or fab stages inside gig.
- Storing credentials.
- Importing existing fab agent settings.
- Carrying a one-off `--preset` into agents started later from inside that session, outside hexokit.
- Moving hexokit's agent state hooks, transcript readers or text injection into gig.
- Updating CLI definitions between gig releases.
