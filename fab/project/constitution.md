# gig Constitution

## Core Principles

### I. Single Binary, No Daemon
`gig` SHALL ship as one self-contained Go binary. It MUST NOT run a daemon or keep state in memory between invocations; every answer is computed from files, flags and the environment at call time. Rationale: its callers are other tools and shells that cannot assume a service is up.

### II. The CLI Is the Contract
Other tools consume `gig` only through its commands and their machine-readable output. Any output a tool parses MUST be versioned JSON on stdout, with diagnostics on stderr and exit codes from the toolkit convention (`0` success, `1` operational failure, `2` usage error). No consumer may read `gig`'s config files directly, and `gig` MUST offer a validated write command for anything a UI needs to change. Rationale: one contract, so the implementation language and file layout can change without breaking callers.

### III. Fast and Fail-Open on the Resolve Path
Answering "who plays this role here" MUST NOT touch the network or block on a slow lookup. A missing or failing optional source (a context provider, a cache, a discovery result) SHALL be skipped with a warning, never turned into a hard failure. Rationale: a broken lookup must never stop an agent from starting.

### IV. Neutral About Its Callers
`gig` MUST NOT know about tmux, HexoKit, fab stages or any single orchestrator. Callers supply their context through documented, generic inputs (flags, environment, a context hook). Roles are names that callers declare; `gig` assigns no meaning to them beyond resolution. Rationale: the reason this tool exists is that the question was trapped inside two orchestrators.

### V. Agent CLIs Are Data
How to start an agent CLI, and how it takes a model and an effort level, SHALL be described in data that ships with the binary and that users can extend or override, not in per-CLI code paths. Rationale: new CLIs and changed flags should not need a code change.

### VI. No Secrets
`gig` MUST NOT store, print or log credentials. Where a CLI needs a key, config names the environment variable that holds it. Rationale: config files get committed and pasted.

### VII. Thin Commands, Tested Through the Binary
Subcommands are `cobra.Command` constructors under `src/cmd/gig/` that parse flags and call into `src/internal/`; logic lives in `internal/`. Every command SHALL have tests that run the built binary and assert on stdout, stderr and the exit code. Rationale: the binary's observable behavior is the contract in Principle II.

## Additional Constraints

### Test Integrity
Tests MUST conform to the implementation spec — never the other way around. When tests fail, the fix SHALL either (a) update the tests to match the spec, or (b) update the implementation to match the spec. Modifying implementation code solely to accommodate test fixtures or test infrastructure is prohibited. Specs are the source of truth; tests verify conformance to specs.

### Module Path Stability
The Go module path is `github.com/sahil87/gig`. Renames or relocations require a MAJOR constitution bump.

### Toolkit Standards

This tool is part of the shll toolkit and MUST conform to the toolkit's published standards. The standards are enumerated by running `shll standards` — each entry names what it governs; read one with `shll standards <name>`. Before changing the CLI surface, help output, README.md, or docs/site/, the change MUST be checked against the standards governing that surface. If shll is unavailable, the canonical sources are the sahil87/shll repository's docs/site/standards/ tree (rendered on https://shll.ai). Standards added or revised there bind this repo without further amendment to this constitution.

## Governance

**Version**: 1.0.0 | **Ratified**: 2026-12-01 | **Last Amended**: 2026-12-01
