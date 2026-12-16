# Plan: Hidden `gig serve --stdio` NDJSON v1 Worker

**Change**: 261216-33w4-gig-serve-stdio-worker
**Intake**: `intake.md`

## Requirements

### CLI: Hidden `gig serve --stdio` NDJSON v1 Worker

#### R1: Hidden `serve --stdio` Command Registration & Usage Guard
`gig` SHALL register a hidden `serve` Cobra subcommand (`Hidden: true`, `SilenceUsage: true`, `SilenceErrors: true`, `Args: cobra.NoArgs`) accepting a boolean `--stdio` flag on `newRootCmd` in `src/cmd/gig/main.go`. `serve` MUST NOT appear in `gig --help` or `gig help-dump` output, MUST be included in `reservedCommandNames`, MUST NOT trigger usage telemetry, and MUST NOT link `net/http` or `crypto/tls`. Calling `gig serve` without `--stdio` or with unexpected positional arguments SHALL exit with code `2` (`toolkit.ExitInvalidArgs`).

- **GIVEN** the compiled `gig` binary
- **WHEN** `gig --help` or `gig help-dump` is executed
- **THEN** neither output lists `serve`
- **AND** `gig serve` without `--stdio` exits with code `2` and prints a usage diagnostic to stderr

#### R2: NDJSON v1 Framing, Stream Isolation & Startup Banner
On entry to `gig serve --stdio`, the worker SHALL save the original `os.Stdin`, `os.Stdout`, and `os.Stderr` as protocol streams (`protoIn`, `protoOut`, `protoErr`), redirect `os.Stdout` to `protoErr` before writing anything, and immediately emit and flush the compact JSON startup banner `{"protocol":1,"tool":"gig","version":"<version>"}\n` to `protoOut` before reading `protoIn`. The worker SHALL read request lines using `bufio.NewReaderSize(protoIn, 64*1024)` bounded at **16 MiB** per line (never `bufio.Scanner`), decode `serveRequest` (`id`, `args`, `dir`, `stdin_b64`, `env_unset`, `timeout_ms`) and encode `serveResponse` (`id`, `exit_code`, `stdout_b64`, `stderr_b64`) using standard base64 for `[]byte` payloads. Empty/whitespace lines SHALL be ignored; malformed JSON or lines exceeding 16 MiB SHALL yield an `exit_code: 2` response without breaking framing; EOF on `protoIn` SHALL exit cleanly with status `0`.

- **GIVEN** a running `gig serve --stdio` process
- **WHEN** it starts and later receives EOF on stdin
- **THEN** line 1 on stdout is `{"protocol":1,"tool":"gig","version":"<version>"}`
- **AND** closing stdin causes the process to exit with status `0`

#### R3: Stateless Per-Request Execution, Isolation & Panic Containment
The worker SHALL process requests sequentially (one at a time) with zero persistent state between requests:
1. **Recursive guard**: if `len(req.Args) > 0 && req.Args[0] == "serve"`, respond immediately with `exit_code: 2` and stderr `"serve cannot be invoked recursively"`.
2. **Working directory**: if `req.Dir != ""`, save the current directory, call `os.Chdir(req.Dir)` (responding `exit_code: 1` with `err.Error()` on failure), and restore the original directory on `defer`.
3. **Environment unset**: for each key in `req.EnvUnset`, save its original `(value, existed)` state via `os.LookupEnv`, call `os.Unsetenv`, and restore on `defer`.
4. **Deadlock-free stdio capture**: create `os.Pipe()` pairs for stdin, stdout, and stderr; concurrently drain stdout and stderr up to 16 MiB (discarding any overflow so writers never block) and feed `req.Stdin` in a goroutine (or close immediately when empty); swap `os.Stdin`/`os.Stdout`/`os.Stderr` during execution and restore `os.Stdin = protoIn`, `os.Stdout = protoErr`, `os.Stderr = protoErr` on `defer`.
5. **Context & timeout**: attach `context.WithTimeout` when `req.TimeoutMS > 0` via `root.SetContext(ctx)`.
6. **Fresh command tree & exit-code parity**: construct `root := newRootCmd(req.Args)` (without overwriting `root.SetArgs`), bind `SetIn`/`SetOut`/`SetErr`/`SetContext`, execute `cmd, err := root.ExecuteC()`, and map errors through `*exitCodeError` and `report(cmd, err, req.Args, outW, errW)` identically to `main()`.
7. **Panic containment**: recover panics during request execution, emit `serveResponse{ID: req.ID, ExitCode: 1, Stderr: "panic: ..."}` to `protoOut`, flush, and exit the worker process with status `1`.

