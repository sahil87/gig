# Intake: Re-verify the agy Definition Against agy 1.5.28

**Change**: 261211-onot-reverify-agy-definition
**Created**: 2026-12-11

## Origin

> Re-verify the shipped agy definition against agy 1.5.28 (models, effort, discovery, screen, events)

Conversational. In a `/fab-discuss` session the user asked: "Does gig fully support agy and pi? (They were freshly installed on this system, so you can test them better.)" The agent ran gig v0.5.4 against the installed `agy` 1.5.28 (`/home/linuxbrew/.linuxbrew/bin/agy`, signed in) and found the shipped definition `src/internal/clis/shipped/agy.yaml` (`verified: "1.5.23"`) out of date. The user then asked for two fab intakes, this one for agy and a separate one for pi (`261211-d39m-ship-pi-agent-cli`), to be worked in parallel in forked sessions. The two changes are independent: neither depends on the other's code.

## Why

agy is a shipped agent CLI, but four of its five roles no longer start. The definition sets `gemini-3.1-pro-high` for `session`, `orchestrator`, `worker` and `review`, and agy 1.5.28 rejects it:

```
$ echo "Reply with exactly the word PONG." | gig run worker -c agy
Error: invalid model selection (--model "gemini-3.1-pro-high" --effort ""): model gemini-3.1-pro-high is not recognized as a known model or custom model in settings
Available models:
  Gemini 4 Carbon (Medium)
  ...
exit=1
```

The same run with an available model works: `gig run worker -c agy -m gemini-4-carbon-medium` printed `PONG`, exit 0.

agy has also gained a separate effort flag that gig ignores. `agy --help` (1.5.28) lists `--effort  Reasoning effort for the current CLI session (none|low|medium|high|xhigh|max)`, and `agy -p "Reply PONG" --model gemini-4-carbon --effort low` returned `PONG`. gig's definition still has no `can.effort` and bakes the level into the model id, so `gig who worker -c agy --effort high` warns `CLI "agy" takes no effort; --effort ignored`. Users and fab/hexokit therefore cannot choose an effort for agy, and the role table can only offer the effort levels that happen to be baked into model names.

If this is not fixed, every caller that picks agy for a role other than `fast` fails at launch, and `gig models agy` keeps listing a model that no longer exists (the only rows today are the two definition models, `gemini-3.1-pro-high` and `gemini-3.6-flash-low`).

The fix belongs in data, not code (Constitution V: Agent CLIs Are Data). The one code question is model discovery, which needs a built-in reader because agy's listing is not JSON.

## What Changes

### 1. Models and effort in `src/internal/clis/shipped/agy.yaml`

Facts observed on 2026-12-11 with agy 1.5.28:

- `agy models` prints `Fetching available models...` then one `<id>\t<label>` line per model. Ids seen include:
  `gemini-4-carbon-{low,medium,high}`, `gemini-4-neon-{low,medium,high,xhigh}`, `gemini-4-hydrogen-{low,medium,high,xhigh}`, `gemini-4-argon-{low,medium,high}`, `gemini-3.8-flash-{low,medium,high}`, `gemini-3.7-flash-{low,medium,high}`, `gemini-3.6-flash-{low,medium,high}`, `gemini-3.5-flash-{low,medium}`, `gemini-3.5-flash` (labelled "Gemini 3.5 Flash (High)"), `gemini-3.1-pro-low-thinking`, `gemini-3.1-flash-lite-preview`, `gemini-3-flash-preview`, `gemini-pro-orchestrator` ("Orchestrator").
- `gemini-3.1-pro-high` is gone; `gemini-3.6-flash-low` still exists.
- `agy --model gemini-4-carbon --effort low` works: a bare family id combined with `--effort` is accepted.
- agy's own error message prints `--model "<m>" --effort "<e>"`, which shows the two are now separate inputs to agy.
- `--effort` takes `none|low|medium|high|xhigh|max`.

Proposed shape (re-check each flag against `agy --help` during apply):

```yaml
start: [agy, --dangerously-skip-permissions, --model, "{model}", --effort, "{effort}"]
run:   [agy, --dangerously-skip-permissions, --print-timeout, 120m, --model, "{model}", --effort, "{effort}"]
can: { run: true, effort: [none, low, medium, high, xhigh, max], native: false }
roles:
  session:      { model: gemini-4-carbon, effort: high }
  orchestrator: { model: gemini-4-carbon, effort: medium }
  worker:       { model: gemini-4-carbon, effort: high }
  review:       { model: gemini-4-carbon, effort: high }
  fast:         { model: gemini-3.8-flash, effort: low }
verified: "1.5.28"
```

Before choosing the role models, the apply agent must confirm:

