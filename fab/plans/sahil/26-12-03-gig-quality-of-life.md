# gig, quality of life — the command line for a person at a terminal

> Plan doc, written 2026-12-03 from a `/fab-discuss` session in gig. The study behind it is
> `docs/wiki/gig-usability-study.html`; where the study and this plan disagree, this plan wins. Every
> finding was reproduced on 2026-12-03 against a build of `main` at `9e2530d` (reads against the real
> config, writes in a throwaway `$HOME`), except the one marked *from the code*.

**Your involvement.** One release at the end (**RU**). Two decisions in "Open decisions" that you may
want to settle before the step that needs them is queued (U6 and U9). Everything else is merged under
whatever queue mode you confirm with the operator.

**Problem.** The first cut built gig for the tools that call it. A person typing `gig` in a shell gets
less:

1. **No whole-roster view.** Seeing who plays every role here takes four `gig who` calls. A bare `gig`
   prints help.
2. **A typo can start the wrong agent.** `gig start sesion` warns and starts a worker on `sonnet`
   with permission prompts off. `gig wh` gets no suggestion.
3. **Everything is long-hand.** No short flags, no `gig review`, no completion of roles, presets or
   model ids such as `openrouter/moonshotai/kimi-k3.1-pro`, and `gig run quick "hello"` is a usage
   error because the prompt must be piped.
