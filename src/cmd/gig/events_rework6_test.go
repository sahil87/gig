package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestEventsClaude_RefusesDotDotAfterAMissingComponent: when the events path
// climbs `..` after a component that does not exist, the kernel reads one path
// and a lexical collapse names another. install must refuse the ambiguous path
// instead of replacing a file it never read.
func TestEventsClaude_RefusesDotDotAfterAMissingComponent(t *testing.T) {
	f, o := eventsRig(t, "claude")
	collapsed := filepath.Join(f.home, "claude-settings.json")
	const personal = `{"hooks": {}}` + "\n"
	writeFile(t, collapsed, personal)
	writeCLI(t, f.home, "myclaude", "extends: claude\nstart: [claude]\nevents:\n  path: \"~/missing/../claude-settings.json\"\n")

	r := runEnv(t, o, installArgs("--cli", "myclaude")...)
	if r.exit != 1 {
		t.Fatalf("exit = %d, want 1 (the ambiguous path must be refused): %s%s", r.exit, r.stdout, r.stderr)
	}
	if after := readFile(t, collapsed); after != personal {
		t.Errorf("the write replaced a file the read never saw:\n%s", after)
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

// TestEventsCopilot_ResolvesItsDirectoryBeforeBuildingTheFilePath: the file gig
// installs into a whole-file CLI is built from the physically resolved
// directory, so install, rm and the snapshot reader all see one identity even
// when the path climbs `..` after a symlinked component.
func TestEventsCopilot_ResolvesItsDirectoryBeforeBuildingTheFilePath(t *testing.T) {
	f, o := eventsRig(t, "copilot")
	physical := filepath.Join(f.home, ".copilot", "deep", "a", "hooks")
	mkdir(t, filepath.Join(f.home, ".copilot", "deep", "a", "b"))
	if err := os.Symlink(filepath.Join(f.home, ".copilot", "deep", "a", "b"), filepath.Join(f.home, ".copilot", "link")); err != nil {
		t.Fatal(err)
	}
	writeCLI(t, f.home, "mycopilot", "extends: copilot\nstart: [copilot]\nevents:\n  path: \"~/.copilot/link/../hooks\"\n")

	if r := runEnv(t, o, installArgs("--cli", "mycopilot")...); r.exit != 0 {
		t.Fatalf("install exit = %d: %s%s", r.exit, r.stdout, r.stderr)
	}
	if _, err := os.Stat(filepath.Join(physical, "gig-hexokit.json")); err != nil {
		t.Errorf("the file must be written in the physically resolved directory: %v", err)
	}
	if _, err := os.Stat(filepath.Join(f.home, ".copilot", "hooks")); !os.IsNotExist(err) {
		t.Error("the lexically collapsed directory must not be used")
	}

	lr := runEnv(t, o, "events", "ls", "mycopilot", "--json")
	if lr.exit != 0 {
		t.Fatalf("ls exit = %d: %s", lr.exit, lr.stderr)
	}
	rows := eventsRows(t, lr)
	if len(rows) != 1 || rows[0]["found"] != true {
		t.Fatalf("ls must find the file in the resolved directory: %v", rows)
	}
	if tools, _ := rows[0]["tools"].([]any); len(tools) != 1 || tools[0] != "hexokit" {
		t.Errorf("ls tools = %v, want [hexokit]", tools)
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
