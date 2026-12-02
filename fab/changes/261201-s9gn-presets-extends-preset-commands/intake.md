# Intake: Presets, `extends`, `config.yaml`, the repo's `gig.yaml` and `gig preset` (plan step G2)

**Change**: 261201-s9gn-presets-extends-preset-commands
**Created**: 2026-12-01

## Origin

> Execute step G2 (Presets: shipped set, `extends`, `config.yaml`, the repo's `gig.yaml`, every
> `gig preset` command) of the plan at /home/sahil/code/sahil87/gig/fab/plans/sahil/26-12-01-gig-first-cut.md.
> Read the whole plan first (Decisions and Rules bind you), then implement only the G2 Brief.
>
> After /fab-new creates the change, run `fab status set-base-branch <new-change> 261201-k9eh-cli-definitions-roles-who`.

One-shot `/fab-new` from the operator queue (plan Rule 3, call 1: G1 → G2 → … each depends on the one
before). This change stacks on G1 (`261201-k9eh-cli-definitions-roles-who`, PR #1), so its base branch
is G1's branch, not `main`. The plan's **Decisions** table, **Reference: the contracts** section and
**Rules for the operator** bind this change; where a design study in `docs/wiki/` disagrees with the
plan, the plan wins. Only the **G2 Brief** is in scope: `gig start`/`gig run` (G3), context hooks and
role registration (G4) and `gig models` (G5) are later steps.

The plan lists no open decisions for G2. Three contract gaps the plan leaves silent were asked at intake
(all three answered with the recommended option):

- **`mv` / `rm` and references** → *Repoint / refuse*: `mv` repoints `config.yaml` and the `extends` of
  user presets to the new name; `rm` clears `config.yaml` (with a warning) when it named the preset, and
  refuses (exit 1, naming them) while any user preset extends it.
- **Shipped names in a repo `gig.yaml`** → *Reserved everywhere*: no source can redefine `claude`,
  `codex`, `claude-codex` or `claude-kimi`. A repo preset or a hand-made user file with a shipped name
  is ignored with a warning.
- **User-level references to repo-only presets** → *No — user or shipped only*: `gig preset use <name>`
  and write-time `extends` validation accept only user or shipped presets; naming a preset that only a
  repo's `gig.yaml` defines is refused with a message saying why.

## Why

gig's whole configuration model is presets (Constitution VI, plan Decision "Presets"): a scope stores a
preset name, one preset is active, the nearest scope wins, and nothing else is saved. G1 built the read
path on a hard-coded stand-in — every lookup uses a built-in assignment equal to the shipped `claude`
preset. Until G2 lands there is no way to say "workers on Codex", no machine default, no per-repo
choice, and no write command a UI can call (Constitution II requires a validated write command for
anything a UI changes).

G2 makes presets real: the four shipped presets, user presets on disk, `extends`, the machine default in
`config.yaml`, the repo's `gig.yaml`, resolver steps 2 (pick the preset) and 3 (flatten it), `--preset`
on `gig who`, and every `gig preset` command with validation and atomic writes. Without it, G3's
`gig start worker --preset claude-codex` test cannot be written, fab F1 has nothing to defer to beyond
Claude, and hexokit H2's Settings > Agents page (`gig preset ls --json | put | cp | mv | rm | use`) has
no API. The envelope shape stays fixed (G1 decision "the preset layer is present before presets
exist"): G2 changes where the `preset` layer's data comes from and adds the `config` and `repo` layers.

## What Changes

All code lives under `src/` (module `github.com/sahil87/gig`, Go, cobra, `gopkg.in/yaml.v3`). Commands
are thin `xxxCmd() *cobra.Command` constructors in `src/cmd/gig/`; logic lives in `src/internal/`
(Constitution VIII). Exit codes from `src/internal/toolkit/exit.go`; usage errors are
`envelope.Usage(...)` (exit 2), everything else operational (exit 1). Follow the patterns G1 set in
`src/internal/clis` (embedded `shipped/*.yaml`, a `Load(root)` that merges shipped + user, invalid user
files skipped with a warning, `extends` flattening) — reuse, don't duplicate (`roles.ValidName`,
`envelope`, `render`, `config.Root`).

### 1. The preset format

```yaml
description: Session on Claude; worker, review and quick on Codex
extends: claude            # optional; one parent; chain at most 5 long; a cycle is an error
roles:
  worker: { cli: codex }   # each role may set cli, model, effort; all optional
```

Keys are exactly `description` (string), `extends` (preset name), `roles` (map of role name →
`{cli?, model?, effort?}`). Names follow `^[A-Za-z0-9_][A-Za-z0-9_-]{0,63}$` (`roles.ValidName`).

### 2. Shipped presets (embedded, read-only)

Embedded in the binary like the shipped CLI definitions (e.g. `src/internal/presets/shipped/*.yaml`):

| Preset | Contents |
|---|---|
| `claude` | `roles: { session: { cli: claude }, worker: { cli: claude } }`. The built-in default |
| `codex` | `roles: { session: { cli: codex }, worker: { cli: codex } }` |
| `claude-codex` | `extends: claude`, `roles: { worker: { cli: codex } }` |
| `claude-kimi` | `extends: claude`, `roles: { worker: { cli: kimi } }` |

Each gets a one-line `description`. The resolver's hard-coded `builtin` map in
`src/internal/resolve/resolve.go` is replaced by the shipped `claude` preset.

Expected resolution (with no flags), derived from G1's CLI definitions and the worker-CLI fallback:

| Preset | session | worker | review | quick |
|---|---|---|---|---|
| `claude` | claude opus/high | claude sonnet/high | claude opus/high | claude sonnet/medium |
| `codex` | codex gpt-6-astra/high | codex gpt-6-astra/high | codex gpt-5.6-sol/xhigh | codex gpt-5.6-luna/low |
| `claude-codex` | claude opus/high | codex gpt-6-astra/high | codex gpt-5.6-sol/xhigh | codex gpt-5.6-luna/low |
| `claude-kimi` | claude opus/high | kimi (empty)/(empty) | kimi (empty)/(empty) | kimi (empty)/(empty) |

(`review` and `quick` have no preset entry, so they take the preset's `worker` **CLI**, and then their
**own** entry from that CLI's definition — a pinned worker model never flows to them. Kimi ships no
model and no effort, per G1.)

### 3. Where presets live, and name precedence

- **User presets**: `~/.config/gig/presets/<name>.yaml`, one per file, file stem = name.
- **Repo presets**: the `presets:` map of the nearest `gig.yaml` (§ 5).
- **Shipped**: embedded.

When a name is defined in more than one place: user `presets/`, then the repo's `gig.yaml`, then
shipped. **Shipped names are reserved everywhere** (user decision): a user file or a repo preset whose
name is a shipped name is ignored with a warning (`preset "claude" in <path> ignored: shipped presets
cannot be redefined`), so `claude` always means the shipped preset.

Read-time handling is fail-open (Constitution III), mirroring `clis.Load`: a user preset file that does
not parse, has an unknown key, a bad field type or a bad name is skipped with a warning naming the file;
an invalid repo preset entry is skipped with a warning naming `gig.yaml`. Read-time checks are
structural only; **referential** checks (the CLI has a definition, the role is shipped, the effort is in
`can.effort`) run on write, and a preset naming an unknown CLI surfaces at resolve time as G1's
`unknown CLI` (exit 1).

### 4. `extends` flattening (resolver step 3)

- Child over parent, **per field**: `description` is the child's own; for each role, each of `cli`,
  `model`, `effort` is the child's when set, else the parent's (recursively). Role maps merge by key.
- `extends` is looked up in the combined namespace (user > repo > shipped). A chain may be **at most 5
  presets long** (the child counts: `a→b→c→d→e` works, `a→b→c→d→e→f` does not).
- On **read** a missing parent, a cycle or a chain longer than 5 makes that preset unusable: it is
  treated as undefined, with a warning saying why (so step 2 falls through, § 6).
- On **write** the same conditions refuse the write (§ 8).

### 5. `config.yaml` and the repo's `gig.yaml`

**`~/.config/gig/config.yaml`** — the machine default: `preset: <name>`, the only key. Any other key is
ignored with a warning. Missing file = no machine default.

**`<repo>/gig.yaml`** — discovery: starting at the working directory, walk up looking for `gig.yaml`,
stopping at the git top level (the first directory that contains a `.git` entry, file or directory —
found by walking the filesystem, **not** by running `git`, so the resolve path stays fast). Outside a
git repository only the working directory itself is checked. The nearest `gig.yaml` wins.

Contents: `preset: <name>` and/or `presets: { <name>: <preset> }`. Role assignments only: any other
top-level key is ignored with a warning (`gig.yaml: key "x" ignored`). gig **never writes** a repo's
`gig.yaml`.

```yaml
# <repo>/gig.yaml
preset: team
presets:
  team:
    extends: claude
    roles:
      review: { cli: codex, effort: high }
```

### 6. Resolver step 2 — which preset applies

The first of (the hook source is G4 and does not exist yet):

1. `--preset P` (on `gig who`; G3 adds it to `start`/`run`). Undefined (or unusable per § 4) → **exit 1**
   `unknown preset "P" (known: <sorted names>)`. An invalid name → exit 2.
2. `config.yaml`'s `preset`.
3. The nearest `gig.yaml`'s `preset`.
4. The shipped `claude`.

In sources 2 and 3 a name that is not defined (or unusable) is skipped with a warning
(`config.yaml names preset "x", which is not defined; skipped`, similarly for `gig.yaml` with its path)
and the next source is tried. Warnings are emitted only for sources actually tried.

Steps 4–6 (CLI, model/effort, commands) are G1's, now reading the **flattened selected preset** instead
of the built-in map: CLI = `--cli`, else `roles.R.cli`, else (R ≠ session) `roles.worker.cli`, else
`claude`; model/effort = flag, else the preset's `roles.R` field (unless `--cli` replaced the CLI the
preset chose for R), else the CLI definition's `roles.R`, else (R ≠ session) its `roles.worker`, else
empty. Note the preset's model/effort come from `roles.R` only — **not** from `roles.worker` — so a
pinned worker model does not flow to `review`/`quick`.

