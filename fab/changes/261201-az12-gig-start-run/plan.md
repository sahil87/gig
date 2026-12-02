# Plan: `gig start` and `gig run` (plan step G3)

**Change**: 261201-az12-gig-start-run
**Intake**: `intake.md`

## Requirements

### CLI: Shared launch surface

#### R1: `start` and `run` share `who`'s role and flags
`gig start [role]` and `gig run [role]` SHALL accept the same positional role (optional, default
`session`, validated with `roles.ValidName`, invalid → exit 2) and the same flags as `gig who`:
`--preset`, `--cli`, `--model`, `--effort`, `--json`. Resolution SHALL be identical to `gig who` for
the same role and flags (same preset selection, `--cli` re-derivation, warnings). At most one
positional argument may precede `--`; more is a usage error (exit 2). An unknown flag before `--` is a
usage error (exit 2). The role/flag parsing SHALL be shared by `who`, `start` and `run`, not copied.

- **GIVEN** an empty config root
- **WHEN** `gig start a b` runs
- **THEN** exit 2 with a usage message on stderr and nothing on stdout
- **AND** `gig start 'bad role'` and `gig run --bogus` also exit 2

#### R2: Extra arguments after `--`
Every argument after `--` SHALL be passed to the agent verbatim, appended after the resolved argv.
`--` with nothing after it is allowed. Tokens after `--` (including `--json`) are never interpreted
by gig.

- **GIVEN** a fake `codex` on `PATH`
- **WHEN** `gig start worker --preset claude-codex -- --foo` runs
- **THEN** the fake receives `--dangerously-bypass-approvals-and-sandbox -m gpt-6-astra -c model_reasoning_effort=high --foo`

#### R3: Nothing on gig's stdout before launch
On every path that launches the agent, gig SHALL write nothing to stdout. Warnings (unknown role,
`--effort ignored`, skipped files) go to stderr as `warning: <text>` before launch.

- **GIVEN** a fake agent that prints `hello` to stdout
- **WHEN** `gig run quick --cli fake` (or `gig start`) runs with an unregistered role or a warning
- **THEN** gig's stdout is exactly the fake's output and the warning is on stderr

#### R4: `--json` shapes only gig's own failures
With `--json` before `--`, any gig failure before the agent starts (usage error, unknown preset or
CLI, no headless form, binary not on `PATH`, unset env reference, no `$HOME`) SHALL print the schema-1
error envelope on stdout and `gig: <message>` on stderr (the existing `report()` path). A successful
launch prints nothing from gig on stdout, `--json` or not.

- **GIVEN** `--cli nope --json`
- **WHEN** `gig run --cli nope --json` runs
- **THEN** exit 1, stdout is `{"schema":1,"error":{"code":"operational",…}}`
- **AND** `gig run quick --cli fake --json` with a working fake prints only the fake's output

### Launch: `gig start`

#### R5: `start` replaces the process
`gig start` SHALL resolve the role, build argv = `command.start` + extra args, build the environment
(R9), look up `argv[0]` on the caller's `PATH` (R8), and replace the gig process with it via
`syscall.Exec`. The agent keeps gig's PID, stdin, stdout, stderr and working directory (gig never
changes directory). gig does not run the agent through a shell. A failing `Exec` is exit 1 naming the
OS error.

- **GIVEN** a fake `codex` that records `$$` and `pwd`
- **WHEN** the test spawns `gig start worker --preset claude-codex -- --foo` from directory D
- **THEN** the recorded `$$` equals the PID of the spawned process and `pwd` is D
- **AND** gig's exit code is the fake's exit code

#### R6: `start` honours one-launch overrides and the default role
`gig start` with no role SHALL launch the `session` decision; `--cli`, `--model` and `--effort` SHALL
change the argv exactly as they change `gig who`'s `command.start`.

- **GIVEN** a fake `claude` on `PATH`
- **WHEN** `gig start` runs with an empty config
- **THEN** the fake receives the session `start` arguments (`-n <dir> --model opus --effort high`, after `--permission-mode bypassPermissions`)

### Launch: `gig run`

