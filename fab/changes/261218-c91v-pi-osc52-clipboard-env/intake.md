# Intake: Allow Boolean Toggle Literals in CLI `env` and Enable OSC 52 for `pi`

**Change**: 261218-c91v-pi-osc52-clipboard-env
**Created**: 2026-12-18

## Origin

> When connecting to a remote HexoKit host (HexoKit Desktop over HTTPS inbuilt tailnet) and selecting text in a `pi` fullscreen session, `pi` flashes "Copied!" top right, but nothing reaches the client's system clipboard. Root cause: `pi`'s `copyToClipboard` writes to the remote host's local clipboard (`xclip` on `DISPLAY=:10` or `pbcopy` on macOS) and only emits OSC 52 when `SSH_CONNECTION || SSH_CLIENT || MOSH_CONNECTION || PI_CLIPBOARD_OSC52 === "1"`. Decision from discussion (option 2a): allow trivial non-secret boolean toggle literals (`"0"`, `"1"`, `"true"`, `"false"`) in `gig` CLI definitions' `env` map, and set `PI_CLIPBOARD_OSC52: "1"` in `src/internal/clis/shipped/pi.yaml`.

## Why

1. **Broken clipboard copy in remote `pi` sessions**: When `pi` runs inside a remote multiplexer without `SSH_*` markers (such as HexoKit on Linux with `rk-gui`'s `DISPLAY=:10`, desktop Linux, or remote macOS), `pi`'s local clipboard write succeeds on the remote host (`xclip`/`pbcopy`), so `pi` never emits OSC 52 and flashes `"Copied!"` while the viewer's local clipboard stays untouched. `pi` provides `PI_CLIPBOARD_OSC52=1` explicitly for this case (and still writes to the local OS clipboard first, so local same-machine users are unaffected).
2. **`gig` owns agent CLI launch facts (Constitution V; HexoKit Constitution III)**: `pi` has no CLI flag for OSC 52 — it is env-only. Today `gig`'s `env:` map rejects all literal values (`src/internal/clis/raw.go`) to prevent secrets from landing in CLI YAML files (Constitution VII). That blocks non-secret boolean toggle env vars like `PI_CLIPBOARD_OSC52: "1"` from being declared as data in `src/internal/clis/shipped/pi.yaml`.
3. **Why a closed 4-value toggle allowlist over alternatives**:
   - Arbitrary literals would violate Constitution VII (No Secrets) by allowing credentials in YAML files.
   - A separate YAML key for one boolean toggle adds schema surface for callers (`who`, `clis show`, `switch --prepare`) that already consume `env: map[string]string`.
   - Restricting non-reference literals in `env` strictly to `"0"`, `"1"`, `"true"`, and `"false"` is provably non-secret by construction, keeps `env` as one uniform `map[string]string` across JSON/YAML envelopes, and lets `gig` stay neutral about callers (Constitution IV — no tmux/HexoKit check).

## What Changes

### 1. CLI definition `env` validation (`src/internal/clis/raw.go`, `src/internal/clis/definition.go`)
- Export helpers `IsEnvRef(val string) bool` (`^\$[A-Za-z_][A-Za-z0-9_]*$`) and `IsEnvToggle(val string) bool` (exact match to `"0"`, `"1"`, `"true"`, or `"false"`).
- Accept an `env` value when `IsEnvRef(val) || IsEnvToggle(val)`.
- Continue rejecting every other value (empty string, arbitrary strings, `${X}` brace forms, mixed-case `"True"`, etc.) with an error naming only the key and never echoing the rejected value:
  `env %q must be a $NAME reference or a boolean toggle ("0", "1", "true", "false"), not a literal value`.

### 2. Launch environment expansion (`src/internal/launch/launch.go`)
- In `launch.Env(cli, base, refs)`:
  - When `clis.IsEnvRef(val)` is true, keep existing behavior: look up `strings.TrimPrefix(val, "$")` in `base`, failing with `CLI %q needs $%s (for %s), which is not set` if unset or empty.
  - Otherwise (a validated toggle literal `"0"` / `"1"` / `"true"` / `"false"`), assign `values[name] = val` directly, replacing any existing `NAME` in `base` (uniform with `$OTHER` entries).

### 3. Doctor environment checks (`src/internal/doctor/report.go`)
- `gig doctor` `env:<cli>` checks only verify runtime `$NAME` references (`clis.IsEnvRef(val)`).
- Toggle literals are skipped by `envCheck`; a definition whose `env` contains only toggle literals (such as `pi`) does not emit an `env:<cli>` row. A definition with both `$NAME` references and toggle literals checks and reports only the `$NAME` references.

### 4. Shipped `pi` definition (`src/internal/clis/shipped/pi.yaml`)
- Add `env: { PI_CLIPBOARD_OSC52: "1" }` to `src/internal/clis/shipped/pi.yaml`.
- `gig clis show pi`, `gig who ... --cli pi --json`, `gig switch ... --cli pi --prepare --json`, `gig start ... --cli pi`, and `gig run ... --cli pi` expose/apply `PI_CLIPBOARD_OSC52=1`.

### 5. Skill bundle (`docs/site/skill.md`, `src/cmd/gig/skill.md`)
- Update `docs/site/skill.md` description of `env` to mention `$NAME` references or boolean toggle literals (`"0"`, `"1"`, `"true"`, `"false"`), and run `just sync-skill` to sync `src/cmd/gig/skill.md`.

## Affected Memory

- `resolution/agent-cli-definitions`: (modify) Document boolean toggle literals (`"0"`, `"1"`, `"true"`, `"false"`) alongside `$NAME` references in `env`, plus `pi`'s `PI_CLIPBOARD_OSC52: "1"`.
- `cli/commands`: (modify) Update `launch.Env` and `gig doctor` `env:<cli>` rules for toggle literals.
- `cli/json-envelope`: (modify) Note that `env` carries `$NAME` references and boolean toggle literals verbatim.

## Impact

- `src/internal/clis/`: `raw.go`, `definition.go`, `load_test.go`, `shipped/pi.yaml`
- `src/internal/launch/`: `launch.go`, `launch_test.go`
- `src/internal/doctor/`: `report.go`, `report_test.go`
- `src/cmd/gig/`: `clis_test.go`, `pi_test.go`, `launch_test.go`, `doctor_test.go`, `skill.md`
- `docs/site/skill.md`, `docs/memory/` (hydrate)
- Downstream consumers (`hexokit`'s `switchLauncher` and `gig start`) automatically inherit `PI_CLIPBOARD_OSC52=1` with no code change.

## Open Questions

- None — all design decisions were resolved in discussion.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Allow only lowercase `"0"`, `"1"`, `"true"`, `"false"` as literal `env` values alongside `$NAME` references | Explicitly agreed as option 2a; closed 4-value set can never carry a secret (Constitution VII) and stays within existing `map[string]string` `env` schema | S:95 R:95 A:95 D:95 |
| 2 | Certain | Apply `PI_CLIPBOARD_OSC52: "1"` unconditionally in `src/internal/clis/shipped/pi.yaml` (no `TMUX`/caller check) | Required by gig Constitution IV (Neutral About Its Callers); safe locally because `pi` still writes native clipboard first and also emits OSC 52 | S:95 R:95 A:95 D:95 |
| 3 | Confident | Toggle literals in `launch.Env` replace any existing `NAME` in the caller's environment, matching `$OTHER` entries | Uniform with `$OTHER` semantics in `launch.Env` and with `env K=V` in `switchLauncher`; users can still override via `~/.config/gig/clis/pi.yaml` | S:85 R:90 A:85 D:85 |
| 4 | Certain | `gig doctor` skips toggle literals in `env:<cli>` checks and emits no `env:<cli>` row when a CLI has only toggle literals | Only `$NAME` references can be unset in the caller's environment; checking `os.Getenv("1")` would be a bug | S:95 R:95 A:95 D:95 |

4 assumptions (3 certain, 1 confident, 0 tentative, 0 unresolved).
