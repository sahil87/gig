# gig CLI Facts v2 — Install, Auth, MCP, Approval Modes, ACP Streaming & Session Stats

> Plan doc, written 2026-12-19 from a design discussion in `gig`. Built against `gig` `main` at
> `8261171` (fab-kit `2.35.3`, constitution `1.9.1`). Governs deepening `gig`'s support across all
> **7 actively verified shipped CLIs** (`claude`, `codex`, `pi`, `agy`, `copilot`, `opencode`,
> `kimi`) and retiring unverified `gemini`.
>
> Companion follow-on plans in `fab-kit` and `hexokit` will expose these new capabilities after
> **RG** releases. Neither `fab-kit` nor `hexokit` is edited in this plan.

**Your involvement.** Review the pre-approved Constitution XI amendment in **§ Constitution
Amendment (Pre-Approved for G4)** once before kicking off the operator. After that, the entire
queue (**G1 → G6**) is designed to run **unattended** (overnight or across multiple days) without
pausing for human gates. **RG** (tagging and releasing `gig`) remains a user action at the end.

---

## Problem

`gig` already holds launch commands, roles, model discovery, chat locate/export/import/stats,
skills, screen patterns, and lifecycle events for its shipped CLIs. Across the broader toolkit
(`fab`, `hexokit`, `shll`) and comparable multi-agent tools (`cmux`, `vibe-kanban`,
`agent-of-empires`, `agent-deck`, ACP Registry), eight concrete gaps remain where callers still
have to hardcode per-CLI knowledge or build fragile workarounds:

1. **Unverified roster drag.** `gemini` is shipped unverified (not installed, missing discovery,
   effort, resume, fork, export, import, start_prompt, and preset) while the other 7 CLIs are
   installed and live-verifiable.
2. **Missing static CLI facts.** UIs and setup tools still lack each CLI's display metadata
   (`display_name`, `homepage`, `icon`), canonical config home (`home`), instruction/rules files
   (`CLAUDE.md` vs `AGENTS.md`), custom slash-command directories, and non-secret auth readiness
   / login command.
3. **Hardcoded bypass flags.** Every shipped CLI bakes its full-bypass flag (`--yolo`,
   `--permission-mode bypassPermissions`, `--dangerously-bypass-approvals-and-sandbox`, `--auto`)
   directly into `start`. Callers cannot ask for `ask` (interactive approvals) or `plan` mode on a
   launch without shadowing the definition.
4. **Incomplete lifecycle hooks & Codex friction.** `events` lacks `compact` and
   `subagent_start`/`subagent_end` moments and a per-CLI hook-disable env var, and Codex hook
   installation still requires the user to manually enable hooks instead of toggling
   `features.codex_hooks = true` in `config.toml`.
5. **No install or upgrade path.** `gig doctor` reports missing or drifted CLIs but cannot tell a
   user or caller how to install/upgrade a CLI (or its ACP adapter), nor execute that native
   package-manager command.
6. **Fragmented MCP configuration.** Every CLI puts MCP servers in a different file, format
   (JSON/TOML), and key (`mcpServers`, `mcp_servers`, `mcp`). There is no single read or
   ownership-marked install/remove across CLIs.
7. **Opaque headless runs & missing model discovery.** `gig run` returns raw text only — callers
   (`fab` workers, `hexokit`) get no structured streaming events (text, tools, usage, done) and
   `copilot` / `opencode` have no model discovery. `gig` owns agent spawning: whether `gig` drives
   a CLI through ACP or a direct command under the hood, the caller shouldn't have to care.
8. **Latest-turn-only stats.** `gig chat stats` reports only the latest turn's context window, not
   cumulative session tokens, turns, duration, estimated cost, or local non-secret quota.

---

## Goal

```
gig auth status [--json]                             which CLIs are signed in / ready, and how to log in
gig start worker --approval ask                      one-launch approval mode (bypass | ask | plan)
gig clis install codex [--acp] [--dry-run]           install/upgrade a CLI or its ACP adapter via its package manager
gig mcp ls / status / install --by <tool> / rm       inspect and safely manage tool-owned MCP servers across all 7 CLIs
gig run worker --stream                              structured NDJSON event stream (backed by ACP or CLI JSON stream)
gig models copilot --refresh                         ACP-backed model discovery for CLIs without local model caches
gig chat stats claude:<id> --json                    latest-turn window + cumulative session tokens, turns, duration & cost
```

And every step keeps the living capability matrix in **`docs/specs/cli-support.md`** (and
`docs/site/clis.md`) up to date.

---

## Decisions (do not reopen at intake)

