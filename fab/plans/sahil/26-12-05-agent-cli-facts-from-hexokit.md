# gig, the agent CLI facts — what moves in from hexokit

> Plan doc, written 2026-12-05 from a discussion in hexokit. It follows a sweep of every place
> hexokit holds knowledge about a specific agent CLI, run at `a9180f3e` (the head of hexokit PR
> #1275, merged to `main` as `d48cee9`) and read against gig `main` at `5723cc6`. The sweep did
> not cover hexokit's `docs/memory/` or fab-kit's source. The companion plan, for the hexokit side, is
> `fab/plans/sahil/26-12-05-slim-xk-onto-gig.md` in the hexokit repo. This plan is the gig half:
> what gig has to offer before hexokit can delete its own copies.

**Your involvement.** One decision before anything starts (**G0**, the charter change). Six smaller
decisions listed under "Open decisions", each with a recommendation. One release at the end
(**RG**). Everything else is merged under whatever queue mode you confirm with the operator.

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
| 1 | The roster of supported CLIs: seven providers | `cmd/rk/agent_registry.go` | 154 | Three more shipped definitions: `gemini`, `copilot`, `opencode` | G1 |
| 2 | Process facts: PATH binary and the process name each CLI runs as (`gemini` runs as `node`, `kimi` as `kimi-code`) | `agent_registry.go`, `cmd/rk/mux_process.go:99-115`, `internal/sessions/sessions.go:534` | (in 1) | `process:` in the definition | G1 |
| 3 | Where each CLI stores a conversation: six path layouts and their id rules | `internal/transcript/` | 826 | `chat.locate` in the definition; `gig chat path`, `gig chat ls` | G2 |
| 4 | Which conversations a live process still holds (`~/.claude/sessions/*.json`) | prose in `docs/site/skill/restore.md` | — | `live` on `gig chat ls` rows | G2 |
| 5 | How to resume and fork: `--resume <id>`, `--resume <id> --fork-session`, `codex fork <id>`; which CLIs can | `internal/riff/shell.go:59-72`, `riff.go:363-376`, `api/fork.go:184`, `api/closed.go:243`, `cmd/rk/cron_respawn_session.go:59`, `internal/snapshot/restorable.go:59` | ~150 | `chat.resume`, `chat.fork` in the definition; `--resume` and `--fork` on `gig who` and `gig start`; `can.resume` and `can.fork` made true where they are | G3 |
| 6 | Whether a CLI takes an opening prompt as an argument when started (only Claude does) | `internal/riff/deliver.go:37-46` | ~20 | `start_prompt:` in the definition, shown in `gig who --json` | G3 |
| 7 | Where each CLI's hook config lives, its format, and which hook event means what | `cmd/rk/agent_setup.go` (minus its tmux part), `agent_setup_markers.go`, `agent_setup_ownership.go` | ~1,900 | `events:` in the definition; `gig events ls`, `install`, `rm`, `status` | G4 |
| 8 | What each CLI's hook payload looks like: the chat id field, the mid-turn start source, agy's two quirks | `agent_registry.go`, `cmd/rk/agent_hook.go:265-279` | ~60 | `events.payload` in the definition, substituted into the caller's command at install time | G4 |
| 9 | Where each CLI loads user skills from | `cmd/rk/agent_setup_operator_skill.go` | 191 | `skills:` in the definition; `gig skills dirs` | G5 |
| 10 | What each CLI's screen looks like: composer glyphs, the login wall, paste chips, the "press enter" hint | `internal/promptscan/` (428), patterns in `internal/inject/ready.go:38`, `inject.go:479-484`, `inject.go:641-696` | ~600 | `screen:` in the definition | G6 |
| 11 | What a Codex agent is doing right now, read from its rollout file and its app-server socket | `internal/codexstate/` (354), `internal/codexstatus/` (161) | 515 | `gig chat state` | G7 |
| 12 | How full a conversation's context is (not on hexokit `main`; proposed in hexokit PR #1258) | — | — | `gig chat usage` | G7 |
| 13 | The per-CLI support matrix and verified versions | `docs/site/agent-hooks.md`, comments in four files | — | One `verified:` version per definition; the matrix in gig's docs; a `gig doctor` check | G8 |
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

Proposed here, confirmed or changed at G0:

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
  state:  {}                          # no artifact-based state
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
  state:  { reader: codex }           # rollout file plus the app-server socket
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
- `gig chat state <chat> [--json]`: `{state, since, detail}` with `state` one of `active`,
  `waiting`, `idle`, `unknown`. `gig chat usage <chat> [--json]`: `{used_tokens, capacity_tokens,
  observed_at}` or exit 1 when the CLI's files do not say.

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
2. **G0 first.** No G step starts until the user has answered G0.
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

---

## Steps and dependencies

| ID | Step | Depends on | Size | Gate |
|---|---|---|---|---|
| **G0** | The charter: amend the constitution and the project description so gig owns every fact about an agent CLI, not only how to start one | — | S | **user decision** |
| **G1** | Roster parity: `gemini`, `copilot` and `opencode` definitions; `process:` on all seven; `gig clis --json --full` | G0 | M | — |
| **G2** | Chats, locate and list: `chat.locate`, `chat.live`, the five file readers and the OpenCode export; `gig chat path`, `gig chat ls` | G1 | L | — |
| **G3** | Chats, resume and fork: `chat.resume`, `chat.fork`, `start_prompt`; `--resume` and `--fork` on `who` and `start`; `can.fork` | G2 | M | — |
| **G4a** | Events for the JSON-config CLIs (Claude, Codex, Gemini, agy): `events:` and `gig events ls`, `install`, `rm`, `status` | G1 | L | open decision |
| **G4b** | Events for Copilot (hook file), Kimi (TOML block) and OpenCode (plugin) | G4a | L | — |
| **G5** | Skill directories: `skills:` and `gig skills dirs` | G1 | S | open decision |
| **G6** | Screen facts: `screen:` on every definition, exposed through the one read | G1 | M | open decision |
| **G7** | Chat state and usage: `gig chat state` (Codex readers), `gig chat usage` | G2 | L | open decision |
| **G8** | The matrix and doctor: `verified:` on every definition, the support matrix in gig's docs, a `gig doctor` check per installed CLI | G4b, G6 | S | — |
| **RG** | Release gig; update the installed `gig` | all merged | S | **user action** |

```
G0 ─ G1 ─┬─ G2 ─┬─ G3
         │      └─ G7
         ├─ G4a ─ G4b ─┐
         ├─ G5         ├─ G8 ─ RG
         └─ G6 ────────┘
```

G1 to G3 carry the first value on their own: a chat command exists, and hexokit can delete its
transcript adapters and its resume and fork code. G4 is the largest single move (about 1,900
lines out of hexokit). G5 to G7 are independent of each other and can run in any order.

---

## Briefs

### G0 — The charter (docs only)

The description in `fab/project/config.yaml` and `README.md` says gig decides "which agent plays
which role, and how to start it". This step widens that to every fact about an agent CLI, and
amends the constitution to match:

- **Principle V** names the new keys beside "how to start".
- **A new principle on chats**: gig locates and never prints, copies or caches chat content.
- **A new principle on other tools' config**: gig writes into an agent CLI's config only through
  `gig events install`, marked per tool and removable.
- **Principle IV** is unchanged and is the test for everything in this plan.

The step also records the answers to the open decisions below. Constitution version 1.4.0.

### G1 — Roster parity

- Three definitions written from hexokit's registry and the CLIs' own help: `gemini`, `copilot`,
  `opencode`. A CLI with no headless form has no `run`.
- `process:` on all seven, from `agent_registry.go` and `mux_process.go:99-115`.
- `gig clis --json --full`, and the same keys on `gig clis show <name> --json`.

Behavior to test: the three new CLIs resolve through `gig who --cli`; a user definition overrides
`process`; `--full` carries every key of every shipped definition; `gig clis --json` without
`--full` is byte-identical to today.

### G2 — Chats, locate and list

Port `internal/transcript/` reader by reader. Each keeps its id guard in front of every path it
builds (hexokit Constitution I, path traversal). The OpenCode reader runs the CLI's export and
writes under `$XDG_STATE_HOME/gig/`, as the model cache does, with hexokit's one-hour lifetime.

Behavior to test: each reader finds a chat in a synthetic tree and refuses a malformed id before
touching the filesystem; an environment override (`CLAUDE_CONFIG_DIR`, `CODEX_HOME`,
`KIMI_CODE_HOME`) moves the search; `ls --cwd` returns only that directory's chats; a FIFO or a
directory at a chat's path is refused without blocking; nothing in stdout, stderr or the state
home contains chat content.

### G3 — Chats, resume and fork

Behavior to test: `who --resume claude:<id> --json` returns a start argv ending in the resume
arguments and carrying the role's model and effort; a role that resolves to another CLI still
resumes with the chat's CLI and drops that role's model; `--fork` on a CLI without `chat.fork` is
exit 1; `start_prompt` appears in `who --json`; `gig who --json` without the new flags is
unchanged for fab-kit.

### G4a, G4b — Events

Port hexokit's installers as named installers, one CLI at a time, with their marker and ownership
rules. The behavior hexokit merged in its PR #1270 (another tool's handlers survive install and
removal) is part of the contract, per tool.

