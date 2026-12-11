# Plan: Re-verify the agy Definition Against agy 1.5.28

**Change**: 261211-onot-reverify-agy-definition
**Intake**: `intake.md`

## Requirements

<!-- Facts below were observed by the sequencer on 2026-12-11 against agy 1.5.28
     (/home/linuxbrew/.linuxbrew/bin/agy → Caskroom wrapper → .../antigravity, signed in via ADC,
     GCP project noon-lab-shared-dev). They supersede the intake where the two differ. -->

### Observed agy 1.5.28 facts (input to every requirement)

- **Models.** `agy models` prints `Fetching available models...` on **stderr**. Stdout carries one `<id>\t<label>` line per model and exits 0; it took 4.15 s wall time. A captured stdout is at `/tmp/claude-1002/-home-sahil-code-sahil87-gig-worktrees-autumn-ravine/a5b40bc7-1b31-4fa1-b320-3e4848904226/scratchpad/agy-models.stdout` (30 lines), and stdout plus stderr together are at `.../scratchpad/agy-models.txt`. The ids, in order:
  `gemini-4-carbon-medium gemini-4-carbon-high gemini-4-carbon-low gemini-4-neon-high gemini-4-neon-xhigh gemini-4-neon-medium gemini-4-neon-low gemini-4-hydrogen-high gemini-4-hydrogen-xhigh gemini-4-hydrogen-medium gemini-4-hydrogen-low gemini-4-argon-high gemini-4-argon-medium gemini-4-argon-low gemini-3.8-flash-high gemini-3.8-flash-medium gemini-3.8-flash-low gemini-3.7-flash-high gemini-3.7-flash-medium gemini-3.7-flash-low gemini-3.6-flash-high gemini-3.6-flash-medium gemini-3.6-flash-low gemini-3.5-flash-medium gemini-3.5-flash gemini-3.5-flash-low gemini-3.1-pro-low-thinking gemini-3.1-flash-lite-preview gemini-3-flash-preview gemini-pro-orchestrator`.
  Labels look like `Gemini 4 Carbon (Medium)`. `gemini-3.5-flash` is labelled `Gemini 3.5 Flash (High)`, `gemini-pro-orchestrator` is labelled `Orchestrator`, and `gemini-3.1-pro-high` is gone.
- **Effort is per family.** The levels a family accepts are exactly its `-<level>` suffixes:
  - `agy -p … --model gemini-4-carbon --effort xhigh` fails: `gemini-4-carbon has no "xhigh" effort (available: low, medium, high)`. `none` and `max` fail the same way.
  - `--model gemini-4-neon --effort xhigh` → PONG.
  - `--model gemini-3.8-flash --effort low` → PONG.
  - `--model gemini-4-carbon` with no `--effort` → PONG; agy's default for the family is medium, and its status line shows `Gemini 4 Carbon · medium`.
  - `--model gemini-3.5-flash --effort high` fails: `has no "high" effort (available: low, medium)`.
  - `--model gemini-4-carbon-medium --effort high` fails: `conflicts with --effort=high`.
  - `gemini-3.1-pro-low-thinking`, `gemini-pro-orchestrator` and `gemini-3-flash-preview` with `--effort low` fail: `--effort is not supported for model "<id>"`.
  - `--effort bogus` fails: `invalid --effort "bogus" (valid: none, low, medium, high, xhigh, max)`.
- **Hooks.** The binary's hook proto has exactly these event types: `SessionStart`, `PreInvocation`, `PostInvocation`, `PreToolUse`, `PostToolUse` and `Stop`. There is no session-end and no permission/notification event. A live probe used a temporary `gig-probe` key in `~/.gemini/config/hooks.json`, restored byte-for-byte afterwards. It found:
  - Flat handlers `{type, command, timeout}` under `SessionStart`, `PreInvocation`, `PostInvocation` and `Stop` all fire. Every payload carries `conversationId`, and `Stop` also carries `fullyIdle`.
  - `PreToolUse`/`PostToolUse` fire **only** as nested groups `{"matcher": "*", "hooks": [{type, command, timeout}]}`. A flat handler, even one carrying a `matcher` field, never fires for tool events.
  - For `PreToolUse`, a handler that prints `{}` or `{"decision":""}` **denies the tool call**: agy reports `tool call denied by pre-tool hook`. A handler that prints **nothing** and exits 0 lets the tool run.
  - All six events work with handlers that print nothing: agy exits 0 and the turn completes.
