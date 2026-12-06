package main

import (
	"path/filepath"
	"testing"
)

func geminiSettings(home string) string {
	return filepath.Join(home, ".gemini", "settings.json")
}

func TestEventsGemini_Install(t *testing.T) {
	f, o := eventsRig(t, "gemini")
	if r := runEnv(t, o, installArgs("--cli", "gemini")...); r.exit != 0 {
		t.Fatal(r.stderr)
	}
	entries := nestedEntries(t, geminiSettings(f.home))
	foundToolPermission := false
	for _, e := range entries {
		if e["event"] == "Notification" && e["matcher"] == "ToolPermission" {
			foundToolPermission = true
		}
	}
	if !foundToolPermission {
		t.Error("gemini's Notification/ToolPermission entry is missing")
	}
}

