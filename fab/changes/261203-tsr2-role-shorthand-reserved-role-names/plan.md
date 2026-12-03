# Plan: Role shorthand `gig <role>`; reserved role names

**Change**: 261203-tsr2-role-shorthand-reserved-role-names
**Intake**: `intake.md`

> The operator plan binds this change:
> `/home/sahil/code/sahil87/gig/fab/plans/sahil/26-12-03-gig-quality-of-life.md` (Decisions,
> "Reference: the contracts → Role shorthand" and "→ Names", Rules, "Briefs → U3"). Where this plan
> and that one differ, that one wins. Scope is U3 only.

## Requirements

### CLI: Role shorthand

#### R1: `gig <role>` runs `gig start <role>`
When the first positional token of the command line is a known role (shipped or registered) and is
not a reserved name (R3), gig SHALL run exactly what the same command line runs with `start` typed
as its first argument. The first positional token is found exactly as `unknownCommand` in
`src/cmd/gig/main.go` finds it, both halves of its rule: (a) when cobra's own search
(`root.Find`) resolves a subcommand from the command line, the line belongs to that command and is
left untouched, with no token and no registry read; (b) otherwise flags are skipped, the value of a
value-taking flag (`valueFlags`) is skipped, and the search stops at `--`. Half (a) is what keeps a
command line that works today working when a flag's value happens to be a role name. The word
`start` comes from the registered start command's `Name()`, not a second literal. Cobra installs
its completion-request command (`__complete`, alias `__completeNoDesc`) only during `Execute`, so
for half (a) the early search MUST also resolve those two names as commands (for example hidden
placeholder commands added for the search and removed after it); a line cobra will dispatch to its
completion command is never rewritten. The rewrite
happens before cobra dispatches, by handing
the rewritten list to the root with `SetArgs`; `report` keeps reading the raw arguments. `start` is
placed at the front of the argument list, so a flag written before the role still reaches `start`.
All five shipped roles and every registered role qualify. No command is added per role.

- **GIVEN** a fake `claude` on `PATH` and an empty config root
- **WHEN** `gig review` and `gig start review` each run in the same directory with the fake told to
  exit 7
- **THEN** the agent's arguments, its working directory and gig's exit code are the same for both

- **GIVEN** a fake `codex` on `PATH`
- **WHEN** `gig review --cli codex -- --resume` and `gig --cli codex review -- --resume` run
- **THEN** each starts codex with
  `--dangerously-bypass-approvals-and-sandbox -m gpt-5.6-sol -c model_reasoning_effort=xhigh --resume`

- **GIVEN** `gig role add triage --by t` has run
- **WHEN** `gig triage` runs
- **THEN** it starts what `gig start triage` starts

- **GIVEN** a fake `claude` on `PATH`
- **WHEN** `gig --json review` runs
- **THEN** it behaves as `gig start --json review` (the agent starts)

- **GIVEN** an empty config root
- **WHEN** `gig --by review role add widget` runs
- **THEN** exit 0 and `widget` is registered for the tool `review`, as on the base branch; no
  `start` is added

- **GIVEN** an empty config root
- **WHEN** `gig --version review __complete ""` and `gig --version review __completeNoDesc ""` run
- **THEN** each answers as on the base branch (exit 0, a completion directive line), with no `start`
  added and no agent started

- **GIVEN** a user CLI `ghost` whose `start` names a binary that does not exist
- **WHEN** `gig review --cli ghost --json` runs
- **THEN** stdout, stderr and the exit code equal those of `gig start review --cli ghost --json`
  (exit 1, the error envelope)

#### R2: The shorthand is start only
The shorthand SHALL always mean `start`. gig MUST NOT inspect stdin to choose between `start` and
`run`.

- **GIVEN** a fake `claude` on `PATH`
- **WHEN** `gig quick` runs with `hi\n` on stdin
- **THEN** the agent's arguments are those of `gig start quick` and the agent receives `hi\n` on its
  own stdin

#### R3: Commands win; reserved names are never rewritten
A first token that is a reserved name SHALL NOT be rewritten, whatever `roles.d` holds. The reserved
names are computed by one function from the root command tree: the name and aliases of every root
command, hidden ones included, after cobra's default `help` and `completion` commands are added
(`InitDefaultHelpCmd`, `InitDefaultCompletionCmd`), plus cobra's completion-request names
`cobra.ShellCompRequestCmd` and `cobra.ShellCompNoDescRequestCmd`. No list of gig's own command
names is written out by hand.

