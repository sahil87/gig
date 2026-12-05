# Plan: Agent CLI Definition Facts (plan step GA)

**Change**: 261205-dl36-agent-cli-definition-facts
**Intake**: `intake.md`

The intake is the detailed design source. Its tables (per-CLI values for `process`, `skills`, `screen`, `verified`, the validation table, the doctor status rules) are normative for this plan and are not repeated in full here. Where this plan says "per intake § X", that section's exact values apply.

## Requirements

### Charter: Constitution and project description

#### R1: Charter amendment (Part 1, docs only)
`fab/project/constitution.md` SHALL be amended to version 1.4.0 (Last Amended 2026-12-05). The amendment widens Principle V to every fact gig holds about an agent CLI, keeping its title. It adds Principle X "Chats Are Located, Never Read Out" and Principle XI "Other Tools' Config Is Written Only Through `gig events`", using the intake § Part 1 text. Principle IV SHALL be unchanged. `fab/project/config.yaml` `project.description`, the `README.md` tagline and `fab/project/context.md` § Overview SHALL be widened to "every fact about an agent CLI". `context.md` SHALL say seven definitions ship.

- **GIVEN** the constitution at 1.3.0
- **WHEN** Part 1 lands
- **THEN** the Governance line reads `**Version**: 1.4.0 | **Ratified**: 2026-12-01 | **Last Amended**: 2026-12-05`, principles X and XI exist, and IV's text is byte-identical to before
- **AND** this part has no `test:` commit (docs only); it is committed before Part 2's test commit

### Definitions: Format

#### R2: `process` key
A definition MAY carry `process: {binary, comm, host, version}`. `binary` SHALL be required when `process` is present. `comm` defaults to `[binary]`, and `version` defaults to `[binary, --version]`. The key SHALL be validated per the intake validation table and decoded strictly. Through `extends` it is replaced whole when present and inherited when absent. It SHALL appear in `clis show` (JSON and human YAML) when set.

- **GIVEN** user `clis/x.yaml` with `process: { comm: [x] }` (no binary)
- **WHEN** `gig clis` runs
- **THEN** `x` is skipped with a warning naming `process.binary`
- **GIVEN** user `clis/c2.yaml` with `extends: claude` and no `process`
- **WHEN** `gig clis show c2 --json` runs
- **THEN** `result.process` equals claude's

#### R3: `skills` key and path expansion
A definition MAY carry `skills: {dirs, project}`. `dirs` entries SHALL match the intake grammar (`~`, `~/…`, `/…`, or `${NAME:-<default>}…` with a `~`/`/` default). `project` entries SHALL be relative, with no leading `/` or `~`, no `..` segment and no `$`. Expansion SHALL happen at call time: `~` → `$HOME`, and `${NAME:-d}` → `$NAME` when it is set and non-empty, else `d` (`~`-expanded). Replaced whole through `extends`.

- **GIVEN** codex's `dirs[0]` is `${CODEX_HOME:-~/.codex}/skills` and `CODEX_HOME=/x`
- **WHEN** expanded
- **THEN** the result is `/x/skills`; with `CODEX_HOME` empty or unset it is `$HOME/.codex/skills`

#### R4: `screen` key
A definition MAY carry `screen: {composer, walls, paste_chips, image_chips, popups}`. It SHALL be validated per the intake table: strings non-empty, `walls[].kind` follows the name grammar, and chip patterns compile as RE2 with errors naming the field and index. Replaced whole through `extends`.

- **GIVEN** user `clis/x.yaml` with `screen: { paste_chips: ["["] }`
- **WHEN** `gig clis` runs
- **THEN** `x` is skipped with a warning naming `screen.paste_chips[0]`

#### R5: `verified` key
A definition MAY carry `verified`, a string matching `^[0-9]+(\.[0-9]+)*$`. Through `extends` the child's value wins when non-empty.

- **GIVEN** user `clis/x.yaml` with `verified: "v1"`
- **WHEN** loaded
- **THEN** `x` is skipped with a warning naming `verified`

