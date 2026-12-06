---
type: memory
description: "Shorthand aliases that expand to a role in the root gig <word> form: the shipped defaults and ~/.config/gig/aliases.yaml overlay, fail-open reading including plain-node and duplicate-key rules, command/role/alias precedence, warnings only from gig alias, and Add/Remove writes with their lock and no-op rules."
---
# Role Aliases

**Domain**: resolution

## Overview

An alias is a word a person can type after `gig` instead of a role name: `gig quick` runs `gig start fast`. Aliases exist only for that root shorthand; every contract command and JSON envelope still takes role names. The logic lives in `src/internal/aliases`, the `gig alias` commands in `src/cmd/gig/alias.go`, and the expansion in `rewriteRoleArgs`. Role resolution is in [roles-and-resolver](/resolution/roles-and-resolver.md), role files are in [role-registration](/resolution/role-registration.md), and the commands are in [commands](/cli/commands.md).

## Requirements

### Requirement: Shipped defaults and the user file
gig SHALL ship three aliases in the binary: `quick → fast`, `research → session` and `think → session`. The user file `~/.config/gig/aliases.yaml` SHALL overlay them:

```yaml
aliases:
  quick: fast         # restate or repoint a shipped alias
  plan: orchestrator  # add an alias
  think: null         # disable a shipped alias
```

A string value adds or repoints an alias. A `null` value disables the shipped alias of that name and is ignored for a name that is not shipped. A missing file or missing config root means the shipped defaults only. Aliases are never read from `config.yaml` or a repo's `gig.yaml`.

The effective set holds the shipped defaults overlaid by the user file. A shipped alias is effective unless a command, a known role or a user entry takes its name; a user entry is effective only when its name is not reserved by a command and not a known role, and its target is a known role.

#### Scenario: Overlay
- **GIVEN** `aliases.yaml` with `aliases: { think: null, plan: orchestrator, quick: worker }`
- **WHEN** the alias set is loaded
- **THEN** it holds `plan → orchestrator`, `quick → worker`, `research → session`, and `think` is disabled

### Requirement: Fail-open reading
Reading the alias file SHALL never fail a command (Constitution III). A file that cannot be read, does not parse, holds more than one YAML document, or is not a plain mapping is skipped whole with `skipping <path>: <reason>`, and the shipped defaults still apply. The same whole-file skip applies when the document or a top-level key is not a plain `!!str`/`!!map` node (an alias node, an anchor, a custom tag), or when the `aliases` value is not a plain `!!map` or `null`. A second document is refused rather than silently dropped, because a later rewrite would erase it.

A duplicate top-level key or a duplicate alias name is a warning that keeps the first value. An entry SHALL be skipped alone, with a warning, when its key is not a plain string, its name fails the role name rule, its value is not a plain `!!str` scalar or `null`, its role name is invalid, or it is ineffective: its name is a gig command or a known role, or its target is not a known role. There are no chains; an alias whose target is only another alias name fails the target check. An unknown top-level key is ignored with a warning; valid siblings still apply.

#### Scenario: Malformed file leaves the defaults
- **GIVEN** `aliases.yaml` containing `not: [valid`
- **WHEN** `gig quick` runs
- **THEN** it still starts `fast`, and `gig alias ls` reports `skipping <path>: …` as a warning

#### Scenario: A typed value is skipped
- **GIVEN** `aliases.yaml` with `aliases: { study: false, plain: session }`
- **WHEN** the alias set is loaded
- **THEN** `study` is ignored with a warning and `plain` expands to `session`

### Requirement: Precedence and effectiveness
Precedence SHALL be command > known role > alias. An alias SHALL NOT point at another alias. Ineffective shipped defaults, such as one shadowed by a role a tool registered, are dropped silently and listed as `shadowed` by `gig alias ls`; ineffective user entries produce a warning and are not listed.

#### Scenario: A registered role wins
- **GIVEN** a tool registered the role `research`
- **WHEN** `gig research` runs
- **THEN** it starts the registered role `research` (the worker fallback), not `session`, with no alias warning

### Requirement: Alias warnings appear only in `gig alias`
Alias read warnings SHALL be reported by the `gig alias` subcommands only, on stderr and in their envelope's `warnings`. Every other path that consults aliases — the shorthand rewrite, completion, the `who`/`start`/`run` refusal and the roster — reads them silently, so a person's alias file never adds warnings to a contract command's output.

### Requirement: `Add` and `Remove`
`Add` SHALL write `aliases.yaml` atomically (`config.AtomicWrite`) with keys sorted. It refuses a name that is a gig command (`"<name>" is a gig command and cannot be an alias`) or a known role (`"<name>" is a role and cannot be an alias`), and a role that is not known (`"<role>" is not a known role (known: <shipped roles then registered names>)`). An invalid alias or role name is a usage error at the CLI. Adding a shipped alias with its shipped role removes the user entry instead of writing it, which re-enables a disabled default. A mapping that changes nothing writes nothing and deletes no file.

