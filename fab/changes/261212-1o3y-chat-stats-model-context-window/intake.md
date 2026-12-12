# Intake: Add `gig chat stats <cli>:<id>`, Copilot Chat Locator, and Model `context_window` Metadata

**Change**: 261212-1o3y-chat-stats-model-context-window
**Created**: 2026-12-12

## Origin

> Initiated from a `/fab-discuss` architecture session with the user and Conductor on exposing per-pane agent context usage (`used_tokens`, `capacity_tokens`, context `%`, and `tps`) across all 8 agent CLIs supported by `gig` (`agy`, `claude`, `codex`, `copilot`, `gemini`, `kimi`, `opencode`, `pi`) so HexoKit can display a single-line `ctx` register row in the left-panel `PANE` section and expose unified CLI telemetry.
>
> Chosen split: 3 fab changes across two repos — Change 1 in `gig` (`261212-1o3y-chat-stats-model-context-window`), Change 2a in `hexokit` (`261212-q983-pane-context-stats-backend`, running in parallel with Change 1), and Change 2b in `hexokit` (`261212-fsu4-pane-panel-ctx-register-row`, after 2a).

## Why

1. **Per-CLI transcript schemas belong in `gig`, not callers**: In HexoKit PR #1258 (`261204-3zcc-agent-context-usage`), Codex and Claude transcript parsers were added directly inside HexoKit (`internal/codexstate/context_usage.go`, `internal/transcript/claude_usage.go`), leaving the other 6 `gig` CLIs unsupported and duplicating CLI-specific file layout knowledge outside `gig`. Per `gig` Constitution Principle IV & V (and HexoKit Constitution Principle III), `gig` is the toolkit's single owner of agent CLI facts and chat readers.
2. **Model context capacities are needed when transcripts only name the model**: While `codex` (`model_context_window`) and `copilot` (`maxPromptTokens`) write the context window capacity into each session event, `claude`, `kimi`, `pi`, `agy`, `gemini`, and `opencode` record the model ID on each turn (`message.model`, `usage.record.model`, etc.). Meanwhile, `gig`'s discovery sources already see model capacities (`codex debug models` has `context_window`, `~/.kimi-code/config.toml` has `max_context_size`, `pi --offline --list-models` has the `context` column), and CLI definitions can declare shipped family capacities. Exposing `context_window` on `gig models` and using it in `gig chat stats` gives every CLI a denominator for context `%`.
3. **Copilot chats are on disk but had no `gig chat` locator**: GitHub Copilot CLI stores per-session transcripts at `${COPILOT_HOME:-~/.copilot}/session-state/<uuid>/events.jsonl` (with `workspace.yaml` carrying `cwd`), containing rich `session.usage_record` events (`inputTokens`, `outputTokens`, `maxPromptTokens`, `duration`, `timeToFirstTokenMs`, `interTokenLatencyMs`). Adding the `copilot` chat locate reader brings all 8 shipped CLIs under `gig chat path`, `gig chat ls`, and `gig chat stats`.

## What Changes

### 1. Cross-Repo Interface Contract: `gig chat stats <cli>:<id> [--json]`

Add a new `stats` subcommand under `gig chat`:

```
gig chat stats <cli>:<id> [--json]
```

#### Exit Codes & Error Semantics
- **`0` (success)**: The chat was located and a valid latest turn/request usage observation was extracted.
- **`1` (operational failure)**: The chat was not found, the CLI has no chat locator, or the chat contains no valid current-window usage measurement yet (e.g., a newly started session with no assistant turn yet, or a session whose last event was a compaction/rollback/reset with no subsequent turn measurement).
- **`2` (usage error)**: Missing/extra arguments, malformed `<cli>:<id>` reference, unknown CLI, or `<id>` failing the hard ID floor or the CLI's `chat.id` grammar.

#### JSON Output Envelope (`--json`, `schema: 1`)

