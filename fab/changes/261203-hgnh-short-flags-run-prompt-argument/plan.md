# Plan: Short flags; a prompt argument for `gig run`

**Change**: 261203-hgnh-short-flags-run-prompt-argument
**Intake**: `intake.md`

> Step U4 of `/home/sahil/code/sahil87/gig/fab/plans/sahil/26-12-03-gig-quality-of-life.md`. Its
> Decisions, "Reference: the contracts → Flags, and the prompt argument", Rules and "Briefs → U4"
> bind this plan; where this plan and that file differ, that file wins. Scope is U4 only: no
> completion functions (U5), no `--effort` value warning (U6).

## Requirements

### CLI: Short flags

#### R1: `-p`, `-c`, `-m`, `-e` on `who`, `start` and `run`
`lookupRequest.addFlags` (`src/cmd/gig/lookup.go`) SHALL register `--preset`, `--cli`, `--model` and
`--effort` with the shorthands `-p`, `-c`, `-m` and `-e`. Each short form MUST behave exactly as its
long form in every pflag spelling (`-c x`, `-cx`, `-c=x`). `--json` and `--all` get no shorthand. No
other command gains a shorthand.

An empty attached value MUST also match the long form: on `who`, `start` and `run` (and through the
role shorthand), `-p=`, `-c=`, `-m=` and `-e=` SHALL behave exactly as `--preset=`, `--cli=`,
`--model=` and `--effort=` (an empty value, so no override), not as the literal value `=` that
pflag's shorthand parser gives that token. The token is treated this way only where pflag would read
it as that flag: before `--`, and not when it is the value of a preceding value-taking flag. Commands
that do not define these shorthands are not affected.

- **GIVEN** an empty config root
- **WHEN** `gig who -p=`, `gig who -c=`, `gig who -m=` and `gig who -e=` run, with and without `--json`
- **THEN** each equals the long-flag form with an empty value (`gig who --preset=` and so on): same
  stdout, stderr and exit code
- **AND** `gig who --all -p=` prints what `gig who --all --preset=` prints
- **AND** `gig start worker -m= -e=` gives the agent the argument list `gig start worker --model= --effort=` gives it
- **AND** `gig who --cli -c=` still reads `-c=` as the CLI name (the value of `--cli`)

- **GIVEN** an empty config root
- **WHEN** `gig who review -c codex -m gpt-5.6-sol -e xhigh -p claude-codex` runs, with and without
  `--json`
- **THEN** stdout, stderr and the exit code equal those of
  `gig who review --cli codex --model gpt-5.6-sol --effort xhigh --preset claude-codex`
- **AND** `gig who review -ccodex` and `gig who review -c=codex` equal `gig who review --cli codex`

- **GIVEN** a fake `codex` on `PATH`
- **WHEN** `gig start worker -p claude-codex` and `gig run worker -p claude-codex` run
- **THEN** the agent receives the argument list the long-flag forms give it

#### R2: `--all` keeps its rule for the short forms
`gig who --all` SHALL accept `-p` and SHALL refuse `-c`, `-m` and `-e` with the existing usage error
(`--all cannot be combined with a role, --cli, --model or --effort`, exit 2).

- **GIVEN** an empty config root
- **WHEN** `gig who --all -c codex` runs (and likewise `-m x`, `-e x`)
- **THEN** exit 2 with that message, stdout empty
- **AND** `gig who --all -p claude-codex` prints the roster with `PRESET` `claude-codex`

#### R3: The raw-argument scans treat the short forms as value-taking
`valueFlags` in `src/cmd/gig/main.go` SHALL contain `-p`, `-c`, `-m` and `-e` beside the four long
names, so `jsonRequested`, `unknownCommand` and (through it) `rewriteRoleArgs` skip the token after
one of these exact tokens. An attached spelling (`-cx`, `-c=x`, `--cli=x`) is one token and the token
after it MUST NOT be skipped. A shorthand cluster (`-hc x`) is not specially scanned.

