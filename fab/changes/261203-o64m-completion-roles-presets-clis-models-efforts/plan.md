# Plan: Completion of roles, presets, CLIs, models, efforts and fields

**Change**: 261203-o64m-completion-roles-presets-clis-models-efforts
**Intake**: `intake.md`

> Step U5 of `/home/sahil/code/sahil87/gig/fab/plans/sahil/26-12-03-gig-quality-of-life.md`. Its
> Decisions, "Reference: the contracts → Completion", Rules and "Briefs → U5" bind this plan; where
> this plan and that file differ, that file wins. Scope is U5 only: no `--effort` value warning
> (U6), no `gig doctor` (U7), no `gig preset edit` (U9), no `shell-init` command.

## Requirements

Completion is asked for through cobra's hidden request command:
`gig __complete <words…> <word being completed>` prints one candidate per line, then
`:<directive>`. "Offers" below means the candidate lines of that output, in that order. `:4` is
`ShellCompDirectiveNoFileComp`; `:0` is cobra's default.

### CLI: Rules for every completion

#### R1: Names only, filtered by prefix, no file names
Every completion function this change adds SHALL return bare names (no tab-separated description),
SHALL return only the names that start with the word being completed, and SHALL end with
`ShellCompDirectiveNoFileComp`, with or without candidates. The print order is the one each
requirement below states.

- **GIVEN** an empty config root
- **WHEN** `gig __complete who re` runs
- **THEN** stdout is `review` then `:4`
- **AND** `gig __complete who --preset cl` offers exactly the presets starting with `cl`

#### R2: A failure completes nothing and prints nothing
When a loader a completion function needs returns an error (no `$HOME`, the working directory
cannot be read, a definitions load error), the function SHALL return no candidates with
`ShellCompDirectiveNoFileComp`; gig SHALL exit 0 and SHALL write nothing of its own to stderr (no
`gig: …` line, no `warning: …` line). cobra's own `Completion ended with directive: …` stderr line
is not gig's and stays. Loader warnings (a skipped broken user file) MUST NOT be printed during
completion; the valid entries still complete.

- **GIVEN** `$HOME` unset
- **WHEN** `gig __complete who ""`, `gig __complete who --preset ""` and
  `gig __complete preset show ""` run
- **THEN** each prints only `:4` on stdout, exits 0, and stderr contains no `gig:` and no `warning:`
- **AND** `gig __complete ""` still lists cobra's commands and no role

- **GIVEN** an invalid user preset file beside a valid one
- **WHEN** `gig __complete preset show ""` runs
- **THEN** the valid preset is offered and stderr contains no `warning:`

#### R3: Completion never runs a hook, never discovers, never writes
No completion SHALL call `resolve.Resolve`, `hooks.Set.Run` or `models.Lookup`, start any registered
hook or discovery command, or create, change or remove any file under the config root or the state
directory.

- **GIVEN** a registered hook whose script records its runs, a fake discovery tool that counts its
  runs, and a model cache entry
- **WHEN** every completion in R4 to R10 runs
- **THEN** the hook has not run, the discovery tool's count is zero, and the config root and state
  directory hold the same files with the same bytes as before

### CLI: Positions

#### R4: Roles — the root's first word and the first positional of `who`, `start`, `run`
At the root's first word gig SHALL offer cobra's commands (unchanged) and then the known roles in
`roles.Registry.List()` order (shipped order, then registered by name), leaving out any role whose
name is in `reservedCommandNames(root)`. The first positional of `who`, `start` and `run` SHALL
offer the known roles in the same order (no exclusion: `gig start models` resolves a role of that
name). With `--all` on `who` the role position offers nothing.

- **GIVEN** a `roles.d` file registering `triage` and `models`
- **WHEN** `gig __complete ""` runs
- **THEN** the candidates are cobra's command lines, then `session`, `orchestrator`, `worker`,
  `review`, `quick`, `triage`; `models` appears once, as the command
- **AND** `gig __complete who ""`, `gig __complete start ""` and `gig __complete run ""` each offer
  `session`, `orchestrator`, `worker`, `review`, `quick`, `models`, `triage`
- **AND** `gig __complete who --all ""` offers nothing

#### R5: `--preset`, `-p` and `--cli`, `-c`
On `who`, `start` and `run`, `--preset`/`-p` SHALL offer `presets.Set.Names()` for the working
directory (what `gig preset ls` lists, sorted) and `--cli`/`-c` SHALL offer `clis.Set.Names()`
(shipped and user, sorted). Values complete in the spellings cobra's completion recognises:
`--flag <TAB>`, `--flag=<TAB>` and `-f <TAB>`. The four flag completion functions SHALL be
registered in `lookupRequest.addFlags` and nowhere else.

- **GIVEN** a user preset `mine` and a user CLI `mycli`
- **WHEN** `gig __complete who --preset ""` and `gig __complete start -p ""` run
- **THEN** each offers `claude`, `claude-codex`, `claude-kimi`, `codex`, `mine`
- **AND** `gig __complete run --cli ""`, `gig __complete who -c ""` and `gig __complete who --cli=`
  each offer `agy`, `claude`, `codex`, `kimi`, `mycli` (cobra echoes the `--cli=` prefix form as it
  does for any flag)
- **AND** from inside a repository whose `gig.yaml` defines preset `repo-one`, `--preset` offers it

#### R6: `--model`, `-m` reads the definition and the cache, never refreshing
`internal/models` SHALL export one read-only function (for example
`Known(def *clis.Definition) []Row`) returning the rows `gig models <cli>` would list from what is on
disk: `Merge(entry.found(), def)` when the definition has a `discover` key and a readable schema-1
cache entry for that CLI exists whose discover spec matches (`Entry.sameSpec`), **whatever the
entry's age**; otherwise `Merge(Found{}, def)`. It MUST NOT run a reader or command, write an entry
or return warnings; a missing, corrupt or other-spec entry, or an unusable state directory, silently
leaves the definition's models.

