package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The export lock is opened without following links: a pre-existing .lock
// symlink in the (explicitly supported) export directory is refused, and
// nothing is created or truncated outside the state home.
func TestChatPath_ExportLockSymlinkIsRefused(t *testing.T) {
	home := t.TempDir()
	stateHome := t.TempDir()
	bin := t.TempDir()
	writeFakeOpencode(t, bin, "")
	o := opts{home: home, env: []string{"PATH=" + bin, "XDG_STATE_HOME=" + stateHome}}

	// An overdue-permission export dir carrying a .lock symlink pointing
	// outside the state home, at a path that does not exist yet: a followed,
	// creating open would leave a file there.
	dir := filepath.Join(stateHome, "gig", "chats", "opencode")
	mkdir(t, dir)
	if err := os.Chmod(dir, 0o777); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "outside-lock")
	if err := os.Symlink(outside, filepath.Join(dir, ".lock")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}

	_, r := chatPathJSON(t, o, "opencode:"+opencodeID)
	if r.exit != 1 || !strings.Contains(r.stderr, "refusing") {
		t.Fatalf("exit %d, stderr %q; want exit 1 refusing the lock symlink", r.exit, r.stderr)
	}
	if _, err := os.Stat(outside); !os.IsNotExist(err) {
		t.Errorf("the lock symlink was followed and created %s", outside)
	}
	if _, err := os.Stat(filepath.Join(dir, opencodeID+".json")); !os.IsNotExist(err) {
		t.Error("an export was written although its lock could not be taken")
	}
}

// Two index records for one Kimi id: the first names a directory with no wire
// file, the second the real one whose basename differs from the id. `chat path`
// continues to the second record, so it agrees with `chat ls`.
func TestChatPath_KimiLocateTriesNextIndexRecord(t *testing.T) {
	home := t.TempDir()
	root := filepath.Join(home, ".kimi-code")
	staleDir := filepath.Join(root, "sessions", "wd_a", "stale")
	realDir := filepath.Join(root, "sessions", "wd_b", "custom-name")
	want := writeFile(t, filepath.Join(realDir, "agents", "main", "wire.jsonl"), "{}\n")
	writeFile(t, filepath.Join(root, "session_index.jsonl"),
		fmt.Sprintf("{\"sessionId\":%q,\"sessionDir\":%q,\"workDir\":\"/old\"}\n", kimiID, staleDir)+
			fmt.Sprintf("{\"sessionId\":%q,\"sessionDir\":%q,\"workDir\":\"/new\"}\n", kimiID, realDir))

	rows, _, r := chatLSJSON(t, chatOpts(t, home), "--cli", "kimi")
	if r.exit != 0 {
		t.Fatalf("chat ls: exit %d, stderr %q", r.exit, r.stderr)
	}
	if len(rows) != 1 || rows[0].ID != kimiID || rows[0].Path != want {
		t.Fatalf("chat ls rows = %+v, want the second record's %s", rows, want)
	}
	got, r := chatPathJSON(t, chatOpts(t, home), "kimi:"+kimiID)
	if r.exit != 0 {
		t.Fatalf("chat path: exit %d, stderr %q; want the readable second record", r.exit, r.stderr)
	}
	if got.Path != rows[0].Path {
		t.Errorf("chat path = %q, chat ls = %q; they must agree", got.Path, rows[0].Path)
	}
}

// An explicitly empty --cwd= or --cli= is a usage error naming the flag, not a
// silent "no filter".
func TestChatLS_ExplicitEmptyFiltersAreUsageErrors(t *testing.T) {
	home := t.TempDir()
	// A row an unfiltered scan returns, so an empty filter must be the reason
	// for the failure, not an empty store.
	writeAgyChat(t, filepath.Join(home, ".gemini", "antigravity-cli", "brain"), agyID)
	if rows, _, r := chatLSJSON(t, chatOpts(t, home)); r.exit != 0 || len(rows) != 1 {
		t.Fatalf("unfiltered: exit %d, rows %+v, stderr %q", r.exit, rows, r.stderr)
	}

	for _, tc := range []struct{ arg, flag string }{
		{"--cwd=", "--cwd"},
		{"--cli=", "--cli"},
	} {
		r := runEnv(t, chatOpts(t, home), "chat", "ls", tc.arg)
		if r.exit != 2 || !strings.Contains(r.stderr, tc.flag) {
			t.Errorf("%s: exit %d, stderr %q; want exit 2 naming %s", tc.arg, r.exit, r.stderr, tc.flag)
		}
	}
}

// A relative CLI home override (CODEX_HOME=store) resolves to an absolute path,
// so the returned path is usable from another directory.
func TestChatPath_RelativeHomeOverrideReturnsAbsolutePaths(t *testing.T) {
	base := t.TempDir()
	want := writeCodexChat(t, filepath.Join(base, "store"), codexID, "/w")
	o := opts{home: t.TempDir(), dir: base, env: []string{"PATH=" + t.TempDir(), "CODEX_HOME=store"}}

	got, r := chatPathJSON(t, o, "codex:"+codexID)
	if r.exit != 0 {
		t.Fatalf("chat path: exit %d, stderr %q", r.exit, r.stderr)
	}
	if !filepath.IsAbs(got.Path) || got.Path != want {
		t.Errorf("chat path = %q, want the absolute %q", got.Path, want)
	}
	rows, _, r := chatLSJSON(t, o, "--cli", "codex")
	if r.exit != 0 || len(rows) != 1 {
		t.Fatalf("chat ls: exit %d, rows %+v, stderr %q", r.exit, rows, r.stderr)
	}
	if !filepath.IsAbs(rows[0].Path) || rows[0].Path != want {
		t.Errorf("chat ls path = %q, want the absolute %q", rows[0].Path, want)
	}
}

// --resume/--fork are value-taking only on the commands that define them; a
// command that rejects them must not swallow the following --json, so the
// usage failure still carries its JSON envelope.
func TestRun_ChatFlagsDoNotSwallowJSONDetection(t *testing.T) {
	for _, args := range [][]string{
		{"run", "--fork", "--json"},
		{"run", "--resume", "--json"},
	} {
		r := runEnv(t, opts{}, args...)
		if r.exit != 2 {
			t.Errorf("%v: exit %d, want 2", args, r.exit)
		}
		if !strings.Contains(r.stdout, "\"error\"") {
			t.Errorf("%v: stdout lacks the JSON error envelope: %q", args, r.stdout)
		}
	}
}
