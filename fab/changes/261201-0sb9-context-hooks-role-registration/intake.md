# Intake: Context hooks and role registration (plan step G4)

**Change**: 261201-0sb9-context-hooks-role-registration
**Created**: 2026-12-01

## Origin

> Execute step G4 (Context hooks and role registration) of the plan at
> /home/sahil/code/sahil87/gig/fab/plans/sahil/26-12-01-gig-first-cut.md. Read the whole plan first
> (Decisions and Rules bind you), then implement only the G4 Brief.
>
> After /fab-new creates the change, run `fab status set-base-branch <new-change> 261201-az12-gig-start-run`.

One-shot `/fab-new` from the operator queue (plan Rule 3, call 1: G1 → G2 → G3 → G4 → G5, each depending
on the one before). This change stacks on G3 (`261201-az12-gig-start-run`), so its base branch is G3's
branch, not `main`. The plan's **Decisions** table, **Reference: the contracts** section and **Rules for
the operator** bind this change; where a design study in `docs/wiki/` disagrees with the plan, the plan
wins. Only the **G4 Brief** is in scope: `gig models` (G5) is a later step, and the hexokit hook command
(`xk gig-context`, H1) is not part of this repo.

The plan has no listed open decision for G4. Four gaps were found at intake; all four were asked and
answered with the recommended option:

- **Empty hook output** (the Reference and the Brief disagree) → *Silent*. Follow the Reference: a hook
  that exits 0 with empty stdout (or answers with no/empty `preset`) has "nothing to say" and is skipped
  **without** a warning. Only a non-zero exit, invalid JSON, an invalid preset name, an undefined preset
  or a timeout warns. Reason: hexokit's hook (H1) prints nothing outside tmux by design, and a warning on
  every lookup outside tmux would be noise. The Brief's test bullet "a hook that prints nothing … is
  skipped with a warning" is read as "is skipped and the lookup succeeds from the next source"; the test
  for empty output asserts no warning.
- **Hook naming an undefined preset** → *Next hook*. Each hook is its own source: warn and try the next
  hook in name order, then `config.yaml`, the repo's `gig.yaml`, `claude`. This matches resolver step 2's
  "a name that is not defined is skipped with a warning, and the next source is tried". Rejected: ending
  the hook stage at the first answer even when its preset is undefined.
- **`gig role ls --json` with a role registered by several tools** → *One entry per role*:
  `{name, source: "shipped"|"registered", by: [<tool>…], about}`. Shipped roles carry `by: ["gig"]`. A
  role stays registered until every tool that registered it removes it. Rejected: one entry per
  (role, tool) pair.
- **`gig role add <shipped-role> --by <tool>`** → *Refuse, exit 1*: `"review" is a shipped role and
  cannot be registered`; nothing is written. Rejected: accepting it as a no-op.

## Why

G1–G3 answer "which CLI, model and effort plays this role here" and start the agent, but the only scopes
gig knows are the flag, the user's `config.yaml` and a repo's `gig.yaml`. The scope that matters most to
hexokit — "this tmux tab / group / workspace uses preset X" — has no way in. Today hexokit pushes it into
fab through `FAB_AGENT_PRESET`, only on tabs it spawns, so `fab agent` typed in a shell you opened
yourself ignores the group's preset (plan Problem 4). gig refuses environment overrides (Constitution VI,
toolkit config-home standard), so the plan's answer is the **context hook**: a registered command gig runs
on every lookup without `--preset`, which prints a preset name. H1 registers hexokit's `xk gig-context`
as such a hook; without G4 there is nothing for it to register with, and R1 would release a gig that
cannot follow a group's preset.

Likewise, gig ships four roles and lets tools register more (Constitution IV), but today `roles.IsShipped`
is the only notion of a known role: a preset cannot assign a role fab or hexokit uses unless it is one of
the four (`roles.<x>: "x" is not a shipped role`), and every lookup of such a role warns
`role "x" is not registered`. Role registration (`roles.d/<tool>.yaml`, `gig role add|rm|ls`) lets a tool
declare its roles once, makes them valid preset keys, and makes them resolve without a warning. H2's
preset editor lists "the four roles plus any registered ones" from `gig role ls --json`.

