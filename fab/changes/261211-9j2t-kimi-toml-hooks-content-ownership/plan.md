# Plan: Kimi TOML Hooks — Ownership by Command Content

**Change**: 261211-9j2t-kimi-toml-hooks-content-ownership
**Intake**: `intake.md`

## Requirements

### Lifecycle Events: toml-block ownership

#### R1: Ownership is decided by the decoded command mark
The `toml-block` installer (`src/internal/events/install_toml.go`) SHALL treat a `[[hooks]]` table as owned by tool `T` exactly when the table's `command` key decodes to a TOML string `c` with `MarkedTool(c) == T`, regardless of where the table sits in the file, whether it is inside a gig marker block, or whether any comment is present. A table is the line span from its `[[hooks]]` header line (outside any multiline string; surrounding whitespace, whitespace inside the brackets, and a trailing comment allowed) up to, not including, the next table header line (`[…]` or `[[…]]`, outside multiline strings) or EOF. A table without a `command` string, or whose mark names no tool or another tool, is not `T`'s.

**Rework cycle 1 — scanner context (revised).** Headers and `key = value` assignments SHALL be recognized only at top level of the TOML grammar: outside every string (single-line and multiline) AND outside every multi-line array or inline-table value (track `[`/`{` nesting depth across lines, ignoring brackets inside strings and comments). A table-shaped line inside an array value is data, never a header. A `[[hooks]]` table's span SHALL extend through its child tables — any following `[hooks.<…>]` or `[[hooks.<…>]]` header (including quoted forms such as `["hooks".x]`) up to the next header that is not a `hooks` child — so a child always travels with its parent element and is never re-associated by an edit. Ownership is still decided only by the parent table's own `command`.

**Rework cycle 2 (revised, supersedes the child-table part of cycle 1).** Kimi never writes child tables of `hooks`. A file containing any `[hooks.<…>]` or `[[hooks.<…>]]` header (any quoting), anywhere, SHALL be refused by install and rm (exit 1, untouched, message names the file and line, never quotes content) and reported as a problem by status — gig cannot edit it without risking re-associating a child. A table span is therefore simply header → next top-level header or EOF.

- **GIVEN** a config whose comments were all stripped and whose gig-installed `[[hooks]]` tables were moved just below the top-level keys
- **WHEN** gig reads it for tool `hexokit`
- **THEN** every table whose decoded command ends in ` gig-events:hexokit` (per `MarkedTool`) is hexokit's
- **AND** the person's own `[[hooks]]` tables and another tool's tables are not hexokit's

#### R2: TOML string values are decoded, not matched as raw text
The installer SHALL decode the `command` (and `event`, `matcher`) values per TOML: basic strings `"…"` with escapes `\b \t \n \f \r \" \\ \uXXXX \UXXXXXXXX` (TOML 1.1 `\e` and `\xHH` MAY be accepted), literal strings `'…'` with no escapes, and an optional trailing `# comment`. Multiline basic/literal values SHALL either be decoded per TOML 1.0 or, for a hooks table's `command`, refuse the file (ownership unknowable). An invalid escape or unterminated string in a hooks table's `event`/`matcher`/`command` SHALL refuse the file (exit 1, untouched). Bare keys and quoted keys (`"command"`, `'command'`) SHALL both be recognized.

**Rework cycle 1 (revised).** Line terminators SHALL be stripped for scanning (a trailing `\r` from CRLF is not content) while the original bytes are kept for writing. Multiline string values SHALL NOT refuse the file merely by existing: `event`/`matcher` multiline values SHALL be decoded per TOML 1.0; a multiline `command` MAY refuse the file (ownership unknowable); any other key's multiline value (in a hooks table or elsewhere) SHALL be skipped and, in a hooks table, recorded as an extra key. Dotted keys (`metadata.timeout = 1`) and quoted keys SHALL be recognized as keys; any key other than exactly `event`, `matcher`, `command` (dotted keys included) is an extra key.

