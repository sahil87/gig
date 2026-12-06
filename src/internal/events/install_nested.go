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

// settingsRoot parses a settings body into an ordered tree. A missing or
// whitespace-only file is an empty object; anything else must parse.
func settingsRoot(path string, body []byte, exists bool) (*jnode, error) {
	if !exists || strings.TrimSpace(string(body)) == "" {
		return objNode(), nil
	}
	root, err := parseEmptyObject(string(body))
	if err != nil {
		return nil, fmt.Errorf("%s: existing config is not valid JSON: %w", path, err)
	}
	return root, nil
}

// readSettings reads and parses a CLI's config for a read-only snapshot. A
// missing file is an empty object; a read or parse problem is returned and
// reported by the caller rather than treated as fatal.
func readSettings(path string) (root *jnode, body string, exists bool, err error) {
	body, exists, err = readConfig(path)
	if err != nil {
		return nil, "", false, err
	}
	root, err = settingsRoot(path, []byte(body), exists)
	if err != nil {
		return nil, "", exists, err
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

// handlerType reports a handler's type for comparison. An absent type is not a
// command handler here: install always writes "command", so a missing field is
// a hand-edit and must read as stale. A type that is not a string likewise can
// never equal what gig writes.
func handlerType(n *jnode) string {
	if n == nil {
		return absentHandlerType
	}
	if n.kind == jScalar && strings.HasPrefix(n.raw, `"`) {
		return scalarString(n)
	}
	return invalidHandlerType
}

// absentHandlerType and invalidHandlerType never equal a desired entry's type.
const (
	absentHandlerType  = "\x00absent-handler-type"
	invalidHandlerType = "\x00not-a-command-handler"
)

func (nestedJSON) Install(def *clis.Definition, tool string, argv []string, dryRun bool) (InstallResult, error) {
	path, err := EventPath(def)
	if err != nil {
		return InstallResult{Path: path}, err
	}
	desired := BuildEntries(def, tool, argv)
	changed, err := withConfig(path, dryRun, 0o600, func(cur []byte, exists bool) ([]byte, error) {
		root, err := settingsRoot(path, cur, exists)
		if err != nil {
			return nil, err
		}
		// Already exactly what install would write: keep the file (and the
		// tool's position beside another tool's) untouched.
		hooks := root.get("hooks")
		if hooks != nil && hooks.kind == jObject &&
			sameEntries(presentNestedEntries(hooks, tool), nestedEntryShape(desired)) {
			return cur, nil
		}
		if hooks == nil {
			hooks = objNode()
		} else if hooks.kind != jObject {
			return nil, fmt.Errorf("%s: \"hooks\" is not an object; refusing to change it", path)
		}
		stripNestedTool(hooks, tool)
		for _, e := range desired {
			if err := appendNested(hooks, e); err != nil {
				return nil, fmt.Errorf("%s: %w", path, err)
			}
		}
		if len(hooks.members) > 0 {
			root.set("hooks", hooks)
		}
		return []byte(encodeSettings(root, string(cur), exists)), nil
	})
	if err != nil {
		return InstallResult{Path: path}, err
	}
	return InstallResult{Path: path, Action: installAction(changed, dryRun), Entries: desired}, nil
}

// installAction names what an edit that changed (or did not change) the file
// did.
func installAction(changed, dryRun bool) string {
	switch {
	case !changed:
		return ActionUnchanged
	case dryRun:
		return ActionWouldWrite
	default:
		return ActionWritten
	}
}

// removeAction names what a removal that changed (or did not change) the file
// did.
func removeAction(changed, dryRun bool) string {
	switch {
	case !changed:
		return ActionAbsent
	case dryRun:
		return ActionWouldRm
	default:
		return ActionRemoved
	}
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
	hs.elems = append(hs.elems, nestedHandlerNode(e))
	g.set("hooks", hs)
	arr.elems = append(arr.elems, g)
	return nil
}

// nestedHandlerNode is the handler object install writes for one entry.
func nestedHandlerNode(e Entry) *jnode {
	h := objNode()
	h.set("type", strNode("command"))
	h.set("command", strNode(e.Command))
	return h
}

func (nestedJSON) Remove(def *clis.Definition, tool string, dryRun bool) (RemoveResult, error) {
	path, err := EventPath(def)
	if err != nil {
		return RemoveResult{Path: path}, err
	}
	removed := 0
	changed, err := withConfig(path, dryRun, 0o600, func(cur []byte, exists bool) ([]byte, error) {
		if !exists {
			return cur, nil
		}
		root, err := settingsRoot(path, cur, exists)
		if err != nil {
			return nil, err
		}
		hooks := root.get("hooks")
		if hooks == nil || hooks.kind != jObject {
			return cur, nil
		}
		removed = stripNestedTool(hooks, tool)
		if removed == 0 {
			return cur, nil
		}
		if len(hooks.members) == 0 {
			root.del("hooks")
		} else {
			root.set("hooks", hooks)
		}
		return []byte(encodeSettings(root, string(cur), exists)), nil
	})
	if err != nil {
		return RemoveResult{Path: path}, err
	}
	return RemoveResult{Path: path, Action: removeAction(changed, dryRun), Removed: removed}, nil
}

func (nestedJSON) Present(def *clis.Definition) (Snapshot, error) {
	path, err := EventPath(def)
	if err != nil {
		return Snapshot{}, err
	}
	root, body, exists, err := readSettings(path)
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
	return sameEntries(snap.Entries[tool], nestedEntryShape(BuildEntries(def, tool, argv)))
}

// presentNestedEntries lists the entries a tool owns under a hooks object,
// carrying the handler type and the whole handler object so any altered field —
// missing or extra, whichever JSON type — reads as stale.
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
			matcherNode := g.get("matcher")
			hs := g.get("hooks")
			if hs == nil || hs.kind != jArray {
				continue
			}
			for _, h := range hs.elems {
				cmd := scalarString(h.get("command"))
				if MarkedTool(cmd) == tool {
					out = append(out, Entry{
						Event:          ev.key,
						Matcher:        scalarString(matcherNode),
						MatcherPresent: matcherNode != nil,
						Command:        cmd,
						Type:           handlerType(h.get("type")),
						RawHandler:     canonicalNode(h),
					})
				}
			}
		}
	}
	return out
}

// boolMark keeps a present/absent field pair distinguishable in a comparison
// key without colliding with the field's value.
func boolMark(present bool) string {
	if present {
		return "1\x00"
	}
	return "0\x00"
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// nestedEntryShape returns the entries as status compares them: the handler type
// install writes and the whole handler object.
func nestedEntryShape(entries []Entry) []Entry {
	out := make([]Entry, len(entries))
	for i, e := range entries {
		e.Type = "command"
		e.RawHandler = canonicalNode(nestedHandlerNode(e))
		out[i] = e
	}
	return out
}

// sameEntries compares two entry lists as multisets on event, matcher presence
// and value, command, handler type and timeout, and the whole handler object
// (the moment is not recoverable from an installed entry).
func sameEntries(a, b []Entry) bool {
	key := func(e Entry) string {
		return e.Event + "\x00" + boolMark(e.MatcherPresent) + e.Matcher + "\x00" + e.Command + "\x00" + e.Type + "\x00" + e.Timeout + "\x00" + e.TimeoutKind + "\x00" + e.RawHandler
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
