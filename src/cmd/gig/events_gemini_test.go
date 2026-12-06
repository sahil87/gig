package main

import (
	"os"
	"path/filepath"
	"strings"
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

func TestEventsGemini_DryRunAndCoexistence(t *testing.T) {
	f, o := eventsRig(t, "gemini")
	original := `{"secret": "SECRET-XYZ", "hooks": {}}` + "\n"
	path := writeFile(t, geminiSettings(f.home), original)
	r := runEnv(t, o, installArgs("--cli", "gemini", "--dry-run")...)
	if r.exit != 0 {
		t.Fatalf("dry-run exit %d: %s", r.exit, r.stderr)
	}
	if strings.Contains(r.stdout+r.stderr, "SECRET-XYZ") {
		t.Error("dry-run must never print the config's content")
	}
	after, _ := os.ReadFile(path)
	if string(after) != original {
		t.Error("dry-run changed the config file")
	}
	// Two tools coexist, and each removes only its own entries.
	for _, tool := range []string{"hexokit", "fab"} {
		if r := runEnv(t, o, "events", "install", "--by", tool, "--cli", "gemini", "--", "/bin/sh", "-c", "true", "{moment}"); r.exit != 0 {
			t.Fatalf("install %s: %s", tool, r.stderr)
		}
	}
	entries := nestedEntries(t, path)
	if len(gigCommands(entries, "hexokit")) == 0 || len(gigCommands(entries, "fab")) == 0 {
		t.Fatal("both tools' entries must be present")
	}
	if r := runEnv(t, o, "events", "rm", "--by", "fab", "--cli", "gemini"); r.exit != 0 {
		t.Fatal(r.stderr)
	}
	entries = nestedEntries(t, path)
	if len(gigCommands(entries, "hexokit")) == 0 || len(gigCommands(entries, "fab")) != 0 {
		t.Error("rm of fab must leave hexokit's entries and remove only fab's")
	}
	if s := runEnv(t, o, "events", "status"); s.exit != 0 {
		t.Fatalf("the remaining tool must be current, exit %d: %s", s.exit, s.stdout)
	}
}

