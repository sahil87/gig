# Plan: Top-level `gig switch` and `gig preset ls --json` Session Resolution

**Change**: 261216-vby2-gig-switch-preset-session
**Intake**: `intake.md`

## Requirements

### Chats: Read-Only Manifest Peek

#### R1: Read-only manifest peek for bundles and archives
`chats.PeekSourceManifest(source string) (Manifest, error)` SHALL read and validate `manifest.yaml` from a stored export ID (`YYMMDD-xxxxxx`), an external bundle directory, or a `.tar.gz` archive without writing to `<state>/gig/exports/` or mutating any filesystem state. Symlinked sources MUST be refused, and archive entry traversal MUST enforce the same path-safety and size bounds as `ImportExternalBundle`.

- **GIVEN** a stored export ID `261215-k8m2p4`, a bundle directory, or a `.tar.gz` archive whose `manifest.yaml` records `origin.cli: claude`
- **WHEN** `chats.PeekSourceManifest` is called
- **THEN** it returns the parsed `Manifest` with `Origin.CLI == "claude"` and creates no files or directories under `<state>/gig/exports/`

- **GIVEN** a missing path, a symlinked source, or a corrupt/unsafe archive
- **WHEN** `chats.PeekSourceManifest` is called
- **THEN** it returns a non-nil operational error and writes nothing to disk

### CLI: `gig switch`

#### R2: Command registration, arguments, flags, and target resolution
`gig` SHALL register a top-level `switch` command on root (`src/cmd/gig/main.go`), automatically reserving `"switch"` in `reservedCommandNames(root)` against role registration and root shorthand expansion. `gig switch <source> [flags] [-- <args>...]` SHALL require exactly one positional `<source>` before `--` (exit `2` otherwise) and accept:
- Target resolution flags matching `gig start`: `-p/--preset`, `--role` (default `"session"`, validated for valid name, shorthand-alias refusal, and near-miss refusal), `-c/--cli`, `-m/--model`, `-e/--effort`.
- Transfer flags: `--cwd <dir>` (default `os.Getwd()`, resolved absolute; explicit empty `--cwd=` is exit `2`), `--mode auto|native|canonical|prompt` (default `"auto"`; invalid is exit `2`), `--summary <file|->` (explicit empty `--summary=` is exit `2`), `--redact`.
- Output/seam flags: `--prepare`, `--json`.
- Source classification SHALL classify `chats.ValidExportID(source)` as a stored export ID, an existing path (`os.Lstat(source) == nil`) as an external bundle/archive, a remaining string containing `:` as a live chat reference `<cli>:<id>`, and any other string as an external bundle/archive path.
- When neither `--preset` nor `--cli` is passed, target CLI SHALL default to `<cli>` for a live ref `<cli>:<id>`, or to `manifest.Origin.CLI` (via `PeekSourceManifest`) when known in CLI definitions for an export/bundle/archive (falling back to normal role resolution otherwise).

- **GIVEN** `gig switch claude:<id> --preset codex --cwd /tmp/wt --prepare --json`
- **WHEN** invoked
- **THEN** target resolves the `codex` preset's `session` role `{cli, model, effort}` with `{dir}` derived from `/tmp/wt`

- **GIVEN** `gig switch 261215-k8m2p4 --prepare --json` (no `--preset` and no `--cli`) where the bundle's `origin.cli` is `claude`
- **WHEN** invoked
- **THEN** target CLI defaults to `claude` resolved with `--role session` defaults

- **GIVEN** `gig role add switch --by fab`
- **WHEN** invoked
- **THEN** it exits `1` refusing `"switch"` as a reserved gig command name

