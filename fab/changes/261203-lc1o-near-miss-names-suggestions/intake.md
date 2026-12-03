# Intake: Names that are nearly right — near-miss roles refused; suggestions for commands and presets

**Change**: 261203-lc1o-near-miss-names-suggestions
**Created**: 2026-12-03

## Origin

> Execute step U2 (Near-miss role names refused; suggestions for commands and presets) of the plan at
> /home/sahil/code/sahil87/gig/fab/plans/sahil/26-12-03-gig-quality-of-life.md. Read the whole plan
> first (Decisions and Rules bind you), then implement only the U2 Brief.

One-shot `/fab-new` from the operator queue, in a worktree whose branch is stacked on U1
(`261203-x93w-roster-who-all-bare-gig`, HEAD `e254981`). No prior conversation: every decision below
comes from the plan, the code on this branch, the toolkit standards, or is a graded assumption.

The plan file is on gig's `main` (commit `f06714c`, `docs: gig usability study and the quality-of-life
plan (#11)`), so Rule 1 is met. **Downstream agents MUST read the plan before planning**:
`/home/sahil/code/sahil87/gig/fab/plans/sahil/26-12-03-gig-quality-of-life.md`. Its sections
"Decisions", "Reference: the contracts → Names", "Rules for the operator" and "Briefs → U2" bind this
change. This intake restates what U2 needs; where the two differ, the plan wins.

Scope is U2 only. U1 (the roster) is already on this branch. U3 to U9 (`gig <role>` shorthand, short
flags, completion, effort checks, `gig doctor`, bounded `gig models`, `gig preset edit`) and D1 (docs
catch-up) are separate changes and MUST NOT be started here.

The change's base branch is `261203-x93w-roster-who-all-bare-gig` (U1), not `main`: the operator sets
it with `fab status set-base-branch` right after `/fab-new`. The PR targets that branch.

## Why

A typo can start the wrong agent. Reproduced by the plan's study on 2026-12-03 and confirmed in the
code on this branch: `gig start sesion` prints `warning: role "sesion" is not registered; resolving it
as a worker` and then starts a **worker** (on the shipped `claude` preset: `sonnet`, with whatever
permission flags the worker start line carries) where the person meant the **session** agent. The
warning scrolls away under the agent's own screen. `gig run sesion` does the same headless, and
`gig who sesion` answers the wrong question with exit 0, so a script that mistypes a role gets a
worker's answer and no failure to branch on.

Two neighbouring mistakes get no help at all:

- `gig wh` prints `gig: unknown command "wh" for "gig"` and nothing else.
- `gig who --preset fable-codex-kim` prints `unknown preset "fable-codex-kim" (known: …)` and leaves
  the reader to find the one-letter difference in a list.

If this is not fixed, U3 makes it worse: `gig <role>` becomes the daily way to start an agent, and a
mistyped first word has to be told apart from a command and from a role with one consistent rule.
U3's `gig sesion` ("unknown command … did you mean session?") reuses the helper and the suggestion
wording this change introduces.

The approach is the plan's decision, not open at intake:

- **Refuse only near misses.** An unknown role that is a near miss of a known role is a usage error
  with a suggestion. Every other unknown role keeps today's behavior (a warning, resolved as a
  worker), because a tool may name a role before registering it and a broken lookup must not stop an
  agent from starting (Constitution III). The plan states this "narrows the first-cut decision 'an
  unregistered role name is treated the same way, with a warning'".
- **One definition of "near".** Damerau-Levenshtein distance 1, or distance 2 when the typed name has
  six or more characters, in one shared helper that the role check, the command suggestion and the
  preset suggestion all use.

Refusing every unknown role was rejected by the first cut and stays rejected. Suggesting without
refusing (keep the worker fallback, add "did you mean") was not chosen: the harm is the wrong agent
starting, and a longer warning does not stop it.

## What Changes

### 1. One edit-distance helper in `src/internal/`

