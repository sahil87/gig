# Plan: Presets, `extends`, `config.yaml`, the repo's `gig.yaml` and `gig preset` (plan step G2)

**Change**: 261201-s9gn-presets-extends-preset-commands
**Intake**: `intake.md`

## Requirements

The intake's `## What Changes` §§ 1–11 is the detailed specification (formats, messages, tables). The
requirements below are binding statements over it; where a requirement says "per intake § N", the
values in that section are part of the requirement.

### Resolution: Presets

#### R1: Preset format
A preset SHALL have exactly the keys `description` (string), `extends` (preset name) and `roles` (map
of role → `{cli?, model?, effort?}`). Preset names follow `roles.ValidName`. Reading a preset with an
unknown key, a wrong field type or a bad name SHALL skip it with a warning naming its file (user) or
`gig.yaml` path (repo); reading never fails the command.

- **GIVEN** `~/.config/gig/presets/bad.yaml` containing `colour: red`
- **WHEN** `gig preset ls --json` runs
- **THEN** exit 0, `bad` is not listed, and `warnings` (and stderr) name the file

#### R2: Shipped presets
gig SHALL embed four read-only presets — `claude`, `codex`, `claude-codex` (`extends: claude`, worker on
`codex`), `claude-kimi` (`extends: claude`, worker on `kimi`) — per intake § 2, each with a one-line
description. The resolver's hard-coded `builtin` map is replaced by the shipped `claude` preset.

- **GIVEN** an empty config root
- **WHEN** `gig who review --preset claude-codex --json` runs
- **THEN** `cli` is `codex`, model `gpt-5.6-sol`, effort `xhigh`; and `gig who session --preset claude-codex` gives `claude`, `opus`, `high`
- **AND** every cell of the intake § 2 resolution table holds for all four presets and four roles

#### R3: Locations and name precedence
User presets SHALL be read from `<root>/presets/<name>.yaml` (stem = name); repo presets from the
nearest `gig.yaml`'s `presets:` map; shipped from the binary. A name defined in more than one place
resolves user, then repo, then shipped. Shipped names SHALL be reserved in every source: a user file or
repo entry whose name is a shipped name is ignored with the warning
`preset "<n>" in <path> ignored: shipped presets cannot be redefined`.

- **GIVEN** a user preset `team` and a repo `gig.yaml` defining `team` differently
- **WHEN** `gig who worker --preset team` runs inside the repo
- **THEN** the user definition is used
- **GIVEN** a repo `gig.yaml` defining `presets: { claude: { roles: { worker: { cli: codex } } } }`
- **WHEN** `gig who worker --preset claude` runs there
- **THEN** the worker resolves to `claude` (shipped) and a warning says the repo definition is ignored

#### R4: `extends` flattening
Flattening SHALL be child over parent per field (`description` the child's own; each role's `cli`,
`model`, `effort` individually; role maps merged by key), with parents looked up in the combined
namespace. A chain SHALL be at most 5 presets including the child. On read, a missing parent, a cycle,
or a longer chain makes the preset unusable (treated as undefined) with a warning saying why.

- **GIVEN** user presets `p1 → p2 → p3 → p4 → claude` (5 long), `p2` sets `roles.worker.model: m2`, `p1` sets `roles.worker.cli: codex`
- **WHEN** `gig who worker --preset p1 --json` runs
- **THEN** cli `codex`, model `m2`
- **GIVEN** hand-written `a` extends `b` extends `a`
- **WHEN** `gig who --preset a` runs
- **THEN** exit 1 (unknown preset) and a warning names the cycle; `gig preset ls` warns and omits `a` and `b`

#### R5: `config.yaml`
The machine default SHALL be `<root>/config.yaml` with the single key `preset`. Other keys are ignored
with a warning. A missing file means no machine default.

- **GIVEN** `config.yaml` = `preset: codex\nfoo: 1`
- **WHEN** `gig who --json` runs
- **THEN** `preset` is `codex` and a warning says key `foo` is ignored

