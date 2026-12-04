# Plan: Two reads — cached models and the built-in preset mark

**Change**: 261204-mcja-models-cached-builtin-preset-mark
**Intake**: `intake.md`

## Requirements

### Models: the cached-only read

#### R1: `gig models --cached` answers only from disk
`gig models [cli] [--json] --cached` SHALL answer each requested CLI from the model cache and its
definition alone. Per CLI it SHALL report:

| Case | `from` | `fetched_at` | warning |
|---|---|---|---|
| CLI has `discover`, entry for the current spec (same reader, same argv) is fresh (age ≥ 0 and < 24 h, `models.CacheTTL`) | `cache` | the entry's | none |
| CLI has `discover`, entry for the current spec exists but is not fresh (older, or dated in the future) | `stale-cache` | the entry's | **none** |
| CLI has `discover`, no entry for the current spec (absent, other spec) | `definition` | absent | none |
| CLI has no `discover` | `definition` | absent | none (as today) |

`discovery` SHALL keep today's value (reader name, `command`, or `none`). The rows SHALL be the same
merge (`models.Merge`) the discovering path produces from the same entry. Every CLI counts as
answered, so the command exits 0 whenever the definitions load and the named CLI (if any) exists.

- **GIVEN** a CLI `x` whose `discover.argv` appends to a marker file, and a `models/x.json` entry
  for that spec fetched 30 hours ago
- **WHEN** `gig models x --json --cached` runs
- **THEN** it exits 0, the answer has `from: stale-cache` and that `fetched_at`, stderr carries no
  warning, and the marker file is absent
- **AND** with an entry fetched 1 hour ago the answer is `from: cache`

- **GIVEN** a CLI `x` with `discover` and no cache entry
- **WHEN** `gig models x --json --cached` runs
- **THEN** it exits 0 with `from: definition`, the marker is absent, and the state directory is
  byte-for-byte as before (no file created)

#### R2: `--cached` never runs discovery and never writes
Under `--cached`, gig SHALL NOT run a reader or a discovery command, SHALL NOT write or replace a
cache entry, and SHALL NOT create the state directory. It SHALL reuse the existing cache reader and
freshness rule (`readEntry`, `Entry.sameSpec`, `Entry.fresh`) — no second rule.

- **GIVEN** a corrupt `models/x.json`
- **WHEN** `gig models x --json --cached` runs
- **THEN** it exits 0 with `from: definition` and today's warning naming the corrupt file; the file is
  left unchanged

#### R3: `--cached` and `--refresh` are exclusive
`--cached` together with `--refresh` SHALL be a usage error (exit 2), checked before any CLI is
looked up.

- **GIVEN** any setup
- **WHEN** `gig models --cached --refresh` runs
- **THEN** it exits 2 with a usage error and writes nothing

#### R4: Without `--cached`, `gig models` is unchanged
Without the flag the command SHALL behave exactly as before, byte-for-byte for the same inputs, and
`--cached` SHALL work for the human outputs (summary and per-CLI listing) through the same
renderers.

- **GIVEN** a fresh entry for CLI `x`
- **WHEN** `gig models x --json` runs without `--cached`
- **THEN** stdout equals what the pre-change binary printed (existing tests stay green unchanged)

#### R5: Help documents the flag
`gig models` help SHALL list `--cached` with a one-line description, mention in `Long` that it
answers from the cache without discovery (fresh → `cache`, older → `stale-cache`, none →
`definition`), and add an `Example` line `gig models --json --cached`.

- **GIVEN** the built binary
- **WHEN** `gig models -h` runs
- **THEN** the output names `--cached` and the help-dump test stays green

### Presets: the built-in mark

#### R6: `preset ls --json` rows carry `builtin`
Every `gig preset ls --json` row SHALL carry `builtin` (boolean, always emitted). It SHALL be `true`
on exactly one row: the preset gig uses when nothing names one, taken from `presets.Default`
(no second copy of the name). It SHALL be independent of `default` (the machine default). The human
table SHALL be unchanged.

