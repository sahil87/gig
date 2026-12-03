# Intake: Role shorthand `gig <role>`; reserved role names

**Change**: 261203-tsr2-role-shorthand-reserved-role-names
**Created**: 2026-12-03

## Origin

> Execute step U3 (Role shorthand `gig <role>`; reserved role names) of the plan at
> /home/sahil/code/sahil87/gig/fab/plans/sahil/26-12-03-gig-quality-of-life.md. Read the whole plan
> first (Decisions and Rules bind you), then implement only the U3 Brief.

One-shot `/fab-new` from the operator queue, in a worktree whose branch is stacked on U2
(`261203-lc1o-near-miss-names-suggestions`, HEAD `e14839d`). No prior conversation: every decision
below comes from the plan, the code on this branch, the toolkit standards, a probe of the binary
built from this branch, or is a graded assumption.

The plan file is on gig's `main` (`fab/plans/sahil/26-12-03-gig-quality-of-life.md`, added by
`f06714c`), so Rule 1 is met. **Downstream agents MUST read the plan before planning**:
`/home/sahil/code/sahil87/gig/fab/plans/sahil/26-12-03-gig-quality-of-life.md`. Its sections
"Decisions", "Reference: the contracts → Role shorthand" and "→ Names", "Rules for the operator" and
"Briefs → U3" bind this change. This intake restates what U3 needs; where the two differ, the plan
wins.

Scope is U3 only. U1 (the roster) and U2 (near-miss names) are already on this branch. U4 to U9 (short
flags and the prompt argument, completion, effort checks, `gig doctor`, bounded `gig models`,
`gig preset edit`) and D1 (docs catch-up) are separate changes and MUST NOT be started here.

