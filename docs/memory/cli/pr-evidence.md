---
type: memory
description: "The just demo recipe for gig transcripts and VHS recordings, implementing the toolkit pr-evidence standard's recipe interface. Covers demo inputs, rig isolation, before and after builds, browser caching, the report of produced and missing passes, and Go tests."
---
# PR Evidence Tooling

**Domain**: cli

## Overview

`just demo <name> [--before [<ref>]]` delegates to `scripts/demo.sh` to generate terminal evidence from a working-tree build and an optional baseline build. The script resolves the repository root from its own path. It implements the recipe interface of the toolkit's `pr-evidence` standard (`shll standards pr-evidence`), which owns the PR-body rules; the constitution's § PR Evidence holds the rules specific to gig.

## Requirements

### Requirement: Demo inputs select the output type

The script SHALL read `docs/demos/<name>.demo` as one shell command per line, skipping blank lines and comments that start with `#` after optional whitespace. It SHALL read `docs/demos/<name>.tape` as a VHS recording. A name with both files runs the transcripts before the recordings. The bundled `roster.demo` exercises the roster, role lookup, CLI listing, and a usage error. The bundled `menu.tape` opens bare `gig`, moves the role cursor, selects the `claude-codex-kimi` preset tab, and quits.

Invalid arguments SHALL print `Usage:` on stderr and exit 2 with empty stdout. An unknown demo name also lists the available names on stderr.

### Requirement: Before and After build the same command from separate trees

After builds `./cmd/gig` from the working tree's `src/` into a temporary rig, using the version stamping from `scripts/build.sh`. An explicit `--before <ref>` resolves a Git commit. A bare `--before` takes the merge base with the branch returned by `fab resolve --base-branch`, with `origin/main` and then `main` as fallbacks. An unresolved baseline exits 1 before any pass runs, with the reason on stderr and nothing on stdout.

Before SHALL build from a temporary detached worktree and run the same demo inputs from the current checkout. An exit trap cleans up the worktree and rigs, including on failure and handled interrupts. A failed After build or rig skips the After passes, still runs the available Before passes, and exits 1.

#### Scenario: The baseline fails to build

- **GIVEN** the requested baseline resolves and the working tree builds
- **WHEN** the baseline build fails
- **THEN** the report explains why Before is missing, prints After, and exits 0 if After succeeds

#### Scenario: The working tree fails to build

- **GIVEN** the requested baseline resolves and builds
- **WHEN** the working-tree build fails
- **THEN** the report prints the Before transcript and recording, with an attach line for the Before GIF, says After was not produced because the working-tree build failed, and exits 1

### Requirement: The rig isolates demo commands

Each pass SHALL have a fresh `HOME`, working directory, and `bin/` containing the built `gig` and fake `claude`, `codex`, `agy`, and `kimi` executables. The fakes print their names and arguments. The demo shell uses the rig's `bin/` followed by `/usr/bin:/bin`. The script initializes its environment with `env -i` and supplies `HOME`, `PATH`, `TERM`, and `LANG`, alongside the variables the shell derives at startup. Demo commands use the temporary gig config and state locations. The Go build reuses the caller's build and module caches and directs telemetry into the scratch directory.

Transcripts set `NO_COLOR=1` and run each command with `bash -c` and stdin from `/dev/null`. The script uses a 10-second limit when `timeout` or `gtimeout` is available. With neither timer available, the command runs directly with stdin from `/dev/null`. The script captures stdout, stderr, and the exit code separately. A command's nonzero exit becomes transcript data and the remaining commands run.

### Requirement: VHS records the interactive shell with its terminal styles

Recording requires `vhs`, `ttyd`, and `ffmpeg` on the caller's PATH. The script SHALL list each missing tool on stderr, tell the author to run `brew install vhs`, and exit 1. The stdout report names the missing tools as the reason each requested recording was not produced. A name with a transcript still produces its transcripts. A tape-only name skips the builds and prints only that report.

The wrapper tape sets the GIF output path and sources the committed tape after a hidden prelude. The prelude exports the rig's `HOME` and restricted `PATH`, sets `PS1='$ '`, changes to the rig's working directory, unsets `OLDPWD`, and clears the screen. The VHS process keeps access to the tool PATH and starts with `NO_COLOR` unset.