A new small package (proposed `src/internal/suggest`; the name is the plan stage's) with no
dependency on cobra or on any other gig package. Proposed surface:

```go
// Distance is the Damerau-Levenshtein distance between a and b: the fewest
// insertions, deletions, substitutions and swaps of two adjacent characters
// that turn one into the other.
func Distance(a, b string) int

// Nearest returns the candidate nearest to typed when it is a near miss:
// distance 1, or distance 2 when typed has six or more characters. Among
// equally near candidates the earliest in candidates wins. A candidate equal
// to typed is never returned.
func Nearest(typed string, candidates []string) (string, bool)
```

Rules, all from the plan's "Near miss, defined" and "Names":

- **Near miss** = distance 1, or distance 2 when the **typed** name has six or more characters. The
  length that matters is the typed name's, not the candidate's.
- **Nearest wins, then order.** The smallest distance wins. "When several names are equally near,
  suggest the first in the order commands, shipped roles, registered roles, each alphabetical." The
  helper takes an ordered candidate list and keeps the earliest on a tie; each caller builds its list
  in that order.
- **Comparison is exact and case-sensitive**, character by character (runes, since a mistyped command
  token is not bound by the name rule). `Session` is distance 1 from `session` and is therefore a near
  miss of it.
- **Known names are never near misses.** The helper is only consulted for a name that is not known,
  and it never returns a candidate identical to the typed name.
- Variant: the unrestricted Damerau-Levenshtein distance, where a swap of two adjacent characters
  costs 1 and edits may overlap (`sessni` → `sessin` → `session` is 2). The restricted
  optimal-string-alignment form, which makes that pair 3, is not used. See Assumption 5.

Distances for the names used below, computed while writing this intake:

| Typed | Length | Nearest known | Distance | Near miss? |
|---|---|---|---|---|
| `sesion` | 6 | `session` | 1 | yes |
| `quikc` | 5 | `quick` | 1 (a swap) | yes |
| `quibs` | 5 | `quick` | 2 | no: five characters allow distance 1 only |
| `workrs` | 6 | `worker` | 2 | yes: six characters allow distance 2 |
| `sesions` | 7 | `session` | 2 | yes |
| `triage` | 6 | `review` | 5 | no |
| `foo`, `scribe`, `ghost` | 3, 6, 5 | — | ≥ 5 | no (the names today's tests use for the worker fallback) |
| `reviews` | 7 | `review` | 1 | yes when unregistered; resolves normally when registered |
| `triag` (with `triage` registered) | 5 | `triage` | 1 | yes |
| `wh` | 2 | `who` (command) | 1 | yes |
| `bogus` | 5 | `clis`, `hook`, `models` | 4 | no |
| `fable-codex-kim` (with `fable-codex-kimi` defined) | 15 | `fable-codex-kimi` | 1 | yes |
| `claude-codx` | 11 | `claude-codex` | 1 | yes |
| `nope` | 4 | `codex` | 3 | no |

### 2. Near-miss role names are refused in `who`, `start` and `run`

The plan's table:

| Typed | Result |
|---|---|
| `gig who sesion`, `gig start sesion`, `gig run sesion` | exit 2: `unknown role "sesion"; did you mean "session"?` |
| `gig who triage` (unregistered, near nothing) | today's warning and worker fallback, exit 0 |

- **Where.** In the shared lookup path in `src/cmd/gig/lookup.go` so the three commands cannot
  differ: `lookupRequest.resolve` loads the context (`loadLookup()`), and the check runs right after
  that load and **before** `lookup.resolve(role, r.flags)`. It needs the registry
  (`lookup.roles`, a `*roles.Registry`), which is why it cannot live in `roleOf` (which runs before
  the context loads and only checks the name rule).
- **The check.** If `lookup.roles.Known(role)` is false and `Nearest(role, candidates)` finds a name,
  return `envelope.Usage("unknown role %q; did you mean %q?", role, name)`. `envelope.Usage` makes it
  exit 2 and gives the `usage` code in the `--json` error envelope through the existing `report()`
  path in `main.go`. On stderr it reads `gig: unknown role "sesion"; did you mean "session"?`.
- **Candidates.** The known roles: the shipped roles in alphabetical order (`orchestrator`, `quick`, `review`,
  `session`, `worker`), then the registered roles alphabetically (`Registry.RegisteredNames()` is
  already sorted). This is the plan's tie-break order restricted to roles.
- **Nothing else runs.** No context hook is started (hooks run inside `resolve.Resolve`, which is not
  reached), no preset is selected, no agent is prepared or started, and `gig run` does not read
  stdin (stdin is read in `launch`'s `Run`, after the lookup).
- **Loading warnings are still printed** to stderr before the error, as `resolve` already does on a
  failed lookup ("since they may say why"): a skipped `roles.d` file is exactly what can make a
  registered role unknown and so a near miss.
- **Order against other failures.** The name rule (`roleOf`, usage error) and argument-count errors
  come first, as today. A missing `$HOME` fails the context load (exit 1) before the check can run.
  The near-miss check comes before preset selection, so `gig who sesion --preset nope` reports the
  role, not the preset.
- **Unchanged.** A known role (shipped or registered) resolves exactly as today, including a
  registered role that is one edit from a shipped one (`reviews`). An unknown role that is near
  nothing keeps the warning `role "<R>" is not registered; resolving it as a worker`, `registered:
  false`, and exit 0. The roster (`gig who --all`, bare `gig`) only resolves known roles and never
  reaches the check. `resolve.Resolve` itself is not changed (plan Non-goal: "any change to how a role
  resolves").
- **JSON.** No field is added or changed. `gig who sesion --json` prints on stdout
  `{"schema":1,"error":{"code":"usage","message":"unknown role \"sesion\"; did you mean \"session\"?"}}`
  (the existing error envelope) and the same message on stderr, exit 2.

A consequence the plan's rule implies, recorded so nobody is surprised: a role that a preset still
assigns but that no tool registers any more is "unknown". If its name is a near miss of a known role
(for example `reviewer`, eight characters, distance 2 from `review`), `gig who reviewer` changes from
"warning, worker rules, the preset's own values" to exit 2. Registering the role restores it. No
exemption is built (Assumption 7).

### 3. `unknown command` gains a suggestion

| Typed | Result |
|---|---|
| `gig wh` | exit 2: `unknown command "wh" for "gig"; did you mean "who"?` |
| `gig bogus` | exit 2: `unknown command "bogus" for "gig"` (today's message, no suggestion) |

- `unknownCommandError` in `src/cmd/gig/main.go` gains the suggestion. It has two callers and both
  get it: `runRoot` (a stray positional) and the root's `SetFlagErrorFunc` (a misspelt command
  followed by flags the root does not define, for example `gig wh --json` or `gig wh --cli x`). The
  function needs the root command to list candidates, so its signature changes (for example
  `unknownCommandError(root *cobra.Command, name string)`).
- **Candidates** are the root's commands as the command tree holds them at run time, sorted by name,
  **without hidden ones** (so `help-dump` is never suggested). At the time either caller runs, cobra
  has added `help` and `completion`, so they are candidates too (`gig hlep` suggests `help`). Today's
  visible set: `clis`, `completion`, `help`, `hook`, `models`, `preset`, `role`, `run`, `skill`,
  `start`, `update`, `who`. No list is maintained by hand.
- **Commands only in U2.** The plan's row `gig sesion` → `did you mean "session"?` is marked "(after
  U3)": suggestions draw on known roles only once `gig <role>` exists. In U2 `gig sesion` keeps
  today's `unknown command "sesion" for "gig"` with no suggestion, because suggesting `session` would
  point at something that is itself an unknown command until U3. Build the candidate list in one
  place so U3 can append the known roles (shipped, then registered, each alphabetical) after the
  commands.
- Exit code 2 and the `usage` envelope code are unchanged. The rule "reported ahead of any flag
  error" is unchanged.
- **Not in scope:** unknown subcommands of the groups (`gig preset shwo`, `gig hook lst`,
  `gig role lss`). They are reported by cobra's `NoArgs` through `usageArgs`, not by
  `unknownCommandError`, and the plan's "Names" table lists root commands only (Assumption 9).
- Cobra's own suggestion machinery (`SuggestionsFor`, `SuggestionsMinimumDistance`) is **not** used:
  it is plain Levenshtein (a swap counts 2), it also matches on prefixes, its threshold does not
  depend on the typed length, and the plan requires one shared helper for commands, roles and
  presets.

### 4. `unknown preset` gains a suggestion, for every caller

| Typed | Result |
|---|---|
| `gig who --preset fable-codex-kim` (with `fable-codex-kimi` defined) | exit 1, today's message with `; did you mean "fable-codex-kimi"?` before the `(known: …)` list |
| `gig who --preset nope` | exit 1, today's message unchanged |

- `presets.Set.UnknownError` in `src/internal/presets/load.go` gains it. Today:

  ```go
  return fmt.Errorf("unknown preset %q (known: %s)", name, strings.Join(s.Names(), ", "))
  ```

  With a near miss among `s.Names()` (the usable preset names, sorted) it becomes, for example on an
  empty config root:

  ```
  unknown preset "claude-codx"; did you mean "claude-codex"? (known: claude, claude-codex, claude-kimi, codex)
  ```

  Without one it is byte-for-byte today's text:

  ```
  unknown preset "nope" (known: claude, claude-codex, claude-kimi, codex)
  ```

- Candidates are `s.Names()` in its sorted order, so ties go to the alphabetically first name.
- Every caller gets it because they all call `UnknownError`: `--preset` on `who`, `start`, `run` and
  `who --all` (`src/internal/resolve/select.go`), `gig preset show` (`src/cmd/gig/preset.go`), and
  `Copy`, `Use` and `userSource` (behind `mv` and `rm`; `set` and `unset` create a missing preset) in
  `src/internal/presets/write.go`.
- It stays an operational error, exit 1: the plan's table says so, and the name passed the name rule.
- The suggestion draws on every usable name, shipped ones included, also for the write commands
  (`gig preset rm claud` suggests `claude` although a shipped preset cannot be removed). The plan
  says "gains it for every caller"; the follow-up error explains the rest.
- `internal/presets` imports the new helper package. Nothing else about preset loading, flattening or
  validation changes.

### 5. Not changed

- `unknown CLI "<name>" (known: …)` (`src/internal/clis/load.go`), `extends unknown preset`, and the
  preset-write error `"x" is not a known role (known: …)` get no suggestion. The Brief names three
  users of the helper: roles in the lookup, root commands, presets.
- No JSON field is added, renamed or retyped; schema stays 1 (plan Rule 8). Only the `message` text
  of two existing errors gains a clause, and one new usage error exists.
- No flag, no command, no change to the help-dump tree's shape.
- Nothing in fab-kit or hexokit (plan Non-goal).

### 6. Help text and docs with the code (plan Rule 9)

- **Help.** `gig who`, `gig start` and `gig run` `Long` text says, in a sentence each or one shared
  sentence, that a role name that is nearly a known one is refused with a suggestion (exit 2) and
  that other unknown roles resolve as a worker with a warning. Their exit-code lines already list
  "2 usage error". The help-dump test compares against real `-h` output, so it follows; the tree's
  shape does not change.
- **`docs/site/skill.md`, then `just sync-skill`** (copies to `src/cmd/gig/skill.md`; a test fails if
  the two differ). Two places:
  - "Roles and how they resolve" says "An unknown role warns and resolves as a `worker`
    (`registered: false`)." It must add that a near miss of a known role is a usage error with a
    suggestion.
  - "Errors and exit codes" lists what exit 2 covers; add the near-miss role, and that an unknown
    command or preset names the nearest one when there is one.

  **The page is at exactly 150 lines and the budget is 150** (`TestSkill_StaysWithinTheLineBudget` in
  `src/cmd/gig/main_test.go`; the skill standard's hard cap), so these edits are paid for by
  tightening existing text. Do not mention `gig <role>` there: it does not exist until U3.
- **`README.md`.** The "Roles" bullet under what gig owns says a registered role "resolves without a
  warning"; add the near-miss rule there in a clause or sentence. Leave the "There is no release yet"
  / "Once there is a release" wording alone: that is D1's edit.
- **Memory files**: see Affected Memory. Hydrate writes them.

### 7. Tests, first and through the binary (Constitution IX, VIII; plan Rules 4 and 5)

The failing tests are written **before** the code and committed **separately, first**, with a message
starting `test:`. Review rejects the change if tests arrive in the same commit as the code they cover
or if a listed behavior has no test. `fab/project/code-quality.md` still says `test-alongside`; that
is a stale line D1 fixes, and Constitution IX plus plan Rule 4 override it here.

Command tests run the built binary (`runEnv`, `startEnv`, `opts`, `errorEnvelope` in
`src/cmd/gig/main_test.go`) with `$HOME` at a temporary directory and fake agent CLIs on a temporary
`PATH` (the fixtures in `src/cmd/gig/launch_test.go`). No test reads or writes the real
`~/.config/gig/` or `~/.local/state/gig/`.

Minimum set (the Brief's "Behavior to test"):

1. `gig who sesion`, `gig start sesion` and `gig run sesion` each exit 2 with
   `unknown role "sesion"; did you mean "session"?` on stderr and nothing on stdout; **start no
   agent** (the fake agent on `PATH` records no run) and **read no stdin** (for `run`, the test leaves
   a writer open on gig's stdin via `opts.stdinFile` and the command still returns); with `--json`
   each prints the usage error envelope (`code` `usage`, the same message).
2. `gig who triage` (unregistered, near nothing) still warns
   `role "triage" is not registered; resolving it as a worker`, resolves as a worker
   (`registered: false`) and exits 0.
3. A registered role one edit away from a shipped one resolves normally: after
   `gig role add reviews --by t`, `gig who reviews` exits 0 with no warning and `registered: true`.
   Known names are never near misses.
4. An unregistered name one edit from a registered role is refused with that role suggested: with
   `triage` registered, `gig who triag` exits 2 with `did you mean "triage"?`.
5. Distance 2 is a near miss only at six or more characters: `quikc` (a swap, distance 1) is refused
   with `quick` suggested; a five-character name at distance 2 from `quick` (for example `quibs`) is
   not refused and takes the worker fallback; a six-character name at distance 2 (for example
   `workrs`) is refused with `worker` suggested.
6. `gig wh` exits 2 with `unknown command "wh" for "gig"; did you mean "who"?`; `gig bogus` exits 2
   with exactly today's message and no `did you mean`; `gig wh --json` prints the usage envelope with
   the suggestion; a flag after the misspelt command does not hide it (`gig wh --cli x`).
7. An unknown `--preset` one edit from a defined preset names it
   (`gig who --preset claude-codx` → exit 1,
   `unknown preset "claude-codx"; did you mean "claude-codex"? (known: claude, claude-codex, claude-kimi, codex)`);
   one near nothing keeps today's text exactly (`gig who --preset nope`). Also one write-side caller,
   for example `gig preset show claude-codx`, to pin "every caller".

Also to add or update:

- Unit tests for the helper package: distance of equal strings is 0; one insertion, deletion,
  substitution and adjacent swap are each 1; the six-character threshold on the typed name; the
  nearest candidate wins over an earlier but farther one; a tie goes to the earliest candidate; an
  empty candidate list and a far name return nothing; a candidate equal to the typed name is not
  returned.
- No hook is started when a near-miss role is refused (a registered fake hook from
  `src/cmd/gig/hook_test.go`'s fixture records no run).
- `gig sesion` in U2 is still `unknown command "sesion" for "gig"` with no suggestion (commands only;
  U3 changes this test).
- A hidden command is never suggested (`gig help-dum` has no `did you mean "help-dump"`).
- Existing tests that pin today's exact messages keep passing unchanged where nothing is near:
  `TestUnknownCommandIsUsageError` (`bogus`), `presets.UnknownError("a")` in
  `src/internal/presets/load_test.go`, `selectPreset("nope", …)` in
  `src/internal/resolve/resolve_test.go`, `unknown preset "nope" (known: …, mine)` in
  `src/cmd/gig/preset_resolve_test.go`. Existing tests that pass an unregistered role (`foo`,
  `scribe`, `ghost`, `triage`) are all far from every known role in their fixtures (table in
  section 1); if any fixture turns out to register a role within reach of the name it uses, the test
  is updated to the new rule, not the code to the test (Constitution, Test Integrity).
- Help and docs tests in the style of `TestWhoHelp_DescribesRoster` and
  `TestSkillPage_DescribesRoster`: `gig who -h` mentions the near-miss refusal; the skill page
  describes it; the skill line budget test keeps passing.

### 8. Standards check (plan Rule 6) — result: no conflict

Read on 2026-12-03 with `shll standards <name>`: `principles`, `help-dump`, `skill`,
`readme-extraction`.

| Standard | What it asks of this change | Result |
|---|---|---|
| principles №1 non-interactive | no prompt | met: a suggestion is text in an error, never a "did you mean? [y/N]" prompt |
| principles №2 stdout data, stderr diagnostics; stable JSON, new fields optional | errors on stderr; the error envelope on stdout only with `--json`; no field changes | met: schema 1 untouched, only `message` text gains a clause |
| principles №3 help is a contract | summary first, examples after flags; help-dump walks the tree | met: no command or flag added; `who`, `start`, `run` text changes and is captured verbatim |
| principles №4 fail fast with actionable errors: what failed, why, what to do next; 0/1/2 | usage errors 2, operational 1 | met, and the point of the change: the error now says what to type. A near-miss role is a usage error (2); an unknown preset stays operational (1) as the plan fixes it |
| principles №5 read or write clear from name and help | no new mutation | met: this change only refuses a launch |
| principles №6 stateless | computed per call from files and flags | met |
| principles №8 graceful degradation | a missing optional source is a skip | met: only a near miss is refused; other unknown roles still resolve (Constitution III) |
| principles №9 bounded output | no unbounded surface | met: one suggestion, the first nearest |
| help-dump | hidden `help-dump` emits the tree; a test pins it | unchanged shape; `help-dump` stays hidden and is never suggested |
| skill | `docs/site/skill.md` ≤150 lines, static, byte-identical to the embedded copy | a **constraint**, not a conflict: the page is at 150/150, so the new text replaces or tightens existing lines |
| readme-extraction | README head/tail structure, absolute links out of the published set, command and flag accuracy | met: one prose bullet changes; no command or flag is named that does not exist |

### 9. Consumer check (plan Rule 7) — result: no caller breaks

Searched `main` of both repos on 2026-12-03 (`git grep` against the `main` ref) for an unregistered
role name passed to `gig who`, `start` or `run`, and for anything that parses the messages this change
touches.

- **fab-kit** (`/home/sahil/code/sahil87/fab-kit`, `main` at `9cf118ae`). The only client is
  `src/go/fab/internal/gig/gig.go` (`who <role> … --json`). Every role it passes is one of the four
  shipped roles: the fixed stage map in `src/go/fab/internal/agent/gigroles.go` (`intake` → `session`;
  `apply`, `review-pr`, `hydrate` → `worker`; `review` → `review`; `ship` → `quick`),
  `agent.GigRoleSession` in `cmd/fab/batch.go`, the four roles in `internal/setupcheck`, and
  `fab pane open --role`, which validates the value against the stages and the four roles
  (`agent.GigRole`) before calling gig. No unregistered name reaches gig. Its tests that mention
  `role "x" is not registered` run against a fake gig. Nothing parses `unknown command`,
  `unknown preset` or `(known:` from gig; the `unknown CLI … (known: …)` strings in its tests are
  fake-gig fixtures for an error this change does not touch.
- **hexokit** (`/home/sahil/code/sahil87/hexokit`, `main` at `d80dbd72`).
  `app/backend/internal/riff/gig.go` runs `who <role> [--preset P] [--cli C] --json`,
  `start <role> …` and `run <role> …`; the role is `session` (`DefaultRole`), `quick` (`RoleQuick`),
  or a name the user picked from `gig role ls --json` (`ListRoles`) or typed as `rk riff --role` /
  the tutorial's `--role` (checked only for identifier shape). `gigsettings.Client.Show` runs
  `who <role> --preset <name> --json` for each role `gig role ls` lists, so only known roles. Nothing
  matches on gig's `unknown preset`, `unknown command` or `not registered` text
  (`unknown agent preset … (available: …)` is hexokit's own message).

  One behavior difference, not a break: a **mistyped** free-form `--role` that is a near miss
  (`rk riff --role sesion`) used to reach gig's worker fallback. `gig who` now exits 2, and
  `resolveGig` treats any failed lookup as "no answer", so `ResolveAgent` returns its documented
  never-errors floor (the Claude default launcher) instead. With a preset it first logs "gig refused
  the agent preset", retries without it, and lands on the same floor. No code path depends on a
  near-miss name resolving. Surfacing gig's suggestion in hexokit would be a hexokit change and is
  out of scope here (plan Non-goal); it is noted for the operator.

No caller depends on the old behavior, so the step proceeds.

## Affected Memory

- `cli/commands`: (modify) `### Requirement: gig who [role]` and `### Requirement: gig start … and gig
  run …` gain the near-miss refusal (message, exit 2, no hook, no agent, no stdin read, loading
  warnings still printed); `### Requirement: Unknown subcommand` gains the suggestion form, its
  candidates (visible root commands from the tree; commands only until U3) and the unchanged form
  when nothing is near; `### Requirement: Exit codes` row 2 gains "a role name that is a near miss of
  a known role"; `### Requirement: Help text` gains the `who`/`start`/`run` sentence; design decisions
  for "one near-miss helper, three users" (Damerau-Levenshtein, the typed-length threshold, the
  tie-break order) and "the role check sits in the shared lookup, after the context loads, before
  hooks".
- `resolution/roles-and-resolver`: (modify) `### Requirement: Unknown roles` — an unknown role that is
  a near miss of a known role is refused by the command before resolving; the worker fallback applies
  to the rest; a scenario for each. `### Requirement: Preset selection` — the undefined-`--preset`
  message gains the `; did you mean "<name>"?` clause when a usable name is near. The design decision
  `### Unknown roles resolve as workers` is narrowed: its "Rejected: exit 1 on an unknown role — a
  typo … would stop an agent from starting" now reads that a near-miss typo is refused (exit 2) and
  only names near nothing fall back.
- `resolution/presets`: (modify) wherever the `unknown preset "P" (known: …)` message is the stated
  outcome of a preset command (`show`, `use`, `cp`, `mv`, `rm`), note the suggestion
  clause and that it draws on every usable name.
- `resolution/role-registration`: (modify) `### Requirement: Known roles` says a registered role
  "resolves exactly like an unregistered one … only the warning and the `registered` flag differ";
  add that an unregistered name near a known role is refused, and that removing a role's last
  registration can make a still-used near-miss name (`reviewer`) a usage error.

`cli/json-envelope` is not affected: the error envelope's shape is unchanged.

## Impact

- `src/internal/suggest/` (new; name open to the plan stage) — the distance function, the near-miss
  rule and their unit tests.
- `src/cmd/gig/lookup.go` — the role check in `lookupRequest.resolve`, after `loadLookup()`.
  `start` and `run` behavior for known roles and for far unknown roles must not change.
- `src/cmd/gig/main.go` — `unknownCommandError` (signature and suggestion), its two callers, the
  candidate list built from the root's visible commands.
- `src/internal/presets/load.go` — `Set.UnknownError`.
- `src/cmd/gig/who.go`, `start.go`, `run.go` — `Long` text.
- `src/cmd/gig/who_test.go`, `launch_test.go`, `role_test.go`, `preset_resolve_test.go`,
  `main_test.go` (or a new `names_test.go`) — the tests in section 7;
  `src/internal/presets/load_test.go` for the preset message.
- `docs/site/skill.md`, `src/cmd/gig/skill.md` (via `just sync-skill`), `README.md`.
- No new dependency. `src/internal/resolve` is not changed. No change in fab-kit or hexokit.
- U3 builds directly on this: it appends known roles to the command candidates and relies on the
  `unknown command … did you mean` wording. Keep the candidate list in one function.
- Later steps edit the same files (`main.go`, `lookup.go`, `skill.md`, `README.md`,
  `docs/memory/cli/commands.md`), which is why U1 to U9 are a chain.

## Open Questions

None. The plan lists no open decision for U2, and per its "Your involvement" only U6 and U9 carry
decisions the user may want to settle. The choices the plan leaves to the implementer are recorded as
Assumptions 5 to 12.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | In `who`, `start` and `run`, an unknown role that is a near miss of a known role is a usage error (exit 2) with the message `unknown role "<typed>"; did you mean "<known>"?`; other unknown roles keep the warning and the worker fallback | Plan "Decisions" (marked "do not reopen at intake") and the "Names" table give the rule and the message verbatim | S:95 R:75 A:95 D:95 |
| 2 | Certain | Near miss = Damerau-Levenshtein distance 1, or distance 2 when the typed name has six or more characters; one shared helper in `src/internal/` used by roles, commands and presets | Plan "Near miss, defined" and the U2 Brief's first line | S:95 R:85 A:95 D:90 |
| 3 | Certain | The nearest candidate wins; ties go to the first in the order commands, shipped roles, registered roles, each alphabetical; known names are never near misses | Plan "Names", last paragraph, and the Brief's `reviews` test | S:90 R:85 A:90 D:85 |
| 4 | Certain | `unknown command` and `unknown preset` keep their exit codes (2 and 1) and today's exact text when nothing is near; with a near name they gain `; did you mean "<name>"?` (for presets, before the `(known: …)` list) | Plan "Names" table rows for `gig wh` and `--preset fable-codex-kim`; Brief: "`gig bogus` … keeps today's message", "one near nothing keeps today's text" | S:95 R:85 A:95 D:95 |
| 5 | Certain | The distance is the unrestricted Damerau-Levenshtein distance (adjacent swap costs 1; edits may overlap), compared case-sensitively by rune | The plan says "Damerau-Levenshtein distance". The restricted optimal-string-alignment form was assumed first and corrected at review: it lets two-edit typos with an overlapping swap (`sessni`) through to the worker fallback | S:85 R:90 A:85 D:80 |
| 6 | Certain | The role check runs in `lookupRequest.resolve` right after `loadLookup()` and before `resolve.Resolve`: no hook starts, loading warnings are still printed, and it precedes preset selection, so `gig who sesion --preset nope` reports the role | Brief: "in the shared lookup path (`roleOf` or `resolve` in `lookup.go`) … runs after the context loads"; `roleOf` has no registry. Refusing before hooks follows "start no agent" and avoids running a process for a command that will fail | S:75 R:90 A:85 D:75 |
| 7 | Confident | No exemption for an unregistered role that a preset still assigns: if its name is a near miss of a known role (`reviewer` vs `review`) it is refused like any other | The plan defines "unknown" as neither shipped nor registered and makes no exception; registering the role restores it. Flagged in section 2 and to the operator because it changes a case the first cut kept working | S:65 R:80 A:65 D:60 |
| 8 | Certain | In U2 command suggestions draw on commands only; `gig sesion` keeps today's message until U3 adds known roles to the candidates | The plan marks the `gig sesion` row "(after U3)", the U2 Brief tests only `wh` and `bogus`, and U3's Brief owns "`gig sesion` … suggesting `session`". Suggesting `session` before `gig session` works would point at an unknown command | S:80 R:90 A:85 D:75 |
| 9 | Confident | Command candidates are the root's visible commands read from the command tree at run time (so `help` and `completion` are included and the hidden `help-dump` is not); unknown subcommands of `preset`, `hook` and `role` are not changed | The Brief says "`unknownCommandError` in `main.go` gains the suggestion" and the "Names" table shows root commands only; the groups report through cobra's `NoArgs`. Suggesting a hidden maintainer command to a person is noise. Reading the tree means no list to maintain, as U3 requires for reserved names | S:60 R:90 A:75 D:60 |
| 10 | Certain | Preset suggestions draw on `Set.Names()` (every usable preset, sorted) for every caller of `UnknownError`, the write commands included | Brief: "`presets.Set.UnknownError` gains it for every caller (`--preset`, `preset show`, `use`, `cp`, …)"; the `(known: …)` list in the same message is already `Names()` | S:80 R:90 A:85 D:80 |
| 11 | Certain | Cobra's built-in suggestions are not used, and `unknown CLI`, `extends unknown preset` and `not a known role` errors get no suggestion | The plan requires one shared helper with its own distance and threshold; cobra's is plain Levenshtein with prefix matching. The Brief names three users of the helper and no others | S:70 R:90 A:85 D:75 |
| 12 | Confident | The helper is a new dependency-free package (proposed `src/internal/suggest` with `Distance` and `Nearest`); callers build their own ordered candidate lists; `unknownCommandError` takes the root command | Brief: "one edit-distance helper in `src/internal/` and three users". A leaf package lets `internal/presets` and `cmd/gig` both import it. Exact names are the plan stage's | S:60 R:95 A:80 D:65 |
| 13 | Confident | `docs/site/skill.md` documents the near-miss rule within the existing 150-line budget by tightening existing text, and does not mention `gig <role>`; the README's "Roles" bullet gains the rule; D1's "no release yet" wording is left alone | The page is at 150/150 and a test enforces the cap; plan Rule 9 forbids describing a command that does not exist yet; D1 owns the release wording | S:65 R:90 A:85 D:70 |
| 14 | Certain | No JSON field is added, renamed or retyped; schema stays 1; near-miss failures print the existing error envelope under `--json` | Plan Rule 8 and "Names": "With `--json` each of these prints the error envelope as today" | S:95 R:80 A:95 D:95 |
| 15 | Certain | Standards check: `principles`, `help-dump`, `skill`, `readme-extraction` read; no conflict, one constraint (the skill line budget) | Section 8; each row checked against the standard's text | S:85 R:80 A:85 D:85 |
| 16 | Certain | Consumer check: no caller in fab-kit `main` (`9cf118ae`) or hexokit `main` (`d80dbd72`) depends on an unregistered near-miss role resolving or parses the changed messages; a mistyped free-form `--role` in hexokit now lands on its Claude default launcher instead of gig's worker | Section 9; fab passes only the four shipped roles, hexokit passes `session`, `quick`, listed roles, or a user-typed name behind a never-errors fallback | S:85 R:75 A:85 D:85 |
| 17 | Certain | Tests are written first and committed separately with a `test:` message, run the binary, and use a temporary `$HOME` and fake agents on a temporary `PATH`; `code-quality.md`'s `test-alongside` is overridden | Constitution IX and VIII, plan Rules 4 and 5; D1 corrects the stale line | S:95 R:85 A:95 D:95 |
| 18 | Certain | The change's base branch is `261203-x93w-roster-who-all-bare-gig` (U1), and the PR targets it | The operator's instruction for this step; plan Rule 3: U1 to U9 are a chain, each depending on the one before | S:95 R:90 A:90 D:95 |

18 assumptions (14 certain, 4 confident, 0 tentative, 0 unresolved).
