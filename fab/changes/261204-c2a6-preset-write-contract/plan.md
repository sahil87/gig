# Plan: The preset write contract

**Change**: 261204-c2a6-preset-write-contract
**Intake**: `intake.md`

The specification is the plan doc `/home/sahil/code/sahil87/gig/fab/plans/sahil/26-12-04-gig-settings-contract.md`
(§ "Reference: the contracts" and § "Briefs → C1"). Where this file and that Reference differ, the Reference wins.

## Requirements

### Presets: The preset document

#### R1: `preset show` returns the preset document
`gig preset show <name> --json` SHALL return as `result` today's `presets.View` fields unchanged (`name`, `source`, `path` (omitempty), `default`, `description`, `extends` (omitempty), `roles` — as written, `extends` not resolved) plus `editable`, `applies` and `options`. `editable` SHALL be `true` exactly when `source` is `user`. Human (non-JSON) output of `show` MUST be byte-for-byte unchanged.

- **GIVEN** an empty config root
- **WHEN** `gig preset show claude-codex --json` runs
- **THEN** `result` has today's fields with today's values, `editable: false`, and `applies.<role>` for each shipped role equal to the `cli`, `model`, `effort` of `gig who <role> --preset claude-codex --json`
- **AND** exit 0

- **GIVEN** a user preset `mine`
- **WHEN** `gig preset show mine --json` runs
- **THEN** `editable` is `true`

#### R2: `applies` covers every resolvable known role, from the roster path
`applies` SHALL hold one `{cli, model, effort}` entry per known role (shipped, then registered), computed with `loadedLookup.roster(resolve.Flags{Preset: name})` from the current directory (no hook runs, no other flag applies). A role whose resolution errors SHALL be omitted from `applies` and add a warning naming it (stderr `warning: …` and envelope `warnings`); `show` MUST NOT fail because of it. `show` MUST NOT run a hook, run model discovery, or write any file.

- **GIVEN** a registered role `docs` (via `gig role add` or a `roles.d` file)
- **WHEN** `gig preset show claude --json` runs
- **THEN** `applies.docs` is present

- **GIVEN** a user preset whose `roles.review.cli` names a CLI that later has no definition (file written directly, not through gig)
- **WHEN** `show` runs on it
- **THEN** `applies` has no `review` entry, a warning names `review`, exit 0

- **GIVEN** a recording hook in `hooks.d/` and a CLI definition whose `discover` command records each run
- **WHEN** `gig preset show <name> --json` runs
- **THEN** neither recorder ran and the config root and state dir are unchanged

#### R3: `options.<role>.efforts` is the write rule's list
`options` SHALL hold one `{efforts: [...]}` entry per role in `applies`. `efforts` SHALL be the effective CLI's `can.effort`, followed by the efforts the model cache lists for the role's effective model that are not already in it — produced by the **same function** that builds the `offers:` list of today's effort refusal (`effortRefusal`, `src/internal/presets/validate.go`), exposed once. The effective model is the flattened preset's `roles.<role>.model`, else the CLI definition's role entry model (`def.RoleEntry(role).Model`) — the same choice `checkEffortFor` makes. The cache is read via `models.KnownEfforts` (any age, never refreshed, no discovery). **The condition is the write check's own condition**: when the effective CLI declares no `can.effort`, a write checks no effort for that role (`checkEffortFor` returns early), so `efforts` SHALL be `[]` (never `null`) whatever the model cache lists; when it declares `can.effort`, `efforts` SHALL be exactly the list the refusal would print after `offers:`. The `{effort}` placeholder in the start/run commands is NOT consulted — the document and the refusal MUST always agree. (Settled at rework cycle 2.) <!-- clarified: options.efforts gated on can.effort, matching checkEffortFor; placeholder not consulted -->

- **GIVEN** a role on a CLI with `can.effort: [low, medium, high]`
- **WHEN** `show --json`
- **THEN** `options.<role>.efforts` is `["low","medium","high"]`

- **GIVEN** a cache entry for that CLI's current discover spec listing model M with efforts `[high, max]` and the role's model is M only through `extends` or the CLI definition
- **WHEN** `show --json`
- **THEN** `efforts` is `["low","medium","high","max"]`

- **GIVEN** a CLI that declares no `can.effort` (e.g. extending agy), with a populated model cache listing efforts for the role's model
- **THEN** `efforts` is `[]`