- **GIVEN** an empty config root
- **WHEN** `gig preset ls --json` runs
- **THEN** exactly one row has `builtin: true`, and its `name` equals the preset that
  `gig who session --json` reports with the preset source `built-in` on that root
- **AND** every other row has `builtin: false`

- **GIVEN** `gig preset use codex` has been run (config.yaml names `codex`)
- **WHEN** `gig preset ls --json` runs
- **THEN** the `codex` row has `default: true, builtin: false` and the `claude` row keeps
  `builtin: true`

- **GIVEN** any config root
- **WHEN** `gig preset ls` (no `--json`) runs
- **THEN** stdout is byte-for-byte what it was before this change

#### R7: `preset ls` help mentions `builtin`
`gig preset ls` help (`Long`) SHALL say that `--json` rows also carry `builtin`, true on the preset
used when nothing names one.

- **GIVEN** the built binary
- **WHEN** `gig preset ls -h` runs
- **THEN** the text mentions `builtin`

### Context hooks: the built-in answer

#### R8: A hook may answer `{"builtin": true}`
A hook answer object with `"builtin": true` (and no non-empty `preset`) SHALL name the built-in
preset (`presets.Default`). It SHALL be classified, recorded, checked for usability and reported
exactly as if the hook had answered `{"preset": "<built-in name>", "source": <same source>}`: it wins
the hook stage with origin `hook` (so it overrides `config.yaml` and `gig.yaml`), the hook layer in
`sources` shows `preset: <built-in name>` with the hook's name and source text, and `gig doctor`'s
Here section shows the hook as named that preset. `gig who --json` output SHALL be byte-for-byte
identical to the explicit-name case (fab-kit parses it). `source` keeps its existing rules.

- **GIVEN** a hook printing `{"builtin":true,"source":"tab"}` and `config.yaml` naming `codex`
- **WHEN** `gig who session --json` runs
- **THEN** the resolved preset is `claude` with origin hook, and stdout equals the stdout of the same
  setup where the hook prints `{"preset":"claude","source":"tab"}`

- **GIVEN** a hook printing `{"builtin":true,"preset":""}`
- **WHEN** a lookup runs
- **THEN** the built-in preset wins (an empty `preset` says nothing)

#### R9: `"builtin": false` is silent
`"builtin": false` SHALL be treated as the key being absent.

- **GIVEN** a hook printing `{"builtin":false}` and `config.yaml` naming `codex`
- **WHEN** `gig who session --json` runs
- **THEN** `codex` is resolved from config, and stderr has no hook warning

#### R10: A non-boolean `builtin` is invalid output
A `builtin` key present with a non-boolean value (including `null` and strings) SHALL make the answer
unusable: the hook is skipped with the warning `hook "<name>" printed invalid output; skipped`, and
the next hook is asked. (User decision at intake.)

- **GIVEN** hook `a` printing `{"builtin":"yes"}` and hook `b` printing `{"preset":"codex"}`
- **WHEN** `gig who session --json` runs
- **THEN** `codex` wins from hook `b`, and stderr carries `hook "a" printed invalid output; skipped`
- **AND** the same holds for `{"builtin":null}`

#### R11: `builtin: true` with a non-empty `preset` is ambiguous
An answer with `"builtin": true` and a non-empty `preset` SHALL be skipped with the warning
`hook "<name>" answered both preset and builtin; skipped`, and the next hook is asked. (User decision
at intake.) The record kind is `failed` with that reason, like other unusable output.

- **GIVEN** hook `a` printing `{"builtin":true,"preset":"codex"}` and hook `b` printing
  `{"preset":"claude-codex"}`
- **WHEN** `gig who session --json` runs
- **THEN** `claude-codex` wins from hook `b`, and stderr carries
  `hook "a" answered both preset and builtin; skipped`

