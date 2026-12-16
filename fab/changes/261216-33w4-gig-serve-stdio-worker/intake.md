# Intake: Hidden `gig serve --stdio` NDJSON v1 Worker

**Change**: 261216-33w4-gig-serve-stdio-worker
**Created**: 2026-12-16

## Origin

> Execute step G1 (Add hidden gig serve --stdio NDJSON v1 worker + os.Exit audit + round-trip & benchmark tests) of the plan at /home/sahil/code/sahil87/hexokit/fab/plans/sahil/26-12-16-zero-overhead-ipc-and-custom-tmux.md. Read the whole plan first (Decisions, Frozen Contract, Rules, and G1 Spec bind you), then implement only G1.

One-shot invocation targeting unit **G1** (Wave 1, parallel sibling-repo track) of the cross-repo plan `/home/sahil/code/sahil87/hexokit/fab/plans/sahil/26-12-16-zero-overhead-ipc-and-custom-tmux.md` (authored 2026-12-16). All architectural and wire-protocol decisions are locked by the plan's **Decisions Already Taken**, **Frozen Contract: `serve --stdio` NDJSON v1 Wire Protocol**, **Operator Unattended Execution Rules**, and **G1 Spec**.

## Why

1. **Cold `fork+exec` overhead on every `gig` call.**
   Callers such as HexoKit's daemon (`gigsettings`, `gigfacts`, `riff`) spawn a fresh `gig` Go process on every read/write — paying 3–16 ms on Linux and 15–50 ms on macOS per invocation, often in multi-call fan-outs (e.g., 3-way `gigsettings` fan-out plus post-write re-read, and async `gig chat stats` derivation).
2. **Consequence of not adding a persistent stdio worker.**
   HexoKit's `internal/stdioexec` worker pool (plan unit `P1`) probes `<tool> serve --stdio` and falls back to cold `exec.CommandContext` when absent. Without `gig serve --stdio`, every daemon `gig` invocation stays on the slow cold-exec path instead of dropping to ~0.2–0.5 ms steady-state round-trips.
3. **Why a stateless hidden `--stdio` NDJSON v1 worker over Go module imports or a daemon.**
   - Preserves **Constitution I (Single Binary, No Daemon)**: `gig serve --stdio` is NOT a background daemon and keeps **zero state in memory between requests**. Every request constructs a fresh Cobra command tree and reads files, flags, and environment fresh from disk/OS at call time; the process lives strictly for the lifetime of its caller's stdin pipe and exits `0` immediately on EOF.
   - Preserves **Constitution II (The CLI Is the Contract)** and HexoKit's independent-binary-upgrade rule: callers still speak exclusively through `gig`'s CLI args, exit codes, and stdout/stderr bytes, without coupling Go module versions.
   - Implementing the frozen 20-line NDJSON v1 contract standalone in Go stdlib (~100 lines) requires zero external dependencies, avoids `GOPROXY` release gates across `gig`/`fab-kit`/`hop`/`wt`/`hexokit`, and keeps `net/http` / `crypto/tls` out of the binary (Constitution § Usage Telemetry).

## What Changes

### 1. Hidden `gig serve --stdio` Command (`src/cmd/gig/serve_stdio.go` + `src/cmd/gig/main.go`)

Register a new hidden Cobra subcommand `serveCmd()` in `newRootCmd` (`src/cmd/gig/main.go`) alongside `helpDumpCmd()`:

- **CLI invocation & flags**:
  - `Use: "serve"`
  - `Hidden: true`, `SilenceUsage: true`, `SilenceErrors: true`, `Args: cobra.NoArgs`
  - Boolean flag `--stdio` (`BoolVar(&stdio, "stdio", false, ...)`)
  - Must NOT appear in `gig --help` or `gig help-dump` output (`Hidden: true` ensures `toolkit.BuildHelpDump` and `gig --help` exclude it automatically, while `reservedCommandNames` includes it so no role/alias shadows `serve`).
  - If `--stdio` is absent (`!stdio`), return `envelope.Usage("--stdio is required")` so `main.go`'s `report(...)` exits with code `2` (`toolkit.ExitInvalidArgs`).
  - `serve` itself never calls `startPing` (telemetry stays strictly launch-only per Constitution § Usage Telemetry).