| Decision | Choice |
|---|---|
| **Active roster** | Retire shipped `gemini` in **G1**; focus on the **7 verified CLIs** (`claude`, `codex`, `pi`, `agy`, `copilot`, `opencode`, `kimi`). User `~/.config/gig/clis/gemini.yaml` remains valid under Constitution V. Horizontal expansion (e.g. `cursor`, `amp`) is deferred. |
| **Living spec matrix** | `docs/specs/cli-support.md` is the canonical "What it means for a CLI to be supported by gig" matrix. Every step (G1–G6) MUST update its relevant columns plus `docs/site/clis.md`. |
| **No `net/http` or `crypto/tls`** | The existing binary-link test stays enforced. `gig` MUST NOT link `net/http` or `crypto/tls` for installs, ACP, model discovery, or quota. |
| **Install execution (G3)** | Declarative `install:` / `upgrade:` argv per package manager in each CLI YAML, executed by `gig clis install|upgrade <cli>`. Supports `--acp` for ACP adapters (`claude-agent-acp`, `codex-acp`, `pi-acp`). |
| **MCP writes (G4)** | Build both **Level A** (facts + `gig mcp ls|status`) and **Level B** (`gig mcp install --by <tool>` / `gig mcp rm` with content-based ownership marks). Backed by the pre-approved Constitution XI amendment below. |
| **Codex `config.toml` (G2)** | `gig events install` automatically enables `features.codex_hooks = true` in Codex's `config.toml` (recording ownership in `events.d`) and reverts it on `gig events rm` when no other tool needs Codex hooks. |
| **Approval modes (G2)** | Simple one-launch flag `--approval <bypass|ask|plan>` on `who`, `start`, and `run`. Default is `bypass` (100% backward-compatible). Presets remain strictly `{cli, model, effort}` (Constitution VI). |
| **ACP boundary (G5)** | **Option 3**: `gig` owns agent spawning. `gig` adds `acp:` facts + `can.acp` + `command.acp`, an internal stateless stdio JSON-RPC client (`src/internal/acp/`), `discover: { reader: acp }` for `copilot`/`opencode`, and **`gig run [role] --stream`** emitting a gig-owned schema-1 NDJSON event stream. No daemon, no `gig acp` passthrough proxy in this plan. |
| **Stats & quota (G6)** | Extend `gig chat stats` additively with cumulative session totals (tokens, turns, duration, optional offline family cost estimate). Local non-secret `quota:` reader only where a CLI exposes a local non-secret command or file; never read OAuth tokens or call provider APIs (Principle VII). |
| **JSON compatibility** | Schema stays `1`. All changes to existing `--json` envelopes (`who`, `clis`, `chat stats`, `doctor`, `events`) are strictly additive so `fab-kit` and `hexokit` do not break before their companion updates. |
| **Unattended execution** | All 6 steps (**G1–G6**) run unattended in serial order `G1 → G2 → G3 → G4 → G5 → G6` to avoid YAML/doc merge conflicts. Constitution XI amendment text is pre-approved below. |

---

## Constitution Amendment (Pre-Approved for G4)

**G4** amends `fab/project/constitution.md` **Principle XI** (minor bump `1.9.1 → 1.10.0`) with the
following exact intent (keep existing wording intact and add the `gig mcp` exception alongside
`gig events` and `gig chat import`):

- Principle XI heading and core rule remain: `gig` writes into an agent CLI's own configuration
  only through ownership-marked installers (`gig events install` and `gig mcp install`).
- `gig mcp install` / `gig mcp rm` follows the exact same ownership rules as `gig events`: every
  entry written carries the installing tool's mark inside the entry's own content (never comments
  or position), leaves user and other-tool entries untouched, refuses to clobber unmarked
  user-owned entries of the same name, and removes only that tool's entries on `rm`.
- Principle V is updated (patch/same bump) to mention the new definition facts (`meta`, `home`,
  `auth`, `instructions`, `commands`, `approval`, `install`, `mcp`, `acp`, `quota`).
- No other principle changes. Principle I (no daemon), Principle VII (no secrets), and the
  no-`net/http` binary rule remain strictly untouched.

---

## Reference: the contracts

The specification tests are written from. Each step's intake verifies exact flags/paths against
the installed CLIs on the machine and updates `verified:` accordingly.

### G1 — Retire `gemini` + Pure Definition Facts

1. **Retire `gemini`**:
   - Delete `src/internal/clis/shipped/gemini.yaml`.
   - Keep `parseGoogleStats` in `src/internal/chats/stats_gemini.go` (rename or keep internal — `agy`
     uses it!). Keep `ChatReaderGemini` only if needed for backwards compatibility or remove from
     shipped roster tests while ensuring a user-supplied `~/.config/gig/clis/gemini.yaml` still
     loads cleanly.
   - Update shipped CLI count assertions (`8 → 7`), `docs/site/clis.md`, `docs/specs/cli-support.md`,
     `docs/site/skill.md`, `README.md`, and `fab/project/context.md`.

2. **New optional keys on `Definition`** (all strict-decoded, replace-whole through `extends`,
   shown in `gig clis show` and `gig clis --json --full`, omitted from compact `gig clis --json`):

```yaml
meta:
  display_name: "Claude Code"
  homepage: "https://docs.anthropic.com/en/docs/claude-code"
  icon: "claude"                      # short identifier matching ^[a-z0-9][a-z0-9-]{0,31}$

home:
  env: CLAUDE_CONFIG_DIR              # optional env var override (must be [A-Za-z_][A-Za-z0-9_]*)
  default: "~/.claude"                # ~ or ~/... or /... ; expanded at call time (same rule as skills.dirs)

instructions:
  user: ["${CLAUDE_CONFIG_DIR:-~/.claude}/CLAUDE.md"]
  project: ["CLAUDE.md", "CLAUDE.local.md"]

commands:
  dirs: ["${CLAUDE_CONFIG_DIR:-~/.claude}/commands"]
  project: [".claude/commands"]

auth:
  check:                              # one of: files (any exists & non-empty), env (any non-empty), or argv (exits 0)
    files: ["${CLAUDE_CONFIG_DIR:-~/.claude}/.credentials.json"]
    env: ["ANTHROPIC_API_KEY"]
    argv: ["claude", "auth", "status"]   # optional; 3 s timeout; stdout/stderr NEVER printed to user or JSON (Principle VII)
  login: ["claude", "auth", "login"]     # argv to sign in; no {…} placeholders
```

