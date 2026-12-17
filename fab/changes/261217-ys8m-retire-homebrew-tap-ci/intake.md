# Intake: Retire Homebrew Tap CI and Formula Helpers

**Change**: 261217-ys8m-retire-homebrew-tap-ci
**Created**: 2026-12-17

## Origin

> Execute step T2 (Remove Update Homebrew tap from .github/workflows/release.yml, delete .github/formula-template.rb, and delete src/cmd/gig/formula_test.go and scripts/render-formula.sh) of the plan at /home/sahil/code/sahil87/hexokit/fab/plans/sahil/26-12-17-shll-ai-plumbing-and-tap-retirement.md. Read the whole plan first (Decisions and Rules bind you), then implement only the T2 Brief for gig.

One-shot invocation driven by Wave 2, Step **T2** of the cross-repo plan `26-12-17-shll-ai-plumbing-and-tap-retirement.md` (authored in `hexokit`). All architectural decisions in the plan are locked ("Decisions Already Taken — Do Not Reopen at Intake"): `sahil87/homebrew-tap` is frozen read-only at `shll 0.3.12` + `hexokit 3.44.0` as a migration bridge, and all eight toolkit repos (`shll`, `hexokit`, `fab-kit`, `gig`, `wt`, `idea`, `tu`, `hop`) retire their `Update Homebrew tap` release CI step and formula rendering plumbing.

## Why

1. **Direct GitHub Releases distribution has replaced Homebrew tap pushes.** Since `261216-99nt-shll-update-delegate-checksums`, `gig` releases upload `dist/checksums.txt` alongside the four platform tarballs, `shll v0.3.10+` installs and upgrades directly from GitHub Releases, and `sahil87/homebrew-tap` is frozen as a one-time stepping stone for legacy Homebrew installs.
2. **Retaining the tap CI step adds fragility and secret overhead for zero value.** Every `gig` release currently requires `HOMEBREW_TAP_TOKEN`, clones `sahil87/homebrew-tap`, renders `Formula/gig.rb` via `scripts/render-formula.sh` and `.github/formula-template.rb`, rebases against concurrent writers, and pushes to a frozen repository.
3. **Clean retirement requires removing the coupled test and helper files together.** `src/cmd/gig/formula_test.go` invokes `scripts/render-formula.sh` against `.github/formula-template.rb`, and `src/cmd/gig/release_workflow_test.go` explicitly asserts that `.github/workflows/release.yml` retains the transition `Update Homebrew tap` step. Removing the CI step and template without removing/updating these files breaks `go test ./...`.

## What Changes

### 1. Remove `Update Homebrew tap` from `.github/workflows/release.yml`

Delete the final `- name: Update Homebrew tap` step (which uses `secrets.HOMEBREW_TAP_TOKEN`, hashes the four `dist/gig-*.tar.gz` archives, clones `sahil87/homebrew-tap`, runs `./scripts/render-formula.sh`, commits, rebases, and pushes `Formula/gig.rb`).

Keep all preceding steps in `.github/workflows/release.yml` unchanged:
- `actions/checkout`
- `Create tag (manual dispatch)`
- `actions/setup-go`
- `Extract version from tag`
- `Cross-compile`
- `Generate checksums` (`(cd dist && LC_ALL=C sha256sum gig-*.tar.gz > checksums.txt)`)
- `Determine release notes base tag`
- `Create GitHub Release` (`softprops/action-gh-release`, uploading `dist/*.tar.gz` and `dist/checksums.txt`)

### 2. Delete formula template, render script, and formula test suite

Remove the three files that existed solely for Homebrew tap formula publishing:
- `.github/formula-template.rb`
- `scripts/render-formula.sh`
- `src/cmd/gig/formula_test.go`

### 3. Update `src/cmd/gig/release_workflow_test.go` (Tests First — Constitution IX)

`TestReleaseWorkflow_UploadsChecksums` currently asserts:

```go
if !hasBrewTap {
    t.Errorf("release.yml must retain the transition Update Homebrew tap step")
}
```

Update `src/cmd/gig/release_workflow_test.go` (first, before modifying `release.yml`, per Constitution IX) so it:
- Retains all existing assertions on `Generate checksums` (`LC_ALL=C sha256sum gig-*.tar.gz > checksums.txt`), step ordering before `softprops/action-gh-release@`, and release upload entries (`dist/*.tar.gz`, `dist/checksums.txt`).
- Asserts that no step is named `Update Homebrew tap`, and that `.github/workflows/release.yml` contains no references to `HOMEBREW_TAP_TOKEN` or `render-formula.sh`.

### 4. Update release messages, comments, README, and project context

- **`scripts/release.sh`**:
  - Line 7 header comment: change `# the GitHub Release, and update the Homebrew tap formula.` to `# and create the GitHub Release.`
  - Line 105 completion echo: change `Done — $new_tag pushed. CI will cross-compile, create the GitHub Release, and update the Homebrew tap.` to `Done — $new_tag pushed. CI will cross-compile and create the GitHub Release.`
- **`justfile`**:
  - Line 27 comment above `release`: change `# create the GitHub Release, and update the Homebrew tap. Working tree must be clean.` to `# and create the GitHub Release. Working tree must be clean.`
