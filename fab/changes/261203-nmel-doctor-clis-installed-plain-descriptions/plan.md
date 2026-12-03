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
The executable is the one a launch would run: `start` is substituted and its empty arguments
dropped exactly as a launch does it (the same `clis.Substitute`), and the first argument that is
left is looked up, which is not always the first one written. `gig clis` uses only values
it knows without a lookup: `{dir}` is the working directory's base name, `{role}` is `session`, and
`{model}` and `{effort}` are the definition's own `session` entry. `gig clis` MUST NOT load
presets, run a hook or resolve a role for this, and reads the working directory only when the
executable that survives substitution depends on `{dir}`; when that read fails, that definition is `installed: false`
and the command still succeeds. Doctor's `cli:<name>` check for a CLI that a role resolves to uses
that role's resolved `start` command; for a CLI no role uses it applies the `gig clis` rule.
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
included, through the lookup path `gig who --all` uses. A user directory (`clis/`, `presets/`,
`roles.d/`, `hooks.d/`) that exists and cannot be read is a `warn` on its `files:<dir>` check with
the read error; an absent directory is `ok`. A user directory that is a dangling symbolic link is not absent: it
is a `warn` with the read error. The same holds for `config.yaml`: a path that exists as a link or cannot be opened is a
`config.yaml` `warn` naming the path and the read error, and only a file that is not there at all
is "names none". A config root that is a dangling symbolic link is a
`config-root` `fail`, and a model cache directory that is one is a `model-cache` `warn`: neither
is "absent". These directory findings are doctor's alone; a lookup (`who`, `start`, `run`, the
roster) prints nothing new for them. A lookup also makes no filesystem call it did not make before
this change: telling a dangling link or an unreadable path from an absent one is extra probing
that only doctor does. Doctor takes those path diagnostics right after it loads the
configuration and before any hook runs, so what it reports about a path is what the load saw, not
what the path looks like after a hook has had time to run. That covers every path check in the table,
`config-root` and `model-cache` included; the display order does not change. A value of an environment variable MUST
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

- **GIVEN** any `gig doctor --json` run
- **WHEN** the raw JSON is read
- **THEN** every `here.sources` entry has the key `used` (an explicit `false` on the losers), a
  non-hook entry has no `name` key, and with no `$HOME` the key `here` is present with value `null`

