# Plan: Agent CLI chats — locate, list, resume and fork

**Change**: 261205-xj3j-agent-cli-chats-resume-fork
**Intake**: `intake.md`

## Requirements

### Chats: definition facts

#### R1: Chat and start_prompt definition keys
A CLI definition SHALL carry `chat` (`id`, `locate`, `live`, `resume`, `fork`) and
`start_prompt`. `chat.id` SHALL be an RE2 pattern, required whenever any other
`chat` key is set and anchored by gig with `^(?:…)$` when the author did not
anchor it. `chat.locate` SHALL set exactly one of `reader` or an `export` argv;
`chat.live` SHALL name a built-in reader when set. `chat.resume`, `chat.fork` and
`chat.locate.export` SHALL each contain `{id}` and no other placeholder; `{id}`
SHALL be unknown in `start` and `run`. `start_prompt` SHALL use the `prompt`
grammar minus `stdin`. `extends` SHALL merge `chat` per sub-key and `start_prompt`
as a scalar (child wins). Unknown keys remain decode errors.

- **GIVEN** a definition with `chat.resume` but no `chat.id`
- **WHEN** the definition is loaded
- **THEN** it is skipped with a warning naming `chat.id`

#### R2: Derived can.resume and can.fork
`clis.Can` SHALL gain `fork`. `can.resume` and `can.fork` SHALL be true exactly
when the flattened `chat.resume` / `chat.fork` is set. A file MAY still write
`can.resume`/`can.fork`; a value disagreeing with the derived value SHALL make the
definition invalid and skipped with a warning naming the key. Shipped files SHALL
drop their explicit `resume: false`.

- **GIVEN** a shipped definition with `chat.fork` set and no `can.fork`
- **WHEN** `gig clis --json` runs
- **THEN** that row's `can.fork` is `true`

### Chats: locating and listing

#### R3: Built-in file readers
A new `src/internal/chats` package SHALL provide locate (id → path) and list for
`claude`, `codex`, `gemini`, `kimi` and `agy`, ported from hexokit's
`internal/transcript`. Each SHALL keep its id guard in front of every path it
builds and refuse a non-regular file (FIFO, directory). Roots SHALL honor
`CLAUDE_CONFIG_DIR`, `CODEX_HOME` and `KIMI_CODE_HOME`; `gemini` and `agy` derive
from `$HOME`. A header read SHALL parse only `sessionId`/`id`/`session_id` and
`cwd` from at most the first 1 MiB, and no chat content SHALL be printed, logged
or written.

- **GIVEN** a synthetic chat tree under a temporary `HOME`
- **WHEN** `gig chat path claude:<uuid>` runs
- **THEN** it prints that chat's file path

#### R4: OpenCode export
For a definition with `chat.locate.export`, gig SHALL substitute `{id}`, run the
argv directly with a 15 s timeout, capture at most 32 MiB of stdout and discard
stderr. It SHALL write the result to `<state>/chats/<cli>/<id>.json` (0600 in a
0700 dir), prune exports older than one hour, refuse beyond 16 in-grace exports,
carry a `flock` on `.lock`, and return the path with `kind: export`.

- **GIVEN** a fake `opencode` that prints JSON for a valid id
- **WHEN** `gig chat path opencode:<id> --json` runs
- **THEN** the result's `kind` is `export` and the file is private

The 15 s timeout is the whole budget and belongs to the exporter: an exporter
that finishes inside 15 s SHALL succeed, and at 15 s gig SHALL kill the
exporter's process group and stop waiting on its output pipes at that same
deadline (no fixed margin subtracted, no extra drain time after it). <!-- revised: review cycle 3 -->

- **GIVEN** a fake `opencode` that sleeps 14.4 s and then prints JSON
- **WHEN** `gig chat path opencode:<id>` runs
- **THEN** it succeeds; and a fake that sleeps past 15 s fails with a timeout no later than shortly after 15 s

#### R5: Live detection
For `chat.live: {reader: claude}`, each `<root>/sessions/*.json` SHALL be read
boundedly for `pid` and `sessionId`; a chat SHALL be live when a file names it and
`kill(pid, 0)` succeeds or returns `EPERM`. Rows for CLIs without `chat.live`
SHALL report `live: null`.

- **GIVEN** a session file naming a chat with a live pid
- **WHEN** `gig chat ls --json` runs
- **THEN** that chat's `live` is `true`, and a dead pid yields `false`