- **GIVEN** a hand-written `roles.d/t.yaml` registering `models`
- **WHEN** `gig models` runs
- **THEN** it prints the models table and starts no agent, and `gig start models` resolves and
  starts the registered role

- **GIVEN** a hand-written `roles.d/t.yaml` registering `help`, `completion` and `__complete`
- **WHEN** `gig help`, `gig completion zsh` and `gig __complete ""` run
- **THEN** each behaves as the command does today and no agent starts

#### R4: The registry is read before dispatch, fail-open and only when needed
The rewrite SHALL learn the known roles from `config.Root()` and `roles.Load`. When `$HOME` is
missing or `roles.d` cannot be read, the known roles are the shipped five, and `start` then reports
the real error as it does today. The registry SHALL be read before dispatch only when there is a
first positional token and it is not a reserved name. On the rewrite path this early load prints no
warning; `start`'s own lookup prints each loading warning once.

- **GIVEN** `$HOME` is unset
- **WHEN** `gig review` runs
- **THEN** stderr and the exit code (1) equal those of `gig start review`

- **GIVEN** `$HOME` is unset
- **WHEN** `gig triage` runs
- **THEN** exit 2, `unknown command "triage" for "gig"`

- **GIVEN** a `roles.d/broken.yaml` that does not parse and a fake `claude`
- **WHEN** `gig review` runs
- **THEN** the skipped-file warning appears on stderr exactly once and the agent starts

#### R5: A first word that is neither stays an unknown command
A first positional token (found per R1) that is neither a reserved name nor a known role SHALL
remain a usage error (exit 2) through the existing `unknownCommandError` path, for both of its callers (`runRoot` and the
root flag-error handler). No worker fallback is reached and no agent, hook or preset selection
runs. The registry's loading warnings SHALL be printed to stderr as `warning: <text>` before the
error.

- **GIVEN** nothing registered and a fake `claude` on `PATH`
- **WHEN** `gig triage` runs
- **THEN** exit 2, stderr is exactly `gig: unknown command "triage" for "gig"`, stdout is empty and
  the agent never starts

- **GIVEN** a `roles.d/broken.yaml` that does not parse
- **WHEN** `gig triage` runs
- **THEN** stderr is the `warning: skipping <path>: …` line followed by the unknown-command error,
  exit 2

- **GIVEN** a fake `claude` on `PATH`
- **WHEN** `gig review extra` runs
- **THEN** exit 2 with `start`'s `accepts at most 1 arg(s) before --, received 2`