- **GIVEN** an empty config root
- **WHEN** `gig who -c --json` runs
- **THEN** exit 1, stdout empty, stderr names `unknown CLI "--json"` (no envelope)
- **AND** `gig who -m --json`, `gig who -e --json` and `gig who -p --json` print no envelope either

- **GIVEN** an empty config root
- **WHEN** `gig bogus -c x` and `gig -c x bogus` run
- **THEN** each exits 2 with `unknown command "bogus" for "gig"`

- **GIVEN** `gig who -c=--json` or `gig who -c--json`
- **WHEN** it runs
- **THEN** `--json` is part of the CLI name: exit 1, stdout empty

- **GIVEN** `gig who -ccodex --json --bogus`
- **WHEN** it runs
- **THEN** the usage error is printed with a JSON error envelope (the token after `-ccodex` is not
  skipped)

#### R4: The role shorthand takes short flags
`gig <role>` SHALL accept the short flags before or after the role.

- **GIVEN** a fake `codex` on `PATH`
- **WHEN** `gig review -c codex -- --resume` and `gig -c codex review -- --resume` run
- **THEN** each starts Codex for `review` with `--resume` as the last argument, exactly as
  `gig start review --cli codex -- --resume` does

### CLI: Prompt argument for `gig run`

#### R5: Positional limits per command
`launchArgs` SHALL allow at most two positionals before `--` for `run` (the role, then the prompt)
and at most one for `start`. More is a usage error (exit 2) whose message keeps today's template
with the command's own limit: `accepts at most 2 arg(s) before --, received N` for `run`,
`accepts at most 1 arg(s) before --, received N` for `start`. One positional is always the role;
`gig run "do it"` stays today's invalid-role usage error with no added text. The role shorthand
stays start-only.

- **GIVEN** a fake agent and an open, never-written pipe as gig's stdin
- **WHEN** `gig run quick "a" "b"` runs
- **THEN** exit 2, stderr `gig: accepts at most 2 arg(s) before --, received 3`, stdout empty, no
  agent starts and the command returns (stdin not read)
- **AND** `gig start quick "a"` and `gig quick "a"` exit 2 with the `at most 1` message

#### R6: Delivery of a prompt argument
With a second positional, `gig run` SHALL deliver it as the prompt, as given (no trailing-newline
stripping, nothing added), and MUST NOT read gig's own stdin in any prompt mode:

| Definition's `prompt` | Agent argument list | Agent stdin |
|---|---|---|
| `stdin` | `run… extra…` | exactly the prompt bytes, then end of input |
| `argument` | `run… extra… <prompt>` | the null device |
| `flag:<name>` | `run… extra… <name> <prompt>` | the null device |

Presence is decided by the positional count: `gig run quick ""` is a given, empty prompt. Role
validation, the near-miss refusal, the lookup, `launch.Prepare`'s checks and their order, signal
forwarding, and the pass-through of the agent's stdout, stderr and exit code are unchanged. Delivery
logic lives in `src/internal/launch`; `run.go` only passes the value.

In `stdin` mode, feeding the prompt to the agent MUST NOT outlive the agent: once the agent process
has exited, gig SHALL return promptly with the agent's exit status even when the prompt was not
fully read and another process still holds the agent's stdin open. The prompt MUST NOT be written to
disk to achieve this.

- **GIVEN** a `stdin` definition whose agent starts a background helper that inherits stdin and
  sleeps, then exits 7 at once without reading stdin
- **WHEN** `gig run quick <a prompt larger than a pipe buffer, e.g. 96,000 bytes> --cli <fake>` runs
- **THEN** gig exits 7 well before the helper finishes (not after it), with no `gig:` line

- **GIVEN** a user CLI definition per prompt mode backed by the fake agent, `GIG_FAKE_EXIT=7`, and an
  open, never-written pipe as gig's stdin
- **WHEN** `gig run quick "do it" --cli <fake> -- --x` runs
- **THEN** for `stdin` the agent's argv is `--run --x` and its stdin is `do it` (no newline); for
  `argument` argv is `--run --x "do it"` and stdin is empty; for `flag:-p` argv is
  `--run --x -p "do it"` and stdin is empty