#### R6: `gig chat path`
`gig chat path <cli>:<id> [--json]` SHALL split at the first colon, reject a
malformed reference, unknown CLI or id failing either guard with exit 2 before any
filesystem access, reject a CLI without `chat.locate` with exit 1, and return a
path (human) or `{chat, cli, id, path, kind}` (JSON). Not found is exit 1.

- **GIVEN** a malformed reference
- **WHEN** `gig chat path bad` runs
- **THEN** it exits 2 without touching a chat root

#### R7: `gig chat ls`
`gig chat ls [--cli C] [--cwd DIR] [--limit N] [--json]` SHALL return rows
`{chat, cli, id, path, cwd, modified, live}` newest first across CLIs, default
limit 20, `--limit 0` a usage error, `--cwd` absolute and matching only equal
non-null `cwd`, and SHALL state truncation (human line, JSON warning). An export
reader SHALL be skipped with a warning only when installed or named; a CLI with no
`chat.locate` SHALL warn only when named (exit 1 then). A missing root is zero
rows; unreadable files are skipped; exit 0 with zero rows.

A chat SHALL appear at most once in `gig chat ls`, whichever sources name it
(for Kimi, repeated index records and the tree walk), and duplicates SHALL NOT
count toward `--limit` or the truncation notice. <!-- revised: review cycle 3 -->

- **GIVEN** three synthetic chats over two directories
- **WHEN** `gig chat ls --cwd DIR --json` runs
- **THEN** only that directory's rows come back

#### R8: `gig chat` parent and completion
`gig chat` with no subcommand SHALL print help (exit 0) stating that gig only
locates chats and never prints their content. Both subcommands SHALL carry
summary, Long, exit codes and Examples, and shell completion SHALL offer
`<cli>:` prefixes and CLI names.

- **GIVEN** a completion request for the `<chat>` argument
- **WHEN** gig completes it
- **THEN** CLIs with `chat.locate` appear as `<cli>:`

### Resolution: resume and fork

#### R9: `--resume` and `--fork` on who and start
`gig who` and `gig start` SHALL accept `--resume <chat>` and `--fork <chat>`
(mutually exclusive; with `--all` a usage error). The reference SHALL be
parsed and guarded as `chat path`. The chat's CLI SHALL act as `resolve.Flags.CLI`,
so the replaced-CLI rule keeps a preset's model/effort only when the role already
resolves to that CLI. A CLI without the capability SHALL exit 1 naming it; `--cli`
naming a different CLI SHALL exit 2. The substituted args SHALL be appended to the
start argv before any `-- extra`; `result.chat` SHALL echo the reference and
`result.command.run` SHALL stay unchanged. gig SHALL NOT check that the chat
exists.

- **GIVEN** a preset whose worker is codex
- **WHEN** `gig who worker --resume claude:<id> --json` runs
- **THEN** the start argv is claude's with `--resume <id>` and claude's worker model

#### R10: start_prompt in who and clis views
`resolve.Decision` SHALL gain `start_prompt` (from the definition, omitted when
unset), and `Full`/`YAMLView` SHALL carry `chat` and `start_prompt`.

- **GIVEN** claude's definition
- **WHEN** `gig who --json` runs
- **THEN** `result.start_prompt` is `argument`

### Governance and docs

#### R11: Principle X amendment
`fab/project/constitution.md` Principle X SHALL gain the narrow exception for a
CLI's own sanitized export, and the version SHALL become 1.5.0 (MINOR).

- **GIVEN** the constitution
- **WHEN** it is read
- **THEN** Principle X names one exception and the version is 1.5.0

#### R12: Docs with the code
`docs/site/skill.md` (then `just sync-skill`, net-zero at 150 lines),
`README.md`, `docs/site/clis.md`, help text, `fab/project/context.md` and a
`docs/demos/chats.demo` SHALL describe the new commands and facts.

- **GIVEN** the shipped skill page
- **WHEN** the change lands
- **THEN** it is still 150 lines and lists `gig chat` and `--resume/--fork`

### Non-Goals
- `gig chat state`, `gig chat usage`, any verb that prints chat content — parked.
- `events:` and hexokit edits — separate steps.

## Tasks

### Phase 1: Setup

- [x] T001 Amend `fab/project/constitution.md` Principle X (sanitized-export exception) and bump to 1.5.0 <!-- R11 -->

### Phase 2: Core implementation (Part 1 — tests first)