- **GIVEN** a CLI with `can.effort: [low, high]` and no `{effort}` placeholder in its commands
- **WHEN** `show --json` and `set <p> review.effort bogus`
- **THEN** `options.review.efforts` is `["low","high"]` and the refusal prints `(offers: low, high)` — the two lists are equal

#### R4: Every preset write returns the document as stored
`put`, `set`, `unset`, `cp` and `mv` with `--json` SHALL return the same document shape as `show`, describing the preset **as stored by that write**: `applies`/`options` are resolved against the preset set with the written preset laid over it in memory (same overlay path as `--check`, R6). `mv` keeps `default: true` when it repointed the machine default. For `mv`, the post-write state SHALL be the full post-move namespace: the old name removed (revealing any repo definition of it), the new name added, repointed user presets updated; the result's `warnings` SHALL be computed from that state (so a repo preset that extended the old name and is now unusable is warned about, exactly as an immediate `show` would warn). The repo's `gig.yaml` is never written. (Settled at rework cycle 2.) Human confirmation lines of every write MUST be byte-for-byte unchanged.

- **GIVEN** `gig preset set mine worker.cli codex --json`
- **THEN** `result.applies.worker.cli` is `codex`, `result.editable` is `true`, and the human form still prints `saved preset "mine" (<path>)`

#### R5: The document is assembled above `presets` and `resolve`
Because `internal/resolve` imports `internal/presets`, the document SHALL be assembled in the command layer (`src/cmd/gig/`), with `presets` exposing what it needs: an overlay copy of a `Set` (one user entry replaced/added, re-flattened) and the effort-offers function. No second effort rule is written.

- **GIVEN** the code
- **WHEN** reviewed
- **THEN** there is exactly one place that builds the offers list, used by both the refusal and `options`

### Presets: Check without saving

#### R6: `gig preset put <name> --check [--json]`
`put` SHALL accept `--check`. It reads the same stdin, runs the same parsing and validation against the same namespace as `put`, and stops before the file write. On a valid preset: exit 0; `--json` returns the document as it would be stored (`path` is the path it would be written to, `source: user`, `editable: true`); human output is `preset "<name>" is valid; nothing saved\n`. On a refusal: the same exit code, `message` and `field` the real `put` gives. Malformed input: exit 2 as `put`. **Malformed** means anything other than exactly one JSON object in valid UTF-8, surrounded only by JSON whitespace (space, tab, LF, CR — RFC 8259): trailing delimiters (`{}]`), other bytes (form feed, U+00A0) around the object, and invalid UTF-8 anywhere (including inside a string) are all usage errors, for `put` and `put --check` alike, and leave an existing file intact. (Settled at rework cycle 2.) Nothing under the config root or the state directory changes. Only `put` has `--check`; its help documents it.

- **GIVEN** a valid preset on stdin
- **WHEN** `gig preset put mine --check --json`
- **THEN** exit 0, the document, and a recursive snapshot of the config root is identical before and after

- **GIVEN** each refusal `put` makes (shipped name, unknown CLI, unknown role, unknown parent, cycle, effort not offered)
- **WHEN** the same input is given with `--check`
- **THEN** exit code and message match the real `put`

- **GIVEN** an existing user preset `mine`
- **WHEN** `put mine --check` runs with different content
- **THEN** `mine.yaml` is byte-for-byte intact

### Presets: Duplicate with a description

#### R7: `gig preset cp <from> <to> [--description <text>]`
`cp` SHALL accept `--description <text>`. With it, the copy's description is the text; an empty value is a usage error (exit 2, nothing written), matching the empty-value rule `set <name> description ""` applies. Without it, the description is `Copy of <from>`, whether or not the source had one. `extends` and `roles` are copied raw as today; existing refusals and exit codes are unchanged. Help documents the flag and the default.

- **GIVEN** an empty config root
- **WHEN** `gig preset cp claude mine`
- **THEN** `mine.yaml` has `description: Copy of claude` and `extends`/`roles` as the source wrote them

- **WHEN** `gig preset cp claude mine --description "Night shift" --json`
- **THEN** the stored description and `result.description` are `Night shift`

- **WHEN** `gig preset cp claude mine --description ""`
- **THEN** exit 2 and no `mine.yaml`

### Envelope: Errors name the field