The plan says "the four shipped roles". Since it was written, `main` gained a fifth, `orchestrator`
(`5f8e922`, #14), and this branch is rebased onto it. Read "four" as "five" everywhere: `session`,
`orchestrator`, `worker`, `review`, `quick`.

The change's base branch is `261203-lc1o-near-miss-names-suggestions` (U2), not `main`: the operator
sets it with `fab status set-base-branch` right after `/fab-new`. The PR targets that branch.

## Why

Everything a person types is long-hand. Starting the review agent is `gig start review`; the plan's
study lists "no `gig review`" among the things that make gig feel built for the tools that call it
and not for a person at a terminal. U1 already prints, after every bare `gig`, the hint
`gig <role> starts one; gig preset use <name> changes the default; gig -h lists commands`. On this
branch that hint is not yet true: `gig review` is `unknown command "review" for "gig"`, exit 2. U3
makes the hint true.

The risk in a shorthand is that the first word of the command line now has two meanings, a command or
a role, and a typo could start the wrong agent. The plan settles this in its Decisions (not open at
intake):

- **Start only.** `gig <role>` means `gig start <role>`. A pipe on stdin never turns it into `run`.
- **The shorthand never guesses.** A first token that is neither a command nor a known role stays
  `unknown command`, exit 2. The worker fallback for unregistered roles is reachable only through
  `gig who|start|run <role>`.
- **Commands win.** A command name always means the command, and `gig role add` refuses a role named
  like a gig command, so no new registration can be shadowed by a command or shadow a later one.

If the reserved-name rule is left out, a tool could register a role called `run` or `models` that the
shorthand can never reach, and a command added in U7 (`doctor`) could silently change what
`gig doctor` means on a machine that registered a role of that name first.

Alternatives the plan rejected and this change does not revisit: making each role a real cobra
subcommand (the help-dump tree would then vary with what is registered on the machine, and the tree
is a published contract), and letting `gig <unregistered>` fall back to a worker (a typo would start
an agent).

## What Changes

### 1. `gig <role>` runs `gig start <role>`

The contract, from the plan's "Role shorthand":

> `gig <role> [flags] [-- args…]` runs `gig start <role> [flags] [-- args…]` with the same flags,
> passthrough, output and exit codes. The first positional token is found the way `unknownCommand`
> in `src/cmd/gig/main.go` finds it today (skipping flags and the values of value-taking flags,
> stopping at `--`).

**How.** Rewrite the arguments before cobra runs. Today `main()` builds the root with
`newRootCmd(os.Args[1:])` and calls `root.Execute()`, which reads `os.Args[1:]` itself. The change
computes the argument list cobra will see and hands it over with `root.SetArgs(…)`:

| First positional token | Rewrite |
|---|---|
| none (bare `gig`, flags only, or `--` comes first) | none |
| names a root command (see "reserved names" in section 3) | none: commands win |
| a known role, shipped or registered | `start` is added, so cobra runs `gig start <role> …` |
| anything else | none: the existing `unknown command` path, exit 2 |

`report(err, os.Args[1:], …)` keeps scanning the raw arguments for `--json`; adding `start` does not
change that scan's answer.

**The shorthand is not a command.** No `cobra.Command` is added per role, so the help-dump tree is
unchanged and does not depend on the machine's `roles.d`.

**Where `start` goes: at the front of the argument list.** The plan says "insert `start` before it".
Probing the binary built from this branch (`e14839d`) shows why the position matters when a flag
precedes the role:

| Typed today | Result today | Why |
|---|---|---|
| `gig --cli codex who` | works | cobra's command search skips `--cli codex` as a flag and its value |
| `gig --cli codex start review -- --resume` | starts codex with `--resume` | the same |
| `gig --json who` | exit 2, `unknown command "who" for "gig"` | cobra's search treats the token after a flag the root does not define, written without `=`, as that flag's value |
| `gig --json start review` | exit 2, `unknown command "start" for "gig"` | the same |
| `gig start --json review` | starts the agent | `start` is found first |

So placing `start` immediately before the role turns `gig --json review` into
`gig --json start review`, which fails with a message about a word the person never typed. Placing
`start` first gives `gig start --json review`, which works, and for the plan's two required cases
(`gig review --cli codex -- --resume`, `gig --cli codex review -- --resume`) the two placements are
the same thing to cobra: `start` receives `--cli codex review -- --resume` either way. Required
observable behavior: **every flag arrangement in which the first positional token is a known role
behaves exactly as the same line with `start` typed first.** Two edge consequences, accepted:
`gig -h review` prints `gig start`'s help (as `gig review -h` does), and `gig -v review` is a usage
error from `start` (today it prints the version). `gig -h`, `gig -v` and `gig --version` with no
positional are untouched. See Assumption 8.

**Same flags, passthrough, output and exit codes.** Because cobra really runs `start`, nothing is
reimplemented: `--preset`, `--cli`, `--model`, `--effort`, `--json`, the `--` split, the U2 near-miss
check, context hooks, warnings on stderr, the `syscall.Exec` replacement, and every error message and
exit code are `start`'s. `gig review extra` is `start`'s
`accepts at most 1 arg(s) before --, received 2`, exit 2.

**Start only.** `echo hi | gig quick` starts the interactive agent with that pipe as its stdin, as
`echo hi | gig start quick` does. There is no stdin sniffing.

**All five shipped roles** get the shorthand (`gig session`, `gig orchestrator`, `gig worker`,
`gig review`, `gig quick`), and so does every registered role.

### 2. Known roles are needed before dispatch

The rewrite has to know the registered roles before cobra picks a command.

- Load them the way the commands do: `config.Root()` then `roles.Load(root)`
  (`src/internal/roles/registry.go`), and ask `Registry.Known(token)`.
- **Fail-open** (plan Brief; Constitution III): when `$HOME` is missing or empty (`config.Root()`
  errors) or `roles.d` cannot be read (`roles.Load` already returns an empty registry for that), the
  known roles are the shipped five (`roles.IsShipped`). Then `gig review` still becomes
  `gig start review`, and `start` reports the real error exactly as it does today (the `$HOME`
  message, exit 1). A registered role is not known in that situation, so `gig triage` is
  `unknown command`, exit 2.
- **Only when needed.** The registry is read only when there is a first positional token and it does
  not name a root command. `gig who`, `gig start worker`, `gig preset ls`, a bare `gig` and every
  other command line a tool sends pay nothing extra (Constitution III, fast on the resolve path).
- **Warnings.** On the rewrite path this early load prints nothing: `start`'s own lookup loads the
  registry again and prints its warnings once, as today. On the unknown-command path the loading
  warnings are printed to stderr as `warning: <text>` before the error, as U2 does before
  `unknown role`, because a skipped `roles.d` file is exactly what makes a registered role unknown
  (Assumption 12).

### 3. Reserved names: `gig role add` refuses a command name

From the plan:

> Reserved names, which `gig role add` refuses (exit 1, `"run" is a gig command and cannot be
> registered as a role`): every root command name, hidden ones included, taken from the command tree
> at run time so a later command is covered without a list to maintain. A role of that name already
> in a `roles.d` file stays registered and reachable as `gig start <name>`; the shorthand does not
> apply.

- **The set** is read from the root command tree, never typed out as a list of gig's commands: the
  name (and any alias) of every command in `root.Commands()`, hidden ones included. Two cobra details
  decide what "the tree at run time" has to mean (Assumption 9):
  - cobra adds `help` and `completion` to the tree inside `Execute`. `gig role add` runs inside
    `Execute` and sees them; the argument rewrite runs before it and does not, unless it first calls
    cobra's `root.InitDefaultHelpCmd()` and `root.InitDefaultCompletionCmd()` (both exported and
    idempotent in cobra v1.8.1, the version in `src/go.mod`).
  - cobra adds its hidden completion-request command only when the first argument is `__complete` or
    `__completeNoDesc`. Both pass gig's name rule (`^[A-Za-z0-9_][A-Za-z0-9_-]{0,63}$`), so both are
    reserved explicitly through cobra's exported constants `cobra.ShellCompRequestCmd` and
    `cobra.ShellCompNoDescRequestCmd`. Otherwise a role called `__complete` would turn
    `gig __complete …` into `gig start __complete …` and break shell completion (U5 builds on it).

  On this branch the set is: `clis`, `completion`, `help`, `help-dump`, `hook`, `models`, `preset`,
  `role`, `run`, `skill`, `start`, `update`, `who`, `__complete`, `__completeNoDesc`. U7's `doctor`
  joins it without an edit here.