- **AND** gig exits 7 with the agent's stdout and stderr and no `gig:` line

- **GIVEN** an `argument` definition
- **WHEN** `gig run quick $'a\nb\n\n' --cli <fake>` runs
- **THEN** the last argument is `a\nb\n\n` unchanged
- **AND** `gig run quick "" --cli <fake>` passes one empty last argument

#### R7: Failures before delivery are unchanged
With a prompt argument, every failure that today precedes reading stdin SHALL still precede
delivery, with the same message, exit code and `--json` error envelope, and no agent starts.

- **GIVEN** a prompt argument
- **WHEN** `gig run sesion "x"` runs
- **THEN** exit 2, `unknown role "sesion"; did you mean "session"?`
- **AND** `gig run quick "x" --cli <a CLI with no run command>` exits 1 naming the CLI; each with
  `--json` prints the error envelope

#### R8: Piped and redirected stdin is unchanged
Without a prompt argument, `gig run` SHALL behave byte for byte as before for stdin that is not a
terminal: same delivery per mode, same trailing-newline stripping in `argument` and `flag:` modes,
and no extra stderr line.

- **GIVEN** stdin `hi\n` on a pipe
- **WHEN** `gig run quick --cli <fake>` runs
- **THEN** delivery is as before and stderr holds only the agent's output
- **AND** the same holds with stdin from a regular file and from `/dev/null`

### CLI: The stdin hint

#### R9: A hint when the prompt will come from a terminal
Without a prompt argument, when gig's stdin is a terminal, `gig run` SHALL print exactly
`reading the prompt from stdin; end with Ctrl-D` and a newline on stderr: a bare line (no `gig:` or
`warning:` prefix), in all three prompt modes, after every pre-launch check has passed and before
gig reads stdin or starts the agent. It MUST NOT print with a prompt argument, on any pre-launch
failure, or for `gig start`. Stdout is untouched and `--json` does not change it.

- **GIVEN** a prepared launch whose terminal check reports true and no given prompt
- **WHEN** the launch runs
- **THEN** the hint is the first thing written to stderr
- **AND** with a given prompt, or a terminal check reporting false, nothing is written by gig

#### R10: The terminal detector
The detector SHALL live in `src/internal/launch`, use only the standard library (`go.mod` unchanged),
and answer true only for an `*os.File` whose mode has `os.ModeCharDevice` and which is not the null
device (`os.SameFile` against a stat of `os.DevNull`). Any other reader, a stat error, a pipe, a
regular file and the null device answer false. It MUST have a unit test.

- **GIVEN** the read end of an `os.Pipe`, a regular temp file, an open `os.DevNull` and a
  `strings.Reader`
- **WHEN** the detector is asked about each
- **THEN** each answers false
- **AND** the mode-level rule answers true for a character device that is not the null device

### Docs: Help, skill page and README

#### R11: Help text
`gig who -h`, `gig start -h` and `gig run -h` SHALL list `-p, --preset`, `-c, --cli`, `-m, --model`
and `-e, --effort`, and each command's `Example` SHALL include a short-flag line. `run`'s `Use`
SHALL be `run [role] [prompt] [-- args...]`; its `Short` no longer says the prompt comes only from
stdin; its `Long` SHALL state the two prompt sources, that a prompt argument is passed as given and
stdin is then not read, the per-mode delivery, that a prompt argument requires naming the role, that
a prompt beginning with `-` goes on stdin, and the terminal hint; its `Example` SHALL begin with
`gig run quick "summarise the diff"` and keep a piped example. Examples stay after the flags. The
help-dump tree's shape is unchanged; the `run` node's usage is
`gig run [role] [prompt] [-- args...] [flags]`.

- **GIVEN** the built binary
- **WHEN** `gig run -h` runs
- **THEN** the usage line is `gig run [role] [prompt] [-- args...] [flags]`, the flags block lists
  the four shorthands, and the text names the prompt argument and the hint

