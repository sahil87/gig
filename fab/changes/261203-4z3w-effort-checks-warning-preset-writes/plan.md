# Plan: Effort checks agree (`--effort` warning; preset writes and `gig models`)

**Change**: 261203-4z3w-effort-checks-warning-preset-writes
**Intake**: `intake.md`

## Requirements

Source of truth beyond the intake: step U6 of
`/home/sahil/code/sahil87/gig/fab/plans/sahil/26-12-03-gig-quality-of-life.md` (Decisions, Reference
"Effort", Rules 4, 5, 8, 9). The user chose option (a) for preset writes on 2026-12-03.

### Resolver: the `--effort` warning

#### R1: An unlisted `--effort` warns and passes through
When `--effort` is given, the resolved CLI takes an effort (its `start` or `run` contains
`{effort}`), its `can.effort` is non-empty and does not contain the value, `resolve.Resolve` SHALL
succeed, SHALL substitute the value unchanged into `start` and `run`, and SHALL append exactly one
warning: `CLI "<cli>" does not list effort "<value>" (lists: <a, b, c>); passing it through`, the
list comma-space joined in the definition's order. The check SHALL read `can.effort` from the
definition only; the lookup path MUST NOT read the model cache or discover.

- **GIVEN** the shipped definitions and no user config
- **WHEN** `review` is resolved with `--effort ultra`
- **THEN** the decision's effort is `ultra`, `command.start` and `command.run` contain `--effort ultra`
- **AND** the warnings are exactly `CLI "claude" does not list effort "ultra" (lists: low, medium, high, xhigh, max); passing it through`

- **GIVEN** the same
- **WHEN** `review` is resolved with `--effort max`
- **THEN** there is no warning

#### R2: Cases that do not get the new warning
The existing warning `CLI "<cli>" takes no effort; --effort ignored` SHALL keep its text and
behavior, and the two warnings MUST NOT fire together: a CLI with no `{effort}` placeholder gets
only the existing one, whatever its `can.effort` lists. A CLI whose `can.effort` is empty SHALL NOT
get the new warning. An effort that comes from a preset or from the definition's role entry (no
`--effort` flag) SHALL NOT add a warning on the lookup path.

- **GIVEN** the shipped definitions
- **WHEN** `worker` is resolved with `--cli kimi --effort high`
- **THEN** the only warning is `CLI "kimi" takes no effort; --effort ignored` and the effort is empty

- **GIVEN** a user CLI definition whose `can.effort` is `[low]` and whose `start` and `run` have no `{effort}`
- **WHEN** a role is resolved on it with `--effort ultra`
- **THEN** the only warning is the `takes no effort; --effort ignored` one

- **GIVEN** a user preset whose `worker` is `{cli: claude, effort: max}` and a user CLI definition edited afterwards so `can.effort` lacks `max`
- **WHEN** `worker` is resolved with no `--effort`
- **THEN** no effort warning is added

#### R3: The warning reaches every lookup command
`gig who`, `gig start` and `gig run` SHALL carry the warning as a `warning:` line on stderr, and in
the envelope's existing `warnings` array where an envelope is printed. Exit codes are unchanged
(`who` exits 0). `gig start` SHALL print it before the agent starts. No JSON field is added,
renamed or retyped.

- **GIVEN** a fake `claude` on `PATH`
- **WHEN** `gig who review --effort ultra --json` runs
- **THEN** exit 0, stderr has the `warning:` line, `warnings` contains the text, and every field `gig who --json` carried before is present

- **GIVEN** the same
- **WHEN** `gig start review --effort ultra` and `gig run review --effort ultra` run
- **THEN** the fake agent's argv contains `--effort ultra` and gig's stderr has the `warning:` line

### Presets: write validation

