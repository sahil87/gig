# Intake: Short flags; a prompt argument for `gig run`

**Change**: 261203-hgnh-short-flags-run-prompt-argument
**Created**: 2026-12-03

## Origin

> Execute step U4 (Short flags; a prompt argument for `gig run`) of the plan at
> /home/sahil/code/sahil87/gig/fab/plans/sahil/26-12-03-gig-quality-of-life.md. Read the whole plan
> first (Decisions and Rules bind you), then implement only the U4 Brief.

One-shot `/fab-new` from the operator queue, in a worktree whose branch is stacked on U3
(`261203-tsr2-role-shorthand-reserved-role-names`, HEAD `3460c36`). No prior conversation: every
decision below comes from the plan, the code on this branch, the toolkit standards, a probe of the
binary built from this branch (throwaway `$HOME`), or is a graded assumption.

The plan file is on gig's `main` (`fab/plans/sahil/26-12-03-gig-quality-of-life.md`, added by
`f06714c`), so Rule 1 is met. **Downstream agents MUST read the plan before planning**:
`/home/sahil/code/sahil87/gig/fab/plans/sahil/26-12-03-gig-quality-of-life.md`. Its sections
"Decisions", "Reference: the contracts → Flags, and the prompt argument", "Rules for the operator"
and "Briefs → U4" bind this change. This intake restates what U4 needs; where the two differ, the
plan wins.

Scope is U4 only. U1 (the roster), U2 (near-miss names) and U3 (role shorthand) are already on this
branch. U5 to U9 (completion, effort checks, `gig doctor`, bounded `gig models`, `gig preset edit`)
and D1 (docs catch-up) are separate changes and MUST NOT be started here. In particular U4 adds no
completion functions for the new short flags (U5) and no `--effort` value warning (U6).

The plan says "the four shipped roles". This branch has five: `session`, `orchestrator`, `worker`,
`review`, `quick`. Nothing in U4 depends on the count.

The change's base branch is `261203-tsr2-role-shorthand-reserved-role-names` (U3), not `main`: the
operator sets it with `fab status set-base-branch` right after `/fab-new`. The PR targets that
branch.

## Why

Two of the plan's "everything is long-hand" findings are left after U3:

1. **No short flags.** The four one-launch overrides are typed many times a day and exist only as
   `--preset`, `--cli`, `--model`, `--effort`. Today `gig who review -c codex` is
   `gig: unknown shorthand flag: 'c' in -c`, exit 2.
2. **`gig run` cannot take its prompt as an argument.** `gig run quick "hello"` is
   `gig: accepts at most 1 arg(s) before --, received 2`, exit 2. The prompt must be piped
   (`echo "hello" | gig run quick`), and a person who types `gig run quick` at a terminal gets a
   silent cursor: gig is waiting on stdin and says nothing.

If this is left, the plan's Goal line `gig run quick "…"   one headless prompt, no pipe needed` is
not met, and the order-of-value claim "after U4 the daily typing is fixed" does not hold.

The approach is fixed by the plan's Decisions (not open at intake):

- **Short flags**: `-p` `--preset`, `-c` `--cli`, `-m` `--model`, `-e` `--effort` on `who`, `start`
  and `run`.
- **Prompt argument**: `gig run <role> <prompt>`: a second positional is the prompt and stdin is not
  read. One positional is still the role, so a prompt argument requires naming the role.
- **JSON**: schema stays 1; nothing a tool parses changes shape. U4 adds no JSON field.
- **Non-goal**: "Colors, pagers, or any output that changes with the terminal, other than the one
  stdin hint in U4."

Alternatives the plan rejected and this change does not revisit: treating a single positional that
is not a role as the prompt (it would make a mistyped role silently become a prompt for `session`),
and a `--prompt` flag (a second spelling for the same thing).

## What Changes

### 1. Short flags `-p`, `-c`, `-m`, `-e` on `who`, `start` and `run`

