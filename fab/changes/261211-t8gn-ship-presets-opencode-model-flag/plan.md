# Plan: Ship `pi-gemini` and `opencode-muse` Presets, Combine `claude-codex-kimi`, and Add `-m {model}` to `opencode` Start

**Change**: 261211-t8gn-ship-presets-opencode-model-flag
**Intake**: `intake.md`

## Requirements

### Resolution: Shipped Presets

#### R1: Five Shipped Presets
`gig` SHALL ship five read-only presets embedded in `src/internal/presets/shipped/*.yaml`: `claude`, `claude-codex-kimi`, `codex`, `opencode-muse`, and `pi-gemini`. The former `claude-codex` and `claude-kimi` shipped presets SHALL be removed.

- `claude`: `description: Claude Code for session and worker; the built-in default`, `roles: { session: { cli: claude }, worker: { cli: claude } }`
- `codex`: `description: OpenAI Codex for session and worker`, `roles: { session: { cli: codex }, worker: { cli: codex } }`
- `claude-codex-kimi`: `description: Session and orchestrator on Claude Code; worker and review on Codex; fast on Kimi`, `extends: claude`, `roles: { worker: { cli: codex }, fast: { cli: kimi } }`
- `pi-gemini`: `description: pi coding agent with Gemini models`, `roles: { session: { cli: pi, model: gemini-4-argon, effort: high }, orchestrator: { cli: pi, model: gemini-4-argon, effort: medium }, worker: { cli: pi, model: gemini-4-argon, effort: high }, review: { cli: pi, model: gemini-4-argon, effort: xhigh }, fast: { cli: pi, model: gemini-4-hydrogen, effort: low } }`
- `opencode-muse`: `description: OpenCode with Meta Muse models`, `roles: { session: { cli: opencode, model: muse-spark-1.3 }, orchestrator: { cli: opencode, model: muse-spark-1.3 }, worker: { cli: opencode, model: muse-spark-1.3 }, review: { cli: opencode, model: muse-spark-1.3 }, fast: { cli: opencode, model: muse-glimmer-30b } }`

All five shipped preset names SHALL be reserved in every source (`~/.config/gig/presets/` and repo `gig.yaml`). `claude-codex` and `claude-kimi` SHALL no longer be shipped or reserved names.

- **GIVEN** an empty config root and no repo `gig.yaml`
- **WHEN** `gig preset ls --json` runs
- **THEN** the result lists `claude`, `claude-codex-kimi`, `codex`, `opencode-muse`, and `pi-gemini` in sorted order, all with `source: "shipped"`, and only `claude` has `builtin: true`

- **GIVEN** `--preset claude-codex-kimi`
- **WHEN** `gig who --all --preset claude-codex-kimi --json` runs
- **THEN** `session` resolves `claude` (`opus`/`high`), `orchestrator` resolves `claude` (`sonnet`/`medium`), `worker` resolves `codex` (`gpt-6-astra`/`high`), `review` resolves `codex` (`gpt-5.6-sol`/`xhigh`), and `fast` resolves `kimi` (empty model and effort)

- **GIVEN** `--preset pi-gemini`
- **WHEN** `gig who --all --preset pi-gemini --json` runs
- **THEN** all five roles resolve `cli: "pi"`, with `session` (`gemini-4-argon`/`high`), `orchestrator` (`gemini-4-argon`/`medium`), `worker` (`gemini-4-argon`/`high`), `review` (`gemini-4-argon`/`xhigh`), and `fast` (`gemini-4-hydrogen`/`low`)

- **GIVEN** `--preset opencode-muse`
- **WHEN** `gig who --all --preset opencode-muse --json` runs
- **THEN** all five roles resolve `cli: "opencode"` with empty effort, `muse-spark-1.3` on `session`, `orchestrator`, `worker`, and `review`, and `muse-glimmer-30b` on `fast`

### Resolution: Agent CLI Definitions (`opencode`)

#### R2: `opencode` Start Command Model Placeholder
The shipped `src/internal/clis/shipped/opencode.yaml` definition SHALL set `start: [opencode, --auto, -m, "{model}"]` and `run: [opencode, run, --auto, -m, "{model}"]`.

