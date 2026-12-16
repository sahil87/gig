# Intake: Top-level `gig switch` and `gig preset ls --json` Session Resolution

**Change**: 261216-vby2-gig-switch-preset-session
**Created**: 2026-12-16

## Origin

> Execute step G1 (Add top-level gig switch (incl. --prepare --json) + enrich gig preset ls --json with resolved session: {cli, model, effort}) of the plan at /home/sahil/code/sahil87/hexokit/fab/plans/sahil/26-12-16-mid-conversation-agent-switching.md. Read the whole plan first (Decisions and Rules bind you), then implement only the G1 Brief.

Initiated as **Step G1** of the cross-repo Mid-Conversation Agent Switching plan (`26-12-16-mid-conversation-agent-switching.md`), which spans `gig` (`G1 → RG`) followed by `hexokit` (`H1 → H2`). Prerequisite verified on `HEAD`: `261215-5wye-chat-export-import` (`999a659`) is merged.

Binding decisions already taken in the plan (do not reopen):
- **CLI command name**: top-level `gig switch` (not `gig resume` or `gig chat resume`) — sits alongside the other root launch verbs (`gig start`, `gig run`) while `gig chat` holds inspection and portability primitives (`path`, `ls`, `stats`, `export`, `import`).
- **HexoKit ↔ gig execution seam**: `gig switch --prepare --json` performs export (when needed) + import + target argv resolution and prints a schema-1 JSON `SwitchResult` without exec'ing, so callers can surface validation/transfer failures before opening a tab/worktree and route `mode == "prompt" && start_prompt == ""` (e.g., `kimi`) through typed delivery.
- **Target vocabulary**: gig presets resolving the target role (default `session`) to `{cli, model, effort}` with the same flag ergonomics and precedence as `gig start`.
- **Single-call preset metadata**: enrich `gig preset ls --json` with each preset's resolved `session: {cli, model, effort}` object while leaving plain-text `gig preset ls` output unchanged.

## Why

`gig` already ships low-level chat portability primitives (`gig chat export` across 7/8 CLIs and `gig chat import` with `native`, `canonical`, and `prompt` modes), but two gaps block seamless mid-conversation agent switching for both CLI users and HexoKit's `⌘T` / `⌘D` launcher:

1. **No single unifying switch verb.** Moving a live chat (`claude:<id>`), stored export (`261215-k8m2p4`), or portable archive (`handoff.tar.gz`) to another agent CLI or preset/model currently requires manually chaining `gig chat export` → `gig chat import --cli … --cwd …` → `gig start --resume …` (or manually crafting a prompt handoff for CLIs without a native session writer).
2. **Missing `session` resolution in `gig preset ls --json`.** Callers such as HexoKit's `⌘T` / `⌘D` launcher need every preset's resolved `session` `{cli, model, effort}` triple in a single subprocess call rather than spawning `gig preset show <name> --json` per preset.

Adding top-level `gig switch` (with `--prepare --json`) and enriching `gig preset ls --json` closes both gaps while preserving all gig constitutional invariants (single binary, schema-1 JSON contract, data-driven CLI definitions, no secret leakage, non-destructive imports, and launch-only telemetry).

## What Changes

### 1. Top-level `gig switch` command (`src/cmd/gig/switch.go`, `src/cmd/gig/main.go`, `src/internal/chats/`, `src/internal/render/`)

#### Command signature & flags

```
gig switch <source> [flags] [-- <args>...]
```