`lookupRequest.addFlags` in `src/cmd/gig/lookup.go` is the one place the three commands register
their flags. It switches to pflag's `P` variants:

| Long | Short |
|---|---|
| `--preset` | `-p` |
| `--cli` | `-c` |
| `--model` | `-m` |
| `--effort` | `-e` |

`--json` and `--all` get no short form. No other gig command defines `-p`, `-c`, `-m` or `-e`
(checked: every other flag in `src/cmd/gig/` is long-only), and cobra's own `-h` and `-v` do not
collide.

The short forms behave exactly as the long forms in every pflag spelling: `-p x`, `-px`, `-p=x`.
Consequences that follow without extra code but MUST be tested:

- `gig who --all` keeps its rule: `-p` is accepted; `-c`, `-m` or `-e` with `--all` is the same
  usage error as the long form (`--all cannot be combined with a role, --cli, --model or --effort`,
  exit 2). `cmd.Flags().Changed("cli")` is true for either spelling.
- The role shorthand takes them: `gig review -c codex -- --resume` and
  `gig -c codex review -- --resume` both start Codex for `review` with `--resume`.
- Help shows them as cobra prints shorthands (`-c, --cli string   use this agent CLI …`).

### 2. The raw-argument scans treat the short forms as value-taking

`src/cmd/gig/main.go` scans the raw arguments in three places, all driven by `valueFlags`:
`jsonRequested` (is `--json` on, for failures cobra raises before a command runs), `unknownCommand`
(the first positional token) and, through it, `rewriteRoleArgs` in `shorthand.go` (the role
shorthand). Today:

```go
var valueFlags = map[string]bool{"--cli": true, "--model": true, "--effort": true, "--preset": true}
```

`valueFlags` gains `-c`, `-m`, `-e` and `-p`. The token after one of these exact tokens is that
flag's value, even when it looks like `--json` or like a role.

The attached spellings (`-ccodex`, `-c=codex`, and likewise for the long `--cli=codex`) are a single
token that carries its own value, so the token after them is **not** skipped. The existing scans
already do this for any token that starts with `-` and is not in the map; the tests pin it so a
later "prefix match" rewrite cannot break it. A cluster of shorthands such as `-hc x` is not
specially scanned: only the exact two-character token is value-taking, which is also the rule in
cobra's own `stripFlags`.

Probed today (before this change) and required after it:

| Typed | Today | After U4 |
|---|---|---|
| `gig who review -c codex` | `unknown shorthand flag: 'c' in -c`, exit 2 | the `--cli codex` decision |
| `gig who -c --json` | usage error **with** a JSON envelope on stdout | `--json` is the CLI name: exit 1, `gig: unknown CLI "--json" …` on stderr, stdout empty (the existing rule for `--cli --json`) |
| `gig who -c=--json`, `gig who -c--json` | usage error | one token; `--json` is still the CLI name, no envelope |
| `gig bogus -c x` | `unknown command "bogus" for "gig"`, exit 2 | unchanged |
| `gig -c x bogus` | `unknown command "x" for "gig"` | `unknown command "bogus" for "gig"`, exit 2 |
| `gig -c codex review` | `unknown command "codex" for "gig"`, exit 2 | starts `review` on Codex |

One edge to know, not to change: the scans are global, not per command. `gig models -c --json` is a
flag error (`models` has no `-c`) and, because `-c` is now in `valueFlags`, prints no envelope. The
long form `gig models --cli --json` already behaves this way.

### 3. `gig run <role> <prompt> [flags] [-- args…]`

`launchArgs` in `lookup.go` splits a `start`/`run` command line at `--` and today allows at most one
positional before it. It gains a per-command limit: `run` allows two, `start` still allows one.

