# Plan: CLI definitions, roles and `gig who` (plan step G1)

**Change**: 261201-k9eh-cli-definitions-roles-who
**Intake**: `intake.md`

Binding sources, in order: `intake.md` (carries the two intake answers), the operator plan
`/home/sahil/code/sahil87/gig/fab/plans/sahil/26-12-01-gig-first-cut.md` (§ Decisions, § Reference: the
contracts, § Rules, § G1 Brief), `fab/project/constitution.md`.

## Requirements

### Config: Root

#### R1: Fixed config root
gig SHALL resolve its config root as `filepath.Join($HOME, ".config", "gig")`. It MUST NOT read
`$XDG_CONFIG_HOME` and MUST NOT call `os.UserConfigDir`. When `$HOME` is unset or empty, every command
that needs the root (`who`, `clis`, `clis show`) MUST exit 1 with a message on stderr that names
`$HOME` and the config location, e.g. `gig: $HOME is not set; cannot locate config (~/.config/gig)`.

- **GIVEN** `$HOME=/tmp/h` and `$XDG_CONFIG_HOME=/tmp/x` with `/tmp/x/gig/clis/zzz.yaml` valid
- **WHEN** `gig clis --json` runs
- **THEN** `zzz` is not listed, and a file at `/tmp/h/.config/gig/clis/yyy.yaml` is listed
- **GIVEN** `$HOME` unset
- **WHEN** `gig who` runs
- **THEN** exit 1, stderr mentions `$HOME`

### Definitions: Format, loading and validation

#### R2: Definition file format
An agent CLI definition SHALL be a YAML file with keys `description`, `start` (string list, required),
`run` (string list, optional), `prompt` (`stdin` | `argument` | `flag:<name>`, default `stdin`),
`roles` (map role → `{model, effort}`), `can` (`{run, effort, resume, native}`), `skill_prefix`,
`extends` (optional), `env` (optional map). The CLI name is the file stem and MUST match
`^[A-Za-z0-9_][A-Za-z0-9_-]{0,63}$`. Unknown top-level keys SHOULD be a validation error.

- **GIVEN** a user file `clis/x.yaml` with `prompt: carrier-pigeon`
- **WHEN** gig loads definitions
- **THEN** `x` is skipped with a warning naming the file and the `prompt` problem

#### R3: Placeholders and validation
`start` and `run` MAY contain only the placeholders `{model}`, `{effort}`, `{dir}`, `{role}`. Any other
`{…}` token MUST fail validation. `env` values MUST each be a `$NAME` reference
(`^\$[A-Za-z_][A-Za-z0-9_]*$`); a literal value MUST fail validation. `start` MUST be non-empty.

- **GIVEN** a user file whose `start` contains `{tier}`
- **WHEN** gig loads definitions
- **THEN** the file is refused (skipped with a warning naming `{tier}`)
- **GIVEN** a user file with `env: { KEY: sk-literal }`
- **THEN** the file is refused with a warning naming the literal `env` value (the value itself is not echoed)

