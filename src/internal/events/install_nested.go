package events

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/sahil87/gig/internal/clis"
)

// nestedJSON installs hooks into a JSON settings file whose shape is
// hooks → <Event> → [{matcher?, hooks: [{type, command}]}]. It keeps every
// non-gig entry and its order.
type nestedJSON struct{}

func readJSONSettings(path string) (root *jnode, body string, exists bool, err error) {
	body, exists, err = readConfig(path)
	if err != nil {
		return nil, "", false, err
	}
	if !exists || strings.TrimSpace(body) == "" {
		return objNode(), body, exists, nil
	}
	root, err = parseEmptyObject(body)
	if err != nil {
		return nil, "", exists, fmt.Errorf("%s: existing config is not valid JSON: %w", path, err)
	}
	return root, body, exists, nil
}

func encodeSettings(root *jnode, body string, exists bool) string {
	unit := "  "
	trailing := true
	if exists {
		unit = detectIndent([]byte(body))
		trailing = strings.HasSuffix(body, "\n")
	}
	return string(encodeJSON(root, unit, trailing))
}

// scalarString decodes a scalar string node; it returns "" for anything else.
func scalarString(n *jnode) string {
	if n == nil || n.kind != jScalar || !strings.HasPrefix(n.raw, `"`) {
		return ""
	}
	var s string
	if json.Unmarshal([]byte(n.raw), &s) != nil {
		return ""
	}
	return s
}

// handlerType reports a handler's type for comparison. An absent type is a
// command handler (hexokit's rule); a type that is not a string can never equal
// what gig writes, so it keeps a marker that no desired entry carries.
func handlerType(n *jnode) string {
	if n == nil {
		return "command"
	}
	if n.kind == jScalar && strings.HasPrefix(n.raw, `"`) {
		return scalarString(n)
	}
	return invalidHandlerType
}

// invalidHandlerType never equals a desired entry's type.
const invalidHandlerType = "\x00not-a-command-handler"

