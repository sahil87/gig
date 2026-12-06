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
- `opencode-plugin` (opencode): owns the whole file `<path>/gig-<tool>.js` (mode 0644), first line `// managed-by: gig events --by <tool> — do not edit`, a 2.4.4 plugin `export default { id, setup(ctx) }` that iterates the async iterable `ctx.event.subscribe({types})` returns, applies the root-session rule and spawns the caller's argv with the payload on stdin.

**R9a** An events `path` whose expanded form (after `~` and `${NAME:-default}` expansion, so an environment value cannot smuggle one in) contains a `..` component — or any symlink target met while resolving it that contains a `..` component — SHALL be refused before any file is read or written (user decision, round 9): `install` and `rm` refuse that target (exit 1, the message names the expanded path and says `..` is not allowed in an events path, including in a symlink target), and `ls`, `status` and `gig doctor` report it as a detail/error row for that CLI (counted as stale on an installed CLI). No path-resolution code needs to interpret `..` after this check. Existence (`found`) and whole-file parent pruning operate on the configured path with real symlinks only: `found` follows the configured path (a symlink loop or over-limit chain is `found: false` with the resolution error in `detail`), and pruning removes only the actual parent directory of the removed file, only when it is a real (non-symlink) empty directory equal to the configured directory. <!-- revised in manual rework round 8 (user decision 2026-12-06): refuse `..` instead of resolving it -->

**R9** Every installer SHALL write safely: read with a 4 MiB cap and refuse a non-regular file without blocking; treat a missing file as empty; treat an empty/whitespace JSON file as `{}`; refuse a malformed JSON document, a non-object top level, or a malformed marker block (exit 1, file untouched); write through symlinks atomically preserving the target's mode (new files 0600 for JSON/TOML, 0644 for the plugin); edit JSON order-preservingly (key order, `json.Number`, no HTML escaping, detected indent, kept trailing newline) so `rm` restores a canonical file byte-for-byte; never print a config file (messages and `--dry-run` name only gig's own entries). A marker's tool name is validated with `roles.ValidName` before it is used; a malformed or invalid marker is identified only by file path and line number, never by its text. <!-- revised in review cycle 3 -->

**R10** Re-running `install` with the same argv SHALL be `unchanged` and not rewrite the file. Two tools installing side by side SHALL each keep only their own entries; `rm --by <tool>` SHALL remove only that tool's entries, keep the person's handlers in a mixed matcher group, and delete a whole owned file and best-effort prune its now-empty parent.

### The `gig events` commands

**R11** `gig events ls [cli] [--json]` SHALL list, without a name, the installed CLIs with `events` in `gig clis` order; with a name, that CLI whether installed or not (a CLI without `events` is a row with `installer: null`; an unknown name is exit 1 with a near-miss suggestion). Each row carries `cli`, `installed`, `installer`, `path`, `found`, `moments` (vocabulary order), `tools` (sorted) and `note`.

**R12** `gig events install --by <tool> [--cli C]… [--dry-run] [--json] -- <argv…>` SHALL validate `--by`, argv and placeholders before reading any file (exit 2 on failure), install into every installed CLI with `events` (or the named ones), remove that tool's existing entries then add the desired ones, record `~/.config/gig/events.d/<tool>.yaml` `{argv}`, and process each CLI independently (exit 1 when any target failed). `--dry-run` writes neither configs nor the record.

**R13** `gig events rm --by <tool> [--cli C]… [--dry-run] [--json]` SHALL remove only that tool's entries, not be gated on `PATH`, delete the record when run without `--cli`, and honour `--dry-run`. An unowned file at gig's name is left untouched. A `toml-block` config holding more than one block for the same tool is ambiguous: install, rm and status refuse it (exit 1 / an error row counted as stale), file untouched. Each visited CLI yields exactly one action row. <!-- revised in review cycle 3 -->

**R14** `gig events status [--json]` SHALL report, per `(cli, tool)`, `present`, `current` (entries exactly what install would write from the record's argv and the current definition — comparing JSON values with their types, so the number 30 and the string `"30"` differ), `runnable` (the record's `argv[0]` resolves, `null` without a record) and `detail`, and exit 1 when any installed CLI has a stale (present, not current) or dangling (present, not runnable) row. Reading is fail-open: every unreadable or malformed config yields an error row counted as stale, attributed to the affected tool or file and never to healthy siblings, and reported even when no tool is recorded — including a malformed gig-named file in a `hook-file`/`opencode-plugin` directory and a non-directory at a directory path. When a config-wide parse error makes ownership unknowable, status emits one file-level error row for that CLI (tool empty or `*`), not a row per registered tool. "Exactly" means field-by-field identity of what install would write: a field present on one side and absent on the other (e.g. a `matcher` of any type vs no matcher, a missing `type` vs `"command"`) is a difference. Text output (`ls`, `status`) shows the `detail` column. <!-- revised in review cycle 3 -->

