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
	var res InstallResult
	err = withConfigLock(path, func() error {
		body, exists, err := readConfig(path)
		if err != nil {
			return err
		}
		if exists && !hookFileOwned(body, tool) {
			return fmt.Errorf("%s exists and is not owned by gig events --by %s; refusing to overwrite it", path, tool)
		}
		newBody := hookFileBody(desired)
		if exists && newBody == body {
			res = InstallResult{Path: path, Action: ActionUnchanged, Entries: desired}
			return nil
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
	})
	if err != nil {
		return InstallResult{Path: path}, err
	}
	return res, nil
}

func (hookFile) Remove(def *clis.Definition, tool string, dryRun bool) (RemoveResult, error) {
	path, err := hookFilePath(def, tool)
	if err != nil {
		return RemoveResult{Path: path}, err
	}
	var res RemoveResult
	err = withConfigLock(path, func() error {
		body, exists, err := readConfig(path)
		if err != nil {
			return err
		}
		if !exists {
			res = RemoveResult{Path: path, Action: ActionAbsent}
			return nil
		}
		if !hookFileOwned(body, tool) {
			return fmt.Errorf("%s carries no gig events --by %s mark; leaving it untouched", path, tool)
		}
		removed := hookFileCount(body)
		if dryRun {
			res = RemoveResult{Path: path, Action: ActionWouldRm, Removed: removed}
			return nil
		}
		if err := removeRegularFile(path); err != nil {
			return err
		}
		res = RemoveResult{Path: path, Action: ActionRemoved, Removed: removed}
		return nil
	})
	if err != nil {
		return RemoveResult{Path: path}, err
	}
	return res, nil
}

func (hookFile) Present(def *clis.Definition) (Snapshot, error) {
	dir, err := EventPath(def)
	if err != nil {
		return Snapshot{}, err
	}
	snap := Snapshot{Path: dir, Found: false, Entries: map[string][]Entry{}, Bodies: map[string]string{}}
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return snap, nil
	}
	snap.Found = true
	tools := map[string]bool{}
	entries, err := os.ReadDir(dir)
	if err != nil {
		snap.Problem = err.Error()
		return snap, nil
	}
	for _, f := range entries {
		name := f.Name()
		if f.IsDir() || !strings.HasPrefix(name, "gig-") || !strings.HasSuffix(name, ".json") {
			continue
		}
		tool := strings.TrimSuffix(strings.TrimPrefix(name, "gig-"), ".json")
		body, exists, err := readConfig(filepath.Join(dir, name))
		if err != nil {
			snap.Problem = fmt.Sprintf("%s: %v", filepath.Join(dir, name), err)
			continue
		}
		if !exists || !hookFileOwned(body, tool) {
			continue
		}
		tools[tool] = true
		snap.Entries[tool] = hookFileEntries(body, tool)
		snap.Bodies[tool] = body
	}
	snap.Tools = sortedKeys(tools)
	return snap, nil
}

// hookFileEntries lists the flat entries a tool's whole file holds, for status.
func hookFileEntries(body, tool string) []Entry {
	var out []Entry
	root, err := parseEmptyObject(body)
	if err != nil {
		return out
	}
	hooks := root.get("hooks")
	if hooks == nil || hooks.kind != jObject {
		return out
	}
	for _, ev := range hooks.members {
		if ev.val.kind != jArray {
			continue
		}
		for _, h := range ev.val.elems {
			out = append(out, Entry{
				Event:   ev.key,
				Matcher: scalarString(h.get("matcher")),
				Command: scalarString(h.get("command")),
				Type:    handlerType(h.get("type")),
			})
		}
	}
	return out
}

func (hookFile) CurrentFrom(snap Snapshot, def *clis.Definition, tool string, argv []string) bool {
	body, owned := snap.Bodies[tool]
	if !owned {
		return false
	}
	return body == hookFileBody(BuildEntries(def, tool, argv))
}

func init() { registerInstaller(clis.InstallerHookFile, func() installer { return hookFile{} }) }
