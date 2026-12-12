# Plan: Chat Stats, Copilot Chat Locator, and Model `context_window` Metadata

**Change**: 261212-1o3y-chat-stats-model-context-window
**Intake**: `intake.md`

## Requirements

### Chats: `gig chat stats <cli>:<id> [--json]`

#### R1: `gig chat stats` command and exit codes
`gig chat stats <cli>:<id>` SHALL locate the chat (the same reference, id-floor, `chat.id` grammar and locator checks as `gig chat path`, in the same order), read the latest valid current-window usage observation and print it. Exit `0` on a measurement; `1` when the chat is not found, the CLI has no chat locator, or the chat holds no valid current-window measurement; `2` for a malformed reference, unknown CLI, or an id failing the hard floor or the CLI's `chat.id` grammar.

- **GIVEN** a located claude chat with an assistant turn carrying usage
- **WHEN** `gig chat stats claude:<id>` runs
- **THEN** exit 0 and one summary line is printed
- **GIVEN** a chat with no assistant turn yet
- **WHEN** `gig chat stats <cli>:<id>` runs
- **THEN** exit 1 with a stderr message and nothing on stdout
- **GIVEN** `gig chat stats claude` (no colon) or `gig chat stats nope:abc`
- **WHEN** the command runs
- **THEN** exit 2

#### R2: JSON envelope and human line
With `--json` the result SHALL be the schema-1 envelope whose `result` has `chat, cli, id, model, used_tokens, capacity_tokens, output_tokens, tps, observed_at` (`model`, `capacity_tokens`, `output_tokens`, `tps` null when unknown). Without `--json` one line SHALL be printed: `<chat>  <used>[/<capacity> (<pct>%)]  out=<n>  model=<m>  <observed_at>` with `/capacity (%)` omitted when capacity is null, `out=` omitted when output is null, `model=` omitted when model is null, and `tps=<tps>` added when non-null. Percent is `used/capacity*100` to one decimal.

- **GIVEN** used 87379, capacity 1000000, output 758, model gemini-4-argon
- **WHEN** the human line is rendered
- **THEN** it reads `pi:<id>  87379/1000000 (8.7%)  out=758  model=gemini-4-argon  <ts>`

#### R3: Metadata only, never content
Stats readers SHALL read only a bounded tail of the located file (last 2 MiB of a JSONL file; the whole sanitized export for opencode) and extract only numeric token/timing fields, the model identifier and timestamps. They MUST NOT print, copy, cache or log conversation text. A partial first line produced by the tail cut SHALL be discarded.

- **GIVEN** a transcript whose message content holds `ZZCHATSECRETZZ`
- **WHEN** `gig chat stats <cli>:<id>` runs in text or JSON mode
- **THEN** neither stdout nor stderr contains the marker

#### R4: Per-CLI extraction and invalidation
Each CLI SHALL be read as follows. `used_tokens` is always the current context occupancy of the latest request, never a session total.
- **codex**: latest `event_msg`/`token_count` → `info.last_token_usage.total_tokens` (used), `output_tokens + reasoning_output_tokens` (out), `info.model_context_window` (capacity, `> 0`); model from the latest `turn_context.payload.model`; a repeated cumulative `total_token_usage.total_tokens` does not refresh `observed_at`. Invalidated by `turn_context` model switch, an `event_msg` of `task_started`/`turn_started`/`context_compacted`/`thread_rolled_back`, or a top-level `compacted` record after the last `token_count`.
- **claude**: latest non-sidechain `assistant` entry with `message.usage` → `input_tokens + cache_read_input_tokens + cache_creation_input_tokens + output_tokens` (used), `output_tokens` (out), `message.model` (not `<synthetic>`), top-level `timestamp`. Invalidated by `type: summary` or `system`/`compact_boundary`.
- **pi**: latest assistant `message` with `usage` → `totalTokens` (fallback `input + cacheRead + cacheWrite + output`), `output` (out), `provider/model`, `timestamp`; `tps` from `durationMs`. Invalidated by `compaction` or `model_change`.
- **kimi**: `usage.record` → `inputOther + inputCacheRead + inputCacheCreation + output` (used), `output`, model, `time` (epoch ms); `tps` from the preceding `turn.prompt`/`tools.settled` `time`; a later `token_counting.turn_recorded`/`measured` with `tokens > 0` overrides `used_tokens` and `observed_at` only.
- **copilot**: latest `session.usage_record` → `inputTokens + outputTokens` (used), `outputTokens + reasoningTokens` (out), `maxPromptTokens` (capacity), `model`, `timestamp`; `tps` from `duration`/`timeToFirstTokenMs`.
- **agy / gemini**: latest `PLANNER_RESPONSE` (agy) with `input_tokens + cache_read_tokens + output_tokens`; latest `type: gemini` record with `tokens` (gemini) with `tokens.total` (fallback sum). `tps` null.
- **opencode**: latest assistant message in the sanitized export with `tokens` → `input + cache.read + cache.write + output + reasoning` (used), `output + reasoning` (out), model (`providerID/id` when provider is set and id is not `auto`, falling back to `info.model.id`), `time.completed` (fallback `created`, `info.time.updated`); `tps` from `firstToken`/`created` to `completed`.

