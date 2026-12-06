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

// openCodeRuntime is the fixed plugin body. It targets OpenCode 2.4.4's plugin
// API: `export default { id, setup(ctx) }`, `ctx.event.subscribe({types}, fn)`,
// and the event envelope `{ id, created, type, data }`. It uses
// node:child_process (Bun- and node-compatible) so the same file runs under
// plain node, which is how the test drives it.
const openCodeRuntime = `const rootCache = new Map();

async function isRoot(ctx, event, id) {
  if (!id) return false;
  if (event && event.type === "session.created") {
    const info = (event.data) || (event.properties) || {};
    const root = !info.parentID;
    rootCache.set(id, root);
    return root;
  }
  if (rootCache.has(id)) return rootCache.get(id);
  let root = false;
  try {
    const sess = ctx && ctx.session;
    if (sess && typeof sess.get === "function") {
      const res = await sess.get({ id });
      const info = (res && (res.data || res)) || {};
      root = !info.parentID;
    }
  } catch {
    root = false;
  }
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

export default {
  id: "gig-PLUGIN_ID",
  async setup(ctx) {
    try {
      if (!ctx || !ctx.event || typeof ctx.event.subscribe !== "function") return;
      const types = Object.keys(EVENTS);
      ctx.event.subscribe({ types }, async (event) => {
        try {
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
        } catch {
          // never fail the agent
        }
      });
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
	body, exists, err := readConfig(path)
	if err != nil {
		return InstallResult{Path: path}, err
	}
	if exists && !openCodeOwned(body, tool) {
		return InstallResult{Path: path}, fmt.Errorf("%s exists and is not owned by gig events --by %s; refusing to overwrite it", path, tool)
	}
	newBody := openCodePluginBody(def, tool, argv)
	if exists && newBody == body {
		return InstallResult{Path: path, Action: ActionUnchanged, Entries: desired}, nil
	}
	if dryRun {
		return InstallResult{Path: path, Action: ActionWouldWrite, Entries: desired}, nil
	}
	if err := writeConfigFile(path, []byte(newBody), 0o644); err != nil {
		return InstallResult{Path: path}, err
	}
	return InstallResult{Path: path, Action: ActionWritten, Entries: desired}, nil
}

func (openCodePlugin) Remove(def *clis.Definition, tool string, dryRun bool) (RemoveResult, error) {
	path, err := openCodePath(def, tool)
	if err != nil {
		return RemoveResult{Path: path}, err
	}
	body, exists, err := readConfig(path)
	if err != nil {
		return RemoveResult{Path: path}, err
	}
	if !exists {
		return RemoveResult{Path: path, Action: ActionAbsent}, nil
	}
	if !openCodeOwned(body, tool) {
		return RemoveResult{Path: path}, fmt.Errorf("%s carries no gig events --by %s mark; leaving it untouched", path, tool)
	}
	removed := len(BuildEntries(def, tool, nil))
	if dryRun {
		return RemoveResult{Path: path, Action: ActionWouldRm, Removed: removed}, nil
	}
	if err := os.Remove(path); err != nil {
		return RemoveResult{Path: path}, err
	}
	pruneParent(path)
	return RemoveResult{Path: path, Action: ActionRemoved, Removed: removed}, nil
}

func (openCodePlugin) Present(def *clis.Definition) (Present, error) {
	dir, err := EventPath(def)
	if err != nil {
		return Present{}, err
	}
	pres := Present{Path: dir, Found: false, Tools: []string{}}
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return pres, nil
	}
	pres.Found = true
	tools := map[string]bool{}
	entries, err := os.ReadDir(dir)
	if err != nil {
		pres.Problem = err.Error()
		return pres, nil
	}
	for _, f := range entries {
		name := f.Name()
		if f.IsDir() || !strings.HasPrefix(name, "gig-") || !strings.HasSuffix(name, ".js") {
			continue
		}
		tool := strings.TrimSuffix(strings.TrimPrefix(name, "gig-"), ".js")
		body, _, err := readConfig(filepath.Join(dir, name))
		if err != nil {
			continue
		}
		if openCodeOwned(body, tool) {
			tools[tool] = true
		}
	}
	pres.Tools = sortedKeys(tools)
	return pres, nil
}

func (openCodePlugin) Current(def *clis.Definition, tool string, argv []string) (bool, error) {
	path, err := openCodePath(def, tool)
	if err != nil {
		return false, err
	}
	body, exists, err := readConfig(path)
	if err != nil {
		return false, err
	}
	if !exists || !openCodeOwned(body, tool) {
		return false, nil
	}
	return body == openCodePluginBody(def, tool, argv), nil
}

func init() { registerInstaller(clis.InstallerOpenCodePlugin, func() installer { return openCodePlugin{} }) }
