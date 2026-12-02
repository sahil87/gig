# Plan: `gig models` — model discovery with a cache (plan step G5)

**Change**: 261202-51oe-gig-models-discovery-cache
**Intake**: `intake.md`

## Requirements

### Resolution: the `discover` key in CLI definitions

#### R1: Definitions declare discovery as data
A CLI definition file MAY carry `discover:` with exactly one of `reader` (one of `claude`, `codex`, `kimi`) or `argv` (a non-empty list whose first element is non-empty), or `{}` meaning "no discovery". Validation SHALL refuse: both keys set; an unknown reader (`discover.reader "x" is not a known reader (known: claude, codex, kimi)`); an empty `argv` or empty first element; any `{…}` token in `argv`. An invalid user file SHALL be skipped with a warning (existing fail-open behavior). Unknown keys under `discover` are errors (strict decode).

- **GIVEN** a user file `clis/x.yaml` with `discover: { reader: codex, argv: [a] }`
- **WHEN** `gig clis` runs
- **THEN** `x` is not listed and a warning names the file and the problem

#### R2: `discover` is inherited through `extends`, replaced whole
When a definition has no `discover` key it SHALL inherit its parent's; when present (even `{}`), it SHALL replace the parent's entirely.

- **GIVEN** `clis/codex2.yaml` with `extends: codex` and no `discover`
- **WHEN** `gig clis show codex2 --json` runs
- **THEN** `result.discover` is `{"reader": "codex"}`
- **AND** a child with `discover: {}` shows no `discover` and has no discovery

#### R3: Shipped definitions declare their readers
Shipped `claude.yaml`, `codex.yaml` and `kimi.yaml` SHALL carry `discover: { reader: claude|codex|kimi }` respectively; `agy.yaml` SHALL carry none. `gig clis show` (human YAML and `--json`) SHALL print `discover` when set and omit it otherwise; `gig clis` list output is unchanged.

- **GIVEN** the shipped set
- **WHEN** `gig clis show claude --json` runs
- **THEN** `result.discover` is `{"reader": "claude"}`; `gig clis show agy --json` has no `discover`

### Discovery: readers, merge, bounded runs

#### R4: Built-in readers port fab-kit's behavior
The `claude`, `codex` and `kimi` readers SHALL reproduce fab-kit `src/go/fab/internal/agentmodels` behavior, keyed by the reader name (never the CLI name):
- `claude`: directory `$CLAUDE_CONFIG_DIR` else `$HOME/.claude`; `settings.json` overlaid by `settings.local.json` (`model`, `modelPicker`); aliases `opus`, `sonnet`, `haiku`, `fable` (source `alias`) unless `modelPicker.replaceBuiltInOptions`; each `modelPicker.options[]` `{model, label}` (source `tool`); default = effective `model`; a missing file is not an error, a malformed one is.
- `codex`: run `codex debug models` (bounded, R6); keep `models[]` with `visibility == "list"` and non-empty `slug` → id `slug`, label `display_name`, efforts `supported_reasoning_levels[].effort` (source `tool`); default = top-level `model` of `$CODEX_HOME/config.toml` else `$HOME/.codex/config.toml` (missing file → no default).
- `kimi`: `$HOME/.kimi-code/config.toml` (missing → no rows, no error); each non-array table `[models.<name>]` (quoted names unquoted) → id `<name>`, label `display_name`, efforts `support_efforts` (source `tool`); default = top-level `default_model`.
The minimal TOML reader SHALL be ported (no new dependency).

- **GIVEN** a fake `codex` on `PATH` printing fab's `testdata/codex-models.json` and a `config.toml` with `model = "gpt-x"`
- **WHEN** the codex reader runs
- **THEN** only `visibility: list` models are returned, with their efforts, and the default is `gpt-x`

#### R5: The `argv` reader runs a command printing gig's model JSON
`discover.argv` SHALL be executed directly (no shell), with the caller's environment and working directory, bounded per R6. Stdout SHALL be a JSON array of objects `{id, label?, efforts?, default?}`; rows with an empty `id` are dropped; the first `default: true` wins and later ones are cleared. Non-zero exit, non-array or invalid JSON is a failure.

