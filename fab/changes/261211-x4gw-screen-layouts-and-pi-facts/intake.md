# Intake: Declarative Screen Composer Layouts, Dialog Titles, and Pi Screen Facts

**Change**: 261211-x4gw-screen-layouts-and-pi-facts
**Created**: 2026-12-11

## Origin

> User requested after fixing `pi`'s composer recognition and paste-chip support in `hexokit` (PR #1341):
> "once the PR for that is ready, also scope out gig's screen schme update - and the corresponding changes in hexokit as two intakes."
>
> Conversational context: When `pi` was added to `gig` (`261211-d39m-ship-pi-agent-cli`), `pi.yaml` omitted a `screen:` block (`paste_chips`), and `gig`'s `screen` schema could only express single-rune prompt glyphs (`screen.composer: ["❯"]`), leaving per-CLI composer layout geometry, wrap margins, border styles, placeholder colors, and dialog titles hardcoded inside `hexokit`'s `internal/promptscan/composer.go`.

## Why

1. **`pi.yaml` is missing its `screen` block (`paste_chips` and composer layout)**:
   In `@earendil-works/pi-tui` (`pi 1.9.0`), `Editor.handlePaste` collapses any paste with `> 10` lines into `[paste #1 +13 lines]` and any paste with `> 1000` characters into `[paste #1 1433 chars]`. When whitespace-stripped for `hexokit`'s echo probe, both match `\[paste#\d+(?:\+\d+lines?|chars?)\]`. `src/internal/clis/shipped/pi.yaml` currently has no `screen:` block at all.

2. **`gig`'s `screen` schema only carries single-rune `composer` glyphs, forcing callers to hardcode per-CLI composer layouts**:
   Constitution Principle V (*Agent CLIs Are Data*) and `hexokit` Constitution Principle III state that every per-CLI fact lives in `gig`'s shipped YAML definitions so a CLI defined in `gig` works without caller-side per-CLI tables. Today, however, `screen.composer` only holds single-rune prompt glyphs (`["❯"]`, `["›"]`, `[">"]`), while the actual TUI composer geometry across the 8 shipped CLIs varies along parameters that `gig` does not publish:
   - **Frame kind**: horizontal `───` divider pair (`claude`, `copilot`, `codex`, `gemini`, `agy`, `pi`), rounded `╭─`/`╰─` box (`kimi`), `┃` left border + `╹▀` bottom rule (`opencode`), `│ > ... │` single-row side border (`gemini`), and unframed SGR-filled or indented continuation (`codex`).
   - **Prompt glyph vs. glyph-less**: `claude`/`copilot` (`❯`), `codex` (`›`), `gemini`/`agy`/`kimi` (`>`), vs. glyph-less `pi` and `opencode`.
   - **Continuation indent & wrap margin**: `pi` (`indent: 0`, `wrap_margin: 1`), `claude`/`gemini`/`agy` (`indent: 2`, `wrap_margin: 2`), bordered `codex` (`indent: 2`, `wrap_margin: 3`), `kimi` (`indent: 3`, `wrap_margin: 5`, `dim_border_keeps_text: true`), `opencode` (`indent: 2`, `wrap_margin: 5`, `placeholder_rgb: [128, 128, 128]`), `copilot` (`indent: 2`, `wrap_margin: 6` when `top_marker: "Run on: "` or `bottom_marker: " · @ files/ses"`).
   - **Dynamic divider borders**: `pi` embeds working status in its top border (`── <status> ───...`, `status_top: true`) and scroll counts in its top/bottom borders (`─── ↑/↓ N more ───`, `scroll_borders: true`).
   - **Blocking dialog titles**: `"Copilot needs information."`, `"Confirm folder trust"`, `"Welcome back! You are currently not signed in."`, `"Trust this project?"`.

   Publishing these facts declaratively in `gig`'s `screen` block lets `hexokit`'s `promptscan` become a pure table-driven engine over `gig clis --json --full` with zero per-CLI branches.

