# Plan: Ship a Fifth Role, `orchestrator`

**Change**: 261203-tuht-ship-orchestrator-role
**Intake**: `intake.md`

## Requirements

### Roles: shipped registry and compatibility

#### R1: Ship and reserve `orchestrator`
gig SHALL ship `session`, `orchestrator`, `worker`, `review`, `quick`, in that order. The new role SHALL be listed as shipped, owned by `["gig"]`, with `about: "who coordinates the work"`. It SHALL appear in known-role diagnostics, be valid in preset writes, and use shipped-role rendering. `gig role add orchestrator --by <tool>` SHALL exit 1. If an existing registration file declares that name, the registry SHALL warn and ignore the entry while continuing to load other roles and resolve lookups.

- **GIVEN** a registration file listing `orchestrator` and `triage`
- **WHEN** `gig role ls --json` runs
- **THEN** it reports the shipped `orchestrator` entry and the registered `triage` entry, and warns about the ignored entry

### Resolution: CLI and per-field precedence

#### R2: Inherit only the session CLI from a preset
For `orchestrator`, the CLI SHALL be the first supplied value from `--cli`, flattened `roles.orchestrator.cli`, flattened `roles.session.cli`, and `claude`. A single role fallback helper SHALL supply the parent rule for preset CLI selection and CLI-definition lookup. `session` has no parent. `orchestrator` follows `session`. `worker`, `review`, `quick`, registered roles and unknown roles continue to use the existing worker rules.

- **GIVEN** a preset assigning `codex` to `session` and `kimi` to `worker`
- **WHEN** `gig who orchestrator --preset <name>` runs
- **THEN** the CLI is `codex`