- **GIVEN** an argv script printing `[{"id":"m1","default":true},{"id":"m2","default":true},{"id":""}]`
- **WHEN** discovery runs
- **THEN** rows are `m1` (default) and `m2` (not default)

#### R6: Process discovery is bounded and concurrent
Each process-based discovery (the `codex` reader and `argv`) SHALL be limited to 3 s (named constant), killing the child's whole process group on expiry and bounding pipe draining (`WaitDelay`); a timeout fails with `timed out after 3s`. Discoveries for different CLIs in one `gig models` call SHALL run concurrently. The process-group helper SHALL be shared with `internal/hooks` rather than duplicated.

- **GIVEN** CLI `b` whose argv sleeps 10 s and CLI `c` that answers
- **WHEN** `gig models --json` runs
- **THEN** it returns in under ~5 s with `c`'s models and a timeout warning for `b`

#### R7: Discovered and definition models are merged
Per CLI, the shown models SHALL be: discovered rows, plus one row per unique non-empty `model` in the definition's `roles:` (sorted, source `definition`), merged by id with rank `tool > alias > definition` (higher rank wins; empty label/efforts filled from the other). A reader default id not among the rows SHALL be added as a `tool` row; `default` is true only on that id. Normalization: `label` defaults to the id; `efforts` is the row's discovered set when non-empty, else the definition's `can.effort`, else `[]`. No reserved `tool-default` row. Order: discovered rows in reader order, then definition-only rows sorted.

- **GIVEN** codex discovery returning `gpt-6.2-sol` (default) and the shipped codex definition naming `gpt-6-astra`, `gpt-5.6-sol`, `gpt-5.6-luna`
- **WHEN** models are merged
- **THEN** `gpt-6.2-sol` (tool, default) comes first, then the three definition models (source `definition`, efforts from `can.effort`) sorted
- **AND** a claude alias row `opus` has efforts `low, medium, high, xhigh, max` from claude's `can.effort`

### Discovery: the cache

#### R8: Cache location honors `$XDG_STATE_HOME`
The cache SHALL live at `$XDG_STATE_HOME/gig/models/<cli>.json` when `XDG_STATE_HOME` is set and absolute, else `$HOME/.local/state/gig/models/<cli>.json`. It is the only XDG variable gig reads; the config root stays `$HOME/.config/gig`.

- **GIVEN** `XDG_STATE_HOME` unset (or relative)
- **WHEN** `gig models x` discovers successfully
- **THEN** `$HOME/.local/state/gig/models/x.json` exists

#### R9: Entries are fresh for 24 h and tied to the discover spec
A cache file SHALL hold `{"schema":1,"cli","fetched_at" (RFC3339 UTC),"discover" (the spec),"default","models" (raw discovered rows)}`, written atomically. An entry is fresh when `now − fetched_at < 24h` (named constant) and its `discover` equals the definition's current spec; a fresh entry SHALL be served without running discovery (`from: cache`); otherwise discovery runs. Merge (R7) happens on every read, so definition edits appear without refresh.

- **GIVEN** a fresh entry for `x`
- **WHEN** `gig models x --json` runs
- **THEN** the discovery script is not invoked and `from` is `cache`
- **AND** an entry 25 h old, or one whose stored spec differs, is re-discovered

#### R10: `--refresh` re-runs discovery
`--refresh` SHALL ignore freshness for the requested CLIs, run discovery and, on success, replace the entry. CLIs without `discover` are unaffected.

- **GIVEN** a fresh entry for `x`
- **WHEN** `gig models x --refresh` runs
- **THEN** discovery runs once and the entry's `fetched_at` is updated

#### R11: Failures are never cached and fall back
Only a successful discovery SHALL write the cache. A reader error is a failure even when rows came back (those rows are still shown for this call, with the warning, uncached). On failure: an existing entry with the same spec (expired) SHALL be served as `from: stale-cache` with warning `<cli>: model discovery failed: <err>; using models cached at <fetched_at>`; otherwise definition models are shown (`from: definition`) with warning `<cli>: model discovery failed: <err>; showing the models in its definition`. A corrupt/unreadable entry is a miss with a warning; an unwritable cache gives a warning but the answer is still returned.

