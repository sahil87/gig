# Plan: Bounded `gig models`

**Change**: 261203-gm5i-bounded-gig-models
**Intake**: `intake.md`

## Requirements

### CLI: `gig models` human output

#### R1: The bare human form is one summary row per CLI
`gig models` with no positional argument and without `--json` SHALL print, on stdout, aligned
columns under the header row `CLI`, `MODELS`, `DEFAULT`, `SOURCE` (three spaces between columns, the
shared `columns` renderer), with exactly one row per requested CLI in `gig clis` order. `MODELS`
SHALL be the number of entries in that CLI's `models` array in the `--json` answer. `DEFAULT` SHALL
be the `id` of the entry whose `default` is true, or `-` when no entry has it. `SOURCE` SHALL be the
answer's `from` value (`discovered`, `cache`, `stale-cache` or `definition`). `--refresh` SHALL NOT
change which form prints.

- **GIVEN** the shipped definitions, a fake `codex` listing one model, and a user CLI `x` whose
  discovery returns `m1` (default) and `m2`
- **WHEN** `gig models` runs for the first time
- **THEN** stdout is the header and five rows, `agy`, `claude`, `codex`, `kimi`, `x`, in that order
- **AND** the `x` row reads `3`, `m1`, `discovered` and the `agy` row reads `2`, `-`, `definition`
- **AND** a second call shows `cache` for `x`

#### R2: The hint
After the summary the command SHALL print exactly `gig models <cli> lists a CLI's models` (with the
literal `<cli>`) as one line on stderr. It SHALL print only when the summary prints (human form, no
argument, exit 0), after any `warning:` lines, and SHALL NOT depend on whether a stream is a
terminal. It MUST NOT print with `--json`, with a `<cli>` argument or on any failure.

- **GIVEN** every CLI answering with no warnings
- **WHEN** `gig models` runs
- **THEN** stderr is exactly the hint line
- **AND** `gig models --json`, `gig models codex` and `gig models codex --json` print no hint

#### R3: Every requested CLI has a row
A CLI that lists zero models SHALL have a row showing `0` and `-`. A CLI whose discovery failed
SHALL have a row counting what is shown for it, with `SOURCE` `definition` or `stale-cache`; its
warning SHALL reach stderr as today, before the hint.

- **GIVEN** user CLI `a` whose discovery exits 1 and no cache entry, beside CLIs that answer
- **WHEN** `gig models` runs
- **THEN** exit 0, the `a` row reads `1`, `-`, `definition`
- **AND** stderr carries `warning: a: model discovery failed…` and then the hint as its last line
- **AND** the `kimi` row (no `~/.kimi-code/config.toml`) reads `0`, `-`

#### R4: `gig models <cli>` is unchanged
The human form with a CLI argument SHALL print the per-model table under `CLI`, `MODEL`, `LABEL`,
`EFFORTS`, `SOURCE`, `DEFAULT` exactly as before, with nothing added on stderr.

- **GIVEN** the fake `codex`
- **WHEN** `gig models codex` runs
- **THEN** stdout equals the four-row table recorded in the intake, byte for byte, and stderr is empty

#### R5: Every `--json` form is unchanged
`gig models --json` and `gig models <cli> --json` SHALL print the schema-1 envelope they printed
before, byte for byte for the same inputs. No field is added, renamed, removed or retyped.

- **GIVEN** a cache entry for user CLI `x` written by the test with a known `fetched_at`
- **WHEN** `gig models x --json` and `gig models --json` run
- **THEN** stdout equals a literal expected document in which the only varying text is that
  `fetched_at`
- **AND** stderr has no hint

#### R6: Exit codes and warnings are unchanged
Exit 0 when at least one requested CLI answered; exit 1 when none did, for an unknown CLI or no
`$HOME`; exit 2 for a usage error. When none answered, stdout SHALL be empty, the error SHALL name
each CLI, and no summary or hint SHALL print.

- **GIVEN** the four shipped definitions replaced by user definitions whose discovery fails, and no
  cache
- **WHEN** `gig models` runs
- **THEN** exit 1, stdout is empty, stderr names `agy`, `claude`, `codex` and `kimi` in the
  `no CLI answered:` error, and the hint is absent
- **AND** with `--json` stdout is the operational error envelope

#### R7: Help text
`gig models --help` SHALL say that the bare form prints one summary row per CLI, that naming a CLI
lists its models and efforts, and that `--json` carries every model. `Short` stays. `Example` SHALL
include `gig models codex`. The summary stays first and examples stay after the flags.

