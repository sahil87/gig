# Intake: Kimi TOML Hooks — Ownership by Command Content

**Change**: 261211-9j2t-kimi-toml-hooks-content-ownership
**Created**: 2026-12-11

## Origin

One-shot `/fab-new` from a written brief (pasted by the user), followed by `/fab-fff` to ship a PR. The brief, condensed but with every requirement kept:

> Make the Kimi TOML hook installer find gig's own hooks by command content, never by comment markers.
>
> `src/internal/events/install_toml.go` (tomlBlock, used for kimi-code's `~/.kimi-code/config.toml`) owns its hooks only through comment lines `# >>> gig events: <tool> >>>` / `# <<< gig events: <tool> <<<`. Kimi-code appears to rewrite config.toml itself (for example when the model is changed), which drops every comment and moves `[[hooks]]` tables to just below the top-level keys. On the user's machine an older installer's hooks were found there, unmarked, at the top of the file, while a second marked copy sat at the end. If that happens to gig's block, gig can no longer see its own hooks: Install appends a duplicate block, and Remove (`gig events rm --by <tool>`) reports nothing to remove while the hooks stay.
>
> Every other gig installer already decides ownership from content: nested JSON and the copilot hook file use the `gig-events:<tool>` tag at the end of each command (`MarkedTool` in command.go); agy uses the `gig-<tool>` JSON key; opencode/pi/js files are whole files gig owns. Kimi's TOML installer is the only one relying on comments.
>
> What to change: (1) ownership = each `[[hooks]]` table whose decoded `command` satisfies `MarkedTool(command) == tool`, wherever it sits; comment markers may still be written as labels but never decide ownership, and marker problems no longer refuse the file (relax `validateMarkerSequence`'s role). (2) Decode TOML string values properly (basic and literal, all escapes); keep edits line/table-span based (no re-serialization); remove a whole `[[hooks]]` table from header to next table header including extra keys. (3) Remove: every owned table plus any now-empty marker block for that tool. (4) Install: delete every owned table, then write one fresh block; idempotent. (5) `CurrentFrom`/`Present`: compare semantically (set of owned hooks: event, matcher, command); `Present` finds tools from body marks, not only marker lines. (6) Keep the safety posture (`tomlOutsideMultiline`, refuse what cannot be parsed safely) without depending on comments. (7) Generic enforced rule: a test running every installer against a config with comments stripped and entries reordered; record the rule "gig decides ownership from content only; comments are never authoritative" in memory/spec/standard docs.
>
> Tests: stripped-comments Kimi file (gig's tables moved near the top) → Remove finds and removes them; Install yields exactly one copy; duplicate owned tables (one marked, one unmarked) collapse to one; another tool's tables and the person's own hooks untouched; re-quoted/re-escaped command still matches.
>
> Context: a parallel agent is fixing the matching legacy-hook cleanup in hexokit (`xk agent teardown`). Don't change hexokit from here.

## Why

**Problem.** The `toml-block` installer (kimi) is the only gig installer whose ownership lives in comments. Kimi-code rewrites `~/.kimi-code/config.toml` on its own (observed when the model is changed): it drops every comment and re-emits `[[hooks]]` tables just below the top-level keys. After such a rewrite gig's marker lines are gone, so:

- `gig events install --by <tool>` finds no block and appends a second copy → every hook fires twice.
- `gig events rm --by <tool>` reports `absent` while gig's hooks stay in the file forever.
- `gig events status` / `ls` report the tool as not installed (Present reads tools only from begin-marker lines), and `CurrentFrom` (byte-equality against an upserted block) can never be `current` again.

This was observed for real: an older installer's (hexokit's) hooks sat unmarked at the top of the user's file while a marked copy sat at the end.

**Consequence of not fixing.** Duplicated hooks, un-removable hooks, and Constitution XI broken in practice ("removed by `gig events rm`").

**Why this approach.** Every installed command already carries the content mark `gig-events:<tool>` as `$0` (`MarkedTool` in `src/internal/events/command.go`), which survives any TOML rewrite because it is the value itself. Using it aligns toml-block with nested-json and hook-file, which already own by `MarkedTool`. A full TOML parse + re-serialize was rejected because it would destroy the person's formatting and comments elsewhere in the file (and the file holds credentials; gig must touch as little as possible).

## What Changes

### 1. Ownership by content in `src/internal/events/install_toml.go`

A **hooks table** is a line-span starting at a `[[hooks]]` array-of-tables header line (outside any multiline string; header may carry surrounding whitespace and a trailing comment, e.g. `[[hooks]]  # x`, and TOML allows whitespace inside the brackets: `[[ hooks ]]`) and ending just before the next table header line (`[...]` or `[[...]]`, outside multiline strings) or EOF. Ownership:

```
owned(table, tool) := MarkedTool(decoded(table.command)) == tool
```

wherever the table sits — inside a marker block, outside one, before or after other tables. A table whose `command` key is missing, not a string, or whose mark names another tool / no tool is not this tool's.

Parsing a table's keys: within the span, read `key = value` lines (outside multiline strings) for the bare keys `event`, `matcher`, `command` (also accept quoted keys `"command"` / `'command'`). Values are decoded with a new TOML string decoder:

- **Basic string** `"..."`: escapes `\b \t \n \f \r \" \\ \uXXXX \UXXXXXXXX` (and TOML 1.1 `\e`, `\xHH` are acceptable to support); any other escape is invalid.
- **Literal string** `'...'`: no escapes.
- **Multiline basic** `"""..."""` and **multiline literal** `'''...'''`: decode per TOML 1.0 (first newline after the opening delimiter trimmed; line-ending backslash in basic multiline trims whitespace/newlines). Supporting these is required because a rewriter could choose them; if implementing multiline decode is disproportionate, a table whose `command` is a multiline string MAY be treated as "cannot decide ownership" → refuse the file (safety posture) — but single-line basic and literal MUST be decoded.
- Trailing `# comment` after the value is allowed.
- A table whose own keys cannot be parsed safely (e.g. an invalid escape in its `command`) → refuse the file (exit 1, untouched), since ownership is unknowable. Inline tables / arrays as values of other keys are skipped as long as they stay on one line; a key value spanning lines that is not a multiline string (multi-line array) inside a `[[hooks]]` table is fine to skip as long as `tomlOutsideMultiline` / string scanning keeps line classification correct.

Example: after a Kimi rewrite the file may hold

```toml
default_model = "kimi-k2"

[[hooks]]
event = 'PreToolUse'
matcher = "Bash"
command = '/bin/sh -c ''…'' gig-events:hexokit'    # (illustrative)

[[hooks]]
event = "Stop"
command = "/bin/sh -c 'printf 'x'' gig-events:hexokit"
timeout = 30          # a key Kimi added

[models.kimi]
...
```

Both hooks tables are hexokit's (if the decoded command passes `MarkedTool`). The second one's span includes `timeout = 30`; removing the table removes that line too.

### 2. Comment markers become labels only

- Install still writes the block wrapped in `# >>> gig events: <tool> >>>` / `# <<< gig events: <tool> <<<` (labels for humans).
- `validateMarkerSequence` no longer gates Install/Remove/Present. Malformed, nested, duplicated or unpaired markers do not refuse the file. Its replacement role (if kept at all): locating marker lines for cleanup. Marker lines are recognized only outside multiline strings (via `tomlOutsideMultiline`).
- A marker-shaped line **inside** a multiline string must no longer refuse the file by itself (it's the person's text and markers no longer decide anything) — `tomlOutsideMultiline` should stop special-casing marker-shaped lines; it keeps refusing unterminated strings and >5-quote closes.

### 3. Remove

- Delete every hooks table owned by `tool` (inside or outside any block), whole span header → next header.
- Then delete this tool's marker lines (`tomlBegin(tool)` / `tomlEnd(tool)`, exact trimmed match, outside multiline strings) when the region between a begin and its matching end now holds no non-blank, non-comment content (i.e. the block is empty). Also drop orphan marker lines for this tool (a begin or end with no partner) when nothing owned-by-someone-else sits between them — simplest safe rule: remove a `tool`-marker line if, after table removal, it is a begin immediately followed (ignoring blank lines) by its matching end, or it is an orphan for this tool. Other tools' markers are never touched.
- `Removed` = number of owned tables deleted.
- Blank-line hygiene: avoid leaving runs of extra blank lines where a table was cut (collapse to at most one blank line at the cut point) — keep the rest of the file byte-identical.

### 4. Install

- Remove every owned table + this tool's marker lines (as in Remove), then write one fresh block (`tomlBlockText(tool, desired)`).
- Placement: if a block for this tool existed (begin marker found), the new block goes where the first such begin marker was; otherwise append at EOF (current behavior: before the final trailing newline). Note: TOML requires that keys after a `[[hooks]]` table belong to it, so appending at EOF is the only always-safe place when no existing block position is known; replacing at the old marker position is also safe because the old block ended at a table boundary (the end marker followed a table and the next content was a header or EOF) — if not provably safe, append at EOF.
- Idempotent: running Install twice yields identical bytes and the second run reports `unchanged`.
- A Kimi-rewritten file (gig tables near top, no markers) → install removes those tables and appends one block → exactly one copy of each owned hook.
- A file with a marked block and an unmarked duplicate copy → collapses to one block.

### 5. Present / CurrentFrom

- `Present`: refuse only for real parse problems (unterminated strings, invalid escapes in a hooks table). `Tools` = set of `MarkedTool(command)` over all hooks tables (non-empty only). Marker lines no longer add tools.
- `CurrentFrom(snap, def, tool, argv)`: `snap.Found` and the multiset/list of owned hooks `(event, matcher presence+value, command)` in the file — and each owned table holds no keys other than `event`/`matcher`/`command` — equals `BuildEntries(def, tool, argv)` as a set (order-independent, duplicates count: two copies of one hook is stale). Rationale for "extra keys → stale": install would write a table without them, so the entry is not exactly what install writes (mirrors the nested-json rule that an extra field is a difference); open question below. Comments, positions, quoting style and marker presence are irrelevant.

### 6. Safety posture kept

- `tomlOutsideMultiline` still classifies lines; an unterminated single-line string or multiline string with no end refuses the file (exit 1, file untouched) for install, rm, status alike.
- Edits remain line-span based on the original text; no TOML re-serialization; the rest of the file is byte-identical.
- Never print the config (unchanged rule).

### 7. Generic, enforced rule + test

New test (e.g. `src/internal/events/ownership_content_test.go`) iterating the installers that share a file with the person / the CLI — `nested-json` (claude/codex/gemini), `named-json` (agy), `hook-file` (copilot) and `toml-block` (kimi) — via their shipped definitions under a temp `HOME`:

1. Install tool `alpha` (and a second tool `beta`) plus a person-owned hook.
2. Transform the config the way a CLI rewrite would: strip all comments (TOML `#` lines/trailers outside strings; JSON has none so it's a no-op there) and reorder entries (TOML: move all `[[hooks]]` tables to just below the top-level keys and reverse their order; JSON: reverse arrays / reorder object keys).
3. Assert: `Present` still reports both tools; `CurrentFrom` is true for both; Install of `alpha` again → exactly one copy of each of alpha's hooks, `beta`'s and the person's untouched; Remove `alpha` → removes all of alpha's hooks, reports the right count; Present then lists only `beta`.

Whole-file installers (`opencode-plugin`, `pi-extension`, `gig-<tool>.js`, and `hook-file`'s owned file) are owned by gig's own filename plus content mark inside a file only gig writes; the test covers hook-file's reorder case, and documents why JS whole files are exempt from comment stripping (their mark line is in a file no CLI rewrites).

Kimi-specific tests (in a toml test file), test-first per Constitution IX (commit failing tests before the fix):

- Stripped-comments file with gig's tables moved near the top → Remove finds and removes them (Removed == n, action `removed`), other content byte-identical.
- Install on that file → exactly one copy of each hook, inside a fresh marker block.
- Duplicate owned tables (one in a marked block, one unmarked at the top) → Install collapses to one; Remove removes both.
- Another tool's tables (marked and unmarked) and the person's own `[[hooks]]` untouched by Install and Remove.
- Re-quoted (literal string `'...'`) and re-escaped (`'` for `'`, `\\` forms) command still matches `MarkedTool` → owned.
- Malformed / duplicated / orphan markers no longer refuse the file (update existing tests that asserted refusal — these described the old contract; the spec changed, so updating them is per Test Integrity (a)).
- Idempotence: Install twice → second `unchanged`, identical bytes.
- CurrentFrom true after a rewrite (comments stripped, reordered, re-quoted); false for duplicates or an extra key.

### 8. Docs

- `docs/memory/resolution/lifecycle-events.md`: update the `toml-block` row ("gig owns" → every `[[hooks]]` table whose decoded `command` carries `gig-events:<tool>`; markers are labels), rewrite the toml-block paragraph about marker sequences refusing the file, update the safety bullet "a malformed marker block refuses that CLI", status/current semantics for toml-block, and add a Design Decision: **"gig decides ownership from content only; comments are never authoritative"** (why: CLIs rewrite their own configs and drop comments/reorder; how it applies per installer).
- Constitution Principle XI: add the clarifying sentence that gig recognizes its entries only by the mark inside the entry's own content, never by comments or position (PATCH bump 1.7.0 → 1.7.1, with an amendment HTML comment).
  <!-- assumed: rule recorded in memory + Constitution XI patch clarification; toolkit standards live in shll and are not changed here -->
- `docs/site/clis.md` / `docs/site/skill.md` (+ `just sync-skill` copy `src/cmd/gig/skill.md`) if they describe the toml marker block as ownership — adjust wording.
- No change in hexokit.

## Affected Memory

- `resolution/lifecycle-events`: (modify) toml-block ownership by decoded `command` mark; markers are labels; marker problems no longer refuse; semantic current comparison; new design decision "ownership from content only; comments never authoritative"; generic rewrite-resilience test

## Impact

- Code: `src/internal/events/install_toml.go` (main), possibly a new `src/internal/events/toml_decode.go` for the string decoder; tests under `src/internal/events/` (existing toml tests that asserted marker refusals will change); possibly `src/cmd/gig` tests if any assert marker-refusal output.
- Docs: `docs/memory/resolution/lifecycle-events.md`, `fab/project/constitution.md` (patch amendment), `docs/site/*.md` wording if needed.
- No CLI surface change (same commands, flags, JSON shape). Observable behavior changes only for kimi configs: rewritten/duplicated files now handled; malformed markers no longer refuse.
- Not touched: hexokit (a parallel agent handles `xk agent teardown`).

## Open Questions

- Should an owned table with extra keys added by Kimi (e.g. `timeout`) count as `stale` in status? (Assumed yes — matches "exactly what install writes" elsewhere; install would rewrite it.)
- Should Install place the fresh block where the old block was, or always at EOF? (Assumed: old begin-marker position when present, else EOF.)

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Ownership = `MarkedTool(decoded command) == tool` for each `[[hooks]]` table, anywhere in the file | Stated verbatim in the brief; matches nested-json/hook-file | S:95 R:80 A:90 D:95 |
| 2 | Certain | Edits stay line/table-span based, no TOML re-serialization; table span = header to next table header | Stated in brief; preserves person's formatting and credentials-bearing file | S:95 R:75 A:90 D:90 |
| 3 | Certain | Comment markers still written as labels but never decide ownership; marker problems no longer refuse | Stated in brief | S:95 R:80 A:90 D:90 |
| 4 | Certain | Keep refusing unparseable files (unterminated strings, invalid escapes in a hooks table) | Brief item 6 and memory safety rule "never clobber what gig failed to understand" | S:90 R:80 A:90 D:85 |
| 5 | Certain | Don't change hexokit | Brief says a parallel agent handles it | S:100 R:90 A:100 D:100 |
| 6 | Confident | Decode basic + literal single-line strings fully; multiline command values either decoded or refused | Brief requires "basic and literal strings, all escapes"; multiline is a rare rewrite output, refusal is the safe fallback | S:70 R:75 A:70 D:65 |
| 7 | Confident | CurrentFrom compares the multiset of owned (event, matcher, command); an owned table with extra keys or duplicate copies is stale | Brief item 5 + existing "exactly what install writes" semantics in other installers | S:70 R:85 A:70 D:60 |
| 8 | Confident | Install replaces at the first old begin-marker position when present, else appends at EOF | Keeps current upsert behavior; EOF is always TOML-safe | S:55 R:85 A:75 D:60 |
| 9 | Confident | Generic test covers nested-json, named-json, hook-file and toml-block; JS whole-file installers documented as exempt from comment stripping | Brief lists JS files as whole files gig owns; no CLI rewrites them | S:70 R:85 A:75 D:65 |
| 10 | Tentative | Record the rule in lifecycle-events memory and as a PATCH clarification of Constitution Principle XI (1.7.0 → 1.7.1); no shll standard change from this repo | Brief says "memory/spec/standard docs"; specs index is empty and toolkit standards live in shll | S:55 R:80 A:55 D:45 |
| 11 | Confident | Existing tests asserting marker-sequence refusal are updated to the new contract | Test Integrity rule (a): the spec changed | S:75 R:85 A:80 D:75 |
| 12 | Confident | Tests first: commit failing tests before the implementation | Constitution IX, code-quality tdd | S:80 R:70 A:95 D:90 |

12 assumptions (5 certain, 6 confident, 1 tentative, 0 unresolved).
