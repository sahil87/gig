# Plan: The roster — `gig who --all`, and a bare `gig` prints it

**Change**: 261203-x93w-roster-who-all-bare-gig
**Intake**: `intake.md`

> Step U1 of `/home/sahil/code/sahil87/gig/fab/plans/sahil/26-12-03-gig-quality-of-life.md`. Read that
> file's "Decisions", "Reference: the contracts → The roster", "Rules for the operator" and "Briefs →
> U1" before starting; where it and this plan differ, it wins. Only U1 is built here.

## Requirements

### CLI: `gig who --all`

#### R1: One row per known role, in registry order
`gig who --all` SHALL print one row per known role: the four shipped roles in shipped order
(`session`, `worker`, `review`, `quick`), then every registered role by name. The order is
`roles.Registry.List()`'s.

- **GIVEN** an empty config root
- **WHEN** `gig who --all` runs
- **THEN** stdout lists `session`, `worker`, `review`, `quick` in that order and exit is 0

- **GIVEN** roles `zeta` and `alpha` registered (in that order) by a tool
- **WHEN** `gig who --all` runs
- **THEN** the rows are `session`, `worker`, `review`, `quick`, `alpha`, `zeta`

#### R2: Each row is `gig who <role>`'s decision; one load, one resolve per role
Each role SHALL be resolved by the existing `resolve.Resolve` with the same flags, context hooks
included, so a row can never disagree with `gig who <role>`. The lookup context (config root, working
directory, CLI definitions, presets, role registry) and the hook set MUST be loaded once per command,
not once per role. Roles are resolved one after another in roster order; each registered hook is asked
once per role. With `--preset` no hook process is started. `gig who <role>`, `gig start` and `gig run`
MUST keep their current behavior and share the same load and per-role resolve code. An explicitly
empty `--preset=` is treated as no preset given, exactly as `gig who <role> --preset=` treats it
(hooks run); the roster does not add a check the single lookup lacks.

- **GIVEN** a hook that answers preset `codex` when the request's role is `review` and
  `claude-codex` otherwise
- **WHEN** `gig who --all` runs
- **THEN** the `review` row shows `PRESET` `codex` and the other rows `claude-codex`, each with the
  hook's own `SOURCE` text, and the hook was started exactly four times (once per role)

- **GIVEN** a registered hook
- **WHEN** `gig who --all --preset claude-codex` runs
- **THEN** `worker`, `review` and `quick` show CLI `codex`, every row's `SOURCE` is `--preset`, and
  the hook never started

- **GIVEN** a registered hook
- **WHEN** `gig who --all --preset=` runs
- **THEN** stdout equals `gig who --all`'s and the hook ran once per role, as
  `gig who <role> --preset=` runs it once

#### R3: Human table
Without `--json` the roster SHALL print aligned columns under the header row `ROLE`, `CLI`, `MODEL`,
`EFFORT`, `PRESET`, `SOURCE`, three spaces between columns, `-` for an empty model or effort, no
trailing whitespace. `SOURCE` is the label `gig who` prints on its `preset` line (`--preset`,
`hook <name>` or `hook <name> (<source>)`, `config`, `repo <path>`, `built-in`). Every role occupies
exactly one line: a line break or other control character inside a cell (a `gig.yaml` path can hold
one) is shown as a backslash escape (`\n`, `\r`, `\t`, `\xNN`), never emitted raw. Columns are
measured and padded by display width, not bytes, under one stated rule implemented in `render` with no
dependency:

- **zero cells**: nonspacing and enclosing marks (Unicode `Mn`, `Me`), format characters (`Cf`, the
  zero-width joiner among them), and Hangul medial and final jamo (U+1160 to U+11FF, U+D7B0 to U+D7FF);
- **two cells**: the East Asian wide ranges listed in one place in `render` (Hangul leading jamo and
  syllables, the CJK, kana and Yi blocks, CJK compatibility forms, full-width forms, the enclosed
  ideographic supplement U+1F200 to U+1F2FF, the emoji blocks U+1F300 to U+1FAFF, supplementary
  ideographs);
- **one cell**: every rune in neither class above.

