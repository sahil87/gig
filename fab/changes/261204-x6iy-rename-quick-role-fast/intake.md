# Intake: Rename the Shipped Role `quick` to `fast`

**Change**: 261204-x6iy-rename-quick-role-fast
**Created**: 2026-12-04

## Origin

One-shot `/fab-new` invocation. The user's input, verbatim:

> Coordinated rename across gig, fab-kit and hexokit: gig's shipped role `quick` becomes `fast`. All three repos are released together, so there is NO transition: no alias, no deprecated spelling, no migration code; `quick` simply stops being a role. The role keeps its meaning and description ("who does the small stuff"), its place (fifth, after review) and its fallback (worker); only the name changes. fab's stage mapping becomes ship -> fast. The English word "quick" elsewhere (quick-launch, quick-picks, "a quick summary") is NOT the role; leave it. This is a breaking contract change: say so in the PR body and link the companion PRs in the other two repos (they are being opened in parallel; near the end, find them with `gh pr list --repo sahil87/<repo> --search fast` and cross-link, best effort). Prepare the PR only: never merge, never release. THIS REPO (gig): rename the role everywhere it is defined or used: src/internal/roles (Quick const and value), shipped CLI definitions and shipped presets, resolver, roster, menu, completion, near-miss candidates, help text, README/docs/site, docs/site/skill.md (then `just sync-skill`), and tests. Tests first per Constitution IX: commit the tests that state `fast` before the code. Constitution IV names the five shipped roles: amend it to `session, orchestrator, worker, review, fast` with a version bump and Last Amended date. Plans in fab/plans/sahil/ and the HTML wiki studies are history: do not rewrite them, but add a short dated amendment note where they define role names (docs/wiki/gig-default-roles.html, where fab's `fast` became `quick`; and the QoL plan's non-goal about role aliases: the rename settles the `gig fast` wish, aliases stay a non-goal). After the rename `quick` is just an unknown role (`gig quick` is an unknown command, exit 2; `gig who quick` takes the unknown-role path). Check that `fast` creates no new near-miss collision with commands or other roles. Do not add preset migration; if `gig doctor`/preset check already flag a preset assigning an unknown role, mention in the PR body that users must rename `quick:` to `fast:` in their own presets.

Findings from the intake-time survey (recorded so apply need not redo them):

- **Near-miss check done.** Damerau-Levenshtein distance (the `suggest.Distance` metric) from `fast` to every visible command and every other shipped role: `who` 4, `start` 3, `run` 4, `preset` 4, `clis` 4, `hook` 4, `role` 4, `models` 6, `skill` 5, `update` 5, `doctor` 5, `help` 4, `completion` 9, `help-dump` 9, `session` 6, `orchestrator` 10, `worker` 6, `review` 6. `fast` has 4 runes, so the near-miss limit is 1 edit; nothing is within it. No new collision. Likewise `quick` (5 runes, limit 1) is ≥4 edits from every command and from `fast`, so after the rename `gig quick` gets no suggestion and `gig who quick` gets no suggestion.
- **Doctor does not flag unknown preset role keys.** `gig doctor` and read-time preset loading are structural only (`docs/memory/resolution/role-registration.md`: "Read-time preset loading stays structural"). Only preset **writes** check role keys (`src/internal/presets/validate.go` `checkReferences`: `roles.<r>: "<r>" is not a known role (known: …)`, exit 1).
- **Registered roles.** `src/internal/roles/registry.go` ignores a `roles.d` registration whose name is shipped (`<file>: "fast" is a shipped role; ignored` warning) and `gig role add` refuses a shipped name. So a tool that had registered `fast` gets that warning after upgrade.

## Why

