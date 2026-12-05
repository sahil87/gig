# Intake: Adopt the Toolkit PR-Evidence Standard

**Change**: 261205-ekv0-adopt-pr-evidence-standard
**Created**: 2026-12-05

## Origin

One-shot `/fab-new` invocation. The user's raw input:

> Adopt the shll toolkit's new pr-evidence standard in gig (read it with `shll standards pr-evidence`; canonical source sahil87/shll docs/site/standards/pr-evidence.md, merged in shll PR #126). The standard now owns the shared PR-evidence contract that gig's fab/project/constitution.md § PR Evidence currently restates: labeled Before (merge-base build) / After (PR build) from the same commands; bug fix shows repro then fix, feature shows absence then presence; throwaway isolated rig with no credentials; images/video as `gh pr --attach` attachments, never committed, demo inputs committed; `No evidence: <reason>` escape; incomplete runs disclosed and only produced evidence reported; and the `just demo <name> [--before [<ref>]]` recipe interface. Trim § PR Evidence to what is gig-specific and not already in the standard — text transcripts from `just demo` as gig's default medium; VHS recordings required for the bare-`gig` role menu, Tab completion and the `gig start` handover; the vhs/ttyd/ffmpeg prerequisite and `brew install vhs`; the rig specifics (temporary HOME, fake agent CLIs on a temporary PATH, keeping ~/.config/gig and ~/.local/state/gig out of the run) — plus one sentence saying the pr-evidence standard governs the shared contract. Do not restate the standard's rules. Repo rules may tighten the standard, never loosen it. Then check fab/project/context.md § Commands (the PR evidence paragraph and the 'The diff… → Evidence' table) and docs/memory/cli/pr-evidence.md for wording that duplicates or contradicts the standard and make them consistent, and verify scripts/demo.sh meets the standard's § The just demo interface (a pass that could not run is reported, never silently omitted; report on stdout, diagnostics on stderr) — fix it with tests if not. The constitution edit removes restated MUST rules: follow the repo's governance versioning and dated-comment convention. The PR body follows the standard: `No evidence: <reason>` if nothing observable changes.

During intake the agent read the standard (`shll standards pr-evidence`), the current constitution, `fab/project/context.md`, `docs/memory/cli/pr-evidence.md`, `scripts/demo.sh` and `src/cmd/gig/demo_test.go`, and audited `scripts/demo.sh` against the standard. The audit found gaps (see § What Changes → 4), so the change includes a script fix, developed test-first.

## Why