`--model`/`-m` SHALL offer the row ids: for `--cli X` (read from anywhere on the line, either
spelling) that CLI's ids in that order; without `--cli`, every CLI in name order, each CLI's ids in
order, a repeated id kept at its first appearance. An unknown `--cli` value offers nothing.

- **GIVEN** an empty config root and no cache
- **WHEN** `gig __complete who --cli codex --model ""` runs
- **THEN** it offers `gpt-5.6-luna`, `gpt-5.6-sol`, `gpt-6-astra`

- **GIVEN** a cache entry for `codex` (reader `codex`) holding `fake-codex`, `fetched_at` in 2020
- **WHEN** `gig __complete who -c codex -m ""` runs
- **THEN** `fake-codex` and the three definition models are offered, the fake `codex` tool has not
  run and the cache file is byte-for-byte unchanged
- **AND** with a corrupt entry instead, only the three definition models are offered and stderr has
  no gig text
- **AND** `gig __complete who --model ""` offers the union across every CLI
- **AND** `gig __complete who --cli nope --model ""` offers nothing

#### R7: `--effort`, `-e`
`--effort`/`-e` SHALL offer `can.effort` of the `--cli` CLI when given, in the definition's order;
otherwise the union across CLIs, walking CLIs in name order and keeping the first appearance of each
effort. A CLI that lists no effort, or an unknown `--cli`, offers nothing.

- **GIVEN** an empty config root
- **WHEN** `gig __complete who --cli codex --effort ""` runs
- **THEN** it offers `low`, `medium`, `high`, `xhigh`
- **AND** `gig __complete who -e ""` offers `low`, `medium`, `high`, `xhigh`, `max`
- **AND** `gig __complete who --cli kimi --effort ""` offers nothing

#### R8: `preset` subcommands
The first argument of `preset show`, `use` and `cp` SHALL offer the effective preset names
(`presets.Set.Names()`). The first argument of `preset set`, `unset`, `mv` and `rm` SHALL offer the
usable presets whose source is the user's, sorted: no shipped and no repo-only name. The second
argument of `preset set` and `unset` SHALL offer `description`, `extends`, then for each known role
in registry order `<role>.cli`, `<role>.model`, `<role>.effort`. The field list SHALL be built in
`src/internal/presets/field.go` from the same constants `ParseField` uses. The user-preset function
SHALL be reusable by U9's `preset edit`.

- **GIVEN** a user preset `mine` and a registered role `triage`
- **WHEN** `gig __complete preset show ""`, `… preset use ""`, `… preset cp ""` run
- **THEN** each offers `claude`, `claude-codex`, `claude-kimi`, `codex`, `mine`
- **AND** `… preset set ""`, `… preset unset ""`, `… preset mv ""`, `… preset rm ""` each offer
  `mine` only
- **AND** `gig __complete preset set mine ""` and `gig __complete preset unset mine ""` offer
  `description`, `extends`, `session.cli`, `session.model`, `session.effort`, the same three for
  `orchestrator`, `worker`, `review`, `quick`, then `triage.cli`, `triage.model`, `triage.effort`

#### R9: `clis show`, `models`, `hook rm`, `role rm`
`clis show <name>` and `models [cli]` SHALL offer the CLI names; `hook rm <name>` the registered
hook names in name order (from `hooks.Load`, which never runs one); `role rm <name>` the registered
role names sorted (`RegisteredNames()`), no shipped role.

- **GIVEN** a user CLI `mycli`, a hook `hexo` and a registered role `triage`
- **WHEN** `gig __complete clis show ""` and `gig __complete models ""` run
- **THEN** each offers `agy`, `claude`, `codex`, `kimi`, `mycli`
- **AND** `gig __complete hook rm ""` offers `hexo` and `gig __complete role rm ""` offers `triage`

#### R10: Positions the table does not list
In every command given a `ValidArgsFunction` here (the root, `who`, `start`, `run`, `clis show`,
`models`, `preset show|use|cp|set|unset|mv|rm`, `hook rm`, `role rm`), a positional the requirements
above do not name SHALL offer nothing with `:4`. After `--` on `start` and `run` the directive SHALL
be cobra's default (`:0`) with no candidates. Commands not named here are not touched.

- **GIVEN** an empty config root
- **WHEN** `gig __complete who review ""`, `gig __complete run quick ""`,
  `gig __complete preset cp claude ""`, `gig __complete preset set mine worker.cli ""` and
  `gig __complete bogus ""` run
- **THEN** each prints only `:4`
- **AND** `gig __complete start worker -- ""` and `gig __complete run worker -- ""` end with `:0`

### CLI: Role shorthand

#### R11: A completion request follows the shorthand
`rewriteRoleArgs` (`src/cmd/gig/shorthand.go`) SHALL, when the first raw argument is
`cobra.ShellCompRequestCmd` or `cobra.ShellCompNoDescRequestCmd`, apply the shorthand rule to the
words between it and the **last** word and insert `start` after the request command when their first
positional token (found as `unknownCommand` finds it) is a known role that is not a reserved command
name. The last word is the one being completed and MUST NOT be taken as the role. Ordinary
(non-completion) invocations MUST behave exactly as before.

- **GIVEN** an empty config root
- **WHEN** `gig __complete review -c ""` runs
- **THEN** it offers the CLI names, as `gig __complete start review -c ""` does
- **AND** `gig __complete review ""` prints only `:4`
- **AND** `gig __complete rev` offers `review`, and `gig __complete review` offers `review`
- **AND** `gig __complete sesion -c ""` offers nothing and stderr has no `gig:` text
- **AND** with a `roles.d` role named `models`, `gig __complete models ""` offers the CLI names
- **AND** `gig __completeNoDesc review -c ""` offers the CLI names too