- **GIVEN** a running `gig serve --stdio` worker with `TMUX` and `TMUX_PANE` set in its environment
- **WHEN** requests invoke `--version`, `preset ls --json`, `role ls --json`, `clis --json --full`, `who` with `dir` and `env_unset: ["TMUX", "TMUX_PANE"]`, failing commands (exit `1` and exit `2`), recursive `serve`, and >128 KiB payloads
- **THEN** each response carries the matching `id`, exact CLI `exit_code`, and byte-exact `stdout_b64`/`stderr_b64`
- **AND** cwd and environment variables are restored after every request
- **AND** a panic emits an `exit_code: 1` response and exits the worker with code `1`

#### R4: Subcommand `os.Exit` Audit & Removal
No subcommand `RunE` reachable from `serve --stdio` SHALL call `os.Exit` directly. `src/cmd/gig/update.go` SHALL replace `os.Exit(toolkit.ExitGeneralError)` on `update.ErrBrewNotFound` with `return &exitCodeError{code: toolkit.ExitGeneralError}`, preserving the exact single-line brew-not-found stderr hint when run as a standalone CLI while keeping a `serve --stdio` worker alive.

- **GIVEN** `gig update` run without `brew` on `PATH`
- **WHEN** invoked standalone or over `gig serve --stdio`
- **THEN** standalone `gig update` exits `1` with the exact single-line hint on stderr
- **AND** inside `gig serve --stdio` it returns `exit_code: 1` with that stderr hint while keeping the worker alive for subsequent requests

#### R5: Binary Round-Trip Tests, Panic Containment Test & Steady-State Benchmark
`src/cmd/gig/serve_stdio_test.go` SHALL be written test-first (Constitution IX / TDD) and test the compiled `gig` binary (Constitution VIII) covering all frozen-contract behaviors, hidden-surface invariants, `update` without `brew` inside `serve --stdio`, panic containment (unit test), and `BenchmarkServeStdioRoundTrip` proving <1 ms steady-state round-trip latency over the pipe, with `go test -race ./...` passing cleanly.

- **GIVEN** the test suite in `src/`
- **WHEN** `go test -race ./...` and `go test -bench=BenchmarkServeStdioRoundTrip ./cmd/gig` run
- **THEN** every test passes with zero data races and steady-state pipe round-trip measures <1 ms/op

### Non-Goals
- Worker-internal caching (deferred per plan Decisions — workers stay strictly stateless per request).
- Changes to HexoKit or sibling repos (`fab`, `hop`, `wt`) — this change implements unit G1 in `gig` only.

### Design Decisions

#### Standalone Stdlib NDJSON v1 Worker (`gig serve --stdio`)
**Decision**: Implement the frozen NDJSON v1 protocol directly in `src/cmd/gig/serve_stdio.go` using Go stdlib only, constructing a fresh `newRootCmd(req.Args)` per request with `os.Pipe()` stdio capture.
**Why**: Eliminates 3–50 ms cold `fork+exec` overhead for callers like HexoKit while preserving Constitution I (stateless, no daemon), Constitution II (CLI as the sole contract, independent binary upgrades), and zero network/external dependencies.
**Rejected**: Importing `gig` as a Go module in callers (violates independent binary upgrades) or introducing a shared Go protocol module (creates cross-repo `GOPROXY` release gates across Wave 1 repos).
*Introduced by*: 261216-33w4-gig-serve-stdio-worker

## Tasks

### Phase 1: Tests First (TDD)

- [x] T001 Write failing binary round-trip tests, hidden-surface tests (`--help`, `help-dump`, missing `--stdio`), `update` brew-not-found worker survival test, panic containment test, and `BenchmarkServeStdioRoundTrip` in `src/cmd/gig/serve_stdio_test.go` <!-- R5 -->

### Phase 2: Core Implementation

- [x] T002 Implement hidden `serve --stdio` NDJSON v1 worker in `src/cmd/gig/serve_stdio.go` (focused helpers: `serveCmd`, `runServeStdio`, `readBoundedLine`, `handleServeRequest`, `executeServeRequest`, `withDirAndEnv`, `capturePipes`) and register `serveCmd()` in `src/cmd/gig/main.go` <!-- R1, R2, R3 -->
- [x] T003 [P] Replace `os.Exit(toolkit.ExitGeneralError)` with `return &exitCodeError{code: toolkit.ExitGeneralError}` in `src/cmd/gig/update.go` <!-- R4 -->

### Phase 3: Verification & Benchmark

- [x] T004 Run `go test -race ./...` and `go test -bench=BenchmarkServeStdioRoundTrip -benchmem ./cmd/gig` in `src/`, confirming all tests (including `TestHelpDump_Envelope` and telemetry link checks) pass and steady-state round-trip is <1 ms/op <!-- R1, R2, R3, R4, R5 -->

## Acceptance

### Functional Completeness