- **GIVEN** the built binary
- **WHEN** `gig models --help` runs
- **THEN** the text contains `one summary row per CLI` and the example `gig models codex`

### Docs

#### R8: Docs with the code
`docs/site/skill.md` and `README.md` SHALL say that a bare `gig models` prints a per-CLI summary
and that `gig models <cli>` or `--json` lists the models. The skill page MUST stay within 150 lines
and `src/cmd/gig/skill.md` MUST be byte-identical to it (`just sync-skill`).

- **GIVEN** the edited pages
- **WHEN** the docs tests in `src/cmd/gig/main_test.go` run
- **THEN** the budget and drift-guard tests pass and a test finds the summary wording in both pages

### Process

#### R9: Tests first
The failing tests SHALL be committed before the code, in their own commit whose message starts
with `test:` (plan Rule 4, Constitution IX). Tests SHALL run the built binary against a temporary
`$HOME`, state directory and `PATH`.

- **GIVEN** the branch history
- **WHEN** it is read in order
- **THEN** the `test:` commit precedes every commit that touches `src/cmd/gig/models.go` or
  `src/internal/render/render.go`

### Non-Goals

- Capping or paging `gig models <cli>` — the plan keeps the named form as it is.
- Any change in `src/internal/models` (discovery, merge, cache) or to a JSON shape.
- A flag to bring back the all-models human table — `gig models <cli>` and `--json` cover it.

### Design Decisions

#### A summary for the bare form, the catalogue by name
**Decision**: Without `--json`, `gig models` prints one row per CLI (`CLI`, `MODELS`, `DEFAULT`,
`SOURCE`) and `gig models <cli>` prints that CLI's per-model table.
**Why**: The bare table grew with whatever was configured on the machine (over 50 rows on the
authoring machine) and hid a CLI with no models. One row per CLI is bounded by the number of
definitions and answers what a person asks first: which CLIs have models and where the answer came
from.
**Rejected**: Capping the per-model table with a truncation notice (still padded to the longest id
and still mostly one CLI); a flag for the full human table (the named form and `--json` already
give it).
*Introduced by*: 261203-gm5i-bounded-gig-models

#### The hint belongs to the summary
**Decision**: The stderr hint `gig models <cli> lists a CLI's models` prints only after the summary,
as the last stderr line, and never with `--json`, a CLI argument or a failure.
**Why**: It tells the reader of the summary how to drill down. Every other form already is the
drill-down or is read by a tool, and those forms must print what they printed before.
**Rejected**: Printing it on every human form (changes `gig models <cli>` stderr, which the plan
keeps unchanged); gating it on a terminal (the plan forbids output that changes with the terminal).
*Introduced by*: 261203-gm5i-bounded-gig-models

## Tasks

### Phase 1: Tests first

- [x] T001 Write the failing and pinning tests, then commit them alone as `test: …`: in `src/cmd/gig/models_test.go` the summary literal, the hint, `cache` on a second call, the failed-discovery and zero-model rows, `--refresh`, the unchanged `gig models codex` table, the byte-for-byte JSON pins, bare-form none-answered, and the help assertion; in `src/internal/render/render_test.go` the `ModelSummary` unit test; in `src/cmd/gig/main_test.go` the docs wording assertion <!-- R1 R2 R3 R4 R5 R6 R7 R8 R9 --> <!-- rework: add a test for a default model id holding a line break -->

### Phase 2: Core Implementation

- [x] T002 Add `ModelSummaryLine` and `ModelSummary` beside `Models` in `src/internal/render/render.go` (header `CLI`, `MODELS`, `DEFAULT`, `SOURCE`; `orDash` for an empty default) <!-- R1 R3 --> <!-- rework: escape the default model id so one CLI stays one row -->
- [x] T003 In `src/cmd/gig/models.go`: print the summary when no CLI is named and the per-model table otherwise; add `modelSummaryLines` beside `modelLines`; add the `modelsHint` constant and print it on stderr after the summary; update `Long` and `Example` <!-- R1 R2 R3 R4 R5 R6 R7 -->

### Phase 3: Docs and verification

- [x] T004 Update the `gig models` line in `docs/site/skill.md` (line-neutral, 150-line budget), run `just sync-skill`, and update the "Model discovery" bullet in `README.md` <!-- R8 -->
- [x] T005 Run `gofmt`, `go vet` and the whole test suite (`just test`); fix failures; commit the code as `feat: …` and the docs as `docs: …`, after the `test:` commit <!-- R9 -->

