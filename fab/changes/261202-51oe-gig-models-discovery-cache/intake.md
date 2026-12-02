# Intake: `gig models` — model discovery with a cache (plan step G5)

**Change**: 261202-51oe-gig-models-discovery-cache
**Created**: 2026-12-02

## Origin

> Execute step G5 (`gig models`: discovery with a cache) of the plan at
> /home/sahil/code/sahil87/gig/fab/plans/sahil/26-12-01-gig-first-cut.md. Read the whole plan first
> (Decisions and Rules bind you), then implement only the G5 Brief.
>
> After /fab-new creates the change, run `fab status set-base-branch <new-change> 261201-0sb9-context-hooks-role-registration`.

One-shot `/fab-new` from the operator queue (plan Rule 3, call 1: G1 → G2 → G3 → G4 → G5, each depending
on the one before). This change stacks on G4 (`261201-0sb9-context-hooks-role-registration`), so its base
branch is G4's branch, not `main`. The plan's **Decisions** table, **Reference: the contracts** section and
**Rules for the operator** bind this change. Where a design study in `docs/wiki/` disagrees with the plan,
the plan wins. Only the **G5 Brief** is in scope. R1 (release) and every fab-kit, shll and hexokit step
come later and are out of scope.

The G5 Brief, verbatim:

> Port model discovery from fab-kit (`src/go/fab/internal/agentmodels`) so a settings page can offer model
> choices.
> - `gig models [cli] --json` returns, per CLI, the models it offers and the efforts each accepts, from a
>   cache under the state directory (`$XDG_STATE_HOME/gig/`, default `~/.local/state/gig/`). `--refresh`
>   re-runs discovery. A CLI with no discovery returns the models named in its definition.
> - Discovery failures are warnings in the envelope, never a non-zero exit when any CLI succeeded.
> - Assert that `who`, `start` and `run` never trigger discovery or read the cache.
>
> Behavior to test: cache hit and miss; `--refresh`; a failing or slow discovery for one CLI still returns
> the others with a warning; the fallback to definition models; the no-discovery-on-resolve guarantee.

The plan lists one open decision for G5: the cache lifetime. Intake found two more gaps. All three were
asked and each was answered with the recommended option:

- **How a definition declares discovery** (Constitution V vs. fab's code) → *`discover:` key*. fab-kit picks
  a Go adapter by CLI **name** (`switch name { case "codex"… }`). gig's Constitution V says agent CLIs are
  data, not per-CLI code paths. So a CLI definition gains an optional `discover:` key: either
  `{reader: claude|codex|kimi}`, which names one of the built-in readers ported from fab, or
  `{argv: [...]}`, a command run with no shell that prints a JSON array of models. The key is inherited
  through `extends`, and a definition without it has no discovery. Rejected: switching on the CLI name,
  because a CLI that `extends: codex` would get no discovery and a user CLI could not add any. Also
  rejected: argv only, because claude and kimi have no command that lists models.
- **Cache lifetime** (the plan's open decision) → *24 hours*. A cache entry is fresh for 24 h. `--refresh`
  always re-runs discovery, and an entry also counts as missing when the CLI's `discover` spec has changed
  since it was written. Rejected: no expiry, because new models would stay hidden until someone refreshes.
  Also rejected: 7 days.
- **Exit code when nothing answered** → *Exit 1 if none answered*. This follows the Brief: exit 0 when any
  requested CLI got an answer. An answer is a discovery that succeeded, a cache entry (fresh or stale), or a
  definition that has no discovery. A CLI whose discovery failed is still listed, with its definition models
  and a warning. Exit 1, with the error envelope under `--json`, happens only when no requested CLI
  answered, e.g. `gig models codex` with codex discovery failing and no cache entry. Rejected: always
  exit 0.

## Why

H2, the hexokit Settings > Agents preset editor, has to offer model choices per CLI. The plan says "Model
choices come from `gig models --json`". Today the only lists are fab-kit's `fab agent models` and the
`agentmodels` package behind it. F1 makes `fab agent models` print a notice and delegate to
`gig models`, and F2 deletes fab's version. So gig must own discovery before R1 releases it, or H2 has
nothing to read. Without G5, a settings page can only offer the handful of model ids written in each CLI
definition's `roles:` block. Models a user's CLI actually offers would be missing: a newer Codex model,
a Claude model-picker entry, a Kimi alias.

Why a cache: discovery is slow and can fail. `codex debug models` spawns a process, and it may be missing or
hang. A settings page that opens often should not pay for discovery every time, and one broken CLI should
not blank the page. Why it never touches `who`/`start`/`run`: Constitution III. Answering "who plays this
role here" MUST NOT block on a slow lookup, and discovery is exactly that kind of lookup (plan Decisions:
"Never used by `who`, `start` or `run`").

Why a state dir that honors `$XDG_STATE_HOME`: the toolkit config-home standard ("State is not config — the
XDG asymmetry") lets a tool keep an XDG-honoring state dir, but only for droppable, never-authoritative
files. The cache is exactly that: deleting it only causes a cold re-discovery. Config stays at the fixed
`$HOME/.config/gig/`.

## What Changes

All code lives under `src/` (module `github.com/sahil87/gig`, Go, cobra). Commands are thin
`xxxCmd() *cobra.Command` constructors in `src/cmd/gig/`, registered in `main.go`. Logic lives in
`src/internal/` (Constitution VIII). Exit codes come from `src/internal/toolkit/exit.go`. Usage errors use
`envelope.Usage(...)` (exit 2), and every other error is operational (exit 1). Envelopes come from
`envelope.Success(result, nil, warnings)`. List commands omit `sources`. File writes use
`config.AtomicWrite` (`src/internal/config/atomic.go`). No new third-party dependency: the small TOML
reader is ported from fab-kit.

### 1. CLI definitions gain `discover` — `src/internal/clis`

A new optional key in the definition file (`raw`, `Definition`, `Full`, `YAMLView`):

```yaml
# exactly one of reader / argv
discover: { reader: codex }                    # a built-in reader: claude | codex | kimi
discover: { argv: [mycli, models, --json] }    # a command (no shell) printing gig's model JSON
discover: {}                                   # explicitly none (used to switch off an inherited one)
```

- **Validation** (`raw.validate`, strict decode as today): setting both `reader` and `argv` is an error.
  A `reader` outside `claude`, `codex`, `kimi` is an error (`discover.reader "x" is not a known reader
  (known: claude, codex, kimi)`). An `argv` that is present must be non-empty with a non-empty first
  element. `argv` takes no placeholders: any `{…}` token is a validation error, so nobody expects
  substitution. An invalid user file is skipped with a warning, as for every other invalid definition
  (fail-open, existing behavior).
- **`extends`**: `discover` is replaced whole. When absent, the child inherits the parent's; when present
  (even `{}`), the child's replaces it. This is the same "absent inherits, present replaces" rule the
  lists use.
- **Shipped definitions** (`src/internal/clis/shipped/*.yaml`): `claude.yaml` gets
  `discover: { reader: claude }`, `codex.yaml` gets `discover: { reader: codex }`, `kimi.yaml` gets
  `discover: { reader: kimi }`, and `agy.yaml` gets none (fab had no agy adapter).
- `gig clis show` (human YAML and `--json` `Full`) prints `discover` when set (`omitempty`). `gig clis` list
  `Summary` is unchanged.

### 2. Discovery, merge and cache — new `src/internal/models`

**Readers** are ported from fab-kit `src/go/fab/internal/agentmodels` with the same behavior. They are keyed
by the `discover.reader` value, never by CLI name. Each returns `(rows, defaultID, error)`:

| Reader | Source | Rows | Default |
|---|---|---|---|
| `claude` | `$CLAUDE_CONFIG_DIR` else `~/.claude`: `settings.json` overlaid by `settings.local.json` (`model`, `modelPicker`) | Aliases `opus`, `sonnet`, `haiku`, `fable` (source `alias`), unless `modelPicker.replaceBuiltInOptions`; plus each `modelPicker.options[]` `{model, label}` (source `tool`). Missing files are not errors | settings `model` |
| `codex` | `codex debug models` (bounded run) plus `$CODEX_HOME/config.toml` else `~/.codex/config.toml` | `models[]` with `visibility == "list"` and a non-empty `slug`: id `slug`, label `display_name`, efforts `supported_reasoning_levels[].effort` (source `tool`) | config top-level `model` |
| `kimi` | `~/.kimi-code/config.toml` (missing file means no rows, no error) | Each non-array table `[models.<name>]` (quoted names unquoted): id `<name>`, label `display_name`, efforts `support_efforts` (source `tool`) | top-level `default_model` |
| `argv` | The definition's `discover.argv`, run directly (no shell) with the caller's environment and cwd | stdout is a JSON array of `{id, label?, efforts?, default?}`. Rows with an empty `id` are dropped. The first `default: true` wins and later ones are cleared (source `tool`) | that row |

Reading `CLAUDE_CONFIG_DIR` / `CODEX_HOME` is locating *another tool's* files, not a gig preference, so
Constitution VI is not touched. Port fab's `toml.go` minimal TOML reader (top-level strings, tables,
string arrays, multi-line value skipping) and its tests and testdata (`testdata/codex-models.json`).

**Bounded runs**: every process discovery (the `codex` reader and `argv`) runs with a **3 s** limit (named
constant, e.g. `models.DiscoveryTimeout = 3 * time.Second`, fab's value). On expiry the process group is
killed (`Setpgid` plus kill `-pgid`, with `cmd.WaitDelay`). This is the same technique `internal/hooks`
uses, so reuse or share it (`internal/proc` holds shared child-process helpers). A timeout is a failure
`timed out after 3s`. When several CLIs need discovery, they run **concurrently**, so `gig models` is
bounded by about one timeout, not the sum.

**Merge** (per CLI, after discovery or a cache read): discovered rows, plus one row per unique non-empty
`model` in the definition's `roles:` (sorted, source `definition`), merged by id with source rank
`tool > alias > definition`, as in fab's `mergeRows`. The higher-ranked row wins, and an empty label or
efforts is filled from the other. `default` is true on the reader's default id (a default id not in the
rows is added as a `tool` row). Then normalize: `label` defaults to the id; `efforts` is the row's
discovered set when non-empty, else the definition's `can.effort`, else `[]`. Claude's per-model efforts
therefore come from `can.effort` (`low, medium, high, xhigh, max`), which replaces fab's hard-coded
`claudeEfforts`. Drop fab's reserved `tool-default` row: in gig an empty model already means "the CLI's own
default", and a UI offers that itself.

**Cache**:

- **Dir**: `$XDG_STATE_HOME/gig/` when `XDG_STATE_HOME` is set and absolute, else
  `$HOME/.local/state/gig/`. Files are `models/<cli>.json`, one per CLI, written atomically. This is the
  only XDG variable gig reads, and only for this droppable cache. A test pins that the config root is still
  unaffected.
- **Contents**: what discovery returned, before the merge, so that definition edits show at once without a
  refresh:
  `{"schema": 1, "cli": "codex", "fetched_at": "<RFC3339 UTC>", "discover": {<the spec>}, "default": "<id>", "models": [<rows>]}`.
- **Fresh** when `now - fetched_at < 24h` (named constant `CacheTTL = 24 * time.Hour`) **and** the stored
  `discover` spec equals the definition's current one. Otherwise it is a miss, and discovery runs.
- **Writes**: only a discovery that succeeded writes or replaces the entry. A reader that returns an error
  is a failure, even if it also returned some rows. Those rows are still shown for this call, with the
  warning, but they are not cached.
- **Failure with an older entry** (expired, same spec): serve the stale entry with the warning
  `codex: model discovery failed: <err>; using models cached at <fetched_at>`.
- **Failure with no usable entry**: show definition models with the warning
  `codex: model discovery failed: <err>; showing the models in its definition`.
- **A corrupt or unreadable entry** is a miss with a warning. **An unwritable cache dir** gives a warning,
  and the answer is still returned.
- **`--refresh`**: ignore freshness for the requested CLIs and run discovery. A CLI with no `discover` is
  unaffected.

### 3. `gig models` — new `src/cmd/gig/models.go`

```
gig models [cli] [--json] [--refresh]
```

- No argument: every definition, shipped and user, in `gig clis` order (sorted by name). With `<cli>`: only
  that one. An unknown CLI exits 1 with the same message `gig who --cli` uses. More than one positional
  exits 2.
- Each CLI's answer has a `from`: `discovered` (ran now), `cache` (fresh entry), `stale-cache` (discovery
  failed and an older entry was served), or `definition` (no `discover`, or discovery failed with no
  usable entry).
