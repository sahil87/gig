# Intake: Role Shorthand Aliases

**Change**: 261206-7e84-role-shorthand-aliases
**Created**: 2026-12-06

## Origin

Conversational, from a `/fab-discuss` session. The user's raw input:

> I really need aliases - not all the way. here's the problem. Sometimes, I want "FAST" agent to do somethine quicly. I don't have the mental bandwidth the think "fast" vs "quick" . Some thing would happen even with thinking / research agents. What I am saying is it is okay if this is done only in the "gig <shortcut>" layer and not all the way for all commands

The agent proposed a design. The user accepted each point ("1 agreed 2 ok 3 ok 4 ok"), chose role-only targets, and chose the shipped defaults `quick → fast`, `research → session` and `think → session`. Two follow-up choices were then asked and answered: removing a shipped alias **disables** it, and aliases are visible in the **human roster only**, so the menu and JSON stay unchanged.

## Why

A person at a terminal reaches for a word, not a role name: "quick" when gig's role is `fast`, or "think" and "research" when they mean `session`. Today `gig quick` is an unknown command (exit 2). `gig who quick` / `gig start quick` is worse: `quick` is not a near miss of `fast`, so it takes the **worker fallback** with a warning. That can start the wrong agent.

Change 261204-x6iy recorded this design decision in `docs/memory/resolution/roles-and-resolver.md`:

> **Rejected**: Accepting `quick` as an alias of `fast`, which would keep two vocabularies for one role.

That rejection protected the toolkit vocabulary: fab, hexokit, presets and `--json` all say `fast`. This change keeps that protection. Aliases expand **only** in the root shorthand `gig <word>`, which is the human typing layer. The contract commands (`who`, `start`, `run`), every JSON envelope, `who --all` JSON and preset validation still accept one name per role. Tools never see an alias. The design decision is rewritten to say this, not deleted.

Alternatives considered:
- **Shell aliases** (`alias quick='gig fast'`): work with no code, but bypass gig's completion and have to be set up separately in each shell.
- **Aliases everywhere** (resolver-level): this would bring back the two-vocabulary problem in presets and JSON. Rejected.
- **Prefix matching** (`gig f` → `fast`): solves typos, not synonyms. Not the problem here.
- **Aliases carrying flags** (`think → session -e high`): rejected by the user. An alias with flags would be a saved per-role setting, which Constitution VI forbids outside presets. Targets are role names only.

## What Changes

### 1. Alias data: shipped defaults plus the user file

Shipped defaults are built into the binary:

| Alias | Role |
|---|---|
| `quick` | `fast` |
| `research` | `session` |
| `think` | `session` |

User file `~/.config/gig/aliases.yaml` sits next to `roles.d/` and `hooks.d/`. It is **not** `config.yaml`, because Constitution VI says the user's config stores a preset name and nothing else:

```yaml
aliases:
  quick: fast        # repoint or restate a shipped alias
  plan: orchestrator # add a new alias
  think: null        # disable a shipped alias
```

Effective set = shipped defaults, overlaid by the user file. A string value adds or repoints the alias. A `null` value disables a shipped alias. A missing file means the shipped defaults only.

Put the logic in a new `src/internal/aliases` package, or inside `src/internal/roles` if that fits better (decided at plan time). It provides `Load(root, registry) → (*Set, warnings)`, `Add` and `Remove`. Writes use `config.AtomicWrite`, and keys are sorted when written.

**Fail-open reading (Constitution III)**:
- A file that doesn't parse, or isn't a mapping with key `aliases`, is skipped whole with a warning: `skipping <path>: …`. The shipped defaults still apply.
- An entry is skipped alone, with a warning, when its key fails the role name rule `^[A-Za-z0-9_][A-Za-z0-9_-]{0,63}$`, or when its value is neither a valid role name nor `null`.
- An alias whose **target is not a known role** (shipped or registered) is skipped with a warning.
- An alias whose **name is a known role** is ignored, because the role wins. Same for an alias whose name is a reserved command name, because the command wins.
- No chains: the target must be a role. An alias pointing at another alias name that isn't also a known role fails the "target is a known role" check.

Shipped defaults should not warn on every launch when a registered role later shadows them (e.g. a tool registers `research`). Plan time decides exactly which shadowing cases warn on the launch path and which only appear in `gig alias ls`.

### 2. Shorthand expansion in `rewriteRoleArgs`

`src/cmd/gig/shorthand.go:30` `rewriteRoleArgs` currently does this: find the first positional token (`unknownCommand`), skip reserved command names, load the role registry, and if `registry.Known(name)`, put `start` in front.

New step: when the token is **not** a known role but **is** an effective alias, replace that token with the target role, then put `start` in front. So:

```
gig quick                    → gig start fast
gig think -m opus -- --foo   → gig start session -m opus -- --foo
gig -c codex research        → gig start -c codex session
```

