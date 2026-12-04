# Plan: Interactive role menu for bare gig

**Change**: 261203-4z12-bare-gig-interactive-role-menu
**Intake**: `intake.md`

## Requirements

### CLI: Terminal eligibility and plain roster

**R1.** Bare `gig` SHALL resolve the same roster as `gig who --all` before opening the terminal. It SHALL show an inline menu on stderr only when all three streams are terminals, TERM describes a usable terminal, and the window fits the menu. Pipes, files, dumb or unset TERM, and small windows SHALL receive the existing roster and hint. Roster errors and explicit commands SHALL retain their current output and exit codes. *(Added 4 December 2026, after the user ran the menu in a 75-column pane and got the roster with no explanation.)* The minimum width SHALL be 60 columns, not 80: the frame already fits its columns, tabs and `runs` lines to the window, and the key legend SHALL wrap onto a second line when the window is narrower than the legend, with the minimum height counting that extra line. When all three streams are terminals and `TERM` is usable but the window is below the minimum, gig SHALL say so on stderr, before the roster's hint line, as `the menu needs a window of at least <W>x<H>; this one is <w>x<h>`, with the minimum that applies and the measured size; the same line is printed when a resize closes an open menu. Off a terminal, and under a dumb or unset `TERM`, stdout and stderr are unchanged.

- **GIVEN** a terminal on stdin and stderr and a pipe on stdout
- **WHEN** bare `gig` runs
- **THEN** the pipe receives the roster and stderr receives the hint without menu escapes.

### CLI: Menu state and one-launch choices

**R2.** The menu SHALL start on the first role of `here`. It SHALL wrap on both table axes, accept the mock's arrows and aliases and 1–9 row jumps, and load sorted usable preset tabs on first visit. A failed tab SHALL show its error and disallow launch. The model picker SHALL filter IDs and labels with Unicode input, keep its cursor within bounds, and show at most nine entries. Model and effort overrides SHALL survive navigation for their own tab and role. The original value SHALL remove its override and `x` SHALL clear both. Ctrl-C SHALL cancel from either view.

- **GIVEN** two roles and two tabs
- **WHEN** a role's effort is changed, the user navigates away and back, then presses `x`
- **THEN** the change is visible on return and both launch flags are cleared by reset.

### CLI: Frames and command preview

**R3.** The menu SHALL share the roster's cell escaping, display widths and preset source labels. It SHALL show scrolling tabs, a common-preset dot only when all `here` rows agree, a four-column table, the detail strip, keys and messages. Colors SHALL mark changed preset cells and launch overrides, and `NO_COLOR` SHALL preserve brackets, cursor and asterisks. The model picker SHALL show its source, filter, current and default tags, and count below. The `typed` command SHALL be shell-quoted and use explicit `start` when shorthand is unavailable. The `runs` preview SHALL use the resolver's start argv and at most two lines. *(Added 4 December 2026.)* The one width function the roster and the menu share in `src/internal/render` SHALL count East Asian Wide and emoji-presentation symbols outside its present ranges, such as U+2615, as two cells; delegating to the grapheme-width package that arrives with Bubble Tea or extending the table are both acceptable, and a pinned width test changes only where it contradicts Unicode's East Asian Width data. The model list header SHALL keep the CLI, the model count and the source visible for any valid role name, by bounding the role and CLI fields separately.

- **GIVEN** a colored preset tab with a changed CLI and an overridden model
- **WHEN** the menu draws this role
- **THEN** the two cells have distinct marks, the typed line carries the two applicable flags, and the runs line shows the substituted start argv.

### CLI: Inline terminal lifecycle

