# gig, the settings contract — what a frontend reads and writes

> Plan doc, written 2026-12-04 from a design discussion in gig. It follows an audit of every gig
> call in hexokit `main` at `4c8d9dc0` and gig `main` at `2468ce9`. It supersedes step U9 of
> `26-12-03-gig-quality-of-life.md`; where the two disagree, this plan wins. Re-checked on
> 2026-12-04 against gig `main` at `c5035cb`, after the role menu (PR #21) merged.

**Your involvement.** Two releases at the end (**RG**, then **RH**). One decision in "Open
decisions" for C2. Everything else is merged under whatever queue mode you confirm with the
operator.

**Problem.** hexokit's Settings > Agents page is a main way people change gig's presets. It talks
to gig only through commands and `--json`, which is the contract gig's constitution asks for, but
gig makes the page work harder than it should:

1. **Too many processes per action.** Opening one preset runs gig 7 times (`preset show`,
   `role ls`, and `who <role> --preset <name>` for each of five roles). One field edit runs it about
   11 times: the `put`, three list reads, then the 7 again. Duplicate is about 13.
2. **The page copies gig's rules, and one copy has drifted.** hexokit decides which efforts to offer
   from the preset's own model pin. gig's write check uses the model the role resolves to, through
   `extends` and the CLI definition. The page can offer a value gig refuses.
3. **One action is several calls.** Duplicate is `cp`, then `show`, then `put` to set the
   description, with a partial-write error when a later call fails.
4. **A refusal is one sentence.** The page cannot tell which field it is about.
5. **Nothing can be checked without saving it.**
6. **The models read can stall the page.** `gig models --json` runs discovery on a cache miss, up to
   3 s per CLI.
7. **hexokit hardcodes gig's built-in preset.** Its "none" choice is turned into `claude` in two
   places.

---

## Goal

```
gig preset show mine --json     everything the editor draws for one preset, in one call
gig preset put mine --json      the same document back, so the page redraws from the reply
gig preset put mine --check     the same answer or the same refusal, nothing saved
gig preset cp a b --description "…"    duplicate is one call
```

| Action on the page | gig runs today | After |
|---|---|---|
| Open a preset | 7 | 1 |
| Edit one field | about 11 | 2 |
| Duplicate | about 13 | 2 |

The counts are from reading the code, not from measuring a running page. K1 measures them.

A terminal editor for presets is parked (see "Parked"). When it is built it uses these same
commands' data.

---

## Decisions (do not reopen at intake)

| Decision | Choice |
|---|---|
| Who this is for | A frontend with no terminal that runs gig and reads the envelope. hexokit is the one that exists |
| One preset document | `preset show`, `put`, `put --check`, `set`, `unset`, `cp` and `mv` all return the same `result` shape |
| What the document adds | `editable`, `applies` and `options`, beside today's fields |
| Reads stay separate | `preset ls`, `role ls` and `clis` remain three small reads. No combined read shaped like one screen (Constitution IV) |
| Validate without saving | `gig preset put <name> --check`. Same code path as the real write up to the file write |
| Duplicate | `gig preset cp <from> <to> [--description <text>]`. Without the flag the copy is described as `Copy of <from>` |
| Errors | The error body gains an optional `field`. `message` text does not change |
| Models | `gig models --json --cached` never runs discovery. `--refresh` remains the explicit refresh |
| JSON | Schema stays 1. Every change here adds fields or flags. gig and hexokit release together, so a step that finds it needs a breaking change may make one, except to `gig who --json`, which fab-kit parses |
| `who`, `start`, `run`, hooks | Unchanged |
| `set` and `unset` | Kept. hexokit never calls them; they are a person's one-field edit |
| Not renamed | `gig clis` stays `gig clis` |
| Terminal `gig preset edit` | Parked. Not in this plan |

---

## Reference: the contracts

The specification the tests are written from. The first-cut and quality-of-life plans' References
still hold where this one is silent.

### The preset document

`result` of `gig preset show <name> --json` and of every preset write:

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

The values are illustrative. `name`, `source`, `path`, `default`, `description`, `extends` and
`roles` are today's fields, unchanged; `roles` is the preset as written, `extends` not resolved.

- **`editable`**: `true` exactly when the preset is a user preset, the only kind gig writes.
- **`applies`**: one entry per known role (the shipped roles and the registered ones). Each is the
  `cli`, `model` and `effort` that `gig who <role> --preset <name> --json` gives from the same
  directory: no hook runs, no flag applies. A role that cannot be resolved is left out and adds a
  warning; `show` never fails because of it. Role order comes from `gig role ls`.
- **`options`**: one entry per role in `applies`. `efforts` is the list a write would accept for
  that role: the effective CLI's `can.effort`, then the efforts the model cache lists for the role's
  model that are not already in it. It is the list today's refusal prints after `offers:`, built by
  the same code. An empty list means the CLI takes no effort setting. The cache is read as a write
  reads it: any age, never refreshed, no discovery.
- For a write, `applies` and `options` describe the preset **as stored by that write**. For
  `--check` they describe it as it would be stored.
- Human output of `show` and of the writes is unchanged.

### Check without saving

`gig preset put <name> --check [--json]` reads the same stdin, runs the same validation against the
same namespace, and stops before the file write.

| Case | Result |
|---|---|
| Valid | exit 0. `--json`: the preset document as it would be stored. Human: `preset "<name>" is valid; nothing saved` |
| Refused | The exit code, message and `field` the real write gives |
| Malformed input | exit 2, as the real write |

Nothing under the config root or the state directory changes. `--check` exists on `put` only.

### Duplicate with a description

`gig preset cp <from> <to> [--description <text>] [--json]`.

- With the flag, the copy's description is the text. It follows the rules `gig preset set <name>
  description <value>` applies; an empty value is a usage error.
- Without it, the description is `Copy of <from>`, whether or not the source had one.
- `extends` and `roles` are copied raw as today. Refusals and exit codes are unchanged.

### Errors name the field

```json
{ "schema": 1, "error": { "code": "operational",
  "message": "roles.review.effort: CLI \"codex\" does not offer effort \"bogus\" (offers: low, medium, high, xhigh)",
  "field": "roles.review.effort" } }
```

`field` is present when a preset write is refused because of one field, and absent otherwise. Its
values: `name`, `description`, `extends`, `roles.<role>`, `roles.<role>.cli`, `roles.<role>.model`,
`roles.<role>.effort`. `code` and `message` are byte-for-byte what they are today. stderr is
unchanged.

### The built-in default is marked

Each `gig preset ls --json` row gains `builtin` (boolean). It is `true` on exactly one row: the
preset gig uses when no flag, hook, config or `gig.yaml` names one. The human table is unchanged.
How hexokit's context hook stops naming that preset is the open decision for C2.

### Cached models

`gig models [cli] --json --cached` answers from what is on disk.

| Per CLI | `from` |
|---|---|
| A cache entry for the definition's current `discover` spec, less than 24 hours old | `cache`, with `fetched_at` |
| Such an entry, older | `stale-cache`, with `fetched_at`, and no warning: nothing failed |
| No such entry, or no `discover` | `definition` |

These are the `from` values the command and the role menu's model list already use, so `cache`
keeps meaning "fresh". It never runs a reader or a discovery command, never writes the cache, and
exits 0 whenever the definitions load. `--cached` with `--refresh` is a usage error. Without `--cached` the command
behaves as today.

---

## Rules for the operator executing this plan

1. **Plan path.** Workers read this file from the gig main checkout:
   `/home/sahil/code/sahil87/gig/fab/plans/sahil/26-12-04-gig-settings-contract.md`. Use that
   absolute path in every entry's task. If it is not on gig's `main`, stop and tell the user.
2. **Repos.** C steps are in `gig` = `/home/sahil/code/sahil87/gig`. K steps are in `hexokit` =
   `/home/sahil/code/sahil87/hexokit`. One fab change per step, started with `/fab-new` in a fresh
   worktree off that repo's `main`, using the step's Brief. Each repo's own constitution and
   standards bind its steps.
3. **Order.** C2 follows C1: both edit `src/cmd/gig/preset.go`, `docs/site/skill.md`, `README.md`
   and `docs/memory/cli/commands.md`. A K step starts after the C step it names is on gig's `main`.
4. **Tests first, visibly.** Every part of a step writes its failing tests before its code and
   commits them separately, first, with a message starting `test:` (gig Constitution IX). A step
   with several parts has one `test:` commit per part, each ahead of the code it covers. The
   Brief's "Behavior to test" lists are the minimum set.
5. **gig tests run the binary** with `$HOME` pointed at a temporary directory and fake agent CLIs on
   a temporary `PATH`. No test reads or writes the real `~/.config/gig/` or `~/.local/state/gig/`.
6. **hexokit tests run against fake gig scripts and the browser stub**, as they do today
   (`internal/testutil/gig.go`, `tests/e2e/_gig-stub.ts`). Each K step updates the fakes to the
   shapes in this Reference, and its intake also runs the changed calls once against a gig binary
   built from gig's `main` and records what came back.
7. **Standards check at intake.** Each C step reads `principles` and `help-dump`, plus `skill` and
   `readme-extraction` for the docs (`shll standards <name>`), and records the result. A conflict
   stops the step and goes to the user.
8. **fab-kit check at intake.** fab-kit (`/home/sahil/code/sahil87/fab-kit`) parses
   `gig who --json` and starts agents through gig. No step here changes those. A step that would
   stops and goes to the user.
9. **Docs with the code.** Each C step updates `docs/site/skill.md` (then `just sync-skill`),
   `README.md`, help text and the memory files it touches. The skill page is at its 150-line limit,
   so its edits are net-zero in lines.
10. **Merge mode** is not set by this plan. Resolve it the usual way and confirm it with the user.
11. **Nothing installs or restarts.** No step installs a binary or edits the user's real config.
    The releases are the user's.

---

## Steps and dependencies

Four fab changes, two per repo.

| ID | Step | Repo | Depends on | Size | Gate |
|---|---|---|---|---|---|
| **C1** | The preset write contract: the preset document on `show` and every write, `put --check`, `cp --description`, `field` on refusals | gig | — | L | — |
| **C2** | Two reads: `models --cached`; `builtin` on `preset ls` rows | gig | C1 | S | open decision |
| **RG** | Release gig; update the installed `gig` | gig | C2 merged | S | **user action** |
| **K1** | The preset editor on the new contract: one document in and out, duplicate in one call, effort choices and refusals from gig | hexokit | C1 | M | — |
| **K2** | Models from the cache with a refresh action; the built-in preset from gig | hexokit | C2, K1 | S | open decision |
| **RH** | Release hexokit | hexokit | K2 merged, RG | S | **user action** |

```
C1 ─ C2 ─ RG
 └ K1 ─ K2 ─ RH
```

C1 and K1 carry the value: once both are merged the page goes from 7, 11 and 13 gig runs to 1, 2
and 2, and a release can be cut there. C2 and K2 hold the two smaller reads and the only open
decision, so that decision never blocks C1 or K1. If the decision for the built-in preset is
"drop it", C2 and K2 shrink to the models read alone.

---

## Briefs

### C1 — The preset write contract (gig)

Four parts in one change, built in this order. Each part's tests are written and committed before
its code (Rule 4), so the change has four `test:` commits, each ahead of the code it covers.

**Part 1, the document.** Per "The preset document".

- The document is today's `presets.View` (`src/internal/presets/load.go`) plus the three fields.
  `internal/resolve` imports `internal/presets`, so `presets` cannot build `applies` itself: the
  document is put together where both are visible (the command layer, or a small package above
  both).
- `applies` comes from the roster path the role menu's preset tabs already use:
  `loadedLookup.roster(resolve.Flags{Preset: name})` in `src/cmd/gig/roster.go`. It yields one
  outcome per role, so a role that cannot resolve is left out; `rosterEntries` fails on the first
  such role and is the wrong call here. No hook runs when a preset is given.
- For a write, resolve against the preset set as it is after the write. For `--check`, resolve
  against the same set with the draft laid over it in memory, so a saved preset and a checked one
  share one code path. `presets.Set` needs a way to give that overlaid copy.
- `options` reuses the list `effortRefusal` builds (`src/internal/presets/validate.go`), exposed as
  one function. Do not write a second rule.
- `show` on a shipped or repo preset carries the same fields with `editable: false`.

Behavior to test:
- `gig preset show claude-codex --json` carries today's fields unchanged, `editable: false`, and an
  `applies` entry for each shipped role equal to `gig who <role> --preset claude-codex --json`'s
  `cli`, `model` and `effort`.
- A registered role appears in `applies`. A user preset is `editable: true`.
- A preset whose role names a CLI with no definition still shows: that role is absent from
  `applies`, a warning names it, exit 0.
- `options.<role>.efforts` equals the CLI's `can.effort`; with a cache entry listing more efforts
  for the role's model it also has those, after the first; for a CLI that takes no effort it is
  `[]`. The model is the one inherited through `extends` or the CLI definition when the preset pins
  none.
- `show` starts no hook, runs no discovery and writes nothing (a recording hook and a recording
  discovery command).
- `put`, `set`, `unset`, `cp` and `mv` return the same shape, describing the preset as stored.
- Human output of `show` and of each write is byte-for-byte what it was.

**Part 2, `put --check`.** Per "Check without saving".

Behavior to test:
- A valid preset: exit 0, the document as it would be stored, and no file created or changed (the
  config root is compared before and after).
- Each refusal `put` makes (shipped name, unknown CLI, unknown role, unknown parent, cycle, effort
  not offered) is made by `--check` with the same exit code and message.
- Malformed JSON exits 2 as `put` does.
- `--check` on an existing preset leaves it byte-for-byte intact.
- The human line for a valid check.

**Part 3, `cp --description`.** Per "Duplicate with a description".

Behavior to test:
- `gig preset cp claude mine` gives `mine` the description `Copy of claude`; `extends` and roles are
  copied as before. A source with no description gets the same.
- `--description "Night shift"` stores that text; `--json` shows it.
- An empty `--description` exits 2 and writes nothing.
- The existing refusals (unknown source, existing target, shipped target name, invalid name) are
  unchanged.
- `TestPresetCp_CopiesTheRawDefinition` asserts today that the description is copied; that
  assertion changes in this part's `test:` commit.

**Part 4, `field` on refused writes.** Per "Errors name the field".

- The validation functions in `src/internal/presets/validate.go` already know which field they are
  refusing. Carry it on the error (`envelope.Error` gains the field) instead of parsing it back out
  of the message.

Behavior to test:
- One refusal per `field` value in the Reference, each with the listed `field` and today's
  `message` and exit code.
- An error that is not about one field (no `$HOME`, unknown preset on `show`) has no `field` key.
- `--check` refusals carry it too.
- stderr text is unchanged for every case.

### C2 — Two reads (gig)

Resolve the open decision at intake, before any code. If the answer drops the built-in mark, this
change is part 1 alone.

**Part 1, `models --cached`.** Per "Cached models". `models.Known`
(`src/internal/models/cache.go`) already reads this way for completion and preset writes.

Behavior to test:
- With a cache entry older than 24 hours: `--cached` serves it as `from: stale-cache` with its
  `fetched_at` and no warning, and the discovery command is not run (it records its runs). A
  fresh entry is `from: cache`.
- With no entry: `from: definition`, exit 0, nothing written to the state directory.
- `--cached --refresh` exits 2.
- `gig models --json` without the flag is byte-for-byte what it was for the same inputs.

**Part 2, `builtin` on `preset ls` rows.** Per "The built-in default is marked".

Behavior to test:
- Exactly one row has `builtin: true`, and it is the preset `gig who session` reports with source
  `built-in` on an empty config root.
- A machine default naming another preset does not move the mark.
- What the open decision adds for the hook.

### K1 — The preset editor on the new contract (hexokit)

`app/backend/internal/gigsettings` and the Settings > Agents components.

- `Client.Show` becomes one call: `gig preset show <name> --json`. Drop the `role ls` read and the
  per-role `who` calls. `Definition` takes `editable`, `applies` and `options` from gig.
- A write's reply is the preset document. The editor redraws from it; the list refresh after a
  write reads `gig preset ls --json` only, since a preset write changes no role and no CLI.
- `Client.Duplicate` is one call: `gig preset cp <from> <to> --description <text> --json`. The
  `show`, the follow-up `put` and that `PartialWriteError` path go.
- `isReadOnlyPreset` (`app/frontend/src/lib/agent-presets-editor.ts`) reads `editable`.
- `effortChoices` (`app/frontend/src/components/settings-agent-roles.tsx`) returns
  `options.<role>.efforts`. Its own rule (the model's efforts when the preset pins a model, else
  `can.effort`) is removed.
- A refusal with `field` is shown on that row and field; one without is shown as today.
- At intake, count the gig runs for opening a preset, one field edit and a duplicate, before and
  after, with a fake gig that logs its calls.

Behavior to test:
- Opening a preset runs gig once. A field edit runs it twice. Duplicate runs it twice.
- The editor shows the same values it showed before for a preset with inherited fields.
- A refused write leaves the editor as it was, with gig's message.
- A role whose model is inherited offers the efforts gig lists for that model.
- A role on a CLI that takes no effort shows no effort control.
- A refusal with `field: roles.review.effort` appears on the review row's effort; the fixtures in
  the stub and the demos carry `field`.

### K2 — Models without the wait; the built-in preset from gig (hexokit)

**Part 1, models.**

- `Client.Models` calls `gig models --json --cached`; its 15 s limit drops to the ordinary one.
- A refresh action in the Agents tab calls `gig models --json --refresh` and shows each CLI's
  `fetched_at`; a CLI at `stale-cache` is marked as due for a refresh.

Behavior to test:
- Opening the tab never runs discovery (the fake gig records its arguments).
- Refresh passes `--refresh`, and a failure shows gig's warning and keeps the old list.

**Part 2, the built-in preset.** Per the open decision for C2. `GigBuiltinPreset = "claude"` in
`internal/riff/gig.go` and its use in `cmd/rk/gig_context.go` go. Dropped with C2's part 2.

### RG, RH — Releases (user action)

`just release minor` in gig, then update the installed `gig`. Then release hexokit. After both, the
Agents tab opens a preset with one gig run.

---

## Open decisions (resolve at each step's intake)

| Step | Question | Recommendation |
|---|---|---|
| C1 | Whether `applies` should also say where each value comes from (this preset, a parent, the CLI definition). The page shows inherited values with a marker today and does not say from where | Not in the first cut. Add `from` per value later if the page wants it; it is additive |
| C2, K2 | hexokit's context hook answers `claude` when a tab, group or workspace is set to "none". The hook has 300 ms and cannot ask gig for the marked row. Three options: **(a)** the hook contract accepts `{"builtin": true, "source": "…"}` as an answer, and the daemon reads the `builtin` row; **(b)** only the daemon reads the row and the hook keeps the constant; **(c)** drop the built-in mark from C2 and K2 and keep the constant in both places | (a) if the constant is worth removing at all; otherwise (c). (b) leaves one of the two copies and buys little |
| K1 | Whether hexokit must work against a gig older than RG | No: they release together. Add one line to hexokit's doctor that names the gig version it needs |
| K1 | Whether a "new preset" form should refuse an existing name in gig (`put` replaces silently; the page checks its own list, which can be stale) | Leave as is for now. If it matters, a `put` flag that refuses an existing name is a small later step |

## Parked

**A terminal `gig preset edit`.** Parked by the user on 2026-12-04: hexokit is the editing surface
for now. When it is picked up:

- It must use only data that is also reachable through a `--json` command, so a terminal form and
  hexokit's page stay two views of one contract.
- Bubble Tea is in gig since PR #21 (the bare-`gig` role menu, on `main` at `c5035cb`), which has
  a filtering model list, an effort cycle and a pseudo-terminal test harness
  (`src/internal/ptytest`). The user's stated rule for gig's terminal surfaces is that the
  experience ranks above binary size and dependency count.
- The role menu saves nothing, by a recorded decision ("Overrides are launch arguments",
  `docs/memory/cli/menu.md`): a save key in the menu was rejected there. A terminal editor is its
  own surface, not a key added to the menu.
- An `$EDITOR` round trip was specified for step U9 of the quality-of-life plan and never decided.
  The open question was whether gig may read `$VISUAL` and `$EDITOR` under Constitution VI and the
  `config-home` standard. Neither text names the variables. `idea edit` reads them and the standard
  lists `idea` as conforming, though that note is about its config directory. gig's README and skill
  page both say no preference is read from the environment, and both would need a named exception.
  A form drawn in the terminal reads neither variable.

## Non-goals

- A combined read shaped like the Settings screen.
- A watch or push channel. gig has no daemon; the page re-reads.
- Revision checks on `put`. A whole-preset save can undo a `gig preset set` typed in a shell since
  the page loaded. Add a hash on `show` and a refusal on mismatch if that is ever seen.
- Publishing gig's name and length rules as data. `put --check` answers the question they would.
- Any change to `gig who`, `gig start`, `gig run`, the lookup order, or `gig hook add|rm|ls`.
- Any change to the role menu. Its `e` key cycles `can.effort` alone and that is deliberate: the
  menu reads the model cache only when `m` is pressed, and a launch passes any effort through with
  a warning where a preset write refuses. `options.efforts` is the list for preset writes.
- Renaming `gig clis`.
- Changes in fab-kit.
