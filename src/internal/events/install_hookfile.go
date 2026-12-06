package events

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/sahil87/gig/internal/clis"
)

// hookFile installs into a CLI that loads one JSON file per source: gig owns the
// whole file <path>/gig-<tool>.json (mode 0600).
type hookFile struct{}

// HookFileVersion is the "version" Copilot's hook files carry.
const HookFileVersion = "1"

func hookFilePath(def *clis.Definition, tool string) (string, error) {
	dir, err := resolvedEventDir(def)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "gig-"+tool+".json"), nil
}

// hookFileConfiguredPath is the file path under the CONFIGURED directory (before
// symlink resolution). Only this directory may be pruned after a removal, so a
// symlink pointing at it is never left dangling.
func hookFileConfiguredPath(def *clis.Definition, tool string) (string, error) {
	dir, err := EventPath(def)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "gig-"+tool+".json"), nil
}

// hookFileCommandFields are the command-bearing fields a Copilot hook entry may
// carry: gig writes only `command`, but the CLI lets the person override it per
// platform. Every one that is present must carry gig's mark, or the entry is not
// gig's to rewrite or remove.
var hookFileCommandFields = []string{"command", "bash", "powershell", "linux", "osx", "windows"}

// hookFileBody renders the whole hook file for the desired entries.
func hookFileBody(entries []Entry) (string, error) {
	root := objNode()
	root.set("version", rawNode(HookFileVersion))
	hooks := objNode()
	for _, e := range entries {
		arr := hooks.get(e.Event)
		if arr == nil {
			arr = arrNode()
			hooks.set(e.Event, arr)
		}
		h := objNode()
		h.set("type", strNode("command"))
		h.set("command", strNode(e.Command))
		if e.Matcher != "" {
			h.set("matcher", strNode(e.Matcher))
		}
		arr.elems = append(arr.elems, h)
	}
	root.set("hooks", hooks)
	body, err := encodeJSON(root, "  ", true)
	if err != nil {
		return "", err
	}
	return string(body), nil
}

// hookFileShapeProblem returns the malformed shape in a parsed hook file that
// leaves its entries uninspectable, or "" when the shape is usable. A gig-named
// file with such a shape is a problem, not a person's file: status reports it as
// an error row counted as stale, and install and rm refuse it.
func hookFileShapeProblem(root *jnode) string {
	hooks := root.get("hooks")
	if hooks == nil {
		return ""
	}
	if hooks.kind != jObject {
		return `"hooks" is not an object`
	}
	for i, ev := range hooks.members {
		if ev.val.kind != jArray {
			return fmt.Sprintf(`"hooks" entry %d is not an array`, i+1)
		}
	}
	return ""
}

// hookFileOwned reports whether body is a file gig authored for tool: it
// parses and every command-bearing field of every entry carries this tool's
// mark, or is absent.
func hookFileOwned(body, tool string) bool {
	root, err := parseEmptyObject(body)
	if err != nil {
		return false
	}
	return hookFileOwnedRoot(root, tool)
}

func hookFileCount(body string) int {
	root, err := parseEmptyObject(body)
	if err != nil {
		return 0
	}
	hooks := root.get("hooks")
	if hooks == nil || hooks.kind != jObject {
		return 0
	}
	n := 0
	for _, ev := range hooks.members {
		n += len(ev.val.elems)
	}
	return n
}

func (hookFile) Install(def *clis.Definition, tool string, argv []string, dryRun bool) (InstallResult, error) {
	path, err := hookFilePath(def, tool)
	if err != nil {
		return InstallResult{Path: path}, err
	}
	desired := BuildEntries(def, tool, argv)
	newBody, err := hookFileBody(desired)
	if err != nil {
		return InstallResult{Path: path}, fmt.Errorf("%s: %w", path, err)
	}
	changed, err := withConfig(path, dryRun, 0o600, func(cur []byte, exists bool) ([]byte, error) {
		if exists && !hookFileOwned(string(cur), tool) {
			return nil, fmt.Errorf("%s exists and is not owned by gig events --by %s; refusing to overwrite it", path, tool)
		}
		return []byte(newBody), nil
	})
	if err != nil {
		return InstallResult{Path: path}, err
	}
	return InstallResult{Path: path, Action: installAction(changed, dryRun), Entries: desired}, nil
}