1. **The problem.** gig and hexokit each wrote near-identical PR-evidence rules into their constitutions. The shll toolkit lifted that shared contract into a standard (`pr-evidence`, shll PR #126) that binds every toolkit repo. gig's constitution already binds the repo to all toolkit standards (§ Toolkit Standards: "Standards added or revised there bind this repo without further amendment"), so § PR Evidence now states the same rules twice — once in the standard, once locally.
2. **The consequence of leaving it.** A rule held twice drifts. When the standard is revised, gig's restatement either silently contradicts it or needs a parallel constitution amendment. Readers also cannot tell which of gig's rules are gig-specific and which are the toolkit's.
3. **Why this approach.** The standard's own § "What each repo adds" says each repo names only its tools per medium, its surface-to-evidence mapping, any extra requirements, and any unrecordable surface. Trimming § PR Evidence to exactly that, with a pointer to the standard, makes the standard the single owner of the shared contract (owner-or-pointer). The rejected alternative — keeping the restatement "for convenience" — is the duplication the standard was written to remove.
4. **The script.** The standard's § The `just demo` interface requires that "a pass that could not run is reported in the output, never silently omitted" and that "the report goes to stdout and diagnostics go to stderr". gig is named the reference implementation in the standard's Conformance section, so the recipe must actually meet that rule. Today several failure paths only reach stderr and drop the pass from the stdout report (details below).

## What Changes

### 1. `fab/project/constitution.md` § PR Evidence — trim to gig-specific rules

Replace the whole current `### PR Evidence` section (six paragraphs: Before/After rule, transcripts and VHS, rig, attachments, recording tools, no-evidence/incomplete) with a short section that keeps only what the standard does not already say, plus one sentence naming the standard. Target text (apply may polish wording but MUST NOT add back any rule the standard owns):

```markdown
### PR Evidence

The toolkit's `pr-evidence` standard (`shll standards pr-evidence`) governs the shared PR-evidence contract. This section adds only what is specific to gig; it may tighten that standard, never loosen it.

Text evidence is a transcript generated by `just demo` from a committed `docs/demos/<name>.demo`. Changes to the interactive role menu opened by bare `gig` on a terminal, shell completion with Tab, or the handover from `gig start` to an agent's interactive screen MUST also carry a VHS recording generated by `just demo` from a committed `docs/demos/<name>.tape`.

Recordings require `vhs`, `ttyd` and `ffmpeg`; `brew install vhs` installs all three.

The rig MUST use a temporary `HOME` and fake agent CLIs on a temporary `PATH`, and MUST keep the user's `~/.config/gig/` and `~/.local/state/gig/` out of the run.
```

Rules removed because the standard owns them (do NOT restate any of these anywhere in the section): labeled Before (merge-base build) / After (PR build) from the same commands under comparable conditions; bug fix = repro then fix, feature = absence then presence; transcript shows each command with stdout, stderr and exit code; credentials kept out of evidence; images/video uploaded with `gh pr create|edit --attach` and never committed, demo inputs committed; the author installs missing tools and produces the evidence; `No evidence: <reason>` plus validation; incomplete runs named and only produced evidence reported.

Tightenings gig keeps (these are stricter than the standard and stay as MUST): transcripts are generated by `just demo` (the standard allows hand-produced evidence until a repo adopts the recipe); the three interactive surfaces need a VHS recording; the rig's specific isolation (temp `HOME`, fakes on temp `PATH`, gig's config and state homes kept out).

The § Toolkit Standards article is unchanged.

### 2. Constitution governance — version bump and dated comment

- **Version**: `1.4.0` → `1.4.1` (PATCH). The repo's governance convention (from `/fab-setup` Constitution Update Mode, which this repo's version history follows: 1.0.0 → 1.1.0 → … → 1.4.0) is: add a constraint = MINOR, modify a constraint = PATCH, remove a *principle* = MAJOR. This edit modifies an Additional Constraint. No obligation is loosened, because every removed MUST still binds through § Toolkit Standards and the `pr-evidence` standard, so PATCH is the fitting bump.
- **Last Amended**: `2026-12-05` (unchanged date, already today; set it regardless).
- **Dated comment**: gig's constitution has no dated comments yet. Adopt the toolkit's convention as used in `sahil87/fab-kit`'s `fab/project/constitution.md` — an HTML comment below the Governance line, opening with `{YYYY-MM-DD} ({change-id})`, saying what changed, why, and the version bump. Proposed text:

```markdown
<!-- 2026-12-05 (261205-ekv0): Trimmed Additional Constraints § PR Evidence to the rules
     specific to gig. The toolkit's `pr-evidence` standard (shll PR #126) now owns the
     shared contract — Before/After from the merge base and the PR build, isolated rig,
     attachments, `No evidence:` and incomplete-evidence disclosure, and the `just demo`
     interface — and binds this repo through § Toolkit Standards. The restated MUST rules
     were removed, not relaxed. Patch version bump from 1.4.0 to 1.4.1. -->
```

### 3. `fab/project/context.md` § Commands — remove duplication, keep gig's mapping

The standard's § "What each repo adds" expects the repo's context to name its tools per medium and its surface-to-evidence mapping. Keep those; drop what restates the standard.

