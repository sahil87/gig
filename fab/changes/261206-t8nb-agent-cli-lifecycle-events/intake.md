# Intake: Agent CLI lifecycle events — `events:` and `gig events`

**Change**: 261206-t8nb-agent-cli-lifecycle-events
**Created**: 2026-12-06

## Origin

> Execute step GC (Events: events on all seven definitions; gig events ls, install, rm, status; the events columns of the support matrix and of gig doctor) of the plan at /home/sahil/code/sahil87/gig/fab/plans/sahil/26-12-05-agent-cli-facts-from-hexokit.md. Read the whole plan first (Decisions and Rules bind you), then implement only the GC Brief.

One-shot `/fab-new`, step **GC** of the operator plan
`/home/sahil/code/sahil87/gig/fab/plans/sahil/26-12-05-agent-cli-facts-from-hexokit.md`. The apply
agent MUST read the whole plan: § Decisions, § Reference: the contracts → Events, § Rules, § Briefs →
GC, § Open decisions. Those Rules import `26-12-04-gig-settings-contract.md` § Rules unchanged: tests
first and committed first (one `test:` commit per part), tests run the binary under a temporary `HOME`
with fake agent CLIs on a temporary `PATH`, standards check at intake, docs with the code, skill page
net-zero at its 150-line limit, nothing installs or restarts, no hexokit edits.

