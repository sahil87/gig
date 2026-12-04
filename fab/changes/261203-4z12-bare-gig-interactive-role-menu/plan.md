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

**R4.** *(revised in rework cycle 3; three reviews failed on resize cleanup, so the promise is narrowed to what an inline menu can keep)* The Unix terminal driver SHALL use `golang.org/x/term` for terminal detection, size and raw mode. It SHALL parse fragmented arrows and UTF-8 input, and restore mode and cursor before returning to print or exec, including on panic and catchable stop signals. Ctrl-C SHALL print the roster and hint with exit 130, while table `q` and Esc SHALL do so with exit 0. Its drawing SHALL obey these rules:

- **R4a. Fixed frame width.** Every line the menu writes SHALL be at most one column narrower than the minimum menu width (79 columns for the 80-column minimum), however wide the window is, and SHALL end with an explicit line end, never relying on the terminal's automatic wrap. No resize that leaves the window at or above the minimum size can then make the terminal rewrap a menu row. The minimum height SHALL be large enough that painting a frame never scrolls a menu row off the visible screen.
- **R4b. Erase only menu rows.** Redraw and exit SHALL erase exactly the rows the menu last painted, row by row, and SHALL NOT erase to the end of the screen. Text below the menu that the menu never covered SHALL survive navigation and quit, as text above it does.
- **R4c. Size before keys.** After input arrives and before a key is acted on, the driver SHALL read the current window size. When it is below the minimum the key SHALL be discarded and the menu SHALL fall back as in R4e. Enter in particular SHALL NOT start an agent in an undersized window.
- **R4d. Resize at or above the minimum** SHALL redraw the menu in place, with shell output above and below it intact and no menu row left behind after quit.
- **R4e. Resize below the minimum (accepted limitation).** By the time gig learns of the resize, the terminal has already rewrapped the menu's rows or scrolled some into history, and no inline program can erase rows in history. On this path the driver SHALL print the roster and hint and exit 0 with no agent started, and SHALL NOT erase any row it did not paint; where it cannot tell, it erases less. Stale menu rows MAY remain above the roster in this one case. This is the recorded cost of drawing inline instead of on the alternate screen, which the design set aside.

- **GIVEN** a running menu with a fake agent selected
- **WHEN** Enter is pressed
- **THEN** the menu is erased and the fake agent observes the original terminal mode and gig's PID.

- **GIVEN** a menu open in a 100×24 window with a marker line above it and another below it
- **WHEN** the window is resized to 80×24, a key moves the cursor, and `q` is pressed
- **THEN** both marker lines are intact, no menu row remains on the screen or in its history, and the roster and hint follow.

- **GIVEN** a menu open in a 100×24 window
- **WHEN** the window is resized to 79×17 and Enter arrives 3 ms later
- **THEN** no agent starts, the roster and hint are printed, the exit code is 0, and no row the menu did not paint has been erased; stale menu rows are permitted.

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

- [x] T002 Implement the pure menu state and key actions in `src/internal/menu/state.go`. <!-- R2 --> <!-- rework: cycle 2: an empty entry in can.effort makes later efforts unreachable (state.go:200) -->
- [x] T003 Implement table and model frames in `src/internal/menu/frame.go` using shared widths and escaping in `src/internal/render/render.go`. <!-- R3 --> <!-- rework: cycle 2: QuoteTerminalArg leaves a leading "=" unquoted, which zsh expands (render.go:63) -->
- [x] T004 Implement terminal eligibility, key decoding and inline cleanup in `src/internal/menu/terminal_unix.go` and `src/internal/menu/keys.go`, with x/term in `src/go.mod`. <!-- R4 --> <!-- rework: cycle 3 (requirements revised): implement R4a-R4e; fixed 79-column lines, row-by-row erase, size check before every key, best-effort fallback below the minimum -->

- [x] T007 Tests first for revised R4, committed before the fix: a terminal model with a finite height, scrollback and rewrap-on-narrow in `src/internal/menu/terminal_unix_test.go` and the PTY tests in `src/cmd/gig/menu_test.go`, covering R4a (no painted line wider than 79 columns at any window width), R4b (a marker below the menu survives navigation and quit), R4c (Enter 3 ms after a resize to 79×17 starts no agent), R4d (100×18 to 80×18 and 100×24 to 80×24: no menu row on screen or in history after quit) and R4e (100×24 to 36×24: markers intact, roster and hint, exit 0; do not assert that no menu row remains). <!-- R4 -->

### Phase 3: Integration

- [x] T005 Wire bare root, roster, preview and launch through `src/cmd/gig/main.go`, `src/cmd/gig/menu.go`, `src/cmd/gig/roster.go` and `src/cmd/gig/start.go`. Exercise the PTY contracts. <!-- R5 --> <!-- rework: runBare duplicates the roster load/warn/error sequence of roster.go:14-22 (menu.go:16-24) -->

