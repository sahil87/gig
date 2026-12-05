package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

// A Kimi index record can carry its sessionDir in the same relative
// coordinates the CLI was started from (KIMI_CODE_HOME=store, sessionDir
// store/sessions/…). The root and the clean indexed directory resolve against
// the same base — the process working directory — so `chat path` and `chat
// ls` find the wire file again. The session directory's basename differs
// from the id, so only the index record can find it.
func TestChat_KimiRelativeIndexSessionDir(t *testing.T) {
	base := t.TempDir()
	want := writeFile(t, filepath.Join(base, "store", "sessions", "wd_a", "custom-name", "agents", "main", "wire.jsonl"), "{}\n")
	writeFile(t, filepath.Join(base, "store", "session_index.jsonl"),
		fmt.Sprintf("{\"sessionId\":%q,\"sessionDir\":%q,\"workDir\":\"/w\"}\n",
			kimiID, filepath.Join("store", "sessions", "wd_a", "custom-name")))
	o := opts{home: t.TempDir(), dir: base, env: []string{"PATH=" + t.TempDir(), "KIMI_CODE_HOME=store"}}

	got, r := chatPathJSON(t, o, "kimi:"+kimiID)
	if r.exit != 0 {
		t.Fatalf("chat path: exit %d, stderr %q", r.exit, r.stderr)
	}
	if got.Path != want {
		t.Errorf("chat path = %q, want the indexed %q", got.Path, want)
	}
	rows, _, r := chatLSJSON(t, o, "--cli", "kimi")
	if r.exit != 0 {
		t.Fatalf("chat ls: exit %d, stderr %q", r.exit, r.stderr)
	}
	if len(rows) != 1 || rows[0].ID != kimiID || rows[0].Path != want {
		t.Fatalf("chat ls rows = %+v, want one row at %s", rows, want)
	}
	if rows[0].Cwd == nil || *rows[0].Cwd != "/w" {
		t.Errorf("cwd = %+v, want the index record's /w", rows[0].Cwd)
	}
}

// An index record whose sessionDir resolves outside <root>/sessions — or is
// not a clean path — is refused even when the wire file exists at the target,
// so the index cannot point the reader outside the sessions tree. An absolute
// sessionDir keeps that same behavior.
func TestChat_KimiIndexSessionDirOutsideSessionsIsRefused(t *testing.T) {
	for _, tc := range []struct {
		name string
		dir  func(base string) string
		wire func(base string) string
	}{
		{"relative outside sessions", func(string) string { return filepath.Join("elsewhere", "custom-name") },
			func(base string) string { return filepath.Join(base, "elsewhere", "custom-name") }},
		// A literal /./ segment whose normalized target is an existing wire file
		// inside sessions: only the clean-input check rejects it.
		{"unclean relative", func(string) string { return "store/sessions/./wd_a/custom-name" },
			func(base string) string { return filepath.Join(base, "store", "sessions", "wd_a", "custom-name") }},
		{"absolute outside the root", func(base string) string { return filepath.Join(base, "elsewhere", "custom-name") },
			func(base string) string { return filepath.Join(base, "elsewhere", "custom-name") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			base := t.TempDir()
			writeFile(t, filepath.Join(tc.wire(base), "agents", "main", "wire.jsonl"), "{}\n")
			writeFile(t, filepath.Join(base, "store", "session_index.jsonl"),
				fmt.Sprintf("{\"sessionId\":%q,\"sessionDir\":%q,\"workDir\":\"/w\"}\n", kimiID, tc.dir(base)))
			o := opts{home: t.TempDir(), dir: base, env: []string{"PATH=" + t.TempDir(), "KIMI_CODE_HOME=store"}}

			if r := runEnv(t, o, "chat", "path", "kimi:"+kimiID); r.exit != 1 {
				t.Errorf("chat path: exit %d, want 1 (stderr %q)", r.exit, r.stderr)
			}
			rows, _, r := chatLSJSON(t, o, "--cli", "kimi")
			if r.exit != 0 || len(rows) != 0 {
				t.Errorf("chat ls: exit %d, rows %+v; want zero rows (stderr %q)", r.exit, rows, r.stderr)
			}
		})
	}
}

