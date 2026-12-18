# Plan: Allow Boolean Toggle Literals in CLI `env` and Enable OSC 52 for `pi`

**Change**: 261218-c91v-pi-osc52-clipboard-env
**Intake**: `intake.md`

## Requirements

### Resolution: Agent CLI Definitions (`env` toggle literals and `pi`)

#### R1: CLI definition `env` validation allows boolean toggle literals alongside `$NAME` references
Each entry value in a CLI definition's `env` map SHALL match either a `$NAME` reference (`^\$[A-Za-z_][A-Za-z0-9_]*$`, exported via `clis.IsEnvRef`) or one of the four lowercase boolean toggle literals `"0"`, `"1"`, `"true"`, `"false"` (exported via `clis.IsEnvToggle`). Any other value SHALL fail validation with an error naming the key and never echoing the rejected value (Constitution VII).

- **GIVEN** a CLI definition file with `env: { FLAG_A: "1", FLAG_B: "0", FLAG_C: "true", FLAG_D: "false", KEY: "$SRC" }`
- **WHEN** the definition is loaded and validated
- **THEN** validation succeeds and `Definition.Env` preserves every entry verbatim
- **GIVEN** a CLI definition file with `env: { API_KEY: "sk-secret-literal" }` or `env: { FLAG: "True" }` or `env: { EMPTY: "" }`
- **WHEN** the definition is loaded and validated
- **THEN** the file is skipped with a warning naming the key and never containing the rejected value

#### R2: Launch environment expansion applies toggle literals directly
`launch.Env` SHALL set `NAME=<toggle>` in the child environment for every boolean toggle entry in `refs` without looking up a variable in `base`, replacing any existing `NAME` in `base` (uniform with `$NAME` reference entries). `$NAME` reference entries SHALL retain existing behavior: resolve against `base` and fail with `CLI "<cli>" needs $<OTHER> (for <NAME>), which is not set` when unset or empty.

- **GIVEN** a base environment without `PI_CLIPBOARD_OSC52` and `refs = {"PI_CLIPBOARD_OSC52": "1", "AGENT_KEY": "$SOURCE_KEY"}` with `SOURCE_KEY=s3cret`
- **WHEN** `launch.Env` runs
- **THEN** the returned environment includes `PI_CLIPBOARD_OSC52=1` and `AGENT_KEY=s3cret`
- **GIVEN** a base environment containing `PI_CLIPBOARD_OSC52=0` and `refs = {"PI_CLIPBOARD_OSC52": "1"}`
- **WHEN** `launch.Env` runs
- **THEN** `PI_CLIPBOARD_OSC52=0` is replaced by a single `PI_CLIPBOARD_OSC52=1` entry

#### R3: `gig doctor` `env:<cli>` checks inspect only `$NAME` references
`doctor` SHALL evaluate only `$NAME` reference entries (`clis.IsEnvRef`) in a CLI definition's `env` map. A definition whose `env` map contains only boolean toggle literals SHALL NOT emit an `env:<cli>` check row. A definition containing both `$NAME` references and toggle literals SHALL emit an `env:<cli>` row checking and naming only the `$NAME` references.

- **GIVEN** `pi` with `env: { PI_CLIPBOARD_OSC52: "1" }` and no `$NAME` references
- **WHEN** `gig doctor` runs
- **THEN** no `env:pi` check row is emitted
- **GIVEN** a CLI definition with `env: { FLAG: "1", API_KEY: "$MY_API_KEY" }`
- **WHEN** `gig doctor` runs
- **THEN** `env:<cli>` checks only `$MY_API_KEY` and never mentions `"1"` or `FLAG`

#### R4: Shipped `pi` definition enables OSC 52 clipboard output
`src/internal/clis/shipped/pi.yaml` SHALL declare `env: { PI_CLIPBOARD_OSC52: "1" }`. `gig clis show pi`, `gig who ... --cli pi --json`, `gig switch ... --cli pi --prepare --json`, `gig start ... --cli pi`, and `gig run ... --cli pi` SHALL carry/apply `PI_CLIPBOARD_OSC52=1`.

- **GIVEN** the shipped `pi` CLI definition
- **WHEN** `gig who fast --cli pi --json` or `gig clis show pi --json` runs
- **THEN** `result.env` equals `{"PI_CLIPBOARD_OSC52": "1"}`
- **WHEN** `gig start` or `gig run` launches `pi`
- **THEN** the child `pi` process receives `PI_CLIPBOARD_OSC52=1` in its environment

#### R5: Skill bundle reflects `env` toggle literals
`docs/site/skill.md` and the synced embedded `src/cmd/gig/skill.md` SHALL document that `env` accepts `$NAME` references or boolean toggle literals (`"0"`, `"1"`, `"true"`, `"false"`), never arbitrary values.

- **GIVEN** the updated `docs/site/skill.md`
- **WHEN** `just sync-skill` and `just test` run
- **THEN** `docs/site/skill.md` and `src/cmd/gig/skill.md` are identical and the skill-sync test passes

### Design Decisions