### 7. Envelope and human output of `gig who`

`result.preset` is the selected preset's name. `sources` gains the `config` and `repo` layers, in plan
order (`hook` slots between `flag` and `config` in G4):

```json
"sources": [
  { "layer": "flag",   "set": { "preset": "claude-codex" } },
  { "layer": "config", "set": { "preset": "claude" } },
  { "layer": "repo",   "path": "/src/app/gig.yaml", "set": { "preset": "team" } },
  { "layer": "preset", "name": "claude-codex", "set": { "cli": "codex" } },
  { "layer": "cli",    "name": "codex", "set": { "model": "gpt-5.6-sol", "effort": "xhigh" } } ]
```

- `flag.set` gains `preset` when `--preset` is given.
- `config` and `repo` layers are **always** emitted (G1 rule: a layer appears even when its `set` is
  empty). `config.set` = `{preset: <name>}` when `config.yaml` names one, else `{}`. `repo` carries
  `path` only when a `gig.yaml` was found; `set` = `{preset: <name>}` when it names one, else `{}`. Both
  are shown even when shadowed by `--preset` (shadowed values stay visible). A source layer whose value
  was skipped as undefined still shows the value it holds; the warning explains why it did not win.
- `preset.set` now carries the flattened preset's `cli` for R (with the worker-CLI fallback), plus
  `model` and `effort` from `roles.R` when the preset sets them.