- [x] A-001 R1: `serve` is registered as a hidden subcommand in `src/cmd/gig/main.go`, absent from `gig --help` and `gig help-dump`, present in `reservedCommandNames`, and exits `2` when `--stdio` is omitted or extra args are given
- [x] A-002 R2: `gig serve --stdio` redirects `os.Stdout` to `protoErr` on entry, emits and flushes `{"protocol":1,"tool":"gig","version":...}` immediately, reads lines with a 16 MiB bounded reader (not `bufio.Scanner`), uses standard base64 fields, and exits `0` on EOF
- [x] A-003 R3: Per-request execution handles recursive `serve` rejection (`exit_code: 2`), `dir` chdir+restore, `env_unset` save+restore, deadlock-free 16 MiB-capped `os.Pipe()` stdio capture, `timeout_ms` context, fresh `newRootCmd(req.Args)` without clobbering `SetArgs`, `*exitCodeError`/`report(...)` exit-code parity, and panic recovery exiting the worker with status `1`
- [x] A-004 R4: `src/cmd/gig/update.go` returns `&exitCodeError{code: toolkit.ExitGeneralError}` instead of calling `os.Exit`, and no subcommand `RunE` under `src/cmd/gig/` or `src/internal/` calls `os.Exit`

### Behavioral Correctness

- [x] A-005 R4: Standalone `gig update` without `brew` still exits `1` with its exact single-line stderr hint, and inside `gig serve --stdio` returns `exit_code: 1` without killing the worker
- [x] A-006 R1: Existing `TestHelpDump_Envelope`, `gig --help`, and telemetry no-`net/http`/`crypto/tls` binary checks pass unchanged

### Scenario Coverage

- [x] A-007 R5: `src/cmd/gig/serve_stdio_test.go` verifies round-trips for `--version`, `preset ls --json`, `role ls --json`, `clis --json --full`, `who agent --json` (with `dir` and `env_unset: ["TMUX", "TMUX_PANE"]`) and `who session --json`, exit `1` error envelope, exit `2` usage error, recursive `serve` rejection, >128 KiB payload, non-existent `dir`, `update` without `brew`, panic containment, and clean EOF exit `0`
- [x] A-008 R5: `go test -race ./...` passes with zero races and `BenchmarkServeStdioRoundTrip` demonstrates <1 ms/op steady-state latency

### Edge Cases & Error Handling

- [x] A-009 R2: Malformed JSON lines and oversized (>16 MiB) request lines return an `exit_code: 2` response without corrupting framing or crashing the worker
- [x] A-010 R3: Stdio capture drains overflow past 16 MiB and closes write ends before waiting on drain goroutines, preventing pipe deadlock on large outputs or inputs

### Code Quality

- [x] A-011 Pattern consistency: `serve_stdio.go` follows `src/cmd/gig/` conventions (`xxxCmd() *cobra.Command`, `toolkit` exit constants, `envelope.Usage`, `report(...)`)
- [x] A-012 No unnecessary duplication: Reuses `newRootCmd`, `exitCodeError`, `report`, `toolkit.Exit*`, and `envelope.Usage` without duplicating CLI dispatch logic
- [x] A-013 Readability & focused functions: Helpers in `src/cmd/gig/serve_stdio.go` are concise and focused (avoiding god functions >50 lines without clear reason) with named constants (no magic numbers like raw `16777216`)
- [x] A-014 TDD discipline: Failing tests in `src/cmd/gig/serve_stdio_test.go` were written before the implementation that makes them pass

## Notes

- Check items as you review: `- [x]`
- All acceptance items must pass before `/fab-continue` (hydrate)
- If an item is not applicable, mark checked and prefix with **N/A**: `- [x] A-NNN **N/A**: {reason}`

## Deletion Candidates

- None — this change adds new functionality without making existing code redundant

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Use a single `serve_stdio.go` file in `src/cmd/gig/` decomposed into focused helpers (`serveCmd`, `runServeStdio`, `readBoundedLine`, `handleServeRequest`, `executeServeRequest`, `withDirAndEnv`, `capturePipes`) | Matches G1 spec file path (`src/cmd/gig/serve_stdio.go`) and `fab/project/code-quality.md` anti-pattern rule against god functions (>50 lines) | S:95 R:95 A:95 D:95 |
| 2 | Certain | Keep `newRootCmd(req.Args)` authoritative for `SetArgs` and only bind `SetIn`/`SetOut`/`SetErr`/`SetContext` in `executeServeRequest` | `src/cmd/gig/main.go` rewrites role shorthands and normalizes empty short values inside `newRootCmd` before calling `root.SetArgs(args)` | S:90 R:95 A:100 D:95 |
| 3 | Confident | Test panic containment in-process via a test-injected runner seam (`executeServeRequest` hook parameter on the internal loop function) | Built-binary subcommands have no intentional panic path; injecting a test runner into the unexported loop helper directly verifies the exact `recover()` → `exit_code: 1` response → `&exitCodeError{code: 1}` exit contract without modifying production commands | S:75 R:95 A:90 D:85 |

3 assumptions (2 certain, 1 confident, 0 tentative).