#### R4: A write accepts an effort the model cache lists
For each role of the flattened preset that has an effort, a write (`put`, `set`, `unset`, `cp`,
`mv`) SHALL decide in this order: (1) the effective CLI has no definition: accepted; (2) its
`can.effort` is empty: accepted; (3) `can.effort` contains the effort: accepted, whatever the model;
(4) the model cache's row for the role's model on that CLI lists the effort: accepted; (5) otherwise
refused with exit 1 and nothing written. Steps 1 to 3 are today's behavior and MUST NOT change. The
shipped `can.effort` lists MUST NOT be widened and a refusal MUST NOT become a warning.

The check applies to the preset the write names (for `mv`, the renamed preset), as before this
change. The user presets that `mv` repoints are rewritten with only their `extends` changed; their
flattened roles are identical before and after the rename, so their efforts are NOT re-validated
and a rename MUST NOT be refused because of a dependent's effort (the documented `mv` design:
chain checks only for dependents, and "refusing `mv` while referenced" was rejected).

- **GIVEN** a cache entry for `codex` listing `gpt-6.2-sol` with `ultra` and `gpt-6-luna` without it
- **WHEN** `gig preset put mine` is fed `{"roles":{"worker":{"cli":"codex","model":"gpt-6.2-sol","effort":"ultra"}}}`
- **THEN** exit 0 and the preset is stored with `effort: ultra`

- **GIVEN** the same entry
- **WHEN** the model is `gpt-6-luna` and the effort `ultra`
- **THEN** exit 1 and no file is written

- **GIVEN** no cache entry
- **WHEN** `{"roles":{"worker":{"cli":"codex","effort":"ultra"}}}` is put
- **THEN** exit 1, as before this change

- **GIVEN** the entry, and a user preset pinning `worker` to `codex` and `gpt-6.2-sol`
- **WHEN** `gig preset set mine worker.effort ultra` runs
- **THEN** exit 0

- **GIVEN** a user preset `base`, a user preset `kid` that extends `base` and stores a cache-only effort (`codex`, `gpt-6.2-sol`, `ultra`), and the cache entry since removed
- **WHEN** `gig preset mv base trunk` runs
- **THEN** exit 0, `kid` now extends `trunk` and still stores `effort: ultra`
- **AND** `gig preset set kid description x` exits 1 with the ordinary refusal (the known cost applies to writes that name `kid`)

#### R5: The role's model for the cache check
The model SHALL be the flattened preset's `roles.<role>.model`; when that is empty, the model of
the effective CLI definition's entry for the role, falling back to the parent role's entry (the
rule `roleEntry` in `src/internal/resolve/resolve.go` applies). With no model, step 4 cannot match.
The rule MUST exist once in the code and be used by both the resolver and the write check.