### Phase 4: Documentation and verification

- [x] T006 Update help in `src/cmd/gig/main.go`, the `README.md`, canonical `docs/site/skill.md` and its embedded copy, `docs/wiki/gig-menu-study.html`, `docs/specs/index.md` and `fab/plans/sahil/26-12-03-gig-quality-of-life.md`. Run the full test suite and build. <!-- R6 -->

- [x] T008 Record the R4e limitation in one sentence in the "What it costs" list of `docs/wiki/gig-menu-study.html`: shrinking the window below the minimum while the menu is open can leave menu rows behind, because an inline menu cannot erase rows the terminal has already scrolled into history. <!-- R6 -->

## Acceptance

### Functional Completeness

- [x] A-001 R1: Only an eligible, error-free bare invocation enters the menu.
- [x] A-002 R2: Table navigation and model and effort choices obey the specified keys and lifetimes.
- [ ] A-003 R3: Frames show the required cues and command previews within the terminal width. The first paint can leave old text attached to the typed command. A 64-character role also pushes the model count and source out of the picker header.
- [ ] A-004 R4: The terminal is restored on every exit path, and redraw and exit erase only the rows the menu painted (R4b): text above and below the menu survives navigation and quit. In tmux, a height change from 32 to 18 rows caused cleanup to erase a marker above the frame. On a shared terminal, a wrapped quit roster also overwrote a marker below the frame.
- [x] A-005 R5: The menu uses the shared roster, start, and on-demand model paths.
- [x] A-006 R6: Help, the synchronized skill, the README and design references describe the shipped behavior.

- [ ] A-023 R4: No line the menu paints is wider than 79 columns at any window width, and a resize that keeps the window at or above the minimum leaves no menu row on screen or in history after quit (R4a, R4d). The renderer counts U+2615 (☕) as one cell. A model containing 32 of them wrapped in an 80-column tmux pane and left two menu titles after navigation and quit.
- [x] A-024 R4: A resize below the minimum prints the roster and hint, exits 0, starts no agent and erases nothing the menu did not paint; stale menu rows there are the accepted limitation and are not a defect (R4e).

### Behavioral Correctness

- [x] A-007 R1: Plain bare and explicit roster output, warnings, exit codes and JSON match the existing contract.
- [x] A-008 R5: A here launch uses normal hook resolution and a preset launch bypasses it.

### Scenario Coverage

- [x] A-009 R1: PTY tests distinguish stdout and stderr and exercise each independent pipe fallback.
- [x] A-010 R2: Unit tests cover state transitions and override persistence and reset.
- [x] A-011 R3: Frame tests cover scrolling, source and mark rendering, picker states and command previews.
- [ ] A-012 R4: Tests use a terminal model with a finite height, scrollback and rewrap-on-narrow, and cover cleanup, output and exit codes before launch and on cancel, signal and resize (R4a-R4e). The resize cases keep the height constant for eligible windows, and the screen assertions omit roster output on the shared terminal. The launch test checks cursor visibility and raw mode but does not check the screen inherited by the agent.
- [x] A-013 R5: Binary tests verify argv and PID, and model cache isolation until the picker opens.

### Edge Cases & Error Handling

- [x] A-014 R2: Tab errors and empty model results remain navigable.
- [x] A-015 R4: Split input and a bare Escape are distinguished; the window size is read before every key acts, so Enter in an undersized window starts no agent and the roster is printed (R4c).
- [x] A-016 R5: Discovery and launch failures retain their existing fallback or diagnostic behavior.

### Security

- [x] A-017 R3: Menu data does not inject terminal controls and the preview includes the actual start flags.

### Code Quality

- [x] A-018: State, rendering and terminal handling follow the repository's clear package boundaries.
- [x] A-019: Short, focused functions favor composition and existing helpers.
- [x] A-020: Shared column and launch logic has a single implementation.
- [x] A-021: Frame dimensions, timeouts and control sequences have named definitions.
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
| 9 | Confident | The menu promises clean inline cleanup only while the window stays at or above the minimum; below it, stale menu rows may remain and nothing else is ever erased. Menu lines are capped at 79 columns so resizes above the minimum cannot rewrap them | Three reviews failed on resize cleanup; rows a terminal has scrolled into history cannot be erased inline, and the alternate screen, the only complete fix, was set aside in the design the user accepted | S:55 R:85 A:70 D:60 |

9 assumptions (0 certain, 8 confident, 1 tentative, 0 unresolved).

## Deletion Candidates

- `src/internal/render/render.go:185` — The new exported `PresetSource` is the only production caller of `presetLabel`. One function taking `resolve.Origin` can serve the roster, menu and source-label tests.
