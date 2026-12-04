# Intake: The preset write contract

**Change**: 261204-c2a6-preset-write-contract
**Created**: 2026-12-04

## Origin

> Execute step C1 (The preset write contract: the preset document on show and every write, put --check, cp --description, field on refusals) of the plan at /home/sahil/code/sahil87/gig/fab/plans/sahil/26-12-04-gig-settings-contract.md. Read the whole plan first (Decisions and Rules bind you), then implement only the C1 Brief.

One-shot `/fab-new` from the plan's operator. The plan (`fab/plans/sahil/26-12-04-gig-settings-contract.md`, identical on gig `main` at `8105c5e` and in this worktree) is the specification. Its **Decisions** table is closed ("do not reopen at intake"), its **Reference: the contracts** section is what the tests are written from, and its **Rules for the operator** bind this change. Only the **C1 Brief** is in scope: C2 (`models --cached`, `builtin` on `preset ls`), K1/K2 (hexokit) and the releases are separate steps.

Intake checks the plan requires:

- **Standards check (Rule 7)** — read `shll standards principles`, `help-dump`, `skill`, `readme-extraction`:
  - *principles №2* (stable JSON; add optional fields): every change here adds fields or flags under schema 1. Conforms.
  - *principles №4* (exit codes 0/1/2): unchanged; `field` rides the existing error envelope. Conforms.
  - *principles №5* (destructive writes MUST support `--dry-run`, sharing the real code path): the plan names the flag `--check`. **Asked the user** — they chose to keep `--check` as planned. It meets №5 in substance (same code path up to the file write, nothing written, an exact preview of what would be stored); the name difference is recorded here. The other writes (`set`, `unset`, `cp`, `mv`, `rm`) gain no preview flag in this step; the plan scopes `--check` to `put` only.
  - *help-dump*: new flags (`--check`, `--description`) appear automatically through the Cobra walk; no hidden commands added. Conforms.
  - *skill*: `docs/site/skill.md` is at exactly 150 lines; edits must be net-zero (Rule 9). The drift guard (`just sync-skill` → `src/cmd/gig/skill.md`) must stay byte-identical.
  - *readme-extraction*: README prose that mentions the new flags must name real commands/flags (help-dump cross-check). No new `docs/site/` pages.
  - No conflict remains.
- **fab-kit check (Rule 8)** — fab-kit (`src/go/fab/internal/gig/gig.go`, at `9cf118ae`) runs only `gig who` and decodes the envelope with plain `encoding/json` (`error.message`, unknown keys ignored). C1 changes no `who`/`start`/`run` behavior, and the error body gains `field` only for refused preset writes. No impact; no stop.
- **Open decision for C1** ("should `applies` say where each value comes from"): **asked the user** — they chose the plan's recommendation, leave it out. `applies` carries `cli`, `model`, `effort` only.

## Why

hexokit's Settings > Agents page is a main way people edit gig presets, and it talks to gig only through commands and `--json` (Constitution II). Today gig makes that page work much harder than it should:

1. **Too many processes per action.** Opening one preset runs gig 7 times (`preset show`, `role ls`, and `who <role> --preset <name>` for each of five roles). One field edit is about 11 runs; duplicate is about 13.
2. **The page copies gig's rules, and one copy has drifted.** hexokit chooses which efforts to offer from the preset's own model pin, while gig's write check uses the model the role *resolves* to (through `extends` and the CLI definition). The page can offer a value gig then refuses.
3. **Duplicate is several calls** (`cp`, `show`, `put` for the description) with a partial-write failure mode.
4. **A refusal is one sentence**; the page cannot tell which field it is about.
5. **Nothing can be checked without saving it.**