#### R12: Skill page and README
`docs/site/skill.md` SHALL show the short forms in the `gig who` synopsis and say `run` takes the
prompt as a second argument or on stdin; `src/cmd/gig/skill.md` SHALL be regenerated with
`just sync-skill`; the bundle MUST stay within 150 lines (it is at 150 now, so the edit adds no
line). `README.md` SHALL say the same in the "Launching" bullet, name the short forms where it names
the override flags, and add `gig run quick "fix the typo"` to the examples while keeping the piped
line.

- **GIVEN** the built binary and the repo files
- **WHEN** the doc tests in `main_test.go` run
- **THEN** the skill page and README mention the prompt argument and a short flag, `gig skill`
  equals `docs/site/skill.md`, and `gig skill` is at most 150 lines

### Process

#### R13: Tests first, through the binary
The failing tests for R1 to R12 SHALL be committed before the code that makes them pass, in their own
commit whose subject starts `test:` (Constitution IX; operator plan Rule 4). Command tests run the
built binary with `$HOME` in a temp directory and the fake agents of `launch_test.go` first on a
temp `PATH` (Rule 5). No test touches the real `~/.config/gig/` or `~/.local/state/gig/`.

- **GIVEN** the branch history after apply
- **WHEN** `git log` is read
- **THEN** a `test:` commit containing only test files precedes the commit(s) that change non-test
  source, and the suite passes at HEAD

### Non-Goals

- Completion of flag values or roles (U5) and an `--effort` value warning (U6).
- A way to pass a prompt that begins with `-` as an argument.
- A hint or new wording for `gig run "do it"` (one positional that is not a valid role name).
- A binary test that drives the hint through a real terminal (needs a pseudo-terminal dependency).
- Any JSON field, schema change, or change in fab-kit or hexokit.

### Design Decisions

#### The terminal check is the file mode, with the null device excluded
**Decision**: `gig run` decides whether stdin is a terminal from `os.ModeCharDevice` on the stat of
stdin, and treats the null device as not a terminal by comparing with `os.SameFile` against
`os.DevNull`.
**Why**: No new dependency. The null device is a character device and is what a child gets from a
caller that sets no stdin, so without the exclusion non-interactive callers would see the hint.
**Rejected**: `golang.org/x/term` (a dependency for one line of stderr); a raw `ioctl` per platform
(platform constants for the same answer); `os.ModeCharDevice` alone (prints the hint for
`< /dev/null`).
*Introduced by*: 261203-hgnh-short-flags-run-prompt-argument

#### A prompt argument is a property of the prepared launch
**Decision**: `run.go` hands the optional prompt to the `launch.Launch` it prepared, and `Launch.Run`
chooses among three sources: a given prompt (read nothing), all of stdin (`argument` and `flag:`
modes), or stdin connected to the agent (`stdin` mode). The hint is printed inside `Run`, to the
stderr writer it already receives, guarded by the terminal check.
**Why**: Delivery already lives in `Launch.Run`; keeping the third source and the hint there keeps
the command thin (Constitution VIII) and lets a unit test cover the hint by substituting the
terminal check.
**Rejected**: building the argument list in `run.go` (duplicates `RunArgv` use and splits delivery
across two packages); a `--prompt` flag (a second spelling, ruled out by the operator plan).
*Introduced by*: 261203-hgnh-short-flags-run-prompt-argument

#### Positional limits are per command, in one helper
**Decision**: `launchArgs` takes the command's positional limit and returns the role, the optional
prompt and the passthrough arguments; `start` passes 1 and `run` passes 2.
**Why**: One place splits at `--` and words the usage error, so `start` and `run` cannot drift.
**Rejected**: a second helper for `run` (two copies of the `--` split).
*Introduced by*: 261203-hgnh-short-flags-run-prompt-argument

## Tasks

### Phase 1: Failing tests, committed first