- **Framing & stream isolation**:
  - Immediately on entry into `runServeStdio`:
    - Save original `protoIn := os.Stdin`, `protoOut := os.Stdout`, `protoErr := os.Stderr`.
    - Redirect `os.Stdout = protoErr` (before emitting the banner or entering the request loop) so stray writes outside a request can never corrupt NDJSON framing on `protoOut`.
  - Read lines from `protoIn` using `bufio.NewReaderSize(protoIn, 64*1024)` with a bounded line reader capped at **16 MiB** (`16 * 1024 * 1024` bytes) — **never** `bufio.Scanner` (whose default buffer is 64 KiB).
  - Every wire message written to `protoOut` is a single compact JSON object followed by `\n`, flushed immediately.

- **Startup banner (Worker → Client, Line 1)**:
  ```json
  {"protocol":1,"tool":"gig","version":"<version>"}
  ```
  ```go
  type serveBanner struct {
      Protocol int    `json:"protocol"`
      Tool     string `json:"tool"`
      Version  string `json:"version"`
  }
  ```
  Emitted immediately on startup with `Protocol: 1`, `Tool: "gig"`, `Version: version`, and flushed to `protoOut` before reading from `protoIn`.

- **Wire types (Request & Response)**:
  ```go
  type serveRequest struct {
      ID        uint64   `json:"id"`
      Args      []string `json:"args"`
      Dir       string   `json:"dir,omitempty"`
      Stdin     []byte   `json:"stdin_b64,omitempty"`
      EnvUnset  []string `json:"env_unset,omitempty"`
      TimeoutMS int      `json:"timeout_ms,omitempty"`
  }

  type serveResponse struct {
      ID       uint64 `json:"id"`
      ExitCode int    `json:"exit_code"`
      Stdout   []byte `json:"stdout_b64,omitempty"`
      Stderr   []byte `json:"stderr_b64,omitempty"`
  }
  ```
  Go's `encoding/json` marshals/unmarshals `[]byte` as standard base64 automatically, giving byte-exact fidelity for arbitrary binary, ANSI, and non-UTF-8 payloads.

