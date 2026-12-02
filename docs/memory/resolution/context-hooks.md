---
type: memory
description: "Context hooks — hooks.d file format, when hooks run (who, start, run without --preset), the exec/env/cwd/stdin contract, the 300 ms limit with process-group kill, the outcome table (silent on empty, warn on failure, next hook on an undefined preset), name order, no cache, and the hook layer in the lookup."
---
# Context Hooks

**Domain**: resolution

## Overview

A context hook is a command a tool registers so that gig can ask it, on every lookup without `--preset`, "which preset applies here?". It is how a caller such as hexokit says "this tab, group or workspace uses preset X" without gig knowing anything about the caller (Constitution IV) and without an environment override (Constitution VI). A hook is one source in resolver step 2, between `--preset` and `config.yaml` ([roles-and-resolver](/resolution/roles-and-resolver.md)). Loading, running and the file helpers live in `src/internal/hooks`; the resolver reaches hooks only through the `HookRunner` interface in `src/internal/resolve`, so it spawns no process itself. The commands that manage hooks are in [commands](/cli/commands.md); the `hook` layer they produce is in [json-envelope](/cli/json-envelope.md).

## Requirements

### Requirement: Hook files
A hook SHALL be a file `~/.config/gig/hooks.d/<name>.yaml`, one hook per file, the file stem being the hook name (`roles.ValidName` rule). The only key is `argv`, a non-empty list of strings whose first element is non-empty:

```yaml
argv: [xk, gig-context]
```

Any other key is ignored with `<path>: key "x" ignored`. A file that does not parse, has no usable `argv`, or whose stem is not a valid name is skipped whole with `skipping <path>: …`. Reading is fail-open (Constitution III): it never fails a lookup, and a missing `hooks.d/` is empty. Hooks are read only by `who`, `start`, `run` and the `gig hook` commands; `gig preset`, `gig role` and `gig clis` never read or warn about `hooks.d/`.

#### Scenario: Malformed hook file
- **GIVEN** `hooks.d/x.yaml` containing `argv: []`
- **WHEN** `gig who` runs
- **THEN** exit 0, a warning names the file, and resolution continues without that hook

### Requirement: When hooks run
Hooks SHALL run on `gig who`, `gig start` and `gig run` when no `--preset` is given, and on no other command. With `--preset`, no hook process is started. Hooks run sequentially in byte-wise name order, each with its own time limit, and the first hook whose answer names a usable preset wins: no later hook runs. A hook answer is one more candidate for the preset, so the order is `--preset`, hooks, `config.yaml`, the nearest `gig.yaml`, then the shipped `claude`. Nothing is cached: every such lookup runs the hooks again.

#### Scenario: First usable answer wins
- **GIVEN** hooks `a` and `b` that both answer, and `config.yaml` naming `codex`
- **WHEN** `gig who worker --json` runs
- **THEN** `a`'s preset is selected and `b` never starts; with `--preset claude` neither starts