- **GIVEN** the shipped `opencode` CLI definition and no model set (e.g., `gig who --cli opencode --json`)
- **WHEN** placeholders are substituted and empty placeholders dropped
- **THEN** `command.start` is `["opencode", "--auto"]` and `command.run` is `["opencode", "run", "--auto"]`

- **GIVEN** `--preset opencode-muse` (or `--cli opencode --model muse-spark-1.3`)
- **WHEN** `gig who worker --preset opencode-muse --json` runs
- **THEN** `command.start` is `["opencode", "--auto", "-m", "muse-spark-1.3"]` and `command.run` is `["opencode", "run", "--auto", "-m", "muse-spark-1.3"]`

### CLI: Help, Skill Bundle, and Documentation

#### R3: Help Text, Skill Bundle, and Documentation Consistency
CLI command help and examples (`src/cmd/gig/preset.go`, `src/cmd/gig/who.go`, `src/cmd/gig/start.go`, `src/cmd/gig/run.go`), the canonical skill bundle (`docs/site/skill.md` and synced `src/cmd/gig/skill.md`), `README.md`, and `fab/project/context.md` SHALL name the five shipped presets (`claude`, `codex`, `claude-codex-kimi`, `opencode-muse`, `pi-gemini`) and update examples that referenced `claude-codex`.

- **GIVEN** the built `gig` binary
- **WHEN** `gig preset --help` and `just test` run
- **THEN** `gig preset --help` names the five shipped presets and `src/cmd/gig/skill.md` matches `docs/site/skill.md`

### Deprecated Requirements

#### `claude-codex` and `claude-kimi` Shipped Presets
**Reason**: Replaced by the combined `claude-codex-kimi` shipped preset (`session` and `orchestrator` on Claude Code, `worker` and `review` on Codex, `fast` on Kimi).
**Migration**: Use `claude-codex-kimi`, or define a user/repo preset extending `claude`.

## Tasks

### Phase 1: Tests First (TDD — Constitution IX)

- [x] T001 Update unit tests in `src/internal/presets/load_test.go`, `src/internal/presets/write_test.go`, `src/internal/resolve/resolve_test.go`, `src/internal/render/render_test.go`, and `src/internal/suggest/suggest_test.go` for the five shipped presets (`claude`, `claude-codex-kimi`, `codex`, `opencode-muse`, `pi-gemini`) <!-- R1 --> <!-- rework: gofmt write_test.go and add reserved-name assertions for claude-codex-kimi, opencode-muse, and pi-gemini -->
- [x] T002 Update binary command tests in `src/cmd/gig/preset_test.go`, `src/cmd/gig/preset_resolve_test.go`, `src/cmd/gig/preset_doc_test.go`, `src/cmd/gig/preset_field_test.go`, `src/cmd/gig/roster_test.go`, `src/cmd/gig/complete_test.go`, `src/cmd/gig/names_test.go`, `src/cmd/gig/hook_test.go`, `src/cmd/gig/launch_test.go`, `src/cmd/gig/resume_test.go`, `src/cmd/gig/role_test.go`, `src/cmd/gig/doctor_test.go`, and `src/cmd/gig/who_test.go` for the five shipped presets and `opencode` `start` with `-m {model}`, and commit the failing tests first per Constitution IX <!-- R1 --> <!-- rework: add reserved-name assertions for claude-codex-kimi, opencode-muse, and pi-gemini -->

### Phase 2: Core Implementation

- [x] T003 Update `src/internal/presets/shipped/` (remove `claude-codex.yaml` and `claude-kimi.yaml`; add `claude-codex-kimi.yaml`, `pi-gemini.yaml`, and `opencode-muse.yaml`) and update `src/internal/clis/shipped/opencode.yaml` to set `start: [opencode, --auto, -m, "{model}"]` <!-- R1 -->
- [x] T004 Update CLI help text and examples in `src/cmd/gig/preset.go`, `src/cmd/gig/who.go`, `src/cmd/gig/start.go`, `src/cmd/gig/run.go`, `docs/site/skill.md`, `src/cmd/gig/skill.md` (via `just sync-skill`), `README.md`, and `fab/project/context.md`, and verify `just test` passes <!-- R3 --> <!-- rework: reflow preset.go, README.md, and docs/site/skill.md lines -->

## Acceptance

### Functional Completeness

