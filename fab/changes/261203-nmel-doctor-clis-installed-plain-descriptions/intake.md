# Intake: `gig doctor`; `INSTALLED` in `gig clis`; plain CLI descriptions

**Change**: 261203-nmel-doctor-clis-installed-plain-descriptions
**Created**: 2026-12-03

## Origin

One-shot `/fab-new` invocation for step **U7** of the operator plan
`/home/sahil/code/sahil87/gig/fab/plans/sahil/26-12-03-gig-quality-of-life.md`. The plan's Decisions
and Rules bind this change, and the plan wins over the usability study where they differ. The plan
file is on gig's `main` (commit `f06714c`), as Rule 1 requires.

> Execute step U7 (`gig doctor`; `INSTALLED` in `gig clis`; plain CLI descriptions) of the plan at
> /home/sahil/code/sahil87/gig/fab/plans/sahil/26-12-03-gig-quality-of-life.md. Read the whole plan
> first (Decisions and Rules bind you), then implement only the U7 Brief.
>
> After /fab-new creates the change, run `fab status set-base-branch <new-change>
> 261203-4z3w-effort-checks-warning-preset-writes`.

How the intake went:

- No question was put to the user. The plan specifies the contract ("`gig clis` and `gig doctor`"
  in its Reference) and U7 has no entry in the plan's Open decisions table. The points the plan
  leaves open are details of output layout and edge cases. Each is recorded as a graded assumption
  below (rows 8 to 21) and is open to `/fab-clarify`.
- `shll doctor` was read as the toolkit's precedent for a doctor command: marker lines with no
  header row, and `--json` printing the full report under the same exit contract.
- The change is stacked on U6. Its base branch is
  `261203-4z3w-effort-checks-warning-preset-writes`, not `main`. The worktree's `HEAD` (`3dc1aa6`)
  is that branch's tip, so U1 to U6 are already present in the code this change edits.
- The plan text speaks of "the four shipped roles". The code on this branch ships five (`session`,
  `orchestrator`, `worker`, `review`, `quick`; change `261203-tuht`, Constitution IV). Wherever this
  intake says "the roster", it means what `gig who --all` lists on this branch.

## Why

Findings 5 and 6 of the plan's Problem list:

1. **Nothing tells you what is broken.** A missing agent binary shows only at launch:
   `gig start --cli agy` fails with `CLI "agy" runs "agy", which is not on PATH`, while `gig clis`
   lists `agy` like every other CLI. A hook whose binary is gone, a `config.yaml` that names a
   deleted preset and a skipped user file each show only as a `warning:` line on some later lookup.
2. **Nothing tells you why a preset won.** On a machine with two user presets and a registered
   hook, `gig who` says `preset claude built-in` and gives no sign that the hook ran and had nothing
   to say.
3. **`gig clis` descriptions are for maintainers.** The shipped descriptions are provenance notes
   (`Claude Code — flags from fab 2.31.1 defaults.yaml (clis.claude), checked against claude
   2.1.325`). A person choosing a CLI, and hexokit's Settings > Agents page which shows the same
   text, gets build history instead of a name.

If nothing changes, the first sign of a broken setup stays a failed launch, and the reason a preset
was picked stays invisible unless you read `gig who --json` sources by hand.

The approach is the plan's: one read-only `gig doctor` that reports every check in one pass, an
`INSTALLED` column so the list itself is honest, and one plain line per shipped description with
the provenance kept in the YAML source as comments.

## What Changes

### 1. `gig clis` gains `INSTALLED`

- Human form: a new `INSTALLED` column between `SOURCE` and `DESCRIPTION`, `yes` or `no`:

  ```
  NAME     SOURCE    INSTALLED   DESCRIPTION
  agy      shipped   no          agy (Gemini)
  claude   shipped   yes         Claude Code
  codex    shipped   yes         OpenAI Codex CLI
  kimi     shipped   no          Kimi CLI; uses your default_model unless a preset names a model
  ```

