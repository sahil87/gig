# Plan: Qualify Model IDs with `provider/model` in `pi-gemini` and `opencode-muse` Presets

**Change**: 261211-r5rm-qualify-preset-provider-models
**Intake**: `intake.md`

## Requirements

### Resolution: Shipped Presets

#### R1: Provider-Qualified Model IDs in `pi-gemini` and `opencode-muse`
`src/internal/presets/shipped/pi-gemini.yaml` and `src/internal/presets/shipped/opencode-muse.yaml` SHALL use provider-qualified model IDs matching `pi` (`--model provider/id`) and `opencode` (`-m provider/model`):

- `pi-gemini`:
  - `session`: `{ cli: pi, model: google-vertex/gemini-4-argon, effort: high }`
  - `orchestrator`: `{ cli: pi, model: google-vertex/gemini-4-argon, effort: medium }`
  - `worker`: `{ cli: pi, model: google-vertex/gemini-4-argon, effort: high }`
  - `review`: `{ cli: pi, model: google-vertex/gemini-4-argon, effort: xhigh }`
  - `fast`: `{ cli: pi, model: google-vertex/gemini-4-hydrogen, effort: low }`
- `opencode-muse`:
  - `session`: `{ cli: opencode, model: openrouter/meta/muse-spark-1.3 }`
  - `orchestrator`: `{ cli: opencode, model: openrouter/meta/muse-spark-1.3 }`
  - `worker`: `{ cli: opencode, model: openrouter/meta/muse-spark-1.3 }`
  - `review`: `{ cli: opencode, model: openrouter/meta/muse-spark-1.3 }`
  - `fast`: `{ cli: opencode, model: openrouter/meta/muse-glimmer-30b }`

- **GIVEN** `--preset pi-gemini`
- **WHEN** `gig who --all --preset pi-gemini --json` runs
- **THEN** `session`, `orchestrator`, `worker`, and `review` resolve `model: "google-vertex/gemini-4-argon"` (`high`, `medium`, `high`, `xhigh`) and `fast` resolves `model: "google-vertex/gemini-4-hydrogen"` (`low`)

- **GIVEN** `--preset opencode-muse`
- **WHEN** `gig who --all --preset opencode-muse --json` runs
- **THEN** `session`, `orchestrator`, `worker`, and `review` resolve `model: "openrouter/meta/muse-spark-1.3"` and `fast` resolves `model: "openrouter/meta/muse-glimmer-30b"`

## Tasks

### Phase 1: Tests First (TDD — Constitution IX)

- [x] T001 Update unit and binary tests in `src/internal/presets/load_test.go` and `src/cmd/gig/preset_resolve_test.go` to assert provider-qualified model IDs (`google-vertex/gemini-4-argon`, `google-vertex/gemini-4-hydrogen`, `openrouter/meta/muse-spark-1.3`, `openrouter/meta/muse-glimmer-30b`), and commit the failing tests first per Constitution IX <!-- R1 -->

### Phase 2: Core Implementation

- [x] T002 Update `src/internal/presets/shipped/pi-gemini.yaml` and `src/internal/presets/shipped/opencode-muse.yaml` with provider-qualified model IDs and verify `just test` passes <!-- R1 -->

## Acceptance

### Functional Completeness

- [x] A-001 R1: `src/internal/presets/shipped/pi-gemini.yaml` uses `google-vertex/gemini-4-argon` (`session`, `orchestrator`, `worker`, `review`) and `google-vertex/gemini-4-hydrogen` (`fast`) — verified in `pi-gemini.yaml:3-7`; efforts unchanged
- [x] A-002 R1: `src/internal/presets/shipped/opencode-muse.yaml` uses `openrouter/meta/muse-spark-1.3` (`session`, `orchestrator`, `worker`, `review`) and `openrouter/meta/muse-glimmer-30b` (`fast`) — verified in `opencode-muse.yaml:3-7`

### Behavioral Correctness

- [x] A-003 R1: `gig who --all --preset pi-gemini` and `gig who --all --preset opencode-muse` resolve the provider-qualified model IDs and substitute them into `command.start` and `command.run` — checked against the built binary (temp HOME): e.g. `start: [pi, --model, google-vertex/gemini-4-argon, --thinking, high]`, `run: [opencode, run, --auto, -m, openrouter/meta/muse-glimmer-30b]`

### Scenario Coverage

- [x] A-004 R1: Unit and binary tests in `src/internal/presets/load_test.go` and `src/cmd/gig/preset_resolve_test.go` assert the provider-qualified model IDs and are committed before the implementation commit (Constitution IX) — test commit `b798482` precedes fix `b54939f`; at `b798482` both `TestLoad_ShippedPresets` and `TestPresets_ShippedTable` fail, and they pass at HEAD

### Code Quality

- [x] A-005 Pattern consistency: Preset YAML files and tests follow surrounding conventions and `gofmt` is clean — `gofmt -l` reports nothing
- [x] A-006 No unnecessary duplication: Existing test tables are updated in place without duplication

## Notes

- Check items as you review: `- [x]`
- All acceptance items must pass before `/fab-continue` (hydrate)
- If an item is not applicable, mark checked and prefix with **N/A**: `- [x] A-NNN **N/A**: {reason}`

## Deletion Candidates

- None — this change edits shipped preset values in place without making existing code redundant

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Qualify `pi-gemini` models with `google-vertex/` and `opencode-muse` models with `openrouter/meta/` | Confirmed in intake and verified against `pi --list-models` and `opencode models` | S:95 R:95 A:95 D:95 |

1 assumptions (1 certain, 0 confident, 0 tentative).
