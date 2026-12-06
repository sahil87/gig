# Plan: Agent CLI lifecycle events — `events:` and `gig events`

**Change**: 261206-t8nb-agent-cli-lifecycle-events
**Intake**: `intake.md`

## Requirements

### Events definition: the `events:` key

**R1** A CLI definition SHALL carry an optional `events:` key with `installer: {reader: <name>}`, `path`, `moments` (a map from moment to a non-empty list of `{event, matcher?}`), optional `payload` (`chat_field`, `mid_turn_sources`, `idle_field`), optional `reply` and optional `note`. `installer` and `path` are required when `events` is present; at least one moment is required.

**R2** The moment vocabulary SHALL be the closed list `session_start`, `turn_start`, `tool_start`, `tool_end`, `waiting`, `idle`, `session_end`. An unknown moment key, an unknown installer reader, an unknown payload key, or a malformed `path` (outside the `~`, `~/…`, `/…`, `${NAME:-default}…` grammar) SHALL make that definition invalid and skipped with a warning, never fail the load.

**R3** `extends` SHALL merge `events` per sub-key: `installer`, `path`, `reply` and `note` are child-wins when present; `moments` merge per moment (a child's list replaces the parent's for that moment); `payload` merges per field.

**R4** `gig clis --json` without `--full` SHALL stay byte-identical to today. `gig clis show <name> --json`, `gig clis show` YAML and `gig clis --json --full` SHALL carry `events` when the flattened definition has it.

### The installed command and placeholders

**R5** For each `(moment, {event, matcher})` the installed command SHALL be `/bin/sh -c '<quoted argv> >/dev/null 2>&1; exit 0' gig-events:<tool>` (and for a definition with `reply`, `; printf "%s\n" <quoted reply>` instead of `; exit 0`), where `<quoted argv>` is POSIX single-quote quoting. The whole body is single-quoted again as the `sh -c` argument, so any argv survives. An argv element containing a control character (< 0x20 or 0x7f) SHALL be refused (exit 2) before any file is read.

**R6** The argv placeholders `{cli}`, `{moment}`, `{chat_field}`, `{mid_turn_sources}` (comma-joined) and `{idle_field}` SHALL be substituted textually per CLI and moment at install time; a placeholder with no value becomes the empty string, and any other `{…}` token SHALL be refused (exit 2) before anything is written.

**R7** The installed entry SHALL keep the observer contract: the CLI's payload reaches the command on stdin unchanged, the command's stdout and stderr are discarded, and the entry always exits 0 (agy's `reply` is the only thing printed). Ownership SHALL be decided by the whole command matching `/bin/sh -c '…' gig-events:<tool>`; a handler whose command merely contains the mark elsewhere is not gig's.

### Installers

**R8** Five built-in installers SHALL be selected by data:
- `nested-json` (claude, codex, gemini): edits `hooks → <Event> → [{matcher?, hooks: [{type, command}]}]` in a JSON settings file, keeping other tools' and the person's entries and order.
- `named-json` (agy): owns exactly the top-level key `gig-<tool>` in a named-hooks document, whose value maps event → flat `{type, command, timeout}` handlers.
- `hook-file` (copilot): owns the whole file `<path>/gig-<tool>.json` (mode 0600), `{"version": 1, "hooks": {<event>: [{type, command, matcher?}]}}`; owned only if it parses and every command carries this tool's mark.
- `toml-block` (kimi): upserts/removes a marker block `# >>> gig events: <tool> >>>` … `# <<< gig events: <tool> <<<` of `[[hooks]]` tables in a person-owned TOML file, byte-exactly, with no TOML parser.
- `opencode-plugin` (opencode): owns the whole file `<path>/gig-<tool>.js` (mode 0644), first line `// managed-by: gig events --by <tool> — do not edit`, a 2.4.4 plugin `export default { id, setup(ctx) }` that subscribes with `ctx.event.subscribe({types}, handler)`, applies the root-session rule and spawns the caller's argv with the payload on stdin.

**R9** Every installer SHALL write safely: read with a 4 MiB cap and refuse a non-regular file without blocking; treat a missing file as empty; treat an empty/whitespace JSON file as `{}`; refuse a malformed JSON document, a non-object top level, or a malformed marker block (exit 1, file untouched); write through symlinks atomically preserving the target's mode (new files 0600 for JSON/TOML, 0644 for the plugin); edit JSON order-preservingly (key order, `json.Number`, no HTML escaping, detected indent, kept trailing newline) so `rm` restores a canonical file byte-for-byte; never print a config file (messages and `--dry-run` name only gig's own entries).