#### R14: A completion request reads the words already typed as the command would
Inside a completion request, the words before the one being completed SHALL be read with the same
flag semantics the real command gives them, and a value being completed SHALL stay a value:

- An already-typed attached short override (`-pclaude`, `-ccodex`, `-mopus`, `-ehigh`) is that flag
  with that value. It MUST NOT make the next word a flag value and MUST NOT change the directive of
  a later positional.
- An already-typed empty attached short override (`-p=`, `-c=`, `-m=`, `-e=`) is the empty value, as
  `--preset=`, `--cli=`, `--model=`, `--effort=` are (the rule `normalizeEmptyShortValues` gives the
  real command).
- When the word before the one being completed is exactly a value-taking override flag (`--preset`,
  `-p`, `--cli`, `-c`, `--model`, `-m`, `--effort`, `-e`), the word being completed is that flag's
  value even when it starts with `-`. Elsewhere a word starting with `-` still completes flag names.
- After leading launch flags and no positional (`gig -c codex re<TAB>`), the only word that can
  follow is a role, so the request is completed as `gig start -c codex re<TAB>`. A request whose
  words before the last are only root flags (`-h`, `-v`) or nothing is not rewritten.

The normalization SHALL live in one place, applied to the request before cobra chooses a callback,
and SHALL reuse the existing scans (`valueFlags`, `unknownCommand`, `normalizeEmptyShortValues`'
command-flag walk) rather than a second flag list. Ordinary invocations MUST be unaffected.

- **GIVEN** an empty config root
- **WHEN** `gig __complete start -pclaude ""` and `gig __complete who -ccodex re` run
- **THEN** the first offers the known roles with `:4` and the second offers `review` with `:4`
- **AND** `gig __complete run quick -ccodex ""` prints only `:4`
- **AND** `gig __complete who -c= -m ""` equals `gig __complete who --cli= -m ""`, and
  `gig __complete who -c= -e ""` equals `gig __complete who --cli= -e ""`
- **AND** `gig __complete -c codex re` offers `review` with `:4` and no diagnostic on stderr
- **AND** `gig __complete who -` still offers flag names

- **GIVEN** a user CLI `local` whose definition names the model `-preview`
- **WHEN** `gig __complete who --cli local --model -p` and `gig __complete who -c local -m -p` run
- **THEN** each offers `-preview` with `:4`, as `gig __complete who --cli local --model=-p` does

#### R15: Completion never offers what the real command would refuse, and never a mangled name
Completion SHALL agree with how the real command reads the same line:

- **Implicit role suggestions leave out command names.** Wherever a role is offered because the
  request is treated as the shorthand (the root's first word, and the root after leading launch
  flags per R14), a role whose name is in `reservedCommandNames(root)` is left out: accepting it
  would run the command, not the role. Under an explicit `gig start|who|run` such a role is still
  offered (R4).
- **A literal `--` ends flags and the shorthand.** At the root, nothing after `--` is a role
  (`gig -- review` is an unknown command), so `gig __complete -- re` offers nothing with `:4`. On
  `who`, words after `--` are positionals: `gig __complete who -- re` offers `review`; a second
  positional (`gig __complete who -- --model ""`, `gig __complete who -- review ""`) offers nothing
  with `:4`; and a word after `--` that looks like a flag is a literal prefix
  (`gig __complete who -- --cli=re` offers nothing with `:4`, since no role starts with
  `--cli=re`). `start` and `run` keep R10's rule (default directive after `--`).
- **One candidate is one bare name.** A candidate containing a tab, a newline or a carriage return
  cannot be represented in cobra's completion protocol (a tab starts a description, a newline ends
  the candidate) and SHALL be skipped, in `__complete` and `__completeNoDesc` alike. This applies in
  the one shared candidate filter, so it covers model ids and efforts from user CLI definitions and
  the model cache. The same filter SHALL skip a candidate cobra would alter before printing it: one
  with leading or trailing whitespace (cobra trims each candidate, so ` padded ` would be offered as
  `padded`, a different string that also loses the typed prefix), and the empty string.
  It SHALL also skip a candidate with whitespace anywhere inside it (`model alpha`, any Unicode
  space): cobra's generated Bash script hands candidates to `compgen -W`, which splits them at
  whitespace, so Tab would insert `model ` and gig would receive a different name. One rule covers
  all of these: a candidate is offered only when it is non-empty and contains no whitespace. Such a
  name can still be typed in quotes; the install guide says so.
- **Only shell-safe names are offered.** cobra 1.8.1's generated Bash script passes candidates
  through `compgen -W`, which not only splits them but expands them: parameters, command
  substitution, arithmetic, braces, tilde and quoting. A candidate read from the model cache or a
  CLI definition MUST NOT be able to run or expand anything when Tab is pressed. The one shared
  filter therefore offers a name only when it is non-empty and every character is an ASCII letter,
  an ASCII digit or one of `. _ - / : @ + = , [ ]` (an allowlist, which subsumes the tab, newline,
  trim and whitespace rules above). Every other name is skipped under `__complete` and
  `__completeNoDesc` and must be typed. Role, preset, CLI, hook and tool names already satisfy this
  through gig's name rule; the rule bites only on model ids and efforts.
- **`preset use --clear` takes no name.** With `--clear` on the line, `preset use` offers nothing
  with `:4` (a name together with `--clear` is a usage error).

- **GIVEN** a `roles.d` role named `models`
- **WHEN** `gig __complete -c codex mod` runs
- **THEN** it offers nothing with `:4`; `gig __complete start -c codex mod` still offers `models`

- **GIVEN** an empty config root
- **WHEN** `gig __complete -- re`, `gig __complete who -- --model ""` and
  `gig __complete who -- --cli=re` run
- **THEN** each prints only `:4`
- **AND** `gig __complete who -- re` offers `review`

