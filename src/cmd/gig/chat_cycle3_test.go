package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// R4: the 15 s budget belongs to the exporter. One that finishes just inside
// it succeeds; only a run past 15 s is killed and reported as a timeout.
func TestChatPath_ExporterInsideTheBudgetSucceeds(t *testing.T) {
	if _, err := os.Stat("/bin/sleep"); err != nil {
		t.Skip("/bin/sleep is unavailable")
	}
	home := t.TempDir()
	stateHome := t.TempDir()
	bin := t.TempDir()
	writeFakeOpencode(t, bin, "")
	o := opts{home: home, env: []string{"PATH=" + bin, "XDG_STATE_HOME=" + stateHome}}

	start := time.Now()
	got, r := chatPathJSON(t, o, "opencode:"+opencodeHealthyID)
	if r.exit != 0 {
		t.Fatalf("exit %d, stderr %q; a 14.4 s exporter must succeed", r.exit, r.stderr)
	}
	if got.Kind != "export" || got.Path == "" {
		t.Errorf("result = %+v, want an export path", got)
	}
	if elapsed := time.Since(start); elapsed > 16*time.Second {
		t.Errorf("the export took %s; it must finish inside the 15 s budget", elapsed)
	}
}

// R7: repeated sources for one Kimi chat yield one row, and the duplicate does
// not count toward --limit or the truncation notice.
func TestChatLS_KimiDuplicateIndexRecordsListOnce(t *testing.T) {
	home := t.TempDir()
	root := filepath.Join(home, ".kimi-code")
	sessionDir := filepath.Join(root, "sessions", "wd_a", kimiID)
	writeFile(t, filepath.Join(sessionDir, "agents", "main", "wire.jsonl"), "{}\n")
	record := `{"sessionId":"` + kimiID + `","sessionDir":"` + sessionDir + `","workDir":"/w"}`
	writeFile(t, filepath.Join(root, "session_index.jsonl"), record+"\n"+record+"\n")

	rows, warnings, r := chatLSJSON(t, chatOpts(t, home), "--cli", "kimi")
	if r.exit != 0 {
		t.Fatalf("exit %d, stderr %q", r.exit, r.stderr)
	}
	if len(rows) != 1 || rows[0].ID != kimiID {
		t.Fatalf("rows = %+v, want exactly one", rows)
	}
	if len(warnings) != 0 {
		t.Errorf("warnings = %v, want none for a single chat", warnings)
	}

	rows, warnings, r = chatLSJSON(t, chatOpts(t, home), "--cli", "kimi", "--limit", "1")
	if r.exit != 0 || len(rows) != 1 {
		t.Fatalf("--limit 1: exit %d, rows %+v", r.exit, rows)
	}
	if len(warnings) != 0 {
		t.Errorf("--limit 1 warned %v; the duplicate must not look like another chat", warnings)
	}
}

// R3: an invalid unindexed Kimi session directory name is refused before any
// path under it is built, and never lists.
func TestChatLS_KimiInvalidUnindexedNameIsRefused(t *testing.T) {
	home := t.TempDir()
	root := filepath.Join(home, ".kimi-code", "sessions", "wd")
	writeFile(t, filepath.Join(root, "-rf", "agents", "main", "wire.jsonl"), "{}\n")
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