#### R6: Repo `gig.yaml` discovery and contents
gig SHALL find the nearest `gig.yaml` by walking from the working directory up to and including the git
top level (the first directory containing a `.git` entry, detected on the filesystem without running
`git`). Outside a git repository only the working directory is checked. `gig.yaml` may contain `preset`
and `presets`; any other top-level key is ignored with a warning naming the key and path. gig SHALL
never write `gig.yaml`.

- **GIVEN** `/t/repo/.git/`, `/t/repo/gig.yaml` (`preset: codex`), cwd `/t/repo/a/b`
- **WHEN** `gig who --json` runs
- **THEN** `preset` is `codex` and the `repo` layer has `path: /t/repo/gig.yaml`
- **GIVEN** `/t/gig.yaml` above the repo root and no `gig.yaml` inside the repo
- **WHEN** `gig who` runs in the repo
- **THEN** `/t/gig.yaml` is not read (preset `claude`, repo layer has no path)

### Resolution: Resolver

#### R7: Preset selection (resolver step 2)
The preset SHALL be the first of: `--preset`; `config.yaml`'s `preset`; the nearest `gig.yaml`'s
`preset`; shipped `claude`. An undefined or unusable name in `config.yaml` or `gig.yaml` is skipped with
a warning (`config.yaml names preset "x", which is not defined; skipped`; for gig.yaml the message
names its path) and the next source is tried; warnings only for sources actually tried. An undefined
`--preset` SHALL exit 1 with `unknown preset "P" (known: <sorted names>)`; an invalid `--preset` name
exits 2.

- **GIVEN** `--preset codex`, `config.yaml` naming `claude-codex`, `gig.yaml` naming `claude-kimi`
- **WHEN** `gig who worker --json` runs
- **THEN** preset `codex`; removing `--preset` gives `claude-codex`; removing config gives `claude-kimi`; removing gig.yaml's preset gives `claude`
- **GIVEN** `config.yaml` naming `nope`
- **WHEN** `gig who` runs
- **THEN** exit 0, warning, and the next source applies
- **GIVEN** `gig who --preset nope --json`
- **THEN** exit 1 and the error envelope with code `operational`

#### R8: Resolution from the selected preset (steps 3–6)
Resolver steps 4–6 SHALL read the flattened selected preset: CLI = `--cli`, else `roles.R.cli`, else
(R ≠ session) `roles.worker.cli`, else `claude`; model/effort = flag, else the preset's `roles.R` field
(not `roles.worker`) unless `--cli` replaced the preset's CLI for R, else the CLI definition's
`roles.R`, else (R ≠ session) its `roles.worker`, else empty. A pinned `worker` model SHALL NOT flow to
`review` or `quick`.

- **GIVEN** user preset `pin` = `extends: claude`, `roles.worker: { model: haiku }`
- **WHEN** `gig who review --preset pin` runs
- **THEN** model is `opus` (claude's review entry), not `haiku`; `gig who worker --preset pin` gives `haiku` from the `preset` layer

### CLI: `gig who`

#### R9: `--preset` and the envelope's new layers
`gig who` SHALL accept `--preset P`. `sources` SHALL be `flag`, `config`, `repo`, `preset`, `cli` in
that order, per intake § 7: `flag.set.preset` when given; `config` and `repo` always present (`set` =
`{preset}` when the file names one, else `{}`; `repo.path` only when a file was found), shown even when
shadowed; `preset` layer `name` = selected preset, `set` = its `cli` for R (with worker fallback) plus
`model`/`effort` from `roles.R` when set. `result.preset` is the selected name. `--preset` SHALL be added
to `main.go`'s `valueFlags`.

- **GIVEN** `config.yaml` naming `claude` and `gig who review --preset claude-codex --json`
- **THEN** `sources[0]` = `{flag, {preset: claude-codex}}`, `sources[1]` = `{config, {preset: claude}}`, `sources[2].layer` = `repo`, `sources[3]` = `{preset claude-codex, {cli: codex}}`, `sources[4]` = `{cli codex, {model: gpt-5.6-sol, effort: xhigh}}`
- **GIVEN** `gig who --preset --json`
- **THEN** `--json` is the flag's value and no error envelope is printed

#### R10: Human output preset label
The human `preset` row's source label SHALL be `--preset`, `config`, `repo <path>`, or `built-in` (the
shipped `claude` fallback). `cli`/`model`/`effort` rows label `preset <name>` with the real name.