- **GIVEN** an expired entry for `x` and a discovery script exiting 1
- **WHEN** `gig models x --json` runs
- **THEN** `from` is `stale-cache`, the cached models are shown, there is one warning and the entry is unchanged

### CLI: `gig models`

#### R12: Command surface and output
`gig models [cli] [--json] [--refresh]`: no argument → every definition in `gig clis` order (sorted by name); `<cli>` → that one; unknown CLI → exit 1 with the message `gig who --cli` uses; more than one positional or a bad flag → exit 2. JSON `result` SHALL be an array (no `sources`) of `{cli, discovery: <reader>|"command"|"none", from: "discovered"|"cache"|"stale-cache"|"definition", fetched_at? (when from is discovered/cache/stale-cache), models: [{id, label, efforts, default, source: "tool"|"alias"|"definition"}]}`. Warnings go to stderr and the envelope's `warnings`. Human output SHALL be an aligned table with a header row `CLI MODEL LABEL EFFORTS SOURCE` (efforts comma-joined, `-` when none) with the default model marked. `Short`, `Long` (cache location, 24 h lifetime, `--refresh`, never used by who/start/run, exit codes) and `Example` follow the toolkit help standard.

- **GIVEN** the shipped set and no cache
- **WHEN** `gig models agy --json` runs
- **THEN** exit 0, one entry with `discovery: none`, `from: definition`, the agy definition models, no warnings

#### R13: Exit 1 only when no requested CLI answered
A CLI *answered* when `from` is `discovered`, `cache` or `stale-cache`, or it has no `discover`. Exit SHALL be 0 when at least one requested CLI answered; failed CLIs appear with definition models and a warning. When none answered, exit 1 with a message naming the CLI(s) and error; with `--json` the error envelope is printed on stdout as well as the message on stderr.

- **GIVEN** CLI `a` whose discovery fails and no cache
- **WHEN** `gig models a --json` runs
- **THEN** exit 1 and stdout is `{"schema":1,"error":{"code":"operational",…}}`
- **AND** `gig models --json` (with other CLIs answering) exits 0 with `a` at `from: definition` and a warning

#### R14: `who`, `start` and `run` never discover or touch the cache
`who`, `start`, `run` (and every command other than `gig models`) SHALL NOT run discovery, call into the models package, or read or create anything under the state dir.

- **GIVEN** a user CLI whose `discover.argv` writes a marker file, and a corrupt `models/<cli>.json` under `XDG_STATE_HOME`
- **WHEN** `gig who --cli <it>`, `gig start --cli <it>` and `gig run --cli <it>` run
- **THEN** the marker never appears, the state dir is unchanged, and no cache warning is printed
- **AND** `gig models <it>` does create the marker (the probe works)

### Docs

#### R15: Docs, skill and help describe `gig models`
Root help `Long` SHALL mention `models` and no longer say discovery is not implemented. `docs/site/skill.md` SHALL describe `gig models` and the `discover` key and drop "`gig models` does not exist yet", within the existing line budget, synced to `src/cmd/gig/skill.md`. `README.md` SHALL list the command instead of "Still to come". Help-dump expectations SHALL include `models`.

- **GIVEN** the built binary
- **WHEN** `gig --help` and `gig help-dump` run
- **THEN** `models` is listed and the skill-equality and line-budget tests pass

### Non-Goals

- Using discovery to validate `--model` or preset `model` values — resolution never consults discovery (R14)
- Discovery for `agy` — fab had none
- A cache-clearing command — the state dir is droppable; `--refresh` covers re-discovery

### Design Decisions

#### Discovery is declared in the CLI definition
**Decision**: An optional `discover: {reader: <name>} | {argv: [...]}` key selects a built-in reader or a command; inherited through `extends`.
**Why**: Constitution V (agent CLIs are data); a definition extending codex inherits discovery; users can add discovery for their own CLIs.
**Rejected**: fab's switch on CLI name (per-CLI code path, no inheritance, not user-extensible); argv only (claude and kimi have no listing command).
*Introduced by*: 261202-51oe-gig-models-discovery-cache

