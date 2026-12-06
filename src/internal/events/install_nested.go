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

func encodeSettings(root *jnode, body string, exists bool) (string, error) {
	unit := "  "
	trailing := true
	if exists {
		unit = detectIndent([]byte(body))
		trailing = strings.HasSuffix(body, "\n")
	}
	data, err := encodeJSON(root, unit, trailing)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// nestedShapeProblem returns the problem with a settings document's shape that
// install refuses to edit, or "" when the document is editable. One check
// serves install, rm and status, so a preview, a write and a report agree about
// a structure gig cannot safely change (for example `hooks` that is not an
// object, an event that is not an array, or a matcher group whose `hooks` is not
// an array). Errors name gig's own structure by position only — never a key or
// value from the person's config, which the event names would otherwise quote.
func nestedShapeProblem(root *jnode) string {
	hooks := root.get("hooks")
	if hooks == nil {
		return ""
	}
	if hooks.kind != jObject {
		return `"hooks" is not an object`
	}
	for i, ev := range hooks.members {
		if ev.val.kind != jArray {
			return fmt.Sprintf(`the hooks entry at position %d is not an array`, i+1)
		}
		for j, g := range ev.val.elems {
			if g.kind != jObject {
				continue
			}
			hs := g.get("hooks")
			if hs != nil && hs.kind != jArray {
				return fmt.Sprintf(`the group at hooks entry %d position %d has a "hooks" field that is not an array`, i+1, j+1)
			}
		}
	}
	return ""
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
		if problem := nestedShapeProblem(root); problem != "" {
			return nil, fmt.Errorf("%s: %s; refusing to change it", path, problem)
		}
		// Already exactly what install would write: keep the file (and the
		// tool's position beside another tool's) untouched.
		hooks := root.get("hooks")
		if hooks != nil && sameEntries(presentNestedEntries(hooks, tool), nestedEntryShape(desired)) {
			return cur, nil
		}
		if hooks == nil {
			hooks = objNode()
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
		body, err := encodeSettings(root, string(cur), exists)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		return []byte(body), nil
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

// nestedGroupNode is the matcher group install writes for one entry.
func nestedGroupNode(e Entry) *jnode {
	g := objNode()
	if e.Matcher != "" {
		g.set("matcher", strNode(e.Matcher))
	}
	hs := arrNode()
	hs.elems = append(hs.elems, nestedHandlerNode(e))
	g.set("hooks", hs)
	return g
}

func appendNested(hooks *jnode, e Entry) error {
	arr := hooks.get(e.Event)
	if arr == nil {
		arr = arrNode()
		hooks.set(e.Event, arr)
	} else if arr.kind != jArray {
		return fmt.Errorf("\"hooks.%s\" is not an array; refusing to change it", e.Event)
	}
	arr.elems = append(arr.elems, nestedGroupNode(e))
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
		if problem := nestedShapeProblem(root); problem != "" {
			return nil, fmt.Errorf("%s: %s; refusing to change it", path, problem)
		}
		hooks := root.get("hooks")
		if hooks == nil {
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
		body, err := encodeSettings(root, string(cur), exists)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		return []byte(body), nil
	})
	if err != nil {
		return RemoveResult{Path: path}, err
	}
	return RemoveResult{Path: path, Action: removeAction(changed, dryRun), Removed: removed}, nil
}

func (nestedJSON) Present(def *clis.Definition) (Snapshot, error) {
	path, err := EventPath(def)
	if err != nil {
		// A path that cannot be expanded or contains `..` is a file-level
		// problem for this CLI only, so status and doctor keep reporting the rest.
		return problemSnapshot(def, err), nil
	}
	// Resolve before reading: a `..` in the configured path or in a symlink
	// target is refused here, so the settings file is never opened or read. The
	// snapshot then reads the resolved target, the same file a write would edit.
	target, found, err := resolveConfig(path)
	if err != nil {
		// The configured path cannot be followed (a `..` refusal, a loop or an
		// over-limit chain): existence is false, with the resolution error in
		// detail.
		return problemSnapshot(def, err), nil
	}
	root, body, exists, err := readSettings(target)
	snap := Snapshot{Path: path, Found: found, Entries: map[string][]Entry{}, Problems: map[string]string{}}
	if err != nil {
		// Found reports existence independent of reading: an over-cap or
		// unreadable config is still found, with its problem in detail.
		snap.Problems[problemAll] = err.Error()
		return snap, nil
	}
	if exists {
		snap.Body = body
	}
	hooks := root.get("hooks")
	if problem := nestedShapeProblem(root); problem != "" {
		snap.Problems[problemAll] = fmt.Sprintf("%s: %s", path, problem)
		return snap, nil
	}
	tools := map[string]bool{}
	if hooks != nil {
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
// carrying the handler type, the whole handler object and the whole matcher
// group around them (with the group's hooks narrowed to this tool's handlers),
// so any altered field at either level — missing or extra, whichever JSON type —
// reads as stale.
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
			var owned []Entry
			for _, h := range hs.elems {
				cmd := scalarString(h.get("command"))
				if MarkedTool(cmd) != tool {
					continue
				}
				owned = append(owned, Entry{
					Event:          ev.key,
					Matcher:        scalarString(matcherNode),
					MatcherPresent: matcherNode != nil,
					Command:        cmd,
					Type:           handlerType(h.get("type")),
					RawHandler:     canonicalNode(h),
				})
			}
			if len(owned) == 0 {
				continue
			}
			group := canonicalNode(nestedGroupView(g, tool))
			for i := range owned {
				owned[i].RawGroup = group
			}
			out = append(out, owned...)
		}
	}
	return out
}

// nestedGroupView is the owned part of a matcher group: its fields as written
// (matcher, any other group-level field) with its hooks narrowed to the
// handlers this tool owns, so a person's handlers beside gig's do not make the
// group different from what install writes.
func nestedGroupView(g *jnode, tool string) *jnode {
	view := objNode()
	for _, m := range g.members {
		if m.key == "hooks" {
			continue
		}
		view.members = append(view.members, m)
	}
	hs := arrNode()
	for _, h := range g.get("hooks").elems {
		if handlerOwnedBy(h, tool) {
			hs.elems = append(hs.elems, h)
		}
	}
	view.set("hooks", hs)
	return view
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
// install writes, the whole handler object and the matcher group around it.
func nestedEntryShape(entries []Entry) []Entry {
	out := make([]Entry, len(entries))
	for i, e := range entries {
		e.Type = "command"
		e.RawHandler = canonicalNode(nestedHandlerNode(e))
		e.RawGroup = canonicalNode(nestedGroupNode(e))
		out[i] = e
	}
	return out
}

// sameEntries compares two entry lists as multisets on event, matcher presence
// and value, command, handler type and timeout, and the whole handler and group
// objects (the moment is not recoverable from an installed entry).
func sameEntries(a, b []Entry) bool {
	key := func(e Entry) string {
		return e.Event + "\x00" + boolMark(e.MatcherPresent) + e.Matcher + "\x00" + e.Command + "\x00" + e.Type + "\x00" + e.Timeout + "\x00" + e.TimeoutKind + "\x00" + e.RawHandler + "\x00" + e.RawGroup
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