| Positionals before `--` | `start` | `run` |
|---|---|---|
| 0 | role `session` | role `session`, prompt from stdin |
| 1 | the role | the role, prompt from stdin |
| 2 | usage error, exit 2 (today's message) | the role, then the prompt |
| 3 or more | usage error, exit 2 | usage error, exit 2 |

The usage error keeps today's template with the command's own limit:
`accepts at most 2 arg(s) before --, received 3` for `run`,
`accepts at most 1 arg(s) before --, received 2` for `start` (and so for `gig quick "a"`, which is
`gig start quick a`).

One positional is always the role. `gig run "do it"` stays what it is today:
`invalid role name "do it" (letters, digits, _ and -; …)`, exit 2. No hint is added to that message.

With a prompt argument:

| Definition's `prompt` | Agent argument list | Agent stdin |
|---|---|---|
| `stdin` | `run… extra…` | the prompt text, then end of input |
| `argument` | `run… extra… <prompt>` | `/dev/null` |
| `flag:<name>` | `run… extra… <name> <prompt>` | `/dev/null` |

- The argument is passed **as given**: no trailing-newline stripping (the stripping in `argument`
  and `flag:` modes applies only to a prompt read from stdin), and in `stdin` mode no newline is
  added.
- **gig's own stdin is not read**, in any mode. A caller that leaves a writer open on gig's stdin
  still gets the command back when the agent exits.
- Presence is decided by the positional count, not by content: `gig run quick ""` is a given, empty
  prompt (one empty argument in `argument` mode; immediate end of input in `stdin` mode).
- `--` keeps its meaning. `gig run quick "x" -- --flag` puts `--flag` before the prompt in
  `argument` mode (`run… --flag x`), as a piped prompt does today.
- Everything before delivery is unchanged: the role is validated and looked up as `gig who` does
  (near-miss refusal, hooks, warnings), `launch.Prepare` runs its checks in the same order (no `run`
  command, env references, binary on `PATH`), and each of those failures is raised before anything
  is delivered. Exit codes, signal forwarding and the pass-through of the agent's stdout, stderr and
  exit code are unchanged.
- A prompt that begins with `-` cannot be given as an argument: cobra reads it as a flag, and after
  `--` it is an agent argument, not the prompt. Such a prompt goes on stdin. The `run` help says so.

Where the code goes (Constitution VIII: thin commands, logic in `internal/`): `run.go` passes the
optional prompt down; `src/internal/launch` owns delivery. `Launch.Run` in `exec_unix.go` today
decides between "read all of stdin and append it" and "connect stdin to the child"; it gains the
third source, a given prompt, for which it reads nothing, builds the argument list with the existing
`RunArgv` (no `TrimPromptNewlines`), and gives the child either a reader over the prompt (`stdin`
mode) or a nil stdin (`exec.Cmd` then uses the null device). The exact API shape (a field set before
`Run`, an option, a parameter) is the plan's to choose.

### 4. The stdin hint

Without a prompt argument, when gig's stdin is a terminal, `gig run` prints one line on stderr
before the prompt is read:

```
reading the prompt from stdin; end with Ctrl-D
```

- It is a bare line, like the roster hint: no `gig:` and no `warning:` prefix. Stdout is untouched
  and `--json` does not change it.
- It is printed after every pre-launch check has passed (so a usage error, an unknown preset, a
  missing binary or a CLI with no `run` command never shows it) and before gig reads stdin or starts
  the agent.
- It is printed in all three prompt modes. In `stdin` mode it is the agent, not gig, that reads the
  terminal, but the person is in the same position.
- It is never printed when a prompt argument was given, and never when stdin is a pipe or a file:
  `echo hi | gig run quick` is byte-for-byte what it is today.

The terminal check uses the file mode of stdin (`os.ModeCharDevice`); **no new dependency**
(`go.mod` stays `cobra` + `yaml.v3`). It lives in `src/internal/` as a small function with a unit
test (the Brief requires one). `cmd.InOrStdin()` is an `io.Reader`; only an `*os.File` can be a
terminal.

The null device is also a character device, and it is what a Go caller's child gets when `Stdin` is
nil and what `gig run quick < /dev/null` gives. The detector therefore answers "terminal" only for a
character device that is not the null device (`os.SameFile` against `os.DevNull`, standard library
only), so non-interactive callers see no stray line. The unit test covers: a pipe (no), a regular
file (no), the null device (no), and the character-device case (yes) at the level the function can
be tested without a pseudo-terminal dependency.

### 5. Not changed

- How a role resolves, the lookup order, the hook contract, `gig who`'s output and every JSON
  envelope. No field is added, so Rule 8's "old fields are still there" test has nothing to cover.
- `gig start`: still one positional, still `syscall.Exec`, no stdin hint.
- The role shorthand stays start-only: `gig quick "do it"` is a usage error, not a `run`.
- Prompt delivery from stdin: the three modes, the trailing-newline stripping in `argument` and
  `flag:` modes, and "an empty prompt is an empty argument".
- The help-dump tree's shape: no command is added or removed. `run`'s `usage` string and the
  commands' `text` change because the help changes.

### 6. Help text and docs with the code (plan Rule 9)

- `run`: `Use` becomes `run [role] [prompt] [-- args...]`; `Short` no longer says "from stdin" only
  (for example `Run the agent that plays a role here on a prompt`); `Long` states the two prompt
  sources, that a prompt argument is passed as given and stdin is then not read, the per-mode
  delivery, that a prompt argument requires naming the role, that a prompt starting with `-` goes on
  stdin, and the terminal hint; `Example` gains `gig run quick "summarise the diff"` first and keeps
  a piped example.
- `who`, `start`, `run`: at least one `Example` line each uses a short flag
  (`gig who worker -c codex`, `gig start review -c codex -m gpt-5.6-sol -e xhigh`).
- `start` `Long`: the "at most one argument before `--`" behavior is unchanged; no new text needed
  beyond the flags.
- `docs/site/skill.md`, then `just sync-skill` (a test fails if `src/cmd/gig/skill.md` differs): the
  `gig who …` synopsis shows the short forms; the `gig start|run` line and the "Starting an agent"
  paragraph say `run` takes the prompt as a second argument or on stdin. **The bundle is at exactly
  150 lines and `TestSkill_StaysWithinTheLineBudget` caps it at 150**, so the edit must not add a
  line.
- `README.md`: the "Launching" bullet (`gig run [role]` reads a prompt from stdin …), the sentence
  naming the override flags (add the short forms), and the examples block (add
  `gig run quick "fix the typo"`; keep the piped line).
- Memory files: see Affected Memory.

### 7. Tests, first and through the binary (Constitution IX, VIII; plan Rules 4 and 5)

The failing tests are written and committed **before** the code, in their own commit whose message
starts `test:`. Review rejects the change if tests and the code they cover share a commit, or if a
behavior below has no test. Tests run the built binary with `$HOME` in a temp directory and the fake
agents from `launch_test.go` (`newFake`, `f.cli(name, prompt, extra)`, `f.wantArgv`, `f.read("stdin")`,
`openPipe`) first on a temp `PATH`. No test touches the real `~/.config/gig/` or `~/.local/state/gig/`.

The Brief's list is the minimum. Each row is a required test:

1. **Short equals long.** `gig who review -c codex -m gpt-5.6-sol -e xhigh -p claude-codex` prints
   what the long-flag form prints, in the human form and with `--json`. The attached spellings
   (`-ccodex`, `-c=codex`) give the same result. `gig start` and `gig run` with short flags start
   the agent the long flags start (same argv).
2. **The scans.** `gig who -c --json` treats `--json` as the CLI name: exit 1, stdout empty, stderr
   names `unknown CLI "--json"`. The same "no envelope" holds for `-m`, `-e` and `-p` followed by
   `--json` (extend the loop in `TestJSONFlagDetection`). `gig bogus -c x` and `gig -c x bogus` both
   name `bogus`, exit 2.
3. **Shorthand with short flags.** `gig review -c codex -- --resume` and
   `gig -c codex review -- --resume` pass `--resume` to Codex.
4. **`--all`.** `gig who --all -c codex` (and `-m`, `-e`) exits 2; `gig who --all -p claude-codex`
   works.
5. **Prompt argument, three modes.** `gig run quick "do it" --cli <fake>` delivers `do it` on the
   agent's stdin for a `stdin` definition (exactly those bytes, no newline added), as the last
   argument for `argument`, and after the flag for `flag:-p`; in the last two the agent's stdin is
   empty. gig's own stdin is an open pipe nobody writes to or closes (`openPipe`) and the command
   still returns. The agent's exit code, stdout and stderr pass through.
6. **As given.** A prompt argument with trailing newlines arrives with them in `argument` and
   `flag:` modes. `gig run quick ""` passes one empty argument.
7. **Counts.** `gig run quick "a" "b"` exits 2 with the `at most 2` message, starts no agent and
   reads no stdin. `gig start quick "a"` exits 2 as today. `TestStartRun_UsageErrors` runs the cases
   `{"a","b"}` and `{"a","b","--","c"}` against both commands and expects exit 2; for `run` those
   are now a role and a prompt, so the `run` half of those two cases moves to three positionals. This
   is a test following a changed specification (Test Integrity), not a fixture accommodation.
8. **Piped stdin unchanged.** `echo hi | gig run quick` delivers as today and stderr carries no
   hint. Stdin from a regular file and from `/dev/null` print no hint either.
9. **`--` ordering.** `gig run quick "x" -- --flag` gives `run… --flag x` in `argument` mode and
   `run… --flag -p x` in `flag:-p` mode.
10. **Failures before delivery.** With a prompt argument: a near-miss role (`gig run sesion "x"`)
    exits 2 with the suggestion; a CLI with no `run` command exits 1; with `--json` each prints the
    error envelope; no agent starts.
11. **The terminal detector** has a unit test in its package (section 4).
12. **Help and docs.** `gig who -h`, `gig start -h` and `gig run -h` list `-p, --preset`,
    `-c, --cli`, `-m, --model`, `-e, --effort`; `gig run -h` describes the prompt argument and the
    hint and shows examples after the flags; the help-dump `run` node's usage is
    `gig run [role] [prompt] [-- args...] [flags]`; the skill page and README mention the prompt
    argument and a short flag (following the `TestSkillPage_…` / `TestReadme_…` pattern in
    `main_test.go`); the skill bundle stays within 150 lines.

A binary test of the hint with a real terminal is not required: it needs a pseudo-terminal, which
the standard library does not provide, and the Brief asks for a unit test of the detector.

### 8. Standards check (plan Rule 6) — result: no conflict

Read on 2026-12-03 with `shll standards` and `shll standards <name>`:

- **principles**. №1 non-interactive: nothing prompts for confirmation; the hint is a diagnostic, not
  a question, and it addresses №1's named failure mode (a command waiting on input with nothing
  saying why). The prompt argument makes `run` usable with no pipe. №2: the hint is on stderr,
  stdout stays the agent's, JSON is unchanged. №3: summary first, examples after the flags, help-dump
  walks the tree. №4: usage errors are exit 2 with a message that says what was received. №8: the
  hint is gated on a terminal, as color is. №9: one line.