- **PR evidence paragraph** (currently: "**PR evidence** uses committed `docs/demos/<name>.demo` … The formula installs all three tools."). Rewrite so it:
  - opens by saying `just demo` implements the `pr-evidence` standard's recipe interface (`shll standards pr-evidence`);
  - keeps gig's implementation specifics: committed `docs/demos/<name>.demo` command lists for transcripts and `docs/demos/<name>.tape` for VHS recordings; each pass runs with a temporary `HOME` and fake agent CLIs; `--before` runs the same demo against the merge-base build in a detached worktree (base branch from `fab resolve --base-branch`, falling back to `origin/main` then `main`), and a ref after `--before` selects a different base;
  - drops the restatement of the interface's outputs (`.demo/` gitignored, Markdown block, `gh pr edit --attach` line) — or reduces it to a pointer;
  - drops the `brew install vhs` sentence, because the constitution now owns the recording prerequisite (one owner; context may say "see constitution § PR Evidence for recording prerequisites" if a pointer reads better).
- **"The diff… → Evidence" table**: keep the four gig surface rows (command output → `.demo` transcript with `--before`; bare-`gig` role menu → `menu.tape`; shell completion → a `.tape` with Tab; `gig start` handover → a `.tape` recording the handover to the fake agent). Remove the last row ("Has no observable effect → Write `No evidence: <reason>`…") since the standard owns the escape label, and add one sentence after the table: everything not in the table — the `No evidence:` label, incomplete runs, attachments — follows the standard. Check that no row contradicts the standard (e.g., a change to a surface that is both text and interactive needs both kinds of evidence — the standard says so; the table must not imply one replaces the other).

### 4. `scripts/demo.sh` — report every pass that could not run, on stdout

**Audit against the standard's § The `just demo` interface** (recorded here so apply does not need to redo it):

| Standard rule | Current behavior | Verdict |
|---|---|---|
| `just demo <name> [--before [<ref>]]`, committed inputs, writes to gitignored `.demo/` | Yes | OK |
| Bare `--before` = merge base with base branch; `--before <ref>` honors the ref | Yes (`fab resolve --base-branch`, then `origin/main`, `main`) | OK |
| Prints produced files, labeled Before/After Markdown, one `gh pr edit --attach` line only for binary media | Yes | OK |
| Diagnostics on stderr | Yes — build output, worktree messages, VHS output, "Building gig…", missing-tool lines all go to stderr | OK |
| Before build/rig/worktree failure reported | Yes — "Before was not produced: the base build failed." on stdout | OK |
| Before recording failure reported | Yes — appended to `before_problem` → "Before evidence is incomplete: … the base recording failed." | OK |
| **Recording tools missing, name has both `.demo` and `.tape`** | Transcripts are printed on stdout, exit 1; the missing recording passes appear only on stderr ("Missing recording prerequisite: …"). The stdout report does not mention them. | **Gap** |
| **Recording tools missing, tape-only name** | `main` returns 1 before building; stdout is empty (test `TestDemoMissingRecordingTools/menu` asserts `stdout == ""`). | **Gap** — the standard cites "a missing prerequisite" as its example of a pass to report in the output |
| **After recording fails** (`vhs` errors or writes an empty GIF) | `record_passes` returns 1 → exit 1; stdout report omits any mention of the missing After recording (only stderr "Could not record …"). If the Before recording succeeded, the report shows Before's GIF and silently lacks After's. | **Gap** |
| **After build fails** (or After rig preparation fails) | `main` returns 1 with stderr "Could not build the working tree."; no stdout report, so a Before transcript/recording already written to `.demo/` is never reported. `prepare_rig "$after_rig"` failing exits through `set -e` with no report. | **Gap** |
| Unknown demo / usage error / unresolvable `--before` ref | stderr + exit 2 / exit 1, no passes ran | OK — invocation errors, not a pass that could not run; leave unchanged |

**Required behavior after the fix.** Once demo selection and Before-commit resolution succeed, the script ALWAYS prints the stdout report, and the report names every requested pass that was not produced together with its reason. Requested passes are {Before (only with `--before`), After} × {transcript (if `<name>.demo` exists), recording (if `<name>.tape` exists)}. Diagnostics (build output, VHS output, the per-tool "Missing recording prerequisite: <tool>" lines, the `brew install vhs` hint) stay on stderr; the stdout report carries a one-line reason per missing pass. Exact wording is apply's choice but should follow the existing report style, e.g.:

```text
Before was not produced: the base build failed.                       # existing
Before evidence is incomplete: the base recording failed.             # existing
After was not produced: the working-tree build failed.                # new
After evidence is incomplete: the recording failed.                   # new (transcript produced, GIF not)
After was not produced: the recording tools are missing (vhs, ttyd).  # new (tape-only)
Before evidence is incomplete: the recording tools are missing (vhs). # new (both inputs, --before)
```

Exit codes are unchanged: `0` when every After pass was produced (a Before-only failure stays exit 0, as `TestDemoBeforeBuildFailure` asserts today); `1` when recording tools are missing, any After pass failed, or the After build failed; `2` for usage errors. With recording tools missing on a tape-only name, the script need not build gig at all (nothing can be produced) — it prints the report naming the missing passes and exits 1.
<!-- assumed: tape-only + missing tools now prints a stdout report and skips the build — standard cites a missing prerequisite as a pass to report; reverses an existing test assertion -->

**Tests first (Constitution IX)** — in `src/cmd/gig/demo_test.go`, committed before the script fix:

- `TestDemoMissingRecordingTools`: for `both`, stdout additionally names the missing After recording (and, in a `--before HEAD` sub-case, the missing Before recording); for `menu` (tape-only), stdout is no longer empty — it names the missing After pass (and Before with `--before`) and the reason; stderr still lists `vhs`, `ttyd`, `ffmpeg` and `brew install vhs`; exit stays 1; no GIF is written.
- New `TestDemoRecordingFailure`: a fake `vhs` that exits non-zero (or writes an empty output) → exit 1, stdout names the missing After recording; with `--before HEAD`, both passes are named; no `gh pr edit --attach` line names a GIF that was not produced.
- New `TestDemoAfterBuildFailure`: commit a buildable fixture, break the working tree's `main.go`, run `x --before HEAD` on a `.demo` → exit 1, stdout contains `### Before (<sha>)` with the transcript and a line saying After was not produced because the working-tree build failed; worktrees and scratch cleaned up (`checkDemoWorktrees`, `checkDemoScratchEmpty`).
- Stream separation: in the new and changed tests, assert diagnostics do not leak into stdout (e.g., stdout does not contain "Missing recording prerequisite", "Building gig", or "Could not record").

### 5. `docs/memory/cli/pr-evidence.md` — consistency (hydrate)

The memory file describes the script, which is its job; it does not restate the standard's PR-body rules, so no deletions are expected. Hydrate updates:
- Overview: note that the recipe implements the toolkit `pr-evidence` standard's `just demo` interface.
- "Requirement: Output is ready to paste into a PR" and "Requirement: VHS records…" / "Before and After build…": replace "An unresolved baseline or failed After build exits 1" and the missing-tools behavior with the new always-report behavior (every requested pass that was not produced is named on stdout with its reason; exit codes as above); add scenarios for the After build failure and the missing-tools report.
- "Requirement: Go tests exercise the recipe script": mention the recording-failure and After-build-failure coverage.
- Design Decision "Recording prerequisites are checked by the script": its "Why"/"Rejected" already reject silent omission — keep, and note the report now carries it on stdout.

## Affected Memory

- `cli/pr-evidence`: (modify) the recipe always prints its stdout report once a run starts and names every requested pass that was not produced (missing recording tools, failed recording, failed After build) with its reason; exit codes unchanged; note the recipe implements the toolkit `pr-evidence` standard's interface

## Impact

