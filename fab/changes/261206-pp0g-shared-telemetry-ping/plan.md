# Plan: The Toolkit's Usage Ping on `start` and `run`

**Change**: 261206-pp0g-shared-telemetry-ping
**Intake**: `intake.md`

> Adopted change — code authored off-pipeline. Apply was skipped; this plan is reverse-engineered from the branch diff to feed hydrate.

## Requirements

### The ping and where it is sent from

gig sends the toolkit's usage ping through the shared sender, `github.com/sahil87/shll/src/telemetry` v0.1.0. One function in `src/cmd/gig/telemetry.go`, `startPing`, makes the call with the tool name `gig`, the ldflags-stamped `version` and `nil` arguments, because gig has already decided the invocation counts by the time it calls. The sender owns every other rule: once per UTC day, never from a development build, never when `CI` is set or `DO_NOT_TRACK` is set to anything but `0` or after `shll telemetry disable`, nothing until 24 hours after its one-time notice, and a 15-minute hold after a request that got no answer. gig adds no field, switch or rule, and never prints a payload.

### Which commands ping

Only a command that launches an agent pings: `gig start`, `gig run`, the `gig <role>` and `gig <alias>` shorthand (rewritten to `start`), and a choice in the role menu (which calls the same `startRole`). The call sits after the role has resolved and `launch.Prepare` has passed, so a launch that fails before the agent starts does not ping.

Every command that answers a question never pings and opens no connection: `who`, bare `gig` printing the roster, the menu closed without a choice, `clis`, `chat`, `doctor`, `skills`, `events`, `models`, `preset`, `role`, `alias`, `hook`, `update`, `skill`, `help-dump`, `completion`, `--version` and `--help`. This is what keeps Constitution III: resolving a role never touches the network.

### The `run` path

`gig run` starts the ping, runs the agent, then waits for the ping on every outcome. The ping runs beside the agent and gets what is left of the sender's 300 ms after the agent exits.

### The `start` path

`gig start` replaces the gig process with the agent, so nothing can run afterwards. It starts the ping and waits for it immediately before the exec. The wait ends when the ping finishes or after 300 ms. On most starts no ping is due and the wait returns at once. The ping cannot fail the start, and a collector that never answers holds it for 300 ms at most.

### Nothing else changes

No command's stdout, stderr, exit code or help text changes. On a release build the sender prints its one-time notice on stderr, on a terminal, and keeps its own files under `~/.config/shll/` and `$XDG_STATE_HOME/shll/telemetry/`.

### Tests

`src/cmd/gig/telemetry_test.go` runs gig's root command inside the test process against a local collector, behind `telemetrytest.Isolate`. It covers: one ping per UTC day on `run`; nothing under `DO_NOT_TRACK=1`; nothing from a development build; no ping and no connection from 24 question invocations and two failed launches on a release build with a ping due; one ping then the exec on `start`, the shorthand and an alias, through a child copy of the test binary; and a start that a silent collector cannot hold. Two tests run the built binary, a development build and a release-stamped one under `DO_NOT_TRACK=1`, and check that nothing is sent, with a refusing local proxy as the guard against a real ping. The tests were committed before the wiring.

### Constitution, README and project context

The constitution moves to 1.6.0. It gains Additional Constraints § Usage Telemetry and an exception in Principle XI for the toolkit's telemetry files, which sit outside gig's own config and state homes. The README gains a Telemetry section inside the published slice, with absolute links to the public numbers and the contract, and its sentence about environment variables names the telemetry switch. `fab/project/context.md` gains two convention lines.

### Design Decisions

#### Ping where gig launches an agent, after the role has resolved
**Decision**: `startPing` is called from `startRole` and from `run`, after `launch.Prepare` has passed. No other command calls it.
**Why**: Constitution III forbids the network on the resolve path, and fab and HexoKit call `gig who` on every agent launch. A ping after the answer is complete keeps that path untouched and counts only launches that reach an agent.
**Rejected**: `Start` in `main`, which pings on every question and never waits on `start`. `Start` before the role resolves, which puts the process on the network while it answers and counts failed launches.
*Introduced by*: 261206-pp0g-shared-telemetry-ping

#### `start` waits for the ping before the exec
**Decision**: `startRole` calls `startPing().Wait()` immediately before `l.Exec()`.
**Why**: The exec never returns, so this is the ping's only moment. The wait is the sender's own 300 ms at most, applies only when a ping is due (the first launch of a UTC day, or once per 15 minutes while the collector is unreachable), and cannot fail the start.
**Rejected**: A detached child process that sends while the agent starts: no delay, but it needs a hidden command and a process that outlives gig (Constitution I), and the sender has no detached mode. Pinging only on `run`: it would leave the main way people start agents uncounted.
*Introduced by*: 261206-pp0g-shared-telemetry-ping

#### gig passes the sender no arguments
**Decision**: `telemetry.Start(telemetryTool, version, nil)`.
**Why**: `nil` is the sender's documented form for a caller that has already decided the invocation counts. gig decides by command, and the housekeeping invocations never reach either call site.
**Rejected**: Passing `os.Args[1:]`, which would thread the raw arguments into two commands to repeat a decision already made.
*Introduced by*: 261206-pp0g-shared-telemetry-ping

#### Launch tests run in the test process; binary tests cover only silence
**Decision**: Tests that need a collector run `newRootCmd` in a Go test process behind `telemetrytest.Isolate`, with a child copy of the test binary for the exec. Tests on the built binary assert only that nothing is sent, behind a refusing local proxy.
**Why**: The endpoint is compiled in and moves only from Go test code in the same process. A release-stamped binary with a ping due would otherwise address the real collector.
**Rejected**: A seam in gig for the endpoint or for the exec, which would change the implementation only for tests (Constitution § Test Integrity).
*Introduced by*: 261206-pp0g-shared-telemetry-ping

## Tasks

- [x] Adopted: implementation authored outside the pipeline (see branch `261206-pp0g-shared-telemetry-ping`, formerly `telemetry-ping`). <!-- rework: review cycle 1 — the sender's Start reads its files before returning, so a stalled read can hold a launch; bound the whole ping on the launch path --> <!-- rework: review cycle 2 — the tests' stack-scan guard for a live sender fails under GODEBUG=tracebackancestors and misses gig's own goroutine; run every case that can send in a child process whose local endpoint is never restored -->

## Acceptance

- [x] Adopted: code already authored; a diff-only review runs in this pipeline.

## Assumptions

0 assumptions.

## Deferred Findings

- should-fix — `src/cmd/gig/run.go:72` — A run can send the day's ping before it has read the prompt or started the child. For example, an input error in Kimi's flag-based prompt mode leaves the collector counting a launch that never happened. Begin the run ping after the child starts successfully.
- should-fix — `src/cmd/gig/telemetry_test.go:195` — The test binary names the startup goroutine `github.com/sahil87/gig/cmd/gig.startPing.func1`. The guard searches for `main.startPing` and can miss this goroutine before it enters the telemetry package. After a startup timeout, cleanup can therefore restore the real endpoint while tracking is still enabled. Keep the endpoint local for the lifetime of an isolated test process, or synchronize explicitly with sender completion.
