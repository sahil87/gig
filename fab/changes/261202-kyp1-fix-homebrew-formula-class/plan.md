# Plan: Fix Homebrew Formula Class Name

**Change**: 261202-kyp1-fix-homebrew-formula-class
**Intake**: `intake.md`

## Requirements

### Release: Homebrew formula

#### R1: The formula template defines class `Gig`
`.github/formula-template.rb` SHALL define `class Gig < Formula` — the class Homebrew derives from the tap file name `Formula/gig.rb` — and SHALL carry no `wt` leftovers (desc, homepage, URLs, binary name, test block).

- **GIVEN** the template rendered with any version and sha values
- **WHEN** Homebrew loads the result as `Formula/gig.rb`
- **THEN** the file defines exactly one class, `Gig`
- **AND** no whole-word `wt` appears anywhere in it (case-insensitive)

#### R2: One render script, used by the release workflow
`scripts/render-formula.sh <version> <sha-darwin-arm64> <sha-darwin-amd64> <sha-linux-arm64> <sha-linux-amd64>` SHALL render `.github/formula-template.rb` to stdout, substituting `VERSION_PLACEHOLDER`, `SHA_DARWIN_ARM64`, `SHA_DARWIN_AMD64`, `SHA_LINUX_ARM64`, `SHA_LINUX_AMD64`. It SHALL work from any working directory. The release workflow's "Update Homebrew tap" step SHALL produce `Formula/gig.rb` by calling this script instead of an inline `sed`.

- **GIVEN** version `9.9.9` and four distinct 64-hex shas
- **WHEN** the script runs
- **THEN** it exits 0 with empty stderr and prints the formula with `version "9.9.9"`, each sha paired with its target's `url`

#### R3: The script refuses bad input
With the wrong number of arguments the script SHALL print usage to stderr and exit `2`. If any placeholder token (`VERSION_PLACEHOLDER`, `SHA_DARWIN_*`, `SHA_LINUX_*`) survives substitution, it SHALL print an error to stderr and exit `1`.

- **GIVEN** the script is called with no arguments
- **WHEN** it runs
- **THEN** it exits 2 and stderr contains `Usage:`

#### R4: A test renders the formula and checks it
`src/cmd/gig/formula_test.go` SHALL render the template through the script with sample values and assert R1 and R2's outcomes: the single class line `class Gig < Formula`, no `wt`, no placeholders, each sha paired with the right `url`, the four `https://github.com/sahil87/gig/releases/download/v#{version}/gig-<os>-<arch>.tar.gz` URLs, `homepage "https://github.com/sahil87/gig"`, `link_overwrite "bin/gig"`, `bin.install "gig"`, and a test block running `#{bin}/gig --version`. When `ruby` is on PATH, `ruby -c` on the rendered formula SHALL succeed; otherwise that sub-check is skipped with a log line. It SHALL also cover R3's usage error. The test SHALL be committed alone in a `test:` commit before the fix (Constitution IX).

- **GIVEN** the pre-fix template (`class Wt`) and no script
- **WHEN** `go test ./cmd/gig/ -run Formula` runs
- **THEN** it fails
- **AND** after the fix commit it passes

### Non-Goals

- Editing `sahil87/homebrew-tap`, cutting a release, or installing anything — the user releases v0.1.1 afterwards.
- Refreshing the stale "no release yet" text in `docs/site/install.md` / `fab/project/context.md`.

### Design Decisions

#### Render the formula through a script both CI and tests run
**Decision**: Move the release workflow's inline `sed` into `scripts/render-formula.sh`; the workflow and `formula_test.go` both call it.
**Why**: A test of a re-implemented substitution would not catch drift between the test and what the workflow publishes; the bug shipped because nothing rendered the template before release.
**Rejected**: A CI-only grep step over the raw template — it checks the template, not the rendered output, and doesn't run under `just test`.
*Introduced by*: 261202-kyp1-fix-homebrew-formula-class

## Tasks

### Phase 1: Tests first

- [x] T001 Write `src/cmd/gig/formula_test.go` (render via `scripts/render-formula.sh` with sample values; assertions per R4; usage-error test per R3); confirm it fails; commit alone as `test:` <!-- R4 -->