## What Changes

### 1. Extend `screen` Schema with `layouts` and `dialogs` (`src/internal/clis/`)

In `src/internal/clis/definition.go` and `src/internal/clis/raw.go`, extend `Screen`:

```go
type Screen struct {
	Composer   []string       `yaml:"composer,omitempty" json:"composer,omitempty"`
	Layouts    []ScreenLayout `yaml:"layouts,omitempty" json:"layouts,omitempty"`
	Dialogs    []string       `yaml:"dialogs,omitempty" json:"dialogs,omitempty"`
	Walls      []Wall         `yaml:"walls,omitempty" json:"walls,omitempty"`
	PasteChips []string       `yaml:"paste_chips,omitempty" json:"paste_chips,omitempty"`
	ImageChips []string       `yaml:"image_chips,omitempty" json:"image_chips,omitempty"`
	Popups     []string       `yaml:"popups,omitempty" json:"popups,omitempty"`
}

type ScreenLayout struct {
	Frame              string `yaml:"frame" json:"frame"`
	Glyph              string `yaml:"glyph,omitempty" json:"glyph,omitempty"`
	Indent             int    `yaml:"indent,omitempty" json:"indent,omitempty"`
	WrapMargin         int    `yaml:"wrap_margin,omitempty" json:"wrap_margin,omitempty"`
	TopMarker          string `yaml:"top_marker,omitempty" json:"top_marker,omitempty"`
	BottomMarker       string `yaml:"bottom_marker,omitempty" json:"bottom_marker,omitempty"`
	StatusTop          bool   `yaml:"status_top,omitempty" json:"status_top,omitempty"`
	ScrollBorders      bool   `yaml:"scroll_borders,omitempty" json:"scroll_borders,omitempty"`
	DimBorderKeepsText bool   `yaml:"dim_border_keeps_text,omitempty" json:"dim_border_keeps_text,omitempty"`
	PlaceholderRGB     []int  `yaml:"placeholder_rgb,omitempty" json:"placeholder_rgb,omitempty"`
}
```

#### Validation rules (`checkScreen` in `src/internal/clis/raw.go`)

- `screen.dialogs[]`: each entry must be a non-empty string (`checkNonEmpty("screen.dialogs", s.Dialogs)`).
- `screen.layouts[]`:
  - `frame` must be one of the closed set: `"divider"`, `"box"`, `"opencode"`, `"codex"`, `"side-border"`, `"glyph"`.
  - `glyph`: optional; when non-empty, must be a single rune (`utf8.RuneCountInString(l.Glyph) == 1`). For `"codex"`, `"side-border"`, and `"glyph"`, `glyph` is required.
  - `indent` and `wrap_margin`: must be `>= 0`.
  - `placeholder_rgb`: when non-empty, must have length `3` with each channel in `0..255`.
- **Backward compatibility for `screen.composer`**: `screen.composer` stays supported and emitted in `gig clis show --json` and `gig clis --json --full` so existing callers continue to work unchanged.
- **`extends` flattening (`src/internal/clis/flatten.go`)**: unchanged (`r.Screen != nil` replaces `d.Screen` whole).

### 2. Populate `screen` Across All 8 Shipped Definitions (`src/internal/clis/shipped/*.yaml`)

Add `pi`'s `screen` block and populate `layouts` and `dialogs` across the shipped YAML files:

| CLI | `composer` | `layouts` | `dialogs` | `paste_chips` |
|-----|-----------|-----------|-----------|---------------|
| `pi` | *(none)* | `[{frame: divider, indent: 0, wrap_margin: 1, status_top: true, scroll_borders: true}]` | — | `['\[paste#\d+(?:\+\d+lines?\|chars?)\]']` |
| `claude` | `["❯"]` | `[{frame: divider, glyph: "❯", indent: 2, wrap_margin: 2}, {frame: glyph, glyph: "❯"}]` | `["Trust this project?"]` | `['\[Pastedtext#\d+(?:\+\d+lines?\|\d+chars?)?\]']` |
| `copilot` | `["❯"]` | `[{frame: divider, glyph: "❯", indent: 2, wrap_margin: 6, top_marker: "Run on: ", bottom_marker: " · @ files/ses"}, {frame: glyph, glyph: "❯"}]` | `["Copilot needs information.", "Confirm folder trust"]` | — |
| `codex` | `["›"]` | `[{frame: divider, glyph: "›", indent: 2, wrap_margin: 3}, {frame: codex, glyph: "›", indent: 2, wrap_margin: 2}]` | `["Confirm folder trust"]` | `['\[PastedContent\d+chars?\](?:#\d+)?']` |
| `gemini` | `[">"]` | `[{frame: divider, glyph: ">", indent: 2, wrap_margin: 2}, {frame: side-border, glyph: ">"}]` | `["Welcome back! You are currently not signed in.", "Trust this project?"]` | `['\[PastedText:\d+(?:chars?\|lines?)(?:#\d+)?\]']` |
| `agy` | `[">"]` | `[{frame: divider, glyph: ">", indent: 2, wrap_margin: 2}, {frame: side-border, glyph: ">"}]` | `["Trust this project?"]` | `['\[Pastedtext#\d+(?:\+\d+lines?\|\d+chars?)?\]']` |
| `kimi` | `[">"]` | `[{frame: box, glyph: ">", indent: 3, wrap_margin: 5, dim_border_keeps_text: true}]` | — | `['\[paste#\d+chars?\]']` |
| `opencode` | *(none)* | `[{frame: opencode, indent: 2, wrap_margin: 5, placeholder_rgb: [128, 128, 128]}]` | — | `['\[Pasted~\d+lines?\]']` |

### 3. Tests and Demo Evidence

- Unit tests in `src/internal/clis/load_test.go` covering `screen.layouts` and `screen.dialogs` validation (invalid `frame`, multi-rune `glyph`, missing required `glyph` on `glyph`/`codex`/`side-border`, negative `indent`/`wrap_margin`, malformed `placeholder_rgb`, empty `dialogs` entry) and `extends` replacement.
- Binary tests in `src/cmd/gig/clis_test.go` verifying `gig clis show pi --json` and `gig clis --json --full` expose `pi`'s `screen` block and the new `layouts`/`dialogs` fields.

## Affected Memory

- `resolution/agent-cli-definitions`: (modify) Document `screen.layouts`, `screen.dialogs`, their validation rules, and `pi`'s `screen` entry in the shipped definitions table.

## Impact

- `src/internal/clis/definition.go`
- `src/internal/clis/raw.go`
- `src/internal/clis/load_test.go`
- `src/internal/clis/shipped/{agy,claude,codex,copilot,gemini,kimi,opencode,pi}.yaml`
- `src/cmd/gig/clis_test.go`
- `docs/memory/resolution/agent-cli-definitions.md`

## Open Questions

None.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Add `screen` (`paste_chips` + divider `layouts` entry) to `pi.yaml` | Verified against `pi 1.9.0` (`@earendil-works/pi-tui` `Editor.render` and `Editor.handlePaste`) | S:95 R:90 A:95 D:95 |
| 2 | Confident | Represent composer geometry declaratively via `screen.layouts` and dialog titles via `screen.dialogs`, while preserving `screen.composer` | Matches `gig` Constitution Principle V (*Agent CLIs Are Data*) and keeps backward compatibility for existing `screen.composer` readers | S:85 R:85 A:90 D:80 |
| 3 | Certain | Keep `extends` whole-replacement semantics for `screen` | Matches existing `screen`, `skills`, and `discover` inheritance rule in `src/internal/clis/flatten.go` | S:90 R:90 A:95 D:95 |

3 assumptions (2 certain, 1 confident, 0 tentative, 0 unresolved).