#### R12: Unchanged surroundings
With `--preset` no hook SHALL run (unchanged). The hook answer `{"preset": …}` rules, `gig who`,
`start`, `run`, the lookup order and `gig hook add|rm|ls` surfaces SHALL be otherwise unchanged.

- **GIVEN** a recording hook (writes a marker when run) that would answer `{"builtin":true}`
- **WHEN** `gig who session --preset codex --json` runs
- **THEN** the marker is absent and `codex` is resolved from the flag

#### R13: Hook help documents the builtin answer
`gig hook add` help SHALL say a hook may print `{"builtin": true, "source": "…"}` to name the
built-in preset.

- **GIVEN** the built binary
- **WHEN** `gig hook add -h` runs
- **THEN** the text mentions the `builtin` answer

### Docs

#### R14: Published docs follow the code
`docs/site/skill.md` SHALL document `--cached`, the `builtin` row field and the builtin hook answer
with a net-zero line count (the file stays ≤ 150 lines; it is at 150), and `src/cmd/gig/skill.md`
SHALL be refreshed with `just sync-skill` (drift test green). `README.md` SHALL mention `--cached`
in its model-discovery bullet and the builtin hook answer in its context-hooks bullet.

- **GIVEN** the change applied
- **WHEN** `wc -l docs/site/skill.md` and `just test` run
- **THEN** the line count is ≤ 150 and the skill drift/budget tests pass

### Non-Goals

- hexokit changes (hook answering `builtin`, daemon reading the row, removing `GigBuiltinPreset`,
  the refresh UI) — step K2
- Adding `builtin` to the preset document (`show`/writes) — the plan names `preset ls` rows only
- Any change to `gig who` JSON, `start`, `run`, lookup order, or the role menu
- `docs/memory/` edits — hydrate's job

### Design Decisions

#### The hook names the built-in preset by flag, not by name
**Decision**: A context hook may answer `{"builtin": true, "source": "…"}`; gig maps it to its
built-in preset before recording, so every consumer (resolver, `who --json`, doctor) sees the same
values as an explicit `{"preset": "claude"}` answer.
**Why**: hexokit's hook (300 ms budget, running inside gig's own hook stage) cannot ask gig which
preset is built in, and a stored "none" must keep overriding `config.yaml`/`gig.yaml`. Mapping early
keeps `gig who --json` unchanged for fab-kit.
**Rejected**: (b) only the daemon reads the `builtin` row — leaves the hook's copy of the constant;
(c) drop the mark — keeps both copies. An empty `preset` answer was not reusable: it already means
"nothing to say" and falls through to config.
*Introduced by*: 261204-mcja-models-cached-builtin-preset-mark

#### Ambiguous or malformed builtin answers are skipped with a warning
**Decision**: A non-boolean `builtin` is `printed invalid output`; `builtin: true` with a non-empty
`preset` is `answered both preset and builtin`; both skip to the next hook.
**Why**: Neither key should silently win; skipping keeps lookups fail-open (Constitution III) and
mirrors how a malformed `preset` value is handled. Chosen by the user at intake.
**Rejected**: ignoring a non-boolean `builtin`; letting `preset` or `builtin` win.
*Introduced by*: 261204-mcja-models-cached-builtin-preset-mark

#### Age is not a failure under `--cached`
**Decision**: Under `--cached` an older entry is `stale-cache` with no warning, while a corrupt entry
or unusable state dir keeps today's warning.
**Why**: Plan § Cached models: "no warning: nothing failed" — age is expected when nothing refreshes;
a corrupt file is a real failure the user can fix.
**Rejected**: warning on every stale entry (noise on each Settings open).
*Introduced by*: 261204-mcja-models-cached-builtin-preset-mark

## Tasks

### Phase 1: Part 1 — `models --cached`

