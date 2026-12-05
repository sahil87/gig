# Intake: PR Evidence — Before/After Rule and `just demo`

**Change**: 261204-yhm4-pr-evidence-demo-recipe
**Created**: 2026-12-04

## Origin

> PR evidence for gig — a constitution rule requiring before/after evidence in PR bodies, plus a `just demo` recipe that produces it. Transcripts by default, VHS recordings for the interactive cases.

Conversational origin, dispatched promptless through `/fab-proceed`. The user asked three things: how the sibling repo hexokit requires before/after screenshots in its PRs, whether gig can do something similar, and whether there is an easy way to capture terminal software. After the findings summarized below they decided: **"transcripts plus VHS for the interactive cases"**, and approved drafting **"the constitution section and the `just demo` recipe as a fab change"**.

**How hexokit does it** (the model to mirror; `/home/sahil/code/sahil87/hexokit` is readable for reference, and MUST NOT be modified):

- `fab/project/constitution.md` § "PR Evidence" under "Additional Constraints": changes to observable UI behavior MUST carry labeled **Before** / **After** evidence in the PR body. Before = base branch, After = the PR implementation, under comparable conditions. Screenshots are used for static changes and short recordings for anything that unfolds over time. Evidence is uploaded with `gh pr create --attach` / `gh pr edit --attach`, never committed. Exempt changes state `No recording: <reason>` and describe the validation. If a required run cannot be completed, the PR body must say so and identify the missing evidence.
- `fab/project/context.md` documents the mechanics. `just demo <name> --before` runs one demo spec twice, once against a temporary detached worktree at the merge-base and once against the working tree. It then prints the Markdown block and the `gh pr edit --attach …` line to paste.
- `scripts/demo.sh` there (`justfile`: `demo *args:` → `scripts/demo.sh {{args}}`) resolves the default base ref as the merge-base of HEAD with the change's base branch (`fab status get-base-branch` / `fab resolve --base-branch`), falling back to `origin/main`, then `main`. It creates the before worktree with `git worktree add --detach "$before_wt" -- "$ref"` and removes it in a `trap cleanup EXIT`. A failing before pass is reported, not fatal. Missing prerequisites fail fast with a message naming each missing tool (`command -v X || missing+=("X")`).
- `fab/project/operator.md` has a small "which recording?" decision table: what the diff changes → what to record.
- Nothing in the `git-pr` skill enforces the rule. It works because the constitution is in fab's always-load layer and the recipe makes compliance one command.

**Alternatives considered and rejected in the conversation:**