The classes are tested in that order and the first match wins: a rune in the zero class is zero even
inside a wide range (U+3099, an `Mn` in the kana block), and a rune in a wide range is two cells
whatever its general category. Spacing combining marks (`Mc`) are not in the zero class, so an `Mc`
outside the wide ranges is one cell and an `Mc` inside them is two (U+302E and U+302F, which Unicode
also lists as East Asian Wide).

The rule is deliberately bounded. Runes of East Asian ambiguous width and multi-rune emoji sequences
may differ from a given terminal by a cell; matching the full Unicode width tables is a non-goal.

- **GIVEN** an empty config root
- **WHEN** `gig who --all` runs
- **THEN** stdout is exactly

  ```
  ROLE      CLI      MODEL    EFFORT   PRESET   SOURCE
  session   claude   opus     high     claude   built-in
  worker    claude   sonnet   high     claude   built-in
  review    claude   opus     high     claude   built-in
  quick     claude   sonnet   medium   claude   built-in
  ```

- **GIVEN** a `gig.yaml` naming preset `codex` in a directory whose name contains a newline
- **WHEN** `gig who --all` runs there
- **THEN** stdout is five lines (the header and four roles) and each `SOURCE` cell shows the newline
  as `\n`

- **GIVEN** a decision whose model is `模型模型模型`, or U+1F200, or `한글` written as decomposed jamo
  (U+1112 U+1161 U+11AB U+1100 U+1173 U+11AF), or `e` followed by U+0301
- **WHEN** the roster is rendered
- **THEN** the `EFFORT` column starts at the same terminal column on the header and on every row
  (the four models measure 12, 2, 4 and 1 cells)

- **GIVEN** a decision whose model is `A` followed by U+302E (an `Mc` inside the wide CJK range)
- **WHEN** the roster is rendered
- **THEN** the model measures three cells (one plus two) and `EFFORT` stays aligned with the header

- **GIVEN** a role resolving to a CLI with no model or effort (for example `--preset claude-kimi`,
  where `kimi` ships no model and takes no effort)
- **WHEN** the roster is rendered
- **THEN** that row's `MODEL` and/or `EFFORT` cell is `-`

#### R4: `--all` describes every role, so one-launch arguments are refused
`--all` together with a positional role, `--cli`, `--model` or `--effort` SHALL be a usage error
(exit 2, error code `usage`), decided from whether the flag was given. `--all` with `--preset` and/or
`--json` is allowed.

- **GIVEN** any of `gig who --all review`, `gig who --all --cli codex`, `gig who --all --model m`,
  `gig who --all --effort low`
- **WHEN** it runs
- **THEN** exit is 2, stdout is empty, stderr carries the message; with `--json` added, stdout is the
  error envelope with code `usage`

#### R5: JSON form
`gig who --all --json` SHALL print one schema-1 success envelope whose `result` is an array with one
entry per role in the human order. Each entry carries every `gig who` result field (`role`,
`registered`, `preset`, `cli`, `model`, `effort`, `command`, `env`, `can`, `skill_prefix`) plus
`sources`, that role's own sources array. The envelope MUST NOT have a top-level `sources` key. No
field of `gig who <role> --json` changes name, type or meaning; schema stays 1.

- **GIVEN** any config and flags `F` drawn from `--preset`
- **WHEN** `gig who --all F --json` and, for a role `r`, `gig who r F --json` run
- **THEN** the roster's entry for `r` minus its `sources` equals the single lookup's `result`, and the
  entry's `sources` equals the single lookup's top-level `sources`

- **GIVEN** `gig who --all --json`
- **WHEN** the envelope is decoded
- **THEN** it has keys `schema`, `result`, `warnings` and no `sources`

#### R6: Warnings appear once
The roster's `warnings` SHALL be the union across roles with duplicates removed, in order of first
appearance: loading warnings (definitions, presets, roles, hook files) first, then each role's resolve
warnings in roster order. Stderr prints the same de-duplicated list, one `warning: <text>` line each.

- **GIVEN** a broken user preset file (one loading warning)
- **WHEN** `gig who --all --json` runs
- **THEN** that warning appears exactly once in `warnings` and exactly once on stderr