- **GIVEN** `config.yaml` naming `codex`
- **WHEN** `gig who` runs
- **THEN** the preset row reads `preset   codex   config` (aligned) and `cli` reads `codex … preset codex`

### CLI: `gig preset`

#### R11: `gig preset ls`
`gig preset ls [--json]` SHALL list every effective preset (user, repo from cwd, shipped; shadowed or
ignored definitions not listed) sorted by name. JSON `result` = array of `{name, source:
shipped|user|repo, path? (user, repo), description, extends?, default: bool}`, no `sources`. Human form:
aligned `NAME  SOURCE  DEFAULT  DESCRIPTION` with `*` in DEFAULT for the machine default.

- **GIVEN** `config.yaml` naming `codex` and a user preset `mine`
- **WHEN** `gig preset ls --json` runs
- **THEN** 5 entries; `codex` has `default: true`; `mine` has `source: user` and its `path`; others `default: false`

#### R12: `gig preset show`
`gig preset show <name> [--json]` SHALL show one preset as defined (unflattened): JSON `{name, source,
path?, default, description, extends?, roles}`; human `# <name> (<source>[: <path>])` then YAML. Unknown
name → exit 1; wrong argument count → exit 2.

- **GIVEN** `gig preset show claude-codex --json`
- **THEN** `extends: claude`, `roles: {worker: {cli: codex}}`, `source: shipped`

#### R13: `gig preset use`
`gig preset use <name>` SHALL write `config.yaml` (`preset: <name>`) atomically after checking the name
is a usable user or shipped preset; a repo-only preset is refused (exit 1) with `preset "x" is defined
only in <path>; the machine default must be a user or shipped preset`. `use --clear` SHALL remove
`config.yaml` (success when absent). Both a name and `--clear`, or neither → exit 2.

- **GIVEN** `gig preset use codex` then `gig who --json`
- **THEN** `config.yaml` contains `preset: codex` and `who` reports `codex` from the `config` layer
- **GIVEN** `gig preset use --clear`
- **THEN** `config.yaml` no longer exists

#### R14: `gig preset put`
`gig preset put <name> [--json]` SHALL create or replace a user preset from a JSON object on stdin
(`{"description"?, "extends"?, "roles"?: {<role>: {"cli"?, "model"?, "effort"?}}}`). Empty stdin,
malformed JSON or an unknown key → exit 2. The result passes R18 validation before being written.

- **GIVEN** stdin `{"extends":"claude","roles":{"worker":{"cli":"codex"}}}`
- **WHEN** `gig preset put mine` runs, then again with `{"roles":{"worker":{"cli":"agy"}}}`
- **THEN** `presets/mine.yaml` first has `extends: claude`, then is replaced wholesale (no `extends`)

#### R15: `gig preset set` / `unset`
`set <name> <path> <value>` and `unset <name> <path>` SHALL edit one field of a user preset, where
`<path>` is `description`, `extends` or `<role>.<cli|model|effort>`; any other path → exit 2. Both create
the preset when missing. `unset` removes the field; a role left with no fields is removed. Editing a
shipped name → exit 1 with a hint to `gig preset cp <shipped> <new>`. A repo preset of the same name is
not touched.

- **GIVEN** no preset `x`
- **WHEN** `gig preset set x worker.cli codex` runs
- **THEN** `presets/x.yaml` holds `roles: { worker: { cli: codex } }`
- **WHEN** `gig preset unset x worker.cli` runs
- **THEN** `x` has no `worker` role