- JSON: each `result` entry gains `installed` (boolean). Every field it carried before stays with
  the same name, type and meaning: `name`, `source`, `path?`, `description`, `extends?`, `can`
  (Rule 8). Schema stays 1.
- **Installed means** the first element of the definition's flattened `start` is found the way a
  launch finds it. Reuse `launch.Find(cli, argv)` in `src/internal/launch/launch.go`, which is what
  `launch.Prepare` calls for `argv[0]` (`exec.LookPath`; a name with a slash is checked as a path;
  a result in the working directory counts as not found). Do not write a second lookup.
- `internal/clis` cannot import `internal/launch` (launch imports clis), so the installed flag is
  computed outside `internal/clis`: in the command (`src/cmd/gig/clis.go`) or by a small exported
  helper in `internal/launch`. `clis.Summary` gains the `Installed` field; `render.CLIList` gains
  the column.
- `gig clis show <name>` is unchanged in both forms.

### 2. Plain shipped descriptions

The four files in `src/internal/clis/shipped/` get these `description` values, exactly:

| File | `description` |
|---|---|
| `claude.yaml` | `Claude Code` |
| `codex.yaml` | `OpenAI Codex CLI` |
| `agy.yaml` | `agy (Gemini)` |
| `kimi.yaml` | `Kimi CLI; uses your default_model unless a preset names a model` |

The provenance text moves into YAML comments at the top of each file and loses nothing:

| File | Comment must still record |
|---|---|
| `claude.yaml` | flags from fab 2.31.1 `defaults.yaml` (`clis.claude`), checked against claude 2.1.325 |
| `codex.yaml` | flags from fab 2.31.1 `defaults.yaml` (`clis.codex`), checked against codex-cli 0.172.0 |
| `agy.yaml` | flags from fab 2.31.1 `defaults.yaml` (`clis.agy`); not checked, not installed on the authoring machine |
| `kimi.yaml` | flags from fab 2.31.1 `defaults.yaml` (`clis.kimi`), checked against kimi 2.7.3; ships no model, so kimi uses the user's `default_model` |

What pins the old text today (the Brief asks for this check):

- `src/cmd/gig/clis_test.go:117`, in `TestClis_ListsShippedDefinitions`: asserts the claude
  description contains `2.31.1`. Replace with an assertion of the four plain descriptions.
