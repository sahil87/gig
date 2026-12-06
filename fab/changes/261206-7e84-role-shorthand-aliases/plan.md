# Plan: Role Shorthand Aliases

**Change**: 261206-7e84-role-shorthand-aliases
**Intake**: `intake.md`

## Requirements

### Resolution: Alias Data

#### R1: Shipped defaults and the user file
gig SHALL ship three aliases built into the binary: `quick → fast`, `research → session`, `think → session`. A user file `~/.config/gig/aliases.yaml` SHALL overlay them:

```yaml
aliases:
  quick: fast        # restate or repoint a shipped alias
  plan: orchestrator # add an alias
  think: null        # disable a shipped alias
```

A string value adds or repoints an alias. A `null` value disables the shipped alias of that name, and is ignored for a name that is not shipped. A missing file or missing config root means the shipped defaults only. Aliases are never read from `config.yaml` or a repo's `gig.yaml`.

- **GIVEN** no `aliases.yaml`
- **WHEN** the alias set is loaded
- **THEN** it holds exactly `quick → fast`, `research → session`, `think → session`

- **GIVEN** `aliases.yaml` with `aliases: { think: null, plan: orchestrator, quick: worker }`
- **WHEN** the alias set is loaded
- **THEN** it holds `plan → orchestrator`, `quick → worker`, `research → session`, and `think` is disabled

#### R2: Fail-open reading
Reading the alias file SHALL never fail a command (Constitution III). A file that does not parse, or is not a mapping with the key `aliases` whose value is a mapping, SHALL be skipped whole with the warning `skipping <path>: <reason>`, and the shipped defaults still apply. An unknown top-level key is ignored with a warning. An entry SHALL be skipped alone, with a warning, when its key fails the role name rule, or its value is neither a valid role name nor `null`.

- **GIVEN** `aliases.yaml` contains `not: [valid`
- **WHEN** `gig quick` runs
- **THEN** it still starts `fast`, and `gig alias ls` reports `skipping <path>: …` as a warning

#### R3: Precedence and effectiveness
An alias SHALL be effective only when (a) its name is not a reserved command name, (b) its name is not a known role (shipped or registered), and (c) its target is a known role. Precedence is command > known role > alias. An alias SHALL NOT point at another alias: a target that is only an alias name fails (c). Ineffective entries from the **user file** produce a warning: `aliases.yaml: "<name>" …; ignored`. Ineffective **shipped** defaults, e.g. one shadowed by a role a tool registered later, are dropped silently from the effective set and listed as shadowed by `gig alias ls`.

- **GIVEN** a tool registers the role `research`
- **WHEN** `gig research` runs
- **THEN** it starts the registered role `research`, not `session`, with no alias warning

- **GIVEN** `aliases.yaml` with `aliases: { x: quick }`
- **WHEN** aliases are loaded
- **THEN** `x` is ignored with a warning, because `quick` is not a known role

#### R4: Warnings surface only in `gig alias`
Alias read warnings SHALL be reported by the `gig alias` subcommands only, on stderr and in their envelope's `warnings`. Every other path that consults aliases (the shorthand rewrite, completion, the `who`/`start`/`run` refusal, the roster) SHALL read them silently, so a person's alias file never adds warnings to the contract commands' output.

- **GIVEN** a malformed `aliases.yaml`
- **WHEN** `gig who --json` runs
- **THEN** the envelope's `warnings` contain nothing about aliases

### CLI: Shorthand Expansion

#### R5: `gig <alias>` expands to `gig start <role>`
In `rewriteRoleArgs` (`src/cmd/gig/shorthand.go`), when the first positional token is outside the reserved set and is not a known role but is an effective alias, gig SHALL replace that token with the target role and prepend `start`, exactly as for a known role. Flags may come before or after it, and `--` passthrough is preserved. Completion requests (`__complete`, `__completeNoDesc`) apply the same replacement, with `start` inserted after the request command. The alias file is read only when the token is not reserved and is not a known role.

- **GIVEN** a fake `claude` on `PATH` and no config
- **WHEN** `gig quick -- --foo` runs
- **THEN** the agent started is the one `gig start fast -- --foo` starts

- **GIVEN** the same setup
- **WHEN** `gig -c codex think` runs
- **THEN** the argument list is rewritten to `start -c codex session`

