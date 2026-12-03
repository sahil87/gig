---
type: memory
description: "The five shipped roles and registered roles, unknown-role handling, preset selection and flattening, session and worker fallbacks for CLI selection and definition defaults, one-lookup overrides, command construction, and the fixed config root at $HOME/.config/gig."
---
# Roles and Resolver

**Domain**: resolution

## Overview

A role is a name for a job an agent does. The resolver turns a role plus optional one-lookup flags into a CLI, model, effort and ready-to-run argument lists, using the CLI definitions in [agent-cli-definitions](/resolution/agent-cli-definitions.md). It lives in `src/internal/resolve`; roles in `src/internal/roles`; the config root in `src/internal/config`. Nothing is kept between invocations: every answer is computed from files, flags and the working directory at call time (Constitution I). The resolver runs six steps: (1) classify the role, (2) select a preset, (3) flatten it through `extends`, (4) choose the CLI, (5) choose model and effort, (6) build the commands. Presets are described in [presets](/resolution/presets.md); the selection step is `src/internal/resolve/select.go`. Registered roles are in [role-registration](/resolution/role-registration.md) and the hook stage of selection is in [context-hooks](/resolution/context-hooks.md).

## Requirements

### Requirement: Shipped roles
gig SHALL ship five roles in this order: `session` (who you talk to), `orchestrator` (who coordinates the work), `worker` (who does the work), `review` (who checks the work), `quick` (who does the small stuff). `orchestrator` is a kind of session. `review` and `quick` are kinds of worker. gig assigns the roles meaning only for resolution. Roles have no configurable parent field or strength scale. Tools may register further roles ([role-registration](/resolution/role-registration.md)). A role is *known* when it is shipped or registered by at least one tool. Role, CLI, preset, tool and hook names share one rule, `^[A-Za-z0-9_][A-Za-z0-9_-]{0,63}$` (`roles.ValidName`).

### Requirement: Unknown roles
A role that passes the name rule but is neither shipped nor registered SHALL use the worker fallbacks. The resolver warns `role "<R>" is not registered; resolving it as a worker` (stderr as `warning: …`, and in `warnings`) and reports `registered: false`. Registered names use the same fallbacks. Every known role reports `registered: true` without an unknown-role warning. A role failing the name rule is a usage error (exit 2) raised by the command before resolving.