- **GIVEN** a codex rollout whose last `token_count` is followed by `context_compacted`
- **WHEN** stats runs
- **THEN** exit 1 (no current-window measurement)
- **GIVEN** a claude chat whose newest assistant entry is a sidechain
- **WHEN** stats runs
- **THEN** the sidechain entry is ignored in favour of the latest main-chain entry

#### R5: Native `tps` only
`tps` SHALL be set only when the transcript natively records generation timing (copilot, opencode, kimi, pi `durationMs`), rounded to one decimal (`math.Round(v*10)/10`), and only when `out > 0` and the elapsed time `> 0`; otherwise null (claude, codex, agy, gemini).

- **GIVEN** a copilot usage record with `outputTokens 100`, `duration 5000`, `timeToFirstTokenMs 1000`
- **WHEN** stats runs
- **THEN** `tps` is `25.0`

#### R6: Capacity resolution
`capacity_tokens` SHALL come from the transcript when it reports one; otherwise, when `model` is known, from the CLI's cached model rows (`models.Known`), then `models.DefaultContextWindow`; otherwise null.

- **GIVEN** a kimi chat naming `kimi-for-coding` with a model cache row carrying `context_window 262144`
- **WHEN** stats runs
- **THEN** `capacity_tokens` is 262144
- **GIVEN** a claude chat naming `claude-opus-4-5` and no cache
- **WHEN** stats runs
- **THEN** `capacity_tokens` is 200000

### Chats: copilot locator