### Requirement: Invocation contract
Each hook SHALL be executed directly from its `argv` (`argv[0]` found on the caller's `PATH`, no shell) with the caller's full environment and working directory. Its stdin is exactly one JSON object and a newline, `{"role": "<R>", "cwd": "<absolute working directory>"}`, where `<R>` is the role as given (`session` by default). Its stderr is discarded; gig prints no environment value. At most 64 KiB (`hooks.MaxOutput`) of stdout is read; more is invalid output.

#### Scenario: Context received
- **GIVEN** a hook that records `$GIG_TEST_MARK`, `pwd` and stdin
- **WHEN** `gig who review` runs from directory `D` with `GIG_TEST_MARK=m`
- **THEN** the hook saw `m`, `pwd` equal to `D`, and stdin `{"role":"review","cwd":"D"}`

### Requirement: Time limit
Each hook SHALL be limited to 300 ms (`hooks.Timeout`), measured from start. The hook runs in its own process group (`Setpgid`); on expiry the whole group is killed, and waiting for its pipes is bounded by a further 100 ms (`WaitDelay`), so neither the hook nor a grandchild holding its stdout open can hold up the lookup. A hook that timed out is skipped with `hook "x" took longer than 300ms; skipped`.

#### Scenario: Slow hook
- **GIVEN** a hook that runs `sleep 5` and `config.yaml` naming `codex`
- **WHEN** `gig who` runs
- **THEN** exit 0 well under 2 s, the timeout warning on stderr, and preset `codex`

### Requirement: Outcome classification
A hook's result SHALL be classified as follows, first match wins. "Skipped" means the next hook is tried:

| Outcome | Result | Warning |
|---|---|---|
| Could not start (not on `PATH`, not executable) | skipped | `hook "x" could not start: <err>; skipped` |
| Timed out | skipped | `hook "x" took longer than 300ms; skipped` |
| Non-zero exit (`128 + N` when signal `N` killed it) | skipped | `hook "x" exited with status N; skipped` |
| Exit 0, stdout empty or whitespace | nothing to say | none |
| stdout not exactly one JSON object (invalid JSON, a non-object, trailing data, over 64 KiB) | skipped | `hook "x" printed invalid output; skipped` |
| `preset` key absent or `""` | nothing to say | none |
| `preset` not a string (including `null`) or failing the name rule | skipped | `hook "x" answered an invalid preset name; skipped` |
| `preset` names a preset that is not defined or not usable | skipped, next hook tried | `hook "x" names preset "p", which is not defined; skipped` |
| `preset` names a usable preset | wins | none |

Unknown keys in the answer are ignored. The optional `source` is free text shown by `gig who` and carried in `sources`: a non-string is ignored, newlines become spaces, and it is cut to 200 characters. Hook warnings precede the `config.yaml` and `gig.yaml` skip warnings.

#### Scenario: Undefined preset falls to the next hook
- **GIVEN** hook `a` naming undefined `nope` and hook `b` answering `codex`
- **WHEN** `gig who` runs
- **THEN** the preset is `codex` with one warning naming `a` and `nope`; a hook exiting 0 with no output adds no warning

#### Scenario: No hook answers
- **GIVEN** one hook naming undefined `nope` and `config.yaml` naming `codex`
- **WHEN** `gig who --json` runs
- **THEN** the preset is `codex` and the `hook` layer still shows `name` and `set: {preset: nope}`

### Requirement: Hook layer in the decision
The lookup SHALL report the hook stage as the `hook` layer of `sources`, always present: the winning hook, else the first hook that named an undefined preset, else nothing. `gig who` labels a hook-selected preset `hook <name>` or `hook <name> (<source>)`. The layer's shape is in [json-envelope](/cli/json-envelope.md).

## Design Decisions

### Empty hook output is silent
**Decision**: A hook that exits 0 with no output, or answers with no or an empty `preset`, is skipped without a warning; only failure, invalid output, an invalid or undefined preset and a timeout warn.
**Why**: "Nothing to say" is a normal answer — hexokit's hook prints nothing outside tmux by design, and a warning on every lookup there would be constant noise.
**Rejected**: Warning on empty output — noise on every lookup outside a hooked context.
*Introduced by*: 261201-0sb9-context-hooks-role-registration

### Each hook is its own source
**Decision**: A hook naming an undefined preset is skipped with a warning and the next hook, then `config.yaml`, `gig.yaml` and `claude`, are tried.
**Why**: It matches how `config.yaml` and `gig.yaml` treat a stale name and is the most fail-open reading (Constitution III).
**Rejected**: Ending the hook stage at the first answer even when its preset is unusable — one stale hook would silence the others.
*Introduced by*: 261201-0sb9-context-hooks-role-registration

### A timeout kills the process group
**Decision**: Hooks start in their own process group; the deadline kills the group and `WaitDelay` bounds pipe draining. The split lives in `src/internal/hooks/proc_unix.go`, beside the Unix-only exec path in `launch`.
**Why**: Killing only the direct child leaves a grandchild holding stdout open, which would block the read past the limit and break Constitution III.
**Rejected**: `exec.CommandContext` alone — it kills only the direct child.
*Introduced by*: 261201-0sb9-context-hooks-role-registration

### No shell, no cache, no parallelism
**Decision**: Hooks are exec'd from `argv`, run one after another in name order, and are asked again on every lookup.
**Why**: No shell keeps `argv` free of interpolation and quoting; name order makes the winner predictable; a cache would be state between invocations (Constitution I) and would go stale when the caller's context changes.
**Rejected**: Running hooks in parallel — the order would stop deciding the winner; caching answers — stale presets.
*Introduced by*: 261201-0sb9-context-hooks-role-registration

### The resolver gets hook results through an interface
**Decision**: `internal/resolve` takes a `HookRunner` in its `Deps`; the command layer wires the runner built from `hooks.d/`. `resolve` imports `hooks` only for its answer types.
**Why**: Resolver unit tests need no processes, and process spawning stays out of the resolve package (Constitution VIII).
**Rejected**: `resolve` calling `hooks` directly.
*Introduced by*: 261201-0sb9-context-hooks-role-registration

### Hook and agent runners share one exit-status helper
**Decision**: `src/internal/proc` holds `ExitStatus`, the exit code or `128 + N` for a signal, used by `launch` and `hooks`.
**Why**: `launch` imports `resolve`, which imports `hooks`, so neither can import the other; a leaf package keeps one convention.
**Rejected**: Duplicating the signal arithmetic in both runners.
*Introduced by*: 261201-0sb9-context-hooks-role-registration