- [x] A-001 R1: `src/internal/presets/shipped/` contains `claude.yaml`, `claude-codex-kimi.yaml`, `codex.yaml`, `opencode-muse.yaml`, and `pi-gemini.yaml` with the exact descriptions, `extends`, and role mappings specified in R1
- [x] A-002 R2: `src/internal/clis/shipped/opencode.yaml` sets `start: [opencode, --auto, -m, "{model}"]` and `run: [opencode, run, --auto, -m, "{model}"]`
- [x] A-003 R3: `src/cmd/gig/preset.go`, `src/cmd/gig/who.go`, `src/cmd/gig/start.go`, `src/cmd/gig/run.go`, `docs/site/skill.md`, `src/cmd/gig/skill.md`, `README.md`, and `fab/project/context.md` reflect the five shipped presets and `just sync-skill` leaves no diff

### Behavioral Correctness

- [x] A-004 R1: `gig preset ls` and `gig who --all --preset <name>` resolve all five roles accurately for `claude-codex-kimi`, `pi-gemini`, and `opencode-muse`
- [x] A-005 R2: `gig who --cli opencode` drops `-m` when model is empty (`["opencode", "--auto"]`) and includes `-m <model>` on both `start` and `run` when a model is set (such as via `--preset opencode-muse`)

### Removal Verification

- [x] A-006 R1: `src/internal/presets/shipped/claude-codex.yaml` and `src/internal/presets/shipped/claude-kimi.yaml` are removed and no longer appear in `gig preset ls`

### Scenario Coverage

- [x] A-007 R1: Unit and binary tests cover `claude-codex-kimi`, `pi-gemini`, and `opencode-muse` preset listing, flattening, role resolution, and reserved-name protection, committed test-first per Constitution IX — reserved names asserted in `src/internal/presets/load_test.go` (user and repo sources), `src/cmd/gig/preset_resolve_test.go` `TestPresets_ShippedNamesAreReserved`, and `src/cmd/gig/preset_test.go` `TestPresetCp_DescriptionRefusals` (re-review)
- [x] A-008 R2: Binary tests verify `opencode` `start` and `run` commands both with and without a model

### Edge Cases & Error Handling

- [x] A-009 R1: Unknown-preset errors and near-miss suggestions list `claude, claude-codex-kimi, codex, opencode-muse, pi-gemini`

### Code Quality

- [x] A-010 Pattern consistency: New preset YAML files and test updates follow the exact style and conventions of surrounding files — `gofmt -l .` in `src/` is clean (re-review)
- [x] A-011 No unnecessary duplication: Existing test helpers and preset loaders are reused without duplication
- [x] A-012 Readability and maintainability: YAML definitions and test assertions are concise and clear

## Notes

- Check items as you review: `- [x]`
- All acceptance items must pass before `/fab-continue` (hydrate)
- If an item is not applicable, mark checked and prefix with **N/A**: `- [x] A-NNN **N/A**: {reason}`

## Deletion Candidates

- None — this change replaces `claude-codex.yaml` and `claude-kimi.yaml` as planned (see A-006) and makes no other existing code redundant

## Deferred Findings

- should-fix — `docs/memory/cli/pr-evidence.md:17` — memory says `menu.tape` selects the `claude-codex` preset tab; not listed in the intake's Affected Memory, so hydrate should include `cli/pr-evidence`
- scope — `src/internal/presets/shipped/opencode-muse.yaml`, `src/internal/presets/shipped/pi-gemini.yaml` — both presets use bare model IDs while the `opencode` and `pi` definitions say `-m`/`--model` take `provider/model` (kimi's discovered list names `openrouter/meta/muse-spark-1.3`); confirm the CLIs accept bare IDs or switch to provider-qualified IDs

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Ship five presets (`claude`, `claude-codex-kimi`, `codex`, `opencode-muse`, `pi-gemini`) and remove `claude-codex` and `claude-kimi` | Explicitly confirmed in intake and discussion | S:95 R:90 A:95 D:95 |
| 2 | Certain | Add `-m, "{model}"` to `opencode.yaml` `start` while keeping provenance comments intact | Explicitly confirmed in intake and verified against `opencode --help` | S:95 R:90 A:95 D:95 |

2 assumptions (2 certain, 0 confident, 0 tentative).