func (hookFile) Remove(def *clis.Definition, tool string, dryRun bool) (RemoveResult, error) {
	path, err := hookFilePath(def, tool)
	if err != nil {
		return RemoveResult{Path: path}, err
	}
	pruneAt, err := hookFileConfiguredPath(def, tool)
	if err != nil {
		return RemoveResult{Path: path}, err
	}
	removed := 0
	changed, err := withConfigAt(path, pruneAt, dryRun, 0o600, func(cur []byte, exists bool) ([]byte, error) {
		if !exists {
			return nil, nil
		}
		if !hookFileOwned(string(cur), tool) {
			return nil, fmt.Errorf("%s carries no gig events --by %s mark; leaving it untouched", path, tool)
		}
		removed = hookFileCount(string(cur))
		return nil, nil
	})
	if err != nil {
		return RemoveResult{Path: path}, err
	}
	return RemoveResult{Path: path, Action: removeAction(changed, dryRun), Removed: removed}, nil
}

func (hookFile) Present(def *clis.Definition) (Snapshot, error) {
	dir, err := resolvedEventDir(def)
	if err != nil {
		// A directory that cannot be resolved (a loop, a permission, a
		// non-directory) is a file-level problem for this CLI only, so the
		// status snapshot and doctor keep reporting every other CLI.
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
		if !strings.HasPrefix(name, "gig-") || !strings.HasSuffix(name, ".json") {
			continue
		}
		tool := strings.TrimSuffix(strings.TrimPrefix(name, "gig-"), ".json")
		if !ValidTool(tool) {
			continue // not a name gig writes: not gig's file
		}
		// A problem with one tool's own file is that tool's problem: a healthy
		// sibling in the same directory is never blamed for it.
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
		root, err := parseEmptyObject(body)
		if err != nil {
			snap.Problems[tool] = fmt.Sprintf("%s is not valid JSON", file)
			continue
		}
		// A malformed shape leaves the entries uninspectable: it is a problem
		// with this tool's own file, never a healthy sibling's.
		if problem := hookFileShapeProblem(root); problem != "" {
			snap.Problems[tool] = fmt.Sprintf("%s: %s", file, problem)
			continue
		}
		if !hookFileOwnedRoot(root, tool) {
			continue // the person's file at gig's name: not gig's, not a problem
		}
		tools[tool] = true
		snap.Bodies[tool] = body
	}
	snap.Tools = sortedKeys(tools)
	return snap, nil
}

// hookFileOwnedRoot is hookFileOwned over an already-parsed document.
func hookFileOwnedRoot(root *jnode, tool string) bool {
	hooks := root.get("hooks")
	if hooks == nil || hooks.kind != jObject {
		return false
	}
	n := 0
	for _, ev := range hooks.members {
		if ev.val.kind != jArray {
			return false
		}
		for _, h := range ev.val.elems {
			if h.kind != jObject {
				return false
			}
			marked := false
			for _, field := range hookFileCommandFields {
				cmd := h.get(field)
				if cmd == nil {
					continue
				}
				if MarkedTool(scalarString(cmd)) != tool {
					return false
				}
				marked = true
			}
			if !marked {
				return false // an entry with no command at all is not gig's
			}
			n++
		}
	}
	return n > 0
}

func (hookFile) CurrentFrom(snap Snapshot, def *clis.Definition, tool string, argv []string) bool {
	body, owned := snap.Bodies[tool]
	if !owned {
		return false
	}
	got, err := parseEmptyObject(body)
	if err != nil {
		return false
	}
	wantBody, err := hookFileBody(BuildEntries(def, tool, argv))
	if err != nil {
		return false
	}
	want, err := parseEmptyObject(wantBody)
	if err != nil {
		return false
	}
	// Compare decoded, typed values, so an escaped spelling of the same command
	// is current.
	return canonicalNode(got) == canonicalNode(want)
}

func init() { registerInstaller(clis.InstallerHookFile, func() installer { return hookFile{} }) }