```json
{
  "schema": 1,
  "result": {
    "chat": "pi:01a268a0-bbfd-77ea-ad8a-ce211267067f",
    "cli": "pi",
    "id": "01a268a0-bbfd-77ea-ad8a-ce211267067f",
    "model": "gemini-4-argon",
    "used_tokens": 87379,
    "capacity_tokens": 1000000,
    "output_tokens": 758,
    "tps": null,
    "observed_at": "2026-12-12T05:07:46Z"
  },
  "warnings": []
}
```

#### Field Contract (`chats.Stats`)

| Field | Go Type | JSON Type | Meaning |
|---|---|---|---|
| `chat` | `string` | `string` | Canonical `<cli>:<id>` reference |
| `cli` | `string` | `string` | CLI name (`agy`, `claude`, `codex`, `copilot`, `gemini`, `kimi`, `opencode`, `pi`) |
| `id` | `string` | `string` | Chat ID |
| `model` | `*string` | `string \| null` | Model identifier recorded on the measured turn (`null` when the transcript does not record one) |
| `used_tokens` | `int` | `int` (`> 0`) | Current context window occupancy in tokens from the latest verified request/turn (never cumulative session totals) |
| `capacity_tokens` | `*int` | `int \| null` (`> 0`) | Effective context window capacity in tokens (from the transcript when reported, else resolved from `gig`'s model metadata for `model`, else `null`) |
| `output_tokens` | `*int` | `int \| null` (`>= 0`) | Output + reasoning tokens generated in the measured turn/request (`null` if the transcript event only reports total prompt/context tokens) |
| `tps` | `*float64` | `number \| null` (`> 0`) | Native streaming tokens-per-second rounded to 1 decimal place (`math.Round(v*10)/10`) when the transcript records generation timing; `null` when the transcript only records completion timestamps (HexoKit's `rk agent hook` computes step-level TPS from hook timestamps when `tps` is `null`) |
| `observed_at` | `string` | `string` | UTC `RFC3339` timestamp of the measured request/turn |

#### Human-Readable Output (without `--json`)
Print a single aligned summary line (or key-value table consistent with `gig chat path`), e.g.:
```
pi:01a268a0-bbfd-77ea-ad8a-ce211267067f  87379/1000000 (8.7%)  out=758  model=gemini-4-argon  2026-12-12T05:07:46Z
```
(omitting `/capacity` and `(%)` when `capacity_tokens` is `null`, adding `tps=<tps>` when `tps` is non-null).

---

### 2. Per-CLI Transcript Stats Readers (`src/internal/chats/stats.go`)

Read a bounded tail of the located chat file (e.g., last 2 MiB for JSONL files; full sanitized export JSON for `opencode`) and extract only numeric token/timing metadata and the model identifier — never reading out, printing, caching, or logging prompt/message content:

1. **`codex`** (`reader: codex`, rollout JSONL):
   - Scan events in order (within the bounded tail):
     - On `event_msg` with `payload.type == "token_count"`: read `payload.info.last_token_usage.total_tokens` as `used_tokens`, `payload.info.last_token_usage.output_tokens + payload.info.last_token_usage.reasoning_output_tokens` as `output_tokens`, and `payload.info.model_context_window` as `capacity_tokens` (when `> 0`). Use `payload.info.total_token_usage.total_tokens` to detect duplicate/replayed `token_count` events (a repeated cumulative total does not refresh `observed_at`).
     - Track `turn_context` (`payload.model`) for `model`. If `turn_context` switches to a different `model` after the last `token_count`, or if `event_msg` has `payload.type` in `{"turn_started", "task_started", "context_compacted", "thread_rolled_back"}` or top-level `type == "compacted"` after the last `token_count` without a subsequent `token_count` that advances cumulative usage, invalidate the reading (return exit 1: no current-window measurement).
     - `tps`: `null`.

2. **`claude`** (`reader: claude`, project `<uuid>.jsonl`):
   - Scan JSONL entries:
     - Invalidate any prior reading when encountering a compaction boundary (`type == "summary"` or `type == "system"` with `subtype == "compact_boundary"`).
     - On `type == "assistant"` with `isSidechain != true` and non-empty `message.usage`:
       - Compute `input = message.usage.input_tokens + message.usage.cache_read_input_tokens + message.usage.cache_creation_input_tokens`.
       - Compute `out = message.usage.output_tokens`.
       - `used_tokens = input + out` (or `input` if `out == 0`; require `used_tokens > 0`).
       - `output_tokens = &out`.
       - `model` from `message.model` (ignoring `<synthetic>`).
       - `observed_at` from top-level `timestamp` (UTC RFC3339).
       - `tps`: `null`.

3. **`pi`** (`reader: pi`, session `<ts>_<uuid>.jsonl`):
   - Scan JSONL entries:
     - Invalidate prior reading on `type == "compaction"` or `type == "model_change"`.
     - On `type == "message"` with `message.role == "assistant"` and `message.usage != nil`:
       - `used_tokens = message.usage.totalTokens` (fallback: `input + cacheRead + cacheWrite + output + reasoning`).
       - `out = message.usage.output + message.usage.reasoning`; `output_tokens = &out`.
       - `model` from `message.model` (or `<provider>/<model>` if `message.provider` is present and `model` is unqualified).
       - `observed_at` from top-level `timestamp` (UTC RFC3339).
       - `tps`: `null`.

4. **`kimi`** (`reader: kimi`, `sessions/<wd>/<id>/agents/main/wire.jsonl`):
   - Scan JSONL entries:
     - Track turn start timestamp (`time` ms on `turn.prompt` or `tools.settled`).
     - On `usage.record` (`usageScope == "turn"` or default): record `model`, `input = usage.inputOther + usage.inputCacheRead + usage.inputCacheCreation`, `out = usage.output`, `used_tokens = input + out`, `output_tokens = &out`, `observed_at` from `time` (epoch ms → UTC RFC3339). If a preceding `turn.prompt` or `tools.settled` timestamp `t0` exists in the current turn with `time > t0`, compute `tps = round1(float64(out) / (float64(time - t0) / 1000.0))` when `out > 0`.
     - On `token_counting.turn_recorded` or `token_counting.measured`: if `tokens > 0`, update `used_tokens = tokens` and `observed_at` from `time` (epoch ms → UTC RFC3339), preserving the same turn's `model`, `output_tokens`, and `tps` from the paired `usage.record`.

5. **`copilot`** (`reader: copilot`, `${COPILOT_HOME:-~/.copilot}/session-state/<uuid>/events.jsonl`):
   - Also add `copilotReader` to `src/internal/chats/` and `chat.locate: { reader: copilot }` in `src/internal/clis/shipped/copilot.yaml`:
     - `Locate`: verifies `<root>/session-state/<id>/events.jsonl` exists as a regular file.
     - `Describe` / `cwd`: reads `cwd` from sibling `workspace.yaml` (or `session.start` event in `events.jsonl`) so `gig chat ls` and `gig chat path copilot:<id>` work identically to the other file readers.
   - For `gig chat stats`:
     - Scan `events.jsonl` for the latest `type == "session.usage_record"` with `data.usage`:
       - `used_tokens = data.usage.inputTokens + data.usage.outputTokens` (require `> 0`).
       - `out = data.usage.outputTokens + data.usage.reasoningTokens`; `output_tokens = &out`.
       - `capacity_tokens = &data.usage.maxPromptTokens` (when `> 0`).
       - `model` from `data.usage.model`.
       - `observed_at` from top-level `timestamp` (UTC RFC3339).
       - `tps`: when `out > 0` and `data.usage.duration > 0`:
         - If `data.usage.timeToFirstTokenMs > 0` and `float64(data.usage.duration) > data.usage.timeToFirstTokenMs`: `genSec = (float64(data.usage.duration) - data.usage.timeToFirstTokenMs) / 1000.0` → `tps = round1(float64(out) / genSec)`.
         - Else: `tps = round1(float64(out) / (float64(data.usage.duration) / 1000.0))`.

6. **`agy` and `gemini`** (`reader: agy` and `reader: gemini`):
   - Scan JSONL entries for the latest `type == "PLANNER_RESPONSE"` (or assistant turn entry carrying `input_tokens` / `tokens`):
     - `used_tokens = input_tokens + cache_read_tokens + output_tokens` (require `> 0`).
     - `out = output_tokens`; `output_tokens = &out`.
     - `model` from `model`.
     - `observed_at` from `created_at` / `timestamp` (UTC RFC3339).
     - `tps`: `null`.

7. **`opencode`** (`export` reader, sanitized JSON from `opencode session export --sanitize -- <id>`):
   - Parse the exported JSON document (`{"info": ..., "messages": [...]}`):
     - Find the latest message in `messages` with `type == "assistant"` and `tokens != nil`:
       - `used_tokens = tokens.input + tokens.cache.read + tokens.cache.write + tokens.output + tokens.reasoning` (require `> 0`).
       - `out = tokens.output + tokens.reasoning`; `output_tokens = &out`.
       - `model` from `message.model.id` (or `<providerID>/<id>` when `providerID` is non-empty and `id != "auto"`), falling back to top-level `info.model.id`.
       - `observed_at` from `message.time.completed` (or `message.time.created` / `info.time.updated`, epoch ms → UTC RFC3339).
       - `tps`: when `out > 0` and `message.time.completed > 0`:
         - If `message.time.firstToken > 0` and `message.time.completed > message.time.firstToken`: `tps = round1(float64(out) / (float64(message.time.completed - message.time.firstToken) / 1000.0))`.
         - Else if `message.time.created > 0` and `message.time.completed > message.time.created`: `tps = round1(float64(out) / (float64(message.time.completed - message.time.created) / 1000.0))`.

---

### 3. Model `context_window` Metadata (`src/internal/models/` & `src/internal/clis/`)

1. **`models.Row` & `gig models --json`**:
   - Add `ContextWindow *int `json:"context_window,omitempty"`` (or nullable `*int` serialized as `context_window` on `models.Row`).
   - Populate `ContextWindow` in discovery readers where the source provides it:
     - **`codex` (`src/internal/models/codex.go`)**: read `context_window` (or `max_context_window` when `context_window == 0`) from `codex debug models` JSON.
     - **`kimi` (`src/internal/models/kimi.go`)**: read `max_context_size` integer from each `[models."..."]` table in `~/.kimi-code/config.toml` (extend `parseTOML` in `src/internal/models/toml.go` to capture integer keys or parse positive integer strings).
     - **`pi` (`src/internal/models/pi.go`)**: parse column 2 (`fields[2]`, e.g., `1.0M` → `1000000`, `131.1K` → `131100`, `200K` → `200000`) from `pi --offline --list-models`.
   - Add a built-in fallback lookup (`models.DefaultContextWindow(cli, modelID string) *int`) covering known shipped model families when discovery cache is absent or a source (`claude`, `agy`, `gemini`) does not emit capacities during discovery:
     - `claude` (`opus`, `sonnet`, `haiku`, `claude-*`): `200000`
     - `gemini` / `agy` (`gemini-*`): `1000000`
     - `codex` / `copilot` (`gpt-*`): `258400`
     - `kimi` (`kimi-*`, `*/kimi-*`): `262144`
   - In `models.Merge`, preserve `ContextWindow` from the higher-ranked row, filling from `other.ContextWindow` or `DefaultContextWindow` when nil.
   - In `chats.Stats`, if the transcript did not supply `capacity_tokens` directly and `model != nil`, resolve `capacity_tokens` from the CLI's cached models (`models.ReadCache`) or `DefaultContextWindow(def.Name, *model)`.

---

### 4. Constitution Principle X Amendment (`fab/project/constitution.md`)

Amend Principle X (*Chats Are Located, Never Read Out*) with a minor governance bump (`1.5.0` → `1.6.0`) to clarify that `gig` may also read turn token/model/timing metadata from a located chat for `gig chat stats`, while still NEVER printing, copying, or caching conversation text/prompts/messages:
> *"A reader may read as much of a chat file as it needs to confirm an id, the directory the chat belongs to, and the latest turn's token, model and timing statistics (`gig chat stats`). It MUST NOT print, copy or cache conversation text."*

---

### 5. Verification & PR Evidence

- Write binary-level tests first (Constitution Principle VIII & IX) in `src/cmd/gig/chat_stats_test.go` and unit tests in `src/internal/chats/stats_test.go` and `src/internal/models/` covering:
  - All 8 CLIs (`agy`, `claude`, `codex`, `copilot`, `gemini`, `kimi`, `opencode`, `pi`) with synthetic transcripts containing `ZZCHATSECRETZZ` (asserting the secret marker never appears on stdout/stderr).
  - Compaction/rollback/model-change invalidation (`codex`, `claude`, `pi`).
  - Native `tps` calculation (`copilot`, `opencode`, `kimi`) and `null` when unavailable.
  - `capacity_tokens` resolution from transcript (`codex`, `copilot`), model cache (`kimi`, `pi`, `codex`), and family fallback (`claude`, `agy`, `gemini`).
  - `copilot` chat location in `gig chat path` and `gig chat ls`.
- Update `docs/demos/chats.demo` (or add `docs/demos/chat-stats.demo`) and run `just demo chats --before` to produce Before/After CLI transcript PR evidence.
- Update `src/cmd/gig/skill.md`, `docs/site/skill.md`, `docs/site/clis.md`, and `README.md` per toolkit standards.

## Affected Memory

- `resolution/chats`: (modify) Document `copilot` chat location (`~/.copilot/session-state/<id>/events.jsonl`) and `gig chat stats <cli>:<id>` per-CLI token/timing extraction and invalidation rules.
- `resolution/model-discovery`: (modify) Document `context_window` extraction in `codex`, `kimi`, and `pi` model readers plus family fallback capacities.
- `cli/commands`: (modify) Document `gig chat stats <cli>:<id> [--json]` command, flags, output format, and exit codes.
- `cli/json-envelope`: (modify) Document the `gig chat stats --json` result schema and `context_window` on `gig models --json`.

## Impact

- `src/cmd/gig/chat.go`, `src/cmd/gig/chat_stats_test.go`, `src/cmd/gig/skill.md`
- `src/internal/chats/chats.go`, `src/internal/chats/copilot.go`, `src/internal/chats/stats.go`, `src/internal/chats/stats_test.go`
- `src/internal/clis/definition.go`, `src/internal/clis/shipped/copilot.yaml`
- `src/internal/models/models.go`, `src/internal/models/codex.go`, `src/internal/models/kimi.go`, `src/internal/models/pi.go`, `src/internal/models/toml.go`
- `fab/project/constitution.md`, `docs/demos/chats.demo`, `docs/site/skill.md`, `docs/site/clis.md`, `README.md`

## Open Questions

None. All schema fields, per-CLI extraction rules, and fallback rules were settled in discussion.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Expose `gig chat stats <cli>:<id> [--json]` returning `{chat, cli, id, model, used_tokens, capacity_tokens, output_tokens, tps, observed_at}` in the `schema: 1` envelope. | Discussed and agreed as the cross-repo contract between `gig` (Change 1) and `hexokit` (Change 2a). | S:98 R:90 A:95 D:95 |
| 2 | Certain | Add `copilot` chat location (`~/.copilot/session-state/<id>/events.jsonl`) to `gig` so all 8 shipped CLIs support `gig chat path` and `gig chat stats`. | Verified empirically on disk during discussion; `copilot.yaml` previously lacked `chat.locate`. | S:95 R:95 A:95 D:95 |
| 3 | Certain | Amend Constitution Principle X (minor bump 1.5.0 → 1.6.0) to explicitly permit reading turn token/model/timing metadata for `gig chat stats` while never printing, copying, or caching conversation text. | Aligns Principle X wording with metadata-only stats inspection while preserving the anti-secret guarantee. | S:90 R:90 A:95 D:90 |
| 4 | Confident | Populate `tps` in `gig chat stats` only when the transcript natively records turn/stream duration (`copilot`, `opencode`, `kimi`), and emit `null` otherwise so HexoKit's hook layer can supply step-duration TPS. | Avoids fabricating TPS from completion-only timestamps in `gig`. | S:90 R:90 A:90 D:90 |

4 assumptions (3 certain, 1 confident, 0 tentative, 0 unresolved).
