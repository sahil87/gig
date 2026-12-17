# Plan: Retire Homebrew Tap CI and Formula Helpers

**Change**: 261217-ys8m-retire-homebrew-tap-ci
**Intake**: `intake.md`

## Requirements

### CLI: Distribution & Release CI

#### R1: Release workflow omits Homebrew tap push while keeping GitHub Releases and checksums
`.github/workflows/release.yml` SHALL cross-compile the four platform tarballs (`darwin/arm64`, `darwin/amd64`, `linux/arm64`, `linux/amd64`), generate `dist/checksums.txt` via `(cd dist && LC_ALL=C sha256sum gig-*.tar.gz > checksums.txt)` before `Create GitHub Release`, and upload `dist/*.tar.gz` and `dist/checksums.txt` via `softprops/action-gh-release`. It MUST NOT contain an `Update Homebrew tap` step, MUST NOT reference `HOMEBREW_TAP_TOKEN`, and MUST NOT invoke `scripts/render-formula.sh`. `src/cmd/gig/release_workflow_test.go` SHALL enforce these invariants (developed test-first per Constitution IX).

- **GIVEN** `.github/workflows/release.yml` in the repository
- **WHEN** `go test ./cmd/gig -run TestReleaseWorkflow` runs
- **THEN** the test verifies `Generate checksums` runs before `Create GitHub Release`, both `dist/*.tar.gz` and `dist/checksums.txt` are listed in release files, and neither `Update Homebrew tap`, `HOMEBREW_TAP_TOKEN`, nor `render-formula.sh` appears in the workflow

#### R2: Homebrew formula template, render script, and formula tests are removed
`.github/formula-template.rb`, `scripts/render-formula.sh`, and `src/cmd/gig/formula_test.go` MUST NOT exist in the repository, and `cd src && go test ./...` SHALL pass without them.

- **GIVEN** the repository after T2 retirement
- **WHEN** `just test` (`cd src && go test ./...`) runs
- **THEN** `.github/formula-template.rb`, `scripts/render-formula.sh`, and `src/cmd/gig/formula_test.go` are absent and the entire Go test suite passes

#### R3: Release scripts, `justfile`, `README.md`, and `fab/project/context.md` reflect direct-release CI without tap pushes
`scripts/release.sh` (header comment and completion message), `justfile` (`release` comment), `README.md` (`## Install` prose), and `fab/project/context.md` (repo layout and `just release` command description) SHALL NOT claim that release CI updates the Homebrew tap or list deleted formula files. `README.md` MUST continue to conform to `shll standards readme-extraction` (H1 → canonical HexoKit blockquote → badges → prose; natural relative link to `docs/site/install.md`; absolute links outside `docs/site/`).

- **GIVEN** a maintainer reading `justfile`, `scripts/release.sh`, `fab/project/context.md`, or `README.md`
- **WHEN** they inspect the release workflow description or install prose
- **THEN** no release comment or message claims CI updates `sahil87/homebrew-tap`, `fab/project/context.md` does not list `render-formula.sh` or `formula-template.rb`, and `README.md` describes direct GitHub Releases installation via `shll` consistent with `docs/site/install.md`

### Non-Goals

- Modifying `src/internal/update/update.go`, `src/cmd/gig/update.go`, or their tests — runtime `/Cellar/` detection, `shll update gig` delegation, and standalone Homebrew fallback remain intact for legacy Homebrew installs without `shll`.
- Switching `https://hexokit.com/install` URLs to `https://shll.ai/install` in `gig` runtime strings or `docs/site/install.md` — `hexokit.com/install` remains a forwarding shim and URL switching is outside T2.
- Deleting the `HOMEBREW_TAP_TOKEN` secret from GitHub repository settings — post-Wave-2 maintainer housekeeping.

### Deprecated Requirements

#### Transition Homebrew formula rendering and tap push
**Reason**: `shll v0.3.10+` installs and upgrades directly from GitHub Releases (`checksums.txt`), and `sahil87/homebrew-tap` is frozen read-only at `shll 0.3.12` + `hexokit 3.44.0`. Pushing `Formula/gig.rb` on every release adds CI fragility and secret overhead for zero value.
**Migration**: Direct GitHub Releases distribution via `shll` (`dist/*.tar.gz` + `dist/checksums.txt`).

## Tasks

### Phase 1: Core Implementation

