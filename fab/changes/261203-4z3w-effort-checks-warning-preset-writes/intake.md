# Intake: Effort checks agree (`--effort` warning; preset writes and `gig models`)

**Change**: 261203-4z3w-effort-checks-warning-preset-writes
**Created**: 2026-12-03

## Origin

One-shot `/fab-new` invocation for step **U6** of the operator plan
`/home/sahil/code/sahil87/gig/fab/plans/sahil/26-12-03-gig-quality-of-life.md` (the plan's Decisions
and Rules bind this change; the plan wins over the usability study where they differ).

> Execute step U6 (Effort checks: `--effort` warning; preset writes agree with `gig models`) of the
> plan at /home/sahil/code/sahil87/gig/fab/plans/sahil/26-12-03-gig-quality-of-life.md. Read the
> whole plan first (Decisions and Rules bind you), then implement only the U6 Brief. The U6 open
> decision in the plan's Open decisions table (how preset writes treat an effort that can.effort
> lacks but gig models lists for the model; options a, b, c) is the user's to make, not yours and
> not the operator's: record it in the intake as an unresolved question together with your
> standards and hexokit findings, stop at intake, and do not pick the recommendation yourself.

How the intake went:

- The preset-write decision (Q1) was first recorded as Unresolved, with the standards and hexokit
  findings below, and put to the user. No option was chosen by the agent.
- **The user answered on 2026-12-03: "For now a) seems ok".** Option (a) is the decision: a preset
  write accepts an effort that `can.effort` lacks when the model cache lists it for the role's
  model on that CLI. "For now" is the user's wording; the options not taken are kept under Open
  Questions for the record.
- The sub-questions that only arise under (a) were not put to the user. They are recorded as graded
  assumptions (rows 12 to 14) and are open to `/fab-clarify`.
- The `--effort` warning half is fully specified by the plan.
- The change stops at intake, as the invocation asked.
- The change is stacked on U5: its base branch is
  `261203-o64m-completion-roles-presets-clis-models-efforts`, not `main`.

Raised in the same message and **out of scope for this change**: the user wants aliases ("We do
need the concept of aliases"; typing `gig fast` should mean `gig run quick`). The plan lists role
aliases under Non-goals and makes the role shorthand start-only, so this needs its own step and a
plan amendment. Nothing in U6 builds or prepares for it.

## Why

Finding 4 of the plan's Problem list, "Effort checks disagree":

1. `gig who review --effort ultra` passes `ultra` to Claude without a word, although Claude's
   definition lists `low, medium, high, xhigh, max`. A typo in a one-launch effort reaches the agent
   CLI unannounced.
2. `gig preset set <p> worker.effort ultra` is refused for Codex (`offers: low, medium, high,
   xhigh`) while `gig models codex` lists `max` and `ultra` for `gpt-6.2-sol`. Two gig commands give
   different answers to "does this model take this effort", and the stricter one blocks a setting
   the CLI accepts.

If nothing changes, the launch path stays silent about a value it has reason to doubt, and the write
path keeps refusing values that gig's own model list offers. hexokit's Settings > Agents page shows
the second problem directly: it offers the efforts `gig models` lists for a pinned model, and gig
then refuses the write (see hexokit findings, H3).

The launch side is settled by the plan's Decisions table: `--effort` is "still passed through
verbatim. A value the resolved CLI's `can.effort` does not list adds a warning". A warning, not a
refusal, because a launch must never be stopped by a list that may be out of date (Constitution III).
The write side has three candidate fixes and is the user's decision (Q1).

## What Changes

### 1. `--effort` warning on the lookup path (specified, ready to plan)

In `resolve.Resolve` (`src/internal/resolve/resolve.go`), beside the existing warning for a CLI that
takes no effort (currently lines 156-160):

```go
hasEffort := clis.HasPlaceholder(def.Start, clis.PlaceholderEffort) || clis.HasPlaceholder(def.Run, clis.PlaceholderEffort)
if flags.Effort != "" && !hasEffort {
    warnings = append(warnings, fmt.Sprintf("CLI %q takes no effort; --effort ignored", cliName))
    effort, effortLayer = "", layerNone
}
```

add: when `flags.Effort` is non-empty, the resolved CLI's `can.effort` is non-empty and it does not
contain the value, the lookup still succeeds, the value is still substituted into `start` and `run`
unchanged, and this warning is appended to `Outcome.Warnings`:

```
CLI "claude" does not list effort "ultra" (lists: low, medium, high, xhigh, max); passing it through
```

Format: `CLI %q does not list effort %q (lists: %s); passing it through`, the list comma-space
joined in the definition's order.

Because the warning is raised in `Resolve`, `gig who`, `gig start`, `gig run` and the roster code
path all carry it with no per-command code: it reaches stderr as a `warning:` line through
`printWarnings` and the JSON envelope's existing `warnings` array (`src/cmd/gig/lookup.go` lines
252-273). `gig who --all` rejects `--effort` (exit 2), so the roster cannot trigger it in practice.