4. **Effort checks disagree.** `gig who review --effort ultra` passes `ultra` to Claude without a
   word. `gig preset set <p> worker.effort ultra` is refused for Codex ("offers: low, medium, high,
   xhigh") while `gig models codex` lists `max` and `ultra` for `gpt-6.2-sol`.
5. **Nothing tells you what is broken or why a preset won.** A missing agent binary shows only at
   launch (`gig start --cli agy`). On a machine with two user presets and a registered hook, `gig who`
   says `preset claude built-in` and gives no sign that the hook ran and had nothing to say.
6. **Some output is for maintainers or is unbounded.** `gig clis` descriptions are provenance notes.
   Bare `gig models` printed over 50 rows on the authoring machine, mostly one CLI's catalogue, in a
   table padded to the longest model id.
7. **Editing a preset is one field per command**, or JSON on stdin.

---

## Goal

```
gig                    the roster here: every role, who plays it, which preset and why
gig review             start the review agent          (= gig start review)
gig run quick "…"      one headless prompt, no pipe needed
gig doctor             what is installed, what is broken, how the preset was picked here
```

Nothing a tool parses changes shape. JSON gains optional fields only.

---

## Decisions (do not reopen at intake)

| Decision | Choice |
|---|---|
| Bare `gig` | Prints the roster for the current directory, not help and not a launch. Help stays at `gig -h` and `gig help`. The [3 December menu amendment](../../../docs/wiki/gig-menu-study.html) covers terminal invocations. |
| The roster | `gig who --all`. One row per known role: the four shipped roles in shipped order, then registered roles by name. Bare `gig` prints exactly what `gig who --all` prints, plus one hint line on stderr |
| Role shorthand | `gig <role>` means `gig start <role>` when `<role>` is a known role (shipped or registered). Start only; a pipe on stdin never turns it into `run` |
| Shorthand never guesses | A first token that is neither a command nor a known role stays `unknown command`, exit 2. The worker fallback for unregistered roles is reachable only through `gig who|start|run <role>` |
| Commands win | A command name always means the command. `gig role add` refuses a role named like a gig command |
| Near-miss roles | In `who`, `start` and `run`, an unknown role that is a near miss of a known role is a usage error with a suggestion. Other unknown roles keep today's behavior: a warning, resolved as a worker. This narrows the first-cut decision "an unregistered role name is treated the same way, with a warning" |
| Near miss, defined | Damerau-Levenshtein distance 1, or distance 2 when the typed name has six or more characters. One shared helper, also used for command and preset suggestions |
| Short flags | `-p` `--preset`, `-c` `--cli`, `-m` `--model`, `-e` `--effort` on `who`, `start` and `run` |
| Prompt argument | `gig run <role> <prompt>`: a second positional is the prompt and stdin is not read. One positional is still the role, so a prompt argument requires naming the role |
| `--effort` | Still passed through verbatim. A value the resolved CLI's `can.effort` does not list adds a warning |
| `gig doctor` | Read-only. Never runs discovery, never touches the network. Exit 0 with no FAIL, exit 1 otherwise |
| `gig models` | With no argument the human form is one summary row per CLI; `gig models <cli>` lists that CLI's models as today. `--json` is unchanged in both forms |
| JSON | Schema stays 1. Existing fields keep their names, types and meaning. New fields are optional |
| Not in this plan | Role aliases (`fast` for `quick`), gig writing a repo's `gig.yaml`, a resume or continue verb, colors |

---

## Reference: the contracts

Every step builds part of this. It is the specification the tests are written from. The first-cut
plan's Reference (`fab/plans/sahil/26-12-01-gig-first-cut.md`) still holds where this one is silent.

### The roster

`gig who --all [--preset P] [--json]`. A positional role, `--cli`, `--model` or `--effort` together
with `--all` is a usage error: those describe one launch.

Each role is resolved exactly as `gig who <role>` resolves it, context hooks included, so a hook that
answers differently per role shows a different preset on that row. With `--preset` no hook runs.

Human form, aligned columns under a header row, three spaces between columns, `-` for an empty model
or effort. `SOURCE` is the label `gig who` prints on its `preset` line:

```
ROLE      CLI      MODEL                                 EFFORT   PRESET             SOURCE
session   claude   claude-fable-5-2                      high     fable-codex-kimi   hook hexokit (group infra)
worker    codex    gpt-6.2-sol                           xhigh    fable-codex-kimi   hook hexokit (group infra)
review    codex    gpt-6.2-astra                         xhigh    fable-codex-kimi   hook hexokit (group infra)
quick     kimi     openrouter/moonshotai/kimi-k3.1-pro   -        fable-codex-kimi   hook hexokit (group infra)
```

JSON: `result` is an array with one entry per role in the same order. Each entry is the `gig who`
result for that role (`role`, `registered`, `preset`, `cli`, `model`, `effort`, `command`, `env`,
`can`, `skill_prefix`) plus `sources`, that role's sources array. The envelope has no top-level
`sources`. `warnings` is the union across roles with duplicates removed, order of first appearance.

Any role that fails to resolve fails the command with that error, as `gig who <role>` would.

Bare `gig` prints the same stdout, then one line on stderr:
`gig <role> starts one; gig preset use <name> changes the default; gig -h lists commands`.
It accepts no flags beyond `-h` and `-v`.

### Names

| Typed | Result |
|---|---|
| `gig who sesion`, `gig start sesion`, `gig run sesion` | exit 2: `unknown role "sesion"; did you mean "session"?` |
| `gig who triage` (unregistered, near nothing) | today's warning and worker fallback, exit 0 |
| `gig wh` | exit 2: `unknown command "wh" for "gig"; did you mean "who"?` |
| `gig sesion` (after U3) | exit 2: `unknown command "sesion" for "gig"; did you mean "session"?` (suggestions draw on commands and known roles) |
| `gig who --preset fable-codex-kim` | exit 1, today's message with `; did you mean "fable-codex-kimi"?` before the `(known: …)` list |

When several names are equally near, suggest the first in the order commands, shipped roles,
registered roles, each alphabetical. With `--json` each of these prints the error envelope as today.

### Role shorthand

`gig <role> [flags] [-- args…]` runs `gig start <role> [flags] [-- args…]` with the same flags,
passthrough, output and exit codes. The first positional token is found the way `unknownCommand`
in `src/cmd/gig/main.go` finds it today (skipping flags and the values of value-taking flags,
stopping at `--`).

Reserved names, which `gig role add` refuses (exit 1, `"run" is a gig command and cannot be
registered as a role`): every root command name, hidden ones included, taken from the command tree
at run time so a later command is covered without a list to maintain. A role of that name already in
a `roles.d` file stays registered and reachable as `gig start <name>`; the shorthand does not apply.

### Flags, and the prompt argument

`-p`, `-c`, `-m`, `-e` behave exactly as their long forms in every pflag spelling (`-p x`, `-px`,
`-p=x`). The raw-argument scans in `main.go` (`valueFlags`, `jsonRequested`, `unknownCommand`) treat
them as value-taking.

`gig run <role> <prompt> [flags] [-- args…]`:

| Definition's `prompt` | With a prompt argument |
|---|---|
| `stdin` | the agent's stdin is the prompt text, then end of input |
| `argument` | as today, with the argument as the prompt; agent stdin is `/dev/null` |
| `flag:<name>` | as today, with the argument as the prompt; agent stdin is `/dev/null` |

The argument is passed as given: no trailing-newline stripping. gig's own stdin is not read. Three or
more positionals before `--` is a usage error. Without a prompt argument, when gig's stdin is a
terminal, gig prints `reading the prompt from stdin; end with Ctrl-D` on stderr before it reads.

### Completion

`gig completion <shell>` scripts complete names, not only commands and flags:

| Position | Offers |
|---|---|
| root, first word | commands, then known roles |
| `who`, `start`, `run` role | known roles |
| `--preset`, `-p` | effective preset names (what `gig preset ls` lists) |
| `--cli`, `-c`; `clis show`; `models` | CLI names |
| `--model`, `-m` | the models in the CLI's definition, plus the cached models for that CLI when a cache entry exists; the CLI is `--cli` when given, else every CLI |
| `--effort`, `-e` | `can.effort` of the `--cli` CLI when given, else the union across CLIs |
| `preset show`, `use`, `cp` first argument | effective preset names |
| `preset set`, `unset`, `mv`, `rm`, `edit` first argument | user preset names |
| `preset set`, `unset` second argument | `description`, `extends`, and `<role>.cli`, `<role>.model`, `<role>.effort` for each known role |
| `hook rm` | hook names |
| `role rm` | registered role names |

Completion never runs a hook, never runs discovery and never writes. It reads the model cache but does
not refresh it. Any failure completes nothing and prints nothing.

### Effort

- `--effort X` where the resolved CLI's `can.effort` is non-empty and lacks `X`: the lookup succeeds
  and adds the warning `CLI "claude" does not list effort "ultra" (lists: low, medium, high, xhigh,
  max); passing it through`. The existing warning for a CLI with no effort at all is unchanged.
- Preset writes: see Open decisions, U6.

### `gig clis` and `gig doctor`

`gig clis` gains an `INSTALLED` column (`yes` or `no`) between `SOURCE` and `DESCRIPTION`, and each
JSON entry gains `installed` (boolean). Installed means the first element of the definition's `start`
is found the way a launch finds it. Shipped descriptions become one plain line each (`Claude Code`,
`OpenAI Codex CLI`, `agy (Gemini)`, `Kimi CLI; uses your default_model unless a preset names a
model`); the provenance text moves into YAML comments in the shipped files.

`gig doctor [--json]` prints one line per check, `OK`, `WARN` or `FAIL`, then a summary line.

| Check | OK | WARN | FAIL |
|---|---|---|---|
| Config root | `$HOME` set and the root readable or absent | — | no `$HOME`, unreadable root |
| Each CLI definition | binary installed | not installed and no role in the roster here uses it | not installed and a role in the roster here resolves to it |
| A definition's `env` references | every named variable set | unset, CLI unused here | unset, CLI used here. Names only, never values |
| User files (`clis/`, `presets/`, `roles.d/`, `hooks.d/`) | all read | a file or entry was skipped (the loader's own warning text) | — |
| `config.yaml`, nearest `gig.yaml` | names a usable preset, or names none | names a preset that is not defined | — |
| Each hook | its `argv[0]` is found | not found | — |
| Model cache directory | writable or absent | not writable | — |

Then a section headed `Here` showing how the preset was picked for `session` from the current
directory, one line per source in lookup order, each hook on its own line with what it did (`named
"x"`, `named "x" (not defined)`, `nothing to say`, `failed: …`, `timed out`), and the source that won
marked. Hooks are run once for this, with the normal 300 ms limit.

JSON `result` is `{checks: [{name, status: "ok"|"warn"|"fail", detail}], here: {role, preset,
sources: [{source, name?, outcome, used: bool}]}}`. Exit 0 when no check is `fail`, else 1; usage
errors 2.

### `gig models`

`gig models` with no argument, human form: one row per CLI under `CLI`, `MODELS` (count), `DEFAULT`
(the model the CLI itself defaults to, `-` when unknown), `SOURCE` (the entry's `from` value), then on
stderr `gig models <cli> lists a CLI's models`. `gig models <cli>` and every `--json` form print what
they print today. Exit codes and warnings are unchanged.

### Preset editing

`gig preset edit <name>`: writes the user preset as YAML (an empty template with commented field
names when it does not exist) to a temporary file, runs `$VISUAL`, else `$EDITOR`, on it with the
terminal attached, then validates the result with the validation `put` uses and replaces the user file
atomically.

| Case | Result |
|---|---|
| Unchanged | `no change`, exit 0, nothing written |
| Valid | `saved preset "<name>" (<path>)`, exit 0 |
| Invalid | exit 1 with the validation error and `your edit is kept at <temp path>`; the preset is unchanged |
| Shipped name | exit 1 with the `gig preset cp` hint `set` gives |
| Neither variable set | exit 1: `no editor: set $EDITOR, or use gig preset set / gig preset put` |
| Editor exits non-zero | exit 1, nothing written |

`--json` applies to the outcome as for other writes. `gig preset cp <from> <to>` sets the copy's
description to `Copy of <from>` instead of repeating the source's text.

---

## Rules for the operator executing this plan

1. **Plan path.** Workers read this file from the gig main checkout:
   `/home/sahil/code/sahil87/gig/fab/plans/sahil/26-12-03-gig-quality-of-life.md`. Use that absolute
   path in every entry's task. If it is not on gig's `main`, stop and tell the user.
2. **Repo.** Every code step is in `gig` = `/home/sahil/code/sahil87/gig`. One fab change per code
   step, started with `/fab-new` in a fresh worktree off `main`, using the step's Brief.
3. **One queue call, in order.** U1 to U9 each depend on the one before. They are a chain because
   every step edits `src/cmd/gig/main.go` or `lookup.go`, `docs/site/skill.md`, `README.md` and
   `docs/memory/cli/commands.md`. D1 has no dependency and can go any time.
4. **Tests first, visibly.** Every code step writes its failing tests before the code and commits them
   separately, first, with a message starting `test:` (Constitution IX). The Brief's "Behavior to
   test" list is the minimum set. Review rejects a step whose tests arrive in the same commit as the
   code they cover, or whose listed behaviors lack a test.
5. **Tests run the binary** and assert on stdout, stderr and the exit code, with `$HOME` pointed at a
   temporary directory and fake agent CLIs on a temporary `PATH`, as the existing command tests do. No
   test reads or writes the real `~/.config/gig/` or `~/.local/state/gig/`.
6. **Standards check at intake.** Each step changes the CLI surface, so its intake reads the toolkit
   standards that govern it (`shll standards`, then `shll standards <name>`) and records the result:
   `principles` and `help-dump` for every step, `skill` and `readme-extraction` for the docs,
   `shell-init` for U5, `config-home` for U9. A conflict with a standard stops the step and goes to
   the user.
7. **Consumer check at intake.** U1, U2, U7 and U8 change human output or an exit code. Before each,
   search `fab-kit` (`/home/sahil/code/sahil87/fab-kit`) and `hexokit`
   (`/home/sahil/code/sahil87/hexokit`) on `main` for callers that depend on the old behavior: a bare
   `gig`, an unregistered role name passed to `who`, `start` or `run`, the human form of `gig clis` or
   `gig models`. Report what is found in the intake. A caller that would break stops the step.
8. **JSON is additive.** No step renames, removes or retypes an existing field of a schema-1 envelope.
   A test in each step that adds a field asserts the old fields are still there.
9. **Docs with the code.** Each step updates `docs/site/skill.md` (then `just sync-skill`),
   `README.md`, the help text and help-dump expectations, and the memory files it touches, in the same
   change. The skill page never describes a command that does not exist yet.
10. **Merge mode** is not set by this plan. Resolve it the usual way and confirm it with the user.
11. **Nothing installs or restarts.** No step installs a binary or edits the user's real config. The
    release is the user's.

---

## Steps and dependencies

| ID | Step | Depends on | Size | Gate |
|---|---|---|---|---|
| **D1** | Docs catch-up: README, project context, test strategy | — | S | — |
| **U1** | The roster: `gig who --all`, and bare `gig` prints it | — | M | — |
| **U2** | Near-miss role names refused; suggestions for commands and presets | U1 | S | — |
| **U3** | Role shorthand `gig <role>`; reserved role names | U2 | M | — |
| **U4** | Short flags; a prompt argument for `gig run` | U3 | S | — |
| **U5** | Completion of roles, presets, CLIs, models, efforts and fields | U4 | M | — |
| **U6** | Effort checks: `--effort` warning; preset writes agree with `gig models` | U5 | S | open decision |
| **U7** | `gig doctor`; `INSTALLED` in `gig clis`; plain CLI descriptions | U6 | M | — |
| **U8** | Bounded `gig models` | U7 | S | — |
| **U9** | `gig preset edit`; `cp` description. **Superseded 2026-12-04, do not queue**: `edit` is parked and the `cp` description is part of step C1 of `26-12-04-gig-settings-contract.md` | U8 | M | superseded |
| **RU** | Release gig; update the installed `gig` | U8 merged | S | **user action** |

```
D1
U1 ─ U2 ─ U3 ─ U4 ─ U5 ─ U6 ─ U7 ─ U8 ─ U9 ─ RU
```

The order is by value: after U4 the daily typing is fixed, and a release cut at any point after U3 is
coherent. RU may be done earlier and again later.

---

## Briefs

### D1 — Docs catch-up (gig)

No code and no behavior change, so no fab change: edit, commit, PR.

- `README.md` says "There is no release yet" in the Install section and "Once there is a release" in
  Commands; Homebrew has `v0.2.0`. Bring both and `docs/site/install.md` in line with the release
  that exists.
- `fab/project/context.md` describes the repo as a scaffold with only the plumbing commands and lists
  two internal packages. Describe what is built and the packages under `src/internal/`.
- `fab/project/code-quality.md` says `test-alongside`; Constitution IX requires tests first. Set it to
  `tdd`.

### U1 — The roster (gig)

Build `gig who --all` per "The roster", then make a bare `gig` print it.

- The per-role resolution is the existing `lookupRequest.resolve`; `--all` loops over
  `roles.Registry.List()` order. Load the context and the hook set once, not once per role.
- A new renderer in `src/internal/render` for the table; a new envelope payload for the array.
- `runRoot` in `main.go`: no arguments runs the roster and prints the hint on stderr. `gig -h` and
  `gig help` are unchanged. The root `Long` says what a bare `gig` does.
- Update the memory requirement "A bare `gig` prints help" and the test that asserts it.

Behavior to test:
- `gig who --all` on an empty config root lists `session`, `worker`, `review`, `quick` in that order
  with the `claude` models and efforts, `PRESET` `claude`, `SOURCE` `built-in`.
- A registered role appears after the shipped four; two registered roles are in name order.
- `--preset claude-codex` shows `codex` on worker, review and quick, `SOURCE` `--preset`, and starts
  no hook.
- A hook that names a different preset for `review` than for the other roles gives that row its own
  `PRESET` and `SOURCE`; the hook is started once per role.
- `--all` with a role, `--cli`, `--model` or `--effort` exits 2.
- `--json`: `result` is an array in the same order; each entry carries the `gig who` fields and its
  own `sources`; the envelope has no top-level `sources`; an entry equals `gig who <role> --json`'s
  `result` and `sources` for the same inputs.
- An undefined `--preset` exits 1 with today's message; with `--json` the error envelope.
- A bare `gig` prints the same stdout as `gig who --all`, the hint on stderr, exit 0. `gig -h` still
  prints help.

### U2 — Names that are nearly right (gig)

One edit-distance helper in `src/internal/` and three users, per "Names".

- The role check goes in the shared lookup path (`roleOf` or `resolve` in `src/cmd/gig/lookup.go`) so
  `who`, `start` and `run` cannot differ. It needs the registry, so it runs after the context loads.
- `unknownCommandError` in `main.go` gains the suggestion. `presets.Set.UnknownError` gains it for
  every caller (`--preset`, `preset show`, `use`, `cp`, …).

Behavior to test:
- `gig who sesion`, `gig start sesion` and `gig run sesion` each exit 2 with the suggestion, start no
  agent and read no stdin; with `--json` they print the usage error envelope.
- `gig who triage` still warns, resolves as a worker and exits 0.
- A registered role one edit away from a shipped one (`reviews`) resolves normally: known names are
  never near misses.
- An unregistered name one edit from a registered role is refused with that role suggested.
- Distance 2 is a near miss only at six or more characters: `quikc` (a transposition, distance 1) is
  refused; a five-character name at distance 2 from `quick` is not.
- `gig wh` suggests `who`; `gig bogus` has no suggestion and keeps today's message; both exit 2.
- An unknown `--preset` one edit from a defined preset names it; one near nothing keeps today's text.

### U3 — `gig <role>` (gig)

Per "Role shorthand".

- Rewrite the arguments before cobra runs: when the first positional token is not a root command and
  is a known role, insert `start` before it. `newRootCmd` already receives the raw arguments, and
  `unknownCommand` already finds that token.
- The registry is needed before dispatch. A missing `$HOME` or unreadable `roles.d` falls back to the
  shipped roles here; the `start` path then reports the real error as it does today.
- `roles.Add` gains the reserved-name refusal. The command names come from the root command tree, so
  pass them in from `src/cmd/gig/role.go`; `internal/roles` must not import cobra.
- Root help (`Long` and an example) documents the shorthand. The help-dump tree is unchanged: the
  shorthand is not a command.

Behavior to test (fake agent on `PATH`):
- `gig review` starts what `gig start review` starts: same arguments, working directory and exit code.
- `gig review --cli codex -- --resume` and `gig --cli codex review -- --resume` both pass `--resume`
  to Codex.
- A registered role works: after `gig role add triage --by t`, `gig triage` starts it.
- `gig sesion` exits 2 as an unknown command, suggesting `session`; no agent starts.
- `gig triage` with nothing registered exits 2 as an unknown command: no worker fallback.
- `echo hi | gig quick` still starts interactively; it does not become `run`.
- `gig role add run --by t` exits 1 and writes nothing; the same for a hidden command name.
- A `roles.d` file that already registers `models`: `gig models` is still the command and
  `gig start models` still resolves the role.
- `gig review --json` with the agent missing from `PATH` prints the error envelope, as
  `gig start review --json` does.

### U4 — Short flags and a prompt argument (gig)

Per "Flags, and the prompt argument".

- `lookupRequest.addFlags` switches to the `P` variants. `valueFlags` in `main.go` learns the short
  forms, including the attached spellings.
- `launchArgs` allows a second positional for `run` only; `start` still allows one.
- The terminal check uses the file mode of stdin (`os.ModeCharDevice`); no new dependency.

Behavior to test:
- `gig who review -c codex -m gpt-5.6-sol -e xhigh -p claude-codex` equals the long-flag form.
- `gig who -c --json` treats `--json` as the CLI name: no envelope (the existing rule, for the short
  flag). `gig bogus -c x` still names `bogus`.
- `gig run quick "do it"` delivers `do it` on the agent's stdin for a `stdin` definition, as the last
  argument for `argument`, and after the flag for `flag:-p`; gig's own stdin is not read (the test
  leaves a writer open on it and the command still returns).
- `gig run quick "a" "b"` exits 2. `gig start quick "a"` exits 2.
- `echo hi | gig run quick` is unchanged and prints no hint. The terminal detector has a unit test.
- `gig run quick "x" -- --flag` puts `--flag` before the prompt in `argument` mode, as today.

### U5 — Completion (gig)

Per "Completion". Cobra's `ValidArgsFunction` and `RegisterFlagCompletionFunc`; the candidates come
from the loaders the commands already use.

- At intake, read `shll standards shell-init` and decide where the user enables completion: document
  `gig completion <shell>` in `docs/site/install.md`, or wire it through a `shell-init` command if
  the standard asks for one.
- The model candidates read the cache file through `internal/models` without the freshness check and
  without running a reader.

Behavior to test (through the binary's `__complete` command):
- Each row of the Completion table offers the listed names and nothing else, with a user preset, a
  registered role, a user CLI and a hook present in the temporary config.
- `--model` after `--cli codex` offers Codex's models only; with a cache entry present it also offers
  the cached ids.
- `preset rm` offers user presets and no shipped name.
- A registered hook is not started by any completion (the fake hook records its runs).
- With `$HOME` unset, completion prints no candidates and no error text.

### U6 — Effort checks agree (gig)

- The `--effort` warning per "Effort", raised in `resolve.Resolve` beside the existing warning for a
  CLI with no effort, so `who`, `start`, `run` and the roster all carry it.
- The preset-write side per the open decision for U6. Resolve it with the user at intake.

Behavior to test:
- `gig who review --effort ultra` (Claude) exits 0, passes `ultra` in `start` and `run`, and warns on
  stderr and in `warnings`. `--effort max` does not warn.
- `gig start review --effort ultra` prints the warning before the agent starts.
- The behavior chosen for preset writes, including: an effort in `can.effort` is accepted as today;
  an effort listed nowhere is still refused or warned per the decision; a write never runs discovery.

### U7 — `gig doctor` and an honest `gig clis` (gig)

Per "`gig clis` and `gig doctor`".

- The installed check reuses the lookup `launch.Prepare` does for `argv[0]`.
- `hooks.Outcome` records only the winner and warnings today. The `Here` section needs each hook's
  result, so `internal/hooks` gains a per-hook record. The resolve path keeps its behavior and cost.
- Moving provenance out of the shipped descriptions: check whether a test or the G1 memory
  (`docs/memory/resolution/agent-cli-definitions.md`, "the four shipped definitions with provenance")
  pins the text, and update both.

Behavior to test:
- `gig clis` shows `INSTALLED` `yes` for a CLI whose fake binary is on `PATH` and `no` otherwise;
  `--json` carries `installed` and every field it carried before.
- `gig doctor` with everything in place prints only `OK` lines and exits 0.
- The active preset's worker CLI missing from `PATH`: a `FAIL` naming the CLI and the role, exit 1. A
  CLI no role uses missing: `WARN`, exit 0.
- An unset `env` reference on a used CLI: `FAIL` naming the variable; its value never appears when
  set.
- A broken user preset file, a `config.yaml` naming an undefined preset and a hook whose binary is
  missing: one `WARN` each, exit 0.
- `Here`: with one hook that prints nothing and no `config.yaml`, the lines read hook `nothing to
  say` and the built-in marked as used; with a hook that answers, that hook is marked and its source
  text shown; a hook that sleeps past the limit shows `timed out`.
- `gig doctor --json` matches the result shape. `gig doctor` runs no discovery (a fake discovery
  command records its runs) and writes nothing under the config root or the state directory.

### U8 — Bounded `gig models` (gig)

Per "`gig models`".

Behavior to test:
- `gig models` prints one row per CLI with its model count, default and source, and the hint on
  stderr.
- `gig models codex` prints the per-model table it prints today.
- `gig models --json` and `gig models codex --json` are byte-for-byte what they were for the same
  inputs.
- Exit codes are unchanged: none answered is still exit 1 with each CLI named.

### U9 — Preset editing (gig)

> Superseded on 2026-12-04 by `26-12-04-gig-settings-contract.md`. Do not queue this step. The
> terminal `gig preset edit` is parked; the `cp` description is part of that plan's step C1.

Per "Preset editing". Resolve the open decision for U9 at intake, before any code.

- The editor is run with gig's stdin, stdout and stderr. The command line is the variable's value
  split on spaces, then the temporary file path; no shell.
- Validation and the atomic write are `presets.Editor`'s, the ones `put` uses.

Behavior to test (the "editor" is a script on the temporary `PATH` that rewrites its argument):
- Each row of the Preset editing table.
- `$VISUAL` wins over `$EDITOR`. An editor value with arguments (`myedit --wait`) is split and run.
- A new name opens the template; saving it unchanged writes no preset.
- An invalid edit leaves the original file byte-for-byte intact and names a temporary file that
  holds the edit.
- `gig preset cp claude mine` gives `mine` the description `Copy of claude`; `extends` and roles are
  copied as before.

### RU — Release gig (user action)

`just release minor`, then update the installed `gig`. After it, `gig` in any directory prints the
roster and `gig doctor` exits 0 on this machine.

---

## Open decisions (resolve at each step's intake)

| Step | Question | Recommendation |
|---|---|---|
| U1 | Whether the roster resolves roles one after another or at once. A hook is asked once per role, so four roles and one slow hook cost up to 4 × 300 ms in sequence | In sequence first; measure with the hexokit hook, and resolve at once only if a bare `gig` is slow in practice |
| U1 | Whether one role failing to resolve fails the whole roster or prints an error on that row | Fail the whole command, as the Reference says; revisit if it hides a usable roster |
| U3 | Whether the standards' "read or write is clear from the name" (principle 5) is met by `gig review` starting an agent | Yes: starting an agent is not a destructive write, and the root help states it. Record the reading at intake |
| U5 | Whether completion is enabled by documenting `gig completion <shell>` or through a toolkit `shell-init` command | Whatever `shll standards shell-init` asks of a tool that ships completions |
| U6 | How preset writes treat an effort that `can.effort` lacks but `gig models` lists for the model. Three options: **(a)** accept it when the model cache lists it for the preset's model on that CLI, reading the cache and never refreshing it; **(b)** widen the shipped definitions' `can.effort`; **(c)** turn the refusal into a warning, as for `--effort` | (a). (b) is wrong per model: `gpt-6-luna` has no `ultra`. (c) is the fallback if hexokit's settings page does not depend on the refusal |
| U9 | Whether reading `$VISUAL` and `$EDITOR` is allowed. Constitution VI and the config-home standard forbid environment variables as preference overrides for gig's own settings; these name the user's editor, not a gig preference | Allowed, as git does. If the standards check says no, drop `edit` from U9 and ship only the `cp` description |

## Non-goals

- Role aliases such as `fast` for `quick`. fab's `fast` became `quick` in the first cut; a second name
  for a role is a second vocabulary.
  *Amended 2026-12-04:* the role itself was renamed `quick` → `fast`, with no alias, in a release
  shared with fab-kit and hexokit. That settles the `gig fast` wish; role aliases stay a non-goal.
- gig writing a repo's `gig.yaml` (`gig preset use --repo`). The first cut decided gig never writes
  it.
- A resume or continue verb. `gig start -- --resume` works; a portable form needs each definition to
  describe resuming.
- Colors, pagers, or any output that changes with the terminal, other than the one stdin hint in U4.
  The [3 December menu amendment](../../../docs/wiki/gig-menu-study.html) adds the interactive bare command.
- Any change to how a role resolves, to the lookup order, or to the hook contract.
- Changes in fab-kit or hexokit. If the consumer check finds a caller that must change, that is a
  separate step and goes to the user.