- [x] T001 Write failing binary tests for `--cached` in `src/cmd/gig/models_test.go` (stale entry → `stale-cache` + `fetched_at` + no warning + discovery marker absent; fresh → `cache`; no entry → `definition`, exit 0, state dir unchanged; corrupt entry → `definition` with warning; `--cached --refresh` exits 2; `-h` names `--cached`; a no-`discover` CLI → `definition`), plus any `internal/models` unit test useful for the cached path. Run them, confirm they fail for the right reason, and commit them alone with a message starting `test:` <!-- R1 -->
- [x] T002 Implement the cached-only path in `src/internal/models` (e.g. `Options.Cached` honoured by `Lookup`/`discoverOne`, returning before `discoverWith`, reusing `readEntry`/`Entry.fresh`/`served`/`definitionAnswer`, no write, no `MkdirAll`), and wire `--cached` in `src/cmd/gig/models.go` with the `--refresh` usage check, flag text, `Long` sentence and example. All tests green, including unchanged existing ones <!-- R2 -->

### Phase 2: Part 2 — the built-in mark and hook answer

- [x] T003 Write failing tests for part 2: in `src/cmd/gig/preset_test.go` (exactly one `builtin: true` row equal to `who session`'s built-in preset on an empty root; machine default doesn't move it; human `ls` unchanged; `-h` mentions `builtin`) and in `src/cmd/gig/hook_test.go`/`who_test.go` (builtin answer wins over config and its `who --json` equals the explicit `{"preset":"claude"}` case; `builtin:true,preset:""` wins; `builtin:false` silent; `"yes"`/`null` skipped with `printed invalid output`; `builtin:true,preset:"codex"` skipped with `answered both preset and builtin`; `--preset` starts no hook; `hook add -h` mentions `builtin`), plus `internal/hooks` unit cases for `parseAnswer`. Confirm they fail, commit them alone with a message starting `test:` <!-- R6 -->
- [x] T004 Add `Builtin bool \`json:"builtin"\`` to `presets.Listing` in `src/internal/presets/load.go`, set from `presets.Default` in `Entry.Listing`/`Set.Listings` (update the positional struct literal), and add the `builtin` sentence to `gig preset ls` `Long` in `src/cmd/gig/preset.go` <!-- R6 -->
- [x] T005 Extend `parseAnswer` in `src/internal/hooks/hooks.go` for `builtin` (true → the built-in name from `presets.Default` or an `Answer` flag the resolver maps, without duplicating the constant; false → absent; non-boolean → `printed invalid output`; true + non-empty `preset` → new verdict `answered both preset and builtin`), so records, `usable`, `Winner`, `sources` and doctor see the built-in name; add the builtin answer to `gig hook add` help in `src/cmd/gig/hook.go`. All tests green <!-- R8 -->

### Phase 3: Docs

- [x] T006 Update `docs/site/skill.md` (`--cached` on the models line, `builtin` in the `preset ls --json` row shape, builtin hook answer in the hooks paragraph; net-zero lines, stays ≤ 150), run `just sync-skill`, and update `README.md` (model-discovery and context-hooks bullets). Run `just test` and `just build`; all green <!-- R14 -->

## Execution Order

- T001 → T002 (tests committed first, then code); T003 → T004, T005 (tests committed first)
- Phase 1 before Phase 2 (plan Rule 4: one `test:` commit per part, each ahead of its code)

## Acceptance

### Functional Completeness

- [x] A-001 R1: `--cached` reports `cache` / `stale-cache` / `definition` per the R1 table, with `fetched_at` exactly on entry-served answers
- [x] A-002 R2: Under `--cached` no discovery command runs and the state directory is not written or created (marker and before/after comparison in tests)
- [x] A-003 R3: `--cached --refresh` exits 2
- [x] A-004 R5: `gig models -h` documents `--cached` with an example
- [x] A-005 R6: `preset ls --json` rows carry `builtin`, true on exactly the built-in preset, sourced from `presets.Default`
- [x] A-006 R7: `preset ls -h` mentions `builtin`
- [x] A-007 R8: A `{"builtin": true}` hook answer resolves the built-in preset with origin hook
- [x] A-008 R13: `hook add -h` documents the builtin answer
- [x] A-009 R14: skill.md, its embedded copy and README document `--cached`, `builtin` and the hook answer; skill.md ≤ 150 lines