- **GIVEN** a user CLI whose definition lists an effort and a role model each containing a tab, and
  another model id containing a newline, beside ordinary ones
- **WHEN** `--effort ""` and `--model ""` are completed for that CLI with `__complete` and with
  `__completeNoDesc`
- **THEN** only the ordinary names are offered, each whole, and no candidate line carries a
  description

- **GIVEN** a user CLI `local` whose definition names the model ` padded ` and the effort ` normal`
  beside ordinary ones
- **WHEN** `gig __complete who --cli local --model ""`, `… --model " p"` and `… --effort ""` run,
  with `__complete` and with `__completeNoDesc`
- **THEN** neither `padded` nor `normal` (in any trimmed or untrimmed form) is offered and the
  ordinary names are
- **AND** `gig __complete preset use --clear co` prints only `:4`

- **GIVEN** a user CLI `local` naming the models `model alpha` and `ordinary-model`, the efforts
  `normal speed` and `high`, and a cache entry holding `cached model` and `cached-model`
- **WHEN** `--model ""`, `--model mo` and `--effort ""` are completed for it, with `__complete` and
  with `__completeNoDesc`
- **THEN** only `cached-model`, `ordinary-model` and `high` are offered; `--model mo` offers nothing

- **GIVEN** a user CLI `local` and a cache entry whose model ids include `m$(id)`, one with
  backquotes, `m$HOME`, `m{a,b}`, `~m`, ids with quotes, a backslash, `;`, `|`, `&`, `*`, `?`, `<`,
  `>`, `!`, `#`, parentheses and a non-ASCII letter, beside `a:b@c+d=e,f_g`, `claude-opus-4-7[1m]`
  and `openrouter/moonshotai/kimi-k3.1-pro`; and efforts `e$(id)`, `x{a,b}`, `high`, `x-high`
- **WHEN** `--model ""`, `--model m` and `--effort ""` are completed for it, with both request
  commands