### Definitions: Shipped roster

#### R6: Three new shipped definitions
gig SHALL ship `gemini`, `copilot` and `opencode` with the exact `description`, `start`, `run`, `prompt`, `can`, `skill_prefix`, `process` and `verified` from intake § Part 2. None ships a role model or `discover`. Provenance comments SHALL say what each was checked against. gemini SHALL be marked unverified.

- **GIVEN** an empty temp HOME
- **WHEN** `gig who --cli copilot --json` runs
- **THEN** `command.start` is `["copilot","--yolo"]` and `command.run` is `["copilot","--yolo","-s"]`
- **WHEN** `gig who --cli opencode --json` runs
- **THEN** `command.start` is `["opencode","--auto"]` and `command.run` is `["opencode","run","--auto"]`
- **WHEN** `gig who --cli gemini --json` runs
- **THEN** `command.start` is `["gemini","--yolo"]`

#### R7: Facts on all seven
Every shipped definition SHALL carry `process`, `skills` and `verified` per the intake § Part 2/4/5 tables, plus `screen` where the intake table gives values. The kimi, opencode and agy composer glyphs SHALL be observed in a throwaway tmux pane, or left unset with a comment when they cannot be observed. The opencode skills directory name and `.agents` support SHALL be confirmed before shipping, and only confirmed entries ship. Setting `verified` on claude, codex, kimi and agy SHALL follow a re-check of their `start`/`run` flags against the installed help. If a shipped flag no longer exists, apply SHALL stop and report it rather than change launch behavior. Provenance comments SHALL be updated to the versions actually checked.

- **GIVEN** the shipped set
- **WHEN** `gig clis --json --full` runs
- **THEN** all seven rows carry `process`, `skills` and `verified`

### Commands

#### R8: `gig clis --json --full` and `clis show` keys
`gig clis` SHALL accept `--full`, valid only with `--json`. Without `--json` it is exit 2 with a message containing `--full requires --json`. The `--full` `result` SHALL be an array, in `gig clis` order, of the `clis show <name> --json` object plus `installed`. `clis show --json` SHALL gain `process`, `skills`, `screen` and `verified` (each omitted when absent) and `installed`. Human `clis show` SHALL print the new keys when set.

- **GIVEN** the shipped set
- **WHEN** `gig clis --json --full` runs
- **THEN** every top-level key present in each `shipped/<name>.yaml` is present and non-empty in that CLI's row, and each row equals `clis show <name> --json`'s result

#### R9: `gig clis --json` unchanged
`gig clis --json` without `--full` SHALL be byte-identical to the pre-change output for every row that exists before the change, with the same keys, order and values. The three new CLIs add rows only. Schema stays 1.

- **GIVEN** a golden file captured from the pre-change build (four shipped CLIs, temp HOME, fixed fake PATH)
- **WHEN** the post-change `gig clis --json` is filtered to those four names
- **THEN** each of the four rows is byte-identical to the golden

#### R10: `gig skills dirs [cli] [--json]`
A new read-only command group `skills` with subcommand `dirs` SHALL behave as follows:

- With no argument it lists installed definitions (`launch.Installed`) that have `skills`, in `gig clis` order.
- With a CLI name it lists that CLI whether or not it is installed. An unknown name is exit 1 with the existing unknown-CLI message and suggestion. More than one positional is exit 2.
- Human output is a `CLI   SCOPE   DIR` table, user rows (expanded, absolute) before project rows (verbatim).
- `--json` `result` is `[{cli, dirs, project}]`, with both arrays always present.
- It never probes or creates directories.
- Exit codes are 0, 1 (unknown CLI or no `$HOME`) and 2.
- The positional completes CLI names, help follows the toolkit help standard, and `skills` becomes a reserved root name.

- **GIVEN** temp HOME, fake `claude` and `codex` on PATH, nothing else
- **WHEN** `gig skills dirs --json` runs
- **THEN** `result` has exactly two rows, claude then codex, with `$HOME`-expanded `dirs`
- **WHEN** `gig skills dirs nosuch` runs
- **THEN** exit 1

