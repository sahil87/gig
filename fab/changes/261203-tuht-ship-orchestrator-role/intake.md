# Intake: Ship a Fifth Role, `orchestrator`

**Change**: 261203-tuht-ship-orchestrator-role
**Created**: 2026-12-03

## Origin

Conversational, from a `/fab-discuss` session held in the hexokit repo on 2026-12-03. The user's
opening message:

> Currently when I start "rk operator" i get fable - probably because operator is linked to "session".
> Should we link "operator" to "worker" or "quick" instead? We don't need such highly capable costly
> models for the operator

The discussion went through four options for hexokit's operator chat (the conversation a person has
with the agent that coordinates other agents) and the user chose the last one:

1. Point the chat at `worker`. Rejected: `worker` is tuned for implementation (in the user's preset it
   is Codex at `xhigh`), and presets move it to other vendors.
2. Point the chat at `quick`. Rejected: the chat can merge pull requests and writes instructions that
   later unattended runs follow, and it would share one model with hexokit's headless operator runs.
3. Have hexokit register an `operator` role (`gig role add operator --by hexokit`). Rejected: a
   registered role follows the worker's CLI, so the chat would silently move to another vendor on any
   preset that moves the worker (`claude-codex`, `claude-kimi`, the user's own preset).
4. **Chosen: gig ships a fifth role.** It follows the session's CLI and has its own, cheaper model entry
   in each CLI definition, so it is cheaper everywhere with no preset edits.

Decisions the user made, in their words or by picking an option:

- Name: "Lets call this new role in gig \"orchestrator\"".
- Default model and effort per CLI: "Worker model, medium effort".
- Scope of the role: "oprator chat only. Fab pipeline session - nothing special about them - the remain
  the role \"sesion\" like any other agent chat."
- The word: "Regarding the naming collision - clean it - reduce the use of the word orchestrator where
  we don't mean this orchestrator role."
- Interactive versus headless stays the verb (`gig start` / `gig run`); it is not a mode that picks a
  model. hexokit's headless operator runs stay on `quick`. No per-mode model is added to gig.
- This gig change merges and is released first; the hexokit change (point the operator chat at
  `orchestrator`) and a fab-kit wording change follow as separate changes in their own repos.

## Why

1. **The problem.** gig's four roles give a person-facing conversation exactly one tier: `session`, the
   strongest model. hexokit's operator chat is a conversation, so it was mapped to `session`
   (`docs/wiki/gig-default-roles.html`: "A separate lead role for the operator: its unattended runs fit
   quick and its chat fits session"). In practice the chat does not need the strongest model: it
   coordinates other agents and keeps a ledger, and does no implementation work. Before gig existed,
   fab ran the operator on its cheapest tier. The mapping to `session` raised its cost.
2. **If we don't fix it.** Every install runs its coordinating chat on the strongest model at high
   effort. The only way out today is a registered role, which follows the *worker's* CLI and so changes
   the chat's vendor on three of the four shipped presets unless every preset assigns the role by hand.
3. **Why a shipped role.** Only a shipped role can (a) follow the session's CLI by rule and (b) carry a
   default model and effort in each shipped CLI definition. Registration can do neither: CLI
   definitions ship with gig and cannot name a role another tool invents. The design study's own survey
   counts six of twenty tools that ship an orchestrator role (`["Orchestrator", 6, 0]` in the chart
   data, currently marked "not shipped"), so the role is not specific to hexokit.

## What Changes

### 1. The role

`src/internal/roles/roles.go` gains the constant and the shipped list grows to five, in this order:

```go
const (
	Session      = "session"      // who you talk to
	Orchestrator = "orchestrator" // who coordinates the work
	Worker       = "worker"       // who does the work
	Review       = "review"       // who checks the work
	Quick        = "quick"        // who does the small stuff
)

var Shipped = []string{Session, Orchestrator, Worker, Review, Quick}
```

- `orchestrator` sits second because it is a kind of session; `review` and `quick` stay kinds of worker.
- Its built-in description (the `about` text `gig role ls` shows for shipped roles, in
  `src/internal/roles/registry.go`) is `who coordinates the work`.
- Being shipped, the name becomes reserved: `gig role add orchestrator --by <tool>` exits 1 like any
  other shipped name. A `roles.d/<tool>.yaml` file that already registers the name must not break any
  lookup (Constitution III): handle it the way the registry already handles a shipped name found in a
  file, and cover it with a test.
- Everything that enumerates shipped roles follows the new list and order: `gig role ls`, the
  known-role error (`… is not a known role (known: session, orchestrator, worker, review, quick[, …])`),
  preset validation, the `render` package's role classification.
- gig still assigns the role no meaning beyond resolution. Nothing in the binary mentions hexokit or
  the operator in connection with it.

### 2. Resolution: `orchestrator` is a kind of session

Today two places hard-code "a role other than `session` takes the worker's": `CLIFor` in
`src/internal/presets/flatten.go` and `roleEntry` in `src/internal/resolve/resolve.go`. Both gain the
second rule: `orchestrator` takes the session's. One shared helper (for example a
`roles.Parent(role) string` returning `""` for `session`, `session` for `orchestrator` and `worker` for
every other name) is the expected shape, so the rule lives in one place. There is still no parent
*field* anywhere in config, and registered and unknown roles still follow the worker.

**CLI selection** for `orchestrator`, first of:

1. `--cli`
2. the flattened preset's `roles.orchestrator.cli`
3. the flattened preset's `roles.session.cli` (never `roles.worker.cli`)
4. `claude`

**Model and effort** for `orchestrator`, each on its own, first non-empty of:

1. the flag (`--model`, `--effort`)
2. the flattened preset's own `roles.orchestrator` field, unless `--cli` named a CLI different from the
   one the preset chose for `orchestrator` (never `roles.session`'s field, never `roles.worker`'s)
3. the CLI definition's `roles.orchestrator` entry
4. when the definition has no `orchestrator` entry: its `roles.session` entry
5. empty (the CLI's own default applies)

So a model or effort pinned on a preset's `session` does not flow to `orchestrator`, exactly as a pinned
`worker` value does not flow to `review` or `quick`. That is what makes the role cheaper on a preset
that pins the session model.

Expected answers with no flags:

| Preset | `gig who orchestrator` → cli / model / effort |
|---|---|
| `claude` (and no preset at all) | claude / sonnet / medium |
| `codex` | codex / gpt-6-astra / medium |
| `claude-codex` | claude / sonnet / medium |
| `claude-kimi` | claude / sonnet / medium |

With one-lookup flags on the `claude` preset:

| Invocation | cli | model | effort |
|---|---|---|---|
| `gig who orchestrator --cli codex` | codex | gpt-6-astra | medium |
| `gig who orchestrator --cli agy` | agy | gemini-3.1-pro-high | (empty) |
| `gig who orchestrator --cli kimi` | kimi | (empty) | (empty) |

Scenarios the tests must state:

- **Pinned session model does not flow.** A user preset `pin` with `extends: claude` and
  `roles.session: { model: haiku }`: `gig who session --preset pin` gives `haiku`;
  `gig who orchestrator --preset pin` gives claude / sonnet / medium.
- **Session CLI flows, worker CLI does not.** A preset with `roles.session: { cli: codex }` and
  `roles.worker: { cli: kimi }`: `orchestrator` resolves to codex / gpt-6-astra / medium.
- **Own assignment wins.** A preset with `roles.orchestrator: { cli: kimi, model: m }`: kimi / m.
- **Definition without an `orchestrator` entry.** A user definition with only
  `roles.session: { model: s, effort: low }`: `orchestrator` resolves `s` / `low`. A user definition
  with only a `worker` entry: `orchestrator` resolves an empty model and effort (as `session` does).
- **Everything else is unchanged.** `session`, `worker`, `review`, `quick`, a registered role and an
  unknown role resolve exactly as before; the unknown-role warning still reads
  `role "<R>" is not registered; resolving it as a worker`.

`gig who --json` keeps schema 1 and its shape: `result.role` is `orchestrator`, `result.registered` is
`true`, no warning.

### 3. Shipped CLI definitions

Add one entry each in `src/internal/clis/shipped/`:

```yaml
# claude.yaml
roles:
  session: { model: opus, effort: high }
  orchestrator: { model: sonnet, effort: medium }
  worker: { model: sonnet, effort: high }
  review: { model: opus, effort: high }
  quick: { model: sonnet, effort: medium }

# codex.yaml
  orchestrator: { model: gpt-6-astra, effort: medium }

# agy.yaml  (agy takes no effort)
  orchestrator: { model: gemini-3.1-pro-high }
```

`kimi.yaml` ships no models and gets no entry. The rule is "the worker's model at medium effort".

### 4. Shipped presets

No assignment changes: `orchestrator` follows `session` in all four. Two descriptions become accurate:

- `claude-codex`: `Session and orchestrator on Claude Code; worker, review and quick on Codex`
- `claude-kimi`: `Session and orchestrator on Claude Code; worker, review and quick on Kimi`

`claude` and `codex` put every role on one CLI and keep their descriptions.

### 5. Help text

- `src/cmd/gig/role.go`: "gig ships four roles (session, worker, review, quick) … (fab's stages,
  hexokit's operator)" becomes five roles with `orchestrator` listed, and no longer names hexokit's
  operator as an example of a registered role.
- The example `gig role add operator --by hexokit --about "the operator chat" --json` is replaced by a
  neutral one (for example `gig role add hydrate --by fab --about "writes the docs after a change" --json`),
  since hexokit will use the shipped role.
- Any other help or README text that lists the roles or says "four".

### 6. Stop calling gig's callers "orchestrators"

`orchestrator` is now a role name, so the word must not also mean "a tool that calls gig". Replace it
with "tools", "callers" or "calling tools" (Constitution IV is already titled "Neutral About Its
Callers"):

| Where | Today | Becomes (wording may vary, meaning may not) |
|---|---|---|
| `src/cmd/gig/main.go` root `Long` | "so that orchestrators (fab, hexokit) and people ask" | "so that tools (fab, hexokit) and people ask" |
| `README.md` line 9 | "so that orchestrators and people ask" | "so that tools and people ask" |
| `README.md` § Why | "Agent orchestration keeps asking one question" | "Running agents keeps raising one question" |
| `docs/site/skill.md` line 5 (then `just sync-skill`) | "Orchestrators such as `fab` and `hexokit` ask `gig` instead." | "Tools such as `fab` and `hexokit` ask `gig` instead." |
| `fab/project/constitution.md` IV | "any single orchestrator"; "trapped inside two orchestrators" | "any single calling tool"; "trapped inside two tools" |
| `src/cmd/gig/skill.go` comment | "trivial orchestration" | "trivial wiring" |
| `docs/memory/cli/commands.md` | "orchestrators that spawn from non-interactive contexts" | "tools that spawn …" (hydrate) |
| `docs/wiki/gig-default-roles.html` lede | "twenty coding tools and orchestrators" | "twenty coding tools and agent frameworks" |

Left alone on purpose: product names and URLs ("Agent Orchestrator", `docs.orchestrator.inc`), the
survey's "Orchestrator" bar label (it names the job), everything under `fab/changes/` and its archive,
and `fab/plans/` (history, and the quality-of-life plan is in flight on other branches).

### 7. Constitution IV

`fab/project/constitution.md` Principle IV names the shipped roles, so it is amended:
"`gig` ships five roles (`session`, `orchestrator`, `worker`, `review`, `quick`) and lets callers
register more; it assigns no meaning to a role beyond resolution", with the wording change from § 6.
Version `1.1.0` → `1.2.0`, Last Amended `2026-12-03`. The principle itself (neutral about callers) is
unchanged: the role is generic and the binary still knows nothing about any caller.

### 8. Docs

- `README.md` § What it owns, Roles bullet: five roles, and one sentence that `orchestrator` follows the
  session's CLI while `review` and `quick` follow the worker's.
- `docs/site/skill.md` § Roles and how they resolve ("Four roles ship …" and the two numbered
  resolution steps), then `just sync-skill` so `src/cmd/gig/skill.md` matches (a test fails otherwise).
- `docs/wiki/gig-default-roles.html`: the design study is the decision record, so amend it in place with
  a dated note (2026-12-03): the roles table gains `orchestrator` (kind of: session; "Who coordinates
  the work"), the hexokit mapping row becomes "operator → quick and orchestrator: the unattended runs
  use quick; the operator chat uses orchestrator", "Why four is enough" is reworded for five, the
  set-aside entry "A separate lead role for the operator" moves out of "Considered and set aside" with
  one line saying why it was reversed (the chat does not need the session's model, and a registered
  role would follow the worker's CLI), and the chart's `["Orchestrator", 6, 0]` becomes covered
  (`1`). Keep the page's two-theme styling and structure.
- `docs/specs/index.md`: the row describing that study.
- Before changing help output, README or `docs/site/`, check the toolkit standards that govern them
  (`shll standards`, Constitution § Toolkit Standards).

### 9. Tests first (Constitution IX)

The failing tests are written and committed before the code. Through the built binary (Constitution
VIII): `gig who orchestrator` on each shipped preset and each `--cli`; the scenarios in § 2; `gig role
ls` (five shipped, new order, `by: ["gig"]`, the description); `gig role add orchestrator` refused; the
known-role error text; preset writes accepting `roles.orchestrator`. Existing tests that enumerate four
roles (`roles_test.go`, `role_test.go` `shippedRoleNames`, `write_test.go` error strings,
`registry_test.go`, `flatten_test.go`, the presets × roles table in `preset_resolve_test.go`) are
updated to five.

### Non-Goals

- No JSON schema change: `gig who --json` stays schema 1 with the same keys.
- No parent field in presets, CLI definitions or role registration. Registered and unknown roles still
  resolve as workers.
- No per-mode (interactive versus headless) model.
- No hexokit or fab-kit change; those are separate changes in their repos.
- No change to the default role (`gig who` with no role is still `session`).
- No edits to the in-flight roster change (`gig who --all`, PR #13) or the docs catch-up (PR #12);
  whichever lands second rebases onto the other.

## Affected Memory

- `resolution/roles-and-resolver`: (modify) five shipped roles, the session-kind rule for `orchestrator` in CLI selection and in model/effort, the default-preset table, new scenarios, a design decision recording why a fifth role and why it follows session
- `resolution/agent-cli-definitions`: (modify) the shipped-definitions table gains the `orchestrator` column; the "definition lacks an entry" rule for `orchestrator`
- `resolution/presets`: (modify) the presets × roles resolution table gains `orchestrator`; the two reworded descriptions; the known-role error text
- `resolution/role-registration`: (modify) five shipped roles, `orchestrator` reserved, the role list order and built-in description, the known-role error text
- `cli/commands`: (modify) `gig role` help text and example; "orchestrators" → "tools" in the launch design decision

## Impact

- **Code**: `src/internal/roles/` (constant, shipped list, built-in description, parent rule),
  `src/internal/presets/flatten.go` (`CLIFor`), `src/internal/resolve/resolve.go` (`roleEntry`),
  `src/internal/clis/shipped/{claude,codex,agy}.yaml`, `src/internal/presets/shipped/{claude-codex,claude-kimi}.yaml`,
  `src/cmd/gig/{main,role,skill}.go`, `src/cmd/gig/skill.md` (synced copy).
- **Docs**: `README.md`, `docs/site/skill.md`, `docs/wiki/gig-default-roles.html`, `docs/specs/index.md`,
  `fab/project/constitution.md`, the five memory files above.
- **Callers**: none break. `gig who <role>` for the four existing roles answers exactly as before.
  hexokit lists roles from `gig role ls --json`, so its role pickers gain a fifth row with no code
  change. fab's stage → role map names only the four existing roles.
- **Compatibility**: a caller that asks an *older* gig for `orchestrator` gets the unknown-role answer
  (worker rules, `registered: false`, a warning); hexokit will retry as `session` on that signal. That
  handling is hexokit's, not this change's.
- **Release**: a minor version (`just release minor`) after merge, done outside this pipeline.

## Open Questions

None. Every decision was either made by the user in the discussion or follows an existing gig rule.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | The role is named `orchestrator` | Discussed — user: "Lets call this new role in gig orchestrator" | S:95 R:65 A:95 D:95 |
| 2 | Certain | gig ships it as a fifth role rather than hexokit registering one | Discussed — user chose the shipped role over a registered `operator` role after the worker-CLI fallback was shown | S:90 R:60 A:90 D:90 |
| 3 | Certain | `orchestrator` follows the session's CLI, never the worker's | Discussed — the stated reason for shipping the role; user confirmed the summary "follows the session's CLI and has its own, cheaper model entry in each CLI definition" | S:90 R:70 A:90 D:90 |
| 4 | Certain | Default entries: claude sonnet/medium, codex gpt-6-astra/medium, agy gemini-3.1-pro-high, kimi none | Discussed — user picked "Worker model, medium effort"; agy takes no effort and kimi ships no models | S:95 R:90 A:90 D:95 |
| 5 | Certain | No per-mode model; interactive versus headless stays the verb | Discussed — user accepted "two roles, not modes"; matches the design study's rule that the verb decides | S:90 R:70 A:90 D:90 |
| 6 | Certain | Stop using "orchestrator(s)" for gig's callers; keep product names, history and plans untouched | Discussed — user: "reduce the use of the word orchestrator where we don't mean this orchestrator role" | S:85 R:90 A:85 D:80 |
| 7 | Confident | A model or effort pinned on a preset's `session` does not flow to `orchestrator` | Mirrors the existing rule that a pinned `worker` value never reaches `review` or `quick`; without it the role is not cheaper on a preset that pins the session model, which is the user's own case | S:70 R:80 A:85 D:85 |
| 8 | Confident | A CLI definition with no `orchestrator` entry gives the role its `session` entry | Mirrors "a role with no entry takes the worker's" for the worker kinds; the only other choice (empty) would ignore a user definition's session model | S:55 R:85 A:75 D:70 |
| 9 | Confident | Shipped order is session, orchestrator, worker, review, quick | Groups the session kinds before the worker kinds; affects only display order and one error string | S:40 R:80 A:65 D:55 |
| 10 | Confident | The built-in description is "who coordinates the work" | Follows the pattern of the other four ("who you talk to", "who does the work", …) and names the job without naming a caller | S:50 R:90 A:70 D:60 |
| 11 | Confident | Constitution IV is amended to five roles with a minor version bump (1.2.0) | The principle names the four roles, so shipping a fifth requires the edit; the principle's intent (neutral about callers) is unchanged | S:65 R:85 A:80 D:85 |
| 12 | Confident | Registered and unknown roles still resolve as workers; registration gains no parent option | Not requested; the design study states a registered role has no parent to choose; keeps this change to one new rule | S:60 R:80 A:80 D:80 |
| 13 | Confident | `claude-codex` and `claude-kimi` descriptions are reworded to mention the orchestrator | Their text enumerates which roles sit on which CLI, so it would otherwise be silent about the new role | S:45 R:95 A:75 D:70 |
| 14 | Confident | The `gig role add operator --by hexokit` help example is replaced with a neutral one | hexokit will use the shipped role, so the example would describe something no tool does | S:50 R:95 A:80 D:75 |
| 15 | Confident | The design study page is amended in place with a dated note rather than left as history | It is the decision record `docs/specs/index.md` points at, and it currently records the opposite decision | S:50 R:90 A:70 D:65 |
| 16 | Certain | `gig who --json` keeps schema 1 and its shape | No field is added or removed; Constitution II | S:80 R:85 A:95 D:95 |

16 assumptions (7 certain, 9 confident, 0 tentative, 0 unresolved).
