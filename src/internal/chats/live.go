package chats

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"syscall"
)

// claudeLive builds the sessionId → alive map from a Claude root's
// sessions/<pid>.json files. A chat with no session file is absent (the
// caller treats absence as not live).
func claudeLive(root string) map[string]bool {
	alive := map[string]bool{}
	for _, m := range glob(filepath.Join(root, "sessions", "*.json")) {
		var rec struct {
			PID       int    `json:"pid"`
			SessionID string `json:"sessionId"`
		}
		firstLine(m, func(line []byte) {
			_ = json.Unmarshal(line, &rec)
		})
		if rec.SessionID == "" {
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

// processAlive reports whether pid names a live process. EPERM means it lives
// but is not ours.
func processAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}
