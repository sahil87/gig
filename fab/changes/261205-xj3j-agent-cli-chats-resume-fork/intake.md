# Intake: Agent CLI chats — locate, list, resume and fork

**Change**: 261205-xj3j-agent-cli-chats-resume-fork
**Created**: 2026-12-05

## Origin

> Execute step GB (Chats: chat.locate, chat.live, the five file readers and the OpenCode export; gig chat path, gig chat ls; chat.resume, chat.fork, start_prompt; --resume and --fork on who and start; can.fork) of the plan at /home/sahil/code/sahil87/gig/fab/plans/sahil/26-12-05-agent-cli-facts-from-hexokit.md. Read the whole plan first (Decisions and Rules bind you), then implement only the GB Brief.

One-shot `/fab-new`, step **GB** of the operator plan
`/home/sahil/code/sahil87/gig/fab/plans/sahil/26-12-05-agent-cli-facts-from-hexokit.md` (the
apply agent MUST read the whole plan: § Decisions, § Reference: the contracts, § Rules, § Briefs → GB,
§ Open decisions). That plan's Rules import `26-12-04-gig-settings-contract.md` § Rules unchanged
(tests first and committed first, tests run the binary under a temporary `HOME`, docs with the code,
skill page net-zero at 150 lines, nothing installs or restarts).

