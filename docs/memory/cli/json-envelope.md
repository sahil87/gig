---
type: memory
description: "The schema-1 JSON envelope every --json output uses — result, sources layers and their precedence order, warnings, list-command shape, and the error envelope with its usage and operational codes."
---
# JSON Envelope

**Domain**: cli

## Overview

Every `--json` output is one indented JSON object on stdout, built by `src/internal/envelope`. It is the contract other tools parse (Constitution II). The version is `schema: 1`; later steps add fields and layers as optional and do not reshape what exists. Command behavior is in [commands](/cli/commands.md).

## Requirements

### Requirement: Success envelope
A success SHALL print `{ "schema": 1, "result": …, "sources": […], "warnings": […] }`. `warnings` is always present as an array of strings, `[]` when there are none. Warnings are also written to stderr as `warning: <text>`. List and show commands (`gig clis`, `gig clis show`) put their payload in `result` and omit `sources`.

### Requirement: `gig who` result
`result` SHALL carry `role`, `registered`, `preset`, `cli`, `model`, `effort`, `command`, `env`, `can` and `skill_prefix`.

- `command` is `{start, run?, prompt}`. `start` and `run` are JSON arrays of strings after placeholder substitution. `run` is omitted when the definition has no headless form.
- `env` is the definition's `env` map of `$NAME` references, `{}` when none. Values are never expanded.
- `can` is `{run, effort?, resume, native}`.
- `model` and `effort` are empty strings when nothing set them.
- `preset` is `claude`, the built-in assignment.

### Requirement: Sources
`sources` SHALL list the layers that took part in the decision in precedence order: `flag`, `preset`, `cli`. Each entry is `{layer, name?, set}`. The first layer that sets a field wins and shadowed values stay visible in lower layers.

- `flag`: no name; `set` holds the `cli`, `model` and `effort` given as flags, `{}` when none were.
- `preset`: `name: "claude"`; `set` holds the preset's `cli` for the role (`{"cli": "claude"}` for `session` and `worker`, and for any other role via the worker entry).
- `cli`: `name` is the resolved CLI; `set` holds the model and effort its definition supplied for the role, including the worker-entry fallback for non-session roles.

A layer appears even when its `set` is empty. The `hook`, `config` and `repo` layers are not emitted because those sources do not exist yet.

#### Scenario: Flag shadows preset
- **GIVEN** `gig who review --cli codex --json`
- **WHEN** the envelope is printed
- **THEN** `sources` is `[{flag, {cli: codex}}, {preset claude, {cli: claude}}, {cli codex, {model: gpt-5.6-sol, effort: xhigh}}]` and `result` model and effort come from the `cli` layer

### Requirement: Error envelope
With `--json` on, a failure SHALL print `{ "schema": 1, "error": { "code": "usage" | "operational", "message": "…" } }` on stdout and the message on stderr. `usage` exits 2 and `operational` exits 1. The message is the text after the `gig: ` prefix that stderr carries. Detection of `--json` for errors raised before a command runs is in [commands](/cli/commands.md). Without `--json`, stdout stays empty on failure.

## Design Decisions

### Typed error carries the exit code
**Decision**: `envelope.Error{Code, Message}` marks a usage error; `envelope.Classify` maps it to code `usage` and exit 2, and every other error to `operational` and exit 1.
**Why**: Cobra flag and argument errors, invalid role names and operational failures all reach one place in `main`, which must pick the exit code and envelope code without string matching.
**Rejected**: Choosing the exit code at each failure site — cobra raises flag errors before any command code runs, so the mapping has to be central.
*Introduced by*: 261201-k9eh-cli-definitions-roles-who

### The preset layer is present before presets exist
**Decision**: `sources` always includes a `preset` layer named `claude`, backed by a built-in assignment identical to the shipped `claude` preset.
**Why**: The envelope shape stays fixed; adding the real preset source later changes where the data comes from, not what consumers see.
**Rejected**: Omitting `preset` until presets exist — consumers would see the layer appear later, and resolution has no preset to read for the CLI step.
*Introduced by*: 261201-k9eh-cli-definitions-roles-who
