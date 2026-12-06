package events

import (
	"strings"

	"github.com/sahil87/gig/internal/clis"
)

// namedJSON installs into a named-hooks document (agy's hooks.json): the top
// level is a map of named hooks, and gig owns exactly the one key gig-<tool>.
type namedJSON struct{}

// hookTimeout is the per-handler timeout agy's flat handlers carry.
const hookTimeout = "30"

func namedKey(tool string) string { return "gig-" + tool }

func (namedJSON) Install(def *clis.Definition, tool string, argv []string, dryRun bool) (InstallResult, error) {
	path, err := EventPath(def)
	if err != nil {
		return InstallResult{Path: path}, err
	}
	desired := BuildEntries(def, tool, argv)
	root, body, exists, err := readJSONSettings(path)
	if err != nil {
		return InstallResult{Path: path}, err
	}
	root.set(namedKey(tool), namedHookValue(desired))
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

func namedHookValue(entries []Entry) *jnode {
	val := objNode()
	for _, e := range entries {
		arr := val.get(e.Event)
		if arr == nil {
			arr = arrNode()
			val.set(e.Event, arr)
		}
		h := objNode()
		h.set("type", strNode("command"))
		h.set("command", strNode(e.Command))
		h.set("timeout", rawNode(hookTimeout))
		if e.Matcher != "" {
			h.set("matcher", strNode(e.Matcher))
		}
		arr.elems = append(arr.elems, h)
	}
	return val
}

func (namedJSON) Remove(def *clis.Definition, tool string, dryRun bool) (RemoveResult, error) {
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
	val := root.get(namedKey(tool))
	if val == nil {
		return RemoveResult{Path: path, Action: ActionAbsent}, nil
	}
	removed := countNamedHandlers(val)
	root.del(namedKey(tool))
	newBody := encodeSettings(root, body, exists)
	if dryRun {
		return RemoveResult{Path: path, Action: ActionWouldRm, Removed: removed}, nil
	}
	if err := writeConfigFile(path, []byte(newBody), 0o600); err != nil {
		return RemoveResult{Path: path}, err
	}
	return RemoveResult{Path: path, Action: ActionRemoved, Removed: removed}, nil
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

func (namedJSON) Present(def *clis.Definition) (Present, error) {
	path, err := EventPath(def)
	if err != nil {
		return Present{}, err
	}
	root, _, exists, err := readJSONSettings(path)
	if err != nil {
		return Present{Path: path, Found: exists, Problem: err.Error()}, nil
	}
	tools := map[string]bool{}
	for _, m := range root.members {
		if strings.HasPrefix(m.key, "gig-") {
			tools[strings.TrimPrefix(m.key, "gig-")] = true
		}
	}
	return Present{Path: path, Found: exists, Tools: sortedKeys(tools)}, nil
}

func (namedJSON) Current(def *clis.Definition, tool string, argv []string) (bool, error) {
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
	val := root.get(namedKey(tool))
	if val == nil {
		return false, nil
	}
	return sameEntries(presentNamedEntries(val), BuildEntries(def, tool, argv)), nil
}

func presentNamedEntries(val *jnode) []Entry {
	var out []Entry
	if val.kind != jObject {
		return out
	}
	for _, ev := range val.members {
		if ev.val.kind != jArray {
			continue
		}
		for _, h := range ev.val.elems {
			if h.kind != jObject {
				continue
			}
			out = append(out, Entry{Event: ev.key, Matcher: scalarString(h.get("matcher")), Command: scalarString(h.get("command"))})
		}
	}
	return out
}

func init() { registerInstaller(clis.InstallerNamedJSON, func() installer { return namedJSON{} }) }
