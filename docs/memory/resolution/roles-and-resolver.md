---
type: memory
description: "The four shipped roles, unknown-role handling, the resolver's role/CLI/model-effort/command steps on the built-in claude assignment with the worker fallback, the --effort warning for CLIs without effort, and the fixed config root at $HOME/.config/gig."
---
# Roles and Resolver

**Domain**: resolution

## Overview

A role is a name for a job an agent does. The resolver turns a role plus optional one-lookup flags into a CLI, model, effort and ready-to-run argument lists, using the CLI definitions in [agent-cli-definitions](/resolution/agent-cli-definitions.md). It lives in `src/internal/resolve`; roles in `src/internal/roles`; the config root in `src/internal/config`. Nothing is kept between invocations: every answer is computed from files, flags and the working directory at call time (Constitution I). Only resolver steps 1, 4, 5 and 6 exist. There are no presets, so every lookup reads one built-in assignment.

## Requirements

### Requirement: Shipped roles
gig SHALL ship four roles and assign them no meaning beyond resolution: `session` (who you talk to), `worker` (who does the work), `review` (who checks the work), `quick` (who does the small stuff). Roles have no parent field and no strength scale. `roles.IsShipped` is true for exactly these four names; no other role is registered. Role, CLI, preset, tool and hook names share one rule, `^[A-Za-z0-9_][A-Za-z0-9_-]{0,63}$` (`roles.ValidName`).

### Requirement: Unknown roles
A role that passes the name rule but is not shipped SHALL resolve as a worker. The resolver warns `role "<R>" is not registered; resolving it as a worker` (stderr as `warning: …`, and in `warnings`) and reports `registered: false`. A role failing the name rule is a usage error (exit 2) raised by the command before resolving.

#### Scenario: Unknown role
- **GIVEN** `gig who foo --json`
- **WHEN** the command runs
- **THEN** exit 0, stderr carries the warning, `result.registered` is `false`, and cli, model and effort are `claude`, `sonnet`, `high` (the worker's entry)

### Requirement: Built-in assignment
Every lookup SHALL use the built-in assignment `roles: { session: { cli: claude }, worker: { cli: claude } }`, which equals the shipped preset `claude` and is reported as `preset: "claude"`. It sets no model or effort. For a role other than `session` that the assignment does not list, the worker's pick applies.

### Requirement: CLI selection
For role `R`, the CLI is the first of: `--cli`; the assignment's `roles.R.cli`; for `R` other than `session`, the assignment's `roles.worker.cli`; `claude`. A CLI with no valid definition is an operational error (exit 1): `unknown CLI "C" (known: <sorted names>)`, with `; its definition <path> is invalid and was skipped` appended when an invalid user file is why it is missing.

### Requirement: Model and effort
Model and effort are chosen independently. Each is the first non-empty of: the flag; the assignment's `roles.R` field, unless `--cli` named a CLI different from the one the assignment chose for `R`; the CLI definition's `roles.R` entry; for `R` other than `session`, the definition's `roles.worker` entry; empty, meaning the CLI's own default applies. `--model` and `--effort` pass through verbatim.

A worker value never reaches a role that has its own entry: `review` and `quick` take their own definition entry first, and only a role with no entry takes the worker's.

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

#### Scenario: Definition with only a worker entry
- **GIVEN** a user definition with only `roles.worker: { model: w, effort: low }`
- **WHEN** `review` and `quick` are resolved against it
- **THEN** both resolve `w` and `low`, and `session` resolves an empty model and effort

### Requirement: Effort on a CLI without effort
When `--effort` is given and neither `start` nor `run` of the resolved CLI contains `{effort}`, the resolver SHALL warn `CLI "<c>" takes no effort; --effort ignored` and report `effort` as empty. One-lookup values are not checked against `can.effort`.

### Requirement: Commands
`start` and, when the definition has `run`, `run` are substituted with `{model}`, `{effort}`, `{dir}` (basename of the working directory) and `{role}` (the role as given, registered or not), applying the empty-placeholder drop rule from [agent-cli-definitions](/resolution/agent-cli-definitions.md). The decision also carries `prompt`, `env`, `can` and `skill_prefix` from the definition.

### Requirement: Config root
The config root SHALL be `$HOME/.config/gig`. `$XDG_CONFIG_HOME` is never read and `os.UserConfigDir` is never called (toolkit config-home standard). An unset or empty `$HOME` makes every command that needs the root exit 1 with `gig: $HOME is not set; cannot locate config (~/.config/gig)`. Under the root only `clis/` is read.

#### Scenario: XDG ignored
- **GIVEN** `$HOME=/tmp/h`, `$XDG_CONFIG_HOME=/tmp/x` and a valid `/tmp/x/gig/clis/zzz.yaml`
- **WHEN** `gig clis --json` runs
- **THEN** `zzz` is not listed, and a file at `/tmp/h/.config/gig/clis/yyy.yaml` is

## Design Decisions

### Built-in assignment stands in for presets
**Decision**: Resolution runs against a hard-coded assignment identical to the shipped `claude` preset and reports it as `preset: "claude"` in a `preset` source layer.
**Why**: The envelope shape stays fixed; a real preset source changes where the data comes from, not the shape of `result` or `sources`.
**Rejected**: Omitting `preset` — consumers would see the field appear later, and the CLI step would have no preset to read.
*Introduced by*: 261201-k9eh-cli-definitions-roles-who

### Unknown roles resolve as workers
**Decision**: A well-formed but unregistered role name resolves with worker rules and a warning rather than failing.
**Why**: A caller that names a role gig has not heard of must still be able to start an agent (Constitution III); the warning and `registered: false` let it notice.
**Rejected**: Exit 1 on an unknown role — a typo or a not-yet-registered role would stop an agent from starting.
*Introduced by*: 261201-k9eh-cli-definitions-roles-who

### Fixed config root
**Decision**: The config root is computed from `$HOME` alone.
**Why**: Constitution VI and the toolkit config-home standard — one location every UI and process agrees on, with no environment-variable overrides.
**Rejected**: Honoring `$XDG_CONFIG_HOME` — the same user would see different config in different processes.
*Introduced by*: 261201-k9eh-cli-definitions-roles-who