- **help-dump**. The tree is discovered by walking cobra's commands; shorthands appear in each node's
  verbatim `text`. No node is added, removed or hidden. No schema change.
- **skill**. Flag tables defer to `-h`; the bundle only needs the synopsis and the `run` sentence
  updated, inside the 150-line bound.
- **readme-extraction**. Rule 7 cross-checks README commands and flags against the help-dump; the
  short flags and the prompt argument exist in help in the same change.

### 9. Consumer check

Rule 7 names U1, U2, U7 and U8, not U4. A quick search was still done because `gig run a b` changes
from a usage error to a launch: `hexokit` (`app/backend/internal/riff/gig.go`) builds
`gig run <role> [--preset P]` with the prompt on stdin, and `fab-kit` only mentions
`gig run [role]` in prose. No caller passes two positionals or a short flag, and none depends on
the usage error. No change is needed in either repo.

## Affected Memory

- `cli/commands`: (modify) `### Requirement: gig who` and
  `### Requirement: gig start [role] [-- args...] and gig run [role] [-- args...]` gain the short
  flags; the start/run requirement gains the `run` prompt argument (positional limits per command
  and their messages, the delivery table with a prompt argument, "as given", "stdin is not read",
  the leading-`-` limit) and the terminal hint (text, when, where, the null-device exclusion); the
  `--json` detection paragraph and the unknown-command scan name `-p`, `-c`, `-m`, `-e` as
  value-taking and say attached spellings are one token; `### Requirement: Help text` gains the
  short flags and the `run` prompt text; the design decision "One `lookupRequest` helper registers
  …" is updated, and a decision is added for "the terminal check is the file mode, no dependency".