#### A 24-hour cache keyed by the discover spec
**Decision**: Per-CLI cache files of raw discovery output, fresh for 24 h and only while the stored `discover` spec matches; failures never cached; stale entries served on failure.
**Why**: Settings pages call often; discovery is slow and fallible; 24 h picks up CLI upgrades within a day; raw storage lets definition edits show immediately.
**Rejected**: No expiry (new models hidden until refresh); 7 days (too slow to notice upgrades).
*Introduced by*: 261202-51oe-gig-models-discovery-cache

#### Exit 1 only when nothing answered
**Decision**: `gig models` exits 0 when any requested CLI answered; failed CLIs show definition models with a warning; exit 1 only when none answered.
**Why**: Follows the Brief ("never a non-zero exit when any CLI succeeded") while still failing a single-CLI request that cannot be answered.
**Rejected**: Always exit 0 (hides a broken single-CLI request).
*Introduced by*: 261202-51oe-gig-models-discovery-cache

## Tasks

### Phase 1: Tests first (one `test:` commit before any implementation)

- [x] T001 Write failing command tests in new `src/cmd/gig/models_test.go` using the `run`/`runEnv`/`opts` helpers in `src/cmd/gig/main_test.go` (extend `opts` with an env slot for `XDG_STATE_HOME` if needed). Fake discovery via user CLI definitions (`writeCLI`) with `discover: {argv: [<temp #!/bin/sh script>]}` that increment a counter file, print canned JSON, `exit 1`, or `sleep 10`. Cover: miss then hit (counter 1, `from: discovered` then `cache`, file under `$XDG_STATE_HOME/gig/models/`); expiry (hand-written entry 25 h old re-discovered, 23 h served); spec change is a miss; `--refresh` re-runs and rewrites; default dir `$HOME/.local/state/gig/models/` with `XDG_STATE_HOME` unset and with it relative; one failing + one slow + one good CLI → exit 0, warnings, definition models for failed ones, elapsed < 5 s; stale-cache on failure; failures not cached; shipped `agy` → `discovery: none`, `from: definition`, no warning; merge (definition models appended with source `definition`, efforts from `can.effort`, default marking); `gig models a` alone failing → exit 1 and `--json` error envelope; unknown CLI exit 1; two positionals exit 2; human table header `CLI MODEL LABEL EFFORTS SOURCE` <!-- R5 R6 R7 R8 R9 R10 R11 R12 R13 -->
- [x] T002 Write the no-discovery-on-resolve binary test in `src/cmd/gig/models_test.go`: a user CLI with a marker-writing `discover.argv` plus fake agent start/run scripts (reuse the fake-agent pattern from `src/cmd/gig/launch_test.go`), a corrupt `models/<cli>.json` under a temp `XDG_STATE_HOME`; assert `gig who --cli`, `gig start --cli`, `gig run --cli` never create the marker, leave the state dir unchanged, print no cache warning; and that `gig models <cli>` does create the marker <!-- R14 -->
- [x] T003 Write failing `discover` definition tests: in `src/internal/clis/load_test.go` (both keys, unknown reader, empty argv, empty first element, placeholder in argv, unknown key under discover → file skipped with warning; `extends` inheritance; `discover: {}` override) and in `src/cmd/gig/clis_test.go` (`gig clis show claude --json` has `discover: {reader: claude}`, `agy` has none, human `clis show` prints the `discover` line) <!-- R1 R2 R3 -->
- [x] T004 Write failing unit tests in new `src/internal/models/` : port fab-kit's `claude_test.go`, `codex_test.go`, `kimi_test.go`, `command_test.go` (adapted to the argv reader, no shell), `toml_test.go`, `models_test.go` (merge/rank) and `testdata/codex-models.json` from `/home/sahil/code/sahil87/fab-kit/src/go/fab/internal/agentmodels/`, adapted to gig's API and R7's efforts-from-`can.effort` rule and no tool-default row; plus cache tests (freshness boundary, spec mismatch, corrupt file, atomic write, only-success writes). Update the help-dump expectation in `src/cmd/gig/main_test.go` to include `models`, and add a root-help test asserting `models` is listed and "model discovery is not implemented yet" is gone. Commit T001–T004 together as `test: failing tests for gig models (G5)` and confirm they fail <!-- R4 R5 R7 R9 R11 R15 -->

### Phase 2: Core implementation