Rules that follow from the plan and the code:

- The existing warning `CLI "<c>" takes no effort; --effort ignored` is unchanged, text and
  behavior. It fires for a CLI with no `{effort}` placeholder (agy, kimi) and empties the effort.
- The two warnings never fire together. A CLI with no `{effort}` placeholder gets only the existing
  one: "passing it through" would be false there.
- Only the `--effort` flag is checked. An effort that comes from a preset or from the CLI
  definition's role entry adds no warning on the lookup path.
- A CLI whose `can.effort` is empty (agy, kimi, a user CLI that lists none) never gets the new
  warning.
- The check reads `can.effort` from the definition only. The lookup path never reads the model
  cache and never discovers (Constitution III; `fab/project/context.md` Conventions). So
  `gig who worker --cli codex --model gpt-6.2-sol --effort ultra` warns although `gig models codex`
  lists `ultra` for that model. Option (a) changes the write path only, so this remains: a preset
  may store `ultra` for that model, while the same value given as `--effort` warns.
- Exit code stays 0. JSON stays schema 1 with no new field; `warnings` already exists.

Behavior to test (the plan's minimum set; tests run the built binary with a temporary `$HOME` and
fake agent CLIs on a temporary `PATH`):

- `gig who review --effort ultra` (Claude) exits 0, has `ultra` in `command.start` and
  `command.run`, prints the warning on stderr and carries it in `warnings` with `--json`.
- `gig who review --effort max` adds no warning.
- `gig start review --effort ultra` prints the warning before the agent starts, and the fake agent
  receives `--effort ultra`.
- `gig run review --effort ultra` carries the same warning (same resolver path; cheap to pin).
- `--effort high --cli kimi` still gives only the existing `takes no effort; --effort ignored`
  warning.
- A unit test in `src/internal/resolve/resolve_test.go` beside `TestResolve_EffortOnEffortlessCLI`.

### 2. Preset writes accept an effort the model cache lists (option (a), chosen by the user)

Today (`src/internal/presets/validate.go`, `checkEffort` / `effortOffered`), every write that stores
a preset (`put`, `set`, `unset`, `cp`, `mv`) flattens the preset and, for each role with an effort,
checks it against `can.effort` of the role's effective CLI when that CLI lists any. A miss is exit 1:

```
roles.worker.effort: CLI "codex" does not offer effort "ultra" (offers: low, medium, high, xhigh)
```

New rule, per role that has an effort in the flattened preset, in this order:

1. The effective CLI has no definition: accepted, as today (it surfaces at lookup time).
2. The CLI's `can.effort` is empty: accepted, as today (agy, kimi).
3. `can.effort` contains the effort: accepted, as today, whatever the model. The change only widens.
4. Otherwise, find the role's model and look it up in the model cache for that CLI. If the cached
   row for that model lists the effort, the write is accepted.
5. Otherwise the write is refused with exit 1, as today, and nothing is written.

The role's model (assumption 12): the flattened preset's `roles.<role>.model`; when that is empty,
the model of the CLI definition's entry for the role, falling back to the parent role's entry, which
is what a lookup would use (`roleEntry` in `src/internal/resolve/resolve.go` does this today and is
unexported; `internal/presets` cannot import `internal/resolve`, which imports it). With no model at
all, step 4 cannot match and the write is refused.