- **Auth safety rule (Principle VII)**: `auth.check` MUST NEVER read, print, log, or return file
  contents, env values, or command output. File checks use `os.Stat` (`size > 0` regular file);
  env checks test `os.Getenv(name) != ""`; argv checks inspect exit status only (`0` = ready,
  non-zero = unauthenticated) with output discarded to `io.Discard` and a 3 s timeout.
- **Command `gig auth status [cli] [--json]`**:
  - Returns per-CLI `{cli, installed, status, method, login}` where `status` is `ready`,
    `unauthenticated`, `not_installed`, or `unknown` (when `auth.check` is unset).
  - Never runs on the resolve path (`who`, `start`, `run`) — Constitution III.
  - `gig doctor` adds a non-fatal `auth:<cli>` check for installed CLIs used by the active roster
    (warns when `unauthenticated` and prints the `login` command).

---

### G2 — Approval Modes & Richer Lifecycle Events

1. **Approval modes (`approval:`)**:
   - New optional definition key:
     ```yaml
     approval:
       default: bypass                 # always "bypass" for shipped CLIs (backward-compatible)
       modes:
         bypass: ["--permission-mode", "bypassPermissions"]
         ask: []
         plan: ["--permission-mode", "plan"]
     ```
   - Place `{approval}` in `start` (and `run` where applicable) — a new known placeholder alongside
     `{model}`, `{effort}`, `{dir}`, `{role}`.
   - Empty list drops cleanly (no empty args emitted). Multiple args splice in place.
   - Closed mode vocabulary: `bypass`, `ask`, `plan`. Any unknown key under `approval.modes` is a
     validation error.
   - Flag `--approval <bypass|ask|plan>` added to `gig who`, `gig start`, and `gig run`.
     - Omitting `--approval` resolves to `approval.default` (or `bypass`), producing **byte-identical**
       argv to today for every shipped CLI!
     - Asking for a mode a CLI does not declare in `approval.modes` (e.g. `--approval plan` on a
       CLI with no plan flag) exits `1` naming the CLI and its supported modes.
     - `can.approval` (`[]string`) lists supported modes on `Can`; `gig who --json` adds
       `approval` (resolved mode) additively.

2. **Extended `events` moments, `disable_env`, and Codex `config.toml`**:
   - Extend the closed moment vocabulary (`clis.Moments`) with three additive moments:
     - `compact` (e.g. Claude/Codex `PreCompact`, `PostCompact`; verify per CLI at intake)
     - `subagent_start` (e.g. `SubagentStart`)
     - `subagent_end` (e.g. `SubagentStop`)
   - Existing `gig events install --by <tool>` continues to install all moments a CLI declares.
     Verify each of the 7 installed CLIs at intake and map only genuinely supported moments.
   - Optional `events.disable_env`: name of an environment variable (e.g. `GIG_HOOKS_DISABLED` or
     CLI-specific) checked by installed wrappers or surfaced in `events` metadata so callers can
     suppress hooks during automated probes.
   - **Codex `config.toml` auto-enable**:
     - When `gig events install` writes Codex's `hooks.json`, also ensure `features.codex_hooks = true`
       is set in `${CODEX_HOME:-~/.codex}/config.toml` (atomic write, preserving all existing TOML
       keys/sections), and record `codex_config_enabled: true` in gig's `events.d/<tool>.yaml` only
       if `gig` flipped it from absent/false.
     - When `gig events rm` removes the last tool with Codex hooks and gig was the one that enabled
       the flag, revert `features.codex_hooks` cleanly; if the user already had it `true` before
       install, leave it untouched.
     - Update Codex's `events.note` accordingly.

---

### G3 — Declarative Install & Upgrade (`gig clis install|upgrade`)

1. **New optional `install:` key on `Definition`**:
   ```yaml
   install:
     methods:
       - manager: brew                # one of: brew, npm, uv, bun, pip, cargo, script, binary
         check: ["brew", "--version"] # optional availability probe; defaults to [manager] on PATH
         install: ["brew", "install", "--cask", "claude-code"]
         upgrade: ["brew", "upgrade", "--cask", "claude-code"]
       - manager: npm
         install: ["npm", "install", "-g", "@anthropic-ai/claude-code"]
         upgrade: ["npm", "install", "-g", "@anthropic-ai/claude-code@latest"]
     acp_adapter:                     # optional; for CLIs whose ACP server is a separate package
       binary: claude-agent-acp
       methods:
         - manager: npm
           install: ["npm", "install", "-g", "@agentclientprotocol/claude-agent-acp"]
           upgrade: ["npm", "install", "-g", "@agentclientprotocol/claude-agent-acp@latest"]
   ```
   - Strict decode; no `{…}` placeholders in `install`/`upgrade`/`check` argv.
   - Replaced whole through `extends`.
   - Verify real install/upgrade commands for all 7 CLIs (and the 3 ACP adapters: `claude-agent-acp`,
     `codex-acp`, `pi-acp`) at intake.