Why a command hook and not an environment variable or a file hexokit writes: the plan settles this
(Decisions: "No environment overrides", "Context hook"); a hook keeps gig neutral about its callers
(Constitution IV — gig knows nothing of tmux), and fail-open with a 300 ms limit keeps the resolve path
fast (Constitution III).

## What Changes

All code lives under `src/` (module `github.com/sahil87/gig`, Go, cobra). Commands are thin
`xxxCmd() *cobra.Command` constructors in `src/cmd/gig/` registered in `main.go`; logic lives in
`src/internal/` (Constitution VIII). Exit codes come from `src/internal/toolkit/exit.go`; usage errors are
`envelope.Usage(...)` (exit 2), every other error is operational (exit 1). Config root is
`config.Root()` = `$HOME/.config/gig` (fixed; `$XDG_CONFIG_HOME` never read). All file writes go through
the existing atomic-write helper in `src/internal/config/atomic.go`. Names of hooks, tools and roles use
`roles.ValidName` (`^[A-Za-z0-9_][A-Za-z0-9_-]{0,63}$`).

### 1. Role registration — `src/internal/roles` (+ a loader)

**File format** — `~/.config/gig/roles.d/<tool>.yaml`, one file per registering tool; the file name
(without `.yaml`) is the tool name:

```yaml
roles:
  operator: { about: "the operator chat" }   # about is optional
  triage: {}
```

- Keys under `roles` must pass the name rule and must not be a shipped role name. Any top-level key other
  than `roles`, or any per-role key other than `about`, is ignored with a warning.
- **Fail-open reading** (same posture as `clis/` and `presets/`): an unreadable or malformed file, a file
  whose name is not a valid tool name, or an invalid / shipped role key is skipped (the whole file or the
  one entry) with a warning, e.g. `roles.d/fab.yaml: "review" is a shipped role; ignored`. Reading never
  fails a lookup. A missing `roles.d/` is simply empty.
- `about` is one line, at most 256 characters (validated on `add`; on read, a longer/multi-line value is
  kept as-is — read is structural).

**Known roles.** Introduce a loaded registry (e.g. `roles.Registry` with `Load(root) (*Registry, error)`,
`Known(name) bool`, `IsRegistered(name) bool`, `Owners(name) []string`, `List() []Entry`, `Warnings
[]string`). "Known" = shipped ∪ registered. Replace the call sites that today mean "known role" — they
currently use `roles.IsShipped`:

- `src/internal/resolve/resolve.go:84` — `registered := roles.IsShipped(role)` becomes "known"; the
  `role "x" is not registered; resolving it as a worker` warning is emitted only for roles neither shipped
  nor registered. `result.registered` is `true` for shipped and registered roles.
- `src/internal/presets/validate.go:124` (`checkReferences`) — a preset write accepts role keys that are
  shipped **or registered**; the error becomes `roles.x: "x" is not a known role (known: session, worker,
  review, quick, <registered sorted>)` (exit 1, nothing written).
- `src/internal/presets/preset.go` `roleNames` display order is unchanged (shipped first, then the rest
  alphabetically) — `IsShipped` stays correct there.

Resolution of a registered role is otherwise identical to an unknown one: a registered role other than
`session` takes the preset's `roles.worker.cli` when it has none of its own, and the CLI definition's
`roles.worker` entry when the definition has no entry for it (plan "Unset roles"). Only the warning and
`registered` differ. No parent field, no strength scale.

**Commands** — new `src/cmd/gig/role.go`, group `gig role` (bare `gig role` prints help), every
subcommand accepts `--json`:

| Command | Does | Exit codes |
|---|---|---|
| `gig role ls [--json]` | List shipped and registered roles | 0; 1 (no `$HOME`); 2 |
| `gig role add <name> --by <tool> [--about <text>]` | Register `<name>` in `roles.d/<tool>.yaml`. Idempotent: re-adding an existing (name, tool) pair succeeds; a different `--about` replaces the stored one; the same input rewrites nothing | 0; 1; 2 |
| `gig role rm <name> --by <tool>` | Remove `<name>` from `roles.d/<tool>.yaml`; the file is deleted when its last role goes | 0; 1; 2 |