#### R8: Refused preset writes carry `error.field`
The error envelope body SHALL gain an optional `field` (omitted when empty). It is present when a preset write (`put`, `put --check`, `set`, `unset`, `cp`, `mv`) is refused because of one field, with values `name`, `description`, `extends`, `roles.<role>`, `roles.<role>.cli`, `roles.<role>.model`, `roles.<role>.effort`. `code`, `message` and the stderr line `gig: <message>` MUST be byte-for-byte unchanged, and exit codes unchanged. The field SHALL be carried on the typed error (`envelope.Error` gains `Field`), not parsed from the message. Errors not about one field (no `$HOME`, unknown preset on `show`, unknown `cp`/`mv` source, `rm` refusals, malformed field path, malformed JSON, file write failures) have no `field` key.

Mapping (see intake § Part 4): `name` — invalid preset name, shipped name ("cannot be changed"), shipped target / existing user target on `cp`/`mv`; `description` — empty value on `set`/`cp --description`; `extends` — invalid parent name, unknown parent, repo-only parent, cycle, chain too long, dependent would become unusable; `roles.<role>` — invalid role name, unknown role; `roles.<role>.cli` — unknown CLI (and empty `set` value); `roles.<role>.model` — multi-line, too long (and empty `set` value); `roles.<role>.effort` — effort not offered (and empty `set` value).

- **GIVEN** `echo '{"roles":{"review":{"cli":"codex","effort":"bogus"}}}' | gig preset put mine --json`
- **THEN** exit 1, stdout `error` is `{code: operational, message: <today's text>, field: "roles.review.effort"}` and stderr is today's line

- **GIVEN** `HOME=` and `gig preset show claude --json`
- **THEN** the error has no `field` key

## Non-Goals

- `gig models --cached` and `builtin` on `preset ls` — that is C2.
- A per-value `from` on `applies` — asked at intake, left out.
- `--check`/`--dry-run` on `set`, `unset`, `cp`, `mv`, `rm`.
- Any change to `gig who`, `start`, `run`, hooks, the lookup order, or the role menu.
- hexokit changes (K1/K2).

### Design Decisions

#### One overlay path for stored and checked presets
**Decision**: `applies`/`options` for a write and for `put --check` are both computed by laying the (stored or draft) user preset over the loaded `presets.Set` in memory and re-flattening, then resolving roles against that copy.
**Why**: The plan requires saved and checked presets to share one code path; an overlay also avoids re-reading disk after a write.
**Rejected**: Re-loading the set from disk after a real write — a second code path that `--check` cannot use.
*Introduced by*: 261204-c2a6-preset-write-contract

#### The document is built in the command layer
**Decision**: A helper in `src/cmd/gig/` builds the preset document from `presets.View` plus the roster outcomes and the exported effort-offers function.
**Why**: `internal/resolve` imports `internal/presets`, so `presets` cannot resolve roles; the command layer already owns `loadedLookup.roster`.
**Rejected**: A new package above both — more surface for a thin assembly step.
*Introduced by*: 261204-c2a6-preset-write-contract

#### The field travels on the typed error
**Decision**: `envelope.Error` gains `Field`; refusals that concern one field are built as `*envelope.Error` (usage or operational code) with `Field` set, and `report` in `main.go` renders it.
**Why**: The validators already know the field; parsing it back out of the message would be brittle and could drift from the text.
**Rejected**: Extracting the field from the `roles.x.y:` message prefix.
*Introduced by*: 261204-c2a6-preset-write-contract

## Tasks

Constitution IX / plan Rule 4: each part's failing tests are written, run (and seen failing), and **committed on their own first** with a message starting `test:`; then the code is written and committed with a `feat:` message. Four `test:` commits, each ahead of the code it covers, in part order 1 → 4. Commits end with the trailer `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`. Tests run the built binary (existing helpers in `src/cmd/gig/*_test.go`: `runEnv`, `opts{home}`, `writeFile`, `readYAML`, `presetPath`, fake CLIs on a temp `PATH`) — never the real `~/.config/gig` or `~/.local/state/gig`. Run `just test` (or `cd src && go test ./...`) before each code commit.

### Phase 1: Part 1 — the preset document