#### R7: One failing role fails the command
Any role that fails to resolve SHALL fail the whole command with that role's error, as
`gig who <role>` would; nothing is printed on stdout except the `--json` error envelope.

- **GIVEN** `gig who --all --preset nope` with no preset `nope`
- **WHEN** it runs
- **THEN** exit is 1 with the message `gig who review --preset nope` prints today, stdout empty; with
  `--json`, stdout is the error envelope with code `operational`

### CLI: a bare `gig`

#### R8: A bare `gig` prints the roster and one hint
`gig` with no arguments SHALL print on stdout exactly what `gig who --all` prints for the same
directory and config, then on success print this one line on stderr and exit 0:

```
gig <role> starts one; gig preset use <name> changes the default; gig -h lists commands
```

It accepts no flags beyond `-h` and `-v` (`--json`, `--preset` and the rest stay usage errors, exit
2; no root flag is added). A stray argument is still `unknown command "<name>" for "gig"`, exit 2.
`gig -h`, `gig --help` and `gig help` print help as before. When the roster fails (for example no
`$HOME`), the error and exit code are the roster's and the hint is not printed. Warnings go to stderr
as for any lookup.

- **GIVEN** any config
- **WHEN** `gig` and `gig who --all` run in the same directory
- **THEN** their stdout is identical, `gig` exits 0, and `gig`'s stderr ends with the hint line

- **GIVEN** `gig -h`
- **WHEN** it runs
- **THEN** stdout is the help text (`Available Commands`), not the roster

- **GIVEN** `$HOME` unset
- **WHEN** `gig` runs
- **THEN** exit is 1, stdout is empty and stderr has no hint line

### Help and docs

#### R9: Help text says what is new
The root `Long` SHALL state what a bare `gig` does (prints the roster for the current directory, the
same as `gig who --all`). `gig who` help SHALL document `--all`: that it lists every known role, that
it combines only with `--preset` and `--json`, with an example `gig who --all`. Help keeps the summary
first and examples after the flags. The help-dump tree gains no command; its `text` for the root and
for `who` follows the real `-h` output.

- **GIVEN** `gig -h` and `gig who -h`
- **WHEN** they run
- **THEN** the first mentions the roster and `gig who --all`; the second lists `--all` under Flags and
  in Examples

#### R10: Skill page and README describe the roster, within budget
`docs/site/skill.md` SHALL describe `gig who --all` (the flags it takes, that a bare `gig` prints the
same table, the JSON shape) and stay at or under 150 lines; `src/cmd/gig/skill.md` is refreshed with
`just sync-skill`. The page MUST NOT mention `gig <role>`. `README.md`'s Commands block SHALL list
`gig` and `gig who --all`. The README's "There is no release yet" and "Once there is a release"
sentences are left untouched (plan step D1 owns them).

- **GIVEN** the repo after the change
- **WHEN** `gig skill` runs
- **THEN** it is byte-identical to `docs/site/skill.md`, at most 150 lines, and names `gig who --all`

### Process

#### R11: Tests first, through the binary
The failing tests SHALL be written before the code and committed separately, first, in a commit whose
message starts `test:` (Constitution IX; plan Rule 4). Command tests run the built binary with `$HOME`
at a temporary directory and fake hooks (the `runEnv`/`opts` harness and `hookFixture`); no test reads
or writes the real `~/.config/gig/` or `~/.local/state/gig/`. Every scenario in R1 to R10 has a test.

- **GIVEN** the branch history
- **WHEN** `git log --oneline main..HEAD` is read
- **THEN** a `test:` commit containing the new tests precedes every commit that adds the code they
  cover

### Non-Goals

- U2 to U9 of the plan: near-miss role names, `gig <role>` shorthand, short flags, completion, effort
  warnings, `gig doctor`, the bounded `gig models`, `gig preset edit`.
- Resolving roles concurrently. Measured at about 25 ms per hook call; four roles cost about 100 ms.
- Per-row error rendering when a role fails to resolve.
- Refusing an explicitly empty `--preset=`. `gig who`, `start` and `run` treat it as not given today
  (checked on the released v0.2.0: `gig who review --preset=` runs the hook), and the roster matches
  them. Changing that is a change to how a lookup resolves, for all four at once, outside U1.
