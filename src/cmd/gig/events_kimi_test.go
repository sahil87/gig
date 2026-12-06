package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func kimiConfig(home string) string { return filepath.Join(home, ".kimi-code", "config.toml") }

func TestEventsKimi_BlockRoundTrip(t *testing.T) {
	f, o := eventsRig(t, "kimi")
	original := "default_model = \"kimi-k2\"\n[permissions]\nmode = \"auto\"\n"
	path := writeFile(t, kimiConfig(f.home), original)
	if r := runEnv(t, o, installArgs("--cli", "kimi")...); r.exit != 0 {
		t.Fatalf("exit %d: %s", r.exit, r.stderr)
	}
	body, _ := os.ReadFile(path)
	s := string(body)
	for _, want := range []string{"# >>> gig events: hexokit >>>", "[[hooks]]", `event = "SessionStart"`, `command = "`, "# <<< gig events: hexokit <<<", "default_model", "mode = \"auto\""} {
		if !strings.Contains(s, want) {
			t.Errorf("kimi config lacks %q:\n%s", want, s)
		}
	}
	// Re-running is unchanged.
	r := runEnv(t, o, installArgs("--cli", "kimi", "--json")...)
	m := eventsJSON(t, r)
	if got := m["clis"].([]any)[0].(map[string]any)["action"]; got != "unchanged" {
		t.Errorf("second install action = %v, want unchanged", got)
	}
	// rm restores the file byte-for-byte.
	if r := runEnv(t, o, "events", "rm", "--by", "hexokit", "--cli", "kimi"); r.exit != 0 {
		t.Fatal(r.stderr)
	}
	restored, _ := os.ReadFile(path)
	if string(restored) != original {
		t.Errorf("rm did not restore the TOML file:\n%q\nwant\n%q", restored, original)
	}
}

func TestEventsKimi_TwoToolsAndMalformedBlock(t *testing.T) {
	f, o := eventsRig(t, "kimi")
	path := writeFile(t, kimiConfig(f.home), "x = 1\n")
	for _, tool := range []string{"hexokit", "fab"} {
		if r := runEnv(t, o, "events", "install", "--by", tool, "--cli", "kimi", "--", "/bin/sh", "-c", "true", "{moment}"); r.exit != 0 {
			t.Fatal(r.stderr)
		}
	}
	body, _ := os.ReadFile(path)
	if !strings.Contains(string(body), "# >>> gig events: hexokit >>>") || !strings.Contains(string(body), "# >>> gig events: fab >>>") {
		t.Error("both tools' blocks must coexist")
	}
	if r := runEnv(t, o, "events", "rm", "--by", "fab", "--cli", "kimi"); r.exit != 0 {
		t.Fatal(r.stderr)
	}
	body, _ = os.ReadFile(path)
	if strings.Contains(string(body), "gig events: fab") || !strings.Contains(string(body), "gig events: hexokit") {
		t.Error("rm of fab must remove only fab's block")
	}

	// A begin without an end is malformed: refuse, leave the file untouched.
	broken := "# >>> gig events: hexokit >>>\n[[hooks]]\n"
	writeFile(t, kimiConfig(f.home), broken)
	r := runEnv(t, o, installArgs("--cli", "kimi")...)
	if r.exit != 1 {
		t.Fatalf("malformed block exit = %d, want 1", r.exit)
	}
	after, _ := os.ReadFile(kimiConfig(f.home))
	if string(after) != broken {
		t.Error("a malformed block's file must be left untouched")
	}
}