- [x] T001 Update `src/cmd/gig/release_workflow_test.go` test-first (Constitution IX) to assert `.github/workflows/release.yml` contains no `Update Homebrew tap` step and no references to `HOMEBREW_TAP_TOKEN` or `render-formula.sh`, while retaining `checksums.txt` ordering and release asset upload checks; verify the updated test fails against the pre-change workflow <!-- R1 -->
- [x] T002 Remove the `Update Homebrew tap` step from `.github/workflows/release.yml` <!-- R1 -->
- [x] T003 Delete `.github/formula-template.rb`, `scripts/render-formula.sh`, and `src/cmd/gig/formula_test.go` <!-- R2 -->

### Phase 2: Polish

- [x] T004 [P] Update `scripts/release.sh`, `justfile`, `README.md` (`## Install`), and `fab/project/context.md` to remove stale Homebrew tap CI / formula file references while preserving `readme-extraction` conformance <!-- R3 -->
- [x] T005 Run `just test` (`cd src && go test ./...`), `cd src && go vet ./...`, `cd src && gofmt -l .`, and `just build` to confirm all checks pass <!-- R1 -->

## Execution Order

- T001 MUST run before T002 (Constitution IX: Tests First) so the failing test is observed before the workflow step is removed.
- T002 and T003 must complete before T005.
- T004 is independent and can run alongside T002–T003 before T005.

## Acceptance

### Functional Completeness

- [ ] A-001 R1: `.github/workflows/release.yml` retains `Generate checksums` before `Create GitHub Release` uploading `dist/*.tar.gz` and `dist/checksums.txt`, and omits `Update Homebrew tap`, `HOMEBREW_TAP_TOKEN`, and `render-formula.sh`
- [ ] A-002 R2: `.github/formula-template.rb`, `scripts/render-formula.sh`, and `src/cmd/gig/formula_test.go` are deleted from the repository
- [ ] A-003 R3: `scripts/release.sh`, `justfile`, `README.md` (`## Install`), and `fab/project/context.md` no longer claim CI updates the Homebrew tap or reference deleted formula files, and `README.md` conforms to `shll standards readme-extraction`

### Behavioral Correctness

- [ ] A-004 R1: `src/cmd/gig/release_workflow_test.go` asserts absence of `Update Homebrew tap`, `HOMEBREW_TAP_TOKEN`, and `render-formula.sh` instead of asserting retention of `Update Homebrew tap`

### Removal Verification

- [ ] A-005 R2: No remaining code, workflow, or script references `.github/formula-template.rb`, `scripts/render-formula.sh`, or `HOMEBREW_TAP_TOKEN` (outside historical `fab/plans/` and `fab/changes/`)

### Scenario Coverage

- [ ] A-006 R1: `cd src && go test ./...` (including `TestReleaseWorkflow_UploadsChecksums`) passes cleanly, `go vet ./...` and `gofmt -l .` are clean, and `just build` succeeds
- [ ] A-007 R1: Runtime `gig update` tests (`src/cmd/gig/update_test.go`, `src/internal/update/update_test.go`) remain untouched and passing

### Code Quality

- [ ] A-008 Pattern consistency: Updated test in `src/cmd/gig/release_workflow_test.go` follows existing Go test conventions and formatting (`gofmt`)
- [ ] A-009 No unnecessary duplication: Test reuses the existing YAML parsing and `TestReleaseWorkflow_UploadsChecksums` harness without redundant helpers
- [ ] A-010 Readability & maintainability: Comments and error messages in `release_workflow_test.go`, `scripts/release.sh`, and `justfile` are concise and accurate
- [ ] A-011 Test strategy (TDD): `release_workflow_test.go` was updated and observed failing before removing `Update Homebrew tap` from `.github/workflows/release.yml`

## Notes

- Check items as you review: `- [x]`
- All acceptance items must pass before `/fab-continue` (hydrate)
- If an item is not applicable, mark checked and prefix with **N/A**: `- [x] A-NNN **N/A**: {reason}`

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Assert absence of `Update Homebrew tap`, `HOMEBREW_TAP_TOKEN`, and `render-formula.sh` inside `src/cmd/gig/release_workflow_test.go` | Keeps workflow invariants in the existing release workflow test file without adding unnecessary test files | S:95 R:95 A:95 D:95 |
| 2 | Confident | Keep `curl -fsSL https://hexokit.com/install \| sh -s -- gig` in `README.md` while updating the prose underneath from Homebrew/tap-trust to direct GitHub Releases via `shll` | Matches `docs/site/install.md` and keeps T2 scoped strictly to tap retirement without widening into URL migration | S:70 R:90 A:75 D:65 |

2 assumptions (1 certain, 1 confident, 0 tentative).