#### R16: `gig preset cp`
`gig preset cp <from> <to>` SHALL copy any preset's raw definition (keeping `extends`) into a new user
preset. `<to>` already a user preset or a shipped name → exit 1; invalid name → exit 2; unknown `<from>`
→ exit 1. The copy passes R18 validation.

- **GIVEN** `gig preset cp claude-codex mine`
- **THEN** `presets/mine.yaml` has `extends: claude` and `roles.worker.cli: codex`, and `gig preset set mine review.cli claude` succeeds

#### R17: `gig preset mv` / `rm`
`mv <from> <to>` SHALL rename a user preset; shipped or non-user `<from>` → exit 1; `<to>` existing or
shipped → exit 1. It SHALL also rewrite `config.yaml` when it named `<from>` and the `extends` of every
user preset naming `<from>`. `rm <name>` SHALL delete a user preset; shipped or non-user → exit 1; while
any user preset extends it → exit 1 naming them; when `config.yaml` named it, `config.yaml` is cleared
and a warning `machine default "x" cleared` is emitted.

- **GIVEN** user `base`, user `kid` (`extends: base`), `config.yaml` naming `base`
- **WHEN** `gig preset mv base core` runs
- **THEN** `core.yaml` exists, `base.yaml` does not, `kid.yaml` has `extends: core`, `config.yaml` names `core`
- **WHEN** `gig preset rm core` runs
- **THEN** exit 1 naming `kid`, nothing changes
- **GIVEN** `gig preset rm claude`
- **THEN** exit 1

#### R18: Write validation and atomicity
Every write (`put`, `set`, `unset`, `cp`, `mv`) SHALL validate the resulting preset before writing, per
intake § 8: name rule (2); not shipped (1); role keys shipped (1); `cli` has a definition (1); `effort`
in the effective CLI's `can.effort` when the list exists (1); `model` one line ≤ 128 chars (2); `extends`
names a usable user or shipped preset — a repo-only parent is refused with a reason (1); no cycle and no
chain > 5, also for existing user presets that extend the one written (1). A refused write SHALL change
no file. Files SHALL be written via temp file + rename in the same directory, creating directories as
needed, in a stable key order.

- **GIVEN** an existing `presets/mine.yaml`
- **WHEN** `gig preset put mine` is fed each invalid preset in turn (unknown CLI, unknown role, effort `ultra` on codex, 129-char model, missing parent, self-cycle, 6-long chain, repo-only parent)
- **THEN** each exits non-zero with the expected code, and `mine.yaml` bytes are unchanged

#### R19: `--json` on every `gig preset` subcommand
Every `gig preset` subcommand SHALL accept `--json`: success prints a schema-1 envelope (`ls`: array;
`show`, `put`, `set`, `unset`, `cp`, `mv`: the stored preset in the `show` shape; `use`: `{preset:
<name>|""}`; `rm`: `{name, removed: true}`) with no `sources`; failure prints the error envelope.
Without `--json` a write prints one confirmation line on stdout. Warnings go to stderr and `warnings`.

- **GIVEN** `gig preset rm claude --json`
- **THEN** exit 1, stdout is the error envelope with code `operational`

### CLI: Help and docs

#### R20: Help, skill page, README
The root `Long` text SHALL stop saying presets are not implemented (still: no start/run, hooks, model
discovery). `gig preset` and every subcommand carry toolkit-standard help (summary first, examples after
flags, exit codes in `Long`); `gig who` documents `--preset` and the lookup order. `docs/site/skill.md`
describes presets, the lookup order, `config.yaml`, `gig.yaml`, `--preset` and every `gig preset`
command, and describes no command that does not exist; `src/cmd/gig/skill.md` is synced
(`just sync-skill`). `README.md` Status/Commands match. The help-dump test lists `preset`.