- [x] T001 Add binary tests for the short flags in `src/cmd/gig/who_test.go` (short equals long in human and JSON form, attached spellings; extend `TestJSONFlagDetection` with `-c`, `-m`, `-e`, `-p` followed by `--json`, `-c=--json`, `-c--json`, and `-ccodex --json --bogus`; `gig bogus -c x` and `gig -c x bogus` in `TestUnknownCommandIsUsageError`), `src/cmd/gig/roster_test.go` (`--all` with `-c`/`-m`/`-e` exits 2, `-p` works), `src/cmd/gig/shorthand_test.go` (`gig review -c codex -- --resume`, `gig -c codex review -- --resume`) and `src/cmd/gig/launch_test.go` (`start`/`run` with short flags give the long-flag argv) <!-- R1 R2 R3 R4 -->
- [x] T002 Add binary tests for the prompt argument in `src/cmd/gig/launch_test.go`: the three modes with `openPipe` as gig's stdin and exit-code pass-through; "as given" (trailing newlines kept, empty prompt is one empty argument, `stdin` mode adds no newline); `gig run quick "a" "b"` exits 2 with the `at most 2` message and reads no stdin; `gig start quick "a"` exits 2; move the `run` half of the `{"a","b"}` and `{"a","b","--","c"}` cases of `TestStartRun_UsageErrors` to three positionals; `-- --flag` ordering in `argument` and `flag:-p` modes; near-miss role and no-`run` CLI with a prompt argument (plain and `--json`); piped, regular-file and `/dev/null` stdin print no hint <!-- R5 R6 R7 R8 -->
- [x] T003 Add unit tests in `src/internal/launch/` for the terminal detector (pipe, regular file, null device, non-file reader are false; the mode-level rule is true for a character device that is not the null device) and for the hint in `Launch.Run` (printed first on stderr when the terminal check is true and no prompt was given; absent with a given prompt or a false check) and for a given prompt's delivery per mode <!-- R6 R9 R10 -->
- [x] T004 Add help and doc tests in `src/cmd/gig/main_test.go`: `who -h`, `start -h`, `run -h` list the four shorthands; `run -h` usage line, prompt-argument text, hint text, examples after flags; help-dump `run` usage; skill page and README mention the prompt argument and a short flag <!-- R11 R12 -->
- [x] T005 Run `cd src && go test ./...`, confirm the new tests fail for the expected reasons (and that only they fail), then commit the test files alone with a subject starting `test:` <!-- R13 -->

### Phase 2: Core implementation

- [x] T006 In `src/cmd/gig/lookup.go` switch `addFlags` to `StringVarP` with `p`, `c`, `m`, `e` and update its comment; in `src/cmd/gig/main.go` add the four short tokens to `valueFlags` and update the comments on `valueFlags`, `jsonRequested` and `unknownCommand` <!-- R1 R2 R3 R4 -->
- [x] T007 In `src/internal/launch/` add the terminal detector, the hint text constant, the given-prompt field or setter on `Launch`, and the three-source logic in `Launch.Run` (`exec_unix.go`): given prompt reads nothing, uses `RunArgv` without `TrimPromptNewlines`, and gives the child a reader over the prompt (`stdin` mode) or a nil stdin; the hint prints before stdin is read or the child starts <!-- R6 R8 R9 R10 -->
- [x] T008 In `src/cmd/gig/lookup.go` give `launchArgs` the per-command positional limit and the optional prompt return; update `src/cmd/gig/start.go` (limit 1) and `src/cmd/gig/run.go` (limit 2, pass the prompt to the launch) <!-- R5 R6 R7 -->

### Phase 3: Help and docs

- [x] T009 Update help text: `run.go` `Use`, `Short`, `Long`, `Example`; a short-flag `Example` line in `who.go` and `start.go` <!-- R11 -->
- [x] T010 Update `docs/site/skill.md` (line-neutral), run `just sync-skill`, and update `README.md` <!-- R12 -->

### Phase 4: Verify and commit

- [x] T011 Run `gofmt -l src`, `cd src && go vet ./...` and `cd src && go test ./...`; all clean and green; commit the implementation and docs (not `fab/`) in one or more commits after the `test:` commit <!-- R13 -->

### Phase 5: Rework after review cycle 1