- `docs/memory/resolution/agent-cli-definitions.md`: line 20 ("shipped ones record their
  provenance"), line 121 ("The definitions record their provenance in `description`") and line 136
  ("The descriptions record checks against …"). Updated at hydrate; listed under Affected Memory.
- Nothing in fab-kit or hexokit pins the text (see Consumer check).

### 3. `gig doctor [--json]`

A new root command in `src/cmd/gig/doctor.go`, registered in `newRootCmd`. It takes no positional
argument and one flag, `--json`. It is read-only: it never runs model discovery, never reads or
refreshes the model cache contents, never touches the network and writes nothing under the config
root or the state directory. Logic lives in `src/internal/` (Constitution VIII); the command parses
flags, calls in and prints.

**Exit codes**: 0 when no check is `fail`, 1 when any is, 2 for a usage error. The aggregation rule
is "any FAIL means exit 1" (principle 4). `WARN` never changes the exit code.

#### Checks

In this order. The table is the plan's, with the detail text this intake proposes.

| Check | OK | WARN | FAIL |
|---|---|---|---|
| Config root | `$HOME` set and `~/.config/gig` readable or absent | — | no `$HOME`; the root exists but cannot be read |
| Each CLI definition | binary installed | not installed and no role in the roster here resolves to it | not installed and a role in the roster here resolves to it: names the CLI and the roles |
| A definition's `env` references | every named variable set | a variable unset, CLI unused here | a variable unset, CLI used here. Names only, never values |
| User files, one check per directory: `clis/`, `presets/`, `roles.d/`, `hooks.d/` | all read | a file or entry was skipped: the loader's own warning text | — |
| `config.yaml` | names a usable preset, or names none | names a preset that is not defined; or the file was skipped by the loader | — |
| Nearest `gig.yaml` | names a usable preset, names none, or there is no `gig.yaml` | names a preset that is not defined | — |
| Each hook | its `argv[0]` is found (`exec.LookPath`, as a hook run finds it) | not found | — |
| Model cache directory | writable or absent | exists and is not writable | — |

Rules for the checks:

- **"The roster here"** is what `gig who --all` resolves from the current directory with no flags:
  every known role, hooks included, in registry order. A CLI is "used here" when at least one role's
  decision has that CLI. Doctor resolves the roster through the same path the roster command uses
  (`loadLookup` and `lookup.resolve` in `src/cmd/gig/lookup.go`, `runRoster` in `roster.go`); it
  does not re-implement resolution.
- **CLI check**: one per definition `gig clis` lists, in that order, shipped and user. Installed is
  the same test as section 1.
- **`env` check**: one per definition that has at least one `env` reference; a definition with none
  gets no line. A variable that is set but empty counts as unset, the rule `launch.Env` applies at
  launch. The detail names the variables (`$MOONSHOT_API_KEY`); a value never appears in any
  output, set or unset (Constitution VII).
- **User files**: the loaders already collect what they skipped (`clis.Set.Warnings`,
  `presets.Set.Warnings`, `roles.Registry.Warnings`, `hooks.Set.Warnings`). Doctor reports those
  texts verbatim. Attribute by loader, not by parsing the warning string. Problems reading
  `config.yaml` (`config.Machine.Warnings`, which `presets.Load` folds into its own list) belong to
  the `config.yaml` check, not to `presets/`.
- **Model cache directory** is `<models.StateDir()>/models`. The check must not create a file to
  test writability; use an access check on the directory. Absent is OK.
- A role that fails to resolve (for example a preset that names a CLI with no definition) is a
  `FAIL` line naming the role and carrying the error text. Doctor still prints every other check.
  "Used here" is computed from the roles that did resolve.
- With no `$HOME` the config root check is the only one that can run: doctor prints that `FAIL`,
  the summary, no `Here` section, and exits 1.

#### Human form

One line per check on stdout, no header row: status, check name, detail, aligned with the shared
`columns` renderer in `src/internal/render` (three spaces between columns). Then one summary line.
Then a blank line and the `Here` section. A user-files directory with several skipped entries
prints one `WARN` line per loader warning.

```
OK     config root           /home/u/.config/gig
WARN   cli agy               "agy" is not on PATH; no role here uses it
OK     cli claude            /usr/local/bin/claude
FAIL   cli codex             "codex" is not on PATH; worker, review and quick resolve to it here
FAIL   env claude-moonshot   $MOONSHOT_API_KEY is not set; worker resolves to it here
OK     clis/                 all read
WARN   presets/              skipping /home/u/.config/gig/presets/broken.yaml: invalid YAML: …
OK     roles.d/              all read
OK     hooks.d/              all read
WARN   config.yaml           names preset "gone", which is not defined
OK     gig.yaml              none found
WARN   hook hexokit          "rk" is not on PATH
OK     model cache           /home/u/.local/state/gig/models (absent)
13 checks: 7 ok, 4 warn, 2 fail
```

With everything in place every check line starts with `OK` and the summary reads
`N checks: N ok, 0 warn, 0 fail`.

Stdout is the report; stderr is empty unless doctor itself fails. The loader warnings are the
content of the report, so doctor does not repeat them as `warning:` lines on stderr.

#### The `Here` section

How the preset was picked for `session` from the current directory: one line per source in lookup
order (each hook in run order, then `config.yaml`, then the nearest `gig.yaml`, then the built-in),
each with what it did, and the source that won marked with `*` in the first column. `--preset` is
not a source here because doctor takes no `--preset`.

```
Here
    hook hexokit   nothing to say
    config.yaml    names no preset
    gig.yaml       none found
*   built-in       named "claude"
```

With a hook that answers, the hook's line carries the label `gig who` prints for it, source text
included, and is marked:

```
Here
*   hook hexokit (group infra)   named "fable-codex-kimi"
    config.yaml                  names no preset
    gig.yaml                     none found
    built-in                     named "claude"
```

Outcome texts:

| Source | Outcomes |
|---|---|
| hook | `named "x"`; `named "x" (not defined)`; `nothing to say`; `failed: <reason>` (could not start, a non-zero exit status, invalid output, an invalid preset name); `timed out`; `not asked` (an earlier hook's answer already won, so this one was never started) |
| `config.yaml` | `named "x"`; `named "x" (not defined)`; `names no preset` |
| `gig.yaml` | `named "x"`; `named "x" (not defined)`; `names no preset`; `none found` |
| built-in | `named "claude"` |

A source below the winner still shows what it names, with no mark, the same way `gig who` keeps a
shadowed value visible in `sources`.

**Hook runs.** Doctor asks hooks exactly as a bare `gig` does: once per role while resolving the
roster, each with the normal 300 ms limit (`hooks.Timeout`). The `Here` section is drawn from the
`session` role's resolution and starts no hook of its own.

**`internal/hooks` gains a per-hook record.** `hooks.Outcome` today holds only `Winner`,
`Undefined` and `Warnings`. Add a record per hook that was asked, in run order: the hook's name and
what it did (named a usable preset, named an undefined preset, nothing to say, failed with a
reason, timed out), with the preset and source text when it answered. `Set.Run` keeps its
behavior and cost: it still stops at the first usable answer, starts no extra process and returns
the same `Winner`, `Undefined` and `Warnings`. A hook after the winner has no record, which is what
doctor prints as `not asked`. The resolver passes the records through to its caller so doctor reads
them from the session resolution; `selectPreset` in `src/internal/resolve/select.go` stays the one
place that picks the preset.

#### JSON form

`gig doctor --json` prints one schema-1 success envelope. `result` is:

```json
{
  "checks": [
    {"name": "config-root", "status": "ok", "detail": "/home/u/.config/gig"},
    {"name": "cli:codex", "status": "fail", "detail": "\"codex\" is not on PATH; worker, review and quick resolve to it here"}
  ],
  "here": {
    "role": "session",
    "preset": "claude",
    "sources": [
      {"source": "hook", "name": "hexokit", "outcome": "nothing to say", "used": false},
      {"source": "config", "outcome": "names no preset", "used": false},
      {"source": "repo", "outcome": "none found", "used": false},
      {"source": "built-in", "outcome": "named \"claude\"", "used": true}
    ]
  }
}
```

- `status` is `ok`, `warn` or `fail`. `checks` is in the printed order.
- Check names: `config-root`, `cli:<name>`, `env:<cli>`, `files:clis`, `files:presets`,
  `files:roles.d`, `files:hooks.d`, `config.yaml`, `gig.yaml`, `hook:<name>`, `model-cache`, and
  `role:<name>` for a role that failed to resolve.
- `here.sources[].source` is `hook`, `config`, `repo` or `built-in`. `name` is present on hook rows
  only and is the hook's name. Exactly one entry has `used: true`.
- The shape is the plan's Reference shape and nothing more. The envelope has no top-level
  `sources`. `warnings` is `[]`.
- When a check fails, the envelope is still the success envelope with the full result, and the exit
  code is 1. `main.go` already has a way to exit with a code and print nothing more
  (`exitCodeError`); use that mechanism or one like it, so no `gig: …` line and no error envelope
  follows the report. A usage error (`gig doctor extra`, an unknown flag) prints the error envelope
  with `--json`, exit 2, as every command does.
- With no `$HOME`, `here` is `null`.

### 4. What a new root command touches

- **Reserved names.** Reserved role names come from the command tree at run time, so
  `gig role add doctor --by t` is refused from this change on, with no list to edit. A `roles.d`
  file that already registers `doctor` stays reachable as `gig start doctor`; `gig doctor` is the
  command (plan decision "Commands win").
- **Help.** `doctor` gets `Short`, `Long` with an exit-code line, and `Example`, in the shape of
  the other commands. The root `Long` names it in its list of what the build can do. The `clis`
  `Long` says what `INSTALLED` means.
- **help-dump.** The tree gains `doctor`. `TestHelpDump_Envelope` in `src/cmd/gig/main_test.go`
  lists the expected commands.
- **Completion.** `completionRootCommands` in `src/cmd/gig/complete_test.go` lists the root
  commands and gains `doctor`. `doctor` takes no arguments and offers no file completion.
- **`valueFlags`, `jsonRequested`, `unknownCommand`** in `main.go` need no change: `doctor` adds no
  value-taking flag.

### 5. Docs with the code (Rule 9)

- `docs/site/skill.md`, then `just sync-skill` to refresh `src/cmd/gig/skill.md`. The page is at
  150 of 150 lines and a test enforces the budget, so adding `gig doctor` and `INSTALLED` means
  tightening lines elsewhere on the page. It describes `gig doctor` only once the command exists in
  the same change.
- `README.md`: the command list gains `gig doctor`; the `gig clis` line mentions `INSTALLED`.
- Help text and the help-dump and completion expectations, as in section 4.
- Memory files: see Affected Memory.

### 6. Tests first (Rule 4, Constitution IX)

The failing tests are written and committed first, in their own commit whose message starts with
`test:`. The code follows in later commits. Tests run the built binary and assert on stdout, stderr
and the exit code, with `$HOME` in a temporary directory and fake agent CLIs on a temporary `PATH`,
as `src/cmd/gig/*_test.go` already do (helpers `runEnv`, `opts`, `writeCLI`, `writePreset`,
`writeConfig`, `writeRoles`, `snapshotFiles`; the fake discovery scripts in `models_test.go` count
their runs). No test reads or writes the real `~/.config/gig/` or `~/.local/state/gig/`.

Behavior to test, the Brief's list as the minimum:

- `gig clis` shows `INSTALLED` `yes` for a CLI whose fake binary is on `PATH` and `no` otherwise;
  `--json` carries `installed` and every field it carried before (`name`, `source`, `path` for a
  user definition, `description`, `extends` where set, `can`).
- The four shipped descriptions are the plain lines of section 2.
- `gig doctor` with everything in place prints only `OK` lines and exits 0.
- The active preset's worker CLI missing from `PATH`: a `FAIL` naming the CLI and the role, exit 1.
  A CLI no role uses missing: `WARN`, exit 0.
- An unset `env` reference on a used CLI: `FAIL` naming the variable. With the variable set, its
  value appears nowhere in stdout or stderr, in either form.
- A broken user preset file, a `config.yaml` naming an undefined preset and a hook whose binary is
  missing: one `WARN` each, exit 0.
- `Here`: with one hook that prints nothing and no `config.yaml`, the lines read hook `nothing to
  say` and the built-in marked as used. With a hook that answers, that hook is marked and its
  source text shown. A hook that sleeps past the limit shows `timed out`.
- `gig doctor --json` matches the result shape of section 3: `checks` entries with `name`,
  `status`, `detail`; `here` with `role`, `preset`, `sources` entries with `source`, `outcome`,
  `used`, and `name` on hook rows.
- `gig doctor` runs no discovery (a user CLI whose `discover.argv` is a recording script: zero
  runs) and writes nothing under the config root or the state directory (a file snapshot before
  and after is identical; a state directory that did not exist still does not).
- Also covered: `gig doctor --json` with a `FAIL` prints the success envelope and exits 1;
  `gig doctor extra` exits 2; `gig role add doctor --by t` exits 1 and writes nothing; `doctor` is
  in the help-dump tree and in root completion.
- `internal/hooks` unit tests for the per-hook record: each outcome kind, run order, and that a
  hook after a winner is not started and has no record.

### Standards check (Rule 6)

Read on 2026-12-03 with `shll standards principles`, `help-dump`, `skill` and `readme-extraction`.
**No conflict.** What each asks of this change:

| Standard | Bearing on U7 | Result |
|---|---|---|
| principles 1 (non-interactive) | `doctor` prompts for nothing | met |
| principles 2 (stdout data, stderr diagnostics; `--json`; additive fields) | the report is stdout; `--json` offered; `installed` is a new optional field, nothing renamed | met |
| principles 3 and help-dump | `doctor` is a visible Cobra command, so the walked tree lists it; a test pins it | met, with the test |
| principles 4 (exit codes; aggregators state their rule) | "any FAIL means exit 1" is the rule the standard cites from `shll doctor`; documented in `Long` | met |
| principles 5 (read or write clear from the name) | `doctor` is read-only by contract, as `shll doctor` is; the help says so | met |
| principles 6 (stateless) | every check is re-derived at call time; nothing cached | met |
| principles 8 (graceful degradation) | a missing agent CLI is reported as `not installed` (`INSTALLED no`, a `WARN`), never a crash | met |
| principles 9 (bounded output) | one line per check plus one per loader warning; bounded by the number of definitions, hooks and skipped files on the machine | met |
| skill | 150-line budget, static, byte-identical to `docs/site/skill.md`, drift-guard test | **constraint**: the page is at 150 of 150 lines |
| readme-extraction | README command accuracy is cross-checked against help-dump; `gig doctor` exists in the same change | met |

### Consumer check (Rule 7)

Searched `main` of fab-kit (`9cf118ae`) and hexokit (`d80dbd72`) on 2026-12-03 for callers that
depend on the human form of `gig clis`, on the shipped description text, or that would collide with
a new `doctor` command. **Nothing breaks.**

| Repo | Finding | Effect of U7 |
|---|---|---|
| fab-kit | Mentions `gig clis show <cli>` only inside error and help strings (`dispatch_start.go:576`, `pane_open.go:102`, `resolution.go:95`, `batch.go:31`) and `gig clis` in a retired-config hint (`configupgrade/retired.go:21`). It never runs `gig clis` or parses its output. Its gig client (`internal/gig/gig.go`) calls `who` | none; `clis show` is unchanged |
| hexokit | `app/backend/internal/gigsettings/client.go:199` runs `gig clis --json` and decodes into `CLI{name, source, description, can}` (`types.go:31`) with plain `json.Unmarshal`, no `DisallowUnknownFields` | the new `installed` field is ignored; the description shown in Settings > Agents becomes the plain line |
| both | No caller reads the human form of `gig clis`. No test pins a shipped description. Neither registers a gig role or hook named `doctor` (hexokit registers one hook via `gig hook add`, `riff/gig.go:295`); each has its own `doctor` command in its own binary, which is unrelated | none |

## Affected Memory

- `cli/commands`: (modify) `gig clis` gains the `INSTALLED` column and its meaning; new requirement
  for `gig doctor` (checks, statuses, human form, the `Here` section, exit codes, read-only
  guarantees); `doctor` among the reserved names and in the exit-code and help requirements
- `cli/json-envelope`: (modify) `gig clis` entries gain `installed`; new `gig doctor` result shape;
  a success envelope with exit 1 when a check fails
- `resolution/agent-cli-definitions`: (modify) `description` is one plain line; shipped provenance
  lives in YAML comments; what "installed" means for a definition
- `resolution/context-hooks`: (modify) the per-hook record in `hooks.Outcome` and how doctor's
  `Here` section reads it; hooks past the winner are not asked

## Impact

- **New**: `src/cmd/gig/doctor.go`, `src/cmd/gig/doctor_test.go`, and a package or file under
  `src/internal/` for the check logic (the plan stage picks the name; `internal/doctor` is the
  obvious one).
- **Modified code**: `src/cmd/gig/main.go` (register the command, root `Long`),
  `src/cmd/gig/clis.go`, `src/internal/clis/definition.go` (`Summary.Installed`),
  `src/internal/clis/shipped/*.yaml`, `src/internal/render/render.go` (`CLIList`, doctor
  renderers), `src/internal/hooks/hooks.go` (per-hook record), `src/internal/resolve/resolve.go`
  (pass the records through), possibly `src/internal/launch/launch.go` (an exported installed
  helper) and `src/cmd/gig/roster.go` or `lookup.go` (share the roster loop with doctor).
- **Modified tests**: `clis_test.go`, `main_test.go` (help-dump tree, docs assertions),
  `complete_test.go` (root command list), `role_test.go` (reserved name), `hooks_test.go`,
  `render_test.go`.
- **Docs**: `README.md`, `docs/site/skill.md`, `src/cmd/gig/skill.md` (synced copy).
- **JSON contract**: additive only. `gig clis --json` gains one field; `gig doctor --json` is new.
- **Dependencies**: none added. The writability probe uses the standard library.
- **Consumers**: none must change (Consumer check).
- **Not touched**: how a role resolves, the lookup order, the hook contract (stdin, timeout,
  answer format), model discovery and its cache, `gig clis show`, `gig models` (that is U8).

## Open Questions

None blocks the change. The assumptions graded Confident below (rows 9 to 20) are the places where
the plan leaves a detail open; `/fab-clarify` can revisit any of them. The four with the least
support in the plan are row 14 (a hook after the winner shows `not asked`), row 17 (a role that
fails to resolve is a `FAIL` line and doctor continues), row 10 (the JSON check names) and row 20
(loader warnings are not repeated on stderr).

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Scope is the U7 Brief only: `gig doctor`, `INSTALLED` in `gig clis`, plain shipped descriptions. `gig models` (U8) and preset editing (U9) are untouched | The invocation says "implement only the U7 Brief"; the plan's step table separates them | S:95 R:85 A:95 D:95 |
| 2 | Certain | `gig doctor` is read-only, never runs discovery, never touches the network; exit 0 with no FAIL, 1 otherwise, 2 for usage errors | Plan Decisions table, "do not reopen at intake" | S:95 R:80 A:95 D:95 |
| 3 | Certain | `INSTALLED` sits between `SOURCE` and `DESCRIPTION` with `yes`/`no`; JSON entries gain boolean `installed`; installed means `start[0]` is found by `launch.Find`, the lookup a launch uses | Plan Reference and the Brief's first bullet | S:95 R:85 A:90 D:90 |
| 4 | Certain | The four shipped descriptions are exactly `Claude Code`, `OpenAI Codex CLI`, `agy (Gemini)`, `Kimi CLI; uses your default_model unless a preset names a model`; provenance moves to YAML comments | Plan Reference gives the strings verbatim | S:95 R:90 A:95 D:95 |
| 5 | Certain | Failing tests are committed first in a separate `test:` commit; tests run the binary against a temporary `$HOME` and `PATH` | Plan Rules 4 and 5; Constitution VIII and IX | S:95 R:80 A:95 D:95 |
| 6 | Certain | Standards check: `principles`, `help-dump`, `skill`, `readme-extraction` read; no conflict, one constraint (the skill page is at 150 of 150 lines) | Read with `shll standards <name>` on 2026-12-03; each row checked against the standard | S:90 R:85 A:90 D:90 |
| 7 | Certain | Consumer check: no caller in fab-kit or hexokit `main` breaks; hexokit ignores the new `installed` field and shows the new description text | Searched both repos at `main`; hexokit decodes with plain `json.Unmarshal` | S:90 R:80 A:90 D:90 |
| 8 | Certain | `gig clis show` is unchanged; it does not gain `installed` | The plan adds the column and the field to `gig clis` only and names no other command; `show` prints a definition, not machine state | S:70 R:90 A:80 D:85 |
| 9 | Confident | Doctor's human form has no header row: `STATUS  name  detail` lines through the shared column renderer, then `N checks: X ok, Y warn, Z fail`, then a blank line and `Here` | The plan says "one line per check … then a summary line" and the Brief's test says "prints only `OK` lines". `shll doctor`, the toolkit's reference doctor, prints marker lines with no header | S:60 R:90 A:80 D:70 |
| 10 | Confident | JSON check names are `config-root`, `cli:<name>`, `env:<cli>`, `files:<dir>`, `config.yaml`, `gig.yaml`, `hook:<name>`, `model-cache`, `role:<name>` | The plan fixes the fields (`name`, `status`, `detail`) and not the name values. These are this intake's choice: stable ids in the plan's check order. Nothing consumes them before the release | S:45 R:85 A:65 D:55 |
| 11 | Confident | The `env` check prints one line per definition that has `env` references and none for a definition without; an empty variable counts as unset | "A definition's `env` references" needs references to exist; `launch.Env` treats empty as unset at launch, and doctor should predict the launch | S:60 R:90 A:80 D:70 |
| 12 | Confident | User files are one check per directory; a directory with skipped entries prints one `WARN` line per loader warning, attributed by loader | The plan says the WARN text is "the loader's own warning text"; one line per skipped file names each file; the Brief's "one WARN each" holds | S:55 R:90 A:70 D:60 |
| 13 | Confident | "The roster here" is resolved as `gig who --all` does, so each hook is asked once per role; the `Here` section reuses the `session` resolution and starts no hook of its own | The plan defines the roster as per-role resolution "context hooks included"; "Hooks are run once for this" is read as: `Here` adds no run and no retry | S:55 R:85 A:70 D:60 |
| 14 | Confident | A hook after the winning hook shows `not asked` in `Here`; doctor does not start it | The Brief says "The resolve path keeps its behavior and cost", and `Here` reports how the preset was picked, where that hook played no part. The plan's outcome list does not name this case | S:45 R:85 A:60 D:50 |
| 15 | Confident | `gig doctor --json` with a FAIL prints the success envelope with the full result and exits 1, with no error envelope and no `gig:` line after it | The plan gives one `result` shape and "Exit 0 when no check is `fail`, else 1". `shll doctor --json` does the same ("the same checks and the same exit contract apply"). `exitCodeError` in `main.go` already exits with a code silently | S:60 R:85 A:80 D:75 |
| 16 | Confident | With no `$HOME`, doctor prints the config root `FAIL`, the summary and no `Here` (`here: null` in JSON), exit 1 | The plan's check table makes no `$HOME` a FAIL row, so doctor reports it as a check instead of dying with the usual error; nothing else can be read without the root | S:55 R:85 A:70 D:60 |
| 17 | Confident | A role that fails to resolve is a `FAIL` check `role:<name>` with the error text; the other checks still print, and "used here" counts the roles that resolved | The plan has no row for it. A doctor that stops at the first broken preset would hide the rest of the report | S:40 R:85 A:65 D:55 |
| 18 | Confident | The model cache check looks at `<state dir>/models` with an access check and creates nothing; absent is OK | The plan says "writable or absent" and the Brief says doctor "writes nothing under … the state directory" | S:65 R:90 A:75 D:70 |
| 19 | Confident | `here.sources` keeps exactly the Reference fields (`source`, `name?`, `outcome`, `used`); a hook's source text shows in the human label only, and `name` is the hook name on hook rows | The plan's JSON shape is the specification; the text is already available from `gig who --json` (`sources[].detail`) | S:65 R:85 A:75 D:65 |
| 20 | Confident | Doctor prints the loader warnings as `WARN` checks and not again as `warning:` lines on stderr; the envelope's `warnings` is `[]` | The warnings are the report's content; printing them twice doubles the output for a person and for a caller reading both streams. The plan does not say | S:45 R:90 A:65 D:55 |
| 21 | Certain | The skill page stays within 150 lines by tightening existing lines; no topic page is added | The skill standard sets the budget, a test enforces it, and the standard reserves topic pages for large-scope tools | S:60 R:90 A:85 D:80 |

21 assumptions (9 certain, 12 confident, 0 tentative, 0 unresolved).
