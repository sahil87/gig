package main

import (
	"path/filepath"
	"strings"
	"testing"
)

// A legacy definition with only a start command has no chat facts: locating is
// exit 1, and resume/fork name the missing capability, never an invalid id.
func TestChatPath_LegacyDefinitionWithoutChat(t *testing.T) {
	home := t.TempDir()
	writeCLI(t, home, "legacy", "description: legacy\nstart: [legacybin]\n")

	r := runEnv(t, chatOpts(t, home), "chat", "path", "legacy:abc")
	if r.exit != 1 || !strings.Contains(r.stderr, "cannot locate legacy chats") {
		t.Errorf("chat path: exit %d, stderr %q; want exit 1 naming the capability", r.exit, r.stderr)
	}
	for _, verb := range []string{"resume", "fork"} {
		r := runEnv(t, chatOpts(t, home), "who", "--"+verb, "legacy:abc", "--json")
		if r.exit != 1 || !strings.Contains(r.stderr, "chat."+verb) {
			t.Errorf("who --%s: exit %d, stderr %q; want exit 1 naming chat.%s", verb, r.exit, r.stderr, verb)
		}
	}
}

// who/start reject the same id `chat path` rejects: a definition that widens
// chat.id cannot widen the inherited reader's own grammar.
func TestWho_ResumeSharesTheReaderGuard(t *testing.T) {
	home := t.TempDir()
	writeCLI(t, home, "kid", `description: kid
extends: claude
chat:
  id: '.+'
`)
	o := chatOpts(t, home)
	if r := runEnv(t, o, "chat", "path", "kid:not-a-uuid"); r.exit != 2 {
		t.Errorf("chat path: exit %d, want 2", r.exit)
	}
	if r := runEnv(t, o, "who", "--resume", "kid:not-a-uuid", "--json"); r.exit != 2 {
		t.Errorf("who --resume: exit %d, stderr %q; want 2", r.exit, r.stderr)
	}
	if r := runEnv(t, o, "who", "--resume", "kid:"+claudeID, "--json"); r.exit != 0 {
		t.Errorf("who --resume with a valid id: exit %d, stderr %q; want 0", r.exit, r.stderr)
	}
	if r := runEnv(t, o, "who", "--fork", "kid:not-a-uuid", "--json"); r.exit != 2 {
		t.Errorf("who --fork: exit %d, want 2", r.exit)
	}
}

// Syntactically impossible CLI names are usage errors before any definition
// is read, even with no usable config root.
func TestChatUsage_BadCLINameCheckedBeforeLoading(t *testing.T) {
	home := t.TempDir()
	writeCLI(t, home, "broken", "description: broken\n")
	r := runEnv(t, chatOpts(t, home), "chat", "path", "bad cli:"+claudeID)
	if r.exit != 2 {
		t.Fatalf("exit %d, want 2", r.exit)
	}
	if strings.Contains(r.stderr, "warning:") {
		t.Errorf("stderr shows definitions were loaded first: %q", r.stderr)
	}

	// With no HOME at all, the malformed flag is still a usage error, not a
	// configuration failure.
	for _, args := range [][]string{
		{"who", "--resume", "bad cli:" + claudeID},
		{"who", "--resume="},
		{"start", "--fork="},
	} {
		r := runEnv(t, opts{noHome: true}, args...)
		if r.exit != 2 {
			t.Errorf("%v: exit %d, stderr %q; want 2", args, r.exit, r.stderr)
		}
	}
}

// Even under a definition that widens chat.id, `chat ls` never emits an id the
// hard floor or the reader's grammar rejects.
func TestChatLS_KimiWideDefinitionCannotEmitUnsafeIDs(t *testing.T) {
	home := t.TempDir()
	writeCLI(t, home, "kimi", `description: wide kimi
start: [kimi]
chat:
  id: '.*'
  locate: {reader: kimi}
  resume: ["--session", "{id}"]
`)
	root := filepath.Join(home, ".kimi-code", "sessions", "wd")
	writeFile(t, filepath.Join(root, "-rf", "agents", "main", "wire.jsonl"), "{}\n")
	longID := "session_" + strings.Repeat("a", 140)
	writeFile(t, filepath.Join(root, longID, "agents", "main", "wire.jsonl"), "{}\n")
	writeFile(t, filepath.Join(root, kimiID, "agents", "main", "wire.jsonl"), "{}\n")

	rows, _, r := chatLSJSON(t, chatOpts(t, home), "--cli", "kimi")
	if r.exit != 0 {
		t.Fatalf("exit %d, stderr %q", r.exit, r.stderr)
	}
	if len(rows) != 1 || rows[0].ID != kimiID {
		t.Errorf("rows = %+v, want only %s", rows, kimiID)
	}
	if r := runEnv(t, chatOpts(t, home), "chat", "path", "kimi:-rf"); r.exit != 2 {
		t.Errorf("chat path kimi:-rf: exit %d, want 2", r.exit)
	}
}

// An indexed session whose directory basename differs from its sessionId still
// lists, with the index's id and workDir.
func TestChatLS_KimiIndexedDirectoryWithDifferentBasename(t *testing.T) {
	home := t.TempDir()
	root := filepath.Join(home, ".kimi-code")
	sessionDir := filepath.Join(root, "sessions", "wd_a", "custom-name")
	wire := writeFile(t, filepath.Join(sessionDir, "agents", "main", "wire.jsonl"), "{}\n")
	writeFile(t, filepath.Join(root, "session_index.jsonl"),
		`{"sessionId":"`+kimiID+`","sessionDir":"`+sessionDir+`","workDir":"/work/x"}`+"\n")

	rows, _, r := chatLSJSON(t, chatOpts(t, home), "--cli", "kimi")
	if r.exit != 0 {
		t.Fatalf("exit %d, stderr %q", r.exit, r.stderr)
	}
	if len(rows) != 1 || rows[0].ID != kimiID || rows[0].Path != wire {
		t.Fatalf("rows = %+v, want the indexed session at %s", rows, wire)
	}
	if rows[0].Cwd == nil || *rows[0].Cwd != "/work/x" {
		t.Errorf("cwd = %v, want /work/x", rows[0].Cwd)
	}
	if got, r := chatPathJSON(t, chatOpts(t, home), "kimi:"+kimiID); r.exit != 0 || got.Path != wire {
		t.Errorf("chat path = %+v (exit %d), want %s", got, r.exit, wire)
	}
}
