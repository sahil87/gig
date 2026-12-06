---
type: memory
description: "Toolkit usage telemetry for gig. Covers launch-only eligibility, the 300 ms wait for start and run, the shared sender's policy and files, and isolation of telemetry tests."
---
# Usage Telemetry

**Domain**: cli

## Overview

gig delegates usage telemetry to `github.com/sahil87/shll/src/telemetry`. Constitution § Usage Telemetry sets the launch boundary and bounds the time a launch can spend waiting for the sender.

## Requirements

### Requirement: Launch-only telemetry

Only [agent launch paths](/cli/commands.md) SHALL invoke the sender. `gig start`, role and alias shorthand, and a launch from the role menu share `startRole`. `gig run` has its own call site. Both call `startPing` after the role resolves and `launch.Prepare` succeeds.

`gig who`, roster output, leaving the menu without a launch, help and completion, and all other non-launch commands never invoke the sender. Argument errors, resolution failures and launch preparation failures return before either call site.

### Requirement: Bounded wait

Telemetry MUST NOT fail a launch or add more than 300 ms of waiting. `startPing` starts the sender in a goroutine. Each call to `wait` uses one 300 ms deadline for the sender's startup, including file reads and locks, and for waiting on the request.

- `start` waits immediately before `Exec` replaces gig with the agent.
- `run` starts the sender before calling `Launch.Run`, so the sender can work while the agent runs. A fresh wait of up to 300 ms begins when `Launch.Run` returns, including on errors and nonzero child exits.

**Known limit.** A `run` that passes preparation can send the day's ping before it reads the prompt or starts the child. A failed prompt read in flag or argument mode, or a failed child start, can therefore count without an agent running.

### Requirement: Shared sender policy and files

gig passes the tool name `gig`, its build-stamped version and `nil` arguments to the sender. The sender owns the payload, the UTC-day limit and the 15-minute pause after an unanswered request. Its payload carries the tool and release version, OS, architecture, installation channel and random install ID. gig supplies no extra fields and MUST NOT print or log the payload.

The sender skips development builds, honors `shll telemetry disable`, a nonempty `CI`, and a nonempty `DO_NOT_TRACK` value other than `0`. Its one-time notice can appear on terminal stderr. Sending requires a notice at least 24 hours old.

The toolkit keeps the install ID and opt-out in `~/.config/shll/telemetry.json`. It stores notice and per-tool send state under `$XDG_STATE_HOME/shll/telemetry/`, with `~/.local/state/shll/telemetry/` as the fallback when `XDG_STATE_HOME` is unset or relative. These are the toolkit files covered by the exception in Constitution Principle XI.

## Test coverage

`src/cmd/gig/telemetry_test.go` uses child copies of the test binary and `telemetrytest.Isolate` for cases that can send. Each child keeps its local collector endpoint and temporary home for its lifetime, including when the sender outlasts gig's wait. The tests exercise the UTC-day limit, launch and lookup paths, process replacement through `start` and the shorthand, a silent collector, and a stalled sender state read on both launch paths. Separate built-binary tests check that a development build and a release build with `DO_NOT_TRACK=1` make zero connection attempts by using a local proxy that refuses connections.

## Design Decisions

### Launch commands own the telemetry call

**Decision**: Call the sender from `startRole` and `run` after successful preparation. Pass `nil` for the sender's argument list because command dispatch has already established eligibility. Run sender startup off the launch path and bound the wait at the last point before process replacement or command exit.

**Why**: The resolve path must remain network-free under Constitution Principle III. Process replacement leaves no opportunity to wait afterward, and a stalled sender file read must obey the same wait limit as an unanswered request.

**Rejected**: A call in `main` would include lookups. A detached sender would add a process that outlives the launch.

*Introduced by*: 261206-pp0g-shared-telemetry-ping
