# Intake: The roster — `gig who --all`, and a bare `gig` prints it

**Change**: 261203-x93w-roster-who-all-bare-gig
**Created**: 2026-12-03

## Origin

> Execute step U1 (The roster: `gig who --all`, and bare `gig` prints it) of the plan at
> /home/sahil/code/sahil87/gig/fab/plans/sahil/26-12-03-gig-quality-of-life.md. Read the whole plan
> first (Decisions and Rules bind you), then implement only the U1 Brief.

One-shot `/fab-new` from the operator queue, in a fresh worktree off `main` (`f06714c`). No prior
conversation: every decision below comes from the plan, the code on `main`, the toolkit standards, or
is a graded assumption.

The plan file is on gig's `main` (commit `f06714c`, `docs: gig usability study and the quality-of-life
plan (#11)`), so Rule 1 is met. **Downstream agents MUST read the plan before planning**:
`/home/sahil/code/sahil87/gig/fab/plans/sahil/26-12-03-gig-quality-of-life.md`. Its sections
"Decisions", "Reference: the contracts → The roster", "Rules for the operator" and "Briefs → U1" bind
this change. This intake restates what U1 needs; where the two differ, the plan wins.

Scope is U1 only. U2 to U9 (near-miss names, `gig <role>` shorthand, short flags, completion, effort
checks, `gig doctor`, bounded `gig models`, `gig preset edit`) and D1 (docs catch-up) are separate
changes and MUST NOT be started here.

## Why

A person at a terminal has no whole-roster view. Seeing who plays every role in the current directory
takes four calls (`gig who session`, `gig who worker`, `gig who review`, `gig who quick`), plus one
per registered role, and each prints eight lines about one role. A bare `gig` prints cobra help, which
answers "what commands exist" and not the question the tool is for: "who plays what, here, and which
preset decided it".

If this is not fixed, the roster stays a thing only tools can assemble (hexokit's settings page does it
with one `gig who <role> --preset <name>` per role), and the rest of the quality-of-life plan has no
base: U2 to U9 each build on U1 (the role shorthand in U3 relies on a bare `gig` already being the
roster rather than help; `gig doctor` in U7 reads "the roster here").

The approach is the plan's decision, not open at intake: one new flag on the existing lookup command
(`gig who --all`) and the same output for a bare `gig`. It reuses the per-role resolution unchanged, so
a roster row can never disagree with `gig who <role>`. A separate `gig roster` command was not chosen:
`who` is already "the decision for a role", and `--all` is that for every role.

## What Changes

### 1. `gig who --all [--preset P] [--json]`

A new boolean flag `--all` on `gig who` (`src/cmd/gig/who.go`).

- One row per known role: the four shipped roles in shipped order (`session`, `worker`, `review`,
  `quick`), then the registered roles by name. This is exactly `roles.Registry.List()` order
  (`src/internal/roles/registry.go:221`).
- Each role is resolved **exactly** as `gig who <role>` resolves it: the existing `resolve.Resolve`
  with the same flags, context hooks included. A hook that answers differently per role therefore
  shows a different preset on that row. With `--preset` no hook runs (existing rule in
  `resolve.Deps.runHooks`).
- The context (`loadContext()`: config root, cwd, CLI definitions, presets, role registry) and the
  hook set (`hooks.Load(ctx.root)`) are loaded **once**, not once per role. Today
  `lookupRequest.resolve` in `src/cmd/gig/lookup.go` loads both and resolves one role; it needs
  splitting so the single-role path and the roster share the load and the per-role step.
- Roles are resolved one after another (see Assumptions 5). A hook is asked once per role.
- `--all` together with a positional role, `--cli`, `--model` or `--effort` is a usage error (exit 2):
  those describe one launch. `--all` with `--preset` and/or `--json` is allowed.
- Any role that fails to resolve fails the whole command with that role's error, as `gig who <role>`
  would (for example an undefined `--preset` is exit 1 with today's `presets.Set.UnknownError`
  message; with `--json` the error envelope is printed by the existing `report()` path in `main.go`).
- Every role in the roster is known by construction, so the "role is not registered; resolving it as a
  worker" warning cannot appear.

**Human form.** Aligned columns under a header row, three spaces between columns (`columnGap` in
`src/internal/render/render.go`), `-` for an empty model or effort. `SOURCE` is the label `gig who`
prints on its `preset` line (`presetLabel(d.Origin)` in `render.go`: `--preset`, `hook <name>` or
`hook <name> (<source>)`, `config`, `repo <path>`, `built-in`). The plan's example:

```
ROLE      CLI      MODEL                                 EFFORT   PRESET             SOURCE
session   claude   claude-fable-5-2                      high     fable-codex-kimi   hook hexokit (group infra)
worker    codex    gpt-6.2-sol                           xhigh    fable-codex-kimi   hook hexokit (group infra)
review    codex    gpt-6.2-astra                         xhigh    fable-codex-kimi   hook hexokit (group infra)
quick     kimi     openrouter/moonshotai/kimi-k3.1-pro   -        fable-codex-kimi   hook hexokit (group infra)
```

On an empty config root (shipped `claude` preset, shipped `claude` definition: `session` opus/high,
`worker` sonnet/high, `review` opus/high, `quick` sonnet/medium) the expected output is:

```
ROLE      CLI      MODEL    EFFORT   PRESET   SOURCE
session   claude   opus     high     claude   built-in
worker    claude   sonnet   high     claude   built-in
review    claude   opus     high     claude   built-in
quick     claude   sonnet   medium   claude   built-in
```

A new renderer in `src/internal/render` (for example `render.Roster(decisions []resolve.Decision)
string`) builds it. The existing unexported `columns(header, rows)` helper already lays out a header
and rows with every column but the last padded to its widest cell plus `columnGap` and trailing
whitespace trimmed; `RoleList`, `HookList` and `Models` use it. `orDash` and `presetLabel` already
exist. No new layout code is needed.

**JSON form.** `--json` prints one schema-1 success envelope:

- `result` is an **array** with one entry per role, in the same order as the human rows.
- Each entry is the `gig who` result for that role (`role`, `registered`, `preset`, `cli`, `model`,
  `effort`, `command`, `env`, `can`, `skill_prefix`) **plus** `sources`: that role's own sources array
  (the six layers `flag`, `hook`, `config`, `repo`, `preset`, `cli`, as `gig who <role> --json` prints
  them).
- The envelope has **no** top-level `sources` (`envelope.Success(result, nil, warnings)` already
  omits it: the field is `omitempty` on a nil `any`).
- `warnings` is the union across roles with duplicates removed, in order of first appearance. Loading
  warnings (definitions, presets, roles, hook files) come first, once, then each role's resolve
  warnings in roster order.
- An entry equals `gig who <role> --json`'s `result` and `sources` for the same inputs. A test asserts
  this field for field.

A new payload type carries the entry: the existing `resolve.Decision` fields flattened, plus
`sources`. A struct embedding `resolve.Decision` with `Sources []resolve.Source \`json:"sources"\``
marshals to exactly that. Schema stays 1. No existing field of `gig who <role> --json` changes name,
type or meaning (plan Rule 8); the array form exists only under the new `--all` flag.

Sketch of one entry (abridged):

```json
{
  "schema": 1,
  "result": [
    {
      "role": "session", "registered": true, "preset": "claude", "cli": "claude",
      "model": "opus", "effort": "high",
      "command": {"start": ["claude", "..."], "run": ["claude", "-p", "..."], "prompt": "stdin"},
      "env": {}, "can": {"run": true, "effort": ["low", "medium", "high", "xhigh", "max"], "resume": false, "native": true},
      "skill_prefix": "/",
      "sources": [{"layer": "flag", "set": {}}, {"layer": "hook", "set": {}}, "..."]
    }
  ],
  "warnings": []
}
```

### 2. A bare `gig` prints the roster

`runRoot` in `src/cmd/gig/main.go` today returns `cmd.Help()` when there are no arguments. It changes
to:

- With no arguments: run the roster (the same code path as `gig who --all` with no flags, human form)
  and then print exactly one line on **stderr**:

  ```
  gig <role> starts one; gig preset use <name> changes the default; gig -h lists commands
  ```

  The hint text is the plan's, verbatim, even though `gig <role>` only starts working in U3. It is
  help text on stderr, not the skill page; plan Rule 9's "never describes a command that does not
  exist yet" binds `docs/site/skill.md` and is honored there (see section 4).
- Stdout is byte-for-byte what `gig who --all` prints for the same directory and config. Exit 0.
- It accepts no flags beyond `-h` and `-v` (cobra's help and version flags on the root). The root
  defines no other flag, so `gig --json` or `gig --preset x` remain usage errors (exit 2) through the
  existing `SetFlagErrorFunc` path. No root flag is added.
- A stray argument is still `unknown command "<name>" for "gig"`, exit 2 (unchanged; U2 and U3 extend
  it).
- `gig -h`, `gig --help` and `gig help` print help as today.
- Failures are the roster's: for example no `$HOME` is exit 1 with the existing message. Warnings go
  to stderr as `warning: <text>` like any lookup.
- The root `Long` text says what a bare `gig` does (for example: "With no command, gig prints the
  roster for the current directory: every role, who plays it, and which preset decided it (the same as
  gig who --all)."). The root has no examples block today; adding `gig` and `gig who --all` examples
  is welcome if it fits the help layout (summary first, examples after flags).

A bare `gig` now runs context hooks (it resolves each role as `gig who <role>` does). That follows
from "prints exactly what `gig who --all` prints" and is recorded in memory (section 5).

### 3. Help text for `gig who`

`gig who` help (`Use`, `Long`, `Example` in `who.go`) documents `--all`: that it lists every known
role, that it combines only with `--preset` and `--json`, and an example line `gig who --all`. The
`--all` flag carries a usage string. The exit-code line in `Long` still holds (0 / 1 / 2).

The help-dump tree is unchanged in shape: no command is added, only the `text` of the root and of
`who` changes, and the existing help-dump test compares against the real `-h` output.

### 4. Docs with the code (plan Rule 9)

- `docs/site/skill.md`, then `just sync-skill` (copies to `src/cmd/gig/skill.md`; a test fails if the
  two differ). Add the roster: `gig who --all [--preset P] [--json]`, that a bare `gig` prints the same
  table, and the JSON shape (`result` an array of `gig who` results each with its own `sources`; no
  top-level `sources`). **The page is at exactly 150 lines and the budget is 150**
  (`TestSkill_StaysWithinTheLineBudget` in `src/cmd/gig/main_test.go`; the skill standard's hard cap),
  so the addition has to be paid for by tightening existing text, not by growing the page. Do not
  mention `gig <role>` there: it does not exist until U3.
- `README.md`: the Commands block gains `gig` (the roster here) and `gig who --all`; the "What it
  owns" lookup bullet may mention the roster. Leave the "There is no release yet" / "Once there is a
  release" wording alone: that is D1's edit and touching it here invites a merge conflict.
- Help text and help-dump expectations as in sections 2 and 3.
- Memory files: see Affected Memory. Hydrate writes them; the apply stage only needs to know the
  requirement "A bare `gig` prints help" in `docs/memory/cli/commands.md` (`### Requirement: Unknown
  subcommand`) is replaced by this change.

### 5. Tests, first and through the binary (Constitution IX, VIII; plan Rules 4 and 5)

The failing tests are written **before** the code and committed **separately, first**, with a message
starting `test:`. Review rejects the change if tests arrive in the same commit as the code they cover
or if a listed behavior has no test. `fab/project/code-quality.md` still says `test-alongside`; that
is a known stale line D1 fixes, and Constitution IX plus plan Rule 4 override it here.

Tests run the built binary (`runEnv`, `opts` in `src/cmd/gig/main_test.go`) with `$HOME` at a
temporary directory; no test reads or writes the real `~/.config/gig/` or `~/.local/state/gig/`. The
hook fixture in `src/cmd/gig/hook_test.go` (`newHookFixture`, `script`, `register`, `answering`,
`recorded`) provides fake hooks that record their runs and their stdin (`stdin-<name>` holds the
`{"role","cwd"}` request, overwritten per run; counting runs needs a script body that appends a line
per run).

Minimum set (the Brief's "Behavior to test"):

1. `gig who --all` on an empty config root lists `session`, `worker`, `review`, `quick` in that order
   with the `claude` models and efforts, `PRESET` `claude`, `SOURCE` `built-in` (the second table in
   section 1).
2. A registered role appears after the shipped four; two registered roles are in name order.
3. `--preset claude-codex` shows `codex` on worker, review and quick, `SOURCE` `--preset`, and starts
   no hook (a registered fake hook records no run).
4. A hook that names a different preset for `review` than for the other roles gives that row its own
   `PRESET` and `SOURCE`; the hook is started once per role (four runs for four roles).
5. `--all` with a role, with `--cli`, with `--model` and with `--effort` each exit 2 (and print the
   usage error envelope with `--json`).
6. `--json`: `result` is an array in the same order; each entry carries the `gig who` fields and its
   own `sources`; the envelope has no top-level `sources` key; an entry equals `gig who <role>
   --json`'s `result` and `sources` for the same inputs. Per plan Rule 8, also assert that
   `gig who <role> --json` still carries every field it carried before (the existing
   `TestWho_EnvelopeShape` covers this and must keep passing unchanged).
7. An undefined `--preset` exits 1 with today's message; with `--json` the error envelope.
8. A bare `gig` prints the same stdout as `gig who --all`, the hint line on stderr, exit 0. `gig -h`
   still prints help (`Available Commands`).

Also to update or add:

- `TestUnknownCommandIsUsageError` in `src/cmd/gig/who_test.go:572` asserts "A bare `gig` still prints
  help and succeeds" (`Available Commands` on stdout). That assertion is replaced by the bare-roster
  test; the rest of the test stays.
- A unit test for the new renderer in `src/internal/render/render_test.go` (alignment, `-` for empty
  model and effort, no trailing whitespace).
- A test that the root help text states what a bare `gig` does, and that `gig who -h` documents
  `--all`, in the style of `TestRootHelp_ListsModels`; a skill-page test that the page describes the
  roster, in the style of `TestSkillPage_DescribesModels`.
- Warnings: a config that produces one loading warning (for example a broken user preset file) yields
  that warning once in `warnings` and once on stderr, not once per role.

### 6. Standards check (plan Rule 6) — result: no conflict

Read on 2026-12-03 with `shll standards <name>`: `principles`, `help-dump`, `skill`,
`readme-extraction`.

| Standard | What it asks of this change | Result |
|---|---|---|
| principles №1 non-interactive | no prompt | met: the roster never prompts |
| principles №2 stdout data, stderr diagnostics; stable versioned JSON, new fields optional | roster on stdout, hint and warnings on stderr; `--json` offered; schema stays 1, nothing existing reshaped | met |
| principles №3 help is a contract | summary first, examples after flags; help-dump walks the tree | met: no command added; root and `who` text change and are captured verbatim |
| principles №4 exit codes 0/1/2 | usage errors 2, operational 1 | met |
| principles №5 read or write clear from name and help | a bare `gig` and `gig who --all` are reads; the root `Long` says so | met. They run the user's registered context hooks, exactly as `gig who` already does |
| principles №6 stateless | computed from files, flags, environment per call | met |
| principles №8 graceful degradation | a failing hook is skipped with a warning | met (existing hook behavior) |
| principles №9 bounded output | one row per known role | met; the same bound as `gig role ls` |
| help-dump | hidden `help-dump` emits the tree; a test pins it | unchanged shape; existing test keeps passing |
| skill | `docs/site/skill.md` ≤150 lines, static, byte-identical to the embedded copy | a **constraint**, not a conflict: the page is at 150/150, so the roster text replaces or tightens existing lines |
| readme-extraction | README head/tail structure, absolute links out of the published set, command and flag accuracy | met: only lines inside the Commands code block and prose bullets change; `--all` exists in the same release |

Nothing in the standards says a bare invocation must print help.

### 7. Consumer check (plan Rule 7) — result: no caller breaks

Searched `main` of both repos on 2026-12-03 for a bare `gig` and for any dependency on `gig who`
output that this change touches.

- **fab-kit** (`/home/sahil/code/sahil87/fab-kit`, `main` at `9cf118ae`): the only exec site is
  `src/go/fab/internal/gig/gig.go:214` (`exec.Command(Binary, args...)`), and its only argv is
  `who <role> [--cli|--model|--effort …] --json` (`gig.go:197`). No bare `gig`. Every other match is
  prose in error messages, docs and skill text naming `gig preset`, `gig clis show`, `gig start`.
- **hexokit** (`/home/sahil/code/sahil87/hexokit`, `main` at `a014b499`):
  `app/backend/internal/riff/gig.go` runs `who <role> [--preset P] --json`, `role ls --json`,
  `hook ls --json`, `hook add … --`, `hook rm`, `preset ls --json`;
  `app/backend/internal/gigsettings/client.go` runs `clis`, `models`, `who <role> --preset <name>` and
  the `preset` verbs, all with `--json`. Every call passes a subcommand. No bare `gig`, and nothing
  parses `gig who` human output.

U1 changes no existing command's output or exit code except the bare `gig` (help → roster, both exit
0). `gig who <role>` in both forms is untouched. No caller depends on a bare `gig`.

### 8. Measured: the cost of asking hooks once per role

The plan's first U1 open decision asks whether to resolve roles in sequence, given a hook is asked
once per role. Measured on the authoring machine on 2026-12-03 with the installed `gig v0.2.0` and the
real `hexokit` hook (`xk gig-context`), read-only:

| Call | Wall time |
|---|---|
| `gig who session` (hook runs) | 31 to 36 ms |
| `gig who session --preset claude` (no hook) | 8 ms |
| four `gig who <role>` in sequence, four processes | 122 ms |

So the hook costs about 25 ms per role, and a four-role roster in one process should land near
100 ms. In sequence is fine; no concurrency is built. The apply stage should time the built
`bin/gig` (bare, in this repo) once and put the number in the PR description. That read uses the real
config and is allowed (plan Rule 11 forbids installs and edits, not reads; tests still never touch
it).

## Affected Memory

- `cli/commands`: (modify) new requirement for `gig who --all` (flags it accepts, the usage errors,
  the human table with its columns, failure of one role fails the command) and for a bare `gig`
  (roster on stdout, hint on stderr, no flags beyond `-h`/`-v`); `### Requirement: Unknown subcommand`
  loses "A bare `gig` prints help"; `### Requirement: Help text` gains the root `Long` statement and
  `--all` in `gig who` help; the exit-code table gains the `--all` combination usage error; a design
  decision for "one load, one resolve per role" and for the roster sharing `gig who`'s resolution.
- `cli/json-envelope`: (modify) new requirement for the roster result: `result` an array of `gig who`
  results each with its own `sources`, no top-level `sources`, `warnings` the de-duplicated union in
  order of first appearance; the success-envelope requirement's list of commands that omit `sources`
  gains `gig who --all`.
- `resolution/context-hooks`: (modify) `### Requirement: When hooks run` — hooks also run for
  `gig who --all` and a bare `gig`, once per role in roster order, none with `--preset`; "on no other
  command" is reworded accordingly.

## Impact

- `src/cmd/gig/who.go` — the `--all` flag, its usage checks, the roster run (or a new
  `src/cmd/gig/roster.go` beside it; one file per command is the convention, and the roster is part of
  `who` plus the root).
- `src/cmd/gig/lookup.go` — split `lookupRequest.resolve` into "load context and hooks once" and
  "resolve one role", so `who`, `start`, `run` and the roster share both. `start` and `run` behavior
  must not change.
- `src/cmd/gig/main.go` — `runRoot` (no arguments → roster + hint), root `Long`.
- `src/internal/render/render.go` (+ `render_test.go`) — the roster renderer.
- `src/internal/resolve` or `src/cmd/gig` — the roster entry payload type (Decision + `sources`).
  `src/internal/envelope` needs no change: `Success` already takes any `result` and omits nil
  `sources`.
- `src/cmd/gig/who_test.go`, `main_test.go` (or a new `roster_test.go`) — the tests in section 5.
- `docs/site/skill.md`, `src/cmd/gig/skill.md` (via `just sync-skill`), `README.md`.
- No new dependency. No change to how a role resolves, to the lookup order, or to the hook contract
  (plan Non-goals). No change in fab-kit or hexokit.
- Later steps edit the same files (`main.go`, `lookup.go`, `skill.md`, `README.md`,
  `docs/memory/cli/commands.md`), which is why U1 to U9 are a chain. Keep the roster code reachable as
  one function that U3 (root dispatch) and U7 (`gig doctor`, "the roster here") can call.

## Open Questions

None. The plan's two U1 open decisions (in sequence or at once; one failing role fails the whole
roster or only its row) are resolved here with the plan's recommendations, recorded as Assumptions 5
and 6. Per the plan's "Your involvement", only U6 and U9 carry decisions the user may want to settle.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | A bare `gig` prints the roster for the current directory (not help, not a launch) plus one hint line on stderr; help stays at `gig -h` and `gig help` | Plan "Decisions" table, marked "do not reopen at intake"; hint text given verbatim in the Reference | S:95 R:70 A:95 D:95 |
| 2 | Certain | The roster is `gig who --all`: one row per known role in `roles.Registry.List()` order, each resolved by the existing `resolve.Resolve`, hooks included; `--preset` runs no hook | Plan Decisions, Reference "The roster" and the U1 Brief name the functions | S:95 R:85 A:95 D:95 |
| 3 | Certain | `--all` with a positional role, `--cli`, `--model` or `--effort` is a usage error (exit 2); `--preset` and `--json` are allowed | Reference "The roster", first paragraph; Brief test list | S:95 R:85 A:95 D:95 |
| 4 | Certain | JSON: `result` is an array of `gig who` results each plus its own `sources`; no top-level `sources`; `warnings` is the de-duplicated union in order of first appearance; schema stays 1 | Reference "The roster" and plan Rule 8 state it exactly; the envelope already omits nil `sources` | S:95 R:60 A:95 D:90 |
| 5 | Certain | Roles are resolved one after another, not concurrently; apply times the built binary once with the real hexokit hook and reports it in the PR | Plan open decision with the recommendation "in sequence first; measure"; measured here at about 25 ms per hook call, about 100 ms for four roles, so there is nothing to optimize | S:80 R:85 A:85 D:75 |
| 6 | Certain | One role failing to resolve fails the whole command with that role's error; no per-row error rendering | Plan open decision with this recommendation, and the Reference already says so; in practice the failures (undefined `--preset`, unknown CLI, no `$HOME`) hit every row | S:85 R:80 A:80 D:80 |
| 7 | Confident | The `--all` conflict is detected from whether the flag was given (`Flags().Changed`), so `--all --cli ""` is also refused; message along the lines of `--all lists every role; it takes no role, --cli, --model or --effort` | The plan fixes the exit code and not the wording; "given" is the reading that matches "those describe one launch". Tests should assert exit 2 and the usage code, not the exact sentence | S:50 R:90 A:75 D:65 |
| 8 | Confident | Stderr warnings in the roster are de-duplicated the same way as the JSON `warnings`: each distinct warning once, loading warnings first | The Reference specifies de-duplication for `warnings` only; printing the same hook-file warning four times on stderr would be noise and would make stderr disagree with `warnings` | S:55 R:90 A:75 D:70 |
| 9 | Confident | The bare-`gig` hint is printed only on success, after the table is written; on failure the error is the roster's and no hint follows | The Reference says "prints the same stdout, then one line on stderr"; a hint after an error would bury the error | S:60 R:90 A:75 D:70 |
| 10 | Certain | No root flag is added: `gig --json` and `gig --preset x` stay usage errors (exit 2) through the existing root flag-error path; a bare `gig` is human form only | Reference: "It accepts no flags beyond `-h` and `-v`"; the root defines no other flag today | S:85 R:80 A:85 D:85 |
| 11 | Confident | The renderer is a new `render.Roster` built on the existing `columns`, `orDash` and `presetLabel` helpers; the JSON entry is a struct embedding `resolve.Decision` plus `sources`; the load/resolve split lives in `lookup.go` | Brief: "a new renderer in `src/internal/render`; a new envelope payload for the array"; reusing the helpers follows the code-quality rule against duplicating utilities. Exact names and file placement are the plan stage's | S:65 R:90 A:80 D:65 |
| 12 | Confident | `docs/site/skill.md` documents the roster within the existing 150-line budget by tightening existing text, and does not mention `gig <role>` | The page is at 150/150 and a test enforces the cap; plan Rule 9 forbids describing a command that does not exist yet | S:60 R:90 A:85 D:70 |
| 13 | Confident | The hint line names `gig <role>` even though the shorthand arrives in U3 | The Reference gives the line verbatim and "the plan wins"; U1 to U9 are queued as one chain and the release (RU) is after U9, though the plan also says a release cut after U3 is coherent, which implies not before. If U1 were ever released alone, the hint would point at a command that answers "unknown command" | S:70 R:85 A:60 D:55 |
| 14 | Certain | Standards check: `principles`, `help-dump`, `skill`, `readme-extraction` read; no conflict, one constraint (the skill line budget) | Section 6; each row checked against the standard's text | S:85 R:80 A:85 D:85 |
| 15 | Certain | Consumer check: no caller in fab-kit `main` (`9cf118ae`) or hexokit `main` (`a014b499`) invokes a bare `gig` or depends on output U1 changes | Section 7; every exec site passes a subcommand and `--json` | S:90 R:75 A:90 D:90 |
| 16 | Certain | Tests are written first and committed separately with a `test:` message, run the binary, and use a temporary `$HOME`; `code-quality.md`'s `test-alongside` is overridden | Constitution IX and VIII, plan Rules 4 and 5; D1 corrects the stale line | S:95 R:85 A:95 D:95 |
| 17 | Certain | The README's "no release yet" wording is left for D1; U1 only adds roster lines | D1's Brief owns those sentences; D1 can merge at any time and would conflict | S:70 R:90 A:80 D:80 |

17 assumptions (11 certain, 6 confident, 0 tentative, 0 unresolved).
