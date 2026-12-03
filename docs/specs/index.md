# Specifications Index

> Specs are pre-implementation design intent, written by people. Nothing here yet:
> the first design lives in `fab/plans/` until it settles.

| Spec | Description |
|------|-------------|

## Wiki

Design studies. Each is a self-contained HTML page; open it in a browser.

| Page | Description |
|------|-------------|
| [gig Design Options](../wiki/gig-design-options.html) | The seven decisions behind gig's command line and config (2026-12-01): command shape, how a role is spelled, who defines roles, the per-repo `gig.yaml`, the context hook, how agent CLIs are described, and reaching one model through several CLIs. Each shows the options, what comparable tools do, and the decision taken |
| [gig Default Roles](../wiki/gig-default-roles.html) | The roles gig ships (decided 2026-12-01): `session`, `worker`, and two kinds of worker, `review` and `quick`; how fab's and hexokit's roles map onto them; presets as the only persistent configuration, with `extends` and one-launch overrides; the survey of role names in twenty coding tools; and the options set aside (seven roles, a strength scale) |
| [gig Contract Options](../wiki/gig-contract-options.html) | Nine decisions on gig's files, commands and contracts (decided 2026-12-01): config layout on disk, what a repo's `gig.yaml` may contain, how presets are written, the `gig who --json` shape, the context hook's contract, the agent CLI definition format, how a tool registers a role, what fab does without gig, and migration from fab's config. Each shows options, precedents and a recommendation |
| [gig Usability Study](../wiki/gig-usability-study.html) | How gig feels to a person at a terminal (2026-12-03): what a bare `gig` should do (print the roster), whether `gig <role>` should start that role (yes, for known roles only), twelve findings with what the build printed, and the nine steps that fix them. The operator plan is `fab/plans/sahil/26-12-03-gig-quality-of-life.md` |