#### R11: `gig doctor` version check
Doctor SHALL add one `version:<cli>` check (human `version <cli>`) for each definition that is installed and has `verified`. The rows come after the `env:` rows and before the `files:` rows, in `gig clis` order.

- **Probe:** `process.version`, default `[process.binary, --version]`, falling back to the install-check start's first argument when there is no `process`. It runs directly with no shell, stdin `/dev/null`, in its own process group, with a 2 s budget, all probes concurrent. The parser takes the first `[0-9]+(\.[0-9]+)+` token from the first non-empty stdout line, falling back to stderr.
- **Reading at the output cap** (each stream keeps at most 64 KiB; *truncated* means the stream had more bytes than were kept):
  1. The *first non-empty line* of a stream is the first line in the kept bytes that contains a non-whitespace character. It is *complete* when it ends in a newline within the kept bytes, or when the stream was not truncated.
  2. A token found in an incomplete first line is accepted only if the kept bytes show where it ends. The character after it must be present and must be neither a digit nor a `.` followed by a digit. A `.` that is the last kept byte does not count as an end. Otherwise the reading is unreliable.
  3. stdout decides first. If stdout's first non-empty line yields an accepted token, use it. If stdout was truncated and its first non-empty line is unknown (only whitespace was kept) or unreliable, the result is `warn` naming the 64 KiB cap, and stderr is NOT consulted. If that line is complete but has no token, the result is `warn` (no version), and stderr is not consulted.
  4. stderr is consulted only when stdout has no non-empty line and was not truncated. The same rules 1–3 apply to stderr.
  - **GIVEN** stdout is 65,536 spaces then `1.20`, and stderr is `diagnostic 1.2`
  - **THEN** the result is `warn` naming the cap, not `ok`
  - **GIVEN** stdout is one line longer than 64 KiB that begins `CLI 1.20. Build `
  - **THEN** the token `1.20` is accepted (the kept `. ` ends it)
- **Status:**
  - installed ≤ verified → `ok`, with detail `<inst> (verified <ver>)`
  - newer → `warn`, with detail `<inst>, newer than the verified <ver>`
  - unreadable → `warn`, with a detail naming the command and the reason
  - The comparison is numeric per segment, missing segments = 0.
- The new check never yields `fail`.
- The probe is captured with the other path checks before roster hooks run.
- Doctor help and memory wording change from "probes executables without starting agents" to "runs each installed CLI's version command but never starts an agent session".

- **GIVEN** a fake `claude` printing `9.9.9 (Claude Code)`
- **WHEN** `gig doctor --json` runs
- **THEN** check `version:claude` is `warn` with `9.9.9, newer than the verified …`, and the exit code is unaffected by it
- **GIVEN** a fake that sleeps 5 s
- **THEN** its row is `warn` with a timeout detail, and the doctor returns in roughly 2 s

### Docs

#### R12: Support matrix page
`docs/site/clis.md` SHALL exist with one row per shipped CLI. The columns are CLI, binary, process names, headless run, prompt, efforts, skills (user / project) and verified. A short intro covers one-file-per-CLI, `gig clis show` being authoritative, and GB/GC adding columns. All links stay inside `docs/site/` or are absolute. README links to it. A drift test SHALL fail when a shipped definition lacks a row, or when the row's binary or verified version differs from the definition.

- **GIVEN** a shipped definition with `verified: "2.1.332"`
- **WHEN** the page row says `2.1.331`
- **THEN** the drift test fails

#### R13: Docs with the code and PR evidence
- `docs/site/skill.md` SHALL document `gig clis --json --full`, `gig skills dirs` and the seven CLIs with net-zero line change (≤150 lines, existing budget test), then `just sync-skill`.
- `README.md` SHALL list the new command and flag.
- Help for `clis`, `clis show`, `skills`, `skills dirs`, `doctor` and the root `Long` (which names `skills`) SHALL be updated.
- `docs/demos/agent-cli-facts.demo` SHALL be committed for `just demo agent-cli-facts --before` evidence.
- Every place saying gig ships four CLIs SHALL say seven.