This change is built **on top of GA** (`261205-dl36-agent-cli-definition-facts`, PR
https://github.com/sahil87/gig/pull/36, not yet merged). The worktree branches from GA's head, and the
change's base branch is set to `261205-dl36-agent-cli-definition-facts`, so the PR diffs against GA.
GA added `process`, `skills`, `screen`, `verified`, `gig clis --json --full`, `gig skills dirs`, the
support matrix page `docs/site/clis.md`, the `gemini`/`copilot`/`opencode` definitions and amended the
constitution to 1.4.0 (Principles V, X, XI).

**One decision was taken with the user during intake** (2026-12-05): the Brief's OpenCode reader
(export into gig's state home) conflicts with Principle X as written ("MUST NOT … copy or cache their
content"). The user chose **"Export + amend X"**: keep the Brief, and amend Principle X with a narrow
exception for a CLI's own sanitized export (constitution 1.4.0 → **1.5.0**). Like GA, this PR carries a
constitution diff the user should read before it merges.

## Why

1. **The problem.** Where an agent CLI keeps a conversation (a **chat**), how to resume one and how to
   fork one are compiled into hexokit (`app/backend/internal/transcript/`, 826 lines; resume/fork code in
   `internal/riff/shell.go:59-72`, `riff.go:363-376`, `api/fork.go:184`, `api/closed.go:243`,
   `cmd/rk/cron_respawn_session.go:59`, `internal/snapshot/restorable.go:59`). No command answers
   "where is this agent's chat", so neither a person nor another tool can ask. hexokit can resume a
   closed window only for Claude, because each site hardcodes Claude's flag. gig's `can.resume` is
   `false` for every CLI while hexokit resumes Claude and forks Codex — the facts drift.
2. **If we don't.** hexokit keeps its transcript adapters and its Claude-only resume/fork code, each new
   CLI needs a hexokit release, and fab-kit and other tools have no way to resume a chat.
3. **Why this approach.** The plan's Decisions put every per-CLI fact into the CLI definition
   (Constitution V), with named readers in `src/internal/` where code is unavoidable, selected by data.
   GA and GB together are enough for hexokit to delete its transcript adapters and its resume/fork
   code (companion plan, after the release RG). Port, do not rewrite: behavior follows hexokit's code
   and tests (plan Rule 3).

## What Changes

The change is **one fab change in two parts, in this order** (plan Rule 7). Each part's failing tests
are written and **committed first** with a message starting `test:`, then its code. So there are
(at least) two `test:` commits, one ahead of each part.

### Part 0 (docs only, lands with Part 1): Principle X amendment, 1.5.0

In `fab/project/constitution.md`, Principle X becomes (exact wording may be polished, meaning may not):

> ### X. Chats Are Located, Never Read Out
> `gig` MAY locate an agent CLI's conversations (chats) and MUST NOT print, copy or cache their
> content. A reader may read as much of a chat file as it needs to confirm an id and the directory the
> chat belongs to. One exception: where a CLI keeps chats in a store with no per-chat file, `gig` MAY
> have that CLI's own sanitizing export write the chat into a private file under gig's state home and
> return its path; the file is removed after one hour. Rationale: transcripts hold secrets
> (Principle VII), and a path is all a caller needs.

Governance line: `**Version**: 1.5.0 | **Ratified**: 2026-12-01 | **Last Amended**: 2026-12-05`.
This is a MINOR bump (a principle widened by an exception). Note the "and the directory the chat
belongs to" clause: `gig chat ls` reports each chat's `cwd`, which for Codex lives only in the
rollout's first record (see Readers below).

### Part 1: locate and list

#### Definition keys (data, Constitution V)

New top-level keys on a CLI definition (`src/internal/clis/`: `raw.go`, `definition.go`, `flatten.go`,
`load.go`; strict decode stays — unknown keys are errors):

```yaml
chat:
  id: '<RE2 pattern>'        # the CLI's chat-id grammar; required when any other chat key is set
  locate: { reader: <name> } # OR { export: [argv with "{id}"] } — exactly one of reader/export
  live:   { reader: <name> } # optional; only `claude` exists
  resume: [args with "{id}"] # Part 2: appended to the substituted start command
  fork:   [args with "{id}"] # Part 2
start_prompt: argument       # Part 2: argument | "flag:<flag>" ; unset = the start command takes no opening prompt
```

Rules:

- `chat.id` is an RE2 pattern, anchored by gig (`^(?:…)$` if the author did not anchor). Every id is
  checked against **two** guards before any path or argv is built: a hard floor in code —
  `^[A-Za-z0-9][A-Za-z0-9_-]{0,127}$` (no leading dash, nothing path- or glob-bearing, ≤128 chars) —
  and the definition's `chat.id`. A file reader additionally keeps its own ported guard (hexokit
  Constitution I, path traversal); a user override can narrow but never widen what reaches a path.
- `{id}` is a known placeholder **only** inside `chat.locate.export`, `chat.resume` and `chat.fork`
  (each MUST contain it); it is unknown in `start`/`run`, and `{model}`/`{effort}`/`{dir}`/`{role}` are
  unknown inside `chat.*` argv.
- `chat.locate.reader` and `chat.live.reader` name a built-in reader; an unknown reader name is a
  validation error naming the valid ones (`agy, claude, codex, gemini, kimi` for locate; `claude` for live).
- `extends` merges `chat` per sub-key (child's `id`, `locate`, `live`, `resume`, `fork` each replace the
  parent's when set), as GA merges `process`/`skills`/`screen`. `start_prompt` is a scalar: child wins.
- `start_prompt` uses the `prompt` grammar minus `stdin`: `argument` or `flag:<non-space>`.
- An invalid definition is skipped with a warning, as today.

#### Shipped values (verified on this machine 2026-12-05, plan Rule 4)

| CLI | `chat.id` | `chat.locate` | `chat.live` | `chat.resume` | `chat.fork` | `start_prompt` |
|---|---|---|---|---|---|---|
| claude (2.1.332) | lowercase UUID `^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$` | `{reader: claude}` | `{reader: claude}` | `["--resume", "{id}"]` | `["--resume", "{id}", "--fork-session"]` | `argument` |
| codex (0.174.0) | UUID, any case `(?i)` | `{reader: codex}` | — | `["resume", "{id}"]` | `["fork", "{id}"]` | `argument` |
| agy (1.5.23) | UUID, any case | `{reader: agy}` | — | `["--conversation", "{id}"]` | — | `"flag:--prompt-interactive"` |
| gemini (not installed) | lowercase UUID | `{reader: gemini}` | — | — | — | — |
| kimi (2.9.0) | `^session_[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$` | `{reader: kimi}` | — | `["--session", "{id}"]` | — | — |
| opencode (2.4.4) | `^ses_[0-9a-f]{12}[A-Za-z0-9]{14}$` | `{export: [opencode, session, export, --sanitize, --, "{id}"]}` | — | `["--session", "{id}"]` | — | `"flag:--prompt"` |
| copilot (1.0.121) | UUID, any case | — (no reader; hexokit has none either) | — | `["--resume={id}"]` | — | `"flag:--interactive"` |

Evidence recorded at intake (help text and layout, structure only — no chat content was read or copied):

- **claude 2.1.332**: `claude --help` lists `-r, --resume [value]`, `--fork-session` ("When resuming,
  create a new session ID"), `Usage: claude [options] [command] [prompt]`. Layout
  `~/.claude/projects/<slug>/<uuid>.jsonl`; `~/.claude/sessions/<pid>.json` has keys including
  `sessionId`, `cwd`, `pid`, `procStart`, `status`.
- **codex 0.174.0**: `codex [OPTIONS] <COMMAND> [ARGS]`; `codex resume [OPTIONS] [SESSION_ID] [PROMPT]`
  and `codex fork [OPTIONS] [SESSION_ID] [PROMPT]`. Running
  `codex --dangerously-bypass-approvals-and-sandbox -m gpt-x -c model_reasoning_effort=high resume <uuid>`
  with stdin not a tty parsed and stopped at `Error: stdin is not a terminal`, so start options placed
  before the subcommand are accepted (same for `fork`). This resolves the plan's open decision: Codex
  resume **is confirmed**, so `chat.resume` is set. Layout
  `~/.codex/sessions/YYYY/MM/DD/rollout-<ts>-<uuid>.jsonl`; the first line is
  `{"type":"session_meta","payload":{…,"id","session_id","cwd","timestamp",…}}`. Ids are UUIDv7 lowercase.
  Top level `codex [OPTIONS] [PROMPT]` → `start_prompt: argument`.
- **agy 1.5.23**: `--conversation` "Resume a previous conversation by ID" (aliases `-r`, `--resume`);
  `--prompt-interactive` (alias `-i`) "Run an initial prompt interactively and continue the session";
  no fork. Layout `~/.gemini/antigravity-cli/brain/<uuid>/.system_generated/logs/transcript.jsonl`
  still present (hexokit verified 1.1.11). No `$`-override for the root.
- **kimi 2.9.0**: `-S, --session [id]` resume; `kimi fork [options] [sessionId]` exists but "Fork a
  session into a new session" with no indication it opens interactively and it takes none of the start
  options, so it could not be confirmed as a start-command fork → `chat.fork` **unset** (plan: leave
  unset what cannot be confirmed). `-p, --prompt` is non-interactive only → no `start_prompt`. Layout:
  `$KIMI_CODE_HOME|~/.kimi-code/session_index.jsonl` lines `{sessionId, sessionDir, workDir}`;
  `sessions/wd_<name>_<hash>/session_<uuid>/agents/main/wire.jsonl`.
- **opencode 2.4.4**: the export moved: `opencode session export [flags] [<session>]` with
  `--sanitize`; `opencode session export --standalone --sanitize -- ses_000000000000AAAAAAAAAAAAAA`
  exited **1** with `Session not found: …`, so `--` is accepted and an unknown id is exit 1 (hexokit's
  1.18.25 form `opencode export …` no longer exists). Ids in the local store match
  `^ses_[0-9a-f]{12}[A-Za-z0-9]{14}$`. `--session, -s string` "Session ID to continue";
  `--prompt string` on the start command. No fork.
- **copilot 1.0.121**: `-r, --resume [<value>]` ("session ID, task ID, ID prefix, or name"), example
  `copilot --resume=<session-id>`; `-i, --interactive <prompt>` "Start interactive mode and
  automatically execute this prompt"; no fork. GA recorded `verified: "1.0.115"`; GB bumps copilot's
  `verified` to `1.0.121` only if every copilot fact (GA's too) still holds on 1.0.121 — otherwise leave
  it and note it.
- **gemini**: not installed. Keeps hexokit's values (the locate reader from hexokit's 0.54.4 layout);
  hexokit knew no gemini resume/fork/start prompt, so those stay unset. Marked **unverified** in the
  definition's provenance comment.

Each shipped YAML gets a provenance comment line for its chat facts (e.g.
`# Chats: claude 2.1.332 --help (--resume, --fork-session); layout projects/<slug>/<uuid>.jsonl.`).
`verified:` values stay as GA set them unless a CLI's installed version differs and was fully
re-checked (copilot, see above).

#### Readers (`src/internal/chats/`, new package; ported from hexokit `internal/transcript/`)

A reader implements locate (id → path) and, where it can, list (→ rows). Each keeps its id guard in
front of every path it builds. Shared helpers ported from hexokit `adapter.go`:
`openRegularFile` (O_RDONLY|O_NONBLOCK, refuse non-regular files — a FIFO or a directory at a chat's
path is refused without blocking), the safe-token guard. Every root honors its CLI's own override.

| Reader | Root | locate | cwd for `ls` |
|---|---|---|---|
| `claude` | `$CLAUDE_CONFIG_DIR` if set, else `~/.claude` | glob `projects/*/<id>.jsonl`, first regular-file match | `--cwd DIR` narrows to `projects/<slug(DIR)>/` where slug replaces every byte not in `[A-Za-z0-9]` with `-`; the row's `cwd` is read from the first record carrying a `cwd` field (bounded header read), which also disambiguates slug collisions (`/a/b-c` vs `/a/b/c`) |
| `codex` | `$CODEX_HOME` else `~/.codex` | glob `sessions/*/*/*/rollout-*-<lower(id)>.jsonl` (bounded, no history scan) | `payload.cwd` of the first-line `session_meta` record (bounded read, ≤1 MiB) |
| `gemini` | `~/.gemini` (no override; test seam) | glob `tmp/*/chats/session-*-<id[:8]>.jsonl`, then confirm the full `sessionId` in the first record (≤1 MiB); a prefix collision without a full match is not-found | `null` (layout unverified) |
| `kimi` | `$KIMI_CODE_HOME` else `~/.kimi-code` | `session_index.jsonl` record's `sessionDir` (honored only when it is exactly under `<root>/sessions/` and `filepath.Clean`-stable), then `agents/main/wire.jsonl`; fallback glob `sessions/*/<id>/agents/main/wire.jsonl`; index read bounded 1 MiB | the index record's `workDir` (no chat-file read) |
| `agy` | `~/.gemini/antigravity-cli/brain` (no override; test seam) | deterministic `<lower(id)>/.system_generated/logs/transcript.jsonl`, must be a regular file | `null` |

For the readers with no env override (gemini, agy) the root is derived from `$HOME`, so tests move
it by setting `HOME` to a temporary directory (tests run the binary, so a Go package-level seam is not
reachable from them; `$HOME` is the seam).

A **header read** parses only named metadata fields (`sessionId`/`id`/`session_id`, `cwd`) from at most
the first 1 MiB / first record(s), and never surfaces any other field. Nothing a reader reads is printed,
logged, or written anywhere except the `cwd` and the path.

**Live** (`chat.live: {reader: claude}`): for each `<root>/sessions/*.json` (root as above, bounded read
per file, regular files only), parse `pid` and `sessionId`; the chat is live when a file names it and
the pid is alive (`kill(pid, 0)` succeeds or fails with `EPERM`). A Claude row is `live: true|false`;
every CLI without `chat.live` reports `live: null`.

**OpenCode export** (`chat.locate: {export: argv}`, ported from hexokit `opencode.go`): substitute
`{id}` into the argv, run it directly (no shell) with a **15 s** timeout, stdout captured to a
**32 MiB** bound (over the bound is an error, no file written), stderr discarded (it can echo the id
only; never print it raw). Exit non-zero or empty stdout → not found (exit 1). The export dir is
`<state>/gig/chats/<cli>/` where `<state>` is `config.StateDir()` (absolute `$XDG_STATE_HOME` else
`~/.local/state`, as the model cache): created `0700`; a symlink or non-directory there, or a dir owned
by another uid, is an error; a too-open mode is tightened to `0700`. Write is `CreateTemp`
(`.export-*`, `0600`) then atomic rename onto `<id>.json`. Before writing, under a lock, files past the
**one-hour** grace are removed and the in-grace count is checked against a cap of **16**; at the cap the
export is refused (exit 1, "too many recent exports; retry within the hour") rather than evicting a
path already handed out. Since gig has no daemon, the lock is a `flock` on `<dir>/.lock` (Unix). The
binary is looked up on `PATH`; not installed → exit 1 naming it. `kind` is `export`.

#### `gig chat path <chat> [--json]`

- `<chat>` is `<cli>:<id>`. Split at the first `:`. Malformed (no colon, empty side) → exit **2**.
  Unknown CLI → exit **2** with a near-miss "did you mean" as other commands do. An id that fails either
  guard → exit **2** ("invalid chat id for claude: …"), checked before any filesystem access.
- A known CLI whose definition has no `chat.locate` → exit **1** ("gig cannot locate copilot chats").
- Not found → exit **1**. Found → stdout the path (human), or `result` =
  `{"chat": "claude:6f1c…", "cli": "claude", "id": "6f1c…", "path": "/abs/path", "kind": "file"}`
  (`kind` `file` or `export`).

#### `gig chat ls [--cli C] [--cwd DIR] [--limit N] [--json]`

- Rows `{chat, cli, id, path, cwd, modified, live}`, newest first by file mtime across all CLIs.
  `modified` is RFC 3339 UTC; `cwd` is a string or `null`; `live` is `true`, `false` or `null`.
- Default `--limit` **20**; `--limit 0` is a usage error; when rows were cut, the human output ends with
  a line saying so (principle №9: no silent truncation) and JSON carries a warning.
- `--cli C` (repeatable not required; one value) restricts to one CLI; unknown → exit 2.
- `--cwd DIR` is made absolute and cleaned (symlinks not resolved); only rows whose `cwd` equals it
  are returned; rows with `cwd: null` are excluded under `--cwd`.
- CLIs scanned: every definition with a listing reader. A CLI whose locate cannot list (`export`
  kind: opencode) is skipped **with a warning on stderr** — only when it is installed on `PATH` or named
  with `--cli` (otherwise it is noise). A CLI with no `chat.locate` (copilot) is not listed and not
  warned about unless named with `--cli` (then exit 1, as `chat path`).
- A missing root directory is zero rows, not an error. An unreadable file is skipped.
- Bounded work: files are stat'ed and sorted by mtime, and header reads happen newest-first until
  `--limit` matching rows are collected.
- Exit 0 with zero rows when nothing matched.

#### `gig chat` parent

`gig chat` with no subcommand prints help (exit 0), like `gig skills`. Help text states that gig only
locates chats and never prints their content (Principle X). Both subcommands get layered help
(summary, Long, exit codes, Examples) per the help-dump standard, and shell completion: the `<chat>`
argument completes `<cli>:` prefixes from CLIs with `chat.locate`; `--cli` completes CLI names.

### Part 2: resume and fork

#### `--resume <chat>` and `--fork <chat>` on `gig who` and `gig start`

- The two flags are mutually exclusive (exit 2). Either with `--all` is exit 2. Not added to
  `gig run` (not in the Brief).
- The reference is parsed and guarded as in `chat path` (malformed/unknown CLI/bad id → exit 2).
- **The CLI comes from the reference.** It behaves exactly like `--cli <chat's cli>` in the resolver
  (`resolve.Flags.CLI`), so the existing replaced-CLI rule applies: when the role resolves (preset or
  default) to that same CLI, the role's preset model and effort are kept; when it resolves to another
  CLI, the preset's model/effort for that role are dropped and the chat CLI's own role defaults from its
  definition apply. Explicit `--model`/`--effort` still apply.
- `--cli X` together with `--resume`/`--fork` is fine when `X` is the chat's CLI and exit **2** when it
  names a different CLI.
- A CLI without `chat.resume` (for `--resume`) or `chat.fork` (for `--fork`) is exit **1** naming the CLI
  and the capability ("gemini cannot resume a chat (no chat.resume in its definition)").
- The resume/fork args, with `{id}` substituted, are **appended to the substituted start argv**,
  before any `-- extra` args passed to `gig start`. Example:
  `gig who worker --resume claude:6f1c2a9e-0000-4000-8000-000000000001 --json` →
  `result.command.start` = `["claude","--permission-mode","bypassPermissions","-n","<dir>","--model","sonnet","--effort","high","--resume","6f1c2a9e-0000-4000-8000-000000000001"]`,
  and `result.chat` = `"claude:6f1c2a9e-0000-4000-8000-000000000001"`. `result.command.run` is
  unchanged (resume is a start-command fact).
- gig does **not** check that the chat exists (resolving never touches chat stores — Constitution III
  keeps the resolve path fast); the CLI reports a missing chat itself.
- Human `gig who` output shows the start command with the appended args and a `chat` line.
- `gig start --resume <chat>` execs that argv exactly as `gig start` does today.

#### `can.fork` and derived `can.resume`

- `clis.Can` gains `Fork bool \`yaml:"fork" json:"fork"\``. `can.resume` and `can.fork` are **derived**:
  true exactly when `chat.resume` / `chat.fork` is set after flattening.
- Shipped files drop `resume: false` from their `can` blocks. A file may still write `can.resume` /
  `can.fork` (back-compat with user files); a value that disagrees with the derived one makes the
  definition invalid (skipped with a warning naming the key), so a stale `resume: false` alongside
  `chat.resume` is caught rather than silently ignored.

#### `start_prompt` in `gig who --json`

`resolve.Decision` gains `StartPrompt string \`json:"start_prompt,omitempty"\`` from the definition;
present for claude (`"argument"`), codex, agy, opencode, copilot; absent for kimi and gemini. Also
shown by `gig clis show` / `--full` (via `Full`, `YAMLView`).

### Visible effect on existing JSON (schema stays 1; keys added, values corrected)

- `gig who --json` without the new flags: gains `can.fork` and (where set) `start_prompt`; `can.resume`
  becomes `true` for claude, codex, agy, kimi, opencode, copilot. Nothing removed or renamed.
- `gig clis --json`: each `can` gains `fork`; `can.resume` values change as above. (GA's "byte-identical
  to today" test for `clis --json` is updated to the new expected bytes — the GB plan contract adds
  `can.fork`.)
- `gig clis --json --full` / `clis show --json`: gain `chat` and `start_prompt`.
- **fab-kit check** (plan Rule 8): fab-kit's `internal/gig/gig.go` decodes `can.{run,effort,resume,native}`
  and passes `can.resume` through to `fab dispatch resolve` output (`cmd/fab/dispatch_resolve.go:172`);
  no fab-kit behavior branches on it. New keys are ignored by its decoder. No conflict.

### Docs (with the code, plan Rule 9 imported)

- `docs/site/skill.md` (then `just sync-skill`): add `gig chat path|ls` and `--resume/--fork`, net-zero at
  150 lines.
- `README.md`: command list and a short "Chats" section; the Goal lines from the plan.
- `docs/site/clis.md` (GA's support matrix): add columns locate / live / resume / fork / start prompt.
- Help text for `chat`, `chat path`, `chat ls`, and the new flags on `who`/`start` (Long + Examples +
  exit codes).
- `docs/demos/`: a `chats.demo` transcript (rig with temp `HOME`, synthetic chat trees, fake CLIs) for
  PR Before/After evidence (Constitution § PR Evidence).
- `fab/project/context.md`: list `chats/` in the layout and the new commands.

### Tests (Constitution IX; gig tests run the binary under temp `HOME`, fake CLIs on temp `PATH`)

All fixtures are **synthetic** (plan Rule 5): placeholder strings like `SANITIZED`, never a real chat,
settings or hook file. Minimum set, from the Brief:

Part 1:
- Each reader (claude, codex, gemini, kimi, agy) finds a chat in a synthetic tree (`chat path`).
- Each refuses a malformed id (`../x`, `-rf`, `a/b`, glob `*`, wrong shape) with exit 2 **before
  touching the filesystem** (assert via a root that would fail if touched, e.g. a FIFO/unreadable root,
  or by an id that would match a planted file if it reached the glob).
- `CLAUDE_CONFIG_DIR`, `CODEX_HOME`, `KIMI_CODE_HOME` move the search.
- `ls --cwd DIR` returns only that directory's chats (including the claude slug-collision case).
- A FIFO or a directory at a chat's path is refused without blocking (test has a timeout).
- Nothing in stdout, stderr or the state home contains chat content: fixtures carry a unique marker
  string; assert it appears nowhere in outputs or under `$XDG_STATE_HOME` after `path` and `ls` for the
  file readers. The OpenCode export file is the one documented exception (amended X); its test asserts
  the file is `0600` in a `0700` dir, that the path is returned with `kind: export`, that a file older
  than one hour is pruned, and that the 17th in-grace export is refused.
- OpenCode with a fake `opencode` on `PATH`: success, unknown id (exit 1), oversized output (error, no
  file), not installed (exit 1).
- `live` is `true` for a Claude chat named by a `sessions/<pid>.json` with a live pid (the test
  process's own pid) and `false` for a dead pid; `null` for other CLIs.
- Definition validation: `chat.id` required with other chat keys; `{id}` required in resume/fork/export;
  unknown reader; `extends` merge; user override of `chat` works.

Part 2:
- `who --resume claude:<id> --json` returns a start argv ending in `--resume <id>` and carrying the
  role's model and effort.
- A role that resolves to another CLI (e.g. preset `claude-codex` worker → codex) still resumes with the
  chat's CLI and drops that role's preset model.
- `--fork` on a CLI without `chat.fork` (e.g. `kimi:`) is exit 1; `--resume` on gemini is exit 1.
- `--cli` naming a different CLI is exit 2; `--resume` with `--fork` is exit 2.
- `start_prompt` appears in `who --json` for claude.
- `gig who --json` without the new flags is unchanged for fab-kit apart from the added keys and the
  corrected `can.resume` values (golden updated deliberately).
- `gig start --resume codex:<id>` execs the fake codex with `… resume <id>` (fake CLI prints its argv).

### Standards check at intake (imported Rule 7)

`principles`, `help-dump`, `skill`, `readme-extraction` (and `config-home` for the state dir) were read:

- `gig chat path|ls` are read-only and named as reads (№5). The one write, the OpenCode export file, is
  droppable state under `$XDG_STATE_HOME/gig/`, which `config-home` allows ("droppable,
  never-authoritative files"); it is not config.
- stdout is data, `--json` offered, new JSON fields additive (№2); errors name what, why, next (№4).
- `ls` is capped with a stated truncation (№9); a missing CLI or root is a skip, not an error (№8).
- `help-dump`'s tree walk covers the new commands automatically (№3).
- The skill page stays at ≤150 lines; README/docs/site keep closure (readme-extraction).
- No conflict found. The only conflict (Principle X vs. the export) went to the user — see Origin.

### Out of scope (plan)

`gig chat state` / `gig chat usage` (parked), any `export`/`show` verb printing chat content (open
decision: no), `events:` (GC), hexokit edits (Rule 6), installing or releasing.

## Affected Memory

- `resolution/agent-cli-definitions`: (modify) the file format gains `chat` (`id`, `locate`, `live`,
  `resume`, `fork`) and `start_prompt`; `{id}` placeholder rules; derived `can.resume`/`can.fork`;
  per-CLI shipped chat facts and their verification.
- `resolution/chats`: (new) readers, roots and env overrides, id guards, header-read limits, live
  detection, the OpenCode export lifecycle (dir, mode, grace, cap, lock), and Principle X's boundary.
- `resolution/roles-and-resolver`: (modify) `--resume`/`--fork` select the CLI from the chat reference
  via the replaced-CLI rule; resume/fork args appended to the start argv.
- `cli/commands`: (modify) `gig chat`, `gig chat path`, `gig chat ls`; `--resume`/`--fork` on `who` and
  `start`; exit codes.
- `cli/json-envelope`: (modify) `chat path` and `chat ls` results; `result.chat`, `can.fork`,
  `start_prompt` on `who`; `chat`/`start_prompt` on `clis show`/`--full`.

## Impact

- **Code**: `src/internal/clis/` (raw, definition, flatten, load, substitute for `{id}`, shipped/*.yaml),
  new `src/internal/chats/` (readers, live, export, reference parsing), `src/internal/resolve/`
  (`Flags` gains the chat reference or the who/start layer maps it onto `CLI`; `Decision` gains
  `StartPrompt`, `Chat`), `src/internal/launch/` (append resume/fork args), `src/internal/render/`
  (human `chat path`/`ls`, `who` chat line), `src/cmd/gig/` (new `chat.go`, flags in `lookup.go`/
  `who.go`/`start.go`, completion in `complete.go`, `main.go` registration, help-dump coverage).
- **Docs**: constitution (1.5.0), `docs/site/skill.md` + embedded copy, `docs/site/clis.md`, `README.md`,
  `fab/project/context.md`, `docs/demos/chats.demo`, memory files above.
- **Dependencies**: none new (stdlib `syscall` for flock/kill/mkfifo in tests; Unix only, as hexokit).
- **Consumers**: fab-kit unaffected (additive keys). hexokit can delete `internal/transcript/` and its
  resume/fork code after RG (companion plan; not here).
- **Risk**: chat file formats are internal to each CLI and drift; readers read only ids and `cwd`, and
  the provenance comments record the verified versions.

## Open Questions

- None blocking. Recorded choices the apply agent may refine without going back to the user: the
  `ls` default limit (20), the export dir name (`<state>/gig/chats/<cli>/`), and the human output
  layout of `chat ls`.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | OpenCode locate runs the CLI's own sanitized export into gig's state home (1 h grace, cap 16) and Principle X is amended with that exception (constitution 1.5.0) | Asked at intake — user chose "Export + amend X" over dropping OpenCode locate or returning the argv | S:95 R:70 A:90 D:95 |
| 2 | Certain | Chat reference is `<cli>:<id>`; `chat path` result `{chat, cli, id, path, kind}`; `ls` rows `{chat, cli, id, path, cwd, modified, live}`; exit 1 not found / exit 2 malformed or unknown CLI | Plan § Reference: the contracts, § Decisions | S:95 R:75 A:95 D:95 |
| 3 | Certain | Two parts (locate+list, then resume+fork), each with its own `test:` commit ahead of its code; tests run the binary under temp HOME with synthetic fixtures | Plan Rules 3, 5, 7 and imported Rules 4, 5 | S:95 R:85 A:95 D:95 |
| 4 | Certain | `can.resume`/`can.fork` true exactly when `chat.resume`/`chat.fork` is set | Plan § Definition keys | S:90 R:75 A:90 D:90 |
| 5 | Confident | Codex `chat.resume: ["resume","{id}"]` is set (open decision resolved) | Verified on codex 0.174.0: `codex [OPTIONS] <COMMAND>`, start options before `resume <uuid>` parse | S:80 R:80 A:85 D:80 |
| 6 | Confident | Kimi `chat.fork` left unset; kimi resume is `--session {id}` | `kimi fork` takes no start options and is not shown to open interactively; plan says leave unset what cannot be confirmed | S:75 R:85 A:80 D:75 |
| 7 | Confident | Shipped resume/fork/start_prompt for agy, opencode, copilot from their installed `--help` (table in What Changes); gemini keeps hexokit's (none) and is marked unverified | Plan Rule 4 (verify installed; uninstalled keeps hexokit's value) | S:80 R:85 A:85 D:80 |
| 8 | Confident | OpenCode export argv is `opencode session export --sanitize -- {id}` (2.4.4), not hexokit's `opencode export` | Verified: unknown id exits 1 "Session not found"; old subcommand absent in 2.4.4 | S:85 R:85 A:85 D:85 |
| 9 | Confident | `chat.id` is an RE2 pattern in the definition, required with any chat key, plus a hard code floor `^[A-Za-z0-9][A-Za-z0-9_-]{0,127}$`; file readers keep their own ported guards | Ids must be checked before any path/argv (plan); copilot/opencode have no file reader, so the grammar must be data; floor stops flag/path injection from a user override | S:70 R:70 A:75 D:65 |
| 10 | Confident | `chat ls` reads a bounded header (≤1 MiB, id/cwd fields only) to get `cwd` for claude and codex; kimi uses its index `workDir`; gemini and agy report `cwd: null` | The plan's ls rows need `cwd`; amended X allows reading to confirm id and directory; nothing else surfaced | S:70 R:80 A:75 D:70 |
| 11 | Confident | `--resume`/`--fork` act as `--cli <chat cli>` in the resolver (existing replaced-CLI rule: preset model/effort dropped when the role resolves elsewhere, the chat CLI's definition defaults apply) | Plan: "role supplies model and effort only when it resolves to that CLI"; reuses existing `--cli` semantics rather than inventing a third rule | S:70 R:80 A:75 D:65 |
| 12 | Confident | Resume/fork args appended after the substituted start argv and before `-- extra`; gig does not check the chat exists | Plan "appended to the start command"; Constitution III keeps resolve off chat stores | S:80 R:85 A:85 D:80 |
| 13 | Confident | `start_prompt` values: claude/codex `argument`, agy `flag:--prompt-interactive`, opencode `flag:--prompt`, copilot `flag:--interactive`; kimi and gemini unset; JSON key omitted when unset | Verified in each `--help`; hexokit's "only Claude" was incomplete, plan Rule 4 says verify | S:75 R:85 A:80 D:75 |
| 14 | Confident | A file may still write `can.resume`/`can.fork`; a value disagreeing with the derived one invalidates the definition (skipped with warning) | Keeps old user files loading while catching stale contradictions | S:60 R:80 A:70 D:60 |
| 15 | Confident | `chat ls` default `--limit 20`, newest first across CLIs, truncation stated; export-kind CLIs skipped with a warning only when installed or named | Principle №9 bounded output; avoids noise for absent CLIs | S:60 R:90 A:70 D:65 |
| 16 | Confident | `can.fork` added and `can.resume` values corrected in `clis --json` and `who --json`; GA's byte-identical `clis --json` golden updated | Plan: schema stays 1, keys only; fab-kit check shows passthrough only | S:75 R:80 A:85 D:80 |
| 17 | Confident | Claude live detection reads `<root>/sessions/*.json` `{pid, sessionId}`; alive = `kill(pid,0)` ok or EPERM | Map row 4 / hexokit restore.md prose; keys verified on claude 2.1.332 | S:75 R:85 A:80 D:80 |
| 18 | Confident | New package `src/internal/chats/`; export lock via `flock` on `<dir>/.lock` | No daemon (Constitution I) so an in-process mutex is not enough across invocations | S:65 R:85 A:75 D:70 |

18 assumptions (4 certain, 14 confident, 0 tentative, 0 unresolved).
