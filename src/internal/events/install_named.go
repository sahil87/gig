package events

import (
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
	var res InstallResult
	edit := func() error {
		root, body, exists, err := readJSONSettings(path)
		if err != nil {
			return err
		}
		root.set(namedKey(tool), namedHookValue(desired))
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
		val := root.get(namedKey(tool))
		if val == nil {
			res = RemoveResult{Path: path, Action: ActionAbsent}
			return nil
		}
		removed := countNamedHandlers(val)
		root.del(namedKey(tool))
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
	tools := map[string]bool{}
	for _, m := range root.members {
		if strings.HasPrefix(m.key, "gig-") {
			tools[strings.TrimPrefix(m.key, "gig-")] = true
		}
	}
	for tool := range tools {
		snap.Entries[tool] = presentNamedEntries(root.get(namedKey(tool)))
	}
	snap.Tools = sortedKeys(tools)
	return snap, nil
}

func (namedJSON) CurrentFrom(snap Snapshot, def *clis.Definition, tool string, argv []string) bool {
	desired := withType(BuildEntries(def, tool, argv), "command")
	for i := range desired {
		desired[i].Timeout = hookTimeout
		desired[i].TimeoutKind = hookTimeoutKind
	}
	return sameEntries(snap.Entries[tool], desired)
}

// presentNamedEntries lists the flat handlers under gig's named key, carrying
// the handler type and the timeout with its JSON type, so a hand-edit of
// either reads as stale.
func presentNamedEntries(val *jnode) []Entry {
	var out []Entry
	if val == nil || val.kind != jObject {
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
			timeoutKind, timeout := scalarTyped(h.get("timeout"))
			out = append(out, Entry{
				Event:       ev.key,
				Matcher:     scalarString(h.get("matcher")),
				Command:     scalarString(h.get("command")),
				Type:        handlerType(h.get("type")),
				Timeout:     timeout,
				TimeoutKind: timeoutKind,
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