- Exact terminal width for every Unicode rune. R3 states the rule the tables use; ambiguous-width
  runes and emoji sequences outside it are not chased, and no width library is added.
- Display-width and control-character handling in the other tables' own layout code (`render.Who`,
  `CLIList`, `PresetList`); only the shared `columns` helper and the roster cells change here.
- Any change to how a role resolves, to the lookup order, or to the hook contract.
- The README's release wording and `fab/project/code-quality.md`'s test strategy line (step D1).

### Design Decisions

#### The roster is a loop over the single-role lookup
**Decision**: `gig who --all` loads the context and hook set once and calls the existing
`resolve.Resolve` once per role in `roles.Registry.List()` order; a bare `gig` calls the same function.
**Why**: a roster row can never disagree with `gig who <role>`, a per-role hook answer shows on its
own row, and later steps (the role shorthand, `gig doctor`) get one function to call.
**Rejected**: a separate `gig roster` command (a second name for "the decision", and `who` already
owns it); resolving the preset once and reading every role from it (wrong whenever a hook answers per
role).
*Introduced by*: 261203-x93w-roster-who-all-bare-gig

#### A roster entry is the `gig who` result with its sources inside
**Decision**: each `result` entry is the `resolve.Decision` fields flattened plus `sources`; the
envelope carries no top-level `sources`.
**Why**: sources differ per role (the hook layer, the preset and CLI layers), so one top-level array
cannot describe four decisions; embedding keeps every existing field name and type, so a caller's
`gig who` parser reads an entry unchanged. Schema stays 1.
**Rejected**: a top-level `sources` keyed by role (a new shape for an existing key); omitting sources
(the roster would say which preset won but not why).
*Introduced by*: 261203-x93w-roster-who-all-bare-gig

#### Roles resolve in sequence
**Decision**: one role after another, each hook asked once per role, no concurrency.
**Why**: measured with the real hexokit hook at about 25 ms per call, so a four-role roster is about
100 ms; sequential keeps warning order and hook behavior identical to four `gig who` calls.
**Rejected**: concurrent resolution (nothing to gain at this cost, and it would interleave hook
processes the contract runs one at a time).
*Introduced by*: 261203-x93w-roster-who-all-bare-gig

#### An empty `--preset=` means no preset, in the roster as in a single lookup
**Decision**: `gig who --all --preset=` behaves as `gig who --all`; hooks run.
**Why**: every lookup flag treats an empty value as not given, and a roster row must equal
`gig who <role>` for the same arguments. A check only the roster had would break that equality.
**Rejected**: a usage error for `--all --preset=` alone (the roster and the single lookup would then
disagree on the same flags); making it a usage error for `who`, `start` and `run` too (a behavior
change to every lookup, outside this step).
*Introduced by*: 261203-x93w-roster-who-all-bare-gig

#### Tables measure display width by a stated rule, without a dependency
**Decision**: `render`'s shared `columns` helper measures and pads by the display-width rule in R3
(marks, format characters and Hangul medial and final jamo zero cells; the listed East Asian wide and
emoji ranges two; everything else one), and roster cells show control characters as backslash escapes.
**Why**: the helper measured bytes and padded by runes, so a non-ASCII cell shifted the columns after
it, and a raw line break in a path split a role across lines. A written rule with tests gives review
something to check; "matches the terminal" has no end.
**Rejected**: a width library (model ids and preset names are ASCII in practice, and the repo avoids
dependencies for single helpers); counting runes only (wrong for full-width names).
*Introduced by*: 261203-x93w-roster-who-all-bare-gig

#### A bare `gig` is the roster, not help
**Decision**: no arguments runs the roster and prints one hint line on stderr; help stays at `gig -h`
and `gig help`.
**Why**: the question the tool exists for is "who plays what, here"; help answers a different one and
is one flag away.
**Rejected**: keeping help as the bare output and adding only `gig who --all` (the roster would stay
behind a flag nobody types first).
*Introduced by*: 261203-x93w-roster-who-all-bare-gig

## Tasks

