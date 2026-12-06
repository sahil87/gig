package main

import (
	"os"
	"path/filepath"
	"testing"
)

func copilotHookFile(home, tool string) string {
	return filepath.Join(home, ".copilot", "hooks", "gig-"+tool+".json")
}

func TestEventsCopilot_HookFileShapeAndMode(t *testing.T) {
	f, o := eventsRig(t, "copilot")
	if r := runEnv(t, o, installArgs("--cli", "copilot")...); r.exit != 0 {
		t.Fatalf("exit %d: %s", r.exit, r.stderr)
	}
	path := copilotHookFile(f.home, "hexokit")
	doc := readJSON(t, path)
	if doc["version"] == nil {
		t.Errorf("file lacks version: %v", doc)
	}
	hooks, _ := doc["hooks"].(map[string]any)
	if hooks == nil {
		t.Fatal("file lacks hooks")
	}
	// Flat entries: the handler is directly under the event array.
	entry := hooks["preToolUse"].([]any)[0].(map[string]any)
	if entry["type"] != "command" || entry["hooks"] != nil {
		t.Errorf("copilot entries must be flat: %v", entry)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("hook file mode = %v, want 0600", info.Mode().Perm())
	}
}

func TestEventsCopilot_UnownedFileUntouchedAndRmDeletes(t *testing.T) {
	f, o := eventsRig(t, "copilot")
	// A person's file at gig's name is not owned: install refuses it.
	path := writeFile(t, copilotHookFile(f.home, "hexokit"), `{"version":1,"hooks":{"x":[{"type":"command","command":"echo mine"}]}}`+"\n")
	r := runEnv(t, o, installArgs("--cli", "copilot")...)
	if r.exit != 1 {
		t.Fatalf("install over an unowned file exit = %d, want 1", r.exit)
	}
	body, _ := os.ReadFile(path)
	if string(body) != `{"version":1,"hooks":{"x":[{"type":"command","command":"echo mine"}]}}`+"\n" {
		t.Error("an unowned file must be left untouched")
	}
	// Remove it, then install to a fresh owned file and rm it back to absent.
	os.Remove(path)
	if r := runEnv(t, o, installArgs("--cli", "copilot")...); r.exit != 0 {
		t.Fatal(r.stderr)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal("install did not write the hook file")
	}
	if r := runEnv(t, o, "events", "rm", "--by", "hexokit", "--cli", "copilot"); r.exit != 0 {
		t.Fatal(r.stderr)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("rm did not delete the owned file: %v", err)
	}
}