- **GIVEN** `gig help-dump`
- **THEN** the tree lists `who`, `clis`, `preset`, `update`, `skill`
- **GIVEN** `TestSkill_MatchesCanonical`
- **THEN** it passes

### Non-Goals

- Context hooks and the `hook` layer — G4.
- Role registration; preset role keys accept shipped roles only until G4.
- `--preset` on `start`/`run` — G3 (those commands do not exist).
- Writing a repo's `gig.yaml`.
- Preserving comments in user preset files across writes.

### Design Decisions

#### Shipped preset names are reserved in every source
**Decision**: A user file or repo `gig.yaml` entry named after a shipped preset is ignored with a warning; `claude`, `codex`, `claude-codex` and `claude-kimi` always mean the shipped presets.
**Why**: One meaning per shipped name across every directory and UI; the plan already forbids user writes with shipped names.
**Rejected**: Letting a repo shadow a shipped name — `claude` would mean different things in different repos.
*Introduced by*: 261201-s9gn-presets-extends-preset-commands

#### User-level references accept only user or shipped presets
**Decision**: `gig preset use` and write-time `extends` validation refuse a preset that only a repo's `gig.yaml` defines.
**Why**: The machine default and user presets apply in every directory; a repo preset exists only inside that repo.
**Rejected**: Validating against whatever is visible from the current directory — the reference would dangle everywhere else.
*Introduced by*: 261201-s9gn-presets-extends-preset-commands

#### `mv` repoints, `rm` refuses while extended
**Decision**: `mv` rewrites `config.yaml` and user presets' `extends`; `rm` clears a matching `config.yaml` with a warning and refuses while any user preset extends the target.
**Why**: gig owns those files, so a rename should not leave dangling references; deleting a parent would silently break its children.
**Rejected**: Refusing while referenced (forces callers into multi-step dances) or ignoring references (dangling names fall through silently).
*Introduced by*: 261201-s9gn-presets-extends-preset-commands

#### Repo discovery walks the filesystem for `.git`
**Decision**: The git top level is the first ancestor with a `.git` entry; no `git` subprocess.
**Why**: Constitution III — the resolve path must be fast and must not depend on a tool being installed.
**Rejected**: `git rev-parse --show-toplevel` — a subprocess on every lookup.
*Introduced by*: 261201-s9gn-presets-extends-preset-commands

## Tasks

Commit discipline (Constitution IX, plan Rule 5): the apply worker makes local git commits (no push).
Phase 1's failing tests are committed alone with a message starting `test:` BEFORE any implementation
file changes; implementation follows in later commits (`feat:` / `docs:`). The test commit must compile
far enough that `go vet ./...` may fail only on missing symbols in test files of the packages being
built — prefer binary-level tests in `src/cmd/gig/` (which compile regardless) and keep new-package unit
tests to the implementation commits, or write them against the planned API knowing they fail to build.

### Phase 1: Failing tests (committed first, `test:`)