#### Scenario: Unknown role
- **GIVEN** `gig who foo --json` and no registration of `foo`
- **WHEN** the command runs
- **THEN** exit 0, stderr carries the warning, `result.registered` is `false`, and cli, model and effort are `claude`, `sonnet`, `high` (the worker's entry)

#### Scenario: Registered role
- **GIVEN** `foo` registered by a tool
- **WHEN** `gig who foo --json` runs
- **THEN** exit 0, no warning, `result.registered` is `true`, and cli, model and effort are the same worker values

### Requirement: Preset selection
Step 2 SHALL pick the first of: `--preset P`; the preset a context hook names ([context-hooks](/resolution/context-hooks.md)); the `preset` named in `~/.config/gig/config.yaml`; the `preset` named in the nearest repo `gig.yaml`; the shipped `claude`. The result is reported as `preset` in the decision. With `--preset`, no hook is started.

- An invalid `--preset` name is a usage error (exit 2) raised before the lookup. A `--preset` name that is not defined, or defined but unusable (missing parent, cycle, chain longer than 5), is an operational error (exit 1): `unknown preset "P" (known: <sorted usable names>)`; the read warning saying why an unusable preset was dropped is printed to stderr.
- A name in `config.yaml` or `gig.yaml` that is not a usable preset is skipped with `config.yaml names preset "x", which is not defined; skipped` (for the repo file the path replaces `config.yaml`), and the next source is tried. A hook that names such a preset is skipped the same way (`hook "h" names preset "x", which is not defined; skipped`) and the next hook is tried. Warnings are emitted only for sources actually tried: a `--preset` that wins hides the others, and a hook that wins hides `config.yaml` and `gig.yaml`.

#### Scenario: Lookup order
- **GIVEN** `--preset codex`, a hook answering `claude`, `config.yaml` naming `claude-codex` and `gig.yaml` naming `claude-kimi`
- **WHEN** `gig who worker --json` runs
- **THEN** the preset is `codex`; without `--preset` it is the hook's `claude`; without the hook it is `claude-codex`; without config it is `claude-kimi`; without the repo's preset it is `claude`

#### Scenario: Undefined name falls through
- **GIVEN** `config.yaml` naming `nope`
- **WHEN** `gig who` runs
- **THEN** exit 0, a skip warning on stderr, and the next source applies; `gig who --preset nope` exits 1

### Requirement: Flattening
Step 3 SHALL flatten the selected preset through `extends` (child over parent, per field) and read only the flattened result. The decision's preset is the selected preset's name.

### Requirement: CLI selection
For role `R`, the CLI is the first available value in this order: `--cli`, the flattened preset's `roles.R.cli`, the flattened preset's CLI for the fallback role, `claude`. The fallback is `session` for `orchestrator` and `worker` for `review`, `quick`, registered names and unknown names. For `session` and `worker`, only the role's own assignment is checked. The same rule supplies the fallback role for definition defaults.

A CLI with no valid definition is an operational error (exit 1). The message is `unknown CLI "C" (known: <sorted names>)`, with `; its definition <path> is invalid and was skipped` appended when an invalid user file is why it is missing.

#### Scenario: A preset splits session and worker CLIs
- **GIVEN** a preset `split` with `roles.session.cli: codex` and `roles.worker.cli: kimi`
- **WHEN** `gig who orchestrator --preset split` runs
- **THEN** it resolves to Codex. Adding `roles.orchestrator.cli: agy` to `split` makes it resolve to agy.

### Requirement: Model and effort
Model and effort are chosen independently. Each uses the first non-empty value from its flag, the flattened preset's `roles.R` field, and the selected CLI definition's entry. Only preset fields for `R` participate. The preset values apply when `--cli` is omitted or names the CLI that would resolve without the flag, including the implicit `claude` default. A flag that changes the CLI bypasses the preset's model and effort. `--model` and `--effort` pass through verbatim, subject to the effort warning below.

The definition supplies both defaults from `roles.R` when that entry exists. When the entire entry is absent, it uses the fallback role's entry, if present. Any field still empty uses the CLI's own default. A partial `orchestrator` entry supplies only its own fields, and the `session` entry supplies defaults when the `orchestrator` entry is absent.

#### Scenario: Pinned worker model
- **GIVEN** a user preset `pin` with `extends: claude` and `roles.worker: { model: haiku }`
- **WHEN** `gig who worker --preset pin` and `gig who review --preset pin` run
- **THEN** the worker's model is `haiku` (from the `preset` layer) and the reviewer's is `opus` (claude's own review entry)

#### Scenario: `--cli` repeats the implicit CLI
- **GIVEN** a preset `implicit-claude` with `roles.orchestrator: { model: haiku, effort: low }` and no session or orchestrator CLI assignment
- **WHEN** `gig who orchestrator --preset implicit-claude --cli claude` runs
- **THEN** it uses `haiku` and `low` from the preset. Using `--cli codex` selects `gpt-6-astra` and `medium` from the Codex definition.

On the default preset (`claude`):

| Invocation | cli | model | effort |
|---|---|---|---|
| `gig who` / `gig who session` | claude | opus | high |
| `gig who orchestrator` | claude | sonnet | medium |
| `gig who worker` | claude | sonnet | high |
| `gig who review` | claude | opus | high |
| `gig who quick` | claude | sonnet | medium |
| `gig who session --cli codex` | codex | gpt-6-astra | high |
| `gig who orchestrator --cli codex` | codex | gpt-6-astra | medium |
| `gig who worker --cli codex` | codex | gpt-6-astra | high |
| `gig who review --cli codex` | codex | gpt-5.6-sol | xhigh |
| `gig who quick --cli codex` | codex | gpt-5.6-luna | low |

#### Scenario: Definition with only a session entry
- **GIVEN** a user definition `custom` with only `roles.session: { model: s, effort: low }` and a preset `pin` that extends `claude` and sets the session model to `haiku`
- **WHEN** `gig who orchestrator --preset pin --cli custom` runs
- **THEN** it uses `s` and `low` from the definition. If `custom` also defines `roles.orchestrator: { model: o }`, it uses `o` with empty effort.

#### Scenario: Definition with only a worker entry
- **GIVEN** a user definition with only `roles.worker: { model: w, effort: low }`
- **WHEN** the five shipped roles are resolved against it without preset model or effort pins
- **THEN** `worker`, `review` and `quick` resolve `w` and `low`, while `session` and `orchestrator` resolve an empty model and effort

### Requirement: Effort on a CLI without effort
When `--effort` is given and neither `start` nor `run` of the resolved CLI contains `{effort}`, the resolver SHALL warn `CLI "<c>" takes no effort; --effort ignored` and report `effort` as empty. One-lookup values are not checked against `can.effort`.

### Requirement: Commands
`start` and, when the definition has `run`, `run` are substituted with `{model}`, `{effort}`, `{dir}` (basename of the working directory) and `{role}` (the role as given, registered or not), applying the empty-placeholder drop rule from [agent-cli-definitions](/resolution/agent-cli-definitions.md). The decision also carries `prompt`, `env`, `can` and `skill_prefix` from the definition. `gig who` shows the decision; `gig start` and `gig run` launch it ([commands](/cli/commands.md)).

### Requirement: Config root
The config root SHALL be `$HOME/.config/gig`. `$XDG_CONFIG_HOME` is never read and `os.UserConfigDir` is never called (toolkit config-home standard). An unset or empty `$HOME` makes every command that needs the root exit 1 with `gig: $HOME is not set; cannot locate config (~/.config/gig)`. Under the root `clis/`, `presets/`, `roles.d/`, `hooks.d/` and `config.yaml` are read (`hooks.d/` only by lookups and the `gig hook` commands); a repo's `gig.yaml` is read from the working directory upward.

#### Scenario: XDG ignored
- **GIVEN** `$HOME=/tmp/h`, `$XDG_CONFIG_HOME=/tmp/x` and a valid `/tmp/x/gig/clis/zzz.yaml`
- **WHEN** `gig clis --json` runs
- **THEN** `zzz` is not listed, and a file at `/tmp/h/.config/gig/clis/yyy.yaml` is

## Design Decisions

### `orchestrator` is a shipped role that follows `session`
**Decision**: A coordinating chat has its own shipped role. It follows the session's CLI by default and can use separate model and effort defaults from that CLI's definition.
**Why**: Coordination needs a lower-cost default than the general-purpose session. Following the session's CLI keeps the chat on the same tool when a preset moves implementation to a different CLI.
**Rejected**: `worker` uses implementation settings, and a registered role follows the worker's CLI by default. Sharing `quick` would couple the chat's settings to unattended runs.
*Introduced by*: 261203-tuht-ship-orchestrator-role

### The shipped `claude` preset is the only built-in
**Decision**: No assignment is hard-coded in the resolver; when no source names a preset, the shipped `claude` preset is read like any other.
**Why**: One code path for every lookup, and a `preset` layer that always has a real preset behind it.
**Rejected**: A separate built-in map — it would duplicate the shipped preset and drift from it.
*Introduced by*: 261201-s9gn-presets-extends-preset-commands

### An undefined source skips, an undefined `--preset` fails
**Decision**: A stale name in `config.yaml` or `gig.yaml` warns and falls through to the next source; a `--preset` the caller typed exits 1.
**Why**: A stored name can go stale without the caller noticing and must not stop an agent from starting (Constitution III); a flag is an explicit request and a typo should be told.
**Rejected**: Failing on a stale stored name — a deleted preset would break every lookup in that scope.
*Introduced by*: 261201-s9gn-presets-extends-preset-commands

### Unknown roles resolve as workers
**Decision**: A well-formed role that is neither shipped nor registered resolves with worker rules and a warning rather than failing; registering it only removes the warning and sets `registered: true`.
**Why**: A caller that names a role gig has not heard of must still be able to start an agent (Constitution III); the warning and `registered: false` let it notice.
**Rejected**: Exit 1 on an unknown role — a typo or a not-yet-registered role would stop an agent from starting.
*Introduced by*: 261201-k9eh-cli-definitions-roles-who

### Fixed config root
**Decision**: The config root is computed from `$HOME` alone.
**Why**: Constitution VI and the toolkit config-home standard — one location every UI and process agrees on, with no environment-variable overrides.
**Rejected**: Honoring `$XDG_CONFIG_HOME` — the same user would see different config in different processes.
*Introduced by*: 261201-k9eh-cli-definitions-roles-who