- **GIVEN** the change
- **WHEN** `go test ./...` runs
- **THEN** the skill drift and budget tests pass, and `help-dump` includes `skills dirs`

### Non-Goals

- `gig skills install` — the plan's GA decision is that gig only says where skills go; copying is the caller's job.
- `gig screen classify` and any screen engine — patterns are data only; the engines stay with the pane owner.
- `chat`, `events`, `start_prompt`, `can.fork`, `resume` changes — GB and GC.
- Any hexokit or fab-kit edit (Rule 6).
- Changing the existing doctor `cli:` warn rule for unused, uninstalled CLIs.

### Design Decisions

#### New definition facts are replaced whole through `extends`
**Decision**: `process`, `skills` and `screen` follow the `discover` rule: absent inherits, present replaces whole. `verified` is child-wins.
**Why**: One "absent inherits, present replaces" rule across every structured key is predictable, and a per-field merge of patterns or directory lists has no obvious meaning.
**Rejected**: Per-field merge like `can`, which makes it impossible to drop an inherited glyph or directory.
*Introduced by*: 261205-dl36-agent-cli-definition-facts

#### Skills directories carry the CLI's own home variable inline
**Decision**: Each `skills.dirs` entry is one string in the grammar `~/…`, `/…` or `${NAME:-default}/…`, expanded at call time.
**Why**: It covers CLAUDE_CONFIG_DIR, CODEX_HOME, COPILOT_HOME, KIMI_CODE_HOME and XDG_CONFIG_HOME without extra keys, and the form is familiar from the shell. Reading an agent's home variable is a fact about that agent, not a gig preference (Constitution VI).
**Rejected**: A separate `home: {env, default}` key plus a `{home}` placeholder, which adds a key and a placeholder before GB and GC need them.
*Introduced by*: 261205-dl36-agent-cli-definition-facts

#### Screen chip patterns match the whitespace-stripped capture
**Decision**: `paste_chips` and `image_chips` are RE2 patterns over the capture with all whitespace removed, ported verbatim from hexokit.
**Why**: Port, do not rewrite (plan Rule 3). hexokit's echo probe consumes exactly this form, so moving the data does not change its behavior.
**Rejected**: Patterns over the rendered line with spaces, which every consumer that strips whitespace would have to rewrite.
*Introduced by*: 261205-dl36-agent-cli-definition-facts

#### Doctor reads versions concurrently under one 2 s budget and never fails on them
**Decision**: The version probes run concurrently with a 2 s budget each, a newer or unreadable version is `warn`, and the check never fails.
**Why**: The budget matches the toolkit version standard. Concurrency bounds doctor's added wait to about 2 s, and a CLI update must not turn doctor red.
**Rejected**: Sequential probes (up to 14 s), and failing on a newer CLI, which turns every vendor release into a doctor failure.
*Introduced by*: 261205-dl36-agent-cli-definition-facts

## Tasks

Commit discipline (plan Rule 7, Constitution IX): each part's failing tests are committed as one `test: …` commit before that part's code commit. Part 1 has no test commit. Commit messages end with the `Co-Authored-By` trailer from the session's attribution rule. Tests run the built binary under a temp `HOME` with fake CLIs on a temp `PATH` (existing helpers in `src/cmd/gig/*_test.go`). No test or fixture copies a real chat, settings file or screen.

### Phase 1: Part 1 — the charter

- [x] T001 Amend `fab/project/constitution.md` to 1.4.0 (widen V, add X and XI per intake § Part 1, keep IV unchanged, update the Governance line), update `fab/project/config.yaml` `project.description`, the `README.md` tagline and `fab/project/context.md` § Overview (seven definitions). Commit `docs: widen gig's charter to every agent CLI fact (constitution 1.4.0)` <!-- R1 -->

