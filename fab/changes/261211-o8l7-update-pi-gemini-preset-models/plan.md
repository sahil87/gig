# Plan: Update `pi-gemini` Preset Models (`hydrogen` Workhorse, `argon` Session/Review at `high`, `3.8-flash` Fast) and Ship `antigravity` Preset

**Change**: 261211-o8l7-update-pi-gemini-preset-models
**Intake**: `intake.md`

## Requirements

### Resolution: Shipped Presets

#### R1: `pi-gemini` Role Model and Effort Assignments
`src/internal/presets/shipped/pi-gemini.yaml` SHALL assign:
- `session`: `{ cli: pi, model: google-vertex/gemini-4-argon, effort: high }`
- `orchestrator`: `{ cli: pi, model: google-vertex/gemini-4-hydrogen, effort: medium }`
- `worker`: `{ cli: pi, model: google-vertex/gemini-4-hydrogen, effort: high }`
- `review`: `{ cli: pi, model: google-vertex/gemini-4-argon, effort: high }`
- `fast`: `{ cli: pi, model: google-vertex/gemini-3.8-flash, effort: low }`

- **GIVEN** `--preset pi-gemini`
- **WHEN** `gig who --all --preset pi-gemini --json` runs
- **THEN** `session` resolves `google-vertex/gemini-4-argon` (`high`), `orchestrator` resolves `google-vertex/gemini-4-hydrogen` (`medium`), `worker` resolves `google-vertex/gemini-4-hydrogen` (`high`), `review` resolves `google-vertex/gemini-4-argon` (`high`), and `fast` resolves `google-vertex/gemini-3.8-flash` (`low`)

#### R2: `antigravity` Shipped Preset
`gig` SHALL ship `src/internal/presets/shipped/antigravity.yaml` with `description: Antigravity (agy) with Gemini models` and:
- `session`: `{ cli: agy, model: gemini-4-argon, effort: high }`
- `orchestrator`: `{ cli: agy, model: gemini-4-hydrogen, effort: medium }`
- `worker`: `{ cli: agy, model: gemini-4-hydrogen, effort: high }`
- `review`: `{ cli: agy, model: gemini-4-argon, effort: high }`
- `fast`: `{ cli: agy, model: gemini-3.8-flash, effort: low }`

The six shipped (and reserved) preset names in sorted order SHALL be `antigravity`, `claude`, `claude-codex-kimi`, `codex`, `opencode-muse`, `pi-gemini`.

- **GIVEN** `--preset antigravity`
- **WHEN** `gig who --all --preset antigravity --json` runs
- **THEN** all five roles resolve `cli: "agy"`, with `session` (`gemini-4-argon`/`high`), `orchestrator` (`gemini-4-hydrogen`/`medium`), `worker` (`gemini-4-hydrogen`/`high`), `review` (`gemini-4-argon`/`high`), and `fast` (`gemini-3.8-flash`/`low`)

- **GIVEN** a user file or repo `gig.yaml` defining a preset named `antigravity`
- **WHEN** presets are loaded
- **THEN** the user or repo definition is ignored with `preset "antigravity" in <path> ignored: shipped presets cannot be redefined`

### CLI: Help, Skill Bundle, and Documentation

#### R3: Help Text, Skill Bundle, and Documentation List Six Shipped Presets
`src/cmd/gig/preset.go`, `docs/site/skill.md`, `src/cmd/gig/skill.md` (via `just sync-skill`), `README.md`, and `fab/project/context.md` SHALL list `antigravity` among the six shipped presets.

- **GIVEN** the built `gig` binary
- **WHEN** `gig preset --help` and `just test` run
- **THEN** `gig preset --help` names `antigravity` and `src/cmd/gig/skill.md` matches `docs/site/skill.md` within the 150-line budget

## Tasks

### Phase 1: Tests First (TDD — Constitution IX)

- [x] T001 Update unit and binary tests in `src/internal/presets/load_test.go`, `src/internal/resolve/resolve_test.go`, `src/cmd/gig/preset_test.go`, `src/cmd/gig/preset_resolve_test.go`, `src/cmd/gig/preset_field_test.go`, `src/cmd/gig/complete_test.go`, `src/cmd/gig/names_test.go`, `src/cmd/gig/roster_test.go`, and `src/cmd/gig/menu_test.go` for `pi-gemini` (`review` effort `high`, `hydrogen` workhorse, `3.8-flash` fast) and the new `antigravity` shipped preset, and commit the failing tests first per Constitution IX <!-- R1 -->