GA (`261205-dl36`, PR #36) and GB (`261205-xj3j`, PR #37) are merged to `main`; this worktree is off
`main` at `2e0dc8b`. GA already amended the constitution: **Principle V** names "how it reports
lifecycle events", and **Principle XI** reads: *"`gig` writes into an agent CLI's own configuration only
through `gig events install`. Every entry it writes is marked with the installing tool's name, leaves
other tools' and the person's entries untouched, and is removed by `gig events rm`. No other command
writes outside gig's own config and state homes."* No constitution change is needed in GC.

**One decision was taken with the user at intake (2026-12-06)** — the plan's GC open decision on how
hexokit's existing `run-kit`-marked entries are handed over. The plan recommended
`gig events install --by hexokit --adopt run-kit`; recognising those marks would put hexokit-specific
patterns into gig, which Constitution IV forbids. The user chose **"hexokit cleans up"**: gig gets **no
`--adopt` flag** and knows nothing of run-kit's marks. The companion hexokit step removes its own old
entries with its existing `xk agent setup --uninstall` code, then calls
`gig events install --by hexokit -- …`. (Record this in the PR body; the hexokit companion plan must
pick it up.)

## Why

1. **The problem.** Where each agent CLI keeps its hook config, its format, which native event means
   which point in a turn, and what its hook payload looks like are compiled into hexokit
   (`app/backend/cmd/rk/agent_setup.go` minus its tmux/gui/operator parts, `agent_setup_markers.go`,
   `agent_setup_ownership.go`, the payload table in `agent_registry.go` and `agent_hook.go:265-279`;
   about 1,900 lines). Any other tool that wants to know "when does this agent go idle / need a
   person" must hold the same knowledge again, and adding a CLI needs a hexokit release.
2. **If we don't.** hexokit keeps its seven installers, a new CLI still needs two releases, and the
   per-CLI facts keep drifting (hexokit's matrix says Codex 0.164.0 / Kimi 0.41.0 / agy 1.1.11 while
   gig's definitions are verified against 0.174.0 / 2.9.0 / 1.5.23).
3. **Why this approach.** Plan Decisions: the facts go into the CLI definition (Constitution V) under
   `events:`; code that is unavoidable (writing a CLI's config format) is a named installer selected
   by data (`{reader: <name>}`); gig is **not** in the hot path — per-CLI payload facts are substituted
   into the caller's command once, at install time; `gig events install` is the only command that
   writes another tool's config (Principle XI). Port, do not rewrite (Rule 3): marker/ownership rules
   and hexokit PR #1270's "another tool's handlers survive install and removal" are the contract.

## What Changes

The change is **one fab change in eight parts, in this order** (plan Rule 7; Brief: "first the
JSON-config CLIs (Claude, Codex, Gemini, agy), then Copilot (hook file), Kimi (TOML block) and OpenCode
(plugin). One part per CLI."). Each part's failing tests are written and **committed first** with a
message starting `test:`, then its code — eight `test:` commits, each ahead of the code it covers.

| Part | Content |
|---|---|
| 1 | Shared machinery + **Claude**: the `events:` definition key (parse, validate, `extends` merge, `clis show`/`--full`), the moment vocabulary, the installed-command builder, the `events.d` record, the `nested-json` installer, `gig events ls|install|rm|status`, `claude.yaml` `events:` |
| 2 | **Codex**: `codex.yaml` `events:` (same `nested-json` installer, `$CODEX_HOME/hooks.json`, the `/hooks` trust note) |
| 3 | **Gemini**: `gemini.yaml` `events:` (`nested-json`, `~/.gemini/settings.json`; unverified — not installed) |
| 4 | **agy**: the `named-json` installer, `agy.yaml` `events:` (the `{}` reply, `idle_field`) |
| 5 | **Copilot**: the `hook-file` installer, `copilot.yaml` `events:` |
| 6 | **Kimi**: the `toml-block` installer, `kimi.yaml` `events:` |
| 7 | **OpenCode**: the `opencode-plugin` installer, `opencode.yaml` `events:` |
| 8 | Docs and doctor: the events table of `docs/site/clis.md`, `events:` rows in `gig doctor`, `README.md`, `docs/site/skill.md` (net-zero), help text, `docs/demos/events.demo` |

Parts 1–7 each also update help/docs only as far as their CLI needs; part 8 finishes the docs. Docs
may instead be updated with each part if that is simpler — what matters is that every `test:` commit
precedes its code.

### Vocabulary: moments

A **moment** is a point in an agent's turn a CLI can run a command at. gig's vocabulary (plan § Events)
plus one addition:

| Moment | Meaning |
|---|---|
| `session_start` | a chat started, resumed or was cleared (fires before any prompt) |
| `turn_start` | the person submitted a prompt / the agent began working on a turn |
| `tool_start` | the agent is about to run a tool |
| `tool_end` | **added in GC**: a tool call finished; the agent is working again |
| `waiting` | the agent needs a person (permission prompt, question) |
| `idle` | the turn ended; the agent is at rest |
| `session_end` | the chat ended |

`tool_end` is added because hexokit maps Codex's `PostToolUse` to "active" (it is how a pane leaves
`waiting` after a person approves a tool), and the plan's six moments have nowhere to put it. Port
requires it. A definition maps `tool_end` wherever its CLI reports a post-tool event (verified at
intake), not only for Codex — the definition describes the CLI, the caller decides what a moment
means to it. Vocabulary is a closed list in code (`internal/events` or `internal/clis`); an unknown
moment key in a definition is a validation error (fail-open: that definition is skipped with a
warning, as every other definition error).

### The `events:` definition key

Plan § Reference shows `installer: {reader: …}`, `path`, `home_env`, `moments: [list]`, `payload`,
`note`. GC refines two things (names only, same shape): `path` uses GA's call-time path grammar
(`~`, `~/…`, `/…`, `${NAME:-<default>}…` — `clis.ExpandSkillDir`) instead of a separate `home_env`,
and `moments` is a **map from moment to the native events that mean it** (the plan's own text: "Each
definition lists the moments its CLI reports and how its own event names map to them"; a bare list
cannot say that).

```yaml
# claude.yaml
events:
  installer: { reader: nested-json }
  path: "${CLAUDE_CONFIG_DIR:-~/.claude}/settings.json"
  moments:
    session_start: [{ event: SessionStart }]
    turn_start:    [{ event: UserPromptSubmit }]
    tool_start:    [{ event: PreToolUse }]
    tool_end:      [{ event: PostToolUse }]
    waiting:       [{ event: Notification, matcher: "permission_prompt|elicitation_dialog|agent_needs_input" }]
    idle:          [{ event: Notification, matcher: idle_prompt }, { event: Stop }, { event: StopFailure }]
    session_end:   [{ event: SessionEnd }]
  payload: { chat_field: session_id, mid_turn_sources: [compact] }
  note: "Claude Code reads hooks at session start: restart running sessions to pick them up."
```

Keys:

- `installer` — `{reader: <name>}`, one of the built-in installers below. Required when `events` is set.
- `path` — the config file (or, for `hook-file` and `opencode-plugin`, the **directory** gig writes
  its own file into). Required. Expanded at call time like skill dirs; a relative `${NAME}` override
  falls back to the default, an unset/relative `$HOME` is exit 1 for commands that need it.
- `moments` — map moment → non-empty list of `{event, matcher?}`. `matcher` is the native matcher
  string, written verbatim into the entry (`nested-json`, `hook-file`, `toml-block`); for
  `opencode-plugin` it filters `event.properties.status.type`. At least one moment.
- `payload` — facts about the CLI's hook stdin, all optional: `chat_field` (string: the payload field
  carrying the chat id), `mid_turn_sources` (list: `session_start` `source` values that fire mid-turn,
  e.g. `compact`), `idle_field` (string: a boolean payload field that must be `true` for an `idle`
  stop to mean "at rest" — agy's `fullyIdle`). Unknown payload keys are validation errors.
- `reply` — optional literal the installed entry prints on stdout after the command runs, for CLIs
  whose hook contract parses stdout as a result object (agy: `"{}"`, a no-decision answer). Empty
  means the entry prints nothing.
- `note` — optional one-line activation step the person still owns (Codex `/hooks` trust review;
  restart notes). Printed by `install` (stderr in text mode, `note` in JSON).

Go types: `Events{Installer *ChatReader-like {Reader string}, Path string, Moments map[string][]EventHook, Payload *EventPayload, Reply string, Note string}`, `EventHook{Event, Matcher string}`, `EventPayload{ChatField string; MidTurnSources []string; IdleField string}`. Added to `Definition`, `Full` (`json:"events,omitempty"`), `YAMLView`, `raw` (with a `rawEvents` that merges per sub-key under `extends`: `moments` merges **per moment** — a child's list replaces the parent's for that moment; `payload` merges per field). `gig clis --json` (no `--full`) MUST stay byte-identical (`src/cmd/gig/testdata/clis-before.json`); `Summary`/`can` are unchanged. `gig clis show <name> --json`, `clis show` YAML and `gig clis --json --full` carry `events`.

### Built-in installers (ported from hexokit)

Each installer owns exactly its tool's entries, identified by a **mark that carries the installing
tool's name** (Principle XI). `<tool>` is the `--by` value (a valid name per `roles.ValidName`).

| Installer | CLIs | Native shape | gig's entries and mark |
|---|---|---|---|
| `nested-json` | claude, codex, gemini | `{"hooks": {<Event>: [{"matcher"?, "hooks": [{"type": "command", "command"}]}]}}` | one group per `{event, matcher}`; the handler `command` ends in the mark (below) |
| `named-json` | agy | top-level map of **named hooks**, each `{<Event>: [{"type": "command", "command", "timeout"}]}` (flat handlers) | gig owns exactly the top-level key `gig-<tool>`; handlers carry `"timeout": 30` (hexokit's value) |
| `hook-file` | copilot | one file per source in `<path>/`: `{"version": 1, "hooks": {<event>: [{"type": "command", "command", "matcher"?}]}}` (flat) | gig owns the whole file `<path>/gig-<tool>.json` (mode 0600); owned only if it parses and every command carries this tool's mark |
| `toml-block` | kimi | `[[hooks]]` tables (`event`, `matcher`, `command` only — unknown fields fail kimi's config load) in a person-owned `config.toml` | a marker block `# >>> gig events: <tool> >>>` … `# <<< gig events: <tool> <<<`, upserted/removed byte-exactly with no TOML parser (port `markerBlockBounds`/`upsertMarkerBlock`/`removeMarkerBlock`); begin-without-end or duplicate begin refuses that file |
| `opencode-plugin` | opencode | JS plugin files loaded at startup from `<path>/` | gig owns the whole file `<path>/gig-<tool>.js` (mode 0644), first line `// managed-by: gig events --by <tool> — do not edit` |

**The installed command** (`nested-json`, `named-json`, `hook-file`, `toml-block`). For each
`(moment, {event, matcher})` gig substitutes placeholders into the caller's argv, then builds:

```
/bin/sh -c '<q(argv0)> <q(argv1)> … >/dev/null 2>&1; exit 0' gig-events:<tool>
```

and, when the definition has a `reply` (agy):

```
/bin/sh -c '<q(argv0)> … >/dev/null 2>&1; printf "%s\n" <q(reply)>' gig-events:<tool>
```

- `q()` is POSIX single-quote quoting (`'` → `'\''`); the body is then single-quoted again as one
  `sh -c` argument the same way, so any argv survives (no rejection of shell-active characters,
  unlike hexokit's fixed paths). argv elements containing a NUL or other control character (< 0x20,
  0x7f) are refused at install (exit 2): they break the TOML basic string and JS literal.
- `/bin/sh` is absolute because hooks fire under the agent's environment, whose `PATH` may lack
  `/bin` (hexokit's reason). The `sh -c` form works whether the CLI runs the command through a shell
  or splits it into words.
- **Observer contract**: the CLI's payload reaches the command on stdin unchanged; the command's
  stdout and stderr are discarded (Claude adds SessionStart/UserPromptSubmit stdout to the model's
  context; a reply is the only thing printed); the entry always exits 0 (Copilot's `preToolUse` and
  Claude's `PreToolUse` treat a non-zero exit as a deny/block). An installed entry can therefore
  never inject context, answer a permission, or block a tool.
- **The mark** is the `$0` argument `gig-events:<tool>` after the body: harmless to the shell, and
  ownership is decided by the pattern `^/bin/sh -c '…' gig-events:<tool>$` on the whole command (a
  handler whose command merely contains the mark elsewhere is not gig's). In `nested-json`, a matcher
  group that mixes gig's handler with others (hexokit #1270) keeps the others on install and rm.

**Placeholders** in the argv, substituted per CLI and moment at install time (textual, inside each
element, like `start`'s placeholders): `{cli}` (definition name), `{moment}`, `{chat_field}`,
`{mid_turn_sources}` (comma-joined), `{idle_field}`. A placeholder whose value the CLI does not have
becomes the empty string (an element that was exactly that placeholder becomes `""`, not dropped —
the caller chooses `--flag={x}` forms). Any other `{…}` token in the argv is exit 2 before anything
is written. Example:

```
gig events install --by hexokit -- xk agent hook --agent {cli} --chat-field {chat_field} {moment}
# claude, turn_start →
/bin/sh -c ''\''xk'\'' '\''agent'\'' … '\''turn_start'\'' >/dev/null 2>&1; exit 0' gig-events:hexokit
```

(The exact quoting may differ — simplest correct POSIX nesting; a test round-trips argv with spaces,
quotes, `$`, backticks and backslashes through `/bin/sh` and asserts the command saw them verbatim.)

**`opencode-plugin`** ports `opencodePluginFile`'s behavior onto **OpenCode 2.4.4's plugin API**
(hexokit's `export const runKit = async ({client}) => ({event})` shape no longer loads — see the
verification above). OpenCode has no declarative command hooks, so gig writes a JS plugin:
`export default { id: "gig-<tool>", setup(ctx) { … } }` that subscribes with
`ctx.event.subscribe({types: [<the definition's native events>]}, handler)`. The plugin is generated
from the definition's `moments` (native event type → moment; `matcher` filters
`event.data.status.type`, e.g. `session.status`/`busy` → `turn_start`) and the caller's argv (embedded
as a JSON array literal per moment — `JSON.stringify`-safe, no shell). It spawns `argv[0]` with
`argv[1:]` via `node:child_process` (Bun- and node-compatible), stdin =
`{"<chat_field>": "<event.data.sessionID>"}` (hexokit sends `{"session_id": id}`), stdout/stderr
ignored, every error swallowed. It keeps hexokit's **root-session rule** (a subagent never fires):
`session.created` events record `parentID` (absent → root) in a per-process map; for a session first
seen on another event (a resumed root), parentage is resolved once via `ctx.session.get` when that
function exists, else the event is ignored (fail closed). It drops hexokit's tmux guard and two-path
fallback (hexokit's argv concerns; a caller can pass `/bin/sh -c '…'` as its argv). **Apply MUST
confirm the 2.4.4 shape** (default-export fields, `subscribe` signature, `ctx.session.get`) from the
installed package's sources/types before writing the template, and try loading the generated plugin
in a sandbox (temp `HOME`/`XDG_CONFIG_HOME`, no model call) if any opencode subcommand loads plugins
without starting a session; record what was and was not observed in the PR. Tests run the installed
plugin under plain `node` (skip when `node` is absent) with a fake `ctx` (fake `event.subscribe`,
`session.get`) and assert the spawned fake command received the moment and payload; another asserts a
child session (`parentID` set) does not fire.
<!-- assumed: OpenCode 2.4.4 plugin API (default export {id, setup}, ctx.event.subscribe, event.data.sessionID) read from binary strings, not observed loading -->

**Writing another tool's config safely** (all installers):

- Read with a size cap (4 MiB) and refuse a non-regular file (FIFO, directory, device) **without
  blocking** — open with `O_NONBLOCK` / check `Lstat`+`Stat` first (GB precedent for chat paths).
- A missing file is an empty document; a missing parent directory is created (0755). An empty or
  all-whitespace JSON file is `{}`. Malformed JSON, a JSON top level that is not an object, or a
  malformed marker block **refuses that CLI** (exit 1 at the end, file untouched, message names the
  file) — never clobber what gig failed to understand.
- **Symlinks are written through**: resolve the final target and replace it atomically in the
  target's directory (temp file + rename, as `config.AtomicWrite` but preserving the existing file's
  mode; new files 0600 for JSON/TOML configs, 0644 for the plugin). A dotfiles symlink must survive
  install and rm.
- **JSON is edited order-preservingly**, not through `map[string]any` (an improvement over hexokit,
  which sorted keys): keys keep their order, numbers are kept as written (`json.Number`), no HTML
  escaping (`&&` stays `&&`), the indent unit is detected from the file (first indented line; default
  two spaces) and a trailing newline is kept. Hence **rm restores the file byte-for-byte** whenever it
  was formatted as `json.Indent` would format it with that unit; otherwise it is semantically
  identical. An object emptied by rm (`hooks` with no events, an event with no groups) is deleted, as
  hexokit does; a file left as `{}` stays (gig does not delete a file it did not create as a whole).
- **Never print a config file.** Settings files and kimi's `config.toml` routinely hold credentials
  (Constitution VII). `--dry-run` and every message show only gig's own planned/removed entries (event,
  matcher, command) or block, never the surrounding file — hexokit's full-file JSON dry-run diff is
  deliberately **not** ported.

### `gig events` commands

New `src/cmd/gig/events.go` (thin cobra constructors), logic in a new `src/internal/events/`
(installers, command builder, record, status). All take `--json` (schema-1 envelope). A bare
`gig events` prints help (as `gig skills`).

**`gig events ls [cli] [--json]`** — read-only. Without a name: the installed CLIs (binary on `PATH`,
`launch.Installed`) whose definition has `events`, in `gig clis` order. With a name: that CLI whether
or not installed; a CLI without `events` is a row with `installer: null` (not an error); an unknown
name is exit 1 with the near-miss suggestion (as `skills dirs`). Row:

```json
{"cli": "claude", "installed": true, "installer": "nested-json",
 "path": "/home/u/.claude/settings.json", "found": true,
 "moments": ["session_start", "turn_start", "tool_start", "tool_end", "waiting", "idle", "session_end"],
 "tools": ["hexokit"], "note": "…"}
```

`found` = the config file (or directory) exists; `tools` = the tools whose marked entries are present
there (sorted); `moments` in vocabulary order. Text mode: one row per CLI (`CLI  INSTALLER  PATH
MOMENTS  TOOLS`).

**`gig events install --by <tool> [--cli C]… [--dry-run] [--json] -- <argv…>`** — writes.

- `--by` required (exit 2 when missing or not a valid name). argv after `--` required, non-empty
  (exit 2). Unknown placeholder or control character in argv: exit 2. These checks happen before any
  file is read.
- Targets: every installed CLI with `events` (non-installed and event-less CLIs are skipped and listed
  as `skipped` with a reason in JSON; text mode stays quiet about them unless nothing was installed).
  `--cli` (repeatable, completion = CLI names) narrows to those CLIs, installed or not; an unknown
  name is exit 1; a named CLI without `events` is exit 1 naming it.
- For each target: compute the desired entries for every `(moment, event)` of the definition, remove
  the tool's existing entries, add the desired ones (re-running replaces that tool's entries only and
  never duplicates; other tools' and the person's entries and order are untouched). A file already in
  the desired state is not rewritten (`unchanged`).
- Then record the registration: `~/.config/gig/events.d/<tool>.yaml` = `{argv: [...]}` (atomic write,
  like `hooks.d`), so `status` can tell current from stale. `--dry-run` writes neither configs nor the
  record.
- Each CLI is processed independently; a refusal (malformed file, non-regular file, write error) is
  reported for that CLI and the others proceed; exit 1 if any target failed, else 0.
- Text output (stdout): per CLI `claude: wrote /home/u/.claude/settings.json (7 entries)` /
  `unchanged` / `would write` + the entries (`  + SessionStart → session_start` etc.) under
  `--dry-run`; notes on stderr. JSON `result`:

```json
{"by": "hexokit", "argv": ["xk", "agent", "hook", "--agent", "{cli}", "{moment}"], "dry_run": false,
 "record": "/home/u/.config/gig/events.d/hexokit.yaml",
 "clis": [{"cli": "claude", "path": "…/settings.json", "action": "written",
           "entries": [{"moment": "session_start", "event": "SessionStart", "matcher": "", "command": "/bin/sh -c …"}],
           "note": "…"},
          {"cli": "gemini", "action": "skipped", "reason": "not installed"}]}
```

  `action` is `written`, `unchanged`, `would-write`, `skipped` or `failed` (with `error`).

**`gig events rm --by <tool> [--cli C]… [--dry-run] [--json]`** — writes. Removes the tool's entries
and nothing else. Not gated on `PATH` (removal must work after the CLI is gone, as hexokit): without
`--cli` it visits every CLI with `events`; files that hold none of the tool's entries are `absent`.
Without `--cli` it also deletes `events.d/<tool>.yaml`; with `--cli` the record stays. Whole files gig
owns (`hook-file`, `opencode-plugin`) are deleted and their now-empty parent directory is pruned
best-effort (`os.Remove`, never recursive); a file at gig's name that is **not** owned (no mark, or
mixed) is left untouched with a message. `--dry-run` writes nothing. Exit 1 on any refusal. JSON
`result`: `{"by", "dry_run", "record_removed": bool, "clis": [{"cli", "path", "action": "removed|absent|would-remove|failed", "removed": <n entries>}]}`.

**`gig events status [--json]`** — read-only. Rows per `(cli, tool)` for every CLI with `events` whose
config holds marked entries, plus every recorded tool × installed CLI with `events`:

```json
{"cli": "claude", "tool": "hexokit", "path": "…", "present": true, "current": true,
 "runnable": true, "detail": ""}
```

- `present` — the tool has entries in that CLI's config.
- `current` — the entries are exactly what `install` would write now from the record's argv and the
  current definition (catches a changed definition, a changed argv, missing or extra moments, a
  hand-edited entry). Entries with no record are `current: false` (detail: no `events.d` record —
  re-run install or rm).
- `runnable` — the record's `argv[0]` resolves: absolute → an existing executable regular file; a bare
  name → `exec.LookPath` (with gig's own `PATH`, noted in help); anything else → false. `null` when
  there is no record.
- **Stale** = present and not current; **dangling** = present and not runnable. Exit 1 when any
  **installed** CLI has a stale or dangling row; a recorded tool missing from an installed CLI
  (`present: false`) is reported but is not a failure (the caller may have used `--cli`). Text mode:
  `CLI  TOOL  STATE  PATH` with STATE `current|stale|dangling|missing`.

Reading is fail-open (Constitution III): an unreadable or malformed config is a row with `detail`
naming the problem (and counts as stale for the exit code); a malformed `events.d` file is skipped
with a warning (as `hooks.d`).

### Per-CLI `events:` (hexokit's values at `d48cee9`, re-verified at intake against the installed CLIs)

**Intake verification (2026-12-06, read-only: binary strings, embedded vendor docs, `kimi doctor` /
`codex doctor --json` against fresh temp homes; no real config touched, no session run):**

- **claude 2.1.332** — path `${CLAUDE_CONFIG_DIR:-~/.claude}/settings.json`, nested shape, events and
  Notification matchers confirmed; `PostToolUse` and `StopFailure` exist (mapped to `tool_end` /
  `idle`). SessionStart `source` is now startup|resume|clear|compact|**fork** (`fork` starts a new chat,
  so `mid_turn_sources` stays `[compact]`). `command` runs through a shell (bash); unknown handler keys
  are silently dropped (so a JSON-key mark would not survive a round trip through Claude — another
  reason for the `$0` mark). SessionStart/UserPromptSubmit stdout goes to the model; exit 2 blocks
  PreToolUse/UserPromptSubmit — hence the observer contract.
- **codex 0.174.0** — `$CODEX_HOME/hooks.json`, same shape; events add PostToolUse, Interrupt,
  SessionEnd, SubagentStart/Stop (subagent events deliberately not mapped, as hexokit); no Notification
  event; SessionStart sources add `fork`; `/hooks` trust review confirmed (`trusted_hash`). Hooks may
  also live in `config.toml` (`[[hooks.<Event>]]`); gig writes `hooks.json` only, as hexokit, and never
  touches `config.toml`. Unknown handler keys tolerated.
- **copilot 1.0.121** — any `*.json` in `$COPILOT_HOME/hooks/`, `{"version": 1, "hooks": {…}}` flat
  entries; `command` sets both `bash` and `powershell` (keep `command`); `sessionEnd` and `postToolUse`
  exist (mapped); camelCase event names give the camelCase payload (`sessionId`) — PascalCase names
  would give `session_id`, so gig keeps camelCase. A failing `preToolUse` hook denies the call.
- **kimi 2.9.0** — `[[hooks]]` in `$KIMI_CODE_HOME/config.toml`, fields `event`, `matcher`, `command`,
  `timeout` validated `.strict()` (an unknown key makes the **whole config invalid** — `kimi doctor`:
  `Unrecognized key`), so gig emits only `event`/`matcher`/`command`. Events add `PostToolUse`,
  `Interrupt`, `StopFailure`, `SessionEnd` (mapped). `Notification` is accepted but never fired (not
  mapped). SessionStart sources startup|resume|clear (no mid-turn source). Command runs with
  `shell: true`.
- **opencode 2.4.4** — **hexokit's plugin no longer loads.** The loader scans `plugin/` and `plugins/`
  under the config dir and requires `export default { id, setup(ctx) }` (or `{ id, effect }`); events
  come from `ctx.event.subscribe({types})` with envelope `{id, created, type, data: {…}}` and the
  session id at `event.data.sessionID`. `session.created` carries `parentID` directly;
  `session.status` has `status.type` idle|retry|busy; `session.idle` and `session.deleted` carry
  `{sessionID}`; `permission.updated` is gone → `permission.asked` / `permission.replied`. Not observed
  loading in a sandbox (`opencode plugin list --standalone` lists configured plugins only).
- **agy 1.5.23** — `~/.gemini/config/hooks.json`, named hooks (each may carry `enabled`), flat
  handlers `{type: command, command, timeout}` run via `sh -c`; **SessionStart now exists** (flat,
  startup only — mapped to `session_start`); `PostInvocation` exists (not mapped: it follows a model
  call, not a tool); still no permission/waiting or session-end event. Payload `conversationId`; Stop
  carries `fullyIdle`. Handlers must print a JSON object (`{}` = no decision).
- **gemini** — not installed; hexokit's 0.54.4 values plus Gemini CLI docs, marked unverified.

```yaml
# codex.yaml
events:
  installer: { reader: nested-json }
  path: "${CODEX_HOME:-~/.codex}/hooks.json"
  moments:
    session_start: [{ event: SessionStart }]
    turn_start:    [{ event: UserPromptSubmit }]
    tool_start:    [{ event: PreToolUse }]
    tool_end:      [{ event: PostToolUse }]
    waiting:       [{ event: PermissionRequest }]
    idle:          [{ event: Interrupt }, { event: Stop }]
    session_end:   [{ event: SessionEnd }]
  payload: { chat_field: session_id, mid_turn_sources: [compact] }
  note: "Codex skips new hooks until they are trusted: run codex, open /hooks and trust them."

# gemini.yaml (unverified: gemini not installed; hexokit's 0.54.4 values + Gemini CLI docs)
events:
  installer: { reader: nested-json }
  path: "~/.gemini/settings.json"
  moments:
    session_start: [{ event: SessionStart }]
    turn_start:    [{ event: BeforeAgent }]
    tool_start:    [{ event: BeforeTool }]
    tool_end:      [{ event: AfterTool }]
    waiting:       [{ event: Notification, matcher: ToolPermission }]
    idle:          [{ event: AfterAgent }]
    session_end:   [{ event: SessionEnd }]
  payload: { chat_field: session_id }
  note: "Gemini CLI reads hooks at session start: restart running sessions to pick them up."

# agy.yaml
events:
  installer: { reader: named-json }
  path: "~/.gemini/config/hooks.json"
  moments:
    session_start: [{ event: SessionStart }]   # new in agy 1.5.x: flat, startup only
    turn_start:    [{ event: PreInvocation }]  # before every model call
    idle:          [{ event: Stop }]           # only "at rest" when the payload's fullyIdle is true
  payload: { chat_field: conversationId, idle_field: fullyIdle }
  reply: "{}"
  note: "agy reads hooks at session start. No permission event is hooked (tool hooks are decision contracts), so agy never reports waiting."

# copilot.yaml
events:
  installer: { reader: hook-file }
  path: "${COPILOT_HOME:-~/.copilot}/hooks"
  moments:
    session_start: [{ event: sessionStart }]
    turn_start:    [{ event: userPromptSubmitted }]
    tool_start:    [{ event: preToolUse }]
    tool_end:      [{ event: postToolUse }]
    waiting:       [{ event: permissionRequest }, { event: notification, matcher: "permission_prompt|elicitation_dialog" }]
    idle:          [{ event: notification, matcher: agent_idle }, { event: agentStop }]
    session_end:   [{ event: sessionEnd }]
  payload: { chat_field: sessionId }
  note: "Copilot CLI loads hooks at start: restart running sessions to pick them up."

# kimi.yaml
events:
  installer: { reader: toml-block }
  path: "${KIMI_CODE_HOME:-~/.kimi-code}/config.toml"
  moments:
    session_start: [{ event: SessionStart }]
    turn_start:    [{ event: TurnStarted }]
    tool_start:    [{ event: PreToolUse }]
    tool_end:      [{ event: PostToolUse }]
    waiting:       [{ event: PermissionRequest }]
    idle:          [{ event: Interrupt }, { event: Stop }, { event: StopFailure }]
    session_end:   [{ event: SessionEnd }]
  payload: { chat_field: session_id }
  note: "Kimi reads hooks at session start: start a new session to pick them up."

# opencode.yaml
events:
  installer: { reader: opencode-plugin }
  path: "${XDG_CONFIG_HOME:-~/.config}/opencode/plugins"
  moments:
    session_start: [{ event: session.created }]
    turn_start:    [{ event: session.status, matcher: busy }]
    waiting:       [{ event: permission.asked }]
    idle:          [{ event: session.idle }]
  payload: { chat_field: session_id }
  note: "OpenCode loads plugins at startup: restart running sessions to pick it up."
```

Each definition's header comment records where its events facts were checked (CLI version, or
"unverified" for gemini); `verified:` stays the version the whole definition was checked against.
What hexokit's hook writer does with a moment (`session_start` → stamp + boot idle unless the source
is mid-turn; Codex subagent filtering; agy `fullyIdle` gating) stays in hexokit — gig only hands it the
facts (`{chat_field}`, `{mid_turn_sources}`, `{idle_field}`).

### Support matrix and doctor (part 8)

- `docs/site/clis.md`: replace "lifecycle-event columns will follow" with a second table,
  **Lifecycle events**: `| CLI | Installer | Config | Moments (native events) | Chat field | Activation |`
  for all seven CLIs, plus a short paragraph on `gig events` and the observer contract. The page
  states gemini's events row is unverified.
- `gig doctor`: one check per installed CLI that has marked entries, named `events:<cli>` (constant
  `CheckEventsPrefix`, as `CheckVersionPrefix`), computed from the same code as `gig events status`
  (file reads only, no exec; no time budget needed). `OK` with `hexokit current` (all tools listed),
  **`Warn`** for stale or dangling naming the tool and `gig events status`; never `Fail` — another
  tool's entries are that tool's to repair, and `gig events status` is the command that exits 1.
  Installed CLIs with no entries produce no row. Text and JSON reports gain the rows like the version
  rows; doctor help mentions them.
  <!-- assumed: doctor events rows Warn, never Fail — mirrors version-drift warnings; gig events status is the exit-1 gate -->
  <!-- assumed: a second "Lifecycle events" table instead of widening the 13-column matrix -->


### Docs with the code

- `README.md`: the command block gains `gig events install --by hexokit -- xk agent hook --agent {cli} {moment}`,
  `gig events status`, `gig events ls`; the matrix sentence mentions lifecycle events.
- `docs/site/skill.md` (then `just sync-skill`): the `gig events ls|install|rm|status` surface, the
  observer contract and the JSON shapes in as few lines as possible; **net-zero** at 150 lines (the
  limit is test-enforced).
- Help text for every new command (Long with exit codes, Examples), checked against the `help-dump`
  standard; `help-dump` tests updated.
- PR evidence: `docs/demos/events.demo` (install into a temp-HOME fake claude/codex config, `ls`,
  `status`, `rm`), run with `just demo events --before`.

### Behavior to test (minimum — plan Brief, per CLI, all through the built binary)

For each of the seven CLIs (fake binary on a temp `PATH`, temp `HOME`, synthetic configs only — Rule 5):

1. Install into an **empty** config (absent file and, for JSON, `{}`): the file gains exactly the
   definition's entries with the expected native shape and mark.
2. Install into a config with **a person's own hooks** (and unrelated settings, including a number
   above 2^53 and a string with `&&`): those survive untouched and in order.
3. Install into a config that **already has this tool's entries** (from an older argv): replaced in
   place, never duplicated; re-running with the same argv is `unchanged` and does not rewrite the file.
4. **`rm` restores the file** to what it was before install — byte-identical for the canonical-format
   fixtures (2-space and 4-space variants), `{}`-or-absent per the rules above for the empty case.
5. **`--dry-run` writes nothing**: config bytes and mtime unchanged, no `events.d` record, output names
   the planned entries and never the file's other content (assert a fake secret in the fixture never
   appears on stdout/stderr).
6. **Two tools side by side** (`--by hexokit`, `--by fab`): both present; `rm --by fab` leaves hexokit's
   entries and the person's; and the reverse. For `nested-json`, include a matcher group holding both a
   person's handler and gig's (hexokit #1270): rm keeps the person's handler in that group.
7. **`status`** reports a **stale** entry (definition changed via a user override in
   `~/.config/gig/clis/`, or a hand-edited command) and a **dangling** command (record `argv[0]` no
   longer on `PATH`), each exiting 1; all current exits 0.

Plus: `--by` missing/invalid → exit 2; unknown placeholder → exit 2 with nothing written; unknown
`--cli` → exit 1; malformed JSON / broken kimi block → that CLI refused, file untouched, exit 1, other
CLIs written; a FIFO at the config path is refused without hanging (test with a timeout); a symlinked
settings file stays a symlink and its target is updated; `ls` lists only installed CLIs and a named
uninstalled one; a user definition can override and add `events` (and an invalid `events` key skips
that definition with a warning); `gig clis --json` unchanged byte-for-byte, `--full` carries `events`
for every shipped CLI; the argv quoting round-trip through `/bin/sh`; installed entry exits 0 and
prints nothing (or only `{}` for agy) even when the command fails or prints; the OpenCode plugin test
under `node`; `gig doctor` shows `events:<cli>` OK/Warn and still exits 0 on stale entries.

## Affected Memory

- `resolution/agent-cli-definitions`: (modify) the `events:` key — installer, path grammar, moments map, payload, reply, note; `extends` per-moment merge; validation; `clis show`/`--full` carry it
- `resolution/lifecycle-events`: (new) the moment vocabulary (incl. `tool_end`), the five installers and their native shapes and marks, the installed-command form and observer contract, placeholders, the `events.d` record, ownership/coexistence rules, safe-write rules (non-regular refusal, symlink write-through, order-preserving JSON, never printing configs), status semantics, and the decision that hexokit removes its own `run-kit` entries (no `--adopt`)
- `cli/commands`: (modify) `gig events ls|install|rm|status` flags, outputs, exit codes; `gig doctor` `events:<cli>` rows
- `cli/json-envelope`: (modify) the `events` result shapes and `events` in `clis show`/`--full`

## Impact

- **New code**: `src/cmd/gig/events.go` (+ tests), `src/internal/events/` (installers, command
  builder, order-preserving JSON editor, marker blocks, opencode plugin template, record, status).
- **Modified**: `src/internal/clis/{definition,raw,flatten,load}.go` (+ `extends` merge and
  validation), all seven `src/internal/clis/shipped/*.yaml`, `src/cmd/gig/main.go` (register),
  `src/internal/doctor/` (events rows) and `src/internal/render/` (text rows), `src/cmd/gig/complete.go`
  (`--cli`, `--by` completion if natural), help-dump expectations, `docs/site/{clis,skill}.md`,
  `src/cmd/gig/skill.md` (sync), `README.md`, `docs/demos/events.demo`.
- **Not changed**: `gig who --json`, `gig start`, `gig run` (fab-kit parses `who --json` — Rule 8: no
  change), resolution, presets, the context hook, `gig clis --json` without `--full`. JSON schema stays 1.
- **Writes outside gig's homes**: only `gig events install` and `gig events rm`, only marked entries
  (Principle XI). Tests never touch the real `~/.claude`, `~/.codex`, etc. — every test sets `HOME`
  and clears/sets `CLAUDE_CONFIG_DIR`, `CODEX_HOME`, `COPILOT_HOME`, `KIMI_CODE_HOME`, `XDG_CONFIG_HOME`.
- **Standards (checked at intake)**: `principles` №1/№5 — `install`/`rm` are explicit writes named by
  their verb, scoped to the caller's own marked entries and fully reversible, with `--dry-run` sharing
  the live code path; they do not prompt (no gig writer prompts; `gig hook rm`, `preset rm` precedent),
  so no `--yes` is needed and nothing can hang on a non-TTY. №2 stdout data / stderr notes; №6
  idempotent re-runs; №9 output bounded (entries only, never files). `help-dump`: new commands appear
  in the dump; tests updated. `skill`: ≤150 lines, net-zero. `readme-extraction`: README command block
  and the `docs/site/clis.md` depth page. No conflict found.
- **fab-kit (Rule 8)**: fab-kit parses `gig who --json` and starts agents through gig; GC changes
  neither. No conflict.
- **hexokit (Rule 6)**: not edited. The companion plan's hexokit step will (a) remove its own
  `run-kit` entries with existing code, (b) call `gig events install --by hexokit -- …`, (c) map
  moments to its states (`session_start`→stamp, `turn_start`/`tool_start`/`tool_end`→active,
  `waiting`→waiting, `idle`/`session_end`→idle).

## Open Questions

- None blocking. Facts that could not be verified against an installed CLI (gemini entirely) keep
  hexokit's values and are marked unverified in the definition and the matrix (Rule 4).

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Hand-over of hexokit's `run-kit` entries: no `--adopt` flag; hexokit removes its own old entries, then calls `gig events install --by hexokit` | Asked — user chose "hexokit cleans up" (2026-12-06); Constitution IV forbids gig knowing hexokit's marks | S:95 R:70 A:90 D:90 |
| 2 | Certain | No constitution change in GC; Principles V and XI (GA) already cover events | Read `fab/project/constitution.md` 1.5.0 | S:90 R:85 A:95 D:95 |
| 3 | Certain | One fab change, eight parts in the Brief's order (Claude, Codex, Gemini, agy, Copilot, Kimi, OpenCode, then docs/doctor), one `test:` commit ahead of each part's code | Plan Rule 7 and GC Brief; Constitution IX | S:90 R:80 A:95 D:90 |
| 4 | Certain | `gig clis --json` without `--full` stays byte-identical; `who --json`, `start`, `run` unchanged; schema 1 | Plan Decisions (JSON), GA test fixture, Rule 8 | S:90 R:85 A:95 D:95 |
| 5 | Confident | Moments are a map moment → `[{event, matcher?}]`; `path` uses GA's `${NAME:-default}` grammar instead of `home_env` | Plan text requires the mapping; GA's skills grammar already expresses env-overridable homes; names-only refinement | S:75 R:80 A:80 D:75 |
| 6 | Confident | Add moment `tool_end`, mapped wherever the CLI reports a post-tool event (Codex PostToolUse as ported; Claude, Gemini, others if verified) | Port needs Codex PostToolUse→active; definitions describe the CLI, not hexokit policy | S:60 R:80 A:75 D:65 |
| 7 | Confident | Installed command = `/bin/sh -c '<quoted argv> >/dev/null 2>&1; exit 0' gig-events:<tool>` (agy: prints the `reply` instead of `exit 0`); mark is the `$0` token | Ports hexokit's absolute-`/bin/sh`, never-fail, `{}` reply; `$0` marks per tool without unknown JSON keys a CLI might reject | S:65 R:80 A:80 D:65 |
| 8 | Certain | Observer contract: payload on stdin unchanged, stdout/stderr discarded, always exit 0 | Plan "payload on stdin, unchanged"; Claude feeds hook stdout to context and treats exit 2 as block; Copilot denies on non-zero | S:75 R:80 A:90 D:80 |
| 9 | Confident | Marks/ownership: named key `gig-<tool>` (agy), file `gig-<tool>.json` (copilot), `gig-<tool>.js` with managed-by line (opencode), block `# >>> gig events: <tool> >>>` (kimi) | Principle XI "marked with the installing tool's name"; ports hexokit's per-format ownership | S:70 R:80 A:80 D:70 |
| 10 | Confident | Registration record `~/.config/gig/events.d/<tool>.yaml` `{argv}` written by install, deleted by `rm` without `--cli`; status compares against it | Status must tell current from stale without an argv; mirrors `hooks.d`/`roles.d`; inside gig's config home (Principle XI) | S:60 R:80 A:75 D:65 |
| 11 | Certain | Install targets installed CLIs (PATH) unless `--cli` names them; rm is not PATH-gated | hexokit's install gate / ungated uninstall; matches `skills dirs` named-vs-installed rule | S:75 R:85 A:85 D:75 |
| 12 | Confident | No interactive prompt and no `--yes`; `--dry-run` on install and rm | Writes are explicit, own-entries-only and reversible; no gig writer prompts; principles №1/№5 satisfied without a hang risk | S:65 R:85 A:75 D:70 |
| 13 | Certain | Never print a config file: dry-run and messages show only gig's entries/block (hexokit's full-file dry-run diff not ported) | Constitution VII; hexokit already did this for kimi's block | S:70 R:85 A:85 D:80 |
| 14 | Confident | Order-preserving JSON editing (key order, json.Number, no HTML escaping, detected indent), symlink write-through, non-regular refusal without blocking, 4 MiB cap | "rm restores the file" in the Brief; dotfile symlinks; GB's FIFO precedent | S:65 R:80 A:80 D:70 |
| 15 | Certain | Per-CLI failures are independent; any refusal → exit 1; malformed config refused, never clobbered | Ports hexokit's refuse-don't-guess; toolkit №4/№6 | S:70 R:85 A:85 D:75 |
| 16 | Confident | Placeholders `{cli}`, `{moment}`, `{chat_field}`, `{mid_turn_sources}` (comma-joined), `{idle_field}`; missing value → empty string; unknown `{…}` → exit 2 | Plan § Events names `{cli}`, `{moment}`, `{chat_field}` and "the other payload names" | S:70 R:85 A:75 D:65 |
| 17 | Confident | OpenCode plugin targets 2.4.4's `export default {id, setup(ctx)}` + `ctx.event.subscribe` API (hexokit's shape no longer loads), keeps the root-session rule via `session.created` `parentID` (+ `ctx.session.get` for resumed roots), spawns argv directly with `{"session_id": id}`; apply confirms the API from the installed package | Verified from opencode 2.4.4 strings, not observed loading; port behavior on a changed API | S:50 R:65 A:40 D:45 |
| 21 | Confident | Event maps extended from intake verification: `tool_end` (Claude/Codex/Gemini PostToolUse/AfterTool, Copilot postToolUse, Kimi PostToolUse), `session_end` (Copilot sessionEnd, Kimi SessionEnd), `idle` adds StopFailure (Claude, Kimi) and Interrupt (Kimi), agy gains `session_start` (SessionStart), OpenCode `waiting` = `permission.asked`; subagent events never mapped | Rule 4 — installed CLIs report these; definitions describe the CLI; subagent exclusion ported from hexokit | S:70 R:85 A:80 D:65 |
| 22 | Confident | gig writes Codex hooks only to `hooks.json` and Kimi entries without `timeout` | hexokit's targets; kimi rejects unknown keys and `timeout` is optional | S:70 R:80 A:80 D:75 |
| 18 | Confident | `gig doctor` `events:<cli>` rows Warn (never Fail) on stale/dangling | Plan only says "adds gig events status to gig doctor"; doctor already warns rather than fails for version drift; `events status` is the exit-1 gate | S:50 R:90 A:60 D:55 |
| 19 | Confident | Support matrix gets a second "Lifecycle events" table rather than more columns on the existing one | The existing table already has 13 columns; plan says "events columns" | S:55 R:95 A:70 D:60 |
| 20 | Certain | Gemini events are hexokit's 0.54.4 values plus Gemini docs, marked unverified | Rule 4: gemini is not installed | S:80 R:80 A:85 D:85 |

22 assumptions (9 certain, 13 confident, 0 tentative, 0 unresolved).