- **GIVEN** a `FAIL` condition (R4's first scenario)
- **WHEN** `gig doctor --json` runs
- **THEN** stdout is one success envelope with the failing check in `result.checks`, stderr is
  empty, and the exit code is 1

#### R8: Degraded inputs
With no `$HOME`, doctor SHALL report `config-root` as `fail`, print the summary, omit `Here`
(`here: null` in JSON) and exit 1. With `$HOME` set and a working directory that cannot be read
(for example a removed one), doctor SHALL report a `working-directory` `fail` check with the
error, still report every check that does not need the directory (the config root, the
definitions' installed checks by the `gig clis` rule, the user files, `config.yaml`, the hooks and
the model cache), omit `Here` (`here: null`), and exit 1; with `--json` that is the success
envelope, not an error envelope. A role that fails to resolve SHALL become a `role:<name>` `fail`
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

#### Installed uses `launch.Find` after placeholder substitution
**Decision**: `gig clis` and doctor's unused-CLI check substitute the definition's session defaults.
For a used CLI, doctor checks the roster's resolved start arguments. Both forms use `launch.Find`,
and the listing sets the boolean on `clis.Summary`.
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

### Phase 5: Rework after review cycle 1

<!-- rework: review cycle 1 failed with seven must-fix findings; see .fab-dispatch/nmel/apply-continuation.md -->

- [x] T016 Failing tests first, in their own `test:` commit before any fix. In `src/cmd/gig/doctor_test.go` and `src/cmd/gig/clis_test.go`: an existing but unreadable `clis/`, `presets/`, `roles.d/` and `hooks.d/` each give a `files:<dir>` `warn` (skip when running as root) while an absent directory stays `ok`; a dangling symlink as the config root gives `config-root` `fail` and as the model cache directory gives `model-cache` `warn`; a definition whose `start[0]` holds a placeholder (`agent-{dir}`) with the substituted binary on `PATH` is `installed: true` in `gig clis --json` and `ok` in doctor, in agreement with `gig start`; the JSON assertions decode the raw envelope and check key presence (`used` present and `false` on losing sources, `name` absent on non-hook sources, `here` present and `null` with no `$HOME`); a lookup (`gig who`) prints no new warning for an unreadable user directory <!-- R1 --> <!-- R4 --> <!-- R7 --> <!-- R12 -->
- [x] T017 Make an unreadable user directory visible to doctor: the `clis`, `presets`, `roles` and `hooks` loaders keep a directory-read error (not-exist stays empty) where doctor can read it, without adding it to the warnings a lookup prints; `src/internal/doctor` reports it on the matching `files:<dir>` check <!-- R4 -->
- [x] T018 Substitute placeholders before the installed lookup: `launch.Installed` in `src/internal/launch/launch.go` and the CLI check in `src/internal/doctor/report.go` look up the executable a launch would, per the amended R1 <!-- R1 --> <!-- R4 -->
- [x] T019 Tell a dangling symlink from an absent path in `src/internal/doctor/files.go` (config root `fail`, model cache `warn`) <!-- R4 -->
- [x] T020 Replace the hard-coded check ids, display names, outcome texts and source names in `src/internal/doctor/` and `src/internal/render/render.go` with named constants, reusing existing ones (`config.MachineFile`, `presets.RepoFileName`, the resolve origin constants) where they exist <!-- R4 --> <!-- R6 -->
- [x] T021 In `docs/site/skill.md`, state the exception to the error contract: a failed doctor check exits 1 with the normal result envelope and empty stderr; keep the page at or under 150 lines and run `just sync-skill` <!-- R11 -->
- [x] T022 Run `gofmt -l src`, `cd src && go vet ./...` and `just test` until clean; commit the fixes after the T016 `test:` commit (`fix:` for code, `docs:` for docs-only) <!-- R12 -->

### Phase 6: Rework after review cycle 2

<!-- rework: review cycle 2 failed with two must-fix findings; R1 was revised (the cycle-1 wording made `gig clis` resolve a role); see .fab-dispatch/nmel/apply-continuation.md -->

- [x] T023 Failing tests first, in their own `test:` commit before any fix: `clis/`, `presets/`, `roles.d/` and `hooks.d/` as dangling symlinks each give a `files:<dir>` `warn` in doctor while `gig who` prints no new warning; `gig clis` and `gig clis --json` succeed with exit 0 from a working directory that has been removed (shipped definitions, absolute `PATH`), and a definition whose `start[0]` holds `{dir}` is `installed: false` there; with a recording hook registered and a definition whose `start[0]` is `agent-{dir}`, `gig clis` starts the hook zero times; `{role}`, `{model}` and `{effort}` in `start[0]` resolve to `session` and the definition's own `session` entry <!-- R1 --> <!-- R4 --> <!-- R12 -->
- [x] T024 Keep the read error for a user directory that is a dangling symlink (`src/internal/config/dir.go` and its callers) so doctor warns, with lookups still quiet <!-- R4 -->
- [x] T025 Rework the `gig clis` installed check in `src/cmd/gig/clis.go` to the revised R1: no `loadLookup`, no preset load, no hook, no role resolution; the working directory is read only when a `start[0]` holds `{dir}` and a failed read means `installed: false` for that definition. Remove the helpers this makes unused (for example `resolve.SessionStart` and `StartNeedsResolution`) unless doctor's unused-CLI check still needs a shared piece, and keep one substitution helper for both callers <!-- R1 -->
- [x] T026 Run `gofmt -l src`, `cd src && go vet ./...` and `just test` until clean; commit the fixes after the T023 `test:` commit <!-- R12 -->

### Phase 7: Rework after review cycle 3

<!-- rework: review cycle 3 failed with two must-fix findings; fix code; see .fab-dispatch/nmel/apply-continuation.md -->

- [x] T027 Failing tests first, in their own `test:` commit before any fix: in a directory named `sample`, `start: ['{model}', 'agent-{dir}']` with an empty model and `agent-sample` on `PATH` is `installed: true` in `gig clis --json` and not a `warn` in doctor; `start: ['-optional', '{model}', actual]` follows whatever `gig start` actually runs for it (assert against the launch, do not assume); `config.yaml` as a dangling symlink is a `config.yaml` `warn` with the path and the read error while an absent `config.yaml` stays `ok` and `gig who` prints nothing new; a `claude` found only through a `.` entry on `PATH` gives a doctor detail that carries `launch.Find`'s own reason <!-- R1 --> <!-- R4 --> <!-- R12 -->
- [x] T028 Make the installed check run the launch's own substitution (`clis.Substitute` over the whole `start`, then the first surviving argument) in `src/internal/clis/substitute.go`, `src/internal/launch/launch.go` and their callers, reading the working directory only when `start` holds `{dir}` <!-- R1 -->
- [x] T029 Keep the read error when `config.yaml` exists but cannot be opened (dangling symlink, permission) so doctor warns with the path and the error, with lookups unchanged; then audit every path doctor can call absent or `ok` (config root, the four user directories, `config.yaml`, the nearest `gig.yaml`, the model cache directory) and make sure each tells "not there" from "there but unreadable or dangling", adding a test in T027 for any case found <!-- R4 -->
- [x] T030 Carry `launch.Find`'s reason into the `cli:<name>` detail next to the affected roles in `src/internal/doctor/report.go` <!-- R4 -->
- [x] T031 Run `gofmt -l src`, `cd src && go vet ./...` and `just test` until clean; commit the fixes after the T027 `test:` commit <!-- R12 -->

### Phase 8: Manual rework after the review stopped

<!-- rework: the fourth review failed with two must-fix findings; the user chose "fix code, both" on 2026-12-03 -->

- [x] T032 Failing tests first, in their own `test:` commit before any fix: from a removed working directory, `start: ['agent-{dir}-{model}', 'actual']` with an empty session model and `actual` on an absolute `PATH` is `installed: true` in `gig clis --json`, while a definition whose surviving executable does hold `{dir}` is still `installed: false` there and the command exits 0; a unit test proves a lookup's loaders (`ReadOptionalDir` and the `config.yaml` and `gig.yaml` readers) make no `os.Lstat` probe on an ordinary missing path, for example by having the loaders take the probe only through a doctor-only entry point that the test can see is not called; doctor still warns for dangling `clis/`, `presets/`, `roles.d/`, `hooks.d/` and `config.yaml` (the existing tests keep passing) <!-- rework: review 4 findings 1 and 2 --> <!-- R1 --> <!-- R4 --> <!-- R12 -->
- [x] T033 Move the dangling-link and unreadable-path probes out of the shared loaders (`src/internal/config/dir.go`, `src/internal/config/machine.go`, `src/internal/presets/`, and the `clis`, `roles` and `hooks` loaders) into `src/internal/doctor`, so `who`, `start`, `run` and the roster make exactly the filesystem calls they made before this change and doctor does its own extra checks on the same paths <!-- rework: review 4 finding 2, src/internal/config/dir.go:24 --> <!-- R4 -->
- [x] T034 In `StartForInstallCheck` (`src/internal/clis/substitute.go`), decide whether the working directory matters from the substitution itself: substitute with a stand-in value for `{dir}` (a real directory name is never empty, so `{dir}` never drops an argument), take the first surviving argument, and read the working directory only if that argument holds the stand-in; a failed read then means `installed: false` for that definition only <!-- rework: review 4 finding 1, src/internal/clis/substitute.go:29 --> <!-- R1 -->
- [x] T035 Run `gofmt -l src`, `cd src && go vet ./...` and `just test` until clean; commit the fixes after the T032 `test:` commit <!-- R12 -->

### Phase 9: Manual rework after the fifth review

<!-- rework: the fifth review failed with one must-fix and one should-fix finding; the user chose "fix code" on 2026-12-03 -->

- [x] T036 Failing tests first, in their own `test:` commit before any fix: with a registered hook that, while it runs, removes dangling `clis/`, `config.yaml` and nested `gig.yaml` links, doctor still reports the `warn` for each (the state the load saw); with a hook that creates valid `clis/` and `config.yaml` entries while it runs, doctor reports no false missing-path warning. Rewrite the lookup-cost test in `src/internal/doctor/files_test.go` so it asserts on the filesystem calls a lookup actually reaches on the missing-path fixture, instead of scanning every declaration in five packages and exempting all of `gitTopLevel` <!-- rework: review 5, src/cmd/gig/doctor.go:63 and src/internal/doctor/files_test.go:31 --> <!-- R4 --> <!-- R12 -->
- [x] T037 In `src/cmd/gig/doctor.go` and `src/internal/doctor/report.go`, capture doctor's path diagnostics (the read-error classification for the four user directories and `config.yaml`, and the skipped `gig.yaml` path recheck) immediately after the configuration loads and before the roster is resolved, and build the report from that capture; ordinary lookups keep making no extra probe <!-- rework: review 5, src/cmd/gig/doctor.go:63 --> <!-- R4 -->
- [x] T038 Run `gofmt -l src`, `cd src && go vet ./...` and `just test` until clean; commit the fix after the T036 `test:` commit <!-- R12 -->

### Phase 10: Manual rework after the sixth review

<!-- rework: the sixth review failed with two must-fix findings; the user chose "fix both, skip re-review" on 2026-12-03 -->

- [x] T039 Failing tests first, in their own `test:` commit before any fix: with a hook that, while it runs, restores read permission on an execute-only config root and removes a dangling model cache link, doctor still reports `config-root` `fail` and `model-cache` `warn` and exits 1 (skip the permission half when running as root); from a removed working directory with `$HOME` set, `gig doctor` prints a `working-directory` `FAIL` line plus the checks that do not need the directory and exits 1, and `gig doctor --json` prints the success envelope with those checks and `here: null` (key present), not an error envelope <!-- rework: review 6, src/internal/doctor/report.go:70 and src/cmd/gig/doctor.go:61 --> <!-- R4 --> <!-- R7 --> <!-- R8 --> <!-- R12 -->
- [x] T040 Capture the `config-root` and `model-cache` checks before the first hook runs, with the other pre-hook path diagnostics, keeping the display order (`src/cmd/gig/doctor.go`, `src/internal/doctor/report.go`) <!-- rework: review 6, src/internal/doctor/report.go:70 --> <!-- R4 -->
- [x] T041 When the working directory cannot be read, report a `working-directory` `fail` check and keep every check that can still run, per the amended R8 (`src/cmd/gig/doctor.go`, `src/internal/doctor/`, the renderer's display name in `src/internal/render/render.go`); other commands keep their current error for an unreadable working directory <!-- rework: review 6, src/cmd/gig/doctor.go:61 --> <!-- R8 -->
- [x] T042 Run `gofmt -l src`, `cd src && go vet ./...` and `just test` until clean; commit the fixes after the T039 `test:` commit <!-- R12 -->

## Execution Order

- T001 to T005 come before every Phase 2 task (tests first; T005 is the `test:` commit)
- T007 blocks T009 (`launch.Installed`); T008 blocks T009 (hook records); T009 blocks T010 and T011
- T014 needs T011 (the skill page must not describe a command that does not exist)
- T016 (its `test:` commit) comes before T017 to T021; T022 is last
- T023 (its `test:` commit) comes before T024 and T025; T026 is last
- T027 (its `test:` commit) comes before T028 to T030; T031 is last
- T032 (its `test:` commit) comes before T033 and T034; T035 is last
- T036 (its `test:` commit) comes before T037; T038 is last
- T039 (its `test:` commit) comes before T040 and T041; T042 is last

## Acceptance

### Functional Completeness

- [x] A-001 R1: `gig clis` prints `INSTALLED` between `SOURCE` and `DESCRIPTION` with `yes`/`no`, and `gig clis --json` entries carry boolean `installed` computed through `launch.Find`
- [x] A-002 R2: The four shipped descriptions are the exact plain strings and each shipped YAML keeps its provenance in comments
- [x] A-003 R3: `gig doctor [--json]` exists as a visible root command, takes no positional argument and exits 0, 1 or 2 as specified *(Not re-reviewed: checked by the orchestrator with the full test suite and hand runs of the binary on 2026-12-03; review accepted by the user at this point, see Notes.)*
  - A hook that restores read permission to the config root changes the exit code from 1 to 0. See A-044.
- [x] A-004 R4: Every check in the R4 table is reported, in order, with the specified status rule and JSON name *(Not re-reviewed: checked by the orchestrator with the full test suite and hand runs of the binary on 2026-12-03; review accepted by the user at this point, see Notes.)*
  - The config-root and model-cache statuses can still change during a hook. See A-044.
- [x] A-005 R5: The human form is header-less check lines, the `N checks: X ok, Y warn, Z fail` summary, a blank line and `Here` *(Not re-reviewed: checked by the orchestrator with the full test suite and hand runs of the binary on 2026-12-03; review accepted by the user at this point, see Notes.)*
  - From a removed working directory with HOME set, doctor exits 1 with empty stdout. It omits the checks and summary.
- [x] A-006 R6: `Here` lists every hook, `config.yaml`, `gig.yaml` and the built-in in lookup order with the specified outcome texts and exactly one `*`
- [x] A-007 R7: `gig doctor --json` prints the `{checks, here}` result in a schema-1 success envelope with `warnings: []` and no top-level `sources` *(Not re-reviewed: checked by the orchestrator with the full test suite and hand runs of the binary on 2026-12-03; review accepted by the user at this point, see Notes.)*
  - From a removed working directory, stdout contains an operational error envelope without a result, and stderr contains the working-directory error.
- [x] A-008 R8: No `$HOME` and a role that fails to resolve are reported as `fail` checks without aborting the report
- [x] A-009 R9: `hooks.Outcome` carries one record per asked hook and `resolve.Outcome` exposes them
- [x] A-010 R10: `doctor` has help with the read-only statement and exit codes, appears in the root `Long`, the help-dump tree and root completion, and is refused as a role name
- [x] A-011 R11: `docs/site/skill.md` (at most 150 lines, identical to `src/cmd/gig/skill.md`) and `README.md` describe `gig doctor` and `INSTALLED`

### Behavioral Correctness

- [x] A-012 R1: Every field a `gig clis --json` entry carried before is still present with the same name and type, and `gig clis show` output is unchanged in both forms
- [x] A-013 R9: `Set.Run` still stops at the first usable answer, starts no hook it did not start before, and returns the same `Winner`, `Undefined` and `Warnings`; existing hook and resolve tests pass unmodified
- [x] A-014 R2: No test, help text, README or skill page still asserts the old provenance text in a description. `docs/memory/` is out of scope for this item: hydrate, the next stage of this change, rewrites `docs/memory/resolution/agent-cli-definitions.md` (intake, Affected Memory)

### Scenario Coverage

- [x] A-015 R4: Binary tests cover the missing used CLI (`FAIL`, exit 1), the missing unused CLI (`WARN`, exit 0), the unset `env` reference, and the three one-`WARN` cases (broken preset file, undefined `config.yaml` preset, missing hook binary)
- [x] A-016 R6: Binary tests cover the silent hook with the built-in marked, the answering hook marked with its source text, `timed out`, and `not asked`
- [x] A-017 R7: A binary test asserts the JSON shape field by field and the success envelope with exit 1 on a `FAIL`
- [x] A-018 R3: A binary test proves zero discovery runs and an identical `$HOME` file snapshot after `gig doctor` in both forms
- [x] A-019 R12: A `test:` commit adding the U7 tests precedes the commits that add the code, and no test touches the real `~/.config/gig/` or `~/.local/state/gig/`

### Edge Cases & Error Handling

- [x] A-020 R8: With `$HOME` unset, `gig doctor` prints the config root `FAIL` and the summary, exits 1, and `--json` gives `here: null`
- [x] A-021 R7: `gig doctor extra` exits 2, and with `--json` prints the usage error envelope
- [x] A-022 R4: The model cache check creates no file or directory, and an absent cache directory is `ok`
- [x] A-023 R4: A set-but-empty environment variable counts as unset, matching `launch.Env`

- [x] A-030 R4: An existing, unreadable user directory is a `warn` on its `files:<dir>` check with the read error, an absent one is `ok`, and a lookup prints no new warning for it
- [x] A-031 R1: With `start[0]` holding a placeholder, `gig clis` substitutes `{dir}`, `{role}` (`session`) and the definition's own `session` model and effort, and doctor's check for a used CLI uses the role's resolved `start` command
- [x] A-032 R4: A dangling symlink is a `config-root` `fail` at the config root and a `model-cache` `warn` at the model cache directory *(Not re-reviewed: checked by the orchestrator with the full test suite and hand runs of the binary on 2026-12-03; review accepted by the user at this point, see Notes.)*
  - Removing a dangling cache link during a hook hides its warning. See A-044.
- [x] A-033 R7: The JSON tests check key presence on the raw envelope: `used` on every source, no `name` on non-hook sources, `here: null` with no `$HOME`
- [x] A-034 R12: The rework tests were committed in a `test:` commit before the fixes they cover

- [x] A-035 R1: `gig clis` loads no preset, starts no hook and resolves no role; from a removed working directory it exits 0, and only a definition needing `{dir}` is `installed: false`
- [x] A-036 R4: A user directory that is a dangling symlink is a `warn` on its `files:<dir>` check, and a lookup prints no new warning for it
- [x] A-037 R12: The cycle-2 rework tests were committed in a `test:` commit before the fixes they cover

- [x] A-038 R1: The installed check looks up the first argument that survives the launch's own substitution, for `gig clis` and for doctor, and agrees with what `gig start` runs
- [x] A-039 R4: A `config.yaml` that exists but cannot be opened is a `config.yaml` `warn` with the path and read error; an absent one is `ok`; a lookup prints nothing new
- [x] A-040 R12: The cycle-3 rework tests were committed in a `test:` commit before the fixes they cover

- [x] A-041 R1: The working directory is read only when the executable that survives substitution depends on `{dir}`; from a removed directory every other definition is checked normally
- [x] A-042 R4: A lookup makes no filesystem call it did not make before this change; the dangling-link and unreadable-path probes run in doctor only, and doctor still reports every such path *(Not re-reviewed: checked by the orchestrator with the full test suite and hand runs of the binary on 2026-12-03; review accepted by the user at this point, see Notes.)*
  - The lookup fixture passes with four directory reads, one file read, three candidate stats and three git marker checks. Doctor still loses the root and cache diagnostics in A-044.
- [x] A-043 R12: The manual-rework tests were committed in a `test:` commit before the fixes they cover

- [x] A-044 R4: Doctor's path diagnostics are taken after loading and before any hook runs; a path changed while a hook runs neither hides a warning nor creates a false one *(Not re-reviewed: checked by the orchestrator with the full test suite and hand runs of the binary on 2026-12-03; review accepted by the user at this point, see Notes.)*
  - With all four executables installed, an execute-only config root and a dangling cache link, a no-op hook gives a root failure, a cache warning and exit 1. A hook that restores root read permission and removes the link gives two OK checks and exit 0. Both probes run in `doctor.Build` after the roster.
- [x] A-045 R12: The fifth-review rework tests were committed in a `test:` commit before the fix they cover

- [x] A-046 R4: `config-root` and `model-cache` are captured before the first hook runs and keep their place in the display order *(Not re-reviewed: checked by the orchestrator with the full test suite and hand runs of the binary on 2026-12-03; review accepted by the user at this point, see Notes.)*
- [x] A-047 R8: From an unreadable working directory doctor reports a `working-directory` `fail`, keeps the checks that do not need the directory, gives `here: null` and exits 1 with the success envelope under `--json` *(Not re-reviewed: checked by the orchestrator with the full test suite and hand runs of the binary on 2026-12-03; review accepted by the user at this point, see Notes.)*
- [x] A-048 R12: The sixth-review rework tests were committed in a `test:` commit before the fixes they cover *(Not re-reviewed: checked by the orchestrator with the full test suite and hand runs of the binary on 2026-12-03; review accepted by the user at this point, see Notes.)*

### Code Quality

- [x] A-024 Pattern consistency: New code follows the naming and structure of the surrounding code (`xxxCmd()` constructors, `RunE` returning errors, renderers in `internal/render`, exit codes from `internal/toolkit`)
- [x] A-025 No unnecessary duplication: The installed lookup, the roster resolution, the column renderer and the hook label reuse the existing helpers instead of new copies
- [x] A-026 Readability over cleverness: Check builders are small, named functions; no function exceeds about 50 lines without a clear reason
- [x] A-027 No magic strings: Status words, check names, outcome texts and source names are named constants
- [x] A-028 Thin command: `src/cmd/gig/doctor.go` parses flags, loads, calls `internal/` and prints; the check logic is in `src/internal/doctor`

### Security

- [x] A-029 R4: No environment variable value appears in any doctor output, human or JSON, stdout or stderr; only variable names do

## Notes

- Check items as you review: `- [x]`
- All acceptance items must pass before `/fab-continue` (hydrate)
- If an item is not applicable, mark checked and prefix with **N/A**: `- [x] A-NNN **N/A**: {reason}`
- **Merged early, continued as a follow-on.** The user merged PR #20 on 2026-12-03 while rework cycle 3 was running. That merge (`8465f07` on `main`) holds the first apply output only: the commits `7079daa`, `4ded3a6`, `06e8412` and the first fab commit. The user asked for the rest to go in a follow-on pull request. From here the change continues on the branch `261203-nmel-doctor-clis-installed-plain-descriptions-followup`, rebased onto that merge, so the diff against `main` is the three rework cycles plus hydrate. Review still judges the whole U7 change as it stands in the tree.
- **Third manual rework, and review accepted by the user (2026-12-03).** The sixth review confirmed the fifth review's finding closed and failed on two more must-fix findings: `src/internal/doctor/report.go:70` — the `config-root` and `model-cache` checks still ran after the roster's hooks, so a hook changing those paths mid-run changed the result; and `src/cmd/gig/doctor.go:61` — with `$HOME` set and the working directory removed, doctor abandoned every check and `--json` gave an error envelope. Asked how to close this out after six reviews that each found a narrower case, the user chose "fix both, skip re-review": Phase 10 (T039 to T042) carries the fixes, the orchestrator verifies them with `gofmt`, `go vet` and the full test suite, and review is then recorded as accepted by the user without a seventh review. Outcome: the fixes are `e6af02c` (tests) and `8680fb8`; `gofmt`, `go vet` and an uncached `go test ./...` pass; hand runs of the built binary in a temporary home confirmed the all-OK report, the `INSTALLED` column, a missing used CLI as `FAIL` with exit 1, the JSON shape, and the removed-working-directory report (`working-directory` `fail`, the other checks kept, `here: null`, success envelope). One wrinkle seen and left as is: without a working directory the roster is unknown, yet a missing CLI's line still ends "No role here uses it".
- **Second manual rework (2026-12-03).** The fifth review confirmed the two findings below are closed and failed on one new must-fix: `src/cmd/gig/doctor.go:63` — doctor classified read errors and rechecked skipped `gig.yaml` paths after the roster's hooks had run, so a path changed during a hook could hide a warning or create a false one. It also asked for the lookup-cost test in `src/internal/doctor/files_test.go:31` to be scoped to calls a lookup reaches. The user chose "fix code"; Phase 9 (T036 to T038) carries both.
- **Manual rework (2026-12-03).** After the review stopped, the user chose "fix code, both" for the two open findings below; Phase 8 (T032 to T035) carries them.
- **Review stopped after three rework cycles (2026-12-03).** The fourth review failed with two must-fix findings, and the rework budget (`fab/project/code-review.md`, 3 cycles) is spent, so nothing below was fixed: (1) `src/internal/clis/substitute.go:29` — from a removed working directory, `gig clis` reports `installed: false` for `start: ['agent-{dir}-{model}', 'actual']` with an empty session model, although the launch drops the first argument and runs `actual`; the directory should be read only when it can affect the surviving executable. (2) `src/internal/config/dir.go:24` — an ordinary lookup now calls `os.Lstat` after each missing-path error (eight extra calls for one `gig who session --json` in the reviewer's case) only so doctor can tell a dangling link from an absent path; the Brief requires the resolve path to keep its cost, so those probes belong in doctor.
- **A-019, recorded as it happened.** The `test:` commit `7079daa` holds the tests for every behavior in the U7 Brief's list. The `feat:` commit `4ded3a6` also added 111 lines of tests with the code they cover: `src/internal/doctor/report_test.go` (78 lines), a `Doctor` case in `src/internal/render/render_test.go` (22 lines) and 11 lines of extra loader-warning assertions in `src/cmd/gig/doctor_test.go`. That breaks operator plan Rule 4 for those tests. The history has not been rewritten: moving them into an earlier commit after the fact would show an order that did not happen. **The user accepted this deviation on 2026-12-03** (asked during rework cycle 1; they chose "accept and record" over splitting the commit or stopping at review). Review treats A-019 as accepted for commit `4ded3a6` and still checks that no test touches the real `~/.config/gig/` or `~/.local/state/gig/`. The rework (Phase 5) commits its tests first; A-034 checks that.

- **Resolve-path cost.** A coverage-instrumented `gig who session --json` from `repo/a/b` with an empty home and no `gig.yaml` executed the additional `os.Lstat` at `src/internal/config/dir.go:24` eight times. Four calls checked optional directories, one checked `config.yaml`, and three checked for `gig.yaml`. The pre-U7 loaders used the original read or stat result for each of those paths. The operator’s U7 Brief requires preserving lookup cost.

- **Manual rework verification.** Both regression tests failed before commit `e4ae574` and passed with the fixes in `b952cb8`. In the same nested-repository fixture, the coverage-instrumented lookup made zero dangling-path probes and three git marker checks. Doctor made eight dangling-path probes and retained its warnings for dangling and unreadable paths.

- **Second manual rework verification.** The two hook regression tests failed before commit `6396200` and passed with `f044325`. The coverage fixture recorded four directory reads, one file read, three candidate stats and three git marker checks during `gig who`.

- **Third manual rework verification.** All three regression tests failed before the fixes, including executable changes by a hook. The tests are in `e6af02c` and the fixes are in `8680fb8`. The lookup coverage fixture, full suite and vet passed, and the synced skill page is 150 lines.

## Deletion Candidates

- `src/internal/models/cache.go:26` — `models.StateDir` forwards directly to `config.StateDir`. Its callers in model discovery and its tests can use the shared function directly.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Confident | The check logic is a new package `src/internal/doctor`; the command loads and prints | Constitution VIII; the intake names `internal/doctor` as the obvious home | S:60 R:85 A:85 D:75 |
| 2 | Confident | `launch.Installed` wraps `launch.Find` for the definition’s substituted start arguments, and the command sets `clis.Summary.Installed` | This reuses the executable lookup from `launch.Prepare` and the inputs specified by R1 | S:70 R:90 A:85 D:75 |
| 3 | Confident | Hook records live on `hooks.Outcome` and are exposed on `resolve.Outcome`, outside the JSON `sources` | The Brief asks for a per-hook record in `internal/hooks` with the resolve path unchanged | S:70 R:85 A:80 D:70 |
| 4 | Confident | A failed check exits through the existing silent `exitCodeError` with code 1 | Intake row 15; the type already exits with a code and prints nothing | S:60 R:90 A:85 D:75 |
| 5 | Confident | Human display names are `config root`, `cli <name>`, `env <cli>`, `clis/`, `presets/`, `roles.d/`, `hooks.d/`, `config.yaml`, `gig.yaml`, `hook <name>`, `model cache`, `role <name>`; the JSON names are the R4 ids | The intake's example output uses these; JSON ids are intake row 10 | S:55 R:90 A:75 D:65 |
| 6 | Confident | A `config.yaml` the loader skipped (unreadable or malformed) is a `warn` on the `config.yaml` check, with the loader's text | The plan's check table gives `config.yaml` a WARN column only; the intake attributes `config.Machine.Warnings` to this check | S:55 R:90 A:75 D:70 |
| 7 | Confident | The apply worker makes the `test:` commit and the following code and docs commits itself; the orchestrator's boundary commit carries only what is left (the fab artifacts) | Rule 4 needs the order visible in history, as in U1 to U6 | S:65 R:80 A:80 D:75 |
| 8 | Confident | Attribute warnings from loading or flattening repository presets to `gig.yaml` | The check keeps the actual source visible and reserves `files:presets` for user files | S:65 R:90 A:85 D:65 |
| 9 | Certain | Keep the session's preset evidence when its CLI fails to resolve | Preset selection precedes CLI lookup, so the broken CLI does not prevent `Here` from explaining the preset | S:70 R:85 A:85 D:75 |
| 10 | Confident | Doctor uses `launch.Find` directly to get the installed executable's path from the same lookup that backs `launch.Installed` | The report includes the path and a second filesystem lookup is unnecessary | S:65 R:90 A:85 D:65 |
| 11 | Certain | Share state and cache directory paths through `internal/config` | The existing dependency test requires the doctor package to stay independent of model discovery | S:90 R:85 A:95 D:85 |
| 12 | Certain | The list reads the working directory only when `start` contains `{dir}` and substitution can change its first argument | A literal non-flag executable survives argument dropping, so a directory value used only by later arguments cannot affect the installed check | S:90 R:85 A:90 D:90 |
| 13 | Certain | Doctor's unused-CLI check shares definition-only substitution with the CLI list | R1 specifies the same rule for both, while the roster supplies resolved commands for used CLIs | S:90 R:85 A:90 D:85 |
| 14 | Confident | Doctor fails a used CLI check if any distinct executable is missing, grouping affected roles by executable | A single check per definition can identify exactly which launches would fail | S:70 R:85 A:85 D:70 |
| 15 | Confident | `gig clis` substitutes the entire `start` using the working directory, the `session` role and the definition's own session entry | The amended R1 specifies definition-only input, and full substitution determines which argument becomes the executable | S:60 R:85 A:80 D:70 |
| 16 | Confident | When substituting an executable template, an empty model or effort follows the existing empty-argument drop rule | The shared substitution can expose a later literal executable, as in the existing listing fixture | S:60 R:85 A:85 D:70 |
| 17 | Confident | Report each unusable `gig.yaml` path encountered before the nearest regular file | The existing search can still load a regular ancestor, and the doctor check can identify the skipped paths without changing ordinary lookup output or preset precedence | S:65 R:90 A:85 D:70 |
| 18 | Confident | Use a Go source-structure test to check for additional link probes in the lookup loaders | The test allows the existing git marker probe and runs without syscall tracing or injectable I/O | S:65 R:90 A:85 D:70 |
| 19 | Confident | Keep original directory and machine read errors and reuse the repository candidate walk in doctor | Doctor can distinguish missing paths from dangling links and inspect skipped repository paths with the same search boundary | S:80 R:80 A:85 D:70 |
| 20 | Certain | Compare the first surviving argument with two different nonempty directory values | Both substitutions apply the launch argument drop rules, and literal text matching either value cannot trigger a directory read | S:90 R:85 A:85 D:80 |
| 21 | Confident | Count filesystem calls in the covered source blocks of a built `gig who` run | The missing-path fixture includes the three expected git marker checks and allows changes in code the lookup never reaches | S:80 R:80 A:90 D:60 |
| 22 | Certain | Capture the loader-backed configuration checks immediately after the shared load | The report can use the completed checks in display order after the roster runs | S:100 R:90 A:95 D:90 |
| 23 | Confident | Have the registered fixture hooks perform the path mutations | The shell hooks change the paths during roster resolution without relying on timing between processes | S:65 R:85 A:90 D:65 |
| 24 | Certain | Capture configuration, cache and executable path results before roster resolution | Doctor can render the captured checks in their existing order after the roster selects the preset | S:95 R:85 A:90 D:80 |
| 25 | Confident | Probe definition defaults and the existing resolver’s candidate commands for every usable preset when hooks are registered | A hook can select any loaded preset. Probes share results for the same CLI and executable pair | S:80 R:75 A:90 D:65 |
| 26 | Certain | Use the shared loaders without a repository search when the working directory is unavailable | Doctor can report the independent checks from R8, including definition defaults, and keep the working-directory failure next to the config-root check | S:90 R:85 A:90 D:85 |
| 27 | Confident | Omit roster-dependent environment checks when the working directory is unavailable | Their failure severity depends on knowing whether any role uses the CLI | S:65 R:90 A:85 D:70 |

27 assumptions (8 certain, 19 confident, 0 tentative).
