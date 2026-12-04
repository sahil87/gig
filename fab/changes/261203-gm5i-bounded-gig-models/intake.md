# Intake: Bounded `gig models`

**Change**: 261203-gm5i-bounded-gig-models
**Created**: 2026-12-03

## Origin

One-shot `/fab-new` invocation for step **U8** of the operator plan
`/home/sahil/code/sahil87/gig/fab/plans/sahil/26-12-03-gig-quality-of-life.md`. The plan's Decisions
and Rules bind this change, and the plan wins over the usability study where they differ. The plan
file is on gig's `main` (commit `f06714c`), as Rule 1 requires.

> Execute step U8 (Bounded `gig models`) of the plan at
> /home/sahil/code/sahil87/gig/fab/plans/sahil/26-12-03-gig-quality-of-life.md. Read the whole plan
> first (Decisions and Rules bind you), then implement only the U8 Brief.
>
> After /fab-new creates the change, run `fab status set-base-branch <new-change>
> 261203-nmel-doctor-clis-installed-plain-descriptions`.

How the intake went:

- No question was put to the user. The plan specifies the contract ("`gig models`" in its
  Reference and the Decisions row of the same name) and U8 has no entry in the plan's Open decisions
  table. The points the plan leaves open are small: when the hint prints, what the count counts,
  how the byte-for-byte tests are built. Each is a graded assumption below and is open to
  `/fab-clarify`.
- The change was created stacked on U7: base branch
  `261203-nmel-doctor-clis-installed-plain-descriptions`, worktree `HEAD` at that branch's tip
  (`fe41d5c`), as the invocation asked.
