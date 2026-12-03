# Plan: Names that are nearly right — near-miss roles refused; suggestions for commands and presets

**Change**: 261203-lc1o-near-miss-names-suggestions
**Intake**: `intake.md`

> Step U2 of `/home/sahil/code/sahil87/gig/fab/plans/sahil/26-12-03-gig-quality-of-life.md`. Its
> "Decisions", "Reference: the contracts → Names", "Rules for the operator" and "Briefs → U2" bind
> this plan; where this plan and that file differ, that file wins. Scope is U2 only: no `gig <role>`
> shorthand (U3), no short flags (U4), no completion (U5).

## Requirements

### Names: the near-miss helper

#### R1: Edit distance
A new dependency-free package under `src/internal/` (proposed `src/internal/suggest`) SHALL provide
the Damerau-Levenshtein distance between two strings in its unrestricted form: an insertion, a
deletion, a substitution and a swap of two adjacent characters each cost 1, and edits may overlap (a
swapped pair may be edited again, so `sessni` → `sessin` → `session` is 2). The
optimal-string-alignment restriction, which forbids editing a substring twice and makes that pair 3,
MUST NOT be used. Comparison MUST be case-sensitive and by character (rune), not by byte.
The package MUST NOT import cobra or any other gig package.

- **GIVEN** the strings `quikc` and `quick`
- **WHEN** the distance is computed
- **THEN** it is 1 (one adjacent swap)
- **AND** `sesion`/`session` is 1, `quibs`/`quick` is 2, `workrs`/`worker` is 2, `Session`/`session`
  is 1, and equal strings are 0

- **GIVEN** pairs where a swap and another edit overlap
- **WHEN** the distance is computed
- **THEN** `sessni`/`session`, `completni`/`completion`, `claude-coxd`/`claude-codex` and `ca`/`abc`
  are each 2

#### R2: Nearest near miss
The package SHALL provide a lookup that, given a typed name and an ordered candidate list, returns
the nearest candidate when it is a near miss, and reports "none" otherwise. A near miss is distance
1, or distance 2 when the **typed** name has six or more characters (runes). The smallest distance
wins; among equally near candidates the earliest in the list wins. A candidate equal to the typed
name MUST never be returned. An empty candidate list returns none.

- **GIVEN** the candidates `quick`, `review`, `session`, `worker`
- **WHEN** the typed name is `quibs` (five characters, distance 2 from `quick`)
- **THEN** there is no near miss
- **AND** `workrs` (six characters, distance 2) returns `worker`, and `quikc` returns `quick`

- **GIVEN** the candidates `role`, `run` in that order
- **WHEN** the typed name is one edit from both
- **THEN** `role` is returned (the earliest wins a tie)
- **AND** a candidate at distance 1 that comes later beats an earlier candidate at distance 2

#### R3: One wording
The suggestion clause `; did you mean "<name>"?` SHALL be produced in one place and reused by the
three users (roles, commands, presets), so the wording cannot drift between them.

- **GIVEN** the three error messages of R4, R7 and R8
- **WHEN** each carries a suggestion
- **THEN** each contains exactly `; did you mean "<name>"?`, built by the same function or constant

### Lookup: role names in `who`, `start` and `run`

#### R4: A near-miss role is refused
In `gig who <role>`, `gig start <role>` and `gig run <role>`, a role that is not known (neither
shipped nor registered) and that is a near miss (R2) of a known role SHALL be a usage error:
`unknown role "<typed>"; did you mean "<known>"?`, exit 2, printed as `gig: <message>` on stderr,
with nothing on stdout. With `--json` the existing error envelope
(`{"schema":1,"error":{"code":"usage","message":"…"}}`) is printed on stdout as well. The check MUST
live in the shared lookup path in `src/cmd/gig/lookup.go` (after the context and registry load,
before `resolve.Resolve`), so the three commands cannot differ.

- **GIVEN** an empty config root
- **WHEN** `gig who sesion`, `gig start sesion` or `gig run sesion` runs
- **THEN** it exits 2 with `gig: unknown role "sesion"; did you mean "session"?` on stderr and empty
  stdout
- **AND** with `--json` stdout is the error envelope with `code` `usage` and that message