The alias file is loaded only when the token is outside the reserved set and is not a known role. Order of precedence: command > known role > alias. Completion requests (`__complete`, `__completeNoDesc`) apply the same replacement, so `gig __complete quick -c ""` completes `start`'s CLI override.

Error messages after expansion come from `start` and name the real role. `--json` detection in the raw arguments is unchanged.

### 3. `who` / `start` / `run` refuse an alias name

In the shared lookup (`src/cmd/gig/lookup.go`), before the near-miss check and before preset selection or hook execution, a role argument that is not a known role but is an effective alias is a usage error:

```
gig: unknown role "quick"; did you mean "fast"? ("quick" is a gig shorthand)
```

Exit 2. Stdout is empty unless `--json`, in which case the schema-1 error envelope with code `usage` goes to stdout. Registry and alias loading warnings go to stderr first, as for the near-miss refusal. `run` returns before reading stdin. This means an alias never falls through to the worker fallback. A known role with the same name as an alias resolves as the role (role wins).

### 4. `gig alias ls|add|rm` (Constitution II: a validated write command)

New `aliasCmd()` constructor in `src/cmd/gig/alias.go`, registered in `main.go`. It follows the `gig role` pattern: a parent that prints help, a hidden `--json` on the parent, and exit codes 0 / 1 / 2. Adding the command means `alias` joins the reserved command-name set automatically.

- `gig alias ls [--json]` lists the effective aliases plus disabled shipped ones, sorted by alias name. Human columns: `ALIAS`, `ROLE`, `SOURCE`, where `SOURCE` is `shipped`, `user`, or `user (disabled)` / similar. JSON: schema-1 envelope with an array of `{alias, role, source, disabled}`. The exact field names are decided at plan time, consistent with `gig role ls --json`. Read warnings go to stderr and into the envelope's `warnings`.
- `gig alias add <alias> <role>` writes `aliases.yaml`. It validates and **refuses with exit 1, writing nothing**, when:
  - `<alias>` or `<role>` fails the name rule (usage error, exit 2)
  - `<alias>` is a reserved command name: `"<alias>" is a gig command and cannot be an alias`
  - `<alias>` is a known role: `"<alias>" is a role and cannot be an alias`
  - `<role>` is not a known role. The message lists the known roles, like the preset-write diagnostic: `session, orchestrator, worker, review, fast` plus registered names alphabetically.
  Re-adding the same mapping writes nothing. Adding a shipped alias with its shipped target removes any `null` override, which re-enables it.
- `gig alias rm <alias>`: for a user-added alias, removes the entry, and deletes the file when it becomes empty. For a shipped alias, writes `<alias>: null` to disable it. For a name that is neither, exit 1: `"<alias>" is not an alias`.
- Same rule as `roles.Add`, "refuse to rewrite what the reader skipped": `add`/`rm` over a file that can't be parsed or that produced read warnings exit 1 with `cannot update <path>: <first warning>; fix or remove the file first`, and nothing is written.

### 5. Visibility: humans only

- **Tab completion**: root first-word completion (`completeShorthandRoles` in `src/cmd/gig/complete.go`) also offers effective aliases. Contract-command role completion (`completeRoles` for `who`/`start`/`run`) does **not** offer aliases.
- **Human roster** (`gig who --all` and the bare-`gig` non-menu roster): the ROLE cell shows the role followed by its effective aliases in parentheses, sorted alphabetically, e.g. `fast (quick)` and `session (research, think)`. Column padding follows the existing `columns` helper.
- **Unchanged**: the `who --all --json` envelope, the interactive role menu (so no VHS evidence is needed), `gig role ls`, `help-dump` beyond the new command, and preset validation.
- Root help (`main.go` Long) and the roster hint mention that `gig <alias>` expands an alias. Wording is checked against the toolkit standards for help output (`shll standards`).

### 6. Docs and evidence

- `docs/site/skill.md`: document aliases and `gig alias`, then `just sync-skill` to update `src/cmd/gig/skill.md`.
- README / `docs/site/` are updated where they list commands, per the toolkit standards.
- PR evidence: a `docs/demos/aliases.demo` transcript run with `just demo aliases --before`, showing `gig quick` → start fast (fake agent), `gig who quick` refusal, `gig alias ls/add/rm`, and the roster with aliases.

### 7. Tests first (Constitution IX)

Failing binary-level tests go in their own commit before the implementation. They cover: shorthand expansion (with flags before or after, `--`, completion requests), the `who/start/run` refusal text, exit code and JSON envelope, each `alias add/rm` refusal, disabling and re-enabling a shipped alias, fail-open reading of a malformed `aliases.yaml`, role-wins and command-wins precedence, roster rendering, and completion offering aliases only at the root.

## Affected Memory