- **Positional `<source>`** (exactly 1 positional arg before `--`; extra or missing positionals are usage errors, exit `2`; everything after `--` is appended to the target agent's argv unchanged):
  - **Stored export ID** (`YYMMDD-xxxxxx`, matched via `chats.ValidExportID(source)`).
  - **External bundle directory or `.tar.gz` archive path** (recognized when `os.Lstat(source)` succeeds, or when `source` contains no `:` after checking export ID; preserves `ImportExternalBundle`'s symlink refusal and missing-file exit `1`).
  - **Live chat reference** `<cli>:<id>` (recognized when `source` is not an export ID, does not exist on disk via `os.Lstat`, and contains `:`; validated with `chats.ParseReference`, `chats.CheckToken`, `roles.ValidName`, `lookupCLI`, and `chats.CheckLocatorID`).
- **Target resolution flags** (same ergonomics, shorthands, and precedence as `gig start`):
  - `-p, --preset <name>` — resolve target `{cli, model, effort}` from this gig preset for `--role` (skips context hooks, matching `resolve.Resolve`).
  - `--role <role>` — role within the preset/config (default `"session"`). Validated with `roles.ValidName` and the same near-miss / shorthand-alias refusal rules as `lookupRequest.resolve` (`who`/`start`/`run`).
  - `-c, --cli <target>` — explicit target agent CLI (overrides preset's CLI if both given, or standalone without `--preset`).
  - `-m, --model <model>` — override model for the target launch.
  - `-e, --effort <effort>` — override effort for the target launch (preserves `resolve.Resolve`'s unlisted/no-effort warnings).
  - **Default target when neither `--preset` nor `--cli` is passed**:
    - If `<source>` is a live chat ref `<cli>:<id>`: default target CLI is that same `<cli>` (resolved with `role` and any `-m`/`-e` overrides via `resolve.Resolve` using `flags.CLI = sourceCLI`).
    - If `<source>` is an export ID, bundle directory, or `.tar.gz` archive: peek `manifest.yaml` read-only (`chats.PeekSourceManifest(source)`) without writing to `<state>/gig/exports/`. If `manifest.Origin.CLI` names a known CLI in `defs`, default target CLI to `manifest.Origin.CLI` (`flags.CLI = manifest.Origin.CLI`); otherwise fall back to normal `resolve.Resolve` for `--role` (without forcing `flags.CLI`).
- **Transfer & portability flags**:
  - `--cwd <dir>` — working directory for the imported session, resolution (`{dir}` placeholder and repo `gig.yaml` / context hook lookup), and launched process. Defaults to `os.Getwd()`, resolved to an absolute path. Explicit empty `--cwd=` is a usage error (exit `2`).
  - `--mode <mode>` — `auto | native | canonical | prompt` (default `"auto"`). Invalid value is a usage error (exit `2`).
  - `--summary <file|->` — optional Markdown summary passed to `chats.ExportChat` when `<source>` is a live chat ref. Explicit empty `--summary=` is a usage error (exit `2`). Passing `--summary` when `<source>` is an export ID, bundle directory, or `.tar.gz` archive MUST fail with a usage error (exit `2`) and a clear message (e.g., `--summary is only valid when switching from a live chat reference (<cli>:<id>)`) so callers never assume it was attached to an immutable bundle.
  - `--redact` — pass through to `chats.ExportChat` when `<source>` is a live chat ref. Passing `--redact` when `<source>` is an export ID, bundle directory, or `.tar.gz` archive MUST fail with a usage error (exit `2`) and a clear message.
- **Seam & output flags**:
  - `--prepare` — perform validation, export (if needed), import, and target argv resolution, then print the result (human text or `--json` envelope) and exit `0` **without** exec'ing the target CLI and **without** recording usage telemetry.
  - `--json` — emit schema-1 JSON envelope. With `--prepare`, emits the `SwitchResult` success envelope (or error envelope on failure). Without `--prepare`, shapes gig's own pre-exec failures only (matching `gig start --json`).
- **Root command registration**: register `switchCmd()` on root in `src/cmd/gig/main.go`. This automatically adds `"switch"` to `reservedCommandNames(root)` (preventing roles/aliases from shadowing it and making `gig switch` win over any `switch` role/alias). Also update `normalizeCompletionArgs` in `src/cmd/gig/lookup.go` so arguments after `--` on `gig switch` use `completeAgentArgs`, matching `start` and `run`.
- **Telemetry**: record launch telemetry (`startPing().wait()`) ONLY on real `exec` (never on `--prepare`, never on failed pre-launch checks), matching `start` and `run` per Constitution § Usage Telemetry.

#### Execution pipeline

- **Step A — Validate before I/O (zero writes on error):**
  1. Split args at `--` (`exact 1` positional before `--`, `extra` after `--`).
  2. Validate flags (`--mode`, explicit empty `--cwd=`, `--role` name syntax, explicit empty `--summary=`).
  3. Classify `<source>` (export ID vs external bundle/archive vs live `<cli>:<id>`):
     - If non-live and `--summary` or `--redact` was passed → exit `2`.
     - If live ref: validate `<cli>:<id>` syntax (`chats.ParseReference`, `chats.CheckToken`, `roles.ValidName`) before loading config.
  4. Resolve `--cwd` to an absolute path (if `--cwd` was specified, verify it exists and is a directory; exit `1` if missing/not a dir so we fail before exporting).
  5. Load gig context (`defs`, `presets`, `roles`, `hooks`) rooted at resolved `cwd` (so repo `gig.yaml`, hooks, and `{dir}` reflect `--cwd`). Validate `--role` against shorthand aliases and near misses (matching `lookupRequest.resolve`).
  6. Source-specific read-only validation:
     - If live ref: look up source CLI (`lookupCLI`), validate `chats.CheckLocatorID(originDef, originID)`, verify `originDef` supports export (`originDef.Chat != nil && originDef.Chat.Export != nil && originDef.Chat.Export.Reader != ""` — failing with exit `1` naming the CLI, e.g. `gemini`), and read `--summary` bytes if `--summary` was given.
     - If export ID / external dir / `.tar.gz`: when neither `--preset` nor `--cli` is set (or to pre-validate mode), peek manifest read-only via `chats.PeekSourceManifest(source)` (does not install or modify `<state>/gig/exports/`).
  7. Resolve target `{cli, model, effort, command.start, env, start_prompt}` via `resolve.Resolve(role, targetFlags, defs, presets, cwd, deps)` with target CLI defaulting as specified above.
  8. Pre-validate target launch & mode compatibility before any export/import write:
     - Verify `len(decision.Command.Start) > 0`.
     - Determine whether import will resolve to `native`, `canonical`, or `prompt` (using target CLI's `chat.import` capability and known origin CLI):
       - Reject impossible `--mode native` (no writer, or `targetCLI != originCLI`, or bundle lacks native files) and `--mode canonical` (no writer) before exporting.
       - For `native` / `canonical` modes, verify target CLI supports `chat.resume` (`len(targetDef.Chat.Resume) > 0`) so we never write a session we cannot build a resume argv for.
     - Validate environment references (`launch.Env(decision.CLI, os.Environ(), decision.Env)`) and executable on `PATH` (`launch.Find(decision.CLI, decision.Command.Start)`). Failure exits `1` **before** any export or import write occurs.
- **Step B — Export (only when `<source>` is a live `<cli>:<id>`):**
  - Call `chats.ExportChat(chats.ExportOptions{Def: originDef, ID: originID, Summary: summaryBytes, Redact: redact})`.
  - Capture `exportID = exportRes.ID`.
- **Step C — Import for target CLI at resolved `--cwd`:**
  - Call `chats.ImportChat(chats.ImportOptions{Source: importSource, TargetDef: targetDef, Cwd: cwd, Mode: mode})` where `importSource` is `exportID` (from Step B) or `<source>` directly.
  - `native` / `canonical` mints a fresh UUIDv4, writes the target session atomically at `cwd`, and records `.lineage.jsonl` (source chat is never mutated).
  - `prompt` materializes `<state>/gig/exports/<id>/transcript.md` (`0600`) and returns `Prompt`.
- **Step D — Build target launch argv & env:**
  - Start from `decision.Command.Start` (already substituted with resolved `{model}`, `{effort}`, `{dir}` from `cwd`, and `{role}` via `resolve.Resolve` — respecting Constitution V so every CLI's model/effort flags come from its YAML definition and are preserved on resume).
  - When `importRes.Mode` is `"native"` or `"canonical"`:
    - Append `resumeArgs(targetDef, *importRes.ID, false)` (`clis.ChatArgv(targetDef.Chat.Resume, *importRes.ID)`), matching `gig start --resume` (preserving resolved `-m` / `-e` / `-c model_reasoning_effort=...` flags from `decision.Command.Start`).
    - Append any extra `-- <args>...` verbatim.
  - When `importRes.Mode` is `"prompt"`:
    - Start from `decision.Command.Start`.
    - If `targetDef.StartPrompt != ""` (`"argument"` or `"flag:<name>"`), append the prompt using the same mode rules as `launch.RunArgv` (`argument` appends `*importRes.Prompt`; `flag:<name>` appends `<name>`, `*importRes.Prompt`), and include any extra `-- <args>...` (extra args before or with prompt — specifically: append `extra` then prompt via `launch.RunArgv(decision.Command.Start, extra, targetDef.StartPrompt, *importRes.Prompt)`, matching `gig run`).
    - If `targetDef.StartPrompt == ""` (e.g. `kimi`), append `extra` only and leave the prompt out of `argv` (returned in `result.prompt` and printed to stderr on interactive exec).
  - Verify all 8 shipped CLI definitions (`agy`, `claude`, `codex`, `copilot`, `gemini`, `kimi`, `opencode`, `pi`) so `start` + `chat.resume` preserves resolved model/effort flags across every importable CLI (`claude`, `codex`, `pi`, `copilot`) and `start_prompt` matches expected values (`claude`/`codex`/`pi`: `argument`, `agy`: `flag:--prompt-interactive`, `copilot`: `flag:--interactive`, `opencode`: `flag:--prompt`, `kimi`: `""`).
- **Step E — `--prepare` vs interactive `exec`:**
  - **With `--prepare`**:
    - Print warnings to stderr (once, deduplicated).
    - If `--json`: write schema-1 envelope containing `SwitchResult` and `warnings`.
    - Otherwise: print concise human summary (mode, export ID, target CLI/model/effort, chat ref or transcript path, cwd, and resolved argv) via `render.SwitchPrepare`.
    - Exit `0` without calling `exec` or telemetry.
  - **Without `--prepare` (interactive `exec`)**:
    - Print warnings to stderr.
    - If resolved `cwd` differs from `os.Getwd()`, call `os.Chdir(cwd)` (exit `1` on failure).
    - If `importRes.Mode == "prompt" && targetDef.StartPrompt == ""` (e.g. `kimi`), print a concise stderr notice naming `importRes.Path` (`transcript.md`) and `*importRes.Prompt` before exec so an interactive user sees what to paste.
    - Record usage telemetry (`startPing().wait()`), then replace the gig process via `syscall.Exec` (`launch.Exec`) with the resolved binary path, final `argv`, and expanded child `env`.

#### Schema-1 JSON result for `gig switch --prepare --json`

```json
{
  "schema": 1,
  "result": {
    "mode": "canonical",
    "export_id": "261215-k8m2p4",
    "origin": { "cli": "claude", "id": "6f1c2a9e-...", "cwd": "/repo", "host": "...", "model": "..." },
    "cli": "codex",
    "model": "gpt-6.3-astra",
    "effort": "high",
    "chat": "codex:9a12b3c4-...",
    "path": "/home/user/.codex/sessions/.../rollout-...-9a12b3c4.jsonl",
    "cwd": "/repo-wt",
    "argv": ["codex", "--dangerously-bypass-approvals-and-sandbox", "-m", "gpt-6.3-astra", "-c", "model_reasoning_effort=high", "resume", "9a12b3c4-..."],
    "env": {},
    "start_prompt": "argument",
    "prompt": null,
    "transcript_path": "/home/user/.local/state/gig/exports/261215-k8m2p4/transcript.jsonl",
    "summary_path": null
  },
  "warnings": []
}
```

Field contract:
- `mode`: `"native" | "canonical" | "prompt"`
- `export_id`: string (`YYMMDD-xxxxxx`)
- `origin`: `chats.Origin` (`{cli, id, cwd?, host?, model?}`)
- `cli`, `model`, `effort`: resolved target strings (`""` when unset)
- `chat`: `*string` (`"<target>:<new-uuid>"` in `native`/`canonical` modes; `null` in `prompt` mode)
- `path`: string (created native session file path in `native`/`canonical` modes; `<bundle>/transcript.md` in `prompt` mode)
- `cwd`: string (absolute target working directory)
- `argv`: `[]string` (final executable argv ready to run)
- `env`: `map[string]string` (target CLI's `env` map of `$NAME` references, `{}` when none — values are NEVER expanded to stdout per Constitution VII and matching `gig who --json`; `launch.Env` still validates that referenced vars are set before `--prepare` returns and expands them only for the exec'd child process)
- `start_prompt`: string (`""`, `"argument"`, or `"flag:<name>"`, always emitted as a JSON string so consumers can test `start_prompt == ""` directly)
- `prompt`: `*string` (`null` in `native`/`canonical` modes; instruction string in `prompt` mode)
- `transcript_path`: string (`<bundle>/transcript.jsonl`)
- `summary_path`: `*string` (`<bundle>/summary.md` or `null`)

### 2. Enrich `gig preset ls --json` (`src/cmd/gig/preset.go`, `src/cmd/gig/preset_doc.go`)

- Add an additive `session` field to each preset row in `gig preset ls --json`:
  ```json
  {
    "name": "codex",
    "source": "shipped",
    "description": "...",
    "default": false,
    "builtin": false,
    "session": {
      "cli": "codex",
      "model": "gpt-6.3-astra",
      "effort": "high"
    }
  }
  ```
- Define a command-level `presetListEntry` embedding `presets.Listing` with `Session *appliedPick \`json:"session"\`` (reusing `appliedPick` from `src/cmd/gig/preset_doc.go` and avoiding any import cycle between `internal/presets` and `internal/resolve`).
- Compute `Session` per preset using the same role-resolution path `emitPresetDocument` (`gig preset show --json`) uses: `resolve.Resolve(roles.Session, resolve.Flags{Preset: item.Name}, ctx.defs, ctx.presets, ctx.cwd, resolve.Deps{Known: ctx.roles.Known})` with no context hooks.
- Fail-open: if a malformed preset cannot resolve `session`, set `Session: nil` (serializes as `null`) rather than failing `gig preset ls --json`.
- Keep plain-text `gig preset ls` output **completely unchanged** (same columns, width, and rendering via `render.PresetList`).
- Update `gig preset ls -h` long help text to mention `session` alongside `builtin` in `--json` output.

### 3. Completions, Skill Bundle, Documentation & PR Evidence

- **Shell completions (`src/cmd/gig/complete.go`, `src/cmd/gig/switch.go`)**:
  - First positional of `gig switch`: offer live `<cli>:` prefixes (for exportable CLIs, no-space) + stored export IDs + default file completion (or combined source completion helper).
  - Flags: `-p`/`--preset` (`completePresets`), `--role` (`completeRoles`), `-c`/`--cli` (`completeCLIs`), `-m`/`--model` (`completeModels`), `-e`/`--effort` (`completeEfforts`), `--mode` (`completeImportModes`).
  - After `--`: `completeAgentArgs` via `normalizeCompletionArgs`.
- **Skill bundle (`docs/site/skill.md` + `just sync-skill` → `src/cmd/gig/skill.md`)**:
  - Document `gig switch` (flags, `--prepare --json`, modes, examples) and the `session` object on `gig preset ls --json`.
- **Tests (developed test-first per Constitution IX)**:
  - Binary integration tests in `src/cmd/gig/switch_test.go` and `src/cmd/gig/preset_test.go`, plus unit tests in `src/internal/chats/` (for `PeekSourceManifest`) and `src/cmd/gig/complete_test.go` / `src/cmd/gig/telemetry_test.go`:
    - Live ref → same CLI (`native` mode, fresh UUIDv4, remapped `--cwd`, resolved model/effort preserved, source untouched)
    - Live ref → cross CLI with writer (`claude` → `codex`, `claude` → `pi`, `agy` → `claude` → `canonical`)
    - Live ref → prompt-mode CLI with `start_prompt` (`claude` → `opencode` `flag:--prompt`, `claude` → `agy` `flag:--prompt-interactive`) and without `start_prompt` (`claude` → `kimi`, `start_prompt: ""`, stderr notice on interactive exec)
    - Export ID & `.tar.gz` archive & external bundle directory → `--preset`, `--cli`, and default target CLI (origin CLI fallback)
    - `--role`, `-m`, `-e`, `--cwd` (incl. `{dir}` substitution and `Chdir` on exec), `-- <extra args>` passthrough, `--summary`, `--redact`
    - Interactive `exec` path with fake agent binary verifying final argv, cwd, expanded env, and launch telemetry (and verifying `--prepare` emits zero telemetry)
    - Error cases with zero side-effect writes before failure: unknown preset (exit 1), unknown CLI (exit 1/2), missing binary on PATH (exit 1), unset env reference (exit 1), non-exportable source (`gemini`, exit 1), invalid `--mode` (exit 2), `--summary` / `--redact` on export ID or archive (exit 2), missing/extra positional args (exit 2), empty `--cwd=` / `--summary=` (exit 2), `"switch"` reserved against `gig role add switch` and shorthand resolution
    - `gig preset ls --json` includes resolved `session: {cli, model, effort}` for all shipped + user + repo presets, `null` fail-open for an unresolvable preset, and plain-text `gig preset ls` unchanged
- **PR Evidence (`docs/demos/switch.demo`)**:
  - Committed CLI transcript exercised via `just demo switch --before` showing `gig preset ls --json` (`session` field) and `gig switch --prepare --json` across `native`, `canonical`, and `prompt` modes.

## Affected Memory

- `cli/commands`: (modify) Document top-level `gig switch` (flags, source types, `--prepare`, exit codes, reserved command name, completion entries, telemetry eligibility) and `gig preset ls -h` help update.
- `cli/json-envelope`: (modify) Document `gig switch --prepare --json` schema-1 `SwitchResult` envelope and the additive `session` object on `gig preset ls --json`.
- `resolution/chats`: (modify) Document read-only manifest peeking (`PeekSourceManifest`) and how `gig switch` composes export, import, and resume/start-prompt handoff.

## Impact

- **Commands**: `src/cmd/gig/switch.go` (new), `src/cmd/gig/main.go`, `src/cmd/gig/lookup.go`, `src/cmd/gig/preset.go`, `src/cmd/gig/preset_doc.go`, `src/cmd/gig/complete.go`
- **Internal packages**: `src/internal/chats/` (read-only `PeekSourceManifest`), `src/internal/render/` (`SwitchPrepare` human renderer)
- **Shipped CLI definitions**: verification of `src/internal/clis/shipped/*.yaml` (`start`, `chat.resume`, `start_prompt`) — no breaking schema changes expected
- **Docs & demos**: `docs/site/skill.md`, `src/cmd/gig/skill.md`, `docs/demos/switch.demo`
- **Tests**: `src/cmd/gig/switch_test.go` (new), `src/cmd/gig/preset_test.go`, `src/cmd/gig/complete_test.go`, `src/cmd/gig/telemetry_test.go`, `src/cmd/gig/names_test.go`, `src/internal/chats/`
- **Downstream consumers**: unblocks `RG` (gig release) and HexoKit `H1`/`H2` (`gig switch --prepare --json` spawn seam and `GET /api/gig/presets` `session` field).

## Open Questions

None — all architectural, CLI-surface, JSON-schema, and behavioral choices are fixed by the binding plan (`26-12-16-mid-conversation-agent-switching.md`) and gig's constitution.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Top-level `gig switch` verb registered on root command (reserving `"switch"` against roles/aliases) | Binding decision in plan § Decisions already taken and `reservedCommandNames(root)` pattern in `src/cmd/gig/main.go` | S:95 R:85 A:95 D:95 |
| 2 | Certain | `SwitchResult.env` returns the target CLI's `env` map of `$NAME` references (`{}` when none, values never expanded to stdout), while `launch.Env` validates referenced vars before `--prepare` returns and expands them only for the exec'd child | Required by Constitution VII (No Secrets) and matches `gig who --json` contract in `docs/memory/cli/json-envelope.md` | S:90 R:85 A:95 D:95 |
| 3 | Certain | Target resume argv appends `clis.ChatArgv(targetDef.Chat.Resume, newID)` to `decision.Command.Start` (preserving resolved `{model}`, `{effort}`, `{dir}`, `{role}` from YAML definitions) | Required by Constitution V (Agent CLIs Are Data) and matches existing `gig start --resume` (`lookup.go` & `resume_test.go`) | S:90 R:85 A:95 D:90 |
| 4 | Certain | `--summary` and `--redact` passed with a non-live source (export ID, bundle dir, `.tar.gz`) exit `2` with a clear usage error | Explicitly specified in plan G1 Part 1 so callers never assume flags modified an immutable bundle | S:95 R:95 A:95 D:95 |
| 5 | Certain | `gig preset ls --json` adds `session: {cli, model, effort}` (or `null` fail-open) via command-layer `presetListEntry` without changing plain-text `gig preset ls` | Explicitly specified in plan G1 Part 2 and avoids import cycle between `internal/presets` and `internal/resolve` (same pattern as `presetDocument` in `preset_doc.go`) | S:95 R:95 A:95 D:95 |
| 6 | Certain | Validate flags, source, `--cwd`, preset/CLI/role, mode compatibility, env refs, and binary on `PATH` before any export or import write (Step A), using read-only `PeekSourceManifest` when defaulting target CLI from a bundle/archive | Explicitly specified in plan G1 Step A so failures leave no orphaned exports or session files | S:95 R:90 A:90 D:95 |
| 7 | Certain | Record launch telemetry (`startPing().wait()`) only on real interactive `exec`, never on `--prepare` | Explicitly specified in plan G1 Part 1 and Constitution § Usage Telemetry (launch-only) | S:95 R:95 A:95 D:95 |
| 8 | Certain | `SwitchResult.start_prompt` is always emitted as a JSON string (`""` when unset, `"argument"` or `"flag:<name>"` when set) | Plan G1 Part 3 tests `start_prompt: ""` for `kimi` and H1 checks `prepared.StartPrompt == ""` | S:85 R:90 A:90 D:85 |
| 9 | Certain | Prompt-mode extra `-- <args>...` are placed before the appended prompt argument/flag via `launch.RunArgv` | Matches `gig run` argument ordering in `src/internal/launch/launch.go` | S:75 R:90 A:90 D:80 |

9 assumptions (9 certain, 0 confident, 0 tentative, 0 unresolved).
