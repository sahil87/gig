# Plan: Interactive role menu for bare gig

**Change**: 261203-4z12-bare-gig-interactive-role-menu
**Intake**: `intake.md`

## Requirements

### CLI: Terminal eligibility and plain roster

**R1.** Bare `gig` SHALL resolve the same roster as `gig who --all` before opening the terminal. It SHALL show an inline menu on stderr only when all three streams are terminals, TERM describes a usable terminal, and the window fits the menu. Pipes, files, dumb or unset TERM, and small windows SHALL receive the existing roster and hint. Roster errors and explicit commands SHALL retain their current output and exit codes.

- **GIVEN** a terminal on stdin and stderr and a pipe on stdout
- **WHEN** bare `gig` runs
- **THEN** the pipe receives the roster and stderr receives the hint without menu escapes.

### CLI: Menu state and one-launch choices

**R2.** The menu SHALL start on the first role of `here`. It SHALL wrap on both table axes, accept the mock's arrows and aliases and 1–9 row jumps, and load sorted usable preset tabs on first visit. A failed tab SHALL show its error and disallow launch. The model picker SHALL filter IDs and labels with Unicode input, keep its cursor within bounds, and show at most nine entries. Model and effort overrides SHALL survive navigation for their own tab and role. The original value SHALL remove its override and `x` SHALL clear both. Ctrl-C SHALL cancel from either view.

- **GIVEN** two roles and two tabs
- **WHEN** a role's effort is changed, the user navigates away and back, then presses `x`
- **THEN** the change is visible on return and both launch flags are cleared by reset.

### CLI: Frames and command preview

**R3.** The menu SHALL share the roster's cell escaping, display widths and preset source labels. It SHALL show scrolling tabs, a common-preset dot only when all `here` rows agree, a four-column table, the detail strip, keys and messages. Colors SHALL mark changed preset cells and launch overrides, and `NO_COLOR` SHALL preserve brackets, cursor and asterisks. The model picker SHALL show its source, filter, current and default tags, and count below. The `typed` command SHALL be shell-quoted and use explicit `start` when shorthand is unavailable. The `runs` preview SHALL use the resolver's start argv and at most two lines.

- **GIVEN** a colored preset tab with a changed CLI and an overridden model
- **WHEN** the menu draws this role
- **THEN** the two cells have distinct marks, the typed line carries the two applicable flags, and the runs line shows the substituted start argv.

### CLI: Inline terminal lifecycle

**R4.** The Unix terminal driver SHALL use `golang.org/x/term` for terminal detection, size and raw mode. It SHALL parse fragmented arrows and UTF-8 input, erase only the menu on redraw and exit, and restore mode and cursor before returning to print or exec, including on panic and catchable stop signals. Ctrl-C SHALL print the roster and hint with exit 130, while table `q` and Esc SHALL do so with exit 0. A resize below the minimum SHALL return to the roster.

- **GIVEN** a running menu with a fake agent selected
- **WHEN** Enter is pressed
- **THEN** the menu is erased and the fake agent observes the original terminal mode and gig's PID.

### CLI: Shared lookup, launch and model discovery

**R5.** The menu SHALL reuse the roster lookup for `here` and preset tabs, with hooks run once per role for `here` and never on preset tabs. Enter SHALL use the normal start lookup and exec, passing only the selected role and explicit overrides. The preview SHALL reuse the loaded preset for its row and avoid re-asking hooks on navigation. Only `m` SHALL use the existing one-CLI model lookup, including its bounded discovery, cache refresh and fallback reasons. The menu SHALL write no launch preferences.
<!-- assumed: use the existing gig models lookup on m, including its droppable cache, as recorded in intake assumption 27 -->

- **GIVEN** a hook-selected preset and a CLI with a model discovery fixture
- **WHEN** the menu opens, the user visits a preset tab, presses `m`, chooses a model and starts
- **THEN** only the initial roster asks the hook, only `m` runs discovery, and the launch receives the selected preset and model.