The cache read (assumption 13): the semantics of `models.Known` in `src/internal/models/cache.go`,
which completion already uses. It reads the CLI's entry under the state directory, uses an entry of
any age, requires that the entry was written for the definition's current `discover` spec, and
never discovers, refreshes or writes. A CLI with no `discover` key has no entry. Any failure
(no state directory, no file, unreadable or corrupt file, another schema, another spec, the model
not in the entry) is not an error: step 4 does not match and step 5 applies. A cache warning is not
added to the write's warnings.

Suggested shape, for the plan to confirm: `presets.Editor` gets the per-model efforts through an
injected lookup wired in `loadEditor` (`src/cmd/gig/preset.go`), in the way it gets `Roles`, so
that `internal/presets` unit tests keep working with no state directory and a nil lookup means
`can.effort` only. `internal/models` imports only `clis` and `config`, so either an injected
function or a direct import is free of cycles. The package comment in `models.go` that names shell
completion as the cache's reader gains preset writes.

The refusal message (assumption 14) keeps today's text as its start, so the strings hexokit holds
as fixtures stay true for an effort listed nowhere:

```
roles.review.effort: CLI "codex" does not offer effort "bogus" (offers: low, medium, high, xhigh)
```

When the role's model has efforts of its own in the cache, `offers:` lists what would be accepted
for that role: `can.effort`, then the model's cached efforts not already in it. When the CLI has a
`discover` key, the message ends with `; gig models codex lists each model's efforts` (the CLI's
name substituted), which is the next step toolkit principle 4 asks an error to name.

What the Brief requires and this keeps:

- an effort in `can.effort` is accepted as today;
- an effort listed nowhere is still refused;
- a write never runs discovery, so it never starts the CLI, touches the network or writes the cache.

Known cost, accepted with the choice (standards table, principle 6): acceptance depends on a file
that can be deleted. With the entry gone, the same write is refused, and so is any later write to a
preset that already stores such an effort (`set <p> description …`, `mv`, `cp` from it, hexokit's
whole-body `put`), until `gig models <cli>` has run again. Loading and resolving such a preset are
unaffected: effort is checked only when writing.

Behavior to test (binary tests in `src/cmd/gig/preset_test.go`; the cache entry is a file the test
writes under the temporary `$HOME/.local/state/gig/models/`, and a fake `codex` on the temporary
`PATH` records every run):

- No cache entry: `{"roles":{"worker":{"cli":"codex","effort":"ultra"}}}` is refused, exit 1, as
  today. The existing refusal tests keep passing unchanged.
- An entry listing `ultra` for `gpt-6.2-sol`: `put` with `worker: {cli: codex, model: gpt-6.2-sol,
  effort: ultra}` exits 0 and stores it; `gig preset set mine worker.effort ultra` on a preset that
  pins that model does too.
- The same entry listing `gpt-6-luna` without `ultra`: `ultra` with that model is refused.
- `bogus` is refused with the message above, including the hint.
- No model pinned: the definition's model for the role decides (Codex's `worker` is `gpt-6-astra`).
- The model and CLI inherited through `extends`, and `review` following the worker's CLI, are
  checked against the right CLI and model.
- An entry older than 24 hours is still used, and its bytes are unchanged after the write.
- A corrupt entry, an entry for another `discover` spec, and an unset state directory each fall
  back to `can.effort`: refused as today, no crash, no extra warning.
- An effort in `can.effort` is accepted with and without a cache entry.
- Across all of the above the fake `codex` is never run and no file under the state directory is
  created or changed.
- Unit tests in `src/internal/presets/write_test.go` for the rule with a stub lookup.

### 3. Docs, help and tests that move with the code (Rule 9)

- `docs/site/skill.md`, then `just sync-skill` (copies to `src/cmd/gig/skill.md`). The bundle is at
  **150 of 150 lines** and a test fails above 150, so every edit must be net-zero in lines. The
  lines that change: 63-64 (`--model` and `--effort` pass through unchecked; …) and 46-48 (`effort`
  one the CLI offers).
- `README.md`: the "Validated writes" bullet and the one-launch overrides sentence (around lines
  81-87), prose only.
