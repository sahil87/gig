# gig, the agent CLI facts — what moves in from hexokit

> Plan doc, written 2026-12-05 from a discussion in hexokit. It follows a sweep of every place
> hexokit holds knowledge about a specific agent CLI, run at `a9180f3e` (the head of hexokit PR
> #1275, merged to `main` as `d48cee9`) and read against gig `main` at `5723cc6`. The sweep did
> not cover hexokit's `docs/memory/` or fab-kit's source. The companion plan, for the hexokit side, is
> `fab/plans/sahil/26-12-05-slim-xk-onto-gig.md` in the hexokit repo. This plan is the gig half:
> what gig has to offer before hexokit can delete its own copies.

**Your involvement.** Read the constitution amendment in **GA**'s PR before it merges. Five
smaller decisions are listed under "Open decisions", each with a recommendation. One release at
the end (**RG**). Everything else is merged under whatever queue mode you confirm with the
operator.

**Revised 2026-12-05.** The first version of this plan had ten fab changes (G0 to G8). They are
now three: **GA**, **GB** and **GC**. Chat state and usage (the old G7) are parked.

**Problem.** gig was created because "which agent CLI plays this role, and how do I start it" was
trapped inside two tools. The same thing is still true for every other fact about an agent CLI.
hexokit's `xk` binary (also installed as `rk` and `hexokit`) carries about 4,400 lines of non-test
Go that describe agent CLIs and nothing else:

1. **Two rosters.** gig ships four CLI definitions (`agy`, `claude`, `codex`, `kimi`). hexokit
   instruments seven (those four plus `gemini`, `copilot`, `opencode`) and locates conversations
   for six. Supporting a new CLI means a gig definition and a hexokit release.
2. **Facts with no command.** Where a CLI stores a conversation, how to resume one and how to fork
   one are compiled into hexokit. No command answers "where is this agent's chat", so a person
   or another tool cannot ask.
3. **Claude-only by accident.** hexokit can resume a closed window, respawn a cron session and
   mark a snapshot window resumable for Claude only, because each of those sites hardcodes Claude's
   flag instead of asking what the CLI supports.
4. **Drift.** The CLI versions that hexokit's comments say were verified disagree between files
   (Codex 0.153.4 and 0.164.0; Kimi 0.41.0 and 2.3.2; agy 1.1.11 and 1.4.7; Gemini 0.54.4 and
   0.65.0). gig's `can.resume` is `false` for every CLI, while hexokit resumes Claude and forks
   Codex.
5. **Other tools need the same facts.** fab-kit's skill pages describe deploying skills into
   per-CLI directories and classifying whether an agent's screen is ready for input. Both are the
   same per-CLI knowledge, held a second time. (Read from fab-kit's skill pages, not its source.)

---

## The map

Every area of hexokit that holds per-CLI knowledge, and what it becomes in gig. Paths are under
`app/backend/` in hexokit; line counts are non-test Go from the sweep and are approximate.

| # | What hexokit holds today | Where | Lines | Becomes in gig | Step |
|---|---|---|---|---|---|
| 1 | The roster of supported CLIs: seven providers | `cmd/rk/agent_registry.go` | 154 | Three more shipped definitions: `gemini`, `copilot`, `opencode` | GA |
| 2 | Process facts: PATH binary and the process name each CLI runs as (`gemini` runs as `node`, `kimi` as `kimi-code`) | `agent_registry.go`, `cmd/rk/mux_process.go:99-115`, `internal/sessions/sessions.go:534` | (in 1) | `process:` in the definition | GA |
| 3 | Where each CLI stores a conversation: six path layouts and their id rules | `internal/transcript/` | 826 | `chat.locate` in the definition; `gig chat path`, `gig chat ls` | GB |
| 4 | Which conversations a live process still holds (`~/.claude/sessions/*.json`) | prose in `docs/site/skill/restore.md` | — | `live` on `gig chat ls` rows | GB |
| 5 | How to resume and fork: `--resume <id>`, `--resume <id> --fork-session`, `codex fork <id>`; which CLIs can | `internal/riff/shell.go:59-72`, `riff.go:363-376`, `api/fork.go:184`, `api/closed.go:243`, `cmd/rk/cron_respawn_session.go:59`, `internal/snapshot/restorable.go:59` | ~150 | `chat.resume`, `chat.fork` in the definition; `--resume` and `--fork` on `gig who` and `gig start`; `can.resume` and `can.fork` made true where they are | GB |
| 6 | Whether a CLI takes an opening prompt as an argument when started (only Claude does) | `internal/riff/deliver.go:37-46` | ~20 | `start_prompt:` in the definition, shown in `gig who --json` | GB |
| 7 | Where each CLI's hook config lives, its format, and which hook event means what | `cmd/rk/agent_setup.go` (minus its tmux part), `agent_setup_markers.go`, `agent_setup_ownership.go` | ~1,900 | `events:` in the definition; `gig events ls`, `install`, `rm`, `status` | GC |
| 8 | What each CLI's hook payload looks like: the chat id field, the mid-turn start source, agy's two quirks | `agent_registry.go`, `cmd/rk/agent_hook.go:265-279` | ~60 | `events.payload` in the definition, substituted into the caller's command at install time | GC |
| 9 | Where each CLI loads user skills from | `cmd/rk/agent_setup_operator_skill.go` | 191 | `skills:` in the definition; `gig skills dirs` | GA |
| 10 | What each CLI's screen looks like: composer glyphs, the login wall, paste chips, the "press enter" hint | `internal/promptscan/` (428), patterns in `internal/inject/ready.go:38`, `inject.go:479-484`, `inject.go:641-696` | ~600 | `screen:` in the definition | GA |
| 11 | What a Codex agent is doing right now, read from its rollout file and its app-server socket | `internal/codexstate/` (354), `internal/codexstatus/` (161) | 515 | `gig chat state` | parked |
| 12 | How full a conversation's context is (not on hexokit `main`; proposed in hexokit PR #1258) | — | — | `gig chat usage` | parked |
| 13 | The per-CLI support matrix and verified versions | `docs/site/agent-hooks.md`, comments in four files | — | One `verified:` version per definition; the matrix in gig's docs; a `gig doctor` check | GA, GC |
| 14 | Handoff notes between agents (`rk context`, merged in hexokit #1275) | `cmd/rk/context*.go` (346), `internal/agentcontext/` (440) | 786 | `gig handoff`, if you decide it moves | parked |

### What stays in hexokit, and why

gig's Constitution IV says gig must not know about tmux or HexoKit. These are tmux or daemon work
and do not move:

- **The hook writer** (`xk agent hook`): it writes the pane's state and chat identity into tmux
  options. Only its per-CLI table (row 8) moves.
- **Which pane holds which conversation.** A tmux fact. hexokit keeps the record and hands gig a
  chat reference.
- **Pane injection**: paste, Enter, the echo probe and recovery (`internal/inject`). Only the
  per-CLI patterns (row 10) move.
- **Spawning**: windows, worktrees, the launch itself (`xk riff`, operator, cron, autopilot).
- **The context hook** (`xk gig-context`): it reads a tmux option and answers gig. That is the
  seam gig asked for.
- **The tmux shim and GUI pointer** that `xk agent setup` also installs (about 740 lines).

---

## Goal

```
gig chat path claude:6f1c…      where that conversation is stored
gig chat ls --cwd .             the conversations started in this directory, newest first
gig start --resume claude:6f1c… reopen it, with the CLI that wrote it
gig start --fork codex:01J…     branch it
gig events install --by hexokit -- xk agent hook --agent {cli} {moment}
gig events status               which CLIs report lifecycle moments, and to whom
gig skills dirs                 where each installed CLI loads skills from
gig clis --json --full          every fact about every CLI, in one call
```

After this plan, adding an agent CLI to the toolkit is one definition file in gig.

---

## Decisions

Decided in the discussion (do not reopen at intake):

| Decision | Choice |
|---|---|
| Direction | Responsibilities move out of hexokit into gig wherever gig's constitution allows it; the more the better |
| The word | A conversation an agent CLI holds is a **chat**. Not "session": in gig that is a role, in hexokit a tmux session |
| Who tracks running agents | hexokit. gig never knows which pane, window or process holds a chat |

Proposed here. A step's intake may refine one; a change of direction goes to the user:

| Decision | Choice |
|---|---|
| A chat reference | `<cli>:<id>`, for example `claude:6f1c2a9e-…`. hexokit already writes this exact form into its pane option, so no caller has to convert |
| Where the facts live | In the CLI definition (Constitution V), under five new keys: `process`, `chat`, `events`, `skills`, `screen`. A user definition can add or override them like any other key |
| Where code is unavoidable | A named reader, as model discovery has today (`discover: {reader: claude}`). Each new key that needs per-CLI code takes `{reader: <name>}` or an `argv` escape; the readers live in `src/internal/` and are selected by data |
| gig and chat content | gig locates chats and never prints, copies or caches their content. A reader may read as much of a file as it needs to confirm an id. Transcripts hold secrets (Constitution VII) |
| gig and other tools' config | `gig events install` is the only command that writes into an agent CLI's own config. Every entry it writes is marked with the installing tool's name, leaves other tools' entries untouched, and is removed by `gig events rm` |
| Not in the hot path | gig is not run on every hook fire. Per-CLI payload facts are substituted into the caller's command when it is installed |
| JSON | Schema stays 1. Every change adds keys, commands or flags. `gig who --json` gains keys only; fab-kit parses it |
| Lifecycle noun | `events`. `gig hook` already means the context hook and keeps that meaning |

---

## Reference: the contracts

The specification the tests are written from. Each step's intake may refine names; a change of
shape goes to the user.

### Definition keys

Illustrated for Claude and Codex. Values are from hexokit's code at `d48cee9` and are re-verified
against the installed CLI at each step's intake.

```yaml
# claude.yaml
process: { binary: claude, comm: [claude, claude-code] }
chat:
  locate: { reader: claude }          # $CLAUDE_CONFIG_DIR|~/.claude, projects/*/<uuid>.jsonl
  live:   { reader: claude }          # ~/.claude/sessions/<pid>.json
  resume: ["--resume", "{id}"]        # appended to the start command
  fork:   ["--resume", "{id}", "--fork-session"]
start_prompt: argument                # an opening prompt may follow the start command
events:
  installer: { reader: claude-settings }
  path: "~/.claude/settings.json"
  home_env: CLAUDE_CONFIG_DIR
  moments: [session_start, turn_start, tool_start, waiting, idle]
  payload: { chat_field: session_id, mid_turn_sources: [compact] }
skills: { dirs: ["~/.claude/skills"] }
screen:
  composer: ["❯"]
  walls: [{ kind: login, text: "Not logged in · Run /login" }]
verified: "…"                         # the CLI version these facts were last checked against
```

```yaml
# codex.yaml (differences)
chat:
  locate: { reader: codex }           # $CODEX_HOME, sessions/*/*/*/rollout-*-<id>.jsonl
  resume: ["resume", "{id}"]          # verify at intake; hexokit never resumes Codex today
  fork:   ["fork", "{id}"]
events:
  installer: { reader: codex-hooks-json }
  path: "hooks.json"
  home_env: CODEX_HOME
  note: "Codex asks you to review new hooks: run /hooks once"
```

`can` gains `fork`; `can.resume` and `can.fork` are true exactly when the key is set.

### Chat commands

- `gig chat path <chat> [--json]`: `result` is `{chat, cli, id, path, kind}`. `kind` is `file`, or
  `export` when the CLI has no stable file and the path was produced by its export command
  (OpenCode). Not found is exit 1; a malformed reference or unknown CLI is exit 2. The id is
  checked against the CLI's id grammar before any path is built.
- `gig chat ls [--cli C] [--cwd DIR] [--limit N] [--json]`: rows of
  `{chat, cli, id, path, cwd, modified, live}`, newest first. `live` is `true`, `false` or `null`
  when the CLI gives no way to tell. A CLI whose reader cannot list is skipped with a warning.
- `gig who [role] --resume <chat> | --fork <chat>` and the same flags on `gig start`: the CLI comes
  from the reference, and the role supplies only model and effort when it resolves to that CLI.
  `result.command.start` is the full argv to run; `result.chat` echoes the reference. A CLI
  without the capability is exit 1 naming it. `--cli` naming a different CLI is exit 2.
- Parked, for the record of the intended shape: `gig chat state <chat> [--json]` gives
  `{state, since, detail}` with `state` one of `active`, `waiting`, `idle`, `unknown`, and
  `gig chat usage <chat> [--json]` gives `{used_tokens, capacity_tokens, observed_at}`.

### Events

A **moment** is a point in an agent's turn that a CLI can run a command at. gig's vocabulary is
small and tool-neutral: `session_start`, `turn_start`, `tool_start`, `waiting` (the agent needs a
person), `idle` (the turn ended), `session_end`. Each definition lists the moments its CLI reports
and how its own event names map to them.

- `gig events ls [cli] [--json]`: per CLI, the moments it reports and whether a config was found.
- `gig events install --by <tool> [--cli C]… [--dry-run] -- <argv…>`: installs the command for
  every moment of every installed CLI (or the named ones). In the argv, `{cli}`, `{moment}`,
  `{chat_field}` and the other `events.payload` names are replaced per CLI at install time. The
  installed command gets the CLI's own payload on stdin, unchanged. Re-running replaces that
  tool's entries only.
- `gig events rm --by <tool> [--cli C]…` removes that tool's entries and nothing else.
- `gig events status [--json]`: per CLI and tool, whether the entries are present, current and
  runnable. Exit 1 when any installed CLI has stale or dangling entries.

### One read

`gig clis --json --full` returns every flattened definition, new keys included, in one call. A
long-running caller reads it once and again when it chooses.

---

## Rules for the operator executing this plan

The rules of `26-12-04-gig-settings-contract.md` § Rules apply unchanged (plan path from gig's
main checkout, one fab change per step in a fresh worktree, tests first and committed first, tests
run the binary under a temporary `HOME`, standards check at intake, docs with the code, nothing
installs or restarts). In addition:

1. **Plan path.** `/home/sahil/code/sahil87/gig/fab/plans/sahil/26-12-05-agent-cli-facts-from-hexokit.md`.
2. **The charter rides in GA.** The user set the direction on 2026-12-05 (see Decisions). GA
   carries the constitution amendment, and its PR is not merged until the user has read that
   diff, whatever the queue's merge mode.
3. **Port, do not rewrite.** Each step that moves knowledge starts from hexokit's code and tests at
   the paths in the map. The hexokit fixtures (for example `internal/transcript/testdata/`) come
   across with it. Where gig's shape differs, the behavior stays the same.
4. **Verify against the real CLI.** Each step's intake runs the installed CLI once for every fact
   it encodes and records the CLI's version in `verified:`. A CLI that is not installed keeps
   hexokit's value and is marked unverified in the intake.
5. **Fixtures hold no real chats.** Test trees are synthetic. No step copies a real conversation,
   settings file or hook config into the repo.
6. **hexokit is not edited here.** Every hexokit change belongs to the companion plan and starts
   after RG.
7. **One change, several parts.** Each step is one fab change built in the parts its Brief lists,
   in that order. Each part's tests are written and committed before its code, so a step has one
   `test:` commit per part.

---

## Steps and dependencies

Three fab changes and one release.

| ID | Step | Depends on | Size | Gate |
|---|---|---|---|---|
| **GA** | Definition facts: the charter amendment; `gemini`, `copilot` and `opencode` definitions; `process`, `skills`, `screen` and `verified` on all seven; `gig clis --json --full`; `gig skills dirs`; the support matrix page and a `gig doctor` check per installed CLI | — | L | **user reads the constitution diff** |
| **GB** | Chats: `chat.locate`, `chat.live`, the five file readers and the OpenCode export; `gig chat path`, `gig chat ls`; `chat.resume`, `chat.fork`, `start_prompt`; `--resume` and `--fork` on `who` and `start`; `can.fork` | GA | XL | — |
| **GC** | Events: `events:` on all seven definitions; `gig events ls`, `install`, `rm`, `status`; the events columns of the support matrix and of `gig doctor` | GA | XL | open decision |
| **RG** | Release gig; update the installed `gig` | GB, GC merged | S | **user action** |

```
GA ─┬─ GB ─┐
    └─ GC ─┴─ RG
```

GB and GC both add keys to every shipped definition and both edit `docs/site/skill.md`,
`README.md` and `docs/memory/`, so they run one after the other unless the queue mode handles the
overlap. GA and GB are enough for hexokit to delete its transcript adapters and its resume and
fork code. GC is the largest single move (about 1,900 lines out of hexokit) and the riskiest,
because it writes into users' agent config files; that is why it stays a change of its own.

---

## Briefs

### GA — Definition facts

Five parts, in this order.

**Part 1, the charter (docs only).** The description in `fab/project/config.yaml` and `README.md`
says gig decides "which agent plays which role, and how to start it". Widen that to every fact
about an agent CLI, and amend the constitution to match (version 1.4.0):

- **Principle V** names the new keys beside "how to start".
- **A new principle on chats**: gig locates and never prints, copies or caches chat content.
- **A new principle on other tools' config**: gig writes into an agent CLI's config only through
  `gig events install`, marked per tool and removable.
- **Principle IV** is unchanged and is the test for everything in this plan.

**Part 2, roster parity.** Three definitions written from hexokit's registry and the CLIs' own
help: `gemini`, `copilot`, `opencode`. A CLI with no headless form has no `run`. `process:` on all
seven, from `agent_registry.go` and `mux_process.go:99-115`.

**Part 3, the one read.** `gig clis --json --full`, and the same keys on
`gig clis show <name> --json`.

**Part 4, skills and screen.** `skills:` from the two directories hexokit knows, plus one per
remaining CLI where it has one; `gig skills dirs`. `screen:` holds the patterns as data. The
engines that read a screen stay with whoever owns the pane.

**Part 5, verified versions.** One `verified:` per definition replaces the four disagreeing
version comments in hexokit. The support matrix page starts in gig's docs, and `gig doctor`
reports each installed CLI's version beside its verified one.

Behavior to test: the three new CLIs resolve through `gig who --cli`; a user definition overrides
`process`, `skills` and `screen`; `--full` carries every key of every shipped definition;
`gig clis --json` without `--full` is byte-identical to today; `gig skills dirs --json` lists only
installed CLIs; `gig doctor` warns, and does not fail, on a CLI newer than its verified version.

### GB — Chats

Two parts.

**Part 1, locate and list.** Port `internal/transcript/` reader by reader. Each keeps its id guard
in front of every path it builds (hexokit Constitution I, path traversal). The OpenCode reader
runs the CLI's export and writes under `$XDG_STATE_HOME/gig/`, as the model cache does, with
hexokit's one-hour lifetime.

Behavior to test: each reader finds a chat in a synthetic tree and refuses a malformed id before
touching the filesystem; an environment override (`CLAUDE_CONFIG_DIR`, `CODEX_HOME`,
`KIMI_CODE_HOME`) moves the search; `ls --cwd` returns only that directory's chats; a FIFO or a
directory at a chat's path is refused without blocking; nothing in stdout, stderr or the state
home contains chat content.

**Part 2, resume and fork.** Per "Chat commands".

Behavior to test: `who --resume claude:<id> --json` returns a start argv ending in the resume
arguments and carrying the role's model and effort; a role that resolves to another CLI still
resumes with the chat's CLI and drops that role's model; `--fork` on a CLI without `chat.fork` is
exit 1; `start_prompt` appears in `who --json`; `gig who --json` without the new flags is
unchanged for fab-kit.

### GC — Events

Port hexokit's installers as named installers, one CLI at a time, with their marker and ownership
rules: first the JSON-config CLIs (Claude, Codex, Gemini, agy), then Copilot (hook file), Kimi
(TOML block) and OpenCode (plugin). One part per CLI. The behavior hexokit merged in its PR #1270
(another tool's handlers survive install and removal) is part of the contract, per tool.

Behavior to test, per CLI: install into an empty config, into a config with a person's own hooks,
and into one that already has this tool's entries; `rm` restores the file to what it was;
`--dry-run` writes nothing; two tools install side by side and each removes only its own;
`status` reports a stale entry and a command that is no longer on `PATH`.

The step also fills the events columns of the support matrix and adds `gig events status` to
`gig doctor`.

---

## Open decisions

Resolved at each step's intake. Each has a recommendation, which stands unless the user says
otherwise.

| Step | Decision | Recommendation |
|---|---|---|
| GA | Whether gig also copies skills (`gig skills install`) or only says where they go | Only says where. Copying is the caller's, and fab-kit already has it |
| GA | Whether gig also classifies a screen (`gig screen classify` reading a capture on stdin) | Not in this plan. Data first; a classifier is worth it only if fab-kit will drop its own |
| GB | Whether `gig chat` may ever print chat content (an `export` or `show` verb) | No. gig returns a path, or runs the CLI's own export into a file and returns that path |
| GB | Codex's resume arguments. hexokit forks Codex and never resumes it, so there is nothing to port | Verify against the installed Codex at intake; leave `chat.resume` unset if it cannot be confirmed |
| GC | How hexokit's existing hook entries, written under the name `run-kit`, are handed over | `gig events install --by hexokit --adopt run-kit`: gig removes entries carrying the old mark as it writes the new ones. One release later the flag is dropped |

## Parked

- **Chat state and usage (rows 11 and 12).** `gig chat state` would port hexokit's two Codex
  readers; `gig chat usage` would read how full a context is. Both are per-CLI and need no tmux,
  but state runs on a read path in hexokit, so gig would be executed there, and nothing in
  hexokit needs usage yet. hexokit PR #1258 holds a first version of the usage parsers; it
  belongs to another author and is read, not taken. Until this is picked up, hexokit keeps
  `internal/codexstate` and `internal/codexstatus` as its one per-CLI reader.
- **Handoff notes (`rk context`, row 14).** The store needs no tmux and handoff across CLIs is
  gig's ground, so it can move. It would be gig's first user data, and hexokit shipped it on
  2026-12-05 with a state-home migration. Decide after GB is in use.
- **A screen classifier.** See the GA decision.
- **fab-kit on the new commands**: skill directories, screen facts, `--resume`. A fab-kit plan of
  its own once RG is out.

## Non-goals

- gig does not learn about tmux, panes, hexokit's options or fab's stages (Constitution IV).
- gig does not track running agents or keep a registry of chats. Every answer is computed from
  the CLIs' own files at call time (Constitution I).
- No change to how a role resolves, to presets or to the context hook.
- No hexokit change. See the companion plan.
