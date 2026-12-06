package events

import (
	"fmt"
	"strings"

	"github.com/sahil87/gig/internal/clis"
)

// namedJSON installs into a named-hooks document (agy's hooks.json): the top
// level is a map of named hooks, and gig owns exactly the one key gig-<tool>.
type namedJSON struct{}

// hookTimeout is the per-handler timeout agy's flat handlers carry, written as
// the JSON number agy's schema expects.
const (
	hookTimeout     = "30"
	hookTimeoutKind = "number"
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
		arr.elems = append(arr.elems, namedHandlerNode(e))
	}
	return val
}

// namedHandlerNode is the handler object install writes for one entry.
func namedHandlerNode(e Entry) *jnode {
	h := objNode()
	h.set("type", strNode("command"))
	h.set("command", strNode(e.Command))
	h.set("timeout", rawNode(hookTimeout))
	if e.Matcher != "" {
		h.set("matcher", strNode(e.Matcher))
	}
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

func countNamedHandlers(val *jnode) int {
	n := 0
	if val.kind != jObject {
		return 0
	}
	for _, ev := range val.members {
		if ev.val.kind == jArray {
			n += len(ev.val.elems)
		}
	}
	return n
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

// presentNamedEntries lists the flat handlers under gig's named key, carrying
// the handler type, the timeout with its JSON type, the whole handler object and
// the whole owned value around them, so any hand-edit at either level — an
// extra handler field or a group-level field install does not write — reads as
// stale.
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
		for _, h := range ev.val.elems {
			if h.kind != jObject {
				continue
			}
			timeoutKind, timeout := scalarTyped(h.get("timeout"))
			matcherNode := h.get("matcher")
			out = append(out, Entry{
				Event:          ev.key,
				Matcher:        scalarString(matcherNode),
				MatcherPresent: matcherNode != nil,
				Command:        scalarString(h.get("command")),
				Type:           handlerType(h.get("type")),
				Timeout:        timeout,
				TimeoutKind:    timeoutKind,
				RawHandler:     canonicalNode(h),
				RawGroup:       group,
			})
		}
	}
	return out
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
