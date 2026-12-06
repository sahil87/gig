package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// The transition deadline in export.go must also signal the exporter's process
// group when the exporter has already exited and a same-group child keeps its
// stdout open: closing the pipe alone leaves the child running.
func TestChatPath_ExportDrainDeadlineKillsTheGroupChild(t *testing.T) {
	if _, err := os.Stat("/bin/sleep"); err != nil {
		t.Skip("/bin/sleep is unavailable")
	}
	home := t.TempDir()
	stateHome := t.TempDir()
	bin := t.TempDir()
	writeFakeOpencode(t, bin, "")
	pidFile := filepath.Join(t.TempDir(), "child.pid")
	o := opts{home: home, env: []string{
		"PATH=" + bin,
		"XDG_STATE_HOME=" + stateHome,
		"FAKE_OPENCODE_PIDFILE=" + pidFile,
	}}

	start := time.Now()
	_, r := chatPathJSON(t, o, "opencode:"+opencodeGroupChildID)
	if r.exit != 1 || !strings.Contains(r.stderr, "timed out") {
		t.Fatalf("exit %d, stderr %q; want exit 1 reporting the timeout", r.exit, r.stderr)
	}
	if elapsed := time.Since(start); elapsed > 16*time.Second {
		t.Errorf("the export took %s; the deadline must bound the whole call", elapsed)
	}
	data, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatalf("the fake exporter did not record its child: %v", err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil || pid <= 1 {
		t.Fatalf("child pid %q is not a pid: %v", data, err)
	}
	// The kill is asynchronous: poll until the child is seen gone once. Gone
	// is final (a pid is not reused this fast), so there is no re-check that
	// could race the reaper.
	deadline := time.Now().Add(5 * time.Second)
	for processAlive(pid) {
		if time.Now().After(deadline) {
			t.Fatalf("the exporter's same-group child %d survived the deadline", pid)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// processAlive reports whether pid still runs. A zombie has finished; only its
// exit status is left to be reaped, so it counts as gone.
func processAlive(pid int) bool {
	if err := syscall.Kill(pid, 0); err != nil {
		return !errors.Is(err, syscall.ESRCH)
	}
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if errors.Is(err, os.ErrNotExist) {
		// Reaped between the signal probe and this read.
		return false
	}
	if err != nil {
		return true
	}
	// The stat line is "pid (comm) state ..."; comm may contain spaces.
	if i := strings.LastIndexByte(string(data), ')'); i >= 0 && i+2 < len(data) {
		return data[i+2] != 'Z'
	}
	return true
}

// R6's check order: structural checks (exit 2) need no files, so they win over
// an unusable configuration (exit 1); the CLI and id guards need the loaded
// definitions, so they follow the configuration check.
func TestChatPath_CheckOrderPrecedence(t *testing.T) {
	noConfig := opts{noHome: true}
	if r := runEnv(t, noConfig, "chat", "path", "bad"); r.exit != 2 {
		t.Errorf("malformed reference with no $HOME: exit %d, want 2", r.exit)
	}
	for _, ref := range []string{"no-such-cli:" + kimiID, "claude:" + kimiID} {
		if r := runEnv(t, noConfig, "chat", "path", ref); r.exit != 1 {
			t.Errorf("%s with no $HOME: exit %d, want 1 (the configuration check precedes definitions)", ref, r.exit)
		}
	}

	home := t.TempDir()
	if r := runEnv(t, chatOpts(t, home), "chat", "path", "no-such-cli:"+kimiID); r.exit != 2 {
		t.Errorf("unknown CLI with a usable $HOME: exit %d, want 2", r.exit)
	}
	if r := runEnv(t, chatOpts(t, home), "chat", "path", "claude:"+kimiID); r.exit != 2 {
		t.Errorf("id failing the definition grammar: exit %d, want 2", r.exit)
	}

	// The resume/fork flags follow the same order.
	if r := runEnv(t, noConfig, "who", "--resume", "no-such-cli:"+kimiID, "--json"); r.exit != 1 {
		t.Errorf("who --resume with no $HOME: exit %d, want 1", r.exit)
	}
	if r := runEnv(t, opts{home: home}, "who", "--resume", "claude:"+kimiID, "--json"); r.exit != 2 {
		t.Errorf("who --resume with a bad id: exit %d, want 2", r.exit)
	}
}

// The help text states the check order for chat path and the chat flags.
func TestChatPath_HelpStatesTheCheckOrder(t *testing.T) {
	home := t.TempDir()
	for _, args := range [][]string{
		{"chat", "path", "--help"},
		{"who", "--help"},
		{"start", "--help"},
	} {
		r := runEnv(t, chatOpts(t, home), args...)
		if r.exit != 0 {
			t.Fatalf("%v: exit %d, stderr %q", args, r.exit, r.stderr)
		}
		if !strings.Contains(strings.ToLower(r.stdout), "checks run in this order") {
			t.Errorf("%v: help does not state the check order:\n%s", args, r.stdout)
		}
	}
}

// A --json token consumed as a chat ls flag value must not switch on JSON error
// output.
func TestChatLS_JSONValueFlagDoesNotPrintAnErrorEnvelope(t *testing.T) {
	r := runEnv(t, chatOpts(t, t.TempDir()), "chat", "ls", "--cwd", "--json", "--limit", "0")
	if r.exit != 2 {
		t.Fatalf("exit %d, want 2 (the --json token is --cwd's value)", r.exit)
	}
	if strings.TrimSpace(r.stdout) != "" {
		t.Errorf("stdout carries an error envelope: %q", r.stdout)
	}
}

// An explicit --json still shapes a usage failure as an envelope.
func TestChatLS_JSONRequestedPrintsAnErrorEnvelope(t *testing.T) {
	r := runEnv(t, chatOpts(t, t.TempDir()), "chat", "ls", "--limit", "0", "--json")
	if r.exit != 2 {
		t.Fatalf("exit %d, want 2", r.exit)
	}
	if !strings.Contains(r.stdout, "\"error\"") {
		t.Errorf("stdout lacks the error envelope: %q", r.stdout)
	}
}

// R3/R7: hexokit's pinned, sanitized transcript pins the metadata/content
// boundary. path and ls work from it, and none of its content reaches stdout,
// stderr or the state home.
func TestChatPath_SanitizedTranscriptBoundary(t *testing.T) {
	const fixtureID = "5d80479e-8f25-46cd-a0d4-e51435508af7"
	fixture, err := os.ReadFile(filepath.Join("testdata", "claude_session.jsonl"))
	if err != nil {
		t.Fatalf("reading the pinned transcript: %v", err)
	}
	home := t.TempDir()
	stateHome := t.TempDir()
	chatPath := writeFile(t, filepath.Join(home, ".claude", "projects", "-w", fixtureID+".jsonl"), string(fixture))
	o := chatOpts(t, home, "XDG_STATE_HOME="+stateHome)

	got, r := chatPathJSON(t, o, "claude:"+fixtureID)
	if r.exit != 0 {
		t.Fatalf("chat path: exit %d, stderr %q", r.exit, r.stderr)
	}
	if got.Path != chatPath || got.Kind != "file" {
		t.Errorf("result = %+v, want path %q kind file", got, chatPath)
	}
	rows, _, r := chatLSJSON(t, o, "--cli", "claude")
	if r.exit != 0 {
		t.Fatalf("chat ls: exit %d, stderr %q", r.exit, r.stderr)
	}
	if len(rows) != 1 || rows[0].ID != fixtureID || rows[0].Path != chatPath {
		t.Fatalf("rows = %+v, want the one pinned chat", rows)
	}

	// Content-bearing strings from the fixture. None may appear anywhere gig
	// writes.
	markers := []string{"SANITIZED", "toolu_A", "toolu_B", "toolu_ASK", "isSidechain", "hidden reasoning", "second user prompt"}
	outputs := map[string]string{
		"path human":  runEnv(t, o, "chat", "path", "claude:"+fixtureID).stdout,
		"path json":   runEnv(t, o, "chat", "path", "claude:"+fixtureID, "--json").stdout,
		"ls human":    runEnv(t, o, "chat", "ls", "--cli", "claude").stdout,
		"ls json":     runEnv(t, o, "chat", "ls", "--cli", "claude", "--json").stdout,
		"path stderr": runEnv(t, o, "chat", "path", "claude:"+fixtureID).stderr,
		"ls stderr":   runEnv(t, o, "chat", "ls", "--cli", "claude").stderr,
	}
	for name, out := range outputs {
		for _, marker := range markers {
			if strings.Contains(out, marker) {
				t.Errorf("%s carries fixture content %q: %q", name, marker, out)
			}
		}
	}
	filepath.Walk(stateHome, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		for _, marker := range markers {
			if strings.Contains(string(data), marker) {
				t.Errorf("state home file %s carries fixture content %q", path, marker)
			}
		}
		return nil
	})
}

// R3: a definition's chat.id narrows listing for Kimi too — index records and
// unindexed directory names that fail it never become rows.
func TestChatLS_NarrowedKimiDefinitionFiltersIndexAndTree(t *testing.T) {
	home := t.TempDir()
	writeCLI(t, home, "kimi", `description: narrowed kimi
start: [kimi]
chat:
  id: '^`+kimiID+`$'
  locate: {reader: kimi}
`)
	root := filepath.Join(home, ".kimi-code")
	writeKimiChat(t, root, "wd_a", kimiID, "/w")
	otherInIndex := "session_7e92b02c-514a-4b17-b2fa-e3386d6cdadb"
	sessionDir := filepath.Join(root, "sessions", "wd_b", otherInIndex)
	writeFile(t, filepath.Join(sessionDir, "agents", "main", "wire.jsonl"), "{}\n")
	writeFile(t, filepath.Join(root, "session_index.jsonl"),
		`{"sessionId":"`+otherInIndex+`","sessionDir":"`+sessionDir+`","workDir":"/w"}`+"\n")
	unindexed := "session_00000000-0000-0000-0000-000000000000"
	writeFile(t, filepath.Join(root, "sessions", "wd_c", unindexed, "agents", "main", "wire.jsonl"), "{}\n")

	rows, _, r := chatLSJSON(t, chatOpts(t, home), "--cli", "kimi")
	if r.exit != 0 {
		t.Fatalf("exit %d, stderr %q", r.exit, r.stderr)
	}
	if len(rows) != 1 || rows[0].ID != kimiID {
		t.Errorf("rows = %+v, want only the id the definition admits", rows)
	}
}
