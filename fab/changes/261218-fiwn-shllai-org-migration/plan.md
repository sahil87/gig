# Plan: Migrate gig references and install URL to shllai

**Change**: 261218-fiwn-shllai-org-migration
**Intake**: `intake.md`

## Requirements

### CLI: Distribution & `gig update`

#### R1: `gig update` uses `https://shll.ai/install` and preserves legacy Homebrew fallback
`src/internal/update/update.go` SHALL set `installURL = "https://shll.ai/install"` so both manual-update guidance (`installOther`) and missing-`shll` diagnostics (`installShll` without `shll` on `PATH`) direct users to `https://shll.ai/install`. `brewFormula` MUST remain `"sahil87/tap/gig"` so standalone `/Cellar/` Homebrew fallback installs continue to function when `shll` is absent. Unit tests (`src/internal/update/update_test.go`) and binary tests (`src/cmd/gig/update_test.go`) SHALL verify the updated URL and MUST be written and committed test-first per Constitution IX.

- **GIVEN** a dev or hand-placed `gig` binary (`installOther`)
- **WHEN** `gig update` runs
- **THEN** stdout contains `https://shll.ai/install` (and not `https://hexokit.com/install`)
- **AND** exit status is `0` with empty stderr

- **GIVEN** a `shll`-managed `gig` binary (`installShll`) with no `shll` on `PATH`
- **WHEN** `gig update` runs
- **THEN** stderr prints one line containing `shll` and `https://shll.ai/install`
- **AND** exit status is `1` with empty stdout

- **GIVEN** a `/Cellar/` Homebrew-managed `gig` binary with `brew` on `PATH` and no `shll` on `PATH`
- **WHEN** `gig update` runs
- **THEN** the standalone Homebrew fallback still targets `sahil87/tap/gig`

### Docs: Published README & Install Guide

#### R2: `README.md` and `docs/site/install.md` point to `shllai/*` and `https://shll.ai/install`
`README.md` SHALL update its GitHub Actions CI badge (`shllai/gig`), `fab/plans/` link (`shllai/gig`), related repo links (`shllai/fab-kit`, `shllai/hexokit`), telemetry contract link (`shllai/shll-cli/blob/main/src/telemetry/contract-v1.md`), and install snippet (`curl -fsSL https://shll.ai/install | sh -s -- gig`), while keeping the `shll standards readme-extraction` top chrome and `hexokit.com` website/command-reference/telemetry links intact. `docs/site/install.md` SHALL update its toolkit installer command to `curl -fsSL https://shll.ai/install | sh` and its source clone URL to `git clone https://github.com/shllai/gig`.

- **GIVEN** `README.md` and `docs/site/install.md`
- **WHEN** inspected for `sahil87/` and `hexokit.com/install` references
- **THEN** zero `github.com/sahil87/` links and zero `hexokit.com/install` URLs remain in either file
- **AND** all repo links resolve to `https://github.com/shllai/{gig,fab-kit,hexokit,shll-cli}` and all install commands use `https://shll.ai/install`

### Project: Constitution & Context References

#### R3: `fab/project/` references point to `shllai/*` without altering Go module rules
`fab/project/constitution.md` (§ Additional Constraints → Toolkit Standards) SHALL update the canonical standards repository reference from `sahil87/shll` to `shllai/shll-cli`, with a patch Governance bump (`1.9.0` → `1.9.1`, `Last Amended: 2026-12-18`) and amendment comment, and MUST NOT alter the `github.com/sahil87/gig` module path stability rule or `github.com/sahil87/shll/src/telemetry` import path. `fab/project/context.md` (§ Related repos) SHALL update `sahil87/fab-kit`, `sahil87/hexokit`, and `sahil87/shll` to `shllai/fab-kit`, `shllai/hexokit`, and `shllai/shll-cli`, and MUST NOT alter the `github.com/sahil87/gig` module path entry.

- **GIVEN** `fab/project/constitution.md` and `fab/project/context.md`
- **WHEN** inspected for toolkit repository references vs. Go module paths
- **THEN** toolkit repo pointers name `shllai/shll-cli`, `shllai/fab-kit`, and `shllai/hexokit`
- **AND** Go module path references (`github.com/sahil87/gig`, `github.com/sahil87/shll/src/telemetry`) remain unchanged

### Non-Goals

- Go module path migration (`src/go.mod`, `src/go.sum`, Go imports `github.com/sahil87/gig/...` and `github.com/sahil87/shll/src/telemetry`) — explicitly deferred to a coordinated cross-repo phase; renaming `gig`'s module path requires a MAJOR constitution bump.
- Renaming `brewFormula = "sahil87/tap/gig"` — `sahil87/homebrew-tap` is deprecated/frozen under `sahil87` and does not exist under `shllai`.
- Updating `src/internal/toolkit/helpdump.go:12` (`sahil87/shll.ai`) — historical spec comment outside the G1 Brief.