- Help text: the `--effort` flag usage and the `who` / `start` / `run` Long text where they describe
  pass-through; `writeRules` in `src/cmd/gig/preset.go` ("an effort must be one the role's CLI
  offers when it lists any") gains the cached-model case. The exit-code lines keep "effort not
  offered" as an exit-1 case.
- Memory: see Affected Memory.
- Tests are written first and committed separately with a `test:` message before the code
  (Constitution IX, Rule 4).

## Affected Memory

- `resolution/roles-and-resolver`: (modify) the requirement "Effort on a CLI without effort" says
  "One-lookup values are not checked against `can.effort`"; add the new warning and its rules.
- `cli/commands`: (modify) "Flag values pass through verbatim without validation against the CLI's
  `can.effort`" gains the warning; help text notes; the preset write rules gain the cached-model
  case.
- `cli/json-envelope`: (modify) only if it enumerates warnings; note the new warning text there.
- `resolution/presets`: (modify) write-validation rule 7 and the design decision "Effort is checked
  against the effective CLI" gain the model-cache case, its fallbacks and its known cost.
- `resolution/model-discovery`: (modify) preset writes become a second read-only consumer of the
  cache, beside completion.

## Impact

Code, certain:

- `src/internal/resolve/resolve.go`, `resolve_test.go`
- `src/cmd/gig/who_test.go`, `src/cmd/gig/launch_test.go` (binary tests for `who`, `start`, `run`)
- `src/cmd/gig/lookup.go`, `who.go`, `start.go`, `run.go` (help text only)
- `docs/site/skill.md`, `src/cmd/gig/skill.md`, `README.md`

- `src/internal/presets/validate.go`, `write.go`, `write_test.go`; `src/cmd/gig/preset.go`,
  `preset_test.go`
- `src/internal/models` (a read-only per-model efforts lookup for the editor, or `Known` reused;
  the package comment that names completion as the cache's reader)
- possibly `src/internal/clis` or `src/internal/roles`, if the "definition's entry for a role, else
  its parent's" helper is shared with `internal/resolve` instead of written twice

Not touched: `src/internal/clis/shipped/*.yaml`. The shipped `can.effort` lists stay as they are.

Existing tests that pin today's write behavior and must keep passing with no cache entry:
`preset_test.go:571-573`, `:753`, `:872`; `write_test.go:48`, `:79-93`.

No new command, flag, dependency or JSON field. The help-dump tree is unchanged.

### Standards check (Rule 6)

Read on 2026-12-03 with `shll standards` and `shll standards <name>` for `principles`, `help-dump`,
`skill` and `readme-extraction`.

| Standard | Finding |
|---|---|
| principles 2 (stdout data, stderr diagnostics; stable JSON) | Conforms. The warning goes to stderr and the existing `warnings` array. No field is added, renamed or retyped |
| principles 3 and `help-dump` | Conforms. No command or flag is added, so the tree is unchanged. Node `text` follows the help strings because the dump walks the tree. The existing help-dump test pins the envelope and tree only |
| principles 4 (actionable errors, documented exit codes) | Conforms for the warning. For Q1: a refusal that depends on the cache (option a) must say what to do next, and option (c) removes "effort not offered" from the documented exit-1 cases in help, skill and memory |
| principles 5 (visible mutation) | Conforms. No new write. A preset write must not write the model cache under any option |
| principles 6 (stateless, retry-safe: re-derive state instead of caching it) | **Tension with option (a) only.** A write's acceptance would depend on a droppable state file. The same `gig preset put` could be accepted on one day or machine and refused after `~/.local/state/gig` is cleared. Because every write re-validates the whole flattened preset, a stored preset holding a cache-only effort would make later unrelated writes to it (`set <p> description`, `mv`, `cp` from it, hexokit's whole-body `put`) refuse while the entry is absent. I read this as a cost to weigh inside Q1, not a conflict that stops the step: the cache is already sanctioned droppable state, and retrying with an unchanged cache is idempotent. Options (b) and (c) have no such dependence |
| principles 8 (graceful degradation) | Under option (a) a missing, corrupt or mismatched cache entry, or no state directory, must fall back to today's `can.effort` check and never error |
| principles 9 (bounded output) | Conforms. One warning line per lookup |
| `skill` | Constraint. `docs/site/skill.md` is exactly at the 150-line budget, pinned by tests in `src/cmd/gig/main_test.go` along with byte-identity to the embedded copy. Edits must not add lines. Static-only is unaffected |
| `readme-extraction` | Conforms. Prose edits inside existing sections above the footer; no links or images added |
| `config-home` (not required for U6, checked because option (a) reads state) | Option (a) would reuse `models.StateDir`, which already reads `$XDG_STATE_HOME`. No new environment variable |

No finding stops the step. The principle 6 tension was put to the user as part of Q1 and is
accepted with the choice of (a); it is written up as the known cost in What Changes, section 2.

### hexokit findings (`/home/sahil/code/sahil87/hexokit`, `main` at `d80dbd72`, 2026-12-03)

The plan makes option (c) "the fallback if hexokit's settings page does not depend on the refusal",
so the page was read for that.

- **H1. How it writes.** Settings > Agents writes presets only through `gig preset put <name>
  --json` with the whole preset body on stdin (`app/backend/internal/gigsettings/client.go`, `Put`),
  plus `cp`, `mv`, `rm` and `use`. It never calls `gig preset set`. Every edit of any cell re-sends
  the whole preset, so gig re-validates every effort in it on every edit.
- **H2. It does no effort validation of its own.** `gigsettings/validate.go` checks only that an
  effort is one line, at most 128 characters, with no control character and no leading `-`. Whether
  the CLI offers the value is left to gig. Exit 1 with an error envelope becomes `RefusedError`,
  HTTP 400, and gig's message is shown in that role's row.
- **H3. The effort control is a closed list that is already model-aware**
  (`app/frontend/src/components/settings-agent-roles.tsx`, `effortChoices`). When the preset itself
  pins a model for the role and `gig models` lists efforts for that model, the options are that
  model's efforts. Otherwise they are the effective CLI's `can.effort`. There is no free-text
  effort. So today the page offers `max` and `ultra` for a pinned `gpt-6.2-sol` on Codex, and gig
  refuses the write. The page does not rely on the refusal to keep choices valid; its own list does
  that. The refusal is a backstop the UI cannot normally reach, and where it is reachable today it
  is the bug in the plan's Problem 4.
- **H4. It reads `gig models --json`, never `--refresh`** (`Client.Models`, 15 s bound). A
  successful discovery writes gig's cache, so under option (a) the entry that offered an effort
  normally exists when the write arrives. It does not exist when the state directory is unusable or
  the cache write failed: then the page would offer an effort that gig refuses.
- **H5. Which model counts differs.** The page uses only the preset's own pin for the row
  (`row.model.own`), not a model inherited through `extends` and not the CLI definition's default.
  Option (a) is worded "the preset's model on that CLI". A flattened-preset reading is a superset of
  the page's and is safe for it. The case "effort kept, model set back to inherit" depends on
  sub-question Q1a.
- **H6. Write warnings are displayed.** A write's `warnings` (envelope and stderr, de-duplicated)
  are returned first in the fresh document and rendered in the page's gig warnings area
  (`settings-agents-panel.tsx`). Under option (c) a warning on `put` would reach the user, and
  because of H1 it would repeat on every later edit of that preset.
- **H7. Tests and stubs.** The exact text `roles.review.effort: CLI "codex" does not offer effort
  "bogus" (offers: low, medium, high, xhigh)` appears as a fixture in
  `app/backend/api/gig_presets_test.go:216`, `internal/gigsettings/gigsettings_test.go:509`,
  `app/frontend/src/api/client.test.ts:1194`, `settings-agent-presets.test.tsx:447`,
  `tests/e2e/settings-agents.spec.ts:332`, the demo `tests/demo/settings-agents-gig.demo.ts:25`, and
  the browser stub `tests/e2e/_gig-stub.ts:219`, which re-implements the refusal. All of them run
  against fake gig scripts or the stub, never the real binary, so none breaks under any option.
  `bogus` is listed nowhere: under options (a) and (b) the fixtures stay true to gig as long as the
  message text is kept; under option (c) the stub and the demo would show a refusal gig no longer
  makes, which is a hexokit follow-up (a separate step that goes to the user, per the plan's
  Non-goals).
- **H8. Option (b) reaches the page through `can.effort`.** The page falls back to `can.effort`
  whenever the preset pins no model (H3). Widening Codex's shipped list would make it offer `ultra`
  for roles whose inherited model lacks it.

fab-kit (`/home/sahil/code/sahil87/fab-kit`, `main` at `9cf118ae`): no caller of `gig preset
set|put|cp` and no dependence on either effort message. fab passes resolved strings through and
"validates no effort enum".

What the authoring machine's cache holds (`~/.local/state/gig/models/codex.json`, read only, fetched
2026-12-02T08:23:10Z): every listed Codex model has `low, medium, high, xhigh, max`; all but
`gpt-6-luna` and `gpt-5.6-luna` also have `ultra`. Codex's shipped `quick` model is `gpt-5.6-luna`.

