---
type: memory
description: "Preset file format, the four shipped presets and their five-role defaults, user/repo/shipped locations and name precedence, extends flattening, config.yaml and gig.yaml discovery, write validation and atomic writes, unknown-preset suggestions, and how mv, rm and use treat references."
---
# Presets

**Domain**: resolution

## Overview

A preset assigns an agent CLI, model and effort to roles. It is the only configuration gig saves (Constitution VI): a scope stores a preset name and nothing else — the machine's `config.yaml`, a repo's `gig.yaml`, a context hook's answer — and one preset is active per lookup. Loading, flattening, validation and writes live in `src/internal/presets`; `config.yaml` handling and the atomic-write helper live in `src/internal/config`. The resolver steps that select and read a preset are in [roles-and-resolver](/resolution/roles-and-resolver.md), and a context hook can name the preset for a lookup ([context-hooks](/resolution/context-hooks.md)); the CLI definitions a preset names are in [agent-cli-definitions](/resolution/agent-cli-definitions.md); the commands are in [commands](/cli/commands.md).

## Requirements

### Requirement: Preset format
A preset SHALL be a YAML document with exactly the keys `description` (string), `extends` (one preset name) and `roles` (map of role name to `{cli?, model?, effort?}`, every field optional). Decoding is strict: an unknown key or a wrong type is invalid. Preset names, role names and the `extends` target follow `^[A-Za-z0-9_][A-Za-z0-9_-]{0,63}$` (`roles.ValidName`).

```yaml
description: Session and orchestrator on Claude Code; worker, review and quick on Codex
extends: claude
roles:
  worker: { cli: codex }
```

### Requirement: Shipped presets
Four presets SHALL be embedded in the binary (`src/internal/presets/shipped/*.yaml`) and are read-only:

| Preset | Contents |
|---|---|
| `claude` | `roles: { session: { cli: claude }, worker: { cli: claude } }`; the default when nothing names a preset |
| `codex` | `roles: { session: { cli: codex }, worker: { cli: codex } }` |
| `claude-codex` | `extends: claude`, `roles: { worker: { cli: codex } }` |
| `claude-kimi` | `extends: claude`, `roles: { worker: { cli: kimi } }` |

The hybrid preset descriptions are `Session and orchestrator on Claude Code; worker, review and quick on Codex` and `Session and orchestrator on Claude Code; worker, review and quick on Kimi`.

These are the five shipped roles' values with no flags.

| Preset | session | orchestrator | worker | review | quick |
|---|---|---|---|---|---|
| `claude` | claude opus/high | claude sonnet/medium | claude sonnet/high | claude opus/high | claude sonnet/medium |
| `codex` | codex gpt-6-astra/high | codex gpt-6-astra/medium | codex gpt-6-astra/high | codex gpt-5.6-sol/xhigh | codex gpt-5.6-luna/low |
| `claude-codex` | claude opus/high | claude sonnet/medium | codex gpt-6-astra/high | codex gpt-5.6-sol/xhigh | codex gpt-5.6-luna/low |
| `claude-kimi` | claude opus/high | claude sonnet/medium | kimi, no model or effort | kimi, no model or effort | kimi, no model or effort |

The shipped presets assign CLIs to `session` and `worker`. `orchestrator` follows the session's CLI, while `review` and `quick` follow the worker's CLI. The CLI definition supplies model and effort defaults for the requested role.

### Requirement: Locations and name precedence
Presets come from three places: user presets at `~/.config/gig/presets/<name>.yaml` (one per file, the file stem is the name), repo presets from the `presets:` map of the nearest `gig.yaml`, and the shipped set. A name defined in more than one place resolves user, then repo, then shipped; the shadowed definition is not listed anywhere.

Shipped names SHALL be reserved in every source. A user file or repo entry named `claude`, `codex`, `claude-codex` or `claude-kimi` is ignored with the warning `preset "<name>" in <path> ignored: shipped presets cannot be redefined`, so a shipped name always means the shipped preset.

#### Scenario: Shipped name in a repo
- **GIVEN** a repo `gig.yaml` with `presets: { claude: { roles: { worker: { cli: codex } } } }`
- **WHEN** `gig who worker --preset claude` runs there
- **THEN** the worker resolves to `claude` and a warning says the repo definition is ignored

#### Scenario: User beats repo
- **GIVEN** a user preset `team` and a repo preset `team` that differs
- **WHEN** `gig who worker --preset team` runs in the repo
- **THEN** the user definition is used

### Requirement: Fail-open reading
Reading presets SHALL never fail a command (Constitution III). A user file that does not parse, has an unknown key or a wrong type, or whose stem is not a valid name is skipped with a warning naming the file (`skipping <path>: …`). An invalid entry of a repo's `presets:` map is skipped with a warning naming `gig.yaml` (`skipping preset "<name>" in <path>: …`). Read-time checks are structural only; referential checks (the CLI has a definition, the role is known, the effort is offered) run on write. A preset naming a CLI with no definition surfaces at resolve time as `unknown CLI` (exit 1).