- **One function** computes the set from the root command and is used in three places: the rewrite
  (a reserved token is never rewritten), `gig role add` (refusal), and the suggestion candidates
  (section 4).
- **`roles.Add` gains the refusal.** `src/internal/roles` must not import cobra, so
  `src/cmd/gig/role.go` passes the reserved names in (from `cmd.Root()`); the signature of
  `roles.Add(root, role, tool, about)` grows by one parameter (a list or a predicate; the plan
  stage's choice). The error is a plain (operational) error, exit 1:

  ```
  gig: "run" is a gig command and cannot be registered as a role
  ```

  With `--json` the existing error envelope, code `operational`, the same message. Nothing is
  written: no `roles.d` directory or file is created or changed. The check sits beside the existing
  shipped-name refusal (`"review" is a shipped role and cannot be registered`); no shipped role is a
  command name, so their order cannot be observed.
- **Every `add` of a command name is refused**, including a repeat `add` of one that is already in
  the tool's file (Assumption 10).
- **Reading, listing and removing are unchanged.** `roles.Load` does not skip or warn about a
  command-named role (unlike a shipped name, which it ignores with a warning). `gig role ls`, the
  roster, preset writes and `gig who|start|run <name>` treat it as the registered role it is.
  `gig role rm <name> --by <tool>` still removes it, so a person can clean up. `readForUpdate` does
  not treat it as skipped content, so adding another role to that tool's file still works.

### 4. A first word that is neither stays `unknown command`, with roles among the suggestions

| Typed | Result |
|---|---|
| `gig sesion` | exit 2: `unknown command "sesion" for "gig"; did you mean "session"?` |
| `gig triage` (nothing registered) | exit 2: `unknown command "triage" for "gig"` (no worker fallback, no agent) |
| `gig triag` (with `triage` registered) | exit 2: `unknown command "triag" for "gig"; did you mean "triage"?` |
| `gig wh` | unchanged: `…; did you mean "who"?` |
| `gig bogus` | unchanged: `unknown command "bogus" for "gig"` |

- `commandSuggestionCandidates` in `src/cmd/gig/main.go` (its comment already says "Role shorthand
  can append known roles here after the commands") returns, in this order: the visible root commands
  alphabetically (as today), then the shipped roles alphabetically (`orchestrator`, `quick`,
  `review`, `session`, `worker`), then the registered roles alphabetically. This is the plan's
  tie-break order ("commands, shipped roles, registered roles, each alphabetical"); `suggest.Nearest`
  keeps the earliest candidate on a tie.
- A registered role whose name is reserved is left out of the candidates: the shorthand does not
  apply to it, and it could otherwise surface a hidden command name (`help-dump`) as a suggestion
  (Assumption 11).
- Both callers of `unknownCommandError` get this: `runRoot` (a stray positional) and the root's
  `SetFlagErrorFunc` (`gig sesion --json`, `gig sesion --cli x`). Exit 2 and the `usage` envelope
  code are unchanged.
- `gig start sesion` still says `unknown role "sesion"; did you mean "session"?` (U2). The two
  messages differ on purpose: one names the word as a command position, the other as a role argument.
- Unknown subcommands of `preset`, `hook` and `role` are unchanged.

### 5. A role already registered under a command name

A `roles.d/<tool>.yaml` written before this change (or by hand) may register `models`.

- `gig models` is the command. The shorthand does not apply.
- `gig start models`, `gig who models` and `gig run models` resolve the registered role
  (`registered: true`, no warning).
- `gig role ls` and the roster list it. No warning is added anywhere for it.
- `gig role add models --by <tool>` is refused; `gig role rm models --by <tool>` works.

### 6. Not changed

- `gig who`, `gig run`, the resolver, the lookup order, hooks, presets. `resolve.Resolve` is not
  touched (plan Non-goal).
- JSON: no field added, renamed or retyped; schema stays 1 (plan Rule 8).
- The help-dump tree's shape. Only the `text` of the root, `start`, `role` and `role add` nodes
  changes, captured verbatim from `-h`.
- `gig help <role>`: cobra's help command looks for a command named `<role>`, finds none and prints
  the root help, as today. The shorthand is not a help topic.
- Short flags (`-c`, `-p`, …) and the `valueFlags` scan are U4's. Completion of role names is U5's.
- Nothing in fab-kit or hexokit (plan Non-goal).

### 7. Help text and docs with the code (plan Rule 9)

- **Root help.** `Long` in `newRootCmd` gains the shorthand in a sentence, for example: "`gig <role>`
  starts the agent for a known role, the same as `gig start <role>`; a word that is neither a command
  nor a known role is an error." The root gains an `Example` block (it has none today;
  `examplesAfterFlags` already places examples after the flags), for example:

  ```
    gig
    gig review
    gig review --cli codex -- --resume
    gig who --all
  ```

  This is also where principle №5 is answered (section 9): the help states that `gig <role>` starts
  an agent.
- **`gig start` help** says in one sentence that `gig <role>` is shorthand for it when `<role>` is a
  known role.
- **`gig role` and `gig role add` help.** `gig role` `Long` says "Shipped role names cannot be
  registered"; it becomes shipped role names and gig command names. `gig role add` `Long` gains the
  rule and its exit-code line (`1 a shipped role name or no $HOME`) gains "a gig command name".
- **`docs/site/skill.md`, then `just sync-skill`** (copies to `src/cmd/gig/skill.md`; a test fails
  if the two differ). **The page is at exactly 150 lines and the budget is 150**
  (`TestSkill_StaysWithinTheLineBudget`; the skill standard's hard cap), so every addition is paid
  for by tightening existing text. Places:
  - "Commands", the `gig start|run` bullet (lines 17–18): `gig <role>` is `gig start <role>` for a
    known role; commands win.
  - "Context hooks and roles" (lines 76–79): "a shipped name is refused (exit 1)" becomes a shipped
    or gig command name.
  - "Errors and exit codes" (lines 120–123): exit 1 covers a command-named role; "An unknown
    top-level command or preset suggests the closest near-miss name" now draws on known roles too,
    and an unknown first word is never resolved as a worker.
- **`README.md`.** The Commands block gains a line such as
  `gig review                   # shorthand for gig start review (any known role)`; the "Launching"
  bullet mentions the shorthand; the "Shipped roles" bullet says a gig command name cannot be
  registered. Leave the "There is no release yet" / "Once there is a release" wording alone: that is
  D1's edit. See section 9 for a lint note about this line.
- **Memory files**: see Affected Memory. Hydrate writes them.

### 8. Tests, first and through the binary (Constitution IX, VIII; plan Rules 4 and 5)

The failing tests are written **before** the code and committed **separately, first**, with a message
starting `test:`. Review rejects the change if tests arrive in the same commit as the code they
cover or if a listed behavior has no test. `fab/project/code-quality.md` still says
`test-alongside`; that is a stale line D1 fixes, and Constitution IX plus plan Rule 4 override it.

Command tests run the built binary (`run`, `runEnv`, `startEnv`, `opts`, `errorEnvelope` in
`src/cmd/gig/main_test.go`; `assertNameError` in `names_test.go`) with `$HOME` at a temporary
directory and fake agent CLIs on a temporary `PATH` (`newFake`, `f.agent`, `f.cli`, `f.opts`,
`f.wantArgv`, `f.wantNotRun`, `f.read("pwd")`, `openPipe` in `launch_test.go`; `writeRoles`,
`roleOK` in `role_test.go`). No test reads or writes the real `~/.config/gig/` or
`~/.local/state/gig/`.

Minimum set (the Brief's "Behavior to test", fake agent on `PATH`):

1. `gig review` starts what `gig start review` starts: the same agent arguments, the same working
   directory and the same exit code (run both against the fake `claude` in one shared directory,
   with `GIG_FAKE_EXIT` set to a non-zero code, and compare `argv`, `pwd` and the exit).
2. `gig review --cli codex -- --resume` and `gig --cli codex review -- --resume` both pass `--resume`
   to Codex (the fake `codex` records
   `--dangerously-bypass-approvals-and-sandbox -m gpt-5.6-sol -c model_reasoning_effort=xhigh --resume`).
3. A registered role works: after `gig role add triage --by t`, `gig triage` starts what
   `gig start triage` starts.
4. `gig sesion` exits 2 with `unknown command "sesion" for "gig"; did you mean "session"?`; no agent
   starts. (This replaces the U2 row in `TestCommandNameSuggestions` that pinned no suggestion.)
5. `gig triage` with nothing registered exits 2 with exactly `unknown command "triage" for "gig"`:
   no worker fallback, no warning, no agent.
6. `echo hi | gig quick` still starts interactively: the agent's arguments are `gig start quick`'s
   (not the `run` form) and the agent, not gig, receives `hi` on stdin.
7. `gig role add run --by t` exits 1 with
   `"run" is a gig command and cannot be registered as a role` and writes nothing (no `roles.d`);
   the same for a hidden command name (`help-dump`); with `--json` the `operational` envelope.
8. A `roles.d` file that already registers `models`: `gig models` is still the command (its table,
   not an agent) and `gig start models` still resolves and starts the role.
9. `gig review --json` with the agent missing from `PATH` prints the error envelope, as
   `gig start review --json` does. Use the existing technique for a missing binary: a user CLI
   definition whose `start` names a binary that does not exist (`writeCLI(…, "ghost", …
   gig-test-no-such-bin …)`) and `--cli ghost`, because the real `PATH` follows the fake one in
   tests. Compare stdout, stderr and exit of `gig review --cli ghost --json` with
   `gig start review --cli ghost --json`.

Also to add or update:

- Every shipped role, `orchestrator` included, starts through the shorthand.
- A flag the root does not define before the role: `gig --json review` behaves as
  `gig start --json review` (section 1).
- Cobra's own commands stay commands when a hand-written `roles.d` file registers their names:
  `gig help` prints help, `gig completion zsh` prints a script, `gig __complete ""` answers
  completion; none starts an agent. `gig role add` refuses `help`, `completion` and `__complete`.
- No `$HOME`: `gig review` exits 1 with the same stderr as `gig start review`; `gig triage` exits 2
  as an unknown command.
- Suggestions: a command wins a tie with a role (`gig wh` with a registered role `whx` suggests
  `who`); a shipped role wins a tie with a registered one; a registered role one edit away is
  suggested (`gig triag`); `gig sesion --json` prints the `usage` envelope with the suggestion; a
  command-named registered role is never the suggestion (`gig help-dum` with `help-dump` registered
  by hand keeps the plain message).
- The unknown-command path prints a skipped `roles.d` file's warning before the error; the rewrite
  path prints each loading warning once, not twice.
- `gig review extra` is `start`'s usage error, exit 2.
- A repeat `gig role add models --by t` over a file that already holds `models` is refused and
  leaves the file's bytes unchanged; `gig role rm models --by t` removes it; adding a different role
  to that file works.
- Unit test in `src/internal/roles/registry_test.go` for `Add` with a reserved name (error text,
  nothing written).
- Help and docs tests in the style of `TestRootHelp_DescribesRoster`, `TestSkillPage_DescribesRoster`
  and `TestReadme_ListsRoster`: `gig -h` describes the shorthand and shows an example; `gig role add
  -h` names the command-name refusal; the skill page and the README describe both; the skill line
  budget and drift tests keep passing.
- `TestHelpDump_Envelope` keeps passing and gains an assertion that no shipped role name is a node of
  the tree.
- Existing tests that must keep passing unchanged: `TestUnknownCommandIsUsageError` (`bogus`), the
  other rows of `TestCommandNameSuggestions`, and every `who`/`start`/`run` test (none passes a role
  as the first word). If a fixture conflicts with the new rule, the test is updated to the rule, not
  the code to the test (Constitution, Test Integrity).

### 9. Standards check (plan Rule 6) — result: no conflict

Read on 2026-12-03 with `shll standards <name>`: `principles`, `help-dump`, `skill`,
`readme-extraction`.

| Standard | What it asks of this change | Result |
|---|---|---|
| principles №1 non-interactive | no prompt | met: the shorthand never asks; an unknown word is an error with a suggestion in its text |
| principles №2 stdout data, stderr diagnostics; stable JSON | gig prints nothing on stdout before the agent; errors on stderr; envelope only with `--json` | met: all of it is `start`'s existing behavior; schema 1 untouched |
| principles №3 help is a contract | summary first, examples after flags; help-dump walks the tree | met: the root gains a sentence and an Example block after its flags; the tree is unchanged because the shorthand is not a command |
| principles №4 fail fast, actionable, 0/1/2 | unknown first word exit 2 with what to type; refused registration exit 1 saying why | met |
| principles №5 read or write clear from name and help | **the plan's open decision for U3** | met, reading recorded: starting an agent is not a destructive write (gig changes none of its own state, and `gig who <role>` is the read-only preview of the same decision); the root help states that `gig <role>` starts the agent. `--dry-run` is required of destructive writes only. Assumption 13 |
| principles №6 stateless | computed per call from files and flags | met: the registry is re-read on each call, nothing cached |
| principles №8 graceful degradation | a missing optional source is a skip | met: no `$HOME` or an unreadable `roles.d` falls back to the shipped roles |
| principles №9 bounded output | no unbounded surface | met: one suggestion at most |
| help-dump | hidden `help-dump` emits the tree; `completion`, `help` and hidden nodes dropped; a test pins it | unchanged shape; role names never appear as nodes |
| skill | `docs/site/skill.md` ≤150 lines, static, byte-identical to the embedded copy | a **constraint**, not a conflict: the page is at 150/150, so the new text replaces or tightens existing lines |
| readme-extraction | head/tail structure, absolute links out of the published set, rule 7 command and flag accuracy | met, with a **note**: rule 7's site lint cross-checks README commands against help-dump and may report `gig review` as a command that is not in the tree. The lint is report-only and never blocks the pull, and the line is accurate. Flagged to the operator (Assumption 15) |

### 10. Consumer check

Plan Rule 7 names U1, U2, U7 and U8, not U3: this step changes no existing human output and no exit
code of a command line that works today, except that a first word naming a known role used to be
exit 2 and now starts an agent. A light check was still made against `main` of fab-kit (`9cf118ae`)
and hexokit (`d80dbd72`): no code in either invokes `gig` with a role as the first argument (they
call `who`, `start`, `run`, `role ls`, `preset …`, so the first token is always a command and the
rewrite never applies), and neither registers a role with a command name (hexokit's docs mention
`gig role add triage`). No caller depends on `gig <role>` failing.

## Affected Memory

- `cli/commands`: (modify) a new `### Requirement: Role shorthand gig <role>` (the rewrite to
  `start`, start only, commands win, the fail-open registry load, where `start` is placed and what
  that means for flags before the role); `### Requirement: Unknown subcommand` gains the role
  candidates, their order, the exclusion of command-named roles, and "never a worker fallback";
  `### Requirement: gig role` `add` gains the command-name refusal and its message;
  `### Requirement: Exit codes` row 1 gains "`role add` of a gig command name";
  `### Requirement: Help text` gains the root sentence and Example and the `start`/`role add` text;
  design decisions for "the shorthand is an argument rewrite, not a command per role" and "reserved
  names come from the command tree".
- `resolution/role-registration`: (modify) `### Requirement: Registration files` and
  `### Requirement: Adding and removing` — gig command names (hidden ones and cobra's `help`,
  `completion`, `__complete`, `__completeNoDesc` included) are refused on `add`, kept on read, listed
  and removable; a scenario for a pre-existing `models`; a design decision "command names are refused
  on write but not skipped on read" beside "Shipped role names cannot be registered".
- `resolution/roles-and-resolver`: (modify) `### Requirement: Unknown roles` — the worker fallback is
  reachable only through `gig who|start|run <role>`; a first word that is not a known role is an
  unknown command.

`cli/json-envelope` is not affected: no envelope changes shape.

## Impact

- `src/cmd/gig/main.go` — the argument rewrite (and `root.SetArgs`), the reserved-names function,
  `commandSuggestionCandidates` and `unknownCommandError` (they now need the known roles), the root
  `Long` and `Example`. A new file beside it (for example `shorthand.go`) is fine if `main.go` grows
  past what reads well.
- `src/cmd/gig/role.go` — passes the reserved names to `roles.Add`; `Long` text of `role` and
  `role add`.
- `src/cmd/gig/start.go` — one sentence in `Long`.
- `src/internal/roles/registry.go` — `Add` gains the reserved-name refusal (no cobra import);
  `registry_test.go` gains its unit test.
- `src/cmd/gig/names_test.go` (the `sesion` row), `launch_test.go` or a new `shorthand_test.go`,
  `role_test.go`, `main_test.go` (help, skill, README, help-dump assertions).
- `docs/site/skill.md`, `src/cmd/gig/skill.md` (via `just sync-skill`), `README.md`.
- No new dependency. `src/internal/resolve`, `src/internal/suggest`, `lookup.go`'s lookup path and
  the JSON envelope are not changed. No change in fab-kit or hexokit.
- U4 edits the same `valueFlags` scan the token search uses (short flags); U5 completes role names at
  the root's first word and depends on `__complete` staying a command. Keep the token search and the
  reserved-names function in one place each.

## Open Questions

None. The plan's one open decision for U3 (principle №5) comes with a recommendation and an
instruction to record the reading at intake; it is recorded in section 9 and as Assumption 13. Per
the plan's "Your involvement", only U6 and U9 carry decisions the user may want to settle. The
choices the plan leaves to the implementer are Assumptions 8 to 12, 15 and 21.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | `gig <role> [flags] [-- args…]` runs `gig start <role> …` when the first positional token is a known role (shipped or registered) and not a root command; start only, a pipe on stdin never makes it `run` | Plan "Decisions" (marked "do not reopen at intake") and "Role shorthand" give the rule verbatim | S:95 R:75 A:95 D:95 |
| 2 | Certain | A first token that is neither a command nor a known role stays `unknown command`, exit 2; no worker fallback through the shorthand | Plan Decision "Shorthand never guesses" and the Brief's `gig triage` test | S:95 R:80 A:95 D:95 |
| 3 | Certain | Commands win; a role named like a command that is already in a `roles.d` file stays registered and reachable as `gig start <name>`, and the shorthand does not apply to it | Plan Decision "Commands win" and "Role shorthand", last paragraph; the Brief's `models` test | S:95 R:80 A:95 D:90 |
| 4 | Certain | `gig role add` refuses a name equal to any root command name, hidden ones included: exit 1, `"run" is a gig command and cannot be registered as a role`, nothing written; the names come from the command tree at run time and are passed into `roles.Add` from `role.go`, so `internal/roles` does not import cobra | Plan "Role shorthand" gives the message and exit code; the Brief gives the wiring | S:95 R:85 A:95 D:90 |
| 5 | Certain | The shorthand is an argument rewrite before cobra runs, finding the first positional token as `unknownCommand` does; no command is added per role and the help-dump tree is unchanged | Brief, first and fourth bullets | S:90 R:85 A:90 D:85 |
| 6 | Certain | The registry is loaded before dispatch; a missing `$HOME` or unreadable `roles.d` falls back to the shipped roles, and `start` then reports the real error as today | Brief, second bullet; Constitution III | S:90 R:85 A:90 D:85 |
| 7 | Certain | Unknown-command suggestions draw on visible commands, then shipped roles, then registered roles, each alphabetical; `gig sesion` suggests `session` | Plan "Names" table row "(after U3)" and its tie-break paragraph; the comment U2 left on `commandSuggestionCandidates` | S:90 R:85 A:90 D:90 |
| 8 | Confident | `start` is placed at the front of the argument list, not immediately before the role token, so a flag before the role that the root does not define still reaches `start` (`gig --json review` = `gig start --json review`). Accepted consequences: `gig -h review` prints `gig start` help; `gig -v review` is a usage error | The plan says "insert `start` before it"; the probe shows `gig --json start review` is `unknown command "start"` today because cobra's command search swallows the token after a valueless flag the root lacks. Both placements satisfy the Brief's two flag-position tests | S:60 R:90 A:80 D:60 |
| 9 | Confident | The reserved set is the names and aliases of every root command after cobra's default `help` and `completion` commands are added, plus cobra's completion-request names `__complete` and `__completeNoDesc` taken from cobra's exported constants; the same set stops the rewrite | cobra adds `help` and `completion` inside `Execute` and `__complete` only when invoked, all after the rewrite runs; `__complete` passes gig's name rule and U5 depends on it staying a command. Still no hand-kept list of gig's commands | S:55 R:85 A:80 D:65 |
| 10 | Confident | Every `gig role add` of a command name is refused, a repeat add of an existing one included; `gig role rm`, `roles.Load`, `gig role ls` and the roster are unchanged and add no warning for a command-named role | The plan says `add` "refuses" without exception and that an existing role "stays registered"; leaving `rm` working lets a person clean up | S:65 R:90 A:75 D:65 |
| 11 | Confident | A registered role whose name is reserved is left out of the unknown-command suggestion candidates | The shorthand does not apply to it, so suggesting it would point at the command or expose a hidden command name; the plan does not cover the case | S:50 R:95 A:75 D:65 |
| 12 | Confident | On the unknown-command path the registry's loading warnings go to stderr before the error; on the rewrite path the early load prints nothing because `start` prints them once | U2 prints loading warnings before `unknown role` for the same reason: a skipped `roles.d` file is what makes a registered role unknown. The plan is silent | S:50 R:90 A:65 D:55 |
| 13 | Confident | The plan's open decision for U3: principle №5 ("read or write is clear from the name and help") is met by `gig review` starting an agent | The plan's recommendation ("Yes: starting an agent is not a destructive write, and the root help states it. Record the reading at intake"); gig mutates none of its own state on a launch and `gig who <role>` is the read-only preview | S:80 R:85 A:70 D:75 |
| 14 | Certain | Not changed: `gig help <role>`, `who`, `run`, the resolver, hooks, JSON (schema 1, no field touched), short flags (U4), completion (U5) | Plan Non-goals, Rule 8, and the step table | S:80 R:90 A:85 D:80 |
| 15 | Confident | The README shows `gig review` in its Commands block although the readme-extraction rule 7 lint may report it as absent from help-dump; this is a note for the operator, not a standards conflict | The lint is report-only and "never blocks the pull"; the line is accurate and the plan's own Goal block shows it. Writing only `gig <role>` in prose is the fallback if the warning is unwanted | S:60 R:90 A:65 D:60 |
| 16 | Certain | All five shipped roles get the shorthand; the plan's "four" predates `orchestrator` (#14) | `roles.Shipped` on this branch has five entries and the shorthand is defined over known roles | S:85 R:90 A:95 D:90 |
| 17 | Certain | Tests are written first and committed separately with a `test:` message, run the binary, and use a temporary `$HOME` and fake agents on a temporary `PATH`; `code-quality.md`'s `test-alongside` is overridden | Constitution IX and VIII, plan Rules 4 and 5; D1 corrects the stale line | S:95 R:85 A:95 D:95 |
| 18 | Certain | Standards check: `principles`, `help-dump`, `skill`, `readme-extraction` read; no conflict, one constraint (the skill page is at 150 of 150 lines) and one note (the README lint) | Section 9; each row checked against the standard's text | S:85 R:80 A:85 D:85 |
| 19 | Certain | The change's base branch is `261203-lc1o-near-miss-names-suggestions` (U2), and the PR targets it | The operator's instruction for this step; plan Rule 3: U1 to U9 are a chain | S:95 R:90 A:90 D:95 |
| 20 | Certain | The registry is read before dispatch only when the first positional token is not a root command, so command lines tools send today pay nothing extra | Constitution III (fast on the resolve path); every existing caller's first token is a command | S:75 R:90 A:90 D:85 |
| 21 | Confident | Help: the root `Long` gains a sentence and the root gains an `Example` block; `gig start`, `gig role` and `gig role add` `Long` texts gain a sentence each; the root `Use` stays `gig` | Brief: "Root help (`Long` and an example) documents the shorthand"; the other three follow plan Rule 9 (help text with the code). Exact wording is the plan stage's | S:70 R:95 A:75 D:70 |

21 assumptions (13 certain, 8 confident, 0 tentative, 0 unresolved).
