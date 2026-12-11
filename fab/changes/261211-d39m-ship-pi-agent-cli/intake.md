# Intake: Ship pi as an Agent CLI

**Change**: 261211-d39m-ship-pi-agent-cli
**Created**: 2026-12-11

## Origin

> Ship pi (pi coding agent 1.9.0) as an agent CLI: definition, chat reader, model discovery, events installer

Conversational. In a `/fab-discuss` session the user asked: "Does gig fully support agy and pi? (They were freshly installed on this system, so you can test them better.)" The agent found that gig v0.5.4 does not know pi at all:

```
$ gig who worker -c pi
gig: unknown CLI "pi" (known: agy, claude, codex, copilot, gemini, kimi, opencode)
exit=1
```

The agent probed pi 1.9.0 (Homebrew formula `pi-coding-agent`, npm package `@earendil-works/pi-coding-agent`, binary `/home/linuxbrew/.linuxbrew/bin/pi`, signed in to the `google-vertex` provider) and proved the launch path with a trial user definition. The user then asked for two fab intakes, this one for pi and a separate one re-verifying agy (`261211-onot-reverify-agy-definition`), to be worked in parallel in forked sessions. The two are independent.

## Why

pi is now installed alongside the other agent CLIs on the operator's machines, and fab and hexokit can only pick, start, resume and observe an agent through gig (Constitution IV: callers ask gig). Without a definition, gig cannot do any of the following for pi:

- resolve a role to it;
- list its models;
- find its chats;
- report its lifecycle moments.

A user can write `~/.config/gig/clis/pi.yaml` themselves, but that covers only start and run. Chats, discovery and events need built-in readers or an installer, which only gig's code can provide (Constitution V: data selects a built-in reader where reading a CLI's files needs code).

pi suits gig well. It has the following, as `pi --help` (1.9.0) shows:

- a headless mode (`-p`);
- a separate thinking level (`--thinking off|minimal|low|medium|high|xhigh|max`);
- resume by id (`--session <path|id>`);
- a real fork (`--fork <path|id>`);
- one JSONL file per session with the working directory in its header;
- an extension event API with session, turn and tool events.

## What Changes

### 1. Shipped definition `src/internal/clis/shipped/pi.yaml`

A trial definition, placed in a temporary `HOME` (`~/.config/gig/clis/pi.yaml`; gig never reads `XDG_CONFIG_HOME` for its own config) with `PI_CODING_AGENT_DIR=$HOME/.pi/agent` pointing pi at its real config, worked end to end:

```
$ gig who fast -c pi
start    pi --model google-vertex/gemini-3.8-flash --thinking low
run      pi -p --model google-vertex/gemini-3.8-flash --thinking low
$ echo "Reply with exactly the word PONG." | gig run fast -c pi
PONG      (exit 0)
```

Facts for the shipped file, observed on pi 1.9.0:

| Key | Value | Evidence |
|---|---|---|
| `start` | `[pi, --model, "{model}", --thinking, "{effort}"]` | `pi --help` |
| `run` | `[pi, -p, --model, "{model}", --thinking, "{effort}"]` | trial run above |
| `prompt` | `stdin` | `echo "…PONG." \| pi --no-session -p` printed `PONG`; docs/cli.md: "Piped stdin — Prepend its contents to the first prompt". `argument` also works (trial used it). |
| `start_prompt` | `argument` | `pi "List all .ts files in src/"` (help examples: messages are positional) |
| `can` | `{ run: true, effort: [off, minimal, low, medium, high, xhigh, max], native: false }` | `--thinking` levels |
| `process` | `{ binary: pi }` | During a run `ps` showed `comm=pi args=pi`: pi sets its own process title, even though `bin/pi` is a bash wrapper that execs `node …/dist/bundle/cli.js`. No `host` needed. |
| `skills` | `dirs: ["${PI_CODING_AGENT_DIR:-~/.pi/agent}/skills", "~/.agents/skills"]`, `project: [.pi/skills, .agents/skills]` | docs/skills.md: "Pi also supports the Agent Skills locations `~/.agents/skills/` and `.agents/skills/`", discovered up to the repo root. Confirm `<agent-dir>/skills` and `.pi/skills` in docs/skills.md and docs/settings.md "resources". |
| `skill_prefix` | see open question | pi invokes a skill as `/skill:name` (docs/skills.md) |
| `verified` | `"1.9.0"` | |