### Phase 1: Failing tests (one `test:` commit, before any code)

- [x] T001 Add `src/cmd/gig/roster_test.go` with command tests for the human roster: empty config root prints the exact table of R3; two registered roles (`zeta`, `alpha` via `gig role add … --by t`) appear after the shipped four in name order; `--preset claude-codex` shows `codex` on worker/review/quick with `SOURCE` `--preset` and a registered fake hook that never ran; `--preset claude-kimi` shows `-` in the `kimi` rows' empty cells <!-- R1 --> <!-- R3 -->
- [x] T002 In `src/cmd/gig/roster_test.go`, add the per-role hook test using `hookFixture`: a script that appends one line per run to a record file and answers `codex` for role `review`, `claude-codex` otherwise; assert the `review` row's own `PRESET` and `SOURCE`, the other rows', and exactly four recorded runs <!-- R2 -->
- [x] T003 In `src/cmd/gig/roster_test.go`, add usage-error tests: `who --all review`, `--all --cli codex`, `--all --model m`, `--all --effort low` each exit 2 with empty stdout, and with `--json` print the `usage` error envelope (`errorEnvelope` helper) <!-- R4 -->
- [x] T004 In `src/cmd/gig/roster_test.go`, add JSON tests: `result` is an array in roster order; decoding the raw envelope shows keys `schema`, `result`, `warnings` and no `sources`; for each role, the entry (minus `sources`) deep-equals `gig who <role> --json`'s `result` and its `sources` deep-equals that call's `sources`, with and without `--preset claude-codex`, compared as decoded `map[string]any` so no field is skipped <!-- R5 -->
- [x] T005 In `src/cmd/gig/roster_test.go`, add: a broken user preset file yields its warning exactly once in `warnings` and once on stderr; `who --all --preset nope` exits 1 with the same message as `who review --preset nope` and empty stdout, and with `--json` the `operational` error envelope <!-- R6 --> <!-- R7 -->
- [x] T006 In `src/cmd/gig/roster_test.go`, add bare-`gig` tests: stdout equals `gig who --all`'s in the same HOME and directory, exit 0, stderr ends with the exact hint line; `gig -h` and `gig help` still print `Available Commands`; `gig --json` exits 2; with `noHome` exit 1, empty stdout, no hint. In `src/cmd/gig/who_test.go` remove the "A bare `gig` still prints help" assertion from `TestUnknownCommandIsUsageError` (the rest of that test stays) <!-- R8 -->
- [x] T007 [P] In `src/internal/render/render_test.go`, add a unit test for `render.Roster`: header and alignment with three-space gaps, `-` for empty model and effort, each `presetLabel` form in `SOURCE`, no trailing whitespace <!-- R3 --> <!-- rework: cycle 3: add regression cases for the class order written in R3: `A`+U+302E measures three cells (Mc inside a wide range is two), U+3099 measures zero (Mn inside a wide range), and an Mc outside the wide ranges (U+0903) measures one; the code already orders the classes this way, so no change to `displayWidth` is expected -->
- [x] T008 [P] In `src/cmd/gig/main_test.go`, add help and docs tests in the style of `TestRootHelp_ListsModels`, `TestSkillPage_DescribesModels` and `TestReadme_ListsModels`: root help mentions the roster and `gig who --all`; `gig who -h` lists `--all` and the example; the skill page names `gig who --all` and does not contain `gig <role>`; the README lists `gig who --all` <!-- R9 --> <!-- R10 -->
- [x] T009 Run `cd src && go vet ./... && go test ./...`, confirm the new tests fail (or fail to compile, for `render.Roster`) and nothing else does, then commit only the test files with a message starting `test:` <!-- R11 -->

### Phase 2: Core Implementation