- [x] T012 Add failing binary tests, then commit them alone with a subject starting `test:`: in `src/cmd/gig/who_test.go` (and `roster_test.go`, `launch_test.go` as fits) the empty attached short values of R1 (`-p=`, `-c=`, `-m=`, `-e=` equal `--preset=`, `--cli=`, `--model=`, `--effort=` for `who` in human and JSON form, `who --all -p=`, `start`/`run` argv, and `--cli -c=` still reading `-c=` as a value); in `src/cmd/gig/launch_test.go` (or `src/internal/launch/exec_unix_test.go`) the early-exit case of R6 (agent exits 7 without reading a 96,000-byte prompt argument while a helper that inherited stdin sleeps; gig returns the 7 promptly) <!-- R1 R6 R13 --> <!-- rework: review cycle 1 must-fix 1 and 2 -->
- [x] T013 Make the empty attached short values behave as the long forms (R1). Keep it in one place and generic over the command's own shorthands rather than a hard-coded second flag list where practical (for example: before cobra parses, for the command cobra will run, a token `-X=` whose `X` is a shorthand of a value-taking flag of that command becomes `--<name>=`, skipping values of value-taking flags and everything after `--`). Commands without these shorthands keep their current errors <!-- R1 --> <!-- rework: review cycle 1 must-fix 1 -->
- [x] T014 In `src/internal/launch/exec_unix.go` make `stdin`-mode delivery of a given prompt end when the agent exits (R6): no copy that `cmd.Wait` must wait on after the process is gone, the agent's exit status preserved, nothing written to disk (for example an `os.Pipe` whose read end is the child's stdin and whose write side gig feeds and abandons once `Wait` returns) <!-- R6 --> <!-- rework: review cycle 1 must-fix 2 -->
- [x] T015 Correct the comment on `TestStartRun_UsageErrors` in `src/cmd/gig/launch_test.go` (`run` accepts a role and a prompt, `start` one role); run `gofmt -l src`, `cd src && go vet ./...` and `cd src && go test ./...`; all clean and green; commit the implementation (not `fab/`) after the T012 `test:` commit <!-- R13 --> <!-- rework: review cycle 1 nice-to-have -->

## Execution Order

- T012's `test:` commit precedes the T013 to T015 commit(s).
- T001 to T004 are written before any non-test source changes; T005 commits them alone.
- T007 blocks T008 (`run.go` uses the launch API).
- T010's `just sync-skill` runs after the last edit to `docs/site/skill.md`.

## Acceptance

### Functional Completeness

- [x] A-001 R1: `who`, `start` and `run` accept `-p`, `-c`, `-m`, `-e` in the spaced, attached and `=` spellings with results identical to the long forms, registered in `addFlags` only
- [x] A-002 R2: `gig who --all` refuses `-c`, `-m`, `-e` with the existing usage error and accepts `-p`
- [x] A-003 R3: `valueFlags` holds the four short tokens; `jsonRequested` and `unknownCommand` skip the token after an exact short token and do not skip after an attached spelling
- [x] A-004 R4: `gig review -c codex -- --resume` and `gig -c codex review -- --resume` start Codex for `review` with `--resume`
- [x] A-005 R5: `run` allows two positionals before `--`, `start` one; the usage messages carry each command's limit
- [x] A-006 R6: a prompt argument is delivered per the table, as given, with gig's stdin never read; the logic lives in `src/internal/launch`
- [x] A-007 R9: the hint text, stream, position (after pre-launch checks, before reading or starting) and conditions match the requirement
- [x] A-008 R10: the detector is in `src/internal/launch`, standard library only, excludes the null device, and has a unit test; `src/go.mod` is unchanged
- [x] A-009 R11: help for `who`, `start` and `run` shows the shorthands and a short-flag example; `run` help has the new `Use`, `Short`, `Long` content and examples
- [x] A-010 R12: skill page (canonical and embedded, identical, at most 150 lines) and README describe the prompt argument and the short forms

### Behavioral Correctness