**R4.** *(replaced on 4 December 2026 by the user's decision, after four reviews of the hand-written inline driver failed: the menu is drawn by Bubble Tea on the alternate screen. This supersedes the inline rules R4a–R4e of rework cycle 3.)*

- **R4a. Bubble Tea owns the terminal.** Raw mode, key decoding, resize events, repainting and restoring the terminal SHALL be done by `github.com/charmbracelet/bubbletea`. The pure state machine (`src/internal/menu/state.go`) and the frame text (`src/internal/menu/frame.go`) remain the source of behavior and layout: the Bubble Tea model's `Update` maps key messages onto the existing key actions and its `View` returns the frame. The hand-written driver this replaces (the raw-mode read loop, the escape-sequence key parser, cursor-up and erase arithmetic, the parked cursor, the 79-column cap) SHALL be deleted, not kept beside the new one. `golang.org/x/term` MAY remain for the eligibility check.
- **R4b. Alternate screen, on stderr.** The menu SHALL run on the terminal's alternate screen, drawing on stderr and reading stdin. Every byte the menu draws SHALL fall between entering and leaving the alternate screen, so the normal screen (the text above and below the prompt, and the line the cursor is on) is exactly as it was when the menu closes. stdout SHALL receive nothing while the menu is up.
- **R4c. Exit paths.** Table `q` and Esc SHALL leave the alternate screen, restore the terminal, then print the roster on stdout and the hint on stderr, exit 0. Ctrl-C SHALL do the same with exit 130. Enter SHALL leave the alternate screen and restore the terminal completely (cooked mode, cursor visible) before the launch replaces gig, so the agent observes the original terminal mode and gig's PID. A catchable stop signal SHALL restore the terminal and exit 128 plus the signal number. A panic SHALL NOT leave the terminal in raw mode or on the alternate screen.
- **R4d. Size.** Eligibility is unchanged (R1). The frame SHALL use the current window width (the 79-column cap is removed). A resize SHALL repaint at the new size. A resize below the minimum SHALL close the menu as `q` does (roster, hint, exit 0) and start no agent, including when Enter arrives immediately after the resize: the size in force is checked before a key acts.
- **R4e. The model list does not freeze the menu.** Pressing `m` SHALL start the model lookup as a Bubble Tea command and return at once. *(Clarified in rework cycle 3.)* The lookup SHALL begin when Bubble Tea runs that command, not when `Update` builds it: constructing the command starts no discovery and writes no cache, and the command returns the loaded-models message itself. While it runs, the list SHALL show a loading line with a spinner; Esc (back to the table) and Ctrl-C SHALL work during loading, and a result that arrives after the user went back SHALL be dropped. Sources, warnings and the empty case are unchanged.

- **R4f. Keys are normalised once, then mapped.** *(Added in rework cycle 3, after three reviews each found another input variant.)* Every key message SHALL pass through one normalisation step before any binding is consulted, in this order: (1) lock-state modifier bits (Caps Lock, Num Lock, Scroll Lock) are cleared; (2) keypad key codes are mapped to their main-block equivalents (arrows, Enter, digits, and the printable keypad characters as text); (3) a key that still carries Ctrl, Alt, Meta, Super or Hyper is inert unless it is an explicit binding (Ctrl-C to cancel, Ctrl-H as Backspace). Shift is not a chord modifier. Bindings are then looked up by the normalised key alone, in the table and in the model list. Text typed into the filter is whatever valid UTF-8 the terminal delivered, including U+FFFD when it arrives as a valid encoding; only malformed input is dropped. Ctrl-C SHALL cancel from either view under every lock-state combination: terminal restored, roster and hint printed, exit 130.

- **GIVEN** a menu open on a terminal that reports Num Lock with every key
- **WHEN** keypad Down is pressed, then Ctrl-C
- **THEN** the role cursor moves down one row, then the menu closes with the roster, the hint and exit 130.

- **GIVEN** a terminal with a marker line above the prompt and another below it
- **WHEN** bare `gig` opens the menu, the cursor is moved, the window is resized within the eligible range, and `q` is pressed
- **THEN** stderr shows the alternate screen entered before any menu text and left before the hint, both markers are intact on the normal screen, stdout holds only the roster, and the exit code is 0.

- **GIVEN** a running menu with a fake agent selected
- **WHEN** Enter is pressed
- **THEN** the alternate screen is left and the fake agent observes the original terminal mode and gig's PID.

- **GIVEN** a model lookup that takes two seconds
- **WHEN** `m` is pressed and Esc follows within half a second
- **THEN** the table is shown again at once, and the late result changes nothing.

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
- [x] T003 Implement table and model frames in `src/internal/menu/frame.go` using shared widths and escaping in `src/internal/render/render.go`. <!-- R3 --> <!-- rework: Bubble Tea review 2: a 64-character preset name hides the source on the preset detail line at 60 columns (frame.go:113); sweep every frame line for required fields lost to long names at the minimum width -->
- [x] T004 Implement terminal eligibility, key decoding and inline cleanup in `src/internal/menu/terminal_unix.go` and `src/internal/menu/keys.go`, with x/term in `src/go.mod`. <!-- R4 --> <!-- rework: final round: non-breaking space dropped from the filter, single-rune and multi-rune text must share one insertion path (state.go:278) -->

- [x] T007 Tests first for the replaced R4 and the R3 additions, committed before the code: unit tests for the Bubble Tea model in `src/internal/menu` (key message to action, window-size message, the loading state and a dropped late result) and PTY tests in `src/cmd/gig/menu_test.go` (alternate screen entered before any menu text and left before roster, hint or launch; no menu text outside it; nothing on stdout while the menu is up; exit codes for `q`, Esc, Ctrl-C and a stop signal; the fake agent sees cooked mode and gig's PID; a resize below the minimum, with and without an immediate Enter, starts no agent; a slow model lookup does not block Esc). Remove the tests that pinned the inline driver (79-column lines, row-by-row erase, the finite-height scrollback model). Add width cases for U+2615 and the 64-character role header. <!-- R4 --> <!-- rework: cycle 3: bound the wait for the discovery PID file and report the terminal output on timeout (cmd/gig/menu_test.go:557) -->

### Phase 3: Integration

- [x] T005 Wire bare root, roster, preview and launch through `src/cmd/gig/main.go`, `src/cmd/gig/menu.go`, `src/cmd/gig/roster.go` and `src/cmd/gig/start.go`. Exercise the PTY contracts. <!-- R5 --> <!-- rework: runBare duplicates the roster load/warn/error sequence of roster.go:14-22 (menu.go:16-24) -->

### Phase 4: Documentation and verification

- [x] T006 Update help in `src/cmd/gig/main.go`, the `README.md`, canonical `docs/site/skill.md` and its embedded copy, `docs/wiki/gig-menu-study.html`, `docs/specs/index.md` and `fab/plans/sahil/26-12-03-gig-quality-of-life.md`. Run the full test suite and build. <!-- R6 -->

- [x] T008 Documents for the 4 December decision. In `docs/wiki/gig-menu-study.html`: record under Decision 5 and in the lede that on 4 December 2026 the user chose Bubble Tea on the alternate screen after four reviews of the inline driver failed; move "the alternate screen" out of "Considered and set aside" (the mouse stays set aside); replace the sentence about menu rows left behind below the minimum size, which no longer applies; correct the `wt go` row and Decision 1's third option: on a terminal `wt go` is an arrow-key menu drawn inline by wt's own code over `golang.org/x/term`, and the numbered list with a typed answer is only its fallback when stdin or stdout is not a terminal. In `README.md` and `docs/site/skill.md` (then `just sync-skill`), fix any wording that says the menu is drawn inline or below the prompt. <!-- R6 --> <!-- rework: Bubble Tea review 2: the study says the menu writes no file, but m on a cache miss writes the model cache (gig-menu-study.html:275) -->

- [x] T009 Window size, tests first: lower the minimum width to 60 columns; wrap the key legend onto a second line when it does not fit, in both the table and the model list, and count that line in the minimum height; print `the menu needs a window of at least <W>x<H>; this one is <w>x<h>` on stderr before the hint line when the menu is refused or closed for size on an otherwise eligible terminal. Update the tests that pinned 80 columns. Mention the minimum size in the root help or the README where the menu is described. <!-- R1 --> <!-- rework: final round: the size line pairs the minimum width with the height for the measured width, so 80x17 is told 60x18 and 60x18 is then told 60x19 (program.go:60) -->

- [x] T010 Key normalisation per R4f, tests first: one function in `src/internal/menu/keys.go` that normalises a Bubble Tea key message (lock bits, keypad codes, chord rule) before the table and model-list bindings are consulted, replacing the per-key modifier checks. One table-driven test over the matrix: every acting key (arrows, h/j/k/l, digits, Enter, m, e, x, q, Esc, Backspace, typed text) x {main block, keypad variant where one exists} x {no lock, Caps Lock, Num Lock, both} x {no chord, Ctrl, Alt, Meta}, in the table and in the model list, asserting the action taken; plus Ctrl-C under every lock combination from both views, and U+FFFD delivered as valid UTF-8 through Bubble Tea's own input path. <!-- R4 --> <!-- rework: final round: Caps Lock delivers Code q with Text Q and the table dispatches on Text (keys.go:92); keypad mapping overwrites text the terminal supplied (keys.go:74); a malformed UTF-8 prefix clears the whole buffer and swallows the next character (keys.go:124); the key matrix needs three roles and three tabs to tell directions apart (keys_test.go:85) -->

## Acceptance

### Functional Completeness

- [x] A-001 R1: Only an eligible, error-free bare invocation enters the menu.
- [ ] A-002 R2: Table navigation and model and effort choices obey the specified keys and lifetimes. With Caps Lock reported by the terminal, `m` leaves the table open. The picker also drops a typed nonbreaking space and changes a keypad decimal comma to a period.
- [x] A-003 R3: Frames show the required cues and command previews within the terminal width; wide symbols such as U+2615 are measured as two cells; the model list header keeps the CLI, count and source visible for a 64-character role.
- [ ] A-004 R4: The menu is drawn by Bubble Tea on the alternate screen on stderr; the normal screen is unchanged after the menu closes and the terminal is restored on every exit path (R4a-R4c). A terminal sending `q` with Caps Lock leaves gig running in raw mode on the alternate screen. Sending the same key without Caps Lock restores the terminal, prints the roster and exits 0.
- [x] A-005 R5: The menu uses the shared roster, start, and on-demand model paths.
- [x] A-006 R6: Help, the synchronized skill, the README and design references describe the shipped behavior.

- [x] A-023 R4: Pressing `m` never freezes the menu: a loading line shows while the lookup runs, Esc and Ctrl-C work during it, and a late result is dropped (R4e).
- [x] A-024 R4: The hand-written inline driver and its tests are gone; no cursor-up or erase arithmetic remains in `src/internal/menu` (R4a).

- [ ] A-025 R1: The menu opens in a 60-column window with every key in the legend visible, and a window below the minimum gets the roster preceded by a stderr line naming the needed and the measured size; off-terminal output is unchanged. With five roles, an 80×17 terminal reports a minimum of 60×18. At exactly 60×18 gig falls back again because the wrapped legend requires 19 rows.

- [ ] A-026 R4: Keys are normalised once before mapping: keypad arrows, Enter and digits act as their main-block keys, lock-state bits never change what a key does, a chord is inert unless explicitly bound, Ctrl-C cancels from both views under every lock state, and valid U+FFFD reaches the filter (R4f). Caps Lock disables letter bindings in the table. The filter overwrites terminal-supplied keypad text, drops U+00A0 and loses a valid U+FFFD immediately following a malformed UTF-8 prefix.
- [x] A-027 R4: Building the command for `m` starts no discovery and writes no cache; the lookup runs when Bubble Tea executes the command (R4e).

### Behavioral Correctness

- [x] A-007 R1: Plain bare and explicit roster output, warnings, exit codes and JSON match the existing contract.
- [x] A-008 R5: A here launch uses normal hook resolution and a preset launch bypasses it.

### Scenario Coverage

- [x] A-009 R1: PTY tests distinguish stdout and stderr and exercise each independent pipe fallback.
- [x] A-010 R2: Unit tests cover state transitions and override persistence and reset.
- [x] A-011 R3: Frame tests cover scrolling, source and mark rendering, picker states and command previews.
- [x] A-012 R4: Unit tests cover the Bubble Tea model without a terminal, and PTY tests cover the alternate-screen bracket, stream separation, exit codes on cancel, signal and resize, and the terminal mode the launched agent sees.
- [x] A-013 R5: Binary tests verify argv and PID, and model cache isolation until the picker opens.

### Edge Cases & Error Handling

- [x] A-014 R2: Tab errors and empty model results remain navigable.
- [x] A-015 R4: A resize below the minimum closes the menu to the roster with exit 0 and starts no agent, including when Enter follows immediately (R4d).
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
| 2 | Confident | Exit to the plain roster, with a line on stderr giving the needed and the measured size, if the window has fewer than 60 columns or too few lines for the frame (13 lines plus the role count, plus one when the key legend wraps) | Amended 4 December 2026: the first cut used the mock's 80 columns and fell back silently; the user hit that in a 75-column pane, and the frame was seen to render correctly at 75 and at 60 columns once the gate was lowered | S:70 R:90 A:80 D:70 |
| 3 | Confident | Use the mock's Unicode glyphs, including in no-color frames | The width helper covers these glyphs and the intake shows them in plain frames | S:55 R:90 A:80 D:70 |
| 4 | Confident | Wait up to 50 ms for a lone Escape or an incomplete key sequence | A short delay lets normal fragmented terminal sequences arrive while keeping Esc responsive | S:50 R:95 A:75 D:60 |
| 5 | Confident | Keep Unix I/O in a build-tagged file alongside pure state and rendering | The launch package already uses this boundary | S:55 R:90 A:85 D:70 |
| 6 | Confident | Retain the full typed command across wrapped display lines when it exceeds one line, and use the roster if that frame cannot fit | The intake requires a runnable preview and a window that fits the frame | S:60 R:90 A:70 D:65 |
| 7 | Confident | Pass model lookup warnings into the picker, with the discovery failure first | The intake calls for showing why the answer fell back and the frame has one message line | S:65 R:85 A:80 D:65 |
| 8 | Confident | Use shell dollar quoting for typed arguments containing terminal control bytes | Displaying the raw bytes would let them affect the terminal and ordinary cell escapes would change the argument | S:60 R:90 A:80 D:65 |
| 9 | Certain | The terminal layer is Bubble Tea on the alternate screen; the inline driver and its accepted limitation are dropped. Binary size is not a concern; the experience at the terminal is | Decided by the user on 4 December 2026 after the fourth review failed, choosing between Bubble Tea and an own driver on the alternate screen | S:95 R:70 A:90 D:90 |

| 10 | Confident | Key handling is specified as one normalisation step (lock bits, keypad codes, chord rule) with a full test matrix, not as per-key checks | Three consecutive reviews each found another input variant (modifier chords, then lock bits and keypad codes); two rounds of spot fixes did not close the class, and the second introduced the Ctrl-C regression | S:60 R:90 A:80 D:70 |

10 assumptions (1 certain, 8 confident, 1 tentative, 0 unresolved).

## Deletion Candidates

- `src/internal/menu/state.go:278` — The single-rune filter insertion repeats the append in `State.Type` with a different Unicode rule. Routing decoded text through `State.Type` lets this branch be removed.