### Phase 2: Core Implementation

- [x] T002 Fix `.github/formula-template.rb` line 1 to `class Gig < Formula` <!-- R1 -->
- [x] T003 Create executable `scripts/render-formula.sh` (usage/exit 2, substitution, leftover-placeholder guard/exit 1) <!-- R2 -->
- [x] T004 Replace the inline `sed` in `.github/workflows/release.yml` "Update Homebrew tap" with a call to `./scripts/render-formula.sh` <!-- R2 -->
- [x] T005 Run `cd src && gofmt -l . && go vet ./... && go test ./...`; commit as `fix:` <!-- R4 -->

## Acceptance

### Functional Completeness

- [x] A-001 R1: `.github/formula-template.rb` line 1 is `class Gig < Formula`; no whole-word `wt` remains in it
- [x] A-002 R2: `scripts/render-formula.sh` exists, is executable, renders to stdout, and resolves the template relative to its own location
- [x] A-003 R2: `release.yml` writes `/tmp/homebrew-tap/Formula/gig.rb` from `./scripts/render-formula.sh` with the version and four shas in darwin-arm64, darwin-amd64, linux-arm64, linux-amd64 order; no inline `sed` of the template remains
- [x] A-004 R4: `src/cmd/gig/formula_test.go` exists and passes under `go test ./...`

### Behavioral Correctness

- [x] A-005 R4: Git history shows a `test:` commit containing only `formula_test.go` before the fix commit, and the test fails at that commit (e2533f8 → 294e976; fails at e2533f8, and with the script added but the old template, ClassName and NoWtLeftovers fail on `class Wt`)

### Scenario Coverage

- [x] A-006 R4: The test asserts class `Gig`, no `wt`, no placeholders, sha↔url pairing, the four gig URLs, homepage, `link_overwrite`, `bin.install`, and the `--version` test block
- [x] A-007 R4: `ruby -c` runs on the rendered formula when ruby is on PATH, and is skipped with a log otherwise (passed with brew's portable ruby; skipped without it)

### Edge Cases & Error Handling

- [x] A-008 R3: Wrong argument count → exit 2, `Usage:` on stderr (tested)
- [x] A-009 R3: A surviving placeholder → exit 1 with an error on stderr (verified by hand in review with an extra `SHA_LINUX_RISCV64` token: exit 1, empty stdout; not covered by a Go test)

### Code Quality

- [x] A-010 Pattern consistency: the script follows `scripts/sync-skill.sh` conventions (`set -euo pipefail`, cd to repo root); the test follows `cmd/gig` test style
- [x] A-011 No unnecessary duplication: the substitution exists in exactly one place (the script)
- [x] A-012 Readability: test helpers are small and named; no magic strings without names for the shared sample values
- [x] A-013 Tests are gofmt-clean and pass `go vet`

## Notes

- Check items as you review: `- [x]`
- All acceptance items must pass before `/fab-continue` (hydrate)
- If an item is not applicable, mark checked and prefix with **N/A**: `- [x] A-NNN **N/A**: {reason}`

## Deletion Candidates

- None — this change adds new functionality without making existing code redundant (the one thing it replaces, the inline `sed` in `.github/workflows/release.yml`, is already removed in the diff)

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Confident | The test invokes the script via `bash` with the repo root found from the test's cwd (`src/cmd/gig` → `../../..`) | `go test` runs with the package dir as cwd; other cmd/gig tests already rely on package-relative paths | S:70 R:90 A:80 D:70 |
| 2 | Confident | Sha↔url pairing is checked by locating each `url` line and asserting the next `sha256` line carries the expected sample | Template structure pairs them on consecutive lines; catches swapped arguments | S:60 R:90 A:80 D:70 |
| 3 | Confident | Placeholder guard greps the rendered output for `VERSION_PLACEHOLDER\|SHA_(DARWIN\|LINUX)_` | Matches the five placeholder names; a sha value is pure hex so cannot false-match | S:60 R:90 A:85 D:75 |

3 assumptions (0 certain, 3 confident, 0 tentative).
