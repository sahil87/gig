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

**Status comparison.** `current` compares the set of present `(event, matcher, command)` entries for a tool against the set `install` would write from the record's argv and the current definition, so a changed definition, argv, missing/extra moment or hand-edited entry all read as stale. Whole-file and block installers compare their content. (Why: robust without needing to reverse-map commands to moments.)

**OpenCode 2.4.4 plugin API, confirmed at apply (2026-12-06).** The installed package is `/home/linuxbrew/.linuxbrew/Cellar/opencode/2.4.4/bin/opencode` (a Bun-compiled binary). Read from its strings without starting a session or calling a model: the plugin loader requires a plugin object with a `setup()` function (`Expected plugin to have a setup() function`, and the loader calls `e.setup(ctx)`), a plugin object with a non-empty name/id (`Expected plugin to be an object` / `Expected plugin to have a non-empty name`), and the event stream is `event.subscribe` with a `{types}` query (`Subscribe to events` / `event.subscribe({types:[…]})` appears in the CLI's own internal plugins). Not observed: the plugin file actually loading or firing — `opencode plugin list` lists configured plugins only and we did not start a session, so the envelope `{id, created, type, data}` and `event.data.sessionID` remain the intake's binary-strings reading. The template reads `event.data` first and falls back to `event.properties`, and the Go test drives the generated plugin under plain `node` with a fake `ctx`.


## Tasks

### Phase 1: Shared machinery and Claude (part 1)

- [x] T001 [docs] Write the failing round-trip and unit tests for the moment vocabulary, `events:` parsing/validation/`extends` merge, the installed-command builder and placeholder substitution in `src/internal/clis/events_test.go` and `src/internal/events/command_test.go`; commit them with a `test:` message. <!-- R1,R2,R3,R5,R6,R7 -->
- [x] T002 [docs] Write the failing black-box tests for `gig events ls|install|rm|status` against fake `claude` (empty config, person's hooks, re-install, `rm` restore, `--dry-run`, two tools, malformed/FIFO/symlink, status stale/dangling, `clis --json` byte-identical) in `src/cmd/gig/events_test.go`; commit them with a `test:` message. <!-- R4,R8,R9,R10,R11,R12,R13,R14 -->
- [x] T003 Add `Events`, `EventHook`, `EventPayload` and the moment vocabulary to `src/internal/clis/definition.go`, the raw/merge/validation logic to `raw.go` and `flatten.go`, and wire `events` into `Full`/`YAMLView`; commit with a `feat:` message. <!-- R1,R2,R3,R4 -->
- [x] T004 Implement `src/internal/events/` (command builder, order-preserving JSON editor, safe read/write, `nested-json` installer, record, list, install, rm, status); commit with a `feat:` message. <!-- R5,R6,R7,R8,R9,R10,R14 -->
- [x] T005 Add `src/cmd/gig/events.go` (thin cobra constructors, `--json`/`--dry-run`/`--cli`/`--by`, text rendering in `src/internal/render`) and register the command in `main.go`; commit with a `feat:` message. <!-- R11,R12,R13 -->
- [x] T006 Add the `events:` block to `src/internal/clis/shipped/claude.yaml`; commit with a `feat:` message. <!-- R8 -->

### Phase 2: Codex, Gemini (parts 2–3)

- [x] T007 Write failing tests covering Codex (`nested-json`, `$CODEX_HOME/hooks.json`) and Gemini (`nested-json`, `~/.gemini/settings.json`, unverified); commit with a `test:` message. <!-- R8,R9 -->
- [x] T008 Add `events:` to `src/internal/clis/shipped/codex.yaml` and `gemini.yaml`; commit with a `feat:` message. <!-- R8 -->

### Phase 3: agy (part 4)

- [x] T009 Write failing tests for the `named-json` installer and agy's definition (the `gig-<tool>` key, `timeout: 30`, the `{}` reply, `idle_field`); commit with a `test:` message. <!-- R8,R9 -->
- [x] T010 Implement the `named-json` installer in `src/internal/events/install_named.go` and add `events:` to `agy.yaml`; commit with a `feat:` message. <!-- R8,R9 -->

### Phase 4: Copilot (part 5)

- [x] T011 Write failing tests for the `hook-file` installer and Copilot's definition; commit with a `test:` message. <!-- R8,R9 -->
- [x] T012 Implement the `hook-file` installer in `src/internal/events/install_hookfile.go` and add `events:` to `copilot.yaml`; commit with a `feat:` message. <!-- R8,R9 -->

### Phase 5: Kimi (part 6)

- [x] T013 Write failing tests for the `toml-block` installer and Kimi's definition (block upsert/remove byte-exact, malformed block refusal); commit with a `test:` message. <!-- R8,R9 -->
- [x] T014 Implement the `toml-block` installer in `src/internal/events/install_toml.go` and add `events:` to `kimi.yaml`; commit with a `feat:` message. <!-- R8,R9 -->

### Phase 6: OpenCode (part 7)

- [x] T015 Write failing tests for the `opencode-plugin` installer and the node-run plugin (root-session rule, payload on stdin); commit with a `test:` message. <!-- R8,R9 -->
- [x] T016 Implement the `opencode-plugin` installer in `src/internal/events/install_opencode.go` and add `events:` to `opencode.yaml`; commit with a `feat:` message. <!-- R8,R9 -->

### Phase 7: Docs and doctor (part 8)

- [x] T017 Write failing tests for the `gig doctor` `events:<cli>` rows (OK/Warn, exit 0) and the help-dump coverage; commit with a `test:` message. <!-- R15,R16 -->
- [x] T018 Implement the doctor `events:` rows in `src/internal/doctor/` (constant `CheckEventsPrefix`, file reads only); commit with a `feat:` message. <!-- R16 -->
- [x] T019 Update `docs/site/clis.md`, `README.md`, `docs/site/skill.md` (net-zero, then `just sync-skill`), help text and `docs/demos/events.demo`; commit with a `docs:` message. <!-- R15 -->

## Execution Order

T001–T002 write and commit the shared tests before T003–T006. In each later part the `test:` task precedes its `feat:` task. Run `go vet ./...` and `just test` after each phase.

## Acceptance

### Functional Completeness

- [ ] A-001 R1: Every shipped definition carries an `events:` block that parses and validates; an invalid `events` key skips only that definition with a warning.
- [ ] A-002 R2: Unknown moments, installers, payload keys and malformed paths are rejected; the vocabulary is the seven listed moments.
- [ ] A-003 R3: `extends` merges `events` per sub-key, `moments` per moment and `payload` per field.
- [ ] A-004 R4: `gig clis --json` is byte-identical to the committed fixture; `show`/`--full` carry `events`.
- [ ] A-005 R5: The installed command has the documented `/bin/sh -c` form and a control character in argv is exit 2.
- [ ] A-006 R6: The five placeholders substitute per moment; an unknown placeholder is exit 2 with nothing written.
- [ ] A-007 R7: An installed entry keeps the payload on stdin, discards output and exits 0 (printing only agy's `{}`); ownership matches the whole command.
- [ ] A-008 R8: All five installers produce their documented native shapes and marks, exercised through a shipped CLI each.
- [ ] A-009 R9: Non-regular files are refused without blocking, malformed files are never clobbered, symlinks survive, and no config file is ever printed.
- [ ] A-010 R10: Re-install is `unchanged`; two tools coexist; `rm` keeps the person's handlers and restores a canonical file byte-for-byte.
- [ ] A-011 R11: `gig events ls` lists exactly the installed CLIs, a named uninstalled one, and refuses an unknown name with a suggestion.
- [ ] A-012 R12: `install` validates before writing, records `events.d/<tool>.yaml`, writes nothing under `--dry-run`, and exits 1 when any CLI failed while the others proceed.
- [ ] A-013 R13: `rm` removes only the tool's entries, works without the CLI on `PATH`, and deletes the record only without `--cli`.
- [ ] A-014 R14: `status` reports stale and dangling rows and exits 1 for an installed CLI; current rows exit 0.
- [ ] A-015 R15: The Lifecycle events table, README, skill page (net-zero and synced), help text, help-dump and demo exist.
- [ ] A-016 R16: `gig doctor` shows `events:<cli>` OK/Warn and still exits 0 on stale entries.

### Scenario Coverage

- [ ] A-017 R8: Install into an empty config and into one with a person's own hooks (including a number above 2^53 and a string containing `&&`) preserves the person's content and order.
- [ ] A-018 R9: `--dry-run` leaves config bytes and mtime unchanged, writes no record, and a fake secret in the fixture never appears on stdout or stderr.
- [ ] A-019 R14: A status row is stale after a hand-edited command or a changed user definition and dangling after the record's binary leaves `PATH`.

### Edge Cases & Error Handling

- [ ] A-020 R9: A FIFO at the config path is refused without hanging; a malformed JSON document and a broken kimi block refuse that CLI with the file untouched while other CLIs are written.
- [ ] A-021 R12: `--by` missing or invalid, an empty argv, and an unknown `--cli` give the documented exit codes.

### Code Quality

- [ ] A-022 Pattern consistency: the command layer parses flags and calls `internal/`, tests run the built binary under a temp `HOME`, and errors use the schema-1 envelope and toolkit exit codes.
- [ ] A-023 No duplication: shared logic (command builder, JSON editor, safe write, installer interface) lives once in `internal/events`.
- [ ] A-024 Readability: no god functions; magic marks, modes and limits are named constants.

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
