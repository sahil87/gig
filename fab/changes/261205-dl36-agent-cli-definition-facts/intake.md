# Intake: Agent CLI Definition Facts (plan step GA)

**Change**: 261205-dl36-agent-cli-definition-facts
**Created**: 2026-12-05

## Origin

> Execute step GA (Definition facts: the charter amendment; gemini, copilot and opencode definitions; process, skills, screen and verified on all seven; gig clis --json --full; gig skills dirs; the support matrix page and a gig doctor check per installed CLI) of the plan at /home/sahil/code/sahil87/gig/fab/plans/sahil/26-12-05-agent-cli-facts-from-hexokit.md. Read the whole plan first (Decisions and Rules bind you), then implement only the GA Brief.

One-shot `/fab-new` run by the plan operator. The plan (read in full, from gig's main checkout, on `main` at `611e6e4`) is the source of every decision below. Its **Decisions** tables and **Rules** bind this change, including the rules it imports from `26-12-04-gig-settings-contract.md` § Rules. Only the **GA** Brief is in scope. GB (chats) and GC (events) are separate changes that follow this one.

Facts were gathered at intake time from three places:

- gig's own source (`src/internal/clis/`, `src/internal/doctor/`, `src/cmd/gig/clis.go`, `doctor.go`) and memory.
- hexokit `main` at `f39ba09d`, which is later than the plan's sweep point `d48cee9`. The relevant files are `app/backend/cmd/rk/agent_registry.go`, `mux_process.go:85-125`, `internal/sessions/sessions.go:534`, `internal/proctree/proctree.go`, `cmd/rk/agent_setup_operator_skill.go`, `internal/promptscan/composer.go`, `internal/inject/ready.go:33-38`, and `internal/inject/inject.go:479-484,641-680`.
- The installed agent CLIs on the authoring machine (Rule 4). Each was run with `--version`. Its running process name was sampled from `/proc/<pid>/comm`, and its help and skill docs were read.

**Merge gate (plan Rule 2):** this change carries the constitution amendment. Its PR MUST NOT be merged until the user has read the constitution diff, whatever the queue's merge mode is. Say so at the top of the PR body.

## Why

gig exists because "which agent CLI plays this role, and how do I start it" was trapped inside two tools. Every *other* fact about an agent CLI is still trapped in hexokit's `xk` binary, which holds about 4,400 lines of per-CLI Go:

1. **Two rosters.** gig ships four definitions (`agy`, `claude`, `codex`, `kimi`). hexokit instruments seven (adding `gemini`, `copilot`, `opencode`). Supporting a new CLI today means writing a gig definition *and* shipping a hexokit release.
2. **Facts with no command.** The process name a CLI runs as, the directories it loads skills from and what its screen looks like are all compiled into hexokit. fab-kit keeps a second copy of the skills-directory knowledge (`src/go/fab-kit/internal/skills.go`). No command answers these questions.
3. **Drift.** hexokit's comments disagree with each other about which CLI version they were verified against: Codex 0.153.4 vs 0.164.0, Kimi 0.41.0 vs 2.3.2, agy 1.1.11 vs 1.4.7, and Gemini 0.54.4 vs 0.65.0.

GA is the foundation step. It widens the charter, brings the roster to seven, puts the "static" facts (process, skills, screen, verified version) into the definitions, and exposes them through one read (`gig clis --json --full`) and one focused command (`gig skills dirs`). GB and GC build on these keys. If GA is skipped, hexokit cannot delete its registry, its operator-skill placement table or its screen patterns, and every later step has nothing to attach to.

The approach is data rather than code because of Constitution V. A new CLI should be one YAML file, and a user file should be able to override any fact. The engines that *use* the facts stay with whoever owns the pane or the deployment: screen classification stays in hexokit and fab-kit, and copying skills stays with fab-kit and shll (see the plan's GA open decisions).

## What Changes

The step is one fab change built in **five parts, in this order** (plan Rule 7). Each part that adds behavior gets its failing tests written and **committed first** as a separate `test:` commit, followed by the code (Constitution IX). Part 1 is docs only and has no test commit. That gives four `test:` commits: one each for Parts 2, 3, 4 and 5.

### Part 1 — The charter (docs only)

**`fab/project/config.yaml`** `project.description` becomes:

```yaml
description: Agent CLI facts — which agent plays which role, how to start it, and what else the toolkit needs to know about each CLI
```

**`README.md`**: the tagline (the first prose line after the badges, per the readme-extraction standard) is widened to match. It currently says gig decides "which agent plays which role, and how to start it". The new tagline names every fact about an agent CLI. `fab/project/context.md` § Overview is updated the same way, and its "Four ship in the binary" becomes seven.

**`fab/project/constitution.md`** → **version 1.4.0** (MINOR: two new principles and widened guidance, nothing removed). The Governance line becomes `**Version**: 1.4.0 | **Ratified**: 2026-12-01 | **Last Amended**: 2026-12-05`.

- **Principle V** (keep the title "Agent CLIs Are Data") is widened. Proposed text:
  > Every fact `gig` holds about an agent CLI SHALL be described in data that ships with the binary and that users can extend or override, not in per-CLI code paths. That covers how to start it and how it takes a model and an effort level. It also covers the process it runs as, where it loads skills from, what its screen shows, where its chats live, how it reports lifecycle events, and the version these facts were checked against. Where reading a CLI's own files needs code, the definition names a built-in reader (`{reader: <name>}`) or a command (`argv`), and data selects it. Rationale: new CLIs and changed flags should not need a code change, and a fact held twice drifts.
- **New Principle X: Chats Are Located, Never Read Out.** Proposed text:
  > `gig` MAY locate an agent CLI's conversations (chats) and MUST NOT print, copy or cache their content. A reader may read as much of a chat file as it needs to confirm an id. Rationale: transcripts hold secrets (Principle VII), and a path is all a caller needs.
- **New Principle XI: Other Tools' Config Is Written Only Through `gig events`.** Proposed text:
  > `gig` writes into an agent CLI's own configuration only through `gig events install`. Every entry it writes is marked with the installing tool's name, leaves other tools' and the person's entries untouched, and is removed by `gig events rm`. No other command writes outside gig's own config and state homes. Rationale: an agent's config belongs to the person and to several tools at once.
- **Principle IV is unchanged.** It is the test for everything in this plan.

X and XI describe GB and GC behavior that does not exist yet. That is intended: the charter rides in GA (plan Rule 2).

### Part 2 — Roster parity: three new definitions and `process:` on all seven

#### New definition keys (shared by Parts 2, 4 and 5)

Four new top-level keys are added to the definition format. `raw` (strict decode), `Definition`, `Full`, `YAMLView` and `flatten` all learn them.

```yaml
process:                      # optional
  binary: claude              # required when process is set: the PATH executable
  comm: [claude, claude-code] # optional; names the running process reports (ps -o comm=, /proc/<pid>/comm); default [binary]
  host: node                  # optional; an interpreter the CLI runs under as a script: a process whose comm
                              # equals host is this CLI only when the basename of its first argument equals binary
  version: [claude, --version] # optional; argv that prints the CLI's version; default [binary, --version]
skills:                       # optional (Part 4)
  dirs: ["${CLAUDE_CONFIG_DIR:-~/.claude}/skills"]   # user scope, the CLI's own directory first
  project: [.claude/skills]                          # relative to a repository root
screen:                       # optional (Part 4)
  composer: ["❯"]
  walls: [{ kind: login, text: "Not logged in · Run /login" }]
  paste_chips: ['\[Pastedtext#\d+(?:\+\d+lines?|\d+chars?)?\]']
  image_chips: ['\[Image#\d+\]']
  popups: ["Press enter to insert"]
verified: "2.1.332"           # optional (Part 5)
```

**Validation** (an invalid user file is skipped with `skipping <path>: <reason>`, as today; for a shipped file it is a build defect that fails the load):

| Key | Rule (message names the field) |
|---|---|
| `process.binary` | required and non-empty when `process` is present; contains no `/` |
| `process.comm[]`, `process.host` | non-empty, no `/`, no whitespace |
| `process.version` | when present: non-empty list, first element non-empty, no `{…}` placeholders (same rule and message shape as `discover.argv`) |
| `skills.dirs[]` | must start with `~/`, `/`, or `${NAME:-<default>}` where `NAME` matches `[A-Za-z_][A-Za-z0-9_]*` and `<default>` starts with `~/` or `/` or is exactly `~`. No other `$` forms. |
| `skills.project[]` | relative path: does not start with `/` or `~`, contains no `..` segment and no `$` |
| `screen.composer[]`, `screen.popups[]` | non-empty strings |
| `screen.walls[]` | `{kind, text}`, both non-empty; `kind` follows the CLI-name grammar `^[A-Za-z0-9_][A-Za-z0-9_-]{0,63}$` |
| `screen.paste_chips[]`, `screen.image_chips[]` | each compiles as a Go RE2 regexp (`regexp.Compile`); the error names the field and index |
| `verified` | matches `^[0-9]+(\.[0-9]+)*$` |

Unknown keys inside any of these maps are errors (strict decode, as `discover` does today).

**`extends` flattening** follows the existing "absent inherits, present replaces" rule. `process`, `skills` and `screen` are each replaced **whole** when the child sets them, the same way `discover` is. `verified` takes the child's value when non-empty. A same-named user file still replaces the shipped definition wholesale, so it drops any key it does not restate. That rule is unchanged (memory: *A same-named user file replaces, not merges*).

#### Three new shipped definitions

These are written from hexokit's registry and the CLIs' own help. None ships a role model, so each CLI uses its own default model unless a preset names one (the same pattern as kimi). `can.resume` stays `false` and `can.native` stays `false` (GB changes resume). There is no `discover`.

**`gemini.yaml`**: not installed on the authoring machine, so it is **unverified** (Rule 4) and keeps hexokit's values. Flags come from Gemini CLI's documented interface.

```yaml
# Written from hexokit f39ba09d (agent_registry.go) and Gemini CLI's documented flags.
# gemini was not installed on the authoring machine: unverified; verified: is hexokit's last checked version.
description: "Gemini CLI; uses its default model unless a preset names one"
start: [gemini, --yolo, -m, "{model}"]
run: [gemini, --yolo, -m, "{model}"]
prompt: "flag:-p"
can: { run: true, resume: false, native: false }
skill_prefix: "/"
process: { binary: gemini, host: node }   # hexokit: comm is node (a bundled node script)
verified: "0.65.0"
```

**`copilot.yaml`**: verified against GitHub Copilot CLI **1.0.115** (`copilot --help`).

```yaml
description: "GitHub Copilot CLI; uses its default model unless a preset names one"
start: [copilot, --yolo, --model, "{model}", --reasoning-effort, "{effort}"]
run: [copilot, --yolo, -s, --model, "{model}", --reasoning-effort, "{effort}"]
prompt: "flag:-p"
can: { run: true, effort: [none, minimal, low, medium, high, xhigh, max], resume: false, native: false }
skill_prefix: "/"
process: { binary: copilot }    # comm observed: copilot
verified: "1.0.115"
```

The flags were checked against `copilot --help`. `--yolo` is "Enable all permissions". Non-interactive `-p` denies tools that no allow rule approves, so `run` needs `--yolo`. `-s/--silent` means "Output only the agent response". `--reasoning-effort` lists `none, minimal, low, medium, high, xhigh, max`. `-p/--prompt <text>` runs non-interactively.

**`opencode.yaml`**: verified against OpenCode **2.4.4** (`opencode --help`, `opencode run --help`).

```yaml
description: "OpenCode; uses its default model unless a preset names one"
start: [opencode, --auto]
run: [opencode, run, --auto, -m, "{model}"]
prompt: argument
can: { run: true, resume: false, native: false }
skill_prefix: "/"
process: { binary: opencode }   # comm observed: opencode
verified: "2.4.4"
```

The top-level `opencode` command has no model flag. Only `opencode run` takes `-m provider/model#variant`, so `start` carries no `{model}` and the role's model applies only to `run`. Effort is expressed as the model's `#variant`, so there is no `{effort}`: `-m "{model}#{effort}"` would drop the model whenever the effort is empty. `opencode run [<message...>]` takes the prompt as a positional argument, hence `prompt: argument`.

**Shipped descriptions and the "four" wording.** Everywhere the memory, help, README or skill page says gig ships four CLIs, it becomes seven: `agy`, `claude`, `codex`, `copilot`, `gemini`, `kimi`, `opencode`.

#### `process:` on all seven

The values below were ported from hexokit `agent_registry.go` and `mux_process.go`. The comm names were re-observed on the authoring machine by sampling `/proc/<pid>/comm` while `<cli> --help` ran.

| CLI | `binary` | `comm` | `host` | Evidence |
|---|---|---|---|---|
| claude | claude | [claude, claude-code] | — | live processes show `claude`; `claude-code` from hexokit `buildAgentCommNames` |
| codex | codex | [codex] | — | observed `codex` (0.174.0) |
| gemini | gemini | (default [gemini]) | node | hexokit: comm `node`; node-hosted CLIs matched by the basename of argv[1] (`proctree.Classify`); unverified |
| copilot | copilot | [copilot] | — | observed `copilot` (1.0.115) |
| kimi | kimi | [kimi, kimi-code] | — | observed `kimi` then `kimi-code` (2.9.0); hexokit: comm `kimi-code` |
| opencode | opencode | [opencode] | — | observed `opencode` (2.4.4) |
| agy | agy | [agy, antigravity] | — | hexokit: comm `agy` (1.1.11); the Homebrew cask's `agy` is a bash wrapper that `exec`s `antigravity`, observed comm `antigravity` (1.5.23) |

`version` is left at its default (`[binary, --version]`) for all seven. Every installed CLI prints a version on `--version`.

**Behavior to test (Part 2), written and committed first:**
- `gig who --cli gemini|copilot|opencode --json` each resolves (exit 0) with the `command.start`/`command.run` above. Empty `{model}`/`{effort}` drop with their flags per the existing drop rule. For example, `gig who --cli copilot` gives start `["copilot","--yolo"]`, and `gig who --cli opencode` gives start `["opencode","--auto"]` and run `["opencode","run","--auto"]`.
- `gig clis --json` lists seven shipped CLIs in name order.
- `gig clis show claude --json` carries `process: {binary: "claude", comm: ["claude","claude-code"]}`.
- A user file overriding `process` (a same-named file, and a file using `extends` that sets `process`) shows the user value. An `extends` child without `process` inherits it.
- Each invalid `process` case in the validation table is skipped with a warning naming the field.

### Part 3 — The one read: `gig clis --json --full`

- New flag `--full` on `gig clis`. It is valid only with `--json`: `--full` without `--json` is a usage error (exit 2) with a message saying `--full requires --json`.
- `gig clis --json --full` → `result` is an array, in `gig clis` order, of the same object `gig clis show <name> --json` returns for each definition, plus `installed` (bool, the same launch-lookup value the list uses).
- `gig clis show <name> --json` gains `process`, `skills`, `screen` and `verified` (each omitted when the flattened definition has none) and `installed`. That is keys only. Human `gig clis show` prints the new keys in its YAML view (omitted when empty).
- **`gig clis --json` without `--full` is byte-identical to today** for every definition that exists today: same keys, same order, same values. The only difference is the three new rows. hexokit's `internal/gigsettings` parses this list, and Go and TS ignore unknown keys. Schema stays `1`.
- Warnings and exit codes are unchanged (`0`, `1` no `$HOME`, `2` usage).

**Behavior to test (Part 3):**
- `--full` carries every key of every shipped definition. The test reads each `shipped/*.yaml`, decodes it, and checks that every top-level key present in the file is present and non-empty in that CLI's `--full` row.
- A golden comparison shows `gig clis --json` (no `--full`) is byte-identical to the pre-change output for the four existing CLIs. Capture the golden from the current build *before* changing code and commit it with the test.
- `--full` without `--json` exits 2.
- A `--full` row equals the `clis show <name> --json` result plus `installed`.

### Part 4 — Skills and screen

#### `skills:` on all seven

hexokit knows two directories: `~/.agents/skills` (harness-neutral, always) and `~/.claude/skills` (gated on `claude`). This part adds each CLI's own directory where it has one. User scope (`dirs`) lists the CLI's own directory first. Project scope (`project`) is relative to a repository root, which is the scope fab-kit's `fab sync` deploys to.

| CLI | `dirs` (user) | `project` | Evidence |
|---|---|---|---|
| claude | `${CLAUDE_CONFIG_DIR:-~/.claude}/skills` | `.claude/skills` | hexokit two-tier rule; skill standard: Claude Code does NOT read `.agents/skills` |
| codex | `${CODEX_HOME:-~/.codex}/skills`, `~/.agents/skills` | `.agents/skills` | codex 0.174.0 binary strings: `$CODEX_HOME/skills` ("`~/.codex/skills` when `CODEX_HOME` is unset"), `codex-home-skills` / `user-agent-skills` / `.agents/skills` |
| gemini | `~/.gemini/skills`, `~/.agents/skills` | `.gemini/skills`, `.agents/skills` | Gemini CLI docs; **unverified** (not installed) |
| copilot | `${COPILOT_HOME:-~/.copilot}/skills`, `~/.agents/skills` | `.github/skills`, `.agents/skills`, `.claude/skills` | `copilot skill --help` 1.0.115: "Project .github/skills/, .agents/skills/, or .claude/skills/ · Personal ~/.copilot/skills/ or ~/.agents/skills/"; `copilot help environment`: `COPILOT_HOME` defaults to `$HOME/.copilot` |
| kimi | `${KIMI_CODE_HOME:-~/.kimi-code}/skills`, `~/.agents/skills` | `.kimi-code/skills`, `.agents/skills` | kimi 2.9.0 strings: "`$KIMI_CODE_HOME/skills/`, or `~/.kimi-code/skills/` if the env var is not set", "Kimi Code already reads `~/.agents/skills`"; `.claude/skills`/`.codex/skills` are import sources only, not read |
| opencode | `${XDG_CONFIG_HOME:-~/.config}/opencode/skills`, `~/.claude/skills`, `~/.agents/skills` | `.opencode/skills`, `.claude/skills`, `.agents/skills` | `opencode debug paths`: config `~/.config/opencode`; binary strings mention `~/.claude/skills`; the opencode `skills` vs `skill` directory name and `.agents` support **must be confirmed at apply** (OpenCode docs / a probe skill under a temp HOME); if unconfirmed, ship only what is confirmed and say so in the YAML comment |
| agy | `~/.gemini/config/skills`, `~/.agents/skills` | `.agents/skills` | agy 1.5.23 strings: "`<workspace>/.agents/skills/<name>/` or `~/.gemini/config/skills/<name>/`", "Added discovery of user-global skills in `~/.agents/skills` … skills in `~/.gemini` taking precedence" |

Path expansion happens at call time, never at load. `~` and `~/` expand to `$HOME`. `${NAME:-default}` expands to `$NAME` when it is set and non-empty, otherwise to `default`, which is itself `~`-expanded. Reading the *agent CLI's* home variable is a fact about that CLI, not a gig preference, so Constitution VI does not apply. Note this in the code comment.

#### `gig skills dirs [cli] [--json]` (new command group `skills`, subcommand `dirs`)

- Read-only. With no argument it lists every definition that is **installed** (same `launch.Installed` lookup as `gig clis`) and has a `skills` key, in `gig clis` order. With a CLI name it lists that one CLI whether or not it is installed. An unknown name is exit 1 with the existing unknown-CLI message and near-miss suggestion. A known CLI with no `skills` key returns an empty list for that CLI.
- Human output is a table with header `CLI   SCOPE   DIR` (shared `columns` renderer), one row per directory. User rows come first, expanded to absolute paths. Project rows are printed as written (relative).
  ```
  CLI      SCOPE     DIR
  claude   user      /home/u/.claude/skills
  claude   project   .claude/skills
  codex    user      /home/u/.codex/skills
  codex    user      /home/u/.agents/skills
  codex    project   .agents/skills
  ```
- `--json` → `result` is `[{"cli": "claude", "dirs": ["/home/u/.claude/skills"], "project": [".claude/skills"]}, …]`. `dirs` is expanded to absolute paths and `project` is verbatim. Both are always present (an empty array when unset).
- It does not probe whether directories exist and never creates them. Copying skills is the caller's job: the plan's GA decision is "only says where", and there is **no `gig skills install`**.
- Exit codes: 0 success, 1 unknown CLI or no `$HOME`, 2 usage. `cobra` constructor in `src/cmd/gig/skills.go`. Path expansion and listing logic live in `src/internal/clis` (or a small `internal/skills` package), per Constitution VIII. Completion offers CLI names for the positional, as `clis show` does. The new command name `skills` becomes a reserved root name, so the role-shorthand rule (tsr2) reserves it automatically. Check that no shipped role collides.
- Help: a short summary, a `Long` text that says it lists only installed CLIs without an argument, that `dirs` are expanded and `project` paths are relative to a repository root, and states the exit codes, then examples (`gig skills dirs`, `gig skills dirs codex --json`). `help-dump` picks the command up by walking the tree.

#### `screen:` (patterns as data; the engines stay with whoever owns the pane)

The values below are ported verbatim from hexokit. `paste_chips` and `image_chips` are RE2 patterns matched against the capture **with all whitespace removed**, which is the form hexokit's echo probe uses (`stripForProbe`). Keeping that form means hexokit's behavior stays the same (Rule 3, "port, do not rewrite"). Each YAML comment shows the rendered form. `composer` lists the prompt glyphs the CLI's input line starts with, after any box-drawing border. `walls` are notices that block input although the composer still draws. `popups` are footer texts of a popup that consumes the next Enter.

| CLI | `composer` | `walls` | `paste_chips` | `image_chips` | `popups` | hexokit source |
|---|---|---|---|---|---|---|
| claude | `❯` | `{kind: login, text: "Not logged in · Run /login"}` | `\[Pastedtext#\d+(?:\+\d+lines?\|\d+chars?)?\]` (renders `[Pasted text #1 +12 lines]`) | `\[Image#\d+\]` (renders `[Image #1]`) | — | composer.go, ready.go:38, inject.go pasteCollapseRe/imageCollapseRe |
| codex | `›` | — | `\[PastedContent\d+chars?\](?:#\d+)?` (renders `[Pasted Content 1433 chars]`) | — | `Press enter to insert` | composer.go, inject.go:479-484, codexPasteCollapseRe (codex 0.164.0) |
| gemini | `>` | — | `\[PastedText:\d+(?:chars?\|lines?)(?:#\d+)?\]` (renders `[Pasted Text: 1433 chars]`) | — | — | composer.go, geminiPasteCollapseRe (0.65.0) |
| copilot | `>` | — | — | — | — | composer.go ("the bare > of Gemini CLI, Copilot") |
| kimi | (see below) | — | `\[paste#\d+chars?\]` (renders `[paste #1 1426 chars]`) | — | — | kimiPasteCollapseRe (kimi 2.3.2) |
| opencode | (see below) | — | `\[Pasted~\d+lines?\]` (renders `[Pasted ~1 lines]`) | — | — | opencodePasteCollapseRe (opencode 1.18.25) |
| agy | (see below) | — | — | — | — | none in hexokit |

hexokit's glyph set `❯›>` is shared across CLIs and does not name the glyph for kimi, opencode or agy. **At apply, the installed kimi, opencode and agy are started once in a throwaway tmux pane under a temporary HOME copy, or the normal HOME if a CLI requires auth, and the composer glyph is read from `tmux capture-pane`.** Nothing from the session is committed, and no fixture holds a real screen (Rule 5). A glyph that cannot be observed is left unset, and the YAML comment says why. Where practical, the claude, codex and copilot glyphs and the paste chips are re-checked the same way. A fact that is not re-checked keeps hexokit's value, with a comment naming the hexokit version it was observed at.

The generic prompt classifiers (`promptscan/scan.go`: yes/no, select menu, press-key and so on) are tool-neutral, not per-CLI, and do not move. There is **no `gig screen classify`** (plan GA decision; parked).

**Behavior to test (Part 4):**
- `gig skills dirs --json` under a temp HOME with fake `claude` and `codex` on PATH lists only those two CLIs, in order, with the expanded dirs.
- `CODEX_HOME=/x gig skills dirs codex --json` → `dirs[0]` is `/x/skills`. An empty `CODEX_HOME` falls back to `~/.codex/skills`.
- A named, uninstalled CLI is listed. An unknown CLI exits 1. A positional with an extra argument exits 2.
- Human output has the header and one row per directory.
- A user definition overriding `skills` and `screen` shows the user values in `skills dirs` and `clis show --json`.
- Each invalid `skills`/`screen` case in the validation table is skipped with a warning. That includes a regex that does not compile, a `skills.dirs` entry that is relative, and a `skills.project` entry with `..`.

### Part 5 — Verified versions, the support matrix page and the doctor check

#### `verified:` on all seven

The versions installed on the authoring machine (`<cli> --version`, 2026-12-05):

| CLI | `--version` output | `verified` |
|---|---|---|
| claude | `2.1.332 (Claude Code)` | `2.1.332` |
| codex | `codex-cli 0.174.0` | `0.174.0` |
| copilot | `GitHub Copilot CLI 1.0.115.` | `1.0.115` |
| kimi | `2.9.0` | `2.9.0` |
| opencode | `opencode v2.4.4` | `2.4.4` |
| agy | `1.5.23` | `1.5.23` |
| gemini | not installed | `0.65.0` (hexokit's latest; unverified) |

`verified` means the version the definition's facts were last checked against. Setting it on the four existing definitions therefore means **re-checking their `start`/`run` flags against the installed help**. claude's comment says 2.1.325, codex's 0.172.0 and kimi's 2.7.3, and agy was never checked because it was not installed. If a shipped flag no longer exists in the installed CLI, **stop and report it to the user** rather than change launch behavior inside GA. Update each file's provenance comment to the version actually checked. One `verified:` per definition replaces hexokit's four disagreeing version comments. hexokit itself is not edited here (Rule 6).

#### The support matrix page: `docs/site/clis.md`

This is a new published page. The name is not reserved by the readme-extraction standard, and the page is linked from README. It holds one row per shipped CLI with these columns: CLI, binary, process names (comm/host), headless `run`, prompt delivery, efforts, skills directories (user / project), and verified version. A short intro says that adding a CLI is one definition file, that `gig clis show <name>` is the authoritative source, and that GB and GC will add chat and events columns. All links stay inside `docs/site/` or are absolute (closure rule).

A **drift test** reads the page and checks that every shipped definition has a row whose binary and verified version match the definition. Adding a CLI or bumping `verified` without updating the page then fails the build.

#### `gig doctor`: one version check per installed CLI

- A new check, human name `version <cli>`, JSON `name` `version:<cli>`. There is one row for each definition that is installed (same lookup as its `cli:` row succeeding) **and** has `verified`. The rows come after the `env:` rows and before the `files:` rows, in `gig clis` order. A CLI that is not installed or has no `verified` gets no row. The existing `cli:` rows, including the `warn` for an unused uninstalled CLI, are unchanged.
- **How the version is read:** run `process.version` (default `[process.binary, --version]`; when a definition has no `process`, use the first argument of its install-check `start`). Run it directly, with no shell and stdin `/dev/null`, isolated in its own process group (`internal/proc`), with a **2 s budget**, the same budget the toolkit's version standard gives `shll`'s probe. All probes run concurrently so the doctor's total wait stays about 2 s. Parse the first `[0-9]+(\.[0-9]+)+` token from the first non-empty line of stdout, falling back to stderr.
- **Status:**
  - `ok` — installed ≤ verified, with detail `2.1.332 (verified 2.1.332)`; when older, the detail is `2.1.300 (verified 2.1.332)`.
  - `warn` — installed is newer than verified, with detail `2.1.340, newer than the verified 2.1.332`. **It never fails**, so it never changes doctor's exit code.
  - `warn` — the version could not be read (timeout, non-zero exit, no token), with detail naming the reason, e.g. `could not read a version from "claude --version": timed out after 2s`.
  - The comparison is numeric per dot-separated segment, with missing segments counting as 0.
- `internal/doctor` owns the check (memory: *Doctor checks live in `internal/doctor`*). The probe is captured with the other path checks before roster hooks run. Doctor help gains one sentence about the version check. Doctor still writes nothing, discovers no models and makes no network calls itself. It now *runs* each installed CLI's version command, so the "probes executables without starting agents" wording becomes "runs each installed CLI's version command but never starts an agent session".

**Behavior to test (Part 5):**
- A fake CLI that prints a newer version than `verified` → `version:<cli>` is `warn` and doctor exits 0.
- Equal or older → `ok`.
- A fake that sleeps more than 2 s → `warn` with a timeout detail, and the test finishes in a bounded time.
- No output token → `warn`.
- An uninstalled CLI has no row.
- A user definition without `verified` has no row.
- The drift test for `docs/site/clis.md`.

### Docs with the code (imported Rule 9) and PR evidence

- `docs/site/skill.md` documents `gig clis --json --full`, `gig skills dirs` and the seven CLIs, then `just sync-skill`. The page is at its **150-line limit**, so the edits are net-zero in lines. The skill standard's budget test enforces this.
- `README.md` gets the tagline (Part 1), the command list and a link to `docs/site/clis.md`. Help text for `clis`, `clis show`, `skills`, `skills dirs` and `doctor` is updated, and the root `Long` lists `skills` among the commands it names.
- **PR evidence** (constitution § PR Evidence): add `docs/demos/agent-cli-facts.demo` with `gig clis`, `gig clis --json --full | head`, `gig clis show copilot`, `gig skills dirs`, `gig skills dirs codex --json`, `gig doctor` and `gig who --cli opencode --json`, and run `just demo agent-cli-facts --before`. Before shows the absent commands and keys (exit 2 for the unknown `--full` flag and the unknown `skills` command), and After shows them.
- **Standards check at intake** (imported Rule 7). `principles`, `help-dump`, `skill` and `readme-extraction` were read:
  - `skills dirs` is read-only and named as such (№5).
  - stdout is data and `--json` is offered (№2).
  - The `help-dump` tree walk covers the new commands automatically (№3).
  - The skill page stays at 150 lines or fewer (skill standard).
  - The skill standard's two-tier *placement* rule binds tools that *place* skills. gig only *reports* where each CLI reads, which is consistent with it and gives placers the per-CLI facts.
  - `docs/site/clis.md` obeys closure and the reserved-name rules (readme-extraction).
  - No conflict found.
- **fab-kit check** (imported Rule 8): fab-kit parses `gig who --json` and starts agents through gig. GA changes neither. `gig who` output is unchanged, and the three new CLIs only add choices. No conflict.

## Affected Memory

- `resolution/agent-cli-definitions`: (modify) the file format gains `process`, `skills`, `screen` and `verified`, with their validation and `extends` rules. Shipped definitions go from four to seven, and the shipped table gains a process / skills / verified column set. Provenance comments are updated.
- `cli/commands`: (modify) `gig clis --full`, the `clis show` keys, the new `gig skills dirs` requirement, the doctor `version <cli>` check row and its wording change, help text, and the exit-code table entries.
- `cli/json-envelope`: (modify) the `clis --json --full` result, the new keys in the `clis show` result, the `skills dirs` result, and doctor's `version:<cli>` check name.

## Impact

- **Code:** `src/internal/clis/` (`raw.go` decode and validate, `definition.go` views, `flatten.go` overlay, the new `shipped/{gemini,copilot,opencode}.yaml`, edits to the four existing shipped files, and path expansion for skills); `src/internal/doctor/` (version probe and check); `src/internal/render/` (the `skills dirs` table, YAML view keys); `src/cmd/gig/clis.go` (`--full`), the new `src/cmd/gig/skills.go`, `main.go` registration, `doctor.go` help, and `complete.go` if completion wiring is per-command.
- **Tests:** `src/cmd/gig/clis_test.go`, `doctor_test.go`, a new `skills_test.go`, `src/internal/clis/load_test.go`, and a golden file under `src/cmd/gig/testdata/`. Tests run the binary under a temporary `HOME` with fake agent CLIs on a temporary `PATH`. No test reads the real `~/.config/gig/` or `~/.local/state/gig/`, and no fixture copies a real chat, settings file or screen (Rule 5).
- **Docs:** constitution, `fab/project/config.yaml`, `fab/project/context.md`, `README.md`, `docs/site/skill.md` (+ `src/cmd/gig/skill.md` via `just sync-skill`), the new `docs/site/clis.md`, and `docs/demos/agent-cli-facts.demo`.
- **Consumers:**
  - hexokit's Settings > Agents page (`internal/gigsettings`) will list three more CLIs from `gig clis --json`. The row shape is unchanged.
  - Machines without gemini, copilot or opencode will see three more `warn` rows for unused uninstalled CLIs in `gig doctor`. That is the existing rule, and the exit code is unaffected.
  - fab-kit is unaffected.
- **No installs or restarts** (imported Rule 11). Nothing installs a binary or edits the user's real config. The release is RG, the user's action.

## Open Questions

- None blocking. Facts that could not be observed at intake (gemini, which is not installed; the kimi, opencode and agy composer glyphs; the opencode skills directory name) have a defined apply-time procedure and fallback above.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Scope is the GA Brief only; GB (chats) and GC (events) are separate changes | Operator instruction and plan § Steps | S:95 R:90 A:95 D:95 |
| 2 | Certain | The PR is not merged until the user has read the constitution diff | Plan Rule 2; GA's gate column | S:95 R:70 A:95 D:95 |
| 3 | Certain | Five parts in order; one `test:` commit per behavior part (Parts 2–5), each committed before its code; Part 1 is docs only | Plan Rule 7, imported Rule 4, Constitution IX | S:90 R:85 A:95 D:90 |
| 4 | Certain | Constitution → 1.4.0: Principle V widened, new X (chats located, never read out) and XI (other tools' config only via `gig events install`), IV unchanged | Plan GA Part 1 and Decisions; MINOR because principles are added and nothing is removed | S:85 R:75 A:90 D:85 |
| 5 | Certain | No `gig skills install` and no `gig screen classify` in this plan | Plan GA open decisions, whose recommendations stand unless the user says otherwise | S:90 R:85 A:90 D:90 |
| 6 | Certain | `gig clis --json` without `--full` stays byte-identical for the existing rows; the three new CLIs add rows only; schema stays 1 | Plan "Behavior to test" and JSON decision; hexokit parses it | S:90 R:80 A:90 D:85 |
| 7 | Certain | `gig who --json` is unchanged; fab-kit is unaffected | Imported Rule 8; GA does not touch resolution | S:90 R:85 A:95 D:95 |
| 8 | Confident | The new keys are `process {binary, comm, host, version}`, `skills {dirs, project}`, `screen {composer, walls, paste_chips, image_chips, popups}` and `verified` | Refines the plan's Reference names. `host` encodes hexokit's node-hosted gemini rule, `version` lets doctor read versions as data, and `project` is the scope fab-kit deploys to | S:75 R:70 A:75 D:65 |
| 9 | Confident | `process`, `skills` and `screen` are replaced whole through `extends`; `verified` is child-wins | The same "absent inherits, present replaces" rule as `discover`; one predictable rule | S:75 R:80 A:80 D:70 |
| 10 | Confident | Skills paths use the grammar `~/…`, `/…` or `${NAME:-default}/…`, expanded at call time; project paths are relative | One string per directory covers the CLI-home env overrides (CLAUDE_CONFIG_DIR, CODEX_HOME, COPILOT_HOME, KIMI_CODE_HOME, XDG_CONFIG_HOME) without extra keys; reading an agent's home variable is not a gig preference (VI) | S:70 R:75 A:75 D:65 |
| 11 | Confident | `gig skills dirs [cli] [--json]`: installed CLIs only when no argument is given; a named CLI is shown even when uninstalled; the JSON row is `{cli, dirs, project}`; directories are neither probed nor created | Plan: "lists only installed CLIs"; an explicit name is an explicit ask; it mirrors `gig models [cli]` | S:70 R:80 A:75 D:70 |
| 12 | Confident | `paste_chips`/`image_chips` are RE2 patterns over the whitespace-stripped capture, ported verbatim from hexokit | Rule 3, port and do not rewrite: hexokit consumes them unchanged | S:70 R:75 A:80 D:65 |
| 13 | Confident | New definitions: gemini `[gemini, --yolo, -m {model}]` with `flag:-p`; copilot `--yolo --model --reasoning-effort` with `flag:-p` and `-s` on `run`; opencode `start [opencode, --auto]`, `run [opencode, run, --auto, -m {model}]` with `prompt: argument`; none ships a role model | copilot and opencode were verified against installed help (1.0.115, 2.4.4); gemini is unverified (not installed) and follows hexokit and the docs; the no-model pattern follows kimi | S:70 R:80 A:70 D:65 |
| 14 | Confident | The `process.comm` values include the observed `antigravity` for agy and `kimi-code` for kimi alongside hexokit's values | Rule 4: observed `/proc/<pid>/comm` on the installed CLIs; agy's Homebrew wrapper `exec`s `antigravity` | S:80 R:85 A:85 D:75 |
| 15 | Confident | Skills dirs per CLI as in the Part 4 table; opencode's directory name and `.agents` support are confirmed at apply, and only confirmed entries ship | Evidence from installed help and binary strings; gemini is unverified | S:65 R:80 A:65 D:65 |
| 16 | Confident | Composer glyphs for kimi, opencode and agy are observed at apply in a throwaway tmux pane; an unobservable glyph is left unset with a comment | Rule 4 requires observation; hexokit's shared glyph set does not name them | S:65 R:85 A:70 D:65 |
| 17 | Confident | `verified` values: claude 2.1.332, codex 0.174.0, copilot 1.0.115, kimi 2.9.0, opencode 2.4.4, agy 1.5.23, gemini 0.65.0 (unverified) | `--version` run at intake; Rule 4 fallback for gemini | S:85 R:85 A:85 D:80 |
| 18 | Confident | Setting `verified` on the existing four means re-checking their start/run flags; a missing flag stops the step and goes to the user rather than changing launch behavior | Launch behavior is outside GA; plan: "a change of direction goes to the user" | S:70 R:70 A:75 D:70 |
| 19 | Confident | Doctor `version:<cli>` rows: one per installed CLI with `verified`, after the `env:` rows; 2 s concurrent budget; newer → warn, never fail; unreadable → warn; equal or older → ok | Plan: "warns, and does not fail, on a CLI newer"; the 2 s budget matches the toolkit version standard | S:70 R:80 A:75 D:70 |
| 20 | Tentative | An installed version *older* than `verified` is `ok`, with both versions in the detail, not `warn` | The plan only asks to warn on newer; facts usually hold for slightly older builds, but may not | S:55 R:85 A:55 D:50 |
| 21 | Confident | `--full` requires `--json` (otherwise exit 2); a `--full` row is the `clis show --json` object plus `installed`; `clis show --json` also gains `installed` | Plan: "the same keys on `gig clis show <name> --json`"; one shape for both | S:70 R:75 A:75 D:70 |
| 22 | Confident | The support matrix lives at `docs/site/clis.md`, with a drift test pinning the binary and verified version per shipped CLI | Plan Part 5; readme-extraction allows the name; the test prevents hexokit-style drift | S:70 R:85 A:75 D:70 |
| 23 | Confident | The existing doctor rule (an unused uninstalled CLI → `warn`) is unchanged, so machines without the new CLIs see three more warn rows | Out of GA scope to change; the exit code is unaffected | S:65 R:85 A:70 D:65 |

23 assumptions (9 certain, 14 confident, 0 tentative, 0 unresolved — grades as derived by `fab score`).
