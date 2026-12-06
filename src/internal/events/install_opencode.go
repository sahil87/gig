package events

import (
	"fmt"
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
	dir, err := resolvedEventDir(def)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "gig-"+tool+".js"), nil
}

// openCodeConfiguredPath is the plugin path under the CONFIGURED directory
// (before symlink resolution). Only this directory may be pruned after a
// removal, so a symlink pointing at it is never left dangling.
func openCodeConfiguredPath(def *clis.Definition, tool string) (string, error) {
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
	changed, err := withConfig(path, dryRun, 0o644, func(cur []byte, exists bool) ([]byte, error) {
		if exists && !openCodeOwned(string(cur), tool) {
			return nil, fmt.Errorf("%s exists and is not owned by gig events --by %s; refusing to overwrite it", path, tool)
		}
		return []byte(newBody), nil
	})
	if err != nil {
		return InstallResult{Path: path}, err
	}
	return InstallResult{Path: path, Action: installAction(changed, dryRun), Entries: desired}, nil
}

func (openCodePlugin) Remove(def *clis.Definition, tool string, dryRun bool) (RemoveResult, error) {
	path, err := openCodePath(def, tool)
	if err != nil {
		return RemoveResult{Path: path}, err
	}
	pruneAt, err := openCodeConfiguredPath(def, tool)
	if err != nil {
		return RemoveResult{Path: path}, err
	}
	removed := 0
	changed, err := withConfigAt(path, pruneAt, dryRun, 0o644, func(cur []byte, exists bool) ([]byte, error) {
		if !exists {
			return nil, nil
		}
		if !openCodeOwned(string(cur), tool) {
			return nil, fmt.Errorf("%s carries no gig events --by %s mark; leaving it untouched", path, tool)
		}
		removed = len(BuildEntries(def, tool, nil))
		return nil, nil
	})
	if err != nil {
		return RemoveResult{Path: path}, err
	}
	return RemoveResult{Path: path, Action: removeAction(changed, dryRun), Removed: removed}, nil
}

func (openCodePlugin) Present(def *clis.Definition) (Snapshot, error) {
	dir, err := resolvedEventDir(def)
	if err != nil {
		// A directory that cannot be resolved is a file-level problem for this
		// CLI only, so status and doctor keep reporting every other CLI.
		return problemSnapshot(def, err), nil
	}
	snap := Snapshot{Path: dir, Found: false, Bodies: map[string]string{}, Problems: map[string]string{}}
	entries, found, problem := hookDirEntries(dir)
	if problem != "" {
		snap.Problems[problemAll] = problem
		return snap, nil
	}
	if !found {
		return snap, nil
	}
	snap.Found = true
	tools := map[string]bool{}
	for _, f := range entries {
		name := f.Name()
		if !strings.HasPrefix(name, "gig-") || !strings.HasSuffix(name, ".js") {
			continue
		}
		tool := strings.TrimSuffix(strings.TrimPrefix(name, "gig-"), ".js")
		if !ValidTool(tool) {
			continue // not a name gig writes: not gig's file
		}
		file := filepath.Join(dir, name)
		if f.IsDir() {
			snap.Problems[tool] = fmt.Sprintf("%s is not a regular file", file)
			continue
		}
		body, exists, err := readConfig(file)
		if err != nil {
			snap.Problems[tool] = fmt.Sprintf("%s: %v", file, err)
			continue
		}
		if !exists {
			continue
		}
		// Only gig writes a plugin at this name, so one without the managed-by
		// line is a broken (truncated) file, not a healthy sibling.
		if !openCodeOwned(body, tool) {
			snap.Problems[tool] = fmt.Sprintf("%s has no gig events --by %s managed-by line", file, tool)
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

func init() {
	registerInstaller(clis.InstallerOpenCodePlugin, func() installer { return openCodePlugin{} })
}