## Acceptance

### Functional Completeness

- [x] A-001 R1: A bare `gig models` prints the `CLI`, `MODELS`, `DEFAULT`, `SOURCE` header and one aligned row per CLI in `gig clis` order, with the count, default id and `from` value of each.
- [x] A-002 R2: The hint `gig models <cli> lists a CLI's models` is the last stderr line after the summary and is a named constant, not an inline string.
- [x] A-003 R3: A zero-model CLI and a failed-discovery CLI each have a row; the failed CLI's warning precedes the hint.
- [x] A-004 R7: `gig models --help` describes both forms and lists `gig models codex` among the examples, after the flags.
- [x] A-005 R8: `docs/site/skill.md` and `README.md` describe the summary and the drill-down; the skill page is at most 150 lines and `src/cmd/gig/skill.md` is identical to it.

### Behavioral Correctness

- [x] A-006 R4: `gig models <cli>` prints the per-model table byte for byte as before and nothing on stderr.
- [x] A-007 R5: `gig models --json` and `gig models <cli> --json` stdout equal a literal expected document; no field changed and no hint prints.
- [x] A-008 R6: Exit codes are 0, 1 and 2 as before; the existing exit-code tests are unmodified and pass.

### Scenario Coverage

- [x] A-009 R1: A binary test compares the whole summary stdout against a literal and asserts `cache` on a second call and `--refresh` re-running discovery.
- [x] A-010 R2: Binary tests assert stderr is exactly the hint for the summary and holds no hint for `--json` and for a named CLI.
- [x] A-011 R1: A unit test covers `render.ModelSummary` (header, alignment, `-` for an empty default).

### Edge Cases & Error Handling

- [x] A-012 R6: With every definition failing discovery, a bare `gig models` exits 1 with empty stdout, each CLI named and no hint; `--json` prints the error envelope.
- [x] A-013 R3: A CLI whose discovery fails beside answering CLIs keeps exit 0.

### Code Quality

- [x] A-014 Pattern consistency: The renderer follows `render.Models` / `render.CLIList` (a line struct, the `columns` helper); the command stays a thin `cobra` constructor that calls into `internal/`.
- [x] A-015 No unnecessary duplication: `columns`, `orDash`, `emptyValue` and the existing test helpers are reused; no second table layout or lookup is written.
- [x] A-016 Readability over cleverness: the form switch is a plain branch on whether a CLI was named.
- [x] A-017 No god functions: `modelsCmd`'s `RunE` does not grow past the codebase's typical size; building the summary lines is its own function.
- [x] A-018 No magic strings: the hint and the column headers are named constants or live in one renderer.
- [x] A-019 R9: The `test:` commit precedes the code commits in the branch history.

## Notes

- Check items as you review: `- [x]`
- All acceptance items must pass before `/fab-continue` (hydrate)
- If an item is not applicable, mark checked and prefix with **N/A**: `- [x] A-NNN **N/A**: {reason}`

## Deletion Candidates

- `src/cmd/gig/models.go:115` — The named form passes exactly one answer to `modelLines`. Accepting that answer directly would remove the outer loop and retain the per-model rows.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | The renderer is `render.ModelSummary(lines []ModelSummaryLine)` with fields `CLI`, `Models int`, `Default`, `Source` | Mirrors `render.Models` / `ModelLine`; the intake names it as the example | S:70 R:95 A:90 D:85 |
| 2 | Confident | The form is chosen by whether a CLI was named (`len(args) == 0`), not by how many answers came back | A user machine with one definition is impossible (four ship), and the plan defines the forms by the argument | S:65 R:90 A:85 D:75 |
| 3 | Confident | The JSON pins compare stdout against a literal built from the cache entry the test wrote; the bare `--json` pin seeds entries for every discovering CLI so no `fetched_at` comes from the clock | The only way to get byte-stable output from a time-stamped answer without changing the code | S:55 R:90 A:80 D:65 |
| 4 | Confident | The unit test for a renderer that does not exist yet makes the `render` test package fail to compile in the `test:` commit | A compile failure is a failing test; the previous step's `test:` commit did the same for its new renderer | S:55 R:90 A:80 D:70 |
| 5 | Confident | A docs test asserts the wording `summary` near `gig models` in the skill page and the README | Rule 9 puts the docs in the same change; the existing docs tests in `main_test.go` follow this pattern | S:50 R:95 A:80 D:65 |

5 assumptions (1 certain, 4 confident, 0 tentative).
