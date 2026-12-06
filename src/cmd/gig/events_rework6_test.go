package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestEventsClaude_RefusesDotDotPath: an events path with a `..` component is
// refused before anything is written; the refusal names the expanded path and
// leaves a file at the lexically collapsed location untouched.
func TestEventsClaude_RefusesDotDotPath(t *testing.T) {
	f, o := eventsRig(t, "claude")
	collapsed := filepath.Join(f.home, "claude-settings.json")
	const personal = `{"hooks": {}}` + "\n"
	writeFile(t, collapsed, personal)
	writeCLI(t, f.home, "myclaude", "extends: claude\nstart: [claude]\nevents:\n  path: \"~/missing/../claude-settings.json\"\n")

	r := runEnv(t, o, installArgs("--cli", "myclaude")...)
	if r.exit != 1 {
		t.Fatalf("exit = %d, want 1 (a `..` path must be refused): %s%s", r.exit, r.stdout, r.stderr)
	}
	wantPath := f.home + "/missing/../claude-settings.json"
	if !strings.Contains(r.stderr, wantPath) {
		t.Errorf("the refusal must name the expanded path %q: %q", wantPath, r.stderr)
	}
	if !strings.Contains(r.stderr, "not allowed in an events path") {
		t.Errorf("the refusal must say `..` is not allowed in an events path: %q", r.stderr)
	}
	if after := readFile(t, collapsed); after != personal {
		t.Errorf("the write replaced a file the install should never have reached:\n%s", after)
	}
}

// TestEventsCopilot_PersonalPlatformCommandMakesTheFileUnowned: a Copilot hook
// file is gig's only when every command-bearing field of every entry carries
// this tool's mark. A personal platform override beside a marked command is
// never rewritten or removed.
func TestEventsCopilot_PersonalPlatformCommandMakesTheFileUnowned(t *testing.T) {
	f, o := eventsRig(t, "copilot")
	body := `{"version": "1", "hooks": {"preToolUse": [{"type": "command", "command": "/bin/sh -c 'true' gig-events:hexokit", "bash": "echo mine"}]}}` + "\n"
	path := writeFile(t, copilotHookFile(f.home, "hexokit"), body)

	if r := runEnv(t, o, installArgs("--cli", "copilot")...); r.exit != 1 {
		t.Fatalf("install exit = %d, want 1 (a personal override makes the file unowned): %s", r.exit, r.stderr)
	}
	if after := readFile(t, path); after != body {
		t.Errorf("install rewrote a file carrying a personal platform command:\n%s", after)
	}
	if r := runEnv(t, o, "events", "rm", "--by", "hexokit", "--cli", "copilot"); r.exit != 1 {
		t.Fatalf("rm exit = %d, want 1", r.exit)
	}
	if after := readFile(t, path); after != body {
		t.Errorf("rm removed a file carrying a personal platform command:\n%s", after)
	}
}

// TestEventsKimi_RefusesMarkersInsideAMultilineString: marker text inside a
// TOML multiline string is the person's content, not a block boundary. install,
// rm and status all refuse the file untouched.
func TestEventsKimi_RefusesMarkersInsideAMultilineString(t *testing.T) {
	f, o := eventsRig(t, "kimi")
	body := "notes = \"\"\"\n# >>> gig events: hexokit >>>\n# <<< gig events: hexokit <<<\n\"\"\"\nkeep = 1\n"
	path := writeFile(t, kimiConfig(f.home), body)

	if r := runEnv(t, o, installArgs("--cli", "kimi")...); r.exit != 1 {
		t.Fatalf("install exit = %d, want 1: %s%s", r.exit, r.stdout, r.stderr)
	}
	if after := readFile(t, path); after != body {
		t.Errorf("install edited a marker inside a multiline string:\n%s", after)
	}
	if r := runEnv(t, o, "events", "rm", "--by", "hexokit", "--cli", "kimi"); r.exit != 1 {
		t.Fatalf("rm exit = %d, want 1", r.exit)
	}
	if after := readFile(t, path); after != body {
		t.Errorf("rm deleted part of a multiline string:\n%s", after)
	}

	s := runEnv(t, o, "events", "status", "--json")
	if s.exit != 1 {
		t.Fatalf("status exit = %d, want 1: %s", s.exit, s.stdout)
	}
	var found bool
	for _, row := range eventsRows(t, s) {
		if row["cli"] == "kimi" && row["present"] == true && strings.Contains(row["detail"].(string), "multiline") {
			found = true
		}
	}
	if !found {
		t.Errorf("status must report the multiline-string ambiguity: %v", eventsRows(t, s))
	}
}

// TestEventsCopilot_RefusesDotDotInItsDirectoryPath: a whole-file CLI's events
// directory that climbs `..` after a symlinked component is refused, and no
// directory is created at either the physical or the lexically collapsed path.
func TestEventsCopilot_RefusesDotDotInItsDirectoryPath(t *testing.T) {
	f, o := eventsRig(t, "copilot")
	mkdir(t, filepath.Join(f.home, ".copilot", "deep", "a", "b"))
	if err := os.Symlink(filepath.Join(f.home, ".copilot", "deep", "a", "b"), filepath.Join(f.home, ".copilot", "link")); err != nil {
		t.Fatal(err)
	}
	writeCLI(t, f.home, "mycopilot", "extends: copilot\nstart: [copilot]\nevents:\n  path: \"~/.copilot/link/../hooks\"\n")

	r := runEnv(t, o, installArgs("--cli", "mycopilot")...)
	if r.exit != 1 {
		t.Fatalf("install exit = %d, want 1 (a `..` path must be refused): %s%s", r.exit, r.stdout, r.stderr)
	}
	if !strings.Contains(r.stderr, "not allowed in an events path") {
		t.Errorf("the refusal must say `..` is not allowed: %q", r.stderr)
	}
	if _, err := os.Stat(filepath.Join(f.home, ".copilot", "deep", "a", "hooks")); !os.IsNotExist(err) {
		t.Error("the refused install created a directory at the physically resolved path")
	}
	if _, err := os.Stat(filepath.Join(f.home, ".copilot", "hooks")); !os.IsNotExist(err) {
		t.Error("the refused install created a directory at the lexically collapsed path")
	}
}

