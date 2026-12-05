package chats

import (
	"encoding/json"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"syscall"
)

// claudeLive builds the sessionId → alive map from a Claude root's
// sessions/<pid>.json files. Each file is one bounded JSON document (not one
// line); a chat with no session file is absent (the caller treats absence as
// not live).
func claudeLive(root string) map[string]bool {
	alive := map[string]bool{}
	sessions := filepath.Join(root, "sessions")
	for _, name := range listDir(sessions) {
		if !strings.HasSuffix(name, ".json") {
			continue
		}
		var rec struct {
			PID       int    `json:"pid"`
			SessionID string `json:"sessionId"`
		}
		if !readJSONFile(filepath.Join(sessions, name), &rec) || rec.SessionID == "" {
			continue
		}
		if processAlive(rec.PID) {
			alive[rec.SessionID] = true
		} else if _, seen := alive[rec.SessionID]; !seen {
			alive[rec.SessionID] = false
		}
	}
	return alive
}

// readJSONFile decodes one JSON document from at most the first headerLimit
// bytes of a regular file.
func readJSONFile(path string, v any) bool {
	f, err := openRegularFile(path)
	if err != nil {
		return false
	}
	defer f.Close()
	return json.NewDecoder(io.LimitReader(f, headerLimit)).Decode(v) == nil
}

// processAlive reports whether pid names a live process. EPERM means it lives
// but is not ours.
func processAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}
