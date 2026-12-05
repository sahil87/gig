//go:build linux

package main

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// A204: a definition's chat.id narrows what a reader may open. The id is known
// from a Claude transcript's filename before its path is built, so a file the
// definition excludes must never be opened or read — proven by its access time
// staying put.
func TestChatLS_DefinitionGuardBeforeOpeningCandidate(t *testing.T) {
	home := t.TempDir()
	writeCLI(t, home, "claude", `description: narrowed claude
start: [claude]
chat:
  id: '^`+claudeID+`$'
  locate: {reader: claude}
`)
	root := filepath.Join(home, ".claude")
	writeClaudeChat(t, root, "p", claudeID, "/w")
	excludedID := "6f1c2a9e-0000-4000-8000-000000000002"
	excluded := writeClaudeChat(t, root, "p", excludedID, "/w")

	if !atimeObservable(t, home) {
		t.Skip("this filesystem does not update access times")
	}
	old := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	now := time.Now()
	if err := os.Chtimes(excluded, old, now); err != nil {
		t.Fatal(err)
	}

	rows, _, r := chatLSJSON(t, chatOpts(t, home), "--cli", "claude")
	if r.exit != 0 {
		t.Fatalf("exit %d, stderr %q", r.exit, r.stderr)
	}
	if len(rows) != 1 || rows[0].ID != claudeID {
		t.Fatalf("rows = %+v, want only %s", rows, claudeID)
	}
	if got := accessTime(t, excluded); !got.Equal(old) {
		t.Errorf("the excluded chat was opened: its access time moved from %s to %s", old, got)
	}
}

// A204 for Codex: the rollout filename already carries the full UUID, so the
// definition's chat.id applies to it before the file is stat'ed or opened. A
// rollout the definition excludes must never be touched.
func TestChatLS_CodexDefinitionGuardBeforeOpeningCandidate(t *testing.T) {
	home := t.TempDir()
	writeCLI(t, home, "codex", `description: narrowed codex
start: [codex]
chat:
  id: '^`+codexID+`$'
  locate: {reader: codex}
`)
	excludedID := "11a06319-6a63-7791-84df-86736cd58e2e"
	excluded := writeCodexChat(t, filepath.Join(home, ".codex"), excludedID, "/w")

	if !atimeObservable(t, home) {
		t.Skip("this filesystem does not update access times")
	}
	old := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	now := time.Now()
	if err := os.Chtimes(excluded, old, now); err != nil {
		t.Fatal(err)
	}

	rows, _, r := chatLSJSON(t, chatOpts(t, home), "--cli", "codex")
	if r.exit != 0 {
		t.Fatalf("exit %d, stderr %q", r.exit, r.stderr)
	}
	if len(rows) != 0 {
		t.Fatalf("rows = %+v, want none (the only rollout is excluded)", rows)
	}
	if got := accessTime(t, excluded); !got.Equal(old) {
		t.Errorf("the excluded rollout was opened: its access time moved from %s to %s", old, got)
	}
}

// atimeObservable reports whether this filesystem records reads (relatime and
// stricter mounts may not), so the assertion can be skipped rather than fail on
// a mount policy.
func atimeObservable(t *testing.T, dir string) bool {
	t.Helper()
	probe := writeFile(t, filepath.Join(dir, "atime-probe"), "probe\n")
	old := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	now := time.Now()
	if err := os.Chtimes(probe, old, now); err != nil {
		t.Fatal(err)
	}
	if _, err := os.ReadFile(probe); err != nil {
		t.Fatal(err)
	}
	return accessTime(t, probe).After(old)
}

func accessTime(t *testing.T, path string) time.Time {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		t.Skip("no syscall.Stat_t access time on this platform")
	}
	return time.Unix(st.Atim.Sec, st.Atim.Nsec)
}