- [x] T002 <!-- rework: cycle 2: codex/gemini FIFO and cap-test coverage --> <!-- rework: review cycle 1: strengthen per-reader guard, FIFO, live, export-cap and flag-presence tests --> Write the failing Part 1 tests: `src/cmd/gig/chat_test.go` (readers, guards, FIFO/dir, content leaks, ls order/limit/cwd/live/export, help, completion), `src/internal/clis/load_test.go` and `src/cmd/gig/clis_test.go` additions (chat validation, derived can, JSON keys); commit alone as `test:` <!-- R1 R2 R3 R4 R5 R6 R7 R8 R12 -->
- [x] T003 <!-- rework: review cycle 1: compileChatID must wrap the whole expression for a full-string match --> Add `Chat`, `Locate`, `ChatReader`, `StartPrompt` and `Can.Fork` to `src/internal/clis/definition.go`, `raw.go`, `flatten.go` (per-sub-key merge, derived can, disagreement check, `chat.id` anchoring) and `substitute.go` (`{id}` substitution) <!-- R1 R2 -->
- [x] T004 Add chat/start_prompt facts and drop `resume: false` in `src/internal/clis/shipped/*.yaml` <!-- R1 R2 -->
- [x] T005 <!-- rework: cycle 2: chat-absent guards, kimi/agy scan validation, kimi index merge, export budget/errors/EEXIST --> <!-- rework: review cycle 1: reader guards, literal roots, kimi list fallback, live JSON, export hardening --> Create `src/internal/chats/` (reference parsing, id guards, roots, `claude`/`codex`/`gemini`/`kimi`/`agy` readers, header reads, live, OpenCode export lifecycle) <!-- R3 R4 R5 -->
- [x] T006 <!-- rework: cycle 2: pre-load usage checks for impossible CLI names --> <!-- rework: review cycle 1: token check before load, neutral help, completion position and no-space --> Create `src/cmd/gig/chat.go` (`chat`, `chat path`, `chat ls`), register in `src/cmd/gig/main.go`, add completion in `src/cmd/gig/complete.go`, render in `src/internal/render/render.go` <!-- R6 R7 R8 -->
- [x] T007 Add `chat`/`start_prompt` to `Full`/`YAMLView` and update the `clis --json` golden `src/cmd/gig/testdata/clis-before.json`; commit the Part 1 code <!-- R2 R12 -->

### Phase 3: Core implementation (Part 2 — tests first) and integration

- [x] T008 Write the failing Part 2 tests: `src/cmd/gig/who_test.go`/`launch_test.go` additions (resume/fork argv, replaced-CLI, capability errors, flag conflicts, start_prompt, human chat line); commit alone as `test:` <!-- R9 R10 -->
- [x] T009 <!-- rework: cycle 2: parse chat flags before loading; shared locator-id validation --> <!-- rework: review cycle 1: flag presence, grammar before capability, empty-command guard before append --> Add `Chat`, `StartPrompt` to `resolve.Decision` in `src/internal/resolve/resolve.go`; add `--resume`/`--fork` to `src/cmd/gig/lookup.go`, `who.go`, `start.go`; append substituted args in the shared resolve path; human `chat` line in `src/internal/render/render.go`; commit the Part 2 code <!-- R9 R10 -->

### Phase 4: Polish

- [x] T010 <!-- rework: review cycle 1: skill page run/XDG wording, retention wording, fork demo example --> Update `docs/site/skill.md` (net-zero 150 lines) then `just sync-skill`, `README.md`, `docs/site/clis.md`, `fab/project/context.md`, and add `docs/demos/chats.demo` <!-- R12 -->
- [x] T011 `gofmt`, `go vet ./...`, `cd src && go test ./...` green <!-- R12 -->

### Phase 5: Review cycle 3 (revised plan)

- [x] T012 Write failing tests in `src/cmd/gig/chat_test.go` (or `chat_rework_test.go`): a 14.4 s fake exporter succeeds and a hung one times out at ~15 s; two identical Kimi index records list one row with no truncation warning at `--limit 1`; an invalid unindexed Kimi session directory name is refused before any path under it is built; commit alone as `test:` <!-- R3 R4 R7 -->
- [x] T013 <!-- rework: manual: dedupe chat ls rows by chat reference (cli:id) before --limit; Kimi same-file via two paths, Codex two rollouts with one id --> Fix `src/internal/chats/export.go` (full 15 s exporter budget, pipe reads bounded at the same deadline, read `overflow` only after the waiter finishes) and `src/internal/chats/chats.go` (dedupe Kimi index entries by path before appending or counting; validate the session id before `filepath.Join` in the unindexed tree walk) <!-- R3 R4 R7 -->

