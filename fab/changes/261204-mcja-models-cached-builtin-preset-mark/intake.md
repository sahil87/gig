# Intake: Two reads — cached models and the built-in preset mark

**Change**: 261204-mcja-models-cached-builtin-preset-mark
**Created**: 2026-12-04

## Origin

> Execute step C2 (Two reads: models --cached; builtin on preset ls rows) of the plan at
> /home/sahil/code/sahil87/gig/fab/plans/sahil/26-12-04-gig-settings-contract.md. Read the whole plan
> first (Decisions and Rules bind you), then implement only the C2 Brief. The open decision for the
> built-in preset is the user's to make at this intake: stop at intake and ask.

Mode: one-shot `/fab-new` from the operator plan, with one question asked at intake.

- The plan (on gig `main` at `6f841f5`) is the specification. Its "Decisions" table, "Reference: the
  contracts" (sections "Cached models" and "The built-in default is marked") and "Rules for the
  operator" bind this change. Only the **C2 Brief** is in scope.
- This change follows C1 (`261204-c2a6-preset-write-contract`, PR #27, still open). The worktree
  starts at C1's head (`41a5f39`), and the change's base branch is set to
  `261204-c2a6-preset-write-contract` (plan Rule 3: C2 and C1 both edit `src/cmd/gig/preset.go`,
  `docs/site/skill.md`, `README.md` and `docs/memory/cli/commands.md`).
- **Open decision, asked at intake.** The plan's question for C2/K2: hexokit's context hook answers
  `claude` when a tab, group or workspace is set to "none", and its daemon does the same for
  `gig who --preset`; the hook has 300 ms and cannot ask gig which preset is built in. Options:
  (a) the hook contract accepts `{"builtin": true, "source": "…"}` as an answer and the daemon reads
  the `builtin` row; (b) only the daemon reads the row; (c) drop the mark. **The user chose (a)**
  (2026-12-04). So C2 has both parts, and part 2 also extends the hook answer contract.

## Why

The plan's problem list, items 6 and 7, for hexokit's Settings > Agents page:

1. **The models read can stall the page.** `gig models --json` runs discovery on a cache miss, up to
   3 s per CLI (`models.DiscoveryTimeout`), so opening the Agents tab can wait on every CLI's
   discovery. hexokit gives that call a 15 s limit. A read that answers only from disk lets the page
   open at once and leaves refreshing to an explicit action (`--refresh`, K2's refresh button).
2. **hexokit hardcodes gig's built-in preset.** `GigBuiltinPreset = "claude"` in
   `hexokit/app/backend/internal/riff/gig.go` is used by the daemon's `whoPreset` (a stored `none`
   becomes `--preset claude`) and by the context hook in `cmd/rk/gig_context.go` (a stored `none`
   answers `{"preset":"claude"}`). If gig ever changes its built-in preset, hexokit silently pins the
   old one. gig must say which preset is built in, in data, for both places:
   - the daemon can run `gig preset ls --json` and read the row marked `builtin: true`;
   - the hook cannot (300 ms limit, and calling gig from inside gig's own hook stage would recurse),
     so the hook must be able to answer "the built-in preset" without naming it.

If we do nothing: the page keeps blocking on discovery, and the constant drifts the day gig's default
changes. Alternatives (b) and (c) were offered; (b) leaves one of the two copies and buys little,
(c) keeps both copies. The user chose (a).

## What Changes

Two parts, built in order. **Each part's failing tests are written and committed first, in their own
commit whose message starts `test:`** (Constitution IX, plan Rule 4), so the change has two `test:`
commits, each ahead of the code it covers. Tests run the built binary with `$HOME` (and
`XDG_STATE_HOME`) pointed at a temporary directory and fake agent CLIs on a temporary `PATH`
(plan Rule 5); no test touches the real `~/.config/gig/` or `~/.local/state/gig/`.

### Part 1 — `gig models [cli] [--json] --cached`

Spec (plan § "Cached models"): `gig models [cli] --json --cached` answers from what is on disk.

| Per CLI | `from` |
|---|---|
| A cache entry for the definition's current `discover` spec, less than 24 hours old | `cache`, with `fetched_at` |
| Such an entry, older | `stale-cache`, with `fetched_at`, and **no warning**: nothing failed |
| No such entry, or no `discover` | `definition` |

- These are the `from` values `gig models` and the role menu's model list already use, so `cache`
  keeps meaning "fresh" (`models.CacheTTL`, 24 h; "fresh" = same spec, age ≥ 0 and < TTL, per
  `Entry.fresh`). An entry dated in the future is not fresh, so it is served as `stale-cache`.
- It **never** runs a reader or a discovery command, **never** writes the cache, and exits 0
  whenever the definitions load (every CLI counts as answered). An unknown CLI argument and a missing
  `$HOME` still exit 1 as today (those fail before any CLI is looked up).
- `--cached` together with `--refresh` is a usage error: exit 2.
- Without `--cached` the command behaves exactly as today (byte-for-byte for the same inputs).
- `discovery` keeps reporting the definition's discovery kind (`claude|codex|kimi` reader name,
  `command`, or `none`), as today.
- `--cached` also works without `--json`: the human summary/listing is the same renderer, fed the
  cached answers.
- Implementation home: `src/internal/models` (Constitution VIII — the command parses flags and calls
  in). `models.Known` (`src/internal/models/cache.go`) already reads this way (any age, no
  discovery, no write) for completion and preset writes; reuse `readEntry`, `Entry.sameSpec`,
  `Entry.fresh` and `Merge` rather than writing a second reader. A natural shape is an
  `Options.Cached bool` honoured by `Lookup`/`discoverOne` that returns before `discoverWith`, or a
  sibling `models.Cached(defs, now)`; choose at apply, no duplicate merge/freshness rule.
- A corrupt, unreadable or wrong-schema entry under `--cached` is treated as no entry (`from:
  definition`) and keeps today's warning naming the file (that *is* a failure, unlike age). An
  unusable state directory likewise warns as today and serves `definition`.

Example:

```
$ gig models codex --json --cached
{"schema":1,"result":[{"cli":"codex","discovery":"codex","from":"stale-cache",
  "fetched_at":"2026-12-02T09:00:00Z","models":[…]}]}
$ gig models --cached --refresh
gig: … (usage error)          # exit 2
```

Help: add the flag (`--cached  answer only from the model cache; never run discovery`, wording at
apply) and one sentence in `Long`, plus an example line `gig models --json --cached`. The Long's
exit-code paragraph stays true (0 when at least one CLI answered — always, under `--cached`).

Behavior to test (minimum, from the Brief):
- With a cache entry older than 24 hours: `--cached` serves it as `from: stale-cache` with its
  `fetched_at` and no warning (stderr empty of warnings), and the discovery command is not run (the
  fake discovery argv records its runs to a marker file). A fresh entry is `from: cache`.
- With no entry: `from: definition`, exit 0, nothing written to the state directory (compare the
  state dir before and after).
- `--cached --refresh` exits 2.
- `gig models --json` without the flag is byte-for-byte what it was for the same inputs.

### Part 2 — `builtin` on `gig preset ls --json` rows, and a hook may answer the built-in preset

#### 2a. The mark on `preset ls` rows

Spec (plan § "The built-in default is marked"): each `gig preset ls --json` row gains `builtin`
(boolean). It is `true` on exactly one row: the preset gig uses when no flag, hook, config or
`gig.yaml` names one — today `presets.Default` (`"claude"`, `src/internal/presets/load.go`), the
shipped `claude` (shipped names cannot be redefined, so it is always the shipped row). The human
table is unchanged.

```json
{"name":"claude","source":"shipped","description":"Claude Code for session and worker; the built-in default","default":false,"builtin":true}
```

- `presets.Listing` gains `Builtin bool \`json:"builtin"\`` (always emitted, like `default`), set
  from the one constant `presets.Default` — no second copy of the name.
- `builtin` is independent of `default`: a machine default (`gig preset use codex`, i.e.
  `config.yaml` naming another preset) does not move the mark; both may be true on the same row
  when the machine default is `claude`.
- Only `preset ls` rows change. The preset document (`show`/writes, C1) is not changed by this step.

#### 2b. The hook answer `{"builtin": true}` (decision (a))

Today a hook prints `{"preset":"<name>","source":"<one line>"}` (parser:
`hooks.parseAnswer`, `src/internal/hooks/hooks.go`; classification table in
`docs/memory/resolution/context-hooks.md`). Add:

- A hook may answer `{"builtin": true, "source": "…"}`. That answer **names the built-in preset**
  (the row `preset ls` marks): it is classified exactly as if the hook had answered
  `{"preset": "<built-in name>", "source": "…"}` — a usable answer that wins the hook stage, with
  origin `hook`, so it still overrides `config.yaml` and `gig.yaml`, as hexokit's `none` does today.
- Consequently `gig who [role] --json` (which fab-kit parses — plan Rule 8) is **byte-for-byte the
  same** as for a hook answering `{"preset":"claude","source":"…"}`: the hook layer in `sources`
  shows `preset: claude` with the hook's name and `source` text. No new field anywhere in `who`.
  `gig doctor`'s Here section shows that hook as named `claude`, as today for an explicit answer.
- `"builtin": false` is the same as the key being absent.
- `source` keeps its existing rules (non-string ignored, newlines → spaces, cut to 200 chars).
- Where the built-in name gets filled in is an apply choice that must not duplicate the constant:
  `hooks` may import `presets` for `presets.Default` (no import cycle: `presets` imports `clis`,
  `config`, `envelope`, `roles`, `suggest`), or `hooks.Answer` may carry a `Builtin` flag the
  resolver maps. Either way the `usable` check and records see the built-in name.
- Edge cases (asked at intake, user chose both; see Assumptions #9 and #10):
  - `builtin` present but not a boolean (including `null`, `"true"`) → skipped with the warning
    `hook "x" printed invalid output; skipped`; the next hook is tried.
  - `"builtin": true` together with a non-empty `preset` → ambiguous; skipped with a warning
    (`hook "x" answered both preset and builtin; skipped`), next hook tried. `"builtin": true` with
    `"preset": ""` is the built-in answer (an empty preset already means "nothing to say").
  <!-- clarified: non-boolean builtin → printed invalid output, skipped; builtin true + non-empty preset → skipped as ambiguous with its own warning — user chose both on 2026-12-04 -->
- Help and docs: `gig hook add`'s help (in `src/cmd/gig/hook.go`), README's context-hooks bullet and
  `docs/site/skill.md`'s hook paragraph mention the `{"builtin": true}` answer.

hexokit's own switch (hook answering `builtin`, daemon reading the row, removing
`GigBuiltinPreset`) is **K2, not this change**. hexokit's current `{"preset":"claude"}` answer keeps
working unchanged.

Behavior to test (minimum, from the Brief plus what (a) adds):
- `gig preset ls --json` on an empty config root: exactly one row has `builtin: true`, and it is the
  preset `gig who session --json` reports with source `built-in` on that root.
- A machine default naming another preset (`gig preset use codex`) does not move the mark; the
  `codex` row has `default: true`, `builtin: false`; `claude` keeps `builtin: true`.
- `gig preset ls` (human) is byte-for-byte unchanged.
- A hook answering `{"builtin":true,"source":"tab"}`, with `config.yaml` naming `codex`: `gig who
  session --json` resolves the built-in preset with the hook as origin, and its stdout equals that of
  the same setup where the hook answers `{"preset":"claude","source":"tab"}`.
- `{"builtin": false}` is silent: lookup falls through to `config.yaml`, no warning.
- `{"builtin": "yes"}` and `{"builtin": null}` are skipped with a warning and the next hook is asked.
- `{"builtin": true, "preset": "codex"}` is skipped with a warning and the next hook is asked.
- `--preset` given: no hook runs (unchanged; one regression assertion with a recording hook).

### Docs with the code (plan Rule 9)

- `docs/site/skill.md`: `gig models` line gains `--cached`; the `preset ls --json` row shape gains
  `builtin`; the hook paragraph gains the `{"builtin":true}` answer. The file is at its **150-line
  limit**, so the edits are net-zero in lines (the skill standard's ≤150 budget is test-enforced).
  Then `just sync-skill` (drift test compares `src/cmd/gig/skill.md`).
- `README.md`: model-discovery bullet (`--cached`), context-hooks bullet (builtin answer), and the
  JSON note for `preset ls` if it lists row fields.
- Help text for `models`, `preset ls` (mention that `--json` rows carry `builtin`), `hook add`.
- Memory: see Affected Memory.

### Intake-time checks recorded (plan Rules 7 and 8)

- **Standards (Rule 7)** — read `principles`, `help-dump`, `skill`, `readme-extraction`
  (`shll standards <name>`), 2026-12-04. No conflict:
  - principles №2: both changes are additive (a new flag, a new optional-to-consumers boolean, a new
    accepted hook key); schema stays 1. №4: `--cached --refresh` is exit 2. №5: `--cached` is a
    read; it never writes the state dir. №8: a missing/corrupt cache degrades to `definition`.
  - help-dump: the new flag appears through the walked cobra tree; no structural change.
  - skill: ≤150-line budget kept by net-zero edits; byte-identical copy via `just sync-skill`.
  - readme-extraction: README edits stay prose bullets; no relative links outside `docs/site/`.
- **fab-kit (Rule 8)** — fab-kit parses `gig who --json` and starts agents through gig. This change
  does not alter `who`'s JSON: a `builtin` hook answer produces output identical to the equivalent
  named answer. fab-kit references `gig models`/`gig preset ls` only in a removed-command hint
  (`src/go/fab/cmd/fab/removed_agent.go`) and a test fake (`internal/gig/gigtest`), neither of which
  parses `builtin` or `--cached`. No fab-kit change; no stop.

## Affected Memory

- `cli/commands`: (modify) `gig models --cached` (flag, mutual exclusion with `--refresh`, exit
  rule), `gig preset ls` help noting `builtin`, `gig hook add` help noting the builtin answer
- `cli/json-envelope`: (modify) `preset ls` row gains `builtin`; `gig models --json --cached`
  `from` semantics (`cache` fresh, `stale-cache` older with no warning, `definition`)
- `resolution/model-discovery`: (modify) the cached-only read mode — never discovers, never writes,
  always answered; shares freshness and merge with the discovering path
- `resolution/context-hooks`: (modify) the `{"builtin": true}` answer in the classification table,
  edge cases, and the decision record (option (a), alternatives (b)/(c) rejected)
- `resolution/presets`: (modify) the built-in preset is published as `builtin` on `preset ls` rows,
  distinct from the machine `default`

## Impact

- **Code**: `src/cmd/gig/models.go` (flag, usage check), `src/internal/models/lookup.go` and/or
  `cache.go` (cached-only path), `src/internal/presets/load.go` (`Listing.Builtin`),
  `src/internal/hooks/hooks.go` (`parseAnswer`, maybe `Answer`), possibly
  `src/internal/resolve/select.go` (if the resolver maps a builtin flag), `src/cmd/gig/hook.go` and
  `src/cmd/gig/preset.go` (help text only).
- **Tests**: `src/cmd/gig/models_test.go`, `src/cmd/gig/preset_test.go`,
  `src/cmd/gig/hook_test.go` / `who_test.go` (binary tests); unit tests in `internal/models` and
  `internal/hooks` as useful. Existing JSON-shape assertions on `preset ls` rows (if any compare the
  whole row) gain `builtin`.
- **Docs**: `docs/site/skill.md` + `src/cmd/gig/skill.md` (sync), `README.md`, memory files above.
- **Consumers**: hexokit (K2 adopts `--cached`, the `builtin` row and the builtin hook answer);
  fab-kit unaffected. JSON schema stays 1.
- **Not touched**: `gig who`/`start`/`run` behavior and JSON, lookup order, `gig hook add|rm|ls`
  surface, the role menu, the preset document from C1.

## Open Questions

- None. The built-in decision (option (a)) and the two hook edge cases (non-boolean `builtin`;
  `builtin` with a non-empty `preset`) were asked and answered at intake.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Scope is the plan's C2 Brief only; plan Decisions, Reference and Rules bind | User instruction and plan Rules 1–11 | S:95 R:85 A:95 D:95 |
| 2 | Certain | Built-in preset handling is option (a): `builtin` on `preset ls` rows plus a hook answer `{"builtin": true, "source": "…"}` | Asked — user chose (a) at intake on 2026-12-04 | S:95 R:60 A:90 D:95 |
| 3 | Certain | Two parts, each with its own `test:` commit ahead of its code; binary tests with temp `$HOME`/`XDG_STATE_HOME` and fake CLIs | Constitution IX, plan Rules 4 and 5 | S:95 R:80 A:95 D:95 |
| 4 | Certain | `--cached` `from` values: fresh → `cache`, older → `stale-cache` with no warning, none/no discover → `definition`; never discovers or writes; `--cached --refresh` exits 2; flagless output unchanged | Plan § Cached models, verbatim | S:95 R:75 A:95 D:95 |
| 5 | Confident | `--cached` reuses the existing cache reader, freshness and merge code (`readEntry`, `Entry.fresh`, `Merge`) inside `internal/models`; no second rule | Plan points at `models.Known`; code-quality anti-duplication; Constitution VIII | S:75 R:85 A:80 D:70 |
| 6 | Confident | Under `--cached`, a corrupt/unreadable/wrong-schema entry or unusable state dir keeps today's warning and serves `definition`; exit 0 | Plan's "no warning" is about age ("nothing failed"); a corrupt file is a failure, and today's rule warns on it | S:55 R:85 A:70 D:65 |
| 7 | Confident | `--cached` also applies to the human output (no `--json`) | Flags are independent across `gig models`; plan names `--json --cached` as the hexokit call but forbids nothing | S:55 R:90 A:75 D:70 |
| 8 | Confident | `builtin` is set from `presets.Default` only; always emitted (not omitempty); independent of `default`; only `preset ls` rows gain it, not the C1 preset document | Plan § The built-in default is marked names `preset ls` rows only; shipped names cannot be redefined | S:80 R:80 A:80 D:75 |
| 9 | Certain | A hook's `builtin` that is present but not a boolean (incl. `null`) is skipped with `hook "x" printed invalid output; skipped`; `"builtin": false` equals absent | Asked — user chose skip-with-warning (2026-12-04); mirrors the malformed-`preset` rule | S:90 R:70 A:90 D:90 |
| 10 | Certain | `"builtin": true` with a non-empty `preset` is skipped with `hook "x" answered both preset and builtin; skipped` and the next hook is asked; with `"preset": ""` it is the built-in answer | Asked — user chose skip-with-warning over either key winning (2026-12-04); fail-open keeps Constitution III | S:90 R:70 A:90 D:90 |
| 11 | Confident | A `builtin` hook answer resolves to the built-in name before records/`usable`/`sources`, so `gig who --json` and doctor output equal those of an explicit `{"preset":"claude"}` answer | Plan Rule 8 forbids changing `who --json`; plan Decision: `who` unchanged | S:70 R:70 A:85 D:75 |
| 12 | Certain | hexokit's adoption (hook answer, daemon reading the row, removing `GigBuiltinPreset`, models refresh UI) is K2, out of scope | Plan steps table and C2/K2 Briefs | S:95 R:90 A:95 D:95 |
| 13 | Confident | Docs edits: skill.md net-zero lines then `just sync-skill`; README; help for `models`, `preset ls`, `hook add`; five memory files | Plan Rule 9; skill standard ≤150-line test | S:75 R:85 A:80 D:75 |

13 assumptions (7 certain, 6 confident, 0 tentative, 0 unresolved).
