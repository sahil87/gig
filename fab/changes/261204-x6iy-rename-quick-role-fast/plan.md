# Plan: Rename the Shipped Role `quick` to `fast`

**Change**: 261204-x6iy-rename-quick-role-fast
**Intake**: `intake.md`

## Requirements

### Roles: The fifth shipped role

#### R1: The fifth shipped role is named `fast`
gig SHALL ship five roles in this order: `session`, `orchestrator`, `worker`, `review`, `fast`. `fast` SHALL keep the former role's description (`who does the small stuff`), its fifth position, and its `worker` fallback. The shipped CLI definitions SHALL carry the same model and effort values under the key `fast` (`claude`: `sonnet`/`medium`; `codex`: `gpt-5.6-luna`/`low`; `agy`: `gemini-3.6-flash-low`). The shipped hybrid preset descriptions SHALL read `Session and orchestrator on Claude Code; worker, review and fast on Codex` and `… on Kimi`.

- **GIVEN** an empty config root
- **WHEN** `gig who fast --json` runs
- **THEN** it resolves `claude`, `sonnet`, `medium` with `registered: true`
- **AND** `gig role ls` lists `fast` fifth as `shipped`, owner `gig`, `who does the small stuff`, and the roster's fifth row is `fast`

#### R2: `quick` is no longer a role
gig SHALL NOT treat `quick` as a role: no alias, no deprecated spelling, no migration, no special case for the string. `quick` SHALL behave as any other unknown name.

- **GIVEN** only the shipped roles
- **WHEN** `gig quick` runs
- **THEN** exit 2 with `gig: unknown command "quick" for "gig"` and no suggestion clause
- **AND** `gig who quick --json` exits 0, resolves with worker fallbacks, reports `registered: false`, and warns `role "quick" is not registered; resolving it as a worker`

#### R3: Near-miss suggestions use `fast`, with no new collision
Near-miss candidates SHALL include `fast` among the shipped roles (alphabetical order `fast`, `orchestrator`, `review`, `session`, `worker`). `fast` SHALL NOT be within near-miss distance of any visible command or other shipped role.

- **GIVEN** only the shipped roles
- **WHEN** `gig who fsat` runs
- **THEN** exit 2 with `unknown role "fsat"; did you mean "fast"?`

### CLI surface and docs

#### R4: Help, README and skill name `fast`
Help examples, README and the skill bundle SHALL use `fast` for the role (`gig run fast "summarise the diff"`, `gig who fast --model sonnet --effort low --json`, `gig run fast "fix the typo"`), and the embedded skill SHALL equal `docs/site/skill.md`.

- **GIVEN** the built binary
- **WHEN** `gig run -h` runs
- **THEN** the first example is `gig run fast "summarise the diff"`

#### R5: Project governance and history notes
Constitution IV SHALL list `session`, `orchestrator`, `worker`, `review`, `fast` at version 1.3.0, Last Amended 2026-12-04. `fab/project/context.md` and the `docs/specs/index.md` wiki row SHALL reflect the rename. `docs/wiki/gig-default-roles.html` and the QoL plan's alias non-goal SHALL carry a dated 2026-12-04 amendment note; no other history document is rewritten.

- **GIVEN** the change is applied
- **WHEN** a reader opens the default-roles study or the QoL plan's non-goals
- **THEN** a dated note says `quick` was renamed `fast` with no alias, and the original text is intact

### Non-Goals

- Role aliases — a second name is a second vocabulary; the rename settles the `gig fast` wish.
- Preset migration or doctor checks for leftover `quick:` keys — the coordinated release makes `quick` simply unknown.
- Changes in fab-kit or hexokit — companion PRs.

### Design Decisions

#### Rename `quick` to `fast` with no transition
**Decision**: The fifth shipped role is renamed `fast` in one step: no alias, no deprecated spelling, no migration code. `quick` becomes an ordinary unknown name.
**Why**: gig, fab-kit and hexokit release together, so one vocabulary can replace the other at once; `fast` was fab's original name for the role.
**Rejected**: An alias (`fast` for `quick`) — keeps two vocabularies forever; a deprecation period — no consumer needs one under a coordinated release.
*Introduced by*: 261204-x6iy-rename-quick-role-fast

## Tasks

### Phase 1: Tests first