- `--by` is required on `add` and `rm` (missing → exit 2). An invalid role or tool name → exit 2. A
  multi-line or >256-char `--about` → exit 2.
- `add` of a shipped role name → exit 1, `"review" is a shipped role and cannot be registered`, nothing
  written.
- `add` writes **only** `roles.d/<tool>.yaml` (atomic replace); other tools' files are never touched.
- `rm` of a (name, tool) pair that is not registered → exit 1, `role "x" is not registered by "fab"`.
  `rm` of a shipped role → exit 1. `rm` succeeds even when user presets still assign the role; it then
  warns `role "x" is no longer known; user presets still assign it: a, b` (stderr and `warnings`) when the
  role is no longer registered by any tool. It does not edit presets.
- Human output: `add` prints `registered role "x" for "fab" (<path>)`; `rm` prints
  `removed role "x" for "fab"`. `ls` prints aligned `NAME`, `SOURCE`, `BY`, `ABOUT` columns under a header
  row, shipped roles first in shipped order (with their built-in descriptions as ABOUT: "who you talk
  to", "who does the work", "who checks the work", "who does the small stuff"), then registered roles
  alphabetically; `BY` is `gig` for shipped roles and the comma-joined sorted tools otherwise.
- JSON `result` (schema-1 envelope, no `sources`):
  - `ls`: array of `{name, source: "shipped"|"registered", by: [<tool>…], about}`. Shipped: `by: ["gig"]`.
    Registered: `by` sorted; `about` is the first non-empty `about` among its owners in tool-name order,
    `""` when none.
  - `add`: the role's `ls` entry after the write.
  - `rm`: `{name, by: "<tool>", removed: true}`.

### 2. Context hooks — new `src/internal/hooks`

**File format** — `~/.config/gig/hooks.d/<name>.yaml`, one hook per file, file name = hook name:

```yaml
argv: [xk, gig-context]
```

- `argv` must be a non-empty list of strings with a non-empty first element. Other keys are ignored with
  a warning. A malformed file or invalid hook name is skipped with a warning; reading never fails a
  lookup.

**Running hooks** (resolver step 2's hook stage) — only on a lookup with **no `--preset`**; with
`--preset`, no hook is run at all (not even started). Lookups are `gig who`, `gig start`, `gig run`; no
other command runs hooks (`gig preset ls`/`show`, `gig role`, `gig clis` do not).

1. Hooks run **sequentially in name order** (byte-wise sort of hook names), stopping at the first hook
   whose answer selects a defined preset.
2. Each hook: `exec` of `argv` directly (`exec.Command(argv[0], argv[1:]...)`, `PATH` lookup, **no
   shell**), with the caller's full environment (`os.Environ()`), the caller's working directory, and on
   stdin exactly one JSON object: `{"role": "<R>", "cwd": "<absolute working directory>"}` followed by a
   newline. `<R>` is the role as given (default `session`). Stderr of the hook is discarded.
3. **300 ms limit per hook** (a named constant, e.g. `hooks.Timeout = 300 * time.Millisecond`), measured
   from start. On expiry the hook is killed — kill its whole process group (`Setpgid` + kill `-pgid`) and
   set `cmd.WaitDelay` so a grandchild holding stdout open cannot block gig past the limit. stdout read is
   capped (e.g. 64 KiB; more is treated as invalid output).

4. **Interpreting the result** (first match wins):

   | Hook outcome | Result | Warning |
   |---|---|---|
   | Could not start (argv[0] not on `PATH`, not executable) | skipped | `hook "x" could not start: <err>; skipped` |
   | Timed out | skipped | `hook "x" took longer than 300ms; skipped` |
   | Non-zero exit | skipped | `hook "x" exited with status N; skipped` |
   | Exit 0, stdout empty or only whitespace | nothing to say | **none** |
   | stdout not one JSON object (invalid JSON, non-object, trailing data, too long) | skipped | `hook "x" printed invalid output; skipped` |
   | Object with `preset` absent or `""` | nothing to say | **none** |
   | `preset` not a string, or fails the name rule | skipped | `hook "x" answered an invalid preset name; skipped` |
   | `preset` names a preset that is not defined/usable | skipped, **next hook tried** | `hook "x" names preset "p", which is not defined; skipped` |
   | `preset` names a usable preset | **answer — wins; no further hooks run** | none |

   Unknown keys in the answer object are ignored. `source` is optional free text (one line; truncated to
   a sane length, e.g. 200 chars, newlines replaced) carried into `sources` and the human display.
5. If no hook answers, step 2 continues with `config.yaml`, the nearest `gig.yaml`, then `claude`, as
   today. Hook warnings precede config/repo skip warnings in the output.
6. **No cache** (plan Decisions): hooks run on every lookup without `--preset`.

**Placement.** The hook stage is a new input to `selectPreset` in `src/internal/resolve/select.go`
(order: flag → hook → config → repo → built-in). To keep `internal/resolve` free of process spawning in
its unit tests, pass hook results in through an interface/func (e.g. a `HookRunner` that, given role and
cwd and a "is this preset usable" predicate, returns the winning answer plus the warnings) — the cmd
layer (`src/cmd/gig/lookup.go` / `who.go` `loadContext`) wires the real runner built from `hooks.d/`. Add
`OriginHook = "hook"` alongside `OriginFlag/Config/Repo/Builtin`, and carry the hook name and its
`source` text in `Origin` (e.g. `PresetHook`, `PresetDetail`) for the human renderer.


**Commands** — new `src/cmd/gig/hook.go`, group `gig hook` (bare prints help), every subcommand accepts
`--json`:

| Command | Does | Exit codes |
|---|---|---|
| `gig hook ls [--json]` | List hooks in name (= run) order | 0; 1 (no `$HOME`); 2 |
| `gig hook add <name> -- <argv…>` | Write `hooks.d/<name>.yaml`; replaces a hook of the same name | 0; 1; 2 |
| `gig hook rm <name>` | Delete `hooks.d/<name>.yaml` | 0; 1; 2 |

- `add`: exactly one positional before `--` (the name) and at least one argument after it; otherwise
  exit 2. Invalid name → exit 2. Everything after `--` is stored verbatim (flags such as `-x` after `--`
  are argv, not gig flags). `add` does not check that `argv[0]` exists (a missing binary surfaces as a
  warning at lookup time). Atomic write.
- `rm` of a hook that does not exist → exit 1, `hook "x" does not exist`.
- Human output: `add` prints `saved hook "x" (<path>)`; `rm` prints `removed hook "x"`; `ls` prints
  aligned `NAME`, `COMMAND` columns under a header row, COMMAND the shell-quoted argv (reuse the quoting
  `gig who` already uses for its `start`/`run` lines).
- JSON `result`: `ls` → array of `{name, argv, path}`; `add` → `{name, argv, path}`; `rm` →
  `{name, removed: true}`. Skipped-file warnings go to stderr and `warnings`.

### 3. `sources` and `gig who` output

**JSON** — a `hook` layer is added **between `flag` and `config`**, always present (per the existing
memory decision "Every layer is always present", which already reserved this slot):

```json
{ "layer": "hook", "name": "hexokit", "detail": "group hexokit", "set": { "preset": "claude-codex" } }
```

- `name`: the hook whose answer won; when no hook won but at least one named an undefined preset, the
  first such hook (and `set` shows the name it gave — mirroring how `config`/`repo` still show a skipped
  name); omitted when neither.
- `detail`: the answer's `source` text; omitted when empty/absent.
- `set`: `{preset: <name>}` as described, else `{}`. With `--preset`, hooks are not run and the layer is
  `{"layer": "hook", "set": {}}`.
- `Source` struct in `src/internal/resolve/resolve.go` gains `Detail string \`json:"detail,omitempty"\``.
- Full order is now `flag`, `hook`, `config`, `repo`, `preset`, `cli`. `result.preset` names the hook's
  preset when a hook won.

**Human `gig who`** — the `preset` row's source label for a hook win is `hook <name>` or, with a
`source` text, `hook <name> (<source>)`, e.g.:

```
role     worker         shipped
preset   claude-codex   hook hexokit (group hexokit)
cli      codex          preset claude-codex
```

The `role` row's label becomes `shipped`, `registered` (shipped/registered roles) or `unregistered`
(today: `shipped` | `unregistered`). The renderer is `src/internal/render/render.go` (`presetLabel`,
role label).

### 4. Help, docs and memory (plan Rule 7)

- Root `Long` help in `src/cmd/gig/main.go` drops "context hooks … are not implemented yet" (keeps "model
  discovery is not implemented yet") and mentions `hook` and `role`. Register `hookCmd()` and `roleCmd()`
  in `root.AddCommand`. Each new command has `Short`, `Long`, `Example` per the toolkit help standard
  (`shll standards`).
- `docs/site/skill.md`: describe `gig hook` and `gig role`, the hook contract (stdin, stdout, 300 ms,
  silent on empty, fail-open) and the `hook` layer in `sources`; remove the "context hooks, role
  registration … do not exist yet" line (line 8) while keeping `models` as not-yet. Then `just
  sync-skill` (the test that `src/cmd/gig/skill.md` equals `docs/site/skill.md` must pass).
- `README.md`: the same command additions.
- Help-dump expectations (`src/cmd/gig/main_test.go`, the help-dump test): the tree now lists `hook`
  (`ls`, `add`, `rm`) and `role` (`ls`, `add`, `rm`).
- Memory updates (hydrate): see Affected Memory.

### 5. Tests (plan Rules 5–6; Constitution IX)

Tests first, **committed separately and first** with a message starting `test:`; implementation follows
in later commits. Command tests build the binary and assert stdout, stderr and the exit code with `$HOME`
at a temp dir (the existing `run`/`runEnv` helpers in `src/cmd/gig/main_test.go`); no test touches the
real `~/.config/gig/`. Fake hooks are small `#!/bin/sh` scripts in a temp dir, written into
`hooks.d/<name>.yaml` with an absolute argv or put on `PATH`; they record their stdin, env and `pwd` to
files the test reads.

Behavior to test (the Brief's minimum, made concrete):

- A hook that answers `{"preset":"claude-codex","source":"group g"}` sets the preset: `gig who worker
  --json` has `result.preset == "claude-codex"`, cli `codex`, and `sources[1]` is
  `{layer: hook, name: <hook>, detail: "group g", set: {preset: claude-codex}}`; human `who` shows
  `hook <name> (group g)`.
- `--preset claude` skips hooks entirely: the hook's marker file is never created, and the hook layer is
  `{layer: hook, set: {}}`.
- Skipped hooks, each followed by a successful lookup from the next source (`config.yaml` naming `codex`):
  exits 0 with empty output → **no warning**; exits 1 → warning; prints `not json` → warning; sleeps 2 s
  → warning, and the whole `gig who` returns in well under 2 s (assert < ~1 s); argv[0] missing →
  warning.
- Two hooks `a` and `b`: both answering → `a` wins and `b` never runs (marker file absent); `a` silent →
  `b` wins; `a` names undefined preset → warning and `b` wins.
- The hook receives the caller's environment (a test env var visible), the caller's working directory
  (`pwd` equals the test's cwd) and `{"role":"review","cwd":"<cwd>"}` on stdin for `gig who review`.
- A hook naming an undefined preset with no other hook → warning, falls through to `config.yaml`/`claude`;
  `sources` hook layer still shows that name.
- Hooks also apply to `gig start` / `gig run` (one test with the G3 fake-agent setup: the hook's preset
  picks the CLI that is launched).
- `gig hook add|ls|rm`: add writes the file and `ls --json` lists `{name, argv, path}` in name order; add
  of an existing name replaces it; rm deletes; rm of a missing hook exits 1; bad name / missing `--` argv
  exits 2; `--json` errors print the error envelope.
- `gig role add x --by fab` is idempotent (twice → same file bytes, exit 0), writes only
  `roles.d/fab.yaml` (other tool files untouched), and makes `x` valid in `gig preset set p x.cli codex`
  (which fails with exit 1 before the add); `gig who x` then has `registered: true` and no warning.
- `gig role rm x --by fab` removes it (the preset write is refused again; `who x` warns again); rm of an
  unregistered pair exits 1; rm leaving presets that use the role warns.
- `gig role ls --json` lists the four shipped roles (`source: shipped`, `by: ["gig"]`) then registered
  ones with `by` sorted, including a role registered by two tools appearing once with both owners.
- `gig role add review --by fab` exits 1 and writes nothing; invalid names and missing `--by` exit 2.
- A malformed `roles.d/` or `hooks.d/` file warns and does not fail `gig who`.
- Unit tests in `internal/hooks` (outcome classification table above, timeout kills the process group)
  and `internal/roles` (registry load, fail-open read, known/owners).

## Affected Memory

- `resolution/roles-and-resolver`: (modify) Shipped roles requirement becomes shipped + registered roles;
  unknown-role warning only for unregistered names; preset selection gains the hook stage between
  `--preset` and `config.yaml`; config root lists `roles.d/` and `hooks.d/`.
- `resolution/context-hooks`: (new) The hook file format, run contract (argv/no shell, env, cwd, stdin
  JSON, 300 ms, process-group kill), the outcome table, silent-on-empty, next-hook-on-undefined, no cache,
  `--preset` skips hooks; design decisions for the four intake answers.
- `resolution/role-registration`: (new) `roles.d/<tool>.yaml` format, fail-open read, known = shipped ∪
  registered, multi-owner semantics, shipped names refused, effect on preset validation and on
  `registered`.
- `resolution/presets`: (modify) Write validation: role keys are shipped or registered roles.
- `cli/commands`: (modify) `gig hook` and `gig role` command groups, human outputs, exit codes; `gig who`
  human labels (`hook <name> (<source>)`, `registered`).
- `cli/json-envelope`: (modify) Sources gain the always-present `hook` layer with `name`/`detail`/`set`
  between `flag` and `config` (replacing "No `hook` layer is emitted"); `gig hook` and `gig role` results.

## Impact

- **New packages**: `src/internal/hooks/` (load `hooks.d/`, run with timeout, classify answers, write
  helpers for add/rm); role registry in `src/internal/roles/` (load `roles.d/`, write helpers).
- **Modified**: `src/internal/resolve/select.go` (hook stage, `OriginHook`), `resolve.go` (`registered`
  via the registry, `Source.Detail`, hook layer in `sources`), `src/internal/presets/validate.go`
  (`checkReferences` uses known roles — the presets `Editor` needs the registry), `src/internal/render/render.go`
  (preset and role labels), `src/cmd/gig/lookup.go` / `who.go` (`loadContext` loads roles and hooks),
  `src/cmd/gig/preset.go` (pass the registry into the editor), `src/cmd/gig/main.go` (register commands,
  help text).
- **New commands**: `src/cmd/gig/hook.go`, `src/cmd/gig/role.go` + their `_test.go` files.
- **Docs**: `docs/site/skill.md` → `src/cmd/gig/skill.md` (`just sync-skill`), `README.md`,
  `docs/memory/**`.
- **No new dependencies** (stdlib `os/exec`, `syscall`, `context`/timers; existing YAML and cobra).
- **Consumers**: H1 (`gig hook add hexokit -- xk gig-context`, the hook protocol), H2 (`gig role ls
  --json`), F1 (reads `sources` — the new `hook` layer is additive under schema 1).
- **Platform**: process-group kill uses `syscall.SysProcAttr{Setpgid: true}`; gig already has a Unix-only
  exec path (`src/internal/launch/exec_unix.go`), so a `_unix.go` split for the kill is consistent.

## Open Questions

- None blocking. Implementation details left to apply (recorded as assumptions below): the exact
  `about`/`source` length caps, the stdout read cap, and whether the hook runner interface lives in
  `resolve` or `hooks`.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Scope is the G4 Brief only: `hooks.d/` + `gig hook ls/add/rm` + resolver hook stage; `roles.d/` + `gig role ls/add/rm`; registered roles valid in presets. No `gig models`, no hexokit code | Plan Rule 2 and the user's instruction "implement only the G4 Brief" | S:95 R:85 A:95 D:95 |
| 2 | Certain | Hook contract: argv exec with no shell, caller env and cwd, `{"role","cwd"}` JSON on stdin, `{"preset","source"}` answer, 300 ms limit, name order, first answer wins, no cache, `--preset` skips hooks entirely | Plan Decisions "Context hook" and Reference § The context hook, verbatim | S:95 R:80 A:95 D:90 |
| 3 | Certain | Empty stdout (or absent/empty `preset`) is "nothing to say" and is skipped silently; non-zero exit, invalid JSON, invalid name, undefined preset and timeout warn | Asked — user chose Silent (Reference over the Brief's test wording); H1's hook is silent outside tmux | S:90 R:85 A:90 D:85 |
| 4 | Certain | A hook naming an undefined preset warns and the next hook is tried, then config/repo/claude | Asked — user chose Next hook; matches resolver step 2 "the next source is tried" | S:90 R:85 A:90 D:85 |
| 5 | Certain | `gig role ls --json`: one entry per role `{name, source, by: [tools], about}`; shipped `by: ["gig"]`; a role stays registered until every owner removes it | Asked — user chose One entry per role | S:90 R:75 A:90 D:85 |
| 6 | Certain | `gig role add <shipped> --by <tool>` exits 1 and writes nothing | Asked — user chose Refuse | S:90 R:85 A:90 D:85 |
| 7 | Certain | `sources` gains an always-present `hook` layer between `flag` and `config`, with `name`, `detail` (the `source` text) and `set` | Plan's JSON envelope example plus memory decision "Every layer is always present" which reserved the slot | S:90 R:70 A:90 D:85 |
| 8 | Certain | Tests first, committed separately with a `test:` message; command tests run the built binary with a temp `$HOME`; docs/skill/README/help-dump/memory updated in the same change | Plan Rules 5–7, Constitution VIII and IX | S:95 R:80 A:95 D:95 |
| 9 | Confident | Hooks run sequentially, each with its own 300 ms limit; on timeout the whole process group is killed and `WaitDelay` bounds pipe draining | "runs each hook in name order" (sequential); Constitution III requires a slow hook not to block — process-group kill is the standard way to guarantee it | S:70 R:80 A:80 D:75 |
| 10 | Confident | `roles.d/<tool>.yaml` is `roles: { <name>: { about?: <text> } }`; read is fail-open per file and per entry, like `clis/` and `presets/` | Plan names the path but not the shape; a map keyed by role mirrors `presets/` and `clis/` YAML and makes `add` idempotent; fail-open read follows Constitution III and existing loaders | S:60 R:75 A:75 D:70 |
| 11 | Confident | `role rm` of an unregistered (name, tool) pair exits 1; `hook rm` of a missing hook exits 1; `role rm` succeeds when presets still use the role and warns, never editing presets | Mirrors `gig preset rm` of an unknown preset (exit 1); presets belong to the user, not the registering tool, so rm must not rewrite or block on them | S:60 R:80 A:70 D:65 |
| 12 | Confident | Human labels: `who` preset row `hook <name> (<source>)`; role row `shipped` / `registered` / `unregistered`; `hook ls` NAME/COMMAND; `role ls` NAME/SOURCE/BY/ABOUT; confirmation lines `saved hook…`, `registered role…` | Follows the existing `who`, `clis` and `preset` human layouts and confirmation-line style in docs/memory/cli/commands.md | S:55 R:90 A:75 D:65 |
| 13 | Certain | Only `who`, `start` and `run` run hooks; `preset ls/show`, `role`, `clis` never do | Hooks are resolver step 2; the plan scopes them to "every lookup that has no `--preset`" | S:75 R:85 A:85 D:80 |
| 14 | Confident | `hook add` does not check that argv[0] exists; a missing binary is a lookup-time warning | Fail-open resolve path; H1 may register before PATH is final; a check would make `add` depend on the caller's PATH | S:55 R:90 A:70 D:65 |
| 15 | Confident | Caps: hook stdout read ≤ 64 KiB, `source` text truncated to ~200 chars with newlines replaced, `about` ≤ 256 chars one line (refused on `add` with exit 2) | Not in the plan; bounded values keep `sources`/human output sane. Exact numbers are arbitrary and easy to change | S:35 R:90 A:55 D:50 |
| 16 | Confident | The resolver takes hook results through an injected runner interface so `internal/resolve` unit tests need no processes; the cmd layer wires the real `hooks.d/` runner | Code-organization choice consistent with Constitution VIII (logic in internal, thin commands); alternatives (resolve calling `hooks` directly) also work | S:40 R:85 A:60 D:50 |

16 assumptions (9 certain, 7 confident, 0 tentative, 0 unresolved).