#### R7: `run` delivers the prompt per the definition's `prompt` mode
`gig run` SHALL deliver the prompt read from stdin according to the resolved definition's `prompt`:

| `prompt` | argv | child stdin |
|---|---|---|
| `stdin` | `run… extra…` | gig's stdin, connected directly (streamed) |
| `argument` | `run… extra… <prompt>` | empty (`/dev/null`) |
| `flag:<name>` | `run… extra… <name> <prompt>` | empty (`/dev/null`) |

In `argument` and `flag:` modes gig SHALL read all of stdin and strip trailing newline characters
(`\n`, and `\r\n`) as `"$(cat)"` does, passing the rest as one argument; an empty prompt is passed as
an empty argument. The child's stdout and stderr SHALL be gig's (streamed, unmodified) and its working
directory the caller's. gig SHALL exit with the child's exit code; a child killed by a signal SHALL
make gig exit `128 + signal number`. The agent's own non-zero exit is not a gig failure: no `gig:`
line on stderr and no error envelope, even with `--json`.

- **GIVEN** three user definitions `fake-stdin`, `fake-arg`, `fake-flag` (prompt `stdin`, `argument`,
  `flag:-p`) whose fake binary records argv and stdin, prints `out` / `err`, and exits 7
- **WHEN** `printf 'do it\n' | gig run quick --cli <each> -- --x` runs
- **THEN** stdin mode: argv ends `--x`, recorded stdin is `do it\n`; argument mode: argv ends `--x`,
  `do it`; flag mode: argv ends `--x`, `-p`, `do it`
- **AND** gig's stdout is `out`, stderr contains `err`, exit code 7, no `gig:` line

#### R8: Pre-launch failures are exit 1 with actionable messages, before stdin is read
`gig run` SHALL fail with exit 1 when the resolved definition has no `run` command, naming the CLI:
`CLI "<cli>" cannot run headless (its definition has no run command)`. Both `start` and `run` SHALL
fail with exit 1 when `argv[0]` is not found on `PATH`, naming the CLI and the binary and pointing at
the user definition file: `CLI "<cli>" runs "<bin>", which is not on PATH; install it, or point
~/.config/gig/clis/<cli>.yaml at it`. In `run`, these checks and the env check (R9) SHALL happen
before stdin is read.

- **GIVEN** a user definition `nohead` with `start` and no `run`
- **WHEN** `gig run --cli nohead` runs
- **THEN** exit 1, stderr names `nohead`, stdout empty
- **GIVEN** a user definition `ghost` whose `start`/`run` binary does not exist
- **WHEN** `gig start --cli ghost` or `gig run --cli ghost` runs
- **THEN** exit 1, stderr names `ghost` and the binary, stdout empty

#### R10: Signals are forwarded while `run` waits
While the child runs, gig SHALL forward `SIGINT`, `SIGTERM`, `SIGHUP` and `SIGQUIT` it receives to the
child and SHALL NOT be terminated by them itself; it exits when the child exits, with R7's code.

- **GIVEN** a fake that traps `TERM`, records it and exits 0
- **WHEN** gig receives `SIGTERM` during `gig run`
- **THEN** the fake records the signal and gig exits with the fake's code

### Launch: environment

#### R9: `env` references resolved from the caller's environment
The child environment SHALL be the caller's environment plus, for each entry `NAME: "$OTHER"` of the
flattened definition's `env`, `NAME=<value of OTHER>`, overriding an existing `NAME`. gig SHALL add
nothing else. If any `OTHER` is unset or empty, gig SHALL exit 1 before launching with
`CLI "<cli>" needs $<OTHER> (for <NAME>), which is not set`, reporting the first missing entry in
sorted `NAME` order, and SHALL never print a value.

- **GIVEN** a user definition `fake-env` with `env: { AGENT_KEY: "$SOURCE_KEY" }` and `SOURCE_KEY=s3cret`, `AGENT_KEY=old` in the caller's env
- **WHEN** `gig start --cli fake-env` runs
- **THEN** the fake records `AGENT_KEY=s3cret`
- **AND** with `SOURCE_KEY` unset or empty: exit 1, stderr names `SOURCE_KEY` and `AGENT_KEY`, never `s3cret`, and the fake never runs