### Documentation: CLI and design surfaces

**R6.** Root help and its help dump, the README, and the embedded and canonical skill SHALL explain the menu and the plain roster form. The README SHALL describe menu controls. The skill SHALL direct agents to `gig who --all` within the existing 150-line budget. The menu study and Wiki SHALL record the December 3 decision, and the quality-of-life plan SHALL point to the amendment.

- **GIVEN** an agent reading `gig skill`
- **WHEN** it needs the roster
- **THEN** it sees `gig who --all` and is told that bare `gig` can open the interactive menu.

## Tasks

### Phase 1: Tests first

- [x] T001 Write state, frame, key decoding, and binary PTY contract tests in `src/internal/menu/*_test.go` and `src/cmd/gig/*_test.go`. Reproduce failures and commit only tests and the PTY dependency. <!-- R1 -->

### Phase 2: Core implementation

- [x] T002 Implement the pure menu state and key actions in `src/internal/menu/state.go`. <!-- R2 --> <!-- rework: cycleEffort sticks on a duplicated effort value (state.go:194) -->
- [x] T003 Implement table and model frames in `src/internal/menu/frame.go` using shared widths and escaping in `src/internal/render/render.go`. <!-- R3 --> <!-- rework: runs preview quoting of control characters (frame.go:106); long executable path clipped across the two runs lines (frame.go:117); unnamed layout dimensions (frame.go:285-306); color test for override vs differs-from-here styles (frame_test.go:66) -->
- [x] T004 Implement terminal eligibility, key decoding and inline cleanup in `src/internal/menu/terminal_unix.go` and `src/internal/menu/keys.go`, with x/term in `src/go.mod`. <!-- R4 --> <!-- rework: resize makes erase() wipe shell output above the menu (terminal_unix.go:174); first draw overwrites an unterminated line (terminal_unix.go:176); cursor-up escape unnamed (terminal_unix.go:187) -->

### Phase 3: Integration

- [x] T005 Wire bare root, roster, preview and launch through `src/cmd/gig/main.go`, `src/cmd/gig/menu.go`, `src/cmd/gig/roster.go` and `src/cmd/gig/start.go`. Exercise the PTY contracts. <!-- R5 --> <!-- rework: runBare duplicates the roster load/warn/error sequence of roster.go:14-22 (menu.go:16-24) -->

### Phase 4: Documentation and verification

- [x] T006 Update help in `src/cmd/gig/main.go`, the `README.md`, canonical `docs/site/skill.md` and its embedded copy, `docs/wiki/gig-menu-study.html`, `docs/specs/index.md` and `fab/plans/sahil/26-12-03-gig-quality-of-life.md`. Run the full test suite and build. <!-- R6 -->

## Acceptance

### Functional Completeness

- [x] A-001 R1: Only an eligible, error-free bare invocation enters the menu.
- [ ] A-002 R2: Table navigation and model and effort choices obey the specified keys and lifetimes. With a valid effort list of `[low, low, high]`, pressing `e` repeatedly leaves the selection at `low`.
- [ ] A-003 R3: Frames show the required cues and command previews within the terminal width. The `runs` preview can lose part of an executable path that fits across two lines and can show the wrong shell argument for a literal tab.
- [ ] A-004 R4: Inline drawing preserves preceding output and the terminal is restored on exit. Widening the terminal can erase a preceding line after the `typed` command reflows. Opening the menu mid-line also overwrites existing output.
- [x] A-005 R5: The menu uses the shared roster, start, and on-demand model paths.
- [x] A-006 R6: Help, the synchronized skill, the README and design references describe the shipped behavior.

### Behavioral Correctness

- [x] A-007 R1: Plain bare and explicit roster output, warnings, exit codes and JSON match the existing contract.
- [x] A-008 R5: A here launch uses normal hook resolution and a preset launch bypasses it.

