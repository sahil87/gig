# Intake: The Toolkit's Usage Ping on `start` and `run`

**Change**: 261206-pp0g-shared-telemetry-ping
**Created**: 2026-12-06

## Origin

Adopted from the branch `telemetry-ping` (no PR yet). The code was authored off-pipeline and is being brought in through `/fab-adopt`. The human-confirmation checkpoint was answered by the orchestrating agent on Sahil's behalf: the facts in its brief are treated as confirmed.

The brief, in short:

> Add the shared telemetry ping to the `gig` CLI. Every tool in the HexoKit toolkit reports, at most once per UTC day it is used, that it ran. The rules live in one Go library that each tool imports (`github.com/sahil87/shll/src/telemetry` v0.1.0). The decisive constraint is Constitution III: gig must not ping on the resolve path. Ping only where a person or a tool starts or runs an agent through gig. For a verb that replaces the process with the agent CLI, decide how the ping gets its moment and justify it against Principle III. Make no other behaviour change.

## Why

Every HexoKit tool reports, at most once per UTC day it is used, that it ran: its name, its version, the machine's OS and CPU type, how it was installed, and a random ID shared by the tools on that machine. The public numbers are at https://telemetry.hexokit.com. gig was the tool in that list that sent nothing, so the numbers could not say whether anyone launches agents through it.

The rules exist once, in the shared sender. A tool that imports it only decides where to call it. For most tools that is "first thing in `main`, wait last thing". gig cannot do that, for two reasons:

1. **Constitution III.** Answering "who plays this role here" must not touch the network or block on a slow lookup. fab and HexoKit call `gig who` every time they launch an agent. A ping started in `main` would put a network request beside every one of those lookups.
2. **`gig start` never returns.** It replaces the gig process with the agent CLI (`syscall.Exec`), so a `Wait` placed after the command can never run.

Without this change gig stays invisible in the toolkit's numbers. With a naive version of it, a slow or broken collector could sit on the path that starts every agent, which is the failure Principle III exists to prevent.

Alternatives considered:

- **`Start` in `main`, `Wait` before exit.** Rejected: it pings on `who` and every other question, and never waits on `start`.
- **`Start` before the role resolves, `Wait` before the exec.** The ping would overlap the lookup and so finish sooner, but the process would be on the network while it answers the question, and a launch that fails (unknown preset, binary not on `PATH`) would count as use. Rejected.
- **A detached child process that sends the ping while the agent starts.** No added delay on `start`, but it needs a hidden command and a process that outlives gig, which sits badly with Constitution I, and the sender has no detached mode. Rejected as more risk than 300 ms once a day is worth.
- **Ping only on `run`**, the one launching verb that returns. Kept as the fallback if no arrangement held `start` within Principle III. It was not needed: see "The `start` path" below.

## What Changes

### The call: one function, two call sites

`src/cmd/gig/telemetry.go` (new) holds the tool name and the one function that starts a ping:

```go
const telemetryTool = "gig"

func startPing() *telemetry.Run {
	// nil: the caller has already decided this invocation counts as use.
	return telemetry.Start(telemetryTool, version, nil)
}
```

`version` is the `-ldflags "-X main.version=…"` variable in `main.go`. The third argument is `nil`, the sender's documented form for a caller that has already decided the invocation counts: gig decides by which command runs, not by looking at `os.Args`.

The sender owns every other rule and gig adds none: at most one ping per UTC day; nothing from a development build (a version that is not `x.y.z`, with one leading `v` accepted); nothing when `CI` is set, when `DO_NOT_TRACK` is set to anything but `0`, or after `shll telemetry disable`; nothing until 24 hours after a one-time notice, which it prints once to stderr and only on a terminal; an unanswered request keeps the next one away for 15 minutes. It never returns an error and recovers its own panics.

### Which commands ping

Commands that launch an agent ping. There are two call sites and they cover four ways in:

| Way in | Code path | Ping |
|---|---|---|
| `gig start [role]` | `startRole` in `start.go` | yes |
| `gig <role>` and `gig <alias>` | rewritten to `start` by `rewriteRoleArgs`, then `startRole` | yes |
| A choice in the role menu (bare `gig` on a terminal) | `runBare` calls `startRole` | yes |
| `gig run [role] [prompt]` | `runCmd` in `run.go` | yes |

Every other command never pings: `who` (including `--all` and `--json`), bare `gig` when it prints the roster, the menu when it is closed without a choice, `clis`, `chat`, `doctor`, `skills`, `events`, `models`, `preset`, `role`, `alias`, `hook`, `update`, `skill`, `help-dump`, `completion`, `--version` and `--help`.

A launch that fails before the agent starts does not ping either (a usage error, an unknown preset or CLI, a binary not on `PATH`, an unset env reference). The call sits after `launch.Prepare` has passed.

### The `run` path

```go
ping := startPing()
code, err := l.Run(cmd.InOrStdin(), cmd.OutOrStdout(), cmd.ErrOrStderr())
ping.wait()
```

The ping runs beside the agent. On every outcome, `wait` starts a fresh limit of 300 ms once `l.Run` returns. It returns when the sender finishes or the limit expires.

### The `start` path

```go
// Exec does not return, so this is the ping's only moment.
startPing().wait()
return l.Exec()
```

`Exec` replaces the process, so the ping gets a bounded wait immediately before it. How this holds against Principle III:

- **The answer is complete first.** The role has resolved and `launch.Prepare` has found the binary and built the environment before `startPing` runs. Nothing on the resolve path touches the network, and `who` shares none of this code.
- **It cannot fail the start.** The sender returns no error and recovers its own panics; gig ignores the outcome.
- **It is bounded.** `wait` returns when the sender finishes or after 300 ms, whichever comes first, then gig execs. A collector that accepts the connection and never answers can hold the start for at most 300 ms. A test pins this.
- **The bound includes stalled reads.** `startPing` calls `Start` in a goroutine. The same 300 ms covers both `Start`, including its file reads and notice lock, and the sender's `Run.Wait()`.
- **It is rare.** On most starts no ping is due and `wait` returns as soon as the sender finishes checking. A ping is due on the first launch of a UTC day. While the collector is unreachable, the sender allows one attempt per 15 minutes, so a dead network costs at most 300 ms per 15 minutes of starts.

### No other behaviour change

No command's stdout, stderr or exit code changes, and no help text changes. Two things are new and both come from the sender, on a release build only:

- Once per machine, the first launch from a terminal prints the sender's notice on stderr.
- The sender keeps `~/.config/shll/telemetry.json` (the install ID and the opt-out) and small files under `$XDG_STATE_HOME/shll/telemetry/` (default `~/.local/state/shll/telemetry/`).

### Dependency