### Docs

#### R11: Help, skill page, README and help dump describe `start` and `run`
The root help SHALL list `start` and `run` and no longer say starting agents is not implemented.
`start`/`run` help SHALL state the default role, the shared lookup, `--` passthrough, the prompt modes
(run), exit codes, and that gig execs the CLI directly with no shell (a non-interactive caller that
needs rc exports runs gig under `$SHELL -i -c`), with `Example:` blocks. `docs/site/skill.md` and its
embedded copy (`just sync-skill`) and `README.md` SHALL describe both commands and drop "not
implemented yet" wording; the skill page stays within 150 lines. The help-dump test SHALL require
`start` and `run`.

- **GIVEN** the built binary
- **WHEN** `gig help-dump` and `gig --help` run
- **THEN** both list `start` and `run`; `gig skill` equals `docs/site/skill.md`

### Non-Goals

- Running the agent through the user's interactive shell — decided at intake (exec directly).
- Resume, supervision or anything after the agent starts (plan Non-goals).
- Context hooks (G4), role registration (G4), `gig models` (G5).
- Windows support — release targets are darwin/linux only.

### Design Decisions

#### Exec the agent directly, no shell
**Decision**: `gig start` `syscall.Exec`s the resolved argv; `gig run` starts it with `exec.Cmd`. No `$SHELL -i -c` wrap.
**Why**: CLI definitions are "argument lists with placeholders and no shell" (Constitution V); gig stays neutral about how its caller was launched (Constitution IV); a terminal user already has rc exports, and orchestrators that spawn from non-interactive contexts already wrap their launcher in the interactive shell.
**Rejected**: Always wrapping (rc latency and noise, assumes a POSIX `$SHELL`); an opt-in flag (surface no caller needs).
*Introduced by*: 261201-az12-gig-start-run

#### Unset env reference fails the launch
**Decision**: An `env` reference to an unset or empty variable is exit 1 before launch, naming both variables, never a value.
**Why**: An agent pointed at a second provider without its key boots unauthenticated or against the wrong endpoint; failing early with the variable's name is actionable (Constitution VII forbids printing values).
**Rejected**: Warn and skip `NAME` (the cause hides in a warning while the agent misbehaves).
*Introduced by*: 261201-az12-gig-start-run

#### Agent exit codes pass through silently
**Decision**: `gig run` exits with the agent's code (128+N for a signal) through a dedicated exit-code error that `main` turns into `os.Exit` without printing anything; `--json` shapes only gig's own pre-launch failures.
**Why**: stdout and the exit code belong to the agent; a `gig:` line or envelope would corrupt both.
**Rejected**: Reporting a non-zero agent exit as a gig operational error.
*Introduced by*: 261201-az12-gig-start-run

## Tasks

### Phase 1: Tests first (committed alone, message starting `test:`)