- **GIVEN** the completion request `gig __complete quick -c ""`
- **WHEN** completion runs
- **THEN** it offers `start`'s CLI override candidates

### CLI: Contract Commands Refuse Aliases

#### R6: `who`/`start`/`run` refuse an alias name
In the shared lookup (`src/cmd/gig/lookup.go`), a role argument that is not a known role but is an effective alias SHALL be a usage error, checked before the near-miss check, preset selection, hook execution and (for `run`) reading stdin. Message: `unknown role "<alias>"; did you mean "<role>"? ("<alias>" is a gig shorthand)`, exit 2. Stdout is empty unless `--json`, which prints the schema-1 error envelope with code `usage`. Registry loading warnings are still printed first, as for the near-miss refusal. A known role never takes this path.

- **GIVEN** no config
- **WHEN** `gig who quick` runs
- **THEN** exit 2, stderr `gig: unknown role "quick"; did you mean "fast"? ("quick" is a gig shorthand)`, empty stdout

- **GIVEN** `printf x | gig run think --json`
- **WHEN** it runs
- **THEN** exit 2, a usage error envelope on stdout, and stdin is not read

### CLI: `gig alias`

#### R7: `gig alias ls [--json]`
`gig alias ls` SHALL list every shipped alias and every user entry, sorted by alias name. Human columns: `ALIAS`, `ROLE`, `SOURCE`, where `SOURCE` is `shipped`, `user`, `disabled` (a shipped alias turned off with `null`) or `shadowed` (an ineffective shipped alias). `--json` prints the schema-1 envelope whose data is an array of `{"name","role","source"}` with the same `source` values. For `disabled`, `role` is the shipped target. Ignored user entries are not listed. They appear only as warnings. Exit 0, or 1 when there is no `$HOME`.

- **GIVEN** `aliases.yaml` with `aliases: { think: null, plan: orchestrator }`
- **WHEN** `gig alias ls` runs
- **THEN** rows are `plan orchestrator user`, `quick fast shipped`, `research session shipped`, `think session disabled`

#### R8: `gig alias add <alias> <role>`
`gig alias add` SHALL validate and write `aliases.yaml` atomically (`config.AtomicWrite`) with keys sorted. Refusals write nothing:
- `<alias>` or `<role>` fails the role name rule: usage error, exit 2.
- `<alias>` is a reserved command name: exit 1, `"<alias>" is a gig command and cannot be an alias`.
- `<alias>` is a known role: exit 1, `"<alias>" is a role and cannot be an alias`.
- `<role>` is not a known role: exit 1, `"<role>" is not a known role (known: session, orchestrator, worker, review, fast[, registered…])`, with registered names appended alphabetically.

After a successful add, `<alias>` expands to `<role>`. When `<role>` equals the shipped target of `<alias>`, the user entry is removed instead of written, which re-enables a disabled shipped alias. The file is deleted when its mapping becomes empty. An add that changes nothing writes nothing (byte-identical file).

- **GIVEN** `aliases.yaml` with `aliases: { quick: null }`
- **WHEN** `gig alias add quick fast` runs
- **THEN** exit 0, `aliases.yaml` no longer exists, and `gig quick` starts `fast`

- **GIVEN** no config
- **WHEN** `gig alias add who session` runs
- **THEN** exit 1 with `gig: "who" is a gig command and cannot be an alias` and no file is written

#### R9: `gig alias rm <alias>`
`gig alias rm` SHALL make `<alias>` stop expanding. For a user-only alias it removes the entry. For a shipped alias, repointed or not, it writes `<alias>: null`. For a shipped alias that is already disabled it changes nothing and exits 0. For a name that is neither a shipped alias nor a user entry it exits 1 with `"<alias>" is not an alias`. Writes are atomic, and the file is deleted when its mapping becomes empty.

- **GIVEN** no config
- **WHEN** `gig alias rm think` runs
- **THEN** exit 0, `aliases.yaml` holds `aliases: { think: null }`, and `gig think` is an unknown command (exit 2)

#### R10: Refuse to rewrite what the reader skipped
`gig alias add` and `rm` over an existing `aliases.yaml` SHALL refuse when it cannot be parsed or when reading it produced any warning: exit 1, `cannot update <path>: <first warning>; fix or remove the file first`. Nothing is written. A missing file is an empty base.