- [x] A-011 R5: `gig run a b` is no longer a usage error; `TestStartRun_UsageErrors` uses three positionals for the `run` half of the two affected cases and still covers `start` with two
- [x] A-012 R8: without a prompt argument and with non-terminal stdin, `gig run` output and delivery are byte for byte what they were (existing `TestRun_PromptModes` and `TestRun_PromptNewlines` pass unmodified)
- [x] A-013 R3: `gig who -c --json` prints no envelope and reports `unknown CLI "--json"`

### Scenario Coverage

- [x] A-014 R1: a binary test compares short-flag and long-flag output for `who` (human and JSON) and argv for `start` and `run`
- [x] A-015 R6: a binary test covers the three prompt modes with an open pipe as gig's stdin and asserts argv, agent stdin and exit code
- [x] A-016 R7: binary tests cover a near-miss role and a CLI with no `run` command with a prompt argument, plain and with `--json`
- [x] A-017 R9: a unit test asserts the hint is written when the terminal check is true and not written with a given prompt or a false check
- [x] A-018 R11: tests assert the `run` usage line in `-h` and in the help-dump

### Edge Cases & Error Handling

- [x] A-019 R6: an empty prompt argument is one empty argument in `argument` mode; trailing newlines in a prompt argument are kept
- [x] A-020 R5: `gig run quick "a" "b"` exits 2 without reading an open stdin and without starting an agent; `gig quick "a"` stays a usage error
- [x] A-021 R8: stdin from a regular file and from `/dev/null` prints no hint
- [x] A-022 R3: `gig who -c=--json`, `gig who -c--json` and `gig who -ccodex --json --bogus` behave as specified
- [x] A-028 R1: `-p=`, `-c=`, `-m=` and `-e=` behave as `--preset=`, `--cli=`, `--model=` and `--effort=` on `who` (incl. `--all -p=`), `start` and `run`, covered by binary tests; a token that is the value of a preceding value-taking flag, or after `--`, is left alone
- [x] A-029 R6: in `stdin` mode a large prompt argument does not keep gig waiting after the agent has exited while another process holds its stdin; the exit status is the agent's; covered by a test; no prompt is written to disk

### Code Quality

- [x] A-023 Pattern consistency: new code follows the naming, error (`envelope.Usage`), comment and test-helper patterns of the surrounding files
- [x] A-024 No unnecessary duplication: `RunArgv`, `launchArgs`, `roleOf`, `addFlags` and the fake-agent helpers are reused; no second `--` split or flag registration exists
- [x] A-025 Readability: `Launch.Run` stays focused (the source choice is easy to follow; no function grows past ~50 lines without reason)
- [x] A-026 No magic strings: the hint text is one named constant used by code and tests' expectations are literal
- [x] A-027 R13: the `test:` commit precedes the implementation commits and contains only test files

## Notes

- Check items as you review: `- [x]`
- All acceptance items must pass before `/fab-continue` (hydrate)
- If an item is not applicable, mark checked and prefix with **N/A**: `- [x] A-NNN **N/A**: {reason}`

## Deletion Candidates

- None — this change adds new functionality without making existing code redundant.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Confident | The hint is printed inside `Launch.Run` to the stderr writer it receives, and the terminal check is substitutable for a unit test | Keeps the command thin and makes the positive case testable without a pseudo-terminal; the intake left the placement to the plan | S:55 R:90 A:80 D:70 |
| 2 | Confident | The detector and the hint constant live in `src/internal/launch` | The intake said "`src/internal/`"; launch is the only user | S:60 R:95 A:85 D:80 |
| 3 | Confident | `launchArgs` takes the limit as a parameter and returns the prompt | Smallest change to the one helper `start` and `run` share | S:60 R:95 A:85 D:75 |
| 4 | Confident | Unit tests in `src/internal/launch` that name the new API do not compile until T007; that counts as failing for the `test:` commit | Constitution IX asks for tests that fail before the code; the binary tests in `src/cmd/gig` compile and fail on behavior | S:55 R:90 A:75 D:70 |
| 5 | Certain | Memory files are updated at hydrate, not in apply | Pipeline stage ownership; operator plan Rule 9 is met within the same change | S:85 R:90 A:95 D:90 |

5 assumptions (1 certain, 4 confident, 0 tentative).
