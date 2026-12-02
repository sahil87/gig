---
type: memory
description: "Role registration — roles.d/<tool>.yaml format, fail-open reading, known roles as shipped plus registered, multi-owner semantics, shipped names refused, add and rm refusing a file the reader skipped parts of, and the effect on preset write validation and on the registered flag of a lookup."
---
# Role Registration

**Domain**: resolution

## Overview

gig ships four roles and lets tools register more (Constitution IV), assigning no meaning to a role beyond resolution. A tool declares its roles once in its own file under `~/.config/gig/roles.d/`; a registered role is valid in a preset and resolves without the unknown-role warning. The registry lives in `src/internal/roles` (`registry.go`): `Load` reads the files, `Add` and `Remove` edit one. The shipped roles and how every role resolves are in [roles-and-resolver](/resolution/roles-and-resolver.md); preset writes are in [presets](/resolution/presets.md); the `gig role` commands are in [commands](/cli/commands.md).

## Requirements

### Requirement: Registration files
A registration SHALL be a file `~/.config/gig/roles.d/<tool>.yaml`, one per registering tool, the file stem being the tool name (`roles.ValidName` rule):

```yaml
roles:
  operator: { about: "the operator chat" }
  triage: {}
```

`about` is optional text. A role key SHALL pass the name rule and SHALL NOT be a shipped role name. Writes produce a stable shape: roles sorted by name, an empty `about` written as `{}`.

### Requirement: Fail-open reading
Reading registrations SHALL never fail a lookup (Constitution III), and a missing `roles.d/` is empty. A file that does not parse, is not a mapping with the key `roles`, or whose stem is not a valid tool name is skipped whole with `skipping <path>: …`. An entry whose key fails the name rule or is a shipped role is skipped alone (`roles.d/fab.yaml: "review" is a shipped role; ignored`); an unknown top-level key, an unknown per-role key and a non-text `about` are ignored with a warning. Reading is structural: an `about` that is long or spans lines is kept as read.

#### Scenario: Shipped name in a file
- **GIVEN** `roles.d/fab.yaml` with `roles: { review: {}, triage: { about: "t" } }`
- **WHEN** `gig who triage` runs
- **THEN** exit 0, a warning about `review` on stderr, and `triage` resolves as registered; a `roles.d/bad.yaml` containing `: : :` adds a warning and does not fail the lookup

### Requirement: Known roles
A role SHALL be known when it is shipped or registered by at least one tool. A role stays registered until every tool that registered it has removed it. A registered role resolves exactly like an unregistered one, with the worker fallbacks and no parent or strength scale; only the warning and the `registered` flag differ.

- A lookup of a known role reports `registered: true` and no unknown-role warning; the `who` role row reads `shipped` or `registered`.
- A preset write accepts role keys that are known and refuses others (exit 1, nothing written): `roles.<r>: "<r>" is not a known role (known: session, worker, review, quick, <registered, sorted>)`. Read-time preset loading stays structural.

#### Scenario: A preset can assign a registered role
- **GIVEN** no registrations
- **WHEN** `gig preset set p triage.cli codex` runs
- **THEN** exit 1 and `presets/p.yaml` does not exist; after `gig role add triage --by fab` the same command exits 0 and writes the file, and `gig who triage --json` has `registered: true`, no warning, and the worker's claude/sonnet/high

### Requirement: One entry per role
The role list SHALL hold one entry per role: shipped roles first in shipped order with `by: ["gig"]` and a built-in description (`session` "who you talk to", `worker` "who does the work", `review` "who checks the work", `quick` "who does the small stuff"), then registered roles alphabetically with `by` the sorted owning tools. A registered role's `about` is the first non-empty `about` among its owners in tool-name order, `""` when none. A role registered by several tools appears once.

### Requirement: Adding and removing
`Add` SHALL write only `roles.d/<tool>.yaml`, atomically (`config.AtomicWrite`), and be idempotent: re-adding an existing role with the same `about` writes nothing, a different `about` replaces the stored one. A shipped role name is refused (`"review" is a shipped role and cannot be registered`). `Remove` drops the role from that tool's file and deletes the file when its last role goes; a role the tool did not register is `role "x" is not registered by "fab"`, and a shipped role is refused. Presets are never edited by either.

#### Scenario: Add is idempotent and isolated
- **GIVEN** `roles.d/hexokit.yaml` exists
- **WHEN** `gig role add triage --by fab` runs twice
- **THEN** both exit 0, `roles.d/fab.yaml` has the same bytes after each, and `hexokit.yaml` is untouched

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

### Removing a role never edits presets
**Decision**: `Remove` succeeds while user presets still assign the role; the command layer warns which presets do.
**Why**: Presets belong to the user, not to the registering tool; a tool's removal must not rewrite or be blocked by them, and a preset that still names the role keeps resolving (as an unregistered worker).
**Rejected**: Refusing the removal, or rewriting the presets.
*Introduced by*: 261201-0sb9-context-hooks-role-registration

### A rewrite never discards what the reader skipped
**Decision**: Updating a file the reader had to skip parts of fails instead of rewriting from what the reader kept.
**Why**: Reading is fail-open and drops what it cannot use, so a rewrite from that would silently delete the user's content.
**Rejected**: Rewriting from the loaded entries.
*Introduced by*: 261201-0sb9-context-hooks-role-registration