### Phase 2: Part 2 — roster parity and `process`

- [x] T002 Capture the pre-change golden of `gig clis --json` (temp HOME, the fixed fake PATH the tests use) into `src/cmd/gig/testdata/clis-before.json` using the *current* build, before any code change. It is committed with T003. <!-- R9 -->
- [x] T003 Write the failing Part 2 tests and commit `test: three new agent CLIs and process facts`. The tests go in `src/cmd/gig/clis_test.go`, `src/cmd/gig/who_test.go` and `src/internal/clis/load_test.go`:
  - `who --cli gemini|copilot|opencode --json` argv (R6 scenarios)
  - seven shipped CLIs in `gig clis --json`
  - `clis show claude --json` `process`
  - a same-named user override and an `extends` override of `process`, plus `extends` inheritance
  - each invalid `process` case <!-- R2 R6 -->
- [x] T004 Add `process` to `src/internal/clis/raw.go` (strict decode and validation), `definition.go` (`Definition`, `Full`, `YAMLView`) and `flatten.go` (replace-whole overlay). <!-- R2 --> <!-- rework: process.host empty-string must be rejected; share the argv validator with discover.argv -->
- [x] T005 Add `src/internal/clis/shipped/{gemini,copilot,opencode}.yaml` per intake § Part 2 and add `process` to `claude/codex/kimi/agy.yaml` per the intake process table. Update any test or code that enumerates the shipped set (completion, roster, menu, names tests) for seven CLIs. Make the T003 tests pass and commit `feat: gemini, copilot and opencode definitions; process facts on all seven`. <!-- R6 R7 --> <!-- rework: drop the duplicate TestClis_ListsSevenShippedCLIs (covered by TestClis_ListsShippedDefinitions) -->

### Phase 3: Part 3 — the one read

- [x] T006 Write the failing Part 3 tests in `src/cmd/gig/clis_test.go` and commit `test: gig clis --json --full`:
  - every shipped YAML key is present and non-empty in `--full`
  - a `--full` row equals `clis show --json` plus `installed`
  - `--full` without `--json` exits 2
  - the four pre-existing rows of `gig clis --json` are byte-identical to `testdata/clis-before.json` <!-- R8 R9 -->
- [x] T007 Implement `--full` in `src/cmd/gig/clis.go` and add `installed` to the show view (`definition.go` `Full`). Update `clis` and `clis show` help. Make the tests pass and commit `feat: gig clis --json --full`. <!-- R8 R9 -->

### Phase 4: Part 4 — skills and screen

- [x] T008 Verify facts against the installed CLIs:
  - Confirm OpenCode's user skills directory name and `.agents` support (OpenCode docs or a probe skill under a temp HOME).
  - Observe the composer glyphs of kimi, opencode and agy, plus the claude, codex and copilot glyphs and paste chips where practical, in a throwaway tmux pane (e.g. `tmux -L gig-verify new-session -d -x 120 -y 40 '<cli>'`, then `capture-pane -p`, then kill the server).
  - Record the results in the YAML provenance comments only. Nothing captured is committed. <!-- R7 -->
- [x] T009 Write the failing Part 4 tests and commit `test: skills and screen facts; gig skills dirs`. The tests go in a new `src/cmd/gig/skills_test.go` plus `src/internal/clis/load_test.go`:
  - the R10 scenarios
  - `CODEX_HOME=/x` and empty-`CODEX_HOME` expansion
  - a named uninstalled CLI is listed
  - an unknown CLI exits 1, and two positionals exit 2
  - the human table header and rows
  - user overrides of `skills` and `screen` show in `skills dirs` and `clis show --json`
  - each invalid `skills` and `screen` case (bad regex, relative `dirs` entry, `..` in `project`, empty composer string, bad wall kind) <!-- R3 R4 R10 -->