- **GIVEN** `aliases.yaml` with an unknown top-level key
- **WHEN** `gig alias add plan orchestrator` runs
- **THEN** exit 1 with the `cannot update` message and the file's bytes are unchanged

#### R11: `alias` command conventions
`gig alias` SHALL follow the `gig role` pattern: a parent that prints help, a hidden `--json` on the parent, `usageArgs` arity checks (exit 2 on wrong arg count), `--json` on each subcommand for the schema-1 envelope (success data for `add`/`rm` is the resulting alias list, as `ls` prints it), help text with `Exit codes:`, and `Example:`. Registering the command adds `alias` to the reserved command-name set.

- **GIVEN** the built binary
- **WHEN** `gig role add alias --by fab` runs
- **THEN** exit 1, `"alias" is a gig command and cannot be registered as a role`

### CLI: Human Visibility

#### R12: Root completion offers aliases
Root first-word completion (`completeShorthandRoles`) SHALL offer the effective aliases as well as roles. Role completion for `who`/`start`/`run` (`completeRoles`) SHALL NOT offer aliases.

- **GIVEN** no config
- **WHEN** `gig __complete qu` runs
- **THEN** `quick` is among the candidates, and `gig __complete who qu` does not offer `quick`

#### R13: The human roster shows aliases
The human roster (`gig who --all` without `--json`, and bare `gig`'s non-menu roster) SHALL render each role's ROLE cell as the role followed by its effective aliases in parentheses, comma-separated and sorted, e.g. `fast (quick)` and `session (research, think)`. A role with no aliases is unchanged. The `--json` roster envelope, the interactive menu, and `gig role ls` SHALL be unchanged.

- **GIVEN** no config
- **WHEN** `gig who --all` runs
- **THEN** the `session` row's ROLE cell is `session (research, think)` and the `fast` row's is `fast (quick)`, while `gig who --all --json` role names are bare

#### R14: Help, skill and README
Root help (`main.go` Long) SHALL say that `gig <alias>` starts the aliased role and name `gig alias`. `docs/site/skill.md` SHALL document aliases and `gig alias`, mirrored to `src/cmd/gig/skill.md` via `just sync-skill`. The README `## Commands` block SHALL list `gig alias ls` / `add`. Wording SHALL conform to the toolkit help and README standards (`shll standards`).

- **GIVEN** the built binary
- **WHEN** `gig -h` runs
- **THEN** the help mentions aliases and `gig alias`

### Non-Goals

- Aliases in `who`/`start`/`run`, presets, JSON envelopes, `who --all --json`, the menu, or `gig role ls`. Tools see one vocabulary.
- Aliases carrying flags, a model or effort (Constitution VI).
- Repo-level aliases in `gig.yaml`, since a scope stores a preset name only.
- Suggesting aliases in the root unknown-command "did you mean" list. It can be added later.
- Prefix matching of role names.

### Design Decisions

#### Aliases expand only in the root shorthand
**Decision**: An alias is a word a person types after `gig`. `rewriteRoleArgs` replaces it with its role before `start` runs. `who`, `start`, `run`, JSON, presets and the menu accept roles only, and refuse an alias with a suggestion.
**Why**: The toolkit keeps one vocabulary for tools (fab, hexokit parse `fast`), while a person at a terminal can type `quick` or `think`. Refusing instead of falling back stops `gig start quick` from silently starting a worker.
**Rejected**: Resolver-level aliases, which would bring back two vocabularies in presets and JSON. Shell aliases, which bypass completion and must be set up in each shell.
*Introduced by*: 261206-7e84-role-shorthand-aliases

#### Aliases live in their own file, overlaid on shipped defaults
**Decision**: `~/.config/gig/aliases.yaml` overlays three shipped defaults. `null` disables a shipped alias. Only `gig alias add|rm` writes it.
**Why**: Constitution VI keeps `config.yaml` to a preset name. A separate registry file matches `roles.d/` and `hooks.d/`. `null` lets a person free a default word without a separate "disabled" list.
**Rejected**: An `aliases:` key in `config.yaml` (violates VI). Refusing to remove shipped aliases (the user chose disable).
*Introduced by*: 261206-7e84-role-shorthand-aliases

#### Alias warnings appear only in `gig alias`
**Decision**: Every path except `gig alias` reads aliases silently.
**Why**: Aliases are a human convenience. A broken alias file must not add warnings to the contract commands that tools parse, and shipped defaults shadowed by a later-registered role should not warn on every launch.
**Rejected**: Warning on every launch, which is noisy and leaks a personal file into tool output.
*Introduced by*: 261206-7e84-role-shorthand-aliases

## Tasks

### Phase 1: Tests first (Constitution IX — committed before implementation)

- [x] T001 Write failing unit tests for the alias set in `src/internal/aliases/aliases_test.go`: shipped defaults, overlay (add/repoint/`null` disable), fail-open reading of malformed files and bad entries, effectiveness rules (reserved name, known-role name, unknown target, alias-to-alias), user-entry warnings vs silent shipped shadowing, `Add`/`Remove` semantics (shipped-target add removes the entry, rm writes `null`, idempotent no-ops, file deleted when empty, refuse-to-rewrite) <!-- R1 -->
- [x] T002 [P] Write failing binary tests in `src/cmd/gig/alias_test.go` for `gig alias ls|add|rm` (human and `--json`, every refusal with exit code and message, file bytes unchanged on refusal, `alias` reserved for `role add`) <!-- R7 -->
- [x] T003 [P] Write failing binary tests in `src/cmd/gig/shorthand_test.go` (shorthand expansion with flags before/after, `--`, completion request rewrite, role-wins over a shipped alias) and in `src/cmd/gig/who_test.go` / `launch_test.go` (alias refusal for `who`, `start`, `run` incl. `--json` envelope and stdin not read; no alias warnings in `who --json`) <!-- R5 -->
- [x] T004 [P] Write failing tests for root completion offering aliases but `who` completion not (`src/cmd/gig/complete_test.go`), and for the roster ROLE cell (`src/internal/render/render_test.go` and/or `src/cmd/gig/roster_test.go`, human only; JSON unchanged) <!-- R12 -->
- [x] T005 Commit the failing tests on their own (message e.g. `test: role shorthand aliases (failing)`) <!-- R1 -->

### Phase 2: Core Implementation

- [x] T006 Implement `src/internal/aliases/aliases.go`: shipped defaults, `Load(root string, known func(string) bool, reserved map[string]struct{}) *Set` with `Effective`/`Lookup(name) (role, ok)`/`ByRole(role) []string`/`List()` and `Warnings`, file reading per R2–R3, `Path(root)` <!-- R1 -->
- [x] T007 Implement `Add` and `Remove` in `src/internal/aliases/aliases.go` with `config.AtomicWrite`, sorted keys, empty-file deletion and refuse-to-rewrite; validation and no-op detection run before the lock, and the re-check under the lock applies the same outcome rules (for `Remove`: an already-disabled shipped alias succeeds; a name that is neither a shipped alias nor a user entry, including one another writer removed meanwhile, exits 1 `"<alias>" is not an alias`) <!-- R8 -->
- [x] T008 Add the alias step to `rewriteRoleArgs` in `src/cmd/gig/shorthand.go` (replace the token with the role, then prepend `start`; same for completion requests) <!-- R5 -->
- [x] T009 Add the alias refusal to the shared lookup in `src/cmd/gig/lookup.go` before the near-miss check, loading aliases only when the role is unknown; update `lookupRoleHelp` <!-- R6 -->
- [x] T010 Add `src/cmd/gig/alias.go` (`aliasCmd`, `aliasLsCmd`, `aliasAddCmd`, `aliasRmCmd`) following `role.go`, plus a `render.AliasList` in `src/internal/render/render.go`; register it in `src/cmd/gig/main.go` <!-- R7 -->

### Phase 3: Integration & Edge Cases

- [x] T011 Root completion: include effective aliases in `completeShorthandRoles` in `src/cmd/gig/complete.go`, leaving `completeRoles` unchanged <!-- R12 -->
- [x] T012 Human roster: pass role → aliases into rendering so `render.Roster` (or `printRoster` in `src/cmd/gig/roster.go`) shows `role (a, b)`; keep the JSON envelope and menu unchanged <!-- R13 -->
- [x] T013 Make all tests pass (`just test`); fix any existing tests that enumerate commands or roster output (e.g. `names_test.go`, help-dump expectations) to include `alias` <!-- R11 -->

### Phase 4: Polish

- [x] T014 Update root help in `src/cmd/gig/main.go`, `docs/site/skill.md` (then `just sync-skill`), and README `## Commands`, checked against `shll standards` for help/README <!-- R14 -->
- [x] T015 Add `docs/demos/aliases.demo` showing `gig quick` (fake agent), `gig who quick` refusal, `gig alias ls/add/rm`, and `gig who --all` with aliases, matching existing `.demo` format <!-- R14 -->

## Execution Order

- T001–T004 before T005; T005 (failing-test commit) before any Phase 2 task
- T006 blocks T007–T012
- T010 blocks T013 (command registration affects reserved-name tests)

## Acceptance

### Functional Completeness

- [x] A-001 R1: With no file, the effective set is exactly `quick → fast`, `research → session`, `think → session`; the user file adds, repoints, and disables with `null`
- [x] A-002 R2: A malformed or wrongly shaped `aliases.yaml` is skipped whole with `skipping <path>: …`, and bad entries are skipped alone, never failing a command — The binary skipped the alias-node header, tagged key, YAML set, tagged document and anchored mapping. It retained all three shipped defaults in each case.
- [x] A-003 R3: Precedence is command > known role > alias; alias-to-alias and unknown-target entries are ineffective — With presets named `help` and `completion`, both regression cases exited 2 before launching the fake agent.
- [x] A-004 R4: Alias warnings appear only from `gig alias` subcommands
- [x] A-005 R5: `gig <alias> [flags] [-- args]` runs exactly as `gig start <role> [flags] [-- args]`, including in completion requests
- [x] A-006 R6: `who`/`start`/`run` with an alias exit 2 with `unknown role "<a>"; did you mean "<r>"? ("<a>" is a gig shorthand)` before presets, hooks or stdin
- [x] A-007 R7: `gig alias ls` lists shipped, user, disabled and shadowed rows sorted, in human and `--json` forms
- [x] A-008 R8: `gig alias add` validates every refusal case with the specified exit codes and messages and writes atomically — Concurrent additions preserved all 16 names in four more runs. Re-adding the shipped `quick` mapping to a fresh home created no files or directories.
- [x] A-009 R9: `gig alias rm` removes user entries, disables shipped ones with `null`, and refuses non-aliases — The same decision is applied before and after taking the lock. Two queued removals disabled a shipped alias successfully, and a second removal of a user-only alias returned the non-alias error.
- [x] A-010 R10: `add`/`rm` refuse to rewrite a file the reader skipped parts of, leaving its bytes unchanged — For all five malformed enclosing YAML shapes, both add and rm returned the listing warning, preserved the original file bytes, and created no lock file.
- [x] A-011 R11: `gig alias` follows the `gig role` command conventions, and `alias` is a reserved command name
- [x] A-012 R12: Root completion offers aliases; `who`/`start`/`run` role completion does not
- [x] A-013 R13: The human roster shows `fast (quick)` and `session (research, think)`; JSON roster and menu unchanged
- [x] A-014 R14: Root help, `docs/site/skill.md` (synced to `src/cmd/gig/skill.md`) and README document aliases

### Behavioral Correctness

- [x] A-015 R5: `gig quick`, previously an unknown command (exit 2), now starts `fast`
- [x] A-016 R6: `gig who quick`, previously a worker fallback with a warning, is now a usage error with the shorthand suggestion

### Scenario Coverage

- [x] A-017 R3: A binary test shows a registered role `research` beats the shipped alias `research` — The binary test matched the recorded argv to `start research` and distinguished it from `start session`.
- [x] A-018 R8: A binary test shows `gig alias add quick fast` after `rm quick` deletes the file and re-enables `gig quick` — The binary test ran `rm quick`, verified the null entry, ran `add quick fast`, and verified deletion and the restored launch.
- [x] A-019 R6: A binary test shows `gig run think` refuses without reading stdin — The binary test returned exit 2 with stdin held open and verified that the agent never ran.

### Edge Cases & Error Handling

- [x] A-020 R2: `$HOME` unset: `gig quick` still expands using shipped defaults (then `start` reports its own config error), and `gig alias ls` exits 1
- [x] A-021 R8: Adding an alias whose name is a reserved command, a known role, or whose target is unknown exits 1 and writes nothing
- [x] A-022 R9: `gig alias rm` of an already-disabled shipped alias exits 0 and leaves the file unchanged — Removing an already-disabled shipped alias succeeded in a read-only configuration directory, preserved the file and created no lock.
- [x] A-029 R9: Two concurrent `gig alias rm <user-only alias>` calls serialize on the lock: exactly one exits 0 and the other exits 1 with `"<alias>" is not an alias`; a binary test asserts this — The binary regression passed 12 consecutive runs. An independent check waited until both processes had opened the held lock, then observed one exit 0 and one exit 1 with `gig: "study" is not an alias`. The alias file was removed.

### Code Quality

- [x] A-023 Pattern consistency: `alias.go` and `internal/aliases` mirror `role.go` and `internal/roles/registry.go` (constructors, `emit`, `usageArgs`, atomic writes, refuse-to-rewrite)
- [x] A-024 No unnecessary duplication: Existing utilities reused (`roles.ValidName`, `reservedCommandNames`, `config.AtomicWrite`, `render.columns`, `envelope.Usage`)
- [x] A-025 Readability over cleverness: alias loading and expansion read straightforwardly, with no god functions over 50 lines — `rewriteRoleArgs` is 41 lines. It initializes the reserved commands before positional discovery and delegates target lookup.
- [x] A-026 No magic strings: the shipped alias table and the source labels (`shipped`, `user`, `disabled`, `shadowed`) are named constants or a single table
- [x] A-027 Tests first: the git history shows the failing-test commit before the implementation commit (Constitution IX) — `4e0503c` changed only tests and is the direct parent of `f59ed6b`. `TestAliasLs_ShippedDefaults` failed at the former commit and passed at the latter. — Rework commit `a3f7132` contains only tests. Four new YAML and warning tests failed at that commit and passed with the uncommitted fixes. — Rework commit `3a8b977` contains only tests. The new precedence, no-op and enclosing-YAML tests failed against the previous source snapshot and passed against the uncommitted fixes. — Rework commit `3669703` contains only the new binary test. It reproduced the two-success bug on snapshot `36c1b63` and passed with the uncommitted fix.
- [x] A-028 Thin commands: `src/cmd/gig/alias.go` parses flags and calls into `src/internal/aliases`; logic lives in `internal/` (Constitution VIII)

## Notes

- Check items as you review: `- [x]`
- All acceptance items must pass before `/fab-continue` (hydrate)
- If an item is not applicable, mark checked and prefix with **N/A**: `- [x] A-NNN **N/A**: {reason}`

## Deletion Candidates

- None — this change adds new functionality without making existing code redundant.

## Deferred Findings

- should-fix — `src/cmd/gig/alias_test.go:450–456` — The regression test waits a fixed 300 ms before unlocking. If a slow child reaches its first read after its peer finishes, even the previous implementation can produce the expected pair of exit codes. Wait for both children to reach the lock, with a bounded timeout, so the test exercises the locked recheck on every run.
- should-fix — `docs/demos/aliases-completion.tape:3` — The Linux setup completes `gig qu` correctly. On a Homebrew-only installation, the fallback looks up `brew` after scripts/demo.sh:154 has restricted PATH to the rig’s bin directory, `/usr/bin` and `/bin`. A fresh shell cannot find a standard Homebrew installation there. Resolve the completion library before narrowing PATH, or source a readable library from its installation path.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Confident | Logic lives in a new `src/internal/aliases` package taking `known` and `reserved` as inputs | One concern per package, as in `internal/roles` and `internal/hooks`; keeps `roles` unchanged | S:55 R:85 A:75 D:65 |
| 2 | Confident | `alias ls --json` data is an array of `{name, role, source}` with source ∈ shipped/user/disabled/shadowed | Mirrors `role ls` (`name` key); one enum field avoids boolean combinations | S:55 R:80 A:70 D:65 |
| 3 | Confident | Alias warnings surface only in `gig alias`; all other paths read silently | Keeps the contract commands' `warnings` free of a personal file (intake § 5 humans-only); intake left launch-path warnings open | S:50 R:85 A:70 D:60 |
| 4 | Confident | `add` with the shipped target removes the user entry instead of writing it | Keeps the file minimal and makes re-enabling a disabled default natural (intake § 4) | S:65 R:90 A:80 D:75 |
| 5 | Confident | `rm` on a repointed shipped alias writes `null` (stop expanding) rather than restoring the shipped target | "rm" means the word stops expanding; restoring the default is `add <alias> <shipped role>` | S:55 R:85 A:70 D:60 |
| 6 | Confident | `add`/`rm` success data is the resulting alias list | Gives UIs the new state in one call, consistent with "the CLI is the contract" | S:45 R:85 A:70 D:65 |
| 7 | Tentative | Aliases are not added to the root unknown-command "did you mean" candidates | Out of the agreed scope; a cheap later addition | S:40 R:90 A:60 D:50 |
| 8 | Confident | `Load`, `Add` and `Remove` take a `Roles{Known, Names}` struct instead of a bare predicate | The "not a known role" diagnostic must list shipped and registered names (R8); a bare predicate cannot produce that list | S:50 R:90 A:85 D:75 |
| 9 | Confident | Human confirmations are `saved alias "<a>" for "<r>" (<path>)` and `removed alias "<a>"` | Mirrors `role add`/`rm`; R8/R9 fix the exit codes and JSON result but not the human line | S:45 R:90 A:80 D:70 |
| 10 | Confident | `gig alias ls` reports role-registry loading warnings alongside alias warnings | The alias target check reads the registry, so an unreadable `roles.d` explains an ignored entry; one warnings channel keeps the envelope shape the same as other groups | S:40 R:85 A:75 D:65 |
| 11 | Tentative | An empty `aliases.yaml`, and `aliases:` with a null value, mean no user entries with no warning | An empty file is what a manual edit or `rm` can leave; warning on it would block `add` with nothing to fix | S:45 R:80 A:65 D:60 |
| 12 | Confident | Root completion lists roles in registry order first, then effective aliases sorted by name | Keeps the existing role order stable and appends the new words deterministically | S:50 R:85 A:80 D:65 |
| 13 | Confident | Writers take an exclusive `syscall.Flock` on the sibling `aliases.yaml.lock` for the whole read-modify-write; readers never lock | The existing export lock in `internal/chats` shows the pattern; atomic rename alone still loses a concurrent writer's update, while readers only need an intact file | S:70 R:90 A:85 D:80 |
| 14 | Confident | A second YAML document skips the whole file; a duplicate key is a reader warning that keeps the first value | A later rewrite would silently erase a second document, so the file is unsafe to rewrite; a duplicate key still yields a usable first value for `alias ls` while blocking writes | S:60 R:90 A:80 D:75 |
| 15 | Confident | Keys must be plain `!!str` scalars and values plain `!!str` or `!!null`; aliases, anchors and other typed nodes are skipped with a warning | YAML syntax must not be able to create or repoint an alias by accident (R1 says "a string value"); valid siblings still apply (fail-open) | S:65 R:90 A:85 D:80 |
| 16 | Tentative | The lock file stays in the config root after `aliases.yaml` is deleted | A lock file per writer is harmless and recreated on demand; deleting it races with another writer that already opened it | S:40 R:85 A:70 D:60 |
| 17 | Confident | No-op `add`/`rm` do all validation and no-op detection before taking the lock, then re-read and re-check under it | A no-op must create no directory, lock file or alias file (A-022, R8); the re-read stops a concurrent writer's change from being clobbered | S:65 R:90 A:85 D:80 |
| 18 | Confident | The document, its top-level keys and the `aliases` value must be plain `!!map`/`!!str` nodes without anchors or custom tags; otherwise the whole file is skipped | YAML syntax such as alias nodes, anchors and `!!set` must not be able to supply or rename aliases, and a plain mapping is the only shape the writer can safely rewrite | S:70 R:90 A:85 D:80 |
| 19 | Confident | `rewriteRoleArgs` installs Cobra's default help and completion commands before its subcommand search | Cobra installs them at Execute, after the rewrite in ordinary runs; installing them first keeps command precedence identical, so a preset named `help` or `completion` cannot turn a word into an alias | S:75 R:90 A:85 D:85 |

19 assumptions (0 certain, 15 confident, 4 tentative).