- Human form: the `preset` row's source label is `--preset`, `config`, `repo <path>` or `built-in`
  (the `claude` fallback). `cli`/`model`/`effort` rows already label `preset <name>`; that now names the
  real preset.

`main.go`'s `valueFlags` (used by `--json` detection and unknown-command detection) gains `--preset`.

### 8. `gig preset` commands

All subcommands accept `--json` (success → schema-1 envelope with `result`, no `sources`; failure →
error envelope), so H2 can parse every write. Human success output of a write is one confirmation line
on stdout (e.g. `saved preset "x" (/home/u/.config/gig/presets/x.yaml)`). Warnings → stderr (and the
envelope's `warnings`).

| Command | Does | Exit codes |
|---|---|---|
| `gig preset ls [--json]` | List every effective preset (user, repo from cwd, shipped; a shadowed definition is not listed), sorted by name, with source and whether it is the machine default | 0; 1 |
| `gig preset show <name> [--json]` | Show one preset as defined (not flattened), with source, path, default flag | 0; 1 unknown; 2 |
| `gig preset use <name>` / `use --clear` | Set / clear the machine default in `config.yaml` | 0; 1; 2 |
| `gig preset put <name> [--json]` | Create or replace a user preset from a JSON preset on stdin | 0; 1; 2 |
| `gig preset set <name> <role>.<cli\|model\|effort> <value>`, `set <name> description <text>`, `set <name> extends <parent>` | Edit one field of a user preset, creating it if missing | 0; 1; 2 |
| `gig preset unset <name> <role>.<field>` (also `unset <name> description`, `unset <name> extends`) | Remove one field, creating the preset if missing (Brief: "`set` and `unset` … create the preset when missing"); a role left with no fields is removed | 0; 1; 2 |
| `gig preset cp <from> <to>` | Copy any preset (shipped, repo or user) as defined into a new user preset | 0; 1; 2 |
| `gig preset mv <from> <to>` | Rename a user preset | 0; 1; 2 |
| `gig preset rm <name>` | Delete a user preset | 0; 1; 2 |

**`ls` JSON**: `result` is an array of `{name, source: "shipped"|"user"|"repo", path? (user, repo),
description, extends?, default: bool}`. Human form: aligned columns `NAME  SOURCE  DEFAULT
DESCRIPTION`, `DEFAULT` shows `*` (or similar marker) for the machine default. Skipped-file warnings
go to stderr and `warnings`.

**`show` JSON**: `result` is `{name, source, path?, default, description, extends?, roles}` — the
preset as written. (The effective per-role answer is `gig who <role> --preset <name>`, which H2 uses
for "what applies".) Human form: `# <name> (<source>[: <path>])` then the preset as YAML.

**`put` stdin**: a JSON object `{"description"?: string, "extends"?: string, "roles"?: {<role>:
{"cli"?, "model"?, "effort"?}}}`. Empty stdin, malformed JSON or an unknown key → usage error (exit 2).
The whole preset is replaced.

**`use`**: `<name>` must be a usable **user or shipped** preset (user decision — a repo-only preset is
refused: `preset "x" is defined only in <path>/gig.yaml; the machine default must be a user or shipped
preset`). `use --clear` removes the `preset` key; since it is the only key, `config.yaml` is removed
(success even when absent). `use` with both a name and `--clear`, or neither → exit 2.

**`set`/`unset` field grammar**: the second argument is `description`, `extends`, or
`<role>.<cli|model|effort>`; anything else → exit 2. Setting on a shipped name → exit 1 with a hint to
`gig preset cp <shipped> <new>` first. These edit the **user** file only; a repo preset of the same name
is untouched (the new user preset then shadows it).

**`cp`**: copies the source preset's raw definition (e.g. `cp claude-codex mine` keeps
`extends: claude`), so a shipped preset becomes editable. `<to>` must not already exist as a user
preset (exit 1), must not be a shipped name (exit 1), must pass the name rule (exit 2). A copied repo
preset whose `extends` names a repo-only preset fails validation like any write.