- `cli/commands`: (modify) role shorthand requirement covers aliases; `who/start/run` alias refusal; new `gig alias ls|add|rm` requirement; root completion offers aliases; human roster ROLE cell shows aliases
- `resolution/role-aliases`: (new) alias file format, shipped defaults, overlay and `null` disable, fail-open reading, precedence (command > role > alias), no chains, write refusals
- `resolution/roles-and-resolver`: (modify) rewrite the design decision "The small-stuff role is `fast`, with one name only" to explain the reversal: the contract vocabulary stays single, and aliases are a shorthand-only typing convenience. Update the unknown-roles requirement for the alias refusal.
- `resolution/role-registration`: (modify) the reserved command-name set now includes `alias`. Note how registering a role that shadows an alias behaves.
- `cli/json-envelope`: (modify) `gig alias ls --json` shape

## Impact

- `src/cmd/gig/shorthand.go` (rewrite step), `lookup.go` (refusal), `complete.go` (root completion), `roster.go` / `src/internal/render` (ROLE cell), `main.go` (register `aliasCmd`, help text), new `alias.go` plus tests.
- New `src/internal/aliases` (or an extension to `src/internal/roles`).
- `docs/site/skill.md`, `src/cmd/gig/skill.md`, `docs/demos/aliases.demo`.
- Consumers (fab-kit, hexokit) are unaffected: they call contract commands and parse JSON, and neither changes.
- Constitution: no amendment expected. `aliases.yaml` is a registry like `roles.d/`/`hooks.d/`, not a scope (VI). Aliases hold no per-role settings, and the contract stays one-vocabulary (II, IV).

## Open Questions

- Exact JSON field names for `gig alias ls --json`, and the human `SOURCE` label for a disabled shipped alias. Plan time, following `gig role ls`.
- Package placement: new `internal/aliases` vs. extending `internal/roles`.
- Which shadowing cases (an alias shadowed by a later-registered role or by a new command) warn on the launch path vs. only in `gig alias ls`.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Aliases expand only in the root `gig <word>` shorthand; contract commands, JSON and preset validation stay single-vocabulary | Discussed — user asked for exactly this ("only in the gig <shortcut> layer") | S:95 R:80 A:90 D:95 |
| 2 | Certain | `who`/`start`/`run` refuse an alias with exit 2 and `did you mean "<role>"? ("<alias>" is a gig shorthand)` before preset selection or hooks | Discussed — user agreed (point 1) | S:90 R:85 A:90 D:90 |
| 3 | Certain | Aliases live in `~/.config/gig/aliases.yaml`, not `config.yaml`, edited by `gig alias` ls, add and rm | Discussed — user agreed (point 2); Constitution VI and II | S:90 R:70 A:90 D:90 |
| 4 | Certain | Shipped defaults: `quick → fast`, `research → session`, `think → session` | Discussed — user chose these explicitly | S:95 R:90 A:95 D:95 |
| 5 | Certain | Alias targets are role names only, with no flags, model or effort | Discussed — user chose role-only; Constitution VI | S:95 R:75 A:90 D:95 |
| 6 | Certain | Precedence is command > known role > alias; no alias chains; an alias to an unknown role is skipped with a warning | Discussed — user agreed (point 3); Constitution III | S:85 R:80 A:85 D:85 |
| 7 | Certain | `gig alias rm` on a shipped alias writes `<alias>: null` to disable it; `add` re-enables it | Asked — user chose "Disable it" | S:90 R:85 A:85 D:90 |
| 8 | Certain | Aliases are visible in root Tab completion and in the human roster ROLE cell (`fast (quick)`); menu and JSON unchanged | Asked — user chose "Human roster only"; completion agreed in point 4 | S:90 R:85 A:85 D:90 |
| 9 | Certain | The 261204-x6iy design decision is rewritten to explain the reversal, not deleted | Discussed — reversal rationale agreed | S:85 R:90 A:90 D:90 |
| 10 | Confident | `alias add/rm` mirror `roles.Add`/`Remove`: atomic writes, idempotent re-add, refuse to rewrite a file the reader skipped parts of | Established pattern in `internal/roles/registry.go` | S:60 R:85 A:85 D:80 |
| 11 | Confident | Evidence is a `docs/demos/aliases.demo` transcript via `just demo aliases --before`; no VHS since the menu is unchanged | Constitution § PR Evidence and context.md evidence table | S:70 R:90 A:90 D:85 |
| 12 | Confident | Shadowing of shipped aliases by later-registered roles warns only in `gig alias ls`, not on every launch | Avoids launch-path noise from defaults the user never wrote; the alternative of always warning is reasonable | S:40 R:85 A:55 D:50 |
| 13 | Confident | Logic lives in a new `src/internal/aliases` package | Matches one-concern-per-package layout; extending `internal/roles` is also plausible | S:35 R:85 A:60 D:55 |

13 assumptions (10 certain, 3 confident, 0 tentative, 0 unresolved).
