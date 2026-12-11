# Intake: Qualify Model IDs with `provider/model` in `pi-gemini` and `opencode-muse` Presets

**Change**: 261211-r5rm-qualify-preset-provider-models
**Created**: 2026-12-11

## Origin

> Follow-up after shipping `pi-gemini` and `opencode-muse` in #51:
> - User observed `gig fast` with `pi-gemini` failing with:
>   `Error: Model "gemini-4-hydrogen" is ambiguous across providers: github-copilot/gemini-4-hydrogen, google-ai-ultra/gemini-4-hydrogen, google-vertex/gemini-4-hydrogen, google/gemini-4-hydrogen, opencode/gemini-4-hydrogen, radius/gemini-4-hydrogen. No matching provider is authenticated. Use --provider or provider/model.`
> - User requested checking `opencode` as well and qualifying the model IDs in the presets.
> - Checking `opencode` (`opencode run --print-logs -m muse-spark-1.3` and `opencode models`) confirmed that OpenCode splits `-m` on the first `/` into `providerID` and `modelID` — a bare `muse-spark-1.3` without a provider prefix fails with `ProviderModelNotFoundError: Model not found: muse-spark-1.3/.`, and the Meta Muse models in OpenCode's catalog (`muse-spark-1.3`, `muse-glimmer-30b`) live under `openrouter/meta/muse-spark-1.3` and `openrouter/meta/muse-glimmer-30b`.

## Why

1. **Ambiguous bare model IDs in `pi`**: `pi --model <model>` searches all providers in `pi`'s catalog (`github-copilot`, `google-ai-ultra`, `google-vertex`, `google`, `opencode`, `radius`). A bare `gemini-4-argon` or `gemini-4-hydrogen` fails as ambiguous whenever zero or multiple matching providers are authenticated, and also disagrees with the `<provider>/<model>` IDs returned by `gig models pi` (`google-vertex/gemini-4-argon`, `google-vertex/gemini-4-hydrogen`).
2. **Required `provider/model` format in `opencode`**: OpenCode's `-m, --model` flag requires `provider/model` format and splits the string on the first `/`. Passing a bare `muse-spark-1.3` sets `providerID = "muse-spark-1.3"` and `modelID = ""`, failing with `ProviderModelNotFoundError: Model not found: muse-spark-1.3/.`. In OpenCode's model catalog (`opencode models`), `muse-spark-1.3` and `muse-glimmer-30b` are served under `openrouter/meta/muse-spark-1.3` and `openrouter/meta/muse-glimmer-30b`.

## What Changes

### 1. Qualify `pi-gemini` Model IDs with `google-vertex/`

Update `src/internal/presets/shipped/pi-gemini.yaml`:

```yaml
description: pi coding agent with Gemini models
roles:
  session: { cli: pi, model: google-vertex/gemini-4-argon, effort: high }
  orchestrator: { cli: pi, model: google-vertex/gemini-4-argon, effort: medium }
  worker: { cli: pi, model: google-vertex/gemini-4-argon, effort: high }
  review: { cli: pi, model: google-vertex/gemini-4-argon, effort: xhigh }
  fast: { cli: pi, model: google-vertex/gemini-4-hydrogen, effort: low }
```

### 2. Qualify `opencode-muse` Model IDs with `openrouter/meta/`

Update `src/internal/presets/shipped/opencode-muse.yaml`:

```yaml
description: OpenCode with Meta Muse models
roles:
  session: { cli: opencode, model: openrouter/meta/muse-spark-1.3 }
  orchestrator: { cli: opencode, model: openrouter/meta/muse-spark-1.3 }
  worker: { cli: opencode, model: openrouter/meta/muse-spark-1.3 }
  review: { cli: opencode, model: openrouter/meta/muse-spark-1.3 }
  fast: { cli: opencode, model: openrouter/meta/muse-glimmer-30b }
```

### 3. Update Tests and Memory

- Update unit tests in `src/internal/presets/load_test.go` and binary tests in `src/cmd/gig/preset_resolve_test.go` for the provider-qualified model IDs.
- Update `docs/memory/resolution/presets.md` for the provider-qualified model IDs.

## Affected Memory

- `resolution/presets`: (modify) Update `pi-gemini` and `opencode-muse` model IDs in the shipped presets tables to `google-vertex/gemini-4-*` and `openrouter/meta/muse-*`.

## Impact

- `src/internal/presets/shipped/pi-gemini.yaml`
- `src/internal/presets/shipped/opencode-muse.yaml`
- `src/internal/presets/load_test.go`
- `src/cmd/gig/preset_resolve_test.go`
- `docs/memory/resolution/presets.md`

## Open Questions

None.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Qualify `pi-gemini` models as `google-vertex/gemini-4-argon` and `google-vertex/gemini-4-hydrogen` | Discussed — user confirmed fixing `pi-gemini` with `google-vertex/` provider prefix | S:95 R:95 A:95 D:95 |
| 2 | Certain | Qualify `opencode-muse` models as `openrouter/meta/muse-spark-1.3` and `openrouter/meta/muse-glimmer-30b` | Verified via `opencode models` and `opencode run --print-logs` that OpenCode requires `provider/model` and lists both models under `openrouter/meta/` | S:90 R:95 A:90 D:90 |

2 assumptions (2 certain, 0 confident, 0 tentative, 0 unresolved).