**`mv`** (user decision — repoint): refuses shipped (exit 1) and non-user sources (exit 1); `<to>` must
not exist as a user preset and not be shipped. On success it also rewrites `config.yaml` when it named
`<from>`, and the `extends` of every user preset that names `<from>`. Repo `gig.yaml` files are never
touched.

**`rm`** (user decision — clear / refuse): refuses shipped and non-user presets (exit 1); refuses (exit 1,
naming them) while any user preset `extends` it; when `config.yaml` named it, clears it and warns
(`machine default "x" cleared`).

**Validation on every preset write** (`put`, `set`, `unset`, `cp`, `mv`), checked on the resulting
preset before anything is written:

- the name rule (exit 2); not a shipped name (exit 1);
- role keys are shipped roles (registered roles arrive in G4) (exit 1);
- `cli` has a definition (`clis.Load`) (exit 1);
- `effort` is in the **effective** CLI's `can.effort` for that role when the list exists — the effective
  CLI after flattening: the role's `cli`, else inherited, else (non-session) the worker's, else `claude`
  (exit 1);
- `model` is one line, at most 128 characters (exit 2 — a malformed value);
- `extends` names an existing **user or shipped** preset (user decision; exit 1) and makes no cycle and
  no chain longer than 5 — including for existing user presets that extend the one being written
  (exit 1).