- **How `{effort}` placeholders behave when the effort is empty.** Read `src/internal/clis` placeholder substitution (and `docs/memory/resolution/agent-cli-definitions.md`). Find out whether an empty `{effort}` drops the flag pair or passes an empty value. claude's definition uses `--effort "{effort}"` the same way, so follow whatever claude relies on.
- **That every bare family id works with every effort level.** Check which `<family> --effort <level>` combinations agy accepts (e.g. `gemini-4-carbon --effort xhigh`; carbon lists no xhigh variant) and what agy does with an unsupported pair. If the levels differ per family, record per-model efforts through discovery (see §2) rather than one `can.effort` list claiming too much.
- **That the chosen ids work through gig.** Run `gig run <role> -c agy` for each role with a trivial prompt, as was done above.

Note: on the authoring machine, `gemini-3.6-flash` returned a 404 "Publisher model … was not found or your project does not have access to it". That is the account's enterprise project/region (`noon-lab-shared-dev`), not gig. Pick the `fast` model from ones that work for a normal account, and do not treat that 404 as a definition fault.

### 2. Model discovery for agy

Today `gig models agy` shows only definition rows (`docs/memory/resolution/model-discovery.md`: "`agy` has no discovery"). `agy models` has no JSON flag (`agy models --help` lists only `-h/--help`), so `discover: {argv: [...]}` cannot be used: the argv reader requires a JSON array on stdout. Add a built-in reader `agy` in `src/internal/models/agy.go`, selected by `discover: { reader: agy }`, which parses the tab-separated `<id>\t<label>` lines and skips the `Fetching available models...` line and blanks.

Two design points:

- **Timeout.** `time agy models` took **4.15 s** wall time (it fetches over the network). The shared `DiscoveryTimeout` is 3 s, so with today's limit agy discovery would time out every time. Options: (a) raise the limit for all CLIs, (b) let a definition or reader carry its own limit, (c) ship the reader anyway and accept that it falls back to definition models plus a warning. <!-- assumed: per-reader or per-definition timeout preferred over raising the global one, since the global bound keeps `gig models` fast and one slow CLI must not delay the others -->
- **Efforts per row.** Model ids encode effort variants (`gemini-4-neon-xhigh`). If the definition moves to bare family ids with `--effort`, consider folding `<family>-<level>` rows into one `<family>` row whose `efforts` are the observed levels. Then `gig models agy` and the menu's model picker offer families plus efforts, consistent with the new `start` argv. Otherwise list the ids verbatim. Decide in the plan and record the decision.

Discovery runs only for `gig models` and the menu's `m` picker, never on the resolve path (Constitution III; model-discovery memory "Ordinary execution of who, start, run … SHALL NOT run discovery").

### 3. Screen facts (`screen.composer`)

The definition's comment says the composer glyph was not observed because agy 1.5.23 was signed out. agy is now signed in on this machine, so the composer can be observed. Start `agy` in a tmux pane, `tmux capture-pane -p`, and record the input-line glyph in `screen.composer` and any login wall text in `screen.walls`, as claude's definition does. Re-check the paste chip pattern `\[Pastedtext#\d+(?:\+\d+lines?|\d+chars?)?\]` by pasting multi-line text. Replace the comment with what was observed and the version observed on.

### 4. Events (`events:`)

The current mapping covers `session_start` (`SessionStart`), `turn_start` (`PreInvocation`) and `idle` (`Stop`), with the note "No permission event is hooked, so agy never reports waiting". Re-check agy 1.5.28's hook event names, using the binary's strings or any docs/changelog (`agy changelog`), for events that map to `tool_start`, `tool_end`, `waiting` and `session_end`, and add any that exist. The existing `~/.gemini/config/hooks.json` on this machine holds a `run-kit` key with `PreInvocation` and `Stop` entries, which confirms the named-json shape is still read by current tooling. If nothing new exists, only bump the comment's version.

### 5. Chats

Already working on 1.5.28: `gig chat ls --cli agy` listed `agy:74522c60-…` at `~/.gemini/antigravity-cli/brain/<id>/.system_generated/logs/transcript.jsonl`, and `gig who … --resume agy:<id>` produced `--conversation <id>`. agy still has no fork flag. Rows report `cwd: null`; the store also has `~/.gemini/antigravity-cli/conversations/<id>.db` and `cache/conversation_metadata.json`. Check whether a cwd can be read from the store without reading chat content (Constitution X). If it can't be done cheaply, leave it out of scope.

### 6. Tests, fixtures, docs

Fixtures that hard-code the old agy models must follow the definition: `src/cmd/gig/who_test.go`, `src/cmd/gig/models_test.go`, `src/cmd/gig/complete_test.go` and `src/cmd/gig/testdata/models-all.json`. Write the failing tests first (Constitution IX):