- **GIVEN** a gig-installed table rewritten as `command = '/bin/sh -c ''…'' gig-events:hexokit'`-style literal quoting, or as a basic string with `'` for `'` and `\\` escapes
- **WHEN** ownership is decided
- **THEN** the decoded value equals the original command and the table is hexokit's

#### R3: Remove deletes every owned table and the tool's now-empty marker block
`Remove(tool)` SHALL delete the full line span of every table owned by `tool` (including any extra keys such as `timeout` a CLI added), inside or outside a marker block, then delete this tool's marker lines (`# >>> gig events: <tool> >>>` / `# <<< gig events: <tool> <<<`, outside multiline strings) that no longer enclose anything but blank/comment lines, and orphaned marker lines for this tool. `Removed` SHALL equal the number of owned tables deleted. Other tools' marker lines and tables, and all other content, SHALL stay byte-identical, except that a cut SHALL not leave more blank lines than were there before the removed span (collapse at the cut point).

**Rework cycle 1 (revised) — what an edit may touch.** An edit SHALL delete only: (a) the lines of owned table spans (header through child tables, R1), and (b) this tool's own marker lines that, after (a), enclose nothing but blank lines, plus this tool's orphan marker lines. A marker line or comment belonging to anything else — another tool's marker, a person's comment, a foreign label — SHALL survive even when it sits at the end of an owned span or between this tool's marker pair (a span's trailing comment/blank lines that immediately precede a following non-owned header or marker are not part of the cut; when in doubt, keep the line). Blank-line runs SHALL be collapsed only at the join points created by the edit, so no join has more consecutive blank lines than the larger of the runs that met there; unrelated whitespace is untouched.

**Rework cycle 2 (revised, supersedes the cycle-1 line-survival rule).** The cut for an owned table is: its header line through its last key/value line (the "body"). Inside the body, comment lines and blank lines are deleted with the table, EXCEPT gig marker lines of other tools, which are always kept (in their original order). Comment and blank lines after the last key/value line (before the next header or EOF) are NOT part of the cut and survive. Blank-line collapse applies only at a join between two surviving lines where the cut removed lines: if both sides of the join are blank runs, the merged run is trimmed to the longer of the two original runs (each run counted in the original file, within that single gap). The file's trailing newline state (none, one LF, CRLF, several) SHALL be preserved exactly; an install→rm round trip on a hook-free file (including one ending in two LFs, CRLF, or whitespace only) restores it byte-for-byte. Marker cleanup repeats until no more of this tool's empty/orphan marker lines remain (nested same-tool pairs are fully removed in one rm).

**Deferred known limitations (user decision, after rework cycle 3).** The byte-exact whitespace rules above are relaxed for three cases, recorded as known limitations and deferred: (1) the file's end-of-file terminator suffix is not always preserved exactly (two final CRLFs may become one after install; a file with no final newline gains an LF after install→rm; removing a CRLF table at EOF after an LF line ends the file in LF); (2) blank or whitespace-only lines between an owned table's last key and its own end marker are removed with the block; (3) blank runs on both sides of several consecutive cuts may merge into one run longer than any original run. None of these changes a hook, a key or a value, and none produces invalid TOML; Kimi itself writes LF-terminated files. The rest of R3 stands.

- **GIVEN** a stripped-comments kimi config holding two hexokit tables near the top, a fab table and a person-owned `[[hooks]]` table
- **WHEN** `gig events rm --by hexokit --cli kimi` runs
- **THEN** both hexokit tables are gone, the action is `removed`, `Removed == 2`
- **AND** fab's and the person's tables are untouched
- **GIVEN** a file produced by `install` from a file without hooks
- **WHEN** `rm` runs
- **THEN** the file is restored byte-for-byte (existing round-trip contract kept)

#### R4: Install deletes every owned table, then writes one fresh block, idempotently
`Install(tool)` SHALL remove all owned tables and this tool's marker lines exactly as R3, then write one fresh block (`tomlBlockText`) — at the position of the first former begin marker for this tool when one existed and that position is at a table boundary, otherwise appended at EOF. Running Install twice with the same inputs SHALL produce identical bytes and report `unchanged`.

