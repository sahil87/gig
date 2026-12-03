# Plan: `gig doctor`; `INSTALLED` in `gig clis`; plain CLI descriptions

**Change**: 261203-nmel-doctor-clis-installed-plain-descriptions
**Intake**: `intake.md`

Step U7 of `/home/sahil/code/sahil87/gig/fab/plans/sahil/26-12-03-gig-quality-of-life.md`. That plan's
Decisions and Rules bind this change. `intake.md` holds the full contract, the example output and
the standards and consumer findings; this plan restates what review checks against.

## Requirements

### CLI: `gig clis`

#### R1: `INSTALLED` column and `installed` field
`gig clis` SHALL print an `INSTALLED` column between `SOURCE` and `DESCRIPTION` holding `yes` or
`no`, and each `gig clis --json` entry SHALL carry `installed` (boolean). A definition is installed
when the first element of its flattened `start` is found by `launch.Find`, the lookup a launch uses.
Every field an entry carried before (`name`, `source`, `path?`, `description`, `extends?`, `can`)
MUST keep its name, type and meaning. `gig clis show` MUST NOT change.

- **GIVEN** a temporary `PATH` holding a fake `claude` and no `codex`
- **WHEN** `gig clis` runs
- **THEN** the header reads `NAME`, `SOURCE`, `INSTALLED`, `DESCRIPTION` in that order, the `claude`
  row says `yes` and the `codex` row says `no`
- **AND** `gig clis --json` gives `installed: true` for `claude`, `installed: false` for `codex`,
  and every earlier field on each entry