- **THEN** only the three safe ids (and the definition's ordinary model) and `high`, `x-high` are
  offered; `--model m` offers nothing

### Docs: Help, install guide, skill page and README

#### R12: Docs ship with the code
- Root `Long` (`src/cmd/gig/main.go`) SHALL say that `gig completion <shell>` prints a completion
  script that completes commands, roles, presets, CLIs, models and efforts.
- `docs/site/install.md` SHALL gain a "Shell completion" section with the zsh, bash and fish lines
  from the intake (section 7), what completes, and that completion runs no hook and no discovery and
  takes model ids from the cache `gig models` fills. The rest of the page is left as it is.
- `README.md` SHALL point at that section from its Install section and list one
  `gig completion zsh` line in its Commands block.
- `docs/site/skill.md` SHALL mention completion in one clause on an existing line, adding no line;
  `just sync-skill` keeps `src/cmd/gig/skill.md` identical; the bundle stays at most 150 lines.
- The help-dump tree SHALL be unchanged in shape (no `completion` node, no new command).

- **GIVEN** the built binary
- **WHEN** `gig -h` runs
- **THEN** it names `gig completion` and what it completes
- **AND** the install guide has the section, the README and skill page mention completion, the
  embedded skill copy matches, and `gig help-dump` has no `completion` node

### Process

#### R13: Tests first, through the binary
The failing tests SHALL be committed before the code, alone, in a commit whose subject starts
`test:` (Constitution IX, plan Rule 4). Command tests SHALL run the built binary with a temporary
`$HOME`, `XDG_STATE_HOME` and `PATH` (plan Rule 5); none reads or writes the real
`~/.config/gig/` or `~/.local/state/gig/`.

- **GIVEN** the branch history after apply
- **WHEN** `git log` is read
- **THEN** a `test:` commit containing only test files precedes the implementation commit(s)

### Non-Goals

- A `shell-init` command, or any change in shll, fab-kit or hexokit — the intake's section 8 decided
  completion is enabled by documenting `gig completion <shell>`.
- Descriptions on candidates; completing `--by`, the value of `preset set`, or any position outside
  R4 to R9.
- Completion for `preset edit` (U9), the `--effort` warning (U6).
- Any change to command output, exit codes, JSON, role resolution, the hook contract, `gig models`
  or its cache writes.

- Changing how the real command dispatches. Completion mirrors it, including one known quirk that
  predates this change: cobra's own command search runs before gig's token scan, so on a line where
  an unknown-to-root flag is followed by a separate override whose value is a command name
  (`gig --json -p models review` with a preset called `models`), the real command dispatches
  `models` and fails on `-p`. Completion of such a line follows the real command (no role offered).
  Making the shorthand immune to that belongs to the role-shorthand dispatch (U3), not to U5.

- Preserving a name that contains whitespace through the generated shell scripts (patching or
  replacing cobra's Bash handler), or upgrading cobra for its escaping Bash script (1.10 escapes
  candidates with `printf %q`). Decided by the user after review cycles 4 and 5: names that are not
  shell-safe are skipped by gig's own filter, which holds for every shell and cobra version. A test
  that drives the generated Bash script is not added: it needs the bash-completion package, and
  with the allowlist nothing expandable reaches that script.

- Completion on a line that carries an explicitly false help flag (`--help=false`, `-h=false`).
  cobra 1.8.1 stops a completion request as soon as the help flag was set, whatever its value, so
  such a line offers nothing and ends `:4` (also after `--` on `start` and `run`). It fails closed:
  no wrong candidate is offered. The sixth review raised it as a must-fix; the user accepted it as a
  known limitation on 2026-12-03 rather than add another rewrite to the request normalization.

### Design Decisions

#### Flag completion is registered where the flags are
**Decision**: `lookupRequest.addFlags` registers the completion function of each of the four
override flags beside the flag itself.
**Why**: `who`, `start` and `run` (and the shorthand, which is `start`) cannot then differ, and a
later command that calls `addFlags` gets completion with no further step.
**Rejected**: Registering per command in each constructor — three copies that can drift.
*Introduced by*: 261203-o64m-completion-roles-presets-clis-models-efforts

#### Completion functions load files and never resolve a role
**Decision**: Every completion function reads through the loaders (`roles.Load`, `clis.Load`,
`presets.Load`, `hooks.Load`, the read-only `internal/models` function) and never calls
`resolve.Resolve` or `models.Lookup`. `--model` and `--effort` without `--cli` use every CLI.
**Why**: Resolving runs context hooks and `models.Lookup` discovers and writes the cache; a TAB key
must do neither. Loaders are file reads only.
**Rejected**: Resolving the role to narrow `--model` to its CLI — it would start hooks on every TAB.
*Introduced by*: 261203-o64m-completion-roles-presets-clis-models-efforts

#### A failed completion is silent and offers no files
**Decision**: A loader error returns no candidates with `ShellCompDirectiveNoFileComp` and no text.
**Why**: Text on stderr corrupts the prompt line in some shells, and a file name is never a valid
role, preset or CLI.
**Rejected**: `ShellCompDirectiveError` — shells differ in what they then show; the default
directive — it offers file names.
*Introduced by*: 261203-o64m-completion-roles-presets-clis-models-efforts

#### Completion reads the model cache at any age
**Decision**: The read-only models function serves a cache entry regardless of age as long as its
discover spec matches the definition.
**Why**: A stale id list is still the best list available without running discovery, and a wrong
candidate costs nothing; the spec match keeps out ids written for a different discovery command.
**Rejected**: Honouring the 24-hour TTL — most TAB presses would then see only definition models.
*Introduced by*: 261203-o64m-completion-roles-presets-clis-models-efforts

#### Completion is enabled through `gig completion <shell>`, not `shell-init`
**Decision**: The install guide documents cobra's `gig completion <shell>`; gig has no `shell-init`.
**Why**: The toolkit's shell-init standard governs tools that expose that command and does not
require one; shll's compiled-in roster has no shell-init entry for gig, so a new command would not
be composed without a shll release.
**Rejected**: Adding `gig shell-init` now — a new command surface with no consumer.
*Introduced by*: 261203-o64m-completion-roles-presets-clis-models-efforts

## Tasks

### Phase 1: Failing tests, committed first

- [x] T001 Create `src/cmd/gig/complete_test.go` with a helper that runs `gig __complete …` through `runEnv` and returns the candidate lines, the directive and the `result`; a fixture holding a user preset, a registered role (plus a `roles.d` role named `models`), a user CLI and a registered recording hook (reuse `hookFixture`, `writePreset`, `writeCLI`, `writeRoles`); and table tests for the role positions, `--preset`/`-p`, `--cli`/`-c`/`--cli=`, `--effort`/`-e`, the `preset` subcommands and fields, `clis show`, `models`, `hook rm`, `role rm`, the repo `gig.yaml` preset, and `who --all` <!-- R1 R4 R5 R7 R8 R9 -->
- [x] T002 In `src/cmd/gig/complete_test.go` add the `--model` tests using `modelsEnv` (definition only; a cache entry written by the test with an old `fetched_at`; corrupt entry; no `--cli`; unknown `--cli`; fake tool run count zero; cache bytes unchanged), and add unit tests in `src/internal/models/` for the new read-only function (entry present, stale, corrupt, other spec, no `discover` key, no usable state dir) <!-- R6 -->
- [x] T003 In `src/cmd/gig/complete_test.go` add tests for: prefix filtering; `$HOME` unset (`opts{noHome: true}`); a broken user preset file beside a valid one; no hook run and no file created or changed under the config root and state directory after the whole set (snapshot before and after); unlisted positionals; `--` on `start` and `run`; the shorthand cases of R11 including `__completeNoDesc` <!-- R1 R2 R3 R10 R11 -->
- [x] T004 In `src/cmd/gig/main_test.go` add help and doc tests: root help names `gig completion` and what it completes; `docs/site/install.md` has the "Shell completion" section with the three shell lines; README and skill page mention completion; the help-dump has no `completion` node <!-- R12 -->
- [x] T005 Run `cd src && go test ./...`, confirm the new tests fail for the expected reasons and that no previously passing test fails for another reason, then commit the test files alone with a subject starting `test:` <!-- R13 -->

### Phase 2: Core implementation

- [x] T006 In `src/internal/models/` add the exported read-only function over `StateDir`, `entryPath`, `readEntry`, `sameSpec` and `Merge` (no reader, no write, no warnings) and update the package comment to name completion as a second, read-only user <!-- R6 -->
- [x] T007 In `src/internal/presets/field.go` add the exported function that lists the field paths for a list of role names, built from `fieldDescription`, `fieldExtends`, `FieldCLI`, `FieldModel`, `FieldEffort`; add a function on `presets.Set` (or reuse `List()`) that yields the usable user preset names, with a unit test where the package has tests for its neighbours <!-- R8 -->
- [x] T008 Create `src/cmd/gig/complete.go`: the shared helpers (prefix filter, the "nothing, no files" return, a first-positional guard) and the completion functions for roles, root roles (excluding reserved names), effective presets, user presets, preset fields, CLI names, models, efforts, hook names and registered roles; each loads only what it needs, drops warnings and returns nothing on a loader error <!-- R1 R2 R3 R4 R5 R6 R7 R8 R9 R10 -->
- [x] T009 Register the four flag completion functions in `lookupRequest.addFlags` (`src/cmd/gig/lookup.go`) and set `ValidArgsFunction` on the root (`main.go`), `who.go`, `start.go`, `run.go` (default directive after `--`), `clis.go` (`show`), `models.go`, `preset.go` (`show`, `use`, `cp`, `set`, `unset`, `mv`, `rm`), `hook.go` (`rm`) and `role.go` (`rm`) <!-- R4 R5 R6 R7 R8 R9 R10 -->
- [x] T010 In `src/cmd/gig/shorthand.go` make `rewriteRoleArgs` handle a completion request per R11, keeping one token search (`unknownCommand`) and the existing fail-open registry load; ordinary invocations unchanged <!-- R11 -->

### Phase 3: Help and docs

- [x] T011 Add the completion sentence to the root `Long` in `src/cmd/gig/main.go` <!-- R12 -->
- [x] T012 Add the "Shell completion" section to `docs/site/install.md`; add the pointer sentence and the `gig completion zsh` line to `README.md`; add one clause to an existing line of `docs/site/skill.md` (no added line) and run `just sync-skill` <!-- R12 -->

### Phase 4: Verify and commit

- [x] T013 Run `gofmt -l src`, `cd src && go vet ./...` and `cd src && go test ./...`; all clean and green; commit the implementation and docs (not `fab/`) in one or more commits after the `test:` commit <!-- R13 -->

### Phase 5: Rework after review cycle 1

- [x] T014 Add failing binary tests in `src/cmd/gig/complete_test.go`, then commit them alone with a subject starting `test:`: the R14 scenarios — an already-typed attached short override before the role position (`start -pclaude ""`, `who -ccodex re`) and before the prompt position (`run quick -ccodex ""`); `-c=` before `-m ""` and `-e ""` equal to the `--cli=` forms; a dash-prefixed model value after a separate `--model` and `-m` (user CLI `local` with model `-preview`), equal to the `--model=-p` form; `gig __complete -c codex re`; and `gig __complete who -` still offering flag names <!-- R14 -->
- [x] T015 Implement R14 in one place applied to a completion request before cobra chooses a callback (in `src/cmd/gig/shorthand.go` / `lookup.go` beside `rewriteRoleArgs` and `normalizeEmptyShortValues`): expand already-typed attached short overrides and empty `-x=` forms to their long `--name=value` form for the target command's value-taking shorthands; join a pending value-taking override flag with a dash-prefixed word being completed; insert `start` after leading launch flags with no positional. Reuse `valueFlags`, `unknownCommand` and the existing command-flag walk; ordinary invocations unchanged <!-- R14 -->
- [x] T016 Remove the duplication the review named in `src/cmd/gig/complete.go`: compose the role callback with the existing first-positional guard instead of repeating the check (lines 62–66 vs 30–36), and route the loader and lookup error returns at 162–170 through the one "nothing, no files" return <!-- R1 R4 -->
- [x] T017 Share the four override flag names between registration and completion: name them once (constants or one table in `src/cmd/gig/lookup.go`) and use those names for the pflag registration, the `RegisterFlagCompletionFunc` calls and the `--cli` lookup in `src/cmd/gig/complete.go`, so a rename cannot desynchronise them <!-- R5 -->
- [x] T018 Run `gofmt -l src`, `cd src && go vet ./...` and `cd src && go test ./...`; all clean and green; commit the implementation (not `fab/`) after the T014 `test:` commit <!-- R13 -->

### Phase 6: Rework after review cycle 2

- [x] T019 Add failing binary tests in `src/cmd/gig/complete_test.go`, then commit them alone with a subject starting `test:`: the R15 scenarios — a `roles.d` role named `models` is not offered by `gig __complete -c codex mod` but is by `gig __complete start -c codex mod`; `gig __complete -- re`, `gig __complete who -- --model ""`, `gig __complete who -- review ""` and `gig __complete who -- --cli=re` print only `:4`; `gig __complete who -- re` offers `review`; `start`/`run` after `--` still end `:0`; a user CLI with tab- and newline-bearing effort and model values offers only the ordinary names under both `__complete` and `__completeNoDesc` <!-- R15 -->
- [x] T020 Implement R15: apply the reserved-name exclusion wherever a role is offered through the shorthand (root first word and the leading-launch-flags path), keeping explicit `start`/`who`/`run` unrestricted; preserve a literal `--`, the literal word being completed and the positional count when a request is normalized, so nothing after a root `--` is a role and `who` counts positionals after `--`; skip candidates containing a tab, newline or carriage return in the one shared candidate filter of `src/cmd/gig/complete.go` <!-- R15 -->
- [x] T021 Run `gofmt -l src`, `cd src && go vet ./...` and `cd src && go test ./...`; all clean and green; commit the implementation (not `fab/`) after the T019 `test:` commit <!-- R13 -->

### Phase 7: Rework after review cycle 3

- [x] T022 Add failing binary tests in `src/cmd/gig/complete_test.go`, then commit them alone with a subject starting `test:`: a user CLI `local` with model ` padded ` and effort ` normal` beside ordinary values offers only the ordinary ones for `--model ""`, `--model " p"` and `--effort ""` under both `__complete` and `__completeNoDesc`; `gig __complete preset use --clear co` prints only `:4` while `gig __complete preset use co` still offers `codex` <!-- R15 -->
- [x] T023 In the one shared candidate filter of `src/cmd/gig/complete.go` also skip the empty string and any candidate with leading or trailing whitespace (what cobra would trim); in `src/cmd/gig/preset.go` make `preset use` offer nothing when `--clear` is set <!-- R15 -->
- [x] T024 Run `gofmt -l src`, `cd src && go vet ./...` and `cd src && go test ./...`; all clean and green; commit the implementation (not `fab/`) after the T022 `test:` commit <!-- R13 -->

### Phase 8: Rework after review cycle 4 (user decision: skip names containing whitespace)

- [x] T025 Add a failing binary test in `src/cmd/gig/complete_test.go` (`TestComplete_SkipsCandidatesWithInnerWhitespace`: models `model alpha`, a cached `cached model`, efforts `normal speed` and one with a non-breaking space, under both request commands) and commit it alone with a subject starting `test:` <!-- R15 -->
- [x] T026 In the one shared candidate filter (`completeNames`, `src/cmd/gig/complete.go`) offer a name only when it is non-empty and contains no whitespace (`unicode.IsSpace`), replacing the separate trim and tab/newline checks; add the sentence about quoted names to the "Shell completion" section of `docs/site/install.md` <!-- R15 -->
- [x] T027 Run `gofmt -l src`, `cd src && go vet ./...` and `cd src && go test ./...`; all clean and green; commit the implementation (not `fab/`) after the T025 `test:` commit <!-- R13 -->

### Phase 9: Rework after review cycle 5 (user decision: allowlist filter)

- [x] T028 Add a failing binary test in `src/cmd/gig/complete_test.go` (`TestComplete_OffersOnlyShellSafeNames`: cached and definition model ids and efforts carrying `$(...)`, backquotes, `$VAR`, braces, tilde, quotes, backslash and other shell-active characters, beside safe ones, under both request commands) and commit it alone with a subject starting `test:` <!-- R15 -->
- [x] T029 Replace the whitespace check in the one shared filter (`completeNames`, `src/cmd/gig/complete.go`) with the allowlist of R15 (one named constant for the allowed marks); update the sentence in the "Shell completion" section of `docs/site/install.md` <!-- R15 -->
- [x] T030 Run `gofmt -l src`, `cd src && go vet ./...` and `cd src && go test ./...`; all clean and green; commit the implementation (not `fab/`) after the T028 `test:` commit <!-- R13 -->

## Execution Order

- T001 to T004 precede T005; T005 (the `test:` commit) precedes every Phase 2 task
- T006 and T007 block T008; T008 blocks T009
- T010 is independent of T006 to T009 but its tests need T009's flag completion

## Acceptance

### Functional Completeness

- [x] A-001 R1: every added completion returns bare names filtered by the typed prefix and ends with `:4`. The prefix and whitespace cases pass under both request commands.
- [x] A-002 R4: the root's first word offers commands then known roles (reserved names left out); `who`, `start` and `run` offer known roles at the first positional. With `--help=false`, `gig __complete who --help=false re` omits `review` even though the real command resolves it. **Accepted by the user (2026-12-03)**: the `--help=false` case is a recorded non-goal; every other check of this item passed in review.
- [x] A-003 R5: `--preset`/`-p` offer the effective presets and `--cli`/`-c` the CLI names on `who`, `start` and `run`; the four functions are registered in `addFlags` only. With `--help=false`, both `start -p co` and `who -c co` lose the `codex` candidate. **Accepted by the user (2026-12-03)**: the `--help=false` case is a recorded non-goal; every other check of this item passed in review.
- [x] A-004 R6: `internal/models` exports one read-only function and `--model`/`-m` offers its ids per CLI or across every CLI. Both request commands skip definition and cache IDs containing whitespace, per R15. With `--help=false`, `who --cli=codex -m gpt` loses all three shipped Codex model IDs. **Accepted by the user (2026-12-03)**: the `--help=false` case is a recorded non-goal; every other check of this item passed in review.
- [x] A-005 R7: `--effort`/`-e` offers `can.effort` of the `--cli` CLI, else the ordered union. Both request commands skip efforts containing whitespace, per R15. With `--help=false`, `run --cli=codex -e me` omits `medium`. **Accepted by the user (2026-12-03)**: the `--help=false` case is a recorded non-goal; every other check of this item passed in review.
- [x] A-006 R8: `preset show|use|cp` offer effective names, `preset set|unset|mv|rm` user names, and the second argument of `set`/`unset` the field list built in `internal/presets`. `gig __complete preset show --help=false co` omits `codex`. **Accepted by the user (2026-12-03)**: the `--help=false` case is a recorded non-goal; every other check of this item passed in review.
- [x] A-007 R9: `clis show`, `models`, `hook rm` and `role rm` offer the names the requirement lists. `gig __complete clis show --help=false co` omits `codex`. **Accepted by the user (2026-12-03)**: the `--help=false` case is a recorded non-goal; every other check of this item passed in review.
- [x] A-008 R11: a completion request for `gig <role> …` is completed as `gig start <role> …`.
- [x] A-009 R12: root help, the install guide, the README and the skill page (canonical and embedded, identical, at most 150 lines) describe completion

### Behavioral Correctness

- [x] A-010 R4: `gig __complete who ""` no longer ends with the default directive and no longer offers file names
- [x] A-011 R11: `gig review --cli codex -- --resume`, `gig sesion` and every existing shorthand test behave as before (existing `shorthand_test.go` passes unmodified)
- [x] A-012 R12: the help-dump tree has the same nodes as before; `completion` is absent

### Scenario Coverage

- [x] A-013 R4 R5 R7 R8 R9: a binary test asserts the exact candidate list and directive for every row of the plan's Completion table in one temporary config with a user preset, a registered role, a user CLI and a hook
- [x] A-014 R6: binary tests cover `--model` with and without a cache entry (including one older than 24 hours) and assert the fake discovery tool did not run and the cache file is unchanged; a unit test covers the new function
- [x] A-015 R3: a test asserts no registered hook ran and the config root and state directory are byte-for-byte unchanged after the completions
- [x] A-016 R11: binary tests cover the shorthand request cases, including the word being completed never being taken as the role

### Edge Cases & Error Handling

- [x] A-017 R2: with `$HOME` unset, name positions print only `:4`, exit 0, and stderr has no `gig:` or `warning:` text; the root still lists commands and no role
- [x] A-018 R2: a broken user file does not print a warning during completion and the valid entries still complete
- [x] A-019 R6: a corrupt or other-spec cache entry and an unknown `--cli` are silent; the first two leave the definition's models, the last offers nothing
- [x] A-020 R10: unlisted positionals offer nothing with `:4`; after `--` on `start` and `run` the directive is `:0`. `gig __complete start --help=false worker -- ""` and its `run` equivalent return `:4`, disabling file completion for the agent. **Accepted by the user (2026-12-03)**: the `--help=false` case is a recorded non-goal; every other check of this item passed in review.
- [x] A-021 R8: `preset rm` offers no shipped and no repo-only name
- [x] A-027 R14: an already-typed attached short override (`-pclaude`, `-ccodex`) before a role or prompt position leaves that position's candidates and `:4` directive intact, covered by binary tests
- [x] A-028 R14: `-c=` before `-m`/`-e` gives the same candidates as `--cli=`, covered by binary tests
- [x] A-029 R14: a dash-prefixed value after a separate `--model`/`-m` completes as a value (same as the `=` form), while `gig __complete who -` still completes flag names
- [x] A-030 R14: `gig __complete -c codex re` offers `review` with `:4` and no diagnostic; the normalization exists once and ordinary invocations are unchanged (existing tests pass unmodified)
- [x] A-031 R15: a role named like a command is not offered where the request is treated as the shorthand (root first word, root after leading launch flags) and is offered under explicit `start`/`who`/`run`
- [x] A-032 R15: a literal `--` is honoured: nothing after a root `--` is a role; `who` counts positionals after `--` and treats a flag-looking word there as a literal prefix; `start`/`run` after `--` still end `:0`. The `--help=false` passthrough case in A-020 also violates this directive requirement. **Accepted by the user (2026-12-03)**: the `--help=false` case is a recorded non-goal; every other check of this item passed in review.
- [x] A-033 R15: candidates containing a tab, newline or carriage return are skipped in one shared filter, under `__complete` and `__completeNoDesc`, covered by a binary test
- [x] A-034 R15: a candidate cobra would trim (leading or trailing whitespace) or an empty one is skipped in the shared filter under both request commands, covered by a binary test
- [x] A-035 R15: `preset use --clear <TAB>` offers nothing with `:4`; `preset use <TAB>` is unchanged
- [x] A-036 R15: a candidate with whitespace anywhere inside it is skipped by the one shared filter under both request commands, covered by a binary test; the install guide says such a name is typed in quotes
- [x] A-037 R15: the one shared filter offers a name only when it is made of ASCII letters, digits and `. _ - / : @ + = , [ ]`; ids carrying `$(...)`, backquotes, `$VAR`, braces, tilde, quotes or other shell-active characters are never offered under either request command, covered by a binary test; the install guide states the rule

### Code Quality

- [x] A-022 Pattern consistency: new code follows the naming, comment, loader-use and test-helper patterns of the surrounding files; nothing in `internal/` imports cobra. U5's changes to `internal/models` and `internal/presets` introduce no Cobra dependency. The existing toolkit help-dump builder uses Cobra.
- [x] A-023 No unnecessary duplication: the prefix filter, the empty return and the positional guard exist once; existing loaders, `reservedCommandNames`, `unknownCommand` and the preset field constants are reused.
- [x] A-024 Readability: completion functions are small and focused; no function passes ~50 lines without reason
- [x] A-025 No magic strings: flag names and field names used for completion come from named constants or the existing registrations.
- [x] A-026 R13: the initial implementation and all five reworks have separate preceding test-only commits (`bd2ef5a`, `350845d`, `9e05ce3`, `eefe59e`, `71524a3`, `0b3773f`).

## Notes

- Check items as you review: `- [x]`
- All acceptance items must pass before `/fab-continue` (hydrate)
- If an item is not applicable, mark checked and prefix with **N/A**: `- [x] A-NNN **N/A**: {reason}`

## Deletion Candidates

- `completeAgentArgs` (`src/cmd/gig/complete.go:89–91`) — setting the callback to `nil` at `src/cmd/gig/lookup.go:108` lets Cobra return its default empty list and `:0` for agent arguments.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Requirements restate the intake's sections 1 to 7 with exact candidate lists; the intake's 16 assumptions carry over unchanged | The intake is the single context-bearing boundary and passed its gate | S:90 R:85 A:90 D:90 |
| 2 | Confident | `who`, `start` and `run` offer a role named like a command at their first positional (only the root leaves it out) | `gig start models` resolves such a role (U3), so it is a valid value there; at the root the command wins | S:60 R:90 A:80 D:70 |
| 3 | Confident | An attached flag value such as `--cli=co` yields bare candidate names from `__complete` | Cobra 1.8.1 passes the value prefix to the callback and handles the attached flag spelling in the shell scripts | S:55 R:90 A:70 D:70 |
| 4 | Confident | `__completeNoDesc` requests get the same shorthand treatment as `__complete` | Both are cobra's request commands and are already paired in `reservedCommandNames` | S:65 R:90 A:85 D:85 |
| 5 | Confident | Name the new helpers `models.Known` and `presets.FieldPaths` | These match the package vocabulary and describe what each function returns | S:50 R:95 A:80 D:70 |
| 6 | Confident | Explicitly empty long-form `--cli=` uses the same model and effort candidates as an omitted override | Empty lookup overrides already mean no selection | S:55 R:90 A:80 D:80 |
| 7 | Confident | Identify the actual separator in the shared command-flag walk | Cobra's preliminary parse appends a synthetic separator and may strip or split a word after a literal separator | S:70 R:90 A:85 D:95 |
| 8 | Confident | Include `--json` when recognizing leading launch flags | It is registered on the launch command and participates in the ordinary role shorthand | S:65 R:90 A:85 D:85 |
| 9 | Confident | After a root separator, suppress command and role suggestions even when launch flags precede it | Command lookup and shorthand both stop at the literal separator | S:75 R:90 A:85 D:90 |

9 assumptions (1 certain, 8 confident, 0 tentative).