1. **The problem.** gig's fifth shipped role is called `quick`. fab-kit called the same concept `fast` before gig existed; the first cut renamed fab's `fast` to gig's `quick` (`docs/wiki/gig-default-roles.html`, "How fab and hexokit map onto it": `fast | fab | quick | Ship mechanics`). Users kept wanting `gig fast`, and the QoL plan recorded "role aliases (`fast` for `quick`)" as a non-goal because a second name is a second vocabulary.
2. **If we don't.** The toolkit keeps two words for one role: fab users think "fast", gig says "quick", and hexokit shows "quick". An alias would make both permanent.
3. **Why this approach.** gig, fab-kit and hexokit release together, so one hard rename with no alias, no deprecated spelling and no migration code leaves exactly one vocabulary. Aliases stay a non-goal; the rename settles the `gig fast` wish by making `fast` the only name.

## What Changes

The role keeps its description (`who does the small stuff`), its position (fifth, after `review`), and its fallback (`worker`). Only the name changes. `quick` stops being a role: it becomes an ordinary unknown name. The English word "quick" elsewhere (quick-launch, quick-picks, "a quick summary") is **not** the role and stays.

### Tests first (Constitution IX), committed before the code

Commit 1 changes only `*_test.go` files so they state `fast`; it must fail against the current code (e.g. `go test ./...` fails on the roster, role list, who, preset descriptions). Commit 2 is the code/data/docs change that makes them pass. Do not squash the two.

Test files to change (every `quick` in them is the role; rename to `fast`, fixing column padding where a test asserts aligned output, since `fast` is one rune shorter):

