# Plan: Declarative Screen Composer Layouts, Dialog Titles, and Pi Screen Facts

**Change**: 261211-x4gw-screen-layouts-and-pi-facts
**Intake**: `intake.md`

## Requirements

### Resolution: Agent CLI Screen Facts (`screen.layouts`, `screen.dialogs`, and `pi` `screen`)

#### R1: `screen.layouts` and `screen.dialogs` Schema and Validation
`clis.Screen` (`src/internal/clis/definition.go` and `src/internal/clis/raw.go`) SHALL support optional `layouts` (`[]ScreenLayout`, `yaml:"layouts,omitempty" json:"layouts,omitempty"`) and `dialogs` (`[]string`, `yaml:"dialogs,omitempty" json:"dialogs,omitempty"`) fields alongside `composer`, `walls`, `paste_chips`, `image_chips`, and `popups`:

- `ScreenLayout` SHALL carry:
  - `Frame string` (`yaml:"frame" json:"frame"`): required, closed set `"divider" | "box" | "opencode" | "codex" | "side-border" | "glyph"`.
  - `Glyph string` (`yaml:"glyph,omitempty" json:"glyph,omitempty"`): optional single-rune string (`utf8.RuneCountInString(Glyph) == 1`); required when `Frame` is `"codex"`, `"side-border"`, or `"glyph"`.
  - `Indent int` (`yaml:"indent,omitempty" json:"indent,omitempty"`): continuation-row indent in columns, MUST be `>= 0`.
  - `WrapMargin int` (`yaml:"wrap_margin,omitempty" json:"wrap_margin,omitempty"`): right-edge wrap margin in columns, MUST be `>= 0`.
  - `TopMarker string` (`yaml:"top_marker,omitempty" json:"top_marker,omitempty"`) and `BottomMarker string` (`yaml:"bottom_marker,omitempty" json:"bottom_marker,omitempty"`): optional substring markers on the row above the top border or below the bottom border.
  - `StatusTop bool` (`yaml:"status_top,omitempty" json:"status_top,omitempty"`) and `ScrollBorders bool` (`yaml:"scroll_borders,omitempty" json:"scroll_borders,omitempty"`): booleans for embedded status in the top divider and scroll indicators in the top/bottom dividers.
  - `DimBorderKeepsText bool` (`yaml:"dim_border_keeps_text,omitempty" json:"dim_border_keeps_text,omitempty"`): boolean indicating a dim box border also dims typed text.
  - `PlaceholderRGB []int` (`yaml:"placeholder_rgb,omitempty" json:"placeholder_rgb,omitempty"`): optional 3-element slice of `0..255` RGB integers identifying a placeholder foreground color.
- `checkScreen` SHALL validate `screen.dialogs` (each entry non-empty, error naming `screen.dialogs[i]`) and `screen.layouts` (each entry validated with errors naming `screen.layouts[i]`).
- `extends` flattening (`src/internal/clis/flatten.go`) SHALL continue to replace `screen` whole when a child definition sets `screen`.

- **GIVEN** a user definition with an invalid `screen.layouts[0].frame`, a multi-rune `glyph`, a missing `glyph` on `frame: glyph`, a negative `indent` or `wrap_margin`, a `placeholder_rgb` outside 3×`0..255`, or an empty `screen.dialogs[0]`
- **WHEN** `clis.Load` or `gig clis` runs
- **THEN** the invalid user definition is skipped with a warning naming the offending `screen.layouts[i]` or `screen.dialogs[i]` field.

#### R2: Shipped Definitions Carry `screen.layouts`, `screen.dialogs`, and `pi`'s `screen` Block
All 8 shipped definitions under `src/internal/clis/shipped/*.yaml` SHALL carry `screen.layouts` (and `screen.dialogs` where applicable) per the intake table, and `src/internal/clis/shipped/pi.yaml` SHALL carry:

```yaml
screen:
  layouts:
    - { frame: divider, wrap_margin: 1, status_top: true, scroll_borders: true }
  paste_chips: ['\[paste#\d+(?:\+\d+lines?|chars?)\]']
```

`gig clis show <name> --json` and `gig clis --json --full` SHALL include `layouts` and `dialogs` under `screen` when present, while preserving `screen.composer` on all glyph-bearing definitions.