- [x] T001 Write failing binary tests for the document in `src/cmd/gig/preset_test.go` (or a new `src/cmd/gig/preset_doc_test.go`): show on `claude-codex` (today's fields unchanged, `editable:false`, `applies` equals `who <role> --preset claude-codex --json` for each shipped role); registered role in `applies`; user preset `editable:true`; unresolvable role omitted with a warning naming it and exit 0; `options.efforts` = `can.effort`, plus cached model efforts after them (model inherited via `extends`/CLI definition), and `[]` for a no-effort CLI; `show` runs no hook and no discovery and writes nothing (recording hook + recording discover command, config root/state dir snapshot); `put`/`set`/`unset`/`cp`/`mv --json` return the same shape describing the stored preset; human output of `show` and each write byte-for-byte as before. Run them, confirm they fail, commit `test: the preset document on show and every write`. <!-- R1 -->
- [x] T002 In `src/internal/presets/validate.go` extract the offers list from `effortRefusal` into one exported function (e.g. `EffortOffers(def *clis.Definition, modelEfforts []string) []string`, never nil) and have `effortRefusal` use it; export the effective-model choice used by `checkEffortFor` if the document needs it. <!-- R3 -->
- [x] T003 In `src/internal/presets/load.go` (or a new small file) add a way to get an overlaid copy of a `Set`: the same set with one user preset `name` replaced/added (source `user`, path `<root>/presets/<name>.yaml`) and re-flattened, leaving the original untouched; add `Editable` to the view or carry it in the command-layer document. <!-- R4 -->
- [x] T004 Add the document builder in `src/cmd/gig/` (new file, e.g. `preset_doc.go`): a `presetDocument` struct embedding/copying `presets.View` fields in today's order plus `editable`, `applies map[string]appliedPick{cli,model,effort}`, `options map[string]roleOptions{efforts}`; build `applies` by iterating `loadedLookup.roster(resolve.Flags{Preset: name})` over a lookup whose `presets` is the (possibly overlaid) set — errors become omitted roles + a warning; build `options` per applied role with the exported offers function and `models.KnownEfforts`. No hooks run (non-empty preset flag), no discovery. <!-- R2 --> <!-- rework: options.efforts must be [] for a CLI that takes no effort, even when the model cache lists efforts --> <!-- rework cycle 2: gate efforts on can.effort (as checkEffortFor does), not the {effort} placeholder — R3 -->
- [x] T005 Wire the document into `presetShowCmd` and `presetWriteCmd` in `src/cmd/gig/preset.go` (the `--json` path only; human text unchanged), using the overlay of the stored preset for writes; keep `mv`'s `default` behavior. Run tests green; commit `feat: preset show and every write return the preset document`. <!-- R4 --> <!-- rework: JSON warnings after a write/--check must reflect the stored/previewed state (no stale 'unusable' warning for the preset just repaired); keep unrelated-file diagnostics --> <!-- rework cycle 2: mv result/warnings from the full post-move namespace (old name removed, repo definition revealed) — R4 -->

### Phase 2: Part 2 — `put --check`

- [x] T006 Write failing tests: valid preset → exit 0, document as it would be stored, human line `preset "mine" is valid; nothing saved`, config root unchanged (recursive snapshot) and state dir unchanged; each refusal `put` makes (shipped name, unknown CLI, unknown role, unknown parent, cycle, effort not offered) gives the same exit code and message under `--check`; malformed JSON exits 2; `--check` on an existing preset leaves it byte-for-byte intact. Run, confirm failing, commit `test: preset put --check validates without saving`. <!-- R6 -->
- [x] T007 Add a validate-only path in `src/internal/presets/write.go` (e.g. `Editor.Check(name, p) (Written, error)` sharing `put`'s normalize + namespace + `check` steps, returning the view without calling `store`), add the `--check` flag to `presetPutCmd` in `src/cmd/gig/preset.go` with the human line and the document via the same overlay path, and document `--check` in `put`'s Long help. Tests green; commit `feat: preset put --check`. <!-- R6 --> <!-- rework: ParseJSON accepts '{}]' and '{}}' — require end of input after the single object; put and put --check exit 2 and leave an existing file intact --> <!-- rework cycle 2: ParseJSON allows only JSON whitespace around the object and requires valid UTF-8 in the raw bytes — R6 -->

### Phase 3: Part 3 — `cp --description`

- [x] T008 Write failing tests: `cp claude mine` stores `Copy of claude` with raw `extends`/roles; a source with no description gets `Copy of <from>`; `--description "Night shift"` stores it and `--json` shows it; empty `--description` exits 2 and writes nothing; existing refusals (unknown source, existing target, shipped target name, invalid name) unchanged. Change the description assertion in `TestPresetCp_CopiesTheRawDefinition` (`src/cmd/gig/preset_test.go:1121`) to expect `Copy of claude-codex`. Run, confirm failing, commit `test: preset cp --description and the Copy of default`. <!-- R7 -->
- [x] T009 Change `Editor.Copy` in `src/internal/presets/write.go` to take the description (default `Copy of <from>`), add `--description` to `presetCpCmd` (`cmd.Flags().Changed` distinguishes absent from empty; empty → usage error with the same wording rule `SetField` uses), update `cp`'s Long help. Tests green; commit `feat: preset cp --description`. <!-- R7 --> <!-- rework: an explicit empty --description must be a usage error (exit 2, field description) checked before source/target lookups -->

### Phase 4: Part 4 — `field` on refused writes

- [x] T010 Write failing tests: one refusal per `field` value (`name`, `description`, `extends`, `roles.<role>`, `roles.<role>.cli`, `roles.<role>.model`, `roles.<role>.effort`), each asserting the `field`, today's exact `message`, `code` and exit code, and today's stderr line; errors not about one field (no `$HOME`, unknown preset on `show`) have no `field` key; a `--check` refusal carries `field`. Add an `envelope` unit test for `Failure` with and without a field. Run, confirm failing, commit `test: refused preset writes name the field`. <!-- R8 -->
- [x] T011 Add `Field` to `envelope.Error` and the error body (`json:"field,omitempty"`), a constructor for a field-tagged operational/usage error, and have `report` in `src/cmd/gig/main.go` render the field (via `errors.As`); `Classify` keeps exit codes. Tag every refusal site in `src/internal/presets/{validate.go,write.go,field.go}` per R8's mapping without changing any message text. Tests green; commit `feat: refused preset writes carry the field`. <!-- R8 -->

### Phase 5: Docs

- [x] T012 Update `docs/site/skill.md` (net-zero lines — it is at 150; mention the document's `editable`/`applies`/`options`, `put --check`, `cp --description`, `error.field`), run `just sync-skill`, update `README.md` (validated-writes bullet) and confirm help text of `show`/`put`/`cp` describes the new JSON and flags. `just test` green (skill drift guard and 150-line test). Commit `docs: the preset write contract in the skill page and README`. <!-- R1 -->

## Execution Order

- Phases run strictly in order 1 → 5; within each part the `test:` commit lands before any code of that part.
- T002–T003 precede T004; T004 precedes T005. T007 reuses T003–T005's overlay/document path.

## Acceptance

### Functional Completeness

- [x] A-001 R1: `preset show --json` returns today's fields unchanged plus `editable`, `applies`, `options`; human output unchanged
- [x] A-002 R2: `applies` matches `who <role> --preset <name> --json` per role, includes registered roles, omits unresolvable roles with a warning, exit 0
- [x] A-003 R3: `options.<role>.efforts` equals the refusal's `offers:` list from one shared function; `[]` for a no-effort CLI; inherited model used
- [x] A-004 R4: `put`, `set`, `unset`, `cp`, `mv` return the document describing the stored preset; human confirmations unchanged
- [x] A-005 R5: One function builds the offers list; the document is assembled in `src/cmd/gig/`; `presets` exposes an overlaid `Set` copy
- [x] A-006 R6: `put --check` validates exactly like `put` and writes nothing; valid human line matches the Reference
- [x] A-007 R7: `cp --description` stores the text; default description is `Copy of <from>`; empty value exits 2 with nothing written
- [x] A-008 R8: Refused writes carry `error.field` with the Reference's values; message, code, stderr and exit unchanged; no `field` for non-field errors

### Behavioral Correctness

- [x] A-009 R7: `TestPresetCp_CopiesTheRawDefinition` now asserts the `Copy of <from>` description instead of a copied one

### Scenario Coverage

- [x] A-010 R2: A test proves `show` runs no hook, no discovery and writes nothing
- [x] A-011 R6: Tests prove every listed `put` refusal is reproduced by `--check` with the same exit code and message, and the config root is unchanged
- [x] A-012 R8: One test per `field` value, plus a `--check` refusal carrying `field`

### Edge Cases & Error Handling

- [x] A-013 R6: Malformed JSON under `--check` exits 2; `--check` on an existing preset leaves it byte-for-byte intact
- [x] A-014 R8: Errors with no field (no `$HOME`, unknown preset on `show`) have no `field` key in the envelope

- [x] A-022 R6: `put` and `put --check` exit 2 for form feed / U+00A0 around the object and for invalid UTF-8 inside a string, leaving an existing preset intact
- [x] A-023 R4: `mv` JSON warnings equal what an immediate `show` warns about the post-move state (repo preset extending the old name)
- [x] A-024 R3: For any CLI definition, `options.<role>.efforts` and the effort refusal's `offers:` list agree; `[]` exactly when `can.effort` is empty

### Code Quality

- [x] A-015 Pattern consistency: New code follows the naming and structure of `src/cmd/gig/` and `src/internal/presets/` (thin commands, logic in `internal/`, Constitution VIII)
- [x] A-016 No unnecessary duplication: The effort rule, the roster iteration and the write validation are reused, not re-implemented
- [x] A-017 Readability over cleverness: The document builder and overlay are small, named functions
- [x] A-018 No god functions: No new function exceeds ~50 lines without clear reason
- [x] A-019 No magic strings: The `Copy of %s` default, the `--check` human line and field names are named constants or derived from existing constants (`FieldCLI`, etc.)
- [x] A-020 Tests first: The history shows four `test:` commits, each before the code commit of its part (Constitution IX, plan Rule 4)
- [x] A-021 Docs: `docs/site/skill.md` stays ≤150 lines and identical to `src/cmd/gig/skill.md`; README and help text describe the new flags and JSON

## Notes

- Check items as you review: `- [x]`
- All acceptance items must pass before `/fab-continue` (hydrate)
- If an item is not applicable, mark checked and prefix with **N/A**: `- [x] A-NNN **N/A**: {reason}`

## Deletion Candidates

- None. The existing resolver, write validator and human renderers still have callers.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Plan doc Reference is the test specification; this plan restates it | Plan "Reference: the contracts" | S:95 R:80 A:95 D:95 |
| 2 | Certain | Each part gets a `test:` commit before its `feat:` commit, parts in order | Constitution IX, plan Rule 4 | S:95 R:75 A:95 D:95 |
| 3 | Confident | Overlay a `Set` copy for both write and `--check` results | Brief: one code path; see Design Decisions | S:70 R:80 A:75 D:65 |
| 4 | Confident | Document builder lives in `src/cmd/gig/` | Brief allows it; owns `loadedLookup.roster` | S:65 R:85 A:70 D:60 |
| 5 | Confident | `efforts` is `[]` not `null` when empty | Reference: "An empty list means the CLI takes no effort setting" | S:80 R:90 A:80 D:80 |
| 6 | Confident | Empty-value usage errors on `set`/`cp --description` carry `field` | Reference: present whenever a write is refused over one field | S:65 R:85 A:70 D:65 |
| 7 | Tentative | "Dependent would become unusable" → `field: extends` | Caused by this preset's chain but names another preset | S:45 R:85 A:50 D:45 |
| 8 | Confident | `cp --description` absent vs empty distinguished with `Flags().Changed` | Standard cobra idiom; empty must be a usage error | S:80 R:90 A:85 D:85 |
| 9 | Confident | Preset documents include CLI and role-registry loading warnings | Those loaders supply the resolved assignments in the document | S:75 R:90 A:85 D:80 |
| 10 | Confident | Error reporting treats a separate `--description` value as text when Cobra selects `preset cp` | Literal values such as `--json` and `--` follow Cobra's string flag parsing | S:85 R:90 A:90 D:85 |
| 11 | Confident | An empty `set <name> extends ""` value carries `field: extends` | The error identifies the parent field directly | S:80 R:90 A:90 D:85 |
| 12 | Confident | `options.efforts` is gated on `can.effort` (the write check's condition), not the `{effort}` placeholder | Plan Reference: efforts is "the list a write would accept ... built by the same code"; the write check skips effort only when `can.effort` is empty, so this is the only rule under which document and refusal always agree (rework cycle 2) | S:75 R:85 A:80 D:70 |
| 13 | Confident | Malformed JSON = not exactly one object in valid UTF-8 with only RFC 8259 whitespace around it | Reference: malformed input exits 2; a preset write must never save from input it did not fully parse (rework cycle 2) | S:70 R:85 A:85 D:80 |

13 assumptions (2 certain, 10 confident, 1 tentative).
