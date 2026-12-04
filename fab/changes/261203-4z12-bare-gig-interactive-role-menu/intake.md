# Intake: A bare `gig` on a terminal shows a menu for picking the role to start

**Change**: 261203-4z12-bare-gig-interactive-role-menu
**Created**: 2026-12-03

## Origin

> On a terminal, a bare `gig` shows an interactive menu for picking the role to start, instead of
> printing the roster. Off a terminal nothing changes.

Conversational. The user asked that typing only `gig` present a menu to select the role to start (as
`wt go` and a bare `hop` offer menus), then asked for a featureful one: horizontal movement over
presets, vertical movement over roles, with the model shown. That conversation produced a design
study, `docs/wiki/gig-menu-study.html` (untracked in this worktree, written against `b52655e`). The
study put five decisions to the user, each with a recommendation. The user answered
**"ok with recommendations - proceed"**, so all five recommendations are taken (3 December 2026).

This intake was created by a promptless dispatch (`/fab-proceed`, `promptless-defer`): no question was
asked while writing it. Everything the conversation settled is recorded below as decided. Points the
conversation left open are graded assumptions in the last section, not decisions.

**Downstream agents MUST read `docs/wiki/gig-menu-study.html` before planning.** It holds the full
design, the terminal rule, the constitution check, the costs and what was set aside. The `<script>` at
the bottom is a working mock: its `grid()`, `models()`, `strip()` and `key()` functions show the
intended frame layout and key handling. This intake restates what the build needs; where the study's
prose and this intake differ on a decided point, the study wins.

This change amends step U1 of the usability study (a bare `gig` prints the roster; shipped in PR #13,
change `261203-x93w-roster-who-all-bare-gig`) and reverses that study's choice to set aside output
that changes with the terminal. It is not a step of `fab/plans/sahil/26-12-03-gig-quality-of-life.md`.

## Why

1. **The pain.** A bare `gig` answers "who plays each role here" and then leaves the user to type the
   next command. Starting a role under a different preset, model or effort means remembering four
   flags and the names that go in them: `gig worker -p codex -m gpt-6-luna -e xhigh`. The sibling
   tools already offer a picker when run with no arguments (`hop` opens `fzf`, `wt go` prints a
   numbered list). gig's two axes are a natural grid: a preset already is a column of the roster (it
   says who plays every role), and roles are its rows.