- **GIVEN** the shipped definitions
- **WHEN** `gig clis show pi --json` and `gig clis --json --full` run
- **THEN** `pi`'s `screen` block contains `paste_chips: ['\[paste#\d+(?:\+\d+lines?|chars?)\]']` and `layouts: [{frame: "divider", wrap_margin: 1, status_top: true, scroll_borders: true}]`, and every shipped CLI exposes its declared `screen.layouts` and `screen.dialogs`.

### Design Decisions

#### Declarative `screen.layouts` and `screen.dialogs` alongside `screen.composer`
**Decision**: Add `layouts` and `dialogs` to `clis.Screen` while keeping `composer` intact.
**Why**: Constitution Principle V (*Agent CLIs Are Data*) requires per-CLI screen characteristics to live in YAML data rather than caller code; keeping `composer` preserves backward compatibility for existing consumers.
**Rejected**: Replacing `screen.composer` outright (breaks older callers reading `screen.composer`) or adding a `gig screen` subprocess command (adds per-frame subprocess overhead to callers' tight probe loops).
*Introduced by*: 261211-x4gw-screen-layouts-and-pi-facts

## Tasks

### Phase 1: Failing Tests First (Constitution IX)

- [x] T001 Write failing unit and binary tests in `src/internal/clis/load_test.go`, `src/cmd/gig/skills_test.go`, and `src/cmd/gig/pi_test.go` covering `screen.layouts` and `screen.dialogs` validation, `extends` replacement, and `pi`'s shipped `screen` facts (`paste_chips` and `layouts`), confirm they fail, and commit `test: screen layouts, dialogs and pi screen facts` <!-- R1 -->

### Phase 2: Implementation

- [x] T002 Add `ScreenLayout`, `Screen.Layouts`, and `Screen.Dialogs` to `src/internal/clis/definition.go` and validation in `src/internal/clis/raw.go` (`checkScreen` / `checkScreenLayout`) <!-- R1 -->
- [x] T003 Populate `screen.layouts` and `screen.dialogs` across `src/internal/clis/shipped/{agy,claude,codex,copilot,gemini,kimi,opencode,pi}.yaml` (including `pi.yaml`'s `paste_chips`) and verify `just test` passes <!-- R2 -->

## Acceptance

### Functional Completeness

- [x] A-001 R1: `clis.Screen` supports `layouts` (`[]ScreenLayout`) and `dialogs` (`[]string`) with validation in `checkScreen` naming `screen.layouts[i]` and `screen.dialogs[i]` on error
- [x] A-002 R2: All 8 shipped definitions under `src/internal/clis/shipped/*.yaml` carry `screen.layouts` (and `screen.dialogs` where applicable), and `pi.yaml` carries `paste_chips: ['\[paste#\d+(?:\+\d+lines?|chars?)\]']` and its `divider` layout

### Behavioral Correctness

- [x] A-003 R1: Invalid user `screen.layouts` or `screen.dialogs` entries fail open with a warning naming the offending field and index, while valid `extends` children replace `screen` whole
- [x] A-004 R2: `gig clis show pi --json` and `gig clis --json --full` emit `pi`'s `screen` block (`layouts` and `paste_chips`) and preserve `screen.composer` on glyph-bearing CLIs

### Scenario Coverage

- [x] A-005 R1: Unit tests in `src/internal/clis/load_test.go` and binary tests in `src/cmd/gig/skills_test.go` cover every invalid `screen.layouts` and `screen.dialogs` case
- [x] A-006 R2: Binary tests in `src/cmd/gig/pi_test.go` verify `pi`'s `screen` facts in `gig clis show pi --json` and `gig clis --json --full`

### Edge Cases & Error Handling

- [x] A-007 R1: `glyph` is rejected when multi-rune or when missing on `"codex"`, `"side-border"`, or `"glyph"` frames, and accepted when empty on `"divider"` and `"opencode"` frames

### Code Quality

- [x] A-008 Pattern consistency: Follows existing `src/internal/clis` validation and YAML/JSON struct-tag conventions
- [x] A-009 No unnecessary duplication: Reuses `checkNonEmpty` and existing validation helpers in `src/internal/clis/raw.go`
- [x] A-010 Tests-first discipline (Constitution IX): The failing test commit precedes the implementation commit in git history, and `just test` passes

## Notes

- Check items as you review: `- [x]`
- All acceptance items must pass before `/fab-continue` (hydrate)
- If an item is not applicable, mark checked and prefix with **N/A**: `- [x] A-NNN **N/A**: {reason}`

## Deletion Candidates

- `None` — this change adds new functionality without making existing code redundant

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Add `screen` (`paste_chips` + divider `layouts` entry) to `pi.yaml` | Verified against `pi 1.9.0` (`@earendil-works/pi-tui` `Editor.render` and `Editor.handlePaste`) | S:95 R:90 A:95 D:95 |
| 2 | Confident | Represent composer geometry declaratively via `screen.layouts` and dialog titles via `screen.dialogs`, while preserving `screen.composer` | Matches `gig` Constitution Principle V (*Agent CLIs Are Data*) and keeps backward compatibility for existing `screen.composer` readers | S:85 R:85 A:90 D:80 |
| 3 | Certain | Keep `extends` whole-replacement semantics for `screen` | Matches existing `screen`, `skills`, and `discover` inheritance rule in `src/internal/clis/flatten.go` | S:90 R:90 A:95 D:95 |

3 assumptions (2 certain, 1 confident, 0 tentative).