#### Closed 4-value boolean toggle allowlist in `env`
**Decision**: Extend `env` validation in `src/internal/clis/raw.go` to accept `"0"`, `"1"`, `"true"`, and `"false"` alongside `$NAME` references, instead of adding a new YAML field or relaxing arbitrary literals.
**Why**: Preserves Constitution VII (a 1-bit toggle can never carry a secret), keeps `env` as one `map[string]string` across all JSON envelopes and downstream consumers (`hexokit`'s `switchLauncher` already emits `env K=V`), and keeps `gig` neutral about callers (Constitution IV).
**Rejected**: Arbitrary literal strings in `env` (violates Constitution VII); a separate YAML key such as `env_flags` (adds schema surface across `who`, `clis show`, and `switch --prepare` for a single toggle); gating `PI_CLIPBOARD_OSC52` on `$TMUX` inside `gig` (violates Constitution IV).
*Introduced by*: 261218-c91v-pi-osc52-clipboard-env

## Tasks

### Phase 1: Failing Tests First (Constitution IX)

- [x] T001 Write failing unit tests for `env` toggle literal validation in `src/internal/clis/load_test.go`, toggle literal expansion in `src/internal/launch/launch_test.go`, and doctor skipping toggle literals in `src/internal/doctor/report_test.go` <!-- R1 -->
- [x] T002 Write failing binary integration tests in `src/cmd/gig/pi_test.go`, `src/cmd/gig/clis_test.go`, `src/cmd/gig/launch_test.go`, and `src/cmd/gig/doctor_test.go` covering `pi`'s `PI_CLIPBOARD_OSC52=1`, toggle literals in `gig start`/`gig run`, and `gig doctor` omitting `env:pi`, then commit the failing tests before implementation <!-- R4 -->

### Phase 2: Core Implementation

- [x] T003 Export `IsEnvRef` and `IsEnvToggle` in `src/internal/clis/raw.go`, update `raw.validate()` to accept `IsEnvRef(val) || IsEnvToggle(val)` without echoing rejected values, and update `Definition.Env` comment in `src/internal/clis/definition.go` <!-- R1 -->
- [x] T004 Update `launch.Env` in `src/internal/launch/launch.go` to pass toggle literals straight through (replacing any existing entry) while preserving `$NAME` lookup and error behavior <!-- R2 -->
- [x] T005 Update `src/internal/doctor/report.go` (`Check` and `envCheck`) to inspect only `clis.IsEnvRef` entries and omit `env:<cli>` when a CLI has no `$NAME` references <!-- R3 -->
- [x] T006 Add `env: { PI_CLIPBOARD_OSC52: "1" }` to `src/internal/clis/shipped/pi.yaml` <!-- R4 -->

### Phase 3: Skill Sync & Verification

- [x] T007 Update `docs/site/skill.md`, run `just sync-skill` to update `src/cmd/gig/skill.md`, and run `just test` and `just build` <!-- R5 -->

## Acceptance

### Functional Completeness

- [x] A-001 R1: `clis.IsEnvRef` and `clis.IsEnvToggle` are exported and `raw.validate()` accepts `$NAME` references and `"0"`/`"1"`/`"true"`/`"false"` while rejecting arbitrary literals without echoing them
- [x] A-002 R2: `launch.Env` sets toggle literal values in the child environment (replacing existing entries) and preserves `$NAME` expansion and unset-var errors
- [x] A-003 R3: `gig doctor` checks only `$NAME` references in `env:<cli>` and emits no `env:pi` row for `pi`
- [x] A-004 R4: `src/internal/clis/shipped/pi.yaml` sets `env: { PI_CLIPBOARD_OSC52: "1" }` and `gig who`, `gig clis show pi`, `gig start`, and `gig run` expose/apply it
- [x] A-005 R5: `docs/site/skill.md` and `src/cmd/gig/skill.md` match after `just sync-skill`

### Behavioral Correctness

- [x] A-006 R1: Secret-like literal values (e.g. `sk-secret-literal`), empty strings, `${VAR}` brace forms, and mixed-case `"True"` remain rejected with no rejected value echoed to stdout or stderr
- [x] A-007 R3: A CLI definition mixing a toggle literal and an unset `$NAME` reference still fails/warns in `gig doctor` naming only the `$NAME` reference

### Scenario Coverage

- [x] A-008 R4: Failing tests were committed before implementation (Constitution IX), and `just test` passes end-to-end across all packages and binary tests

### Code Quality

- [x] A-009 Pattern consistency: New helpers (`IsEnvRef`, `IsEnvToggle`) and tests follow existing `src/internal/` and `src/cmd/gig/` idioms
- [x] A-010 No unnecessary duplication: `raw.go`, `launch.go`, and `report.go` share `clis.IsEnvRef` instead of duplicating `$`-prefix or regex checks

### Security

- [x] A-011 R1: No secret literal can pass `env` validation and rejected values are never printed in warnings or errors (Constitution VII)

## Notes

- Check items as you review: `- [x]`
- All acceptance items must pass before `/fab-continue` (hydrate)

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Allow only lowercase `"0"`, `"1"`, `"true"`, `"false"` as literal `env` values alongside `$NAME` references | Closed 4-value set preserves Constitution VII while supporting boolean toggles in `env` | S:95 R:95 A:95 D:95 |
| 2 | Certain | Set `PI_CLIPBOARD_OSC52: "1"` unconditionally in `src/internal/clis/shipped/pi.yaml` | Neutral about callers (Constitution IV); safe locally since `pi` still writes native clipboard first | S:95 R:95 A:95 D:95 |
| 3 | Confident | Toggle literals in `launch.Env` override an existing `NAME` in `base`, matching `$OTHER` entries | Uniform semantics across `launch.Env` and `switchLauncher`; user overrides work via `~/.config/gig/clis/pi.yaml` | S:85 R:90 A:85 D:85 |
| 4 | Certain | `gig doctor` filters `env:<cli>` checks to `clis.IsEnvRef` entries and omits the row when none exist | Only `$NAME` references can be unset in the caller's environment | S:95 R:95 A:95 D:95 |

4 assumptions (3 certain, 1 confident, 0 tentative).