- **Exit codes**: 0 when at least one requested CLI *answered*. A CLI answers when its `from` is
  `discovered`, `cache` or `stale-cache`, or when it has no `discover` at all. Exit 1 when none answered,
  e.g. `gig models codex` with codex failing and no cache. The message names the CLI and the error, and
  under `--json` the error envelope is printed on stdout as well as the message on stderr. Exit 2 for
  usage errors. No `$HOME` exits 1, as elsewhere. Because shipped `agy` has no discovery, a bare
  `gig models` always answers.
- **Warnings** go to stderr (human) and to the envelope's `warnings` (JSON), as every command does today.
- **JSON** (`result` is an array, `sources` omitted):

```json
{ "schema": 1,
  "result": [
    { "cli": "agy", "discovery": "none", "from": "definition",
      "models": [ { "id": "gemini-3.1-pro-high", "label": "gemini-3.1-pro-high", "efforts": [], "default": false, "source": "definition" } ] },
    { "cli": "codex", "discovery": "codex", "from": "cache", "fetched_at": "2026-12-02T09:14:03Z",
      "models": [
        { "id": "gpt-6.2-sol", "label": "GPT-6.2-Sol", "efforts": ["low","medium","high","xhigh"], "default": true,  "source": "tool" },
        { "id": "gpt-6-astra", "label": "gpt-6-astra", "efforts": ["low","medium","high","xhigh"], "default": false, "source": "definition" } ] } ],
  "warnings": [] }
```

  `discovery` is the reader name, `command` for `argv`, or `none`. `fetched_at` is present when `from` is
  `discovered`, `cache` or `stale-cache`. The order of `models` is discovered rows in reader order, then
  definition-only rows sorted.