**Rework cycle 1 (revised) — placement.** A former begin-marker position MAY be reused only when, after the removal, the next surviving non-blank, non-comment line at that position is a top-level table header (or EOF) — and the line before it does not leave the new block's keys inside a value. Otherwise (e.g. an orphan begin marker between top-level `x = 1` and `y = 2`) the block SHALL be appended at EOF. A second identical install SHALL report `unchanged` and never lose or move a person's key.

**Rework cycle 2 (revised).** Install SHALL refuse (exit 1, untouched) when the file ends inside an unfinished value (open array/inline table/string at EOF); it never appends after one.

- **GIVEN** a file with a marked hexokit block at the end and an unmarked duplicate copy at the top
- **WHEN** install runs for hexokit
- **THEN** exactly one copy of each hexokit hook remains, inside one marker block
- **AND** a second install reports `unchanged`

#### R5: Present and CurrentFrom compare content, not bytes or comments
`Present` SHALL report `Tools` as the set of non-empty `MarkedTool(command)` over all hooks tables (marker lines no longer add tools). `CurrentFrom(snap, def, tool, argv)` SHALL be true exactly when `snap.Found` and the multiset of owned hooks `(event, matcher presence and value, command)` equals `BuildEntries(def, tool, argv)` (order-independent; duplicate copies are not equal) and no owned table holds a key other than `event`, `matcher`, `command`.

**Rework cycle 1 (revised).** An owned table that carries any child table (R1) or any extra key — dotted (`metadata.timeout`), quoted, or multiline-valued — SHALL read `stale`.

- **GIVEN** a freshly installed file that a CLI rewrote (comments stripped, tables moved and reordered, strings re-quoted)
- **WHEN** `gig events status` runs
- **THEN** the tool's entries are `current`
- **GIVEN** an owned table duplicated or carrying an extra key
- **THEN** the entries are `stale`

#### R6: Comment markers never decide ownership and never refuse the file
Marker lines SHALL still be written by Install as labels. Malformed, nested, unpaired, duplicated or misnamed marker lines, and marker-shaped lines inside multiline strings, SHALL NOT refuse install, rm or status; `validateMarkerSequence` SHALL no longer gate any operation (remove it, or keep only as an unused-free helper — no dead code). The rule that error messages never quote a marker's tool name stays moot because markers no longer produce errors.

- **GIVEN** a file with a begin marker and no end, or two blocks for one tool, or a marker-shaped line inside `"""…"""`
- **WHEN** install, rm or status runs
- **THEN** the file is processed by content; nothing is refused for marker reasons

#### R7: Parse-safety posture is kept without comments
The installer SHALL keep classifying lines with `tomlOutsideMultiline`/`scanTOMLStrings` and SHALL still refuse (exit 1, file untouched, message names the file and line, never prints the file) an unterminated single-line string, a multiline string with no end, or a 6+-quote close. Edits SHALL remain line-span based on the original text with no TOML re-serialization.

**Rework cycle 2 (revised).** Multiline `event`/`matcher` values SHALL be validated per TOML 1.0: nothing but whitespace and an optional comment after the closing delimiter, and no raw control characters other than tab/LF/CR-LF inside; a violation refuses the file, reporting the line number only. Only one assignment parser SHALL exist; production code and the decoder unit tests use it. Multiline scanning SHALL be linear (scan only the current value; do not join remaining lines for unrelated keys).

- **GIVEN** a config with an unterminated `"""` string
- **WHEN** install runs
- **THEN** exit 1 and the file is byte-identical

### Lifecycle Events: generic rule