- **GIVEN** the entry also lists `gpt-6-astra` with `ultra` (Codex's shipped `worker` model)
- **WHEN** `{"roles":{"worker":{"cli":"codex","effort":"ultra"}}}` is put with no model
- **THEN** exit 0

- **GIVEN** the entry lists `gpt-5.6-sol` with `ultra` (Codex's shipped `review` model)
- **WHEN** `{"roles":{"worker":{"cli":"codex"},"review":{"effort":"ultra"}}}` is put
- **THEN** exit 0: `review` follows the worker's CLI and uses the definition's `review` model

- **GIVEN** a user preset `base` that pins `worker` to `codex` and `gpt-6-luna`
- **WHEN** `{"extends":"base","roles":{"worker":{"effort":"ultra"}}}` is put
- **THEN** exit 1: the inherited model lacks `ultra`

#### R6: The cache is read only, and its absence is not an error
The write check SHALL read the cache with the semantics of `models.Known`
(`src/internal/models/cache.go`): the CLI's entry of any age, used only when it was written for the
definition's current `discover` spec. A write MUST NOT run discovery, start the agent CLI, touch
the network, or create or change any file under the state directory. No state directory, no entry,
an unreadable or corrupt entry, another schema, another spec, or a model the entry lacks SHALL each
leave step 4 unmatched with no error of its own and no added warning.

- **GIVEN** an entry whose `fetched_at` is 48 hours old listing `gpt-6.2-sol` with `ultra`, and a fake `codex` that records its runs
- **WHEN** the `gpt-6.2-sol` + `ultra` preset is put
- **THEN** exit 0, the fake `codex` was not run, and the entry's bytes are unchanged

- **GIVEN** a corrupt entry, or an entry written for another `discover` spec, or `$HOME` state unusable
- **WHEN** the same preset is put
- **THEN** exit 1 with the ordinary refusal, no other error text, no file created under the state directory

#### R7: The refusal says what is offered and what to do
A refusal SHALL begin with today's text, `roles.<role>.effort: CLI "<cli>" does not offer effort
"<effort>" (offers: <list>)`, where `<list>` is `can.effort` followed by the role's model's cached
efforts that are not already in it. When the CLI's definition has a discovery (a `discover` reader
or argv), the message SHALL end with `; gig models <cli> lists each model's efforts`. A CLI with no
discovery keeps today's message exactly.

- **GIVEN** no cache entry
- **WHEN** `codex` + `bogus` is put
- **THEN** stderr carries `roles.worker.effort: CLI "codex" does not offer effort "bogus" (offers: low, medium, high, xhigh); gig models codex lists each model's efforts`

- **GIVEN** the entry lists `gpt-6-luna` with `low, medium, high, xhigh, max`
- **WHEN** `gpt-6-luna` + `ultra` is put
- **THEN** the message's list is `low, medium, high, xhigh, max`

- **GIVEN** a user CLI with `can.effort: [low]`, an `{effort}` placeholder and no `discover` key
- **WHEN** a preset gives it `ultra`
- **THEN** the message is `… does not offer effort "ultra" (offers: low)` with nothing after it

### Docs and help

#### R8: Help, skill page and README describe the new behavior
The `who`, `start` and `run` help SHALL say that `--effort` passes through and that it warns only
when the CLI lists effort levels and the value is not among them; a CLI that lists none passes any
value silently. Every surface that describes the warning (lookup help, the `--effort` flag
description, the skill page, the README) SHALL carry that condition. The flag description SHALL
keep the `(not saved)` wording its sibling flags have. `writeRules` in `src/cmd/gig/preset.go` SHALL say that an effort must be
one the role's CLI offers, or one the cached model list (`gig models`) has for the role's model.
`docs/site/skill.md` SHALL say both and MUST stay at or under 150 lines; `src/cmd/gig/skill.md`
SHALL be refreshed with `just sync-skill`. `README.md` SHALL mention both in its existing sections.
No command or flag is added, so the help-dump tree is unchanged.

- **GIVEN** the built binary
- **WHEN** `gig who -h`, `gig preset put -h`, `gig skill` and the README are read
- **THEN** each carries its sentence, `gig skill` equals `docs/site/skill.md` byte for byte, and the page is at most 150 lines

### Process

#### R9: Tests first, through the binary
Every behavior above SHALL have a test that fails before the code. The test files SHALL be
committed alone, first, with a subject starting `test:` (Constitution IX, plan Rule 4). Command
tests SHALL run the built binary with a temporary `$HOME` and fake agent CLIs on a temporary `PATH`
and MUST NOT read or write the real `~/.config/gig/` or `~/.local/state/gig/` (Rule 5).

- **GIVEN** the branch history after apply
- **WHEN** `git log` is read
- **THEN** a `test:` commit containing only test files precedes the implementation commit

### Non-Goals

- Aliases (`gig fast` meaning `gig run quick`) — raised by the user, needs its own step and a plan amendment
- Widening shipped `can.effort` lists (option b) or warning instead of refusing on a write (option c)
- Checking `--effort` against the model cache on the lookup path — Constitution III keeps the cache out of resolving
- Any change in hexokit or fab-kit

### Design Decisions

#### Preset writes accept an effort the model cache lists
**Decision**: A write accepts an effort missing from `can.effort` when the cached model list has it for the role's model on that CLI; the cache is read with `models.Known` semantics and never refreshed.
**Why**: `gig models` and `gig preset set` then agree per model (`gpt-6.2-sol` takes `ultra`, `gpt-6-luna` does not), and hexokit's settings page, which offers a pinned model's efforts from `gig models`, stops offering values gig refuses.
**Rejected**: Widening the shipped `can.effort` is wrong per model and reaches consumers through `can.effort`. Warning instead of refusing saves typos. Both were put to the user, who chose this one.
*Introduced by*: 261203-4z3w-effort-checks-warning-preset-writes

#### A write's acceptance may depend on droppable state
**Decision**: The cached model list only widens what a write accepts; with the entry gone, the write falls back to `can.effort` and is refused until `gig models <cli>` has run again, and the refusal names that command.
**Why**: The cache is the only per-model source that needs no discovery at write time, and a write must never discover.
**Rejected**: Discovering during a write breaks "a write never runs discovery" and makes writes slow and network-dependent. Storing accepted efforts in the preset or config duplicates the cache.
*Introduced by*: 261203-4z3w-effort-checks-warning-preset-writes

#### One-launch efforts warn, stored efforts are refused
**Decision**: `--effort` is never refused: an unlisted value warns and passes through. A preset write refuses an effort listed nowhere.
**Why**: A launch must not be stopped by a list that may be out of date (Constitution III); a stored value is used on every later launch, so a typo is worth stopping.
**Rejected**: Refusing on the lookup path, and reading the model cache there to avoid the warning for a cached effort, both put a droppable or slow source on the resolve path.
*Introduced by*: 261203-4z3w-effort-checks-warning-preset-writes

## Tasks

### Phase 1: Failing tests

- [x] T001 In `src/internal/resolve/resolve_test.go` add unit tests beside `TestResolve_EffortOnEffortlessCLI`: unlisted `--effort` on claude (effort kept, `start`/`run` carry it, the exact warning); `max` on claude (no warning); kimi keeps only the existing warning; a definition with `can.effort` but no `{effort}` placeholder gets only the existing warning; a preset-supplied effort outside `can.effort` adds no warning <!-- R1 R2 -->
- [x] T002 In `src/cmd/gig/who_test.go` and `src/cmd/gig/launch_test.go` add binary tests: `gig who review --effort ultra` (exit 0, stderr `warning:` line, human output shows `ultra`), the same with `--json` (`warnings` has the text, `command.start` and `command.run` carry `ultra`, the pre-existing result fields are all present), `--effort max` (no warning), `gig start review --effort ultra` and `gig run review --effort ultra` with `newFake` (the agent's argv has `--effort ultra`, gig's stderr has the warning), and `--cli kimi --effort high` (only the existing warning) <!-- R1 R2 R3 -->
- [x] T003 In `src/cmd/gig/preset_test.go` add binary tests using `modelsEnv` (`newModelsEnv`, `fakeCodex`, `writeEntryFor`, `runs`, `cacheFile`) for every scenario of R4, R5, R6 and R7: accepted from the cache by `put` and by `set`; `gpt-6-luna` refused; no entry refused; the definition's model when none is pinned; `review` following the worker's CLI; a model inherited through `extends`; a 48-hour-old entry used with bytes unchanged; corrupt entry, other-spec entry and unusable state directory falling back; an effort in `can.effort` accepted with and without an entry; the three refusal message shapes; the fake `codex` run count zero and no file created or changed under the state directory across the set (snapshot before and after) <!-- R4 R5 R6 R7 -->
- [x] T004 In `src/internal/presets/write_test.go` add unit tests for the rule with a stub per-model efforts lookup (nil lookup equals today's behavior; lookup consulted only when `can.effort` is non-empty and lacks the effort; model taken from the flattened preset, then the definition's role entry, then its parent's), and in `src/internal/models/` a unit test for the new per-model read-only function (entry present, stale, corrupt, other spec, no `discover` key, no usable state dir, unknown model) <!-- R4 R5 R6 -->
- [x] T005 In `src/cmd/gig/main_test.go` add help and doc tests in the style of `TestLookupHelp_DescribesShortFlags` and `TestSkillPage_…`: `who`, `start` and `run` help mention the unlisted-effort warning; `preset put` help mentions the cached model list; the skill page and README mention both <!-- R8 -->
- [x] T006 Run `cd src && go test ./...`, confirm the new tests fail for the expected reasons and that no previously passing test fails, then commit the test files alone with a subject starting `test:` <!-- R9 -->

### Phase 2: Implementation

- [x] T007 In `src/internal/resolve/resolve.go` add the warning beside the existing no-effort warning (only when `flags.Effort != ""`, the CLI has the `{effort}` placeholder, and `can.effort` is non-empty and lacks the value); keep `Resolve` readable by extracting the effort checks into one small helper if the function grows <!-- R1 R2 R3 -->
- [x] T008 Share the "definition's entry for a role, else its parent's" rule: move `roleEntry` out of `src/internal/resolve/resolve.go` to one exported home both `internal/resolve` and `internal/presets` can import without a cycle (for example a method on `clis.Definition` if `internal/clis` may import `internal/roles`), and make the resolver use it <!-- R5 -->
- [x] T009 In `src/internal/models/` add one exported read-only function that returns the efforts the known rows (`Known`) list for a model id of a definition, and update the package comment in `models.go` to name preset writes as a reader of the cache beside completion; export or reuse one predicate for "this definition has a discovery" instead of copying `hasDiscovery`'s condition <!-- R6 R7 -->
- [x] T010 In `src/internal/presets/` give `Editor` an injected per-model efforts lookup (nil means `can.effort` only) and extend `checkEffort` / `checkEffortFor` / `effortOffered` in `validate.go` to the five-step rule of R4 with the model of R5 and the message of R7; wire the lookup in `loadEditor` (`src/cmd/gig/preset.go`) <!-- R4 R5 R6 R7 -->

### Phase 3: Docs and help

- [x] T011 Update help text: the role/flag paragraph shared by `who`, `start` and `run` (`src/cmd/gig/lookup.go` and the commands' `Long`) and `writeRules` in `src/cmd/gig/preset.go` <!-- R8 -->
- [x] T012 Update `docs/site/skill.md` (the sentences at lines 46-48 and 63-64; no added line, the page stays at or under 150), run `just sync-skill`, and update the "Validated writes" bullet and the one-launch overrides sentence in `README.md` <!-- R8 -->

### Phase 4: Verify and commit

- [x] T013 Run `gofmt -l src`, `cd src && go vet ./...` and `cd src && go test ./...`; all clean and green; commit the implementation and docs (not `fab/`) in one or more commits after the `test:` commit <!-- R9 -->

### Phase 5: Rework after review cycle 1

- [x] T014 Tests first, committed alone with a subject starting `test:`: (a) in `src/cmd/gig/preset_test.go` exercise the default cache location with `XDG_STATE_HOME` unset (the entry written under the temporary `$HOME/.local/state/gig/models/`): a matching model accepts `ultra`, and a valid entry that lacks the role's model refuses it, with the entry's bytes unchanged in both; (b) the R4 rename scenario (`mv` of a parent whose child stores a cache-only effort with the entry removed exits 0, the child is repointed and keeps its effort, and a write naming the child is refused); (c) a binary test that a user CLI with an `{effort}` placeholder and no `can.effort` passes `--effort ultra` with no warning, and help/doc tests in `src/cmd/gig/main_test.go` that the lookup help, the `--effort` flag description, the skill page and the README state the "lists effort levels" condition; (d) remove the exact result-field count in `src/cmd/gig/who_test.go` (about lines 478-480), keeping the field-presence assertions, so a future optional schema-1 field does not fail it; (e) share one directory snapshot helper between `src/cmd/gig/preset_test.go` and `src/cmd/gig/complete_test.go` (keep the richer one: missing root, mode, modification time and content), removing the second walker <!-- R4 R6 R8 R9 -->
- [x] T015 Make the wording precise on every surface per R8: `lookupRoleHelp` and the `--effort` flag description in `src/cmd/gig/lookup.go` (keep `(not saved)`), `README.md`, and `docs/site/skill.md` (no added line; run `just sync-skill`) <!-- R8 -->
- [x] T016 Name the message formats instead of inline literals, keeping every diagnostic byte-identical: the unlisted-effort warning (and its sibling no-effort warning) in `src/internal/resolve/resolve.go`, and the effort refusal and its `gig models` hint in `src/internal/presets/validate.go`, in the style of `hintCopy` in `src/internal/presets/write.go` <!-- R1 R7 -->
- [x] T017 Run `gofmt -l src`, `cd src && go vet ./...` and `cd src && go test ./...`; all clean and green; commit the implementation and docs (not `fab/`) after the T014 `test:` commit <!-- R9 -->

## Execution Order

- T001 to T005 are written before any implementation; T006 commits them alone
- T008 and T009 block T010
- T012 follows T011 so the skill page and help agree
- T014 is committed before T015 and T016 are written

## Acceptance

### Functional Completeness

- [x] A-001 R1: `gig who review --effort ultra` exits 0, passes `ultra` in `start` and `run`, and warns with the exact text; `--effort max` does not warn
- [x] A-002 R3: `who`, `start` and `run` carry the warning on stderr, and `who --json` in `warnings`; `start` prints it before the agent starts
- [x] A-003 R4: A preset write accepts an effort outside `can.effort` when the cached model list has it for the role's model, through both `put` and `set`
- [x] A-004 R5: The role's model is the flattened preset's, else the definition's entry for the role, else its parent's, and that rule exists once in the code
- [x] A-005 R7: The refusal starts with today's text, lists `can.effort` plus the model's cached efforts, and ends with the `gig models <cli>` hint only for a CLI with a discovery
- [x] A-006 R8: Help for `who`, `start`, `run` and the preset write commands, the skill page and the README describe the behavior; `gig skill` equals `docs/site/skill.md`

- [x] A-023 R4: `gig preset mv` of a parent succeeds when a dependent stores a cache-only effort and the entry is gone; the dependent is repointed unchanged, and a binary test pins it

### Behavioral Correctness

- [x] A-007 R2: The existing `takes no effort; --effort ignored` warning is unchanged and never appears together with the new one
- [x] A-008 R4: With no cache entry every pre-existing preset write test passes unchanged: an effort in `can.effort` is accepted, `codex` + `ultra` and `codex` + `max` are refused, a CLI listing no efforts accepts any
- [x] A-009 R3: No JSON field is added, renamed or retyped; a test asserts the pre-existing `gig who --json` fields are still present

### Scenario Coverage

- [x] A-010 R1: Unit tests in `src/internal/resolve` and binary tests in `src/cmd/gig` cover the R1 and R2 scenarios
- [x] A-011 R4: Binary tests cover every scenario of R4, R5, R6 and R7 with a cache entry the test writes under a temporary `$HOME`
- [x] A-012 R9: A `test:` commit containing only test files precedes the implementation commit in the branch history

### Edge Cases & Error Handling

- [x] A-013 R6: A stale entry is used and left byte-identical; a corrupt entry, an entry for another spec and an unusable state directory fall back to `can.effort` with no error of their own and no added warning
- [x] A-014 R6: No preset write runs the fake `codex` or creates or changes a file under the state directory
- [x] A-015 R2: A preset- or definition-supplied effort adds no lookup warning; a CLI with empty `can.effort` gets no new warning
- [x] A-016 R5: An inherited model that lacks the effort is refused; with no model at all the cache cannot match

### Code Quality

- [x] A-017 Pattern consistency: New code follows the naming, error and warning style of the surrounding packages; commands stay thin and the logic lives in `src/internal/` (Constitution VIII)
- [x] A-018 No unnecessary duplication: `roleEntry`'s rule, the discovery predicate and the cache read each exist once and are reused
- [x] A-019 Readability: No function grows past about 50 lines without reason; `Resolve` and `checkEffort` stay focused
- [x] A-020 No magic strings: Message formats and field names use the existing constants or new named ones
- [x] A-021 Skill budget: `docs/site/skill.md` is at most 150 lines and the embedded copy matches it
- [x] A-022 Test isolation: No test reads or writes the real `~/.config/gig/` or `~/.local/state/gig/`

## Notes

- Check items as you review: `- [x]`
- All acceptance items must pass before `/fab-continue` (hydrate)
- If an item is not applicable, mark checked and prefix with **N/A**: `- [x] A-NNN **N/A**: {reason}`

## Deletion Candidates

- None — this change adds new functionality without making existing code redundant

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | The warning text, pass-through and placement in `resolve.Resolve` | Plan Decisions and Reference "Effort"; intake rows 1 to 3 | S:95 R:85 A:95 D:95 |
| 2 | Certain | Preset writes follow option (a) | The user chose it on 2026-12-03; intake row 15 | S:85 R:65 A:90 D:90 |
| 3 | Confident | The new warning requires the `{effort}` placeholder, so it never joins the "takes no effort" warning | Intake row 4; "passing it through" would be untrue otherwise | S:60 R:90 A:80 D:75 |
| 4 | Confident | The role's model is the flattened preset's, else the definition's role entry, else its parent's | Intake row 12; it is the model a lookup would launch | S:55 R:70 A:65 D:60 |
| 5 | Confident | The cache is read with `models.Known` semantics, any age, silent fallback | Intake row 13; completion already reads it this way | S:65 R:80 A:75 D:70 |
| 6 | Confident | The refusal keeps today's text as its start, widens `offers:` with the model's cached efforts, and appends the `gig models <cli>` hint only when the definition has a discovery | Intake row 14; toolkit principle 4; hexokit's fixture strings stay a prefix of the real message | S:40 R:85 A:60 D:50 |
| 7 | Confident | `Editor` receives the per-model efforts through an injected lookup wired in `loadEditor`; nil means `can.effort` only | Mirrors how `Editor.Roles` is injected; keeps `internal/presets` unit tests free of a state directory | S:55 R:85 A:80 D:70 |
| 8 | Confident | `roleEntry` moves to one exported home instead of being copied into `internal/presets` | code-quality.md anti-pattern "duplicating existing utilities"; `presets` cannot import `resolve` | S:60 R:85 A:80 D:70 |
| 9 | Confident | Help and doc tests are added to `src/cmd/gig/main_test.go` in the style earlier steps used | Precedent in U2 to U5 (`TestLookupHelp_…`, `TestSkillPage_…`, `TestReadme_…`) | S:60 R:90 A:85 D:80 |
| 10 | Confident | Apply updates help, the skill page and README. Hydrate updates the affected memory files in the same change. | T011 and T012 list the apply documentation, and the project context assigns memory to hydrate. | S:85 R:90 A:85 D:80 |
| 11 | Confident | `mv` does not re-validate the efforts of the dependents it repoints; only the renamed preset is checked, as before this change | Review cycle 1 read R4 as covering them. `docs/memory/resolution/presets.md` validates "the resulting preset", checks only chains for dependents, and records "refusing `mv` while referenced" as rejected; a rename does not change a dependent's flattened roles | S:60 R:80 A:80 D:70 |

11 assumptions (2 certain, 9 confident, 0 tentative).