C1 fixes 1–5 on gig's side: one preset document returned by `show` and by every write (so the page opens in 1 run and edits in 2), `put --check`, `cp --description`, and a machine-readable `field` on refusals. If this is not done, hexokit keeps duplicating gig's validation rules (and keeps drifting), and every Settings action stays slow and multi-call. The alternative of a combined "screen-shaped" read was rejected in the plan (Constitution IV: gig stays neutral about its callers); `preset ls`, `role ls` and `clis` remain three small reads.

## What Changes

The plan's C1 is four parts in one change, **built in this order**. Each part's failing tests are written and **committed first, separately, with a message starting `test:`** (Constitution IX; plan Rule 4) — so the branch has four `test:` commits, each ahead of the code it covers. Tests run the built binary with `$HOME` in a temp dir and fake agent CLIs on a temp `PATH` (Rule 5); never the real `~/.config/gig/` or `~/.local/state/gig/`.

### Part 1 — The preset document

`result` of `gig preset show <name> --json` **and** of every preset write (`put`, `put --check`, `set`, `unset`, `cp`, `mv`) becomes:

```json
{
  "name": "mine",
  "source": "user",
  "path": "/home/u/.config/gig/presets/mine.yaml",
  "default": false,
  "editable": true,
  "description": "Codex for the heavy lifting",
  "extends": "claude",
  "roles": { "worker": { "cli": "codex" } },
  "applies": {
    "session":      { "cli": "claude", "model": "claude-fable-5-2", "effort": "high" },
    "orchestrator": { "cli": "claude", "model": "…", "effort": "…" },
    "worker":       { "cli": "codex",  "model": "gpt-6.2-sol", "effort": "xhigh" },
    "review":       { "cli": "codex",  "model": "…", "effort": "…" },
    "quick":        { "cli": "codex",  "model": "…", "effort": "…" }
  },
  "options": {
    "session": { "efforts": ["low", "medium", "high", "xhigh", "max"] },
    "worker":  { "efforts": ["low", "medium", "high", "xhigh", "max", "ultra"] }
  }
}
```

(Values illustrative.) `name`, `source`, `path`, `default`, `description`, `extends`, `roles` are today's `presets.View` fields (`src/internal/presets/load.go`), **unchanged**; `roles` is the preset as written, `extends` not resolved. New fields:

- **`editable`**: `true` exactly when `source` is `user` (the only kind gig writes). `show` on a shipped or repo preset carries all fields with `editable: false`.
- **`applies`**: one entry per known role (shipped roles, then registered ones; order as `gig role ls`). Each is the `cli`, `model`, `effort` that `gig who <role> --preset <name> --json` gives from the same directory: no hook runs (a non-empty preset flag already skips hooks), no other flag applies. A role that cannot be resolved is **left out** and adds a warning; `show` never fails because of it. JSON object key order is not meaningful; the warning/iteration order follows the roster.
- **`options`**: one entry per role present in `applies`: `{ "efforts": [...] }` — the list a write would accept for that role: the effective CLI's `can.effort`, then the efforts the model cache lists for the role's (effective) model that are not already in it. This is exactly the `offers:` list today's refusal prints, built by the same code. An empty list (`[]`, not `null`) means the CLI takes no effort setting. The cache is read as a write reads it (`models.KnownEfforts`): any age, never refreshed, never runs discovery.
- For a write, `applies` and `options` describe the preset **as stored by that write**; for `--check`, as it **would be** stored.
- **Human output** of `show` and of every write is **byte-for-byte unchanged**.

Implementation notes from the Brief (binding):