**R10** Re-running `install` with the same argv SHALL be `unchanged` and not rewrite the file. Two tools installing side by side SHALL each keep only their own entries; `rm --by <tool>` SHALL remove only that tool's entries, keep the person's handlers in a mixed matcher group, and delete a whole owned file and best-effort prune its now-empty parent.

### The `gig events` commands

**R11** `gig events ls [cli] [--json]` SHALL list, without a name, the installed CLIs with `events` in `gig clis` order; with a name, that CLI whether installed or not (a CLI without `events` is a row with `installer: null`; an unknown name is exit 1 with a near-miss suggestion). Each row carries `cli`, `installed`, `installer`, `path`, `found`, `moments` (vocabulary order), `tools` (sorted) and `note`.

**R12** `gig events install --by <tool> [--cli C]… [--dry-run] [--json] -- <argv…>` SHALL validate `--by`, argv and placeholders before reading any file (exit 2 on failure), install into every installed CLI with `events` (or the named ones), remove that tool's existing entries then add the desired ones, record `~/.config/gig/events.d/<tool>.yaml` `{argv}`, and process each CLI independently (exit 1 when any target failed). `--dry-run` writes neither configs nor the record.

**R13** `gig events rm --by <tool> [--cli C]… [--dry-run] [--json]` SHALL remove only that tool's entries, not be gated on `PATH`, delete the record when run without `--cli`, and honour `--dry-run`. An unowned file at gig's name is left untouched.

**R14** `gig events status [--json]` SHALL report, per `(cli, tool)`, `present`, `current` (entries exactly what install would write from the record's argv and the current definition), `runnable` (the record's `argv[0]` resolves, `null` without a record) and `detail`, and exit 1 when any installed CLI has a stale (present, not current) or dangling (present, not runnable) row. Reading is fail-open.

### Docs, support matrix and doctor

**R15** `docs/site/clis.md` SHALL gain a **Lifecycle events** table for all seven CLIs plus a paragraph on `gig events` and the observer contract; gemini's row SHALL be marked unverified. `README.md` SHALL name the `events` commands. `docs/site/skill.md` SHALL document the surface at net-zero lines (the 150-line limit is test-enforced) and be synced. Help text SHALL carry each command's exit codes and examples, and the help-dump tests SHALL cover the new commands. `docs/demos/events.demo` SHALL exist.

**R16** `gig doctor` SHALL add one `events:<cli>` row per installed CLI with marked entries, computed from the same code as `gig events status` (file reads only), `OK` when current and **`Warn`** (never `Fail`) when stale or dangling, and still exit 0.

### Non-Goals

- No `--adopt` flag; hexokit removes its own old `run-kit` marks (intake decision).
- No change to `gig who --json`, `gig start`, `gig run`, resolution, presets or the context hook.
- No hexokit edits.

### Design Decisions

**JSON editing.** The settings editor parses JSON into an ordered tree that keeps each scalar's exact source text, using a small hand-written parser rather than `map[string]any`. Re-encoding uses the detected indent unit, no HTML escaping, and the original trailing-newline state, so a canonical file round-trips byte-for-byte while any other file stays semantically identical. (Why: the brief requires order preservation and byte-exact `rm`; `encoding/json` sorts keys and escapes `&`, `<`, `>`.)

**Installer selection.** `events.installer.reader` names one of the five installers; the events package owns the per-installer logic behind one interface so definitions stay data (Constitution V). (Why: the intake's port-not-rewrite requirement.)

**Status comparison.** `current` compares the set of present `(event, matcher, command, type, timeout)` entries for a tool against the set `install` would write from the record's argv and the current definition, so a changed definition, argv, missing/extra moment, timeout or hand-edited entry all read as stale. Whole-file and block installers compare their content. Status reads one snapshot per CLI, so a report is internally consistent and each config is read once. (Why: robust without needing to reverse-map commands to moments.)

**Shared config paths (review cycle 1).** A definition that inherits another's `events.path` (a child of claude, say) writes the same file. Only the first definition in **name order** owns a config path: install reports the duplicate as a failed row naming both CLIs, rm and status visit only the owner. (Why: two CLIs' entries under one file cannot be told apart by their mark and would clobber each other; name order keeps the owner deterministic regardless of `--cli` order, and the shipped parent always sorts before a user child.)

