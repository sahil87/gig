package events

import (
	"fmt"
	"strings"

	"github.com/sahil87/gig/internal/clis"
)

// namedJSON installs into a named-hooks document (agy's hooks.json): the top
// level is a map of named hooks, and gig owns exactly the one key gig-<tool>.
type namedJSON struct{}

// hookTimeout is the per-handler timeout agy's handlers carry, written as the
// JSON number agy's schema expects.
const (
	hookTimeout     = "30"
	hookTimeoutKind = "number"
)

// A handler is flat ({type, command, timeout}) or sits in a nested group
// ({"matcher": m, "hooks": [handler]}). agy fires its tool events
// (PreToolUse/PostToolUse) only for nested groups, so an entry with a matcher
// is written as a group; every other entry stays flat.
const (
	groupMatcherKey = "matcher"
	groupHooksKey   = "hooks"
)

func namedKey(tool string) string { return "gig-" + tool }

func (namedJSON) Install(def *clis.Definition, tool string, argv []string, dryRun bool) (InstallResult, error) {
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
		root.set(namedKey(tool), namedHookValue(desired))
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

func namedHookValue(entries []Entry) *jnode {
	val := objNode()
	for _, e := range entries {
		arr := val.get(e.Event)
		if arr == nil {
			arr = arrNode()
			val.set(e.Event, arr)
		}
		arr.elems = append(arr.elems, namedElementNode(e))
	}
	return val
}

// namedElementNode is what install writes into an event's array for one entry:
// a nested group when the entry has a matcher, else the flat handler.
func namedElementNode(e Entry) *jnode {
	if e.Matcher == "" {
		return namedHandlerNode(e)
	}
	group := objNode()
	group.set(groupMatcherKey, strNode(e.Matcher))
	hooks := arrNode()
	hooks.elems = append(hooks.elems, namedHandlerNode(e))
	group.set(groupHooksKey, hooks)
	return group
}

// namedHandlerNode is the handler object install writes for one entry. It
// never carries the matcher: a matcher belongs to the group around it.
func namedHandlerNode(e Entry) *jnode {
	h := objNode()
	h.set("type", strNode("command"))
	h.set("command", strNode(e.Command))
	h.set("timeout", rawNode(hookTimeout))
	return h
}

// namedEntryShape returns the entries as status compares them: the handler type
// and timeout install writes, the whole handler object and the whole owned
// `gig-<tool>` value around it (so a group-level field such as agy's `enabled`
// is a difference too).
func namedEntryShape(entries []Entry) []Entry {
	out := make([]Entry, len(entries))
	group := canonicalNode(namedHookValue(entries))
	for i, e := range entries {
		e.Type = "command"
		e.Timeout = hookTimeout
		e.TimeoutKind = hookTimeoutKind
		e.RawHandler = canonicalNode(namedHandlerNode(e))
		e.RawGroup = group
		out[i] = e
	}
	return out
}

func (namedJSON) Remove(def *clis.Definition, tool string, dryRun bool) (RemoveResult, error) {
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
		val := root.get(namedKey(tool))
		if val == nil {
			return cur, nil
		}
		removed = countNamedHandlers(val)
		root.del(namedKey(tool))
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

// countNamedHandlers counts the handlers under gig's named key: one for each
// flat handler and one for each handler inside a nested group.
func countNamedHandlers(val *jnode) int {
	n := 0
	if val.kind != jObject {
		return 0
	}
	for _, ev := range val.members {
		if ev.val.kind != jArray {
			continue
		}
		for _, elem := range ev.val.elems {
			if hooks := groupHooks(elem); hooks != nil {
				n += len(hooks.elems)
			} else {
				n++
			}
		}
	}
	return n
}

// groupHooks is the handler array of a nested group, or nil when elem is not
// one (a flat handler, or a group whose hooks is not an array).
func groupHooks(elem *jnode) *jnode {
	if hooks := elem.get(groupHooksKey); hooks != nil && hooks.kind == jArray {
		return hooks
	}
	return nil
}

func (namedJSON) Present(def *clis.Definition) (Snapshot, error) {
	path, err := EventPath(def)
	if err != nil {
		return problemSnapshot(def, err), nil
	}
	// Resolve before reading: R9a refuses a `..` path or link target before the
	// config is opened, so a refused settings file is never read.
	target, found, err := resolveConfig(path)
	if err != nil {
		return problemSnapshot(def, err), nil
	}
	root, body, exists, err := readSettings(target)
	snap := Snapshot{Path: path, Found: found, Entries: map[string][]Entry{}, Problems: map[string]string{}}
	if err != nil {
		// Found reports existence independent of reading.
		snap.Problems[problemAll] = err.Error()
		return snap, nil
	}
	if exists {
		snap.Body = body
	}
	tools := map[string]bool{}
	for _, m := range root.members {
		// A top-level key is gig's only when it is `gig-` plus a valid tool name;
		// any other `gig-` text is the person's and is never a tool.
		if tool, ok := strings.CutPrefix(m.key, "gig-"); ok && ValidTool(tool) {
			tools[tool] = true
		}
	}
	for tool := range tools {
		snap.Entries[tool] = presentNamedEntries(root.get(namedKey(tool)))
	}
	snap.Tools = sortedKeys(tools)
	return snap, nil
}

func (namedJSON) CurrentFrom(snap Snapshot, def *clis.Definition, tool string, argv []string) bool {
	return sameEntries(snap.Entries[tool], namedEntryShape(BuildEntries(def, tool, argv)))
}

// presentNamedEntries lists the handlers under gig's named key, flat or inside
// a nested group, carrying the handler type, the timeout with its JSON type,
// the whole handler object and the whole owned value around them, so any
// hand-edit at either level — an extra handler field or a group-level field
// install does not write — reads as stale. A handler in a group takes the
// group's matcher.
func presentNamedEntries(val *jnode) []Entry {
	var out []Entry
	if val == nil || val.kind != jObject {
		return out
	}
	group := canonicalNode(val)
	for _, ev := range val.members {
		if ev.val.kind != jArray {
			continue
		}
		for _, elem := range ev.val.elems {
			if elem.kind != jObject {
				continue
			}
			if hooks := groupHooks(elem); hooks != nil {
				for _, h := range hooks.elems {
					if h.kind == jObject {
						out = append(out, presentNamedHandler(ev.key, elem.get(groupMatcherKey), h, group))
					}
				}
				continue
			}
			out = append(out, presentNamedHandler(ev.key, elem.get(groupMatcherKey), elem, group))
		}
	}
	return out
}

// presentNamedHandler is the entry for one handler object h of event. matcher
// is the group's matcher, or the flat handler's own matcher field (the shape
// gig wrote before nested groups, which agy never fires for tool events).
func presentNamedHandler(event string, matcher, h *jnode, group string) Entry {
	timeoutKind, timeout := scalarTyped(h.get("timeout"))
	return Entry{
		Event:          event,
		Matcher:        scalarString(matcher),
		MatcherPresent: matcher != nil,
		Command:        scalarString(h.get("command")),
		Type:           handlerType(h.get("type")),
		Timeout:        timeout,
		TimeoutKind:    timeoutKind,
		RawHandler:     canonicalNode(h),
		RawGroup:       group,
	}
}

// scalarTyped reports a scalar's JSON kind ("string" or "number" for anything
// unquoted) and its text, so values that differ only in type never compare
// equal.
func scalarTyped(n *jnode) (kind, text string) {
	if n == nil || n.kind != jScalar {
		return "", ""
	}
	if strings.HasPrefix(n.raw, `"`) {
		return "string", scalarString(n)
	}
	return "number", n.raw
}

func init() { registerInstaller(clis.InstallerNamedJSON, func() installer { return namedJSON{} }) }
