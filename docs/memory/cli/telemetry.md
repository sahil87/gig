---
type: memory
description: "Toolkit usage telemetry for gig. Covers launch-only eligibility, recording a use locally and starting the toolkit's uploader with no network request from gig, the 300 ms limit for start and run, the shared library's policy and files, and isolation of telemetry tests."
---
# Usage Telemetry

**Domain**: cli

## Overview

gig delegates usage telemetry to `github.com/sahil87/shll/src/telemetry` (v0.2.0). gig makes no network request for it. The library records a use in a local file and starts the toolkit's uploader, `shll telemetry flush`, which sends the ping. Constitution § Usage Telemetry sets the launch boundary, forbids a network request from gig, and bounds the time a launch can spend on telemetry.

## Requirements

### Requirement: Launch-only telemetry

Only [agent launch paths](/cli/commands.md) SHALL call the library. `gig start`, role and alias shorthand, and a launch from the role menu share `startRole`. `gig run` has its own call site. Both call `startPing` after the role resolves and `launch.Prepare` succeeds.

`gig who`, roster output, leaving the menu without a launch, help and completion, and all other non-launch commands never call the library, so they record no use and start no uploader. Argument errors, resolution failures and launch preparation failures return before either call site.

### Requirement: No network request, a recorded use and a detached uploader

gig MUST NOT make a network request for telemetry, and its binary MUST NOT link `net/http` or `crypto/tls`. The library's `Start` does local work only: two file locks with a 25 ms limit each, a few small reads, and one small write of the use (the UTC day, the release version and the install channel) to gig's state file. When a use is newly recorded it looks up `shll` on `PATH` and starts `shll telemetry flush` in its own session with the null device for input and output. The uploader therefore survives `start` replacing gig with the agent, and nothing it prints reaches gig's output.

The uploader is started at most once per UTC day, and again only after 15 minutes while that day's use is unsent. A machine with no `shll` on `PATH`, or one whose `shll` rejects the command, records the use and never sends it, unless a running HexoKit daemon sends it. A use not sent on its own UTC day is dropped. Neither case changes a launch's output, exit code or timing.

**Known limit.** After `start` hands over, the uploader is a child of the agent process, which does not wait for it. When the uploader exits it stays in the process table as a defunct entry until the agent exits. `run` keeps gig alive as the parent and reaps it.

### Requirement: Bounded wait

Telemetry MUST NOT fail a launch or add more than 300 ms of waiting. `startPing` runs the library's `Start` in a goroutine, so a file read that never returns (a stalled home directory) cannot hold a launch. Each call to `wait` uses one 300 ms deadline for `Start` to return and for `Run.Wait`. The limit is an upper bound: outside tests `Run.Wait` returns at once, so a launch normally continues as soon as the use is on disk.

- `start` waits immediately before `Exec` replaces gig with the agent.
- `run` calls `startPing` before `Launch.Run`, so recording happens beside the agent. A fresh wait of up to 300 ms begins when `Launch.Run` returns, including on errors and nonzero child exits.

**Known limit.** A `run` that passes preparation can record the day's use before it reads the prompt or starts the child. A failed prompt read in flag or argument mode, or a failed child start, can therefore count without an agent running.

### Requirement: Shared library policy and files

gig passes the tool name `gig`, its build-stamped version and `nil` arguments to the library. The library owns what is recorded, the UTC-day limit and the 15-minute pause before the uploader is started again. The uploader builds the payload: the tool and release version, OS, architecture, installation channel and random install ID. gig supplies no extra fields and MUST NOT print or log the payload.

The library records nothing from development builds, after `shll telemetry disable`, with a nonempty `CI`, or with a nonempty `DO_NOT_TRACK` value other than `0`. Its one-time notice can appear on terminal stderr. Recording requires a notice at least 24 hours old.

The toolkit keeps the install ID and opt-out in `~/.config/shll/telemetry.json`. It stores the notice and one state file per tool under `$XDG_STATE_HOME/shll/telemetry/`, with `~/.local/state/shll/telemetry/` as the fallback when `XDG_STATE_HOME` is unset or relative. gig writes `gig.json` there, with a `pending` use until the uploader has sent it, and takes the lock files beside both. It does not create the install ID. These are the toolkit files covered by the exception in Constitution Principle XI.

## Test coverage

`src/cmd/gig/telemetry_test.go` has two rigs.

- **Helper rig.** Cases that upload run gig in a child copy of the test binary under `telemetrytest.Isolate`, where the upload runs inside the child against a local collector. Each child keeps its endpoint and temporary home for its lifetime, including when an upload outlasts gig's wait. These cases exercise the UTC-day limit, launch and lookup paths, process replacement through `start` and the shorthand, a silent collector, and a stalled state read on both launch paths.
- **Built-binary rig.** A release-stamped binary runs with a temporary home, a recorded notice, a local proxy that refuses and counts connections, and a fake `shll` first on `PATH`. Every launch form records the day's use, starts `shll telemetry flush` once, opens no connection and passes the agent's output and exit code through. The question commands and failed launches record nothing and start no uploader. A `PATH` with no `shll`, and a `shll` that exits 2, change nothing about a launch. A development build and a release build with `DO_NOT_TRACK=1` record nothing.

`TestTelemetry_BinaryLinksNoNetworkCode` fails if `go list -deps` for `cmd/gig` contains `net/http` or `crypto/tls`.

No test starts a real `shll`, and none runs a release-stamped binary without a temporary home and either `DO_NOT_TRACK=1` or a `PATH` that holds a fake `shll` or none.

## Design Decisions

### Launch commands own the telemetry call

**Decision**: Call the library from `startRole` and `run` after successful preparation. Pass `nil` for the library's argument list because command dispatch has already established eligibility. Run `Start` off the launch path and bound the wait at the last point before process replacement or command exit.

**Why**: The resolve path must stay free of telemetry work under Constitution Principle III. Process replacement leaves no opportunity to wait afterward, and a stalled file read must obey the same limit as everything else on the launch path.

**Rejected**: A call in `main` would include lookups.

*Introduced by*: 261206-pp0g-shared-telemetry-ping

### The goroutine and the 300 ms limit stay without a network wait

**Decision**: Keep `startPing`'s goroutine and its 300 ms limit although the library no longer makes a request.

**Why**: `Start` still reads files, and a read on a stalled home directory can block forever. The goroutine is the only thing between that and a launch that never happens. The limit costs nothing on a healthy machine because the wait ends when `Start` returns.

**Rejected**: Calling `Start` inline is simpler and would be correct on a healthy disk, but it removes the protection against a stalled read. Dropping `Run.Wait` would break the test rig, where the upload runs in-process.

### gig does not manage the uploader

**Decision**: Leave starting `shll telemetry flush` to the library. gig neither looks for `shll`, reports its absence, nor waits for it.

**Why**: The uploader is the toolkit's, so gig stays neutral about it (Constitution Principle IV), and telemetry must not change a launch's output (Constitution Principle II). A hint that `shll` is missing would print on a launch path.

**Rejected**: Sending from gig brings a network client back into the binary (about 5.7 MB) and a network wait back onto the launch path.