**Concurrent writers (review cycle 1).** gig's own read–modify–write on a config file is serialized with an exclusive `flock` on a hidden `.gig-events.lock` beside the target, and the file is re-read under the lock, so two concurrent gig processes cannot drop each other's entries. The agent CLI itself stays outside the lock: a CLI rewriting its own settings while gig holds the lock can still race, which is why every write is atomic and ownership is decided on content. (Why: the lock covers the writer gig controls; the residual race with the CLI is unavoidable and documented.)

**Whole-file removal and symlinks (review cycle 1).** `rm` of a whole gig-owned file removes the regular file at the resolved target — never the symlink at gig's own name, and never a symlinked directory (pruning only removes a real, empty directory). Symlink resolution is bounded; a chain past the bound is refused, not written through. (Why: os.Remove on a symlink-to-directory succeeds even when the target holds the person's files.)

**OpenCode 2.4.4 plugin API, confirmed at apply and re-read at review cycle 1 (2026-12-06).** The installed package is `/home/linuxbrew/.linuxbrew/Cellar/opencode/2.4.4/bin/opencode` (a Bun-compiled binary; the SDK is embedded in it, read from its strings without starting a session or calling a model). The plugin loader requires a plugin object with a `setup()` function (`Expected plugin to have a setup() function`; the loader calls `e.setup(ctx)`) and a non-empty name/id (`Expected plugin to be an object` / `Expected plugin to have a non-empty name`). The plugin context factory builds `event:{subscribe:(o)=>z(e.event.subscribe({types:o?.types}).pipe(...),o)}`, and `z` is `Plugin.Event.makeStreams`, whose return value is `{[Symbol.asyncIterator](){…}}` — **`ctx.event.subscribe({types})` returns an async iterable the plugin iterates with `for await`**, not a callback registration. The same factory exposes `session:{…get:s(P["session.get"], e.session.get)…}`; the internal client calls `client.session.get({sessionID})` and the route is `/api/session/:sessionID` with `params:{sessionID}` — **`ctx.session.get` takes `{sessionID}`**. The event envelope carries `type` and `data.sessionID` (consumer code: `if (s.type==="permission.asked" && (s.data.sessionID===…))`). Still not observed: the plugin file actually loading inside OpenCode (`opencode plugin list` lists configured plugins only; no session was started), so the Go test drives the generated plugin under plain `node` with a fake ctx implementing these exact signatures.



## Tasks

### Phase 1: Shared machinery and Claude (part 1)