func (nestedJSON) Install(def *clis.Definition, tool string, argv []string, dryRun bool) (InstallResult, error) {
	path, err := EventPath(def)
	if err != nil {
		return InstallResult{Path: path}, err
	}
	desired := BuildEntries(def, tool, argv)
	var res InstallResult
	edit := func() error {
		root, body, exists, err := readJSONSettings(path)
		if err != nil {
			return err
		}
		// Already exactly what install would write: report unchanged and
		// rewrite nothing, so the tool's entries keep their position beside
		// another tool's.
		hooks := root.get("hooks")
		if hooks != nil && hooks.kind == jObject &&
			sameEntries(presentNestedEntries(hooks, tool), withType(desired, "command")) {
			res = InstallResult{Path: path, Action: ActionUnchanged, Entries: desired}
			return nil
		}
		if hooks == nil {
			hooks = objNode()
		} else if hooks.kind != jObject {
			return fmt.Errorf("%s: \"hooks\" is not an object; refusing to change it", path)
		}
		stripNestedTool(hooks, tool)
		for _, e := range desired {
			if err := appendNested(hooks, e); err != nil {
				return fmt.Errorf("%s: %w", path, err)
			}
		}
		if len(hooks.members) > 0 {
			root.set("hooks", hooks)
		}
		newBody := encodeSettings(root, body, exists)
		if newBody == body {
			res = InstallResult{Path: path, Action: ActionUnchanged, Entries: desired}
			return nil
		}
		if err := refuseOversize(path, []byte(newBody)); err != nil {
			return err
		}
		if dryRun {
			res = InstallResult{Path: path, Action: ActionWouldWrite, Entries: desired}
			return nil
		}
		if err := writeConfigFile(path, []byte(newBody), 0o600); err != nil {
			return err
		}
		res = InstallResult{Path: path, Action: ActionWritten, Entries: desired}
		return nil
	}
	// A dry-run writes nothing, so it takes no lock at all.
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

// stripNestedTool removes every handler owned by tool from every event array
// and returns the number removed. An event array that holds none of the tool's
// handlers — including a pre-existing empty one — is left exactly as it is; an
// array left empty by the removal is deleted.
func stripNestedTool(hooks *jnode, tool string) int {
	removed := 0
	var keptEvents []jmember
	for _, ev := range hooks.members {
		arr := ev.val
		if arr.kind != jArray {
			keptEvents = append(keptEvents, ev)
			continue
		}
		var keptGroups []*jnode
		dropped := 0
		for _, g := range arr.elems {
			if g.kind != jObject {
				keptGroups = append(keptGroups, g)
				continue
			}
			hs := g.get("hooks")
			if hs == nil || hs.kind != jArray {
				keptGroups = append(keptGroups, g)
				continue
			}
			var keptHandlers []*jnode
			for _, h := range hs.elems {
				if handlerOwnedBy(h, tool) {
					removed++
					continue
				}
				keptHandlers = append(keptHandlers, h)
			}
			switch {
			case len(keptHandlers) == len(hs.elems):
				keptGroups = append(keptGroups, g)
			case len(keptHandlers) > 0:
				hs.elems = keptHandlers
				keptGroups = append(keptGroups, g)
			default:
				dropped++
				// all handlers were gig's: drop the group
			}
		}
		if dropped == 0 {
			keptEvents = append(keptEvents, ev) // nothing of this tool's here: leave the event alone
			continue
		}
		if len(keptGroups) == 0 {
			continue // the removal emptied the event array: delete it
		}
		arr.elems = keptGroups
		keptEvents = append(keptEvents, ev)
	}
	hooks.members = keptEvents
	return removed
}

// handlerOwnedBy reports whether a handler is one gig installed for tool. The
// mark decides ownership — a hand-edited handler type does not un-own it, so
// install still replaces it and rm still removes it.
func handlerOwnedBy(h *jnode, tool string) bool {
	if h == nil || h.kind != jObject {
		return false
	}
	return MarkedTool(scalarString(h.get("command"))) == tool
}

func appendNested(hooks *jnode, e Entry) error {
	arr := hooks.get(e.Event)
	if arr == nil {
		arr = arrNode()
		hooks.set(e.Event, arr)
	} else if arr.kind != jArray {
		return fmt.Errorf("\"hooks.%s\" is not an array; refusing to change it", e.Event)
	}
	g := objNode()
	if e.Matcher != "" {
		g.set("matcher", strNode(e.Matcher))
	}
	hs := arrNode()
	h := objNode()
	h.set("type", strNode("command"))
	h.set("command", strNode(e.Command))
	hs.elems = append(hs.elems, h)
	g.set("hooks", hs)
	arr.elems = append(arr.elems, g)
	return nil
}

func (nestedJSON) Remove(def *clis.Definition, tool string, dryRun bool) (RemoveResult, error) {
	path, err := EventPath(def)
	if err != nil {
		return RemoveResult{Path: path}, err
	}
	var res RemoveResult
	edit := func() error {
		root, body, exists, err := readJSONSettings(path)
		if err != nil {
			return err
		}
		if !exists {
			res = RemoveResult{Path: path, Action: ActionAbsent}
			return nil
		}
		hooks := root.get("hooks")
		if hooks == nil || hooks.kind != jObject {
			res = RemoveResult{Path: path, Action: ActionAbsent}
			return nil
		}
		removed := stripNestedTool(hooks, tool)
		if removed == 0 {
			res = RemoveResult{Path: path, Action: ActionAbsent}
			return nil
		}
		if len(hooks.members) == 0 {
			root.del("hooks")
		} else {
			root.set("hooks", hooks)
		}
		newBody := encodeSettings(root, body, exists)
		if err := refuseOversize(path, []byte(newBody)); err != nil {
			return err
		}
		if dryRun {
			res = RemoveResult{Path: path, Action: ActionWouldRm, Removed: removed}
			return nil
		}
		if err := writeConfigFile(path, []byte(newBody), 0o600); err != nil {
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

func (nestedJSON) Present(def *clis.Definition) (Snapshot, error) {
	path, err := EventPath(def)
	if err != nil {
		return Snapshot{}, err
	}
	root, body, exists, err := readJSONSettings(path)
	snap := Snapshot{Path: path, Found: exists, Entries: map[string][]Entry{}, Problems: map[string]string{}}
	if err != nil {
		snap.Problems[problemAll] = err.Error()
		return snap, nil
	}
	if exists {
		snap.Body = body
	}
	hooks := root.get("hooks")
	tools := map[string]bool{}
	if hooks != nil && hooks.kind == jObject {
		for tool := range allMarkedTools(hooks) {
			tools[tool] = true
		}
	}
	for tool := range tools {
		snap.Entries[tool] = presentNestedEntries(hooks, tool)
	}
	snap.Tools = sortedKeys(tools)
	return snap, nil
}

// allMarkedTools lists the tools owning any handler under a hooks object.
func allMarkedTools(hooks *jnode) map[string]bool {
	tools := map[string]bool{}
	for _, ev := range hooks.members {
		if ev.val.kind != jArray {
			continue
		}
		for _, g := range ev.val.elems {
			hs := g.get("hooks")
			if hs == nil || hs.kind != jArray {
				continue
			}
			for _, h := range hs.elems {
				if t := MarkedTool(scalarString(h.get("command"))); t != "" {
					tools[t] = true
				}
			}
		}
	}
	return tools
}

func (nestedJSON) CurrentFrom(snap Snapshot, def *clis.Definition, tool string, argv []string) bool {
	return sameEntries(snap.Entries[tool], withType(BuildEntries(def, tool, argv), "command"))
}

// presentNestedEntries lists the entries a tool owns under a hooks object,
// carrying the handler type so a hand-edit reads as stale.
func presentNestedEntries(hooks *jnode, tool string) []Entry {
	var out []Entry
	for _, ev := range hooks.members {
		if ev.val.kind != jArray {
			continue
		}
		for _, g := range ev.val.elems {
			if g.kind != jObject {
				continue
			}
			matcher := scalarString(g.get("matcher"))
			hs := g.get("hooks")
			if hs == nil || hs.kind != jArray {
				continue
			}
			for _, h := range hs.elems {
				cmd := scalarString(h.get("command"))
				if MarkedTool(cmd) == tool {
					out = append(out, Entry{Event: ev.key, Matcher: matcher, Command: cmd, Type: handlerType(h.get("type"))})
				}
			}
		}
	}
	return out
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// withType returns a copy of entries with every Type set (the handler type the
// installers write), for comparison against what is present.
func withType(entries []Entry, typ string) []Entry {
	out := make([]Entry, len(entries))
	for i, e := range entries {
		e.Type = typ
		out[i] = e
	}
	return out
}

// sameEntries compares two entry lists as multisets on event, matcher, command,
// handler type and timeout (the moment is not recoverable from an installed
// entry).
func sameEntries(a, b []Entry) bool {
	key := func(e Entry) string {
		return e.Event + "\x00" + e.Matcher + "\x00" + e.Command + "\x00" + e.Type + "\x00" + e.Timeout + "\x00" + e.TimeoutKind
	}
	as := make([]string, len(a))
	bs := make([]string, len(b))
	for i, e := range a {
		as[i] = key(e)
	}
	for i, e := range b {
		bs[i] = key(e)
	}
	sort.Strings(as)
	sort.Strings(bs)
	return strings.Join(as, "\x01") == strings.Join(bs, "\x01")
}

func init() { registerInstaller(clis.InstallerNestedJSON, func() installer { return nestedJSON{} }) }