- [x] T001 Add test helpers to `src/cmd/gig/main_test.go`: `writePreset(t, home, name, body)`, `writeConfig(t, home, body)`, `gitRepo(t) string` (temp dir with `.git/`), `writeFile(t, path, body)`; update `TestHelpDump_Envelope` to expect `preset` <!-- R20 -->
- [x] T002 Write `src/cmd/gig/preset_resolve_test.go` (or extend `who_test.go`): four shipped presets × four roles per intake § 2 table; `claude-codex` review/session; lookup order `--preset` > config > repo > claude with `sources` order `flag, config, repo, preset, cli`; config/repo layers always present; undefined name in config/gig.yaml warns and falls through; undefined `--preset` exits 1 (+ error envelope with `--json`); invalid `--preset` name exits 2; `--preset --json` value handling; human `preset` row labels; pinned worker model does not flow to review; extends child-wins and 5-chain works; hand-written cycle and 6-chain warn on read; repo gig.yaml defines+selects, unknown key warns, user beats repo, discovery stops at git top level, outside-repo only cwd; shipped names reserved in repo and user files; `config.yaml` unknown key warns. Replace G1's test asserting `--preset` is an unknown flag <!-- R2 R3 R4 R5 R6 R7 R8 R9 R10 -->
- [x] T003 Write `src/cmd/gig/preset_test.go`: `ls` (`--json` default marker, sources, paths, human columns), `show` (raw shape, unknown → 1), `use`/`use --clear` (file contents, repo-only refused, both/neither → 2), `put` (create, replace, each R18 failure leaves bytes unchanged with the right exit code, empty/malformed/unknown-key stdin → 2), `set`/`unset` (create when missing, each path kind, bad path → 2, shipped → 1, empty role removed), `cp` (shipped into editable, target exists → 1), `mv` (repoints config + extends, shipped → 1), `rm` (shipped → 1, extended → 1 naming child, clears default with warning), `--json` envelopes for success and failure on writes <!-- R11 R12 R13 R14 R15 R16 R17 R18 R19 -->
- [x] T004 Run `cd src && go test ./...` to confirm the new tests fail (and only for missing behavior), then `git commit` the test files alone with message `test: G2 preset contract tests (failing)` <!-- R18 -->

### Phase 2: Core implementation

- [x] T005 Create `src/internal/presets/` : `preset.go` (types `Preset{Description, Extends, Roles map[string]RolePick}`, `RolePick{CLI, Model, Effort}`, source constants `shipped|user|repo`, YAML/JSON tags, strict decode rejecting unknown keys), `shipped/{claude,codex,claude-codex,claude-kimi}.yaml` with `//go:embed` <!-- R1 R2 -->
- [x] T006 `src/internal/presets/load.go`: `Load(root, cwd)` returning a `Set` with user presets (`presets/*.yaml`), repo file discovery (`gig.yaml` walk to `.git` top level, `preset`/`presets`, unknown-key warnings), shipped; precedence user > repo > shipped; reserved shipped names; fail-open warnings; `Lookup(name)` (flattened, usable), `Raw(name)`, `List()`; config default and repo default exposed for resolver <!-- R1 R3 R6 -->
- [x] T007 `src/internal/presets/flatten.go`: per-field child-over-parent flatten, chain ≤ 5, cycle and missing-parent detection, unusable presets dropped from lookup with a warning <!-- R4 -->
- [x] T008 Machine config: `config.yaml` read (single `preset` key, others warn) and atomic write/remove — in `src/internal/config/` (e.g. `machine.go`) with a shared `AtomicWrite(path, data)` helper reused by preset writes <!-- R5 R13 R18 -->
- [x] T009 Resolver: change `src/internal/resolve/resolve.go` to take the preset `Set`/selection input; implement step 2 (flag > config > repo > `claude`, skip-with-warning, undefined `--preset` exit 1 via a plain error, invalid name usage), step 3 via flattened preset, keep steps 4–6; emit sources `flag, config, repo, preset, cli`; `Decision` records the preset origin for rendering; delete the hard-coded `builtin` map <!-- R7 R8 R9 -->
- [x] T010 `src/internal/presets/validate.go` + `write.go`: write validation per R18 (using `clis.Set` and `roles.IsShipped`), dependents check, exit-code classification (`envelope.Usage` for malformed input, plain errors otherwise), atomic writes with stable key order; operations `Put`, `SetField`, `UnsetField`, `Copy`, `Move` (repoint config + extends), `Remove` (refuse while extended, clear default with warning), `Use`, `ClearUse` <!-- R13 R14 R15 R16 R17 R18 -->

### Phase 3: Commands and integration

