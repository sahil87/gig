package events

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/sahil87/gig/internal/clis"
)

// openCodePlugin installs into OpenCode, whose only hook surface is its plugin
// event stream: gig owns the whole file <path>/gig-<tool>.js (mode 0644).
type openCodePlugin struct{}

// managedByLine is the first line of the plugin file, marking it gig's.
func managedByLine(tool string) string {
	return "// managed-by: gig events --by " + tool + " — do not edit"
}

func openCodePath(def *clis.Definition, tool string) (string, error) {
	dir, err := EventPath(def)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "gig-"+tool+".js"), nil
}

// jsStrings renders argv as a JavaScript array literal.
func jsStrings(argv []string) string {
	parts := make([]string, len(argv))
	for i, a := range argv {
		parts[i] = jsonQuote(a)
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

// openCodePluginBody renders the generated plugin. The native event → moment
// mapping and the caller's argv (substituted per moment) are embedded as
// literals; the file is generated from the definition, never shelled through.
func openCodePluginBody(def *clis.Definition, tool string, argv []string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n", managedByLine(tool))
	b.WriteString("// Installed by `gig events install`. Re-running install replaces this file;\n")
	b.WriteString("// `gig events rm` removes it. Reports OpenCode ROOT-session lifecycle events:\n")
	b.WriteString("// child/subagent sessions and unresolvable session ids are ignored, and every\n")
	b.WriteString("// error is swallowed so a hook can never break the agent.\n\n")

	// Per-moment argv.
	b.WriteString("const ARGV = {\n")
	for _, moment := range def.SortedMoments() {
		fmt.Fprintf(&b, "  %s: %s,\n", jsonQuote(moment), jsStrings(substitute(argv, def, moment)))
	}
	b.WriteString("};\n\n")

	chatField := ""
	if def.Events.Payload != nil {
		chatField = def.Events.Payload.ChatField
	}
	fmt.Fprintf(&b, "const CHAT_FIELD = %s;\n\n", jsonQuote(chatField))

	// native event -> list of { moment, matcher }.
	b.WriteString("const EVENTS = {\n")
	byEvent := map[string][]Entry{}
	var order []string
	for _, moment := range def.SortedMoments() {
		for _, h := range def.Events.Moments[moment] {
			if _, seen := byEvent[h.Event]; !seen {
				order = append(order, h.Event)
			}
			byEvent[h.Event] = append(byEvent[h.Event], Entry{Moment: moment, Matcher: h.Matcher})
		}
	}
	for _, event := range order {
		var items []string
		for _, e := range byEvent[event] {
			matcher := "null"
			if e.Matcher != "" {
				matcher = jsonQuote(e.Matcher)
			}
			items = append(items, fmt.Sprintf("{ moment: %s, matcher: %s }", jsonQuote(e.Moment), matcher))
		}
		fmt.Fprintf(&b, "  %s: [%s],\n", jsonQuote(event), strings.Join(items, ", "))
	}
	b.WriteString("};\n\n")

	b.WriteString(strings.ReplaceAll(openCodeRuntime, "PLUGIN_ID", tool))
	return b.String()
}

// openCodeRuntime is the fixed plugin body, written against OpenCode 2.4.4's
// plugin API as read from the installed SDK embedded in the binary:
// `ctx.event.subscribe({types})` returns an async iterable (the plugin context
// factory wraps the event stream in `Plugin.Event.makeStreams`, whose value
// implements Symbol.asyncIterator), so the plugin iterates it with for await;
// `ctx.session.get` takes `{sessionID}` (the internal client calls
// `client.session.get({sessionID})` and the route is /api/session/:sessionID);
// the event envelope carries `type` and `data.sessionID`. The plugin uses
// node:child_process (Bun- and node-compatible) so the same file runs under
// plain node, which is how the test drives it.
const openCodeRuntime = `const rootCache = new Map();

async function sessionInfo(ctx, sessionID) {
  try {
    const sess = ctx && ctx.session;
    if (!sess || typeof sess.get !== "function") return null;
    const res = await sess.get({ sessionID });
    return (res && (res.data || res)) || null;
  } catch {
    return null; // unresolvable session: fail closed (never act on a maybe-child)
  }
}

async function isRoot(ctx, event, id) {
  if (!id) return false;
  if (event && event.type === "session.created") {
    const p = (event.data) || (event.properties) || {};
    const root = !p.parentID;
    rootCache.set(id, root);
    return root;
  }
  if (rootCache.has(id)) return rootCache.get(id);
  const info = await sessionInfo(ctx, id);
  const root = !!(info && !info.parentID);
  rootCache.set(id, root);
  return root;
}

async function report(moment, id) {
  try {
    const args = ARGV[moment];
    if (!args || args.length === 0) return;
    const { spawn } = await import("node:child_process");
    const child = spawn(args[0], args.slice(1), { stdio: ["pipe", "ignore", "ignore"] });
    child.on("error", () => {});
    child.stdin.on("error", () => {});
    child.stdin.end(JSON.stringify({ [CHAT_FIELD]: id }));
  } catch {
    // never fail the agent
  }
}

async function handle(ctx, event) {
  const defs = EVENTS[event && event.type];
  if (!defs) return;
  const p = (event.data) || (event.properties) || {};
  const id = p.sessionID || (p.info && p.info.id) || "";
  const status = (p.status && p.status.type) || "";
  for (const d of defs) {
    if (d.matcher && status !== d.matcher) continue;
    if (!(await isRoot(ctx, event, id))) continue;
    await report(d.moment, id);
  }
}

export default {
  id: "gig-PLUGIN_ID",
  async setup(ctx) {
    try {
      if (!ctx || !ctx.event || typeof ctx.event.subscribe !== "function") return;
      const stream = ctx.event.subscribe({ types: Object.keys(EVENTS) });
      if (!stream || typeof stream[Symbol.asyncIterator] !== "function") return;
      // Iterate without holding setup open: its return value is a disposer,
      // not a completion signal. Every error is swallowed.
      (async () => {
        try {
          for await (const event of stream) {
            await handle(ctx, event);
          }
        } catch {
          // never fail the agent
        }
      })();
    } catch {
      // never fail the agent
    }
  },
};
`

// openCodeOwned reports whether body is a plugin file gig wrote for tool.
func openCodeOwned(body, tool string) bool {
	first, _, _ := strings.Cut(body, "\n")
	return strings.TrimSpace(first) == managedByLine(tool)
}

func (openCodePlugin) Install(def *clis.Definition, tool string, argv []string, dryRun bool) (InstallResult, error) {
	path, err := openCodePath(def, tool)
	if err != nil {
		return InstallResult{Path: path}, err
	}
	desired := BuildEntries(def, tool, argv)
	newBody := openCodePluginBody(def, tool, argv)
	if err := refuseOversize(path, []byte(newBody)); err != nil {
		return InstallResult{Path: path}, err
	}
	var res InstallResult
	edit := func() error {
		body, exists, err := readConfig(path)
		if err != nil {
			return err
		}
		if exists && !openCodeOwned(body, tool) {
			return fmt.Errorf("%s exists and is not owned by gig events --by %s; refusing to overwrite it", path, tool)
		}
		if exists && newBody == body {
			res = InstallResult{Path: path, Action: ActionUnchanged, Entries: desired}
			return nil
		}
		if dryRun {
			res = InstallResult{Path: path, Action: ActionWouldWrite, Entries: desired}
			return nil
		}
		if err := writeConfigFile(path, []byte(newBody), 0o644); err != nil {
			return err
		}
		res = InstallResult{Path: path, Action: ActionWritten, Entries: desired}
		return nil
	}
	if dryRun {
		err = edit()
	} else {
		err = withConfigLock(path, edit)
	}
	if err != nil {
		return InstallResult{Path: path}, err
	}
	return res, nil
}

func (openCodePlugin) Remove(def *clis.Definition, tool string, dryRun bool) (RemoveResult, error) {
	path, err := openCodePath(def, tool)
	if err != nil {
		return RemoveResult{Path: path}, err
	}
	var res RemoveResult
	edit := func() error {
		body, exists, err := readConfig(path)
		if err != nil {
			return err
		}
		if !exists {
			res = RemoveResult{Path: path, Action: ActionAbsent}
			return nil
		}
		if !openCodeOwned(body, tool) {
			return fmt.Errorf("%s carries no gig events --by %s mark; leaving it untouched", path, tool)
		}
		removed := len(BuildEntries(def, tool, nil))
		if dryRun {
			res = RemoveResult{Path: path, Action: ActionWouldRm, Removed: removed}
			return nil
		}
		if err := removeRegularFile(path); err != nil {
			return err
		}
		res = RemoveResult{Path: path, Action: ActionRemoved, Removed: removed}
		return nil
	}
	if dryRun {
		err = edit()
	} else {
		err = withConfigLock(path, edit)
	}
	if err != nil {
		return RemoveResult{Path: path}, err
	}
	return res, nil
}

func (openCodePlugin) Present(def *clis.Definition) (Snapshot, error) {
	dir, err := EventPath(def)
	if err != nil {
		return Snapshot{}, err
	}
	snap := Snapshot{Path: dir, Found: false, Entries: map[string][]Entry{}, Bodies: map[string]string{}, Problems: map[string]string{}}
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return snap, nil
	}
	snap.Found = true
	tools := map[string]bool{}
	entries, err := os.ReadDir(dir)
	if err != nil {
		snap.Problems[problemAll] = err.Error()
		return snap, nil
	}
	for _, f := range entries {
		name := f.Name()
		if f.IsDir() || !strings.HasPrefix(name, "gig-") || !strings.HasSuffix(name, ".js") {
			continue
		}
		tool := strings.TrimSuffix(strings.TrimPrefix(name, "gig-"), ".js")
		file := filepath.Join(dir, name)
		body, exists, err := readConfig(file)
		if err != nil {
			snap.Problems[tool] = fmt.Sprintf("%s: %v", file, err)
			continue
		}
		if !exists || !openCodeOwned(body, tool) {
			continue
		}
		tools[tool] = true
		snap.Bodies[tool] = body
	}
	snap.Tools = sortedKeys(tools)
	return snap, nil
}

func (openCodePlugin) CurrentFrom(snap Snapshot, def *clis.Definition, tool string, argv []string) bool {
	body, owned := snap.Bodies[tool]
	if !owned {
		return false
	}
	return body == openCodePluginBody(def, tool, argv)
}

func init() { registerInstaller(clis.InstallerOpenCodePlugin, func() installer { return openCodePlugin{} }) }