- **Screen.** On a signed-in interactive start, the input line is a bare `>` between two horizontal rules (the same glyph gemini and kimi use). A long paste renders as `[Pasted text #1 1500 chars]`, which the existing `paste_chips` pattern matches after whitespace removal. A short multi-line paste renders inline.
- **Chats.** These work unchanged on 1.5.28: `gig chat ls --cli agy`, `gig chat path agy:<id>` and `--resume` → `--conversation <id>`. The cwd is not recorded per chat without reading the chat summary (content), so it stays `null`.
- **Placeholders.** `clis.Substitute` drops an argument whose placeholder value is empty, along with the bare flag just before it. So `--effort "{effort}"` vanishes when the effort is empty, as in claude's definition.

### CLI definitions: agy

#### R1: agy definition carries model and effort separately
`src/internal/clis/shipped/agy.yaml` SHALL pass the model and the effort as separate arguments:
- `start: [agy, --dangerously-skip-permissions, --model, "{model}", --effort, "{effort}"]`
- `run: [agy, --dangerously-skip-permissions, --print-timeout, 120m, --model, "{model}", --effort, "{effort}"]`

It SHALL declare `can: { run: true, effort: [low, medium, high, xhigh], native: false }`, the union of the levels the listed models accept. It SHALL set `verified: "1.5.28"`, and its comments SHALL cite 1.5.28 as the version checked.

- **GIVEN** the shipped definitions
- **WHEN** `gig who worker -c agy --effort high` runs
- **THEN** effort resolves to `high` with no "takes no effort" warning, and the start argv ends `--model <m> --effort high`
- **AND** `gig who worker -c agy --effort max` warns that `max` is not a listed effort, as for any CLI that lists levels

#### R2: agy role defaults name models agy 1.5.28 accepts
The `roles` block SHALL be:

```yaml
session:      { model: gemini-4-carbon, effort: high }
orchestrator: { model: gemini-4-carbon, effort: medium }
worker:       { model: gemini-4-carbon, effort: high }
review:       { model: gemini-4-carbon, effort: high }
fast:         { model: gemini-3.8-flash, effort: low }
```

No role SHALL name `gemini-3.1-pro-high`.

- **GIVEN** the shipped definitions
- **WHEN** `gig who fast -c agy --json` runs
- **THEN** model is `gemini-3.8-flash`, effort is `low`, and `command.run` contains `--model gemini-3.8-flash --effort low`

#### R3: agy screen facts are observed, not unset
The definition SHALL set `screen.composer: [">"]` and keep the existing `paste_chips` pattern. The comment SHALL say the composer and paste chip were observed in tmux on agy 1.5.28, replacing the "signed out, left unset" note.

- **GIVEN** the shipped agy definition
- **WHEN** `gig clis show agy --json` runs
- **THEN** `screen.composer` is `[">"]`

### Model discovery

#### R4: A built-in `agy` discovery reader
`src/internal/models` SHALL provide a reader named `agy` (constant `clis.ReaderAgy`), registered in the `readers` map and accepted by definition validation wherever reader names are checked. agy.yaml SHALL set `discover: { reader: agy }`. The reader SHALL run `agy models` (no shell) and parse stdout lines `<id>\t<label>`, skipping blank lines and lines without a tab. It SHALL fold effort variants:
- An id ending in `-<level>`, where `<level>` is one of agy's effort words (`none, low, medium, high, xhigh, max`), belongs to family `<prefix>` with that level.
- One row per family, at the position where the family is first seen. Its id is the family. Its `efforts` are the family's levels in vocabulary order (`none, low, medium, high, xhigh, max`). Its label is the first variant's label with a trailing ` (<Level>)` removed when the word matches the level case-insensitively.
- An id with no level suffix that equals a family name (`gemini-3.5-flash`) merges into that family's row, adding no effort.
- Any other id is its own row with empty efforts and its label verbatim.
- The default id is `""`, since `agy models` names none. Rows have source `tool`.

- **GIVEN** the captured `agy models` stdout as a test fixture
- **WHEN** the reader parses it
- **THEN** the rows are, in order, `gemini-4-carbon` (efforts low, medium, high; label `Gemini 4 Carbon`), `gemini-4-neon` (low, medium, high, xhigh), `gemini-4-hydrogen` (low, medium, high, xhigh), `gemini-4-argon` (low, medium, high), `gemini-3.8-flash`, `gemini-3.7-flash`, `gemini-3.6-flash` (each low, medium, high), `gemini-3.5-flash` (low, medium), `gemini-3.1-pro-low-thinking`, `gemini-3.1-flash-lite-preview`, `gemini-3-flash-preview`, `gemini-pro-orchestrator` (label `Orchestrator`), the last four with empty efforts
- **AND** a non-zero exit or a timeout is a discovery error naming `agy models`, with stderr appended per the shared runner