- [x] T001 Rewrite every role use of `quick` in `src/**/*_test.go` to `fast` (fixing aligned-column padding), add tests for `gig quick` (unknown command, exit 2, no suggestion, JSON usage envelope) and `gig who quick` (worker fallback, `registered: false`, warning), replace the `quikc` near-miss with `fsat`; confirm they fail against current code and commit them alone <!-- R1 R2 R3 R4 -->

### Phase 2: Core Implementation

- [x] T002 Rename the role in code and shipped data: `src/internal/roles/roles.go` (`Fast`), `src/internal/roles/registry.go`, `src/internal/clis/shipped/{claude,codex,agy}.yaml`, `src/internal/presets/shipped/{claude-codex,claude-kimi}.yaml`, help text in `src/cmd/gig/{role,run,who}.go`, any other Go reference; `just test` passes <!-- R1 R2 R3 R4 -->

### Phase 3: Docs

- [x] T003 Update `README.md` and `docs/site/skill.md`, then `just sync-skill` (after checking `shll standards` for the touched surfaces) <!-- R4 -->
- [x] T004 Amend `fab/project/constitution.md` IV (1.3.0, 2026-12-04), update `fab/project/context.md` and the `docs/specs/index.md` wiki row <!-- R5 -->
- [x] T005 Add the dated amendment notes to `docs/wiki/gig-default-roles.html` and `fab/plans/sahil/26-12-03-gig-quality-of-life.md` (alias non-goal) <!-- R5 -->

## Acceptance

### Functional Completeness

- [x] A-001 R1: `roles.Shipped` is `session, orchestrator, worker, review, fast`; `fast` has description `who does the small stuff` and the worker fallback
- [x] A-002 R1: Shipped CLI definitions carry `fast` with unchanged model/effort values; shipped preset descriptions name `fast`
- [x] A-003 R4: Help examples, README and `docs/site/skill.md` name `fast`; `src/cmd/gig/skill.md` equals the canonical copy
- [x] A-004 R5: Constitution IV lists `fast` at 1.3.0, Last Amended 2026-12-04; context.md and specs index updated; the two amendment notes exist

### Behavioral Correctness

- [x] A-005 R3: Near-miss of `fast` suggests `fast`; candidate order is `fast, orchestrator, review, session, worker`

### Removal Verification

- [x] A-006 R2: `git grep -niw quick -- src README.md docs/site` returns only the tests that assert `quick` is unknown; no alias or special case for `quick` exists

### Scenario Coverage

- [x] A-007 R2: Tests pin `gig quick` (exit 2, unknown command, no suggestion) and `gig who quick` (worker fallback, `registered: false`, warning)
- [x] A-008 R1: Tests pin `gig who fast`, `gig role ls`, roster order, and `gig fast` == `gig start fast`

### Edge Cases & Error Handling

- [x] A-009 R3: `fast` is not within near-miss distance of any visible command or other shipped role

### Code Quality

- [x] A-010 Pattern consistency: New tests follow existing test helpers and table patterns
- [x] A-011 No unnecessary duplication: Existing helpers (`assertNameError`, `runEnv`, `whoJSON`) reused
- [x] A-012 Readability: The rename leaves no dead `Quick` identifier or stale comment
- [x] A-013 No magic strings: Role name comes from `roles.Fast` in code; literals only in tests and data
- [x] A-014 Tests first: The git history has the test commit before the code commit, and the test commit fails against the parent's code

## Notes

- Check items as you review: `- [x]`
- All acceptance items must pass before `/fab-continue` (hydrate)
- If an item is not applicable, mark checked and prefix with **N/A**: `- [x] A-NNN **N/A**: {reason}`

## Deletion Candidates

- `src/cmd/gig/names_test.go:82` (`"quibs"` case in `TestFarUnknownRolesResolveAsWorker`) — it was the binary-level probe for a five-rune name two edits from the shipped `quick`; with `quick` renamed it is just another far name like `triage`. Replace it with a two-edit miss of `fast` (e.g. `fxsty`) to keep that property, or drop it.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Confident | The tests-first commit is made at T001, before the PR boundary's apply commit | Constitution IX requires the history order; the boundary commit then carries the code | S:85 R:85 A:85 D:80 |
| 2 | Confident | Use `fsat` (transposition) as the new near-miss probe for `fast` | Distance 1 from `fast`, far from every command | S:70 R:95 A:90 D:70 |

2 assumptions (0 certain, 2 confident, 0 tentative).
