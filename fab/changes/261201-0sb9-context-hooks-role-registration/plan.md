# Plan: Context hooks and role registration (plan step G4)

**Change**: 261201-0sb9-context-hooks-role-registration
**Intake**: `intake.md`

## Requirements

### Resolution: Role registration

#### R1: Registered roles file and fail-open read
gig SHALL read role registrations from `~/.config/gig/roles.d/<tool>.yaml`, one file per tool, the file
name (without `.yaml`) being the tool name, in the shape `roles: { <name>: { about?: <text> } }`. A
missing `roles.d/` is empty. Reading MUST be fail-open: an unreadable or malformed file, or a file whose
name is not a valid tool name, is skipped whole with a warning; an entry whose key fails the name rule or
is a shipped role name is skipped with a warning (e.g. `roles.d/fab.yaml: "review" is a shipped role;
ignored`); an unknown top-level key or per-role key is ignored with a warning. Reading never fails a
lookup.

- **GIVEN** `roles.d/fab.yaml` containing `roles: { review: {}, triage: { about: "t" } }`
- **WHEN** `gig who triage` runs
- **THEN** exit 0, a warning about `review` on stderr, and `triage` resolves as registered
- **AND** a `roles.d/bad.yaml` containing `: : :` produces a warning and does not fail the lookup

#### R2: Known roles = shipped ∪ registered
A role SHALL be "known" when it is shipped or registered by at least one tool. The resolver reports
`registered: true` for known roles and emits `role "<R>" is not registered; resolving it as a worker`
only for unknown roles. A registered non-`session` role resolves with the existing worker fallbacks
(preset `roles.worker.cli`, definition `roles.worker` entry) when it has nothing of its own.

- **GIVEN** `gig role add triage --by fab`
- **WHEN** `gig who triage --json` runs
- **THEN** `result.registered` is `true`, there is no warning, and cli/model/effort are claude/sonnet/high
  (the worker entry); human `who` labels the role row `registered`

#### R3: Preset validation accepts registered roles
Every preset write (`put`, `set`, `unset`, `cp`, `mv`) SHALL accept role keys that are shipped or
registered, and refuse others with exit 1 and nothing written:
`roles.x: "x" is not a known role (known: session, worker, review, quick[, <registered sorted>])`.

- **GIVEN** no registrations
- **WHEN** `gig preset set p triage.cli codex` runs
- **THEN** exit 1 and `presets/p.yaml` does not exist
- **AND** after `gig role add triage --by fab`, the same command exits 0 and writes the file