- [x] T005 Add `discover` to `src/internal/clis`: `Discover` struct (`Reader string`, `Argv []string`) in `definition.go` with `Definition.Discover *Discover`, in `Full` (`json:"discover,omitempty"`) and `YAMLView` (`yaml:"discover,omitempty"`); decode + validate in `raw.go` (R1 messages; known readers as named constants); replace-whole inheritance in `flatten.go` (`{}` → nil discovery); add `discover` to `shipped/claude.yaml`, `codex.yaml`, `kimi.yaml`. Commit `feat: discover key in CLI definitions` <!-- R1 R2 R3 -->
- [x] T006 Move the process-group helper from `src/internal/hooks/proc_unix.go` into `src/internal/proc/` (exported, e.g. `proc.Isolate(cmd)`) and use it from `internal/hooks`; keep hooks tests green <!-- R6 -->
- [x] T007 Create `src/internal/models/`: port `toml.go`, readers `claude.go`, `codex.go`, `kimi.go`, and `argv.go` (no shell, caller env/cwd), bounded runner (`DiscoveryTimeout = 3 * time.Second`, `proc.Isolate`, `WaitDelay`), keyed by reader name; `merge.go` implementing R7 with `Row{ID, Label, Efforts, Default, Source}` <!-- R4 R5 R6 R7 --> <!-- rework: delete the exported models.Discover wrapper (no call site) or make lookup.go discoverOne call it so there is one entry point; drop the unused json tags on Found -->
- [x] T008 Add the cache in `src/internal/models/cache.go`: state-dir resolution (R8), entry format, `CacheTTL = 24 * time.Hour`, freshness + spec comparison, atomic write via `config.AtomicWrite`, corrupt/unwritable handling; and the per-CLI orchestration (`Lookup(defs, names, refresh, now)` or similar) that runs needed discoveries concurrently and yields `{cli, discovery, from, fetched_at, models}` plus warnings and an "answered" flag per R11/R13. Commit `feat: model discovery and cache` <!-- R8 R9 R10 R11 R13 -->

### Phase 3: Command, wiring and guarantees

- [x] T009 Add `src/cmd/gig/models.go` (`modelsCmd`: `[cli]`, `--json`, `--refresh`, exit rule, envelope, warnings) and a `render.Models` table renderer in `src/internal/render/render.go`; render `discover` in `clis show`; register `modelsCmd()` in `src/cmd/gig/main.go` and update the root `Long`. Ensure no other command imports `internal/models` <!-- R12 R13 R14 R15 --> <!-- rework: when no requested CLI answered, print every per-CLI warning (corrupt cache entry, unwritable cache dir) before the error, not only definition-load warnings; add a failing test for this first in its own test: commit -->
- [x] T010 Run `cd src && go vet ./... && go test ./...` until green; commit as `feat: gig models command` <!-- R1 R2 R3 R4 R5 R6 R7 R8 R9 R10 R11 R12 R13 R14 --> <!-- rework: re-run go vet and go test after the rework -->

### Phase 4: Docs

- [x] T011 Update `docs/site/skill.md` (gig models, the `discover` key, remove the not-yet line, stay within the line budget), run `just sync-skill`, update `README.md`; re-run tests; commit `docs: describe gig models and the discover key` <!-- R15 -->

## Execution Order

- T001–T004 are committed together, first, before any Phase 2 code (plan Rule 5, Constitution IX)
- T005 and T006 are independent; T007 depends on T005 (Discover type) and T006; T008 depends on T007
- T009 depends on T005–T008; T011 after T010

## Acceptance

### Functional Completeness