**R14a** When two definitions with `events` resolve to the same expanded config path, every `gig events` surface SHALL treat that path as conflicted: `install` and `rm` refuse each such target (exit 1, message naming the other CLI and telling the person to give the user definition its own `events.path` or remove `events`), and `ls` and `status` report a detail row naming the conflict, counted as stale on an installed CLI. The record is written only when at least one target ended `written` or `unchanged` (refusals and skips do not count). Path identity for conflicts and locks SHALL be the filesystem identity of the config: the real path of its nearest existing ancestor (symlinks resolved) joined with the remaining missing components, so a real and a symlinked route to one file are the same path. <!-- revised in review cycle 3 -->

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

**Shared config paths (review cycles 1–2).** A definition that inherits another's `events.path` (a child of claude, say) writes the same file, and the two CLIs' entries cannot be told apart by their mark. The rule is one rule everywhere: **every** definition on a shared path is conflicted — `install` and `rm` refuse each such target with a message naming the other CLI and how to fix the user definition, and `ls` and `status` report the conflict as a detail row (counted as stale on an installed CLI, so an uninstalled sibling can never hide an installed one). The conflict is computed over ALL definitions, so it does not depend on which targets a run selected. (Why: refuse rather than guess — the intake's own rule; an "owner" picked by name or selection order made install and status disagree, and an alphabetically earlier uninstalled child could hide the installed parent.)

**Concurrent writers (review cycles 1–2).** gig's own read–modify–write on a config file is serialized with an exclusive `flock` keyed on the **resolved final target path** and kept under gig's state home (`~/.local/state/gig/events-locks/<sha256>.lock`), and the file is re-read under the lock, so two concurrent gig processes — including two first-time installers into a not-yet-existing config — cannot drop each other's entries, and two symlinks to one target share one lock. Nothing is left in the CLI's own directory (a leftover lock there would block pruning an emptied hooks directory) and `--dry-run` takes no lock and creates nothing outside gig's state home. A lock that cannot be taken is a refusal; gig never edits unlocked. The agent CLI itself stays outside the lock: a CLI rewriting its own settings while gig holds the lock can still race, which is why every write is atomic and ownership is decided on content. (Why: the lock covers the writers gig controls; the residual race with the CLI is unavoidable and documented.)

**Diagnostics (review cycle 2).** A refusal or parse error names the file's path and a byte offset (JSON) or line number (the TOML markers) — never the config's own text, which routinely holds secrets or the person's values. (Why: Constitution VII and R9's "never print a config file".)

**Kimi marker blocks (review cycle 2).** Before any edit, the WHOLE file's `# >>> gig events: <any> >>>` / `<<<` markers must form a well-formed, non-overlapping, non-nested sequence over all tools; anything else refuses the file untouched — for install, rm and status alike. (Why: checking only the requested tool's boundaries let a block nested inside another tool's delete a personal setting in the overlap.)

**Whole-file removal and symlinks (review cycles 1–2).** `rm` of a whole gig-owned file removes the regular file at the resolved target — never the symlink at gig's own name, and never a symlinked directory (pruning only removes a real, empty directory). Symlink resolution is bounded; a chain past the bound is refused, not written through. A symlink whose target is missing reads as missing, so an install behind a dangling symlink writes the resolved target instead of failing. (Why: os.Remove on a symlink-to-directory succeeds even when the target holds the person's files; "a missing file is empty" must hold through symlinks too.)