#### R8: Every installer survives a CLI rewrite (enforced by test)
A test SHALL run the installers that share a file with the person or the CLI — `nested-json` (claude, codex, gemini), `named-json` (agy), `hook-file` (copilot) and `toml-block` (kimi) — against a config where two tools and a person-owned hook were installed and the config was then rewritten (comments stripped where the format has them; entries reordered), and assert: `Present` lists both tools; `CurrentFrom` is true for both (or, where an installer documents a byte-level known limitation, at least that install/remove still work); re-install of one tool yields exactly one copy of each of its hooks; Remove of one tool removes all of its hooks with the correct count and leaves the other tool's and the person's untouched. Whole-file JS installers (`opencode-plugin`, `pi-extension`) are exempt from comment stripping because no CLI rewrites a file gig owns; the test SHALL state this.

**Rework cycle 1 (revised).** The generic test SHALL verify individual hooks, not just mark counts: after re-install, each `(event, matcher, command)` of the tool appears exactly once and the set equals `BuildEntries`; the other tool's and the person's entries SHALL be compared field-by-field before vs after. It SHALL exercise the shipped CLI definitions listed (claude, codex, gemini, agy, copilot, kimi) via `clis` loading, not one synthetic definition per reader.

**Rework cycle 2 (revised).** Foreign entries (the other tool's and the person's) SHALL be compared in full — every field of the handler/group/table (e.g. type, timeout, matcher, extra keys) — before vs after both reinstall and removal, for every listed CLI.

- **GIVEN** each shared-file installer and a rewritten config
- **WHEN** present/install/remove run
- **THEN** all assertions hold for every installer in the list

#### R9: The rule is recorded
The rule "gig decides ownership from content only; comments are never authoritative" SHALL be recorded in Constitution Principle XI as a PATCH clarification (1.7.0 → 1.7.1 with an amendment comment) and (at hydrate) in `docs/memory/resolution/lifecycle-events.md`. `docs/site/` wording SHALL not describe kimi ownership as marker-based.

- **GIVEN** the merged change
- **WHEN** a reader checks Principle XI and lifecycle-events memory
- **THEN** both state that ownership comes from the entry's own content mark, never comments or position

### Non-Goals

- Changing hexokit (`xk agent teardown`) — a parallel agent handles it.
- Full TOML parsing/re-serialization of kimi's config.
- Adopting hooks written by older non-gig installers (no `--adopt`, per lifecycle-events Design Decision).

### Design Decisions