### Behavioral Correctness

- [x] A-010 R4: `gig models` without `--cached` is unchanged (existing models tests pass unmodified)
- [x] A-011 R6: `gig preset ls` human output unchanged; `builtin` independent of `default`
- [x] A-012 R8: `gig who --json` for a builtin answer is byte-identical to the explicit `{"preset":"claude"}` answer

### Scenario Coverage

- [x] A-013 R1: Tests cover stale, fresh, absent and no-discover cases under `--cached`
- [x] A-014 R6: Tests cover the empty-root mark and a machine default that does not move it
- [x] A-015 R12: A test shows `--preset` starts no hook even when it would answer builtin

### Edge Cases & Error Handling

- [x] A-016 R2: A corrupt entry under `--cached` serves `definition` with today's warning, exit 0
- [x] A-017 R9: `"builtin": false` is silent and falls through
- [x] A-018 R10: Non-boolean `builtin` (string, `null`) is skipped with `printed invalid output` and the next hook wins
- [x] A-019 R11: `builtin: true` with a non-empty `preset` is skipped with `answered both preset and builtin`; with `preset: ""` the built-in wins

### Code Quality

- [x] A-020 Pattern consistency: New code follows naming and structural patterns of surrounding code (cobra constructors, `usageArgs`/usage errors, envelope helpers)
- [x] A-021 No unnecessary duplication: The cached path reuses the existing cache reader, freshness and merge; the built-in name comes only from `presets.Default`
- [x] A-022 Readability over cleverness: the cached branch and hook parsing stay small and explicit
- [x] A-023 No god functions: no function grows past ~50 lines without reason (`discoverOne`, `parseAnswer`)
- [x] A-024 No magic strings: the new verdict and flag names are named constants or follow existing constant patterns
- [x] A-025 Tests first: git history shows each part's `test:` commit before the code commit it covers (Constitution IX, plan Rule 4)
- [x] A-026 Tests run the binary with temporary `$HOME`/`XDG_STATE_HOME` and never touch the real config or state dirs (plan Rule 5)

## Notes

- Check items as you review: `- [x]`
- All acceptance items must pass before `/fab-continue` (hydrate)
- If an item is not applicable, mark checked and prefix with **N/A**: `- [x] A-NNN **N/A**: {reason}`
- Base branch is `261204-c2a6-preset-write-contract` (C1, PR #27). The diff for review is against it.

## Deletion Candidates

- `src/internal/models/cache.go:37` `Known` — it now uses the same rule as the new `--cached` branch in `discoverOne` (`src/internal/models/lookup.go:125-133`): a same-spec entry of any age, else the definition, merged with `Merge`. It could be reduced to the models of a cached lookup (dropping warnings), so the rule exists only once. It is not dead: completion and preset writes still call it.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Confident | An entry dated in the future is served as `stale-cache` under `--cached` | `Entry.fresh` already treats it as not fresh; same spec so it is "such an entry, older" in spirit; no warning | S:55 R:85 A:75 D:65 |
| 2 | Confident | The ambiguous-answer case records kind `failed` with reason `answered both preset and builtin` | Matches how invalid output and invalid preset names are recorded today | S:60 R:85 A:80 D:70 |
| 3 | Confident | Part 2's `ls` mark and hook answer share one `test:` commit | The plan's C2 Brief has two parts; the hook behavior is "what the open decision adds" to part 2 | S:70 R:85 A:80 D:70 |
| 4 | Confident | `--cached` with an unusable state directory warns as today and serves `definition` | Same reasoning as intake #6: a real failure keeps its warning; never creates the dir | S:55 R:85 A:75 D:65 |

4 assumptions (0 certain, 4 confident, 0 tentative).