**OpenCode 2.4.4 plugin API, confirmed at apply and re-read at review cycle 1 (2026-12-06).** The installed package is `/home/linuxbrew/.linuxbrew/Cellar/opencode/2.4.4/bin/opencode` (a Bun-compiled binary; the SDK is embedded in it, read from its strings without starting a session or calling a model). The plugin loader requires a plugin object with a `setup()` function (`Expected plugin to have a setup() function`; the loader calls `e.setup(ctx)`) and a non-empty name/id (`Expected plugin to be an object` / `Expected plugin to have a non-empty name`). The plugin context factory builds `event:{subscribe:(o)=>z(e.event.subscribe({types:o?.types}).pipe(...),o)}`, and `z` is `Plugin.Event.makeStreams`, whose return value is `{[Symbol.asyncIterator](){…}}` — **`ctx.event.subscribe({types})` returns an async iterable the plugin iterates with `for await`**, not a callback registration. The same factory exposes `session:{…get:s(P["session.get"], e.session.get)…}`; the internal client calls `client.session.get({sessionID})` and the route is `/api/session/:sessionID` with `params:{sessionID}` — **`ctx.session.get` takes `{sessionID}`**. The event envelope carries `type` and `data.sessionID` (consumer code: `if (s.type==="permission.asked" && (s.data.sessionID===…))`). Still not observed: the plugin file actually loading inside OpenCode (`opencode plugin list` lists configured plugins only; no session was started), so the Go test drives the generated plugin under plain `node` with a fake ctx implementing these exact signatures.



## Tasks

### Phase 1: Shared machinery and Claude (part 1)

