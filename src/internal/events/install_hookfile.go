package events

import (
	"fmt"
	"os"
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
	dir, err := EventPath(def)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "gig-"+tool+".json"), nil
}

// hookFileBody renders the whole hook file for the desired entries.
func hookFileBody(entries []Entry) string {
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
	return string(encodeJSON(root, "  ", true))
}

// hookFileOwned reports whether body is a file gig authored for tool: it parses,
// has a hooks object, holds at least one command entry, and every command
// carries this tool's mark.
func hookFileOwned(body, tool string) bool {
	root, err := parseEmptyObject(body)
	if err != nil {
		return false
	}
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
			if MarkedTool(scalarString(h.get("command"))) != tool {
				return false
			}
			n++
		}
	}
	return n > 0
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
	body, exists, err := readConfig(path)
	if err != nil {
		return InstallResult{Path: path}, err
	}
	if exists && !hookFileOwned(body, tool) {
		return InstallResult{Path: path}, fmt.Errorf("%s exists and is not owned by gig events --by %s; refusing to overwrite it", path, tool)
	}
	newBody := hookFileBody(desired)
	if exists && newBody == body {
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

func (hookFile) Remove(def *clis.Definition, tool string, dryRun bool) (RemoveResult, error) {
	path, err := hookFilePath(def, tool)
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
	if !hookFileOwned(body, tool) {
		return RemoveResult{Path: path}, fmt.Errorf("%s carries no gig events --by %s mark; leaving it untouched", path, tool)
	}
	removed := hookFileCount(body)
	if dryRun {
		return RemoveResult{Path: path, Action: ActionWouldRm, Removed: removed}, nil
	}
	if err := os.Remove(path); err != nil {
		return RemoveResult{Path: path}, err
	}
	pruneParent(path)
	return RemoveResult{Path: path, Action: ActionRemoved, Removed: removed}, nil
}

func (hookFile) Present(def *clis.Definition) (Present, error) {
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
		if f.IsDir() || !strings.HasPrefix(name, "gig-") || !strings.HasSuffix(name, ".json") {
			continue
		}
		tool := strings.TrimSuffix(strings.TrimPrefix(name, "gig-"), ".json")
		body, _, err := readConfig(filepath.Join(dir, name))
		if err != nil {
			continue
		}
		if hookFileOwned(body, tool) {
			tools[tool] = true
		}
	}
	pres.Tools = sortedKeys(tools)
	return pres, nil
}

func (hookFile) Current(def *clis.Definition, tool string, argv []string) (bool, error) {
	path, err := hookFilePath(def, tool)
	if err != nil {
		return false, err
	}
	body, exists, err := readConfig(path)
	if err != nil {
		return false, err
	}
	if !exists || !hookFileOwned(body, tool) {
		return false, nil
	}
	return body == hookFileBody(BuildEntries(def, tool, argv)), nil
}

func init() { registerInstaller(clis.InstallerHookFile, func() installer { return hookFile{} }) }