- [x] T010 Add `skills` and `screen` to `src/internal/clis` (`raw.go` validation, including the dirs grammar and `regexp.Compile`; `definition.go` views; `flatten.go` replace-whole). Put the call-time path expansion in `src/internal/clis` (e.g. `skills.go`, with a comment on Constitution VI). <!-- R3 R4 --> <!-- rework: skills.dirs grammar must reject stray $ forms after ~/ and inside the default -->
- [x] T011 Add the `skills dirs` command:
  - a new `src/cmd/gig/skills.go` (`skillsCmd`/`skillsDirsCmd` cobra constructors, registered in `main.go`)
  - a human table renderer in `src/internal/render/`
  - CLI-name completion via `firstArgCompletion(completeCLIs)`
  - help text per R10
  - a check that the reserved-name logic covers `skills` <!-- R10 --> <!-- rework: listing logic into internal/; unknown-CLI near-miss suggestion; absolute user paths for relative env overrides; escape DIR cells --> <!-- rework: cycle 2: explicit empty CLI arg must be a lookup (exit 1); every user path absolute even with relative HOME; document the override fallback in help -->
- [x] T012 Add `skills` (all seven) and `screen` (per the intake table and T008 observations) to the shipped YAML files. Make the T009 tests pass and commit `feat: skills and screen facts; gig skills dirs`. <!-- R3 R4 R7 R10 --> <!-- rework: agy screen: ship hexokit's agy 1.4.7 paste chip (inject.go:632) -->

### Phase 5: Part 5 — verified, matrix page, doctor

- [x] T013 Re-check the `start`/`run` flags of claude, codex, kimi and agy against the installed `--help`, and of copilot and opencode against theirs. If a shipped flag no longer exists, STOP and report it (do not change launch behavior). <!-- R7 -->
- [x] T014 Write the failing Part 5 tests and commit `test: verified versions, the support matrix and the doctor version check`. The tests go in `src/cmd/gig/doctor_test.go` (and `src/internal/doctor/report_test.go` where unit-level):
  - newer → warn with exit 0
  - equal → ok, older → ok
  - a sleeping fake → warn with a timeout, bounded duration
  - no version token → warn
  - an uninstalled CLI gets no row
  - a user definition without `verified` gets no row
  - an invalid `verified` is skipped with a warning
  - a drift test for `docs/site/clis.md` (in `src/cmd/gig` or a docs test alongside the skill drift test)
  - Fake CLIs in existing doctor tests that are now installed will produce version rows, so they need predictable `--version` output. Adjust the expectations in the same test commit. <!-- R5 R11 R12 --> <!-- rework: cycle 3: add tests for each R11 § Reading at the output cap rule, including both scenarios --> <!-- rework: doctor test must not depend on host claude; drift test must compare named cells exactly -->
- [x] T015 Add `verified` to `src/internal/clis` (raw validation, views, child-wins flatten) and to all seven shipped files, with updated provenance comments. <!-- R5 R7 -->
- [x] T016 Implement the version probe and the `version:<cli>` check in `src/internal/doctor/`:
  - captured in `CapturePathChecks`
  - concurrent, 2 s budget, process group via `src/internal/proc`, stdin `/dev/null`
  - token parse and numeric compare
  - placed in `Report` after the env rows, with human name `version <cli>` in the renderer
  - Update `doctor` help in `src/cmd/gig/doctor.go`. <!-- R11 --> <!-- rework: cycle 3 (revise requirements): implement R11 § Reading at the output cap exactly --> <!-- rework: bound pipe wait (WaitDelay); numeric compare without int saturation --> <!-- rework: cycle 2: a token truncated by the 64 KiB cap must not be compared; warn when the cap prevents a reliable read -->
- [x] T017 Write `docs/site/clis.md` (the support matrix per R12) and link it from `README.md`. Make the T014 tests pass and commit `feat: verified versions, support matrix page and doctor version check`. <!-- R11 R12 -->

### Phase 6: Polish — docs and evidence

