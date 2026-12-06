package main

import (
	"os/exec"
	"path/filepath"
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
	for _, event := range []string{"SessionStart", "PreInvocation", "Stop"} {
		handlers, ok := val[event].([]any)
		if !ok || len(handlers) != 1 {
			t.Fatalf("%s handlers = %v", event, val[event])
		}
		h := handlers[0].(map[string]any)
		if h["type"] != "command" || h["timeout"] == nil {
			t.Errorf("%s handler = %v, want type command and a timeout", event, h)
		}
		if !strings.HasSuffix(h["command"].(string), " gig-events:hexokit") {
			t.Errorf("%s command = %q", event, h["command"])
		}
	}

	// The Reply makes the installed entry print exactly `{}`.
	stop := val["Stop"].([]any)[0].(map[string]any)
	out, err := exec.Command("/bin/sh", "-c", stop["command"].(string)).CombinedOutput()
	if err != nil || string(out) != "{}\n" {
		t.Errorf("agy entry output = %q, err %v, want {}\\n", out, err)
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
