package main

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// TestEvents_UnknownTargetDoesNotAbortTheOthers: an explicit unknown --cli is a
// failed row for that CLI only; the valid targets are still written.
func TestEvents_UnknownTargetDoesNotAbortTheOthers(t *testing.T) {
	f, o := eventsRig(t, "claude")
	r := runEnv(t, o, "events", "install", "--by", "hexokit", "--cli", "claud", "--cli", "claude", "--", "/bin/sh", "-c", "true", "{moment}")
	if r.exit != 1 {
		t.Fatalf("exit = %d, want 1", r.exit)
	}
	if !strings.Contains(r.stderr, "claud") {
		t.Errorf("the unknown target must be reported on stderr: %q", r.stderr)
	}
	entries := nestedEntries(t, claudeSettings(f.home))
	if len(gigCommands(entries, "hexokit")) == 0 {
		t.Error("the valid claude target must still be written")
	}
}

// TestEvents_SharedConfigPath: a definition that inherits another's events path
// shares its config file. Only the first definition owns the file: install
// reports the duplicate as failed, and status inspects only the owner.
func TestEvents_SharedConfigPath(t *testing.T) {
	f, o := eventsRig(t, "claude")
	writeCLI(t, f.home, "myclaude", "extends: claude\nstart: [claude]\n")
	f.agent("myclaude")
	r := runEnv(t, o, installArgs("--cli", "myclaude", "--cli", "claude", "--json")...)
	if r.exit != 1 {
		t.Fatalf("exit = %d, want 1", r.exit)
	}
	m := eventsJSON(t, r)
	var failed, written bool
	for _, raw := range m["clis"].([]any) {
		row := raw.(map[string]any)
		switch row["cli"] {
		case "myclaude":
			if row["action"] == "failed" && strings.Contains(row["error"].(string), "shares the events config") {
				failed = true
			}
		case "claude":
			if row["action"] == "written" {
				written = true
			}
		}
	}
	if !failed || !written {
		t.Errorf("myclaude failed=%v, claude written=%v; rows %v", failed, written, m["clis"])
	}
	// status inspects only the owner of the shared file.
	r = runEnv(t, o, "events", "status", "--json")
	rows := eventsRows(t, r)
	for _, row := range rows {
		if row["cli"] == "myclaude" {
			t.Errorf("status must not inspect a definition that shares another's config: %v", row)
		}
	}
}

// TestEventsClaude_InstallKeepsAPreexistingEmptyEventArray: an event array the
// tool never touches survives install (and rm) untouched.
func TestEventsClaude_InstallKeepsAPreexistingEmptyEventArray(t *testing.T) {
	f, o := eventsRig(t, "claude")
	original := "{\n  \"hooks\": {\n    \"Stop\": [],\n    \"Unused\": []\n  }\n}\n"
	path := writeFile(t, claudeSettings(f.home), original)
	if r := runEnv(t, o, installArgs("--cli", "claude")...); r.exit != 0 {
		t.Fatal(r.stderr)
	}
	after, _ := os.ReadFile(path)
	if !strings.Contains(string(after), "\"Unused\": []") {
		t.Errorf("an untouched empty event array was dropped:\n%s", after)
	}
	if !strings.Contains(string(after), "\"Stop\": [") {
		t.Errorf("the Stop array must survive and hold gig's group:\n%s", after)
	}
	// rm empties Stop (the intake deletes an event with no groups left) but the
	// untouched array stays.
	if r := runEnv(t, o, "events", "rm", "--by", "hexokit", "--cli", "claude"); r.exit != 0 {
		t.Fatal(r.stderr)
	}
	final, _ := os.ReadFile(path)
	if !strings.Contains(string(final), "\"Unused\": []") {
		t.Errorf("rm dropped the person's untouched empty array:\n%s", final)
	}
}