A refused write changes nothing. Exit-code rule (G1 precedent: bad role name → 2, unknown CLI → 1):
malformed input — bad name, bad field path, bad JSON, unknown key, over-long/multi-line model, wrong
argument count — is **usage (2)**; a well-formed value that refers to something missing or forbidden —
shipped name, unknown CLI/role/preset, effort not offered, cycle, chain too long, existing target, still
referenced — is **operational (1)**.

**Atomic writes**: write to a temp file in the same directory, then `rename` over the target (create
`presets/` and the root as needed). `mv` writes the new file, repoints references, then removes the
old file; each file replace is atomic. Files are YAML in a stable key order (`description`, `extends`,
`roles` with roles in shipped order then alphabetical; `cli`, `model`, `effort`). Hand-written comments
in a user preset are not preserved by a write.

### 9. Help and root text

Root `Long` in `main.go` stops saying presets don't exist (still: no `start`/`run`, hooks or model
discovery). `gig preset` and each subcommand get toolkit-standard help (short summary first, examples
after flags, exit codes in `Long`). `gig who` help gains `--preset` and mentions the lookup order.

### 10. Tests first (Constitution IX, plan Rules 5 and 6)

Failing tests are written and committed **first**, in their own commit whose message starts with
`test:`; implementation follows in later commits. Command tests build the binary (existing `TestMain`,
`runEnv`/`opts` helpers in `src/cmd/gig/main_test.go`) with `$HOME` in a `t.TempDir()` and a temp
working directory (a temp git repo — `mkdir .git` — for `gig.yaml` cases). No test reads or writes the
real `~/.config/gig/`. Minimum behaviors (the G2 Brief's list):

- The four shipped presets resolve every role per the table in § 2, including `claude-codex` giving
  `review` Codex's review model (`gpt-5.6-sol`/`xhigh`) and `session` staying on Claude.
- Lookup order: `--preset` beats `config.yaml`, which beats the repo's `gig.yaml`, which beats `claude`;
  each shows in `sources` (`flag`, `config`, `repo` layers in that order, before `preset`, `cli`).
- An undefined preset name in `config.yaml` or `gig.yaml` warns and falls through; in `--preset` it
  exits 1 (and prints the error envelope with `--json`).
- `extends`: child fields win; a chain of five works; a longer chain or a cycle is refused on write and
  warned about on read (a hand-written chain/cycle in `presets/`).
- A repo `gig.yaml` may define and select a preset; a key other than `preset` and `presets` is ignored
  with a warning; a user preset of the same name wins over the repo's; discovery stops at the git top
  level (a `gig.yaml` above the repo is not read).
- `put` creates and replaces from stdin JSON and refuses each validation failure without changing the
  file; `set` and `unset` edit one field and create the preset when missing; `cp` copies a shipped
  preset into an editable one; `mv` and `rm` refuse shipped presets; `use` and `use --clear` write
  `config.yaml`.
- `mv` repoints `config.yaml` and user `extends`; `rm` clears a default with a warning and refuses
  while extended (intake decisions).
- Shipped names are reserved: a repo preset or user file named `claude` is ignored with a warning.
- `use` and `extends` refuse a repo-only preset.
- A pinned `worker` model does not flow to `review`.
- `gig preset ls --json` marks the machine default and each preset's source.
- Help-dump tree lists `preset` (update `TestHelpDump_Envelope`'s expected names); `--preset` on
  `gig who` is accepted (G1's test that it is an unknown flag must be replaced).

### 11. Docs with the code (plan Rule 7)

- `docs/site/skill.md`: describe presets, the lookup order, `config.yaml`, `gig.yaml`, `--preset` and
  every `gig preset` command; drop "no presets yet" and "`--preset` does not exist". Still never
  describe `start`/`run`, hooks or `models`. Then `just sync-skill` (a test enforces the copy).
- `README.md`: Status / Commands updated.
- Help-dump expectations in `main_test.go`.
- Memory at hydrate (see Affected Memory).

## Affected Memory

- `resolution/presets`: (new) preset format, shipped presets, user/repo/shipped locations and name precedence, reserved shipped names, `extends` flattening and chain/cycle rules, `config.yaml`, `gig.yaml` discovery, write validation and atomic writes
- `resolution/roles-and-resolver`: (modify) resolver steps 2 and 3 now exist; the built-in assignment is replaced by the selected preset; config root reads `presets/` and `config.yaml` too
- `cli/commands`: (modify) `--preset` on `gig who`, the `preset` row's source labels, and every `gig preset` subcommand with arguments, output and exit codes
- `cli/json-envelope`: (modify) `config` and `repo` layers, `flag.set.preset`, `preset` layer carrying model/effort, `gig preset ls/show` result shapes

## Impact

- **New package(s)** under `src/internal/` for presets (shipped embed, user load, repo discovery,
  flatten, validate, atomic write) and the machine config file (`config.yaml` read/write — in
  `internal/config` or the presets package).
- **Modified**: `src/internal/resolve/resolve.go` (steps 2–3, sources), `src/internal/render/render.go`
  (preset source label, `preset ls` table), `src/cmd/gig/who.go` (`--preset`), `src/cmd/gig/main.go`
  (register `preset`, `valueFlags`, root `Long`).
- **New command file**: `src/cmd/gig/preset.go` (+ `preset_test.go`); `who_test.go` extended.
- **Docs**: `docs/site/skill.md`, `src/cmd/gig/skill.md` (via `just sync-skill`), `README.md`.
- **No external systems**: nothing installs, restarts, or touches the user's real config (plan Rule 10).
- **Downstream contract**: H2 calls `gig preset ls --json | show | put | cp | mv | rm | use` and
  `gig who <role> --preset <name> --json`; G3 adds `--preset` to `start`/`run`; G4 inserts the `hook`
  layer and makes registered roles valid preset keys. Envelope changes are additive under schema 1.

## Open Questions

- None blocking. The three contract gaps (mv/rm references, shipped names in `gig.yaml`, repo-only
  presets at user level) were asked and answered at intake.

## Clarifications

### Session 2026-12-01 (bulk confirm)

| # | Action | Detail |
|---|--------|--------|
| 8 | Confirmed | Autoresolve — user delegated: accept the recommended value |
| 9 | Confirmed | Autoresolve — user delegated: accept the recommended value |
| 11 | Confirmed | Autoresolve — user delegated: accept the recommended value |
| 12 | Confirmed | Autoresolve — user delegated: accept the recommended value |
| 13 | Confirmed | Autoresolve — user delegated: accept the recommended value |
| 14 | Confirmed | Autoresolve — user delegated: accept the recommended value |
| 15 | Confirmed | Autoresolve — user delegated: accept the recommended value |
| 16 | Confirmed | Autoresolve — user delegated: accept the recommended value |
| 17 | Confirmed | Autoresolve — user delegated: accept the recommended value |
| 18 | Confirmed | Autoresolve — user delegated: accept the recommended value |
| 19 | Confirmed | Autoresolve — user delegated: accept the recommended value |
| 20 | Confirmed | Autoresolve — user delegated: accept the recommended value |

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Scope is the G2 Brief only; no `start`/`run`, hooks, role registration or `models` | Plan Rule 2 and the user's instruction "implement only the G2 Brief" | S:95 R:85 A:95 D:95 |
| 2 | Certain | Tests committed first in a separate `test:` commit; command tests run the built binary with `$HOME` and cwd in temp dirs | Constitution IX, VIII; plan Rules 5 and 6 | S:95 R:70 A:95 D:95 |
| 3 | Certain | Change is based on G1's branch `261201-k9eh-cli-definitions-roles-who` | User instruction to set the base branch; G2 depends on G1 | S:95 R:85 A:95 D:95 |
| 4 | Certain | Shipped presets, user `presets/<name>.yaml`, `config.yaml` (`preset:` only), `gig.yaml` (`preset`/`presets`), lookup order `--preset` > config > repo > `claude` | Plan Decisions, § Files, § A preset, resolver step 2 | S:95 R:80 A:95 D:90 |
| 5 | Certain | `mv` repoints `config.yaml` and user presets' `extends`; `rm` clears a default with a warning and refuses while a user preset extends it | Asked — user chose "Repoint / refuse" | S:95 R:80 A:90 D:90 |
| 6 | Certain | Shipped preset names are reserved in every source; a repo or user definition with one is ignored with a warning | Asked — user chose "Reserved everywhere" | S:95 R:80 A:90 D:90 |
| 7 | Certain | `use` and write-time `extends` accept only user or shipped presets; repo-only names refused with a reason | Asked — user chose "No — user or shipped only" | S:95 R:80 A:90 D:90 |
| 8 | Confident | Read path is fail-open: invalid user files / repo entries skipped with a warning; read checks are structural, referential checks only on write | Clarified — user confirmed (autoresolve). Constitution III; mirrors G1's `clis.Load` handling of invalid user files | S:95 R:75 A:75 D:65 |
| 9 | Confident | `gig.yaml` discovery walks the filesystem for a `.git` entry to find the top level (no `git` subprocess); outside a repo only cwd is checked | Clarified — user confirmed (autoresolve). Constitution III (fast resolve path); plan says "up to the git top level" | S:95 R:80 A:70 D:60 |
| 10 | Certain | Chain length counts presets including the child: 5 works, 6 refused | Brief: "a chain of five works; a longer chain … is refused"; plan: "a chain may be at most 5 long" | S:80 R:85 A:80 D:75 |
| 11 | Confident | `config` and `repo` layers always emitted (empty `set` when nothing named), shown even when shadowed by `--preset`; skip warnings only for sources actually tried | Clarified — user confirmed (autoresolve). G1 rule "a layer appears even when its set is empty"; plan "shadowed values stay visible" | S:95 R:80 A:70 D:60 |
| 12 | Confident | Exit codes: malformed input (name rule, field path, JSON, unknown key, model format, arg count) → 2; well-formed but missing/forbidden reference or state (shipped name, unknown CLI/role/preset, effort, cycle, chain, existing target, still referenced) → 1 | Clarified — user confirmed (autoresolve). G1 precedent: invalid role name → 2, unknown CLI → 1; plan lists 0;1;2 for writes | S:95 R:70 A:65 D:55 |
| 13 | Confident | Every `gig preset` subcommand accepts `--json`; writes return the stored preset in the envelope and a one-line confirmation in human form | Clarified — user confirmed (autoresolve). H2 calls every write and must parse refusals; plan § JSON envelope covers failed commands with `--json` | S:95 R:85 A:70 D:65 |
| 14 | Confident | `ls --json` entries `{name, source, path?, description, extends?, default}`; `show` returns the preset as defined (unflattened) plus source/path/default | Clarified — user confirmed (autoresolve). Plan: "with source and whether each is the machine default"; H2 edits the raw preset and asks `gig who --preset` for effective values | S:95 R:80 A:70 D:60 |
| 15 | Confident | `unset` also accepts `description` and `extends`; both `set` and `unset` create the preset when missing; a role left empty is removed | Clarified — user confirmed (autoresolve). Brief: "`set` and `unset` edit one field and create the preset when missing"; without `unset extends` a parent could only be dropped via `put` | S:95 R:85 A:70 D:60 |
| 16 | Certain | `use --clear` removes `config.yaml` (its only key); success when absent | Clarified — user confirmed (autoresolve). `preset` is the only key, so an empty file carries nothing | S:95 R:90 A:70 D:65 |
| 17 | Certain | `cp` copies the raw definition (keeps `extends`), target must be a new user name; write validation applies | Clarified — user confirmed (autoresolve). Brief: "`cp` copies a shipped preset into an editable one" | S:95 R:85 A:75 D:70 |
| 18 | Confident | Effort validated against the role's effective CLI after flattening and worker-CLI fallback | Clarified — user confirmed (autoresolve). Plan: "`effort` is in that CLI's `can.effort` when the list exists"; the CLI a role actually uses is the only meaningful one | S:95 R:80 A:70 D:60 |
| 19 | Confident | Writing a preset also checks that user presets extending it still have chains ≤ 5 and no cycle | Clarified — user confirmed (autoresolve). Plan: chain/cycle "refused on write"; editing a parent can lengthen a child's chain | S:95 R:80 A:65 D:55 |
| 20 | Confident | Human labels: `preset` row source `--preset` / `config` / `repo <path>` / `built-in`; `preset ls` table NAME, SOURCE, DEFAULT, DESCRIPTION | Clarified — user confirmed (autoresolve). Extends G1's aligned-columns layout chosen by the user | S:95 R:90 A:70 D:60 |

20 assumptions (10 certain, 10 confident, 0 tentative, 0 unresolved).
