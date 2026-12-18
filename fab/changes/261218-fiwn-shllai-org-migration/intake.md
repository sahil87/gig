# Intake: Migrate gig references and install URL to shllai

**Change**: 261218-fiwn-shllai-org-migration
**Created**: 2026-12-18

## Origin

> Execute step G1 (Update update.go + docs (shll.ai/install) and README.md / fab/project/ references to shllai/*) of the plan at /home/sahil/code/shllai/hexokit/fab/plans/sahil/26-12-18-shllai-org-migration.md. Read the whole plan first (Decisions and Rules bind you), then implement only the G1 Brief.

One-shot invocation executing step **G1** of the cross-repo migration plan `/home/sahil/code/shllai/hexokit/fab/plans/sahil/26-12-18-shllai-org-migration.md`. The plan's Decisions table and Rules are binding constraints and are reproduced in scope below so downstream stages have full context without needing to read the external plan.

## Why

All HexoKit toolkit repositories were transferred from `github.com/sahil87/*` to `github.com/shllai/*`, with `sahil87/shll` renamed to `shllai/shll-cli` and `sahil87/homebrew-tap` deprecated/frozen under `sahil87`. Meanwhile, `https://shll.ai/install` (and `https://shll.ai/link`) became the canonical ecosystem plumbing endpoints, while `hexokit.com/install` remains only as a frozen legacy forwarding shim.

In `gig`, four surfaces still point at the old org or legacy install URL:
1. `src/internal/update/update.go` emits `https://hexokit.com/install` in manual-update and missing-`shll` diagnostics.
2. `README.md` still links to `github.com/sahil87/{gig,fab-kit,hexokit,shll}` (badges, plan/repo links, telemetry contract) and `https://hexokit.com/install`. Because `hexokit.com` pulls `README.md` and `docs/site/` mechanically, stale links here propagate to the published website on the next `Refresh: README` run.
3. `docs/site/install.md` still instructs users to run `curl -fsSL https://hexokit.com/install | sh` and `git clone https://github.com/sahil87/gig`.
4. `fab/project/constitution.md` and `fab/project/context.md` still reference `sahil87/shll`, `sahil87/fab-kit`, and `sahil87/hexokit`.

Updating only these surfaces (while explicitly keeping Go module paths and legacy Homebrew Cellar fallback constants untouched) aligns `gig` with the `shllai` org and `shll.ai/install` without triggering a lockstep telemetry release or a MAJOR constitution bump under Constitution § Module Path Stability.

## What Changes

### 1. `gig update` install URL (`src/internal/update/` and `src/cmd/gig/`)

Update the single install-URL constant in `src/internal/update/update.go` (line 26):

```go
const (
	// brewFormula is the fully-qualified tap formula used by the standalone
	// Homebrew fallback when shll is absent.
	brewFormula    = "sahil87/tap/gig"
	shllBinaryName = "shll"
	shllToolName   = "gig"
	installURL     = "https://shll.ai/install"
)
```

Observable output changes in `update.Run`:
- `installOther` (stdout):
  ```
  gig <version> was not installed via shll or Homebrew.
  Upgrade it however you installed it, or install via https://shll.ai/install
  ```
- `installShll` without `shll` on `PATH` (stderr):
  ```
  gig update: shll not found on PATH; reinstall via https://shll.ai/install
  ```

Update the four test assertions (developed test-first per Constitution IX):
- `src/internal/update/update_test.go:149` (`TestRunDevInstall`): `"https://hexokit.com/install"` → `"https://shll.ai/install"`
- `src/internal/update/update_test.go:267` (`TestRunShllManaged_MissingShll`): `"https://hexokit.com/install"` → `"https://shll.ai/install"`
- `src/cmd/gig/update_test.go:40` (`TestUpdate_DevBuildIgnoresShll`): `"https://hexokit.com/install"` → `"https://shll.ai/install"`
- `src/cmd/gig/update_test.go:153` (`TestUpdate_ShllManagedMissingShll`): `"https://hexokit.com/install"` → `"https://shll.ai/install"`

**Preserve unchanged**: `brewFormula = "sahil87/tap/gig"` (`src/internal/update/update.go:23`) and its comment (`line 77`) MUST remain `sahil87/tap/gig` for legacy `/Cellar/` Homebrew fallback detection.

### 2. `README.md` (`shllai/*` links, CI badge, and `shll.ai/install`)

Update the six references in `README.md`:
- Line 5 (CI badge):
  - Before: `[![CI](https://github.com/sahil87/gig/actions/workflows/ci.yml/badge.svg)](https://github.com/sahil87/gig/actions/workflows/ci.yml)`
  - After: `[![CI](https://github.com/shllai/gig/actions/workflows/ci.yml/badge.svg)](https://github.com/shllai/gig/actions/workflows/ci.yml)`
- Line 21:
  - Before: ``[`fab/plans/`](https://github.com/sahil87/gig/tree/main/fab/plans).``
  - After: ``[`fab/plans/`](https://github.com/shllai/gig/tree/main/fab/plans).``
- Line 26:
  - Before: `[fab-kit](https://github.com/sahil87/fab-kit)`
  - After: `[fab-kit](https://github.com/shllai/fab-kit)`
- Line 27:
  - Before: `[HexoKit](https://github.com/sahil87/hexokit)`
  - After: `[HexoKit](https://github.com/shllai/hexokit)`
- Line 142:
  - Before: `curl -fsSL https://hexokit.com/install | sh -s -- gig`
  - After: `curl -fsSL https://shll.ai/install | sh -s -- gig`
- Line 234:
  - Before: `[telemetry contract](https://github.com/sahil87/shll/blob/main/src/telemetry/contract-v1.md)`
  - After: `[telemetry contract](https://github.com/shllai/shll-cli/blob/main/src/telemetry/contract-v1.md)`

Keep `README.md` conformant with `shll standards readme-extraction`: preserve the top chrome (`# gig`, toolkit blockquote, badge), product website links (`https://hexokit.com`, `https://hexokit.com/gig/commands/`, `https://telemetry.hexokit.com`), and relative `docs/site/` links.

### 3. `docs/site/install.md`

Update the two references in `docs/site/install.md`:
- Line 10:
  - Before: `curl -fsSL https://hexokit.com/install | sh`
  - After: `curl -fsSL https://shll.ai/install | sh`
- Line 38:
  - Before: `git clone https://github.com/sahil87/gig`
  - After: `git clone https://github.com/shllai/gig`

Keep line 13 (`[HexoKit toolkit](https://hexokit.com)`) unchanged.

### 4. `fab/project/` references

- `fab/project/constitution.md` (line 50, § Additional Constraints → Toolkit Standards):
  - Before: `If shll is unavailable, the canonical sources are the sahil87/shll repository's docs/site/standards/ tree (rendered on https://shll.ai).`
  - After: `If shll is unavailable, the canonical sources are the shllai/shll-cli repository's docs/site/standards/ tree (rendered on https://shll.ai).`
  - Bump Governance version `1.9.0` → `1.9.1`, `Last Amended: 2026-12-18`, and append a matching HTML amendment comment.
  - **MUST NOT alter** line 46 (`The Go module path is github.com/sahil87/gig. Renames or relocations require a MAJOR constitution bump.`) or line 64 (`github.com/sahil87/shll/src/telemetry`).
- `fab/project/context.md` (lines 92–94, § Related repos):
  - ``- `sahil87/fab-kit`:`` → ``- `shllai/fab-kit`:``
  - ``- `sahil87/hexokit`:`` → ``- `shllai/hexokit`:``
  - ``- `sahil87/shll`:`` → ``- `shllai/shll-cli`:``
  - **MUST NOT alter** line 23 (`module path github.com/sahil87/gig`).

### 5. Explicitly Out of Scope (Binding Guardrails)

- **Go module paths & imports**: Do NOT touch `src/go.mod`, `src/go.sum`, or any `github.com/sahil87/gig/...` or `github.com/sahil87/shll/src/telemetry` imports, nor tests/demos referencing the live module path (`src/internal/doctor/files_test.go`, `src/cmd/gig/models_test.go`, `src/internal/chats/import_chat_test.go`, `docs/demos/chat-export-import.demo`, `docs/demos/switch.demo`).
- **Legacy Homebrew fallback**: Do NOT rename `brewFormula = "sahil87/tap/gig"` in `src/internal/update/update.go:23`.
- **Unrelated comments**: Leave `src/internal/toolkit/helpdump.go:12` (`sahil87/shll.ai`) untouched (not in G1 Brief).

### 6. Verification & PR Evidence

- Run `just test` (`go test ./...`) after test-first implementation (Constitution IX).
- Run `just demo update --before` using the existing `docs/demos/update.demo` to capture Before/After transcript evidence of the `gig update` URL change per Constitution § PR Evidence and `shll standards pr-evidence`.

## Affected Memory

- `cli/distribution`: (modify) Update the `gig update` output URLs in Requirement `gig update delegates up to shll update gig` from `https://hexokit.com/install` to `https://shll.ai/install` (for both `installShll` without `shll` on `PATH` and `installOther` branches), keeping the `sahil87/tap/gig` Homebrew fallback intact.

## Impact

- **Go source & tests**: `src/internal/update/update.go`, `src/internal/update/update_test.go`, `src/cmd/gig/update_test.go`
- **Published docs**: `README.md`, `docs/site/install.md`
- **Project docs**: `fab/project/constitution.md`, `fab/project/context.md`
- **Memory**: `docs/memory/cli/distribution.md`
- **PR evidence**: `docs/demos/update.demo` (already committed; run with `just demo update --before`)
- **Unchanged**: CLI flags, exit codes, JSON envelopes, `docs/site/skill.md` / `src/cmd/gig/skill.md`, Go module paths, dependencies, and legacy Homebrew fallback behavior.

## Open Questions

None. All scope boundaries, URLs, and guardrails are fixed by the migration plan and G1 Brief.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Use `https://shll.ai/install` as the canonical install URL in `update.go`, `README.md`, and `docs/site/install.md` | Binding decision in `26-12-18-shllai-org-migration.md` Decisions table, Rule 7, and G1 Brief items 1–3 | S:95 R:95 A:95 D:95 |
| 2 | Certain | Leave Go module paths (`github.com/sahil87/gig`, `github.com/sahil87/shll/src/telemetry`) and legacy `brewFormula = "sahil87/tap/gig"` untouched | Explicitly required by plan Decisions, Rule 7, G1 Brief items 4–5, and Constitution § Module Path Stability | S:95 R:90 A:95 D:95 |
| 3 | Certain | Update `docs/memory/cli/distribution.md` during hydrate so documented `gig update` output matches `https://shll.ai/install` | `distribution.md` quotes `https://hexokit.com/install` verbatim in two output requirements that this change alters | S:90 R:95 A:95 D:95 |
| 4 | Certain | Use existing `docs/demos/update.demo` with `just demo update --before` for PR evidence | `update.demo` already runs both `gig update` (dev build) and shll-managed `gig update` without `shll` on `PATH`, directly capturing the observable Before/After URL change per Constitution § PR Evidence | S:85 R:95 A:90 D:85 |
| 5 | Confident | Bump `fab/project/constitution.md` Governance patch version (`1.9.0` → `1.9.1`) and add an amendment comment when updating the `sahil87/shll` standards pointer to `shllai/shll-cli` | Matches `constitution.md`'s established patch-bump convention for non-normative pointer/clarification edits (`1.4.1`, `1.7.1`) | S:65 R:95 A:75 D:65 |
| 6 | Confident | Leave `src/internal/toolkit/helpdump.go:12` (`sahil87/shll.ai`) untouched | Historical spec comment outside the G1 Brief's explicit file/line list | S:65 R:95 A:75 D:65 |

6 assumptions (4 certain, 2 confident, 0 tentative, 0 unresolved).
