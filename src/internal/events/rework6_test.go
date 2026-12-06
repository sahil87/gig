package events

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sahil87/gig/internal/clis"
)

// TestNestedInstall_RefusesDotDotPath: an events path that contains `..` is
// refused before the installer reads or writes anything, so a file at the
// lexically collapsed path is never touched.
func TestNestedInstall_RefusesDotDotPath(t *testing.T) {
	root := t.TempDir()
	existing := filepath.Join(root, "settings.json")
	const personal = `{"hooks": {}}` + "\n"
	if err := os.WriteFile(existing, []byte(personal), 0o644); err != nil {
		t.Fatal(err)
	}
	def := eventDef("claude", root+"/missing/../settings.json", clis.InstallerNestedJSON)
	for _, dryRun := range []bool{true, false} {
		_, err := nestedJSON{}.Install(def, "hexokit", []string{"hook", "{moment}"}, dryRun)
		if err == nil {
			t.Errorf("dry-run=%v: a `..` events path must be refused", dryRun)
		}
	}
	if got, _ := os.ReadFile(existing); string(got) != personal {
		t.Errorf("the write reached a file the read never saw:\n%s", got)
	}
}

// TestHookFileOwned_EveryCommandFieldMustCarryTheMark: Copilot hooks may carry
// per-platform command overrides. A personal override beside a marked command
// means the file is not gig's, so install never overwrites it and rm never
// removes it.
func TestHookFileOwned_EveryCommandFieldMustCarryTheMark(t *testing.T) {
	marked := `/bin/sh -c 'true' gig-events:hexokit`
	owned := `{"version": "1", "hooks": {"preToolUse": [{"type": "command", "command": "` + marked + `", "linux": "` + marked + `"}]}}`
	if !hookFileOwned(owned, "hexokit") {
		t.Error("a file whose every command field carries the mark is gig's")
	}
	if hookFileOwned(`{"version": "1", "hooks": {"preToolUse": [{"type": "command", "command": "echo mine"}]}}`, "hexokit") {
		t.Error("an unmarked command must not be owned")
	}
	for _, field := range []string{"bash", "powershell", "linux", "osx", "windows"} {
		body := `{"version": "1", "hooks": {"preToolUse": [{"type": "command", "command": "` + marked + `", "` + field + `": "echo mine"}]}}`
		if hookFileOwned(body, "hexokit") {
			t.Errorf("a personal %s override beside a marked command must not be owned", field)
		}
	}
	if hookFileOwned(`{"version": "1", "hooks": {"preToolUse": [{"type": "command"}]}}`, "hexokit") {
		t.Error("a handler with no command field must not be owned")
	}
}

// TestHookFileShapeProblem_RefusesHooksThatIsNotAnObject: a gig-named file
// whose hooks field is not an object is malformed, not a person's file: status
// must report it as an error row counted as stale.
func TestHookFileShapeProblem_RefusesHooksThatIsNotAnObject(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "gig-hexokit.json")
	if err := os.WriteFile(path, []byte(`{"version": "1", "hooks": []}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	def := &clis.Definition{Name: "copilot", Events: &clis.Events{Path: dir}}
	snap := mustPresent(t, hookFile{}, def)
	if snap.Problems["hexokit"] == "" {
		t.Errorf("a hooks field that is not an object must be a problem: %+v", snap)
	}
	if !strings.Contains(snap.Problems["hexokit"], "hooks") {
		t.Errorf("the problem must name the field: %q", snap.Problems["hexokit"])
	}
}

// TestValidateMarkerSequence_RefusesMarkersInsideMultilineStrings: gig markers
// are comments only. A marker-shaped line inside a TOML multiline string is the
// person's text, so the file's block extent is unknowable and the whole file is
// refused.
func TestValidateMarkerSequence_RefusesMarkersInsideMultilineStrings(t *testing.T) {
	for _, delim := range []string{`"""`, `'''`} {
		lines := []string{
			"notes = " + delim,
			"# >>> gig events: hexokit >>>",
			"# <<< gig events: hexokit <<<",
			delim,
			"keep = 1",
		}
		if err := validateMarkerSequence(lines); err == nil {
			t.Errorf("%s: a marker inside a multiline string must be refused", delim)
		}
	}
	// Markers outside a multiline string still validate.
	ok := []string{
		`notes = """`,
		"some text",
		`"""`,
		"# >>> gig events: hexokit >>>",
		"# <<< gig events: hexokit <<<",
	}
	if err := validateMarkerSequence(ok); err != nil {
		t.Errorf("markers outside a multiline string must validate: %v", err)
	}
}

// TestEventFilePaths_RefuseDotDot: a whole-file installer's events path that
// climbs `..` after a symlinked directory is refused, so its file path is never
// built from a lexically collapsed directory.
func TestEventFilePaths_RefuseDotDot(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "deep", "a", "b")
	if err := os.MkdirAll(target, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "deep", "link")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	dir := link + "/../hooks"
	def := &clis.Definition{Name: "copilot", Events: &clis.Events{Path: dir}}

	if _, err := hookFilePath(def, "hexokit"); err == nil {
		t.Error("hook file path from a `..` directory must be refused")
	}
	if _, err := openCodePath(def, "hexokit"); err == nil {
		t.Error("plugin path from a `..` directory must be refused")
	}
}

// TestNestedShapeProblem_RefusesAGroupWhoseHooksIsNotAnArray: a matcher group
// gig must inspect whose hooks field is not an array leaves ownership
// unknowable, so install, rm and status refuse the file.
func TestNestedShapeProblem_RefusesAGroupWhoseHooksIsNotAnArray(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	body := `{"hooks": {"Stop": [{"matcher": "m", "hooks": "not-an-array"}]}}` + "\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	def := &clis.Definition{Name: "claude", Events: &clis.Events{Path: path}}
	snap := mustPresent(t, nestedJSON{}, def)
	if snap.Problems[problemAll] == "" {
		t.Errorf("a group whose hooks is not an array must be a problem: %+v", snap)
	}
}

// TestNestedShapeProblem_NamesOnlyGigsOwnLocation: a shape error names the file
// and a position in gig's own structure, never a key or value from the person's
// config.
func TestNestedShapeProblem_NamesOnlyGigsOwnLocation(t *testing.T) {
	root, err := parseEmptyObject(`{"hooks": {"SECRET-EVENT": {"not": "an array"}}}`)
	if err != nil {
		t.Fatal(err)
	}
	problem := nestedShapeProblem(root)
	if problem == "" {
		t.Fatal("an event value that is not an array must be a problem")
	}
	if strings.Contains(problem, "SECRET-EVENT") {
		t.Errorf("the shape error quotes a key from the person's config: %q", problem)
	}
	if !strings.Contains(problem, "hooks") {
		t.Errorf("the shape error must name gig's own structure: %q", problem)
	}
}

// mustPresent reads a CLI's config through an installer, failing the test when
// the installer reports an error.
func mustPresent(t *testing.T, inst installer, def *clis.Definition) Snapshot {
	t.Helper()
	snap, err := inst.Present(def)
	if err != nil {
		t.Fatalf("Present: %v", err)
	}
	return snap
}