2. **Commands**:
   - `gig clis install <cli> [--method <mgr>] [--acp] [--dry-run] [--json]`
   - `gig clis upgrade <cli> [--method <mgr>] [--acp] [--dry-run] [--json]`
   - Method selection: if `--method` is given, use that method (exit 1 if unavailable on `PATH`);
     otherwise pick the first declared method whose manager binary is found on `PATH` (exit 1
     listing available methods if none are on `PATH`).
   - `--dry-run`: resolves and prints the exact argv without executing it (JSON returns
     `{cli, target, action, manager, argv, dry_run: true}`).
   - Execution: runs the declared argv directly with no shell (or explicit `sh` only if a `script`
     method explicitly declares it), streaming subprocess stderr/stdout cleanly in human mode and
     capturing exit status in `--json` mode. **Zero `net/http` or `crypto/tls` in `gig`.**
   - `gig doctor`: for a missing or outdated CLI, prints the actionable `gig clis install <cli>` or
     `gig clis upgrade <cli>` suggestion.

---

### G4 — MCP Facts & Managed Install (`gig mcp`)

1. **Constitution XI amendment** (first commit / Part 1 of G4, per pre-approved wording above).
2. **New optional `mcp:` key on `Definition`**:
   ```yaml
   mcp:
     installer: { reader: json-map }  # built-in: json-map | toml-table | opencode-json
     path: "~/.claude.json"           # call-time path grammar (~, ~/…, /…, ${ENV:-default}…)
     project: ".mcp.json"             # optional relative project-level path
     key: "mcpServers"                # dot-separated key path (e.g. "mcpServers", "mcp_servers", "mcp")
   ```
   Verify actual MCP config path, format, and schema for all 7 CLIs against the installed binaries
   at intake (for any CLI that does not support MCP natively, omit `mcp:` and mark `—` in the
   support matrix).

3. **Ownership marking (Principle XI)**:
   - Every server entry written by `gig mcp install --by <tool> <name>` embeds a deterministic
     content mark inside its own object/table (or tool-scoped metadata field / wrapper env/header
     that the CLI tolerates without error — verify per CLI at intake!).
   - Also keep a record under `~/.config/gig/mcp.d/<tool>.yaml` (mirroring `events.d/<tool>.yaml`)
     for `status` / drift detection, while **recognition during `rm` and overwrite checks MUST use
     the content mark inside the CLI's config file** (Principle XI).
   - Never overwrite an unmarked user-owned server of the same name (exit 1 explaining the conflict
     and leaving the file untouched).