- `src/internal/roles/roles_test.go` (shipped list), `src/internal/roles/registry_test.go` (`want := []string{"session", "orchestrator", "worker", "review", "fast", "operator", "ship", "triage"}`)
- `src/internal/resolve/resolve_test.go` (`{"fast", "claude", "sonnet", "medium", Flags{}}`; the `worker/review/fast` map)
- `src/internal/presets/preset_test.go`, `flatten_test.go`, `write_test.go` (known-role lists become `known: session, orchestrator, worker, review, fast` and `…, fast, triage`). Note `preset_test.go:88-90` sorts roles in roster order: `"session review fast alpha zed"`.
- `src/internal/render/render_test.go`, `src/internal/models/merge_test.go`
- `src/internal/menu/frame_test.go`, `keys_test.go`, `program_test.go`, `state_test.go` (`"> fast"`, row lines like `"   fast      kimi     -       -"` — recompute padding from the renderer's width rule, do not guess)
- `src/internal/suggest/suggest_test.go`: convert to `fast` while preserving each case's property. E.g. `{"fast","fast",0}`, a one-substitution case (`"last"`→`fast`, 1), a transposition (`"fsat"`→`fast`, 1), and the "five characters at distance 2 is not suggested" case needs a 5-rune name at distance 2 from `fast` (e.g. `"fxsty"`: one substitution + one insertion — verify with `Distance`). Role-list fixtures such as `[]string{"quick", "review", "session", "worker"}` become `[]string{"fast", "review", "session", "worker"}`.
- `src/cmd/gig/`: `role_test.go` (`shippedRoleNames`, `{"fast", "shipped", …, "who does the small stuff"}`, the help line `gig ships five roles (session, orchestrator, worker, review, fast)`), `roster_test.go` (`shippedRoles`, roster row `"fast           claude   sonnet   medium   claude   built-in\n"`), `who_test.go`, `launch_test.go`, `shorthand_test.go` (`gig fast` == `gig start fast`), `complete_test.go`, `main_test.go` (run help: `gig run fast "summarise the diff"`, `echo "summarise the diff" | gig run fast`, README examples `gig run fast "fix the typo"`, `echo "fix the typo" | gig run fast`), `names_test.go`, `preset_doc_test.go`, `preset_field_test.go`, `preset_resolve_test.go`, `preset_test.go` (shipped preset descriptions `…; worker, review and fast on Codex` / `… on Kimi`), `doctor_test.go`.
- `names_test.go:100` currently asserts `gig who quikc` → `did you mean "quick"?`. Replace with a `fast` near miss, e.g. `gig who fsat` → `unknown role "fsat"; did you mean "fast"?` (exit 2).

New tests that state the "`quick` is no longer a role" contract (these must fail before the code change):

```text
gig quick            -> exit 2, stderr `gig: unknown command "quick" for "gig"` (no "did you mean" clause), stdout empty
gig quick --json     -> exit 2, stdout carries the schema-1 `usage` error envelope
gig who quick --json -> exit 0, resolves with worker fallbacks, `registered: false`,
                        warning `role "quick" is not registered; resolving it as a worker` (stderr `warning: …` and in `warnings`)
gig role ls          -> lists fast fifth (shipped, gig, "who does the small stuff"); no `quick` row
gig who --all / bare gig roster -> fifth row is `fast`
```

And for no-collision: a test (or table case) that `fast` gets no suggestion when typed exactly and that near misses of commands still suggest the command (existing coverage likely suffices; add a case only if none pins it).

### Code and shipped data

- `src/internal/roles/roles.go`: `Quick = "quick" // who does the small stuff` becomes `Fast = "fast" // who does the small stuff`; `Shipped = []string{Session, Orchestrator, Worker, Review, Fast}`. Rename every Go reference to `roles.Quick` (grep for `Quick`).
- `src/internal/roles/registry.go`: `shippedAbout` key `Fast: "who does the small stuff"`.
- Shipped CLI definitions: `src/internal/clis/shipped/claude.yaml` (`fast: { model: sonnet, effort: medium }`), `codex.yaml` (`fast: { model: gpt-5.6-luna, effort: low }`), `agy.yaml` (`fast: { model: gemini-3.6-flash-low }`). Same values, new key. `kimi.yaml` has no entry; leave it.
- Shipped presets: `src/internal/presets/shipped/claude-codex.yaml` description `Session and orchestrator on Claude Code; worker, review and fast on Codex`; `claude-kimi.yaml` `… worker, review and fast on Kimi`. Role assignments are unchanged (they assign `session` and `worker` only).
- Resolver fallback (`src/internal/resolve/`): fallback role for `fast` is `worker` — if fallback is keyed on the name or `roles.Quick`, rename; behavior unchanged.
- Near-miss candidates (`src/cmd/gig/lookup.go` `roleSuggestionCandidates`) sort shipped roles alphabetically, so the order becomes `fast`, `orchestrator`, `review`, `session`, `worker` (was `orchestrator`, `quick`, `review`, `session`, `worker`). This follows automatically from `roles.Shipped`.
- Help text: `src/cmd/gig/role.go:26` Long (`… worker, review, fast) for resolution …`); `src/cmd/gig/run.go:50-51` examples (`gig run fast "summarise the diff"`, `echo "summarise the diff" | gig run fast`); `src/cmd/gig/who.go:43` (`gig who fast --model sonnet --effort low --json`). Roster, menu and completion take role names from `roles.Shipped`/registry; fix any hardcoded `quick`.
- No alias, no deprecated spelling, no migration code, no special-casing of the string `quick` anywhere.

### Docs

- `README.md:35-37` (`Shipped roles are session, orchestrator, worker, review and fast … while review and fast follow the worker's CLI`), `README.md:135-136` (`gig run fast "fix the typo"`, `echo "fix the typo" | gig run fast`).
- `docs/site/skill.md:52,57` (`` `fast` (small stuff) ``; `` `review`, `fast` and other role names use the `worker` fallback ``), then run `just sync-skill` so `src/cmd/gig/skill.md` matches (a test enforces equality).
- Before changing help, README or `docs/site/`, check against the toolkit standards (`shll standards`) per the constitution's Toolkit Standards section.
- `fab/project/context.md`: the Roles bullet becomes `five shipped (session, orchestrator, worker, review, fast)` (it currently says "four" and omits orchestrator — fix both); the layout comment `roles/  # the four shipped roles…` becomes `the five shipped roles`.
- `docs/specs/index.md`: the gig Default Roles row says "worker-derived `review` and `quick`"; append "The 2026-12-04 amendment renames `quick` to `fast`." (the row describes the page; keep its other text).

### Constitution IV amendment

`fab/project/constitution.md` Principle IV: `` `gig` ships five roles (`session`, `orchestrator`, `worker`, `review`, `fast`) and lets callers register more. `` Governance line: `**Version**: 1.3.0 | **Ratified**: 2026-12-01 | **Last Amended**: 2026-12-04` (MINOR bump, matching the 1.1.0 → 1.2.0 bump used when `orchestrator` was added).

### History documents: dated amendment notes only (do not rewrite)

- `docs/wiki/gig-default-roles.html`: leave the tables as they are. Under "How fab and hexokit map onto it" (after the existing `<p class="why"><time datetime="2026-12-03">2026-12-03</time> — …orchestrator…</p>`), add in the same style:

  ```html
  <p class="why"><time datetime="2026-12-04">2026-12-04</time> — The shipped role <code>quick</code> is renamed <code>fast</code>, fab's original name for it. Its meaning, place and worker fallback are unchanged; fab maps <code>ship</code> to <code>fast</code>. gig, fab-kit and hexokit release together, so there is no alias and <code>quick</code> is no longer a role.</p>
  ```

- `fab/plans/sahil/26-12-03-gig-quality-of-life.md` Non-goals, the bullet "Role aliases such as `fast` for `quick`…": keep it and append a dated note, e.g. `*Amended 2026-12-04:* the role itself was renamed `quick` → `fast` (no alias), which settles the `gig fast` wish; role aliases remain a non-goal.` Optionally the same short note on the Decisions-table row "Not in this plan | Role aliases (`fast` for `quick`) …" — one note is enough if it is adjacent.
- Do NOT edit other wiki pages (`gig-contract-options.html`, `gig-menu-study.html`, `gig-usability-study.html`), other plans, archived `fab/changes/*` intakes, or `docs/memory/*/log.md` entries: they are history.

### Memory (at hydrate)

`docs/memory/` is present truth, so hydrate rewrites `quick` → `fast` in the requirement files listed under Affected Memory (roles order, candidate order now `fast, orchestrator, review, session, worker`, preset descriptions, the CLI table column header, the `gig who fast` examples and run-help example), and records the rename decision (no alias, coordinated release) in roles-and-resolver Design Decisions.

### PR (prepare only; never merge, never release)

PR body must:

- State plainly: **Breaking contract change** — the shipped role `quick` is now `fast`; `quick` is no longer a role (`gig quick` exits 2 as an unknown command; `gig who quick` resolves as an unregistered role with worker fallbacks and a warning; JSON consumers see role `fast`).
- Say there is no alias and no migration, because gig, fab-kit and hexokit release together.
- Tell users to rename `quick:` to `fast:` in their own presets, and state the actual behavior honestly: `gig doctor` and preset reads do **not** flag it (a leftover `quick:` key is silently not applied, so `fast` falls back to the worker's settings), while any `gig preset set|unset|put` on that preset exits 1 with `roles.quick: "quick" is not a known role (known: session, orchestrator, worker, review, fast)` until the key is renamed. Also: a tool that registered a role named `fast` in `roles.d` now gets a "shipped role; ignored" warning.
- Cross-link the companion PRs near the end: `gh pr list --repo sahil87/fab-kit --search fast` and `gh pr list --repo sahil87/hexokit --search fast` (best effort; if none found, say they are being opened in parallel).

## Affected Memory

- `resolution/roles-and-resolver`: (modify) shipped role list and order (`fast` fifth), `fast` as a kind of worker, near-miss candidate order `fast, orchestrator, review, session, worker`, worker fallback list, `gig who fast` example rows, design decision for the rename
- `resolution/role-registration`: (modify) known-role diagnostic list and the shipped-roles table row `fast | who does the small stuff`
- `resolution/presets`: (modify) shipped preset descriptions, preset/role table column, known-role diagnostic
- `resolution/agent-cli-definitions`: (modify) the per-CLI roles table column `fast`
- `resolution/context-hooks`: (modify) roster role order
- `cli/commands`: (modify) `gig who --all` order, `gig role` help role list, completion registry order, `gig run` help first example `gig run fast "summarise the diff"`, the `gig run fast --cli …` scenario

## Impact

- **Code**: `src/internal/roles`, `src/internal/clis/shipped/*.yaml`, `src/internal/presets/shipped/*.yaml`, `src/cmd/gig/{role,run,who}.go`, plus any hardcoded `quick` found by `git grep -nw quick -- src`. Roster, menu, completion and near-miss candidates follow `roles.Shipped`.
- **Tests**: ~30 test files across `src/cmd/gig` and `src/internal/*` (list above).
- **Contract (breaking)**: role name in `gig who --json`, `gig role ls --json`, roster, presets, completion; shipped CLI definition keys; shipped preset descriptions. Consumers fab-kit (stage `ship` → `fast`) and hexokit change in companion PRs released together.
- **Docs**: README, `docs/site/skill.md` + embedded copy, `fab/project/constitution.md` (1.3.0), `fab/project/context.md`, `docs/specs/index.md`, amendment notes in one wiki page and one plan.
- **Acceptance check**: after the change, `git grep -niw quick -- src README.md docs/site` returns nothing (every current hit in those paths is the role); `just test` passes; the history shows the tests commit before the code commit.

## Open Questions

- None blocking. The PR body's companion links depend on the other repos' PRs existing at the time; best effort.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Hard rename `quick` → `fast`: no alias, no deprecated spelling, no migration, no special-casing of `quick` | User stated explicitly; coordinated release of all three repos | S:98 R:70 A:95 D:98 |
| 2 | Certain | Role keeps description "who does the small stuff", fifth position, worker fallback; shipped CLI model/effort values unchanged | User stated explicitly | S:98 R:85 A:95 D:98 |
| 3 | Certain | Tests committed first in their own commit, failing, then the code commit | Constitution IX and user instruction | S:95 R:80 A:98 D:95 |
| 4 | Certain | `fast` creates no near-miss collision; `quick` gets no suggestion after the rename | Computed with `suggest.Distance` at intake: `fast` ≥3 from all commands/roles (limit 1) | S:90 R:90 A:95 D:95 |
| 5 | Certain | English "quick" (quick-launch, quick-picks, "a quick summary") untouched; every current `quick` in `src/`, README and `docs/site/` is the role | User instruction; intake grep showed only role uses in those paths | S:95 R:90 A:90 D:90 |
| 6 | Confident | Constitution bump is MINOR to 1.3.0, Last Amended 2026-12-04 | Mirrors the 1.1.0 → 1.2.0 bump when `orchestrator` was added; principle substance unchanged | S:70 R:90 A:75 D:65 |
| 7 | Confident | Amendment notes only in `gig-default-roles.html` (same `<p class="why"><time>` style) and the QoL plan's alias non-goal; other wiki pages, plans, archived changes and memory logs left as history | User named exactly these two; the wiki already uses that dated-note style | S:85 R:90 A:80 D:75 |
| 8 | Confident | PR body tells users to rename `quick:` → `fast:` even though doctor does not flag it, and states the real behavior (reads silently ignore the key; preset writes exit 1 until renamed) | User's condition ("if doctor flags…") is false, but the write refusal makes the instruction necessary; reporting behavior faithfully is the safe reading | S:65 R:90 A:80 D:65 |
| 9 | Confident | Also update present-truth project docs: `fab/project/context.md` (role list, fixing its stale "four") and the `docs/specs/index.md` wiki row | These are current descriptions, not history; small and reversible | S:60 R:95 A:80 D:75 |
| 10 | Confident | `suggest_test.go` distance fixtures are converted to `fast` with equivalent properties (same distance and rune-count conditions), not left as `quick` | User said rename in tests; keeps `git grep -w quick -- src` clean; properties preserved so the metric coverage is unchanged | S:65 R:95 A:80 D:65 |
| 11 | Confident | Memory files updated at hydrate (present truth), with a roles-and-resolver design decision recording the no-alias coordinated rename | fab memory is post-implementation truth; `log.md` history untouched | S:75 R:90 A:85 D:85 |

11 assumptions (5 certain, 6 confident, 0 tentative, 0 unresolved).