- **Screenshots (PNG) as the default medium**, as hexokit uses. Rejected for gig: its plain-text output is captured faithfully by a transcript, and an image cannot be diffed or searched.
- **`freeze`** (charmbracelet; a static PNG/SVG of one command's output). It records no interaction, and static output is already covered by transcripts.
- **`asciinema` + `agg`**. It records a live session, so it is less reproducible than a committed VHS tape.
- **`tmux capture-pane`**. It captures the text of a pane; not chosen as the recording path.

## Why

1. **The problem.** gig's contract is its observable behavior: stdout, stderr, exit codes and help text (Constitution II and VIII). A PR that changes that behavior today shows reviewers only the diff and the tests, never what a person at a terminal actually sees before and after. Reviewers have to check out both branches and build them to compare. The interactive surfaces are worse still: the Bubble Tea role menu a bare `gig` shows on a terminal (`src/internal/menu/`, added by PR #21), TAB completion, and `gig start` handing over to an agent's screen. None of them can be judged from a diff.
2. **If we don't fix it.** Behavior regressions in the human-facing output (roster layout, help wording, error messages) get merged on the strength of tests that assert substrings. Reviewers either skip the comparison or do it by hand, inconsistently. Evidence typed by hand can drift from what the binary prints.
3. **Why this approach.** Mirroring hexokit gives one toolkit-wide habit: a constitution rule in the always-load layer, plus a recipe that makes compliance one command. Transcripts are the default because gig's ordinary output is plain text. A transcript is a faithful capture, and reviewers can diff and search it in the PR body. VHS covers only what text cannot show, and its `.tape` files are scripted and committed, so recordings are reproducible, unlike `asciinema` sessions. Running every demo on a throwaway rig (temp `$HOME`, fake agent CLIs) keeps evidence deterministic and keeps the user's real config and any credentials out of PR bodies (Constitution VII).

**Accepted trade-off (user):** a transcript will not show layout problems that depend on terminal width, or colour.

## What Changes

### 1. Constitution: new `### PR Evidence` section (`fab/project/constitution.md`)

Add a `### PR Evidence` subsection under `## Additional Constraints` (after `### Toolkit Standards`, before `## Governance`). It must state, in the constitution's existing MUST/SHALL voice:

- **Scope.** Any change to what a gig command prints or does observably (stdout, stderr, exit code, help output) MUST include labeled **Before** / **After** evidence in the PR body. **Before** is the base (merge-base) build and **After** is the PR build. Both run the same commands under comparable conditions. For a bug fix, Before shows the reproduction and After shows the fix. For a feature, Before shows the absence or the previous behavior.
- **Default medium: a text transcript.** The transcript goes in fenced code blocks in the PR body and gives each command, its stdout, its stderr and its exit code. It MUST be **generated by `just demo`, not typed by hand**.
- **VHS recordings for the interactive cases**, where text cannot show the behavior: the interactive role menu a bare `gig` shows on a terminal, shell completion (TAB behavior), and `gig start` handing over to an agent's interactive screen. These recordings are also produced with `just demo`, from a committed `.tape`.
- **Throwaway rig.** Evidence MUST be produced on a throwaway rig (temporary `$HOME`, fake agent CLIs on a temporary `PATH`), never against the user's real `~/.config/gig/` or `~/.local/state/gig/`. Transcripts MUST NOT capture credentials (ties to Principle VII).
- **Attachments.** Recordings and images MUST be uploaded as GitHub attachments with `gh pr create --attach` / `gh pr edit --attach`, never committed to the repository. Transcripts are pasted as text.
- **Exemption.** Changes with nothing observable (docs, pure refactors, internal changes with identical output) SHALL state `No evidence: <reason>` in the PR body and describe the validation performed.
- **Tooling.** Recordings need `vhs`, `ttyd` and `ffmpeg`. When they are absent, whoever prepares the PR (agent or person) SHALL install them as `fab/project/context.md` describes, then record. A tool that can be installed is not a reason for missing evidence. <!-- clarified: the rule that asks for recordings also tells authors to install the recording tools when absent -->
- **Incomplete runs.** If a required before/after run cannot be completed (for example, the tools cannot be installed in that environment, or the base does not build), the PR body MUST explain the limitation and identify the missing evidence. Unproduced evidence MUST NOT be implied.

Governance line: **MINOR bump 1.2.0 → 1.3.0**, `Last Amended` → **2026-12-04** (Ratified stays 2026-12-01):

```
**Version**: 1.3.0 | **Ratified**: 2026-12-01 | **Last Amended**: 2026-12-04
```

### 2. `just demo` recipe (`justfile`)

Following the repo convention that `just` recipes delegate to `scripts/` (context.md § Tech Stack), add:

```just
# Produce PR evidence: run docs/demos/<name> on a throwaway rig (--before also runs the merge-base build).
demo *args:
    ./scripts/demo.sh {{args}}
```

### 3. `scripts/demo.sh` (new)

A bash script (`set -euo pipefail`, resolves the repo root from its own path like `scripts/render-formula.sh`, so it runs from any directory). Usage:

```
just demo <name> [--before [<ref>]]
```

Behavior:

1. **Demo lookup.** `<name>` selects demo files under `docs/demos/`. A `docs/demos/<name>.demo` file is a **transcript demo** and a `docs/demos/<name>.tape` file is a **VHS recording demo**. If both exist, both are produced in one invocation (transcript first). A name with neither is a usage error: it prints the available demo names to stderr and exits 2. A missing `<name>` or an unknown flag prints usage to stderr and exits 2 (toolkit exit convention).
   <!-- clarified: demos live in docs/demos/ (user decision); transcript demos are docs/demos/<name>.demo (one shell command per line, '#' comments and blank lines ignored) and recordings are docs/demos/<name>.tape; the lane is chosen by file extension. They are small committed text inputs; outputs go to the gitignored .demo/ folder -->
2. **After build.** Build the working tree's binary with the same command as `scripts/build.sh` (`cd src && go build -ldflags "-X main.version=<git describe>" -o <out> ./cmd/gig`), into a temporary directory, never `./bin/gig`.
3. **Before build (`--before [<ref>]`).** Resolve `<ref>` by default as the merge-base of `HEAD` with the change's base branch (via `fab resolve --base-branch` when fab is available and resolves one), falling back to `origin/main`, then `main`. Error out if none resolves. Create a detached temporary worktree (`git worktree add --detach <tmp> -- <ref>`), build its binary the same way, and remove the worktree on `EXIT` (`trap`), including on failure or interrupt. A failing before build or before run is **reported, not fatal**: the after evidence is still produced, and the printed block says the Before evidence is missing and why.
4. **Throwaway rig** (one fresh rig per pass, so before and after start from identical state):
   - temporary `HOME`; `XDG_CONFIG_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME` unset, or pointed inside the rig, so neither `~/.config/gig/` nor `~/.local/state/gig/` of the real user is read or written;
   - a temporary `bin/` holding the binary under test as `gig`, plus **fake agent CLIs** named after the shipped CLI definitions (`claude`, `codex`, `agy`, `kimi`). Each is a `#!/bin/sh` script that prints a recognisable line with its argv (for example `fake claude: <args>`). It stands in for the agent's interactive screen when `gig start` execs it, and it never touches the network;
   - `PATH` = rig `bin/` first, then only the system directories the shell needs (`/usr/bin:/bin`), never the user's full PATH, so real agent CLIs cannot be picked up;
   - a clean environment (`env -i` with just `HOME`, `PATH`, `TERM`, `NO_COLOR=1` for transcripts, `LANG`), so no credentials or tokens from the user's environment reach a command or its output;
   - working directory: a temporary directory inside the rig (not the repo), so no repo `gig.yaml` changes resolution.

   This is the same idea the Go command tests use (`src/cmd/gig/main_test.go` `opts`/`startBinaryEnv`: fresh `t.TempDir()` HOME, `PATH` override, `NO_COLOR=1`; fake CLIs in `launch_test.go` `fakeScript`/`newFake`).
5. **Transcript lane** (`.demo`). Run each command line with `bash -c` inside the rig and capture stdout, stderr and the exit code separately. A command's non-zero exit is **recorded, not a failure** of the demo (error output is often the evidence). Every command has a time limit so a demo that waits on stdin cannot hang (stdin is `/dev/null`). Output is written to `.demo/<name>-after.md` (and `.demo/<name>-before.md` with `--before`).
6. **Recording lane** (`.tape`). Check prerequisites first: `vhs`, `ttyd`, `ffmpeg` on PATH. If any is missing, **fail fast** with a clear message naming each missing tool and how to install it (e.g. `brew install vhs` — Homebrew/linuxbrew is available on this machine; `vhs`/`ttyd` are currently NOT installed, `ffmpeg` is). The script does **not** install anything itself; installing is the author's step, and the message says so (the instruction lives in `fab/project/`, see § 1 and § 6). When a name has both a `.demo` and a `.tape`, the transcript lane still runs and the missing recording is reported. The script generates a wrapper tape per pass that sets `Output .demo/<name>-{before,after}.gif`, sets up the rig environment in a hidden prelude (`Hide` … `Show`: export `HOME`/`PATH` to the rig, a plain `PS1='$ '`, `clear`), then `Source`s `docs/demos/<name>.tape`. The demo tape itself contains only the scripted interaction (`Type`, `Enter`, `Tab`, `Sleep`, `Screenshot`) and calls plain `gig`, which resolves to the binary under test.
7. **Output.** All artifacts land in `.demo/` at the repo root, which is added to `.gitignore`, so evidence is never committed. On completion the script prints to stdout:
   - each produced file with its size;
   - a **ready-to-paste Markdown block**, sketched here:

     ````markdown
     ### Before (<short-sha of base>)

     ```console
     $ gig who worker
     <stdout>
     [stderr]
     <stderr, only if non-empty>
     [exit 0]
     ```

     ### After (working tree)

     ```console
     $ gig who worker
     …
     [exit 0]
     ```
     ````

     For recordings, the block holds `![<name> before](./.demo/<name>-before.gif)` / `![<name> after](./.demo/<name>-after.gif)` under the same **Before** / **After** labels;
   - for recordings, a single line ready to run: `gh pr edit --attach ./.demo/<name>-before.gif --attach ./.demo/<name>-after.gif`. The installed gh 2.106 supports `--attach`, and gh rewrites body references like `![alt](./file.gif)` to the uploaded URL.

   Without `--before`, only the After section is printed, and the script notes that the Before section is missing (useful for a new demo before comparing).

### 4. Seed demos (`docs/demos/`)

Ship at least one demo of each kind, so the recipe is usable on day one and its tests have real fixtures:

- `docs/demos/roster.demo`: a transcript of the plain-text surfaces, e.g. `gig` (non-terminal stdout prints the roster), `gig who worker`, `gig who --all`, `gig clis`, and one usage error (`gig who nosuchrole`) to show stderr and the exit code.
- `docs/demos/menu.tape`: a VHS recording of the bare-`gig` role menu: open it, move between roles and preset tabs, then quit.

Completion and `gig start` tapes can be added by the PR that first needs them. The decision table in § 6 names them.

**Verified in this change.** `vhs` and `ttyd` are installed during apply (`brew install vhs`, which brings `ttyd`), and `docs/demos/menu.tape` is recorded once with `just demo menu` to prove the tape and the wrapper work. The recording itself is not committed.

### 5. Tests for the script (TDD, `src/cmd/gig/demo_test.go`)

`fab/project/code-quality.md` sets test strategy `tdd`, and Constitution IX applies, so the failing tests are written and committed first. The precedent is `src/cmd/gig/formula_test.go`, which tests `scripts/render-formula.sh` by running it from `go test ./...`, so `just test` and CI cover it with no extra step. A new `src/cmd/gig/demo_test.go` runs `scripts/demo.sh` against a fixture demo (a temp `docs/demos/`-style file or the seed `roster.demo`) and asserts:

- usage errors: no name, unknown flag, unknown demo → exit 2, `Usage:` on stderr, empty stdout;
- the transcript lane: the Markdown block contains `### After`, a fenced block with `$ gig …`, captured stdout, the `[stderr]` section only when stderr is non-empty, and `[exit N]` including a non-zero exit for the usage-error command;
- rig isolation: with the test's own `HOME` seeded with a sentinel `~/.config/gig/config.yaml` and a sentinel env var (e.g. a fake `*_API_KEY`), the transcript shows neither, and nothing is written under that HOME;
- `--before` (when a git ref is available in the test repo, e.g. a temp repo or `HEAD`): both `### Before` and `### After` sections appear, and the temporary worktree is gone afterwards (`git worktree list` no longer lists it);
- recording lane with VHS absent (`PATH` without `vhs`): a clear missing-prerequisite message naming `vhs` on stderr and a non-zero exit, with no partial `.gif`.

The tests must never read or write the real `~/.config/gig/` or `~/.local/state/gig/` (context.md § Conventions). The `--before` test may need a fixture git repo, so that it does not depend on the CI checkout's history depth.

### 6. Mechanics in `fab/project/context.md`

As hexokit does, document how evidence is produced:

- add `just demo <name> [--before [<ref>]]` to `## Commands`;
- add `scripts/demo.sh` to the `scripts/` line and `demos/` under `docs/` in `## Repository Layout`;
- add a short **PR evidence** paragraph explaining the demo file kinds and the rig, what `--before` does, where output lands (`.demo/`, gitignored), the printed block and `gh pr edit --attach` line, and the VHS prerequisites (`vhs`, `ttyd`, `ffmpeg`), with the instruction to install them when absent (`brew install vhs`, which brings `ttyd` and `ffmpeg`) before recording, so that a missing tool is never the reason a PR lacks its recording;
- add a small "which evidence?" table, the gig counterpart of hexokit's `operator.md` table:

| The diff… | Evidence |
|---|---|
| changes what a command prints (stdout, stderr, exit code, help) | `just demo <name> --before` with a `docs/demos/<name>.demo` transcript |
| changes the bare-`gig` role menu | `just demo menu --before` (`docs/demos/menu.tape`) |
| changes shell completion (TAB behavior) | a `docs/demos/<name>.tape` recording that presses `Tab` |
| changes how `gig start` hands over to the agent | a `docs/demos/<name>.tape` recording with the fake agent |
| has nothing observable | nothing: write `No evidence: <reason>` and how you validated |

The stale facts in `context.md` are **out of scope**: it says four roles ship while the constitution says five, and it predates `gig doctor` and the role menu. This change edits only the parts above. The staleness is noted for a later change.

### 7. `.gitignore`

Add `.demo/` (demo output) so transcripts and recordings are never committed.

## Affected Memory

- `cli/pr-evidence`: (new) the `just demo` / `scripts/demo.sh` contract (demo file kinds, rig isolation, `--before` base resolution and worktree cleanup, output files and the printed Markdown block, the VHS prerequisite check) and its Go tests. This follows how `cli/distribution` documents `scripts/render-formula.sh` and `formula_test.go`. The PR Evidence rule itself lives in the constitution, not memory.

## Impact

- **Files added:** `scripts/demo.sh`, `docs/demos/roster.demo`, `docs/demos/menu.tape`, `src/cmd/gig/demo_test.go`.
- **Files modified:** `justfile` (new `demo` recipe), `fab/project/constitution.md` (new § PR Evidence, 1.2.0 → 1.3.0), `fab/project/context.md` (mechanics), `.gitignore` (`.demo/`).
- **No change to gig's runtime behavior or CLI surface.** Nothing under `src/internal/` or the commands changes, so this PR is itself exempt (`No evidence: tooling and process only`). `source_paths` is `src/`, and the only file added there is a test. `true_impact_exclude` covers `fab/` and `docs/`.
- **Dependencies:** none added to `go.mod`. Runtime prerequisites of the recording lane only: `vhs`, `ttyd`, `ffmpeg` (installed by the PR author via Homebrew when absent, as `fab/project/` instructs; checked, never installed by the script). The transcript lane needs only bash, git and go.
- **Constitution IV** (neutral about callers): the demo tooling is repo tooling, not gig behavior. gig itself learns nothing about VHS, PRs or fab. The base-branch lookup through `fab resolve` lives only in the script, with git fallbacks.
- **CI:** `go test ./...` will run `demo_test.go`. The tests must pass on GitHub's ubuntu runners without VHS (the recording-absent path is the one tested), and the build step needs `go` on PATH (already true in CI).
- **Releasing:** none. Releasing is the user's action, and this change cuts no release.

## Open Questions

- Should the demo tests' `--before` case run against a fixture git repo built in the test, or against the real checkout's `HEAD`? (CI checkouts can be shallow.) Leaning fixture repo; decide at plan time.
- Should `just demo` accept several names in one invocation (`just demo roster menu --before`)? Not needed for v1. One name per call keeps the printed block simple.
- Should a `.demo` transcript also be able to set up rig state (e.g. a seeded `gig.yaml` in the working directory) before its commands? v1 assumes setup is just more command lines (e.g. `gig preset use claude-codex`), which also show in the transcript.

## Clarifications

### Session 2026-12-04

- **Q: `vhs` and `ttyd` are not installed here. Install them and record the seed tape, or ship the tape unverified?**
  A: The place in `fab/project/` that tells agents a recording is needed is also the place that tells them to install the tools when absent. So the constitution states the obligation, `context.md` gives the install command, and this change installs the tools and records the menu tape once (rows 10 and 20).
- **Q: Where do demo files live, and should they be in the repo at all?**
  A: In `docs/demos/` (`<name>.demo` and `<name>.tape`), committed. They are small text inputs, each under 1 KB, and committing them is what lets Before and After run the same script. Outputs (transcripts, GIFs) stay in the gitignored `.demo/` folder and go into the PR (row 15).

### Session 2026-12-04 (bulk confirm)

| # | Action | Detail |
|---|--------|--------|
| 12 | Confirmed | — |
| 14 | Confirmed | — |
| 16 | Confirmed | — |
| 17 | Confirmed | — |
| 18 | Confirmed | — |
| 19 | Confirmed | — |

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Add `### PR Evidence` under "Additional Constraints" in `fab/project/constitution.md`, scoped to any change to what a gig command prints or does observably (stdout, stderr, exit code, help output), with labeled **Before** (merge-base build) / **After** (PR build) evidence, same commands, comparable conditions | Discussed: user approved drafting the constitution section (decision 1) | S:95 R:80 A:90 D:90 |
| 2 | Certain | The default medium is a text transcript (command, stdout, stderr, exit code) in fenced code blocks, generated by the recipe, not typed by hand | Discussed: user chose "transcripts plus VHS"; screenshots rejected because images cannot be diffed or searched (decision 2) | S:95 R:80 A:90 D:95 |
| 3 | Certain | VHS recordings are used only for the interactive cases: bare-`gig` role menu, shell completion (TAB), `gig start` handover | Discussed: user decision 3; `freeze`, `asciinema`+`agg`, `tmux capture-pane` rejected | S:95 R:80 A:90 D:90 |
| 4 | Certain | Recordings and images are uploaded via `gh pr create --attach` / `gh pr edit --attach`, never committed; transcripts are pasted as text; `.demo/` output is gitignored | Discussed: decision 4; gh 2.106 has `--attach`; gitignore follows from "never committed" | S:90 R:85 A:90 D:90 |
| 5 | Certain | Exemption wording `No evidence: <reason>` plus the validation performed; an incomplete required run is explained in the PR body and the missing evidence named | Discussed: decision 5 (mirrors hexokit's `No recording:` with gig's wording) | S:95 R:85 A:90 D:95 |
| 6 | Certain | `just demo <name> --before` delegates to `scripts/demo.sh`; it builds the merge-base binary in a temporary detached worktree removed on EXIT, runs the same demo against both, and prints the Markdown block (plus the `gh pr edit --attach` line for recordings); a failing before pass is reported, not fatal | Discussed: decision 6, mirroring hexokit's `scripts/demo.sh`; `just`→`scripts/` is the repo convention | S:90 R:75 A:85 D:85 |
| 7 | Certain | Demos run on a throwaway rig (temp `$HOME`, XDG dirs neutralised, fake agent CLIs on a minimal temp `PATH`, clean env) and never touch the real `~/.config/gig/` or `~/.local/state/gig/` or leak credentials | Discussed: decision 6 + Constitution VII; reuses the Go test rig idea (`main_test.go` opts, `launch_test.go` fakes) | S:90 R:80 A:85 D:85 |
| 8 | Certain | Constitution MINOR bump 1.2.0 → 1.3.0, Last Amended 2026-12-04, Ratified unchanged | Discussed: decision 7 | S:100 R:90 A:95 D:100 |
| 9 | Certain | Document the mechanics (command, demo kinds, rig, `--before`, output, VHS prerequisites, "which evidence?" table) in `fab/project/context.md` | Discussed: decision 8, as hexokit does (its operator.md table folded into context.md here since gig has no operator.md) | S:85 R:85 A:80 D:80 |
| 10 | Certain | When `vhs`/`ttyd`/`ffmpeg` are missing, the recording lane fails fast naming each tool and the Homebrew install hint; the script never installs anything; the transcript lane of the same name still runs. The instruction to install the tools when absent lives in `fab/project/` beside the rule that asks for recordings (constitution § PR Evidence states the obligation, `context.md` gives the command) | Clarified — user changed to: the place that tells agents to add the recording also tells them to install the tools if not present | S:95 R:85 A:75 D:70 |
| 11 | Certain | Default base ref is the merge-base of HEAD with the change's base branch (via `fab resolve --base-branch` when available), else `origin/main`, else `main` | Copied from hexokit's resolution order; fab lookup is optional so the script stays usable without fab | S:75 R:85 A:80 D:80 |
| 12 | Confident | The script is tested TDD-style through Go tests in `src/cmd/gig/demo_test.go` run by `go test ./...`, covering usage errors, the transcript block, rig isolation, `--before` worktree cleanup, and the VHS-absent message | Clarified — user confirmed | S:95 R:75 A:80 D:65 |
| 13 | Certain | Context.md staleness (four vs five roles, missing `gig doctor` and menu) is left out of scope; only the evidence mechanics are added | Description marks it "NOT in scope unless trivially adjacent"; keeping the diff focused | S:80 R:90 A:80 D:75 |
| 14 | Certain | No CI or `git-pr` enforcement of the rule; the constitution (always-load) plus the one-command recipe is the mechanism | Clarified — user confirmed | S:95 R:90 A:75 D:75 |
| 15 | Confident | Demo files live in `docs/demos/`: `docs/demos/<name>.demo` (one shell command per line, `#` comments) for transcripts, `docs/demos/<name>.tape` for VHS; the lane is picked by extension, both run if both exist. They are committed inputs (each under 1 KB); outputs stay in the gitignored `.demo/` | Clarified — user changed to `docs/demos/` (from a top-level `docs/demos/`); `docs/wiki/` rejected because it holds the HTML design studies | S:95 R:70 A:50 D:35 |
| 16 | Confident | Printed block shape: `### Before (<short-sha>)` / `### After (working tree)` headings with ```console fences holding `$ <cmd>`, stdout, a `[stderr]` section when non-empty, and `[exit N]`; recordings as `![name before](./.demo/<name>-before.gif)` refs | Clarified — user confirmed | S:95 R:85 A:60 D:45 |
| 17 | Confident | Recordings default to GIF, written via a generated wrapper tape that owns `Output`, a hidden rig prelude (`Hide`/`Show`, `PS1='$ '`) and `Source`s the committed tape | Clarified — user confirmed | S:95 R:80 A:55 D:40 |
| 18 | Confident | Seed demos: `docs/demos/roster.demo` (plain-text surfaces incl. one usage error) and `docs/demos/menu.tape` (role menu); completion and `gig start` tapes added by the first PR that needs them | Clarified — user confirmed | S:95 R:85 A:55 D:40 |
| 19 | Confident | Memory: a new `cli/pr-evidence` file documents the script's contract and tests (the rule itself stays in the constitution); `docs/specs/` gains nothing | Clarified — user confirmed | S:95 R:80 A:50 D:35 |
| 20 | Certain | The seed tape is verified in this change: install `vhs` (and `ttyd`) with Homebrew during apply and record `docs/demos/menu.tape` once; the recording is not committed | Clarified — follows the user's answer that authors install the tools when absent | S:95 R:85 A:85 D:85 |

20 assumptions (14 certain, 6 confident, 0 tentative, 0 unresolved).