- `gig who worker -c agy --effort high` resolves effort `high` with no warning;
- the start/run argv carries `--effort`;
- the agy discovery reader parses a captured `agy models` output (store it under `src/internal/models/testdata/`);
- the timeout behavior chosen in §2.

Update the agy row in the `docs/memory/resolution/agent-cli-definitions.md` role table during hydrate. Leave `docs/wiki/gig-menu-study.html` alone: it is a dated study.

PR evidence: this changes what `gig who -c agy`, `gig models agy` and `gig clis` print, so it needs a `docs/demos/<name>.demo` transcript via `just demo <name> --before`.

## Affected Memory

- `resolution/agent-cli-definitions`: (modify) agy role table row (models, efforts), `can.effort`, verified version, screen/events notes
- `resolution/model-discovery`: (modify) shipped set now discovers agy; the `agy` reader's row; any timeout change
- `resolution/lifecycle-events`: (modify) only if agy gains moments
- `cli/json-envelope`: (modify) only if its examples quote agy models

## Impact

- `src/internal/clis/shipped/agy.yaml`: the main edit
- `src/internal/models/`: new `agy.go` reader plus its registration, and possibly the timeout mechanism in `runner.go`/`lookup.go`
- `src/internal/clis/`: allow `agy` as a `discover.reader` value if readers are validated by name
- `src/cmd/gig/*_test.go`, `src/cmd/gig/testdata/models-all.json`: fixtures
- `docs/demos/`: a new demo for evidence
- No change to resolution logic, presets or other CLIs, and no network on the resolve path.

## Open Questions

- Which Gemini 4 family (carbon, neon, hydrogen, argon) should each role default to? They differ in effort variants (neon and hydrogen list xhigh; carbon and argon don't), which hints at capability tiers.
- Should agy discovery get its own timeout, or should the global 3 s limit change?
- Fold `<family>-<level>` model ids into family rows with efforts, or list them verbatim?

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Fix lives in the shipped data file, not per-CLI code paths (except a discovery reader) | Constitution V: agent CLIs are data; readers are the sanctioned code hook | S:90 R:85 A:95 D:90 |
| 2 | Certain | Replace `gemini-3.1-pro-high` for session/orchestrator/worker/review | Observed: agy 1.5.28 rejects it, `gig run worker -c agy` exits 1 | S:95 R:85 A:95 D:95 |
| 3 | Confident | Adopt agy's `--effort` flag with `can.effort: [none, low, medium, high, xhigh, max]` and bare family model ids | Observed in `agy --help` and verified `--model gemini-4-carbon --effort low` works; matches how claude's definition passes effort | S:80 R:75 A:75 D:65 |
| 4 | Confident | Role models: gemini-4-carbon (session/orchestrator/worker/review), gemini-3.8-flash (fast), efforts high/medium/high/high/low | carbon verified working; family-to-role fit is a judgement call the user may want to make | S:50 R:85 A:40 D:40 |
| 5 | Confident | Add a built-in `agy` discovery reader rather than `discover.argv` | `agy models` prints tab-separated text with no JSON option; argv reader requires a JSON array | S:75 R:75 A:85 D:75 |
| 6 | Confident | Handle the 4.15 s `agy models` time with a per-reader/per-definition timeout rather than raising the global 3 s | Keeps other CLIs' discovery bounded; alternatives (global raise, accept fallback) are viable | S:55 R:70 A:50 D:40 |
| 7 | Confident | Fold `<family>-<level>` ids into family rows with efforts | Consistent with the new `--effort` argv, but listing ids verbatim is simpler and also valid | S:45 R:75 A:45 D:35 |
| 8 | Certain | Observe composer/walls/paste chips in tmux now that agy is signed in, and record them in `screen` | The definition's comment names the signed-out state as the only reason it was left unset | S:75 R:90 A:75 D:80 |
| 9 | Confident | Re-check agy hook events for tool/waiting/session_end moments; add only those that exist | Data-only extension of the existing named-json mapping | S:70 R:90 A:70 D:80 |
| 10 | Confident | The `gemini-3.6-flash` 404 is an account/region issue, not a definition fault | The error names the enterprise project `noon-lab-shared-dev` and a regional publisher model | S:70 R:90 A:75 D:75 |
| 11 | Certain | Leave chats unchanged unless cwd is cheap and content-free to read | Chats already work on 1.5.28; Constitution X limits what may be read | S:80 R:90 A:85 D:85 |
| 12 | Certain | PR evidence via a `docs/demos/*.demo` transcript with `--before` | context.md evidence table: output of who/models/clis changes | S:90 R:95 A:95 D:95 |

12 assumptions (5 certain, 7 confident, 0 tentative, 0 unresolved).