#### R5: A refused role starts nothing
When R4 refuses a role, gig MUST NOT start a context hook, MUST NOT select a preset, MUST NOT start
an agent, and (`gig run`) MUST NOT read its stdin. The loading warnings (skipped definition, preset,
role and hook files) SHALL still be printed to stderr as `warning: <text>` before the error, because
a skipped `roles.d` file can be why the role is unknown. The check comes before preset selection, so
an undefined `--preset` beside a near-miss role reports the role.

- **GIVEN** a fake agent on `PATH`, a registered recording hook, and a writer left open on gig's stdin
- **WHEN** `gig who sesion`, `gig start sesion` or `gig run sesion` runs, in human or `--json` form
- **THEN** it returns with exit 2, the agent recorded no run and the hook recorded no run

- **GIVEN** a `roles.d` file that the loader skips with a warning
- **WHEN** `gig who sesion` runs
- **THEN** stderr carries the loader's warning and then the `unknown role` error

- **GIVEN** `gig who sesion --preset nope`
- **WHEN** it runs
- **THEN** the error is the `unknown role` usage error (exit 2), not `unknown preset`

#### R6: Candidates, and what does not change
The candidates for R4 are the known roles: the shipped roles in alphabetical order (`orchestrator`, `quick`,
`review`, `session`, `worker`), then the registered roles in alphabetical order. A known role MUST
resolve exactly as before, even when it is one edit from another known role. An unknown role that is
not a near miss MUST keep today's behavior: the warning
`role "<R>" is not registered; resolving it as a worker`, `registered: false`, exit 0. The name rule
(`roleOf`) and argument-count errors still come first. `resolve.Resolve` and the roster
(`gig who --all`, bare `gig`) are not changed.

- **GIVEN** `gig role add reviews --by t`
- **WHEN** `gig who reviews --json` runs
- **THEN** it exits 0 with `registered: true` and no warning

- **GIVEN** `gig role add triage --by t`
- **WHEN** `gig who triag` runs
- **THEN** it exits 2 with `unknown role "triag"; did you mean "triage"?`

- **GIVEN** nothing registered
- **WHEN** `gig who triage` or `gig who quibs` runs
- **THEN** it exits 0 with the not-registered warning and resolves as a worker

### Commands: unknown command