- `internal/resolve` imports `internal/presets`, so `presets` cannot build `applies`. Assemble the document where both are visible: the command layer (`src/cmd/gig/`) or a small package above both. <!-- assumed: assemble in the command layer (a helper beside preset.go) rather than a new package, unless the helper grows past a thin layer — the Brief allows either -->
- `applies` comes from the roster path the role menu's preset tabs already use: `loadedLookup.roster(resolve.Flags{Preset: name})` in `src/cmd/gig/roster.go`, which yields one `resolve.RoleOutcome` per role (with `Err`). **Do not** use `rosterEntries` — it fails on the first unresolvable role.
- For a write, resolve against the preset set **as it is after the write**. For `--check`, resolve against the same set with the draft laid over it **in memory**, so saved and checked presets share one code path. `presets.Set` needs a way to produce that overlaid copy (e.g. a method returning a clone of the Set with one user entry replaced/added and `flattenAll` re-run). The after-write case can use the same overlay (the stored preset laid over the loaded set) rather than re-reading from disk. <!-- assumed: one overlay path for both write and --check (overlay the stored/draft preset onto the loaded Set) instead of re-loading from disk after a real write; satisfies "share one code path" and avoids a second disk read -->
- `options` reuses the list `effortRefusal` builds in `src/internal/presets/validate.go`, **exposed as one function** (e.g. `presets.EffortOffers(def, modelEfforts)` used by both `effortRefusal` and the document). Do not write a second rule. The model used is the role's effective model: the preset's (flattened) pin, else the CLI definition's role entry model (`def.RoleEntry(role).Model`) — the same choice `checkEffortFor` makes.
- `mv` updates the machine default's `default: true` on the returned document today (`commitMove`); keep that.

### Part 2 — `gig preset put <name> --check [--json]`

Reads the same stdin, runs the same validation against the same namespace (`Editor.put` → `check`), and **stops before the file write** (`store`/`config.AtomicWrite`).

| Case | Result |
|---|---|
| Valid | exit 0. `--json`: the preset document as it would be stored (`path` is the path it would be written to; `editable: true`). Human: `preset "<name>" is valid; nothing saved` (plus newline) |
| Refused | The exit code, message and `field` the real write gives |
| Malformed input | exit 2, as the real write |

Nothing under the config root or the state directory changes. `--check` exists on `put` only. Help text for `put` documents the flag (help-dump picks it up).

### Part 3 — `gig preset cp <from> <to> [--description <text>] [--json]`