### Scenario Coverage

- [x] A-009 R1: PTY tests distinguish stdout and stderr and exercise each independent pipe fallback.
- [x] A-010 R2: Unit tests cover state transitions and override persistence and reset.
- [x] A-011 R3: Frame tests cover scrolling, source and mark rendering, picker states and command previews.
- [ ] A-012 R4: PTY tests cover cleanup, output and exit codes before launch and on cancel, signal and resize. The PTY resize test checks the roster, hint, exit code and terminal mode. It passes when redraw erases the line above the menu, because it never checks the resulting screen contents.
- [x] A-013 R5: Binary tests verify argv and PID, and model cache isolation until the picker opens.

### Edge Cases & Error Handling

- [x] A-014 R2: Tab errors and empty model results remain navigable.
- [x] A-015 R4: Split input and a bare Escape are distinguished, and undersized terminals receive plain output.
- [x] A-016 R5: Discovery and launch failures retain their existing fallback or diagnostic behavior.

### Security

- [ ] A-017 R3: Menu data does not inject terminal controls and the preview includes the actual start flags. The `runs` preview renders a literal tab in a flag value as a backslash and `t` inside single quotes. That spelling passes a different flag value to the shell.

### Code Quality

- [x] A-018: State, rendering and terminal handling follow the repository's clear package boundaries.
- [ ] A-019: Short, focused functions favor composition and existing helpers. `runBare` and `runRoster` each implement the same sequence for loading the roster and reporting its warnings and errors.
- [x] A-020: Shared column and launch logic has a single implementation.
- [ ] A-021: Frame dimensions, timeouts and control sequences have named definitions. Picker layout dimensions and the cursor-up control sequence are still inline literals in `frame.go` and `terminal_unix.go`.
- [x] A-022: The local test commit precedes the implementation.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Tentative | The model picker uses the existing cache and bounded discovery on `m` | The intake's assumption 27 and the mock's source labels match this path | S:40 R:70 A:40 D:40 |
| 2 | Confident | Exit to the plain roster if a resize leaves fewer than 80 columns or 13 lines plus the role count | The intake proposes this behavior and gives the mock's dimensions | S:65 R:90 A:80 D:70 |
| 3 | Confident | Use the mock's Unicode glyphs, including in no-color frames | The width helper covers these glyphs and the intake shows them in plain frames | S:55 R:90 A:80 D:70 |
| 4 | Confident | Wait up to 50 ms for a lone Escape or an incomplete key sequence | A short delay lets normal fragmented terminal sequences arrive while keeping Esc responsive | S:50 R:95 A:75 D:60 |
| 5 | Confident | Keep Unix I/O in a build-tagged file alongside pure state and rendering | The launch package already uses this boundary | S:55 R:90 A:85 D:70 |
| 6 | Confident | Retain the full typed command across wrapped display lines when it exceeds one line, and use the roster if that frame cannot fit | The intake requires a runnable preview and a window that fits the frame | S:60 R:90 A:70 D:65 |
| 7 | Confident | Pass model lookup warnings into the picker, with the discovery failure first | The intake calls for showing why the answer fell back and the frame has one message line | S:65 R:85 A:80 D:65 |
| 8 | Confident | Use shell dollar quoting for typed arguments containing terminal control bytes | Displaying the raw bytes would let them affect the terminal and ordinary cell escapes would change the argument | S:60 R:90 A:80 D:65 |

8 assumptions (0 certain, 7 confident, 1 tentative, 0 unresolved).

## Deletion Candidates

- `src/cmd/gig/roster.go:14` — Once both commands share roster loading and warning handling, remove the duplicate setup block from this command and its counterpart in `runBare`.
- `src/internal/render/render.go:175` — Every production caller of `presetLabel` now goes through this one-line adapter. Exposing the existing origin-based formatter directly would remove the adapter and let its existing tests exercise the public function.