### Requirement: `extends` flattening
Flattening SHALL be child over parent per field: `description` is the child's own; for each role, each of `cli`, `model` and `effort` is the child's when set, else the parent's, recursively; role maps merge by key. Parents are looked up in the combined namespace (user, repo, shipped). A chain is at most 5 presets long, counting the child (`a→b→c→d→e` works, six does not).

On read, a missing parent, a cycle or a chain longer than 5 makes that preset unusable: it is treated as undefined and a warning names the preset, its file when it has one, and the reason (`extends unknown preset "x"`, `extends cycle: a -> b -> a`, `extends chain is longer than 5 presets: …`). Lookup, `gig preset ls`, `show` and `--preset` do not see an unusable preset.

#### Scenario: Chain of five
- **GIVEN** user presets `p1 → p2 → p3 → p4 → claude`, `p2` setting `roles.worker.model: m2` and `p1` setting `roles.worker.cli: codex`
- **WHEN** `gig who worker --preset p1 --json` runs
- **THEN** cli is `codex` and model is `m2`

### Requirement: Machine default
The machine default SHALL be `~/.config/gig/config.yaml` with the single key `preset: <name>`. Any other key is ignored with the warning `<path>: key "x" ignored`; a file that cannot be read or parsed is skipped with a warning; a missing file means no machine default. A name it holds that is not a usable preset is skipped at selection time, not at read time.

### Requirement: Repo `gig.yaml`
The nearest `gig.yaml` SHALL be found by starting at the working directory and walking up to and including the git top level: the first directory holding a `.git` entry, file or directory, detected on the filesystem without running `git` (Constitution III). Outside a git repository only the working directory is checked. The nearest file wins; a `gig.yaml` above the git top level is never read.

It may hold `preset: <name>` and `presets: { <name>: <preset> }`. Any other top-level key is ignored with the warning `<path>: key "x" ignored`. gig never writes a repo's `gig.yaml`.

```yaml
preset: team
presets:
  team:
    extends: claude
    roles:
      review: { cli: codex, effort: high }
```

### Requirement: Write validation
Every preset write (`put`, `set`, `unset`, `cp`, `mv`) SHALL validate the resulting preset before anything is written, in this order:

1. Malformed input is a usage error (exit 2): a bad preset, role or `extends` name; a `model` that spans lines or exceeds 128 characters.
2. The name is not a shipped name (exit 1).
3. Every role key is a known role, shipped or registered by a tool (exit 1). For an unknown role, the diagnostic is `roles.<r>: "<r>" is not a known role (known: session, orchestrator, worker, review, quick)` with any registered names appended to the list in alphabetical order. See [role-registration](/resolution/role-registration.md).
4. Every `cli` has a definition (exit 1).
5. `extends` names an existing user or shipped preset (exit 1). A preset defined only in a repo's `gig.yaml` is refused with `preset "x" is defined only in <path>; user presets can extend only user or shipped presets`.
6. The chain has no cycle and is at most 5 long, and so are the chains of the existing user presets that extend the one written (exit 1): `preset "d" would become unusable: …`.
7. Each `effort` is in `can.effort` of the role's effective CLI when that CLI lists efforts (exit 1). For example, `roles.<r>.effort: CLI "codex" does not offer effort "ultra" (offers: …)`. Validation uses the flattened preset's CLI for the role, the flattened preset's CLI for the fallback role, or `claude`, in that order. See [roles-and-resolver](/resolution/roles-and-resolver.md).

A refused write changes no file.

#### Scenario: Refused write leaves the file alone
- **GIVEN** an existing `presets/mine.yaml`
- **WHEN** `gig preset put mine` is fed an unknown CLI, an unknown role, an effort the CLI lacks, a 129-character model, a missing parent, a self-cycle, a six-long chain or a repo-only parent
- **THEN** each exits non-zero (2 for the model, 1 for the rest) and the file's bytes are unchanged

### Requirement: Exit-code split
Malformed input — a bad name, a bad field path, bad JSON, an unknown JSON key, an over-long or multi-line model, a wrong argument count — SHALL be a usage error (exit 2). A well-formed value that refers to something missing or forbidden — a shipped name, an unknown CLI, role or preset, an effort not offered, a cycle, a chain too long, an existing target, a preset still extended — SHALL be an operational error (exit 1).