// Codex scan and locate share one filename convention: the rollout- prefix
// and the .jsonl extension are literal lowercase, and only the UUID is
// case-insensitive. A ROLLOUT-… file is not a chat, whichever command asks.
func TestChat_CodexUppercaseRolloutPrefixIsNotAChat(t *testing.T) {
	home := t.TempDir()
	id := "01a06319-6a63-7791-84df-86736cd58e2f"
	meta := fmt.Sprintf("{\"type\":\"session_meta\",\"payload\":{\"id\":%q,\"session_id\":%q,\"cwd\":\"/w\",\"content\":%q}}\n",
		id, id, chatMarker)
	writeFile(t, filepath.Join(home, ".codex", "sessions", "2026", "12", "05",
		"ROLLOUT-2026-12-05T11-00-00-"+id+".jsonl"), meta)
	o := chatOpts(t, home)

	rows, _, r := chatLSJSON(t, o, "--cli", "codex")
	if r.exit != 0 {
		t.Fatalf("chat ls: exit %d, stderr %q", r.exit, r.stderr)
	}
	if len(rows) != 0 {
		t.Errorf("chat ls rows = %+v; a ROLLOUT- file is not a chat", rows)
	}
	if r := runEnv(t, o, "chat", "path", "codex:"+id); r.exit != 1 {
		t.Errorf("chat path: exit %d, want 1 (stderr %q)", r.exit, r.stderr)
	}
}

// Codex Locate applies the hard floor, the reader guard and the definition's
// chat.id to the UUID as spelled in the rollout filename before it builds or
// stats the candidate path — exactly as Scan does. A definition accepting only
// the exact lowercase UUID must not find a rollout whose filename spells it
// uppercase, even when the reference itself is lowercase.
func TestChat_CodexLocateAppliesDefinitionGuardToFilenameUUID(t *testing.T) {
	home := t.TempDir()
	id := "01a06319-6a63-7791-84df-86736cd58e2f"
	writeCLI(t, home, "codex", fmt.Sprintf(`description: lowercase codex
start: [codex]
chat:
  id: '^%s$'
  locate: {reader: codex}
`, id))
	root := filepath.Join(home, ".codex")
	day := filepath.Join(root, "sessions", "2026", "12", "05")
	meta := fmt.Sprintf("{\"type\":\"session_meta\",\"payload\":{\"id\":%q,\"session_id\":%q,\"cwd\":\"/w\",\"content\":%q}}\n",
		id, id, chatMarker)
	writeFile(t, filepath.Join(day, "rollout-2026-12-05T11-00-00-"+strings.ToUpper(id)+".jsonl"), meta)
	o := chatOpts(t, home)

	if r := runEnv(t, o, "chat", "path", "codex:"+id); r.exit != 1 {
		t.Errorf("chat path: exit %d, want 1 for the uppercase spelling (stderr %q)", r.exit, r.stderr)
	}
	rows, _, r := chatLSJSON(t, o, "--cli", "codex")
	if r.exit != 0 || len(rows) != 0 {
		t.Errorf("chat ls: exit %d, rows %+v; want zero rows (stderr %q)", r.exit, rows, r.stderr)
	}

	// The same UUID in lowercase is accepted by both commands.
	lower := writeFile(t, filepath.Join(day, "rollout-2026-12-05T12-00-00-"+id+".jsonl"), meta)
	got, r := chatPathJSON(t, o, "codex:"+id)
	if r.exit != 0 || got.Path != lower {
		t.Errorf("chat path: exit %d, path %q; want %q (stderr %q)", r.exit, got.Path, lower, r.stderr)
	}
	rows, _, r = chatLSJSON(t, o, "--cli", "codex")
	if r.exit != 0 || len(rows) != 1 || rows[0].Path != lower {
		t.Errorf("chat ls: exit %d, rows %+v; want one row at %s (stderr %q)", r.exit, rows, lower, r.stderr)
	}
}
