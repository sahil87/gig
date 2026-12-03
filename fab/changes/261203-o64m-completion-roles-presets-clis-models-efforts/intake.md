# Intake: Completion of roles, presets, CLIs, models, efforts and fields

**Change**: 261203-o64m-completion-roles-presets-clis-models-efforts
**Created**: 2026-12-03

## Origin

> Execute step U5 (Completion of roles, presets, CLIs, models, efforts and fields) of the plan at
> /home/sahil/code/sahil87/gig/fab/plans/sahil/26-12-03-gig-quality-of-life.md. Read the whole plan
> first (Decisions and Rules bind you), then implement only the U5 Brief.

One-shot `/fab-new` from the operator's queue. There was no prior conversation. The plan
(`fab/plans/sahil/26-12-03-gig-quality-of-life.md` on gig's `main`, commit `f06714c`) is the source:
its "Decisions" table is closed, its "Reference: the contracts" section is the specification the
tests are written from, and its "Rules for the operator" bind this change. This intake covers
**step U5 only**. U1 to U4 (the roster, near-miss names, the role shorthand, short flags and the
`run` prompt argument) are already on this branch's base
(`261203-hgnh-short-flags-run-prompt-argument`). U6 to U9 (effort checks, `gig doctor`, bounded
`gig models`, `gig preset edit`) and D1 (docs catch-up) are other changes.

The plan left one decision open for U5: whether completion is enabled by documenting
`gig completion <shell>` or through a toolkit `shell-init` command, with the recommendation
"whatever `shll standards shell-init` asks of a tool that ships completions". It was resolved at
this intake by reading the standard and shll's roster (section 8): **document
`gig completion <shell>`; add no `shell-init` command.**

Every "today" statement below was reproduced on 2026-12-03 against a build of this branch with
`$HOME` pointed at an empty temporary directory.

## Why

The plan's problem 3: "Everything is long-hand. … no completion of roles, presets or model ids such
as `openrouter/moonshotai/kimi-k3.1-pro`". gig already ships cobra's `gig completion <shell>`
command, but the scripts it prints complete only command names and flag names. Every name a person
actually types is left to memory:

```
$ gig __complete who ""                 # the role
:0
$ gig __complete who --preset ""        # the preset
:0
$ gig __complete who -c ""              # the CLI
:0
$ gig __complete preset show ""
:0
$ gig __complete review --cli ""        # the U3 shorthand
[Debug] [Error] Error while parsing flags from args [review --cli]: unknown flag: --cli
:0
```

`:0` is cobra's default directive, so the shell falls back to offering file names in each of these
positions, which is wrong for all of them. A preset such as `fable-codex-kimi`, a registered role, a
user CLI and a model id with two slashes in it are exactly the names that are slow to type and easy
to get wrong, and U2 made a wrong role name a usage error. If this is not done, the short flags and
shorthand of U3 and U4 save keystrokes on the fixed words and none on the variable ones.

The approach is the one the Brief names: cobra's `ValidArgsFunction` and
`RegisterFlagCompletionFunc`, with candidates from the loaders the commands already use. No new
dependency, no new command, and the completion script is still cobra's.

## What Changes

### 1. The completion contract (the plan's Reference, "Completion")

`gig completion <shell>` scripts complete names, not only commands and flags. The shell asks the
binary through cobra's hidden request command, `gig __complete <words…> <word being completed>`,
which prints one candidate per line, then `:<directive>`. That request command is what the tests
drive.

| Position | Offers | Source, in the order gig prints it |
|---|---|---|
| root, first word | commands, then known roles | cobra's own command list (unchanged, `help` and `completion` included, hidden commands not), then `roles.Registry.List()` order: the shipped roles in shipped order (`session`, `orchestrator`, `worker`, `review`, `quick`), then registered roles by name. A role whose name is a root command name (the reserved set from `reservedCommandNames`) is left out: the command wins there and the shorthand does not apply |
| `who`, `start`, `run` first positional | known roles | the same registry order |
| `--preset`, `-p` | effective preset names (what `gig preset ls` lists) | `presets.Set.Names()` for the working directory: user, repo and shipped, sorted |
| `--cli`, `-c`; `clis show <name>`; `models [cli]` | CLI names | `clis.Set.Names()`, shipped and user, sorted |
| `--model`, `-m` | the models in the CLI's definition, plus the cached models for that CLI when a cache entry exists; the CLI is `--cli` when given, else every CLI | see section 3 |
| `--effort`, `-e` | `can.effort` of the `--cli` CLI when given, else the union across CLIs | the definition's listed order; the union walks CLIs in name order and keeps the first appearance of each effort |
| `preset show`, `use`, `cp` first argument | effective preset names | as `--preset` |
| `preset set`, `unset`, `mv`, `rm` first argument | user preset names | the usable presets whose source is the user's (`~/.config/gig/presets/`), sorted. No shipped and no repo-only name |
| `preset set`, `unset` second argument | `description`, `extends`, and `<role>.cli`, `<role>.model`, `<role>.effort` for each known role | `description`, `extends`, then for each role in registry order its `.cli`, `.model`, `.effort` |
| `hook rm <name>` | hook names | `hooks.Load(root).Hooks`, name order (the order they run). Loading reads the registrations; it never runs one |
| `role rm <name>` | registered role names | `roles.Registry.RegisteredNames()`, sorted. No shipped role |

The plan's table also lists `preset edit`. That command is U9's and does not exist yet, so this
change wires the four that do (`set`, `unset`, `mv`, `rm`) through one reusable function that U9
puts on `edit`.

Rules that hold for every row:

- **Completion never runs a hook, never runs discovery and never writes.** It reads the model cache
  but does not refresh it. It never calls `resolve.Resolve` (which is what runs hooks) and never
  calls `models.Lookup` (which is what discovers and writes the cache).
- **Any failure completes nothing and prints nothing.** When a loader returns an error (no `$HOME`,
  the working directory cannot be read, a definitions load error), the function returns no
  candidates with `ShellCompDirectiveNoFileComp`, gig exits 0, and gig writes nothing of its own to
  stderr: no `gig: …` line and no `warning: …` line. cobra's own `Completion ended with directive:
  …` line on stderr is cobra's and stays (the shell scripts discard stderr).
- **Loader warnings are never printed during completion.** A skipped broken user file is a warning
  for the real commands; in completion the valid entries still complete and the warning is dropped.
- **Names only.** A candidate is the bare name with no tab-separated description. cobra keeps
  describing its own commands at the root as it does today.
- **Prefix filter in gig.** Each function returns only the candidates that start with the word
  being completed, so the `__complete` output is exact for a partial word
  (`gig __complete who re` prints `review`, plus a registered `reviews` if there is one).
- **No file names.** Every position in the table ends with `ShellCompDirectiveNoFileComp` (`:4`),
  with or without candidates.
- **Flag spellings.** Flag values complete in the forms cobra's completion recognises: `--cli <TAB>`,
  `--cli=<TAB>` and `-c <TAB>`. `--model` and `--effort` read `--cli` from wherever it is on the
  command line, in either spelling. An unknown `--cli` value offers nothing.
- **`--model` and `--effort` without `--cli` use every CLI**, as the table says. They do not resolve
  the role to find its CLI: resolving is what runs hooks.

### 2. Positions the table does not list

- In a command this change gives a `ValidArgsFunction` (`who`, `start`, `run`, `clis show`,
  `models`, `preset show|use|cp|set|unset|mv|rm`, `hook rm`, `role rm`, and the root), a positional
  the table does not list offers nothing and no file names: a second word after the role on `who`
  and `start`, the prompt on `run`, the new name on `preset cp` and `mv`, the value on `preset set`,
  a second word at the root after an unknown first word. `gig who --all <TAB>` offers nothing (a
  role with `--all` is a usage error).
- After `--` on `start` and `run` the words belong to the agent, so the directive stays cobra's
  default (`:0`, file names), as today.
- Commands the table does not mention (`preset ls`, `preset put`, `role ls`, `role add`, `hook ls`,
  `hook add`, `clis`, `skill`, `update`) are not touched and complete as they do today. Flag-name
  completion (`gig who --<TAB>`) is cobra's and unchanged.
- `--by` on `role rm`, the value of `preset set <name> <role>.cli` and similar are not in the table
  and are not added here.

### 3. Model candidates read the cache without refreshing it

`internal/models` gains one exported read-only function (name at plan time, for example
`models.Known(def *clis.Definition) []Row`) that returns the rows `gig models <cli>` would list from
what is already on disk:

- When the definition has a `discover` key and a readable schema-1 cache entry for that CLI exists
  whose discover spec matches the definition's (`Entry.sameSpec`, the rule the stale-cache path
  already uses), the result is `Merge(entry.found(), def)`: the cached rows, the definition's models
  not among them, and the cached default id. **The entry's age is not checked**: an entry older than
  the 24-hour TTL still completes.
- Otherwise (no `discover` key, no entry, a corrupt entry, an entry written for another spec, no
  usable state directory) the result is `Merge(Found{}, def)`: the distinct models named in the
  definition's `roles`, sorted.
- It never runs a reader or a discovery command, never writes or rewrites an entry, and returns no
  warnings. A cache problem is silent here: the definition's models still complete.

The `--model` completion offers the row ids. With `--cli X` it is that CLI's ids in the order
`gig models X` lists them. Without `--cli` it is every CLI in name order, each CLI's ids in that
order, a repeated id kept once at its first appearance.

Example, empty config, no cache, `--cli codex`: `gpt-5.6-luna`, `gpt-5.6-sol`, `gpt-6-astra` (the
shipped definition's role models, sorted). With a cache entry for codex holding `fake-codex` and a
`fetched_at` in 2020, `fake-codex` is offered too and the fake `codex` binary has not run.

The package comment of `internal/models` says only `gig models` uses it; it gains completion as a
second, read-only user. `who`, `start` and `run` still never read the cache when they resolve.

### 4. Completion follows the role shorthand

`gig <role> [flags]` is `gig start <role> [flags]` (U3), so its flags complete the same way:
`gig review -c <TAB>` offers CLI names and `gig review --<TAB>` offers `start`'s flags. Today
`gig __complete review --cli ""` fails to parse `--cli` on the root and offers nothing.

`rewriteRoleArgs` in `src/cmd/gig/shorthand.go` already runs before cobra for every invocation and
already treats `__complete` and `__completeNoDesc` as commands. It learns one more case: when the
first raw argument is one of those two, the shorthand rule is applied to the words between it and
the **last** word, and `start` is inserted after the request command when their first positional is
a known role that is not a command name. The last word is the one being completed and is never
taken as the role:

| Shell line | Request | Treated as |
|---|---|---|
| `gig review -c <TAB>` | `__complete review -c ""` | `__complete start review -c ""` → CLI names |
| `gig review <TAB>` | `__complete review ""` | `__complete start review ""` → nothing (the role is given) |
| `gig rev<TAB>` | `__complete rev` | unchanged → `review` |
| `gig review<TAB>` | `__complete review` | unchanged → `review` (and any command or role with that prefix) |
| `gig models <TAB>` with a `roles.d` role named `models` | `__complete models ""` | unchanged: the command wins |
| `gig sesion -c <TAB>` | `__complete sesion -c ""` | unchanged → nothing, no error text |

The registry load here is the existing fail-open one: no `$HOME` or an unreadable `roles.d` leaves
the shipped roles, and the flag's completion function then finds no config root and offers nothing.

### 5. Where the functions live

- A new file `src/cmd/gig/complete.go` holds the completion functions: thin wrappers that call the
  loaders (`config.Root`, `roles.Load`, `clis.Load`, `presets.Load`, `hooks.Load`, the new
  `internal/models` function), filter by prefix and return names. Shared pieces (the prefix filter,
  the "nothing, no files" return, the first-positional guard) are written once (code-quality: no
  duplicated utilities).
- `lookupRequest.addFlags` in `src/cmd/gig/lookup.go` stays the single place the four override
  flags are registered and becomes the single place their completion functions are registered
  (`cmd.RegisterFlagCompletionFunc("cli" | "model" | "effort" | "preset", …)`), so `who`, `start`
  and `run` cannot differ.
- `ValidArgsFunction` is set in each command's constructor (`who.go`, `start.go`, `run.go`,
  `clis.go`, `models.go`, `preset.go`, `hook.go`, `role.go`) and on the root in `main.go`. cobra
  1.8.1 offers a command's subcommands and then calls its `ValidArgsFunction`, which is what gives
  "commands, then known roles" at the root.
- Nothing in `internal/` imports cobra. Logic beyond "load, filter, name" (the model rows, the field
  list for `preset set`) lives in `internal/` (Constitution VIII); the field list belongs beside
  `presets.ParseField` in `src/internal/presets/field.go` so the names it offers and the names it
  parses share their constants.

### 6. Not changed

- Every command's output, exit codes and JSON. Schema stays 1; no envelope field is added.
- How a role resolves, the lookup order, the hook contract, `gig models` and its cache writes.
- The help-dump tree: no command is added, removed or hidden. `completion`, `help` and hidden
  commands stay filtered out of it.
- cobra's `completion` command and the scripts it generates.
- No new dependency. No change in fab-kit, hexokit or shll.

### 7. Help text and docs with the code (plan Rule 9)

- Root `Long` (`src/cmd/gig/main.go`): one sentence saying `gig completion <shell>` prints a
  completion script that completes commands, roles, presets, CLIs, models and efforts. The root's
  help-dump `text` follows from the real `-h` output.
- `docs/site/install.md`: a new "Shell completion" section. It gives the line for each shell and
  says what completes:

  ```bash
  # zsh, in ~/.zshrc after compinit
  source <(gig completion zsh)
  # bash, in ~/.bashrc (needs the bash-completion package)
  source <(gig completion bash)
  # fish
  gig completion fish > ~/.config/fish/completions/gig.fish
  ```

  It also says completion reads gig's config and the model cache, runs no hook and no discovery, and
  that `gig models` fills the cache the model ids come from. The page's "Status: scaffold" text is
  stale; D1 rewrites it on another branch (`qol-d1`), so this change only adds its section and
  leaves the rest alone to keep the two edits from colliding.
- `README.md`: the Install section gains one sentence pointing at the install guide's completion
  section, and the Commands block gains one `gig completion zsh` line. The readme-extraction
  standard's rule 7 cross-checks README commands against the help-dump, and `completion` is filtered
  out of every tool's help-dump by the help-dump standard, so the site may print a report-only
  warning for that line. If it does, keep the sentence and drop the code line.
- `docs/site/skill.md`, then `just sync-skill` (a test fails if `src/cmd/gig/skill.md` differs).
  Shell completion serves a person, not an agent, so the bundle gets one clause on an existing line
  and nothing more. **The bundle is at exactly 150 lines and `TestSkill_StaysWithinTheLineBudget`
  caps it at 150**, so the edit must not add a line.
- Memory files: see Affected Memory.

### 8. Standards check (plan Rule 6) and the U5 open decision

Read on 2026-12-03 with `shll standards` and `shll standards <name>`: `principles`, `help-dump`,
`skill`, `readme-extraction` and `shell-init`. Result: **no conflict.**

- **shell-init** (the open decision). The standard is a producer contract for tools that expose a
  `shell-init` command: "Scope is the toolkit tools that expose shell integration — today `hexokit`,
  `wt`, `tu`, and `hop`". It says how such a command must behave (eval-safe stdout, exit 2 on a
  missing shell). It does not require a tool that ships completions to have one. shll's roster
  (`src/cmd/shll/tools.go` in the shll repo) gives gig no `ShellInit` argv and its docs list gig as
  "no shell integration", and the roster is compiled in ("Adding a new tool requires a shll
  release"), so a `gig shell-init` added here would not be composed by `shll shell-init` without a
  change and a release in shll. **Decision: document `gig completion <shell>` in
  `docs/site/install.md`; add no `shell-init` command.** Consequence the user should know:
  `shll shell-install` does not wire gig's completion; a person adds the one line by hand. Wiring it
  through the toolkit later is additive (a `gig shell-init <shell>` conforming to the standard plus
  a roster entry in shll) and is outside this plan.
- **principles**. №1: completion never prompts. №2: candidates on stdout, no gig diagnostics at all.
  №3: no command added; help says what completion covers. №6: nothing cached or written; every
  answer is re-derived from files. №7: the cache is read through `internal/models`, not by a second
  parser. №8: a missing config, cache or `$HOME` completes less or nothing, never an error. №9:
  names only.
- **help-dump**. The tree is unchanged; `completion` stays filtered.
- **skill**. One clause inside the 150-line bound; nothing dynamic.
- **readme-extraction**. Install detail goes in `docs/site/install.md`, linked from the README's
  Install section (rule 8). Rule 7's cross-check is discussed in section 7.

### 9. Consumer check

Plan Rule 7 names U1, U2, U7 and U8, not U5: no human output and no exit code changes here. A search
of `fab-kit`, `hexokit` and `shll` on `main` for `gig completion`, `gig __complete` and
`gig shell-init` found no caller.

### 10. Tests, first and through the binary (Constitution IX, VIII; plan Rules 4 and 5)

The failing tests are written and committed **before** the code, in their own commit whose message
starts `test:`. Review rejects the change if tests and the code they cover share a commit, or if a
behavior below has no test. Tests run the built binary's `__complete` command (existing helpers in
`src/cmd/gig/*_test.go`: `runEnv`, `opts{home, noHome, dir, env, path}`, `writePreset`, `writeCLI`,
`writeRoles`, `writeConfig`, `gitRepo`, the `hookFixture` whose scripts record their runs, the
`modelsEnv` whose fake tools count their runs and whose `XDG_STATE_HOME` is a temp directory). No
test touches the real `~/.config/gig/` or `~/.local/state/gig/`. A small helper parses `__complete`
stdout into the candidate list and the directive.

The Brief's list is the minimum. Each row is a required test:

1. **Every row of the table**, in one temporary config that holds a user preset, a registered role,
   a user CLI and a hook: each position offers exactly the listed names in the listed order and ends
   with `:4`.
   - root first word: cobra's commands, then the five shipped roles and the registered role; a
     `roles.d` role named `models` is not offered twice.
   - `who`, `start` and `run` first positional: the known roles. A second positional: nothing.
   - `--preset` and `-p` on `who`, `start` and `run`: the shipped presets plus the user preset; from
     inside a repository whose `gig.yaml` defines a preset, that one too.
   - `--cli`, `-c`, `--cli=`, `clis show`, `models`: the shipped CLIs plus the user CLI.
   - `--effort` after `--cli codex`: `low`, `medium`, `high`, `xhigh`. Without `--cli`: the union,
     `max` included. After a `--cli` whose definition lists no effort: nothing.
   - `preset show`, `use`, `cp` first argument: effective names. `preset set`, `unset`, `mv`, `rm`
     first argument: the user preset only.
   - `preset set` and `unset` second argument: `description`, `extends`, then
     `<role>.cli|model|effort` for the five shipped roles and the registered one.
   - `hook rm`: the hook name. `role rm`: the registered role and no shipped role.
2. **`--model`**: after `--cli codex` it offers Codex's definition models only; with a cache entry
   present it also offers the cached ids, including when the entry is older than 24 hours. Without
   `--cli` it offers every CLI's models. The fake discovery tool's run counter stays at zero and the
   cache file is byte-for-byte unchanged. A corrupt cache entry still gives the definition's models
   and no error text. A unit test in `src/internal/models` covers the new function (entry present,
   stale, corrupt, other spec, no discover key).
3. **`preset rm`** offers user presets and no shipped name.
4. **No hook runs.** With a registered hook whose script records its runs, none of the completions
   above starts it (`hookFixture.ran` is false after the whole set).
5. **Nothing is written.** After the set, the config root and the state directory hold the same
   files with the same content.
6. **`$HOME` unset** (`opts{noHome: true}`): `gig __complete who ""`, `… who --preset ""` and
   `… preset show ""` print only the directive line on stdout, exit 0, and stderr has no `gig:` and
   no `warning:` text. At the root the commands are still listed and no role is.
7. **A broken user file** (an invalid preset YAML beside a valid one): the valid preset completes
   and stderr has no `warning:` text.
8. **Prefix**: `gig __complete who re` offers `review`; `gig __complete who --preset cl` offers the
   presets starting with `cl`.
9. **Shorthand**: `gig __complete review -c ""` offers the CLI names; `gig __complete review ""`
   offers nothing; `gig __complete rev` offers `review`; `gig __complete sesion -c ""` offers
   nothing with no error text; with a `roles.d` role named `models`, `gig __complete models ""`
   still offers CLI names.
10. **After `--`**: `gig __complete start worker -- ""` ends with the default directive `:0`.
11. **Docs and help**: root help names completion; the install guide has the completion section;
    the skill page stays within 150 lines and matches its embedded copy; the help-dump tree is
    unchanged (no `completion` node).

## Affected Memory

- `cli/commands`: (modify) a new `### Requirement: Shell completion` with the position table, the
  rules (no hook, no discovery, no write, failure completes nothing, names only, prefix filter, no
  file names, the default directive after `--`), the shorthand rule for `__complete` requests and
  the `$HOME`-unset behavior; `### Requirement: Role shorthand gig <role>` gains the completion
  request case; `### Requirement: Help text` gains the root sentence; design decisions for "flag
  completion is registered where the flags are" and "completion functions never resolve a role".
- `cli/distribution`: (modify) how a person enables completion: `gig completion <shell>` documented
  in `docs/site/install.md`, no `shell-init` command, and why (the shell-init standard's scope and
  shll's compiled-in roster).
- `resolution/model-discovery`: (modify) the read-only cache read used by completion: any age, the
  spec must match, never a reader, never a write, silent on a cache problem; the "only `gig models`
  uses it" statement gains completion as a second reader; `who`, `start` and `run` still never read
  the cache.

`cli/json-envelope`, `resolution/roles-and-resolver`, `resolution/presets`,
`resolution/context-hooks`, `resolution/role-registration` and
`resolution/agent-cli-definitions` are not affected: completion reads through their existing
loaders and changes no rule of theirs.

## Impact

- `src/cmd/gig/complete.go` (new) — the completion functions and their shared helpers.
- `src/cmd/gig/lookup.go` — `addFlags` registers the four flag completion functions.
- `src/cmd/gig/main.go` — root `ValidArgsFunction`, root `Long`.
- `src/cmd/gig/shorthand.go` — `rewriteRoleArgs` handles a completion request.
- `src/cmd/gig/who.go`, `start.go`, `run.go`, `clis.go`, `models.go`, `preset.go`, `hook.go`,
  `role.go` — `ValidArgsFunction` on the commands in the table.
- `src/internal/models` — one exported read-only function over `readEntry`, `entryPath`,
  `StateDir` and `Merge`, with unit tests; the package comment.
- `src/internal/presets/field.go` — the list of field names for a set of roles, beside `ParseField`.
- Tests: a new `src/cmd/gig/complete_test.go`; `main_test.go` (help, skill, README, install guide,
  help-dump); `shorthand_test.go` if the request rewrite is tested there.
- `docs/site/install.md`, `docs/site/skill.md`, `src/cmd/gig/skill.md` (via `just sync-skill`),
  `README.md`.
- No new dependency. `src/internal/resolve`, `src/internal/hooks` and the JSON envelope are not
  changed. No change in fab-kit, hexokit or shll.
- Later steps: U7 adds `doctor`, which the reserved-name set and the root completion pick up from
  the command tree without a list to edit. U9 adds `preset edit` and reuses the user-preset
  function. U6 changes which efforts a preset write accepts; the `--effort` completion keeps
  offering `can.effort`.
- Merge note: D1 (`qol-d1`) rewrites `README.md` and `docs/site/install.md`. This change adds a
  section and a few lines to each, so a conflict is textual and small.

## Open Questions

None blocking. Two points are recorded as assumptions for the user to overrule if wanted:

- `gig preset use <TAB>` follows the plan's table and offers every effective preset, including one
  defined only in the repo's `gig.yaml`, which `use` then refuses with its own message.
- Completion is not wired into `shll shell-install`. Doing that needs a `gig shell-init` command and
  a shll roster entry, in two repos, and is not part of this plan.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Scope is plan step U5 only; the plan's "Completion" table and its two rule sentences are the specification | The plan says the Reference is what the tests are written from and its Decisions are closed | S:95 R:85 A:95 D:95 |
| 2 | Certain | Use cobra's `ValidArgsFunction` and `RegisterFlagCompletionFunc`, candidates from the existing loaders, flag functions registered in `lookupRequest.addFlags` | The Brief names the mechanism; `addFlags` is already the single registration point for the four flags; cobra 1.8.1 calls a root `ValidArgsFunction` after listing subcommands (read in its source) | S:90 R:85 A:90 D:90 |
| 3 | Confident | Completion is enabled by documenting `gig completion <shell>` in `docs/site/install.md`; no `shell-init` command is added | The plan's rule is "whatever the shell-init standard asks"; the standard scopes itself to tools that expose `shell-init` and does not require one; shll's compiled-in roster has no `ShellInit` for gig, so a new command would not be composed without a shll release. Adding it later is additive | S:75 R:85 A:70 D:65 |
| 4 | Confident | A completion request for `gig <role> …` is completed as `gig start <role> …`; the word being completed is never taken as the role | The plan's Role shorthand says the shorthand takes "the same flags"; without this `gig review -c <TAB>` offers nothing and prints a cobra parse error in debug output. Not a row of the table, so it is an inference | S:55 R:80 A:70 D:70 |
| 5 | Confident | Candidates are bare names with no descriptions | The table says "names"; CLI descriptions are provenance notes until U7 and a role's `about` is free text from another tool. Descriptions can be added later without breaking a script | S:55 R:90 A:65 D:65 |
| 6 | Confident | gig prints candidates in a fixed order (registry order for roles, sorted for presets and CLIs, `gig models` order for models, listed order for efforts) and filters them by the typed prefix itself | Gives exact, testable `__complete` output; "commands, then known roles" needs an order; shells differ in whether they filter | S:50 R:90 A:75 D:70 |
| 7 | Confident | In the commands this change touches, a positional the table does not list offers nothing and no file names; after `--` on `start` and `run` cobra's default directive stays; commands the table does not mention are untouched | The Brief says each row offers "the listed names and nothing else"; a file name is never a valid role, preset or CLI; words after `--` belong to the agent | S:45 R:90 A:70 D:60 |
| 8 | Confident | A loader error gives no candidates, `NoFileComp`, exit 0 and no gig text on stderr; loader warnings are dropped; with `$HOME` unset the root still lists cobra's commands but no role | "Any failure completes nothing and prints nothing"; the command list is cobra's and needs no config; one uniform rule is simpler than offering shipped roles without a config root | S:70 R:85 A:75 D:70 |
| 9 | Confident | Model candidates are the ids `gig models <cli>` would list from the definition plus a readable cache entry of any age whose discover spec matches; a missing, corrupt or other-spec entry leaves the definition's models; nothing is written | The Brief says "without the freshness check and without running a reader"; keeping the spec match is how `gig models` already refuses an entry written for another command | S:70 R:85 A:75 D:65 |
| 10 | Certain | `--model` and `--effort` take their CLI from `--cli` on the same line, else every CLI; they never resolve the role | The table says so in those words, and resolving a role is what runs hooks, which completion must never do | S:85 R:85 A:80 D:80 |
| 11 | Confident | `preset use` offers effective preset names as the table says, including a repo-only preset that `use` refuses | The table is explicit and binding; filtering would be a deviation from the specification. Surfaced under Open Questions | S:80 R:90 A:60 D:60 |
| 12 | Certain | `preset edit` is not wired here because the command is U9's; the user-preset function is written to be reused there | `gig preset edit` does not exist on this branch; plan Rule 9 forbids describing a command that does not exist yet | S:80 R:90 A:90 D:85 |
| 13 | Certain | At the root, roles are offered only for the first word and a role named like a command is left out | The plan: "Commands win" and the shorthand does not apply to such a role; `reservedCommandNames` already derives the set from the command tree | S:70 R:90 A:85 D:80 |
| 14 | Confident | Docs: a section in `docs/site/install.md`, a sentence and one command line in `README.md`, one sentence in the root `Long`, one clause in `docs/site/skill.md` with no added line; the stale "scaffold" text in the install guide is left to D1 | Plan Rule 9 asks for docs with the code; the skill bundle is at its 150-line cap and completion is not agent knowledge; D1 edits the same two files on another branch | S:55 R:90 A:70 D:60 |
| 15 | Certain | Tests come first in a separate `test:` commit and drive the built binary's `__complete` with a temp `$HOME`, state directory and `PATH` | Constitution IX and VIII; plan Rules 4 and 5; the Brief says "through the binary's `__complete` command" | S:95 R:80 A:95 D:95 |
| 16 | Certain | Not changed: JSON (schema 1, no field touched), role resolution, the hook contract, `gig models` and its cache writes, the help-dump tree; no new dependency; no change in fab-kit, hexokit or shll | Plan Goal ("Nothing a tool parses changes shape"), Non-goals and Rule 8 | S:90 R:85 A:90 D:90 |

16 assumptions (7 certain, 9 confident, 0 tentative, 0 unresolved).
