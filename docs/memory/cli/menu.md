---
type: memory
description: "The bare gig role menu on a terminal. Covers window eligibility, alternate-screen input and output, preset tabs, role navigation, launch previews, the on-demand model picker, one-launch overrides, and terminal restoration on exit."
---
# Interactive Role Menu

**Domain**: cli

## Overview

On an eligible terminal, bare `gig` opens a menu for inspecting the current roster and starting a role with optional preset, model and effort overrides. The bare invocation's roster, hint and size diagnostic are documented in [CLI commands](/cli/commands.md#requirement-bare-gig).

## Requirements

### Requirement: Terminal lifecycle

The menu SHALL open only for an invocation with no arguments, after the current roster resolves. `golang.org/x/term` checks stdin, stdout and stderr, and measures the window on stderr. `TERM` must be nonempty and differ from `dumb`. A failed stream or `TERM` check or an unreadable size uses the plain roster without a size diagnostic.

The table requires at least 60 columns and 13 rows plus one row per role. A window below 74 columns needs an additional row for the wrapped key legend. With the five shipped roles, the minimum is `60x19` for the wrapped legend or `74x18` for one line. If the measured width is at least 74 columns, the size diagnostic gives the minimum height at 74 columns. Otherwise it gives the minimum at 60 columns. A frame that grows taller than the window, such as when the `typed` command needs extra lines, reports its required height at the current width.

Bubble Tea v2 (`charm.land/bubbletea/v2`) reads stdin and draws on stderr's alternate screen. It owns raw mode, repainting and restoration. Stdout stays empty while the menu is open. The menu redraws at the measured width on resize and checks the current size again before handling a key. An undersized window closes the menu to the roster and hint with the size diagnostic and exit 0.

The terminal returns to its original screen and mode before gig prints the roster or launches an agent. In the table, `q` and Esc close to the roster and hint with exit 0. Ctrl-C anywhere and an external `SIGINT` close the same way with exit 130. `SIGHUP`, `SIGQUIT`, `SIGTERM` and `SIGTSTP` restore the terminal and exit with `128 + N`, where `N` is the signal number. Those four signals omit the roster and hint. Bubble Tea also restores the terminal if menu code panics.

#### Scenario: Enter during a resize

- **GIVEN** the menu is open and the window shrinks below its minimum height
- **WHEN** Enter arrives before the resize notification
- **THEN** gig measures the window, restores the terminal and prints the roster, size diagnostic and hint with exit 0. No agent starts.

### Requirement: Tabs and role table