- With the flag, the copy's description is the text, following the rules `gig preset set <name> description <value>` applies; an **empty value is a usage error** (exit 2, nothing written) — mirror `SetField`'s `the value of %q must not be empty` check.
- **Without it, the description is `Copy of <from>`**, whether or not the source had one (behavior change: today `Editor.Copy` copies the source's description).
- `extends` and `roles` are copied raw as today. Existing refusals and exit codes are unchanged (unknown source, existing target, shipped target name, invalid name).
- `TestPresetCp_CopiesTheRawDefinition` (`src/cmd/gig/preset_test.go:1110`) asserts today that the description is copied; that assertion changes in **this part's** `test:` commit.

### Part 4 — `field` on refused writes

```json
{ "schema": 1, "error": { "code": "operational",
  "message": "roles.review.effort: CLI \"codex\" does not offer effort \"bogus\" (offers: low, medium, high, xhigh)",
  "field": "roles.review.effort" } }
```

- `field` is present when a preset write is refused because of one field, absent otherwise (`omitempty`). Values: `name`, `description`, `extends`, `roles.<role>`, `roles.<role>.cli`, `roles.<role>.model`, `roles.<role>.effort`.
- `code` and `message` are byte-for-byte what they are today; **stderr is unchanged** (`gig: <message>`).
- Carry the field on the error itself — the validators in `src/internal/presets/validate.go` (and `write.go`, `field.go`) already know which field they refuse. `envelope.Error` gains a `Field` (and the `report` path in `src/cmd/gig/main.go` / `envelope.Failure` renders it); do **not** parse it back out of the message. Plain `fmt.Errorf` refusals that carry a field become typed `*envelope.Error{Code: CodeOperational, …}` (or a wrapper `envelope.Classify` sees through) so the exit code stays 1.
- Mapping of today's refusals to `field` (Confident; the plan lists the values, not every site):
  - `name`: invalid preset name (usage), `"%q is a shipped preset and cannot be changed"`, shipped target name / user preset already exists on `cp`/`mv`.
  - `description`: empty `set … description ""` (usage), empty `cp --description ""` (usage).
  - `extends`: invalid parent name (structure), unknown parent, repo-only parent, cycle, chain too long, and a dependent preset that would become unusable. <!-- assumed: the "dependent preset would become unusable" refusal maps to field extends — it is caused by this preset's extends chain -->
  - `roles.<role>`: invalid role name (structure), unknown role.
  - `roles.<role>.cli`: unknown CLI.
  - `roles.<role>.model`: multi-line model, model too long (usage).
  - `roles.<role>.effort`: effort not offered; also the empty-value usage error for `set <role>.effort ""` (and analogously `.cli`/`.model` empty values → that role field).
  - **No field**: no `$HOME`, unknown preset on `show`, unknown source preset on `cp`, unknown/repo/shipped preset on `mv` source, `rm` refusals, malformed field path on `set`/`unset`, malformed JSON on `put`, file write failures.
- `--check` refusals carry `field` too.

### Docs (Rule 9)

Each part updates, with the code: `docs/site/skill.md` (then `just sync-skill`; **net-zero in lines**, it is at the 150-line limit), `README.md`, help text (`put` documents `--check`; `cp` documents `--description` and the `Copy of <from>` default; `show` Long text mentions `editable`/`applies`/`options` if it describes JSON), and the memory files below at hydrate.

## Affected Memory

- `cli/commands`: (modify) `gig preset show` and writes return the preset document; `put --check` row and human line; `cp --description` and the `Copy of <from>` default; help text changes
- `cli/json-envelope`: (modify) the preset document (`editable`, `applies`, `options`) as the `result` of `show` and every write; optional `error.field` with its value set and when it is absent
- `resolution/presets`: (modify) write validation shared with `--check` (stops before the file write); the effort-offers list exposed as one function and reused for `options`; `cp` description default; refusals carry the field they are about
- `resolution/model-discovery`: (modify) `preset show` (via `options`) is another read-only, any-age, no-discovery reader of the model cache, alongside completion and preset writes

## Impact

- **Code**: `src/cmd/gig/preset.go` (show, `presetWriteCmd`, `put --check`, `cp --description`), `src/cmd/gig/roster.go` (reuse `roster`), a document-assembly helper in `src/cmd/gig/` (new file, e.g. `preset_doc.go`), `src/cmd/gig/main.go` (`report` renders `field`), `src/internal/envelope/envelope.go` (`Error.Field`, `Failure` with optional field), `src/internal/presets/{load.go,write.go,validate.go,field.go,preset.go}` (overlay copy of `Set`, a validate-only entry point for `--check`, exported effort-offers function, field-carrying errors, `Copy` with description).
- **Tests**: `src/cmd/gig/preset_test.go` (+ possibly new `preset_doc_test.go`), `src/internal/envelope/envelope_test.go`, `src/internal/presets/*_test.go`. Recording hook and recording discovery command fixtures to prove `show` runs neither and writes nothing.
- **Contract**: additive JSON fields under schema 1; new flags. `gig who`, `start`, `run`, hooks, the role menu, the lookup order — unchanged (plan Decisions / Non-goals). fab-kit unaffected (checked).
- **Docs**: `docs/site/skill.md` + `src/cmd/gig/skill.md` (synced), `README.md`, memory files above.
- **Downstream**: hexokit K1 builds on this document; C2 follows this change in the same files (`preset.go`, skill, README, `cli/commands.md`).
- No binary install, no edit of the user's real config (Rule 11).

## Open Questions

- None blocking. The two decisions the plan routes to intake (the `--check` name under principle №5, and `from` on `applies`) were asked and answered.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Scope is the C1 Brief only (4 parts: document, `put --check`, `cp --description`, `field`); C2/K1/K2/releases excluded | User instruction + plan "Steps and dependencies" | S:95 R:85 A:95 D:95 |
| 2 | Certain | Preset document shape, `editable`/`applies`/`options` semantics, human output byte-for-byte unchanged | Plan Reference "The preset document" is the test spec; Decisions closed | S:95 R:70 A:95 D:90 |
| 3 | Certain | Four `test:` commits, each before the code of its part, in order 1→4; binary-level tests with temp `$HOME`/`PATH` | Constitution IX, plan Rules 4–5 | S:95 R:75 A:95 D:95 |
| 4 | Certain | Keep the flag name `--check` (not `--dry-run`); meets principle №5 in substance | Asked — user chose `--check` as planned | S:95 R:70 A:90 D:90 |
| 5 | Certain | `applies` carries only `cli`, `model`, `effort` — no per-value `from` | Asked — user chose the plan's recommendation (leave it out) | S:95 R:85 A:90 D:90 |
| 6 | Certain | `applies` built from `loadedLookup.roster(resolve.Flags{Preset: name})`, not `rosterEntries`; unresolvable role omitted with a warning | C1 Brief names the call explicitly | S:90 R:80 A:90 D:90 |
| 7 | Certain | `options.efforts` reuses `effortRefusal`'s offers list via one exported function; cache read any-age, no discovery (`models.KnownEfforts`) | C1 Brief: "Do not write a second rule" | S:90 R:80 A:90 D:90 |
| 8 | Certain | `cp` without `--description` stores `Copy of <from>`; empty `--description` is exit 2 and writes nothing | Plan Reference "Duplicate with a description" | S:95 R:80 A:95 D:95 |
| 9 | Certain | `error.field` is optional; `code`, `message` and stderr unchanged; carried on the typed error, not parsed from the message | Plan Reference "Errors name the field" + Brief Part 4 | S:95 R:75 A:90 D:90 |
| 10 | Certain | fab-kit and standards checks pass with no stop condition | Checked at intake: fab-kit calls only `gig who`, tolerant JSON decode; standards conflict resolved by user | S:85 R:80 A:85 D:85 |
| 11 | Confident | One overlay path serves both a real write and `--check`: lay the stored/draft preset over the loaded `Set` in memory and re-flatten, rather than re-reading disk after the write | Brief asks saved and checked presets to share one code path; overlay is the simplest way to do that | S:70 R:80 A:75 D:65 |
| 12 | Confident | Document assembly lives in the command layer (`src/cmd/gig/`), not a new package | Brief allows "the command layer, or a small package above both"; command layer already holds `loadedLookup` | S:65 R:85 A:70 D:60 |
| 13 | Confident | Field mapping for each existing refusal as listed in What Changes § Part 4 (name / description / extends / roles.<role> / .cli / .model / .effort; none for non-field errors) | Plan lists the values and the no-field examples; each site's field is evident from its message prefix | S:75 R:80 A:75 D:70 |
| 14 | Confident | Empty-value usage errors from `set`/`unset`/`cp --description` also carry `field` (usage code, exit 2) | Plan: "present when a preset write is refused because of one field" — not restricted to operational | S:65 R:85 A:70 D:65 |
| 15 | Confident | `put --check` valid human line is `preset "<name>" is valid; nothing saved` followed by a newline, on stdout | Plan table gives the text; trailing newline matches every other human line in preset.go | S:85 R:90 A:85 D:85 |
| 16 | Tentative | The "dependent preset would become unusable" refusal maps to `field: extends` | It is caused by this preset's `extends` chain, but it names a different preset; could also be no field | S:45 R:85 A:50 D:45 |
| 17 | Confident | Skill page edits stay net-zero at 150 lines; `just sync-skill` keeps the embedded copy identical | Plan Rule 9; skill standard drift guard | S:90 R:85 A:85 D:80 |

17 assumptions (10 certain, 6 confident, 1 tentative, 0 unresolved).