- [x] T001 Extend the test harness in `src/cmd/gig/main_test.go`: let `opts` override `PATH` (a temp `bin/` first), and add a helper that starts the binary and returns its PID alongside stdout/stderr/exit (for R5). Add fake-agent helpers in a new `src/cmd/gig/launch_test.go`: write a `#!/bin/sh` fake into a temp `bin/` that records argv one per line, `pwd`, `$$`, selected env vars and stdin into a record dir named by `GIG_FAKE_REC`, prints known stdout/stderr text and exits with `GIG_FAKE_EXIT`; plus a helper writing matching user definitions into `$HOME/.config/gig/clis/` <!-- R1 -->
- [x] T002 Write failing command tests in `src/cmd/gig/launch_test.go` for: R2/R5 (`gig start worker --preset claude-codex -- --foo` argv, cwd, PID equality, exit passthrough), R6 (default session role; `--cli`/`--model`/`--effort`), R7 (three prompt modes with extra args, trailing-newline strip, stdout/stderr/exit 7 passthrough, no `gig:` line), R8 (no `run` → exit 1 naming the CLI before stdin is read; binary not on PATH for start and run), R9 (env reference passed and overriding; unset and empty reference → exit 1 naming both, value never printed, fake never runs), R3 (stdout exactly the fake's output with a warning on stderr), R4 (`--json` failure envelope for start and run; successful `run --json` prints only agent output; `--json` after `--` reaches the agent), R1 (two positionals, invalid role, unknown flag → exit 2), R10 (SIGTERM forwarded during `run`) <!-- R1 -->
- [x] T003 Update `TestHelpDump_Envelope` in `src/cmd/gig/main_test.go` to require `start` and `run`; commit T001–T003 alone with a `test:` message and confirm the new tests fail <!-- R11 -->

### Phase 2: Core implementation

- [x] T004 Create `src/internal/launch/` (unix build constraint where `syscall` is used): `Env(base []string, refs map[string]string, getenv) ([]string, error)` for R9; `Argv` assembly for start and for run with prompt delivery per mode (R7, incl. trailing-newline strip); `Find(cli, argv0)` wrapping `exec.LookPath` with the R8 message; `Exec` (R5) and `Run` (child with streamed stdio, signal forwarding, 128+N mapping — R7/R10). Unit tests in `src/internal/launch/*_test.go` for env resolution, argv/prompt assembly and newline stripping <!-- R9 -->
- [x] T005 Share role and flag parsing: extract from `src/cmd/gig/who.go` a helper that registers `--preset/--cli/--model/--effort/--json`, parses the optional role (default `session`, `roles.ValidName`, at most one positional before `--`, splitting extra args via `cmd.ArgsLenAtDash()`), loads the context and resolves; switch `who` to it without changing its behavior <!-- R1 -->
- [x] T006 Add `src/cmd/gig/start.go` (`startCmd()`): resolve via T005, print warnings to stderr, then env → find → `launch.Exec`, with help text and examples <!-- R5 -->
- [x] T007 Add `src/cmd/gig/run.go` (`runCmd()`): resolve, warnings to stderr, refuse no-`run` definitions, env → find before reading stdin, then `launch.Run`; return a dedicated exit-code error carrying the agent's code <!-- R7 -->
- [x] T008 In `src/cmd/gig/main.go`: register `startCmd()` and `runCmd()`; make `main` exit silently with the code carried by the exit-code error (no `gig:` line, no envelope); update the root `Long` text <!-- R4 -->

### Phase 3: Integration & edge cases

- [x] T009 Run `just test` (all of `src/`), fix until green, including the R10 signal test and the `--json` envelope paths; check `gig start --help` / `gig run --help` text against the toolkit help standard (`shll standards` if available) <!-- R10 -->

### Phase 4: Docs

- [x] T010 Update `docs/site/skill.md` (describe `start`/`run`, drop "not implemented"/"until this page lists a start command" wording, keep ≤150 lines), run `just sync-skill`, and update `README.md` (move `gig start`/`gig run` out of "Still to come", describe them and the no-shell note) <!-- R11 -->

## Execution Order

- T001–T003 land first, in their own `test:` commit, before any implementation file changes.
- T004 and T005 precede T006–T008; T009 follows all code tasks; T010 can run after T008.

## Acceptance

### Functional Completeness

- [x] A-001 R1: `start` and `run` accept `[role]`, `--preset`, `--cli`, `--model`, `--effort`, `--json`, resolve exactly as `who`, and the parsing code is shared with `who`
- [x] A-002 R2: Arguments after `--` reach the agent verbatim, after the resolved argv
- [x] A-003 R5: `gig start` replaces the gig process (same PID) in the caller's directory with no shell
- [x] A-004 R6: `gig start` with no role launches `session`; overrides change the argv as in `who`
- [x] A-005 R7: `gig run` delivers the prompt in all three modes and passes stdout, stderr and exit code through
- [x] A-006 R9: Definition `env` references are resolved from the caller's environment and passed to the agent
- [x] A-007 R11: Root help, `start`/`run` help, `docs/site/skill.md` (synced), `README.md` and the help-dump test cover `start` and `run`

### Behavioral Correctness

- [x] A-008 R3: No byte from gig reaches stdout on a launch path; warnings are on stderr
- [x] A-009 R4: `--json` before `--` prints the error envelope only for gig's own pre-launch failures; agent failures print no envelope and no `gig:` line

### Scenario Coverage

- [x] A-010 R2: A test runs `gig start worker --preset claude-codex -- --foo` against a fake `codex` and asserts the exact argv and cwd
- [x] A-011 R7: Tests cover the stdin, argument and flag modes with extra args and a non-zero agent exit
- [x] A-012 R5: A test asserts the fake's `$$` equals the spawned gig PID
- [x] A-013 R10: A test sends SIGTERM to `gig run` and observes it at the fake

### Edge Cases & Error Handling

- [x] A-014 R8: `gig run` on a definition without `run` exits 1 naming the CLI, before stdin is read
- [x] A-015 R8: A binary missing from `PATH` exits 1 naming the CLI and binary, for both `start` and `run`
- [x] A-016 R9: An unset or empty `env` reference exits 1 naming both variables, never a value, and the agent never runs
- [x] A-017 R1: Two positionals, an invalid role and an unknown flag exit 2
- [x] A-018 R7: A signal-killed agent makes gig exit 128+N; trailing newlines are stripped in argument/flag modes only

### Code Quality

- [x] A-019 Pattern consistency: New commands follow the `xxxCmd() *cobra.Command` constructor pattern with logic in `src/internal/launch` (Constitution VIII)
- [x] A-020 No unnecessary duplication: `loadContext`, `resolve.Resolve`, `printWarnings`, `usageArgs`, `envelope` and `report()` are reused; role/flag parsing is not copied
- [x] A-021 Readability over cleverness: launch steps (resolve, env, find, exec/run) read in order, each a small named function
- [x] A-022 No god functions: no new function exceeds ~50 lines without reason
- [x] A-023 No magic strings: prompt modes, signal list and exit offsets are named constants or reuse `clis.Prompt*`
- [x] A-024 Tests first: a `test:` commit containing T001–T003 precedes every implementation commit, and every Brief behavior has a test (plan Rule 5, Constitution IX)

### Security

- [x] A-025 R9: No env value is printed in any message, warning or envelope; gig adds no variable beyond the definition's `env`

## Notes

- Check items as you review: `- [x]`
- All acceptance items must pass before `/fab-continue` (hydrate)
- If an item is not applicable, mark checked and prefix with **N/A**: `- [x] A-NNN **N/A**: {reason}`

## Deletion Candidates

- None — this change adds new functionality without making existing code redundant (the role/flag parsing `who` held inline was already moved into `src/cmd/gig/lookup.go` and removed from `who.go` in this change; the "not implemented" sentence in `docs/memory/cli/commands.md:11` is memory, which hydrate updates)

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Plan follows intake decisions verbatim: exec directly, unset env fails, `--json` errors only | Asked and answered at intake | S:95 R:80 A:90 D:90 |
| 2 | Confident | Trailing-newline stripping removes all trailing `\n` (and `\r\n`) in argument/flag modes only; stdin mode passes bytes untouched | Matches `"$(cat)"` which fab uses; stdin mode streams so nothing is altered | S:65 R:85 A:75 D:70 |
| 3 | Confident | Signal forwarding covers SIGINT, SIGTERM, SIGHUP, SIGQUIT | The usual terminal and supervisor signals; others keep default behavior | S:60 R:90 A:75 D:70 |
| 4 | Confident | Missing env reported for the first missing entry in sorted NAME order | Deterministic message for tests; one actionable fix at a time | S:60 R:95 A:80 D:70 |
| 5 | Confident | A dedicated exit-code error type carries the agent's code to `main`, bypassing `report()` | Keeps `RunE` returning errors (project convention) while staying silent | S:70 R:90 A:85 D:75 |
| 6 | Confident | `gig start` uses `exec.LookPath` on the caller's PATH; an `argv[0]` containing `/` is checked as a path | Standard Go semantics; keeps user definitions able to name absolute paths | S:70 R:90 A:85 D:80 |
| 7 | Confident | Help text/README are checked against toolkit standards via `shll standards` when available, else follow existing `who`/`preset` help style | Constitution Toolkit Standards; existing help already conforms | S:70 R:90 A:75 D:75 |

7 assumptions (1 certain, 6 confident, 0 tentative).