## Open Questions

None is open. Q1 is kept below as the record of what was asked and what was not taken.

- **Q1 (resolved 2026-12-03: the user chose (a), "For now a) seems ok").** How should a preset
  write treat an effort that the role's CLI does not list in `can.effort` but `gig models` lists
  for the model? The plan gives three options.

  - **(a) Accept it when the model cache lists it** for the preset's model on that CLI, reading the
    cache and never refreshing it. Anything else is refused as today.
    - Effect: `ultra` for `gpt-6.2-sol` on Codex is accepted once `gig models` has run; `ultra` for
      `gpt-6-luna` and `bogus` for anything stay refused. It is a widening only: a value in
      `can.effort` stays accepted for every model.
    - Costs: the principle 6 tension above (acceptance depends on a droppable file; a stored
      cache-only effort can make later unrelated writes to that preset refuse when the entry is
      gone). `internal/presets` gains a read of the model cache. In practice only Codex and user
      CLIs with `discover.argv` are affected: Claude's rows carry no efforts of their own, and agy
      and kimi list none.
    - hexokit: matches what the page already offers (H3, H4), silently, in the normal case.
  - **(b) Widen the shipped definitions' `can.effort`.**
    - Effect: Codex's list gains `max` and `ultra`; the write check and the new `--effort` warning
      both use it, with no cache involved.
    - Costs: wrong per model, as the plan says (`gpt-6-luna` has no `ultra`, and it would be
      accepted). The list goes stale whenever a CLI adds a level. `can.effort` is published in
      `gig who --json` and `gig clis --json`, and hexokit uses it as the fallback options (H8).
      Existing tests that expect `codex` + `ultra` or `max` to be refused flip.
  - **(c) Turn the refusal into a warning**, as for `--effort`.
    - Effect: any effort is stored; an unlisted one adds a warning to the write's stderr and
      `warnings`. No cache, no per-model data, same rule on both paths.
    - Costs: a typo such as `hihg` is saved and only warned about. "effort not offered" leaves the
      exit-1 cases, so help, skill and memory change. hexokit shows the warning (H6) and repeats it
      on every edit of that preset (H1); its stub and demo of the refusal go stale (H7).
    - The plan's condition for (c) is that hexokit's page does not depend on the refusal. H2 and H3
      say it does not need it to keep its choices valid, and that the refusal is the only semantic
      check on a hand-built API request.

  Sub-questions under (a). They were not put to the user; each has a working answer recorded as an
  assumption, and `/fab-clarify` can change any of them:

  - **Q1a.** Which model is "the preset's model" when the flattened preset pins none for the role?
    Working answer: the CLI definition's model for that role, which is what a lookup would use
    (assumption 12).
  - **Q1b.** Is a cache entry of any age acceptable? Working answer: yes, as completion's
    `models.Known` treats it, provided it was written for the definition's current `discover` spec
    (assumption 13).
  - **Q1c.** Should the refusal say what to do next, and should `offers:` include the model's
    efforts? Working answer: yes to both, keeping today's text as the start (assumption 14).

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | `--effort` stays verbatim pass-through; a value the resolved CLI's non-empty `can.effort` lacks adds the warning `CLI "<c>" does not list effort "<e>" (lists: …); passing it through`, exit 0 | Plan Decisions table and Reference "Effort" give the behavior and the exact text; "do not reopen at intake" | S:95 R:85 A:95 D:95 |
| 2 | Certain | The warning is raised in `resolve.Resolve` beside the existing no-effort warning, so `who`, `start`, `run` and the roster path share it through `Outcome.Warnings` | U6 Brief names the place; `lookup.go` already prints and envelopes resolver warnings | S:90 R:90 A:95 D:90 |
| 3 | Certain | The existing warning `CLI "<c>" takes no effort; --effort ignored` keeps its text and behavior | Plan Reference: "The existing warning for a CLI with no effort at all is unchanged" | S:90 R:90 A:95 D:95 |
| 4 | Confident | The two warnings never fire together: a CLI with no `{effort}` placeholder gets only the existing one, even if its `can.effort` lists values | "passing it through" would be untrue when the effort is dropped; the plan does not state the overlap case | S:60 R:90 A:80 D:75 |
| 5 | Confident | Only the `--effort` flag is checked on the lookup path; a preset's or definition's effort adds no lookup warning | The plan words the rule as "`--effort X` where…"; stored efforts are the write path's concern | S:75 R:85 A:75 D:75 |
| 6 | Certain | The lookup check reads `can.effort` only and never the model cache, so `--cli codex --effort ultra` warns even for a model `gig models` lists `ultra` for | Constitution III and `context.md`: resolving never reads the cache; the Decision names `can.effort` | S:85 R:80 A:90 D:85 |
| 7 | Certain | JSON stays schema 1 with no new field; the warning uses the existing `warnings` array | Plan Decision "JSON" and Rule 8 | S:95 R:90 A:95 D:95 |
| 8 | Certain | Tests first in a separate `test:` commit; tests run the binary with a temporary `$HOME` and fake CLIs; no real config or state is read or written | Constitution IX, Rules 4 and 5 | S:95 R:90 A:95 D:95 |
| 9 | Certain | Skill page, README, help text and memory are updated in this change; skill edits are net-zero in lines because the bundle is at 150 of 150 | Rule 9; the skill standard's budget is pinned by a failing test | S:90 R:90 A:95 D:90 |
| 10 | Certain | A preset write runs no discovery, touches no network and writes no model cache; an effort in `can.effort` is accepted as today; a CLI listing no efforts accepts any | U6 Brief "Behavior to test"; current `effortOffered` behavior | S:90 R:85 A:90 D:90 |
| 11 | Certain | The change is stacked on U5 (base branch `261203-o64m-completion-roles-presets-clis-models-efforts`) and changes nothing in hexokit or fab-kit | Invocation; plan Rule 3 (a chain) and Non-goals | S:95 R:90 A:95 D:95 |
| 12 | Confident | The role's model for the cache check is the flattened preset's model for the role, else the CLI definition's entry for the role (its parent's when absent); with no model the cache cannot match | Q1a, not asked. It is the model a lookup would launch, so the write validates what will run; hexokit's narrower reading (own pin only) is a subset. "No model, `can.effort` only" is the other valid answer | S:55 R:70 A:65 D:60 |
| 13 | Confident | The cache is read with `models.Known` semantics: an entry of any age written for the current `discover` spec; every failure falls back to `can.effort` with no error and no added warning | Q1b, not asked. Option (a) says "reading the cache and never refreshing it"; completion already reads it this way; toolkit principle 8 | S:65 R:80 A:75 D:70 |
| 14 | Confident | The refusal keeps today's text as its start; `offers:` lists `can.effort` plus the model's cached efforts; for a CLI with a `discover` key it ends with `; gig models <cli> lists each model's efforts` | Q1c, not asked. Toolkit principle 4 wants the next step named; the unchanged start keeps hexokit's fixture strings true (H7). Wording is cheap to change | S:40 R:85 A:60 D:50 |
| 15 | Certain | Q1 is decided as option (a): a preset write accepts an effort `can.effort` lacks when the model cache lists it for the role's model on that CLI; anything else is refused as today. Shipped `can.effort` lists are not widened and the refusal does not become a warning | Clarified — the user chose (a) on 2026-12-03 ("For now a) seems ok") after seeing the three options with the standards and hexokit findings | S:85 R:65 A:90 D:90 |
| 16 | Confident | Aliases (`gig fast` meaning `gig run quick`) are not part of this change | The user raised them alongside the Q1 answer without asking for them here; the plan lists role aliases as a Non-goal and the shorthand as start-only, so they need their own step | S:60 R:90 A:70 D:75 |

16 assumptions (10 certain, 6 confident, 0 tentative, 0 unresolved).