## Tasks

### Phase 1: Tests First

- [x] T001 Update `src/internal/update/update_test.go` (lines 149, 267) and `src/cmd/gig/update_test.go` (lines 40, 153) to assert `https://shll.ai/install`, run the update tests to confirm they fail against the current code, and commit the failing test update first per Constitution IX <!-- R1 -->

### Phase 2: Core Implementation

- [x] T002 Update `installURL` in `src/internal/update/update.go` (line 26) from `"https://hexokit.com/install"` to `"https://shll.ai/install"` while keeping `brewFormula = "sahil87/tap/gig"` intact, then run `just test` to confirm all tests pass <!-- R1 -->

### Phase 3: Documentation & Project References

- [x] T003 [P] Update `README.md` (lines 5, 21, 26, 27, 142, 234) and `docs/site/install.md` (lines 10, 38) to use `shllai/{gig,fab-kit,hexokit,shll-cli}` and `https://shll.ai/install` while preserving `readme-extraction` conformance <!-- R2 -->
- [x] T004 [P] Update `fab/project/constitution.md` (line 50 + Governance patch bump `1.9.1`) and `fab/project/context.md` (lines 92–94) to reference `shllai/{shll-cli,fab-kit,hexokit}` without altering Go module path rules or telemetry imports <!-- R3 -->

## Execution Order

- T001 MUST complete and be committed before T002 edits `src/internal/update/update.go` (Constitution IX — Tests First).
- T003 and T004 are independent and may run in parallel after T002.

## Acceptance

### Functional Completeness

- [ ] A-001 R1: `src/internal/update/update.go` sets `installURL = "https://shll.ai/install"` and retains `brewFormula = "sahil87/tap/gig"`
- [ ] A-002 R2: `README.md` and `docs/site/install.md` reference `shllai/{gig,fab-kit,hexokit,shll-cli}` and `https://shll.ai/install` with no stale `github.com/sahil87/` or `hexokit.com/install` URLs
- [ ] A-003 R3: `fab/project/constitution.md` and `fab/project/context.md` reference `shllai/shll-cli`, `shllai/fab-kit`, and `shllai/hexokit` while keeping `github.com/sahil87/gig` and `github.com/sahil87/shll/src/telemetry` untouched

### Behavioral Correctness

- [ ] A-004 R1: `gig update` prints `https://shll.ai/install` on both dev-install stdout and missing-`shll` stderr, and continues using `sahil87/tap/gig` in the standalone `/Cellar/` Homebrew fallback

### Scenario Coverage

- [ ] A-005 R1: Unit tests (`src/internal/update/update_test.go`) and binary tests (`src/cmd/gig/update_test.go`) pass under `just test`, and git history shows the failing test commit preceding the implementation commit per Constitution IX

### Edge Cases & Error Handling

- [ ] A-006 R1: `src/go.mod`, `src/go.sum`, and all Go import paths remain completely untouched (`git diff` touches zero `go.mod`/import lines)
- [ ] A-007 R2: `README.md` retains its `shll standards readme-extraction` top chrome (`# gig`, toolkit blockquote, CI badge) and `hexokit.com` site/command-reference/telemetry links

### Code Quality

- [ ] A-008 Pattern consistency: Changes follow existing naming, constant, test, and Governance amendment conventions across `src/`, `README.md`, `docs/site/`, and `fab/project/`
- [ ] A-009 No unnecessary duplication: Existing `installURL` constant and test helpers are updated in place without introducing duplicate literals or helpers

## Notes

- Check items as you review: `- [x]`
- All acceptance items must pass before `/fab-continue` (hydrate)
- If an item is not applicable, mark checked and prefix with **N/A**: `- [x] A-NNN **N/A**: {reason}`

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Commit the failing test updates (`T001`) before editing `src/internal/update/update.go` (`T002`) | Constitution IX ("Tests First") explicitly requires failing tests stating new behavior to be written and committed before the code that makes them pass | S:95 R:95 A:95 D:95 |
| 2 | Confident | Bump `fab/project/constitution.md` Governance patch version from `1.9.0` to `1.9.1` with an amendment comment for the `sahil87/shll` → `shllai/shll-cli` pointer edit | Matches prior patch-level clarifications in `constitution.md` (`1.4.1`, `1.7.1`) without changing any normative principle | S:65 R:95 A:75 D:65 |

2 assumptions (1 certain, 1 confident, 0 tentative).
