package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

const copilotID = "98c66a3f-9498-471e-90af-685027482971"

// writeCopilotChat writes <root>/session-state/<id>/events.jsonl. A workspace
// body, when non-empty, is written as the sibling workspace.yaml.
func writeCopilotChat(t *testing.T, root, id, events, workspace string) string {
	t.Helper()
	dir := filepath.Join(root, "session-state", id)
	if workspace != "" {
		writeFile(t, filepath.Join(dir, "workspace.yaml"), workspace)
	}
	return writeFile(t, filepath.Join(dir, "events.jsonl"), events)
}

func copilotStart(cwd string) string {
	return fmt.Sprintf("{\"type\":\"session.start\",\"data\":{\"sessionId\":%q,\"context\":{\"cwd\":%q}},\"content\":%q}\n",
		copilotID, cwd, chatMarker)
}

func TestChatPath_CopilotLocates(t *testing.T) {
	home := t.TempDir()
	want := writeCopilotChat(t, filepath.Join(home, ".copilot"), copilotID, copilotStart("/w"), "")
	got, r := chatPathJSON(t, chatOpts(t, home), "copilot:"+copilotID)
	if r.exit != 0 || got.Path != want || got.Kind != "file" {
		t.Fatalf("exit %d, result %+v, want path %q", r.exit, got, want)
	}
	if strings.Contains(r.stdout+r.stderr, chatMarker) {
		t.Error("chat content leaked")
	}
	// Case-insensitive id, like the other UUID readers.
	if _, r := chatPathJSON(t, chatOpts(t, home), "copilot:"+strings.ToUpper(copilotID)); r.exit != 0 {
		t.Errorf("upper-case id: exit %d, stderr %q", r.exit, r.stderr)
	}
	// Not found, and a bad id is a usage error.
	if r := runEnv(t, chatOpts(t, home), "chat", "path", "copilot:00000000-0000-4000-8000-000000000000"); r.exit != 1 {
		t.Errorf("missing chat: exit %d, want 1", r.exit)
	}
	if r := runEnv(t, chatOpts(t, home), "chat", "path", "copilot:short"); r.exit != 2 {
		t.Errorf("bad id: exit %d, want 2", r.exit)
	}
}

func TestChatPath_CopilotHomeOverride(t *testing.T) {
	override := t.TempDir()
	want := writeCopilotChat(t, override, copilotID, copilotStart("/w"), "")
	got, r := chatPathJSON(t, chatOpts(t, t.TempDir(), "COPILOT_HOME="+override), "copilot:"+copilotID)
	if r.exit != 0 || got.Path != want {
		t.Errorf("exit %d, path %q, want %q", r.exit, got.Path, want)
	}
}

func TestChatPath_CopilotRefusesDirectoryAndMissingEvents(t *testing.T) {
	home := t.TempDir()
	mkdir(t, filepath.Join(home, ".copilot", "session-state", copilotID, "events.jsonl")) // a directory
	if r := runEnv(t, chatOpts(t, home), "chat", "path", "copilot:"+copilotID); r.exit != 1 {
		t.Errorf("directory at events.jsonl: exit %d, want 1", r.exit)
	}
	other := "11111111-2222-4333-8444-555555555555"
	writeFile(t, filepath.Join(home, ".copilot", "session-state", other, "workspace.yaml"), "cwd: /w\n")
	if r := runEnv(t, chatOpts(t, home), "chat", "path", "copilot:"+other); r.exit != 1 {
		t.Errorf("session without events.jsonl: exit %d, want 1", r.exit)
	}
}

func TestChatLS_CopilotDescribesCwd(t *testing.T) {
	home := t.TempDir()
	root := filepath.Join(home, ".copilot")
	cwd := filepath.Join(home, "work")
	other := "11111111-2222-4333-8444-555555555555"
	third := "22222222-3333-4444-8555-666666666666"
	writeCopilotChat(t, root, copilotID, copilotStart("/ignored"), "id: "+copilotID+"\ncwd: "+cwd+"\nsummary_count: 0\n")
	writeCopilotChat(t, root, other, strings.ReplaceAll(copilotStart("/from-start"), copilotID, other), "")
	writeCopilotChat(t, root, third, "{\"type\":\"user.message\"}\n", "")

	rows, _, r := chatLSJSON(t, chatOpts(t, home), "--cli", "copilot")
	if r.exit != 0 {
		t.Fatalf("exit %d, stderr %q", r.exit, r.stderr)
	}
	byID := map[string]chatRow{}
	for _, row := range rows {
		byID[row.ID] = row
	}
	if len(byID) != 3 {
		t.Fatalf("rows = %+v, want all three sessions", rows)
	}
	if c := byID[copilotID].Cwd; c == nil || *c != cwd {
		t.Errorf("workspace.yaml cwd = %v, want %q", c, cwd)
	}
	if c := byID[other].Cwd; c == nil || *c != "/from-start" {
		t.Errorf("session.start cwd fallback = %v, want /from-start", c)
	}
	if byID[third].Cwd != nil {
		t.Errorf("no recorded cwd must be null, got %v", *byID[third].Cwd)
	}
	if strings.Contains(r.stdout+r.stderr, chatMarker) {
		t.Error("chat content leaked")
	}

	filtered, _, r := chatLSJSON(t, chatOpts(t, home), "--cli", "copilot", "--cwd", cwd)
	if r.exit != 0 || len(filtered) != 1 || filtered[0].ID != copilotID {
		t.Errorf("--cwd filter: exit %d rows %+v", r.exit, filtered)
	}
}
