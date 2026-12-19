# Specifications Index

> Specs are pre-implementation design intent, written by people.

| Spec | Description |
|------|-------------|
| [CLI Support Matrix](cli-support.md) | What it means for an agent CLI to be supported by `gig` — the 16 capability axes, active roster, and living support matrix updated with every change. |

## Wiki

Design studies. Each is a self-contained HTML page; open it in a browser.

| Page | Description |
|------|-------------|
| [gig Design Options](../wiki/gig-design-options.html) | The seven decisions behind gig's command line and config (2026-12-01): command shape, how a role is spelled, who defines roles, the per-repo `gig.yaml`, the context hook, how agent CLIs are described, and reaching one model through several CLIs. Each shows the options, what comparable tools do, and the decision taken |
| [gig Default Roles](../wiki/gig-default-roles.html) | The five roles gig ships and how fab and hexokit use them. The 2026-12-03 amendment adds `orchestrator`, which follows the session's CLI. The study covers worker-derived `review` and `quick`, preset overrides, the survey of twenty coding tools and agent frameworks, and the options set aside. The 2026-12-04 amendment renames `quick` to `fast`. |
| [gig Contract Options](../wiki/gig-contract-options.html) | Nine decisions on gig's files, commands and contracts (decided 2026-12-01): config layout on disk, what a repo's `gig.yaml` may contain, how presets are written, the `gig who --json` shape, the context hook's contract, the agent CLI definition format, how a tool registers a role, what fab does without gig, and migration from fab's config. Each shows options, precedents and a recommendation |
| [gig Usability Study](../wiki/gig-usability-study.html) | How gig feels to a person at a terminal (2026-12-03): what a bare `gig` should do (print the roster), whether `gig <role>` should start that role (yes, for known roles only), twelve findings with what the build printed, and the nine steps that fix them. The menu study amends the bare command on a terminal. The operator plan is `fab/plans/sahil/26-12-03-gig-quality-of-life.md` |
| [gig Menu Study](../wiki/gig-menu-study.html) | The five choices made on 2026-12-03 for the interactive role picker, including the preset tabs, one-launch model and effort changes, and quit behavior. Covers the terminal rule, the runnable mock and the options set aside, including a full grid and saved menu choices. On 2026-12-04 the build choice changed to Bubble Tea on the alternate screen. |