- [x] T018 Update docs with the code:
  - `docs/site/skill.md` (the `--full` flag, `skills dirs`, seven CLIs; net-zero lines, ≤150), then `just sync-skill`
  - `README.md` command list
  - the root `Long` help naming `skills` in `src/cmd/gig/main.go`
  - every "four CLIs" mention in help and docs
  - `go test ./...` and `go vet ./...` green from `src/`
  - Commit `docs: skill page, README and help for the agent CLI facts`. <!-- R13 -->
- [x] T019 Add `docs/demos/agent-cli-facts.demo`, which runs `gig clis`, `gig clis --json --full`, `gig clis show copilot`, `gig skills dirs`, `gig skills dirs codex --json`, `gig doctor` and `gig who --cli opencode --json`. Run `just demo agent-cli-facts --before` once to check it works. The output stays in the gitignored `.demo/`. Commit the `.demo` file. <!-- R13 --> <!-- rework: demo line must keep gig's diagnostic and exit status on Before -->

## Execution Order

- Phases run strictly in order (Parts 1→5, then polish); each part's `test:` commit precedes its code commit.
- T002 MUST run before T004 (the golden comes from the unchanged build).
- T008 informs T012; T013 gates T015 (stop on a vanished flag).

## Acceptance

### Functional Completeness

- [x] A-001 R1: The constitution is at 1.4.0 with V widened, X and XI added and IV unchanged; config description, README tagline and context.md are updated
- [x] A-002 R2: `process` decodes strictly, validates per the intake table, flattens replace-whole and shows in `clis show`
- [x] A-003 R3: `skills` validates both grammars and expands `~` and `${NAME:-default}` at call time
- [x] A-004 R4: `screen` validates, including RE2 compilation with field and index in the error
- [x] A-005 R5: `verified` validates against `^[0-9]+(\.[0-9]+)*$` and is child-wins through `extends`
- [x] A-006 R6: The gemini, copilot and opencode definitions match intake § Part 2 exactly
- [x] A-007 R7: All seven shipped definitions carry `process`, `skills` and `verified`, with `screen` where data exists; provenance comments state what was checked and at which version
- [x] A-008 R8: `gig clis --json --full` returns show-objects plus `installed` in `gig clis` order
- [x] A-009 R10: `gig skills dirs` lists installed CLIs (or the named one) with expanded user dirs and verbatim project dirs, in both human and JSON forms
- [x] A-010 R11: Doctor emits `version:<cli>` rows per installed CLI with `verified`, in the specified position
- [x] A-011 R12: `docs/site/clis.md` exists, README links it, and the drift test pins binary and verified per shipped CLI
- [x] A-012 R13: The skill page (≤150 lines, synced), README, help and the demo file are updated; no "four CLIs" claim remains — The corrected Before and After transcripts show exit 2 and exit 0 for `--full`. Only the four-definition count in memory is pending hydrate.

### Behavioral Correctness

- [x] A-013 R9: The four pre-existing rows of `gig clis --json` are byte-identical to the pre-change golden
- [x] A-014 R11: Doctor's wording and memory no longer claim it only probes paths; it runs version commands and never starts an agent session — Doctor help is updated. The old description still appears in `docs/memory/cli/commands.md:170`, which the apply dispatch reserved for hydrate.

### Scenario Coverage

- [x] A-015 R6: Tests assert the `who --cli` argv for each of the three new CLIs, with empty-placeholder drops
- [x] A-016 R2: Tests cover a same-named user override, an `extends` override and `extends` inheritance of `process`; R3/R4 overrides are covered for `skills` and `screen`
- [x] A-017 R10: Tests cover the env override, the empty env fallback, a named uninstalled CLI, an unknown CLI (exit 1) and extra args (exit 2)
- [x] A-018 R11: Tests cover newer→warn with exit 0, equal and older→ok, timeout→warn with bounded time, no token→warn, and no row for uninstalled CLIs or CLIs without `verified`

### Edge Cases & Error Handling