`src/go.mod` requires `github.com/sahil87/shll/src/telemetry v0.1.0`. The module uses the standard library only (`go 1.21`). It brings `net/http` and `crypto/tls` into gig for the first time, which is where the binary size goes: 12,114,219 bytes before and 17,912,161 bytes after (linux/amd64, `CGO_ENABLED=0 go build -ldflags "-X main.version=…"`, the release workflow's flags). `gig who` takes the same time before and after, within noise (about 5.2 ms against 5.3 ms a call over 200 calls).

### Tests (`src/cmd/gig/telemetry_test.go`, new)

Written and committed before the wiring (Constitution IX): commit `cad2be0` holds the tests, and the four launch tests fail there; `d09b5cc` makes them pass.

The sender's endpoint is compiled in, and `telemetrytest.Isolate` is the only way to move it, from Go test code in the same process. So the tests that need a collector run gig's root command (`newRootCmd`) inside the test process against a local `httptest` server:

- `TestTelemetry_RunPingsOncePerDay`: a release build (`v1.2.3`, the form `release.yml` stamps) pings once on `gig run`; a second run the same day sends nothing; the next day's first run sends again. Each ping carries tool `gig` and version `1.2.3`.
- `TestTelemetry_DoNotTrackSendsNothing`: `DO_NOT_TRACK=1` sends nothing.
- `TestTelemetry_DevelopmentBuildSendsNothing`: `dev`, a `git describe` version and an empty version send nothing.
- `TestTelemetry_QuestionsNeverPing`: on a release build with a ping due, 24 invocations that answer a question (`who` in four forms, bare `gig`, `clis`, `models --cached`, `skills dirs`, `preset`, `role ls` and `role add`, `alias ls`, `hook ls` and `hook add`, `chat ls`, `events ls`, `doctor`, `skill`, `help-dump`, `--version`, `start --help`, `run --help`) and two launches that fail before the agent starts open no connection to the collector and leave no telemetry file. A `run` at the end then pings, which shows the rig would have sent.
- `TestTelemetry_StartPingsOnceThenHandsOver`: `start fast`, `fast`, `quick` and bare `start` each ping once and then exec the agent, which keeps gig's PID; a second start the same day sends nothing. The exec would replace the test process, so each start runs in a child copy of the test binary (`TestTelemetryStartHelper`), which calls `telemetrytest.Isolate` and then runs the root command. `TestMain` skips building the gig binary when it is that child.
- `TestTelemetry_StartIsNotHeldByASilentCollector`: against a collector that accepts the connection and never answers, the agent still starts, with gig's PID, in under 3 s (it takes about 0.3 s).

Two tests run the built binary (Constitution VIII) for the cases where nothing may be sent. Each runs `run`, `start`, the shorthand and `who` in a temporary `HOME` where the notice was shown long ago, and checks that the output and exit code are the agent's own, that no telemetry file appears, and that nothing tried to connect:

- `TestTelemetry_Binary_DevelopmentBuildSendsNothing`: the suite's own binary, which is a development build.
- `TestTelemetry_Binary_DoNotTrackSendsNothing`: a binary stamped `v1.2.3`, under `DO_NOT_TRACK=1`.

Both give the gig process a local proxy that refuses every connection and counts the attempts (`HTTPS_PROXY`). The sender uses Go's default transport, so a request to the real collector would go to that proxy. A failing test therefore cannot send a real ping, and an attempt shows up as a count above zero.

### Constitution 1.6.0

A minor bump, amended 2026-12-06:

- A new section, **Additional Constraints § Usage Telemetry**. gig sends the toolkit's ping through the shared sender and adds no field, switch or rule of its own, and never prints or logs a payload. It pings only where it launches an agent, after the role has resolved and the launch has passed its checks. A command that answers a question must not ping. The ping must not be able to fail a launch or hold one longer than the sender's 300 ms. The section also records how the sender's files sit with Principles I, IV, VI and VII.
- **Principle XI**'s last sentence gains an exception: "No other command writes outside gig's own config and state homes, except the toolkit's telemetry files (§ Usage Telemetry)." The sender's files are under `~/.config/shll/` and `~/.local/state/shll/`, outside gig's homes, so the sentence was untrue without it.

Checked and left unchanged:

- **Principle I** (no state in memory between invocations): the sender's state is in files.
- **Principle III**: unchanged. The new section states the rule that keeps the ping off the resolve path.
- **Principle IV** (neutral about its callers): the payload names no caller and gig passes the sender nothing about one.
- **Principle VI** (no preference from environment variables): `DO_NOT_TRACK` and `CI` are read by the sender and are the toolkit's switches, not gig preferences. The new section says so.
- **Principle VII** (no secrets): the install ID is random and is not a credential. The wording ("credentials") does not cover it.
- **Module Path Stability**: gig's module path is unchanged. The change adds a requirement, nothing more.

### README and project context

- `README.md` gains a **Telemetry** section above `## Development`, so it is inside the slice hexokit.com publishes (the readme-extraction standard). It says what is sent, when gig pings and that the resolve path never does, that `shll telemetry disable` or `DO_NOT_TRACK=1` turns it off, and links to https://telemetry.hexokit.com and to the contract at https://github.com/sahil87/shll/blob/main/src/telemetry/contract-v1.md. Both links are absolute.
- The README's sentence "`gig` reads no preference from environment variables (the model cache's state directory aside)" now also names the toolkit's telemetry switch.
- `fab/project/context.md` gains two convention lines: where the ping is sent from, and that tests never send a real one.