// TestEventsClaude_ReinstallAfterAnotherToolIsUnchanged: when the tool's own
// entries already match, a re-run must not rewrite the file or move its
// handlers behind the other tool's.
func TestEventsClaude_ReinstallAfterAnotherToolIsUnchanged(t *testing.T) {
	f, o := eventsRig(t, "claude")
	if r := runEnv(t, o, installArgs("--cli", "claude")...); r.exit != 0 {
		t.Fatal(r.stderr)
	}
	if r := runEnv(t, o, "events", "install", "--by", "fab", "--cli", "claude", "--", "/bin/sh", "-c", "true", "{moment}"); r.exit != 0 {
		t.Fatal(r.stderr)
	}
	path := claudeSettings(f.home)
	before, _ := os.ReadFile(path)
	r := runEnv(t, o, installArgs("--cli", "claude", "--json")...)
	m := eventsJSON(t, r)
	if got := m["clis"].([]any)[0].(map[string]any)["action"]; got != "unchanged" {
		t.Fatalf("reinstall action = %v, want unchanged", got)
	}
	after, _ := os.ReadFile(path)
	if string(before) != string(after) {
		t.Errorf("an unchanged reinstall rewrote the file or moved its handlers")
	}
}

// TestEventsClaude_RefusesBareJSONLiterals: a settings file holding an invalid
// JSON literal is refused, not rewritten.
func TestEventsClaude_RefusesBareJSONLiterals(t *testing.T) {
	for _, body := range []string{"{\"a\": True}\n", "{\"a\": nul}\n", "{\"a\": \"x\\q\"}\n"} {
		f, o := eventsRig(t, "claude")
		path := writeFile(t, claudeSettings(f.home), body)
		r := runEnv(t, o, installArgs("--cli", "claude")...)
		if r.exit != 1 {
			t.Fatalf("install into %q: exit %d, want 1", body, r.exit)
		}
		after, _ := os.ReadFile(path)
		if string(after) != body {
			t.Errorf("a malformed file must be left untouched, got %q", after)
		}
		if !strings.Contains(r.stderr, path) {
			t.Errorf("the refusal must name the file: %q", r.stderr)
		}
	}
}

// TestEvents_StatusReportsAMalformedConfigAsStale: the problem reaches the row
// and the exit code, instead of reading as missing entries.
func TestEvents_StatusReportsAMalformedConfigAsStale(t *testing.T) {
	f, o := eventsRig(t, "claude")
	if r := runEnv(t, o, installArgs("--cli", "claude")...); r.exit != 0 {
		t.Fatal(r.stderr)
	}
	writeFile(t, claudeSettings(f.home), "{\"a\": True}\n") // corrupt it afterwards
	r := runEnv(t, o, "events", "status", "--json")
	if r.exit != 1 {
		t.Fatalf("exit = %d, want 1", r.exit)
	}
	rows := eventsRows(t, r)
	found := false
	for _, row := range rows {
		if row["cli"] == "claude" && row["present"] == true && strings.Contains(row["detail"].(string), "not valid JSON") {
			found = true
		}
	}
	if !found {
		t.Errorf("no stale row names the problem: %v", rows)
	}
	// doctor shows the same problem as a warning and still exits 0.
	d := runEnv(t, o, "doctor", "--json")
	if d.exit != 0 {
		t.Errorf("doctor exit = %d, want 0", d.exit)
	}
	status, _, ok := eventsDoctorCheck(t, d, "events:claude")
	if !ok || status != "warn" {
		t.Errorf("events:claude = %q (present %v), want warn", status, ok)
	}
}

// TestEvents_RecordsWithoutInstalledTargets: the registration is written even
// when no CLI was a usable target, so status can report what is missing.
func TestEvents_RecordsWithoutInstalledTargets(t *testing.T) {
	f, o := eventsRig(t) // nothing installed
	r := runEnv(t, o, installArgs()...)
	if r.exit != 0 {
		t.Fatalf("exit = %d, stderr %q", r.exit, r.stderr)
	}
	record := filepath.Join(f.home, ".config", "gig", "events.d", "hexokit.yaml")
	if body, err := os.ReadFile(record); err != nil || !strings.Contains(string(body), "argv") {
		t.Errorf("the record must be written with no installed CLIs: %v", err)
	}
	// status reports the recorded tool as missing on no installed CLI, exit 0.
	s := runEnv(t, o, "events", "status")
	if s.exit != 0 {
		t.Errorf("status exit = %d, want 0", s.exit)
	}
}