Behavior to test, per CLI: install into an empty config, into a config with a person's own hooks,
and into one that already has this tool's entries; `rm` restores the file to what it was;
`--dry-run` writes nothing; two tools install side by side and each removes only its own;
`status` reports a stale entry and a command that is no longer on `PATH`.

### G5, G6, G7, G8

- **G5** ports the two directories hexokit knows and adds one per remaining CLI where it has one.
- **G6** moves the patterns as data. The engines that read a screen stay with whoever owns the
  pane.
- **G7** ports `codexstate` and `codexstatus` behind `gig chat state`, and writes `gig chat usage`
  for Codex (from the rollout's own counts) and Claude. hexokit PR #1258 holds a first version of
  both parsers; it belongs to another author and is read, not taken.
- **G8** replaces the four disagreeing version comments with one `verified:` per definition.

---

## Open decisions

| Step | Decision | Recommendation |
|---|---|---|
| G0 | Whether gig's charter widens at all. Everything else depends on it | Yes |
| G0 | Whether `gig chat` may ever print chat content (an `export` or `show` verb) | No. gig returns a path, or runs the CLI's own export into a file and returns that path |
| G4a | How hexokit's existing hook entries, written under the name `run-kit`, are handed over | `gig events install --by hexokit --adopt run-kit`: gig removes entries carrying the old mark as it writes the new ones. One release later the flag is dropped |
| G5 | Whether gig also copies skills (`gig skills install`) or only says where they go | Only says where. Copying is the caller's, and fab-kit already has it |
| G6 | Whether gig also classifies a screen (`gig screen classify` reading a capture on stdin) | Not in this plan. Data first; a classifier is worth it only if fab-kit will drop its own |
| G7 | Whether reading live state belongs in gig. It is per-CLI and tmux-free, but it runs on a read path, and gig would be executed there | Yes for `usage`. For `state`, yes only if hexokit can cache by file size and modification time |

## Parked

- **Handoff notes (`rk context`, row 14).** The store needs no tmux and handoff across CLIs is
  gig's ground, so it can move. It would be gig's first user data, and hexokit shipped it on
  2026-12-05 with a state-home migration. Decide after G2 and G3 are in use.
- **A screen classifier.** See the G6 decision.
- **fab-kit on the new commands**: skill directories, screen facts, `--resume`. A fab-kit plan of
  its own once RG is out.

## Non-goals

- gig does not learn about tmux, panes, hexokit's options or fab's stages (Constitution IV).
- gig does not track running agents or keep a registry of chats. Every answer is computed from
  the CLIs' own files at call time (Constitution I).
- No change to how a role resolves, to presets or to the context hook.
- No hexokit change. See the companion plan.
