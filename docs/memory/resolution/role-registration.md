---
type: memory
description: "Role registration files in roles.d/<tool>.yaml, fail-open reading and multiple owners. Covers shipped, command and alias name reservations on add, existing command-named registrations, registered roles shadowing shipped aliases, atomic writes and removal, and how known roles affect preset validation and lookup."
---
# Role Registration

**Domain**: resolution

## Overview

gig ships five roles and lets tools register more (Constitution IV). A tool declares its roles in its own file under `~/.config/gig/roles.d/`. A registered role is valid in a preset and resolves without the unknown-role warning. The registry lives in `src/internal/roles` (`registry.go`). `Load` reads the files, and `Add` and `Remove` each edit one file. Role resolution is in [roles-and-resolver](/resolution/roles-and-resolver.md), preset writes are in [presets](/resolution/presets.md), and `gig role` is in [commands](/cli/commands.md).

## Requirements

### Requirement: Registration files
A registration SHALL be a file `~/.config/gig/roles.d/<tool>.yaml`, one per registering tool, the file stem being the tool name (`roles.ValidName` rule):

```yaml
roles:
  hydrate: { about: "writes the docs after a change" }
  triage: {}
```

`about` is optional text. A role key SHALL pass the name rule. The reader skips shipped names and retains otherwise valid entries whose names match gig commands without emitting a warning for the match. Writes sort roles by name and render an empty `about` as `{}`.

### Requirement: Fail-open reading
Reading registrations SHALL never fail a lookup (Constitution III), and a missing `roles.d/` is empty. A file that does not parse, is not a mapping with the key `roles`, or whose stem is not a valid tool name is skipped whole with `skipping <path>: …`. An entry whose key fails the name rule or is a shipped role is skipped alone (`roles.d/fab.yaml: "review" is a shipped role; ignored`); an unknown top-level key, an unknown per-role key and a non-text `about` are ignored with a warning. Reading is structural: an `about` that is long or spans lines is kept as read.

#### Scenario: Shipped name in a file
- **GIVEN** `roles.d/fab.yaml` with `roles: { orchestrator: {}, triage: { about: "t" } }`
- **WHEN** `gig who triage` runs
- **THEN** exit 0, `roles.d/fab.yaml: "orchestrator" is a shipped role; ignored` is reported as a warning, and `triage` resolves as registered

### Requirement: Known roles
A role SHALL be known when it is shipped or registered by at least one tool. A role stays registered until every tool that registered it has removed it. A registered role resolves normally even when its name resembles another known role. Registered names, and unknown names that are not near misses of a known role, use the worker fallback for CLI selection and definition defaults.