#### R4: Shipped definitions
gig SHALL embed four shipped definitions — `claude`, `codex`, `agy`, `kimi` — exactly as written in
`intake.md` § "Shipped definitions" (argv, prompt mode, role models/efforts, `can`, `skill_prefix`).
kimi ships no model and no effort for any role. Each `description` SHALL record its provenance (fab
2.31.1 `defaults.yaml` key, and the installed CLI version it was checked against, or "not checked —
not installed" for agy).

- **GIVEN** an empty config root
- **WHEN** `gig clis --json` runs
- **THEN** `result` lists exactly `agy`, `claude`, `codex`, `kimi`, each `source: "shipped"`

#### R5: User overrides and additions
A valid user file `~/.config/gig/clis/<name>.yaml` SHALL replace the shipped definition of the same name
wholesale, or add a new CLI when the name is new. An invalid user file MUST be skipped with a warning
(stderr, and `warnings` in JSON) naming the file and reason; a shipped definition of the same name stays
in effect. A CLI whose only definition is invalid resolves as unknown (exit 1) and the message names the
invalid file.

- **GIVEN** a user `clis/codex.yaml` with a different `start`
- **WHEN** `gig who --cli codex --json` runs
- **THEN** `result.command.start` uses the user argv; `gig clis --json` shows codex `source: "user"` with `path`

#### R6: `extends` and `env`
A definition MAY `extends` one parent by name (resolved against the merged shipped+user set). Flattening
is child over parent per field; `roles` merge per role then per field; `env` merges by key; `can` merges
per field; lists (`start`, `run`, `can.effort`) are replaced whole. A chain longer than 5 definitions or
a cycle MUST fail validation for the definitions involved. `result.env` SHALL report `$NAME` references
verbatim, never expanded values.

- **GIVEN** user `clis/claude-moonshot.yaml`: `extends: claude`, `env: { ANTHROPIC_API_KEY: "$MOONSHOT_API_KEY" }`, `roles: { worker: { model: kimi-k3 } }`
- **WHEN** `gig who worker --cli claude-moonshot --json` runs
- **THEN** `command.start` is claude's argv with `kimi-k3`, `env` is `{"ANTHROPIC_API_KEY": "$MOONSHOT_API_KEY"}`, and `session` still resolves claude's `opus`

#### R7: Placeholder substitution and empty-drop
Substitution SHALL replace `{model}`, `{effort}`, `{dir}` (basename of the working directory), `{role}`
(resolved role name). An argument containing a placeholder whose value is empty MUST be dropped; if the
argument immediately before it begins with `-` and contains no placeholder, that flag MUST be dropped
too. When `run` is absent, `can.run` MUST be reported `false` and `command.run` omitted.

- **GIVEN** codex with empty effort
- **THEN** both `-c` and `model_reasoning_effort={effort}` are absent from `start` and `run`
- **GIVEN** kimi (no model)
- **THEN** `start` is `["kimi","--auto"]` and `run` is `["kimi"]`
- **GIVEN** a user definition `start: [echo, "{dir}", "--role={role}"]` run from directory `proj`
- **THEN** `start` is `["echo","proj","--role=worker"]` for `gig who worker --cli <it>`

### Roles and resolver

#### R8: Shipped roles and unknown roles
gig SHALL ship the roles `session`, `worker`, `review`, `quick` (no parent field, no strength scale).
The role argument is positional and defaults to `session`. A role name failing the name regex MUST be a
usage error (exit 2). A valid but unknown role MUST warn on stderr
(`warning: role "<R>" is not registered; resolving it as a worker`), appear in `warnings`, resolve with
worker rules, and report `registered: false`.

- **GIVEN** `gig who foo --json`
- **THEN** exit 0, stderr has the warning, `result.registered` is `false`, cli `claude`, model `sonnet`, effort `high`

#### R9: Resolution (plan steps 1, 4, 5, 6) on the built-in assignment
With no presets in G1, the preset is always the built-in `claude` assignment
(`roles: { session: { cli: claude }, worker: { cli: claude } }`), reported as `preset: "claude"`.
CLI = `--cli`; else preset `roles.R.cli`; else (R ≠ session) preset `roles.worker.cli`; else `claude`.
Model and effort, each independently = flag; else preset `roles.R` field unless `--cli` replaced the
preset's CLI for R; else CLI definition `roles.R`; else (R ≠ session) CLI `roles.worker`; else empty.
`--model`/`--effort` values pass through verbatim. When `--effort` is given but the resolved CLI's
`start` and `run` contain no `{effort}`, gig MUST warn (`warning: CLI "<c>" takes no effort; --effort ignored`)
and report `effort` empty.

- **GIVEN** no flags **THEN** session→claude/opus/high, worker→claude/sonnet/high, review→claude/opus/high, quick→claude/sonnet/medium
- **GIVEN** `--cli codex` **THEN** session→gpt-6-astra/high, worker→gpt-6-astra/high, review→gpt-5.6-sol/xhigh, quick→gpt-5.6-luna/low
- **GIVEN** `gig who review --model m1 --effort low` **THEN** model `m1`, effort `low`, cli claude
- **GIVEN** a user definition with `roles.worker.model: w` and `roles.review.model: r`
- **THEN** `review` resolves `r` (the worker entry does not flow to a role that has its own entry)
- **GIVEN** a user definition with only `roles.worker: { model: w, effort: low }`
- **THEN** `review` and `quick` resolve `w`/`low`, and `session` resolves empty model and effort

### Output: Envelope and commands

#### R10: JSON envelope
Every `--json` success SHALL print exactly one JSON object
`{ "schema": 1, "result": …, "sources": […], "warnings": […] }` (list commands omit `sources`).
`who` result fields: `role, registered, preset, cli, model, effort, command{start, run?, prompt}, env,
can{run, effort?, resume, native}, skill_prefix`. `sources` is ordered `flag`, `preset`, `cli`; each
entry `{layer, name?, set}`; `set` holds the fields that layer supplied (shadowed values included);
`flag.set` is `{}` when no flags; `preset` = `{layer:"preset", name:"claude", set:{cli:<preset's cli for R>}}`;
`cli` = `{layer:"cli", name:<cli>, set:{model?, effort?}}` from its definition. `warnings` is always an array.

- **GIVEN** `gig who review --cli codex --json`
- **THEN** `sources` = `[{flag,{cli:codex}}, {preset claude,{cli:claude}}, {cli codex,{model:gpt-5.6-sol, effort:xhigh}}]` and result model/effort come from the cli layer

#### R11: Error envelope
With `--json` anywhere in the arguments, a failure SHALL print
`{ "schema": 1, "error": { "code": "usage"|"operational", "message": "…" } }` on stdout AND the message
on stderr, exiting 2 for usage and 1 for operational. This MUST include cobra flag-parse errors and
argument-count errors that occur before `RunE`. Without `--json`, stdout stays empty on error.

- **GIVEN** `gig who --bogus --json` **THEN** exit 2, stdout error envelope with code `usage`
- **GIVEN** `gig who --cli nope --json` **THEN** exit 1, code `operational`, message names `nope` and lists known CLIs
- **GIVEN** `gig who --preset claude` **THEN** exit 2 (unknown flag in G1)

#### R12: `gig who` human output
Without `--json`, `gig who` SHALL print aligned columns — field, value, source — for `role`, `preset`,
`cli`, `model`, `effort`, `prompt`, then `start` and `run` lines carrying the shell-quoted argv
(layout in `intake.md` § 6). Empty model/effort print `-` with source `cli default`; missing `run` prints
`-` with `(CLI has no headless form)`. Warnings go to stderr only. Exit codes: 0; 1 unknown CLI / no
`$HOME`; 2 usage.

- **GIVEN** `gig who review --cli codex`
- **THEN** stdout has lines starting `role     review`, `cli      codex`, `model    gpt-5.6-sol`, with sources `shipped`, `--cli`, `cli codex`

#### R13: `gig clis` and `gig clis show`
`gig clis [--json]` SHALL list every definition sorted by name. Human: aligned `NAME SOURCE DESCRIPTION`.
JSON: `result` array of `{name, source: "shipped"|"user", path? (user), description, extends?, can}`;
`warnings` lists skipped invalid files. `gig clis show <name> [--json]` SHALL show one flattened
definition with placeholders unsubstituted: human as `# <name> (shipped)` / `# <name> (user: <path>)`
followed by YAML; JSON `result` `{name, source, path?, description, extends?, start, run?, prompt, roles,
can, env, skill_prefix}`. Unknown name → exit 1; missing/extra argument → exit 2.

- **GIVEN** `gig clis show codex --json` **THEN** `result.start` contains the literal `{model}`
- **GIVEN** `gig clis show nope` **THEN** exit 1

### Process and docs

#### R14: Tests first, through the binary
The failing tests for R1–R13 SHALL be committed before any implementation, in a commit whose message
starts with `test:`. Command tests MUST build the binary, run it with `$HOME` pointed at `t.TempDir()`
(and a controlled environment), and assert on stdout, stderr and exit code. No test reads or writes the
real `~/.config/gig/`.

- **GIVEN** `git log` on the branch **THEN** the `test:` commit precedes every commit touching non-test `src/` code for this change

#### R15: Docs with the code
`docs/site/skill.md` SHALL describe exactly the commands that exist after this change (`who`, `clis`,
`clis show`, the envelope, exit codes, the four roles, the built-in assignment, and that presets,
`start`/`run`, hooks and `models` are not there yet), with `src/cmd/gig/skill.md` re-synced. `README.md`
SHALL drop the "overrides from … the environment" claim and the "no role commands" status. The root
command's `Long` text and the help-dump test's expected command names SHALL be updated.

- **GIVEN** `go test ./...` **THEN** `TestSkill_MatchesCanonical` passes and the help-dump tree lists `who` and `clis`

### Non-Goals

- Presets, `--preset`, `config.yaml`, `gig.yaml` — G2.
- `gig start` / `gig run`, `--` passthrough args, `env` resolution at launch — G3.
- Context hooks, `roles.d/` registration, `gig role` — G4.
- `gig models` and the state dir — G5.
- Validating one-launch `--model`/`--effort` values.

### Design Decisions

#### Built-in assignment stands in for presets
**Decision**: G1 resolves every lookup against a hard-coded assignment identical to the future shipped `claude` preset, reported as `preset: "claude"` in a `preset` source layer.
**Why**: Keeps the envelope shape fixed from G1 on; G2 swaps the source without reshaping `result` or `sources`.
**Rejected**: Omitting `preset` until G2 — consumers (fab F1) would see the field appear later and the resolver's step 4 would have no preset to read.
*Introduced by*: 261201-k9eh-cli-definitions-roles-who

#### Invalid user definitions fail open
**Decision**: A malformed `clis/*.yaml` is skipped with a warning; resolution continues with the remaining definitions.
**Why**: Constitution III — a broken optional source must never stop an agent from starting.
**Rejected**: Failing every command on any bad file — one stray file would break `gig who` for every role and CLI.
*Introduced by*: 261201-k9eh-cli-definitions-roles-who

#### No shell in CLI definitions
**Decision**: agy and kimi use `prompt: flag:-p` with plain argv instead of fab's `sh -c '… -p "$(cat)"'` wrapper.
**Why**: Plan decision — argument lists with placeholders and no shell; prompt delivery belongs to `gig run` (G3).
**Rejected**: Porting fab's shell strings verbatim — reintroduces quoting hazards and contradicts the data format.
*Introduced by*: 261201-k9eh-cli-definitions-roles-who

## Tasks

> **Commit discipline (Constitution IX, plan Rule 5)**: Phase 1 ends with a commit of ONLY test files,
> message `test: …`. All later work goes in later commits (e.g. `feat: …`, `docs: …`). Each commit
> message ends with the line `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`. Run
> `gofmt -l .` clean and `go vet ./...` from `src/` before each commit.

### Phase 1: Tests first

- [x] T001 Refactor the test helper in `src/cmd/gig/main_test.go`: add a `runEnv(t, opts{home, env, dir, stdin}, args...)` variant that builds a minimal environment (`HOME`=a `t.TempDir()` by default, `PATH`, `NO_COLOR=1`, plus extras; never the caller's real `HOME`) and runs in a chosen working directory; make `run` use a temp `HOME` too. Add helpers to write user definition files under `<home>/.config/gig/clis/`. <!-- R14 -->
- [x] T002 Write failing binary tests in `src/cmd/gig/who_test.go` for R8–R12: default role equals `session`; the full role × {claude, `--cli codex`} model/effort table; `--model`/`--effort` override; `--cli` re-derives; unknown role warning + `registered:false`; invalid role name exit 2; envelope shape and `sources` order for `who review --cli codex --json`; unknown CLI exit 1; bad flag exit 2; `--preset` exit 2; both error envelopes under `--json`; human layout lines; `--effort` on agy warns and resolves empty; kimi argv with no model. <!-- R8 -->
- [x] T003 Write failing binary tests in `src/cmd/gig/clis_test.go` for R1–R7 and R13: XDG cannot move the root; unset `$HOME` exits 1 naming `$HOME`; `gig clis --json` lists the four shipped with `source:"shipped"`; a user file overrides `codex` (source `user`, path) and adds a new CLI; `extends` + `env` (scenario in R6) including `env` shown verbatim; literal `env` refused with a warning; unknown placeholder refused; `{dir}`/`{role}` substitution; empty `{effort}` drops the arg and its flag (user def with no effort for a role); `clis show` human/JSON shapes and exit codes; an `extends` cycle is refused. <!-- R5 -->
- [x] T004 Update `TestHelpDump_Envelope` in `src/cmd/gig/main_test.go` to expect `who` and `clis` in the tree. Run `go test ./...` to confirm the new tests fail (not panic or fail to compile), then commit ONLY the test files with a message starting `test:` (e.g. `test: G1 who/clis contract tests (failing)`). <!-- R14 -->

### Phase 2: Core implementation

- [x] T005 Add `gopkg.in/yaml.v3` to `src/go.mod`/`go.sum`. Create `src/internal/config/root.go` (`Root() (string, error)` per R1, with an exported error the commands map to exit 1) and a unit test. <!-- R1 -->
- [x] T006 Create `src/internal/roles/roles.go`: the four shipped role names, `IsShipped`, `ValidName` (shared name regex, reused by definitions). <!-- R8 -->
- [x] T007 Create `src/internal/clis/`: `Definition` type, YAML decode with `KnownFields(true)`, validation (R2, R3), embedded shipped set in `src/internal/clis/shipped/{claude,codex,agy,kimi}.yaml` exactly per intake (R4), user-dir loading with wholesale override and fail-open warnings (R5), `extends` flattening with chain ≤ 5 and cycle detection (R6), and `Substitute(argv, vars)` implementing the empty-drop rule (R7). Unit tests alongside for substitution and validation. <!-- R4 -->
- [x] T008 Create `src/internal/resolve/resolve.go`: `Resolve(role string, flags Flags, defs, cwd) (Decision, []Source, []string warnings, error)` implementing R8 and R9 on the built-in `claude` assignment, returning the data needed for both the envelope and the human sources column. <!-- R9 -->
- [x] T009 Create `src/internal/envelope/envelope.go`: success envelope (`schema`, `result`, optional `sources`, `warnings` always an array), error envelope (`usage` | `operational`), and a typed error carrying the exit code so `main.go` can map errors to exit 1 vs 2. <!-- R10 -->

### Phase 3: Commands and integration

- [x] T010 Create `src/cmd/gig/who.go` (`whoCmd()`): positional optional role, `--cli`, `--model`, `--effort`, `--json`; JSON via the envelope; human aligned columns with shell-quoted argv per R12; warnings to stderr. <!-- R12 -->
- [x] T011 Create `src/cmd/gig/clis.go` (`clisCmd()` with `show` subcommand) per R13. <!-- R13 -->
- [x] T012 Wire `main.go`: register `whoCmd()`/`clisCmd()`; update `Long` text; central error handling so usage errors (cobra flag/arg errors, invalid role) exit 2 and operational errors exit 1; when `--json` is in `os.Args`, print the error envelope on stdout (covering pre-`RunE` cobra errors, e.g. via `SetFlagErrorFunc` and arg validators returning a usage-typed error). Run `go test ./...` green; commit (`feat: …`). <!-- R11 -->

### Phase 4: Docs

- [x] T013 Rewrite `docs/site/skill.md` per R15 (follow `shll standards skill`), run `just sync-skill`; update `README.md` per R15 (check `shll standards readme-extraction`). Run `go test ./...` green; commit (`docs: …`). <!-- R15 -->

### Phase 5: Rework (review cycle 1)

- [x] T014 Tests first, then fix: add binary tests in `src/cmd/gig/main_test.go` (or `who_test.go`) asserting `gig bogus` exits 2 with empty stdout and `gig bogus --json` prints the error envelope with code `usage` (exit 2); `gig who --json=1 --bogus` prints the usage envelope; `gig who --cli --json` (where `--json` is consumed as the `--cli` value) does NOT print an envelope; and a `clis` test that a child definition with `run: []` over a parent that has `run` reports `can.run: false` and no `command.run`. Confirm they fail; commit ONLY tests with a `test:` message. Then implement: classify cobra's unknown-command error as usage (exit 2); make `jsonRequested` in `src/cmd/gig/main.go` use `strconv.ParseBool` for `--json=<v>` and ignore a `--json` token that is the value of a preceding value-taking flag (`--cli`, `--model`, `--effort` without `=`); in `src/internal/clis/flatten.go` use one list rule for `start`, `run` and `can.effort`: absent (nil) inherits, present (including empty) replaces — `start` must still be non-empty after flattening. Commit (`fix: …`). <!-- rework: review cycle 1 should-fix (unknown command is usage) + nice-to-have (jsonRequested, list semantics) --> <!-- R11 -->
- [x] T015 Cleanups: build `flagPromptRE` in `src/internal/clis/raw.go` from `PromptFlagPref` (`regexp.QuoteMeta`) so the constant has a call site; replace the literal `"claude"` in the built-in assignment in `src/internal/resolve/resolve.go` with `defaultCLI`; delete the test-only `Set.Get` in `src/internal/clis/load.go` and switch `load_test.go` to `Lookup`. `go test ./...`, `gofmt -l .`, `go vet ./...` clean; commit (`refactor: …`). <!-- rework: review cycle 1 must-fix (PromptFlagPref has no call site) + nice-to-haves --> <!-- R2 -->


### Phase 6: Rework (review cycle 2)

- [x] T016 Tests first, then fix: add a binary test in `src/cmd/gig/clis_test.go` — HOME with user `clis/claude.yaml` = `extends: claude` (self-cycle, invalid) plus `clis/claude-moonshot.yaml` = the R6 scenario; assert `gig clis` warns about `claude.yaml` only, shipped `claude` stays `source: shipped`, and `gig who worker --cli claude-moonshot --json` exits 0 resolving the R6 result. Add a second case where the shadowing user file fails with `extends` naming an unknown CLI. Confirm failing; commit ONLY tests (`test:`). Then fix `src/internal/clis/load.go`: when a user entry fails at flatten time, replace it in the merged set with the shipped definition of that name (or remove it when none) and re-flatten until no entry changes, so dependents resolve against the definitions actually in effect. Commit (`fix: …`). <!-- rework: review cycle 2 must-fix (flatten-time invalid user file poisons dependents) --> <!-- R5 -->
- [x] T017 Tests first, then fix: restore the stricter assertion in `TestUnknownCommandIsUsageError` (`src/cmd/gig/who_test.go`, message contains `bogus`) and add `gig bogus --cli x` (exit 2, stderr names the unknown command); commit (`test:`). Then make the root accept `--json` (hidden persistent or root-local flag) or otherwise report `unknown command "bogus"` ahead of flag errors, in `src/cmd/gig/main.go`. Replace the literal `"model"`/`"effort"`/`"cli"` field keys in `src/internal/resolve/resolve.go` with named constants. Update `docs/site/skill.md` exit codes (unknown command is usage) and the `--json` wording (`--json[=true]`; a `--json` consumed as another flag's value does not count), run `just sync-skill`. Commit (`fix: …`/`docs: …`). <!-- rework: review cycle 2 should-fix (unknown-command message under --json) + nice-to-haves --> <!-- R11 -->

## Execution Order

- T004's `test:` commit MUST land before any of T005–T012 is committed.
- T007 depends on T006 (name regex); T008 depends on T007; T010–T012 depend on T008–T009.

## Acceptance

### Functional Completeness

- [x] A-001 R1: Config root is `$HOME/.config/gig`; `$XDG_CONFIG_HOME` is never read; unset `$HOME` exits 1 with an actionable message
- [x] A-002 R2: Definition YAML is parsed with the documented keys; bad names, unknown keys and bad `prompt` modes are validation errors
- [x] A-003 R3: Unknown placeholders and literal `env` values fail validation; literal values are not echoed
- [x] A-004 R4: The four shipped definitions match intake.md exactly, with provenance in `description`; kimi ships no model
- [x] A-005 R5: User files override wholesale or add; invalid user files are skipped with a warning naming the file (cycle-2 fix: a flatten-time failure falls back to the shipped definition, `src/internal/clis/load.go:47-79`)
- [x] A-006 R6: `extends` flattening follows the stated merge rules; chain > 5 and cycles are refused; `env` is reported as references
- [x] A-007 R7: `{dir}`/`{role}` substitute; empty placeholders drop their argument and the bare flag before it; absent `run` → `can.run:false`
- [x] A-008 R8: Four shipped roles; default role `session`; unknown role warns, resolves as worker, `registered:false`; bad role name exit 2
- [x] A-009 R9: Resolution table for claude and `--cli codex` matches; flags override; `--effort` on an effort-less CLI warns and resolves empty
- [x] A-010 R10: `who --json` envelope has `schema:1`, the documented `result` fields, `sources` ordered flag/preset/cli, and `warnings` array
- [x] A-011 R11: Error envelope on stdout plus message on stderr under `--json`, for flag-parse, arg-count and operational errors, with exit 2/1
- [x] A-012 R12: Human `who` output is aligned field/value/source columns with shell-quoted `start`/`run`
- [x] A-013 R13: `gig clis` and `gig clis show` list/show with source and path; exit codes as stated
- [x] A-014 R14: A `test:`-prefixed commit containing only test files precedes all implementation commits; tests run the built binary with a temp `$HOME`
- [x] A-015 R15: skill.md, its embedded copy, README.md, root `Long` text and help-dump test reflect the new commands and nothing that does not exist

### Scenario Coverage

- [x] A-016 R9: Each Brief "Behavior to test" bullet has at least one binary test that asserts it
- [x] A-017 R6: The `extends` + `env` scenario (claude-moonshot) is tested end to end

### Edge Cases & Error Handling

- [x] A-018 R11: `gig who --preset x` exits 2 in G1; `gig clis show` with no argument exits 2
- [x] A-019 R5: A user file shadowing a shipped name but invalid leaves the shipped definition in effect, with a warning
- [x] A-025 R11: An unknown subcommand is a usage error (exit 2; `code: "usage"` under `--json`), and `--json` detection honours `--json=<bool>` and ignores `--json` consumed as another flag's value
- [x] A-026 R6: `start`, `run` and `can.effort` share one `extends` list rule (absent inherits, present replaces); `run: []` in a child removes the headless form
- [x] A-027: Every exported identifier in the new packages has a production call site (no test-only or unused exports)
- [x] A-028 R5: A user definition that is invalid only at `extends`/flatten time is skipped as a whole; definitions extending its name resolve against the shipped definition (or fail as unknown parent when there is none)
- [x] A-029 R11: `gig bogus` and `gig bogus --json` report the unknown command `bogus` (exit 2, `code: "usage"`), and the test asserts the name

### Code Quality

- [x] A-020 Pattern consistency: Commands are thin `xxxCmd()` constructors in `src/cmd/gig/`; logic lives in `src/internal/` (Constitution VIII)
- [x] A-021 No unnecessary duplication: The name regex and exit-code constants are defined once and reused
- [x] A-022 Readability: No god functions (>50 lines without reason); no magic strings for layer names, roles or exit codes
- [x] A-023 gofmt-clean and `go vet` clean; `go test ./...` passes

### Security

- [x] A-024 R6: No command prints the value of an environment variable named in `env`; literal secrets in definition files are refused (Constitution VII)

## Notes

- Check items as you review: `- [x]`
- All acceptance items must pass before `/fab-continue` (hydrate)
- If an item is not applicable, mark checked and prefix with **N/A**: `- [x] A-NNN **N/A**: {reason}`

## Deletion Candidates

- None — this change adds new functionality without making existing code redundant (the old inline `toolkit.ExitGeneralError` exit in `main.go` was replaced in place by `report`/`envelope.Classify`, not left behind).

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Confident | The first `test:` commit holds binary-level tests in `src/cmd/gig` (which compile without the new packages); internal unit tests arrive with their packages | Go unit tests referencing missing packages would not compile; binary tests still state every Brief behavior and fail before the code | S:70 R:80 A:75 D:70 |
| 2 | Confident | Unknown top-level keys in a definition file are a validation error (strict YAML decode) | Catches typos like `strat:`; consistent with the plan's validation posture for presets | S:55 R:80 A:70 D:65 |
| 3 | Confident | Validation warnings for literal `env` values name the key, never the value | Constitution VII — the value may be a secret | S:70 R:85 A:85 D:80 |
| 4 | Confident | Usage-vs-operational classification is carried by a typed error mapped in `main.go`; `--json` is detected from raw `os.Args` for pre-`RunE` failures | Cobra flag errors happen before `RunE`; the envelope must still be printed | S:70 R:85 A:80 D:75 |
| 5 | Confident | `gig who` human `prompt` line source is `cli <name>`; `role` source is `shipped` or `unregistered` | Matches the user-chosen layout preview | S:75 R:90 A:80 D:80 |

5 assumptions (0 certain, 5 confident, 0 tentative).
