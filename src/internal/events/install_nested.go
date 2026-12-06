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
		return nil, "", exists, fmt.Errorf("existing config is not valid JSON: %w", err)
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

func (nestedJSON) Install(def *clis.Definition, tool string, argv []string, dryRun bool) (InstallResult, error) {
	path, err := EventPath(def)
	if err != nil {
		return InstallResult{Path: path}, err
	}
	desired := BuildEntries(def, tool, argv)
	root, body, exists, err := readJSONSettings(path)
	if err != nil {
		return InstallResult{Path: path}, err
	}
	hooks := root.get("hooks")
	if hooks == nil {
		hooks = objNode()
	} else if hooks.kind != jObject {
		return InstallResult{Path: path}, fmt.Errorf("%s: \"hooks\" is not an object; refusing to change it", path)
	}
	stripNestedTool(hooks, tool)
	for _, e := range desired {
		if err := appendNested(hooks, e); err != nil {
			return InstallResult{Path: path}, fmt.Errorf("%s: %w", path, err)
		}
	}
	if len(hooks.members) > 0 {
		root.set("hooks", hooks)
	}
	newBody := encodeSettings(root, body, exists)
	if newBody == body {
		return InstallResult{Path: path, Action: ActionUnchanged, Entries: desired}, nil
	}
	if dryRun {
		return InstallResult{Path: path, Action: ActionWouldWrite, Entries: desired}, nil
	}
	if err := writeConfigFile(path, []byte(newBody), 0o600); err != nil {
		return InstallResult{Path: path}, err
	}
	return InstallResult{Path: path, Action: ActionWritten, Entries: desired}, nil
}

// stripNestedTool removes every handler owned by tool from every event array
// and returns the number removed. An event array or group left empty is deleted.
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
				// all handlers were gig's: drop the group
			}
		}
		if len(keptGroups) == 0 {
			continue
		}
		arr.elems = keptGroups
		keptEvents = append(keptEvents, ev)
	}
	hooks.members = keptEvents
	return removed
}

// handlerOwnedBy reports whether a handler is a command gig installed for tool.
func handlerOwnedBy(h *jnode, tool string) bool {
	if h == nil || h.kind != jObject {
		return false
	}
	if typ := h.get("type"); typ != nil && scalarString(typ) != "command" {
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
	root, body, exists, err := readJSONSettings(path)
	if err != nil {
		return RemoveResult{Path: path}, err
	}
	if !exists {
		return RemoveResult{Path: path, Action: ActionAbsent}, nil
	}
	hooks := root.get("hooks")
	if hooks == nil || hooks.kind != jObject {
		return RemoveResult{Path: path, Action: ActionAbsent}, nil
	}
	removed := stripNestedTool(hooks, tool)
	if removed == 0 {
		return RemoveResult{Path: path, Action: ActionAbsent}, nil
	}
	if len(hooks.members) == 0 {
		root.del("hooks")
	} else {
		root.set("hooks", hooks)
	}
	newBody := encodeSettings(root, body, exists)
	if dryRun {
		return RemoveResult{Path: path, Action: ActionWouldRm, Removed: removed}, nil
	}
	if err := writeConfigFile(path, []byte(newBody), 0o600); err != nil {
		return RemoveResult{Path: path}, err
	}
	return RemoveResult{Path: path, Action: ActionRemoved, Removed: removed}, nil
}

func (nestedJSON) Present(def *clis.Definition) (Present, error) {
	path, err := EventPath(def)
	if err != nil {
		return Present{}, err
	}
	root, _, exists, err := readJSONSettings(path)
	if err != nil {
		return Present{Path: path, Found: exists, Problem: err.Error()}, nil
	}
	return Present{Path: path, Found: exists, Tools: nestedPresentTools(root)}, nil
}

func nestedPresentTools(root *jnode) []string {
	tools := map[string]bool{}
	hooks := root.get("hooks")
	if hooks == nil || hooks.kind != jObject {
		return []string{}
	}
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
	return sortedKeys(tools)
}

func (nestedJSON) Current(def *clis.Definition, tool string, argv []string) (bool, error) {
	path, err := EventPath(def)
	if err != nil {
		return false, err
	}
	root, _, exists, err := readJSONSettings(path)
	if err != nil {
		return false, err
	}
	if !exists {
		return false, nil
	}
	hooks := root.get("hooks")
	if hooks == nil || hooks.kind != jObject {
		return false, nil
	}
	return sameEntries(presentNestedEntries(hooks, tool), BuildEntries(def, tool, argv)), nil
}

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
					out = append(out, Entry{Event: ev.key, Matcher: matcher, Command: cmd})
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

// sameEntries compares two entry lists as multisets on event, matcher and
// command (the moment is not recoverable from an installed entry).
func sameEntries(a, b []Entry) bool {
	key := func(e Entry) string { return e.Event + "\x00" + e.Matcher + "\x00" + e.Command }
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