- **Per-request execution semantics (sequential, 1 request at a time)**:
  1. **Malformed JSON / oversized line**: if a line exceeds 16 MiB or fails `json.Unmarshal`, respond with `serveResponse{ID: 0, ExitCode: toolkit.ExitInvalidArgs, Stderr: []byte(err.Error())}` and continue (never corrupt framing). Ignore empty/whitespace-only lines; EOF on `protoIn` returns `nil` (clean exit `0`).
  2. **Recursive guard**: if `len(req.Args) > 0 && req.Args[0] == "serve"`, respond immediately with `serveResponse{ID: req.ID, ExitCode: toolkit.ExitInvalidArgs, Stderr: []byte("serve cannot be invoked recursively")}` without constructing or executing a command tree.
  3. **Working directory**: save `origDir, wdErr := os.Getwd()`. If `req.Dir != ""`, call `os.Chdir(req.Dir)` — on error, respond immediately with `serveResponse{ID: req.ID, ExitCode: toolkit.ExitGeneralError, Stderr: []byte(err.Error())}`. Always restore `origDir` on `defer` (when `wdErr == nil`).
  4. **Environment unset**: for each name in `req.EnvUnset`, save `(old, existed := os.LookupEnv(name))` (preserving the first saved value if a name is duplicated), call `os.Unsetenv(name)`, and restore every entry in `defer` (`os.Setenv` if `existed`, `os.Unsetenv` otherwise).
  5. **Stdio capture (deadlock-free, 16 MiB cap)**:
     - Create `os.Pipe()` pairs for stdout (`outR, outW`), stderr (`errR, errW`), and stdin (`inR, inW`).
     - Start concurrent drain goroutines on `outR` and `errR` reading up to 16 MiB into buffers and draining any remainder to `io.Discard` so writers/subprocesses never deadlock on a full OS pipe buffer.
     - Feed `req.Stdin` into `inW` in a goroutine and close `inW` on completion (or close `inW` immediately when `len(req.Stdin) == 0` so readers see immediate EOF).
     - Assign `os.Stdin = inR`, `os.Stdout = outW`, `os.Stderr = errW` so BOTH Cobra's `cmd.OutOrStdout()`/`cmd.ErrOrStderr()` AND raw `fmt.Println`/`os.Stdout`/`os.Stderr` AND inherited child subprocess output are captured cleanly.
     - Close `outW` and `errW` and wait for both drain goroutines to finish BEFORE assembling `serveResponse`.
     - Restore `os.Stdin = protoIn`, `os.Stdout = protoErr` (never `protoOut`), `os.Stderr = protoErr` via `defer`.
  6. **Context & timeout**: create `ctx := context.Background()`; if `req.TimeoutMS > 0`, `ctx, cancel = context.WithTimeout(ctx, time.Duration(req.TimeoutMS)*time.Millisecond)` with `defer cancel()`. Pass `ctx` via `root.SetContext(ctx)`.
  7. **Fresh command tree & exact exit-code mapping**:
     - Construct `root := newRootCmd(req.Args)`. **Important**: `newRootCmd(rawArgs)` already runs `rewriteRoleArgs`, `normalizeCompletionArgs`/`normalizeEmptyShortValues`, and calls `root.SetArgs(args)` internally — do NOT overwrite `root.SetArgs` with `req.Args` afterward.
     - Bind `root.SetIn(inR)`, `root.SetOut(outW)`, `root.SetErr(errW)`, and `root.SetContext(ctx)`.
     - Execute `cmd, err := root.ExecuteC()`.
     - Map `err` using the exact same logic as `main()`:
       - `err == nil` → `exitCode = toolkit.ExitSuccess` (`0`).
       - `var exit *exitCodeError; errors.As(err, &exit)` → `exitCode = exit.code` (silent, output already written).
       - Otherwise → `exitCode = report(cmd, err, req.Args, outW, errW)` (writes `gig: <err>\n` to `errW` and JSON error envelope to `outW` when `--json` is requested in `req.Args`, returning `envelope.Classify(err)`'s exit code).
  8. **Panic containment**:
     - Wrap request execution in a `recover()` handler.
     - On panic: close capture pipes, restore `os.Stdin`/`os.Stdout`/`os.Stderr`, emit `serveResponse{ID: req.ID, ExitCode: toolkit.ExitGeneralError, Stderr: []byte(fmt.Sprintf("panic: %v", r))}` to `protoOut`, flush, and return `&exitCodeError{code: toolkit.ExitGeneralError}` so `main()` exits with status `1` (preventing worker reuse after potentially corrupted state, without calling `report(...)` onto `protoOut`).
  9. **Clean shutdown**: EOF on `protoIn` exits `0`.

- **Code quality**: decompose `serve_stdio.go` into focused helpers (`serveCmd`, `runServeStdio`, `readBoundedLine`, `handleServeRequest`, `executeServeRequest`, `withDirAndEnv`, `capturePipes`) to avoid god functions (>50 lines) per `fab/project/code-quality.md`.

### 2. `os.Exit` Audit (`src/cmd/gig/update.go`)

Full codebase audit of `os.Exit` across `src/` found only one direct `os.Exit` reachable from any subcommand `RunE`:

- **`src/cmd/gig/update.go:28`**:
  ```go
  // Before:
  if errors.Is(err, update.ErrBrewNotFound) {
      os.Exit(toolkit.ExitGeneralError)
  }

  // After:
  if errors.Is(err, update.ErrBrewNotFound) {
      return &exitCodeError{code: toolkit.ExitGeneralError}
  }
  ```
  `main.go` already checks `errors.As(err, &exit)` and calls `os.Exit(exit.code)` silently without invoking `report(...)`, preserving the exact single-line stderr hint required by `update`'s brew-not-found contract while preventing `gig update` from killing a `serve --stdio` worker.
- All other `os.Exit` occurrences in `src/` are strictly in `src/cmd/gig/main.go` (top-level exit handling) and `*_test.go` (`main_test.go`, `telemetry_test.go`).
- Note: `src/internal/launch/exec_unix.go:25` uses `syscall.Exec` for interactive `gig start`, which replaces the process by design and is never invoked over `serve --stdio` by HexoKit.

### 3. Tests & Benchmarks (`src/cmd/gig/serve_stdio_test.go`) — TDD (Constitution VIII & IX)

Per Constitution VIII (tested through the built binary) and Constitution IX / `code-quality.md` (tests first / TDD), write `src/cmd/gig/serve_stdio_test.go` running the compiled `gig` binary (`bin` from `main_test.go`) against isolated temp `$HOME` and fake `PATH`:

- **Hidden surface verification**:
  - `gig --help` does not contain `serve`.
  - `gig help-dump` JSON tree does not include `serve` (and existing `TestHelpDump_Envelope` continues to pass unchanged).
  - `gig serve` (without `--stdio`) exits with code `2` and non-empty stderr.
  - `gig serve --stdio extra` (unexpected positional arg) exits with code `2`.
- **Startup banner**:
  - First line of stdout is valid JSON with `protocol == 1`, `tool == "gig"`, and non-empty `version`.
- **Round-trip functional tests** (over a single persistent `gig serve --stdio` worker process):
  1. `--version` → `exit_code: 0`, stdout matches `gig version ...`.
  2. `preset ls --json` → `exit_code: 0`, valid schema-1 JSON envelope listing shipped presets.
  3. `role ls --json` → `exit_code: 0`, valid schema-1 JSON envelope listing shipped roles.
  4. `clis --json --full` → `exit_code: 0`, valid schema-1 JSON envelope with full CLI definitions.
  5. `who agent --json` with `dir` pointing at a temp repo containing `gig.yaml` AND `env_unset: ["TMUX", "TMUX_PANE"]` (with `agent` registered via `role add agent --by hexokit` in the test's temp `HOME`, plus a context hook verifying `TMUX`/`TMUX_PANE` are unset during the request and restored after, and `dir` selects the repo's `gig.yaml` preset while restoring the worker's cwd afterward). Also verify a shipped role (`who session --json`).
  6. Error envelope (`exit_code: 1`): e.g. `who session --preset no-such-preset --json` returns `exit_code: 1`, `stderr` contains `gig: `, and `stdout` carries the schema-1 JSON error envelope.
  7. Usage error (`exit_code: 2`): e.g. `who --bogus-flag --json` or unknown command returns `exit_code: 2`, stderr diagnostic, and JSON usage error envelope.
  8. Recursive `serve` rejection (`exit_code: 2`): `args: ["serve", "--stdio"]` returns `exit_code: 2`, stderr `"serve cannot be invoked recursively"`, and the worker stays alive for subsequent requests.
  9. Large payload (>128 KiB): request/response exceeding `bufio.Scanner`'s 64 KiB limit (e.g., >128 KiB stdin or stdout, such as large `preset put` / `clis --json --full` / `skill` or a fixture producing >128 KiB output) succeeds cleanly without truncation or pipe deadlock.
  10. `dir` error handling: non-existent `dir` returns `exit_code: 1` with error on stderr, and worker remains healthy for subsequent requests.
  11. `update` without `brew` on `PATH` inside `serve --stdio`: returns `exit_code: 1` with single-line hint on stderr and **does not kill the worker** (subsequent request still succeeds — directly verifies the `os.Exit` audit fix!).
  12. Clean EOF shutdown: closing worker stdin causes `cmd.Wait()` to exit cleanly with status `0`.
  13. Panic containment unit test (in-process test of the worker loop helper): a panicking request emits an `exit_code: 1` response containing the panic message and returns `&exitCodeError{code: 1}` so the worker exits cleanly instead of continuing.
- **Benchmark**:
  - `BenchmarkServeStdioRoundTrip`: starts one persistent `gig serve --stdio` worker and benchmarks steady-state round-trips (e.g., `role ls --json` / `preset ls --json`), verifying <1 ms/op steady-state latency over the pipe.
- **Full verification**:
  - `go test -race ./...` inside `src/` passes (including `TestHelpDump_Envelope`, telemetry no-`net/http` link check, and all existing tests).

## Affected Memory

- `cli/commands`: (modify) Document the hidden `gig serve --stdio` NDJSON v1 worker plumbing command (stateless per-request execution, hidden from `--help` and `help-dump`, included in `reservedCommandNames`, `update` brew-not-found converted from `os.Exit` to `exitCodeError`).

## Impact

- **Added**:
  - `src/cmd/gig/serve_stdio.go`
  - `src/cmd/gig/serve_stdio_test.go`
- **Modified**:
  - `src/cmd/gig/main.go` (register `serveCmd()` in `newRootCmd`)
  - `src/cmd/gig/update.go` (replace `os.Exit(toolkit.ExitGeneralError)` with `return &exitCodeError{code: toolkit.ExitGeneralError}`)
  - `docs/memory/cli/commands.md` (hydrated post-review)
- **Dependencies**: Zero new Go module dependencies; uses Go stdlib only (`bufio`, `bytes`, `context`, `encoding/json`, `errors`, `fmt`, `io`, `os`, `sync`, `time`). No `net/http` or `crypto/tls` linked.
- **Backward compatibility**: 100% backward-compatible. Visible CLI surface, `--help`, `help-dump`, exit codes, and JSON envelopes are unchanged.

## Open Questions

None — all wire-protocol and implementation decisions are locked by the plan.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Implement the frozen NDJSON v1 wire protocol (`serve --stdio`, banner `{"protocol":1,"tool":"gig","version":...}`, 16 MiB line/pipe caps, base64 stdio, sequential stateless per-request execution, recursive guard, panic→exit 1, EOF→exit 0) standalone in stdlib Go | Explicitly frozen in plan Decisions Already Taken, Frozen Contract, and G1 Spec; satisfies Constitution I (no daemon/state) and § Usage Telemetry (no network packages) | S:95 R:85 A:95 D:95 |
| 2 | Certain | Convert `src/cmd/gig/update.go:28` `os.Exit(toolkit.ExitGeneralError)` to `return &exitCodeError{code: toolkit.ExitGeneralError}` | Codebase audit confirmed it is the sole direct `os.Exit` reachable from subcommand `RunE`; `main.go` already handles `*exitCodeError` silently, preserving the single-line stderr hint | S:90 R:95 A:100 D:95 |
| 3 | Certain | Do not overwrite `root.SetArgs` after `newRootCmd(req.Args)` | `src/cmd/gig/main.go` already rewrites role shorthand, normalizes completion/empty short values, and calls `root.SetArgs(args)` inside `newRootCmd(rawArgs)` | S:85 R:90 A:100 D:95 |
| 4 | Certain | In `serve_stdio_test.go`, register `agent` in the isolated temp `$HOME` (via `role add agent --by hexokit`) before exercising `who agent --json` with `dir` and `env_unset: ["TMUX", "TMUX_PANE"]`, and also test a shipped role (`who session --json`) | `agent` is not a shipped role in `gig` (shipped roles are `session`, `orchestrator`, `worker`, `review`, `fast`; HexoKit registers `agent`); registering it in the fixture exercises the exact G1 spec command cleanly | S:80 R:95 A:90 D:85 |
| 5 | Confident | Respond with `{"id":0,"exit_code":2,"stderr_b64":...}` on malformed JSON or >16 MiB request lines and keep reading | Preserves NDJSON framing and aligns with exit code 2 usage-error convention without terminating the worker on a bad request line | S:60 R:90 A:85 D:75 |

5 assumptions (4 certain, 1 confident, 0 tentative, 0 unresolved).