`Remove` makes an alias stop expanding. A user-only alias loses its entry; a shipped alias, repointed or not, is disabled with `<alias>: null`. An already-disabled shipped alias is a no-op. A name that is neither a shipped alias nor a user entry exits 1 with `"<alias>" is not an alias`. An empty mapping deletes the file.

Both commands refuse to rewrite a file the reader skipped parts of: `cannot update <path>: <first warning>; fix or remove the file first`, with the same warning text `gig alias ls` shows. Nothing is written and the original bytes stay.

Writes SHALL serialize across processes on an exclusive `syscall.Flock` of the sibling `aliases.yaml.lock`; readers never lock. All validation, refusal and no-op detection runs before the lock, so a no-op creates no directory, lock file or alias file. Once locked, the writer re-reads and re-applies the same outcome rules: an already-disabled shipped alias is still a no-op, while a user-only alias another writer removed yields `"<alias>" is not an alias`. The lock file remains after `aliases.yaml` is deleted.

#### Scenario: Re-enable a shipped alias
- **GIVEN** `aliases.yaml` with `aliases: { quick: null }`
- **WHEN** `gig alias add quick fast` runs
- **THEN** exit 0, `aliases.yaml` is deleted, and `gig quick` starts `fast`

#### Scenario: Concurrent removals have one winner
- **GIVEN** one user-only alias `study`
- **WHEN** two `gig alias rm study` processes serialize on the lock
- **THEN** one exits 0 and the other exits 1 with `"study" is not an alias`

## Design Decisions

### Aliases expand only in the root shorthand
**Decision**: An alias is a word a person types after `gig`. `rewriteRoleArgs` replaces it with its role before `start` runs. `who`, `start`, `run`, JSON, presets and the menu accept roles only, and refuse an alias with the role it means.
**Why**: The toolkit keeps one vocabulary for tools (fab and hexokit parse `fast`), while a person at a terminal can type `quick` or `think`. Refusing instead of falling back stops `gig start quick` from silently starting a worker.
**Rejected**: Resolver-level aliases, which would bring back two vocabularies in presets and JSON. Shell aliases, which bypass completion and must be set up in each shell.
*Introduced by*: 261206-7e84-role-shorthand-aliases

### Aliases live in their own file, overlaid on shipped defaults
**Decision**: `~/.config/gig/aliases.yaml` overlays three shipped defaults. `null` disables a shipped alias. Only `gig alias add` and `rm` write it.
**Why**: Constitution VI keeps `config.yaml` to a preset name. A separate registry file matches `roles.d/` and `hooks.d/`. `null` lets a person free a default word without a separate disabled list.
**Rejected**: An `aliases:` key in `config.yaml`, which violates VI. Refusing to remove shipped aliases.
*Introduced by*: 261206-7e84-role-shorthand-aliases

### Alias warnings appear only in `gig alias`
**Decision**: Every path except `gig alias` reads aliases silently.
**Why**: Aliases are a human convenience. A broken alias file must not add warnings to the contract commands tools parse, and shipped defaults shadowed by a later-registered role should not warn on every launch.
**Rejected**: Warning on every launch, which is noisy and leaks a personal file into tool output.
*Introduced by*: 261206-7e84-role-shorthand-aliases

### Alias writes serialize and no-ops stay off the lock
**Decision**: Writers hold an exclusive flock on `aliases.yaml.lock` for the whole read-modify-write, after doing every read-only check. Under the lock they re-read and re-apply the same outcome rules.
**Why**: Atomic rename protects a reader from a partial file but not a writer from a peer's stale read; concurrent adds would otherwise lose entries. A no-op must not create a directory, lock or file, and must succeed even in a read-only config root. Sharing one outcome function before and under the lock keeps a concurrent removal reporting `not an alias`.
**Rejected**: Locking before validation (a no-op needs write access), and trusting the pre-lock read (it can be stale by the time the lock is held).
*Introduced by*: 261206-7e84-role-shorthand-aliases

### The reader accepts only plain YAML nodes
**Decision**: The document and its top-level keys must be plain `!!str`/`!!map` nodes, and the `aliases` value a plain `!!map` or null. Entries need plain-string keys and plain-string or null values. Anything else skips the whole file or the entry.
**Why**: An alias node, anchor, custom tag or `!!set` would let YAML syntax supply or rename aliases, and the writer can only safely rewrite a plain mapping it fully understood. Fail-open reading still keeps valid siblings.
**Rejected**: Reading whatever node carries the right text, which accepts `*alias: {...}` and `aliases: !!set {...}` as aliases.
*Introduced by*: 261206-7e84-role-shorthand-aliases

### Alias expansion keeps command precedence
**Decision**: Before its subcommand search, the shorthand rewrite installs Cobra's default `help` and `completion` commands, so their names are reserved exactly as they are at Execute.
**Why**: Cobra normally installs those commands after the rewrite. Without installing them first, a preset named `help` or `completion` in `gig --json -p <name> quick` lets the trailing word become an alias and launch an agent instead of dispatching the command and failing on the flag.
**Rejected**: Relying on the reserved set resolved from the command tree alone, which is incomplete until Execute.
*Introduced by*: 261206-7e84-role-shorthand-aliases