#### R3: Pre-I/O validation (zero writes on failure)
Before running `ExportChat` or `ImportChat`, `gig switch` SHALL validate all flags, `<source>` syntax and exportability (e.g., `gemini` exits `1` naming the CLI), `--summary`/`--redact` eligibility (MUST exit `2` with a clear usage error when `<source>` is not a live `<cli>:<id>`), `--cwd` directory existence (exit `1` when explicitly passed and missing or non-directory), `--role` validity, target preset/CLI resolution, `--mode` compatibility with target CLI's `chat.import` and origin CLI (including verifying `chat.resume` exists for `native`/`canonical` modes), target CLI env references (`launch.Env`), and target executable presence on `PATH` (`launch.Find`). Any validation failure MUST exit `1` or `2` without creating any export bundle or session file.

- **GIVEN** `gig switch claude:<id> --preset nonexistent --prepare --json` or a target CLI binary missing from `PATH`
- **WHEN** invoked
- **THEN** it exits `1` with an error envelope on stdout and creates zero files under `<state>/gig/exports/` or any CLI session directory

- **GIVEN** `gig switch 261215-k8m2p4 --cli codex --redact` or `--summary notes.md`
- **WHEN** invoked
- **THEN** it exits `2` stating the flag is only valid when switching from a live chat reference

- **GIVEN** `gig switch gemini:<id> --cli claude --prepare`
- **WHEN** invoked
- **THEN** it exits `1` naming `gemini` as non-exportable

#### R4: Transfer pipeline and target launch argv construction
After validation passes, `gig switch` SHALL:
1. Export `<cli>:<id>` via `chats.ExportChat` (passing `Summary` and `Redact` when given) if `<source>` is a live chat reference; otherwise use `<source>` directly.
2. Import into target CLI at resolved `--cwd` via `chats.ImportChat` with the requested `--mode`.
3. Build final launch `argv` from the resolved `decision.Command.Start` (substituted with resolved `{model}`, `{effort}`, `{dir}` from `--cwd`, and `{role}`):
   - In `native` or `canonical` mode: append `clis.ChatArgv(targetDef.Chat.Resume, *importRes.ID)` followed by extra `-- <args>...`, preserving all resolved model/effort flags from the CLI definition.
   - In `prompt` mode: if `targetDef.StartPrompt != ""`, build argv via `launch.RunArgv(decision.Command.Start, extra, targetDef.StartPrompt, *importRes.Prompt)`; if `targetDef.StartPrompt == ""` (e.g. `kimi`), append `extra` only and keep the prompt out of `argv`.

- **GIVEN** a live Claude chat switched to `--preset codex --cwd /tmp/wt --prepare --json`
- **WHEN** executed
- **THEN** `mode` is `"canonical"`, a fresh Codex session file exists for `/tmp/wt`, the source Claude session is untouched, and `argv` contains Codex's `-m` and `-c model_reasoning_effort=...` flags plus `resume <new-uuid>`

- **GIVEN** a live Claude chat switched to `--cli opencode --prepare --json` and to `--cli kimi --prepare --json`
- **WHEN** executed
- **THEN** both resolve `mode: "prompt"`, `opencode` appends `--prompt <prompt>` (`start_prompt: "flag:--prompt"`), and `kimi` leaves `argv` without the prompt (`start_prompt: ""`) while returning `prompt` in the result