// TestEvents_RecordFailureFailsTheRun: an events.d that cannot be written is an
// error, not a silent success.
func TestEvents_RecordFailureFailsTheRun(t *testing.T) {
	f, o := eventsRig(t, "claude")
	// A plain file where the events.d directory belongs: the record cannot be
	// written, and neither can the directory be created.
	writeFile(t, filepath.Join(f.home, ".config", "gig", "events.d"), "not a directory")
	r := runEnv(t, o, installArgs("--cli", "claude")...)
	if r.exit != 1 {
		t.Fatalf("exit = %d, want 1", r.exit)
	}
	if !strings.Contains(r.stderr, "record") {
		t.Errorf("the record failure must be reported: %q", r.stderr)
	}
}

// TestEvents_RecordFifoDoesNotHang: a FIFO at a record's name is skipped with a
// warning instead of blocking status.
func TestEvents_RecordFifoDoesNotHang(t *testing.T) {
	f, o := eventsRig(t, "claude")
	dir := filepath.Join(f.home, ".config", "gig", "events.d")
	mkdir(t, dir)
	if err := syscall.Mkfifo(filepath.Join(dir, "hexokit.yaml"), 0o600); err != nil {
		t.Skipf("mkfifo: %v", err)
	}
	r := runEnv(t, o, "events", "status")
	if r.exit != 0 {
		t.Fatalf("status exit = %d, want 0 (fail-open): %s", r.exit, r.stderr)
	}
	if !strings.Contains(r.stderr, "hexokit.yaml") {
		t.Errorf("the skipped record must be named: %q", r.stderr)
	}
}

// TestEvents_StatusEmptyResultIsAnArray: a clean home reports an empty row
// list, not null.
func TestEvents_StatusEmptyResultIsAnArray(t *testing.T) {
	_, o := eventsRig(t)
	r := runEnv(t, o, "events", "status", "--json")
	if r.exit != 0 {
		t.Fatalf("exit %d: %s", r.exit, r.stderr)
	}
	if !strings.Contains(r.stdout, `"result": []`) {
		t.Errorf("result must be an empty array: %s", r.stdout)
	}
}

// TestEventsAgy_HandEditedTimeoutIsStale: status compares the handler facts,
// not just the commands.
func TestEventsAgy_HandEditedTimeoutIsStale(t *testing.T) {
	f, o := eventsRig(t, "agy")
	if r := runEnv(t, o, installArgs("--cli", "agy")...); r.exit != 0 {
		t.Fatal(r.stderr)
	}
	path := agyHooks(f.home)
	body, _ := os.ReadFile(path)
	edited := strings.Replace(string(body), `"timeout": 30`, `"timeout": 31`, 1)
	if edited == string(body) {
		t.Fatalf("the fixture has no timeout to edit:\n%s", body)
	}
	os.WriteFile(path, []byte(edited), 0o644)
	r := runEnv(t, o, "events", "status", "--json")
	if r.exit != 1 {
		t.Fatalf("a changed timeout must be stale, exit = %d", r.exit)
	}
	for _, row := range eventsRows(t, r) {
		if row["cli"] == "agy" && row["tool"] == "hexokit" && row["current"] != false {
			t.Errorf("agy row = %v, want current false", row)
		}
	}
}

// TestEventsClaude_HandEditedHandlerTypeIsStale: a handler whose type was
// hand-edited away from a command handler is stale.
func TestEventsClaude_HandEditedHandlerTypeIsStale(t *testing.T) {
	f, o := eventsRig(t, "claude")
	if r := runEnv(t, o, installArgs("--cli", "claude")...); r.exit != 0 {
		t.Fatal(r.stderr)
	}
	path := claudeSettings(f.home)
	data, _ := os.ReadFile(path)
	edited := strings.Replace(string(data), `"type": "command"`, `"type": "other"`, 1)
	os.WriteFile(path, []byte(edited), 0o644)
	r := runEnv(t, o, "events", "status")
	if r.exit != 1 {
		t.Fatalf("a changed handler type must be stale, exit = %d", r.exit)
	}
}