- [x] T001 [docs] Write the failing round-trip and unit tests for the moment vocabulary, `events:` parsing/validation/`extends` merge, the installed-command builder and placeholder substitution in `src/internal/clis/events_test.go` and `src/internal/events/command_test.go`; commit them with a `test:` message. <!-- R1,R2,R3,R5,R6,R7 -->
- [x] T002 [docs] Write the failing black-box tests for `gig events ls|install|rm|status` against fake `claude` (empty config, person's hooks, re-install, `rm` restore, `--dry-run`, two tools, malformed/FIFO/symlink, status stale/dangling, `clis --json` byte-identical) in `src/cmd/gig/events_test.go`; commit them with a `test:` message. <!-- R4,R8,R9,R10,R11,R12,R13,R14 -->
- [x] T003 Add `Events`, `EventHook`, `EventPayload` and the moment vocabulary to `src/internal/clis/definition.go`, the raw/merge/validation logic to `raw.go` and `flatten.go`, and wire `events` into `Full`/`YAMLView`; commit with a `feat:` message. <!-- R1,R2,R3,R4 --> <!-- rework: manual fix code, review round 5 -->
- [x] T004 Implement `src/internal/events/` (command builder, order-preserving JSON editor, safe read/write, `nested-json` installer, record, list, install, rm, status); commit with a `feat:` message. <!-- R5,R6,R7,R8,R9,R10,R14,R14a,R9a --> <!-- rework: review cycle 3 — revised R9, R13, R14, R14a --> <!-- rework: manual fix code after review cycle 3 --> <!-- rework: manual fix code, review round 5 --> <!-- rework: revise plan, review round 6 findings 1–6 and 9 --> <!-- rework: fix code, review round 7 findings --> <!-- rework: revise requirements R9a, review round 8 --> <!-- rework: fix code, review round 9 — symlink-target `..` refused, shared-path ls keeps both diagnostics --> <!-- rework: fix code, review round 10 — resolve before reading so a refused `..` link target is never opened -->
- [x] T005 Add `src/cmd/gig/events.go` (thin cobra constructors, `--json`/`--dry-run`/`--cli`/`--by`, text rendering in `src/internal/render`) and register the command in `main.go`; commit with a `feat:` message. <!-- R11,R12,R13,R14a --> <!-- rework: review cycle 3 — revised R9, R13, R14, R14a -->
- [x] T006 Add the `events:` block to `src/internal/clis/shipped/claude.yaml`; commit with a `feat:` message. <!-- R8 -->

### Phase 2: Codex, Gemini (parts 2–3)

- [x] T007 Write failing tests covering Codex (`nested-json`, `$CODEX_HOME/hooks.json`) and Gemini (`nested-json`, `~/.gemini/settings.json`, unverified); commit with a `test:` message. <!-- R8,R9 -->
- [x] T008 Add `events:` to `src/internal/clis/shipped/codex.yaml` and `gemini.yaml`; commit with a `feat:` message. <!-- R8 -->

### Phase 3: agy (part 4)

- [x] T009 Write failing tests for the `named-json` installer and agy's definition (the `gig-<tool>` key, `timeout: 30`, the `{}` reply, `idle_field`); commit with a `test:` message. <!-- R8,R9 -->
- [x] T010 Implement the `named-json` installer in `src/internal/events/install_named.go` and add `events:` to `agy.yaml`; commit with a `feat:` message. <!-- R8,R9 --> <!-- rework: review cycle 3 — revised R9, R13, R14, R14a --> <!-- rework: manual fix code, review round 5 -->

### Phase 4: Copilot (part 5)

- [x] T011 Write failing tests for the `hook-file` installer and Copilot's definition; commit with a `test:` message. <!-- R8,R9 -->
- [x] T012 Implement the `hook-file` installer in `src/internal/events/install_hookfile.go` and add `events:` to `copilot.yaml`; commit with a `feat:` message. <!-- R8,R9 --> <!-- rework: review cycle 3 — revised R9, R13, R14, R14a --> <!-- rework: manual fix code after review cycle 3 --> <!-- rework: manual fix code, review round 5 --> <!-- rework: revise plan, review round 6 findings 1–6 and 9 --> <!-- rework: fix code, review round 7 findings --> <!-- rework: revise requirements R9a, review round 8 -->

### Phase 5: Kimi (part 6)

- [x] T013 Write failing tests for the `toml-block` installer and Kimi's definition (block upsert/remove byte-exact, malformed block refusal); commit with a `test:` message. <!-- R8,R9 -->
- [x] T014 Implement the `toml-block` installer in `src/internal/events/install_toml.go` and add `events:` to `kimi.yaml`; commit with a `feat:` message. <!-- R8,R9 --> <!-- rework: review cycle 3 — revised R9, R13, R14, R14a --> <!-- rework: manual fix code after review cycle 3 --> <!-- rework: manual fix code, review round 5 --> <!-- rework: revise plan, review round 6 findings 1–6 and 9 --> <!-- rework: fix code, review round 7 findings -->

### Phase 6: OpenCode (part 7)

- [x] T015 Write failing tests for the `opencode-plugin` installer and the node-run plugin (root-session rule, payload on stdin); commit with a `test:` message. <!-- R8,R9 -->
- [x] T016 Implement the `opencode-plugin` installer in `src/internal/events/install_opencode.go` and add `events:` to `opencode.yaml`; commit with a `feat:` message. <!-- R8,R9 --> <!-- rework: manual fix code after review cycle 3 --> <!-- rework: revise plan, review round 6 findings 1–6 and 9 --> <!-- rework: fix code, review round 7 findings --> <!-- rework: revise requirements R9a, review round 8 -->

### Phase 7: Docs and doctor (part 8)

- [x] T017 Write failing tests for the `gig doctor` `events:<cli>` rows (OK/Warn, exit 0) and the help-dump coverage; commit with a `test:` message. <!-- R15,R16 -->
- [x] T018 Implement the doctor `events:` rows in `src/internal/doctor/` (constant `CheckEventsPrefix`, file reads only); commit with a `feat:` message. <!-- R16 -->
- [x] T019 Update `docs/site/clis.md`, `README.md`, `docs/site/skill.md` (net-zero, then `just sync-skill`), help text and `docs/demos/events.demo`; commit with a `docs:` message. <!-- R15 -->

## Execution Order

T001–T002 write and commit the shared tests before T003–T006. In each later part the `test:` task precedes its `feat:` task. Run `go vet ./...` and `just test` after each phase.

## Acceptance

### Functional Completeness

- [x] A-001 R1: Every shipped definition carries an `events:` block that parses and validates; an invalid `events` key skips only that definition with a warning. <!-- Review: All seven shipped definitions validated. The user-definition tests now reject an explicitly empty path and retain the valid parent. -->
- [x] A-002 R2: Unknown moments, installers, payload keys and malformed paths are rejected; the vocabulary is the seven listed moments. <!-- Review: Definition tests passed for the closed vocabulary, unknown keys and readers, and malformed paths, including an explicitly empty path. -->
- [x] A-003 R3: `extends` merges `events` per sub-key, `moments` per moment and `payload` per field. <!-- Review: The overlay tests cover per-moment and per-field replacement, explicit clearing, and rejection of a child's empty path. -->
- [x] A-004 R4: `gig clis --json` is byte-identical to the committed fixture; `show`/`--full` carry `events`. <!-- Review: The base build (2e0dc8b), worktree build and golden fixture produced the same 2,332 bytes on an empty PATH. Definition views include events. -->
- [x] A-005 R5: The installed command has the documented `/bin/sh -c` form and a control character in argv is exit 2. <!-- Review: The command builder round-trips literal arguments through /bin/sh. The binary rejects control characters with exit 2. -->
- [x] A-006 R6: The five placeholders substitute per moment; an unknown placeholder is exit 2 with nothing written. <!-- Review: The substitution tests cover all five placeholders and rejection of an unknown placeholder before writing. -->
- [x] A-007 R7: An installed entry keeps the payload on stdin, discards output and exits 0 (printing only agy's `{}`); ownership matches the whole command. <!-- Review: The shell tests passed for stdin, quotes, discarded output, exit status, the agy reply and whole-command marks. -->
- [x] A-008 R8: All five installers produce their documented native shapes and marks, exercised through a shipped CLI each. <!-- Review: The shipped CLI tests exercise all five native shapes. Node ran the generated OpenCode plugin against the async iterator. Loading inside OpenCode remains unverified. Copilot's removal ownership check is covered under A-013. -->
- [x] A-009 R9: Non-regular files are refused without blocking, malformed files are never clobbered, symlinks survive, and no config file is ever printed. <!-- Review: The FIFO, malformed-config and symlink-preservation tests passed. Install rejects a settings link containing missing/../elsewhere.json and preserves the existing elsewhere.json. -->
- [x] A-010 R10: Re-install is `unchanged`; two tools coexist; `rm` keeps the person's handlers and restores a canonical file byte-for-byte. <!-- Review: Ordinary reinstalls and two-tool round trips passed on all seven CLIs. With only JSON whitespace changed, agy and Copilot reported current, then rewrote the file on reinstall (src/internal/events/install_named.go:34 and install_hookfile.go:93). --> <!-- checked with the user-deferred case excepted (see Deferred Findings: numeric spelling and whitespace-only reinstall, user decision 2026-12-06) -->
- [x] A-011 R11: `gig events ls` lists exactly the installed CLIs, a named uninstalled one, and refuses an unknown name with a suggestion. <!-- Review: The listing and suggestion tests passed. A shared, self-referencing Claude settings link reports found=false with both the symlink error and the conflict in detail. The over-limit directory cases also passed. -->
- [x] A-012 R12: `install` validates before writing, records `events.d/<tool>.yaml`, writes nothing under `--dry-run`, and exits 1 when any CLI failed while the others proceed. <!-- Review: The suite passed usage validation, independent target failures, dry-run isolation and the revised condition for writing the record. -->
- [x] A-013 R13: `rm` removes only the tool's entries, works without the CLI on `PATH`, and deletes the record only without `--cli`. <!-- Review: With an installed Copilot hook file reached through a directory symlink containing .., rm exited 1 and preserved the file bytes and parent directory. The real-parent pruning and symlink-preservation tests passed. -->
- [x] A-014 R14: `status` reports stale and dangling rows and exits 1 for an installed CLI; current rows exit 0. <!-- Review: With a healthy Claude config and simultaneous Copilot and OpenCode directory loops, status exited 1, kept the current Claude row and reported one stale file-level row for each loop. The numeric-equivalence case remains deferred. --> <!-- checked with the user-deferred case excepted (see Deferred Findings: numeric spelling and whitespace-only reinstall, user decision 2026-12-06) -->
- [x] A-015 R15: The Lifecycle events table, README, skill page (net-zero and synced), help text, help-dump and demo exist. <!-- Review: The README, seven-CLI matrix, help examples, help-dump tests and demo are present. The canonical and embedded skill pages match and retain the base length of 150 lines. -->
- [x] A-016 R16: `gig doctor` shows `events:<cli>` OK/Warn and still exits 0 on stale entries. <!-- Review: For the same two directory loops, doctor exited 0, reported Warn for Copilot and OpenCode, and kept the OK check for Claude. The numeric-equivalence case remains deferred. --> <!-- checked with the user-deferred case excepted (see Deferred Findings: numeric spelling and whitespace-only reinstall, user decision 2026-12-06) -->

### Scenario Coverage

- [x] A-017 R8: Install into an empty config and into one with a person's own hooks (including a number above 2^53 and a string containing `&&`) preserves the person's content and order. <!-- Review: The ordered JSON fixtures passed, including the large integer and literal ampersands. Copilot checks each platform command field, and the binary preserved the personal override across install and rm (install_hookfile.go:227). -->
- [x] A-018 R9: `--dry-run` leaves config bytes and mtime unchanged, writes no record, and a fake secret in the fixture never appears on stdout or stderr. <!-- Review: The dry-run isolation tests passed. Nested event shape errors report the position, and the binary's dry-run and status output omitted the fixture's personal key (install_nested.go:76). -->
- [x] A-019 R14: A status row is stale after a hand-edited command or a changed user definition and dangling after the record's binary leaves `PATH`. <!-- Review: The per-CLI status matrix and Claude's definition and command-change tests passed, including the dangling-observer cases. -->

### Edge Cases & Error Handling

- [x] A-020 R9: A FIFO at the config path is refused without hanging; a malformed JSON document and a broken kimi block refuse that CLI with the file untouched while other CLIs are written. <!-- Review: The suite passed the FIFO, malformed JSON, malformed or duplicate Kimi marker, and independent-target cases. -->
- [x] A-021 R12: `--by` missing or invalid, an empty argv, and an unknown `--cli` give the documented exit codes. <!-- Review: The built-binary tests passed for missing or invalid by, empty argv, and unknown CLI, including a mixed-target request. -->

### Code Quality

- [x] A-022 Pattern consistency: the command layer parses flags and calls `internal/`, tests run the built binary under a temp `HOME`, and errors use the schema-1 envelope and toolkit exit codes. <!-- Review: Cobra delegates to internal/events. The binary fixtures use temporary homes and fake executables and exercise the schema-1 envelopes and exit codes. -->
- [x] A-023 No duplication: shared logic (command builder, JSON editor, safe write, installer interface) lives once in `internal/events`. <!-- Review: Each installer registers once, paths share the edit helper, and every command-format installer uses the shared command builder. -->
- [x] A-024 Readability: no god functions; magic marks, modes and limits are named constants. <!-- Review: The installer operations use named markers, actions, size and symlink limits. Allocation issues in the encoder and status comparison are recorded under Deferred Findings. -->
- [x] A-025 R9a: an events path containing `..` after expansion is refused by install/rm (exit 1, message names the path) and reported by ls/status/doctor; `found` follows real symlinks (loop → false with detail); rm of the last whole file prunes only a real empty configured parent directory. <!-- The access-time tests verified that ls, status and doctor each reported the refusal before reading a reachable Claude settings target. Both Copilot rm tests preserved the owned file and its directory when either path contained a parent-directory component. The prior install, shared-loop and pruning checks passed. -->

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
| 9 | Certain | Definitions sharing an expanded events path are conflicted everywhere: install/rm refuse each side (naming the other CLI), ls/status report a detail row counted as stale on an installed CLI | Review cycle 2 guidance; the intake's "refuse rather than guess" rule; two CLIs' entries under one file cannot be told apart by their mark | S:85 R:75 A:90 D:85 |
| 10 | Certain | The advisory edit lock lives under gig's state home, keyed by the resolved target path; dry-run takes no lock | Review cycle 2 guidance; avoids leaving files in the CLI's directory and keeps parent pruning working | S:85 R:80 A:90 D:85 |

## Deletion Candidates

- `src/internal/events/events.go:416` — Both callers populate StatusOptions.Root. Status reads registrations from the Records field and never reads Root.
- `src/internal/events/fileio.go:59` — The two remaining callers of configExists are tests. Both can call resolveConfig directly and discard the returned path.

## Deferred Findings

- should-fix — `src/internal/events/jsonedit.go:385` — The 4 MiB writer cap applies after indentation strings are allocated, and recursion continues after overflow. Bound indentation before allocating it and stop traversal when the writer reaches its limit.
- should-fix — `src/internal/events/install_nested.go:488` — The comparison key copies the entire owned group once per handler. For agy that group is the whole named key, so memory use grows quadratically with handler count. Compare the group once.
- should-fix — `src/internal/events/events.go:335` — The config lock is released before the registration is written. Concurrent installs for the same tool with different argv can leave the last config edit paired with the other process's record, so a successful install immediately reads as stale.
- should-fix — `src/cmd/gig/events_codex_test.go:12` — The GC brief calls for the install, dry-run, two-tool removal and restoration cases per CLI. The committed Codex tests cover installation and path overrides but omit that full sequence. The seven-CLI manual check passed.
- deferred (user decision, 2026-12-06) — `src/internal/events/jsonedit.go:458`, `src/internal/events/install_named.go:215` — Status compares a number by its spelling, so `30` vs `30.0` (agy timeout) or `1` vs `1.0` (Copilot version) reads stale. Numeric comparison should compare decoded values, preserving precision and keeping numbers distinct from strings. Was a review round 6 must-fix (R14); deferred by the user to bound review.
- deferred (user decision, 2026-12-06) — `src/internal/events/install_named.go:34`, `src/internal/events/install_hookfile.go:93` — After a whitespace-only reformat of the agy hooks file or a gig-owned Copilot file, reinstall with the same argv reports `written` instead of `unchanged` (it re-encodes before checking equivalence). Was a review round 6 must-fix (R10); deferred by the user to bound review.