Docs live in the installed package at `/home/linuxbrew/.linuxbrew/Cellar/pi-coding-agent/1.9.0/libexec/lib/node_modules/@earendil-works/pi-coding-agent/docs/`. The files used here are `cli.md`, `sessions.md`, `session-format.md`, `skills.md`, `settings.md`, `extensions.md`, `models.md` and `configuration.md`, with worked examples under `../examples/extensions/`.

**Role models.** pi is provider-agnostic. `--model` takes `provider/id` (optionally `:<thinking>`), and the models it lists depend on which providers the person has signed in to. On this machine only `google-vertex` is configured, with 14 models (`pi --list-models`). pi has its own `defaultProvider`/`defaultModel`/`defaultThinkingLevel` settings (`defaultThinkingLevel` defaults to `medium`). So follow the opencode/gemini/kimi pattern: ship **no role models**, set the description to "pi coding agent; uses its default model unless a preset names one", and leave the model to pi's settings or a preset.

This needs the argv to work when `{model}` or `{effort}` is empty. Read the placeholder substitution in `src/internal/clis` and the rules in `docs/memory/resolution/agent-cli-definitions.md`, then check what an empty value produces. opencode avoids the problem by leaving `--model` out of `start`. If an empty placeholder would pass `--model ""`, find the existing mechanism for optional flag pairs, or choose a shape that never emits an empty value, and test it.

### 2. Chats: a built-in `pi` reader in `src/internal/chats`

Layout (docs/session-format.md and observed):

```
${PI_CODING_AGENT_DIR:-~/.pi/agent}/sessions/--<path>--/<timestamp>_<session-id>.jsonl
e.g. ~/.pi/agent/sessions/--tmp--/2026-12-11T06-37-44-182Z_01a263d2-6b76-7639-bb06-5646fe3c3a76.jsonl
```