- **Human**: aligned columns under a header row: `CLI`, `MODEL`, `LABEL`, `EFFORTS` (comma-joined, `-`
  when none), `SOURCE`. The default model is marked (e.g. `default` in a trailing column or a `*`
  suffix; apply picks one and records it). One row per model, CLIs in order.
- Help: `Short`, `Long` (cache location, 24 h lifetime, `--refresh`, never used by who/start/run, exit
  codes) and `Example`, per the toolkit help standard (`shll standards`).

### 4. The no-discovery-on-resolve guarantee

`who`, `start` and `run` (and hooks, presets, roles, clis) MUST NOT run discovery, call into
`internal/models`, or read or create anything under the state dir. Only `gig models` does. The plan says
to assert this:

- **Binary test**: a user CLI definition with `discover: {argv: [<script that writes a marker file>]}`, used
  through `gig who --cli <it>`, `gig start` and `gig run` (G3's fake-agent setup), with `XDG_STATE_HOME`
  pointed at a temp dir that holds a deliberately corrupt `models/<cli>.json`. Assert the marker file is
  never created, nothing new appears under the state dir, and no cache-related warning is printed. The
  same setup under `gig models <it>` does create the marker, which proves the test can detect discovery.
- Optionally, an import-graph check that `internal/resolve`, `internal/launch` and `internal/hooks` do not
  depend on `internal/models`.

### 5. Help, docs and memory (plan Rule 7)

- Root `Long` in `src/cmd/gig/main.go`: drop "model discovery is not implemented yet" and mention `models`.
  Register `modelsCmd()` in `root.AddCommand`.
- `docs/site/skill.md`: remove "`gig models` does not exist yet" (line 8). Describe `gig models` (cache,
  `--refresh`, exit rule, JSON shape) and the `discover` definition key. Keep within the existing skill
  line budget (`TestSkill_StaysWithinTheLineBudget`). Then run `just sync-skill` (the canonical/embedded
  equality test must pass).
- `README.md`: replace "Still to come: `gig models`" / "Model discovery is not…" with the command.
- Help-dump expectations (`src/cmd/gig/main_test.go`, the help-dump test): the tree now lists `models`.
- Memory (hydrate): see Affected Memory.

### 6. Tests (plan Rules 5–6; Constitution IX)

Tests come first, **committed separately and first** with a message starting `test:`. The implementation
follows in later commits. Command tests build the binary and assert stdout, stderr and the exit code, with
`$HOME` at a temp dir (the existing `run`/`runEnv`/`opts` helpers in `src/cmd/gig/main_test.go`) and
`XDG_STATE_HOME` set to or cleared from a temp dir. No test touches the real `~/.config/gig/`,
`~/.local/state/gig/`, `~/.claude`, `~/.codex` or `~/.kimi-code`. Fake discovery is user CLI
definitions with `discover: {argv: [<temp script>]}`. The scripts count their invocations in a file, print
canned JSON, exit non-zero or sleep. Reader tests point `HOME` / `CLAUDE_CONFIG_DIR` / `CODEX_HOME` at temp
dirs, and put a fake `codex` script on `PATH` for the codex reader.

Behavior to test (the Brief's minimum, made concrete):

- **Miss then hit**: the first `gig models x --json` runs discovery (counter 1, `from: discovered`, file
  `models/x.json` written under `$XDG_STATE_HOME/gig/`). The second does not (counter still 1,
  `from: cache`).
- **Expiry**: a cache file whose `fetched_at` is 25 h old is re-discovered. One 23 h old is served.
- **Spec change**: changing the definition's `discover.argv` makes the next call a miss.
- **`--refresh`** re-runs discovery on a fresh entry and rewrites it.
- **Default dir**: with `XDG_STATE_HOME` unset, the file lands in `$HOME/.local/state/gig/models/`. A
  relative `XDG_STATE_HOME` is ignored.
- **One CLI fails or is slow, others still return**: `gig models --json` with CLI `a` exiting 1, CLI `b`
  sleeping 10 s and CLI `c` answering exits 0. `c` has its models, `a` and `b` have `from: definition`
  with their definition models, there is one warning each, and the whole call returns in well under 10 s
  (assert < ~5 s).
- **Stale cache on failure**: an expired entry plus a failing discovery gives `from: stale-cache`, the
  cached models and a warning.
- **Fallback to definition models**: a CLI without `discover` (shipped `agy`) lists its `roles:` models
  with `from: definition`, `discovery: none` and no warning. Merged rows carry definition models alongside
  discovered ones (rank and fill rules).
- **Exit 1 when none answered**: `gig models a` alone (failing, no cache) exits 1 and, with `--json`,
  prints the error envelope. An unknown CLI exits 1. Two positionals exit 2.
- **Failures are not cached**: after a failing run, no cache file exists.
- **No discovery on resolve** (§4).
- **`discover` validation**: both keys, unknown reader, empty argv and a placeholder in argv are each
  refused (the file is skipped with a warning). Inheritance through `extends` and `discover: {}` switching
  it off. `gig clis show claude --json` shows `discover: {reader: claude}`.
- **Unit tests in `internal/models`**: ported reader tests (claude settings, local override,
  `replaceBuiltInOptions`, malformed file; codex visibility filter, config default, invalid JSON, timeout;
  kimi tables and quoted names; argv JSON and default handling), merge and rank, the TOML reader, and
  cache freshness and spec comparison.

## Affected Memory

- `resolution/model-discovery`: (new) The `discover` key's role in discovery, the three readers and the
  argv contract, the 3 s bounded concurrent runs, the merge (rank, efforts fallback to `can.effort`, no
  tool-default row), the cache (state dir and `XDG_STATE_HOME`, per-CLI file, 24 h TTL, spec fingerprint,
  only successes cached, stale fallback), and the no-discovery-on-resolve guarantee. Design decisions for
  the three intake answers.
- `resolution/agent-cli-definitions`: (modify) The `discover` key: format, validation, `extends` rule,
  shipped values.
- `cli/commands`: (modify) `gig models`: arguments, flags, `from` values, exit rule, human output, root
  help no longer saying discovery is missing.
- `cli/json-envelope`: (modify) The `gig models` result shape. `clis show` `Full` gains `discover`.

## Impact

- **New package**: `src/internal/models/` (readers, TOML reader, merge, cache, bounded runner) plus tests
  and `testdata/`.
- **Modified**: `src/internal/clis/` (`raw.go` decode and validate, `flatten.go` overlay, `definition.go`
  views, `shipped/{claude,codex,kimi}.yaml`); `src/internal/render/render.go` (models table, `discover` in
  `clis show`); `src/cmd/gig/main.go` (register, help).
- **New command**: `src/cmd/gig/models.go` + `models_test.go`.
- **Possibly shared**: the process-group-kill runner now in `internal/hooks` (`proc_unix.go`). Move it to
  `internal/proc` if both use it (code-quality: no duplicated utilities).
- **Docs**: `docs/site/skill.md` → `src/cmd/gig/skill.md` (`just sync-skill`), `README.md`,
  `docs/memory/**`.
- **Consumers**: H2 (`gig models --json` for the preset editor's model choices), F1 (`fab agent models`
  delegates to `gig models`). The `discover` key is additive to the definition format.
- **Untouched**: `who`/`start`/`run` behavior and output. The resolver never sees discovery.

## Open Questions

- None blocking. Left to apply (recorded below): the exact human column layout and default marker, and
  whether the bounded runner is shared with `internal/hooks` via `internal/proc`.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Scope is the G5 Brief only: `gig models [cli] [--json] [--refresh]`, discovery, cache, the definition `discover` key, docs. No R1, fab-kit, shll or hexokit work | Plan Rule 2 and the user's instruction "implement only the G5 Brief" | S:95 R:85 A:95 D:95 |
| 2 | Certain | Discovery is declared in data: optional `discover: {reader: claude, codex or kimi}` or `{argv: [...]}`, inherited through `extends` (replaced whole; `{}` switches off). Shipped claude/codex/kimi use their reader, agy has none | Asked — user chose the `discover:` key (Constitution V) over switching on CLI name or argv only | S:90 R:70 A:90 D:85 |
| 3 | Certain | Cache entries are fresh for 24 h; `--refresh` always re-discovers; a changed `discover` spec is a miss | Asked — user chose 24 hours (the plan's G5 open decision) | S:90 R:90 A:90 D:85 |
| 4 | Certain | Exit 0 when any requested CLI answered (discovered, fresh or stale cache, or no `discover`); exit 1 with the error envelope only when none did; failed CLIs show definition models with a warning | Asked — user chose "Exit 1 if none answered", which follows the Brief's wording | S:90 R:80 A:90 D:85 |
| 5 | Certain | Cache dir `$XDG_STATE_HOME/gig/` (absolute only) else `~/.local/state/gig/`; config root stays fixed | Plan Brief names the path; config-home standard allows an XDG state dir for droppable caches only | S:95 R:85 A:95 D:90 |
| 6 | Certain | `who`, `start`, `run` never run discovery or touch the state dir, proven by a binary test with a marker-writing discover argv and a corrupt cache file | Plan Brief "Assert that…"; Constitution III | S:95 R:85 A:90 D:90 |
| 7 | Certain | Tests first, committed separately with a `test:` message; binary tests with temp `$HOME`/`XDG_STATE_HOME`; docs, skill, README, help-dump and memory updated in the same change | Plan Rules 5–7, Constitution VIII and IX | S:95 R:80 A:95 D:95 |
| 8 | Confident | Readers port fab's behavior verbatim (claude settings and aliases, `codex debug models` with the visibility filter and config default, kimi config tables), including the minimal TOML reader; no new dependency | Brief says "Port model discovery from fab-kit"; the codex reader was checked against the installed codex output shape | S:80 R:75 A:80 D:80 |
| 9 | Confident | The argv discovery contract: no shell, caller env and cwd, stdout a JSON array of `{id, label?, efforts?, default?}`, no placeholders allowed in `argv` | Mirrors fab's `models_command` row shape, minus `sh -c` (plan: "argument lists … and no shell") | S:60 R:75 A:75 D:70 |
| 10 | Confident | 3 s per-discovery timeout with process-group kill; CLIs discovered concurrently | fab's `discoveryTimeout` is 3 s; concurrency keeps one slow CLI from delaying the rest (Brief: slow discovery must not block others) | S:65 R:85 A:80 D:75 |
| 11 | Confident | The cache stores raw discovery output per CLI (`models/<cli>.json` with `fetched_at` and the `discover` spec); the merge with definition models happens on every read | Lets definition edits appear without `--refresh`; per-CLI files make partial refresh and atomic writes simple | S:55 R:85 A:75 D:70 |
| 12 | Confident | Only successful discovery is cached; on failure, an expired same-spec entry is served as `stale-cache` with a warning, else definition models | Fail-open spirit of Constitution III; caching a failure would hide recovery for 24 h | S:55 R:85 A:75 D:70 |
| 13 | Confident | Merge as fab: rank `tool > alias > definition`, fill empty label/efforts; efforts fall back to the definition's `can.effort` (replacing fab's hard-coded claude efforts); fab's reserved `tool-default` row is dropped | gig has no `tool-default` sentinel (empty model = CLI default); `can.effort` is the data source Constitution V prefers | S:55 R:80 A:70 D:65 |
| 14 | Confident | JSON result: array of `{cli, discovery, from, fetched_at?, models: [{id, label, efforts, default, source}]}`; `from` ∈ discovered/cache/stale-cache/definition | Brief: "per CLI, the models it offers and the efforts each accepts"; list commands put an array in `result` and omit `sources` | S:60 R:65 A:75 D:65 |
| 15 | Confident | Human output: aligned table CLI/MODEL/LABEL/EFFORTS/SOURCE with the default model marked; exact marker left to apply | Follows the existing `clis`, `hook ls`, `role ls` table style | S:45 R:90 A:70 D:60 |
| 16 | Confident | A new memory file `resolution/model-discovery`; `agent-cli-definitions`, `cli/commands` and `cli/json-envelope` modified | Discovery hangs off CLI definitions (resolution domain); the command and envelope files already list every command | S:60 R:90 A:75 D:70 |

16 assumptions (7 certain, 9 confident, 0 tentative, 0 unresolved).