#### R4: `gig role ls`
`gig role ls [--json]` SHALL list shipped roles first in shipped order, then registered roles
alphabetically, one entry per role. Human form: aligned `NAME`, `SOURCE`, `BY`, `ABOUT` columns under a
header; shipped roles show `BY` `gig` and their built-in descriptions ("who you talk to", "who does the
work", "who checks the work", "who does the small stuff"); registered roles show the comma-joined sorted
tools. JSON `result` is an array of `{name, source: "shipped"|"registered", by: [<tool>…], about}`
(shipped: `by: ["gig"]`; registered: `by` sorted, `about` the first non-empty `about` among owners in
tool-name order, `""` when none); no `sources`; load warnings go to stderr and `warnings`.

- **GIVEN** `triage` registered by `hexokit` and by `fab`
- **WHEN** `gig role ls --json` runs
- **THEN** `result` has the four shipped roles then one `triage` entry with `by: ["fab","hexokit"]`

#### R5: `gig role add`
`gig role add <name> --by <tool> [--about <text>]` SHALL register the role in `roles.d/<tool>.yaml` via
an atomic write, touching no other file. It is idempotent: re-adding an existing pair exits 0; a
different `--about` replaces the stored one; identical input leaves the file bytes unchanged. Missing
`--by`, an invalid role or tool name, or an `--about` that is multi-line or longer than 256 characters is
exit 2. A shipped role name is exit 1 (`"review" is a shipped role and cannot be registered`), nothing
written. Human output `registered role "x" for "fab" (<path>)`; JSON `result` is the role's `ls` entry.

- **GIVEN** `roles.d/hexokit.yaml` exists
- **WHEN** `gig role add triage --by fab` runs twice
- **THEN** both exit 0, `roles.d/fab.yaml` is byte-identical after each, and `roles.d/hexokit.yaml` is untouched

#### R6: `gig role rm`
`gig role rm <name> --by <tool>` SHALL remove the role from `roles.d/<tool>.yaml` (atomic write), deleting
the file when its last role goes. A pair not registered is exit 1 (`role "x" is not registered by
"fab"`); a shipped role is exit 1; missing `--by` or an invalid name is exit 2. When the role is no longer
registered by any tool and user presets still assign it, it SHALL still succeed and warn
`role "x" is no longer known; user presets still assign it: a, b`; presets are never edited. Human output
`removed role "x" for "fab"`; JSON `result` `{name, by: "<tool>", removed: true}`.

- **GIVEN** `triage` registered by `fab` and user preset `p` assigning `triage`
- **WHEN** `gig role rm triage --by fab` runs
- **THEN** exit 0, the warning names `p`, `roles.d/fab.yaml` is gone, and `gig who triage` warns again

### Resolution: Context hooks

#### R7: Hook files
gig SHALL read hooks from `~/.config/gig/hooks.d/<name>.yaml` (file name = hook name) in the shape
`argv: [<string>…]` with a non-empty list and non-empty first element. Other keys are ignored with a
warning; a malformed file or invalid hook name is skipped with a warning; reading never fails a lookup.

- **GIVEN** `hooks.d/x.yaml` containing `argv: []`
- **WHEN** `gig who` runs
- **THEN** exit 0 with a warning naming the file, and resolution continues without that hook

#### R8: Hook stage in preset selection
Resolver step 2 SHALL be: `--preset`; then hooks; then `config.yaml`; then the nearest `gig.yaml`; then
`claude`. Hooks run only on lookups (`who`, `start`, `run`) without `--preset`; with `--preset`, no hook
process is started. Hooks run sequentially in byte-wise name order; the first hook whose answer names a
usable preset wins and no further hook runs. There is no cache.

- **GIVEN** hooks `a` and `b` that both answer, and `config.yaml` naming `codex`
- **WHEN** `gig who worker --json` runs
- **THEN** `a`'s preset is selected and `b`'s marker file is absent
- **AND** with `--preset claude` neither hook runs

#### R9: Hook invocation contract
Each hook SHALL be executed directly from `argv` (PATH lookup, no shell) with the caller's full
environment, the caller's working directory, and stdin `{"role":"<R>","cwd":"<abs cwd>"}` plus a newline,
where `<R>` is the role as given (default `session`). Hook stderr is discarded. stdout is read up to
64 KiB.

- **GIVEN** a hook script recording `$GIG_TEST_MARK`, `pwd` and stdin
- **WHEN** `gig who review` runs from directory `D` with `GIG_TEST_MARK=m`
- **THEN** the recorded env has `m`, `pwd` is `D`, and stdin is `{"role":"review","cwd":"D"}`

#### R10: Hook time limit
Each hook SHALL be limited to 300 ms (named constant). On expiry its whole process group is killed and
waiting for its pipes is bounded, so a hook (or a grandchild holding stdout) cannot hold up the lookup;
the hook is skipped with `hook "x" took longer than 300ms; skipped`.

- **GIVEN** a hook that runs `sleep 5`
- **WHEN** `gig who` runs with `config.yaml` naming `codex`
- **THEN** exit 0 in well under 2 s, with the timeout warning, and preset `codex`

#### R11: Hook answer classification
A hook result SHALL be classified as follows (first match wins); "skipped" moves to the next hook:

| Outcome | Result | Warning |
|---|---|---|
| Could not start | skipped | `hook "x" could not start: <err>; skipped` |
| Timed out | skipped | `hook "x" took longer than 300ms; skipped` |
| Non-zero exit | skipped | `hook "x" exited with status N; skipped` |
| Exit 0, stdout empty/whitespace | nothing to say | none |
| stdout not exactly one JSON object, or over 64 KiB | skipped | `hook "x" printed invalid output; skipped` |
| `preset` absent or `""` | nothing to say | none |
| `preset` not a string or fails the name rule | skipped | `hook "x" answered an invalid preset name; skipped` |
| `preset` not defined/usable | skipped | `hook "x" names preset "p", which is not defined; skipped` |
| `preset` usable | wins | none |

Unknown answer keys are ignored. `source` is optional one-line text (newlines replaced by spaces,
truncated to 200 characters; non-string ignored). Hook warnings precede config/repo skip warnings.

- **GIVEN** hook `a` naming undefined `nope` and hook `b` answering `codex`
- **WHEN** `gig who` runs
- **THEN** the preset is `codex` with one warning naming `a` and `nope`
- **AND** a hook exiting 0 with no output adds no warning

#### R12: Hooks apply to `start` and `run`
`gig start` and `gig run` SHALL resolve through the same hook stage as `gig who`.

- **GIVEN** a hook answering a preset that assigns a fake CLI to `worker`
- **WHEN** `gig run worker` runs with a prompt on stdin
- **THEN** the fake CLI from the hook's preset is the one launched

#### R13: `gig hook ls | add | rm`
`gig hook` SHALL be a group (bare prints help) whose subcommands all accept `--json`:
- `add <name> -- <argv…>`: exactly one positional before `--` and at least one argument after it, else
  exit 2; invalid name exit 2; argv stored verbatim; replaces a same-named hook; atomic write; argv[0] is
  not checked. Human `saved hook "x" (<path>)`; JSON `{name, argv, path}`.
- `rm <name>`: deletes the file; missing hook exit 1 `hook "x" does not exist`. Human `removed hook "x"`;
  JSON `{name, removed: true}`.
- `ls`: name order; human aligned `NAME`, `COMMAND` columns (shell-quoted argv via `render.QuoteArgv`);
  JSON array of `{name, argv, path}`; load warnings to stderr and `warnings`.

- **GIVEN** `gig hook add hexokit -- xk gig-context -v`
- **WHEN** `gig hook ls --json` runs
- **THEN** `result` is `[{name: hexokit, argv: [xk, gig-context, -v], path: <root>/hooks.d/hexokit.yaml}]`

### CLI: Output

#### R14: `hook` layer in `sources`
`sources` SHALL be `flag`, `hook`, `config`, `repo`, `preset`, `cli`, with the `hook` layer always
present: `name` = the winning hook, else the first hook that named an undefined preset, else omitted;
`detail` = that answer's `source` text, omitted when empty; `set` = `{preset: <name it gave>}`, else
`{}`. With `--preset` the layer is `{layer: hook, set: {}}`. `Source` gains `detail` (omitempty).
`result.preset` names the hook's preset when a hook won.

- **GIVEN** hook `hexokit` answering `{"preset":"claude-codex","source":"group g"}`
- **WHEN** `gig who review --json` runs
- **THEN** `sources[1]` is `{layer: hook, name: hexokit, detail: "group g", set: {preset: claude-codex}}`

#### R15: Human `who` labels
The `preset` row label SHALL be `hook <name>` or `hook <name> (<source>)` when a hook won; the `role` row
label SHALL be `shipped`, `registered` or `unregistered`.

- **GIVEN** the hook above
- **WHEN** `gig who worker` runs
- **THEN** the preset row reads `preset   claude-codex   hook hexokit (group g)` (column-aligned)

#### R16: Help, skill page, README and help-dump
Root `Long` help SHALL stop saying context hooks are not implemented (model discovery still is) and
mention `hook` and `role`; `who`/`start`/`run` help SHALL list the hook in the preset order; new commands
have `Short`, `Long`, `Example` per the toolkit help standard. `docs/site/skill.md` describes `gig hook`,
`gig role`, the hook contract and the `hook` layer, drops "context hooks, role registration … do not
exist yet" (keeps `models` as not-yet), and is synced to `src/cmd/gig/skill.md` (`just sync-skill`).
`README.md` lists the new commands. The help-dump test expects `hook` and `role` with `ls`, `add`, `rm`.

- **GIVEN** the built binary
- **WHEN** `gig help-dump` runs
- **THEN** the tree lists `hook` and `role`, each with `ls`, `add`, `rm`, and the skill-sync test passes

### Non-Goals

- `gig models` and the state-directory cache — G5.
- hexokit's `xk gig-context` and its registration (`rk agent setup`) — H1, another repo.
- Running hooks in parallel or caching their answers — the plan says name order and no cache.
- Editing presets when a role is removed.

### Design Decisions

#### Empty hook output is silent
**Decision**: A hook that exits 0 with no output, or answers with no/empty `preset`, is skipped without a warning.
**Why**: The plan's Reference ("nothing to say") is the specification; hexokit's hook is silent outside tmux by design and must not warn on every lookup. Confirmed by the user at intake.
**Rejected**: Warning on empty output (the Brief's test wording) — constant noise outside tmux.
*Introduced by*: 261201-0sb9-context-hooks-role-registration

#### An undefined hook preset tries the next hook
**Decision**: Each hook is its own source; one naming an undefined preset is skipped with a warning and the next hook runs.
**Why**: Matches resolver step 2 ("the next source is tried") and is the most fail-open reading (Constitution III). Confirmed at intake.
**Rejected**: Ending the hook stage at the first answer even if unusable.
*Introduced by*: 261201-0sb9-context-hooks-role-registration

#### One `role ls` entry per role, owners as a list
**Decision**: A role registered by several tools is listed once with `by: [tools]`; it stays known until every owner removes it. Shipped roles show `by: ["gig"]`.
**Why**: Consumers (H2's preset editor) want the set of roles, not registrations; per-tool files keep each tool's writes independent. Confirmed at intake.
**Rejected**: One entry per (role, tool) — duplicates in every consumer's role list.
*Introduced by*: 261201-0sb9-context-hooks-role-registration

#### Shipped role names cannot be registered
**Decision**: `gig role add <shipped>` exits 1 and writes nothing; reading skips such entries with a warning.
**Why**: Registering a shipped role is meaningless and would blur `source`; refusing tells the tool its assumption is wrong. Confirmed at intake.
**Rejected**: Accepting as a no-op.
*Introduced by*: 261201-0sb9-context-hooks-role-registration

#### Hook timeout kills the process group
**Decision**: Hooks start in their own process group; on the 300 ms deadline the group is killed and pipe draining is bounded with `WaitDelay`.
**Why**: Killing only the direct child leaves a grandchild holding stdout, which would block the read past the limit and break Constitution III.
**Rejected**: `exec.CommandContext` alone — kills only the direct child.
*Introduced by*: 261201-0sb9-context-hooks-role-registration

## Tasks

### Phase 1: Tests first (one `test:` commit before any implementation)

- [x] T001 Write failing command tests for role registration in `src/cmd/gig/role_test.go`: `role ls` (human + `--json`, shipped first, multi-owner entry), `role add` (idempotent byte-identical file, only its tool's file written, `--about` replace, shipped name exit 1, missing `--by`/invalid names/bad `--about` exit 2, `--json` error envelope), `role rm` (removes, deletes empty file, unknown pair exit 1, warns about user presets still assigning it), registered role makes `gig preset set p triage.cli codex` succeed (fails before add) and `gig who triage --json` report `registered: true` without warning, malformed `roles.d/` file warns but `gig who` succeeds. Use the existing `run`/`runEnv` helpers in `src/cmd/gig/main_test.go` <!-- R1 R2 R3 R4 R5 R6 -->
- [x] T002 Write failing command tests for hooks in `src/cmd/gig/hook_test.go`: fake `#!/bin/sh` hooks in a temp dir registered in `hooks.d/` that record env/pwd/stdin to marker files; answering hook sets preset and the `sources[1]` hook layer (name, detail, set) and human `hook <name> (<source>)` label; `--preset` starts no hook and hook layer is `{layer: hook, set: {}}`; empty output silent; non-zero exit, invalid JSON, missing argv[0], `sleep 5` each warn and fall through to `config.yaml` (timeout case returns in < 1.5 s); two hooks name order and first answer wins (second's marker absent); undefined preset warns and next hook wins; undefined preset with no other hook falls through and the layer still shows the name; env/cwd/stdin received; hook applies to `gig run` (reuse G3 fake-agent pattern from `src/cmd/gig/launch_test.go`); `gig hook add|ls|rm` behaviors incl. exit codes and `--json` shapes; malformed `hooks.d/` file warns but `gig who` succeeds <!-- R7 R8 R9 R10 R11 R12 R13 R14 R15 -->
- [x] T003 Write failing unit tests: `src/internal/roles/registry_test.go` (load, fail-open per file and entry, Known/Owners/List ordering, add/rm file edits) and `src/internal/hooks/hooks_test.go` (load, classification table, process-group kill on timeout with a grandchild holding stdout, first-usable-answer-wins with an injected usability predicate); update `src/cmd/gig/main_test.go` help-dump expectation to include `hook` and `role` with `ls`/`add`/`rm`; update any existing test asserting the 5-layer `sources` order or the "is not a shipped role" message (`src/cmd/gig/who_test.go`, `preset_test.go`, `preset_resolve_test.go`, `src/internal/resolve/resolve_test.go`) to the new contract. Commit T001–T003 together as `test: …` and confirm they fail <!-- R1 R7 R11 R10 R14 R16 -->

### Phase 2: Core implementation

- [x] T004 Implement the role registry in `src/internal/roles/` (new `registry.go`): `Load(root)` reading `roles.d/*.yaml` fail-open, `Known`, `IsRegistered`, `Owners`, `List` (entries with name/source/by/about, shipped descriptions), `Warnings`; plus `Add(root, name, tool, about)` / `Remove(root, name, tool)` using `config.AtomicWrite`, idempotent, deleting the empty file. Keep `ValidName`/`IsShipped` <!-- R1 R2 R4 R5 R6 --> <!-- rework: readForUpdate must refuse (exit 1) to rewrite a roles.d file whose read produced warnings, instead of dropping skipped content -->
- [x] T005 Implement `src/internal/hooks/` (new package): `Load(root)` for `hooks.d/*.yaml` fail-open; a runner that executes hooks sequentially in name order with `Timeout = 300 * time.Millisecond`, own process group (`_unix.go` split like `src/internal/launch/exec_unix.go`), `WaitDelay`, stdin JSON, 64 KiB stdout cap, the R11 classification with an injected "is this preset usable" predicate, returning the winning answer (name, preset, source), the first undefined-preset answer for display, and warnings; plus `Add`/`Remove` file helpers with atomic write <!-- R7 R8 R9 R10 R11 --> <!-- rework: {"preset": null} must warn as an invalid preset name; share 128+N exit status with launch via a small internal package; drop unused usable param of Hook.ask -->
- [x] T006 Wire the hook stage into `src/internal/resolve/select.go` and `resolve.go`: add `OriginHook`, carry hook name/detail in `Origin`, accept hook results through an injected interface/func (no process spawning inside `resolve`), skip hooks entirely when `--preset` is set, add `Source.Detail` (omitempty) and the always-present `hook` layer between `flag` and `config`, and compute `registered` from a known-role predicate instead of `roles.IsShipped` <!-- R2 R8 R12 R14 -->
- [x] T007 Make preset validation use known roles: give `presets.Editor` the registry (or a known-role predicate) and change `checkReferences` in `src/internal/presets/validate.go` to the `"x" is not a known role (known: …)` message; pass the registry from `src/cmd/gig/preset.go` <!-- R3 -->
- [x] T008 Update `src/internal/render/render.go`: `presetLabel` for `OriginHook` (`hook <name>` / `hook <name> (<source>)`), role label `shipped`/`registered`/`unregistered`; add `RoleList` and `HookList` renderers (aligned columns, header row) <!-- R4 R13 R15 -->

### Phase 3: Commands and wiring

- [x] T009 Load the registry and hooks in `loadContext` (`src/cmd/gig/who.go`) and pass them through `lookupRequest.resolve` (`src/cmd/gig/lookup.go`) so `who`, `start` and `run` share the hook stage; include registry/hook load warnings in output <!-- R2 R8 R12 -->
- [x] T010 Add `src/cmd/gig/role.go` (`roleCmd` group: `ls`, `add --by --about`, `rm --by`, all `--json`) and `src/cmd/gig/hook.go` (`hookCmd` group: `ls`, `add <name> -- <argv…>`, `rm`, all `--json`), thin over internal packages; register both in `src/cmd/gig/main.go` <!-- R4 R5 R6 R13 -->
- [x] T011 Update help text: root `Long` in `src/cmd/gig/main.go` (hooks and roles exist; model discovery not yet), preset order in `who`/`start`/`run` `Long` text; `Short`/`Long`/`Example` for every new command per `shll standards` (help standard) <!-- R16 --> <!-- rework: rewrap start/run Long help to ~80 cols; lookup.go uses the nameRule constant -->
- [x] T012 Run `cd src && go build ./... && go test ./...` (or `just test`) until green; commit implementation as `feat: …` commits <!-- R1 R2 R3 R4 R5 R6 R7 R8 R9 R10 R11 R12 R13 R14 R15 --> <!-- rework: re-run vet and tests after the fixes -->

### Phase 4: Docs

- [x] T013 Update `docs/site/skill.md` (gig hook, gig role, hook contract, `hook` layer, remove the not-yet line for hooks and roles), run `just sync-skill`, update `README.md` command list; re-run tests (skill-sync test); commit as `docs: …` <!-- R16 -->

## Execution Order

- T001–T003 are committed together, first, before any Phase 2 code (plan Rule 5, Constitution IX)
- T004 and T005 are independent; T006 depends on T005's result types; T007 depends on T004
- T009–T010 depend on T004–T008; T013 after T012

## Acceptance

### Functional Completeness

- [x] A-001 R1: `roles.d/<tool>.yaml` is read with the documented shape, and bad files/entries warn without failing a lookup
- [x] A-002 R2: shipped and registered roles report `registered: true` without warning; unknown roles still warn and resolve as workers
- [x] A-003 R3: preset writes accept registered role keys and refuse unknown ones with exit 1 and the "not a known role" message, writing nothing
- [x] A-004 R4: `gig role ls` human and JSON output match the documented columns and `{name, source, by, about}` shape, one entry per role
- [x] A-005 R5: `gig role add` is idempotent, writes only `roles.d/<tool>.yaml`, refuses shipped names (exit 1) and bad input (exit 2)
- [x] A-006 R6: `gig role rm` removes the pair, deletes an empty file, exits 1 for an unknown pair, and warns about presets still assigning a no-longer-known role
- [x] A-007 R7: `hooks.d/<name>.yaml` with `argv` is read fail-open
- [x] A-008 R8: preset selection order is flag → hooks → config → repo → claude; `--preset` starts no hook; first usable answer wins in name order
- [x] A-009 R13: `gig hook ls|add|rm` behave per the documented outputs, JSON shapes and exit codes

### Behavioral Correctness

- [x] A-010 R9: a hook receives the caller's environment, working directory and `{"role","cwd"}` on stdin, and is executed without a shell
- [x] A-011 R10: a hook exceeding 300 ms is killed (process group) and the lookup returns promptly with the timeout warning
- [x] A-012 R11: each classification row produces the documented result and warning text; empty output and empty `preset` produce no warning (re-review: `{"preset": null}` now warns as an invalid preset name, `src/internal/hooks/hooks.go:139-146`, covered by the `preset null` row in `TestRun_Classification`)
- [x] A-013 R12: `gig start` and `gig run` resolve through hooks exactly as `gig who`
- [x] A-014 R14: `sources` order is flag, hook, config, repo, preset, cli; the hook layer's name/detail/set follow the documented rules, including under `--preset`
- [x] A-015 R15: human `who` shows `hook <name> (<source>)` for a hook-selected preset and `shipped`/`registered`/`unregistered` for the role

### Scenario Coverage

- [x] A-016 R11: tests cover silent, non-zero, invalid JSON, missing binary, timeout, undefined preset, two hooks in order, and env/cwd/stdin receipt
- [x] A-017 R5: tests cover idempotent add, only-own-file writes, role valid in a preset after add and invalid after rm, and `role ls --json` with owners
- [x] A-018 R16: help-dump test lists `hook` and `role` with `ls`, `add`, `rm`; the skill-sync test passes

### Edge Cases & Error Handling

- [x] A-019 R10: a hook whose grandchild keeps stdout open still cannot hold the lookup past the limit (bounded by `WaitDelay`)
- [x] A-020 R11: over-long stdout (>64 KiB) and trailing data after the JSON object are treated as invalid output
- [x] A-021 R13: `gig hook add` with no argv after `--`, or with two positionals before `--`, exits 2; `--json` failures print the error envelope

### Code Quality

- [x] A-022 Pattern consistency: new commands follow the `xxxCmd()` constructor, `usageArgs`, `envelope.Usage` and `writeEnvelope` patterns; new loaders follow the fail-open style of `clis`/`presets`
- [x] A-023 No unnecessary duplication: atomic writes use `config.AtomicWrite`; argv quoting uses `render.QuoteArgv`; name checks use `roles.ValidName`
- [x] A-024 Readability: no function over ~50 lines without reason; timeouts, size caps and length limits are named constants, not magic numbers
- [x] A-025 Tests first: the `test:` commit with the failing tests precedes every implementation commit in `git log` (Constitution IX)
- [x] A-026 Thin commands: logic lives in `src/internal/`; `src/internal/resolve` spawns no processes (Constitution VIII, IV)

### Security

- [x] A-027 R9: hooks are exec'd from argv with no shell interpolation; hook stderr is not echoed and no environment values are printed

## Notes

- Check items as you review: `- [x]`
- All acceptance items must pass before `/fab-continue` (hydrate)
- If an item is not applicable, mark checked and prefix with **N/A**: `- [x] A-NNN **N/A**: {reason}`

## Deletion Candidates

- `src/internal/render/render.go` `CLIList` and `PresetList` — their hand-rolled width/padding code can now be expressed with the new `columns` helper (`render.go` `columns`), which `RoleList` and `HookList` already use
- `src/internal/presets/validate.go:98` and `src/internal/resolve/select.go:40` inline name-rule text — the new `nameRule` constant (`src/cmd/gig/role.go:18`) is a third copy of the same text; one exported constant in `internal/roles` next to `ValidName` would serve all three

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Requirements R1–R16 restate the intake's What Changes and its four user-confirmed answers without adding behavior | Intake is the authoritative design; plan co-gen derives, it does not invent | S:90 R:85 A:90 D:90 |
| 2 | Confident | A role removed by `rm` with presets still assigning it succeeds with a warning listing the user presets | Intake assumption 11; presets are the user's and must not be rewritten by a tool | S:65 R:85 A:75 D:70 |
| 3 | Confident | Existing tests asserting the five-layer `sources` and "is not a shipped role" text are updated in the `test:` commit to the new contract | The contract changes by design (memory reserved the hook slot); Test Integrity says tests follow the spec | S:70 R:85 A:80 D:75 |
| 4 | Confident | Timeout test bound is < 1.5 s for a `sleep 5` hook, leaving headroom over the 300 ms limit for build and CI jitter | Tests must be robust yet prove the limit is enforced, not the hook's own duration | S:55 R:90 A:75 D:70 |
| 5 | Confident | Process-group handling lives in a `_unix.go` file, mirroring `src/internal/launch/exec_unix.go` | Existing Unix-only exec split in the repo; gig targets Linux/macOS | S:60 R:90 A:80 D:75 |
| 6 | Confident | Hook files are read only on lookups (`lookupRequest.resolve`), not in `loadContext`; `preset`/`role`/`clis` commands never touch `hooks.d/` or warn about it | R8 and the intake say only `who`, `start`, `run` use hooks; this keeps malformed hook files from adding noise to unrelated commands | S:70 R:90 A:80 D:70 |
| 7 | Confident | `roles.Load` and `hooks.Load` return no error (a missing directory is empty; every read problem is a warning); `Resolve` takes a trailing `Deps{Known, Hooks}` struct and `resolve` imports `hooks` only for its answer types | Fail-open readers have no error to return; a struct keeps `Resolve`'s signature stable as inputs are added and keeps process spawning behind the `HookRunner` interface | S:55 R:85 A:75 D:65 |
| 8 | Confident | `gig role add`/`rm` over an existing `roles.d/<tool>.yaml` that cannot be parsed, or whose reading produced any warning (shipped/invalid names, unknown keys, non-mapping `roles`), fails (exit 1, `cannot update <path>: <first warning>; fix or remove the file first`), nothing written | A rewrite from what the reader kept would silently discard what it skipped; refusing is the safe reading of R5/R6 (widened in rework cycle 1) | S:60 R:85 A:75 D:70 |
| 9 | Confident | A hook counts as timed out when the 300 ms context expired and `Wait` returned an error; `cmd.WaitDelay` is 100 ms; a hook killed by a signal reports status 128+N | Matches R10 ("whole process group is killed and waiting for its pipes is bounded") with a margin that still returns well under the 1.5 s test bound | S:55 R:90 A:75 D:65 |
| 10 | Confident | A hook answer with `"preset": null` (or any non-string) is "invalid preset name"; only an absent key or `""` is silent | R11 lists "not a string" as invalid and "absent or empty" as silent; null is not a string | S:60 R:85 A:80 D:70 |
| 11 | Confident | "User presets still assign it" (R6) means user presets whose own `roles` contain the role, not ones that only inherit it through `extends` | The warning tells the user which files to edit; an inherited assignment lives in the parent, which is listed if it is a user preset | S:55 R:85 A:70 D:65 |
| 12 | Confident | `docs/site/skill.md` was condensed (preset file example, CLI-definitions section, JSON example) to fit the hook and role content under the 150-line budget | The skill standard caps bundles at 150 lines and a test enforces it; the dropped detail is still in `gig preset`/`gig clis` help | S:60 R:85 A:80 D:70 |
| 13 | Confident | The 128+signal exit status lives in a new `src/internal/proc` package (`ExitStatus(*os.ProcessState)`) used by `launch` and `hooks` | `launch` imports `resolve` imports `hooks`, so neither can import the other; a leaf package removes the duplicated convention | S:60 R:90 A:75 D:70 |

13 assumptions (1 certain, 12 confident, 0 tentative).
