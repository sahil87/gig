# Intake: Ship `pi-gemini` and `opencode-muse` Presets, Combine `claude-codex-kimi`, and Add `-m {model}` to `opencode` Start

**Change**: 261211-t8gn-ship-presets-opencode-model-flag
**Created**: 2026-12-11

## Origin

> Initiated from an interactive `/fab-discuss` session exploring `gig`'s built-in presets:
> - User asked to understand the built-in presets available in `gig` (`claude`, `codex`, `claude-codex`, `claude-kimi`).
> - User asked to create a `pi`-based Gemini built-in preset (`pi-gemini`, all roles on `pi` with bare Gemini model IDs) and an `opencode` variant with Meta Muse models (`opencode-muse`).
> - User asked to combine `claude-codex` and `claude-kimi` into a single built-in preset named `claude-codex-kimi` (with `session` and `orchestrator` on Claude Code, `worker` and `review` on Codex, and `fast` on Kimi).
> - User asked to check whether `opencode`'s `start` and `run` now support `-m`. Verification against `opencode --help` and `opencode run --help` confirmed both top-level `opencode` (`start`) and `opencode run` (`run`) support `-m, --model`.

## Why

1. **Missing built-in presets for `pi` (Gemini) and `opencode` (Muse)**: `gig` now ships `pi` and `opencode` agent CLI definitions, but ships no built-in presets targeting `pi` with Gemini models or `opencode` with Meta Muse models. Because `pi` and `opencode` are provider-agnostic CLIs whose definitions intentionally ship no default `roles:` models, users must author a full multi-role preset from scratch to use them across all five roles.
2. **Fragmented mixed presets (`claude-codex` and `claude-kimi`)**: Having two separate two-CLI hybrid presets (`claude-codex` and `claude-kimi`) misses the natural three-way role split across the five shipped roles: Claude Code for interactive sessions and orchestration (`session`, `orchestrator`), Codex for heavy implementation and code review (`worker`, `review`), and Kimi for lightweight/quick lookups (`fast`). Combining them into `claude-codex-kimi` replaces two partial hybrids with one cohesive preset.
3. **`opencode` interactive start lacks `-m {model}`**: `src/internal/clis/shipped/opencode.yaml` previously omitted `-m, "{model}"` from `start:` (`[opencode, --auto]`) while including it in `run:` (`[opencode, run, --auto, -m, "{model}"]`). Top-level `opencode` supports `-m, --model`, and because `gig` drops empty placeholders along with their preceding `-m` flag when no model is set, adding `-m, "{model}"` to `start:` preserves `["opencode", "--auto"]` when no model is resolved while passing `-m <model>` when a preset (such as `opencode-muse`) or `--model` flag specifies one.

## What Changes

### 1. Replace `claude-codex` and `claude-kimi` with `claude-codex-kimi`

Remove `src/internal/presets/shipped/claude-codex.yaml` and `src/internal/presets/shipped/claude-kimi.yaml`, and add `src/internal/presets/shipped/claude-codex-kimi.yaml`:

```yaml
description: Session and orchestrator on Claude Code; worker and review on Codex; fast on Kimi
extends: claude
roles:
  worker: { cli: codex }
  fast: { cli: kimi }
```