#### R3: Resolve model and effort independently
Each field SHALL take the first non-empty value from its flag, the flattened `roles.orchestrator` field (unless `--cli` changes the preset's CLI), and the selected CLI definition's `roles.orchestrator` entry. The definition's `roles.session` entry SHALL supply both defaults when its `orchestrator` entry is absent. Missing fields after that resolve empty. Preset pins on `session` or `worker` SHALL have no effect on `orchestrator` model or effort. A definition with only a worker entry SHALL supply empty defaults for `orchestrator`.

- **GIVEN** a preset extending `claude` that pins `session` to `haiku`, and a user CLI definition with only `roles.session: { model: s, effort: low }`
- **WHEN** `gig who orchestrator --preset pin` runs with and without `--cli` naming the user definition
- **THEN** the answers are `claude / sonnet / medium` without the flag and `<user CLI> / s / low` with it

#### R4: Ship the specified defaults and preset descriptions
The `orchestrator` definition entries SHALL be `sonnet / medium` on `claude`, `gpt-6-astra / medium` on `codex`, `gemini-3.1-pro-high` with empty effort on `agy`, and absent on `kimi`. Shipped preset assignments SHALL stay as shipped. `claude-codex` and `claude-kimi` SHALL say `Session and orchestrator on Claude Code; worker, review and quick on Codex` and `Session and orchestrator on Claude Code; worker, review and quick on Kimi`, respectively.

- **GIVEN** the shipped presets
- **WHEN** `gig who orchestrator` runs with each preset
- **THEN** the answer is `claude / sonnet / medium` on `claude`, `claude-codex` and `claude-kimi`, and `codex / gpt-6-astra / medium` on `codex`
- **AND** an omitted preset picks `claude`, and explicit `--cli codex`, `--cli agy`, and `--cli kimi` pick their respective defaults

#### R5: Verify the contract through the built binary first
The tests SHALL establish the shipped order, metadata, reserved name behavior, known-role diagnostic, accepted preset writes, precedence and fallback scenarios from intake, together with compatibility for existing roles. A normal `gig who orchestrator --json` SHALL have schema 1, the existing shape, `result.role: "orchestrator"`, `result.registered: true`, and no warning. An unknown role SHALL still warn `role "<R>" is not registered; resolving it as a worker`. The tests SHALL be observed failing before implementation and recorded together in one `test:` commit before production changes. `just test` and `cd src && go vet ./...` SHALL pass at completion.

- **GIVEN** an empty user configuration
- **WHEN** the built binary runs `gig who orchestrator --json`
- **THEN** it reports a registered role with no warning and the same envelope and result keys as `gig who session --json`

### Documentation: CLI help, public docs and design record

#### R6: Use `orchestrator` for the role in CLI help
`gig role` help SHALL list all five roles and use the neutral `hydrate` registration example. Root help SHALL call `fab` and `hexokit` tools. The helper comment in `src/cmd/gig/skill.go` SHALL say `trivial wiring`. Applicable shll standards SHALL be consulted before the edits.

- **GIVEN** the built binary
- **WHEN** a caller reads root and role help
- **THEN** root help says `tools (fab, hexokit)` and role help lists `orchestrator` second and shows the `hydrate` example

#### R7: Document the role and resolution rules in public docs
`README.md` SHALL list the five roles and explain the two CLI inheritance paths. It SHALL use `tools` in the introduction and `Running agents keeps raising one question` in the Why section. `docs/site/skill.md` SHALL say `Tools such as` and explain both resolution steps for the five roles. `just sync-skill` SHALL update the byte-identical embedded copy. Applicable shll standards SHALL be consulted before the edits.

- **GIVEN** the updated canonical skill page
- **WHEN** the caller runs `gig skill`
- **THEN** the embedded page matches the canonical file and explains the default paths for `orchestrator`, `review`, `quick`, and registered roles

#### R8: Update the design study, index and Constitution IV
The design study SHALL retain its structure and two themes, add a 2026-12-03 decision note, list `orchestrator` as a kind of session with `Who coordinates the work`, map hexokit's unattended runs to `quick` and chat to `orchestrator`, update the five-role rationale, move the set-aside lead role into the dated decision with the reason for reversing it, mark `["Orchestrator", 6, 1]` covered, and say `twenty coding tools and agent frameworks`. The specs index SHALL describe the updated study. Constitution IV SHALL refer to calling tools, list the five roles, and preserve neutrality. The Constitution SHALL become version 1.2.0, last amended 2026-12-03.

- **GIVEN** the study linked from `docs/specs/index.md`
- **WHEN** the reader opens the study
- **THEN** the table, mapping, chart and dated rationale agree about the fifth role

### Non-Goals

- Preserve `session` as the default lookup role and preserve schema 1.
- Keep config formats, launch modes, other repositories, other Fab changes and `fab/plans/` outside the change. Memory updates belong to hydrate.

### Design Decisions

#### Ship a role that follows the session CLI

**Decision**: `orchestrator` follows the session's CLI by default and gets its own model and effort defaults from CLI definitions.
**Why**: A coordinating chat needs a lower-cost default and should stay on the same CLI as the session when a preset moves the worker.
**Rejected**: A registered role follows the worker's CLI. Reusing `quick` would tie the chat's defaults to unattended runs.
*Introduced by*: 261203-tuht-ship-orchestrator-role

## Tasks

### Phase 1: Tests first

- [x] T001 Write and run the red contract tests in `src/cmd/gig/{role,who,preset,preset_resolve}_test.go`, and update the shipped expectations in `src/internal/roles/{roles,registry}_test.go` and `src/internal/presets/{flatten,write}_test.go`. Commit them together before implementation. <!-- R5 --> <!-- rework: add a fixture whose orchestrator pins sit on the implicit default CLI and assert that --cli claude keeps them, plus a genuinely different --cli that drops them (the existing tuned fixture inherits codex, so its --cli claude case was already correct) -->

### Phase 2: Implementation

- [x] T002 Add the shipped constant, order, and description in `src/internal/roles/{roles,registry}.go`. Verify registry, rendering, and preset validation use the shipped roster. <!-- R1 -->
- [x] T003 Add the shared fallback rule in `src/internal/roles/roles.go` and use it for CLI selection in `src/internal/presets/flatten.go`. <!-- R2 -->
- [x] T004 Use the fallback rule for a missing definition entry in `src/internal/resolve/resolve.go`. Preserve exact-role preset values and the existing flag logic. <!-- R3 --> <!-- rework: resolve.go computes `replaced` against presetCLI, which is empty when the role falls back to the default CLI, so --cli naming that same CLI drops the preset pins; compare the flag against the CLI the role resolves to without the flag (preset CLI, else the default) -->
- [x] T005 Set defaults in `src/internal/clis/shipped/{claude,codex,agy}.yaml` and update descriptions in `src/internal/presets/shipped/{claude-codex,claude-kimi}.yaml`. Run the affected tests and commit the implementation. <!-- R4 -->

### Phase 3: Documentation and verification

- [x] T006 Update `src/cmd/gig/{main,role,skill}.go` for the help and caller wording. <!-- R6 -->
- [x] T007 Update `README.md` and `docs/site/skill.md`. Run `just sync-skill` to update `src/cmd/gig/skill.md`. <!-- R7 -->
- [x] T008 Update `docs/wiki/gig-default-roles.html`, `docs/specs/index.md` and `fab/project/constitution.md`. <!-- R8 -->
- [x] T009 Verify with `just test` and `cd src && go vet ./...`, then commit the documentation and current Fab change artifacts. <!-- R5 --> <!-- rework: re-run just test and go vet after the fix; commit the test change before the code change -->

## Acceptance

### Functional Completeness

- [x] A-001 R1: The CLI lists five shipped roles in the specified order, reserves `orchestrator`, and accepts its preset fields.
- [x] A-002 R2: One shared rule makes `orchestrator` follow `session` for preset CLI selection.
- [x] A-003 R3: Definition fallback applies only when the role's entry is absent. Flags and exact-role preset values take precedence independently per field. An explicit `--cli` that names the CLI the role already resolves to (including the implicit default, claude) keeps the role's preset model and effort: `haiku` / `low` in the binary test.
- [x] A-004 R4: Defaults match the intake's preset and CLI tables. Both hybrid preset descriptions match the requested text.
- [x] A-005 R5: A single failing test commit precedes the feature commit, and the full test and vet commands pass at completion.
- [x] A-006 R6: CLI help and the skill helper comment use the specified wording.
- [x] A-007 R7: README and the synchronized canonical and embedded skill bundles explain the five roles and their CLI inheritance.
- [x] A-008 R8: The dated design study, chart, specs index and Constitution IV agree about the fifth role.

### Behavioral Correctness

- [x] A-009 R2: The session CLI wins over a different worker CLI, and an explicit role assignment wins over both.
- [x] A-010 R3: Pins on session and worker remain local to those roles. A genuinely different `--cli` suppresses the role's preset model and effort (switching to codex gives `gpt-6-astra` / `medium`); naming the same CLI, explicit or implicit, does not.
- [x] A-011 R5: Schema 1, existing roles, the no-argument default and the unknown-role warning retain their contracts.

### Scenario Coverage

- [x] A-012 R4: Built-binary tests cover all four shipped presets, omitted preset, and each shipped CLI override.
- [x] A-013 R3: Built-binary tests cover flag precedence, a pinned session model and effort, and definitions with only a session or worker entry.

### Edge Cases & Error Handling

- [x] A-014 R1: A legacy registration of `orchestrator` warns, preserves the other registrations and allows successful resolution.
- [x] A-015 R3: A partial role entry uses only its own defaults. A definition with neither the role nor its parent leaves model and effort empty.

### Code Quality

- [x] A-016 Pattern consistency: The implementation follows the existing package layout and data format.
- [x] A-017 No unnecessary duplication: Registry, preset, and rendering paths reuse the existing shipped-role checks.
- [x] A-018 Readability: The fallback rule is explicit and the affected functions remain focused.
- [x] A-019 Composition: Preset and definition resolution share the roles package's rule.
- [x] A-020 Named values: Code uses role constants and keeps CLI defaults in shipped definitions.

## Assumptions

0 assumptions.

## Deletion Candidates

None. All existing role resolution paths still have callers.