#### R5: Discovery timeout per reader
Each built-in reader SHALL be able to declare its own process timeout, and the agy reader SHALL use **10 s**, because `agy models` fetches over the network and took 4.15 s. Every other reader and `discover.argv` SHALL keep `DiscoveryTimeout` (3 s). Implement it as data next to the reader registry, e.g. `readerTimeouts = map[string]time.Duration{clis.ReaderAgy: 10 * time.Second}` consulted when `discoverOne` builds its environment, so a test that sets `env.timeout` directly still controls a reader call. CLIs are still discovered concurrently, so one slow agy never delays the others.

- **GIVEN** a definition with `discover: { reader: agy }`
- **WHEN** a normal `gig models` lookup builds its discovery environment
- **THEN** the timeout is 10 s, while a definition with `discover: { reader: codex }` or `{ argv: [...] }` gets 3 s

### Lifecycle events

#### R6: named-json writes a matcher entry as a nested group
In `src/internal/events/install_named.go`, an entry whose `Matcher` is non-empty SHALL be written as a nested group `{"matcher": <m>, "hooks": [<handler>]}`, where `<handler>` is `{type: "command", command, timeout: 30}` with no `matcher` field. An entry without a matcher SHALL keep the flat handler exactly as today. `Present`/`presentNamedEntries` SHALL read both shapes back, keeping the matcher and its presence, so `gig events status` reports a fresh install as current and a hand-edited group as stale. `Remove` SHALL count a nested group's handlers. Existing flat-only installs SHALL round-trip byte-identically.

- **GIVEN** a definition whose named-json moments include `tool_start: [{ event: PreToolUse, matcher: "*" }]`
- **WHEN** `gig events install --by <tool>` runs and then `gig events status`
- **THEN** `hooks.json` holds `"gig-<tool>": {"PreToolUse": [{"matcher": "*", "hooks": [{"type": "command", "command": "…", "timeout": 30}]}], …}` and status reports it current
- **AND** `gig events rm --by <tool>` removes the key and reports the right handler count

#### R7: agy events cover tool moments and never answer a tool hook
agy.yaml `events` SHALL be:

```yaml
events:
  installer: { reader: named-json }
  path: "~/.gemini/config/hooks.json"
  moments:
    session_start: [{ event: SessionStart }]
    turn_start:    [{ event: PreInvocation }]
    tool_start:    [{ event: PreToolUse, matcher: "*" }]
    tool_end:      [{ event: PostToolUse, matcher: "*" }]
    idle:          [{ event: Stop }]
  payload: { chat_field: conversationId, idle_field: fullyIdle }
  note: "agy reads hooks at session start. It has no permission or session-end event, so agy never reports waiting or session_end."
```

It SHALL have **no `reply`**, so the installed command prints nothing. This is required: a PreToolUse handler that prints `{}` denies every tool call. The comment SHALL record the 1.5.28 probe results: the six event types, the nested shape for tool events, and the deny-on-`{}` behavior.

- **GIVEN** the shipped agy definition
- **WHEN** `gig events install --by t --dry-run` (or a temp-HOME install) runs for agy
- **THEN** no installed command contains `printf` of `{}`; the PreToolUse and PostToolUse entries are nested groups with matcher `*`; and `gig events ls agy` lists `session_start,turn_start,tool_start,tool_end,idle`

### Evidence

#### R8: PR evidence transcript
A committed `docs/demos/agy-1-5-28.demo` SHALL show the changed output: `gig clis show agy`, `gig who worker -c agy --effort high`, `gig who fast -c agy`, `gig models agy --cached` (definition rows; the rig has fake CLIs) and `gig events ls agy`. Generate it with `just demo agy-1-5-28 --before`. Follow the existing `.demo` files' conventions and the rig's fake-CLI setup.

- **GIVEN** the demo file
- **WHEN** `just demo agy-1-5-28 --before` runs
- **THEN** it produces before/after transcripts showing the old `gemini-3.1-pro-high`/no-effort output and the new output

### Non-Goals