#### R2: Plain shipped descriptions
The shipped definitions SHALL carry exactly these descriptions: `claude` `Claude Code`; `codex`
`OpenAI Codex CLI`; `agy` `agy (Gemini)`; `kimi` `Kimi CLI; uses your default_model unless a preset
names a model`. The provenance each description held SHALL move into YAML comments in the same
shipped file without losing a fact (the fab 2.31.1 `defaults.yaml` key, the checked version or "not
checked", and kimi's note that it ships no model).

- **GIVEN** an empty config root
- **WHEN** `gig clis --json` runs
- **THEN** the four descriptions are the strings above
- **AND** each `src/internal/clis/shipped/*.yaml` file still names `fab 2.31.1` in a comment

### CLI: `gig doctor`

#### R3: Command surface and read-only contract
`gig doctor [--json]` SHALL be a visible root command taking no positional argument. It MUST NOT
run model discovery, read or refresh the model cache contents, touch the network, or write anything
under the config root or the state directory. Exit codes: 0 when no check is `fail`, 1 when any
is, 2 for a usage error.

- **GIVEN** a user CLI whose `discover.argv` is a script that counts its runs
- **WHEN** `gig doctor` and `gig doctor --json` run
- **THEN** the script ran zero times and a file snapshot of `$HOME` is identical before and after
- **AND** `gig doctor extra` exits 2

#### R4: Checks
Doctor SHALL report these checks in this order, each `ok`, `warn` or `fail`:

| Check (JSON `name`) | ok | warn | fail |
|---|---|---|---|
| `config-root` | `$HOME` set and `~/.config/gig` readable or absent | — | no `$HOME`; the root exists and cannot be read |
| `cli:<name>`, one per definition in `gig clis` order | installed | not installed and no role in the roster here resolves to it | not installed and a role in the roster here resolves to it; the detail names the binary and those roles |
| `env:<cli>`, one per definition with `env` references | every referenced variable set and non-empty | one unset, CLI unused here | one unset, CLI used here; the detail names the variables as `$NAME` |
| `files:clis`, `files:presets`, `files:roles.d`, `files:hooks.d` | all read | one `warn` entry per loader warning, with the loader's text | — |
| `config.yaml` | names a usable preset or none | names an undefined preset; or the loader skipped the file | — |
| `gig.yaml` | names a usable preset, none, or no file found | names an undefined preset | — |
| `hook:<name>`, one per registered hook | `argv[0]` found by `exec.LookPath` | not found | — |
| `model-cache` | `<state dir>/models` writable or absent | exists and not writable | — |
| `role:<name>`, only for a role that fails to resolve | — | — | the resolution error |

"The roster here" is every known role resolved with no flags from the current directory, hooks
included, through the lookup path `gig who --all` uses. A value of an environment variable MUST
NOT appear in any output. The model cache probe MUST NOT create a file.

- **GIVEN** `config.yaml` naming a user preset whose `worker` uses `codex`, and no `codex` on `PATH`
- **WHEN** `gig doctor` runs
- **THEN** a `FAIL` line names `codex` and `worker`, and the exit code is 1
- **AND** with a CLI no role uses missing instead, that line is `WARN` and the exit code is 0

- **GIVEN** a user CLI with `env: { ANTHROPIC_API_KEY: "$MOONSHOT_API_KEY" }` that a role resolves
  to, with `MOONSHOT_API_KEY` unset
- **WHEN** `gig doctor` runs
- **THEN** a `FAIL` line names `$MOONSHOT_API_KEY`, exit 1
- **AND** with `MOONSHOT_API_KEY=s3cret-value` the check is `OK` and `s3cret-value` appears nowhere
  in stdout or stderr, in the human or the JSON form

- **GIVEN** a broken user preset file, a `config.yaml` naming an undefined preset and a hook whose
  `argv[0]` is not on `PATH`
- **WHEN** `gig doctor` runs
- **THEN** each gives one `WARN` line and the exit code is 0

#### R5: Human form
The human form SHALL print one line per check with no header row (`OK`, `WARN` or `FAIL`, the
check's display name, the detail; aligned by the shared column renderer), then one summary line
`N checks: X ok, Y warn, Z fail`, then a blank line and the `Here` section (R6). The report goes to
stdout. Doctor MUST NOT repeat loader warnings as `warning:` lines on stderr.

- **GIVEN** every definition's binary on `PATH`, no user files, no hooks
- **WHEN** `gig doctor` runs
- **THEN** every check line starts with `OK`, the summary reads `N checks: N ok, 0 warn, 0 fail`,
  stderr is empty and the exit code is 0

#### R6: The `Here` section
After the summary doctor SHALL print a section headed `Here` that shows how the preset was picked
for `session` from the current directory: one line per source in lookup order (each registered
hook in run order, `config.yaml`, the nearest `gig.yaml`, the built-in), each with its outcome, and
`*` in the first column of the source that won. A hook line is labelled as `gig who` labels it:
`hook <name>`, or `hook <name> (<source text>)` when the hook answered with source text.

| Source | Outcomes |
|---|---|
| hook | `named "x"`; `named "x" (not defined)`; `nothing to say`; `failed: <reason>`; `timed out`; `not asked` |
| `config.yaml` | `named "x"`; `named "x" (not defined)`; `names no preset` |
| `gig.yaml` | `named "x"`; `named "x" (not defined)`; `names no preset`; `none found` |
| built-in | `named "claude"` |

The section is built from the `session` role's roster resolution; doctor MUST NOT start a hook a
second time for it. A hook after the winning hook is `not asked`.

- **GIVEN** one hook that prints nothing and no `config.yaml`
- **WHEN** `gig doctor` runs
- **THEN** the hook line reads `nothing to say` and the built-in line is the marked one

- **GIVEN** a hook answering `{"preset":"claude-codex","source":"group infra"}`
- **WHEN** `gig doctor` runs
- **THEN** the line `hook <name> (group infra)` reads `named "claude-codex"` and is the marked one

- **GIVEN** a hook that sleeps past the 300 ms limit
- **WHEN** `gig doctor` runs
- **THEN** its line reads `timed out`

#### R7: JSON form
`gig doctor --json` SHALL print one schema-1 success envelope whose `result` is
`{checks: [{name, status, detail}], here: {role, preset, sources: [{source, name?, outcome, used}]}}`.
`status` is `ok`, `warn` or `fail`. `source` is `hook`, `config`, `repo` or `built-in`; `name` is
present on hook entries only; exactly one entry has `used: true`. The envelope has no top-level
`sources` and `warnings` is `[]`. When a check fails the same success envelope is printed and the
process exits 1 with nothing after it: no `gig:` line and no error envelope. A usage error prints
the error envelope and exits 2.

- **GIVEN** a `FAIL` condition (R4's first scenario)
- **WHEN** `gig doctor --json` runs
- **THEN** stdout is one success envelope with the failing check in `result.checks`, stderr is
  empty, and the exit code is 1

#### R8: Degraded inputs
With no `$HOME`, doctor SHALL report `config-root` as `fail`, print the summary, omit `Here`
(`here: null` in JSON) and exit 1. A role that fails to resolve SHALL become a `role:<name>` `fail`
check; every other check still prints, and "used here" counts the roles that did resolve.

- **GIVEN** `$HOME` unset
- **WHEN** `gig doctor` runs
- **THEN** stdout has one `FAIL` line for the config root and the summary, and the exit code is 1

### Resolution: hooks

#### R9: Per-hook record
`hooks.Outcome` SHALL carry one record per hook that was asked, in run order: the hook's name, what
it did (named a usable preset, named an undefined preset, nothing to say, failed with a reason,
timed out) and, when it answered, the preset and source text. `Set.Run` MUST keep its behavior and
cost: it stops at the first usable answer, starts no additional process, and returns the same
`Winner`, `Undefined` and `Warnings` as before. The resolver SHALL pass the records to its caller.
`selectPreset` stays the one place that picks the preset.

- **GIVEN** hooks `a` (prints nothing), `b` (answers a usable preset) and `c`
- **WHEN** `Set.Run` runs
- **THEN** the records are `a` nothing to say and `b` named, `c` is never started and has no
  record, and `Winner` is `b`'s answer

### CLI: surface

#### R10: Help, help-dump, completion, reserved name
`doctor` SHALL have `Short`, `Long` (stating that it is read-only and its exit codes) and
`Example`. The root `Long` SHALL name `doctor`; the `clis` `Long` SHALL say what `INSTALLED` means.
The help-dump tree and root completion SHALL list `doctor`. `gig role add doctor --by <tool>` SHALL
be refused (exit 1, nothing written) through the existing command-tree rule.

- **GIVEN** the built binary
- **WHEN** `gig help-dump`, `gig __complete ""` and `gig role add doctor --by t` run
- **THEN** the tree and the candidates include `doctor`, and the role add exits 1 with
  `"doctor" is a gig command and cannot be registered as a role`

#### R11: Docs with the code
`docs/site/skill.md` SHALL describe `gig doctor` and `INSTALLED` and stay within 150 lines;
`src/cmd/gig/skill.md` SHALL be its byte-identical copy (`just sync-skill`). `README.md` SHALL list
`gig doctor` and mention `INSTALLED`.

- **GIVEN** the repo after this change
- **WHEN** the skill and README tests run
- **THEN** both name `gig doctor`, the skill page has at most 150 lines and matches its embedded copy

### Process

#### R12: Tests first, through the binary
The failing tests SHALL be committed before the code they cover, in a commit whose message starts
with `test:`. Command tests SHALL run the built binary with `$HOME` in a temporary directory and
fake agent CLIs on a temporary `PATH`, and MUST NOT read or write the real `~/.config/gig/` or
`~/.local/state/gig/`.

- **GIVEN** the branch history after apply
- **WHEN** `git log` is read
- **THEN** a `test:` commit that adds the U7 tests precedes every commit that adds the code they cover

### Non-Goals

- `gig models` human form (U8) and `gig preset edit` (U9)
- Any change to how a role resolves, the lookup order, or the hook contract (stdin, timeout, answer)
- An `installed` field on `gig clis show`
- Changes in fab-kit or hexokit

### Design Decisions

#### Check logic lives in `internal/doctor`
**Decision**: A new package `src/internal/doctor` holds the report types (`Report`, `Check`,
`Here`, `HereSource`) and the functions that turn already-loaded inputs into checks. The command
loads the lookup context, resolves the roster and prints.
**Why**: Constitution VIII puts logic in `internal/`; the command already owns loading
(`loadLookup`) and the roster loop, so doctor resolves roles exactly as `gig who --all` does.
**Rejected**: Putting the checks in `src/cmd/gig/doctor.go` (logic in a command), or letting
`internal/doctor` load config itself (a second loading path beside `loadLookup`).
*Introduced by*: 261203-nmel-doctor-clis-installed-plain-descriptions

#### Installed is `launch.Find` on `start[0]`
**Decision**: `launch.Installed(def)` wraps `launch.Find(def.Name, def.Start)`; `gig clis` and
doctor both call it. `clis.Summary` carries the result, set by the command.
**Why**: One lookup for "would a launch find this binary"; `internal/clis` cannot import
`internal/launch` (launch imports clis).
**Rejected**: A second `exec.LookPath` call in `clis` or `doctor`, which could drift from the launch.
*Introduced by*: 261203-nmel-doctor-clis-installed-plain-descriptions

#### Hook records ride the existing run
**Decision**: `Set.Run` appends a record per asked hook to `hooks.Outcome`; `resolve.Outcome`
exposes them. A hook that was never started has no record, and doctor shows it as `not asked`.
**Why**: `Here` must say how the preset was picked without changing the cost of a lookup.
**Rejected**: A doctor-only run that asks every hook (extra processes, and a report that differs
from what a lookup did).
*Introduced by*: 261203-nmel-doctor-clis-installed-plain-descriptions

#### A failed check exits 1 after a success envelope
**Decision**: Doctor prints its report, then returns the silent exit-code error `main.go` already
uses for an agent's exit status, with code 1.
**Why**: The report is the result whether or not a check failed, as with `shll doctor --json`; an
error envelope would hide the checks.
**Rejected**: Returning an ordinary error (prints `gig: …` and, with `--json`, a second envelope).
*Introduced by*: 261203-nmel-doctor-clis-installed-plain-descriptions

## Tasks

### Phase 1: Failing tests (committed first)

- [x] T001 Update `src/cmd/gig/clis_test.go`: `INSTALLED` column order and `yes`/`no` with a fake binary on a temporary `PATH`; `installed` in `--json` plus every earlier field (`name`, `source`, `path` for a user definition, `description`, `extends` where set, `can`); `clis show` output has no `installed`; replace the `2.31.1` provenance assertion with the four plain descriptions and an assertion that each `src/internal/clis/shipped/*.yaml` keeps `fab 2.31.1` in a comment. Add a `CLIList` case to `src/internal/render/render_test.go` <!-- R1 --> <!-- R2 -->
- [x] T002 Add unit tests to `src/internal/hooks/hooks_test.go` for the per-hook records: each outcome kind (named, undefined, nothing to say, failed with each reason, timed out), run order, a hook after the winner not started and without a record, and `Winner`/`Undefined`/`Warnings` unchanged <!-- R9 -->
- [x] T003 Add `src/cmd/gig/doctor_test.go` running the binary: all-OK run (exit 0, only `OK` lines, summary, empty stderr); missing used CLI `FAIL` exit 1 and missing unused CLI `WARN` exit 0; unset `env` reference `FAIL` naming the variable and the value never printed when set (both forms); broken preset file, undefined `config.yaml` preset and missing hook binary each one `WARN`, exit 0; the three `Here` scenarios (silent hook with built-in marked, answering hook marked with source text, `timed out`) plus `not asked` after a winner; `--json` shape, the success envelope with exit 1 on a `FAIL`, `warnings: []`, no top-level `sources`; no discovery run and an identical file snapshot of `$HOME` (state directory still absent); `gig doctor extra` exit 2 with the error envelope under `--json`; no `$HOME` gives the config root `FAIL`, exit 1, `here: null` <!-- R3 --> <!-- R4 --> <!-- R5 --> <!-- R6 --> <!-- R7 --> <!-- R8 -->
- [x] T004 Extend the surface tests: `doctor` in `TestHelpDump_Envelope` and a root-help test in `src/cmd/gig/main_test.go`; `doctor` in `completionRootCommands` in `src/cmd/gig/complete_test.go`; `gig role add doctor --by t` refused in `src/cmd/gig/role_test.go`; skill page and README assertions for `gig doctor` and `INSTALLED` in `src/cmd/gig/main_test.go`; `clis` help mentions `INSTALLED` <!-- R10 --> <!-- R11 -->
- [x] T005 Run `just test`, confirm the new tests fail for the expected reason (missing command, column, field or record) and nothing else, then commit only the test files with a message starting `test:` <!-- R12 -->

### Phase 2: Core implementation

- [x] T006 [P] Rewrite the `description` of `src/internal/clis/shipped/{claude,codex,agy,kimi}.yaml` to the plain lines and move the provenance into leading YAML comments <!-- R2 -->
- [x] T007 Add `launch.Installed(def *clis.Definition) bool` in `src/internal/launch/launch.go` (wrapping `Find`), `Installed bool` (`json:"installed"`) on `clis.Summary` in `src/internal/clis/definition.go`, set it in `src/cmd/gig/clis.go`, and add the `INSTALLED` column to `render.CLIList` in `src/internal/render/render.go` <!-- R1 -->
- [x] T008 [P] Add the per-hook record to `hooks.Outcome` in `src/internal/hooks/hooks.go` (filled inside `Set.Run`, no extra process) and pass the records through `resolve.Outcome` in `src/internal/resolve/resolve.go` <!-- R9 -->
- [x] T009 Create `src/internal/doctor/` with the report types and the check builders (config root, CLI and env checks from the roster, user-file checks attributed by loader, `config.yaml`, `gig.yaml`, hooks, model cache via an access probe that creates nothing, failed roles) and the `Here` builder, with unit tests in the same package <!-- R4 --> <!-- R6 --> <!-- R8 -->
- [x] T010 Add the doctor renderer to `src/internal/render/render.go` (check lines through `columns`, summary line, `Here` section with the `*` mark) with a `render_test.go` case <!-- R5 --> <!-- R6 -->
- [x] T011 Add `src/cmd/gig/doctor.go` (`doctorCmd`: load the lookup, resolve the roster through the shared path in `lookup.go`/`roster.go`, build the report, print the human or JSON form, exit 1 through the silent exit-code error when a check failed) and register it in `newRootCmd` in `src/cmd/gig/main.go` <!-- R3 --> <!-- R7 -->

### Phase 3: Integration and edge cases

- [x] T012 Handle the degraded inputs in `src/cmd/gig/doctor.go` and `src/internal/doctor/`: no `$HOME` (config root `FAIL`, no `Here`), an unreadable config root, a role that fails to resolve (`role:<name>` `FAIL`, the rest still printed) <!-- R8 -->
- [x] T013 Write the help text: `doctor` `Short`/`Long`/`Example` with the read-only statement and exit codes, `doctor` in the root `Long` in `src/cmd/gig/main.go`, the meaning of `INSTALLED` in the `clis` `Long` in `src/cmd/gig/clis.go`; generalize the `exitCodeError` comment in `main.go` <!-- R10 -->

### Phase 4: Docs and finish

- [x] T014 Update `docs/site/skill.md` (describe `gig doctor` and `INSTALLED`, at most 150 lines by tightening existing lines), run `just sync-skill`, and update `README.md` (command list and the `gig clis` line) <!-- R11 -->
- [x] T015 Run `gofmt -l src`, `cd src && go vet ./...` and `just test` until clean, then commit the code and docs in one or more commits that follow the `test:` commit (`feat:` for code, `docs:` for docs-only) <!-- R12 -->

## Execution Order

- T001 to T005 come before every Phase 2 task (tests first; T005 is the `test:` commit)
- T007 blocks T009 (`launch.Installed`); T008 blocks T009 (hook records); T009 blocks T010 and T011
- T014 needs T011 (the skill page must not describe a command that does not exist)

## Acceptance

### Functional Completeness

- [ ] A-001 R1: `gig clis` prints `INSTALLED` between `SOURCE` and `DESCRIPTION` with `yes`/`no`, and `gig clis --json` entries carry boolean `installed` computed through `launch.Find`
- [ ] A-002 R2: The four shipped descriptions are the exact plain strings and each shipped YAML keeps its provenance in comments
- [ ] A-003 R3: `gig doctor [--json]` exists as a visible root command, takes no positional argument and exits 0, 1 or 2 as specified
- [ ] A-004 R4: Every check in the R4 table is reported, in order, with the specified status rule and JSON name
- [ ] A-005 R5: The human form is header-less check lines, the `N checks: X ok, Y warn, Z fail` summary, a blank line and `Here`
- [ ] A-006 R6: `Here` lists every hook, `config.yaml`, `gig.yaml` and the built-in in lookup order with the specified outcome texts and exactly one `*`
- [ ] A-007 R7: `gig doctor --json` prints the `{checks, here}` result in a schema-1 success envelope with `warnings: []` and no top-level `sources`
- [ ] A-008 R8: No `$HOME` and a role that fails to resolve are reported as `fail` checks without aborting the report
- [ ] A-009 R9: `hooks.Outcome` carries one record per asked hook and `resolve.Outcome` exposes them
- [ ] A-010 R10: `doctor` has help with the read-only statement and exit codes, appears in the root `Long`, the help-dump tree and root completion, and is refused as a role name
- [ ] A-011 R11: `docs/site/skill.md` (at most 150 lines, identical to `src/cmd/gig/skill.md`) and `README.md` describe `gig doctor` and `INSTALLED`

### Behavioral Correctness

- [ ] A-012 R1: Every field a `gig clis --json` entry carried before is still present with the same name and type, and `gig clis show` output is unchanged in both forms
- [ ] A-013 R9: `Set.Run` still stops at the first usable answer, starts no hook it did not start before, and returns the same `Winner`, `Undefined` and `Warnings`; existing hook and resolve tests pass unmodified
- [ ] A-014 R2: No test or doc still asserts the old provenance text in a description

### Scenario Coverage

- [ ] A-015 R4: Binary tests cover the missing used CLI (`FAIL`, exit 1), the missing unused CLI (`WARN`, exit 0), the unset `env` reference, and the three one-`WARN` cases (broken preset file, undefined `config.yaml` preset, missing hook binary)
- [ ] A-016 R6: Binary tests cover the silent hook with the built-in marked, the answering hook marked with its source text, `timed out`, and `not asked`
- [ ] A-017 R7: A binary test asserts the JSON shape field by field and the success envelope with exit 1 on a `FAIL`
- [ ] A-018 R3: A binary test proves zero discovery runs and an identical `$HOME` file snapshot after `gig doctor` in both forms
- [ ] A-019 R12: A `test:` commit adding the U7 tests precedes the commits that add the code, and no test touches the real `~/.config/gig/` or `~/.local/state/gig/`

### Edge Cases & Error Handling

- [ ] A-020 R8: With `$HOME` unset, `gig doctor` prints the config root `FAIL` and the summary, exits 1, and `--json` gives `here: null`
- [ ] A-021 R7: `gig doctor extra` exits 2, and with `--json` prints the usage error envelope
- [ ] A-022 R4: The model cache check creates no file or directory, and an absent cache directory is `ok`
- [ ] A-023 R4: A set-but-empty environment variable counts as unset, matching `launch.Env`

### Code Quality

- [ ] A-024 Pattern consistency: New code follows the naming and structure of the surrounding code (`xxxCmd()` constructors, `RunE` returning errors, renderers in `internal/render`, exit codes from `internal/toolkit`)
- [ ] A-025 No unnecessary duplication: The installed lookup, the roster resolution, the column renderer and the hook label reuse the existing helpers instead of new copies
- [ ] A-026 Readability over cleverness: Check builders are small, named functions; no function exceeds about 50 lines without a clear reason
- [ ] A-027 No magic strings: Status words, check names, outcome texts and source names are named constants
- [ ] A-028 Thin command: `src/cmd/gig/doctor.go` parses flags, loads, calls `internal/` and prints; the check logic is in `src/internal/doctor`

### Security

- [ ] A-029 R4: No environment variable value appears in any doctor output, human or JSON, stdout or stderr; only variable names do

## Notes

- Check items as you review: `- [x]`
- All acceptance items must pass before `/fab-continue` (hydrate)
- If an item is not applicable, mark checked and prefix with **N/A**: `- [x] A-NNN **N/A**: {reason}`

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Confident | The check logic is a new package `src/internal/doctor`; the command loads and prints | Constitution VIII; the intake names `internal/doctor` as the obvious home | S:60 R:85 A:85 D:75 |
| 2 | Confident | `launch.Installed(def)` wraps `launch.Find`; `clis.Summary.Installed` is set by the command | The Brief says to reuse the lookup `launch.Prepare` does; `clis` cannot import `launch` | S:70 R:90 A:85 D:75 |
| 3 | Confident | Hook records live on `hooks.Outcome` and are exposed on `resolve.Outcome`, outside the JSON `sources` | The Brief asks for a per-hook record in `internal/hooks` with the resolve path unchanged | S:70 R:85 A:80 D:70 |
| 4 | Confident | A failed check exits through the existing silent `exitCodeError` with code 1 | Intake row 15; the type already exits with a code and prints nothing | S:60 R:90 A:85 D:75 |
| 5 | Confident | Human display names are `config root`, `cli <name>`, `env <cli>`, `clis/`, `presets/`, `roles.d/`, `hooks.d/`, `config.yaml`, `gig.yaml`, `hook <name>`, `model cache`, `role <name>`; the JSON names are the R4 ids | The intake's example output uses these; JSON ids are intake row 10 | S:55 R:90 A:75 D:65 |
| 6 | Confident | A `config.yaml` the loader skipped (unreadable or malformed) is a `warn` on the `config.yaml` check, with the loader's text | The plan's check table gives `config.yaml` a WARN column only; the intake attributes `config.Machine.Warnings` to this check | S:55 R:90 A:75 D:70 |
| 7 | Confident | The apply worker makes the `test:` commit and the following code and docs commits itself; the orchestrator's boundary commit carries only what is left (the fab artifacts) | Rule 4 needs the order visible in history, as in U1 to U6 | S:65 R:80 A:80 D:75 |

| 8 | Confident | Attribute warnings from loading or flattening repository presets to `gig.yaml` | The check keeps the actual source visible and reserves `files:presets` for user files | S:65 R:90 A:85 D:65 |
| 9 | Certain | Keep the session's preset evidence when its CLI fails to resolve | Preset selection precedes CLI lookup, so the broken CLI does not prevent `Here` from explaining the preset | S:70 R:85 A:85 D:75 |
| 10 | Confident | Doctor uses `launch.Find` directly to get the installed executable's path from the same lookup that backs `launch.Installed` | The report includes the path and a second filesystem lookup is unnecessary | S:65 R:90 A:85 D:65 |

| 11 | Certain | Share state and cache directory paths through `internal/config` | The existing dependency test requires the doctor package to stay independent of model discovery | S:90 R:85 A:95 D:85 |

11 assumptions (2 certain, 9 confident, 0 tentative).
