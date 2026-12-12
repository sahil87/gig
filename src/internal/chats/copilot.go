package chats

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"path/filepath"
	"strings"
)

// --- copilot ---

// copilot keeps one directory per session at
// <root>/session-state/<uuid>/, holding events.jsonl (the transcript) and
// workspace.yaml (id, cwd and bookkeeping). The reader confirms events.jsonl is
// a regular file; the cwd comes from workspace.yaml's cwd line, else the
// session.start event's context.cwd, and nothing else is read out
// (Constitution X).
type copilotReader struct{}

func (copilotReader) ValidID(id string) bool { return uuidAnyCaseRe.MatchString(id) }

// copilotSessionsDir is where the per-session directories live.
func copilotSessionsDir(root string) string { return filepath.Join(root, "session-state") }

func copilotEvents(root, id string) string {
	return filepath.Join(copilotSessionsDir(root), id, "events.jsonl")
}

func (copilotReader) Locate(root, id string, accept func(string) bool) (string, error) {
	// The directory is named by the id as spelled on disk, so both guards run
	// on that spelling before any path is built from it.
	for _, name := range listDir(copilotSessionsDir(root)) {
		if !strings.EqualFold(name, id) || !copilotSafeID(name) || !accept(name) {
			continue
		}
		if path := copilotEvents(root, name); regularFile(path) {
			return path, nil
		}
	}
	return "", ErrNotFound
}

func (copilotReader) Scan(root string, accept func(string) bool) []scanItem {
	var items []scanItem
	for _, name := range listDir(copilotSessionsDir(root)) {
		if !copilotSafeID(name) || !accept(name) {
			continue
		}
		if path := copilotEvents(root, name); regularFile(path) {
			items = append(items, scanItem{Path: path, Header: true, ID: name})
		}
	}
	return items
}

// copilotSafeID is the two guards for a directory name before any path is
// built under it: the hard floor and the reader's UUID grammar.
func copilotSafeID(id string) bool {
	return hardIDFloor.MatchString(id) && uuidAnyCaseRe.MatchString(id)
}

// Describe reads the id from the session directory's name and the cwd from
// workspace.yaml, falling back to the session.start event. An unreadable
// session describes nothing.
func (copilotReader) Describe(path string) (string, *string) {
	dir := filepath.Dir(path)
	id := filepath.Base(dir)
	if !copilotSafeID(id) {
		return "", nil
	}
	if cwd := copilotWorkspaceCwd(filepath.Join(dir, "workspace.yaml")); cwd != nil {
		return id, cwd
	}
	return id, copilotStartCwd(path)
}

// copilotWorkspaceCwd reads the top-level `cwd:` line of workspace.yaml, which
// is flat key: value text. Only that one line is kept.
func copilotWorkspaceCwd(path string) *string {
	f, err := openRegularFile(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	r := bufio.NewReader(io.LimitReader(f, headerLimit))
	for {
		line, err := r.ReadString('\n')
		if value, ok := strings.CutPrefix(line, "cwd:"); ok {
			if v := strings.Trim(strings.TrimSpace(value), `"'`); v != "" {
				return ptr(v)
			}
		}
		if err != nil {
			return nil
		}
	}
}

// copilotStartCwd reads data.context.cwd from the first session.start event.
func copilotStartCwd(path string) *string {
	var cwd *string
	readHeader(path, func(line []byte) bool {
		if !bytes.Contains(line, []byte(`"session.start"`)) {
			return false
		}
		var ev struct {
			Type string `json:"type"`
			Data struct {
				Context struct {
					Cwd string `json:"cwd"`
				} `json:"context"`
			} `json:"data"`
		}
		if json.Unmarshal(line, &ev) != nil || ev.Type != "session.start" {
			return false
		}
		if ev.Data.Context.Cwd != "" {
			cwd = ptr(ev.Data.Context.Cwd)
		}
		return true
	})
	return cwd
}