- A lookup of a known role reports `registered: true` and no unknown-role warning; the `who` role row reads `shipped` or `registered`.
- For `who`, `start` and `run`, an unknown name that is an effective [shorthand alias](/resolution/role-aliases.md#requirement-precedence-and-effectiveness) or a near miss of any known role is a usage error (exit 2). Other unknown roles take the worker fallback with a warning and `registered: false`. See [unknown roles](/resolution/roles-and-resolver.md#requirement-unknown-roles).
- A registered role shadows a shipped alias of the same name: the alias is dropped from the effective set silently and `gig alias ls` lists it as `shadowed`, while `gig <name>` starts the registered role. A registered role matching a gig command name stays available through `gig start <name>` and `gig run <name>`, and the command keeps the root position.
- A preset write accepts known role keys. For an unknown role it exits 1 and writes nothing. The diagnostic lists `session, orchestrator, worker, review, fast` followed by any registered names in alphabetical order. Read-time preset loading stays structural.

#### Scenario: A preset can assign a registered role
- **GIVEN** no registrations
- **WHEN** `gig preset set p triage.cli codex` runs
- **THEN** exit 1 and `presets/p.yaml` does not exist; after `gig role add triage --by fab` the same command exits 0 and writes the file, and `gig who triage --json` has `registered: true`, no warning, and the worker's claude/sonnet/high

#### Scenario: A registered role shadows a shipped alias
- **GIVEN** no registrations
- **WHEN** `gig role add research --by fab` runs
- **THEN** `gig research` starts the registered role with the worker fallback and no alias warning; `gig alias ls` lists `research` as `shadowed`, and `gig who research --json` reports `registered: true`

#### Scenario: The last owner removes a role whose name is a near miss
- **GIVEN** `reviewer` is registered by one tool and assigned in a user preset `p`
- **WHEN** the tool removes its registration and `gig who reviewer --preset p` runs
- **THEN** `p` retains the assignment and the lookup exits 2 with `unknown role "reviewer"; did you mean "review"?`

### Requirement: One entry per role
The role list SHALL hold one entry per role. Shipped roles appear first, each with `by: ["gig"]` and its built-in description.

| Role | `about` |
|---|---|
| `session` | who you talk to |
| `orchestrator` | who coordinates the work |
| `worker` | who does the work |
| `review` | who checks the work |
| `fast` | who does the small stuff |

Registered roles follow in alphabetical order, with `by` listing the owning tools in alphabetical order. A registered role's `about` is the first non-empty `about` among its owners in that order, or `""` when none. A role registered by several tools appears once.

### Requirement: Adding and removing
`Add` SHALL write only `roles.d/<tool>.yaml`, atomically (`config.AtomicWrite`). Re-adding an allowed role with the same `about` writes nothing. A different `about` replaces the stored one. `Add` refuses shipped names (`"review" is a shipped role and cannot be registered`) and reserved command names (`"<name>" is a gig command and cannot be registered as a role`). `gig role add` exits 1 without writing for either refusal, including a repeat add of a command-named role. (tsr2)

The CLI passes `roles.Add` the reserved set from the root command tree. It includes all root command names and aliases — among them `alias`, `hook`, `preset` and `role` — hidden commands included, Cobra's default `help` and `completion`, and the completion-request names `__complete` and `__completeNoDesc`. A valid file with a command-named registration remains writable when adding a different, allowed role.

`Remove` drops the role from that tool's file and deletes the file when its last role goes. It accepts registered command-named roles. A role the tool did not register returns `role "x" is not registered by "fab"`, and a shipped role is refused. Both operations leave presets intact.

#### Scenario: Add is idempotent and isolated
- **GIVEN** `roles.d/hexokit.yaml` exists
- **WHEN** `gig role add triage --by fab` runs twice
- **THEN** both exit 0, `roles.d/fab.yaml` has the same bytes after each, and `hexokit.yaml` is untouched

#### Scenario: A registration shares a command name
- **GIVEN** `roles.d/fab.yaml` contains `roles: { models: {} }`
- **WHEN** gig reads the registration
- **THEN** `gig role ls` and the roster list `models`, and `gig who models --json` reports `registered: true` with no warning about the name. `gig start models` and `gig run models` resolve the role. `gig models` runs the command.

#### Scenario: A repeat add uses a reserved name
- **GIVEN** `roles.d/fab.yaml` contains `roles: { models: {} }`
- **WHEN** `gig role add models --by fab` runs
- **THEN** exit 1 with `gig: "models" is a gig command and cannot be registered as a role` and the file's bytes stay the same. Adding `triage` and removing `models` with `gig role rm models --by fab` both succeed.

### Requirement: Refuse to rewrite what the reader skipped
`Add` and `Remove` over an existing file SHALL refuse when it cannot be parsed or when reading it produced any warning (a shipped or invalid role name, an unknown key, a `roles` that is not a mapping): `cannot update <path>: <first warning>; fix or remove the file first`. Nothing is written. A missing file is an empty base.

#### Scenario: Skipped content is not dropped
- **GIVEN** `roles.d/fab.yaml` holding `roles: { review: {}, triage: {} }` and an unknown top-level key
- **WHEN** `gig role add other --by fab` runs
- **THEN** it fails with the `cannot update` message and the file's bytes are unchanged

## Design Decisions

### A role is known until its last owner removes it
**Decision**: Registrations are per tool; a role listed by several tools is one role, known while any tool still lists it, and `by` carries every owner.
**Why**: Consumers such as a preset editor want the set of roles, not the set of registrations, and per-tool files keep each tool's writes independent.
**Rejected**: One entry per (role, tool) pair — every consumer would de-duplicate its own role list.
*Introduced by*: 261201-0sb9-context-hooks-role-registration

### Shipped role names cannot be registered
**Decision**: Registering a shipped name is refused on write and skipped with a warning on read.
**Why**: It is meaningless and would blur which roles are gig's; refusing tells the tool its assumption is wrong.
**Rejected**: Accepting it as a no-op.
*Introduced by*: 261201-0sb9-context-hooks-role-registration

### Command-named registrations remain readable
**Decision**: Apply the command-name reservation on `Add`. Keep existing registrations available to listings, explicit role lookups and removal.
**Why**: Root commands retain precedence, and tools that explicitly name a registered role can still resolve it when the command tree includes that name.
**Rejected**: Skipping command-named roles during loading would hide an existing registration and prevent normal removal through `role rm`.
*Introduced by*: 261203-tsr2-role-shorthand-reserved-role-names

### Removing a role never edits presets
**Decision**: `Remove` succeeds while user presets still assign the role; the command layer warns which presets do.
**Why**: Presets belong to the user. Registration changes affect whether a role is known at lookup time, while the user retains control of each saved assignment.
**Rejected**: Refusing the removal, or rewriting the presets.
*Introduced by*: 261201-0sb9-context-hooks-role-registration

### A rewrite never discards what the reader skipped
**Decision**: Updating a file the reader had to skip parts of fails instead of rewriting from what the reader kept.
**Why**: Reading is fail-open and drops what it cannot use, so a rewrite from that would silently delete the user's content.
**Rejected**: Rewriting from the loaded entries.
*Introduced by*: 261201-0sb9-context-hooks-role-registration