## Affected Memory

- `cli/telemetry`: (new) The usage ping: which commands ping and which never do, the `start` and `run` arrangements and why they hold against Constitution III, what the shared sender owns, the files it keeps, and how the tests reach a collector.
- `cli/commands`: (modify) The `gig start` and `gig run` requirement gains the ping and points to `cli/telemetry`.

## Impact

- **Code**: `src/cmd/gig/telemetry.go` (new, 23 lines), `src/cmd/gig/start.go` (+4), `src/cmd/gig/run.go` (+4).
- **Tests**: `src/cmd/gig/telemetry_test.go` (new, about 430 lines), `src/cmd/gig/main_test.go` (+5, the helper-process branch in `TestMain`).
- **Dependencies**: `src/go.mod`, `src/go.sum` (one new module, standard library only).
- **Docs and governance**: `README.md`, `fab/project/constitution.md` (1.5.0 to 1.6.0), `fab/project/context.md`.
- **Binary**: about 5.8 MB larger (12.1 MB to 17.9 MB), from `net/http` and `crypto/tls`.
- **Callers**: none. `who` and every JSON envelope are unchanged. fab and HexoKit see a difference only if they call `gig start` or `gig run` on a release build: at most 300 ms on the first `start` of a UTC day.
- **Release**: this change does not release. A release is what turns the ping on for users, and it needs Sahil's explicit decision.

## Open Questions

None.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Use the shared sender `github.com/sahil87/shll/src/telemetry` v0.1.0 with tool name `gig` and the ldflags-stamped `version` | Stated in the brief and confirmed on Sahil's behalf; the sender's allowlist contains `gig` | S:95 R:85 A:95 D:95 |
| 2 | Certain | Never ping on `who` or any other command that answers a question | Stated in the brief as the decisive constraint; Constitution III | S:95 R:80 A:95 D:95 |
| 3 | Certain | Ping after the role has resolved and `launch.Prepare` has passed, not at the top of the command | The brief asks that the resolve path stay off the network and that a start is what counts; a failed launch starts no agent. Moving the call is a two-line edit | S:75 R:90 A:80 D:70 |
| 4 | Confident | On `start`, call `Start` then `Wait` immediately before the exec (at most 300 ms, only when a ping is due) | The brief offers a bounded wait before the exec as the example and asks for it to stay within the sender's 300 ms. The alternatives are in § Why | S:75 R:85 A:75 D:65 |
| 5 | Certain | Pass `nil` as the sender's `args` | The sender documents `nil` for a caller that has already decided the invocation counts. gig decides by command, and the housekeeping invocations never reach either call site | S:60 R:95 A:85 D:75 |
| 6 | Confident | A menu choice pings; opening the menu and closing it without a choice does not | The brief lists the menu among the launching verbs; a closed menu starts no agent and prints the roster, which is a question | S:65 R:90 A:75 D:65 |
| 7 | Confident | Amend the constitution narrowly: one new section and one exception in Principle XI, as a minor bump to 1.6.0 | The brief allows a narrow amendment with a version and date bump. Principle XI's last sentence was untrue once the sender wrote outside gig's homes. The earlier exception to Principle X was also a minor bump | S:70 R:85 A:80 D:70 |
| 8 | Certain | Run the launch tests inside a Go test process, and keep the built-binary tests to cases where nothing is sent | Stated in the brief: the endpoint moves only through `telemetrytest.Isolate`. The helper-process form for `start` is the standard Go pattern for testing an exec | S:80 R:90 A:85 D:75 |
| 9 | Confident | Leave help text and `docs/site/skill.md` unchanged | The brief says no command's output may change, and help is output. The README carries the note the brief asks for | S:65 R:95 A:80 D:70 |

9 assumptions (5 certain, 4 confident, 0 tentative, 0 unresolved).