- `<path>` is the cwd with the leading separator removed and `/`, `\`, `:` replaced by `-`. It is lossy, so do not decode the cwd from it.
- The first line is the header, `{"type":"session","version":3,"id":"<uuid>","timestamp":"…","cwd":"/path/to/project"}` (plus `parentSession` for a fork). Read only this line, bounded, to confirm the id and get the cwd. That is exactly what Constitution X allows ("as much of a chat file as it needs to confirm an id and the directory").
- The ids are UUIDs (here a v7, `01a263d2-6b76-7639-…`). Callers may supply custom ids with `--session-id`.
- `--session-dir`, `PI_CODING_AGENT_SESSION_DIR` and the `sessionDir` setting move the store. Honor `PI_CODING_AGENT_SESSION_DIR`, then `PI_CODING_AGENT_DIR` + `/sessions`, then `~/.pi/agent/sessions`; this follows the readers' "root honors the CLI's own home variable" rule. Reading pi's `settings.json` for `sessionDir` is optional.

Behavior:

- **Locate.** Scan `sessions/*/` for `*_<id>.jsonl`, compare ids case-insensitively, and verify the header's `id`. The pattern to mirror is the codex reader's filename convention (see `docs/memory/resolution/chats.md` "File readers" table).
- **`chat ls`.** Enumerate files newest first by mtime and set `cwd` from the header, so `--cwd` filtering works.
- **Id guard.** UUID, any case; see the open question about custom ids.
- **Definition.**
  ```yaml
  chat:
    id: '(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$'
    locate: { reader: pi }
    resume: ["--session", "{id}"]
    fork: ["--fork", "{id}"]
  ```
- **No `live`.** pi has no per-process session file; leave it unset, so rows report `live: null`.

Register `pi` in the chat-reader name list that `src/internal/clis` validates (memory: "Readers: `agy`, `claude`, `codex`, `gemini`, `kimi`").

### 3. Model discovery: `pi --list-models`

`pi --list-models` prints a whitespace-aligned table with the header `provider model context max-out thinking images` and one row per available model, e.g. `google-vertex  gemini-4-carbon  1.0M  65.5K  yes  yes`. It took **0.22 s**, well inside `DiscoveryTimeout` (3 s). It has no JSON flag, so add a built-in reader `pi` in `src/internal/models/pi.go` (`discover: { reader: pi }`):

- emit rows with id `<provider>/<model>`, the form `--model` takes;
- skip the header;
- set `efforts` to the definition's `can.effort` when the `thinking` column is `yes`, and to `[]` when it is `no`;
- read the default from pi's `settings.json` `defaultProvider`/`defaultModel` if it is cheap and safe to read; otherwise there is no default.

`pi --offline --list-models` also works (same 0.22 s). Prefer `--offline` so discovery never triggers pi's startup network operations.

### 4. Events: a new `pi-extension` installer in `src/internal/events`

pi has no hooks config file. Its only lifecycle surface is the TypeScript/JavaScript extension API (docs/extensions.md). Extensions are auto-discovered from `~/.pi/agent/extensions/*.ts|*.js` (global) and from `.pi/extensions/` (project, after trust). An extension subscribes with `pi.on("<event>", async (event, ctx) => …)`.

This is the same situation as OpenCode, so model the new installer on `opencode-plugin` (`src/internal/events/install_opencode.go`):

- gig owns the whole file `<path>/gig-<tool>.js` (or `.ts`), whose first line is the `// managed-by: gig events --by <tool> — do not edit` mark;
- the file is generated from the definition's moments with the caller's argv embedded as JSON literals per moment;
- for each subscribed event it spawns `argv[0]` with `argv[1:]` via `node:child_process`, writes `{"<chat_field>": "<session id>"}` to stdin, ignores output and swallows every error, so it can never block a tool or inject context;
- `gig events rm` deletes the file.

Candidate moment map from docs/extensions.md (confirm each event's name and payload during apply):

```yaml
events:
  installer: { reader: pi-extension }
  path: "${PI_CODING_AGENT_DIR:-~/.pi/agent}/extensions"
  moments:
    session_start: [{ event: session_start }]       # reason: startup|reload|new|resume|fork
    turn_start:    [{ event: agent_start }]          # or before_agent_start / turn_start: pick the one per user prompt
    tool_start:    [{ event: tool_execution_start }]
    tool_end:      [{ event: tool_execution_end }]   # docs: fires for every finalized call, including errors
    idle:          [{ event: agent_settled }]        # docs: agent_end "is not a final-idle signal; use agent_settled"
    session_end:   [{ event: session_shutdown }]     # reason: quit|reload|new|resume|fork
  payload: { chat_field: session_id }
  note: "pi loads extensions at startup: run /reload or restart running sessions to pick them up."
```

- **No `waiting` moment** unless pi exposes a permission or input-needed event. pi has no permission prompts by default; check `ctx.ui` confirm hooks.
- **Session id.** Get it from `ctx` (e.g. `ctx.sessionManager`'s session id or the session file); find the right accessor in the docs/examples.
- **Validation.** Add `pi-extension` to the installer names validated in `src/internal/clis/events.go` (next to `InstallerOpenCodePlugin`).
- **Mark.** gig writes into another tool's config only through `gig events install`, and every file carries the mark (Constitution XI).
- **Constraints.** Apply the shared safe-write rules from `docs/memory/resolution/lifecycle-events.md` "Writing another tool's config safely".
- **Verification.** Prove the generated extension loads: run `pi --no-session -p "hi"` with a test argv that writes a marker file, and check the moments fire.

### 5. Tests, docs, evidence

Tests first (Constitution IX), through the built binary with fake CLIs and a temporary `HOME` (Constitution VIII):

- `gig clis` lists `pi`;
- `gig who -c pi` resolves with effort and an empty model;
- `gig chat path/ls` with a fixture session tree (header line only, no content);
- `--resume`/`--fork` argv;
- the models reader against a captured `pi --list-models` table under `src/internal/models/testdata/`;
- `gig events install/status/rm` for `pi-extension`, including byte-for-byte content of the generated file and refusal of a file without the mark.

Fixtures that list every shipped CLI (`src/cmd/gig/testdata/models-all.json`, completion tests and roster tests) will need pi added.

PR evidence: new CLI output in `gig clis`, `gig who -c pi`, `gig models pi`, `gig chat ls --cli pi` and `gig events ls`, shown in a `docs/demos/<name>.demo` transcript via `just demo <name> --before`.

## Affected Memory

- `resolution/agent-cli-definitions`: (modify) pi joins the shipped set: role table row, chat row, events row, reader/installer name lists
- `resolution/chats`: (modify) the `pi` file reader (root, env overrides, locate, header-only cwd read, id guard)
- `resolution/model-discovery`: (modify) the `pi` reader (table parse, `--offline`, provider/id rows)
- `resolution/lifecycle-events`: (modify) the sixth installer `pi-extension`: native shape, ownership, generated body, moment map
- `cli/commands`: (modify) only if any command text enumerates the shipped CLIs

## Impact

- New: `src/internal/clis/shipped/pi.yaml`, `src/internal/chats/` pi reader, `src/internal/models/pi.go`, `src/internal/events/install_pi.go`
- Modified: reader/installer name validation in `src/internal/clis/`, the installer registry in `src/internal/events/`, roster/model fixtures in `src/cmd/gig/`
- `docs/site/skill.md` (and the embedded copy via `just sync-skill`): only if it lists the shipped CLIs
- `docs/demos/`: a new demo
- No change to resolution, presets or other CLIs, and no network on the resolve path (Constitution III).

## Open Questions

- `skill_prefix`: pi invokes skills as `/skill:name`. Does `skill_prefix` accept a multi-character prefix like `/skill:`, or is it one character? If one character, what should pi declare?
- Should the chat id guard admit pi's custom `--session-id` ids (any safe token, like kimi's guard) or only UUIDs?
- Should the extension be written as `.js` or `.ts`? Both are auto-discovered; `.js` avoids depending on pi's TS loader.
- Does pi expose any event usable as `waiting`?
- Should the `fast` role ship an effort only (e.g. `low`) with no model, given pi's model set is per-user?

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Ship pi as a data definition plus built-in readers/installer; no per-CLI code path elsewhere | Constitution V; same structure as the seven shipped CLIs | S:90 R:85 A:95 D:90 |
| 2 | Certain | start/run argv with `--model`/`--thinking`, run uses `-p`, `can.effort` = pi's seven thinking levels | Read from `pi --help`; trial definition ran PONG through gig | S:90 R:85 A:90 D:85 |
| 3 | Certain | `prompt: stdin` for run, `start_prompt: argument` | Both verified (stdin piped to `pi -p` printed PONG; positional messages per help) | S:80 R:90 A:80 D:70 |
| 4 | Certain | `process: { binary: pi }` with no host | `ps` during a run showed comm and args `pi` | S:90 R:90 A:90 D:90 |
| 5 | Confident | Ship no role models; description says pi uses its default model unless a preset names one | pi's models depend on the person's providers; mirrors opencode/gemini/kimi | S:65 R:85 A:70 D:60 |
| 6 | Confident | Chat reader reads only the JSONL header line for id and cwd; resume `--session {id}`, fork `--fork {id}`; no live check | session-format.md header shape; Constitution X; pi has no per-process session file | S:80 R:80 A:80 D:75 |
| 7 | Confident | Store root honors PI_CODING_AGENT_SESSION_DIR, then PI_CODING_AGENT_DIR/sessions, then ~/.pi/agent/sessions | sessions.md and configuration.md; matches the readers' home-variable rule | S:75 R:85 A:75 D:70 |
| 8 | Confident | Model discovery via a built-in `pi` reader over `pi --offline --list-models`, ids as `provider/model` | Text table, 0.22 s; `--model` takes provider/id | S:75 R:80 A:80 D:70 |
| 9 | Confident | New `pi-extension` installer modelled on `opencode-plugin` (gig owns `<extensions dir>/gig-<tool>.js`) | pi's only lifecycle surface is the extension API; opencode precedent | S:70 R:65 A:70 D:65 |
| 10 | Confident | Moment map: session_start / agent_start / tool_execution_start / tool_execution_end / agent_settled / session_shutdown; no waiting | Read from extensions.md; exact names and payload accessors need confirming in apply | S:55 R:80 A:50 D:45 |
| 11 | Confident | Skills dirs `<agent-dir>/skills` + `~/.agents/skills`, project `.pi/skills` + `.agents/skills` | `.agents` locations confirmed in skills.md; `.pi` ones inferred from the agent-dir layout | S:55 R:90 A:50 D:55 |
| 12 | Certain | PR evidence via a `docs/demos/*.demo` transcript with `--before` | context.md evidence table: command output changes | S:90 R:95 A:95 D:95 |

12 assumptions (5 certain, 7 confident, 0 tentative, 0 unresolved).