### Requirement: Unknown preset names
`presets.Set.UnknownError` returns an operational error (exit 1) with the message `unknown preset "P" (known: <sorted usable names>)`. When the name has a [near miss](/cli/commands.md#requirement-near-miss-suggestions), it inserts `; did you mean "<name>"?` immediately before the list. The candidates are all usable preset names from `Set.Names()` in alphabetical order, including shipped, user and repo presets.

This error applies to `--preset` on `who`, `who --all`, `start` and `run`, to `gig preset show` and `use`, to a missing source in `cp` and `mv`, and to a missing target in `rm`. `gig preset set` and `unset` create a user preset when the supplied name is missing.

#### Scenario: Near miss of a usable preset
- **GIVEN** only the shipped presets
- **WHEN** `gig who --all --preset claude-codx` runs
- **THEN** exit 1 and stderr reports `gig: unknown preset "claude-codx"; did you mean "claude-codex"? (known: claude, claude-codex, claude-kimi, codex)`

### Requirement: Atomic writes and stable format
Every file gig writes is replaced atomically: a temp file in the same directory, then `rename` over the target, creating `presets/` and the root as needed (`config.AtomicWrite`). Preset files are YAML in a stable key order: `description`, `extends`, `roles` (shipped roles in shipped order, then the rest alphabetically), and `cli`, `model`, `effort` within a role. Hand-written comments in a user preset are not preserved by a write. Writes go only under `~/.config/gig/`; the name rule keeps `<name>` from traversing out of `presets/`.

### Requirement: `mv`, `rm` and references
`mv` SHALL write the new file, repoint every reference, then remove the old file; each file replace is atomic. The references are `config.yaml` when it named the old name and the `extends` of every user preset that named it. A repo's `gig.yaml` is never touched.

`rm` SHALL refuse (exit 1, naming them) while any user preset extends the target. When `config.yaml` named it, the file is removed and the warning `machine default "x" cleared` is emitted.

`mv` and `rm` refuse shipped names and presets defined only in a repo's `gig.yaml` (exit 1); `mv` also refuses a target that is a shipped name or an existing user preset.

### Requirement: Machine default accepts user or shipped presets only
`use` SHALL accept only a usable user or shipped preset; a repo-only preset is refused with `preset "x" is defined only in <path>; the machine default must be a user or shipped preset`. `use --clear` removes `config.yaml` (its only key) and succeeds when it is absent.

## Design Decisions

### Shipped preset names are reserved in every source
**Decision**: A user file or repo `gig.yaml` entry named after a shipped preset is ignored with a warning; `claude`, `codex`, `claude-codex` and `claude-kimi` always mean the shipped presets.
**Why**: One meaning per shipped name across every directory and UI.
**Rejected**: Letting a repo shadow a shipped name — `claude` would mean different things in different repos.
*Introduced by*: 261201-s9gn-presets-extends-preset-commands

### User-level references accept only user or shipped presets
**Decision**: `gig preset use` and write-time `extends` validation refuse a preset that only a repo's `gig.yaml` defines.
**Why**: The machine default and user presets apply in every directory; a repo preset exists only inside that repo.
**Rejected**: Validating against whatever is visible from the current directory — the reference would dangle everywhere else.
*Introduced by*: 261201-s9gn-presets-extends-preset-commands

### `mv` repoints, `rm` refuses while extended
**Decision**: `mv` rewrites `config.yaml` and user presets' `extends`; `rm` clears a matching `config.yaml` with a warning and refuses while any user preset extends the target.
**Why**: gig owns those files, so a rename should not leave dangling references; deleting a parent would silently break its children.
**Rejected**: Refusing `mv` while referenced (forces callers into multi-step dances) and ignoring references (dangling names fall through silently).
*Introduced by*: 261201-s9gn-presets-extends-preset-commands

### Repo discovery walks the filesystem for `.git`
**Decision**: The git top level is the first ancestor with a `.git` entry; no `git` subprocess runs.
**Why**: Constitution III — the resolve path must be fast and must not depend on a tool being installed.
**Rejected**: `git rev-parse --show-toplevel` — a subprocess on every lookup.
*Introduced by*: 261201-s9gn-presets-extends-preset-commands

### Read is structural and fail-open, write is referential
**Decision**: Loading checks only structure and chain integrity and skips what fails with a warning; CLI, role, effort and parent existence are checked when writing.
**Why**: A broken preset file must never stop an agent from starting (Constitution III), while a write is the one moment a caller can be told no.
**Rejected**: Failing reads on a dangling reference — one hand-edited file would break every lookup.
*Introduced by*: 261201-s9gn-presets-extends-preset-commands

### Effort is checked against the effective CLI
**Decision**: A write validates each `effort` against the CLI the role uses after flattening and applying the CLI selection rule.
**Why**: The role's own `cli` field may be unset. The effective CLI determines which effort values apply.
**Rejected**: Checking only an explicitly set `cli` — an inherited or fallback CLI would accept efforts it cannot take.
*Introduced by*: 261201-s9gn-presets-extends-preset-commands

### One atomic-write helper for every file
**Decision**: `config.AtomicWrite` serves preset files and `config.yaml`.
**Why**: A reader (another process, a UI) never sees a partial file, and a failed write leaves the old one intact.
**Rejected**: Writing in place — a crash mid-write corrupts the only saved choice.
*Introduced by*: 261201-s9gn-presets-extends-preset-commands
