# gig, first cut — one owner for "which agent for what, and how to start it"

> **Draft, not ready for the operator.** Written 2026-12-01 from a `/fab-discuss` session in hexokit, on
> the day this repo was scaffolded. The command line and config shape are still to be discussed; the
> Steps table at the end is an outline, and it has no Briefs yet. Facts about fab-kit and hexokit were
> verified against fab 2.31.1 and hexokit `main` between 2026-11-23 and 2026-12-01.

**Problem.** Agent orchestration keeps asking one question: which agent CLI, model and effort for this
role, and how do I start it. Today the answer is split across two tools.

1. **fab-kit holds how to launch.** `fab agent`, the `clis` table, `agent.session`, `agent.workers`,
   `agent.profiles`, `agent.preset` and `agent_presets`, all in fab's config files.
2. **hexokit holds where it applies.** Per-group and per-workspace presets live in tmux options, and
   hexokit hands the chosen name to fab through `FAB_AGENT_PRESET`, but only on tabs it spawns.
3. **Each reaches into the other.** hexokit calls `fab agent` to start an agent even in a repo that does
   not use fab, and its Settings > Agents page edits fab's file through fab's CLI with duplicated
   validation. The `operator` role is hexokit's, but its model is set in fab's config.
4. **The seam leaks.** A shell opened by hand in a group with a preset does not get the preset, so
   `fab agent` typed there ignores it.

---

## Goal

```
            ┌──────────── gig ────────────┐
 fab  ────▶ │ agent CLI table             │ ◀──── hexokit
 (stages    │ roles · presets · overrides │       (groups, workspaces,
  → roles)  │ resolve · start · run       │        Settings UI)
            └─────────────────────────────┘
                     ▲
                 you, in any shell
```

- `gig` owns the agent CLI table, roles, presets and the lookup order.
- fab and hexokit become users of roles. Neither stores an agent choice or a launch command.
- Starting an agent by hand follows the same answer as an orchestrator would get in that place.

---

## Decisions already taken

| Decision | Choice | Why |
|---|---|---|
| A separate tool | Its own repo and binary, `gig`, not part of `fab` or `xk` | fab must run without hexokit, and hexokit must start agents in repos without fab; a neutral tool keeps both usable alone |
| Name | `gig` | Short and memorable. Checked 2026-12-01: free on Homebrew, not installed locally; the namesakes on npm, PyPI, crates.io and RubyGems are tiny or stale. Known drawback: one keystroke from `git` |
| Language | Go for now | Same build, release and Homebrew pipeline as the rest of the toolkit. Rust stays possible because the CLI is the only contract |
| Who owns roles | `gig`. fab and hexokit declare and use roles | Roles are no longer fab's alone: `operator` already belongs to hexokit |
| Toolkit membership | A shll toolkit tool, following the shll standards | Same install, update and help contracts as `wt`, `hop`, `tu`, `idea` |

## Design decisions (2026-12-01)

Options, precedents and reasons are in `docs/wiki/gig-design-options.html`.