- [x] T010 In `src/cmd/gig/lookup.go`, split `lookupRequest.resolve` into a one-time load (context plus `hooks.Load`, with the loading warnings) and a per-role resolve that takes the loaded value; keep `resolve(cmd, role)` for `who`/`start`/`run` as a thin composition of the two so their behavior and warning output are unchanged <!-- R2 -->
- [x] T011 [P] In `src/internal/resolve/resolve.go`, add the roster entry payload: a struct embedding `Decision` with `Sources []Source` tagged `json:"sources"`, with a doc comment <!-- R5 -->
- [x] T012 [P] In `src/internal/render/render.go`, add `Roster(decisions []resolve.Decision) string` built on the existing `columns`, `orDash` and `presetLabel` helpers <!-- R3 --> <!-- rework: cycle 2: make `displayWidth` implement exactly the rule now written in R3: zero for `Mn`, `Me`, `Cf` and Hangul medial/final jamo (U+1160-U+11FF, U+D7B0-U+D7FF), not all of `unicode.IsMark`; add U+1F200-U+1F2FF and U+1F300-U+1FAFF to the wide ranges; keep the ranges in one place -->
- [x] T013 Add `src/cmd/gig/roster.go` with the roster run shared by `who --all` and the root: load once, resolve each `ctx.roles.List()` role in order, stop at the first error (printing the warnings gathered so far, as the single lookup does), de-duplicate warnings in order of first appearance, print them to stderr, then write the table or the envelope (`writeEnvelope(cmd, entries, nil, warnings)`) <!-- R1 --> <!-- R2 --> <!-- R6 --> <!-- R7 -->
- [x] T014 In `src/cmd/gig/who.go`, add the `--all` flag, the R4 usage checks (`cmd.Flags().Changed` for `cli`, `model`, `effort`; a positional role), the call into the roster run, and the help text and example for `--all` <!-- R4 --> <!-- R9 --> <!-- rework: cycle 2: the `Use` string became `who [role | --all]`, which changes the help-dump `usage` field; restore `who [role]` (plan assumption 2) and keep the `--all` flag, its description in `Long` and the example -->
- [x] T015 In `src/cmd/gig/main.go`, change `runRoot`: no arguments runs the roster in human form with no flags and, on success, prints the hint (a named constant) on stderr; update the function comment and the root `Long` to say what a bare `gig` does <!-- R8 --> <!-- R9 -->

### Phase 3: Docs and verification

- [x] T016 Update `docs/site/skill.md` to describe `gig who --all`, the bare `gig` and the roster's JSON shape, tightening existing text so the page stays at or under 150 lines and never mentions `gig <role>`; run `just sync-skill` <!-- R10 --> <!-- rework: `gig start|run [role] [same flags]` now follows the `who --all` line and reads as if `--all` worked on launches; name them as the single-role lookup flags, stay within 150 lines, re-sync -->
- [x] T017 [P] Update `README.md`: add `gig` and `gig who --all` to the Commands block and the roster to the lookup bullet; leave the release sentences alone <!-- R10 -->
- [x] T018 Run `gofmt -l src`, `cd src && go vet ./... && go test ./...` until clean; run `just build`, time `bin/gig` (bare) and `bin/gig who --all` once in this repo and report both timings and the printed table in the result; commit the implementation and docs in commits that follow the `test:` commit <!-- R11 -->

### Phase 4: Rework after review cycle 1

- [x] T019 In `src/cmd/gig/roster_test.go`, add binary tests: a `gig.yaml` naming `codex` in a directory whose name contains a newline gives exactly five stdout lines with the newline shown as `\n` in `SOURCE`; `gig who --all --preset=` prints what `gig who --all` prints and runs a recording hook once per role <!-- R3 --> <!-- R2 -->
- [x] T020 Commit the rework tests (T007's additions and T019) first in a commit starting `test:`, confirm the new render and newline tests fail before the fix, then commit the fixes (T012, T016) after it; finish with `gofmt -l src` empty and `cd src && go vet ./... && go test ./...` passing <!-- R11 -->

- [x] T021 Commit the cycle-2 renderer tests first in a commit starting `test:`, confirm they fail before the fix, then commit the fixes (T012, T014); add a command test that `gig help-dump`'s `usage` for `who` is `gig who [role] [flags]`; finish with `gofmt -l src` empty and `cd src && go vet ./... && go test ./...` passing <!-- R11 --> <!-- R9 -->

- [x] T022 Commit the cycle-3 regression cases in a commit starting `test:`; if any of them fails, fix `displayWidth` to the class order in R3 in a following commit; finish with `gofmt -l src` empty and `cd src && go vet ./... && go test ./...` passing <!-- R11 --> <!-- R3 -->

## Execution Order

- T001 to T009 (tests, committed) come before T010 to T018: review rejects tests that land with the code.
- T010 blocks T013; T011 and T012 block T013; T013 blocks T014 and T015.
- T016 depends on the final flag and help wording from T014 and T015.
- Rework: T007's additions and T019 are committed (T020's `test:` commit) before T012's fix.