For each recording pass, the script SHALL link the rig's `$HOME/.cache/rod` to the caller's `${XDG_CACHE_HOME:-$HOME/.cache}/rod`. VHS reuses the browser across passes and invocations. The link also exposes that cache to the recorded shell through its temporary home. A transcript-only run leaves the caller's browser cache untouched.

### Requirement: Output is ready to paste into a PR

The script SHALL write transcripts as `.demo/<name>-<pass>.md` and recordings as `.demo/<name>-<pass>.gif`, where `<pass>` is `before` or `after`. Git ignores `.demo/`. Stdout lists the produced files with byte sizes and prints Markdown headed `### Before (<short-sha>)` and `### After (working tree)` for the available passes. Without a comparison, the report explains that Before was omitted. Diagnostics go to stderr.

Once the demo name is valid and the requested baseline resolves, the script SHALL print the report and name every requested pass it did not produce, with one reason per side: `Before|After was not produced: <reason>.` when the side has no evidence, and `Before|After evidence is incomplete: <reason>.` after a partial section. Reasons cover missing recording tools, a failed recording, a failed build or rig, an unwritable transcript, and a scratch or `.demo` directory that cannot be created. Missing After evidence exits 1; missing Before evidence alone exits 0. Usage errors exit 2 with empty stdout.

Transcript sections use a `console` fence containing `$ <command>`, stdout, an optional `[stderr]` section, and `[exit N]` for each command. Recording sections contain Markdown image references. When the run produces GIFs, a final `gh pr edit --attach` line names those files.

### Requirement: Go tests exercise the recipe script

`src/cmd/gig/demo_test.go` runs `scripts/demo.sh` through `go test ./...`. Fixture Git repositories with a small Go module cover usage, transcript output, isolation, scratch cleanup, baseline selection and failure, a failed working-tree build, scratch and output directory failures, and operation without timeout tools. A restricted tool PATH exercises missing VHS prerequisites for tape-only and mixed names, with and without `--before`, and a failing fake `vhs` exercises recording failure. Each failure test checks that no diagnostic reaches stdout. Fake recording tools check wrapper generation, the recorder environment, the Markdown and attachment command, and persistent cache markers from both passes. The seed roster test runs the real repository recipe script and checks that the roster and usage error appear.

## Design Decisions

### Transcripts for text output and VHS for interaction

**Decision**: Generate text transcripts for command output and use VHS tapes for the role menu, shell completion, and the `gig start` handover.

**Why**: Transcripts preserve text for search and diffing. Scripted recordings preserve interactive steps and their visible effects.

**Rejected**: Screenshots as the default give up searchable text. A static `freeze` capture omits interaction. Live `asciinema` sessions rendered with `agg` depend on a live take for each recording.

*Introduced by*: 261204-yhm4-pr-evidence-demo-recipe

### Committed demo inputs and gitignored outputs

**Decision**: Keep `.demo` and `.tape` inputs in `docs/demos/` and generated evidence in the gitignored `.demo/` directory. The PR receives transcript text and recording attachments.

**Why**: Committed inputs make Before and After reproducible from the same small script. Generated evidence is disposable and recordings add repository weight.

**Rejected**: A top-level demos folder adds a root entry. `docs/wiki/` is reserved for design studies. Committing recordings grows repository history.

*Introduced by*: 261204-yhm4-pr-evidence-demo-recipe

### Recording prerequisites are checked by the script

**Decision**: The script checks for recording tools and reports missing ones. The constitution's § PR Evidence gives the installation command.

**Why**: The prerequisite check exposes recording failures early and leaves package installation to the PR author.

**Rejected**: Auto-install adds a platform-specific side effect to evidence generation. Silently omitting recordings hides a failed evidence run.

*Introduced by*: 261204-yhm4-pr-evidence-demo-recipe

### Every requested pass appears in the report

**Decision**: After argument validation and baseline resolution, the script always prints its stdout report and names every requested pass it did not produce, with the reason.

**Why**: The `pr-evidence` standard requires a pass that could not run to be reported in the output, never silently omitted. The PR author pastes the stdout report, so a pass missing from it would disappear from the PR.

**Rejected**: Reporting failures only on stderr leaves the pasted report silent about the missing evidence.

*Introduced by*: 261205-ekv0-adopt-pr-evidence-standard