#### R7: An unknown command names the nearest command
`unknownCommandError` in `src/cmd/gig/main.go` SHALL append the suggestion clause when the first
positional token is a near miss (R2) of a root command: `unknown command "wh" for "gig"; did you mean
"who"?`. Both of its callers get it: a stray positional (`runRoot`) and a misspelt command followed
by flags the root does not define (the root's flag-error function). The candidates are the root's
commands as the command tree holds them at run time, sorted by name, excluding hidden ones; no list
is maintained by hand. In this change the candidates are commands only (known roles join them in
U3); keep the candidate list in one function so U3 can extend it. When nothing is near, the message
is exactly today's `unknown command "<name>" for "gig"`. Exit code 2, the `usage` envelope code and
"reported ahead of any flag error" are unchanged. Unknown subcommands of `preset`, `hook` and `role`
are not changed.

- **GIVEN** `gig wh`, `gig wh --json` and `gig wh --cli x`
- **WHEN** each runs
- **THEN** each exits 2 and its message is `unknown command "wh" for "gig"; did you mean "who"?`
  (on stderr, and in the envelope for `--json`)

- **GIVEN** `gig bogus`
- **WHEN** it runs
- **THEN** stderr is exactly `gig: unknown command "bogus" for "gig"` and the exit code is 2

- **GIVEN** `gig sesion` and `gig help-dum`
- **WHEN** each runs
- **THEN** neither message contains `did you mean` (roles are not candidates yet; hidden commands
  never are)
- **AND** `gig hlep` suggests `help`

### Presets: unknown preset

#### R8: An unknown preset names the nearest preset
`presets.Set.UnknownError` in `src/internal/presets/load.go` SHALL insert the suggestion clause
before the `(known: …)` list when the name is a near miss (R2) of a usable preset name:
`unknown preset "claude-codx"; did you mean "claude-codex"? (known: claude, claude-codex,
claude-kimi, codex)`. The candidates are `Set.Names()` in its sorted order. Every caller of
`UnknownError` gets it (`--preset` on `who`, `who --all`, `start` and `run`; `gig preset show`,
`use`, `cp`, `mv`, `rm`; `set` and `unset` create a missing preset and never report one). When nothing is near, the message is byte-for-byte
today's. It stays an operational error, exit 1.

- **GIVEN** an empty config root
- **WHEN** `gig who --preset claude-codx` runs
- **THEN** it exits 1 with
  `gig: unknown preset "claude-codx"; did you mean "claude-codex"? (known: claude, claude-codex, claude-kimi, codex)`
- **AND** `gig preset show claude-codx` and `gig who --all --preset claude-codx` print the same message

- **GIVEN** an empty config root
- **WHEN** `gig who --preset nope` runs
- **THEN** it exits 1 with exactly `gig: unknown preset "nope" (known: claude, claude-codex, claude-kimi, codex)`

### Contract: what stays fixed

#### R9: No JSON or resolution change
No field of any schema-1 envelope SHALL be added, renamed, removed or retyped; schema stays 1. Only
the `message` text of the unknown-command and unknown-preset errors gains a clause, and one new usage
error (R4) exists. `unknown CLI`, `extends unknown preset` and `"x" is not a known role` errors get
no suggestion. Cobra's own suggestion machinery is not used.

- **GIVEN** `gig who review --json` and `gig who foo --json` on an empty config root
- **WHEN** each runs
- **THEN** each prints what it printed before this change (the existing envelope-shape and
  unknown-role tests pass unchanged)

### Help and docs

#### R10: Help text
The `Long` text of `gig who`, `gig start` and `gig run` SHALL say that a role name that is nearly a
known one is refused with a suggestion (exit 2), and that other unknown roles resolve as a worker
with a warning. The help-dump tree's shape MUST NOT change (no command or flag is added).

- **GIVEN** `gig who -h`
- **WHEN** it prints
- **THEN** the text states the near-miss refusal and the worker fallback for other unknown roles

#### R11: Skill page and README
`docs/site/skill.md` SHALL state, under "Roles and how they resolve", that an unknown role nearly a
known one is a usage error with a suggestion while other unknown roles warn and resolve as a
`worker`, and under "Errors and exit codes" that exit 2 covers a near-miss role and that an unknown
command or preset names the nearest one. The page MUST stay at or under 150 lines, MUST NOT mention
`gig <role>` as a way to start an agent, and `src/cmd/gig/skill.md` MUST be refreshed with
`just sync-skill`. `README.md`'s "Roles" bullet SHALL gain the near-miss rule; its release wording
("There is no release yet", "Once there is a release") MUST be left alone.

- **GIVEN** the updated skill page
- **WHEN** `go test ./...` runs
- **THEN** `TestSkill_MatchesCanonical` and `TestSkill_StaysWithinTheLineBudget` pass, and a new test
  finds the near-miss rule on the page

### Process

#### R12: Tests first, through the binary
The failing tests for R1 to R11 SHALL be written before the code and committed separately, first, in
a commit whose message starts `test:` and contains only test files (Constitution IX; operator plan
Rule 4). Command tests MUST run the built binary with `$HOME` at a temporary directory and fake
agents on a temporary `PATH`, and MUST NOT read or write the real `~/.config/gig/` or
`~/.local/state/gig/`. Existing tests that pin today's exact messages where nothing is near MUST keep
passing unchanged; a test whose fixture now contradicts the rules above is changed to the rule, never
the code to the test.

- **GIVEN** the branch history after apply
- **WHEN** `git log` is read
- **THEN** a `test:` commit containing only `*_test.go` files precedes the commit(s) that add the
  helper and change `lookup.go`, `main.go` and `load.go`

### Non-Goals

- `gig <role>` shorthand and role candidates for `unknown command` — U3.
- Suggestions for unknown subcommands of `preset`, `hook` and `role`, for `unknown CLI`, for
  `extends unknown preset`, and for unknown roles in preset writes.
- Any change to how a role resolves, to the lookup order, to the hook contract, or to JSON shapes.
- Any change in fab-kit or hexokit.

### Design Decisions

#### One near-miss helper, three users
**Decision**: Roles, commands and presets all ask one leaf package for the nearest near miss
(Damerau-Levenshtein distance 1, or 2 when the typed name has six or more characters; ties to the
earliest candidate) and for the suggestion wording; each caller only builds its ordered candidate
list.
**Why**: One definition of "near" and one wording keep `gig wh`, `gig who sesion` and
`--preset claude-codx` consistent, and U3 reuses both for `gig <role>`.
**Rejected**: Cobra's built-in suggestions — plain Levenshtein (a swap costs 2), prefix matching, a
threshold that ignores the typed length, and no reach into roles or presets.
*Introduced by*: 261203-lc1o-near-miss-names-suggestions

#### Only a near miss is refused
**Decision**: An unknown role is refused only when it is a near miss of a known role; every other
unknown role still warns and resolves as a worker.
**Why**: A typo that starts the wrong agent is the harm; a tool that names a role before registering
it must still get an agent (Constitution III).
**Rejected**: Refusing every unknown role — breaks not-yet-registered roles. Keeping the fallback and
only adding "did you mean" to the warning — the wrong agent still starts.
*Introduced by*: 261203-lc1o-near-miss-names-suggestions

#### The role check sits in the shared lookup, before hooks
**Decision**: The check runs in the command-layer lookup shared by `who`, `start` and `run`, after
the registry loads and before `resolve.Resolve`; `resolve.Resolve` is untouched.
**Why**: It needs the registry, the three commands must not differ, and a command that is about to
fail should not start a hook process.
**Rejected**: `roleOf` — it runs before the context loads and has no registry. Inside
`resolve.Resolve` — it would change the resolver the roster and the tests of resolution rely on, and
would run after nothing useful.
*Introduced by*: 261203-lc1o-near-miss-names-suggestions

## Tasks

### Phase 1: Failing tests (one `test:` commit, before any code)

- [x] T001 Add `src/internal/suggest/suggest_test.go` (package and names per T009): distance cases of R1 (equal 0; one insertion, deletion, substitution, adjacent swap each 1; `quibs`/`quick` 2; `workrs`/`worker` 2; `Session`/`session` 1; a non-ASCII pair compared by rune); nearest cases of R2 (five-character name at distance 2 is none; six-character name at distance 2 is found; tie goes to the earliest candidate; a later distance-1 candidate beats an earlier distance-2 one; a candidate equal to the typed name is never returned; empty list and far name are none); the clause of R3 is exactly `; did you mean "x"?` <!-- R1 --> <!-- R2 --> <!-- R3 -->
- [x] T002 Add `src/cmd/gig/names_test.go` with role refusal tests through the binary: for each of `who`, `start`, `run` with role `sesion`, exit 2, stdout empty, stderr contains `gig: unknown role "sesion"; did you mean "session"?`; with `--json` the `errorEnvelope` helper returns code `usage` and that message. Use `newFake` from `launch_test.go` (a fake `claude` agent on `PATH`) and `openPipe` for `opts.stdinFile` so `run` would hang if it read stdin; assert `wantNotRun()` <!-- R4 --> <!-- R5 -->
- [x] T003 In `src/cmd/gig/names_test.go`, add: a recording hook (`newHookFixture`) is not run when `who sesion` is refused; a skipped `roles.d` file's warning is on stderr before the `unknown role` error; `who sesion --preset nope` exits 2 with the role error; `who Session` is refused with `session` suggested <!-- R5 -->
- [x] T004 In `src/cmd/gig/names_test.go`, add: `who triage` and `who quibs` (nothing registered) exit 0 with `warning: role "<name>" is not registered; resolving it as a worker` and `registered: false`; `who quikc` is refused with `quick`; `who workrs` is refused with `worker`; after `gig role add reviews --by t`, `who reviews --json` exits 0, `registered: true`, no warnings; after `gig role add triage --by t`, `who triag` is refused with `triage` <!-- R6 -->
- [x] T005 In `src/cmd/gig/names_test.go`, add command tests: `gig wh`, `gig wh --json`, `gig wh --cli x` each exit 2 with the message `unknown command "wh" for "gig"; did you mean "who"?`; `gig bogus` stderr is exactly `gig: unknown command "bogus" for "gig"\n`; `gig sesion` and `gig help-dum` exit 2 with no `did you mean`; `gig hlep` suggests `help` <!-- R7 -->
- [x] T006 In `src/cmd/gig/names_test.go`, add preset tests: `who --preset claude-codx`, `who --all --preset claude-codx` and `preset show claude-codx` each exit 1 with the exact R8 message; `who --preset claude-codx --json` prints the `operational` envelope with it; `who --preset nope` stderr is exactly today's text. In `src/internal/presets/load_test.go`, add a unit case for `UnknownError` with a near name (the existing far-name case stays as is) <!-- R8 -->
- [x] T007 [P] In `src/cmd/gig/main_test.go`, add help and docs tests in the style of `TestWhoHelp_DescribesRoster`, `TestSkillPage_DescribesRoster` and `TestReadme_ListsRoster`: `gig who -h`, `gig start -h` and `gig run -h` mention the near-miss refusal (assert on a stable phrase such as `did you mean`); the skill page mentions it and still has no `gig <role>`; the README "Roles" bullet mentions it <!-- R10 --> <!-- R11 -->
- [x] T008 Run `cd src && go vet ./... ; go test ./...`, confirm the new tests fail (the `suggest` package fails to compile until T009) and that no previously passing test fails, then commit only the test files with a message starting `test:` <!-- R12 -->

### Phase 2: Core Implementation

- [x] T009 Add `src/internal/suggest/suggest.go` with a package comment: the distance function (R1), the nearest lookup with the typed-length threshold as named constants (R2), and the one function or constant that renders the clause (R3). No imports beyond the standard library <!-- R1 --> <!-- R2 --> <!-- R3 -->
- [x] T010 In `src/cmd/gig/lookup.go`, add the near-miss check to the shared path: after `loadLookup()` and before `lookup.resolve`, when `!lookup.roles.Known(role)` and the nearest lookup over the R6 candidates finds a name, print the loading warnings and return `envelope.Usage` with the R4 message. Build the candidate list (shipped roles sorted, then `RegisteredNames()`) in one small function; do not change `roleOf`, `launchArgs` or `resolve.Resolve` <!-- R4 --> <!-- R5 --> <!-- R6 -->
- [x] T011 In `src/cmd/gig/main.go`, give `unknownCommandError` the root command, build the candidates from the root's non-hidden commands sorted by name in one function (commented as the place U3 adds roles), append the clause when a near miss exists, and update both callers (`runRoot`, the flag-error function) <!-- R7 -->
- [x] T012 In `src/internal/presets/load.go`, make `Set.UnknownError` insert the clause before `(known: …)` when `Names()` holds a near miss; keep the far-name text byte-for-byte <!-- R8 -->
- [x] T013 Update the `Long` text of `whoCmd`, `startCmd` and `runCmd` (`src/cmd/gig/who.go`, `start.go`, `run.go`) per R10, keeping the summary-first layout and the exit-code lines <!-- R10 -->

### Phase 3: Docs and verification

- [x] T014 Update `docs/site/skill.md` per R11 by rewriting the existing sentences in "Roles and how they resolve" and "Errors and exit codes" so the page stays at or under 150 lines; run `just sync-skill` <!-- R11 -->
- [x] T015 [P] Update `README.md`'s "Roles" bullet per R11; leave the release sentences alone <!-- R11 -->
- [x] T016 Run `gofmt -l src` (must print nothing) and `cd src && go vet ./... && go test ./...` until clean; build with `just build` and run `bin/gig who sesion`, `bin/gig wh` and `bin/gig who --preset claude-codx` once with `HOME` set to a fresh temporary directory, reporting the three stderr lines and exit codes in the result; commit the implementation and the docs in commits that follow the `test:` commit (for example `feat:` then `docs:`), with no fab artifacts in them <!-- R12 -->

### Phase 4: Rework after review cycle 1

- [x] T017 Tests first. In `src/internal/suggest/suggest_test.go`, replace any expectation that encodes the optimal-string-alignment restriction with the unrestricted distance and add the overlapping cases of R1 (`sessni`/`session`, `completni`/`completion`, `claude-coxd`/`claude-codex`, `ca`/`abc`, each 2) plus `Nearest` finding `session` for `sessni`. In `src/cmd/gig/names_test.go`: give **all three** commands (`who`, `start`, `run`) an open stdin pipe (`openPipe(t)`) in the existing text and JSON refusal cases; add binary cases that `who sessni`, `start sessni` and `run sessni` exit 2 with `unknown role "sessni"; did you mean "session"?` and start no agent, that `gig completni` suggests `completion`, and that `who --preset claude-coxd` suggests `claude-codex`. Run the tests, confirm the new cases fail, and commit only test files with a message starting `test:` <!-- R1 --> <!-- R5 --> <!-- R12 --> <!-- rework: cycle 1: review found the distance was the restricted (OSA) form, so two-edit typos with an overlapping swap fell through to the worker; and only `run` was tested with stdin left open -->
- [x] T018 In `src/internal/suggest/suggest.go`, replace the optimal-string-alignment loop with the unrestricted Damerau-Levenshtein distance (the standard dynamic program that tracks each rune's last row, keyed by a map so any rune works), keep it a plain commented loop under about 50 lines, and update the doc comments that name the variant. Check that no help text, skill page or README sentence describes the restricted form <!-- R1 --> <!-- rework: cycle 1: use the operator plan's Damerau-Levenshtein definition -->
- [x] T019 Run `gofmt -l src` (must print nothing) and `cd src && go vet ./... && go test ./...` until clean, then commit the fix in a commit after the `test:` commit (for example `fix:`), with no fab artifacts in it <!-- R12 -->

## Execution Order

- T001 to T008 (tests, committed) come before T009 to T016: review rejects tests that land with the
  code.
- T009 blocks T010, T011 and T012.
- T014 depends on the wording settled in T013.
- Rework: T017's `test:` commit comes before T018's fix.

## Acceptance

### Functional Completeness

- [x] A-001 R1: A dependency-free package under `src/internal/` computes the unrestricted Damerau-Levenshtein distance by rune, case-sensitively (`sessni`/`session` is 2), and imports nothing outside the standard library
- [x] A-002 R2: The nearest lookup applies distance 1, or 2 when the typed name has six or more runes; the smallest distance wins, ties go to the earliest candidate, and a candidate equal to the typed name is never returned
- [x] A-003 R3: The clause `; did you mean "<name>"?` is produced in one place and used by the role, command and preset errors
- [x] A-004 R4: `gig who|start|run sesion` exits 2 with `unknown role "sesion"; did you mean "session"?` on stderr, empty stdout, and the `usage` error envelope under `--json`; the check lives in the shared lookup in `lookup.go`
- [x] A-005 R5: A refused role starts no hook and no agent, selects no preset, and `gig run` does not read stdin; loading warnings are still printed before the error
- [x] A-006 R6: Role candidates are the shipped roles sorted, then the registered roles sorted; known roles and far unknown roles behave exactly as before
- [x] A-007 R7: `unknownCommandError` suggests the nearest non-hidden root command read from the command tree, from both callers, with commands as the only candidates
- [x] A-008 R8: `Set.UnknownError` inserts the clause before `(known: …)` for a near name, for every caller, and stays exit 1
- [x] A-009 R10: `gig who`, `gig start` and `gig run` help state the near-miss refusal and the worker fallback
- [x] A-010 R11: `docs/site/skill.md` and `README.md` describe the near-miss rule; `src/cmd/gig/skill.md` is byte-identical to the canonical page

### Behavioral Correctness

- [x] A-011 R6: `gig who triage` and `gig who quibs` (nothing registered) still exit 0 with the not-registered warning and `registered: false`
- [x] A-012 R7: `gig bogus` prints exactly `gig: unknown command "bogus" for "gig"` and exits 2
- [x] A-013 R8: `gig who --preset nope` prints exactly `gig: unknown preset "nope" (known: claude, claude-codex, claude-kimi, codex)` and exits 1
- [x] A-014 R9: No schema-1 envelope field changed; `resolve.Resolve` is untouched; the pre-existing envelope-shape, unknown-role, unknown-command and unknown-preset tests pass without edits to their expectations

### Scenario Coverage

- [x] A-015 R4: Binary tests cover `who`, `start` and `run` with `sesion`, in human and `--json` form
- [x] A-016 R5: Binary tests show the fake agent and a recording hook are not run and that each of `gig who sesion`, `gig start sesion` and `gig run sesion` returns with a writer left open on stdin, in human and `--json` form
- [x] A-017 R6: Binary tests cover a registered `reviews` resolving normally and an unregistered `triag` refused with a registered `triage` suggested
- [x] A-018 R2: Tests cover the six-character threshold both ways (`quikc` refused at distance 1, a five-character distance-2 name not refused, a six-character distance-2 name refused) and a two-edit name whose swap overlaps another edit (`sessni` refused with `session`)
- [x] A-019 R7: Binary tests cover `gig wh` (plain, `--json`, followed by a flag), `gig bogus`, `gig sesion`, a hidden-command near miss and `gig hlep`
- [x] A-020 R8: Binary tests cover a near and a far `--preset`, `who --all --preset`, and one `gig preset` subcommand; a unit test covers `UnknownError`

### Edge Cases & Error Handling

- [x] A-021 R5: `gig who sesion --preset nope` reports the role (exit 2), not the preset
- [x] A-022 R5: With a skipped `roles.d` file, the loader's warning appears on stderr before the `unknown role` error
- [x] A-023 R2: An empty candidate list, a far name and a case-only difference (`Session`) behave per R2 (none, none, near miss)
- [x] A-024 R7: A hidden command (`help-dump`) is never suggested and unknown subcommands of `preset`, `hook` and `role` print what they printed before

### Code Quality

- [x] A-025 Pattern consistency: New code follows the naming, error (`envelope.Usage`, `fmt.Errorf`) and comment style of the surrounding files; commands stay thin and logic lives in `src/internal/`
- [x] A-026 No unnecessary duplication: The distance, the threshold and the clause exist once; candidate lists are each built in one function
- [x] A-027 Readability over cleverness: The distance function is a plain, commented dynamic-programming loop
- [x] A-028 No god functions: No new or changed function exceeds about 50 lines without a clear reason
- [x] A-029 No magic strings or numbers: The distance thresholds and the six-character length are named constants; the clause wording is defined once
- [x] A-030 R12: The branch history shows a `test:` commit containing only test files before the implementation commits, and the rework's `test:` commit precedes its fix

### Process and docs

- [x] A-031 R11: `docs/site/skill.md` is at or under 150 lines and does not present `gig <role>` as a command
- [x] A-032 R10: `gig help-dump` still exits 0 with the same command tree shape (no command or flag added); its test passes
- [x] A-033 R12: No test reads or writes the real `~/.config/gig/` or `~/.local/state/gig/`; command tests run the built binary with a temporary `$HOME`

## Notes

- Check items as you review: `- [x]`
- All acceptance items must pass before `/fab-continue` (hydrate)
- If an item is not applicable, mark checked and prefix with **N/A**: `- [x] A-NNN **N/A**: {reason}`

## Deletion Candidates

- `src/cmd/gig/names_test.go:58–63` — `TestNearMissRoleRefused` already checks that the recording hook stays idle for `who sesion`. The separate `--preset nope` precedence assertion can use the standard `run` helper.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Confident | The package is `src/internal/suggest`; exported names are the apply stage's, with one distance function, one nearest lookup and one clause renderer | The Brief asks for "one edit-distance helper in `src/internal/`"; a leaf package lets `internal/presets` and `cmd/gig` import it | S:60 R:95 A:80 D:65 |
| 2 | Certain | The unrestricted Damerau-Levenshtein distance, by rune, case-sensitive | The operator plan says "Damerau-Levenshtein distance", which is the unrestricted form; review cycle 1 showed the restricted form lets two-edit typos such as `sessni` start a worker | S:85 R:90 A:85 D:80 |
| 3 | Certain | The "six or more characters" threshold counts runes of the typed name | Operator plan: "distance 2 when the typed name has six or more characters"; names are ASCII by the name rule, command tokens may not be | S:85 R:90 A:85 D:85 |
| 4 | Confident | Command candidates exclude commands with `Hidden` set and include cobra's `help` and `completion` | Reading the tree means no list to maintain; `IsAvailableCommand` would wrongly drop `help`; a hidden maintainer command is noise to a person | S:60 R:90 A:80 D:65 |
| 5 | Certain | The loading warnings are printed before the near-miss error, as the lookup already does when resolution fails | `lookupRequest.resolve` prints them on a failed lookup "since they may say why"; a skipped `roles.d` file is such a why | S:75 R:90 A:85 D:80 |
| 6 | Confident | The role candidate order is shipped roles sorted alphabetically, then registered roles sorted | Operator plan "Names": "shipped roles, registered roles, each alphabetical" | S:80 R:90 A:80 D:70 |
| 7 | Confident | Help tests assert on the phrase `did you mean` in `who`, `start` and `run` help | A stable phrase the help needs anyway to show the error; exact sentences stay free for the docs pass | S:55 R:95 A:75 D:65 |

7 assumptions (3 certain, 4 confident, 0 tentative).