- `resolution/agent-cli-definitions`: (modify) the `prompt` bullet under how `gig run` applies a
  definition — the prompt is the second argument as given, or else all of stdin with trailing
  newlines stripped; the agent's stdin per mode in each case.

`cli/json-envelope`, `resolution/roles-and-resolver` and `resolution/role-registration` are not
affected: no envelope changes and no role rule changes.

## Impact

- `src/cmd/gig/lookup.go` — `addFlags` (the `P` variants), `launchArgs` (a per-command positional
  limit and the returned prompt).
- `src/cmd/gig/main.go` — `valueFlags` and the comments on the three scans.
- `src/cmd/gig/run.go` — `Use`, `Short`, `Long`, `Example`; passes the prompt and prints the hint.
  `src/cmd/gig/start.go`, `who.go` — examples only.
- `src/internal/launch/exec_unix.go`, `launch.go` — the given-prompt path in `Run`; the terminal
  detector (here or in another `internal/` package), with unit tests in `launch_test.go` or beside
  the detector.
- Tests: `src/cmd/gig/launch_test.go` (run and usage cases), `who_test.go` (`TestJSONFlagDetection`,
  short-equals-long), `shorthand_test.go`, `roster_test.go` (`--all`), `main_test.go` (help, skill,
  README, help-dump).