// TestEventsClaude_ShapeErrorNamesNoPersonalKey: a shape error names the file
// and a position in gig's own structure, never a key or value from the person's
// config — including in dry-run output and status.
func TestEventsClaude_ShapeErrorNamesNoPersonalKey(t *testing.T) {
	f, o := eventsRig(t, "claude")
	body := `{"hooks": {"SECRET-EVENT": {"hooks": []}}}` + "\n"
	path := writeFile(t, claudeSettings(f.home), body)

	r := runEnv(t, o, installArgs("--cli", "claude", "--dry-run")...)
	if r.exit != 1 {
		t.Fatalf("exit = %d, want 1: %s%s", r.exit, r.stdout, r.stderr)
	}
	if all := r.stdout + r.stderr; strings.Contains(all, "SECRET-EVENT") {
		t.Errorf("the shape error quotes a key from the person's config: %q", all)
	}
	s := runEnv(t, o, "events", "status", "--json")
	if s.exit != 1 {
		t.Fatalf("status exit = %d, want 1: %s", s.exit, s.stdout)
	}
	if strings.Contains(s.stdout, "SECRET-EVENT") {
		t.Errorf("status quotes a key from the person's config: %s", s.stdout)
	}
	if after := readFile(t, path); after != body {
		t.Error("a refused install must leave the config untouched")
	}
}

// TestEventsClaude_GroupHooksShapeIsAnErrorRow: a matcher group whose hooks is
// not an array is malformed. install and rm refuse the file, and status reports
// an error row counted as stale.
func TestEventsClaude_GroupHooksShapeIsAnErrorRow(t *testing.T) {
	f, o := eventsRig(t, "claude")
	body := `{"hooks": {"Stop": [{"matcher": "m", "hooks": "not-an-array"}]}}` + "\n"
	path := writeFile(t, claudeSettings(f.home), body)

	for _, args := range [][]string{
		installArgs("--cli", "claude"),
		{"events", "rm", "--by", "hexokit", "--cli", "claude"},
	} {
		if r := runEnv(t, o, args...); r.exit != 1 {
			t.Errorf("%v exit = %d, want 1", args, r.exit)
		}
	}
	if after := readFile(t, path); after != body {
		t.Error("a config with a malformed group must be left untouched")
	}
	s := runEnv(t, o, "events", "status", "--json")
	if s.exit != 1 {
		t.Fatalf("status exit = %d, want 1: %s", s.exit, s.stdout)
	}
	var rows []map[string]any
	for _, row := range eventsRows(t, s) {
		if row["cli"] == "claude" {
			rows = append(rows, row)
		}
	}
	if len(rows) != 1 || rows[0]["present"] != true || rows[0]["detail"].(string) == "" {
		t.Errorf("want one error row for claude, got %v", rows)
	}
}

// TestEventsCopilot_HooksShapeIsAnErrorRow: a gig-named Copilot file whose
// hooks field is not an object is malformed, not a person's file. status
// reports an error row counted as stale, and install refuses it untouched.
func TestEventsCopilot_HooksShapeIsAnErrorRow(t *testing.T) {
	f, o := eventsRig(t, "copilot")
	body := `{"version": "1", "hooks": []}` + "\n"
	path := writeFile(t, copilotHookFile(f.home, "hexokit"), body)

	if r := runEnv(t, o, installArgs("--cli", "copilot")...); r.exit != 1 {
		t.Fatalf("install exit = %d, want 1", r.exit)
	}
	if after := readFile(t, path); after != body {
		t.Error("a malformed gig-named file must be left untouched")
	}
	s := runEnv(t, o, "events", "status", "--json")
	if s.exit != 1 {
		t.Fatalf("status exit = %d, want 1: %s", s.exit, s.stdout)
	}
	var found bool
	for _, row := range eventsRows(t, s) {
		if row["cli"] == "copilot" && row["tool"] == "hexokit" && row["present"] == true && strings.Contains(row["detail"].(string), "hooks") {
			found = true
		}
	}
	if !found {
		t.Errorf("the malformed hooks field must be an error row: %v", eventsRows(t, s))
	}
}

// TestEventsLs_ConflictRowStillReportsFound: a shared config path is a conflict
// row, but `found` still reports whether the file exists — the field is
// independent of the conflict.
func TestEventsLs_ConflictRowStillReportsFound(t *testing.T) {
	f, o := eventsRig(t, "claude")
	writeFile(t, claudeSettings(f.home), `{"hooks": {}}`+"\n")
	writeCLI(t, f.home, "myclaude", "extends: claude\nstart: [claude]\nevents:\n  path: \"~/.claude/settings.json\"\n")

	r := runEnv(t, o, "events", "ls", "claude", "--json")
	if r.exit != 0 {
		t.Fatalf("ls exit = %d: %s%s", r.exit, r.stdout, r.stderr)
	}
	rows := eventsRows(t, r)
	if len(rows) != 1 {
		t.Fatalf("ls rows = %v", rows)
	}
	if rows[0]["found"] != true {
		t.Errorf("a conflicted row must still report found: %v", rows[0])
	}
	if detail, _ := rows[0]["detail"].(string); !strings.Contains(detail, "myclaude") {
		t.Errorf("the conflict row must name the other CLI: %v", rows[0])
	}
}