- **`README.md`** (`## Install`):
  - Replace the stale Homebrew/tap-trust prose (`Installs gig (plus the shll toolkit manager) through Homebrew, handling tap trust for you.`) with direct GitHub Releases phrasing matching `docs/site/install.md` (e.g., installs `gig` and the `shll` toolkit manager directly from GitHub Releases into `~/.local/share/shll/bin`, no Homebrew or `sudo` required). Preserve `readme-extraction` toolkit standard structure (H1 → canonical HexoKit blockquote → badges → prose; `[the install guide](docs/site/install.md)` relative link; absolute links for everything outside `docs/site/`).
- **`fab/project/context.md`**:
  - Remove `render-formula.sh` from the `scripts/` layout listing and `formula-template.rb` from the `.github/` layout listing.
  - Update the `just release` command bullet to remove `and updates the Homebrew tap (sahil87/tap/gig)`.

### 5. Explicitly Out of Scope (Preserved Unchanged)

- **`src/internal/update/update.go`, `src/cmd/gig/update.go`, and their tests**: Runtime `/Cellar/` detection, `shll update gig` delegation, `--skip-brew-update`/`--no-brew-update` flags, and standalone Homebrew fallback when `shll` is absent remain untouched.
- **`docs/site/install.md`**: Already describes direct `shll` GitHub Releases installation and legacy Homebrew `/Cellar/` fallback accurately.
- **Revoking `HOMEBREW_TAP_TOKEN`** in GitHub repository secrets: post-Wave-2 maintainer action across all 8 repos after PRs merge.
- **PR Evidence**: No observable `gig` binary CLI behavior changes (stdout, stderr, exit codes, help output are unchanged). Per `shll standards pr-evidence`, the PR uses `No evidence:` naming the CI/docs-only scope and `just test` / `just build` validation.

## Affected Memory

- `cli/distribution`: (modify) Remove the retired Homebrew tap formula push from `.github/workflows/release.yml` overview, remove the three formula requirements (`scripts/render-formula.sh`, `.github/formula-template.rb`, `src/cmd/gig/formula_test.go`) and the retired formula-rendering design decision, and update the `release_workflow_test.go` requirement to state that it verifies `Update Homebrew tap` is absent alongside `checksums.txt` generation and release upload. Retain `gig update` delegation and standalone `/Cellar/` fallback unchanged.

## Impact

- **CI / Release workflow**: `.github/workflows/release.yml` (removes tap push step and `HOMEBREW_TAP_TOKEN` dependency).
- **Deleted files**: `.github/formula-template.rb`, `scripts/render-formula.sh`, `src/cmd/gig/formula_test.go`.
- **Tests**: `src/cmd/gig/release_workflow_test.go` updated test-first; verified via `just test` (`cd src && go test ./...`) and `just build`.
- **Scripts / Build / Docs**: `scripts/release.sh`, `justfile`, `README.md`, `fab/project/context.md`, `docs/memory/cli/distribution.md`.
- **Binary / Runtime**: Zero changes to `gig` production Go source under `src/`.

## Open Questions

None — all decisions are locked by `/home/sahil/code/sahil87/hexokit/fab/plans/sahil/26-12-17-shll-ai-plumbing-and-tap-retirement.md` (Decisions Already Taken and Step T2).

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Scope is strictly T2 (retire Homebrew tap CI and formula helpers); keep `gig update`'s runtime `/Cellar/` detection and standalone Homebrew fallback untouched | Plan explicitly scopes T2 to removing `Update Homebrew tap`, `.github/formula-template.rb`, `scripts/render-formula.sh`, and `src/cmd/gig/formula_test.go`; runtime fallback still serves legacy Homebrew hosts without `shll` | S:95 R:95 A:95 D:95 |
| 2 | Certain | Flip `src/cmd/gig/release_workflow_test.go` test-first (Constitution IX) to assert `Update Homebrew tap`, `HOMEBREW_TAP_TOKEN`, and `render-formula.sh` are absent from `release.yml` while keeping `checksums.txt` checks | Keeping the old `!hasBrewTap` failure breaks `go test ./...`; flipping it prevents regression and follows Constitution IX | S:90 R:95 A:95 D:95 |
| 3 | Certain | Update `scripts/release.sh`, `justfile`, and `fab/project/context.md` to drop references to CI tap pushes and deleted formula files | Prevents stale user-facing release script output and dead file references in repo metadata | S:90 R:95 A:95 D:90 |
| 4 | Confident | Update `README.md` `## Install` prose to drop the stale Homebrew/tap-trust wording while keeping the `https://hexokit.com/install` URL unchanged | Plan T1–T6 asks to update README lines referencing tap pushes; switching install URLs from `hexokit.com` to `shll.ai` is scoped to `shll` (P2) and `hexokit` (H1), and `hexokit.com/install` remains a forwarding shim | S:70 R:90 A:75 D:65 |
| 5 | Certain | PR uses `No evidence:` per `pr-evidence` standard, citing `just test` and `just build` validation | No `gig` binary stdout, stderr, exit code, or help output changes; only CI workflow, deleted formula helpers/tests, release script message, and docs change | S:90 R:95 A:95 D:95 |

5 assumptions (4 certain, 1 confident, 0 tentative, 0 unresolved).