- [x] A-019 R8: `--full` without `--json` exits 2 with a message naming `--json`
- [x] A-020 R3: Relative `dirs`, `$NAME` without a default, `..` in `project`, and `~` or `/` in `project` are each rejected with a warning naming the field
- [x] A-021 R11: A version probe that hangs, exits non-zero or prints no token never fails doctor and never blocks beyond the budget
- [x] A-030 R11: At the 64 KiB cap, a truncated stdout whose first non-empty line is unknown or unreliable gives `warn` naming the cap and never falls back to stderr; a token whose end is visible in the kept bytes (e.g. `CLI 1.20. Build …` on an over-long line) is accepted; exact-EOF and split-token cases keep their behavior

### Code Quality

- [x] A-022 Pattern consistency: New code follows the existing cobra-constructor, `internal/` logic and render patterns (Constitution VIII), with tests through the binary
- [x] A-023 No unnecessary duplication: Validation reuses the existing placeholder and name helpers, and execution reuses `internal/proc` and `launch.Find`/`launch.Installed`
- [x] A-024 Readability over cleverness: Validation and expansion are small named functions
- [x] A-025 No god functions: No new function exceeds ~50 lines without clear reason
- [x] A-026 No magic strings or numbers: The 2 s budget, check prefixes and grammar regexes are named constants
- [x] A-027 Test-first history: The git log shows a `test:` commit for each of Parts 2–5 before that part's code commit

### Security

- [x] A-028 R11: The version probe runs argv directly with no shell, stdin `/dev/null`, in its own process group, and never prints environment values (Constitution VII)
- [x] A-029 R7: No fixture or committed file contains a real chat, settings file, hook config or screen capture (plan Rule 5)

## Notes

- Check items as you review: `- [x]`
- All acceptance items must pass before `/fab-continue` (hydrate)
- If an item is not applicable, mark checked and prefix with **N/A**: `- [x] A-NNN **N/A**: {reason}`

## Deletion Candidates

- `src/cmd/gig/doctor_test.go:917` — The stderr-only fixture and expected version check are already covered by `TestDoctor_VersionCheckFallsBackToStderr` at line 806.

## Deferred Findings

- should-fix — `src/cmd/gig/doctor_test.go:883` — The trailing-dot fixture pads with 65,534 spaces, so only `1.` fits and the version regex finds no token. Use 65,532 spaces to retain `1.2.` and exercise the check for a dot immediately after a matched token. The binary gave the required cap warning with that input.
- should-fix — `docs/memory/cli/commands.md:170`, `docs/memory/resolution/agent-cli-definitions.md:11`, and `docs/memory/cli/json-envelope.md:65` — Hydrate owns the pending doctor wording, seven-CLI roster, and JSON contract updates. Recheck A-012 and A-014 after hydration.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Intake tables are normative for per-CLI values and validation | The intake is the state-transfer artifact and carries the verified values | S:90 R:85 A:90 D:90 |
| 2 | Confident | The golden for R9 is captured from the unchanged build before any code edit and filtered to the four existing names | The only faithful way to prove byte-identity across the change | S:75 R:85 A:80 D:70 |
| 3 | Confident | `installed` is added to the `clis show --json` result as well as to `--full` rows | Keeps the two shapes identical, as the plan asks ("the same keys"); adds keys only | S:70 R:80 A:75 D:70 |
| 4 | Confident | An installed version older than `verified` is `ok`, with both versions in the detail | Intake row 20; the plan only asks to warn on newer; easily changed | S:60 R:85 A:60 D:55 |
| 5 | Confident | Existing doctor tests whose fakes become "installed" CLIs with `verified` get predictable `--version` output in the Part 5 test commit | The new rows appear wherever a shipped CLI's fake is on PATH | S:70 R:85 A:75 D:70 |
| 6 | Confident | The version probe's executable comes from `process.version` (default `[binary, --version]`), looked up on PATH | Data-driven (Principle V); falls back to the install-check start when there is no `process` | S:70 R:80 A:75 D:70 |

6 assumptions (1 certain, 5 confident, 0 tentative).