- Per-model "takes no effort" rows. `models.Merge` fills a row with empty efforts from `can.effort`, so non-variant models such as `gemini-3-flash-preview` will list `low…xhigh` although agy refuses `--effort` for them. Fixing this would change merge semantics for every CLI and the cache format; record it as a known limitation in memory.
- agy chat cwd. Not recorded per chat without reading summaries, so it stays `null`.
- Screen walls for agy's first-run trust prompt and terms screens. These are onboarding screens, not walls over a drawn composer.
- Changing `DiscoveryTimeout` for other CLIs.

### Design Decisions

#### Fold agy effort variants into family rows
**Decision**: The agy reader folds `<family>-<level>` ids into one `<family>` row whose efforts are the observed levels, matching the definition's separate `--model`/`--effort` arguments.
**Why**: agy 1.5.28 validates efforts per family and names exactly the suffix levels as available; listing variant ids would offer ids that conflict with `--effort` (`--model gemini-4-carbon-medium conflicts with --effort=high`).
**Rejected**: Listing the ids verbatim. Simpler, but a chosen id plus any effort fails at launch.
*Introduced by*: 261211-onot-reverify-agy-definition

#### Per-reader discovery timeout
**Decision**: Readers may declare their own timeout in a table beside the reader registry; agy gets 10 s and everything else keeps 3 s.
**Why**: `agy models` is a network fetch that took 4.15 s; raising the global bound would slow every CLI's failure path, and discovery stays concurrent.
**Rejected**: Raising `DiscoveryTimeout` globally (slows every broken CLI); a user-facing `discover.timeout` field (new schema surface for one reader's need); shipping the reader under 3 s (it would always time out).
*Introduced by*: 261211-onot-reverify-agy-definition

#### Silent agy hook handlers
**Decision**: agy's installed hook command prints nothing (no `reply`), and tool moments use named-json nested groups with matcher `*`.
**Why**: Probed on 1.5.28: printing `{}` from PreToolUse denies the tool; printing nothing is a no-decision for all six events; tool events fire only in the nested shape.
**Rejected**: Keeping `reply: "{}"` (fatal once tool moments are hooked, and unnecessary for the other events).
*Introduced by*: 261211-onot-reverify-agy-definition

## Tasks

### Phase 1: Setup (tests first — Constitution IX)

- [x] T001 Copy the captured `agy models` stdout from `/tmp/claude-1002/-home-sahil-code-sahil87-gig-worktrees-autumn-ravine/a5b40bc7-1b31-4fa1-b320-3e4848904226/scratchpad/agy-models.stdout` to `src/internal/models/testdata/agy-models.txt` (if the scratch file is gone, regenerate with `agy models 2>/dev/null`). Write failing tests in `src/internal/models/agy_test.go` for R4 (fold, labels, bare-id merge, non-variant rows, blank and tab-less lines skipped, non-zero exit and timeout errors via a fake `agy` script on PATH or the `env.run` seam, as `codex_test.go` does) and R5 (environment timeout 10 s for reader agy, 3 s for codex and argv) <!-- R4 -->
- [x] T002 [P] Write failing tests in `src/internal/events/` for R6: named-json install of a matcher entry writes a nested group; status reports it current; a hand-edit inside the group reads stale; rm counts nested handlers; a flat-only install is byte-identical to today. Follow the existing named-json test style <!-- R6 -->
- [x] T003 [P] Write or adjust failing binary tests in `src/cmd/gig/` for R1, R2, R3 and R7: `who worker -c agy --effort high` (no warning, argv carries `--effort high`), `who fast -c agy --json` (gemini-3.8-flash/low), `who … --effort max` warns, `clis show agy --json` composer `[">"]` and `can.effort`, and `events ls agy` moments plus an install into a temp HOME whose hooks.json has nested PreToolUse/PostToolUse groups and no `{}` reply. Update fixtures that hard-code the old agy facts: `src/cmd/gig/who_test.go`, `src/cmd/gig/models_test.go`, `src/cmd/gig/complete_test.go`, `src/cmd/gig/testdata/models-all.json`, and any events test that expects agy's `{}` reply <!-- R1 -->
- [x] T004 Run `just test`, confirm the new tests fail for the intended reasons (and nothing else broke), then commit the failing tests alone (`git add` the test files and fixtures only; message `test: agy 1.5.28 facts, agy discovery reader, named-json matcher groups (failing)`), so history shows tests before code <!-- R1 -->

### Phase 2: Core Implementation

- [x] T005 Add `ReaderAgy = "agy"` beside the other reader constants in `src/internal/clis/` and accept it wherever discover reader names are validated. Implement `discoverAgy` in `src/internal/models/agy.go` (parse plus fold per R4, using `runBounded`), register it in `readers`, and add the per-reader timeout table consulted in `discoverOne` (`src/internal/models/lookup.go`/`models.go`) per R5 <!-- R4 -->
- [x] T006 Implement nested-group writing and reading for matcher entries in `src/internal/events/install_named.go` (`namedHookValue`, `namedHandlerNode`, `namedEntryShape`, `presentNamedEntries`, `countNamedHandlers`) per R6 <!-- R6 -->
- [x] T007 Rewrite `src/internal/clis/shipped/agy.yaml` per R1, R2, R3, R4 (`discover: { reader: agy }`) and R7, with comments citing agy 1.5.28 and the probe facts above <!-- R7 -->

### Phase 3: Integration & Edge Cases

- [x] T008 Run `just test` until it passes; fix any remaining fixtures that enumerate agy models or efforts (`grep -rn 'gemini-3.1-pro-high\|gemini-3.6-flash-low' src`). Run the built binary against the real agy (`gig models agy --refresh`, `echo "Reply PONG" | gig run fast -c agy`, `gig run worker -c agy`) and confirm the discovery rows and launches. Note: `gemini-3.6-flash` may 404 for this machine's GCP project; that is the account, not gig <!-- R2 -->

### Phase 4: Polish

- [x] T009 Add `docs/demos/agy-1-5-28.demo` per R8, following existing demos, and run `just demo agy-1-5-28 --before` to confirm it generates (output files per the recipe's conventions; do not commit generated output unless existing demos do) <!-- R8 -->

## Acceptance

### Functional Completeness

- [x] A-001 R1: agy.yaml start/run pass `--model "{model}" --effort "{effort}"`, `can.effort` is `[low, medium, high, xhigh]`, `verified` is `1.5.28` — verified: agy.yaml start/run, can.effort, verified 1.5.28; TestClisShow_AgyFacts
- [x] A-002 R2: Roles are carbon high/medium/high/high and gemini-3.8-flash low; `gemini-3.1-pro-high` appears nowhere under `src/` — verified: roles match; `grep -rn gemini-3.1-pro-high src` is empty
- [x] A-003 R3: `screen.composer` is `[">"]` with a comment citing the 1.5.28 observation — verified: `gig clis show agy --json` screen.composer [">"]; comment cites 1.5.28
- [x] A-004 R4: The `agy` reader exists, is registered and validated, and agy.yaml sets `discover: { reader: agy }` — verified: clis.ReaderAgy in Readers, readers map, agy.yaml discover {reader: agy}
- [x] A-005 R5: The agy reader runs with a 10 s timeout; codex/kimi/claude readers and argv keep 3 s; `DiscoveryTimeout` is unchanged — verified: readerTimeouts + discoveryEnvironment; TestDiscoveryTimeoutPerReader
- [x] A-006 R6: named-json writes matcher entries as nested groups and reads them back as current — verified: install_named.go nested groups; temp-HOME install reads current in `events status --json`
- [x] A-007 R7: agy events include tool_start/tool_end nested with matcher `*`, have no `reply`, and the note names the missing waiting/session_end events — verified: agy.yaml events; `gig events ls agy` lists tool_start/tool_end; note names waiting/session_end
- [x] A-008 R8: `docs/demos/agy-1-5-28.demo` exists and `just demo agy-1-5-28 --before` runs — verified: `just demo agy-1-5-28 --before` produced .demo/agy-1-5-28-{before,after}.md

### Behavioral Correctness

- [x] A-009 R1: `gig who worker -c agy --effort high` prints no "takes no effort" warning, and the argv carries `--effort high` — verified: built binary prints no warning; argv ends `--effort high`
- [x] A-010 R7: An installed agy hook command prints nothing (no `{}`), so it cannot deny a tool call — verified: temp-HOME install commands end `exit 0` with no printf; TestEventsAgy_DryRunPrintsNoReply

### Scenario Coverage

- [x] A-011 R4: A test parses the committed `agy-models.txt` fixture into the exact 12 rows, efforts and labels listed in R4 — verified: TestAgyRecordedFixture
- [x] A-012 R6: Tests cover nested-group install, status current, stale-on-hand-edit, rm count, and flat-only byte identity — verified: named_matcher_test.go covers all five
- [x] A-013 R2: A real `gig run` through agy with a shipped role default succeeded during apply (recorded in the apply summary) — verified in review: `gig run worker -c agy` and `gig run fast -c agy` printed PONG, exit 0

### Edge Cases & Error Handling

- [x] A-014 R4: Blank lines, tab-less lines and the stderr banner never become rows; a non-zero exit or timeout yields an error naming `agy models` — verified: TestAgyIgnoresTheBannerBlanksAndTablessLines, TestAgyProcessFailures
- [x] A-015 R4: The bare `gemini-3.5-flash` id merges into its family row without adding `high` — verified: TestAgyBareIdMergesIntoItsFamily

### Code Quality

- [x] A-016 Pattern consistency: The agy reader, its tests and the timeout table follow the codex/kimi reader structure and naming — verified: mirrors codex/kimi reader shape (discoverX, runBounded, env.run seam tests)
- [x] A-017 No unnecessary duplication: The reader uses `runBounded` and the existing env seams; the named-json change reuses the jnode helpers — verified: runBounded, env seams and jnode helpers reused
- [x] A-018 Readability over cleverness: Fold logic is small, named and commented — verified: foldAgy/splitAgyLevel/agyFamilyLabel small and commented
- [x] A-019 No god functions: No new function exceeds ~50 lines without reason — verified: largest new function foldAgy is ~37 lines
- [x] A-020 No magic values: The effort vocabulary, the 10 s timeout and the `*` matcher are named constants or definition data — verified: agyEfforts, readerTimeouts, groupMatcherKey/groupHooksKey; `*` is definition data
- [x] A-021 Tests first: The failing tests landed in a commit before the implementation commit (Constitution IX) — verified: 99b38d4 (tests only) fails in events and cmd/gig; 8cceb16 implements

## Notes

- Check items as you review: `- [x]`
- All acceptance items must pass before `/fab-continue` (hydrate)
- If an item is not applicable, mark checked and prefix with **N/A**: `- [x] A-NNN **N/A**: {reason}`

## Deletion Candidates

- `events.reply` support (`src/internal/clis` reply field and the reply-printing branch of the installed command builder in `src/internal/events`) — no shipped definition sets `reply` any more; it stays reachable through user definitions (Constitution V), so keep unless the schema is pruned deliberately

## Deferred Findings

- should-fix — `src/internal/clis/shipped/agy.yaml:25` — the skills comment still cites "agy 1.5.23 strings" while the header says the definition was re-checked against 1.5.28; the skill dirs were not re-checked (the 1.5.28 binary's strings also name `.claude/skills`, `.gemini/skills`, `.cursor/skills`), so either re-check and update the comment or say the skills facts date from 1.5.23
- scope — `src/internal/clis/shipped/agy.yaml:22` — `can.effort` is a union, so `gig who worker -c agy --effort xhigh` (carbon) and definition rows in `gig models agy --cached` offer xhigh that agy refuses for gemini-4-carbon; a per-role or per-model effort list would need new schema (accepted in plan Assumption 2 / Non-Goals; record in memory at hydrate)

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Separate `--model`/`--effort` with family ids | Probed: agy validates effort per family and rejects variant ids combined with `--effort` | S:90 R:85 A:90 D:85 |
| 2 | Confident | `can.effort: [low, medium, high, xhigh]` (observed union) rather than agy's full validator list | No listed model accepts `none` or `max`; gig then warns before agy would fail | S:70 R:90 A:75 D:60 |
| 3 | Confident | Role defaults: carbon for heavy roles, gemini-3.8-flash for fast | Carbon is agy's own default (status line `Gemini 4 Carbon · medium`) and verified; 3.8-flash verified with `--effort low` | S:65 R:90 A:65 D:55 |
| 4 | Confident | Per-reader timeout table with 10 s for agy | Measured 4.15 s; keeps other CLIs at 3 s; tests keep control through `env.timeout` | S:70 R:85 A:75 D:60 |
| 5 | Certain | Drop agy's `reply: "{}"` and write tool moments as nested matcher groups | Live probe: `{}` denies PreToolUse; silence works for all six events; tool events fire only nested | S:90 R:85 A:90 D:85 |
| 6 | Confident | Non-variant models inheriting `can.effort` is accepted as a known limitation | Fixing needs merge and cache semantics changes across all CLIs; out of intake scope | S:60 R:80 A:70 D:65 |
| 7 | Certain | Composer `>` | Observed in tmux after onboarding on 1.5.28; matches gemini/kimi | S:90 R:95 A:90 D:90 |

7 assumptions (3 certain, 4 confident, 0 tentative).
