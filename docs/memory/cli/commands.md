---
type: memory
description: "The read commands gig ships — gig who, gig clis, gig clis show: arguments, flags, human and JSON output, exit codes, how an unknown subcommand and a bad flag are reported, and how --json is detected from the raw arguments."
---
# CLI Commands

**Domain**: cli

## Overview

gig answers "which agent CLI, model and effort plays this role, here?" through read-only commands. Each command is a thin `cobra.Command` constructor in `src/cmd/gig/` that parses flags and calls into `src/internal/`. Beside the three commands below the binary carries the toolkit plumbing commands (`update`, `skill`, `help-dump`). Presets, starting or running an agent, context hooks, role registration and model discovery are not implemented, so their commands and flags (including `--preset`) do not exist.

## Requirements

### Requirement: `gig who [role]`
`gig who` SHALL print the decision for one role without starting anything. The optional positional `role` defaults to `session`. Flags: `--cli C`, `--model M`, `--effort E` (one-lookup overrides, never saved) and `--json`. A role name failing `^[A-Za-z0-9_][A-Za-z0-9_-]{0,63}$` is a usage error. More than one positional argument is a usage error. Flag values pass through verbatim; they are not checked against the CLI's `can.effort`.

Resolution rules are in [roles-and-resolver](/resolution/roles-and-resolver.md); the definitions it reads are in [agent-cli-definitions](/resolution/agent-cli-definitions.md).

#### Scenario: Default role
- **GIVEN** an empty config root
- **WHEN** `gig who` runs
- **THEN** the output equals `gig who session`

#### Scenario: Unknown CLI
- **GIVEN** `--cli nope`
- **WHEN** `gig who --cli nope` runs
- **THEN** exit 1 with `gig: unknown CLI "nope" (known: agy, claude, codex, kimi)` on stderr and empty stdout

### Requirement: `gig who` human output
Without `--json`, `gig who` SHALL print aligned columns of field, value and source for `role`, `preset`, `cli`, `model`, `effort` and `prompt`, then a `start` line and a `run` line carrying the shell-quoted argument list. Columns are separated by three spaces.

Source labels: `role` is `shipped` or `unregistered`; `preset` is `built-in`; `cli` is `--cli`, `preset claude`, or `cli default` when the fallback CLI applies; `model` and `effort` are `--model`/`--effort`, `cli <name>`, or `cli default` when empty; `prompt` is `cli <name>`. An empty model or effort prints `-`. A CLI with no headless form prints the `run` line as `run      -        (CLI has no headless form)`. Warnings go to stderr as `warning: <text>` and never to stdout.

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

### Requirement: `gig clis`
`gig clis [--json]` SHALL list every definition, shipped and user after overrides, sorted by name. It takes no arguments. Human form is aligned `NAME`, `SOURCE`, `DESCRIPTION` columns under a header row. JSON `result` is an array of `{name, source: "shipped"|"user", path? (user only), description, extends?, can}` and the envelope omits `sources`; `warnings` lists the skipped invalid user files. Skipped-file warnings also go to stderr.

### Requirement: `gig clis show <name>`
`gig clis show <name> [--json]` SHALL show one definition flattened through `extends`, with placeholders left unsubstituted. Human form is a first line `# <name> (shipped)` or `# <name> (user: <path>)` followed by the definition as YAML. JSON `result` is `{name, source, path?, description, extends?, start, run?, prompt, roles, can, env, skill_prefix}`. Exactly one argument is required.

### Requirement: Exit codes
Exit codes follow the toolkit convention from `src/internal/toolkit/exit.go`:

| Code | Meaning | Cases |
|------|---------|-------|
| 0 | success | |
| 1 | operational failure | unknown CLI, unknown `clis show` name, `$HOME` unset or empty |
| 2 | usage error | bad or unknown flag, wrong argument count, invalid role name, unknown subcommand |

A usage error is any `*envelope.Error` with code `usage`; every other error is operational. Stdout stays empty on failure unless `--json` is on.

### Requirement: Unknown subcommand
A first positional token that names no subcommand SHALL be a usage error (exit 2) of the form `unknown command "bogus" for "gig"`, reported ahead of any flag error, so `gig bogus --json` and `gig bogus --cli x` both name `bogus`. A bare `gig` prints help.

### Requirement: `--json` detection
On failure the root decides from the raw arguments whether `--json` is on, because cobra raises flag-parse and argument-count errors before any command runs. `--json` is on for a bare `--json` or `--json=<bool>` with a true value (`strconv.ParseBool`), anywhere before a `--` terminator. It is not on when `--json` is the separate value of a preceding `--cli`, `--model` or `--effort`. The error envelope itself is in [json-envelope](/cli/json-envelope.md).

#### Scenario: `--json` consumed as a flag value
- **GIVEN** `gig who --cli --json`
- **WHEN** the command fails to resolve a CLI named `--json`
- **THEN** stdout stays empty and no envelope is printed

### Requirement: Help text
Command help puts a short summary first and usage examples after the flags (the toolkit help standard). The root `Long` text states that `who` and `clis` exist and that presets, starting agents, context hooks and model discovery do not.

## Design Decisions

### Failures print on stderr always and on stdout as an envelope under `--json`
**Decision**: `report` in `src/cmd/gig/main.go` writes `gig: <message>` to stderr for every failure and, when `--json` is detected in the raw arguments, also prints the error envelope on stdout.
**Why**: Callers parse stdout and read exit codes; cobra errors raised before `RunE` must be as machine-readable as operational ones (Constitution II).
**Rejected**: Printing the envelope from each `RunE` only — flag-parse and argument-count errors never reach `RunE`, so `gig who --bogus --json` would emit nothing parsable.
*Introduced by*: 261201-k9eh-cli-definitions-roles-who

### Unknown subcommand is a usage error
**Decision**: The root runs `RunE` with `cobra.ArbitraryArgs` and turns any stray positional into a usage error; a flag error on the root first checks the raw arguments for an unknown command name.
**Why**: Cobra reports an unknown command as a plain error, which would exit 1; a misspelt command is a usage mistake (exit 2) and the message must name the command even when flags follow it.
**Rejected**: Letting cobra's default handling stand — exit 1 would claim an operational failure and `gig bogus --json` would report the unrelated unknown flag.
*Introduced by*: 261201-k9eh-cli-definitions-roles-who
