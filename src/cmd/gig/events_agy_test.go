package main

import (
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func agyHooks(home string) string { return filepath.Join(home, ".gemini", "config", "hooks.json") }

func TestEventsAgy_NamedHookShape(t *testing.T) {
	f, o := eventsRig(t, "agy")
	person := `{"mine": {"Stop": [{"type": "command", "command": "echo person"}]}}` + "\n"
	path := writeFile(t, agyHooks(f.home), person)
	if r := runEnv(t, o, installArgs("--cli", "agy")...); r.exit != 0 {
		t.Fatalf("exit %d: %s", r.exit, r.stderr)
	}
	doc := readJSON(t, path)
	if doc["mine"] == nil {
		t.Fatal("the person's named hook was removed")
	}
	val, ok := doc["gig-hexokit"].(map[string]any)
	if !ok {
		t.Fatalf("gig-hexokit key missing: %v", doc)
	}
	// Flat handlers: agy fires these as {type, command, timeout}.
	for _, event := range []string{"SessionStart", "PreInvocation", "Stop"} {
		handlers, ok := val[event].([]any)
		if !ok || len(handlers) != 1 {
			t.Fatalf("%s handlers = %v", event, val[event])
		}
		h := handlers[0].(map[string]any)
		if h["type"] != "command" || h["timeout"] == nil || h["matcher"] != nil || h["hooks"] != nil {
			t.Errorf("%s handler = %v, want a flat type command handler with a timeout", event, h)
		}
		if !strings.HasSuffix(h["command"].(string), " gig-events:hexokit") {
			t.Errorf("%s command = %q", event, h["command"])
		}
	}
	// Tool events fire only as nested groups: agy 1.5.28 never fires a flat
	// handler for them, even one that carries a matcher field.
	for _, event := range []string{"PreToolUse", "PostToolUse"} {
		groups, ok := val[event].([]any)
		if !ok || len(groups) != 1 {
			t.Fatalf("%s groups = %v", event, val[event])
		}
		group := groups[0].(map[string]any)
		inner, _ := group["hooks"].([]any)
		if group["matcher"] != "*" || len(inner) != 1 || group["type"] != nil || group["command"] != nil {
			t.Fatalf("%s group = %v, want {matcher *, hooks [one handler]}", event, group)
		}
		h := inner[0].(map[string]any)
		if h["type"] != "command" || h["timeout"] == nil || h["matcher"] != nil ||
			!strings.HasSuffix(h["command"].(string), " gig-events:hexokit") {
			t.Errorf("%s handler = %v", event, h)
		}
	}
	for _, event := range []string{"SessionStart", "PreInvocation", "Stop", "PreToolUse", "PostToolUse"} {
		if _, ok := val[event]; !ok {
			t.Errorf("%s is not installed", event)
		}
	}

	// No reply: a PreToolUse handler that prints {} denies the tool call in
	// agy 1.5.28, so every installed command must print nothing and exit 0.
	for _, event := range []string{"Stop", "PreToolUse"} {
		var command string
		if event == "PreToolUse" {
			command = val[event].([]any)[0].(map[string]any)["hooks"].([]any)[0].(map[string]any)["command"].(string)
		} else {
			command = val[event].([]any)[0].(map[string]any)["command"].(string)
		}
		out, err := exec.Command("/bin/sh", "-c", command).CombinedOutput()
		if err != nil || len(out) != 0 {
			t.Errorf("agy %s entry output = %q, err %v, want nothing", event, out, err)
		}
	}
	if strings.Contains(readFile(t, path), "printf") {
		t.Error("an agy hook command must not print a reply")
	}

	if r := runEnv(t, o, "events", "rm", "--by", "hexokit", "--cli", "agy"); r.exit != 0 {
		t.Fatal(r.stderr)
	}
	after := readJSON(t, path)
	if after["gig-hexokit"] != nil {
		t.Error("rm must remove gig's named key")
	}
	if after["mine"] == nil {
		t.Error("rm must keep the person's named hook")
	}
}

func TestEventsAgy_StatusCurrent(t *testing.T) {
	f, o := eventsRig(t, "agy")
	if r := runEnv(t, o, installArgs("--cli", "agy")...); r.exit != 0 {
		t.Fatal(r.stderr)
	}
	if r := runEnv(t, o, "events", "status", "--json"); r.exit != 0 {
		t.Fatalf("status exit = %d: %s", r.exit, r.stdout)
	}
	_ = f
}

func TestEventsAgy_ListsToolMoments(t *testing.T) {
	_, o := eventsRig(t, "agy")
	r := runEnv(t, o, "events", "ls", "agy", "--json")
	if r.exit != 0 {
		t.Fatalf("exit %d: %s", r.exit, r.stderr)
	}
	rows := eventsRows(t, r)
	if len(rows) != 1 {
		t.Fatalf("rows = %v", rows)
	}
	got := []string{}
	for _, m := range rows[0]["moments"].([]any) {
		got = append(got, m.(string))
	}
	want := []string{"session_start", "turn_start", "tool_start", "tool_end", "idle"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("moments = %v, want %v", got, want)
	}
	note, _ := rows[0]["note"].(string)
	if !strings.Contains(note, "waiting") || !strings.Contains(note, "session_end") {
		t.Errorf("note = %q, want it to say agy never reports waiting or session_end", note)
	}
}

// TestEventsAgy_DryRunPrintsNoReply: the planned entries never carry a printf
// of {}.
func TestEventsAgy_DryRunPrintsNoReply(t *testing.T) {
	_, o := eventsRig(t, "agy")
	r := runEnv(t, o, installArgs("--cli", "agy", "--dry-run")...)
	if r.exit != 0 {
		t.Fatalf("exit %d: %s", r.exit, r.stderr)
	}
	if strings.Contains(r.stdout, "printf") || !strings.Contains(r.stdout, "PreToolUse") {
		t.Errorf("dry-run output:\n%s", r.stdout)
	}
}

// TestEventsAgy_StatusReadsTheNestedInstallAsCurrent: install writes nested
// groups and status, reading them back, finds nothing stale.
func TestEventsAgy_StatusReadsTheNestedInstallAsCurrent(t *testing.T) {
	_, o := eventsRig(t, "agy")
	if r := runEnv(t, o, installArgs("--cli", "agy")...); r.exit != 0 {
		t.Fatal(r.stderr)
	}
	r := runEnv(t, o, "events", "status", "--json")
	if r.exit != 0 {
		t.Fatalf("status exit = %d: %s", r.exit, r.stdout)
	}
	for _, row := range eventsRows(t, r) {
		if row["cli"] == "agy" && (row["current"] != true || row["present"] != true) {
			t.Errorf("agy row = %v, want present and current", row)
		}
	}
}