4. **Commands**:
   - `gig mcp ls [cli] [--json]` — per CLI, its MCP config path, format, whether the file exists,
     and the configured server names (with `owner` = `<tool>` or `"user"`). Never prints secret env
     values or auth headers (Constitution VII: report env key names only!).
   - `gig mcp status [--json]` — checks installed CLIs for current, stale, or dangling tool-owned
     MCP entries; exit 1 on drift/dangling. Wired into `gig doctor` as `mcp:<cli>` rows.
   - `gig mcp install --by <tool> <name> [--cli C]… [--dry-run] [--env KEY=$REF]… (-- <argv…> | --url <url>)`
     — idempotently installs a stdio or HTTP/SSE MCP server across all installed CLIs that declare
     `mcp:` (or the `--cli` named ones). Env values MUST follow `clis.IsEnvRef` (`$NAME`) or
     boolean toggles — no raw secret literals (Constitution VII).
   - `gig mcp rm --by <tool> [<name>] [--cli C]… [--dry-run]` — removes only `<tool>`'s marked
     entry (or all of `<tool>`'s entries when `<name>` is omitted), preserving user and other-tool
     servers byte-cleanly.

---

### G5 — ACP Facts, ACP Model Discovery & `gig run --stream`

`gig` owns agent spawning: callers invoke `gig run [role] --stream` and get a uniform, versioned
NDJSON event stream without caring whether `gig` talked ACP or ran a CLI command underneath.

1. **New optional `acp:` key on `Definition`**:
   ```yaml
   acp:
     argv: ["opencode", "acp"]        # or ["claude-agent-acp"] for adapter-backed CLIs
     adapter: false                   # true when argv[0] is a separate adapter binary
     env: {}                          # optional extra $REF / toggle env entries
   ```
   - `can.acp` is derived (`true` iff flattened `acp.argv` is non-empty), matching `can.resume` /
     `can.fork` / `can.export` / `can.import`.
   - `gig who [role] --json` additively includes `command.acp` when `can.acp` is true.
   - Verify ACP invocation across all 7 installed CLIs at intake (`agy acp`, `opencode acp`,
     `kimi acp`, `copilot --acp`; and adapter specs for `claude`, `codex`, `pi`).

2. **Internal stateless ACP stdio client (`src/internal/acp/`)**:
   - Minimal JSON-RPC 2.0 over stdin/stdout of a single child process (process-group isolated via
     `internal/proc`, context-bounded timeouts, clean teardown on cancel/EOF).
   - Supports: `initialize`, `session/new` (passing `cwd`, `model`/`effort` config options where
     supported, and approval mode), `session/prompt`, `session/cancel`, and reading streaming
     `session/update` notifications + auto-handling `session/request_permission` according to the
     resolved `--approval` mode (`bypass` → auto-allow; `ask`/`plan` → deny/refuse in headless
     mode with a clear structured event).
   - **Zero daemon, zero cross-invocation state, zero `net/http`.**

3. **ACP-backed model discovery (`discover: { reader: acp }`)**:
   - Add `acp` to the built-in `discover.reader` list alongside `agy`, `claude`, `codex`, `kimi`,
     `pi`.
   - Spawns `acp.argv` with a bounded timeout, sends `initialize` + `session/new`, extracts the
     advertised models (and context windows / efforts where reported), terminates the child cleanly,
     and caches the result in `gig`'s existing 24 h model cache.
   - Wire `discover: { reader: acp }` on `copilot` and `opencode` (where local model discovery was
     previously absent; verify at intake that both return real models cleanly within timeout).
   - Still NEVER runs on the resolve path (`who`, `start`, `run`) — Constitution III.

4. **Structured streaming run (`gig run [role] --stream`)**:
   - Adds `--stream` boolean flag to `gig run`. Without `--stream`, `gig run` is 100% unchanged.
   - With `--stream`, stdout emits one JSON object per line (**schema 1 NDJSON**, flushed per
     event):
     - `{"schema":1,"type":"start","cli":"…","role":"…","model":"…","effort":"…","transport":"acp|cli","session_id":"…"}`
     - `{"schema":1,"type":"thought","text":"…"}`
     - `{"schema":1,"type":"text","text":"…"}`
     - `{"schema":1,"type":"tool_start","id":"…","name":"…","title":"…"}`
     - `{"schema":1,"type":"tool_end","id":"…","name":"…","status":"ok|error"}`
     - `{"schema":1,"type":"usage","input_tokens":…,"output_tokens":…,"capacity_tokens":…}`
     - `{"schema":1,"type":"done","exit_code":0,"stop_reason":"end_turn"}`
     - `{"schema":1,"type":"error","message":"…"}`
   - **Backend selection (transparent to caller)**:
     - If `acp.argv` is configured and its executable is found on `PATH`, `gig` drives the turn via
       `internal/acp` (`transport: "acp"`).
     - Otherwise, `gig` falls back to running the CLI's headless `run` command and streaming stdout
       chunks as `text` events + final `done` (`transport: "cli"`), so `gig run --stream` ALWAYS
       works even if an ACP adapter binary isn't installed yet!
   - Records launch telemetry identically to `gig run` (Constitution § Usage Telemetry).

---

### G6 — Cumulative Chat Stats & Local Quota

1. **Cumulative session fields on `gig chat stats <cli>:<id>`**:
   - Keep every existing field of `chats.Stats` (`chat`, `cli`, `id`, `model`, `effort`,
     `used_tokens`, `capacity_tokens`, `capacity_source`, `output_tokens`, `tps`, `observed_at`)
     unchanged for full backward compatibility.
   - Add an optional `session` sub-object (additive in JSON, summary line in human output):
     ```json
     "session": {
       "turns": 14,
       "input_tokens": 182400,
       "output_tokens": 19320,
       "cache_read_tokens": 140000,
       "cache_write_tokens": 12000,
       "duration_ms": 842000,
       "estimated_cost_usd": 0.64,
       "cost_source": "transcript|family_table"
     }
     ```
   - Bounded full-file / streaming scan (never loading unbounded gigabytes into RAM; never printing,
     copying, or caching conversation text — Constitution X).
   - Implement across all 7 CLI stats parsers (`claude`, `codex`, `pi`, `agy`, `copilot`,
     `opencode`, `kimi`). Where a CLI's transcript carries its own cost field, report it with
     `cost_source: "transcript"`; otherwise estimate from a small offline model-family pricing table
     (nullable when unknown).

2. **Optional local non-secret `quota:` fact & `gig quota [cli]`**:
   - New optional definition key `quota: { reader: <name> }` or `quota: { argv: [...] }` (same
     pattern as `discover:`).
   - Strictly **local and non-secret**: only wired for CLIs that expose a local status file or CLI
     command without reading OAuth tokens or making direct HTTP requests from `gig` (verify each of
     the 7 installed CLIs at intake; leave unset for any CLI that has no local non-secret source
     and mark `—` in the support matrix).
   - `gig quota [cli] [--json]` returns per-CLI `{cli, available, windows: [...], reset_at?, note?}`.
   - Never runs on the resolve path (`who`, `start`, `run`) — Constitution III.

---

## Rules for the operator executing this plan

1. **Plan path.** `/home/ubuntu/code/shllai/gig/fab/plans/sahil/26-12-19-gig-cli-facts-v2.md`
   (`fab/plans/sahil/26-12-19-gig-cli-facts-v2.md` in the `gig` repo).
2. **Serial execution, unattended.** Run **G1 → G2 → G3 → G4 → G5 → G6** one fab change per step,
   each in a fresh worktree on `main` after the previous step merges. No human pause gates between
   G1 and G6; the Constitution XI amendment in G4 is pre-approved by this plan.
3. **Tests first (Constitution IX).** Every part of every step writes and commits failing tests
   (`test:`) before the implementation commit that makes them pass. All command tests run the built
   binary under a temporary `HOME` and fake agent CLIs on a temporary `PATH` — never touching real
   `~/.config/gig/`, `~/.local/state/gig/`, or real user agent configs.
4. **No `net/http` or `crypto/tls`.** The existing binary link-check test MUST continue to pass
   after every single step.
5. **Verify against the real installed CLIs.** All 7 target CLIs (`claude`, `codex`, `pi`, `agy`,
   `copilot`, `opencode`, `kimi`) are installed on this machine. Each step's intake verifies its
   new facts against the real installed CLIs (read-only `--help`, `--version`, dry probes) and
   refreshes `verified:` where facts were re-checked.
6. **Living support matrix.** Every step **MUST** update:
   - `docs/specs/cli-support.md` (replace `planned` with `✓` / `—` and exact notes for its columns)
   - `docs/site/clis.md`
   - `docs/site/skill.md` + run `just sync-skill` (enforced by test)
   - `docs/memory/` via `/fab-continue` hydrate
7. **PR evidence.** Every step with observable CLI output changes MUST generate Before/After
   transcripts via `just demo <name> --before` from a committed `docs/demos/<name>.demo` per
   `fab/project/constitution.md` § PR Evidence and `shll standards pr-evidence`.
8. **Synthetic fixtures only.** Never copy real transcripts, real credentials, or real user config
   files into testdata.
9. **Scope boundary.** Do not edit `fab-kit`, `hexokit`, or `shll-cli` in this plan.

---

## Steps and dependencies

Six fab changes executed serially, followed by one release step.

| ID | Step | Depends on | Size | Gate |
|---|---|---|---|---|
| **G1** | Retire `gemini` + static CLI facts (`meta`, `home`, `instructions`, `commands`, `auth`) + `gig auth status` + doctor auth rows | — | L | — |
| **G2** | Approval modes (`approval:` + `--approval`) + extended `events` moments (`compact`, `subagent_start`, `subagent_end`, `disable_env`) + Codex `config.toml` auto-enable | G1 | L | — |
| **G3** | Declarative `install:` / `upgrade:` facts (CLIs & ACP adapters) + `gig clis install\|upgrade` + doctor install hints | G2 | L | — |
| **G4** | Pre-approved Constitution XI amendment + `mcp:` facts + `gig mcp ls\|status\|install\|rm` + doctor MCP rows | G3 | XL | pre-approved |
| **G5** | `acp:` facts + stateless `internal/acp` client + `discover: { reader: acp }` (`copilot`, `opencode`) + `gig run --stream` NDJSON | G4 | XL | — |
| **G6** | Cumulative session totals & offline cost on `gig chat stats` (all 7 CLIs) + optional local non-secret `quota:` / `gig quota` | G5 | M | — |
| **RG** | Release `gig` (`just release minor`) and update installed binary | G6 merged | S | **user action** |

```
G1 ──▶ G2 ──▶ G3 ──▶ G4 ──▶ G5 ──▶ G6 ──▶ RG
```

*(Logical dependencies are `G1 → {G2, G3, G4, G6}` and `{G2, G3} → G5`, serialized strictly
`G1 → G6` so every step lands cleanly without YAML/doc merge conflicts overnight.)*

---

## Briefs

### G1 — Retire `gemini` + Static CLI Facts (`meta`, `home`, `instructions`, `commands`, `auth`)

Four parts, in order:

- **Part 1 — Retire shipped `gemini`.** Remove `src/internal/clis/shipped/gemini.yaml`, keep
  `parseGoogleStats` intact for `agy`, update tests expecting 8 shipped CLIs to expect 7, and
  confirm a user `~/.config/gig/clis/gemini.yaml` still loads and resolves normally. Update
  `docs/site/clis.md`, `docs/specs/cli-support.md`, `README.md`, and `fab/project/context.md`.
- **Part 2 — `meta`, `home`, `instructions`, `commands` schema & validation.** Add the four keys
  to `clis.Definition` with strict YAML decode, path-grammar validation (reusing `skills` rules),
  replace-whole `extends` semantics, and JSON surfacing on `gig clis show` and `gig clis --json --full`.
  Populate verified values on all 7 shipped YAMLs.
- **Part 3 — `auth` facts & `gig auth status`.** Add `auth: { check, login }` to `Definition`,
  implement the non-secret checker (`os.Stat` size > 0, `os.Getenv != ""`, exit-code-only argv with
  3 s timeout and `io.Discard`), add `gig auth status [cli] [--json]`, and populate verified values
  for all 7 CLIs.
- **Part 4 — `gig doctor` + docs + demo.** Add non-fatal `auth:<cli>` rows to `gig doctor` for
  installed roster CLIs, update `docs/specs/cli-support.md` (G1 columns), `docs/site/clis.md`,
  `docs/site/skill.md` (`just sync-skill`), and add a `docs/demos/` transcript.

Behavior to test: 7 shipped CLIs load and `gemini` is absent from shipped set while user
`gemini.yaml` still works; invalid `meta.icon` / `home.default` / `instructions` / `auth` fails
open with warning; `gig auth status --json` reports `ready` / `unauthenticated` / `not_installed` /
`unknown` and NEVER leaks file contents, env values, or command output; `gig who` never runs
`auth.check`.

---

### G2 — Approval Modes & Richer Lifecycle Events

Three parts, in order:

- **Part 1 — `approval:` key & `{approval}` placeholder.** Add `approval: { default, modes }` to
  `Definition` and `{approval}` placeholder support in `substitute.go` (splicing 0..N args).
  Migrate all 7 shipped YAMLs so default `bypass` yields byte-identical `start` / `run` argv to
  today; wire `--approval <bypass|ask|plan>` on `who`, `start`, and `run`; add `can.approval` and
  `result.approval` on `who --json`.
- **Part 2 — Extended `events` moments & `disable_env`.** Add `compact`, `subagent_start`,
  `subagent_end` to `clis.Moments` and optional `events.disable_env`. Verify native event names on
  each of the 7 installed CLIs and populate where supported.
- **Part 3 — Codex `config.toml` auto-enable + docs + demo.** Teach the Codex events install path
  to set `features.codex_hooks = true` in `${CODEX_HOME:-~/.codex}/config.toml` atomically, record
  whether gig enabled it, and revert cleanly on `rm` when no tool remains. Update
  `docs/specs/cli-support.md` (G2 columns), `docs/site/clis.md`, `docs/site/skill.md`, and add demo.

Behavior to test: default `who`/`start`/`run` argv is unchanged for all 7 CLIs; `--approval ask`
drops bypass flags; `--approval plan` uses plan flags or exits 1 naming supported modes when unset;
new event moments install/status/rm cleanly alongside user hooks; Codex `config.toml` flip preserves
existing TOML sections, does not revert a pre-existing user `true`, and reverts when gig set it.

---

### G3 — Declarative Install & Upgrade (`gig clis install|upgrade`)

Three parts, in order:

- **Part 1 — `install:` schema & shipped data.** Add `install: { methods, acp_adapter? }` to
  `Definition` with strict validation (known managers, non-empty argv, no `{…}` placeholders),
  replace-whole `extends`, and JSON surfacing on `gig clis show` / `--full`. Populate verified
  install/upgrade methods for all 7 CLIs and the 3 ACP adapters (`claude-agent-acp`, `codex-acp`,
  `pi-acp`).
- **Part 2 — `gig clis install` & `gig clis upgrade`.** Implement method resolution (`--method` or
  first available manager on `PATH`), `--acp` target selection, `--dry-run`, and direct argv
  execution with structured `--json` output and human output. Verify no `net/http` link.
- **Part 3 — `gig doctor` hints + docs + demo.** Surface `gig clis install <cli>` / `upgrade <cli>`
  hints in `gig doctor`, update `docs/specs/cli-support.md` (G3 columns), `docs/site/clis.md`,
  `docs/site/skill.md`, and add a demo using fake package-manager binaries on `PATH`.

Behavior to test: auto-picks first manager on `PATH`; `--method` selects explicitly or exits 1 when
missing; `--acp` targets adapter or exits 1 when CLI has native ACP; `--dry-run` executes nothing;
real execution runs fake `brew`/`npm` binary and returns its exit code; binary-link test passes.

---

### G4 — MCP Facts & Managed Install (`gig mcp`)

Four parts, in order:

- **Part 1 — Constitution XI amendment.** Amend `fab/project/constitution.md` (`1.9.1 → 1.10.0`)
  per § Constitution Amendment above (adding `gig mcp` with content-based ownership marks to
  Principle XI and naming the new definition keys in Principle V).
- **Part 2 — `mcp:` schema & read-only `gig mcp ls|status`.** Add `mcp:` to `Definition` and
  populate verified paths/formats/keys for all 7 CLIs. Implement `src/internal/mcp/` readers and
  `gig mcp ls [cli]` / `gig mcp status` (redacting all env values and headers — key names only).
- **Part 3 — `gig mcp install` & `gig mcp rm`.** Implement atomic writers (`json-map`, `toml-table`,
  `opencode-json`) with content-based ownership marks, `mcp.d/<tool>.yaml` records, `--by <tool>`,
  `--cli`, `--dry-run`, `--env KEY=$REF`, stdio `-- <argv…>`, and `--url <url>`. Enforce refusal on
  unmarked user-owned collisions and refusal on non-`$REF` env literals (Constitution VII).
- **Part 4 — `gig doctor` MCP rows + docs + demo.** Add `mcp:<cli>` rows to `gig doctor`, update
  `docs/specs/cli-support.md` (G4 columns), `docs/site/clis.md`, `docs/site/skill.md`, and add demo.

Behavior to test: install into empty config, config with user servers, and config with another
tool's servers; unmarked user server of same name is refused without touching the file; literal
secret in `--env` is refused without echoing the value; `rm` removes only that tool's entries and
restores clean formatting; `--dry-run` writes nothing; `status` detects stale/dangling entries.

---

### G5 — ACP Facts, ACP Model Discovery & `gig run --stream`

Four parts, in order:

- **Part 1 — `acp:` schema & `who --json`.** Add `acp: { argv, adapter?, env? }` to `Definition`,
  derive `can.acp` (refuse conflicting written `can.acp`), expose `command.acp` in `gig who --json`,
  and populate verified values on all 7 CLIs.
- **Part 2 — Stateless `src/internal/acp/` stdio client.** Implement minimal JSON-RPC 2.0 stdio
  client (`initialize`, `session/new`, `session/prompt`, `session/cancel`, `session/update`
  streaming, `session/request_permission` handling per `--approval` mode) with process-group
  cleanup and bounded timeouts. Test thoroughly against a fake ACP server binary in Go tests.
- **Part 3 — `discover: { reader: acp }`.** Add `acp` to `internal/models` discovery readers,
  bounded timeout + 24 h cache integration, and wire on `copilot` and `opencode` (verified live at
  intake). Ensure resolve path (`who`, `start`, `run`) never runs discovery.
- **Part 4 — `gig run --stream` + docs + demo.** Add `--stream` to `gig run` emitting schema-1
  NDJSON events (`start`, `thought`, `text`, `tool_start`, `tool_end`, `usage`, `done`, `error`),
  using `internal/acp` when `acp.argv` is available on `PATH` and falling back cleanly to `run`
  (`transport: "cli"`) when absent. Update `docs/specs/cli-support.md` (G5 columns),
  `docs/site/clis.md`, `docs/site/skill.md`, and add demo with fake ACP & CLI binaries.

Behavior to test: `can.acp` derivation and conflict refusal; fake ACP server streams thought, text,
tool_start/tool_end, usage, and done events in order; `bypass` auto-approves permission requests
while `ask` declines cleanly in headless mode; missing ACP binary falls back seamlessly to
`transport: "cli"`; `gig models copilot --refresh` caches models from fake ACP server; `gig run`
without `--stream` is byte-identical; binary-link test passes (no `net/http`).

---

### G6 — Cumulative Chat Stats & Local Quota

Three parts, in order:

- **Part 1 — Cumulative session stats across all 7 CLIs.** Extend `chats.Stats` with additive
  `session` totals (`turns`, `input_tokens`, `output_tokens`, `cache_read_tokens`,
  `cache_write_tokens`, `duration_ms`, `estimated_cost_usd`, `cost_source`) via bounded streaming
  parsers for all 7 CLIs (`claude`, `codex`, `pi`, `agy`, `copilot`, `opencode`, `kimi`), plus an
  offline model-family pricing table. Preserve all existing `gig chat stats` fields unchanged.
- **Part 2 — Local non-secret `quota:` fact & `gig quota [cli]`.** Add optional `quota:` key to
  `Definition` and `gig quota [cli] [--json]` strictly for CLIs exposing a local non-secret status
  file or command (verified at intake; omit where unavailable).
- **Part 3 — Docs & demo.** Update `docs/specs/cli-support.md` (G6 columns), `docs/site/clis.md`,
  `docs/site/skill.md`, and add demo.

Behavior to test: synthetic multi-turn transcripts for all 7 CLIs yield accurate cumulative token
sums, turn counts, duration, and cost without altering existing latest-turn fields; conversation
text never appears in stdout, stderr, or errors (Constitution X); `gig quota` skips CLIs without
`quota:` cleanly and never reads credential files or calls network APIs.

---

### RG — Release `gig`

User action after G1–G6 are merged to `main`: run `just release minor` and update the local `gig`
binary before starting the companion `fab-kit` and `hexokit` integration plans.

---

## Open decisions (standing defaults for unattended intake)

Each step's intake MAY refine details against real CLI behavior without blocking; these defaults
stand unless real CLI inspection forces a documented adjustment:

| Step | Detail | Standing default |
|---|---|---|
| G1 | Exact `auth.check` mechanism per CLI | Prefer `os.Stat` on non-secret credential/state file or `$ENV` check first; use `argv` exit-code probe only when file presence is ambiguous (e.g. expired/empty session) |
| G2 | Exact flag for `--approval plan` on CLIs without native plan mode | Omit `plan` from `approval.modes` for that CLI; `--approval plan` exits 1 naming supported modes (`bypass`, `ask`) |
| G4 | Content mark format inside each CLI's MCP server object | Prefer a harmless metadata/marker field or `env` marker verified not to break that CLI's MCP parser; document exact per-CLI shape in `docs/memory/resolution/` |
| G5 | Whether `gig run --stream` accepts `--resume` / `--fork` | Nice-to-have if cleanly supported by `session/load`; otherwise keep `--resume`/`--fork` on `start`/`who` for G5 and defer multi-turn streaming |
| G6 | CLIs with no local non-secret quota source | Leave `quota:` unset and report `available: false` in `gig quota --json` |

---

## Parked & Follow-on Work

- **Companion `fab-kit` plan (post-RG)**: consume `gig run --stream` for structured headless
  workers, `instructions` / `commands` facts, `--approval`, and `gig auth status` in preflight.
- **Companion `hexokit` plan (post-RG)**: expose `gig clis install|upgrade`, `gig auth status`,
  `gig mcp`, `meta` icons/display names, cumulative session stats, and structured chat UI backed by
  `gig` / ACP in Settings > Agents and web/mobile views.
- **Interactive bidirectional ACP (`gig acp [role]` or bidirectional NDJSON)**: evaluate during
  the `hexokit` chat-UI design once `internal/acp` and `gig run --stream` are proven in production.
- **Horizontal CLI expansion** (`cursor`, `amp`, `droid`, `qwen`, `grok`, `kiro`): deferred until
  the 7 core CLIs are solid across all 16 axes.

## Non-goals

- `gig` does not run a background daemon or HTTP/WebSocket server (Constitution I).
- `gig` does not link `net/http` or `crypto/tls`.
- `gig` never stores, reads out, prints, or logs credentials or conversation text (Principles VII,
  X).
- `gig` does not learn about tmux, HexoKit panes, or fab stages (Constitution IV).
- Presets remain `{cli, model, effort}` only — approval modes are one-launch flags (Principle VI).