| Decision | Choice |
|---|---|
| Command shape | Separate verbs: `gig who [role]` prints the decision, `gig start [role]` starts the agent interactively, `gig run [role]` runs it headless with the prompt on stdin. Resolving never starts anything |
| How the role is spelled | Positional; omitted means the default role |
| Who defines roles | gig ships a default role set, and consumers register any further roles so gig can list them all. An unknown role uses the default role with a warning. fab and hexokit derive their roles from gig's set instead of the other way round. The default set is a separate study |
| Per-repo file | `gig.yaml` at the repo root, as a suggestion ranked below the user's own config. Only role assignments are read from it, never launch commands |
| Lookup order | flag > context hook > user config > repo `gig.yaml` > role default. There is no environment layer |
| No environment overrides | gig reads no `GIG_*` preference variables, which keeps it within the toolkit's config-home standard. Scoped overrides come from the context hook: hexokit answers for the tab, then the group, then the workspace, so a preset can be set at any of the three and changes apply from the next lookup. Known gap: outside hexokit, a one-off `gig start --preset x` applies to that agent only; anything it starts later resolves from the machine default |
| Context hook | A registered command gig runs at resolve time; it prints a small JSON answer. Short timeout; on failure gig carries on without it |
| Agent CLI definitions | Data files, one per CLI. The shipped set lives in this repo and is embedded in the binary; files under `~/.config/gig/` override or add to it |
| One model through several CLIs | A CLI entry can extend another and add environment variables, named by reference so no key is stored |
| Default roles | Four: `session` (who you talk to; the default), `worker` (who does the work), `review` and `quick`. Every role other than `session` uses `worker`'s assignment when it has none of its own. Session and worker are kinds of agent, not launch modes: `gig start worker` is a worker you can talk to. Each agent CLI defines one model and effort per role; there is no strength scale. Study: `docs/wiki/gig-default-roles.html` |
| Role mapping | fab: `default` → `session`, `doing` and `hydrate` → `worker`, `review` → `review`, `fast` → `quick`. hexokit: the operator's unattended runs → `quick`, the operator chat → `session` |
| Presets | The only persistent configuration: a scope stores a preset name, and one preset is active (nearest scope wins; presets never merge). A preset may `extends` another. No per-role settings are saved outside a preset |
| Config layout | `~/.config/gig/` (the toolkit's config-home standard): `config.yaml` holds the chosen preset; `presets/<name>.yaml`, `clis/<name>.yaml` and `roles.d/<tool>.yaml` hold one item per file |
| Repo `gig.yaml` contents | A preset name plus preset definitions; role assignments only, anything else ignored with a warning |
| Writing presets | `gig preset put <name>` takes a whole preset as JSON on stdin (for tools); `gig preset set <name> <role>.<field> <value>` edits one field (for people); plus `cp`, `mv`, `rm`, `ls`, `show`, `use` |
| JSON envelope | Every `--json` output is `{ schema, result, sources }`. `sources` is the ordered list of layers (flag, environment, hook, config, repo, preset, cli), each with what it supplied; the first layer that sets a field wins |
| Context hook contract | Registered with `gig hook add <name> -- <command>`. Run on every lookup that has no explicit preset, with the caller's environment and working directory; 300 ms limit; prints `{ preset, source }`; no output, failure or timeout means skipped; hooks are asked in order and the first answer wins; no cache |
| Agent CLI definition | Argument lists with placeholders, no shell; an argument whose placeholder is empty is dropped with its flag; a `prompt: stdin \| argument` field; a model and effort per role; a `can` block for capabilities; `skill_prefix` |
| Registering a role | `gig role add <name> --by <tool> --about <text>` writes `roles.d/<tool>.yaml`. No parent: `session` is the only session role, and every other role uses `worker`'s assignment when it has none of its own. An unregistered name is treated the same way, with a warning |
| fab without gig | fab falls back to Claude Code with its default model for every role and says once that gig is missing. fab keeps no agent settings of its own |
| Migration | None for now. Later, a fab-kit migration deletes `agent.*`, `agent_presets` and `clis` from fab's config once fab uses gig, and moves fab's machine-wide config from `~/.fab-kit/config.yaml` to `~/.config/fab-kit/` to meet the config-home standard |
| Shipped presets | `claude` (the default; every role on Claude), `codex` (every role on Codex), `claude-codex` (session on Claude; worker, review and quick on Codex), `claude-kimi` (session on Claude; worker, review and quick on Kimi through the `kimi` CLI) |
| Shipped agent CLIs | `claude`, `codex`, `agy`, `kimi`; `opencode` when a preset needs it |
| Placeholders | Exactly four in an argument list: `{model}`, `{effort}`, `{dir}` (the name of the folder gig was called from) and `{role}` |
| Override flags | `--preset`, `--cli`, `--model`, `--effort`, for one launch only; extra arguments pass through after `--` |

## Properties the tool must have

From the discussion; each needs a concrete design before it is built.

1. ~~Overrides by environment variable~~ Dropped on 2026-12-01 in favour of the context hook; see
   Design decisions.
2. **Overrides on the command line**, ranked above the environment.
3. **Presets and overrides together.** A preset is a base; explicit fields at the same or a higher layer
   win; exactly one preset is active. (This is the rule fab 2.31.1 already implements.)
4. **Agent CLIs as data.** New CLIs can be added and shipped ones updated without a new binary, and a
   user's definition overrides a shipped one. Version-aware launch formats are deferred until a CLI
   actually breaks.
5. **One model through several CLIs.** "Harness" (Claude Code, opencode) is separate from "model"
   (kimi), so the same model can be reached through different harnesses.
6. **Open roles.** A consumer declares its roles with defaults; an unknown role falls back to a default.
7. **Resolve separate from launch.** One command prints the decision as versioned JSON, including where
   each value came from; another starts the agent.
8. **A context hook.** One generic "what applies here" input, so hexokit can supply a group's or
   workspace's preset without `gig` knowing tmux.
9. **Capability reporting** per CLI: headless support, effort levels, resume, skill prefix.
10. **A validated write API** (set, unset, list), so UIs never edit files.
11. **Fast and fail-open.** No daemon, no network on the resolve path, discovery cached.

---

## What moves, and what stays

**From fab-kit to gig**

| Today in fab | Notes |
|---|---|
| `clis` table (launch commands, per-role model and effort fills) | Becomes gig's agent CLI data |
| `agent.session`, `agent.workers`, `agent.profiles` | Role assignment |
| `agent.preset`, `agent_presets` | Presets |
| `fab agent`, `fab agent presets`, `fab agent models` | `fab agent` can remain as a thin alias |
| `internal/agent`, `agentmodels`, `spawn` (profile substitution) | Code to port |

**Stays in fab-kit:** `project.*`, `source_paths`, `test_paths`, `stage_hooks`, `docs_index`,
`checklist`, `consolidate`, `dispatch.*` (pane, native or headless), and the fixed stage → role mapping.
fab's machine-wide file keeps only `dispatch.*`.

**From hexokit to gig:** nothing is stored in gig, but hexokit stops calling `fab agent` and stops
editing fab's file. Settings > Agents and the spawn path call `gig`. The group and workspace options
(`@rk_ses_agent_preset`, `@rk_srv_agent_preset`) stay in hexokit, gain a tab-level sibling, and reach
`gig` through the context hook.

**Not in scope for the first cut:** hexokit's agent state hooks, transcript readers and text injection.
They are also per-CLI knowledge and may move later.

---

## Open design questions

| Area | Question |
|---|---|
| Kimi models | Which model and effort the `kimi` definition gives each of the four roles; fab ships that CLI with none filled in |
| hexokit tab option | The name and UI for a tab-level preset in hexokit, now that the hook can answer per tab |

---

## Outline of steps (no Briefs yet)

| ID | Repo | Step | Depends on |
|---|---|---|---|
| G0 | gig | Scaffold to shll standards: version, help-dump, skill, update, CI | done 2026-12-01 |
| G1 | gig | Agent CLI data and `resolve` for a role, with flag and environment overrides and JSON output | design settled |
| G2 | gig | Presets, machine and project config, validated set/unset/list | G1 |
| G3 | gig | `start` and headless `run`; export of the resolved choice into the session | G1 |
| G4 | gig | Context hook | G2 |
| R1 | — | First gig release; Homebrew formula; register with shll | G1–G4 |
| F1 | fab-kit | `fab agent` and dispatch resolve through gig; config migration; old keys read for one release | R1 |
| H1 | hexokit | Spawn path and operator launcher call gig; tab, group and workspace presets supplied through the context hook; `FAB_AGENT_PRESET` no longer passed | R1 |
| H2 | hexokit | Settings > Agents reads and writes through gig | H1 |

## Non-goals

- Running or supervising agents after they start.
- Knowing about tmux, panes, fab stages or any one orchestrator.
- Storing credentials.
- A UI of its own.