## Execution Order

- T002's tests fail until T003–T007 land.
- T008's tests fail until T009 lands.
- T010 after T006/T009 (documents the shipped surface).

## Acceptance

### Functional Completeness

- [x] A-001 R1: `chat` and `start_prompt` load, validate, merge through `extends`, and reject bad placeholders <!-- Review: Cycle 1: The whole-expression regex wrap and the new alternation regression pass, together with the definition validation and inheritance tests. -->
- [x] A-002 R2: `can.resume`/`can.fork` derive from `chat.*` and a disagreeing explicit value is refused <!-- Review: Validated inherited capabilities, disagreement warnings and all seven shipped definitions. -->
- [x] A-003 R3: Every file reader locates a chat in a synthetic tree and refuses a FIFO or directory <!-- Review: Cycle 2: All five readers located regular-file fixtures and refused FIFOs. The added Codex and Gemini FIFO cases passed. -->
- [x] A-004 R4: The OpenCode export writes a private file, prunes past an hour, and caps at 16 <!-- Review: Cycle 3: The private-mode, stale-file cleanup and 16th/17th export tests passed. A-025 covers the subprocess deadline. -->
- [x] A-005 R5: Claude live detection reports true for a live pid and false for a dead one <!-- Review: Cycle 1: Bounded JSON decoding now handles the indented live-PID fixture. The live/dead/no-reader test passed. -->
- [x] A-006 R6: `gig chat path` implements the result contract and exit codes <!-- Review: Cycle 2: The path and JSON tests passed. A known CLI with only a start command returned exit 1 for a valid token, and malformed or reader-invalid references returned exit 2. -->
- [ ] A-007 R7: `gig chat ls` implements rows, limit, cwd filter, truncation and skip warnings <!-- Review: Cycle 3: Same-path Kimi records now list once. Two paths for the same Kimi session, or two Codex rollouts with the same session ID, still produce duplicate chat rows and a false truncation warning at limit 1. -->
- [x] A-008 R8: `gig chat` prints help and completes `<cli>:` prefixes <!-- Review: Cycle 1: Parent help is caller-neutral. The binary completion tests verify CLI prefixes with no-space and stop offering them after the reference position. -->
- [x] A-009 R9: `--resume`/`--fork` resolve the CLI from the reference, append argv, and refuse unsupported CLIs <!-- Review: Cycle 2: The capability, argv and flag tests passed. Legacy definitions returned exit 1 naming the capability. Resume and fork rejected the same reader-invalid ID as chat path. -->
- [x] A-010 R10: `start_prompt` appears in `who --json`; `chat`/`start_prompt` appear in `clis show` <!-- Review: The command tests and Full/YAMLView definitions verify optional fields and their values. -->
- [x] A-011 R11: The constitution is 1.5.0 with the amended Principle X <!-- Review: Cycle 1: Version 1.5.0 and the sanitized-export exception are present. Principle X now explains that a later export performs the age-based cleanup. -->
- [x] A-012 R12: The docs and demo describe the new surface; the skill page stays 150 lines <!-- Review: Cycle 1: The canonical and embedded pages match at 150 lines. They document chat flags on who/start and the export state home. The demo now includes a fork. -->

### Behavioral Correctness

- [x] A-013 R9: The replaced-CLI rule keeps a preset's model only when the role resolves to the chat's CLI <!-- Review: Verified the binary tests and the existing CLI comparison in resolve.go:176, including the model/effort source selection. -->
- [x] A-014 R2: `gig who --json` and `gig clis --json` show corrected `can.resume` and new `can.fork` <!-- Review: Compared all 35 shipped CLI/role who JSON envelopes with the GA binary. Only the planned fields and corrected resume values differed. The clis golden and capability matrix passed. -->

### Removal Verification

- [x] A-015 R2: No shipped definition writes `resume: false`; no dead reader code remains <!-- Review: Cycle 2: Source searches found no exportDir declaration or references, and no shipped definition declares resume: false. -->

### Scenario Coverage

- [x] A-016 R3: `CLAUDE_CONFIG_DIR`, `CODEX_HOME` and `KIMI_CODE_HOME` move each search <!-- Review: Cycle 1: CLI home overrides select literal directories. Both lookup and listing passed for a bracketed Claude root, and the three ordinary override tests passed. -->
- [x] A-017 R7: Slug-collision cwd filtering returns only the matching directory <!-- Review: Cycle 1: Both the existing slug-collision test and the new multibyte cwd test passed. -->

### Edge Cases & Error Handling