- **Base re-pointed to `main` on 2026-12-04, during apply.** By then U7 had been squash-merged
  into `main` (#20, `8465f07`) and its review rework had followed (#22, `087d072`), so the U7
  branch could no longer take a PR that lands anywhere. This change's three commits were replayed
  onto `origin/main` with `git rebase --onto origin/main fe41d5c` (no conflicts; the suite passes
  there) and the recorded base was set to `main`. U1 to U7, with the U7 rework, are present in the
  code this change edits.
- Today's output was captured from a build of this worktree in a throwaway `$HOME` and state
  directory with a fake `codex` on `PATH`. The examples below marked "captured" are that output.

## Why

Finding 6 of the plan's Problem list: "Bare `gig models` printed over 50 rows on the authoring
machine, mostly one CLI's catalogue, in a table padded to the longest model id."

1. **The bare form is unbounded.** `gig models` with no argument prints one row per model of every
   CLI. One CLI with a long catalogue (kimi's configured aliases, a Codex model list) fills the
   screen and pushes the other CLIs out of view. Every column is padded to the widest value in the
   whole table, so one long model id such as `openrouter/moonshotai/kimi-k3.1-pro` widens every row.
2. **It answers a question nobody asked.** A person typing `gig models` wants to know which CLIs
   have models and where the answer came from. The full catalogue is what a settings page needs, and
   a settings page reads `--json`.
3. **A CLI with no models is invisible.** The per-model table has no row for a CLI that offers zero
   models (kimi with no `~/.kimi-code/config.toml`), so the person cannot tell "kimi has no models
   configured" from "gig does not know kimi".
4. **The toolkit standard asks for it.** Principle 9 (bounded, high-signal output) says an agent's
   context is finite and one verbose invocation evicts what it needed.

If nothing changes, the first thing a person or an agent gets from `gig models` stays a wall of rows
whose length depends on what happens to be configured on the machine.

The approach is the plan's decision: with no argument the human form is one summary row per CLI,
and `gig models <cli>` is the drill-down that lists that CLI's models as it does today. Nothing a
tool parses changes: every `--json` form is untouched.

## What Changes

### 1. `gig models` with no argument: one summary row per CLI

Human form only (no `--json`), no positional argument. Stdout is aligned columns under a header row,
through the shared `columns` renderer in `src/internal/render/render.go` (three spaces between
columns, `columnGap`):

| Column | Value |
|---|---|
| `CLI` | the CLI's name |
| `MODELS` | how many models that CLI lists: the number of entries in its `models` array in the `--json` answer, which is the number of rows `gig models <cli>` prints for it |
| `DEFAULT` | the `id` of the model the CLI itself defaults to (the entry with `default: true`), `-` when no entry has it |
| `SOURCE` | the answer's `from` value: `discovered`, `cache`, `stale-cache` or `definition` |

One row per requested CLI, which with no argument is every definition, shipped and user, in
`gig clis` order (sorted by name). Then one line on stderr:

```
gig models <cli> lists a CLI's models
```

The text is exactly that, with the literal `<cli>`.

What today prints, captured (fake codex, empty `$HOME`):

```
CLI      MODEL                  LABEL                  EFFORTS                     SOURCE       DEFAULT
agy      gemini-3.1-pro-high    gemini-3.1-pro-high    -                           definition
agy      gemini-3.6-flash-low   gemini-3.6-flash-low   -                           definition
claude   opus                   opus                   low,medium,high,xhigh,max   alias
claude   sonnet                 sonnet                 low,medium,high,xhigh,max   alias
claude   haiku                  haiku                  low,medium,high,xhigh,max   alias
claude   fable                  fable                  low,medium,high,xhigh,max   alias
codex    fake-codex             Fake Codex             low,high                    tool
codex    gpt-5.6-luna           gpt-5.6-luna           low,medium,high,xhigh       definition
codex    gpt-5.6-sol            gpt-5.6-sol            low,medium,high,xhigh       definition
codex    gpt-6-astra            gpt-6-astra            low,medium,high,xhigh       definition
```

What the same inputs print after this change (first call, so nothing is cached yet):

```
CLI      MODELS   DEFAULT   SOURCE
agy      2        -         definition
claude   4        -         discovered
codex    4        -         discovered
kimi     0        -         discovered
```

and, as an illustration with invented counts, on a machine where the tools name a default, on a
later call:

```
CLI      MODELS   DEFAULT       SOURCE
agy      2        -             definition
claude   5        opus          cache
codex    9        gpt-6.2-sol   cache
kimi     41       kimi-k3.1     cache
```

Rules:

- **Every requested CLI gets a row**, including one with zero models (`0`, `-`) and one whose
  discovery failed. A failed CLI's row counts what is shown for it (its definition models, plus any
  rows the failed reader returned, or the stale cache entry's models) and its `SOURCE` is
  `definition` or `stale-cache`. Its warning goes to stderr exactly as today.
- **`DEFAULT`** reads the merged rows the answer already carries (`models.Answer.Models`, the
  `Default` field). A CLI with no discovery (shipped `agy`) has no default and shows `-`. The mark
  for an empty value is the existing `emptyValue` constant.
- **`--refresh` with no argument** refreshes every CLI as today and then prints the summary.
- **Stream order.** Warnings are printed on stderr first, as today (`printWarnings` runs before
  anything else). Then the table on stdout. Then the hint, the last line on stderr.
- **When the hint prints.** Only when the summary prints: human form, no argument, exit 0. Never
  with `--json`, never with `<cli>`, never on a failure (none answered, no `$HOME`, usage error).
  It does not depend on whether stdout or stderr is a terminal (plan Non-goals: no output that
  changes with the terminal). This is the same shape as the roster hint a bare `gig` prints
  (`rosterHint` in `src/cmd/gig/main.go`).
- **None answered** stays exit 1 with nothing on stdout and the error
  `no CLI answered: <cli>: <err>[; …]` naming each CLI. No summary and no hint.

Code shape (the plan stage may adjust names):

- `src/internal/render/render.go`: a new renderer beside `Models`, for example
  `ModelSummary(lines []ModelSummaryLine) string` with
  `ModelSummaryLine{CLI string; Models int; Default, Source string}`. It uses `columns` with the
  header `CLI`, `MODELS`, `DEFAULT`, `SOURCE` and `orDash` for an empty default. `render.Models` and
  `render.ModelLine` are unchanged.
- `src/cmd/gig/models.go`: after the existing checks, when `asJSON` is false the command prints the
  summary if `len(args) == 0` and the per-model table otherwise. A small function beside
  `modelLines` builds the summary lines from `[]models.Answer`. The hint is a named constant in the
  command file, written with `fmt.Fprintln(cmd.ErrOrStderr(), …)` after the table is written. The
  command stays thin (Constitution VIII); nothing in `src/internal/models` changes.

### 2. What does not change

- **`gig models <cli>`**, human form: the per-model table under `CLI`, `MODEL`, `LABEL`, `EFFORTS`,
  `SOURCE`, `DEFAULT`, byte for byte, with nothing added on stderr. Captured today for the fake
  codex:

  ```
  CLI     MODEL          LABEL          EFFORTS                 SOURCE       DEFAULT
  codex   fake-codex     Fake Codex     low,high                tool
  codex   gpt-5.6-luna   gpt-5.6-luna   low,medium,high,xhigh   definition
  codex   gpt-5.6-sol    gpt-5.6-sol    low,medium,high,xhigh   definition
  codex   gpt-6-astra    gpt-6-astra    low,medium,high,xhigh   definition
  ```

- **`gig models --json` and `gig models <cli> --json`**: the schema-1 envelope with the array of
  `{cli, discovery, from, fetched_at?, models: [{id, label, efforts, default, source}]}`, byte for
  byte for the same inputs, and no hint on stderr. No field is added, renamed, removed or retyped
  (Rule 8; this step adds no field at all).
- **Exit codes**: 0 when at least one requested CLI answered, 1 when none did, for an unknown CLI
  or no `$HOME`, 2 for a usage error.
- **Warnings**: the same texts, on stderr as `warning: <text>` and in the envelope's `warnings`.
- **Discovery, the merge, the cache, `--refresh`, `from` values, the answered rule**: untouched.
- **Completion**: `gig models <TAB>` still offers CLI names.
- **help-dump**: the command tree is the same. The `models` node's `text` follows the new `Long`,
  as the standard intends.

### 3. Help text

`modelsCmd` in `src/cmd/gig/models.go`:

- `Long` says what each form prints: with no argument, one summary row per CLI (its model count,
  the model it defaults to, where the answer came from); name a CLI to list its models and the
  efforts each accepts; `--json` always carries every model of every requested CLI. The sentence
  "With no argument every CLI is listed, shipped and user, sorted by name" is reworded to fit. The
  cache, `--refresh`, definition-models, never-on-the-resolve-path and exit-code paragraphs stay.
- `Short` stays: `List the models each agent CLI offers and the efforts each accepts`.
- `Example` gains the human drill-down, `gig models codex`, beside the existing three.
- `TestModels_HelpFollowsTheStandard` in `src/cmd/gig/models_test.go` keeps passing and gains an
  assertion that the help names the summary.

### 4. Docs with the code (Rule 9)

- `docs/site/skill.md`, then `just sync-skill` to refresh `src/cmd/gig/skill.md`. Line 27 today
  reads `` `gig models [cli] [--refresh] [--json]` — each CLI's models and their efforts. `` It must
  say that the bare human form is a per-CLI summary and that `<cli>` or `--json` lists the models.
  The page is at 150 of 150 lines and a test enforces the budget, so the edit is line-neutral or
  tightens a line elsewhere.
- `README.md`, the "Model discovery" bullet (line 72): say that `gig models` prints one summary row
  per CLI and `gig models <cli>` lists that CLI's models and efforts. No new command or flag, so the
  site's command-accuracy lint has nothing new to check.
- Help text, as in section 3.
- Memory: see Affected Memory.

### 5. Tests first (Rule 4, Constitution IX)

The failing tests are written and committed first, in their own commit whose message starts with
`test:`. The code follows in later commits. Tests run the built binary and assert on stdout, stderr
and the exit code, with `$HOME` and `XDG_STATE_HOME` in temporary directories and fake tools on a
temporary `PATH`, using the helpers already in `src/cmd/gig/models_test.go` (`newModelsEnv`,
`m.opts`, `m.script`, `m.cli`, `m.good`, `m.cacheFile`, the cache-entry writer near line 112,
`modelsJSON`, `runEnv`). No test reads or writes the real `~/.config/gig/` or `~/.local/state/gig/`.

In the `test:` commit the summary and hint tests fail against the current build. The tests that pin
unchanged behavior (the per-model table, both JSON forms, exit codes) pass before the code and must
still pass after it: they are the proof that nothing else moved.

Behavior to test, the Brief's list as the minimum:

- `gig models` prints the header `CLI`, `MODELS`, `DEFAULT`, `SOURCE` and exactly one row per CLI in
  `gig clis` order, with a user CLI among the shipped four: each row's model count, default id (`-`
  for `agy`, the default id for a CLI whose discovery names one) and source. Stdout is compared
  against a literal, which also pins the alignment. Stderr is exactly the hint line. Exit 0.
- The count is the number of models, not a constant: a CLI whose discovery returns many rows still
  gets one row, and `MODELS` equals the length of that CLI's `models` array from
  `gig models <cli> --json`.
- A second call shows `cache` in `SOURCE` for a discovered CLI; the first shows `discovered`; a CLI
  with no discovery shows `definition`.
- A CLI whose discovery fails beside CLIs that answer: its row shows its definition models' count
  and `definition`; stderr carries its warning and then the hint as the last line; exit 0.
- A CLI with zero models has a row showing `0` and `-`.
- `gig models --refresh` prints the summary and runs discovery again (the run counter goes up).
- `gig models codex` prints the per-model table it prints today: stdout equals the literal in
  section 2, stderr is empty (no hint), exit 0.
- `gig models --json` and `gig models codex --json` are byte for byte what they were for the same
  inputs: stdout is compared for equality against a literal expected document, with a cache entry
  seeded by the test so `from` is `cache` and the only varying text is a `fetched_at` the test
  itself wrote. Stderr has no hint.
- Exit codes are unchanged: none answered is still exit 1 with each CLI named, nothing on stdout
  and no hint, in the named form (`gig models a`, the existing test) and in the bare form (the four
  shipped definitions replaced by user definitions whose discovery fails, no cache); with `--json`
  the error envelope. An unknown CLI stays exit 1, two positionals or a bad flag stay exit 2, no
  `$HOME` stays exit 1. The existing tests for these stay as they are.
- A unit test for the new renderer in `src/internal/render/render_test.go`: header, alignment, `-`
  for an empty default.
- The docs assertions in `src/cmd/gig/main_test.go` keep passing (skill page budget, the
  `gig skill` drift guard).

### Standards check (Rule 6)

Read on 2026-12-03 with `shll standards principles`, `help-dump`, `skill` and `readme-extraction`.
**No conflict.** What each asks of this change:

| Standard | Bearing on U8 | Result |
|---|---|---|
| principles 1 (non-interactive) | `models` prompts for nothing | met |
| principles 2 (stdout data, stderr diagnostics; `--json`; stable machine format) | the summary is stdout, the hint is stderr; `--json` is byte for byte unchanged | met |
| principles 3 and help-dump | no command is added or removed; the tree is walked, so the `models` node's `text` follows the new `Long` | met |
| principles 4 (exit codes) | unchanged and still documented in `Long` | met |
| principles 5 (read or write clear from the name) | `models` lists; its droppable cache behaves as before | met |
| principles 8 (graceful degradation) | a CLI whose discovery fails still has a summary row and a warning | met |
| principles 9 (bounded output) | this step implements it for the bare form: one row per CLI. `gig models <cli>` stays uncapped by the plan's decision ("lists that CLI's models as today"); it is bounded by one CLI's catalogue and is asked for by name | met for the bare form; the named form is the plan's decision |
| skill | 150-line budget, static, byte-identical to `docs/site/skill.md`, drift-guard test | **constraint**: the page is at 150 of 150 lines |
| readme-extraction | README command accuracy is cross-checked against help-dump; no command or flag is added | met |

### Consumer check (Rule 7)

Searched `main` of fab-kit (`9cf118ae`) and hexokit (`4c8d9dc0`) on 2026-12-03 for callers that
depend on the human form of `gig models`. **Nothing breaks.**

| Repo | Finding | Effect of U8 |
|---|---|---|
| hexokit | `app/backend/internal/gigsettings/client.go:322` runs `gig models --json` (`args := []string{cmdModels, flagJSON}`), the only call. The frontend and the e2e stub read the same JSON through `/api/gig/models` | none; the JSON form is unchanged |
| fab-kit | No code runs `gig models`. Its gig client (`src/go/fab/internal/gig/gig.go`) calls `who`. The fake gig in `internal/gig/gigtest/gigtest.go:145` has a `models` branch that serves canned JSON to fab's own tests | none |
| fab-kit, prose | `src/kit/skills/_cli-agents.md` (lines 161, 173, 186, 202, 221) and `docs/memory/runtime/agent-primitives.md` tell an agent to run `gig models <cli>`, the named form | none; the named form is unchanged |
| fab-kit, prose | `README.md:150`, `src/go/fab/cmd/fab/removed_agent.go:22`, `_cli-fab.md:38`, `_cli-fab-pane.md:178` and `docs/site/skill.md:25` point at a bare `gig models` as the place models live. They are pointers for a reader, not parsers | a reader who follows the pointer now gets the summary and the hint naming `gig models <cli>`. No change is needed in fab-kit |

No caller in either repo reads the human form of `gig models`.

## Affected Memory

- `cli/commands`: (modify) the `gig models [cli]` requirement's human output: the per-CLI summary
  for the bare form (columns, the count, the default, the source, the stderr hint and when it
  prints) and the per-model table for `<cli>`; the `gig models` help requirement

Not affected: `resolution/model-discovery` (discovery, merge, cache, `from` and the answered rule
are unchanged, and it defers the command's output to `cli/commands`) and `cli/json-envelope` (the
`gig models` result is unchanged).

## Impact

- **Modified code**: `src/cmd/gig/models.go` (choose the form, build the summary lines, the hint,
  `Long`, `Example`), `src/internal/render/render.go` (the summary renderer).
- **Modified tests**: `src/cmd/gig/models_test.go` (summary, hint, the unchanged-behavior pins,
  help), `src/internal/render/render_test.go` (the renderer).
- **Docs**: `README.md`, `docs/site/skill.md`, `src/cmd/gig/skill.md` (synced copy).
- **JSON contract**: unchanged. No field added.
- **Dependencies**: none added.
- **Consumers**: none must change (Consumer check).
- **Not touched**: `src/internal/models` (discovery, merge, cache), `gig models <cli>` output, every
  `--json` form, exit codes, warnings, completion, the help-dump tree, `main.go`'s raw-argument
  scans (no flag is added), `gig preset edit` (that is U9).

## Open Questions

None blocks the change. The assumptions graded Confident below are the places where the plan leaves
a detail open; `/fab-clarify` can revisit any of them. The two with the least support in the plan
are row 9 (the hint prints only with the summary, after the warnings) and row 12 (a CLI with zero
models or a failed discovery still gets a row).

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Scope is the U8 Brief only: the human form of `gig models` with no argument. `gig models <cli>`, every `--json` form, exit codes and warnings are unchanged; preset editing (U9) is untouched | The invocation says "implement only the U8 Brief"; plan Decisions row "`gig models`", "do not reopen at intake" | S:95 R:85 A:95 D:95 |
| 2 | Certain | The summary is aligned columns `CLI`, `MODELS`, `DEFAULT`, `SOURCE` under a header row, one row per CLI in `gig clis` order, `-` for an unknown default, `SOURCE` the answer's `from` value | Plan Reference "`gig models`" gives the columns and their meaning; the shared `columns` renderer and `emptyValue` already exist | S:95 R:90 A:95 D:95 |
| 3 | Certain | The hint is exactly `gig models <cli> lists a CLI's models`, with the literal `<cli>`, on stderr | Plan Reference gives the text verbatim | S:95 R:90 A:95 D:95 |
| 4 | Certain | Failing tests are committed first in a separate `test:` commit; tests run the binary against a temporary `$HOME`, state directory and `PATH` | Plan Rules 4 and 5; Constitution VIII and IX | S:95 R:80 A:95 D:95 |
| 5 | Certain | Standards check: `principles`, `help-dump`, `skill`, `readme-extraction` read; no conflict, one constraint (the skill page is at 150 of 150 lines) | Read with `shll standards <name>` on 2026-12-03; each row checked against the standard | S:90 R:85 A:90 D:90 |
| 6 | Certain | Consumer check: no caller in fab-kit or hexokit `main` reads the human form of `gig models`; hexokit's one call passes `--json` | Searched both repos at `main`; the hexokit call site and fab-kit's gig client were read | S:90 R:80 A:90 D:90 |
| 7 | Certain | `MODELS` is the number of entries in the CLI's `models` array in the `--json` answer, the same rows `gig models <cli>` prints | The plan says "(count)"; the merged rows are the only list of a CLI's models the command has, so the summary and the drill-down agree | S:70 R:90 A:85 D:80 |
| 8 | Certain | `DEFAULT` is the `id` of the entry with `default: true`, `-` when none (a CLI with no discovery, or a tool that names no default) | The plan says "the model the CLI itself defaults to, `-` when unknown"; the merge marks at most one entry | S:85 R:90 A:90 D:85 |
| 9 | Confident | The hint prints only when the summary prints (human form, no argument, exit 0), as the last line on stderr after any warnings; never with `--json`, with `<cli>` or on a failure | The plan places the hint after the bare human table and says every `--json` form and `gig models <cli>` "print what they print today". The order against warnings is this intake's choice, matching `printWarnings` running first today | S:60 R:90 A:75 D:65 |
| 10 | Certain | The hint is printed whether or not a stream is a terminal | Plan Non-goals: no output that changes with the terminal other than U4's stdin hint; the roster hint of a bare `gig` is unconditional too | S:75 R:90 A:90 D:85 |
| 11 | Certain | `gig models --refresh` with no argument prints the summary after refreshing | It is the bare human form; `--refresh` changes how the answer is obtained, not what is shown | S:65 R:90 A:85 D:80 |
| 12 | Confident | Every requested CLI gets a row, including one with zero models (`0`, `-`) and one whose discovery failed (the count of what is shown for it, `SOURCE` `definition` or `stale-cache`, its warning unchanged) | "One row per CLI" in the plan; a missing row would hide a CLI the per-model table already hides when it has no models. The plan does not name the zero or failed cases | S:55 R:90 A:75 D:65 |
| 13 | Confident | "Byte-for-byte" is tested by comparing stdout for equality against a literal expected document, with a test-seeded cache entry so the only varying text is a `fetched_at` the test wrote. These pins pass before the code change and after it | A test cannot run the previous binary; a literal written against today's build is the available proof. The summary and hint tests are the ones that fail first | S:55 R:90 A:75 D:60 |
| 14 | Certain | A new renderer in `src/internal/render` (for example `ModelSummary`) and a form switch on `len(args) == 0` in `src/cmd/gig/models.go`; the hint is a named constant like `rosterHint`; `src/internal/models` is not touched | Constitution VIII (thin commands, logic in `internal/`); the pattern `render.Models` and `rosterHint` already set; the anti-pattern list forbids magic strings | S:60 R:95 A:85 D:75 |
| 15 | Confident | `Long` describes both forms and that `--json` always carries every model; `Short` stays; `Example` gains `gig models codex` | Rule 9 asks for the help text with the code; the plan gives no wording. `Short` still describes the command as a whole | S:55 R:95 A:80 D:70 |
| 16 | Certain | The skill page stays within 150 lines by a line-neutral edit of the `gig models` line; no topic page is added | The skill standard sets the budget, a test enforces it, and the standard reserves topic pages for large-scope tools | S:60 R:90 A:85 D:80 |
| 17 | Confident | The only memory file to modify is `cli/commands`; `resolution/model-discovery` and `cli/json-envelope` are unchanged | `model-discovery` defers the command's output to `commands`, and neither discovery nor the JSON shape changes | S:60 R:90 A:80 D:75 |
| 18 | Confident | None answered in the bare form is tested by replacing the four shipped definitions with user definitions whose discovery fails; it exits 1 with nothing on stdout, each CLI named and no hint | The Brief says "none answered is still exit 1 with each CLI named"; shipped `agy` has no discovery, so the bare form can only fail when user files replace the shipped set | S:50 R:90 A:75 D:60 |
| 19 | Confident | The base branch is `main`, not the U7 branch the invocation named | U7 (#20) and its rework (#22) merged into `main` after the change was created, so a PR into the U7 branch could not land. The pipeline's own rule sends a merged stacked base to the default branch, and U7's base was re-pointed to `main` the same way. The user did not confirm this | S:60 R:85 A:75 D:70 |

19 assumptions (12 certain, 7 confident, 0 tentative, 0 unresolved).
