# Intake: Update `pi-gemini` Preset Models (`hydrogen` Workhorse, `argon` Session/Review at `high`, `3.8-flash` Fast) and Ship `antigravity` Preset

**Change**: 261211-o8l7-update-pi-gemini-preset-models
**Created**: 2026-12-11

## Origin

> User requested updating `pi-gemini` and adding an `antigravity` preset:
> - Workhorse (`orchestrator`, `worker`) should use `gemini-4-hydrogen` instead of `gemini-4-argon`.
> - `session` and `review` should be on `gemini-4-argon` with `effort: high` (since `gemini-4-argon`'s `thinkingLevelMap` in `pi` and `agy models` in `agy` only support `low`, `medium`, `high` and not `xhigh`).
> - `fast` should use `gemini-3.8-flash` (`low`).
> - Add an `antigravity` shipped preset (`src/internal/presets/shipped/antigravity.yaml`) with the same model and effort settings as `pi-gemini`, using `cli: agy` and `agy`'s family model IDs (`gemini-4-argon`, `gemini-4-hydrogen`, `gemini-3.8-flash`).

## Why

1. **Match role tiers to Gemini model capabilities**: Like `claude` (`opus` for `session`/`review`, `sonnet` for `orchestrator`/`worker`), `pi-gemini` and `antigravity` pair the stronger reasoning model (`gemini-4-argon`) with `session` (`high`) and `review` (`high`), use the workhorse model (`gemini-4-hydrogen`) for `orchestrator` (`medium`) and `worker` (`high`), and use `gemini-3.8-flash` (`low`) for `fast`.
2. **`gemini-4-argon` max effort is `high`**: Both `pi` (`thinkingLevelMap: { low: "low", medium: "medium", high: "high", xhigh: null, max: null }`) and `agy` (`agy models` lists only `gemini-4-argon-low`, `gemini-4-argon-medium`, `gemini-4-argon-high`) support up to `high` on `gemini-4-argon`. Setting `review` effort to `high` avoids an unsupported `xhigh` level.
3. **Add `antigravity` built-in preset**: `gig` ships `agy` (Antigravity CLI), so shipping a built-in `antigravity` preset alongside `pi-gemini` lets users switch to Antigravity across all five roles with the same tiered Gemini model and effort selections.

## What Changes

### 1. Update `src/internal/presets/shipped/pi-gemini.yaml`

```yaml
description: pi coding agent with Gemini models
roles:
  session: { cli: pi, model: google-vertex/gemini-4-argon, effort: high }
  orchestrator: { cli: pi, model: google-vertex/gemini-4-hydrogen, effort: medium }
  worker: { cli: pi, model: google-vertex/gemini-4-hydrogen, effort: high }
  review: { cli: pi, model: google-vertex/gemini-4-argon, effort: high }
  fast: { cli: pi, model: google-vertex/gemini-3.8-flash, effort: low }
```

### 2. Add `src/internal/presets/shipped/antigravity.yaml`

```yaml
description: Antigravity (agy) with Gemini models
roles:
  session: { cli: agy, model: gemini-4-argon, effort: high }
  orchestrator: { cli: agy, model: gemini-4-hydrogen, effort: medium }
  worker: { cli: agy, model: gemini-4-hydrogen, effort: high }
  review: { cli: agy, model: gemini-4-argon, effort: high }
  fast: { cli: agy, model: gemini-3.8-flash, effort: low }
```

With `antigravity` added, the six shipped (and reserved) preset names in sorted order are:
`antigravity`, `claude`, `claude-codex-kimi`, `codex`, `opencode-muse`, `pi-gemini`.

### 3. Update CLI Help, Skill Bundle, README, Project Context, Tests, and Memory

- Update `src/cmd/gig/preset.go`, `docs/site/skill.md`, `src/cmd/gig/skill.md` (via `just sync-skill`), `README.md`, and `fab/project/context.md` to list the six shipped presets (`antigravity`, `claude`, `codex`, `claude-codex-kimi`, `opencode-muse`, `pi-gemini`).
- Update unit and binary tests in `src/internal/presets/`, `src/internal/resolve/`, and `src/cmd/gig/`.
- Update `docs/memory/resolution/presets.md`.

## Affected Memory

- `resolution/presets`: (modify) Update shipped presets tables and reserved names to include `antigravity` and the updated `pi-gemini` models and efforts.

## Impact

- `src/internal/presets/shipped/pi-gemini.yaml`
- `src/internal/presets/shipped/antigravity.yaml`
- `src/cmd/gig/preset.go`
- `docs/site/skill.md` & `src/cmd/gig/skill.md`
- `README.md` & `fab/project/context.md`
- `src/internal/presets/load_test.go`, `src/internal/resolve/resolve_test.go`
- `src/cmd/gig/preset_test.go`, `src/cmd/gig/preset_resolve_test.go`, `src/cmd/gig/preset_field_test.go`, `src/cmd/gig/complete_test.go`, `src/cmd/gig/names_test.go`, `src/cmd/gig/roster_test.go`
- `docs/memory/resolution/presets.md`

## Open Questions

None.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Use `gemini-4-argon` (`high`) for `session` and `review`, `gemini-4-hydrogen` for `orchestrator` (`medium`) and `worker` (`high`), and `gemini-3.8-flash` (`low`) for `fast` in both `pi-gemini` and `antigravity` | Explicitly requested by user; verified `gemini-4-argon` max thinking level is `high` in both `pi` (`thinkingLevelMap`) and `agy` (`agy models`) | S:95 R:95 A:95 D:95 |
| 2 | Certain | Name the Antigravity preset `antigravity` with `cli: agy` and bare family IDs (`gemini-4-argon`, `gemini-4-hydrogen`, `gemini-3.8-flash`) | Explicitly requested by user ("Option A is good") | S:95 R:95 A:95 D:95 |

2 assumptions (2 certain, 0 confident, 0 tentative, 0 unresolved).