#### Ownership from content only; comments are never authoritative
**Decision**: Every installer decides which entries are a tool's from the entry's own content (the `gig-events:<tool>` command mark, the `gig-<tool>` key, or a whole file at gig's name carrying the mark); comment markers in a shared config are labels only.
**Why**: Agent CLIs rewrite their own config files — kimi-code drops every comment and moves `[[hooks]]` tables when it saves `config.toml` — so a comment cannot be relied on to survive.
**Rejected**: Keeping comment markers and re-detecting "lost" blocks heuristically (fragile, still breaks on rewrite); full TOML parse and re-serialize (destroys the person's formatting and comments elsewhere in a credentials-bearing file).
*Introduced by*: 261211-9j2t-kimi-toml-hooks-content-ownership

## Tasks

### Phase 1: Setup (tests first — Constitution IX)

- [x] T001 [P] Write failing unit tests for the TOML string decoder in `src/internal/events/toml_decode_test.go` (basic escapes incl. `\u`/`\U`, literal strings, trailing comments, invalid escapes, unterminated strings, quoted keys) <!-- R2 -->
- [x] T002 [P] Write failing kimi installer tests in `src/internal/events/install_toml_content_test.go`: stripped-comments file with gig tables near the top → Remove finds/removes them with correct count; Install yields exactly one copy; marked+unmarked duplicate collapses to one; another tool's and the person's tables untouched; re-quoted (literal) and re-escaped (`'`, `\\`) command matches; extra key (`timeout`) removed with its table; idempotent install; malformed/duplicate/orphan markers and marker-shaped lines inside multiline strings no longer refuse; unterminated string still refuses; CurrentFrom true after rewrite, false on duplicate or extra key; Present tools from body marks <!-- R1 --> <!-- rework: add regression tests for every cycle-1 finding (R1–R5) --> <!-- rework: cycle 2 — cycle-2 regressions for every re-review finding --> <!-- rework: cycle 3 — regressions for the five re-review must-fixes -->
- [x] T003 [P] Write the failing generic rewrite-resilience test in `src/internal/events/ownership_content_test.go` over nested-json (claude, codex, gemini), named-json (agy), hook-file (copilot), toml-block (kimi), with the JS whole-file exemption documented in the test <!-- R8 --> <!-- rework: per-hook verification and shipped CLI definitions (R8) --> <!-- rework: cycle 2 — full-field comparison of foreign entries (R8) -->
- [x] T004 Write a failing binary-level test in `src/cmd/gig/events_kimi_test.go` (Constitution VIII): install, then simulate a kimi rewrite (strip comments, move hooks tables to top), then `gig events status` reports current, `install` reports one copy, `rm` reports removed and leaves the person's content; commit all failing tests (T001–T004) in one commit before implementation <!-- R3 -->

### Phase 2: Core Implementation

- [x] T005 Implement the TOML string/key decoder in `src/internal/events/toml_decode.go` (single-line basic + literal; multiline values handled per R2) <!-- R2 --> <!-- rework: CRLF, multiline event/matcher decode, dotted/quoted keys (R2) --> <!-- rework: cycle 2 — multiline validation, single shared assignment parser, linear multiline scan (R2/R7) -->
- [x] T006 Implement the hooks-table scanner in `src/internal/events/install_toml.go`: walk lines with `tomlOutsideMultiline`, find table headers, build spans `[start, end)`, parse `event`/`matcher`/`command` + other keys, compute owner via `MarkedTool` <!-- R1 --> <!-- rework: value-context tracking for multi-line arrays/inline tables; child tables in span (R1) --> <!-- rework: cycle 2 — refuse hooks child tables anywhere; refuse unfinished value at EOF (R1/R4) --> <!-- rework: cycle 3 — bodyEnd = last line of the complete (multi-line) value; marker detection only outside strings -->
- [x] T007 Rewrite `tomlBlock.Remove` on the scanner: delete owned spans and this tool's empty/orphan marker lines, blank-line collapse at cuts, `Removed` = owned tables <!-- R3 --> <!-- rework: never delete foreign markers/comments; join-point blank collapse; marker-pair scan in one pass (R3) --> <!-- rework: cycle 2 — cycle-2 cut rule, trailing-newline preservation, marker cleanup to fixpoint (R3) --> <!-- rework: cycle 3 — trailing blanks survive; join trim exact; literal line-terminator suffix preserved; one-pass marker content flag -->
- [x] T008 Rewrite `tomlBlock.Install` on the same removal helper plus fresh block placement (former begin-marker position at a table boundary, else EOF); idempotent <!-- R4 --> <!-- rework: reuse former position only at a real table boundary (R4) --> <!-- rework: cycle 2 — no placement relative to child tables (refused); idempotent; refuse unfinished EOF (R4) -->
- [x] T009 Rewrite `tomlBlock.Present` (tools from body marks) and `tomlBlock.CurrentFrom` (multiset compare, extra keys stale) <!-- R5 --> <!-- rework: child tables and dotted/multiline extra keys read stale (R5) -->
- [x] T010 Remove `validateMarkerSequence` gating and the marker special-case in `tomlOutsideMultiline`; delete dead helpers (`markerBlockBounds`, `upsertMarkerBlock`, `removeMarkerBlock`, unused `markerTool` paths) or keep only what the new code uses <!-- R6 -->

### Phase 3: Integration & Edge Cases

- [x] T011 Update existing tests that asserted marker-based refusal to the new contract (Test Integrity (a)): `src/internal/events/fileio_test.go`, `src/internal/events/rework6_test.go`, `src/cmd/gig/events_kimi_test.go` (`TestEventsKimi_TwoToolsAndMalformedBlock`), `src/cmd/gig/events_regress_test.go`, `src/cmd/gig/events_rework_test.go`, `src/cmd/gig/events_rework6_test.go`, `src/cmd/gig/events_cycle3_test.go`; keep the unparseable-string refusals <!-- R6 -->
- [x] T012 Verify parse-safety refusals still hold (unterminated strings, unclosed multiline, 6+ quotes) and never print file content; run `just test` (or `cd src && go test ./...`) and `go vet` green <!-- R7 -->

- [x] T016 Share the `[[hooks]]` header and `event`/`matcher`/`command` key names as constants between the writer (`tomlBlockText`) and the scanner in `src/internal/events/install_toml.go`; reuse `readBody` from `named_matcher_test.go` in `install_toml_content_test.go`; drop the `strings.Count` wrapper and the redundant fixture write; fix stale comments in `src/internal/events/fileio_test.go:89` and `src/cmd/gig/events_cycle3_test.go:97` <!-- R6 -->

- [x] T017 Consume each line terminator exactly once: the line model (`tomlLineText`) is the only place a CR is stripped; remove the second CR strip in `src/internal/events/toml_decode.go` (`scanTOMLMultiline`, `parseTOMLTableHeaderParts`) and `src/internal/events/install_toml.go` (`parseTOMLAssignmentAt`), so a CR CR LF value is refused like Python tomllib does; regression test first <!-- R7 -->
- [x] T018 Delete the dead `isOwnMarker` helper in `src/internal/events/install_toml.go` <!-- R6 -->

### Phase 4: Polish

- [x] T013 Amend `fab/project/constitution.md` Principle XI with the content-only ownership sentence; bump 1.7.0 → 1.7.1, Last Amended 2026-12-11, add amendment HTML comment <!-- R9 -->
- [x] T014 [P] Check `docs/site/clis.md` and `docs/site/skill.md` for marker-ownership wording; adjust if present and run `just sync-skill` when skill.md changes <!-- R9 -->
- [x] T015 [P] Add PR evidence demo `docs/demos/kimi-rewrite.demo`: install for kimi, simulate kimi's rewrite with a shell one-liner (strip `#` comment lines, move hooks to top), then `gig events status`, `gig events rm --by hexokit --cli kimi`, and show the remaining hooks count via grep (never cat the whole config) <!-- R3 -->

## Execution Order

- T001–T004 are committed (failing) before T005–T010
- T005 blocks T006; T006 blocks T007–T009; T010 after T007–T009
- T011 after T010

## Acceptance

### Functional Completeness

- [x] A-001 R1: Ownership of each `[[hooks]]` table is computed from `MarkedTool(decoded command)` anywhere in the file; no code path consults marker comments to decide ownership
- [ ] A-002 R2: Basic and literal string values (with all listed escapes) decode correctly; invalid escapes/unterminated strings in a hooks table refuse the file <!-- review: An extra raw CR immediately before a CRLF in a multiline event is discarded by a second trim, allowing an invalid value to be edited. -->
- [ ] A-003 R3: Remove deletes all owned table spans (with extra keys) and the tool's empty/orphan marker lines; `Removed` counts owned tables <!-- review: Complete arrays and marker-shaped string data are now removed correctly. Blank lines after the last owned key are still deleted when enclosed by the marker pair. -->
- [x] A-004 R4: Install removes all owned tables then writes exactly one fresh block; second run is `unchanged` with identical bytes
- [x] A-005 R5: Present lists tools from body marks; CurrentFrom is a multiset compare over (event, matcher, command) with extra-key and duplicate → stale
- [x] A-006 R8: The generic rewrite-resilience test exists, covers nested-json, named-json, hook-file and toml-block, and passes
- [x] A-007 R9: Constitution XI states content-only ownership with a patch bump and amendment comment

### Behavioral Correctness

- [x] A-008 R6: Malformed/duplicate/orphan markers and marker-shaped lines inside multiline strings no longer refuse install, rm or status
- [ ] A-009 R3: An install→rm round trip on a hook-free file still restores the file byte-for-byte <!-- review: Install followed by removal added an LF to the three-byte hook-free file x=1. Install also shortened a doubled CRLF suffix. --> (for files ending in exactly one LF or CRLF; other suffixes are deferred known limitation (1) of R3)

### Removal Verification

- [ ] A-010 R6: `validateMarkerSequence` no longer gates any operation and no dead marker-block helpers remain <!-- review: The content counter removed the last call to isOwnMarker, but the helper remains in install_toml.go. -->

### Scenario Coverage

- [x] A-011 R1: Test: stripped-comments kimi file with gig tables near the top → Remove finds and removes them
- [x] A-012 R4: Test: marked + unmarked duplicates collapse to one copy on Install
- [x] A-013 R2: Test: re-quoted and re-escaped command still matches
- [x] A-014 R3: Test: another tool's tables and the person's hooks are untouched by Install and Remove
- [x] A-015 R3: A binary-level test (`src/cmd/gig`) exercises the rewritten-file scenario through `gig events`

### Edge Cases & Error Handling

- [x] A-016 R7: Unterminated strings, unclosed multiline strings and 6+-quote closes still refuse with exit 1, file untouched, message never prints file content
- [ ] A-017 R3: Cutting a table never leaves extra blank lines beyond what surrounded the removed span, except deferred known limitation (3) of R3 <!-- review: Single unequal joins pass. Runs of 3, 1 and 3 separated by two owned hooks merged into 5 blank lines. -->

### Code Quality

- [x] A-018 Pattern consistency: New code follows naming and structural patterns of surrounding code in `src/internal/events/`
- [x] A-019 No unnecessary duplication: Existing utilities (`MarkedTool`, `tomlOutsideMultiline`, `scanTOMLStrings`, `withConfig`, `BuildEntries`) are reused
- [x] A-020 Readability over cleverness: scanner, decoder and editor are separate small functions
- [x] A-021 No god functions: no new function exceeds ~50 lines without clear reason
- [x] A-022 No magic strings: header/key names are named constants where reused
- [x] A-023 Tests first: the failing tests were committed before the implementation (history shows the order)

### Security

- [x] A-024 R7: No error or output path prints the config file's contents (it holds credentials)

## Notes

- Check items as you review: `- [x]`
- All acceptance items must pass before `/fab-continue` (hydrate)
- If an item is not applicable, mark checked and prefix with **N/A**: `- [x] A-NNN **N/A**: {reason}`

## Deletion Candidates

- `src/internal/events/events.go:110` — `Snapshot.Body` lost its last reader when TOML status switched to parsed entries. The TOML, named-JSON and nested-JSON installers still retain raw configuration in it.

## Deferred Findings

- should-fix — `src/internal/events/install_toml.go:579` — Empty marker pairs use a content counter, but each closing marker still marks the full nested interval for deletion. Record each removed line once.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Confident | Multiline `command` values may refuse the file rather than be decoded | Intake allows it; kimi writes single-line strings; refusal is the safe posture | S:65 R:80 A:70 D:65 |
| 2 | Confident | Install places the fresh block at the former begin-marker position when at a table boundary, else EOF | Intake assumption 8; keeps existing upsert behavior and byte round trip | S:60 R:85 A:75 D:60 |
| 3 | Confident | Extra keys in an owned table or duplicate copies read `stale` | Intake assumption 7; mirrors "exactly what install writes" in other installers | S:70 R:85 A:70 D:60 |
| 4 | Confident | Generic test may accept documented known limitations (number-spelling, whitespace reinstall) for JSON installers | Memory records them as deferred known limitations | S:60 R:85 A:75 D:65 |
| 5 | Certain | Existing marker-refusal tests are rewritten to the new contract | Test Integrity (a): spec changed | S:85 R:85 A:90 D:85 |

5 assumptions (1 certain, 4 confident, 0 tentative).
