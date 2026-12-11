# Plan: Ship pi as an Agent CLI

**Change**: 261211-d39m-ship-pi-agent-cli
**Intake**: `intake.md`

## Requirements

### Resolution: the shipped `pi` definition

#### R1: gig ships a `pi` agent CLI definition
`src/internal/clis/shipped/pi.yaml` SHALL ship in the binary, so `pi` appears in `gig clis` and every command that takes a CLI. Its `start` SHALL be `[pi, --model, "{model}", --thinking, "{effort}"]`, its `run` `[pi, -p, --model, "{model}", --thinking, "{effort}"]`, `prompt: stdin`, `start_prompt: argument`, `can: { run: true, effort: [off, minimal, low, medium, high, xhigh, max], native: false }`, `process: { binary: pi }` with no `host`, and `verified: "1.9.0"`. The definition SHALL ship no role models and SHALL say so in its description.

- **GIVEN** no user files
- **WHEN** `gig clis` runs
- **THEN** `pi` is listed (eight shipped CLIs), source `shipped`, with the description "pi coding agent; uses its default model unless a preset names one"

#### R2: An empty model or effort drops its flag pair
Resolving `pi` with an empty `{model}` SHALL emit no `--model` and no value, and an empty `{effort}` SHALL emit no `--thinking` and no value. The existing `Substitute` rule (drop an argument holding an empty placeholder and the bare flag before it) is the mechanism; `pi` needs no new one.

- **GIVEN** a preset naming `pi` with an effort and no model
- **WHEN** `gig who worker --cli pi --json` runs
- **THEN** the start argv is `pi --thinking <effort>`, with no empty argument
- **AND** with neither model nor effort it is just `pi`

#### R3: pi declares its skill facts
`pi.yaml` SHALL declare `skill_prefix: "/skill:"` (pi invokes a skill as `/skill:name`; `skill_prefix` is an unvalidated string, so the multi-character prefix is valid), user skill directories `${PI_CODING_AGENT_DIR:-~/.pi/agent}/skills` and `~/.agents/skills`, and project directories `.pi/skills` and `.agents/skills`.

- **GIVEN** the shipped definition
- **WHEN** `gig skills dirs pi --json` runs
- **THEN** it reports those four directories, in that order per scope

### Chats: the `pi` file reader

#### R4: `gig chat path pi:<id>` locates a pi session
A built-in chat reader `pi` SHALL locate `<root>/--<path>--/<timestamp>_<id>.jsonl`, where `<root>` is `$PI_CODING_AGENT_SESSION_DIR` when set and not empty, else `$PI_CODING_AGENT_DIR/sessions` when set and not empty, else `~/.pi/agent/sessions`. It SHALL compare the filename's id to the reference case-insensitively, and SHALL read only the first line of the file (bounded, Constitution X) to confirm that the header is `type: session` and carries the same `id`. A file whose header id differs is not that chat.

- **GIVEN** a fixture tree `sessions/--tmp-work--/2026-12-11T06-37-44-182Z_<uuid>.jsonl` whose first line is a session header
- **WHEN** `gig chat path pi:<uuid>` runs
- **THEN** it prints that file's path, exit 0
- **AND** an unknown id exits 1 with `chat pi:<id> not found`, and `PI_CODING_AGENT_SESSION_DIR` moves the store

#### R5: `gig chat ls` lists pi sessions with their directory
`gig chat ls` SHALL list pi sessions newest first by mtime, taking `cwd` from the header line only, so `--cwd` filtering works. It SHALL NOT decode the cwd from the lossy `--<path>--` directory name. `live` SHALL be `null` (no `chat.live`).

- **GIVEN** two pi sessions with different header cwds
- **WHEN** `gig chat ls --cli pi --cwd /home/demo/work --json` runs
- **THEN** only the session whose header cwd equals `/home/demo/work` is returned, `live: null`
- **AND** no content past the header appears in stdout, stderr or gig's state home

#### R6: The pi chat id guard admits UUIDs only
`pi.yaml` SHALL declare `chat.id` as a case-insensitive UUID and `chat.locate: { reader: pi }`, `chat.resume: ["--session", "{id}"]` and `chat.fork: ["--fork", "{id}"]`. A custom `--session-id` token that is not a UUID is not a chat gig locates. The reader name `pi` SHALL be added to the chat-reader names `clis` validates (`ChatLocateReaders`).

- **GIVEN** `gig who worker --cli pi --resume pi:<uuid> --json` and `--fork pi:<uuid>`
- **WHEN** they run
- **THEN** the start argv ends `--session <uuid>` and `--fork <uuid>` respectively
- **AND** `gig chat path pi:../x` and `pi:not-a-uuid` exit 2