- [x] A-018 R6: Malformed reference, unknown CLI and bad id exit 2 before any filesystem access <!-- Review: Cycle 2: chat path, who and start reject structural reference errors before config loading. The bad CLI name and missing-HOME tests passed. Unknown names and definition-specific grammars are checked against loaded definitions before chat-store access. -->
- [x] A-019 R4: Unknown, oversized, or not-installed OpenCode export paths fail without writing a file <!-- Review: Cycle 1: Unknown, oversized and missing exporter tests passed. The fake exporter now also checks the sanitizer and end-of-options flags. -->
- [x] A-024 R3: Every reader validates a candidate id (from a reference, an index or a directory name) before building any path from it <!-- Review: Cycle 3: Locate validates the reference before dispatch. Claude and agy check filename or directory IDs before joining. Kimi checks the indexed ID at chats.go:687 and the directory ID at :707 before the path at :710. Codex and Gemini listing read the full ID from a header. The invalid unindexed Kimi regression passed. -->
- [x] A-025 R4: An exporter finishing inside 15 s succeeds, and one running past 15 s is killed and reported as a timeout at that deadline <!-- Review: Cycle 3: A 14.4 s foreground exporter returned kind=export in 14.41 s. A 17 s foreground exporter exited on cancellation and gig reported a timeout in 15.02 s. The existing open-pipe timeout test also passed. -->
- [ ] A-026 R7: Repeated sources for one chat yield one `chat ls` row and do not affect `--limit` or the truncation notice <!-- Review: Cycle 3: Two identical Kimi index records and a tree entry for the same path produced one row. When the same wire file also had a second supported path, gig returned the same chat reference twice. Two Codex rollouts with one session ID also counted twice. Both cases warned at limit 1. -->

### Code Quality

- [x] A-020 Pattern consistency: New commands and packages follow the `xxxCmd()` constructor and `internal/` layering <!-- Review: chatCmd, chatPathCmd and chatLSCmd follow the command constructors. Reader and export implementations live under internal/chats. -->
- [x] A-021 No unnecessary duplication: Readers share one regular-file guard and one bounded header reader <!-- Review: Cycle 1: Every emitted file-reader row passes the shared nonblocking regular-file open. Transcript readers share the bounded line scanner. The mode-000 file regression passed. -->

### Security

- [x] A-022 R3: Chat content never appears in stdout, stderr or the state home for the file readers <!-- Review: All five synthetic readers kept a unique content marker out of stdout and stderr for human/JSON path and list, and created no state directory. -->
- [x] A-023 R4: Export files are 0600 in a 0700 directory and a symlinked/foreign-owned dir is refused <!-- Review: Cycle 2: The mode and symlink regressions passed. Concurrent first-use creation passed, and an EEXIST result now leads to a fresh directory-type and owner check before use. -->

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Human `chat ls` columns and the truncation sentence | Intake leaves the layout open; columns helper and existing wording set the pattern | S:60 R:90 A:85 D:80 |
| 2 | Certain | Export dir is `StateDir()/chats/<cli>` (StateDir already ends in `gig`) | Intake names `<state>/gig/chats`; config.StateDir() is the established helper | S:70 R:85 A:85 D:80 |
| 3 | Confident | `chat.id` requirement and structural checks run after flatten, so a child can inherit `id` | `extends` merges per sub-key; per-file checks would reject a valid child | S:75 R:85 A:85 D:80 |
| 4 | Confident | Resume/fork appended by mutating `Command.Start` in the shared lookup path | Both `who` and `start` use it; keeps `Prepare`'s extra-after ordering | S:80 R:85 A:85 D:80 |
| 5 | Confident | `result.chat` is a new `Decision.Chat` field; sources show the chat CLI as the flag layer | The reference acts exactly as `--cli`, per the intake | S:75 R:80 A:80 D:75 |

5 assumptions (2 certain, 3 confident). Run /fab-clarify to review.

## Deletion Candidates

None — this change adds new functionality without making existing code redundant.

## Deferred Findings

- should-fix — `src/internal/chats/export.go:96` — The caller returns at the deadline. If a descendant still holds a pipe, the background waiter and pipe copier can retain descriptors and the output buffer until the separate WaitDelay expires. Close the parent pipe readers at the original deadline so cleanup completes promptly in a process that keeps running.
- should-fix — `docs/memory/cli/json-envelope.md:23` — During hydrate, update command, definition, resolver and schema memory and add the planned resolution/chats topic. Those pages still describe the pre-GB contract.