#### R7: Copilot chat reader
A `copilot` chat reader SHALL be registered (`chat.locate: { reader: copilot }` in `copilot.yaml`; `clis.ChatReaderCopilot`). Its root is `${COPILOT_HOME:-~/.copilot}`; `Locate` verifies `<root>/session-state/<id>/events.jsonl` is a regular file; `Scan`/`Describe` list `session-state/<uuid>/events.jsonl` and read `cwd` from the sibling `workspace.yaml` (falling back to the `session.start` event's `data.context.cwd`). The id grammar is a UUID, case-insensitive, and passes the hard floor.

- **GIVEN** `~/.copilot/session-state/<uuid>/events.jsonl` with `workspace.yaml` `cwd: /work`
- **WHEN** `gig chat path copilot:<uuid>` and `gig chat ls --cli copilot --cwd /work` run
- **THEN** the path is printed and the row carries `cwd /work`

### Models: `context_window`

#### R8: `context_window` on model rows
`models.Row` SHALL gain `ContextWindow *int` (`json:"context_window,omitempty"`) so `gig models --json` carries it when known. Discovery SHALL populate it: codex from `context_window` (falling back to `max_context_window` when `0`/absent), kimi from each `[models."…"]` table's `max_context_size`, pi from the `context` column parsed (`1.0M` → 1000000, `131.1K` → 131100, `200K` → 200000, plain integers as is).

- **GIVEN** `codex debug models` reports `context_window 500000`
- **WHEN** discovery runs
- **THEN** the row has `context_window` 500000
- **GIVEN** pi lists `1.0M` for a model
- **WHEN** discovery runs
- **THEN** `context_window` is 1000000

#### R9: Family fallback and merge
`models.DefaultContextWindow(cli, modelID) *int` SHALL return built-in family capacities (claude: `opus`/`sonnet`/`haiku`/`claude-*` 200000; gemini and agy: `gemini-*` 1000000; codex and copilot: `gpt-*` 258400; kimi: `kimi-*` 262144), matching on the id after any `provider/` prefix, and nil otherwise. `Merge` SHALL preserve the higher-ranked row's `ContextWindow`, filling from the other row when nil; it SHALL NOT invent a value from the family table (so `context_window` stays absent from rows whose source reported none).

- **GIVEN** a tool row without context window and a definition row with one
- **WHEN** merged
- **THEN** the merged row has the value

### Governance

#### R10: Constitution Principle X amendment
Principle X SHALL permit reading a chat's latest-turn token, model and timing statistics (`gig chat stats`) while still forbidding printing, copying or caching conversation text. Version `1.7.1 → 1.8.0` with a dated governance comment.

- **GIVEN** the amended constitution
- **WHEN** read
- **THEN** Principle X names the statistics allowance and the version is 1.8.0

### Non-Goals

- No new `models` cache entries for claude/agy/gemini capacities — the static family table is the fallback only.
- No streaming/watch mode and no aggregation across turns; `gig chat stats` reports the single latest measurement.

### Design Decisions

#### Stats readers are bounded-tail parsers keyed by reader name
**Decision**: One small parser function per CLI in `src/internal/chats/stats_*.go`, selected by the definition's `chat.locate.reader` (or the export path for opencode), each returning a `measurement` that `ReadStats` completes with capacity resolution.
**Why**: Constitution V (readers keyed by definition, not name sprinkling) and the code-quality ban on god functions.
**Rejected**: A single generic JSON walker — schemas differ too much per CLI to stay readable.
*Introduced by*: 261212-1o3y-chat-stats-model-context-window

## Tasks

### Phase 1: Setup and Failing Tests (committed before implementation)

- [x] T001 Amend `fab/project/constitution.md` Principle X, bump to 1.8.0, add the dated governance comment <!-- R10 -->
- [x] T002 [P] Write failing model tests: `src/internal/models/context_window_test.go` (codex, kimi, pi readers, `DefaultContextWindow`, `ContextWindowFor`, `Merge` preservation) and extend `src/internal/models/toml_test.go` for integer keys <!-- R8 R9 -->
- [x] T003 [P] Write failing copilot reader tests in `src/internal/clis/chat_test.go` (reader known) and `src/cmd/gig/chat_copilot_test.go` (path, ls, cwd from workspace.yaml and session.start fallback); update the three tests that assert copilot has no locator (`src/cmd/gig/chat_test.go`, `src/cmd/gig/chat_rework_test.go`) <!-- R7 -->
- [x] T004 [P] Write failing parser unit tests in `src/internal/chats/stats_test.go` for all 8 CLIs, invalidation, tail cut, tps math and `ZZCHATSECRETZZ`-free errors <!-- R3 R4 R5 -->
- [x] T005 [P] Write failing binary tests in `src/cmd/gig/chat_stats_test.go`: all 8 CLIs, exit codes 0/1/2, JSON envelope, human line, capacity resolution (transcript, cache, family fallback), marker never on stdout/stderr <!-- R1 R2 R3 R6 -->
- [x] T006 Commit the tests (`test:` commit) before any implementation <!-- R1 -->

### Phase 2: Core Implementation

- [x] T007 Add `ChatReaderCopilot` to `src/internal/clis/raw.go` (`ChatLocateReaders`), add `chat.locate: { reader: copilot }` and chat comment to `src/internal/clis/shipped/copilot.yaml` <!-- R7 -->
- [x] T008 Implement `copilotReader` in `src/internal/chats/copilot.go`, register it in `fileReaders` and `readerRoot` in `src/internal/chats/chats.go` <!-- R7 -->
- [x] T009 Add `ContextWindow` to `models.Row`, preserve it in `mergePair`, read integers in `src/internal/models/toml.go`, populate from `src/internal/models/codex.go`, `kimi.go`, `pi.go` (with `parsePiContext`) <!-- R8 -->
- [x] T010 Add `src/internal/models/context_window.go`: `DefaultContextWindow`, `ContextWindowFor(def, model)` (cache rows then family fallback) <!-- R9 R6 -->
- [x] T011 Add `src/internal/chats/stats.go` (`Stats`, `ErrNoMeasurement`, `ReadStats`, bounded tail reader, capacity resolution, rounding helper) <!-- R3 R6 -->
- [x] T012 [P] Add per-CLI parsers: `src/internal/chats/stats_codex.go`, `stats_claude.go`, `stats_pi.go`, `stats_kimi.go`, `stats_copilot.go`, `stats_gemini.go` (agy + gemini), `stats_opencode.go` <!-- R4 R5 -->

### Phase 3: Integration & Edge Cases

- [x] T013 Add `chatStatsCmd` to `src/cmd/gig/chat.go` (checks in `chat path` order; exit 1 for `ErrNoMeasurement`/no locator) and the renderer `render.ChatStats` in `src/internal/render/`; add completion via `completeChatReferences` <!-- R1 R2 -->
- [x] T014 Run `go vet ./...` and `just test` until green; confirm no `ZZCHATSECRETZZ` on stdout/stderr in any stats test <!-- R3 -->

### Phase 4: Polish

- [x] T015 Update `docs/site/skill.md` and run `just sync-skill` (so `src/cmd/gig/skill.md` matches); update `docs/site/clis.md` and `README.md`; check against `shll standards` when available <!-- R1 R7 R8 -->
- [x] T016 Add `docs/demos/chat-stats.demo` (fake transcripts under the rig's temporary HOME) for PR evidence <!-- R1 R2 -->
- [x] T017 Commit the implementation (`feat:` commit) <!-- R1 -->

## Execution Order

- T006 (commit tests) blocks T007–T017.
- T008 depends on T007; T010 depends on T009; T011 depends on T010; T012 depends on T011; T013 depends on T011/T012.

## Acceptance

### Functional Completeness

- [x] A-001 R1: `gig chat stats <cli>:<id>` exists with the `chat path` check order and exit codes 0/1/2
- [x] A-002 R2: `--json` returns the schema-1 envelope with all nine result fields; the human line matches the specified format
- [x] A-003 R3: Only numeric/model/timestamp fields are extracted, from a bounded tail; the marker never reaches stdout/stderr
- [x] A-004 R4: All 8 CLIs are read per the extraction and invalidation rules
- [x] A-005 R5: `tps` is native-only and rounded to one decimal
- [x] A-006 R6: Capacity resolves transcript → cache → family fallback → null
- [x] A-007 R7: Copilot chats locate, list and describe (cwd) through the file-reader machinery
- [x] A-008 R8: `context_window` appears on `models.Row`/`gig models --json` from codex, kimi and pi discovery
- [x] A-009 R9: `DefaultContextWindow` covers the families and `Merge` preserves the value without inventing one
- [x] A-010 R10: Constitution Principle X is amended and the version is 1.8.0

### Behavioral Correctness

- [x] A-011 R7: Tests that asserted copilot has no chat locator now describe the new behavior
- [x] A-012 R4: Compaction/rollback/model-change after the last measurement yields exit 1 for codex, claude and pi

### Scenario Coverage

- [x] A-013 R5: Tests cover copilot, opencode, kimi and pi `tps` and a null case
- [x] A-014 R6: Tests cover capacity from the transcript (codex, copilot), the model cache (kimi, pi, codex) and family fallback (claude, agy, gemini)

### Edge Cases & Error Handling

- [x] A-015 R1: A malformed reference, unknown CLI, bad id, no locator and a chat with no measurement map to exit 2, 2, 2, 1 and 1
- [x] A-016 R3: A tail cut mid-line does not break parsing

### Code Quality

- [x] A-017 Pattern consistency: New code follows the naming and structure of neighboring `chats`/`models` code; `src/cmd/gig` stays thin
- [x] A-018 No unnecessary duplication: Existing locate/envelope/exit-code helpers are reused
- [x] A-019 No god functions: Each CLI parser is a small separate function (under 50 lines)
- [x] A-020 No magic numbers: tail size, rounding and family capacities are named constants

### Security

- [x] A-021 R3: Stats never prints, copies, caches or logs chat text; error messages never echo transcript content

## Notes

- Check items as you review: `- [x]`

## Deletion Candidates

None — this change adds new functionality without making existing code redundant (the `chat path` reference checks it duplicated were already folded into `resolveChatReference`)

## Deferred Findings

- should-fix — `src/internal/models/context_window.go:28-37` — `DefaultContextWindow` gates family capacities on hard-coded CLI names (`cli == "claude"`, `"gemini"`/`"agy"`, …), a per-CLI code path in tension with Constitution V; a user CLI that `extends: claude` under another name, or opencode/pi naming the same families (`anthropic/claude-…`, `google/gemini-…`), gets no fallback. Matching on the model family alone (after the `provider/` strip already done) would cover them
- should-fix — `src/cmd/gig/complete_test.go:50` — the completion expectation that now includes `copilot:` was changed in the `feat:` commit rather than the `test:` commit (Constitution IX: tests stating new behavior are committed before the code)

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Constitution bump is `1.7.1 → 1.8.0` (the intake said 1.5.0 → 1.6.0, now stale); dated governance comment in the existing style | The sequencer found the file at 1.7.1; a Principle X amendment is a minor bump | S:95 R:90 A:95 D:95 |
| 2 | Certain | `pi` is an already-shipped CLI (reader and yaml exist); only `copilot` lacks `chat.locate` | Verified in `src/internal/chats/pi.go` and `shipped/pi.yaml` | S:95 R:95 A:95 D:95 |
| 3 | Confident | pi `out` is `message.usage.output` alone, not `output + reasoning`; the `totalTokens` fallback is `input + cacheRead + cacheWrite + output` | On-disk pi transcripts (244 assistant messages) show `totalTokens == input+cacheRead+cacheWrite+output` every time, so `reasoning` is a subset of `output`; the intake's formula would double count | S:85 R:90 A:85 D:80 |
| 4 | Confident | pi `tps` is computed from `message.durationMs` (`output / (durationMs/1000)`) when both are `> 0`, not null | pi records `durationMs` natively, and the contract's rule is native timing only; it includes request latency so it is a lower bound | S:70 R:90 A:75 D:70 |
| 5 | Confident | pi `model_change` invalidation reads `type == "model_change"` records; the new model appears as `modelId`/`provider` on that record, but an assistant message always carries its own `model`, so only the invalidation is used | Verified against an on-disk model_change record | S:80 R:90 A:85 D:85 |
| 6 | Confident | gemini (no transcript on this machine) is read from the gemini-cli chat-recording shape: records with `type == "gemini"` and `tokens {input, output, cached, thoughts, tool, total}`, `model`, `timestamp`; `used = tokens.total` (fallback `input+output+thoughts+tool`), `out = output + thoughts`. agy reads `PLANNER_RESPONSE` per the intake and verified on-disk shape | Intake lumps gemini with agy's flat fields, which gemini does not use; no real gemini transcript to verify, so both shapes are accepted by one reader keyed on which fields exist | S:55 R:85 A:60 D:65 |
| 7 | Confident | opencode export accepts an assistant message either at `messages[].{type,tokens,model,time}` (intake) or wrapped as `messages[].info`; `session_message` rows on disk confirm `tokens`, `model {id, providerID}` and `time {created, firstToken, completed}` field names | Export document shape is not on disk (no sessions listed), the row `data` shape is | S:70 R:90 A:75 D:70 |
| 8 | Confident | The tail bound is 2 MiB; a partial first line after a seek is dropped; a transcript larger than the bound whose only measurement sits earlier reads as no measurement (exit 1) | Matches the intake's "e.g. last 2 MiB" and keeps reads bounded | S:75 R:85 A:80 D:80 |
| 9 | Confident | Copilot `tps` follows the intake formula literally (`duration` minus `timeToFirstTokenMs`) | Intake settled the formula; very small outputs give a noisy but valid number | S:85 R:90 A:85 D:75 |
| 10 | Confident | `context_window` is not invented by `Merge` from the family table; `ContextWindowFor(def, model)` applies cache then family at stats time | Keeps `gig models --json` limited to what a source reported, while stats still gets a denominator | S:75 R:85 A:80 D:70 |
| 11 | Tentative | Model-name matching for capacity strips a `provider/` prefix and compares case-insensitively before the family patterns | Transcripts record `provider/model` for pi and opencode while cache rows use the same form, but agy/gemini/claude record bare ids | S:65 R:90 A:70 D:60 |
| 12 | Confident | `gig chat stats` takes the model-capacity lookup as a function from `cmd/gig` (`chats.ReadStats(def, id, models.ContextWindowFor)`), so `internal/chats` does not import `internal/models` | The existing architecture test allows only the models command to import the models package (the resolve path must not touch the cache); the command is the wiring point | S:85 R:90 A:90 D:80 |
| 13 | Tentative | An opencode message model id of `auto` reads as no model, falling back to `info.model.id` (else null) rather than reporting `auto`/`provider/auto` | The intake only says `<providerID>/<id>` is used when `id != "auto"` and falls back to `info.model.id` otherwise; `auto` names no real model for capacity lookups | S:60 R:90 A:65 D:60 |

13 assumptions (2 certain, 9 confident, 2 tentative).