// TestEventsKimi_ForeignMarkerInsideABlockIsRefused: a block that encloses
// another tool's markers is malformed; gig refuses rather than claiming the
// region.
func TestEventsKimi_ForeignMarkerInsideABlockIsRefused(t *testing.T) {
	f, o := eventsRig(t, "kimi")
	broken := "# >>> gig events: hexokit >>>\n[[hooks]]\n# >>> gig events: fab >>>\n# <<< gig events: fab <<<\n# <<< gig events: hexokit <<<\n"
	path := writeFile(t, kimiConfig(f.home), broken)
	r := runEnv(t, o, installArgs("--cli", "kimi")...)
	if r.exit != 1 {
		t.Fatalf("exit = %d, want 1", r.exit)
	}
	after, _ := os.ReadFile(path)
	if string(after) != broken {
		t.Error("a malformed overlapping block must leave the file untouched")
	}
	if r := runEnv(t, o, "events", "rm", "--by", "hexokit", "--cli", "kimi"); r.exit != 1 {
		t.Errorf("rm must refuse the same malformed block, exit = %d", r.exit)
	}
}

// TestEventsCopilot_RmNeverUnlinksASymlinkedHooksDirectory: the person's
// directory stays reachable through its symlink.
func TestEventsCopilot_RmNeverUnlinksASymlinkedHooksDirectory(t *testing.T) {
	f, o := eventsRig(t, "copilot")
	realDir := t.TempDir()
	writeFile(t, filepath.Join(realDir, "mine.json"), "{\"version\":1,\"hooks\":{}}")
	hooksDir := filepath.Join(f.home, ".copilot", "hooks")
	mkdir(t, filepath.Dir(hooksDir))
	if err := os.Symlink(realDir, hooksDir); err != nil {
		t.Fatal(err)
	}
	if r := runEnv(t, o, installArgs("--cli", "copilot")...); r.exit != 0 {
		t.Fatal(r.stderr)
	}
	if r := runEnv(t, o, "events", "rm", "--by", "hexokit", "--cli", "copilot"); r.exit != 0 {
		t.Fatal(r.stderr)
	}
	info, err := os.Lstat(hooksDir)
	if err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("the symlinked hooks directory was unlinked: %v", err)
	}
	if _, err := os.Stat(filepath.Join(realDir, "mine.json")); err != nil {
		t.Fatalf("the person's file became unreachable: %v", err)
	}
}

// TestEvents_DryRunCreatesNothing: a dry-run must not even create the config's
// parent directory.
func TestEvents_DryRunCreatesNothing(t *testing.T) {
	f, o := eventsRig(t, "copilot")
	r := runEnv(t, o, installArgs("--cli", "copilot", "--dry-run")...)
	if r.exit != 0 {
		t.Fatalf("exit %d: %s", r.exit, r.stderr)
	}
	if _, err := os.Stat(filepath.Join(f.home, ".copilot", "hooks")); !os.IsNotExist(err) {
		t.Errorf("dry-run created the hooks directory: %v", err)
	}
}

// TestEvents_ConcurrentInstallsKeepBothTools: gig's own read–modify–write cycles
// on one config are serialized, so two installs running at once cannot drop
// each other's entries.
func TestEvents_ConcurrentInstallsKeepBothTools(t *testing.T) {
	f, o := eventsRig(t, "claude")
	writeFile(t, claudeSettings(f.home), "{\"hooks\": {}}\n")
	p1 := startEnv(t, o, "events", "install", "--by", "hexokit", "--cli", "claude", "--", "/bin/sh", "-c", "true", "{moment}")
	p2 := startEnv(t, o, "events", "install", "--by", "fab", "--cli", "claude", "--", "/bin/sh", "-c", "true", "{moment}")
	r1, r2 := p1.wait(), p2.wait()
	if r1.exit != 0 || r2.exit != 0 {
		t.Fatalf("installs failed: %d/%d %q %q", r1.exit, r2.exit, r1.stderr, r2.stderr)
	}
	entries := nestedEntries(t, claudeSettings(f.home))
	if len(gigCommands(entries, "hexokit")) == 0 || len(gigCommands(entries, "fab")) == 0 {
		t.Fatal("one concurrent install lost the other's entries")
	}
}

// TestEvents_StatusDiagnosticsAreIsolated: no host CLI leaks into the rig (the
// PATH holds only the fakes), so the report is reproducible.
func TestEvents_StatusDiagnosticsAreIsolated(t *testing.T) {
	f, o := eventsRig(t, "claude")
	r := runEnv(t, o, "events", "ls", "--json")
	if r.exit != 0 {
		t.Fatal(r.stderr)
	}
	for _, row := range eventsRows(t, r) {
		if row["cli"] != "claude" {
			t.Errorf("only the fake claude may be listed as installed, got %v", row["cli"])
		}
	}
	_ = f
}