- `docs/site/skill.md`, `src/cmd/gig/skill.md` (via `just sync-skill`), `README.md`.
- No new dependency. `src/internal/resolve`, the JSON envelope and the role shorthand rewrite are
  not changed. No change in fab-kit or hexokit.
- U5 (completion) registers completion functions on these same flags, short forms included, and U6
  adds a warning on `--effort` values; keep `addFlags` the single registration point.

## Open Questions

None. The plan's "Open decisions" table has no row for U4.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | `-p`, `-c`, `-m`, `-e` are added to `who`, `start` and `run` through `lookupRequest.addFlags`, with identical behavior to the long forms in every pflag spelling | Plan Decision "Short flags" and the U4 Brief name the flags, the commands and the function | S:95 R:85 A:95 D:95 |
| 2 | Certain | `valueFlags` gains the four exact short tokens; attached spellings (`-px`, `-p=x`) are one token and the next token is not skipped | Plan Reference "Flags, and the prompt argument"; the existing scan already treats any other `-` token as self-contained | S:85 R:85 A:90 D:85 |
| 3 | Confident | A shorthand cluster such as `-hc x` is not specially scanned; only the exact two-character token is value-taking | The plan is silent; cobra's own `stripFlags` applies the same two-character rule, and the only boolean shorthands (`-h`, `-v`) end the run in help or version anyway | S:45 R:90 A:80 D:70 |
| 4 | Certain | `run` allows two positionals before `--` (role, prompt), `start` one; three or more for `run` is exit 2 | Plan Decision "Prompt argument", Reference and Brief | S:95 R:80 A:95 D:95 |
| 5 | Confident | The usage message keeps today's template with the command's limit: `accepts at most 2 arg(s) before --, received N` for `run` | The plan gives the exit code, not the wording; reusing the template keeps `start`'s pinned message unchanged | S:50 R:90 A:80 D:80 |
| 6 | Certain | A prompt argument is passed as given, gig's stdin is not read, and delivery follows the Reference table (`stdin`: prompt then end of input; `argument` / `flag:`: agent stdin is the null device) | Plan Reference, stated verbatim | S:95 R:80 A:95 D:95 |
| 7 | Confident | Presence of a prompt is decided by the positional count: `gig run quick ""` is a given, empty prompt | "A second positional is the prompt"; matches today's "an empty prompt is an empty argument" | S:55 R:85 A:80 D:80 |
| 8 | Confident | A prompt beginning with `-` cannot be passed as an argument and goes on stdin; the help says so. No flag-parsing change is made to allow it | Cobra reads it as a flag, and the plan fixes that `--` separates agent arguments; documenting the limit is the smallest honest answer | S:40 R:85 A:75 D:65 |
| 9 | Confident | `gig run "do it"` (one positional) keeps today's invalid-role usage error with no added hint | Plan: "One positional is still the role, so a prompt argument requires naming the role"; the message is not specified to change | S:60 R:90 A:75 D:70 |
| 10 | Confident | The stdin hint is printed in all three prompt modes, after the pre-launch checks pass and before stdin is read or the agent starts, as a bare stderr line unaffected by `--json` | The Reference states the condition (no prompt argument, stdin is a terminal) without a mode; pre-launch failures are specified to come before stdin is read; the roster hint is the precedent for a bare line | S:60 R:90 A:75 D:65 |
| 11 | Confident | The terminal detector is "character device and not the null device" (`os.ModeCharDevice` plus `os.SameFile` against `os.DevNull`), standard library only | The Brief fixes the file-mode check and "no new dependency"; the null device is a character device and is what non-interactive callers commonly pass, so excluding it keeps their stderr clean without contradicting the Brief | S:55 R:90 A:70 D:60 |
| 12 | Confident | Delivery of a given prompt lives in `src/internal/launch` (`Launch.Run`), and the detector in `src/internal/`; `run.go` only passes values and prints | Constitution VIII (thin commands); the stdin-prompt logic already lives there | S:55 R:85 A:85 D:75 |
| 13 | Confident | `run`'s `Use` becomes `run [role] [prompt] [-- args...]` and its `Short` drops "from stdin" | The plan's synopsis is `gig run <role> <prompt> [flags] [-- args…]`; the existing `Use` style brackets optional positionals | S:55 R:95 A:80 D:70 |
| 14 | Certain | The skill bundle edit is line-neutral: it is at 150 lines and the test caps it at 150 | Measured on this branch (the output of `gig skill` is 150 lines); `TestSkill_StaysWithinTheLineBudget` | S:90 R:90 A:95 D:90 |
| 15 | Certain | The `run` half of two `TestStartRun_UsageErrors` cases (`a b`, `a b -- c`) moves to three positionals | Those inputs are now valid by the plan's Decision; Test Integrity says tests follow the specification | S:85 R:90 A:95 D:90 |
| 16 | Certain | Failing tests are committed first in a separate `test:` commit, run the built binary, and use a temp `$HOME` and fake agents on a temp `PATH` | Plan Rules 4 and 5; Constitution VIII and IX | S:95 R:85 A:95 D:95 |
| 17 | Certain | No JSON field, no schema change, no fab-kit or hexokit change; hexokit's `gig run <role> [--preset P]` with a piped prompt is unaffected | Plan Decision "JSON"; consumer search on 2026-12-03 | S:90 R:85 A:90 D:90 |
| 18 | Confident | No binary test drives the hint through a real terminal; the detector's unit test and the "no hint on pipe, file, null device" binary tests are the coverage | The Brief asks for a unit test of the detector; a pseudo-terminal needs a dependency the plan rules out | S:60 R:90 A:75 D:70 |

18 assumptions (8 certain, 10 confident, 0 tentative, 0 unresolved).