- [x] T011 `src/cmd/gig/who.go`: add `--preset`; load presets from config root + cwd; pass to resolver; merge preset-load warnings. `src/cmd/gig/main.go`: add `--preset` to `valueFlags`, register `presetCmd()`, update root `Long` <!-- R9 R20 -->
- [x] T012 `src/internal/render/render.go`: `preset` row source label (`--preset`/`config`/`repo <path>`/`built-in`); `PresetList` (NAME SOURCE DEFAULT DESCRIPTION) and `PresetShow` renderers <!-- R10 R11 R12 -->
- [x] T013 `src/cmd/gig/preset.go`: `gig preset` with `ls`, `show`, `use` (`--clear`), `put`, `set`, `unset`, `cp`, `mv`, `rm`; `--json` on each; argument-count usage errors via `usageArgs`; one-line confirmations; toolkit-standard help with examples and exit codes <!-- R11 R12 R13 R14 R15 R16 R17 R19 R20 -->
- [x] T014 Run `cd src && go test ./... && go vet ./...` until green; `git commit` implementation with a `feat:` message (more commits are fine; never fold tests into them) <!-- R1 R2 R3 R4 R5 R6 R7 R8 R9 R10 R11 R12 R13 R14 R15 R16 R17 R18 R19 -->

### Phase 4: Docs

- [x] T015 Update `docs/site/skill.md` (presets, lookup order, config.yaml, gig.yaml, `--preset`, every `gig preset` command, new envelope layers; remove "no presets yet" / "`--preset` does not exist"), run `just sync-skill`; update `README.md` Status/Commands; run tests again; commit with a `docs:` message <!-- R20 -->

## Execution Order

- T001–T004 strictly before any Phase 2 file is touched (the `test:` commit must precede implementation).
- T005 → T006/T007 → T008 → T009/T010 → T011–T013 → T014 → T015.

## Acceptance

### Functional Completeness

- [x] A-001 R1: Preset files decode strictly (description/extends/roles only); bad user files and repo entries are skipped with a warning naming their location
- [x] A-002 R2: Four shipped presets are embedded with the contents of intake § 2; the hard-coded builtin map is gone
- [x] A-003 R3: User > repo > shipped precedence holds; shipped names are reserved everywhere with the specified warning
- [x] A-004 R4: Flattening is per-field child-over-parent; 5-chain works; cycle, missing parent and 6-chain make a preset unusable with a warning on read
- [x] A-005 R5: `config.yaml` `preset` is read; other keys warn
- [x] A-006 R6: `gig.yaml` discovery stops at the `.git` top level without running git; outside a repo only cwd; unknown top-level keys warn; gig never writes it
- [x] A-007 R7: Preset selection order and fall-through warnings as specified; undefined `--preset` exits 1, invalid name exits 2
- [x] A-008 R8: Steps 4–6 read the flattened selected preset; preset model/effort come from `roles.R` only
- [x] A-009 R9: `sources` order is `flag, config, repo, preset, cli` with the specified `set` contents; `--preset` is in `valueFlags`
- [x] A-010 R10: Human `preset` row labels are `--preset` / `config` / `repo <path>` / `built-in`
- [x] A-011 R11: `preset ls` lists effective presets with source, path, default; human columns NAME SOURCE DEFAULT DESCRIPTION
- [x] A-012 R12: `preset show` returns the raw preset with source/path/default
- [x] A-013 R13: `use` writes `config.yaml`; repo-only refused; `--clear` removes the file; bad argument combinations exit 2
- [x] A-014 R14: `put` creates/replaces from stdin JSON; empty/malformed/unknown-key stdin exits 2
- [x] A-015 R15: `set`/`unset` edit one field, create when missing, drop empty roles, refuse shipped names and bad paths
- [x] A-016 R16: `cp` copies raw definitions into a new user preset
- [x] A-017 R17: `mv` repoints config and extends; `rm` refuses shipped and extended presets and clears a matching default with a warning
- [x] A-018 R18: Every validation rule refuses with the specified exit code and leaves files byte-identical; writes are temp-file + rename
- [x] A-019 R19: Every `gig preset` subcommand accepts `--json` with the specified result shapes and error envelope
- [x] A-020 R20: Root/who/preset help updated; skill.md (synced) and README describe exactly what exists; help-dump lists `preset`