- [x] A-001 R1: `discover` with `reader` or `argv` loads; each invalid form is refused with the specified message and the user file skipped with a warning
- [x] A-002 R2: `discover` is inherited through `extends` when absent and replaced whole (including `{}`) when present
- [x] A-003 R3: Shipped claude/codex/kimi carry their reader, agy none; `clis show` human and JSON show `discover` only when set
- [x] A-004 R4: The claude, codex and kimi readers match fab-kit's behavior (ported tests pass) and are selected by reader name, not CLI name
- [x] A-005 R5: The argv reader runs without a shell, with caller env/cwd, and parses the JSON array with the id/default rules
- [x] A-006 R6: Process discovery is limited to 3 s with process-group kill, runs concurrently across CLIs, and the process-group helper lives in `internal/proc` shared with hooks
- [x] A-007 R7: Merge follows rank `tool > alias > definition`, fills labels/efforts, uses `can.effort` as the efforts fallback, and emits no tool-default row
- [x] A-008 R8: The cache path honors an absolute `XDG_STATE_HOME`, else `$HOME/.local/state/gig`; the config root is unaffected
- [x] A-009 R9: A fresh, same-spec entry is served without discovery; an expired or spec-mismatched entry is re-discovered
- [x] A-010 R10: `--refresh` re-runs discovery and replaces the entry
- [x] A-011 R11: Failures are never cached; stale-cache and definition fallbacks carry the specified warnings
- [x] A-012 R12: `gig models` arguments, JSON shape, human table and help text are as specified
- [x] A-013 R13: Exit 0 when any requested CLI answered; exit 1 with the error envelope when none did
- [x] A-014 R14: `who`, `start`, `run` never discover or touch the state dir (binary test with marker + corrupt cache)
- [x] A-015 R15: Root help, skill page (synced, within budget), README and help-dump describe `gig models`

### Scenario Coverage

- [x] A-016 R9: Binary tests cover cache miss, hit, 24 h expiry boundary and spec change
- [x] A-017 R6: A binary test with one failing and one slow CLI returns the others in under ~5 s with warnings
- [x] A-018 R7: A binary test shows definition models merged with discovered ones

### Edge Cases & Error Handling

- [x] A-019 R11: A corrupt cache file is a miss with a warning; an unwritable cache dir warns but the answer is returned
- [x] A-020 R12: Unknown CLI exits 1; two positionals or a bad flag exit 2; `--json` failures print the error envelope
- [x] A-021 R4: A reader returning rows plus an error shows the rows with a warning and does not cache them

### Code Quality

- [x] A-022 Pattern consistency: New code follows the thin-command / logic-in-internal layout, naming and error style of surrounding code
- [x] A-023 No unnecessary duplication: The process-group helper, atomic write, envelope and column renderer are reused, not copied
- [x] A-024 Readability and maintainability over cleverness: readers, merge and cache are separate, small units
- [x] A-025 No god functions: no new function exceeds ~50 lines without clear reason
- [x] A-026 No magic strings or numbers: timeout, TTL, reader names, `from` values and sources are named constants
- [x] A-027 Tests first: the `test:` commit precedes every implementation commit and covers each Brief behavior

## Notes

- Check items as you review: `- [x]`
- All acceptance items must pass before `/fab-continue` (hydrate)
- If an item is not applicable, mark checked and prefix with **N/A**: `- [x] A-NNN **N/A**: {reason}`

## Deletion Candidates

- `src/internal/models/models.go:62-69` unknown-reader and empty-spec branches of `discoverWith` — unreachable from `gig models`: `clis` validation refuses unknown readers and `hasDiscovery` filters empty specs (kept only by `TestDiscoverDispatchesOnTheSpecNotTheCLIName`)

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Confident | The process-group helper moves from `internal/hooks` to `internal/proc` and is shared | Code-quality anti-pattern "duplicating utilities"; `internal/proc` already holds shared child-process helpers | S:60 R:90 A:80 D:75 |
| 2 | Confident | Unknown keys under `discover` are a validation error (strict decode), matching the rest of the definition file | Definitions are decoded with `KnownFields(true)` today | S:60 R:90 A:85 D:80 |
| 3 | Confident | The default model in the human table is marked; the exact marker (`*` suffix or a column) is the implementer's choice, recorded in memory | Intake left it to apply; easy to change | S:40 R:95 A:70 D:55 |
| 4 | Confident | A reader default id that is not among the rows is added as a `tool` row (fab's mergeRows behavior) | Port fidelity; keeps the configured default selectable | S:60 R:85 A:80 D:75 |
| 5 | Confident | The exit-1 message when nothing answered lists each requested CLI with its error, joined by `; ` | Single-CLI case is the common one; joining keeps one line | S:45 R:90 A:70 D:60 |

5 assumptions (0 certain, 5 confident, 0 tentative).