Scope: R5 governs command lines in which cobra finds no command. A line in which cobra's search
does find one is that command's, by R1 half (a). `gig --json typo start` is such a line: cobra reads
it as `gig start --json typo`, on the base branch and after this change alike, and `start` applies
its own unknown-role rules (U2's near-miss refusal, else the worker fallback). The shorthand adds
no new way to reach the worker fallback: it only ever adds `start` in front of a known role. Making
gig's scan overrule cobra there needs the arity of every flag, which is the scan U4 reworks; it is
not changed here.

Scope: cobra answers the root's own `-h`/`--help` and `-v`/`--version` before any command error is
raised, on the base branch and after this change alike. `gig sesion --help` prints the root help
and `gig sesion --version` prints the version, both exit 0; R5 does not change that, and tests pin
it. With a known role, `gig review --help` is `gig start review --help` (R1). The docs MUST NOT say
an unknown first word is "always" an error; they say it is a usage error and never a worker lookup.

#### R6: Unknown-command suggestions draw on known roles
`commandSuggestionCandidates` SHALL return the visible root commands alphabetically, then the
shipped roles alphabetically (`orchestrator`, `quick`, `review`, `session`, `worker`), then the
registered roles alphabetically, leaving out any registered role whose name is reserved.
`suggest.Nearest` keeps the earliest candidate on a tie. Unknown subcommands of `preset`, `hook` and
`role` are unchanged.

- **GIVEN** an empty config root
- **WHEN** `gig sesion` runs
- **THEN** exit 2, `unknown command "sesion" for "gig"; did you mean "session"?`; with `--json` the
  `usage` envelope carries the same message

- **GIVEN** `triage` registered
- **WHEN** `gig triag` runs
- **THEN** exit 2, `unknown command "triag" for "gig"; did you mean "triage"?`

- **GIVEN** a registered role `whx`
- **WHEN** `gig wh` runs
- **THEN** the suggestion is `who` (a command wins a tie with a role)

- **GIVEN** a registered role `aession`
- **WHEN** `gig bession` runs
- **THEN** the suggestion is `session` (a shipped role wins a tie with a registered one)

- **GIVEN** a hand-written `roles.d/t.yaml` registering `help-dump`
- **WHEN** `gig help-dum` runs
- **THEN** the message is `unknown command "help-dum" for "gig"` with no suggestion

### Role registration: reserved names

#### R7: `gig role add` refuses a gig command name
`roles.Add` SHALL refuse a role whose name is reserved (R3) with the operational error
`"<name>" is a gig command and cannot be registered as a role` (exit 1; with `--json` the error
envelope, code `operational`) and write nothing. The reserved names are passed in from
`src/cmd/gig/role.go`, computed from `cmd.Root()`; `src/internal/roles` MUST NOT import cobra. The
refusal applies to every `add`, including a repeat `add` of a name already in the tool's file.

- **GIVEN** an empty config root
- **WHEN** `gig role add run --by t` runs
- **THEN** exit 1, stderr `gig: "run" is a gig command and cannot be registered as a role`, and no
  `roles.d` directory exists; the same for `help-dump`, `help`, `completion` and `__complete`

- **GIVEN** a hand-written `roles.d/t.yaml` registering `models`
- **WHEN** `gig role add models --by t` runs
- **THEN** exit 1 and the file's bytes are unchanged

#### R8: An existing command-named registration stays a registered role
Reading, listing, resolving and removing SHALL be unchanged for a role whose name is reserved:
`roles.Load` neither skips it nor warns, `gig role ls` and the roster list it,
`gig who|start|run <name>` resolve it as registered, `gig role rm <name> --by <tool>` removes it,
and adding a different role to the same tool file succeeds.

- **GIVEN** a hand-written `roles.d/t.yaml` registering `models`
- **WHEN** `gig who models --json` runs
- **THEN** exit 0, `registered: true`, no warning

- **GIVEN** the same file
- **WHEN** `gig role add triage --by t` then `gig role rm models --by t` run
- **THEN** both exit 0 and the file ends up registering only `triage`

### Help and docs

#### R9: Help documents the shorthand and the refusal
The root `Long` SHALL say that `gig <role>` starts the agent for a known role, the same as
`gig start <role>`, and that a word that is neither a command nor a known role is an error. The root
SHALL gain an `Example` block that includes `gig review`. `gig start` `Long` SHALL name the
shorthand. `gig role` and `gig role add` `Long` SHALL say gig command names cannot be registered,
and `role add`'s exit-code line SHALL list it under 1. The help-dump tree's shape SHALL NOT change:
no role name is a node.

- **GIVEN** the built binary
- **WHEN** `gig -h` runs
- **THEN** stdout names `gig <role>` and `gig start <role>` and shows `gig review` under Examples,
  after the flags

- **GIVEN** the built binary
- **WHEN** `gig help-dump` runs
- **THEN** no root child is named `session`, `orchestrator`, `worker`, `review` or `quick`

#### R10: The skill page and README describe both, within the standards
`docs/site/skill.md` SHALL describe the shorthand, that commands win, that an unknown first word is
never resolved as a worker, and that a gig command name cannot be registered, while staying at or
under 150 lines; `src/cmd/gig/skill.md` SHALL be refreshed with `just sync-skill`. `README.md` SHALL
show the shorthand in its Commands block and Launching bullet and state the command-name refusal in
its roles bullet. The README's "There is no release yet" / "Once there is a release" wording is left
alone.

- **GIVEN** the repo
- **WHEN** the skill budget and drift tests run
- **THEN** they pass, and the page mentions `gig <role>`

### Process

#### R11: Tests first, through the binary
The failing tests SHALL be written and committed before the code that makes them pass, in a commit
of their own whose message starts `test:` (Constitution IX; operator plan Rule 4). Command tests run
the built binary with `$HOME` at a temporary directory and fake agents on a temporary `PATH`
(operator plan Rule 5). No JSON field is added, renamed or retyped (Rule 8).

- **GIVEN** the branch history after apply
- **WHEN** `git log` is read
- **THEN** a `test:` commit containing only test files precedes the first commit that changes
  non-test Go code for this change

### Non-Goals

- `gig help <role>`, short flags (U4), completion of role names (U5), any change to `who`, `run`,
  the resolver, hooks or presets.
- A cobra command per role; any change to the help-dump tree's shape.
- Any change in fab-kit or hexokit.

### Design Decisions

#### The shorthand is an argument rewrite, not a command per role
**Decision**: Before cobra dispatches, gig adds `start` to the front of the argument list when the first positional token is a known role and not a reserved name.
**Why**: `start` then supplies every flag, error and exit code, and the help-dump tree does not vary with a machine's `roles.d`.
**Rejected**: A cobra command per role makes the published command tree depend on local registrations. Inserting `start` immediately before the role breaks `gig --json review`, because cobra's command search takes the token after a valueless flag the root lacks as that flag's value.
*Introduced by*: 261203-tsr2-role-shorthand-reserved-role-names

#### Reserved names come from the command tree
**Decision**: One function lists every root command name and alias, hidden ones included, with cobra's `help`, `completion` and completion-request names, and serves the rewrite, `gig role add` and the suggestion candidates.
**Why**: A command added later is reserved without an edit, and a role can never take over `gig help` or shell completion.
**Rejected**: A hand-kept list of command names drifts. Skipping command-named roles on read would drop a registration that still resolves through `gig start <name>`.
*Introduced by*: 261203-tsr2-role-shorthand-reserved-role-names

## Tasks

### Phase 1: Failing tests, committed first

- [x] T001 Add `src/cmd/gig/shorthand_test.go` with binary tests for the shorthand: `gig review` equals `gig start review` (argv, pwd, exit code 7); every shipped role starts; `--resume` passthrough with `--cli codex` after and before the role; a registered role; `gig --json review`; missing-binary `--json` parity via a `ghost` user CLI; `echo hi | gig quick` stays interactive; reserved tokens stay commands with a hand-written `roles.d` (`models`, `help`, `completion`, `__complete`); no-`$HOME` parity for `gig review` and exit 2 for `gig triage`; a loading warning printed once on the rewrite path; `gig review extra` is `start`'s usage error <!-- R1 R2 R3 R4 -->
- [x] T002 In `src/cmd/gig/shorthand_test.go` and `src/cmd/gig/names_test.go`, add the unknown-first-word tests: `gig triage` unregistered (exact message, no agent, no warning), the loading warning before the error, and the suggestion rows (`sesion` now suggests `session`, replacing the U2 row; `sesion --json`; `triag` with `triage` registered; command wins a tie; shipped role wins a tie; a hand-registered `help-dump` is never suggested) <!-- R5 R6 -->
- [x] T003 In `src/cmd/gig/role_test.go` and `src/internal/roles/registry_test.go`, add the reserved-name tests: `gig role add` of `run`, `help-dump`, `help`, `completion`, `__complete` (exit 1, message, `--json` envelope `operational`, nothing written); repeat add of a pre-existing `models` leaves the bytes unchanged; `who models --json` is registered with no warning; adding another role and `role rm models` work; the unit test for `roles.Add` with a reserved name <!-- R7 R8 -->
- [x] T004 In `src/cmd/gig/main_test.go`, add help and docs tests: `gig -h` describes the shorthand and shows `gig review` under Examples after the flags; `gig start -h` names it; `gig role -h` and `gig role add -h` name the command-name refusal; the skill page and README describe the shorthand and the refusal; `TestHelpDump_Envelope` asserts no shipped role name is a root child <!-- R9 R10 -->
- [x] T005 Run `cd src && go test ./...`, confirm the new tests fail (or do not compile) for the expected reasons and the existing ones are otherwise unaffected, then commit only the test files with a message starting `test:` <!-- R11 -->

### Phase 2: Core implementation

- [x] T006 Add `src/cmd/gig/shorthand.go`: the reserved-names function over the root command (R3), the known-roles lookup with the shipped fallback (R4), and the argument rewrite; split the first-positional-token scan out of `unknownCommand` in `src/cmd/gig/main.go` so both use it; call the rewrite from `main()`/`newRootCmd` and pass the result to `root.SetArgs` while `report` keeps the raw arguments <!-- R1 R2 R3 R4 -->
- [x] T007 In `src/cmd/gig/main.go`, make the unknown-command path role-aware: `commandSuggestionCandidates` appends shipped then registered roles (reserved names excluded), `unknownCommandError`'s two callers print the registry's loading warnings before the error, and the registry loaded for the rewrite is reused rather than read twice <!-- R5 R6 -->
- [x] T008 In `src/internal/roles/registry.go`, give `Add` the reserved-name refusal (a parameter; no cobra import), and in `src/cmd/gig/role.go` pass the reserved names from `cmd.Root()` <!-- R7 R8 -->

### Phase 3: Help and docs

- [x] T009 Update help text: root `Long` and a new root `Example` in `src/cmd/gig/main.go`; one sentence in `gig start` `Long` (`src/cmd/gig/start.go`); `gig role` and `gig role add` `Long` and the `role add` exit-code line (`src/cmd/gig/role.go`) <!-- R9 -->
- [x] T010 Update `docs/site/skill.md` within the 150-line budget (Commands bullet, "Context hooks and roles", "Errors and exit codes"), run `just sync-skill`, and update `README.md` (Commands block, Launching bullet, roles bullet) <!-- R10 -->
- [x] T011 Run `gofmt -l src`, `cd src && go vet ./... && go test ./...` until clean, then commit the code with a `feat:` message and the docs with a `docs:` message (the `test:` commit from T005 stays first) <!-- R11 -->

### Phase 4: Rework cycle 1 (review findings)

- [x] T012 In `src/cmd/gig/shorthand_test.go`, add binary tests, committed first as `test:`: `gig --by review role add widget` on an empty config root exits 0 and registers `widget` for the tool `review` (the regression the review found); `gig --about review role add widget --by t` likewise exits 0; and a pin for R5's scope, `gig --json typo start`, behaving byte-for-byte as `gig start --json typo` does (same agent arguments, stderr and exit) <!-- rework: review must-fix 2, regression for a flag value that is a role name --> <!-- R1 R5 -->
- [x] T013 In `src/cmd/gig/shorthand.go` and `src/cmd/gig/main.go`, find the rewrite's token with `unknownCommand(root, args)` (the `root.Find` guard included) instead of the bare flag scan, so a line in which cobra finds a command is never rewritten and never reads the registry; keep `reservedCommandNames`' `InitDefault*` calls ahead of that search so `gig help` and `gig completion` are found; take the inserted word from the start command's `Name()` (pass it in from `newRootCmd`) <!-- rework: review must-fix 2 and 3 --> <!-- R1 R3 R4 -->
- [x] T014 Run `gofmt -l src`, `cd src && go vet ./... && go test ./...` until clean and commit the fix with a `fix:` message (after T012's `test:` commit) <!-- rework: review cycle 1 --> <!-- R11 -->

### Phase 5: Rework cycle 2 (review findings)

- [x] T015 In `src/cmd/gig/shorthand_test.go`, add binary tests, committed first as `test:`: `gig --version review __complete ""` and `gig --version review __completeNoDesc ""` exit 0 with a completion directive line and start no agent (the regression the second review found); `gig sesion --help` prints the root help with exit 0 and `gig sesion --version` prints the version with exit 0 (pins of R5's scope); `gig review --help` prints `gig start`'s help <!-- rework: review cycle 2 must-fix 1 and 2 --> <!-- R1 R5 -->
- [x] T016 In `src/cmd/gig/shorthand.go`, make the early command search resolve cobra's completion-request names (`cobra.ShellCompRequestCmd`, `cobra.ShellCompNoDescRequestCmd`) as commands, so such a line is left to cobra with no registry read; and in `src/cmd/gig/main.go` fold `firstPositionalArg` back into `unknownCommand`, its only caller <!-- rework: review cycle 2 must-fix 2 and the deletion candidate --> <!-- R1 R4 -->
- [x] T017 In `docs/site/skill.md` replace "An unknown first word is always a usage error." with wording that does not say "always" (a usage error, never a worker lookup), keep the page at or under 150 lines, run `just sync-skill`; then `gofmt -l src`, `cd src && go vet ./... && go test ./...` until clean, and commit the fix with a `fix:` message after T015's `test:` commit <!-- rework: review cycle 2 must-fix 1 --> <!-- R5 R10 R11 -->

## Execution Order

- T001–T004 before T005; T005 (the `test:` commit) before any of T006–T010.
- T006 before T007 (T007 reuses the registry and token scan T006 introduces).
- T012 (its `test:` commit) before T013.
- T015 (its `test:` commit) before T016 and T017.
- T003's unit test for `roles.Add` will not compile until T008 changes the signature; that is the
  expected failure for that package in T005.

## Acceptance

### Functional Completeness

- [x] A-001 R1: `gig <role>` starts what `gig start <role>` starts for every shipped role and for a registered role, with the same agent arguments, working directory and exit code
- [x] A-002 R1: `start` is added at the front of the argument list via `root.SetArgs`, and `report` still scans the raw arguments for `--json`
- [x] A-003 R2: the shorthand never becomes `run`; no code inspects stdin to choose
- [x] A-004 R3: one function computes the reserved names from the root command tree (names, aliases, hidden commands, cobra's `help`, `completion`, `__complete`, `__completeNoDesc`), with no hand-written list of gig's commands
- [x] A-005 R4: the known roles come from `config.Root()` and `roles.Load`, fall back to the shipped five, and are read before dispatch only when cobra finds no command and the first positional token is not a reserved name; `gig --by review role add widget` reads no registry and adds no `start`; neither does a line cobra dispatches to its completion-request command
- [x] A-006 R5: on a line in which cobra finds no command, an unknown first word is exit 2 through `unknownCommandError` from both callers, with no worker fallback; `gig --json typo start` is unchanged from the base branch (cobra reads it as `gig start --json typo`) and a test pins that parity; the root's `--help` and `--version` are still answered first (`gig sesion --help`, `gig sesion --version` exit 0, pinned by tests), and no doc says \"always\"
- [x] A-007 R6: suggestion candidates are visible commands, then shipped roles, then registered roles, each alphabetical, without reserved-named roles
- [x] A-008 R7: `roles.Add` refuses reserved names with the exact message, exit 1, and `internal/roles` does not import cobra
- [x] A-009 R8: `roles.Load`, `gig role ls`, `gig role rm`, the roster and `who|start|run` are unchanged for a command-named role
- [x] A-010 R9: root, `start`, `role` and `role add` help carry the new text; the root has an Example block after its flags
- [x] A-011 R10: `docs/site/skill.md` and `README.md` describe the shorthand and the refusal; `src/cmd/gig/skill.md` is byte-identical to the canonical page

### Behavioral Correctness

- [x] A-012 R6: `gig sesion` now reads `unknown command "sesion" for "gig"; did you mean "session"?` and the U2 test row that pinned no suggestion is updated
- [x] A-013 R5: the unknown-command path prints registry loading warnings before the error; `gig bogus` on a clean config root keeps today's exact stderr
- [x] A-014 R1: `gig review`, previously `unknown command "review"`, starts the review agent

- [x] A-034 R1: the rewrite finds its token with `unknownCommand` (cobra's `root.Find` guard included), so a command line that worked on the base branch still works when a flag's value is a role name; the early search also resolves `__complete` and `__completeNoDesc`, so `gig --version review __complete \"\"` answers as on the base branch

### Scenario Coverage

- [x] A-015 R1: binary tests cover `gig review` vs `gig start review`, `--cli codex -- --resume` in both flag positions, a registered role, `gig --json review`, and missing-binary `--json` parity
- [x] A-016 R2: a binary test covers `echo hi | gig quick` starting interactively
- [x] A-017 R3: binary tests cover a pre-registered `models`, `help`, `completion` and `__complete` staying commands
- [x] A-018 R5: binary tests cover `gig triage` unregistered (no agent) and the warning-before-error order
- [x] A-019 R6: binary tests cover `sesion`, `sesion --json`, `triag`, the command-over-role tie, the shipped-over-registered tie and the hand-registered `help-dump`
- [x] A-020 R7: binary tests cover `role add` of `run`, a hidden command name and cobra's own names, with nothing written, plus the `--json` envelope; a unit test covers `roles.Add`
- [x] A-021 R8: binary tests cover `who models`, adding another role to the file and `role rm models`
- [x] A-022 R9: tests assert the root, `start`, `role` and `role add` help text and that no shipped role is a help-dump node

- [x] A-035 R1: binary tests cover `gig --by review role add widget` and `gig --about review role add widget --by t` (exit 0, registered) and the `gig --json typo start` parity with `gig start --json typo`

- [x] A-036 R1: binary tests cover `gig --version review __complete ""` and the `__completeNoDesc` form, `gig sesion --help`, `gig sesion --version` and `gig review --help`

### Edge Cases & Error Handling

- [x] A-023 R4: with `$HOME` unset, `gig review` fails exactly as `gig start review` does and `gig triage` is exit 2
- [x] A-024 R4: a skipped `roles.d` file's warning is printed once, not twice, when the shorthand starts an agent
- [x] A-025 R5: `gig review extra` is `start`'s usage error, exit 2
- [x] A-026 R7: a repeat `gig role add` of a pre-existing command-named role is refused and leaves the file byte-identical
- [x] A-027 R10: the skill page is at or under 150 lines and the budget and drift tests pass

### Code Quality

- [x] A-028 Pattern consistency: new code follows the naming, error (`envelope.Usage`, plain errors for operational) and thin-command patterns of `src/cmd/gig/`
- [x] A-029 No unnecessary duplication: the first-positional-token scan, the reserved-names function and the registry load each exist once and are reused
- [x] A-030 Readability: no function grows past about 50 lines without a clear reason; names say what they hold
- [x] A-031 No magic strings: cobra's completion-request names come from its exported constants, and the inserted `start` comes from the start command's `Name()`, not a second literal
- [x] A-032 Logic placement: the refusal lives in `internal/roles`; `src/cmd/gig/role.go` only passes names in (Constitution VIII)
- [x] A-033 R11: a `test:` commit of test files precedes the first commit that changes non-test Go code; `go vet` and `go test ./...` pass; no JSON field changed

## Notes

- Check items as you review: `- [x]`
- All acceptance items must pass before `/fab-continue` (hydrate)
- If an item is not applicable, mark checked and prefix with **N/A**: `- [x] A-NNN **N/A**: {reason}`

## Deletion Candidates

- None. All existing command and role-resolution paths still have callers.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Confident | The rewrite and the reserved-names function live in a new `src/cmd/gig/shorthand.go`; the token scan is split out of `unknownCommand` and shared | The intake allows a new file when `main.go` grows; one scan avoids the rewrite and the error path disagreeing about the first token | S:65 R:95 A:80 D:70 |
| 2 | Confident | `roles.Add` takes the reserved names as an extra parameter (a predicate or a list; the apply author picks) | The intake leaves the shape open; `internal/roles` must not import cobra | S:65 R:95 A:80 D:65 |
| 3 | Confident | The registry loaded for the rewrite decision is reused by the unknown-command path in the same process | Reading `roles.d` twice for one error is waste and could print warnings twice | S:60 R:95 A:80 D:70 |
| 4 | Certain | The tests commit may contain a unit test that does not compile until `roles.Add` changes | Test-first with a signature change has no other shape; the operator plan asks for failing tests committed first | S:80 R:90 A:85 D:80 |
| 5 | Confident | Apply makes three commits (`test:`, `feat:`, `docs:`) itself, as the U1 and U2 histories on this branch do | Operator plan Rule 4 needs the order visible in history, so the commits cannot wait for the stage boundary | S:75 R:85 A:80 D:70 |
| 6 | Confident | Rework cycle 1 revises R1 and R5: the rewrite uses `unknownCommand`'s whole rule (cobra's `root.Find` guard first), and R5 is scoped to lines in which cobra finds no command, so `gig --json typo start` keeps its base-branch meaning | The operator plan says the token "is found the way `unknownCommand` … finds it today", and that function starts with the `root.Find` guard; the first cut dropped it. Review finding 1 (`gig --json typo start`) is base-branch behavior, verified on a build of `e14839d`; overruling cobra there needs every flag's arity, which is U4's scan | S:70 R:85 A:75 D:60 |
| 7 | Confident | Rework cycle 2: the root's `--help` and `--version` keep answering before an unknown first word (R5 scoped, docs lose "always"), and the early search learns cobra's completion-request names | Both are base-branch behavior verified on a build of `e14839d`. Help and version winning is what every cobra CLI does and what the operator plan's "It accepts no flags beyond `-h` and `-v`" leaves in place; the completion case is a regression the rewrite introduced | S:65 R:90 A:75 D:65 |

7 assumptions (1 certain, 6 confident, 0 tentative).
