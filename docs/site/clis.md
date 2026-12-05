# Supported agent CLIs

gig ships one definition file per agent CLI, embedded in the binary. Adding a
CLI is one YAML file; a user file in `~/.config/gig/clis/` can add or replace
one. Every fact below is reported by `gig clis show <name>` (authoritative),
and `gig clis --json --full` returns them all in one call. This page will grow
chat and lifecycle-event columns as those facts move into gig.

`Verified` is the CLI version the definition's facts were last checked
against. `gig doctor` runs each installed CLI's version command and warns when
it is newer. The `run` column says whether the CLI has a headless form.

| CLI | Binary | Process names | Headless run | Prompt | Efforts | Skills (user / project) | Verified |
|---|---|---|---|---|---|---|---|
| `agy` | `agy` | `agy`, `antigravity` | yes | `flag:-p` | — | `~/.gemini/config/skills`, `~/.agents/skills` / `.agents/skills` | 1.5.23 |
| `claude` | `claude` | `claude`, `claude-code` | yes | `stdin` | low, medium, high, xhigh, max | `${CLAUDE_CONFIG_DIR:-~/.claude}/skills` / `.claude/skills` | 2.1.332 |
| `codex` | `codex` | `codex` | yes | `stdin` | low, medium, high, xhigh | `${CODEX_HOME:-~/.codex}/skills`, `~/.agents/skills` / `.agents/skills` | 0.174.0 |
| `copilot` | `copilot` | `copilot` | yes | `flag:-p` | none, minimal, low, medium, high, xhigh, max | `${COPILOT_HOME:-~/.copilot}/skills`, `~/.agents/skills` / `.github/skills`, `.agents/skills`, `.claude/skills` | 1.0.121 |
| `gemini` | `gemini` | `gemini` (under `node`) | yes | `flag:-p` | — | `~/.gemini/skills`, `~/.agents/skills` / `.gemini/skills`, `.agents/skills` | 0.65.0 |
| `kimi` | `kimi` | `kimi`, `kimi-code` | yes | `flag:-p` | — | `${KIMI_CODE_HOME:-~/.kimi-code}/skills`, `~/.agents/skills` / `.kimi-code/skills`, `.agents/skills` | 2.9.0 |
| `opencode` | `opencode` | `opencode` | yes | `argument` | — | `${XDG_CONFIG_HOME:-~/.config}/opencode/skills`, `~/.claude/skills`, `~/.agents/skills` / `.opencode/skills`, `.claude/skills`, `.agents/skills` | 2.4.4 |

`gemini` was not installed when these facts were checked: its row follows the
Gemini CLI's documentation and hexokit's last checked values (`0.65.0`), and is
marked unverified in its definition. See the [install guide](install.md) to add
gig to a machine.