- `fab/project/constitution.md` — § PR Evidence rewritten; Governance version 1.4.0 → 1.4.1 and first dated comment.
- `fab/project/context.md` — § Commands PR-evidence paragraph and evidence table.
- `scripts/demo.sh` — `main`, `print_report`, `record_passes`, and the missing-tools early return; no change to the recipe's arguments, inputs, `.demo/` file names or Markdown section format.
- `src/cmd/gig/demo_test.go` — updated `TestDemoMissingRecordingTools`; new `TestDemoRecordingFailure`, `TestDemoAfterBuildFailure`.
- `docs/memory/cli/pr-evidence.md` — via hydrate.
- No change to the `gig` binary, its commands, help or JSON output. `justfile` unchanged.
- **PR body.** No `gig` command changes observably. The `just demo` recipe's report does change for failure paths. The PR body should either carry hand-produced Before/After transcripts of the recipe's report for one failure path (e.g. `scripts/demo.sh menu` with `vhs` absent from `PATH`, run from the merge-base checkout and from the PR checkout on a temporary `HOME`), or state `No evidence: <reason>` naming the Go tests that cover the change — see Assumption 9. The PR body MUST NOT claim evidence that was not produced.
<!-- assumed: PR evidence form for the recipe's own report change is decided at ship — hand Before/After of a missing-vhs run, or No evidence: naming the Go tests -->

## Open Questions

- None blocking. Assumption 9 (which form the PR evidence takes for the recipe's own report change) is left to the ship stage.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | § PR Evidence keeps only: `just demo` transcripts as default medium, VHS required for bare-`gig` menu / Tab completion / `gig start` handover, vhs/ttyd/ffmpeg + `brew install vhs`, rig specifics; plus one sentence naming the standard and the tighten-never-loosen rule | Enumerated explicitly by the user | S:95 R:85 A:90 D:90 |
| 2 | Certain | § Toolkit Standards article stays unchanged; it is what makes the standard binding | Its text already says revised standards bind without amendment | S:80 R:90 A:95 D:90 |
| 3 | Confident | Version bump is PATCH 1.4.0 → 1.4.1 | `/fab-setup` convention: modify constraint = PATCH; no obligation loosened since the standard still binds. MINOR would also be defensible | S:60 R:85 A:70 D:60 |
| 4 | Confident | Dated comment follows fab-kit's form `<!-- YYYY-MM-DD (change-id): … -->` below the Governance line, the first one in gig's constitution | User asked to follow the dated-comment convention; gig has none yet, fab-kit's constitution is the toolkit precedent | S:75 R:90 A:70 D:70 |
| 5 | Confident | `brew install vhs` moves to the constitution as its single owner; context.md drops it or points to the constitution | User lists it in the constitution's kept content; owner-or-pointer avoids a second copy | S:70 R:90 A:75 D:65 |
| 6 | Confident | Context table drops the "no observable effect → No evidence" row and adds a sentence deferring everything else to the standard | The standard owns the escape label; the table's job is gig's surface-to-evidence mapping | S:70 R:90 A:75 D:70 |
| 7 | Confident | demo.sh: once a run starts, always print the stdout report naming each requested pass not produced, with a reason; exit codes unchanged; invocation errors (usage, unknown demo, unresolvable ref) stay stderr-only | Standard: a pass that could not run is reported in the output, citing a missing prerequisite; invocation errors run no pass | S:70 R:80 A:75 D:60 |
| 8 | Tentative | Tape-only run with recording tools missing prints a stdout report (instead of today's empty stdout) and skips the build | The standard's own example is a missing prerequisite; reverses an existing test assertion, so flagged for review | S:55 R:80 A:60 D:45 |
| 9 | Tentative | PR evidence: hand-produced Before/After of the recipe's report for a missing-vhs run, or `No evidence:` naming the Go tests, decided at ship | The recipe is repo tooling, not a gig command; `just demo` cannot evidence itself since both passes use the current script | S:50 R:90 A:50 D:40 |
| 10 | Confident | memory/cli/pr-evidence.md needs only consistency updates for the new behavior plus a pointer to the standard; it does not restate the standard's PR-body rules | Audited during intake: it describes the script only | S:70 R:90 A:80 D:75 |

10 assumptions (2 certain, 6 confident, 2 tentative, 0 unresolved).
