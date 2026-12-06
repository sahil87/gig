package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func codexHooks(home string) string { return filepath.Join(home, ".codex", "hooks.json") }

func TestEventsCodex_InstallAndHomeOverride(t *testing.T) {
	f, o := eventsRig(t, "codex")
	r := runEnv(t, o, installArgs("--cli", "codex")...)
	if r.exit != 0 {
		t.Fatalf("exit %d: %s", r.exit, r.stderr)
	}
	if !strings.Contains(r.stderr, "Codex") && !strings.Contains(r.stderr, "/hooks") {
		t.Errorf("install must print the /hooks trust note on stderr: %q", r.stderr)
	}
	entries := nestedEntries(t, codexHooks(f.home))
	if len(gigCommands(entries, "hexokit")) == 0 {
		t.Fatal("no codex entries written")
	}
	// CODEX_HOME moves the file.
	custom := t.TempDir()
	o2 := o
	o2.env = append(append([]string{}, o.env...), "CODEX_HOME="+custom)
	if r := runEnv(t, o2, "events", "install", "--by", "hexokit", "--cli", "codex", "--", "/bin/sh", "-c", "true", "{moment}"); r.exit != 0 {
		t.Fatal(r.stderr)
	}
	if _, err := os.Stat(filepath.Join(custom, "hooks.json")); err != nil {
		t.Errorf("CODEX_HOME override not honored: %v", err)
	}
}

func TestEvents_OneCLIRefusedOthersProceed(t *testing.T) {
	f, o := eventsRig(t, "claude", "codex")
	writeFile(t, claudeSettings(f.home), "{bad\n") // malformed
	r := runEnv(t, o, "events", "install", "--by", "hexokit", "--cli", "claude", "--cli", "codex", "--", "/bin/sh", "-c", "true", "{moment}")
	if r.exit != 1 {
		t.Fatalf("exit = %d, want 1", r.exit)
	}
	if !strings.Contains(r.stderr, "claude: failed") || !strings.Contains(r.stderr, claudeSettings(f.home)) {
		t.Errorf("claude's refusal must reach stderr with the path: %q", r.stderr)
	}
	entries := nestedEntries(t, codexHooks(f.home))
	if len(gigCommands(entries, "hexokit")) == 0 {
		t.Error("codex should still be written when claude is refused")
	}
}