- [x] T001 [docs] Write the failing round-trip and unit tests for the moment vocabulary, `events:` parsing/validation/`extends` merge, the installed-command builder and placeholder substitution in `src/internal/clis/events_test.go` and `src/internal/events/command_test.go`; commit them with a `test:` message. <!-- R1,R2,R3,R5,R6,R7 -->
- [ ] T002 [docs] Write the failing black-box tests for `gig events ls|install|rm|status` against fake `claude` (empty config, person's hooks, re-install, `rm` restore, `--dry-run`, two tools, malformed/FIFO/symlink, status stale/dangling, `clis --json` byte-identical) in `src/cmd/gig/events_test.go`; commit them with a `test:` message. <!-- R4,R8,R9,R10,R11,R12,R13,R14 --> <!-- rework: review cycle 1 must-fix findings -->
- [ ] T003 Add `Events`, `EventHook`, `EventPayload` and the moment vocabulary to `src/internal/clis/definition.go`, the raw/merge/validation logic to `raw.go` and `flatten.go`, and wire `events` into `Full`/`YAMLView`; commit with a `feat:` message. <!-- R1,R2,R3,R4 --> <!-- rework: review cycle 1 must-fix findings -->
- [ ] T004 Implement `src/internal/events/` (command builder, order-preserving JSON editor, safe read/write, `nested-json` installer, record, list, install, rm, status); commit with a `feat:` message. <!-- R5,R6,R7,R8,R9,R10,R14 --> <!-- rework: review cycle 1 must-fix findings -->
- [ ] T005 Add `src/cmd/gig/events.go` (thin cobra constructors, `--json`/`--dry-run`/`--cli`/`--by`, text rendering in `src/internal/render`) and register the command in `main.go`; commit with a `feat:` message. <!-- R11,R12,R13 --> <!-- rework: review cycle 1 must-fix findings -->
- [x] T006 Add the `events:` block to `src/internal/clis/shipped/claude.yaml`; commit with a `feat:` message. <!-- R8 -->

### Phase 2: Codex, Gemini (parts 2–3)

- [x] T007 Write failing tests covering Codex (`nested-json`, `$CODEX_HOME/hooks.json`) and Gemini (`nested-json`, `~/.gemini/settings.json`, unverified); commit with a `test:` message. <!-- R8,R9 -->
- [x] T008 Add `events:` to `src/internal/clis/shipped/codex.yaml` and `gemini.yaml`; commit with a `feat:` message. <!-- R8 -->

### Phase 3: agy (part 4)

- [x] T009 Write failing tests for the `named-json` installer and agy's definition (the `gig-<tool>` key, `timeout: 30`, the `{}` reply, `idle_field`); commit with a `test:` message. <!-- R8,R9 -->
- [ ] T010 Implement the `named-json` installer in `src/internal/events/install_named.go` and add `events:` to `agy.yaml`; commit with a `feat:` message. <!-- R8,R9 --> <!-- rework: review cycle 1 must-fix findings -->

### Phase 4: Copilot (part 5)

- [x] T011 Write failing tests for the `hook-file` installer and Copilot's definition; commit with a `test:` message. <!-- R8,R9 -->
- [ ] T012 Implement the `hook-file` installer in `src/internal/events/install_hookfile.go` and add `events:` to `copilot.yaml`; commit with a `feat:` message. <!-- R8,R9 --> <!-- rework: review cycle 1 must-fix findings -->

### Phase 5: Kimi (part 6)

- [x] T013 Write failing tests for the `toml-block` installer and Kimi's definition (block upsert/remove byte-exact, malformed block refusal); commit with a `test:` message. <!-- R8,R9 -->
- [ ] T014 Implement the `toml-block` installer in `src/internal/events/install_toml.go` and add `events:` to `kimi.yaml`; commit with a `feat:` message. <!-- R8,R9 --> <!-- rework: review cycle 1 must-fix findings -->

### Phase 6: OpenCode (part 7)

- [x] T015 Write failing tests for the `opencode-plugin` installer and the node-run plugin (root-session rule, payload on stdin); commit with a `test:` message. <!-- R8,R9 -->
- [ ] T016 Implement the `opencode-plugin` installer in `src/internal/events/install_opencode.go` and add `events:` to `opencode.yaml`; commit with a `feat:` message. <!-- R8,R9 --> <!-- rework: review cycle 1 must-fix findings -->

### Phase 7: Docs and doctor (part 8)

- [x] T017 Write failing tests for the `gig doctor` `events:<cli>` rows (OK/Warn, exit 0) and the help-dump coverage; commit with a `test:` message. <!-- R15,R16 -->
- [x] T018 Implement the doctor `events:` rows in `src/internal/doctor/` (constant `CheckEventsPrefix`, file reads only); commit with a `feat:` message. <!-- R16 -->
- [x] T019 Update `docs/site/clis.md`, `README.md`, `docs/site/skill.md` (net-zero, then `just sync-skill`), help text and `docs/demos/events.demo`; commit with a `docs:` message. <!-- R15 -->

## Execution Order

T001–T002 write and commit the shared tests before T003–T006. In each later part the `test:` task precedes its `feat:` task. Run `go vet ./...` and `just test` after each phase.

## Acceptance

### Functional Completeness

- [x] A-001 R1: Every shipped definition carries an `events:` block that parses and validates; an invalid `events` key skips only that definition with a warning. <!-- Review: All seven definitions appeared in the full binary output. The invalid-child tests passed. -->
- [x] A-002 R2: Unknown moments, installers, payload keys and malformed paths are rejected; the vocabulary is the seven listed moments. <!-- Review: TestEventsValidation passed for the closed vocabulary, reader, payload keys, nonempty hooks and path grammar. -->
- [ ] A-003 R3: `extends` merges `events` per sub-key, `moments` per moment and `payload` per field. <!-- Review: Explicitly empty reply, note and idle_field on an agy child inherited the parent’s values (src/internal/clis/events.go:123). -->
- [ ] A-004 R4: `gig clis --json` is byte-identical to the committed fixture; `show`/`--full` carry `events`. <!-- Review: The complete seven-row output matched the merge-base build byte-for-byte. The committed fixture contains four rows, so it cannot verify this acceptance item (src/cmd/gig/clis_test.go:391). -->
- [x] A-005 R5: The installed command has the documented `/bin/sh -c` form and a control character in argv is exit 2. <!-- Review: The shell round-trip and binary control-character rejection tests passed. -->
- [x] A-006 R6: The five placeholders substitute per moment; an unknown placeholder is exit 2 with nothing written. <!-- Review: The five-placeholder unit test and binary unknown-placeholder rejection test passed. -->
- [ ] A-007 R7: An installed entry keeps the payload on stdin, discards output and exits 0 (printing only agy's `{}`); ownership matches the whole command. <!-- Review: A shell builtin can bypass the success tail, and MarkedTool accepts commands with an extra quoted argument before the mark (src/internal/events/command.go:29,132). -->
- [ ] A-008 R8: All five installers produce their documented native shapes and marks, exercised through a shipped CLI each. <!-- Review: The installed OpenCode 2.4.4 SDK returns an async iterable. The generated plugin discards it and its test fake accepts a callback (src/internal/events/install_opencode.go:142). -->
- [ ] A-009 R9: Non-regular files are refused without blocking, malformed files are never clobbered, symlinks survive, and no config file is ever printed. <!-- Review: The JSON parser accepts invalid scalars, TOML ownership can cross another tool’s block, and whole-file removal unlinks dotfiles symlinks (jsonedit.go:183, install_toml.go:176, fileio.go:116 in src/internal/events). -->
- [ ] A-010 R10: Re-install is `unchanged`; two tools coexist; `rm` keeps the person's handlers and restores a canonical file byte-for-byte. <!-- Review: Claude, Codex and Gemini rewrote a current config on reinstall after a second tool installed. An unrelated empty event also disappeared (src/internal/events/install_nested.go:72,131). -->
- [x] A-011 R11: `gig events ls` lists exactly the installed CLIs, a named uninstalled one, and refuses an unknown name with a suggestion. <!-- Review: Verified installed filtering, a named uninstalled row, and the claud → claude suggestion through the binary. The ls test harness has a separate PATH-isolation defect. -->
- [ ] A-012 R12: `install` validates before writing, records `events.d/<tool>.yaml`, writes nothing under `--dry-run`, and exits 1 when any CLI failed while the others proceed. <!-- Review: Install ignored a record write failure, discarded a pre-dash positional argument and abandoned a valid target when another name was unknown (src/internal/events/events.go:217 and src/cmd/gig/events.go:193,347). -->
- [ ] A-013 R13: `rm` removes only the tool's entries, works without the CLI on `PATH`, and deletes the record only without `--cli`. <!-- Review: Unrestricted rm silently ignored a failed record deletion. Whole-file removal can unlink the person’s hooks-directory symlink (src/internal/events/events.go:259 and fileio.go:116). -->
- [ ] A-014 R14: `status` reports stale and dangling rows and exits 1 for an installed CLI; current rows exit 0. <!-- Review: Malformed settings produced a missing row and exit 0. Changing an agy handler’s timeout also produced current and exit 0 (src/internal/events/events.go:296 and install_named.go:153). -->
- [x] A-015 R15: The Lifecycle events table, README, skill page (net-zero and synced), help text, help-dump and demo exist. <!-- Review: Both skill copies matched at 150 lines, equal to the base count. Verified all four help-dump entries, docs, matrix and demo. -->
- [ ] A-016 R16: `gig doctor` shows `events:<cli>` OK/Warn and still exits 0 on stale entries. <!-- Review: The Claude OK/Warn tests passed. Doctor consumes the same incomplete comparison that marks hand-edited agy handlers current (src/internal/doctor/events.go:59 and src/internal/events/install_named.go:153). -->

### Scenario Coverage

- [ ] A-017 R8: Install into an empty config and into one with a person's own hooks (including a number above 2^53 and a string containing `&&`) preserves the person's content and order. <!-- Review: Mixed populated hooks, large numbers and && passed the round-trip test. An empty personal event array was removed during install (src/internal/events/install_nested.go:131). -->
- [x] A-018 R9: `--dry-run` leaves config bytes and mtime unchanged, writes no record, and a fake secret in the fixture never appears on stdout or stderr. <!-- Review: An isolated all-CLI dry-run preserved the fixture bytes and mtime, omitted the synthetic secret on both streams, and created no record. -->
- [x] A-019 R14: A status row is stale after a hand-edited command or a changed user definition and dangling after the record's binary leaves `PATH`. <!-- Review: Verified stale after replacing a definition’s native event, stale after editing a command, and dangling after the observer executable disappeared. -->

### Edge Cases & Error Handling

- [ ] A-020 R9: A FIFO at the config path is refused without hanging; a malformed JSON document and a broken kimi block refuse that CLI with the file untouched while other CLIs are written. <!-- Review: The agent-config FIFO and missing Kimi end-marker tests passed. Invalid JSON scalars were rewritten, and overlapping Kimi blocks lack validation (src/internal/events/jsonedit.go:183 and install_toml.go:176). -->
- [ ] A-021 R12: `--by` missing or invalid, an empty argv, and an unknown `--cli` give the documented exit codes. <!-- Review: The CLI rejected the valid tool name Bad_Name and accepted a 65-character name (src/internal/events/command.go:32). -->

### Code Quality

- [ ] A-022 Pattern consistency: the command layer parses flags and calls `internal/`, tests run the built binary under a temp `HOME`, and errors use the schema-1 envelope and toolkit exit codes. <!-- Review: TestEventsLs failed with a fake gemini on the host PATH. The Node test inherits the host environment (src/cmd/gig/events_test.go:29 and events_opencode_test.go:85). -->
- [ ] A-023 No duplication: shared logic (command builder, JSON editor, safe write, installer interface) lives once in `internal/events`. <!-- Review: New code duplicates CLI completion and argv-list decoding (src/cmd/gig/events.go:387 and src/internal/events/record.go:80). -->
- [ ] A-024 Readability: no god functions; magic marks, modes and limits are named constants. <!-- Review: Status combines collection, sorting, file access and comparison across two passes. The 16-link cutoff is an unnamed literal (src/internal/events/events.go:274 and fileio.go:49). -->

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Five installers behind one interface selected by `events.installer.reader` | Constitution V and the intake's port-not-rewrite requirement | S:90 R:85 A:90 D:95 |
| 2 | Certain | Order-preserving JSON editor keeps exact scalar source text and re-encodes with the detected indent | Brief requires byte-exact `rm`; `encoding/json` sorts keys and escapes HTML | S:85 R:80 A:85 D:85 |
| 3 | Confident | `current` compares `(event, matcher, command)` sets for nested/named JSON and whole content for file/block installers | Robust without reverse-mapping commands to moments | S:75 R:85 A:80 D:75 |
| 4 | Confident | A `hook-file` at gig's name that is not owned is reported `failed` on install and left untouched on `rm` | Safer than silently succeeding; intake says leave it untouched | S:65 R:80 A:75 D:70 |
| 5 | Confident | The OpenCode plugin reads `event.data` first, then `event.properties`, and resolves roots via `ctx.session.get` | 2.4.4 envelope is `{id, created, type, data}`; the fake ctx in tests supplies `session.get` | S:60 R:75 A:65 D:65 |
| 6 | Certain | `docs/site/skill.md` edits are net-zero and `just sync-skill` runs | Rule 9 and the test-enforced 150-line limit | S:90 R:90 A:95 D:95 |
| 7 | Certain | `gig doctor` `events:` rows Warn, never Fail | Intake assumption 18; `events status` is the exit-1 gate | S:85 R:85 A:90 D:85 |
| 8 | Confident | A named-json value includes `matcher` only when the definition sets one; agy defines none | agy's verified flat-handler shape carries type/command/timeout | S:65 R:80 A:75 D:70 |

## Deletion Candidates

- None — this change adds new functionality without making existing code redundant.

## Deferred Findings

- should-fix — `src/cmd/gig/events_gemini_test.go:12` — Complete the GC brief’s per-CLI test matrix. Gemini only checks one matcher. Most installers lack dry-run, replacement, coexistence or stale/dangling coverage.
- should-fix — `src/internal/events/events.go:301` — Return an empty array for an empty status collection. A clean home produces result: null, which breaks clients that iterate the rows.
- should-fix — `src/internal/events/events.go:274` — A-024 remains open. Status traverses all installers twice and rereads each config per recorded tool. One snapshot per CLI would simplify error handling and keep each report internally consistent.
- should-fix — `docs/site/clis.md:47` — The Claude row lists idle under waiting. The shipped waiting matcher includes elicitation_dialog, while idle_prompt maps to idle.
- should-fix — `src/cmd/gig/events.go:416` — Send text-mode install and rm failure diagnostics to stderr and include the affected path. A JSON parse refusal currently reaches stdout without the path.