### Scenario Coverage

- [x] A-021 R2: A binary test covers every cell of the intake § 2 four-preset × four-role table
- [x] A-022 R7: A binary test walks the lookup order, asserting `sources` at each step
- [x] A-023 R8: A binary test proves a pinned worker model does not flow to review
- [x] A-024 R18: A binary test feeds each invalid preset to `put` and compares file bytes before/after

### Edge Cases & Error Handling

- [x] A-025 R6: `gig.yaml` above the git top level is ignored; outside a git repo only cwd is checked
- [x] A-026 R9: `gig who --preset --json` treats `--json` as the flag value and prints no envelope
- [x] A-027 R13: `use --clear` succeeds when `config.yaml` is absent
- [x] A-028 R17: `mv` to an existing or shipped name and `rm` of a non-existent preset exit 1 and change nothing

### Code Quality

- [x] A-029 Pattern consistency: New packages and commands follow G1's structure (thin cobra constructors, logic in `internal/`, embedded `shipped/`, fail-open loading like `clis.Load`)
- [x] A-030 No unnecessary duplication: `roles.ValidName`, `envelope`, `render` helpers, `config.Root`, `usageArgs`, `printWarnings`, `writeEnvelope` are reused; one atomic-write helper serves all writes
- [x] A-031: No god functions (>50 lines without reason); named constants for messages, limits (chain 5, model 128) and file names
- [x] A-032: Tests first — the `test:` commit precedes every implementation commit and contains no implementation files; every Brief behavior has a binary test running with temp `$HOME` and cwd
- [x] A-033: No test reads or writes the real `~/.config/gig/`

### Security

- [x] A-034 R18: Writes go only under `$HOME/.config/gig/` via preset names that pass the name rule (no path traversal through `<name>`)

## Notes

- Check items as you review: `- [x]`
- All acceptance items must pass before `/fab-continue` (hydrate)
- If an item is not applicable, mark checked and prefix with **N/A**: `- [x] A-NNN **N/A**: {reason}`

## Deletion Candidates

- `src/internal/presets/write.go:28` `Written.Warnings` — never assigned anywhere; the `w.Warnings...` append in `src/cmd/gig/preset.go:199` is a dead branch
- `src/internal/presets/load.go:41` `Set.root` — assigned in `Load`, never read
- `src/internal/presets/flatten.go:16` `Flat.Description` — set at `flatten.go:100`, never read by the resolver or any renderer
- `src/internal/config/machine.go:80` `ClearMachine`'s `bool` result — both callers (`write.go:255`, `write.go:295`) discard it
- `src/internal/presets/preset.go:230` and `src/internal/config/machine.go:88` `oneLine` — copies of `src/internal/clis/raw.go:72`

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Confident | New package `src/internal/presets` holds preset load/flatten/validate/write; `config.yaml` handling and the atomic-write helper live in `src/internal/config` | Mirrors G1's per-concern packages (`clis`, `config`); keeps commands thin | S:60 R:85 A:75 D:65 |
| 2 | Confident | `use --json` result `{preset: <name>|""}`; `rm --json` result `{name, removed: true}`; other writes return the `show` shape | Intake fixes `--json` on all subcommands but not every result shape; these are minimal and additive | S:50 R:85 A:70 D:60 |
| 3 | Confident | The `test:` commit contains binary-level tests only (plus helper changes); unit tests for new packages arrive with their implementation | Binary tests compile without the new packages, so the failing-test commit stays buildable; Constitution IX is satisfied by the contract tests | S:60 R:80 A:75 D:60 |
| 4 | Confident | An unusable `--preset` (cycle/missing parent/too long) exits 1 the same as an undefined one, with the read warning explaining why | Intake § 6: "Undefined (or unusable per § 4) → exit 1" | S:75 R:85 A:75 D:70 |

4 assumptions (0 certain, 4 confident, 0 tentative).