## Acceptance

### Functional Completeness

- [x] A-001 R1: `gig who --all` prints one row per known role, shipped four first in shipped order, registered roles after them by name
- [x] A-002 R2: the roster calls `resolve.Resolve` per role with one context load and one `hooks.Load` per command; `who`, `start` and `run` share that code
- [x] A-003 R3: the human table has the six headed columns, three-space gaps, `-` for empty model or effort, and `SOURCE` equal to `gig who`'s preset label
- [x] A-004 R4: `--all` with a role, `--cli`, `--model` or `--effort` exits 2 as a usage error; `--preset` and `--json` combine with it
- [x] A-005 R5: `--json` prints an array `result` whose entries carry the `gig who` fields plus `sources`, with no top-level `sources` and schema 1
- [x] A-006 R6: each distinct warning appears once in `warnings` and once on stderr, loading warnings first
- [x] A-007 R7: a role that fails to resolve fails the command with that error and exit code
- [x] A-008 R8: a bare `gig` prints `gig who --all`'s stdout and the exact hint line on stderr, exit 0
- [x] A-009 R9: root help states what a bare `gig` does and `gig who -h` documents `--all` with an example
- [x] A-010 R10: `docs/site/skill.md` and `README.md` describe the roster; the embedded skill copy matches
- [x] A-011 R11: a `test:` commit with the new tests precedes the implementation commits on the branch

### Behavioral Correctness

- [x] A-012 R8: a bare `gig` no longer prints help; `gig -h`, `gig --help` and `gig help` still do
- [x] A-013 R2: `gig who <role>`, `gig start` and `gig run` output, warnings and exit codes are unchanged; every pre-existing test passes with only the bare-`gig` help assertion removed
- [x] A-014 R5: `gig who <role> --json` still carries every field it carried before, with the top-level `sources`

### Scenario Coverage

- [x] A-015 R2: a test shows a hook answering differently for `review` gives that row its own `PRESET` and `SOURCE`, and that the hook ran once per role
- [x] A-016 R2: a test shows `--preset claude-codex` puts `codex` on worker, review and quick with `SOURCE` `--preset` and starts no hook
- [x] A-017 R5: a test compares each roster entry with `gig who <role> --json`'s `result` and `sources` for the same inputs
- [x] A-018 R8: a test compares a bare `gig`'s stdout with `gig who --all`'s and asserts the hint on stderr

### Edge Cases & Error Handling

- [x] A-019 R7: an undefined `--preset` exits 1 with today's message and, with `--json`, the error envelope
- [x] A-020 R8: `gig --json` and other root flags stay usage errors (exit 2); a failing bare `gig` prints no hint
- [x] A-021 R4: the `--all` usage errors print the usage error envelope under `--json`
- [x] A-022 R10: the skill page is at most 150 lines and does not mention `gig <role>`

- [x] A-028 R3: a cell holding a line break or other control character is shown escaped, and every role is exactly one stdout line
- [x] A-029 R3: `columns` measures and pads by the display-width rule written in R3, with the wide ranges in one place; renderer tests cover a full-width model, U+1F200, decomposed Hangul jamo and a combining mark. Runes outside the rule (ambiguous width, emoji sequences) are out of scope per Non-Goals
- [x] A-031 R9: `gig help-dump` reports `gig who [role] [flags]` as the `usage` of `who`, as before this change
- [x] A-030 R2: `gig who --all --preset=` behaves as `gig who --all` (hooks run once per role), matching `gig who <role> --preset=`; a test pins it

### Code Quality

