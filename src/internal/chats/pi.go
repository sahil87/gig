package chats

import (
	"encoding/json"
	"path/filepath"
	"strings"
)

// --- pi ---

// pi keeps one JSONL file per session at
// <store>/--<cwd with separators replaced>--/<timestamp>_<id>.jsonl. The
// directory name is lossy, so the cwd is never decoded from it: it comes from
// the header, the file's first line (a type "session" record carrying id and
// cwd). The reader reads that line and nothing else (Constitution X).
type piReader struct{}

func (piReader) ValidID(id string) bool { return uuidAnyCaseRe.MatchString(id) }

// piSessionDirs lists the --<path>-- directories under the store, literally.
func piSessionDirs(root string) []string {
	var dirs []string
	for _, name := range listDir(root) {
		dirs = append(dirs, filepath.Join(root, name))
	}
	return dirs
}

// piFilenameID extracts the id from <timestamp>_<id>.jsonl. The timestamp has
// no underscore, so the first one ends it. The id must pass the floor and the
// reader's grammar before any path is built from it.
func piFilenameID(name string) (string, bool) {
	stem, ok := strings.CutSuffix(name, ".jsonl")
	if !ok {
		return "", false
	}
	_, id, ok := strings.Cut(stem, "_")
	if !ok || !hardIDFloor.MatchString(id) || !uuidAnyCaseRe.MatchString(id) {
		return "", false
	}
	return id, true
}

func (piReader) Locate(root, id string, accept func(string) bool) (string, error) {
	for _, dir := range piSessionDirs(root) {
		for _, name := range listDir(dir) {
			fid, ok := piFilenameID(name)
			if !ok || !strings.EqualFold(fid, id) || !accept(fid) {
				continue
			}
			path := filepath.Join(dir, name)
			if hid, _ := piHeader(path); strings.EqualFold(hid, id) {
				return path, nil
			}
		}
	}
	return "", ErrNotFound
}

func (piReader) Scan(root string, accept func(string) bool) []scanItem {
	var items []scanItem
	for _, dir := range piSessionDirs(root) {
		for _, name := range listDir(dir) {
			if id, ok := piFilenameID(name); ok && accept(id) {
				items = append(items, scanItem{Path: filepath.Join(dir, name), Header: true, ID: id})
			}
		}
	}
	return items
}

// Describe reads the id and cwd from the header. A file whose first line is
// not a session header, or whose header id is not the one in its filename,
// describes nothing.
func (piReader) Describe(path string) (string, *string) {
	id, cwd := piHeader(path)
	if fid, ok := piFilenameID(filepath.Base(path)); !ok || !strings.EqualFold(fid, id) {
		return "", nil
	}
	return id, cwd
}

// piHeader reads the first line of a session file. An unreadable file, or a
// first line that is not a type "session" record, gives no id.
func piHeader(path string) (string, *string) {
	var id string
	var cwd *string
	firstLine(path, func(line []byte) {
		var head struct {
			Type string `json:"type"`
			ID   string `json:"id"`
			Cwd  string `json:"cwd"`
		}
		if json.Unmarshal(line, &head) != nil || head.Type != "session" {
			return
		}
		id = head.ID
		if head.Cwd != "" {
			cwd = ptr(head.Cwd)
		}
	})
	return id, cwd
}