#### R5: `--prepare` output and schema-1 `SwitchResult` JSON contract
With `--prepare`, `gig switch` SHALL NOT exec the target CLI and SHALL NOT record usage telemetry.
- With `--prepare --json`, stdout SHALL emit a schema-1 JSON envelope (`schema: 1`, `result`, `warnings`) where `result` carries: `mode`, `export_id`, `origin`, `cli`, `model`, `effort`, `chat` (`*string`, `null` in prompt mode), `path`, `cwd`, `argv`, `env` (the target CLI definition's `$NAME` reference map, `{}` when none, values NEVER expanded to stdout per Constitution VII), `start_prompt` (always a JSON string, `""` when unset), `prompt` (`*string`, `null` in native/canonical modes), `transcript_path`, and `summary_path` (`*string`).
- With `--prepare` (no `--json`), stdout SHALL print a concise human summary rendered by `src/internal/render/`.
- Warnings go to stderr once (and appear in `warnings` when `--json` is set).

- **GIVEN** `gig switch claude:<id> --cli claude --cwd /tmp/wt --prepare --json` with a CLI defining `env: { API_KEY: "$SRC_KEY" }` and `SRC_KEY=secret123`
- **WHEN** invoked
- **THEN** stdout contains valid schema-1 JSON with `result.mode == "native"`, `result.env == {"API_KEY": "$SRC_KEY"}` (never `"secret123"`), `result.prompt == null`, and exit code `0`

#### R6: Interactive `exec` path and launch telemetry
Without `--prepare`, `gig switch` SHALL:
- Change working directory (`os.Chdir(cwd)`) when resolved `--cwd` differs from `os.Getwd()`.
- Print a concise stderr notice naming `transcript.md` (`importRes.Path`) and the prompt text (`*importRes.Prompt`) when `mode == "prompt" && targetDef.StartPrompt == ""` (e.g. `kimi`).
- Record launch usage telemetry via `startPing().wait()` (never on `--prepare`, never on pre-launch errors).
- Replace the process via `launch.Exec` (`syscall.Exec`) with the resolved binary, final `argv`, and expanded child `env`.
- With `--json` (without `--prepare`), print nothing on stdout before `exec` and shape only gig's own pre-exec failures as a schema-1 error envelope (matching `gig start --json`).

- **GIVEN** `gig switch claude:<id> --cli codex --cwd /tmp/wt` with a fake `codex` binary on `PATH`
- **WHEN** invoked
- **THEN** the fake `codex` process runs with working directory `/tmp/wt`, receives the resolved resume argv and expanded env, and launch telemetry is recorded

### CLI: `gig preset ls --json`

#### R7: Enrich `gig preset ls --json` with resolved `session`
`gig preset ls --json` SHALL include an additive `session` field on every preset object: `{"cli": "<cli>", "model": "<model>", "effort": "<effort>"}`, resolved using the same hook-free `resolve.Resolve(roles.Session, resolve.Flags{Preset: name}, ...)` logic as `gig preset show --json`. If a malformed preset fails resolution, `session` SHALL serialize as `null` (fail-open). Plain-text `gig preset ls` output MUST remain unchanged. `gig preset ls -h` help text SHALL document the `session` field alongside `builtin`.

- **GIVEN** `gig preset ls --json` with shipped, user, and repo presets
- **WHEN** invoked
- **THEN** each preset row has `session.cli`, `session.model`, and `session.effort` matching `gig preset show <name> --json`'s `applies.session`

- **GIVEN** `gig preset ls` (without `--json`)
- **WHEN** invoked
- **THEN** plain-text output is identical to before (no extra columns)

### CLI: Completions, Skill Bundle & PR Evidence

#### R8: Shell completions and skill bundle synchronization
`src/cmd/gig/complete.go` and `src/cmd/gig/lookup.go` SHALL provide shell completions for `gig switch` (`<source>` offering exportable `<cli>:` prefixes + stored export IDs + files, `-p/--preset`, `--role`, `-c/--cli`, `-m/--model`, `-e/--effort`, `--mode`, and after-`--` agent args). `docs/site/skill.md` SHALL document `gig switch` and `gig preset ls --json`'s `session` field, and `just sync-skill` SHALL synchronize it to `src/cmd/gig/skill.md`.

- **GIVEN** `gig __complete switch --mode ""` and `gig __complete switch --preset ""` and `gig __complete switch ""`
- **WHEN** invoked
- **THEN** expected mode, preset, and source completion candidates are returned

#### R9: PR evidence demo transcript
`docs/demos/switch.demo` SHALL exercise `gig preset ls --json` (showing `session`) and `gig switch --prepare --json` across `native`, `canonical`, and `prompt` modes in an isolated rig, passing `just demo switch --before`.

- **GIVEN** `docs/demos/switch.demo`
- **WHEN** `just demo switch --before` runs
- **THEN** before/after transcripts succeed cleanly with zero real `$HOME` leakage

### Design Decisions

#### Command-layer `presetListEntry` wrapper for `gig preset ls --json`
**Decision**: Define `presetListEntry` in `src/cmd/gig/preset_doc.go` embedding `presets.Listing` and adding `Session *appliedPick` (`json:"session"`), resolved via `resolve.Resolve` without hooks.
**Why**: `internal/resolve` imports `internal/presets`, so enriching inside `internal/presets` would introduce a package cycle. Mirroring `presetDocument` in `preset_doc.go` keeps packages acyclic and guarantees `gig preset ls --json`'s `session` stays identical to `gig preset show --json`'s `applies.session`.
**Rejected**: Moving `Listing` or duplicating resolution rules inside `internal/presets` — would cause drift between `preset ls` and `preset show`.
*Introduced by*: 261216-vby2-gig-switch-preset-session

#### Read-only `chats.PeekSourceManifest` for default target CLI and Step A validation
**Decision**: Add `chats.PeekSourceManifest(source)` in `src/internal/chats/` to inspect `manifest.yaml` from stored exports, bundle dirs, and `.tar.gz` archives without writing to `<state>/gig/exports/`.
**Why**: Step A must validate target CLI/mode/binary before any export or import write, and when neither `--preset` nor `--cli` is passed for a bundle/archive, target CLI defaults to `manifest.Origin.CLI`. Calling `ImportExternalBundle` during validation would write to `<state>/gig/exports/` even when validation fails.
**Rejected**: Calling `ImportExternalBundle` early and deleting on error — leaves race-prone side effects on validation errors and violates Step A's zero-write guarantee.
*Introduced by*: 261216-vby2-gig-switch-preset-session

#### Unexpanded `env` reference map in `SwitchResult`
**Decision**: Emit `decision.Env` (map of `NAME -> "$OTHER"` references, `{}` when none) in `SwitchResult.env`, while validating referenced env vars with `launch.Env` during Step A and expanding them only in the exec'd child environment.
**Why**: Constitution VII (No Secrets) prohibits printing secret values to stdout/logs, and `gig who --json` uses the exact same unexpanded `env` contract.
**Rejected**: Emitting expanded `KEY: secret-value` pairs in JSON stdout — violates Constitution VII.
*Introduced by*: 261216-vby2-gig-switch-preset-session

## Tasks

### Phase 1: Test-First Specification (TDD — Constitution IX)

- [x] T001 Write failing unit tests for `chats.PeekSourceManifest` (stored export ID, bundle dir, `.tar.gz` archive, symlink refusal, missing/corrupt archive, zero writes under `<state>/gig/exports/`) in `src/internal/chats/peek_test.go` <!-- R1 -->
- [x] T002 [P] Write failing integration tests for `gig preset ls --json` `session` field (shipped/user/repo presets matching `preset show`, malformed preset fail-open `null`, plain-text `preset ls` unchanged, help text) in `src/cmd/gig/preset_test.go` <!-- R7 -->
- [x] T003 [P] Write failing integration tests for `gig switch` (live ref same-CLI `native`, cross-CLI `canonical`, `prompt` with/without `start_prompt`, export ID / dir / `.tar.gz` sources, default target CLI, `--role`/`-m`/`-e`/`--cwd`/`-- <args>`/`--summary`/`--redact`, Step A zero-write validation errors, schema-1 `--prepare --json` incl. unexpanded `env`, interactive `exec` + `Chdir` + `kimi` stderr notice, reserved `"switch"` name, completions, and launch-only telemetry) in `src/cmd/gig/switch_test.go`, `src/cmd/gig/complete_test.go`, and `src/cmd/gig/telemetry_test.go` <!-- R2, R3, R4, R5, R6, R8 -->

### Phase 2: Core Implementation

- [x] T004 Implement read-only `chats.PeekSourceManifest` in `src/internal/chats/archive.go` (reusing existing tar/dir safety validators without staging writes) and verify `go test ./internal/chats/...` passes <!-- R1 --> <!-- rework: deduplicate tar archive walking with stageFromArchive and share parseAndValidateManifest with readAndVerifyBundleDir in bundle.go -->
- [x] T005 [P] Enrich `gig preset ls --json` with resolved `session: {cli, model, effort}` (fail-open `null`) in `src/cmd/gig/preset_doc.go` and `src/cmd/gig/preset.go`, update `preset ls` help text, and verify `TestPresetLs*` passes <!-- R7 -->
- [x] T006 Implement `render.SwitchPrepare` in `src/internal/render/render.go` and top-level `switchCmd()` in `src/cmd/gig/switch.go` (source classification, Step A pre-I/O validation, Step B export, Step C import, Step D argv construction, Step E `--prepare` / interactive `exec` + telemetry), register on root in `src/cmd/gig/main.go`, and verify `src/cmd/gig/switch_test.go` passes <!-- R2, R3, R4, R5, R6 --> <!-- rework: split validateSwitchPlan below 50 lines, share chats.CheckImportMode across switch.go/chat_import.go/import_chat.go, and clean up switchSourceExportID + dead test setup -->

### Phase 3: Integration, Completions & Skill Docs

- [x] T007 Add `gig switch` completions in `src/cmd/gig/complete.go` and after-`--` agent-arg normalization in `src/cmd/gig/lookup.go`, and verify `complete_test.go`, `names_test.go`, and `telemetry_test.go` pass <!-- R2, R6, R8 -->
- [x] T008 Update `docs/site/skill.md` for `gig switch` and `gig preset ls --json` `session`, run `just sync-skill` to update `src/cmd/gig/skill.md`, and add `docs/demos/switch.demo` <!-- R8, R9 -->

### Phase 4: Verification

- [x] T009 Run full test suite (`just test`), `go vet ./...`, verify `just demo switch --before` passes, and ensure all tests (including skill-sync and no-net/http guards) are green <!-- R1, R2, R3, R4, R5, R6, R7, R8, R9 --> <!-- rework: re-verify full suite and demo after rework fixes -->

## Execution Order

- Phase 1 (T001, T002, T003) runs first per Constitution IX (TDD — write failing tests before implementation)
- T004 unblocks T006
- T005 is independent of T004/T006
- T006 unblocks T007 and T008
- T009 runs last after all implementation, completions, skill sync, and demo file are complete

## Acceptance

### Functional Completeness

- [x] A-001 R1: `chats.PeekSourceManifest` reads `manifest.yaml` from stored export IDs, bundle dirs, and `.tar.gz` archives without writing to `<state>/gig/exports/` and refuses symlinks and unsafe paths
- [x] A-002 R2: `gig switch` is registered on root, reserves `"switch"` against role registration and shorthand expansion, classifies all three source types, and resolves target CLI/model/effort via `--preset`, `--role`, `--cli`, `-m`, `-e`, or origin-CLI default
- [x] A-003 R3: Step A validates flags, source, `--cwd`, role, target preset/CLI, mode compatibility, env refs, and binary on `PATH` before any export/import write; `--summary`/`--redact` on non-live sources exit `2`
- [x] A-004 R4: Transfer pipeline executes export (when live) + import (`native`/`canonical`/`prompt`) and constructs launch argv preserving resolved model/effort flags and `start_prompt` delivery
- [x] A-005 R5: `gig switch --prepare --json` emits the exact schema-1 `SwitchResult` contract (including unexpanded `env` refs and string `start_prompt`) without exec or telemetry, and `--prepare` text prints a concise human summary
- [x] A-006 R6: Interactive `gig switch` runs `os.Chdir` when `--cwd` differs, prints a stderr notice when `mode == "prompt" && start_prompt == ""`, records launch telemetry, and execs the target binary with expanded env
- [x] A-007 R7: `gig preset ls --json` emits `session: {cli, model, effort}` (fail-open `null`) matching `preset show --json` while plain-text `gig preset ls` output is unchanged
- [x] A-008 R8: Shell completions for `gig switch` work for sources, flags, and after-`--` agent args, and `docs/site/skill.md` matches `src/cmd/gig/skill.md`
- [x] A-009 R9: `docs/demos/switch.demo` exists and runs cleanly via `just demo switch --before`

### Behavioral Correctness

- [x] A-010 R4: Switching a live Claude chat to Codex (`canonical`), Claude (`native`), OpenCode (`prompt` with `flag:--prompt`), and Kimi (`prompt` with `start_prompt: ""`) produces the expected mode, session/transcript files, and argv without mutating the source chat
- [x] A-011 R7: All existing `gig preset ls` human and JSON tests continue to pass alongside the new `session` field assertions

### Scenario Coverage

- [x] A-012 R2: Binary tests cover live ref, stored export ID, bundle dir, `.tar.gz` archive, `--preset`, `--role`, `--cli`, `-m`, `-e`, `--cwd`, and `-- <extra args>`
- [x] A-013 R6: Binary tests cover interactive `exec` with fake agent CLI verifying argv, cwd, env expansion, `kimi` stderr notice, and launch telemetry (with zero telemetry on `--prepare`)

### Edge Cases & Error Handling

- [x] A-014 R3: Binary tests prove unknown preset, unknown CLI, missing binary on `PATH`, unset env ref, non-exportable source (`gemini`), invalid `--mode`, and `--summary`/`--redact` on non-live source all fail with the documented exit code and zero export/session writes

### Code Quality

- [x] A-015 Pattern consistency: New code in `src/cmd/gig/` and `src/internal/` follows existing thin-command, error-envelope, and naming conventions
- [x] A-016 No unnecessary duplication: Existing `chats`, `launch`, `resolve`, `preset_doc`, and `lookup` helpers are reused without duplicating logic
- [x] A-017 Focused functions: No god functions (>50 lines without clear reason) and no magic strings without named constants (per `fab/project/code-quality.md`)
- [x] A-018 TDD adherence: Failing tests are written before implementation and the full `just test` suite passes

### Security

- [x] A-019 R5: `gig switch --prepare --json` never expands `$VAR` secret values into stdout, stderr, or logs (Constitution VII), and never leaks conversation text to stderr, logs, or telemetry (Constitution X)

## Notes

- Check items as you review: `- [x]`
- All acceptance items must pass before `/fab-continue` (hydrate)
- If an item is not applicable, mark checked and prefix with **N/A**: `- [x] A-NNN **N/A**: {reason}`

## Deletion Candidates

- None — this change adds new functionality without making existing code redundant

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Use `presetListEntry` in `src/cmd/gig/preset_doc.go` to add `session` to `gig preset ls --json` | Avoids `internal/presets` ↔ `internal/resolve` import cycle and reuses `appliedPick` | S:95 R:95 A:95 D:95 |
| 2 | Certain | Add read-only `chats.PeekSourceManifest` in `src/internal/chats/archive.go` | Enables Step A target-CLI defaulting and validation without writing to `<state>/gig/exports/` | S:95 R:90 A:95 D:95 |
| 3 | Certain | Emit unexpanded `decision.Env` map (`NAME -> "$OTHER"`) in `SwitchResult.env` | Required by Constitution VII and consistent with `gig who --json` | S:90 R:85 A:95 D:95 |
| 4 | Certain | Verify `--cwd` exists and is a directory during Step A when explicitly provided | Prevents exporting a live chat only to fail `os.Chdir` or session import on a nonexistent directory | S:85 R:90 A:90 D:90 |

4 assumptions (4 certain, 0 confident, 0 tentative).