2. **If it is not done.** The roster stays read-only on a terminal. Trying a preset for one launch
   stays a matter of recalling preset names (`gig preset ls`), model IDs (`gig models`, 367 for Kimi
   on the user's machine) and effort levels by hand.
3. **Why this approach.** The menu builds a command and saves nothing. Every choice in it is one of
   the four one-launch flags gig already has (`-p`, `-m`, `-e`, and the role positional), so the menu
   adds no new concept, no new saved state and no new contract for tools (Constitution VI, II). The
   exact command is on screen before Enter, both as the user would type it and as gig will run it.
   Off a terminal nothing changes, so no tool or agent can meet a prompt it cannot answer (toolkit
   principle 1). The alternatives that were weighed and rejected are listed under "Out of scope".

## What Changes

### 1. When the menu appears (the terminal rule)

A bare `gig` (no arguments; today's `runRoot` with `len(args) == 0` in `src/cmd/gig/main.go`) does one
of two things:

| Situation | A bare `gig` does |
|---|---|
| stdin, stdout and stderr are **all** terminals | The menu, drawn on stderr inline below the prompt. No alternate screen, no mouse; scrollback is kept |
| Any of the three is a pipe or a file (`gig \| less`, `$(gig)`, a tool) | The plain roster on stdout and the hint line on stderr, exit 0, exactly as today |
| `TERM=dumb`, or the window is too small for the frame | The plain roster, as today |
| `NO_COLOR` is set | The menu without color: the cursor is `>`, the selected tab is in brackets, one-launch changes carry `*` |
| `gig who --all`, with or without `--json` | Never a menu. This is the form tools and agents use |
| The roster fails to resolve (no `$HOME`, an unusable preset) | The roster's error and exit code as today. No menu |

- No environment variable and no config key turns the menu off (config-home standard; Constitution
  VI). `gig who --all` is the plain form.
- The roster is resolved **before** the terminal is touched, by the same roster function
  `gig who --all` uses (`runRoster` / `loadLookup` in `src/cmd/gig/roster.go` and `lookup.go`). The
  first frame therefore costs what the roster costs: each context hook is asked once per role, 300 ms
  limit each. Measured in the study: 112 ms with the hexokit hook answering five times.
- The size limit is a number to settle in the build. The mock's frame is 80 columns by 18 rows with
  five roles (13 fixed lines plus one per role). See Assumption 19.
- stdout is data: every frame goes to stderr. A launch writes nothing to stdout, as `start` does
  today.

### 2. The frame: tabs, one roster, a detail strip

Target layout, 80 columns, `here` tab, cursor on the first row (text taken from the mock with the
study's data; the widths come from the shared column-width code, not from fixed numbers):

```text
 gig · russet-perch

   [here]  claude   claude-codex   claude-kimi   claude-nexus   codex  >

   ROLE           CLI      MODEL                                   EFFORT
 > session        claude   claude-fable-5-2                        high
   orchestrator   claude   sonnet                                  medium
   worker         codex    gpt-6.2-sol                             xhigh
   review         codex    gpt-6.2-astra                           xhigh
   quick          kimi     openrouter/moonshotai/kimi-k3.1-pro     -

 preset   fable-codex-kimi   hook hexokit (workspace gig)
 typed    gig session
 runs     claude --permission-mode bypassPermissions -n russet-perch --model
          claude-fable-5-2 --effort high

 ↑↓ role   ←→ preset   m model   e effort   x reset   enter start   q quit

```

The same menu after Right to the `codex` tab, Down to `worker`, `m` (picking `gpt-6-luna`) and `e`:

```text
 gig · russet-perch

    here   claude   claude-codex   claude-kimi   claude-nexus  [codex] >

   ROLE           CLI      MODEL                                   EFFORT
   session        codex    gpt-6-astra                             high
   orchestrator   codex    gpt-6-astra                             medium
 > worker         codex    gpt-6-luna*                             xhigh*
   review         codex    gpt-5.6-sol                             xhigh
   quick          codex    gpt-5.6-luna                            low

 preset   codex   --preset, this launch only
 typed    gig worker -p codex -m gpt-6-luna -e xhigh
 runs     codex --dangerously-bypass-approvals-and-sandbox -m gpt-6-luna -c
          model_reasoning_effort=xhigh

 ↑↓ role   ←→ preset   m model   e effort   x reset   enter start   q quit

```

Parts, top to bottom:

- **Title line**: `gig · <basename of the working directory>`.
- **Tab row**: `here` first, then one tab per preset. The selected tab is in brackets (and, with
  color, highlighted). The row **scrolls** when the labels do not fit: `<` and `>` at the ends say
  more tabs exist on that side, and the window moves so the selected tab is always visible (the
  study's machine has seven labels needing 87 columns). A dot (`•`) follows the name of the preset tab
  that `here` resolves to, **only when every row of `here` shares one preset**.
- **Table**: columns `ROLE`, `CLI`, `MODEL`, `EFFORT`, one line per known role in roster order
  (`roles.Registry.List()`: the five shipped roles, then registered roles by name). Empty model and
  effort cells show `-`, as in the roster. The cursor row starts with `>`. `PRESET` and `SOURCE` are
  not columns here; the detail strip carries them for the highlighted row.
- **Marks in cells**:
  - On a preset tab, a cell whose value differs from the same role's cell on `here` is marked (the
    accent color in the mock). A tab thereby answers "what changes if I start under this preset".
  - A cell changed for this launch with `m` or `e` carries a trailing `*` (and the warning color).
- **Detail strip**, three labelled lines for the highlighted row:
  - `preset`: the preset's name and its source. On `here` the source is the roster's `SOURCE` label
    for that role (`hook <name> (<source>)`, `config`, `repo <path>`, `built-in`). On a preset tab the
    source reads `--preset, this launch only`.
  - `typed`: the equivalent command line, shell-quoted: `gig <role>`, plus `-p <preset>` on a preset
    tab, plus `-m <model>` and `-e <effort>` when changed. On `here` with no change it is `gig <role>`.
    The line MUST be runnable and mean the same launch: for a registered role the shorthand cannot
    reach (a name in the reserved command-name set, see memory `cli/commands` "Role shorthand"), it
    reads `gig start <role> …`.
  - `runs`: the exact start argv gig will exec, shell-quoted (`render.QuoteArgv` of the decision's
    `command.start`), **including the permission-bypass flags**. It wraps onto a second line; anything
    past that is cut with `…`.
- **Key line** and a **message line** (empty unless a key produced a message, for example
  `kimi takes no effort level: its definition lists none`).

Reuse the column-width code in `src/internal/render` (`columns`, `displayWidth`, the cell escaping in
`escapeRosterCell`) instead of writing a second one (`code-quality.md`: no duplicated utilities). The
helpers are unexported today; exporting or wrapping them is the plan's call.

### 3. The first tab is `here`

- `here` is the roster a bare `gig` prints today, resolved with no flag, hooks included.
- Starting from `here` passes **no** `-p`, so hooks, `config.yaml` and the repo's `gig.yaml` decide
  exactly as `gig <role>` does (lookup order in memory `resolution/roles-and-resolver`: `--preset`,
  hook, user config, repo file, shipped `claude`).
- Starting from a preset tab passes `-p <preset>`. `--preset` starts no hook, so a preset tab is
  cheap (8 ms in the study) and is resolved **when first visited**, not up front.
- The cursor starts on `here`, first row. The menu remembers nothing between runs.

### 4. Model and effort, for one launch only

- **`m`** opens the model list of the highlighted row's CLI, with a type-to-filter box:

  ```text
   model for quick on kimi   367 models, from the 24-hour cache
   filter: _

     openrouter/moonshotai/kimi-k2.7-code      Kimi K2.7 Code
     openrouter/moonshotai/kimi-k2-0905        Kimi K2 Instruct 0905
     openrouter/moonshotai/kimi-k2.6           Kimi K2.6
     openrouter/moonshotai/kimi-k2-thinking    Kimi K2 Thinking
   > openrouter/moonshotai/kimi-k3.1-pro       Kimi K3.1 Pro               current
     openrouter/moonshotai/kimi-k2.5           Kimi K2.5
     openrouter/moonshotai/kimi-k3             Kimi K3
     openrouter/moonshotai/kimi-k2             Kimi K2 0711
     openrouter/~moonshotai/kimi-latest        Kimi Latest
     358 more below

   ↑↓ pick   type to filter   enter choose   esc back
  ```

  Each line is the model ID and its label; the row's present model is tagged `current` and the CLI's
  default `the CLI's default`. The filter matches ID and label, case-insensitive. The header says how
  many models there are and where the list came from.
- **The model list is read only when `m` is pressed.** Opening the menu, moving in it, quitting and
  starting never read the model cache, never run discovery and never touch the network
  (Constitution III; memory `resolution/model-discovery`, "Resolution never discovers").
  What `m` does when the list is not cached or is stale is not settled: see Assumption 27.
  <!-- assumed: `m` answers as `gig models <cli>` does (fresh cache, else a bounded discovery that is cached, else the stale entry or the definition's models) — the study's header text uses that command's `from` values; the read-only alternative is `models.Known` -->
- **`e`** cycles the row's effort through the CLI definition's effort list (`can.effort`, carried on
  the decision as `Decision.Can.Effort`). A CLI that lists none (Kimi) gets the message line above and
  no change.
- **`x`** clears the highlighted row's changes.
- These are the existing `-m` and `-e` flags. They show on the `typed` line and are gone when the menu
  closes. Choosing the value the row already resolves to removes the change rather than adding a flag.

### 5. Keys

| Where | Key | Does |
|---|---|---|
| Table | Up / Down, `k` / `j` | Move the role cursor |
| Table | Left / Right, `h` / `l` | Move the preset tab |
| Table | A digit | Jump to that row |
| Table | `m` | Open the model list for the row's CLI |
| Table | `e` | Cycle effort |
| Table | `x` | Clear the row's changes |
| Table | Enter | Start |
| Table | `q`, Esc | Quit (exit 0) |
| Anywhere | Ctrl-C | Quit (exit 130) |
| Model list | Up / Down | Pick |
| Model list | Any printable character | Add to the filter |
| Model list | Backspace | Edit the filter |
| Model list | Enter | Choose the picked model |
| Model list | Esc | Back to the table, nothing changed |

There are **no first-letter role shortcuts**: `q` is quit and `quick` starts with `q`; `m` and `e`
collide the same way. Roles are reached by arrows, `j`/`k` or a row number. In the model list letters
and digits are filter text, so only the arrows move.

### 6. Enter starts the agent

- Enter is `gig start <role>` with the flags on the `typed` line, through the same path `start` uses:
  the shared lookup in `src/cmd/gig/lookup.go` (`lookupRequest.resolve`) and `launch.Prepare` then
  `Launch.Exec` in `src/internal/launch`. The menu does not build its own argv.
- `start` replaces gig with the agent (`syscall.Exec`), so nothing runs after it. **Before the exec
  the menu MUST erase itself and put the terminal back** (leave raw mode, show the cursor, leave the
  cursor where the menu began). The agent inherits a terminal in the state gig found it.
- **The menu saves nothing.** It writes no file: not the user config, not a preset, not a "last used"
  record (Constitution I and VI).

### 7. Quitting

- `q` or Esc erases the menu and prints what a bare `gig` prints today: the plain roster table on
  **stdout** and the hint line on **stderr**, exit 0.

  ```text
  gig <role> starts one; gig preset use <name> changes the default; gig -h lists commands
  ```

  Everything the roster did before still happens; it ends up in the scrollback.
- Ctrl-C leaves the same way with **exit 130** (as `hop` does on cancel). In raw mode Ctrl-C arrives
  as the byte `0x03`, not as a signal; the menu treats it as this key.
- The terminal MUST also be restored on a crash (a panic in the menu) and when gig is told to stop
  from outside. A terminal left in raw mode is the failure this guards against.

### 8. How it is built

- **gig's own renderer over `golang.org/x/term`**: one new dependency of the binary, for raw mode,
  the terminal check and the window size (it brings `golang.org/x/sys`). `go.mod` has two direct
  dependencies today (cobra, yaml). Not Bubble Tea, not `fzf`.
- **A new package `src/internal/menu`** holding the menu as a **pure state machine**:
  `state + key → state`, and `state → frame text`. It does no I/O and never touches a terminal, so its
  state transitions and frames test as plain functions (table-driven, exact frame strings).
- **A thin terminal driver** around it: check the three streams, enter raw mode, read and parse keys
  (arrows arrive as escape sequences; a bare Esc has to be told apart from the start of one), draw a
  frame over the previous one, restore on every exit path. Things with side effects that the state
  machine needs (resolving a preset tab on first visit, reading a model list on `m`) are supplied to
  it by the caller, so the package stays pure. Where the driver lives (`internal/menu` behind a build
  tag, as `launch/exec_unix.go` is, or its own package) is the plan's call; `src/cmd/gig` stays thin
  (Constitution VIII).
- Releases are Linux and macOS (arm64, amd64); there is no Windows build. `start` already uses
  `syscall.Exec` under `//go:build unix`.
- The existing terminal check in `src/internal/launch` (`isTerminal`, file mode plus the null-device
  exclusion, used for the `gig run` stdin hint) is a recorded design decision that rejected
  `golang.org/x/term` "for one stderr line". It is left as it is (Assumption 26).

### 9. Tests (Constitution VIII and IX)

Tests first: the failing tests are written and committed before the code, in a separate commit whose
message starts `test:`, so the history shows the order. `fab/project/code-quality.md` says `tdd`.

- **`src/internal/menu` unit tests** (no terminal): every key in section 5 against the state; frames
  compared as text for `here`, a preset tab with marked cells, a row with `*` changes, the scrolled tab
  row, the dot marker (present when all rows share a preset, absent when mixed), the no-color form, the
  model list (filter, `current`, `the CLI's default`, `N more below`, nothing matching), the `typed`
  and `runs` lines, and the message for a CLI with no effort list.
- **Binary tests through a pseudo-terminal** (`src/cmd/gig`, the built binary, a temporary `$HOME`,
  fake agent CLIs on a temporary `PATH`, as the existing command tests do). The menu branch exists
  only on a terminal, so these need a pty in the test suite. Minimum set:
  - All three streams on a pty: a frame is drawn; nothing is written to stdout while the menu is up.
    Putting stdout on one pty and stdin plus stderr on another lets a test tell the two streams apart.
  - Each of stdin, stdout, stderr in turn a pipe: the plain roster, the hint, exit 0, no escape
    sequences.
  - `TERM=dumb` on a pty: the plain roster. A window smaller than the frame: the plain roster.
  - `NO_COLOR` set: frames carry no color sequences; `>`, brackets and `*` are present.
  - `gig who --all` and `gig who --all --json` on a pty: never a menu; output as off a terminal.
  - A roster that fails (`$HOME` unset) on a pty: the roster's error, exit 1, no menu.
  - Enter on `here`: the fake agent receives exactly the argv `gig start <role>` gives it, with gig's
    PID, and a registered hook's preset applies (no `-p` was passed). Enter on a preset tab: the argv
    of `gig start <role> -p <preset>`, and the hook is not asked. With an `m` and an `e` change: the
    argv of the `typed` line.
  - The agent starts with the terminal restored (the fake agent can record the terminal's mode).
  - `q` and Esc: the menu is gone, stdout holds the roster table, stderr ends with the hint, exit 0.
  - Ctrl-C: the same output, exit 130, terminal restored.
  - Opening the menu, moving and quitting leave the model state directory untouched and run no
    discovery (the marker-file technique of the existing "Resolution never discovers" test).
- **Existing tests.** `TestBareGig_PrintsRosterAndHint`, `TestBareGig_NoHomeFailsWithoutHint` and the
  other roster tests in `src/cmd/gig/roster_test.go` run the binary on pipes; they stay and now state
  the off-terminal contract. The harness sets `NO_COLOR=1` and no `TERM` for every invocation
  (`startEnv` in `main_test.go`); the pty tests set `TERM` themselves.
- CI runs on Ubuntu only (`.github/workflows/ci.yml`), so the macOS side is checked by hand.
- No test reads or writes the real `~/.config/gig/` or `~/.local/state/gig/`.

### 10. Documents that change with it

- **Root help** (`Long` in `newRootCmd`, `src/cmd/gig/main.go`): today "With no command, gig prints
  the roster for the current directory, the same as gig who --all." It must say: on a terminal a bare
  `gig` opens the menu for picking the role to start; anywhere else it prints the roster, the same as
  `gig who --all`. `help-dump` carries the same text. `TestRootHelp_DescribesRoster` changes with it.
- **`docs/site/skill.md`** (canonical; `just sync-skill` copies it to `src/cmd/gig/skill.md`, and
  `TestSkill_MatchesCanonical` fails if they differ). Line 15 today: "Bare `gig` prints the same
  table." The page **must tell agents to use `gig who --all`**, and that a bare `gig` on a terminal
  opens an interactive menu. The page is at 150 of 150 lines and `TestSkill_StaysWithinTheLineBudget`
  enforces the cap, so the text is reworded in place, not added.
- **`README.md`**: lines 60–61 ("Bare `gig` and `gig who --all` print the roster for the current
  directory") and the `gig` line of the Commands block (line 107). Say what the menu is and its keys
  in a few lines, above the first footer heading (`## Development`), per the readme-extraction
  standard. `TestReadme_ListsRoster` needs a `gig` line and a `gig who --all` line to remain.
- **`docs/wiki/gig-menu-study.html`** travels with this change (it is untracked now and gets
  committed). It says "It is a proposal. Nothing here is decided or built." Update it to record that
  the five recommendations were taken on 3 December 2026 and that this change builds them: the lede,
  "The proposal" heading and the "gig, proposed" row. The mock and the options stay as the record.
- **`docs/specs/index.md`**: add the study's row to the Wiki table, in the style of the other four
  rows (what it decides, the date, what was set aside).
- **Memory** is updated at hydrate, not here: see Affected Memory.

### 11. Standards check (Constitution, "Toolkit Standards")

Read for this intake with `shll standards <name>`: `principles` in full; `skill`, `config-home`,
`readme-extraction` and `help-dump` for the rules that bear on this change. Apply re-reads the ones
governing each surface before editing it.

| Standard | Bearing | Result |
|---|---|---|
| `principles` 1, non-interactive by default | A menu is a prompt | Holds only with the terminal rule in section 1: the menu needs all three streams on a terminal, everything else gets today's output, and `gig who --all` and `gig <role>` are the forms with no menu |
| `principles` 2, stdout is data | Where frames go | Frames on stderr. The roster on quit goes to stdout as today. A launch writes nothing to stdout |
| `principles` 8, graceful degradation | Color, small windows, dumb terminals | Each has a defined answer in section 1 |
| `principles` 9, bounded output | The model list (367 entries) | A fixed window of lines with a count of what is below |
| `help-dump` | Root `Long` text changes | The dump is built from the command tree and carries the new text; no structural change |
| `skill` | `docs/site/skill.md` | Static, 150 lines at most, byte-identical to the embedded copy. Reword in place |
| `readme-extraction` | README | Menu text goes above the first footer heading; commands named must exist |
| `config-home` | An off switch; `NO_COLOR` and `TERM` | No preference key in the environment, so no off switch. `NO_COLOR` and `TERM` describe the terminal, not a gig preference (Assumption 24) |

No conflict found. The one constraint is the skill page's line budget.

### 12. Out of scope (considered and set aside in the study)

Do not build these in this change:

- A full preset-by-role grid (cells of about 17 columns: models cut short, effort dropped).
- A numbered list with a typed answer, as `wt go` (cannot do presets or models).
- Starting on the resolved preset's tab (breaks when rows are mixed, and Enter would pass `-p`, which
  skips the hook), or on the role started last (needs state between runs).
- Model shown only; or model saved into a preset (that is `gig preset set` and the planned
  `gig preset edit`).
- A key that saves the preset as the default (a hook outranks the user config, so it could change
  nothing visible).
- A key for the CLI (`-c`). The flag still works when typed.
- Running headless (`gig run`) from the menu.
- Greying rows whose agent cannot start (worth having, not in the first cut).
- Any setting or variable that turns the menu off.
- The alternate screen and the mouse.
- Bubble Tea; `fzf`.
- Any change to `gig who --all`, the JSON envelope (schema stays 1), the lookup order, the hook
  contract, or what a bare `gig` does off a terminal.

## Affected Memory

- `cli/commands`: (modify) requirement "Bare `gig`" gains the terminal rule (menu on a terminal,
  roster otherwise, exit 130 on Ctrl-C); requirement "Help text" (the root `Long` wording); the design
  decision "A bare `gig` shows the current roster" is amended; the decision "The terminal check uses
  file mode and excludes the null device" gains a note that the menu's check is separate
- `cli/menu`: (new) the menu's contract: frame, tabs and the `here` tab, marks, detail strip, keys,
  the model list, one-launch changes, Enter and quit, terminal handling, the fallbacks, and the design
  decisions (own renderer over `golang.org/x/term`, pure state machine, saves nothing) with what was
  rejected
- `resolution/context-hooks`: (modify) which lookups run hooks: the menu's first frame asks once per
  role as the roster does, preset tabs ask none, Enter resolves as `gig start` does
- `resolution/model-discovery`: (modify) "Resolution never discovers": a bare `gig` reads models only
  when `m` is pressed, and how

## Impact

- **New**: `src/internal/menu/` (state, keys, frames, tests); a terminal driver (unix build tag); pty
  tests in `src/cmd/gig/`; a pty helper for tests.
- **Changed**: `src/cmd/gig/main.go` (`runRoot`, root `Long`), `src/cmd/gig/roster.go` and
  `lookup.go` (the roster result and the start path become reachable from the menu without
  duplicating them), `src/internal/render/render.go` (column-width helpers shared),
  `src/cmd/gig/start.go` if the start path is factored out of its `RunE`.
- **Dependencies**: `src/go.mod` and `go.sum` gain `golang.org/x/term` (with `golang.org/x/sys`) and
  a test-only pty dependency if that route is taken (Assumption 22). `golang.org/x/term` was not in
  this machine's Go module cache when the intake was written, so apply needs network access to fetch
  it.
- **Docs**: `README.md`, `docs/site/skill.md` and its embedded copy, `docs/wiki/gig-menu-study.html`,
  `docs/specs/index.md`, and a pointer in `fab/plans/sahil/26-12-03-gig-quality-of-life.md`
  (Assumption 25).
- **Consumers**: none affected. Tools call gig with a subcommand and without a terminal on all three
  streams; the earlier consumer check (change `261203-x93w`) found no caller of a bare `gig` in
  fab-kit or hexokit, and off a terminal the output is unchanged.
- **Agents in a real terminal**: most agent shells have no terminal on stdin and get the roster. One
  that does would wait at the menu, which is why the skill page must say `gig who --all`.
- **Queue overlap**: steps U6 to U9 of the quality-of-life plan edit the same files (`main.go`,
  `lookup.go`, `docs/site/skill.md`, `README.md`, memory `cli/commands`). Merge order with that chain
  is the operator's concern.
- **Accepted costs** (from the study, not blockers): `gig`, Enter, Enter starts `session` with
  permission prompts off, because the cursor starts on the first row; the command is on screen before
  the second Enter. The first frame waits for the hooks (up to 300 ms per role, 1.5 s for five roles
  at the limit), as the roster does today. Looking at the roster on a terminal now costs one keypress
  to leave.

## Open Questions

None blocks planning. These are for the plan to settle; each has a recorded assumption or is a build
detail:

- What `m` does when the CLI's model list is not cached or is stale (Assumption 27, the weakest row;
  worth a `/fab-clarify`).
- The exact minimum window size, and what a resize below it does while the menu is open (Assumption
  19 covers the first; the second is the plan's: quitting to the roster is the simplest answer).
- Whether `↑↓←→`, `·`, `•` and `…` need ASCII forms where the locale is not UTF-8.
- How long the key parser waits to tell a bare Esc from the start of an arrow sequence.
- Whether a role's changes survive leaving its tab and coming back (the mock keeps them per tab and
  row until the menu closes; Assumption 17).

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | A bare `gig` shows the menu only when stdin, stdout and stderr are all terminals; if any is a pipe or file it prints the roster and hint exactly as today | Discussed: the study's terminal rule, accepted with "ok with recommendations - proceed" | S:95 R:70 A:95 D:90 |
| 2 | Certain | Layout is tabs across the top, one roster at a time, columns ROLE, CLI, MODEL, EFFORT, and a detail strip with `preset`, `typed` and `runs`; the tab row scrolls; cells that differ from `here` are marked | Discussed: study decision 1, the recommended option, taken over the full grid and the numbered list | S:95 R:75 A:90 D:90 |
| 3 | Certain | The first tab is `here` (today's roster); starting from it passes no flag; a preset tab passes `-p <preset>`; a dot marks the preset tab `here` resolves to when all rows share one preset | Discussed: study decision 2, taken over starting on the resolved preset or the last role | S:95 R:80 A:90 D:90 |
| 4 | Certain | The model is shown on every row and can be changed for one launch: `m` opens a filterable list, `e` cycles the CLI definition's effort list, `x` clears the row; the model list is read only when `m` is pressed | Discussed: study decision 3, taken over show-only and save-into-preset | S:90 R:80 A:90 D:85 |
| 5 | Certain | `q` or Esc erases the menu, prints the roster on stdout and the hint on stderr, exit 0; Ctrl-C does the same with exit 130 | Discussed: study decision 4, taken over leaving nothing; 130 matches `hop` | S:95 R:85 A:90 D:90 |
| 6 | Certain | Amended 4 December 2026: the terminal layer is Bubble Tea (`github.com/charmbracelet/bubbletea`) on the alternate screen. The pure state machine in `src/internal/menu` and the shared column-width code stay. The original decision, gig's own renderer over `golang.org/x/term` drawn inline, was built and failed four reviews on screen cleanup | Discussed: the user chose between Bubble Tea and an own driver on the alternate screen, saying binary size does not matter and the experience does | S:95 R:65 A:90 D:90 |
| 7 | Certain | The menu saves nothing; Enter is `gig start <role>` with the flags on the `typed` line through the shared lookup and `internal/launch`; the menu erases itself and restores the terminal before the exec, on Ctrl-C and on a crash | Stated in the study's proposal and costs; Constitution I and VI | S:90 R:75 A:90 D:85 |
| 8 | Certain | Keys are those in section 5, with no first-letter role shortcuts | Discussed: the study's key line, mock and the cost "`q` cannot be a shortcut for `quick`" | S:95 R:90 A:90 D:90 |
| 9 | Certain | `TERM=dumb` or a window too small gives the plain roster; `NO_COLOR` gives the menu without color; `gig who --all` never shows a menu; a roster that fails gives its error and exit code with no menu | Discussed: the study's "When the menu appears" table | S:90 R:85 A:90 D:85 |
| 10 | Certain | No environment variable or config key turns the menu off; `gig who --all` is the plain form | Study "Considered and set aside"; config-home standard; Constitution VI | S:90 R:80 A:95 D:90 |
| 11 | Certain | The first frame costs what the roster costs (hooks asked once per role); preset tabs resolve with `--preset`, start no hook and may be resolved when first visited | Study's constitution check (III) and costs; the resolver's existing `--preset` rule | S:85 R:80 A:90 D:85 |
| 12 | Certain | Tests are written first and committed separately; the pure package is unit-tested; the terminal rule, keys and launch are tested through the built binary on a pseudo-terminal | Constitution VIII and IX; `code-quality.md` says `tdd`; the study's first cost | S:90 R:85 A:95 D:85 |
| 13 | Certain | The root `Long` help, `docs/site/skill.md` (must send agents to `gig who --all`, within 150 lines), the README, the menu study page and the Wiki table in `docs/specs/index.md` change in this change; memory changes at hydrate | Listed in the dispatch description and the study's costs; the skill budget is enforced by a test | S:90 R:90 A:90 D:85 |
| 14 | Certain | Everything in "Out of scope" stays out: the grid, the numbered prompt, saving from the menu, a `-c` key, headless runs, greyed rows, an off switch, the mouse, `fzf`. Amended 4 December 2026: the alternate screen and Bubble Tea are no longer out of scope (see row 6) | Study "Considered and set aside" and the options not chosen; the amendment is the user's decision of 4 December | S:90 R:85 A:90 D:90 |
| 15 | Certain | Off a terminal nothing changes: same stdout, stderr and exit codes; `gig who --all` and the schema-1 JSON are untouched; the existing bare-`gig` tests stay as the off-terminal contract | The change statement; those tests run the binary on pipes | S:90 R:80 A:90 D:90 |
| 16 | Certain | Standards check done for this surface (`principles` 1, 2, 8, 9; `help-dump`; `skill`; `readme-extraction`; `config-home`): no conflict, one constraint (the skill page's line budget) | Section 11; each row read against the standard's text | S:85 R:80 A:85 D:85 |
| 17 | Confident | Where the study's prose is silent, the inline mock is the reference: the cursor wraps on both axes in the table and stops at the ends in the model list; the list shows nine models with a count of those below and opens on the row's present model; changes are kept per tab and row until the menu closes; choosing the already-resolved value removes the change | The dispatch names the mock as showing the intended frame layout and key handling; all are cheap to change | S:70 R:90 A:75 D:70 |
| 18 | Confident | The cursor starts on the first row (`session`) of `here` and Enter starts at once, with no confirmation step and no inert first row | The study lists `gig`, Enter, Enter as a cost and names the alternative; the user accepted the study as written | S:75 R:85 A:70 D:70 |
| 19 | Confident | The menu needs a window at least as large as its frame: 80 columns, and 13 lines plus one per role (18 with five roles); below that, or with `TERM` unset or empty, a bare `gig` prints the roster. The numbers are named constants the build may adjust | The study leaves the size to the build and gives the mock's 80 by 18; a terminal without `TERM` cannot be assumed to move the cursor | S:55 R:95 A:70 D:60 |
| 20 | Confident | Preset tabs are the usable presets in `gig preset ls` order (by name); a tab whose roster cannot be resolved shows the error in place of its rows and cannot start anything | The mock's tabs are the six presets `gig preset ls` lists; the error case is inferred from the roster's fail-whole rule | S:60 R:85 A:70 D:60 |
| 21 | Confident | Roster warnings are printed on stderr before the first frame, so after quitting the scrollback is today's output; from Enter on, gig behaves as `gig start <role> <flags>` does, including its warnings and, when the launch cannot start (binary not on PATH, unset env reference), its error and exit code with the menu already erased | "Enter is `gig start` through the same path" and "prints what a bare `gig` prints today"; showing launch errors inside the menu belongs with the greyed-rows idea that was set aside | S:55 R:85 A:70 D:60 |
| 22 | Confident | The pty for binary tests comes from `github.com/creack/pty` as a test-only dependency | The study left the choice open. It has no dependencies of its own, covers Linux and macOS, and never reaches the binary; a hand-written `/dev/ptmx` helper would need separate macOS code that CI (Ubuntu only) never runs | S:45 R:90 A:75 D:50 |
| 23 | Confident | Without color, cells that differ from `here` carry no mark; only one-launch changes carry `*`. The tab name and the `preset` line still say which preset is shown | The study says "changes carry a `*`" and the mock's text marks only launch changes; a second marker for "differs from here" was not designed | S:45 R:95 A:55 D:45 |
| 24 | Confident | Reading `NO_COLOR` and `TERM` does not breach Constitution VI or the config-home standard: they describe the terminal, they are not gig preference keys | The study decided both rows; principle 8 requires output to degrade with its environment; config-home bans preference keys in the environment | S:70 R:85 A:75 D:75 |
| 25 | Confident | `fab/plans/sahil/26-12-03-gig-quality-of-life.md` gets a short dated pointer to the menu study on its "Bare `gig`" decision row and its "Colors, pagers" non-goal, and the usability study's row in `docs/specs/index.md` notes the amendment; the usability study page itself is not edited | Workers of U6 to U9 read that plan from `main` as binding ("do not reopen at intake") and would find it contradicting the build. Not discussed with the user | S:35 R:95 A:60 D:55 |
| 26 | Confident | The menu's terminal check uses `golang.org/x/term` on the three file descriptors; the existing `isTerminal` in `src/internal/launch` (the `gig run` stdin hint) is left as it is. Outside stop signals restore the terminal and exit 128 plus the signal number | Keeps this change off the `run` path; the 128+N convention is `proc.ExitStatus`; unifying the two checks is a separate cleanup | S:55 R:90 A:80 D:65 |
| 27 | Tentative | When `m` is pressed, the list is what `gig models <cli>` answers for that one CLI: a fresh cache entry; else discovery, bounded by the existing 3-second limit and cached; else the stale entry or the definition's models, with the reason shown in the list. The alternative is the read-only `models.Known` (cache at any age, never discovers, never writes), which is instant but leaves a CLI with nothing cached and no models in its definition (Kimi) with an empty list | The study says only that the list is read when `m` is pressed and words the header with `gig models`' `from` values. A discovery from a keypress can pause the menu for up to 3 seconds and writes the cache; the user did not weigh that | S:40 R:70 A:40 D:40 |

27 assumptions (16 certain, 10 confident, 1 tentative, 0 unresolved).