The menu SHALL open on the first role in `here`, the current roster with normal preset selection. Usable presets follow in name order and resolve with `--preset` on first visit. The menu retains the result of that lookup for the session. A failed tab displays its error and has no launchable rows. See [when hooks run](/resolution/context-hooks.md#requirement-when-hooks-run).

The header names the working directory by basename. The tab strip scrolls with `<` and `>` marking hidden tabs. Brackets identify the active tab. `•` marks the preset when every `here` row names the same preset. A named preset `here` appears as `here (-p)` to distinguish it from the current roster.

The table shows `ROLE`, `CLI`, `MODEL` and `EFFORT` in roster order. `>` marks the selected row and `-` represents an empty model or effort. Green marks preset values that differ from `here`. An overridden model or effort uses yellow and a trailing `*`. Setting `NO_COLOR`, including to an empty value, suppresses the menu's color styling and retains the brackets, cursor and asterisks. The table shares [roster cell escaping and display width](/cli/commands.md#human-roster-table).

| Table key | Action |
|---|---|
| Up or `k`, Down or `j` | Move the role cursor with wraparound. |
| Left or `h`, Right or `l` | Move among tabs with wraparound, keeping the role cursor. |
| `1`–`9` | Jump to the corresponding role row if it exists. |
| `m` | Open the selected CLI's model picker. |
| `e` | Cycle the distinct nonempty `can.effort` values in definition order. An empty list displays `<cli> takes no effort level: its definition lists none`. |
| `x` | Clear the selected row's model and effort overrides. |
| Enter | Start the selected role. |
| `q`, Esc | Close to the plain roster. |

### Requirement: Launch choices and previews

Model and effort overrides SHALL live in memory for one menu session and be keyed by tab and role. Choosing the resolved value clears that override. The menu writes no presets, launch preferences or record of the selected role. The model lookup can update the model cache.

The detail strip shows `preset` with the shared source label on `here` or `--preset, this launch only` on a preset tab. It keeps the source visible when a long preset name needs clipping. `typed` gives the shell-quoted `gig <role>` command with `-p` on a preset tab and `-m` or `-e` for overrides. A command-named role uses `gig start <role>`. Long commands use shell line continuations that preserve the arguments. `runs` shows the resolver's shell-quoted start argument list, including flags, across at most two lines, with `…` when truncated. The preview resolves overrides against the preset already displayed for the row.

Enter restores the terminal before invoking the same lookup and exec path as `gig start`. It passes the role and the applicable one-launch flags. On `here` the start lookup runs normal preset selection, which can ask context hooks again. A preset tab passes the explicit preset and skips hooks. The launch inherits gig's PID and restored terminal. Launch warnings and errors follow the [start command contract](/cli/commands.md#requirement-gig-start-role----args-and-gig-run-role-prompt----args).

### Requirement: Model picker and key input

Pressing `m` SHALL show a loading spinner and schedule a Bubble Tea command for the selected CLI's [model lookup](/resolution/model-discovery.md#requirement-the-menu-reads-models-on-demand). The lookup begins when Bubble Tea runs the command. Esc returns to the table immediately and discards any later result for that request. Ctrl-C closes the menu during loading or selection.

The picker header shows the role, CLI, total model count and source. Role and CLI names are bounded separately so the count and source stay visible. Source labels are `the 24-hour cache`, `discovery`, `the stale cache` and `the CLI definition`. A discovery error appears on the message line, or the first lookup warning if there is no discovery error. The list shows at most nine model IDs and labels at a time, with `current`, `the CLI's default` and a count of matching rows below the visible rows when applicable. The picker opens on the current model when present. An empty or unmatched list displays `nothing matches`.

Up and Down move the picker cursor within the list bounds. Typing filters by case-insensitive substring of ID or label and resets the cursor to the first match. Backspace removes the last Unicode code point. Enter chooses the highlighted model when there is a match. Esc returns to the table without a choice. Letters and digits type into the filter while the picker is open.

The menu normalises keys before applying either view's bindings. It clears Caps Lock, Num Lock and Scroll Lock bits and maps keypad arrows, Enter and printable keys to their main-block equivalents while preserving text supplied by the terminal. Ctrl, Alt, Meta, Super and Hyper chords are inert except for Ctrl-C and Ctrl-H (Backspace). Shifted letters have no table binding. The filter accepts valid UTF-8 without control characters, including a valid U+FFFD and nonbreaking spaces, and drops malformed input.

## Design Decisions

### Bubble Tea owns the terminal

**Decision**: `src/internal/menu` keeps state transitions and frame rendering free of I/O. The Bubble Tea program translates input into actions, obtains data through the command layer's services and draws on the alternate screen.
**Why**: State and frame behavior can be tested without a terminal. One terminal layer manages mode, signals, resizing and restoration, and the alternate screen preserves the shell display.
**Rejected**: A numbered prompt cannot expose the role and preset axes. A full preset-by-role grid leaves too little space for models and efforts.
*Introduced by*: 261203-4z12-bare-gig-interactive-role-menu

### The current roster is the starting tab

**Decision**: `here` shows each role's resolved preset and starts the role through normal preset selection. Named preset tabs use a one-launch `-p` flag.
**Why**: Context can select different presets for different roles. Opening on `here` keeps contextual selection available for launch.
**Rejected**: Picking a named preset at open would bypass context hooks at launch. Remembering the last role would require persistent state.
*Introduced by*: 261203-4z12-bare-gig-interactive-role-menu

### Overrides are launch arguments

**Decision**: The menu keeps per-tab, per-role overrides in memory and feeds them into the usual start command path.
**Why**: The user can see and repeat the same launch command. Presets remain the way to save choices.
**Rejected**: Saving picker choices into a preset would make trying a model or effort affect later launches. A show-only picker would require retyping the model ID as a flag.
*Introduced by*: 261203-4z12-bare-gig-interactive-role-menu
