# Intake: `gig start` and `gig run` (plan step G3)

**Change**: 261201-az12-gig-start-run
**Created**: 2026-12-01

## Origin

> Execute step G3 (`gig start` and `gig run`) of the plan at
> /home/sahil/code/sahil87/gig/fab/plans/sahil/26-12-01-gig-first-cut.md. Read the whole plan first
> (Decisions and Rules bind you), then implement only the G3 Brief.
>
> After /fab-new creates the change, run `fab status set-base-branch <new-change> 261201-s9gn-presets-extends-preset-commands`.

One-shot `/fab-new` from the operator queue (plan Rule 3, call 1: G1 → G2 → G3 → G4 → G5, each depending
on the one before). This change stacks on G2 (`261201-s9gn-presets-extends-preset-commands`, PR #2), so
its base branch is G2's branch, not `main`. The plan's **Decisions** table, **Reference: the contracts**
section and **Rules for the operator** bind this change; where a design study in `docs/wiki/` disagrees
with the plan, the plan wins. Only the **G3 Brief** is in scope: context hooks and role registration
(G4) and `gig models` (G5) are later steps.

The plan lists one open decision for G3, and two contract gaps were found at intake. All three were
asked and answered with the recommended option:

- **Interactive shell** (plan open decision) → *Exec directly*. gig runs the resolved argv itself, with
  no shell and no `$SHELL -i -c` wrap. A caller that launches from a non-interactive context (tmux
  `new-window`, fab's headless dispatch) wraps `gig start …` in the user's interactive shell itself, as
  fab (`spawn.WithInteractiveShell`) and hexokit already do today. Rejected: always wrapping (adds rc
  latency and noise, assumes a POSIX `$SHELL`, puts a shell back into a contract that says "no shell");
  an opt-in flag (extra surface for no current caller).
- **Unset `env` reference** → *Fail, exit 1*. When a definition says `env: { NAME: "$OTHER" }` and
  `$OTHER` is unset or empty in the caller's environment, `start`/`run` refuse to launch with a message
  naming both variables (never a value). Rejected: warn-and-skip (an agent would boot unauthenticated or
  against the wrong endpoint, with the cause hidden in a warning).
- **`--json` on `start`/`run`** → *Accepted, errors only*. Both accept `--json`; a gig failure before the
  agent starts prints the schema-1 error envelope on stdout (as every other command does). On a
  successful launch gig writes nothing to stdout, `--json` or not.

## Why

G1 and G2 answer "which CLI, model and effort plays this role here" (`gig who`), but nothing starts the
agent. Every caller must still take `result.command.start` from the JSON, apply the definition's `env`,
deliver the prompt in the CLI's own way and handle exit codes — that is exactly the per-caller
duplication gig exists to remove (plan Problem 3–4: hexokit calls `fab agent` just to launch, and a
hand-typed `fab agent` ignores the group's preset). G3 closes the loop: `gig start [role]` starts the
agent interactively and `gig run [role]` runs it headless with the prompt on stdin, both honouring the
same lookup as `gig who`.

Without G3, F1 cannot make `fab agent [role] [-- args]` become `gig start <role> …` nor
`fab agent --headless` use `gig run`, and H1's spawn path has no launcher to call. A person typing
`gig start worker` in any shell gets the same agent an orchestrator would get there (plan Goal).

Exec'ing directly (rather than via a shell) keeps Constitution V's "argument lists with placeholders and
no shell", keeps gig shell-agnostic (Constitution IV — it knows nothing of tmux or the caller), and costs
nothing on the common path: someone typing `gig start` in a terminal already has their rc exports.

## What Changes

All code lives under `src/` (module `github.com/sahil87/gig`, Go, cobra). Commands are thin
`xxxCmd() *cobra.Command` constructors in `src/cmd/gig/`; logic lives in `src/internal/`
(Constitution VIII). Exit codes come from `src/internal/toolkit/exit.go`; usage errors are
`envelope.Usage(...)` (exit 2), everything else operational (exit 1). Reuse what G1/G2 built —
`loadContext()`, `resolve.Resolve`, `resolve.Flags`, `printWarnings`, `usageArgs`, `roles.ValidName`,
`clis.Substitute`, the `report()`/`jsonRequested` error path in `main.go` — do not duplicate it. The
role-and-flags parsing `who` does (default `session`, name validation, `--preset/--cli/--model/--effort/--json`)
should be shared by `who`, `start` and `run` rather than copied three times.

Release targets are darwin and linux only (`.github/workflows/release.yml`), so `syscall.Exec` is
available; keep it behind a unix build constraint if convenient.

### 1. Command surface

```
gig start [role] [--preset P] [--cli C] [--model M] [--effort E] [--json] [-- args…]
gig run   [role] [--preset P] [--cli C] [--model M] [--effort E] [--json] [-- args…]
```

- `role` is positional, optional, defaults to `session`; an invalid name is a usage error (exit 2), as
  in `who`. At most one positional before `--`; more is a usage error.
- Everything after `--` is passed through to the agent verbatim (extra args). `--` with nothing after it
  is fine. `gig start --foo` (no `--`) is an unknown-flag usage error (exit 2).
- `--json` before `--` only affects failures (see §5). `--json` after `--` belongs to the agent
  (`jsonRequested` already stops at `--`).
- Resolution is identical to `gig who` for the same role and flags (same preset selection, same
  `--cli` re-derivation, same warnings). Unknown-role and "--effort ignored" warnings go to **stderr**
  before launch.
- **Nothing is written to gig's stdout before the agent starts**, on any path that launches.

| Command | Exit codes |
|---|---|
| `gig start` | the agent's (process replaced); 1 unknown preset/CLI, binary not on PATH, unset env reference, no `$HOME`; 2 usage |
| `gig run` | the agent's (passed through); 1 as above, or the CLI has no headless form; 2 usage |

### 2. `gig start` — replace the process

1. Resolve the role (as `who`). Print warnings to stderr.
2. Build the argv: `decision.Command.Start` (already substituted — `{model}`, `{effort}`, `{dir}`,
   `{role}`, with the empty-argument drop rule) followed by the extra args.
3. Build the environment (§4). On an unset reference: exit 1.
4. Look up `argv[0]` with `exec.LookPath` against the caller's `PATH`. Not found: exit 1 with an
   actionable message naming the CLI and the binary, e.g.
   `gig: CLI "codex" runs "codex", which is not on PATH; install it, or point ~/.config/gig/clis/codex.yaml at it`.
5. `syscall.Exec(path, argv, env)` — the gig process is replaced; the agent keeps gig's PID, stdin,
   stdout, stderr and **working directory** (gig never `chdir`s). Its exit code is the caller's exit
   code by construction. A failing `Exec` (e.g. permission denied) is exit 1 with the OS error.

Example (shipped `claude-codex` preset, worker on Codex):

```
$ gig start worker --preset claude-codex -- --foo
# execs: codex --dangerously-bypass-approvals-and-sandbox -m gpt-6-astra -c model_reasoning_effort=high --foo
```

### 3. `gig run` — headless, prompt on stdin

1. Resolve the role. Print warnings to stderr.
2. If `decision.Command.Run` is empty (definition has no `run`, `can.run` false): exit 1 **before
   reading stdin**, naming the CLI, e.g. `gig: CLI "nohead" cannot run headless (its definition has no run command)`.
3. Build the environment (§4); look up `argv[0]` (§2 step 4). Both fail exit 1 before reading stdin.
4. Deliver the prompt per the definition's `prompt` mode:

| `prompt` | argv | child stdin |
|---|---|---|
| `stdin` | `run… extra…` | gig's own stdin, connected directly (streamed, not buffered by gig) |
| `argument` | `run… extra… <prompt>` (prompt is the last argument) | empty (`/dev/null`) |
| `flag:<name>` (e.g. `flag:-p`) | `run… extra… <name> <prompt>` | empty (`/dev/null`) |

   For `argument` and `flag:` modes gig reads all of stdin and strips trailing newlines (as the shell's
   `"$(cat)"`, which fab uses today), then passes it as one argument. gig does not judge the prompt:
   an empty prompt is passed as an empty argument.
5. Start the child with `exec.Cmd` (child stdout/stderr = gig's stdout/stderr, streamed; working
   directory = the caller's). Forward `SIGINT`, `SIGTERM`, `SIGHUP` and `SIGQUIT` received by gig to the
   child, and do not let them kill gig while the child runs.
6. Exit with the child's exit code. A child killed by a signal exits gig with `128 + signal number`
   (shell convention). The agent's non-zero exit is **not** a gig failure: no `gig: …` line on stderr
   and no error envelope on stdout, even with `--json`. (`main.go`'s `report()` must not wrap it — e.g.
   a dedicated exit-code error type that `main` turns into `os.Exit(code)` silently.)

### 4. `env` references resolved at launch

A definition's `env` (after `extends` flattening) maps `NAME → "$OTHER"` (validated in G1 as
`^\$[A-Za-z_][A-Za-z0-9_]*$`; literal values already refused). At launch:

- The child environment is the caller's environment (`os.Environ()`) plus, for each entry,
  `NAME=<value of $OTHER in the caller's environment>`, overriding any existing `NAME`.
- If `$OTHER` is unset **or empty**: exit 1 before launching, e.g.
  `gig: CLI "kimi-or" needs $OPENROUTER_KEY (for OPENAI_API_KEY), which is not set`. Report the first
  missing one in sorted `NAME` order (deterministic). Never print a value (Constitution VII).
- gig adds nothing else to the environment and reads no preference from it (Constitution VI).

```yaml
# ~/.config/gig/clis/kimi-or.yaml
extends: kimi
env: { OPENAI_API_KEY: "$OPENROUTER_KEY" }
```

### 5. `--json` on failure

With `--json` before `--`, any gig failure before the agent starts (usage error, unknown preset or CLI,
no headless form, binary not on PATH, unset env reference, no `$HOME`) prints
`{ "schema": 1, "error": { "code": "usage" | "operational", "message": "…" } }` on stdout as well as
`gig: …` on stderr, through the existing `report()` path. On success gig prints nothing; stdout is the
agent's.

### 6. Help text and docs

- Root `Long` text: drop "starting agents … not implemented yet"; mention `start` and `run`.
- `start`/`run` `Long` text states: role defaults to session; same lookup as `gig who`; extra args after
  `--`; the prompt modes (run); exit codes; and that gig execs the CLI directly with no shell, so a
  caller in a non-interactive context that needs rc-file exports should run gig under its interactive
  shell (e.g. `$SHELL -i -c 'gig start worker'`). Include `Example:` blocks (examples after flags —
  `examplesAfterFlags`).
- `docs/site/skill.md` (then `just sync-skill`): describe `start` and `run`, remove "not implemented
  yet" / "until this page lists a start command" wording; stay within the 150-line budget test.
- `README.md`: remove `gig start`/`gig run` from "Still to come", describe them.
- Help-dump expectation in `src/cmd/gig/main_test.go` (`TestHelpDump_Envelope`): add `start` and `run`
  to the required command list.

### 7. Tests (written first, committed first with a `test:` message — plan Rule 5, Constitution IX)

Command tests build the binary and assert on stdout, stderr and exit code with `$HOME` in a temp dir
(plan Rule 6; extend the `runEnv`/`opts` harness in `main_test.go` as needed, e.g. to set `PATH` and
to capture the child PID). Fake agent CLIs are small `#!/bin/sh` scripts written into a temp `bin/`
directory placed on `PATH`, with matching user definitions in `$HOME/.config/gig/clis/`. Each fake
records its arguments (one per line, so empty arguments and spaces are visible), `pwd`, selected
environment variables, its `$$`, and its stdin to files in a temp record dir (passed to it via an env
var the test sets), then prints known text to stdout and stderr and exits with a chosen code.

Behavior to test (the Brief's list is the minimum; the last four come from the intake decisions):

- `gig start worker --preset claude-codex -- --foo` runs the shipped Codex `start` arguments
  (`--dangerously-bypass-approvals-and-sandbox -m gpt-6-astra -c model_reasoning_effort=high`) with
  `--foo` last, in the caller's directory (fake `codex` on `PATH`).
- `gig start` with no role launches the `session` decision; `--cli`/`--model`/`--effort` change the argv
  as they change `gig who`'s `command.start`.
- `gig start` replaces the process: the fake's `$$` equals the PID of the process the test spawned.
- `gig run quick` delivers the prompt by stdin, by last argument and by flag, for three user definitions
  using each `prompt` mode; the fake's stdout and stderr appear on gig's stdout and stderr unchanged and
  the fake's exit code (e.g. 7) is gig's exit code, with no `gig:` line and no envelope.
- `gig run` with extra args: they precede the prompt argument / prompt flag.
- `gig run` on a definition without `run` exits 1 with a message naming the CLI.
- An agent binary that is not on `PATH` exits 1 with an actionable message naming the CLI and binary
  (both `start` and `run`).
- `env` references are passed to the agent (`NAME` holds `$OTHER`'s value, overriding a caller `NAME`);
  nothing is written to gig's stdout before the agent starts (stdout equals exactly the fake's output).
- An unset or empty `env` reference exits 1 naming both variables, and the fake never runs.
- `--json` failure on `start`/`run` (e.g. unknown CLI, no headless form) prints the error envelope on
  stdout; a successful `run --json` prints only the agent's output.
- Usage errors: two positionals before `--`, an invalid role name, an unknown flag → exit 2.
- The help dump lists `start` and `run`.

## Affected Memory

- `cli/commands.md`: (modify) add `gig start` and `gig run` — arguments, `--` passthrough, process
  replacement, prompt delivery modes, env resolution, exit-code passthrough, `--json` errors-only, no
  shell wrap; update the overview that says starting agents is not implemented
- `resolution/agent-cli-definitions.md`: (modify) how `prompt` modes and `env` references are applied at
  launch (unset/empty reference is an error at launch, values never printed)

## Impact

- New: `src/cmd/gig/start.go`, `src/cmd/gig/run.go` (or one `launch.go`), their `_test.go` files with
  fake-CLI helpers; a small `src/internal/launch` package (argv assembly, env resolution, prompt
  delivery, binary lookup, signal forwarding, exit-code mapping) so commands stay thin.
- Modified: `src/cmd/gig/main.go` (register commands; silent exit-code passthrough; root help text),
  `src/cmd/gig/who.go` (share role/flag parsing), `src/cmd/gig/main_test.go` (help-dump list, harness
  options), `docs/site/skill.md` + `src/cmd/gig/skill.md`, `README.md`, the two memory files.
- No change to the resolver, presets, CLI definition format or the JSON envelope shape. No new
  dependencies.
- Downstream: F1 (`fab agent` → `gig start`/`gig run`) and H1 (hexokit spawn path) build on this.

## Open Questions

None outstanding — the plan's G3 open decision and the two gaps found at intake were answered (see Origin).

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Scope is the G3 Brief only; hooks (G4) and models (G5) are out | Operator instruction and plan Rule 3 | S:95 R:90 A:95 D:95 |
| 2 | Certain | Tests first in a separate `test:` commit; command tests run the built binary with temp `$HOME`, fake CLIs on a temp `PATH` | Plan Rules 5–6, Constitution VIII–IX, G3 Brief | S:95 R:85 A:95 D:95 |
| 3 | Certain | Exec the resolved argv directly, no `$SHELL -i -c` wrap; callers wrap gig when they need rc exports | Asked — user chose "Exec directly" (plan open decision) | S:95 R:70 A:90 D:90 |
| 4 | Certain | Unset or empty `env` reference fails the launch with exit 1 naming both variables, never a value | Asked — user chose "Fail, exit 1"; Constitution VII | S:95 R:80 A:90 D:90 |
| 5 | Certain | `start`/`run` accept `--json`, which shapes only gig's own pre-launch failures; success prints nothing from gig | Asked — user chose "Accept, errors only"; plan JSON decision | S:95 R:85 A:90 D:90 |
| 6 | Certain | `start` uses `syscall.Exec` after `exec.LookPath`; working directory unchanged | Brief says "replaces the process … same working directory"; release targets are darwin/linux only | S:90 R:85 A:90 D:90 |
| 7 | Confident | Extra args after `--` are appended after the substituted argv; for `run`, the prompt argument / prompt flag comes after them | Plan: `argument` mode is "appended as the last argument"; flag mode kept last for symmetry | S:75 R:85 A:75 D:70 |
| 8 | Confident | `stdin` mode connects gig's stdin straight to the child (streamed); `argument`/`flag:` modes read all stdin, strip trailing newlines like `"$(cat)"`, and give the child an empty stdin | Matches fab's current `"$(cat)"` delivery; streaming avoids buffering large prompts | S:65 R:85 A:75 D:65 |
| 9 | Confident | gig does not reject an empty prompt; it is passed as-is | gig is neutral about its callers and agents (Constitution IV); the agent decides | S:55 R:90 A:70 D:65 |
| 10 | Confident | `run` forwards SIGINT/SIGTERM/SIGHUP/SIGQUIT to the child, survives them while waiting, and maps a signal death to exit 128+N | Brief says exit codes pass through; shell convention for signal exits | S:60 R:85 A:80 D:75 |
| 11 | Certain | The agent's own non-zero exit is not a gig failure: no `gig:` stderr line and no error envelope | Brief: "pass its output and exit code through"; stdout belongs to the agent | S:80 R:85 A:85 D:80 |
| 12 | Confident | `run` checks headless support, env references and the binary before reading stdin | Failing before consuming the caller's stdin is cheaper and clearer; no contract says otherwise | S:60 R:90 A:80 D:75 |
| 13 | Certain | A missing binary message names both the CLI definition and the binary, and points at `~/.config/gig/clis/<cli>.yaml` | Brief asks for an "actionable message"; user definitions are the documented override | S:75 R:95 A:80 D:70 |
| 14 | Confident | Launch logic lives in a new `src/internal/launch` package; `who`/`start`/`run` share one role-and-flags parser | Constitution VIII (thin commands); code-quality "no duplicated utilities" | S:70 R:85 A:85 D:70 |
| 15 | Certain | Memory updates go into `cli/commands.md` and `resolution/agent-cli-definitions.md`; no new memory file | Existing domains already own commands and definition semantics | S:70 R:90 A:80 D:75 |

15 assumptions (9 certain, 6 confident, 0 tentative, 0 unresolved).