Because `claude-codex-kimi` extends `claude`:
- `session` inherits `cli: claude` (`opus` / `high` from `claude.yaml`).
- `orchestrator` follows `session`'s CLI `claude` (`sonnet` / `medium` from `claude.yaml`).
- `worker` is `cli: codex` (`gpt-6-astra` / `high` from `codex.yaml`).
- `review` follows `worker`'s CLI `codex` (`gpt-5.6-sol` / `xhigh` from `codex.yaml`).
- `fast` is `cli: kimi` (no model or effort from `kimi.yaml`, using the user's configured default).

### 2. Add `pi-gemini` Shipped Preset

Create `src/internal/presets/shipped/pi-gemini.yaml` assigning all five roles to `pi` with bare Gemini 4 model IDs and `pi` thinking levels:

```yaml
description: pi coding agent with Gemini models
roles:
  session: { cli: pi, model: gemini-4-argon, effort: high }
  orchestrator: { cli: pi, model: gemini-4-argon, effort: medium }
  worker: { cli: pi, model: gemini-4-argon, effort: high }
  review: { cli: pi, model: gemini-4-argon, effort: xhigh }
  fast: { cli: pi, model: gemini-4-hydrogen, effort: low }
```

### 3. Add `opencode-muse` Shipped Preset

Create `src/internal/presets/shipped/opencode-muse.yaml` assigning all five roles to `opencode` with bare Meta Muse model IDs:

```yaml
description: OpenCode with Meta Muse models
roles:
  session: { cli: opencode, model: muse-spark-1.3 }
  orchestrator: { cli: opencode, model: muse-spark-1.3 }
  worker: { cli: opencode, model: muse-spark-1.3 }
  review: { cli: opencode, model: muse-spark-1.3 }
  fast: { cli: opencode, model: muse-glimmer-30b }
```

With these changes, the sorted set of shipped (and reserved) preset names becomes:
`claude`, `claude-codex-kimi`, `codex`, `opencode-muse`, `pi-gemini`.

### 4. Add `-m, "{model}"` to `opencode` CLI Definition `start`

Update `src/internal/clis/shipped/opencode.yaml` so `start` passes `-m, "{model}"` just like `run` does:

```yaml
start: [opencode, --auto, -m, "{model}"]
run: [opencode, run, --auto, -m, "{model}"]
```

Update the comment in `src/internal/clis/shipped/opencode.yaml` to note that both `opencode` and `opencode run` take `-m` (keeping the `2.4.4` provenance comment required by `TestClis_ShippedYAMLKeepsProvenance`). When `{model}` is empty (e.g., `gig who --cli opencode` with no model), the empty-placeholder drop rule drops `-m` and `"{model}"`, leaving `start` as `["opencode", "--auto"]`. When `{model}` is non-empty (e.g., under `opencode-muse` or `--model`), `start` resolves to `["opencode", "--auto", "-m", "<model>"]`.

### 5. Update CLI Help Strings, Skill Bundle, README, and Tests

- Update CLI help and examples in `src/cmd/gig/preset.go`, `src/cmd/gig/who.go`, `src/cmd/gig/start.go`, and `src/cmd/gig/run.go` to reflect the five shipped presets (`claude`, `codex`, `claude-codex-kimi`, `opencode-muse`, `pi-gemini`) and use `claude-codex-kimi` in examples where `claude-codex` was referenced.
- Update `docs/site/skill.md` and sync `src/cmd/gig/skill.md` via `just sync-skill`.
- Update `README.md` and `fab/project/context.md` references to the shipped presets.
- Update unit and binary tests in `src/internal/presets/`, `src/internal/resolve/`, `src/internal/render/`, `src/internal/suggest/`, and `src/cmd/gig/` for the updated shipped preset set and `opencode`'s `start` template.

## Affected Memory

- `resolution/presets`: (modify) Update shipped presets requirement and resolution tables for `claude`, `codex`, `claude-codex-kimi`, `opencode-muse`, and `pi-gemini`, and update reserved preset names.
- `resolution/agent-cli-definitions`: (modify) Update `opencode` `start` command documentation to `opencode --auto -m {model}`.
- `resolution/roles-and-resolver`: (modify) Update preset selection scenarios referencing `claude-codex` / `claude-kimi`.
- `cli/commands`: (modify) Update examples referencing `claude-codex`.
- `cli/json-envelope`: (modify) Update JSON envelope scenarios referencing `claude-codex`.

## Impact

- `src/internal/presets/shipped/`: Remove `claude-codex.yaml` and `claude-kimi.yaml`; add `claude-codex-kimi.yaml`, `pi-gemini.yaml`, and `opencode-muse.yaml`.
- `src/internal/clis/shipped/opencode.yaml`: Add `-m`, `"{model}"` to `start`.
- `src/cmd/gig/`: Update help text and examples in `preset.go`, `who.go`, `start.go`, `run.go`.
- `docs/site/skill.md` & `src/cmd/gig/skill.md`: Update shipped preset list and sync.
- `README.md`: Update shipped preset list and examples.
- Tests across `src/internal/` and `src/cmd/gig/`: Update tests first (Constitution IX) for the five shipped presets and `opencode` `start` with `{model}`.

## Open Questions

None.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Name the `pi` Gemini preset `pi-gemini` with all 5 roles on `pi` using bare Gemini model IDs (`gemini-4-argon` and `gemini-4-hydrogen`) | Discussed — user explicitly selected option 1 (`pi-gemini`), option 2 (all `pi`), and option 3 (bare model IDs with recommended mapping) | S:95 R:90 A:95 D:95 |
| 2 | Certain | Combine `claude-codex` and `claude-kimi` into `claude-codex-kimi` with Claude on `session`+`orchestrator`, Codex on `worker`+`review`, and Kimi on `fast` | Discussed — user explicitly confirmed replacing `claude-codex` and `claude-kimi` with `claude-codex-kimi` using Codex for worker+review and Kimi for fast | S:95 R:90 A:95 D:95 |
| 3 | Certain | Add `-m, "{model}"` to `opencode.yaml` `start` | Discussed — user asked to check if `opencode`'s `start` and `run` support `-m` and confirmed proceeding after verifying `opencode --help` | S:95 R:90 A:95 D:95 |
| 4 | Confident | Name the OpenCode Meta Muse preset `opencode-muse` with `muse-spark-1.3` for `session`, `orchestrator`, `worker`, `review` and `muse-glimmer-30b` for `fast` | Discussed — user suggested `opencode-muse` and approved the recommended Muse model mapping | S:90 R:90 A:85 D:85 |

4 assumptions (3 certain, 1 confident, 0 tentative, 0 unresolved).