### Phase 2: Core Implementation

- [x] T002 Update `src/internal/presets/shipped/pi-gemini.yaml`, create `src/internal/presets/shipped/antigravity.yaml`, update `src/cmd/gig/preset.go`, `docs/site/skill.md`, `src/cmd/gig/skill.md` (via `just sync-skill`), `README.md`, and `fab/project/context.md`, and verify `just test` passes <!-- R2 -->

## Acceptance

### Functional Completeness

- [x] A-001 R1: `src/internal/presets/shipped/pi-gemini.yaml` sets `session` (`google-vertex/gemini-4-argon` / `high`), `orchestrator` (`google-vertex/gemini-4-hydrogen` / `medium`), `worker` (`google-vertex/gemini-4-hydrogen` / `high`), `review` (`google-vertex/gemini-4-argon` / `high`), and `fast` (`google-vertex/gemini-3.8-flash` / `low`) — verified: `pi-gemini.yaml` matches R1 line for line, `review` now `high`
- [x] A-002 R2: `src/internal/presets/shipped/antigravity.yaml` sets `description: Antigravity (agy) with Gemini models` and assigns `agy` with `gemini-4-argon` (`high`) for `session`/`review`, `gemini-4-hydrogen` (`medium`/`high`) for `orchestrator`/`worker`, and `gemini-3.8-flash` (`low`) for `fast` — verified: new `antigravity.yaml` matches R2, including the description
- [x] A-003 R3: `src/cmd/gig/preset.go`, `docs/site/skill.md`, `src/cmd/gig/skill.md`, `README.md`, and `fab/project/context.md` list the six shipped presets and `just sync-skill` leaves no diff — verified: `preset.go` help, both `skill.md` copies (identical, 150 lines), `README.md` and `context.md` list six presets with `antigravity`

### Behavioral Correctness

- [x] A-004 R1: `gig who --all --preset pi-gemini` resolves each role to the specified `google-vertex/*` model and effort — verified: the built binary prints argon/high, hydrogen/medium, hydrogen/high, argon/high, 3.8-flash/low for `--preset pi-gemini`
- [x] A-005 R2: `gig who --all --preset antigravity` resolves each role to `agy` with the specified Gemini family model and effort, and `antigravity` is reserved in user and repo sources — verified: the built binary resolves all five roles to `agy` with the R2 models and efforts; `TestPresets_ShippedNamesAreReserved` and `TestLoad_PrecedenceReservedNamesAndWarnings` cover the reserved name

### Scenario Coverage

- [x] A-006 R2: Unit and binary tests cover `antigravity` and updated `pi-gemini` listing, resolution, and reserved-name protection, committed before the implementation commit (Constitution IX) — verified: tests in 88310a8, implementation in e25ff03; `go test ./...` passes

### Code Quality

- [x] A-007 Pattern consistency: YAML and test files match surrounding style and `gofmt` is clean — verified: `gofmt -l` and `go vet ./...` are clean; YAML keeps the one-line flow-map style
- [x] A-008 No unnecessary duplication: Existing test tables are updated in place without duplication — verified: existing tables and name lists are extended in place; the reserved-name test's user-file CLI moved from `agy` to `claude` so it still tells the shipped preset apart

## Notes

- Check items as you review: `- [x]`
- All acceptance items must pass before `/fab-continue` (hydrate)
- If an item is not applicable, mark checked and prefix with **N/A**: `- [x] A-NNN **N/A**: {reason}`

## Deletion Candidates

- None — this change adds new functionality without making existing code redundant

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Set `review` effort to `high` on `gemini-4-argon` in both `pi-gemini` and `antigravity` | Confirmed with user and verified in `pi` `thinkingLevelMap` (`xhigh: null`) and `agy models` | S:95 R:95 A:95 D:95 |
| 2 | Certain | Add `antigravity` shipped preset using `cli: agy` and bare family IDs | Explicitly requested by user | S:95 R:95 A:95 D:95 |

2 assumptions (2 certain, 0 confident, 0 tentative).