- [x] A-023 Pattern consistency: the roster follows the surrounding command code (thin command in `src/cmd/gig/`, logic in `internal/`, errors returned from `RunE`, exit codes via `envelope`)
- [x] A-024 No unnecessary duplication: the renderer reuses `columns`, `orDash` and `presetLabel`; the roster reuses the lookup load and resolve instead of a second copy
- [x] A-025 Readability and maintainability: no function over 50 lines without a clear reason; the split of `lookupRequest.resolve` reads as load then resolve
- [x] A-026 No magic strings: the hint line and the roster column headers are named constants or a single literal each, not repeated
- [x] A-027 Tests run the built binary with a temporary `$HOME`; none touches the real `~/.config/gig/` or `~/.local/state/gig/`

## Notes

- Check items as you review: `- [x]`
- All acceptance items must pass before `/fab-continue` (hydrate)
- If an item is not applicable, mark checked and prefix with **N/A**: `- [x] A-NNN **N/A**: {reason}`
- Standards check and consumer check results are in `intake.md` sections 6 and 7: no conflict, no
  caller breaks. The one standards constraint is the 150-line skill budget (R10).
- Rebased onto `main` after #14 shipped a fifth role, `orchestrator`. The roster needed no code change (it loops over the registry); its tests and the memory text now expect five shipped roles in the order `session`, `orchestrator`, `worker`, `review`, `quick`. Where R1 to R3 above say "four", read five.
- The hint line names `gig <role>`, which arrives in plan step U3. It is the plan's text verbatim and
  is stderr help, not the skill page.

## Deletion Candidates

- None. The roster and the single-role commands share the lookup, and both human renderers call `presetLabel`.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Confident | The roster run lives in a new `src/cmd/gig/roster.go`; the entry type in `internal/resolve`; the renderer is `render.Roster` | Brief names `internal/render` and "a new envelope payload"; one file per concern is the repo convention; the type sits beside `Decision` and `Source`, which it embeds | S:65 R:90 A:80 D:65 |
| 2 | Confident | `gig who`'s `Use` line stays `who [role]`; `--all` is documented under Flags, in `Long` and in Examples | Keeps the help-dump `usage` field stable for later steps that edit the same command | S:55 R:90 A:75 D:65 |
| 3 | Confident | The R4 message reads along the lines of `--all lists every role; it takes no role, --cli, --model or --effort`; tests assert exit 2 and the `usage` code, not the sentence | The plan fixes the exit code only | S:50 R:90 A:75 D:65 |
| 4 | Confident | On a failed role the warnings gathered so far (loading warnings and earlier roles') are printed before the error | Mirrors `lookupRequest.resolve`, which prints the loading warnings on failure because they may say why | S:55 R:90 A:75 D:70 |
| 5 | Certain | Implementation commits may be several (code, docs) as long as the `test:` commit comes first | Plan Rule 4 fixes the order, not the count; prior changes on this repo did the same | S:80 R:90 A:85 D:80 |
| 6 | Confident | Review cycle 1 asked for `--all --preset=` to be a usage error; declined. An empty `--preset=` stays "not given" in the roster, as in `gig who <role>` | Verified on the released v0.2.0 that the single lookup runs hooks for `--preset=`; the operator plan requires each role to resolve "exactly as `gig who <role>` resolves it" and lists changes to how a role resolves as a non-goal. A test pins the parity. Refusing it everywhere is a follow-up for the user to decide | S:70 R:85 A:75 D:60 |
| 7 | Confident | Display width follows the bounded rule written in R3, implemented in `render` with no width library; review cycle 2 found two more rune classes, so the rule was written down and widened once (U+1F200 block, emoji blocks, Hangul medial/final jamo) rather than left open-ended | The operator plan avoids dependencies for single helpers (its U4 terminal check says "no new dependency"); model ids and preset names are ASCII in practice. Ambiguous-width runes and emoji sequences stay out of scope, stated in Non-Goals Review cycle 3 read "`Mc` included" as putting U+302E in the one-cell class; R3 now states the class order instead (zero, then wide, then one), which keeps U+302E at two cells as Unicode's East Asian Width has it | S:55 R:85 A:70 D:60 |

7 assumptions (1 certain, 6 confident, 0 tentative).