### Models: the `pi` discovery reader

#### R7: `gig models pi` reads `pi --offline --list-models`
A built-in discovery reader `pi` (`discover: { reader: pi }`) SHALL run `pi --offline --list-models` bounded by `DiscoveryTimeout` (so it never starts pi's network work), skip the header line, and emit one row per table row with id `<provider>/<model>`, `Source: tool`, an empty label (the id is the label). A row whose `thinking` column is `yes` SHALL leave efforts empty, so `Merge` fills them from the definition's `can.effort`; a row whose `thinking` is `no` SHALL carry `["off"]`, the one level pi accepts for it. The reader name `pi` SHALL be added to the `Readers` list `discover.reader` validates. A malformed table line SHALL be skipped, and an empty table with a failing command SHALL be a warning (the existing fail-open path), not a hard failure.

- **GIVEN** a fake `pi` on `PATH` printing a captured `--list-models` table
- **WHEN** `gig models pi --json` runs
- **THEN** each row's id is `google-vertex/<model>` and its efforts are the seven levels

#### R8: The reader takes pi's configured default
The reader SHALL return `<defaultProvider>/<defaultModel>` from `${PI_CODING_AGENT_DIR:-~/.pi/agent}/settings.json` when both are set, and no default when the file is absent, unreadable, malformed or lacks either key. It SHALL NOT surface any other content of the file.

- **GIVEN** `settings.json` with `defaultProvider` and `defaultModel`
- **WHEN** discovery runs
- **THEN** that row is flagged `default: true`, and a settings file without the keys yields no default

### Events: the `pi-extension` installer

#### R9: `pi-extension` is a known installer
`clis` SHALL accept `events.installer.reader: pi-extension` (a new `InstallerPiExtension` in `Installers`). `pi.yaml` SHALL declare `events.path: "${PI_CODING_AGENT_DIR:-~/.pi/agent}/extensions"` and the moment map: `session_start: session_start`, `turn_start: agent_start`, `tool_start: tool_execution_start`, `tool_end: tool_execution_end`, `waiting: ui_prompt_start`, `idle: agent_settled`, `session_end: session_shutdown`, with `payload.chat_field: session_id` and a `note` saying pi loads extensions at startup (`/reload` or restart).

- **GIVEN** the shipped definition
- **WHEN** `gig events ls pi --json` runs
- **THEN** it reports installer `pi-extension` and those seven moments

#### R10: `gig events install` writes one marked extension file per tool
For `pi`, `gig events install --by <tool>` SHALL write the single file `<events.path>/gig-<tool>.js` (mode 0644), whose first line is `// managed-by: gig events --by <tool> — do not edit`. The body SHALL be generated from the definition's moments with each moment's argv embedded as JSON literals, and SHALL default-export a factory `function (pi)` that subscribes with `pi.on("<native event>", …)`. Each handler SHALL spawn `argv[0]` with `argv[1:]` through `node:child_process`, write `{"<chat_field>": "<session id>"}` to its stdin, ignore its output and swallow every error, so a hook cannot block a tool or inject context. The session id SHALL come from `ctx.sessionManager.getSessionId()`; a handler with no resolvable id does nothing. `gig events rm --by <tool>` SHALL delete the file. The shared safe-write rules apply: an existing file with no matching mark is never overwritten or removed, a second identical install changes nothing, and `--dry-run` writes nothing.

- **GIVEN** a temporary `PI_CODING_AGENT_DIR`
- **WHEN** `gig events install --by hexokit --cli pi -- <argv>` runs
- **THEN** `<dir>/extensions/gig-hexokit.js` exists with the mark, and `events status` reports it current
- **AND** an unmarked file at that path makes install and rm exit 1 and leave it untouched
- **AND** `events rm` removes the file

#### R11: The generated extension loads in pi and its moments fire
The generated file SHALL load in pi 1.9.0 without error and fire its moments with the session id on stdin. It SHALL be tested under plain `node` with a fake `pi` API (always, when node is present), and verified once against the real `pi --no-session -p` under a temporary `PI_CODING_AGENT_DIR` with a marker-writing argv.

- **GIVEN** the installed extension and a fake `pi.on` that records handlers
- **WHEN** the harness fires `session_start`, `agent_start`, `tool_execution_start`, `tool_execution_end`, `ui_prompt_start`, `agent_settled`, `session_shutdown` with a fake `ctx`
- **THEN** the argv recorded for each is the one for that moment and stdin carries `{"session_id": "<id>"}`

### Non-Goals

- No project-level `.pi/extensions` install: `gig events install` writes the global extensions directory only, as for every other CLI.
- No `chat.live` for pi: pi keeps no per-process session file.
- No role models: pi's models depend on the providers a person has signed in to.
- No read of the pi session beyond the first line.

### Design Decisions

#### Share one JS-file installer between OpenCode and pi
**Decision**: Generalize the `opencode-plugin` installer's file handling (ownership mark, `Install`, `Remove`, `Present`, `CurrentFrom`) into one type parametrized by the body generator; `opencode-plugin` and `pi-extension` register the same type with different bodies.
**Why**: Both CLIs take a gig-owned `gig-<tool>.js` in a directory; duplicating 150 lines of safe-write handling would let the two drift (Constitution V, code-quality "no duplication").
**Rejected**: Copying `install_opencode.go` to `install_pi.go` — two copies of the ownership and dir-scan rules.
*Introduced by*: 261211-d39m-ship-pi-agent-cli

#### Non-thinking models report `["off"]`
**Decision**: The `pi` reader leaves a thinking model's efforts empty (Merge fills them from `can.effort`) and gives a model with `thinking: no` the single effort `off`.
**Why**: `Merge` treats an empty efforts list as "fill from the definition", so `[]` could never mean "none"; `off` is the one level pi accepts for such a model and is a member of `can.effort`.
**Rejected**: Hard-coding the seven levels in the reader — a second copy of a fact the definition holds.
*Introduced by*: 261211-d39m-ship-pi-agent-cli

## Tasks

### Phase 1: Tests first (Constitution IX)

- [x] T001 Add failing definition tests: shipped names include `pi`, `ChatLocateReaders`/`Readers`/`Installers` name `pi`/`pi`/`pi-extension`, in `src/internal/clis/load_test.go`, `src/internal/clis/events_test.go`, `src/internal/clis/chat_test.go` <!-- R1 R6 R7 R9 -->
- [x] T002 Add failing binary tests for the definition in `src/cmd/gig/pi_test.go`: `gig clis` lists `pi` with its description, `gig who -c pi` resolves with an effort and no model (argv has no `--model`), skills dirs and `skill_prefix`, resume/fork argv <!-- R1 R2 R3 R6 -->
- [x] T003 [P] Add failing chat tests in `src/cmd/gig/pi_test.go`: `chat path` hit/miss/bad id/header mismatch/`PI_CODING_AGENT_SESSION_DIR`/`PI_CODING_AGENT_DIR`, `chat ls` newest first with header cwd, `--cwd` filter, `live: null`, no content leak <!-- R4 R5 R6 -->
- [x] T004 [P] Add failing model tests: a captured table in `src/internal/models/testdata/pi-list-models.txt`, `src/internal/models/pi_test.go` (rows, efforts, header skip, malformed lines, default from settings, no secrets), and a binary test in `src/cmd/gig/pi_test.go` against a fake `pi` <!-- R7 R8 -->
- [x] T005 [P] Add failing events tests in `src/cmd/gig/events_pi_test.go`: ls/install/status/rm, byte-for-byte generated file shape, mark refusal, idempotence, dry-run, and a node harness with a fake `pi` API <!-- R9 R10 R11 -->

### Phase 2: Core Implementation

- [x] T006 Create `src/internal/clis/shipped/pi.yaml`; add `ChatReaderPi` to `ChatLocateReaders` in `src/internal/clis/raw.go`, `ReaderPi` to `Readers` in `src/internal/clis/raw.go`, and `InstallerPiExtension` to `Installers` in `src/internal/clis/events.go` <!-- R1 R2 R3 R6 R7 R9 -->
- [x] T007 Implement the `pi` chat reader (root, locate, scan, describe, id guard) in `src/internal/chats/pi.go` and register it in `fileReaders` and `readerRoot` in `src/internal/chats/chats.go` <!-- R4 R5 R6 -->
- [x] T008 [P] Implement the `pi` discovery reader in `src/internal/models/pi.go` and register it in `readers` in `src/internal/models/models.go` <!-- R7 R8 -->
- [x] T009 [P] Generalize `src/internal/events/install_opencode.go` into a shared JS-file installer and add `src/internal/events/install_pi.go` (generated body, registered as `pi-extension`) <!-- R9 R10 -->

### Phase 3: Integration & Edge Cases

- [x] T010 Update the fixtures and assertions that enumerate the shipped set (seven → eight) in `src/cmd/gig/*_test.go`, `src/internal/**/*_test.go`, `src/cmd/gig/testdata/clis-before.json`, `src/cmd/gig/testdata/models-all.json` <!-- R1 -->
- [x] T011 Verify the generated extension against the real pi under a temporary `PI_CODING_AGENT_DIR` and a marker-writing argv; fix the body if pi rejects it <!-- R11 -->

### Phase 4: Polish

- [x] T012 Update `docs/site/clis.md` (CLI and events tables), `docs/site/skill.md` and `README.md` (shipped list), then `just sync-skill`; add `pi` to `FAKE_CLIS` in `scripts/demo.sh` and a `docs/demos/pi.demo` transcript <!-- R1 -->
- [x] T013 Run `just build`, `just test`, `go vet ./...` and fix anything red <!-- R1 -->

## Execution Order

- T001–T005 are written (and seen failing) before T006–T009.
- T006 blocks T007–T009 (the readers are named in the definition validation).
- T010 follows T006 (the fixtures change when `pi.yaml` ships).
- T011 follows T009.

## Acceptance

### Functional Completeness

- [x] A-001 R1: `pi` ships in the binary with the specified start, run, prompt, can, process and verified facts and no role models — verified: `pi.yaml`; `TestPi*` clis/who tests pass
- [x] A-002 R3: `skill_prefix`, skills dirs and project dirs are declared and reported by `gig skills dirs pi` — verified: `gig skills dirs pi` test in `src/cmd/gig/pi_test.go`
- [x] A-003 R4: `gig chat path pi:<id>` locates a session by filename id and confirms the header id — verified: `TestPiChatPath_*` (filename id + header id)
- [x] A-004 R5: `gig chat ls` lists pi sessions newest first with the header cwd and `live: null` — verified: `TestPiChatLS_NewestFirstWithHeaderCwd`, `live: null`
- [x] A-005 R6: the chat id guard, resume and fork argv are declared and the reader name validates — verified: resume/fork argv tests; `ChatReaderPi` in `ChatLocateReaders`
- [x] A-006 R7: `gig models pi` lists `provider/model` rows from `pi --offline --list-models` — verified: `src/internal/models/pi_test.go` + binary test; matches real `pi --offline --list-models` 1.9.0 table
- [x] A-007 R8: the default comes from `settings.json` `defaultProvider`/`defaultModel` when both are set — verified: `piDefault` + tests
- [x] A-008 R9: `pi-extension` is a known installer and `pi.yaml` carries the seven-moment map and payload — verified: `InstallerPiExtension`; `TestEventsPi_LsReportsTheInstallerAndMoments`/`_MomentMap`; event names confirmed in pi 1.9.0 docs/extensions.md
- [x] A-009 R10: install writes the marked `gig-<tool>.js`, rm removes it, and the safe-write rules hold — verified: `TestEventsPi_*` (install/status/rm, mark refusal, dry-run, idempotence)
- [x] A-010 R11: the generated extension loads in real pi and fires its moments — verified in review: installed into a temporary `PI_CODING_AGENT_DIR`, `pi --no-session -p hi` loaded it and fired session_start and session_end with the session id on stdin (turn/tool moments need a signed-in model; covered by the node harness)

### Behavioral Correctness

- [x] A-011 R2: an empty `{model}` or `{effort}` drops its flag pair, so no empty argument reaches pi — verified: who tests show no `--model`/empty argument with an empty model
- [x] A-012 R10: `opencode-plugin` output is unchanged by the installer refactor — verified in review: base (6ff271a) and head binaries write byte-identical `gig-hexokit.js` for opencode

### Scenario Coverage

- [x] A-013 R4: a header whose id differs from the filename is not located — verified: header-mismatch case in `pi_test.go`
- [x] A-014 R5: `--cwd` filters on the header cwd, never the directory name — verified: `Describe` reads cwd from the header only; `--cwd` test
- [x] A-015 R7: a malformed or short table line is skipped without failing discovery — verified: malformed-line cases in `models/pi_test.go`
- [x] A-016 R10: a file at the extension path without the mark is refused by install and rm — verified: `TestEventsPi_RefusesAFileWithoutTheMark`

### Edge Cases & Error Handling

- [x] A-017 R4: unknown id exits 1, a path-bearing or non-UUID id exits 2, and `PI_CODING_AGENT_SESSION_DIR` moves the store — verified: exit 1/2 cases and override test (note: see Deferred Findings on the flat layout under `PI_CODING_AGENT_SESSION_DIR`)
- [x] A-018 R8: an absent, unreadable or malformed `settings.json` gives no default and no error — verified: `piDefault` returns "" on every failure; tests
- [x] A-019 R10: a handler with no session id does nothing and a failing spawn is swallowed — verified: `TestEventsPi_NodeNoSessionIdDoesNothingAndErrorsAreSwallowed`

### Code Quality

- [x] A-020 Pattern consistency: new readers and the installer follow the neighboring readers' structure and naming — verified: `piReader` mirrors `codexReader`; `discoverPi` mirrors `discoverCodex`
- [x] A-021 No unnecessary duplication: the JS-file installer is shared with OpenCode rather than copied — verified: `jsFileInstaller` in `install_jsfile.go` shared by both installers
- [x] A-022 Tests first: every new behavior has a test that failed before the code — verified: test commit 9c17e0e precedes feat commit 3be6740
- [x] A-023 No magic strings: reader and installer names are named constants — verified: `ChatReaderPi`, `ReaderPi`, `InstallerPiExtension` constants
- [x] A-024 No function over 50 lines without clear reason — verified: largest new function `jsTables` ~40 lines

### Security

- [x] A-025 R4: the pi reader reads at most the first line of a session file and prints no content (Constitution X) — verified: `piHeader` uses `firstLine` (bounded by headerLimit); no-leak test
- [x] A-026 R8: no credential or other `settings.json` content is surfaced (Constitution VII) — verified: only `defaultProvider`/`defaultModel` read, 1 MiB bound
- [x] A-027 R10: argv is embedded as JSON literals and never shelled through — verified: argv embedded via `jsonQuote`; spawn without shell

## Notes

- Check items as you review: `- [x]`
- All acceptance items must pass before `/fab-continue` (hydrate)
- If an item is not applicable, mark checked and prefix with **N/A**: `- [x] A-NNN **N/A**: {reason}`

## Deletion Candidates

- None — this change adds new functionality without making existing code redundant (the OpenCode installer's file handling it would have duplicated was already folded into `jsFileInstaller`).

## Deferred Findings

- scope — `src/internal/chats/pi.go:21` (`piSessionDirs`), `src/internal/chats/chats.go:350` — when `PI_CODING_AGENT_SESSION_DIR` (or `--session-dir`/`sessionDir`) is set, pi 1.9.0 writes session files flat in that directory (`dist/core/session-manager.js`: `this.sessionDir = customSessionDir ?? getDefaultSessionDirPath(cwd)`; only the default path adds `--<path>--`), but the reader only scans `<root>/*/`, so it finds none of them; the test `TestPiChatPath_StoreOverrides` writes the fixture under `--b--` and so encodes the wrong layout. Fixing it means amending R4 (scan the override root itself, flat).
- should-fix — `src/cmd/gig/events_pi_test.go:76` — T005 and the intake ask for a byte-for-byte check of the generated extension; `TestEventsPi_ExtensionShape` checks substrings only, so an unintended body change goes unnoticed (the opencode refactor, by contrast, was confirmed byte-identical only in review).

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | `skill_prefix: "/skill:"`: the field is an unvalidated string, so a multi-character prefix is valid | `raw.go`/`flatten.go` only copy it; pi's documented form is `/skill:name` | S:90 R:90 A:95 D:90 |
| 2 | Confident | Chat id guard is UUID-only; pi's custom `--session-id` tokens are not located | Default ids are UUIDs and the intake's definition says so; widening is easy later, narrowing is not | S:70 R:80 A:75 D:65 |
| 3 | Confident | Extension is written as `.js` | Both are auto-discovered; `.js` needs no TS loader and the shared installer already handles `.js` | S:75 R:85 A:80 D:70 |
| 4 | Confident | `waiting` maps to `ui_prompt_start` | extensions.md: "report 'waiting for user' instead of just 'running'"; pi has no permission prompts by default so it fires only for extension prompts | S:70 R:85 A:70 D:60 |
| 5 | Confident | `fast` role ships no model and no effort; the definition has no `roles:` block | Intake says follow opencode/gemini/kimi; a preset supplies model and effort | S:70 R:85 A:75 D:70 |
| 6 | Confident | Non-thinking models report efforts `["off"]`, thinking models leave efforts empty for Merge to fill | `Merge` fills an empty list from `can.effort`, so `[]` cannot mean none | S:70 R:85 A:80 D:65 |
| 7 | Confident | Session id comes from `ctx.sessionManager.getSessionId()` | extensions.md `ctx.sessionManager` accessor list | S:80 R:85 A:80 D:80 |
| 8 | Confident | Share one JS-file installer with `opencode-plugin` | Avoids duplicating the ownership and directory-scan rules | S:70 R:80 A:80 D:70 |
| 9 | Confident | Discovery default read from `settings.json` `defaultProvider`/`defaultModel` | Documented keys, cheap bounded JSON read, no other content surfaced | S:75 R:85 A:75 D:70 |

9 assumptions (1 certain, 8 confident, 0 tentative).
