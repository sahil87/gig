package events

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/sahil87/gig/internal/clis"
)

// tomlSingleDef is a one-moment definition, so CurrentFrom compares exactly the
// table a test writes.
func tomlSingleDef(path string) *clis.Definition {
	return &clis.Definition{
		Name: "kimi",
		Events: &clis.Events{
			Installer: &clis.EventInstaller{Reader: clis.InstallerTOMLBlock},
			Path:      path,
			Moments:   map[string][]clis.EventHook{"idle": {{Event: "Stop"}}},
		},
	}
}

// Regression tests for rework cycle 1. Each reproduces a must-fix finding: a
// line of TOML that the first cut misread, or an edit that touched content it
// did not own.

// TestTOMLScanner_ArrayElementsAreNotHeaders: a table-shaped line inside a
// multi-line array or inline table is data, never a header, so a hook-free file
// survives an install/remove round trip byte-for-byte.
func TestTOMLScanner_ArrayElementsAreNotHeaders(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	def := tomlDef(path)
	original := "x = [\n  [1],\n  [[\"hooks\"]],\n]\ny = 2\n"
	writeTOML(t, path, original)
	if _, err := (tomlBlock{}).Install(def, "hexokit", tomlTestArgv(), false); err != nil {
		t.Fatal(err)
	}
	if _, err := (tomlBlock{}).Remove(def, "hexokit", false); err != nil {
		t.Fatal(err)
	}
	if after := readBody(t, path); after != original {
		t.Errorf("round trip =\n%q\nwant\n%q", after, original)
	}
}

// TestTOMLScanner_ArrayElementDoesNotHideARealTable: an array element spelled
// like a header must not become a table boundary; the real owned table beside it
// is still found and removed.
func TestTOMLScanner_ArrayElementDoesNotHideARealTable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	def := tomlDef(path)
	_, plainCmd := tomlHexCommands(def)
	body := "x = [\n  [1],\n]\n" + tomlTable("Stop", "", plainCmd)
	writeTOML(t, path, body)
	res, err := (tomlBlock{}).Remove(def, "hexokit", false)
	if err != nil {
		t.Fatal(err)
	}
	if res.Removed != 1 {
		t.Errorf("Removed = %d, want 1", res.Removed)
	}
	if after := readBody(t, path); !strings.Contains(after, "x = [\n  [1],\n]") {
		t.Errorf("the array value was damaged:\n%s", after)
	}
}

// TestTOMLChildTablesTravelWithTheirParent: a following [hooks.<…>] child is part
// of the parent element's span (removed with it) and makes the parent stale.
func TestTOMLChildTablesTravelWithTheirParent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	def := tomlSingleDef(path)
	plainCmd := BuildEntries(def, "hexokit", tomlTestArgv())[0].Command
	fabCmd := BuildCommand([]string{"true"}, "fab", "")
	body := tomlTable("Stop", "", plainCmd) + "[hooks.metadata]\nnote = \"x\"\n\n" + tomlTable("Stop", "", fabCmd)
	writeTOML(t, path, body)

	snap := mustPresent(t, tomlBlock{}, def)
	if snap.Problems[problemAll] != "" {
		t.Fatalf("Present refused the file: %s", snap.Problems[problemAll])
	}
	if (tomlBlock{}).CurrentFrom(snap, def, "hexokit", tomlTestArgv()) {
		t.Error("an owned table with a child table must be stale")
	}

	res, err := (tomlBlock{}).Remove(def, "hexokit", false)
	if err != nil {
		t.Fatal(err)
	}
	if res.Removed != 1 {
		t.Errorf("Removed = %d, want 1", res.Removed)
	}
	after := readBody(t, path)
	if strings.Contains(after, "[hooks.metadata]") || strings.Contains(after, `note = "x"`) {
		t.Errorf("the child table survived its parent:\n%s", after)
	}
	if !strings.Contains(after, tomlBasicString(fabCmd)) {
		t.Errorf("removal touched the following tool's table:\n%s", after)
	}
}

// TestTOMLQuotedChildTableIsAChild: the quoted spelling ["hooks".x] is a child
// too, not a top-level table.
func TestTOMLQuotedChildTableIsAChild(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	def := tomlDef(path)
	_, plainCmd := tomlHexCommands(def)
	body := tomlTable("Stop", "", plainCmd) + "[\"hooks\".metadata]\nnote = \"x\"\n"
	writeTOML(t, path, body)
	res, err := (tomlBlock{}).Remove(def, "hexokit", false)
	if err != nil {
		t.Fatal(err)
	}
	if res.Removed != 1 {
		t.Errorf("Removed = %d, want 1", res.Removed)
	}
	if after := readBody(t, path); strings.Contains(after, "metadata") {
		t.Errorf("the quoted child table survived:\n%s", after)
	}
}

// TestTOMLCRLFIsScannedNotContent: a CRLF line's trailing \r is a terminator,
// not trailing garbage, and the surviving bytes keep their CRLF.
func TestTOMLCRLFIsScannedNotContent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	def := tomlDef(path)
	_, plainCmd := tomlHexCommands(def)
	body := strings.ReplaceAll("x = 1\n"+tomlTable("Stop", "", plainCmd)+"[settings]\ny = 2\n", "\n", "\r\n")
	writeTOML(t, path, body)

	snap := mustPresent(t, tomlBlock{}, def)
	if snap.Problems[problemAll] != "" {
		t.Fatalf("Present refused a CRLF file: %s", snap.Problems[problemAll])
	}
	res, err := (tomlBlock{}).Remove(def, "hexokit", false)
	if err != nil {
		t.Fatal(err)
	}
	if res.Removed != 1 {
		t.Errorf("Removed = %d, want 1", res.Removed)
	}
	if after := readBody(t, path); after != "x = 1\r\n[settings]\r\ny = 2\r\n" {
		t.Errorf("CRLF content was not preserved: %q", after)
	}
}

// TestTOMLMultilineEventAndMatcherDecode: a multiline string used for event or
// matcher is decoded, not refused.
func TestTOMLMultilineEventAndMatcherDecode(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	def := tomlSingleDef(path)
	plainCmd := BuildEntries(def, "hexokit", tomlTestArgv())[0].Command
	body := "[[hooks]]\nevent = \"\"\"Stop\"\"\"\ncommand = " + tomlBasicString(plainCmd) + "\n"
	writeTOML(t, path, body)
	snap := mustPresent(t, tomlBlock{}, def)
	if snap.Problems[problemAll] != "" {
		t.Fatalf("Present refused a multiline event: %s", snap.Problems[problemAll])
	}
	if !(tomlBlock{}).CurrentFrom(snap, def, "hexokit", tomlTestArgv()) {
		t.Error("a multiline event value must decode to Stop and read current")
	}
}

// TestTOMLUnrelatedMultilineValueIsAnExtraKey: a multiline value on another key
// is skipped and recorded as an extra key, so the table is stale but editable.
func TestTOMLUnrelatedMultilineValueIsAnExtraKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	def := tomlSingleDef(path)
	plainCmd := BuildEntries(def, "hexokit", tomlTestArgv())[0].Command
	body := tomlTable("Stop", "", plainCmd) + "note = \"\"\"\nline one\nline two\n\"\"\"\n"
	writeTOML(t, path, body)
	snap := mustPresent(t, tomlBlock{}, def)
	if snap.Problems[problemAll] != "" {
		t.Fatalf("Present refused an unrelated multiline value: %s", snap.Problems[problemAll])
	}
	if (tomlBlock{}).CurrentFrom(snap, def, "hexokit", tomlTestArgv()) {
		t.Error("an unrelated multiline key must be an extra key and read stale")
	}
	res, err := (tomlBlock{}).Remove(def, "hexokit", false)
	if err != nil {
		t.Fatal(err)
	}
	if res.Removed != 1 {
		t.Errorf("Removed = %d, want 1", res.Removed)
	}
}

// TestTOMLMultilineCommandRefuses: a multiline command makes ownership
// unknowable, so the file is refused untouched.
func TestTOMLMultilineCommandRefuses(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	def := tomlDef(path)
	body := "[[hooks]]\nevent = \"Stop\"\ncommand = \"\"\"\n/bin/sh -c 'true' gig-events:hexokit\n\"\"\"\n"
	writeTOML(t, path, body)
	if _, err := (tomlBlock{}).Install(def, "hexokit", tomlTestArgv(), false); err == nil {
		t.Fatal("install must refuse a multiline command")
	}
	if after := readBody(t, path); after != body {
		t.Errorf("a refused file must be untouched, got %q", after)
	}
}

// TestTOMLDottedKeyIsAnExtraKey: a dotted key is not event/matcher/command, so it
// reads stale instead of vanishing.
func TestTOMLDottedKeyIsAnExtraKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	def := tomlSingleDef(path)
	plainCmd := BuildEntries(def, "hexokit", tomlTestArgv())[0].Command
	body := tomlTable("Stop", "", plainCmd) + "metadata.timeout = 1\n"
	writeTOML(t, path, body)
	snap := mustPresent(t, tomlBlock{}, def)
	if snap.Problems[problemAll] != "" {
		t.Fatalf("Present refused the file: %s", snap.Problems[problemAll])
	}
	if (tomlBlock{}).CurrentFrom(snap, def, "hexokit", tomlTestArgv()) {
		t.Error("a dotted key must read stale")
	}
}

// TestTOMLRemoveKeepsForeignMarkersAndComments: a foreign begin marker after the
// last owned table, and a person's comment inside this tool's empty marker pair,
// both survive.
func TestTOMLRemoveKeepsForeignMarkersAndComments(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	def := tomlDef(path)
	_, plainCmd := tomlHexCommands(def)

	body := tomlTable("Stop", "", plainCmd) + "# >>> gig events: fab >>>\n"
	writeTOML(t, path, body)
	if _, err := (tomlBlock{}).Remove(def, "hexokit", false); err != nil {
		t.Fatal(err)
	}
	if after := readBody(t, path); !strings.Contains(after, "# >>> gig events: fab >>>") {
		t.Errorf("a foreign begin marker at the end of an owned span was deleted:\n%s", after)
	}

	body = tomlTable("Stop", "", plainCmd) + "\n# >>> gig events: hexokit >>>\n# person's note\n# <<< gig events: hexokit <<<\n"
	writeTOML(t, path, body)
	if _, err := (tomlBlock{}).Remove(def, "hexokit", false); err != nil {
		t.Fatal(err)
	}
	after := readBody(t, path)
	for _, want := range []string{"# person's note", "# >>> gig events: hexokit >>>", "# <<< gig events: hexokit <<<"} {
		if !strings.Contains(after, want) {
			t.Errorf("removal deleted %q:\n%s", want, after)
		}
	}
}

// TestTOMLRemoveCollapsesBlanksAtTheJoin: a blank line on each side of the
// removed block collapses to one at the join, not two.
func TestTOMLRemoveCollapsesBlanksAtTheJoin(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	def := tomlDef(path)
	_, plainCmd := tomlHexCommands(def)
	body := "a = 1\n\n# >>> gig events: hexokit >>>\n" + tomlTable("Stop", "", plainCmd) +
		"# <<< gig events: hexokit <<<\n\n[settings]\nb = 2\n"
	writeTOML(t, path, body)
	if _, err := (tomlBlock{}).Remove(def, "hexokit", false); err != nil {
		t.Fatal(err)
	}
	if after := readBody(t, path); after != "a = 1\n\n[settings]\nb = 2\n" {
		t.Errorf("join =\n%q\nwant\n%q", after, "a = 1\n\n[settings]\nb = 2\n")
	}
}

// TestTOMLInstallNeverMovesAKeyIntoTheBlock: an orphan begin marker between two
// top-level keys is not reused as the insertion point, so install never moves a
// key into the last hook and a second install is unchanged.
func TestTOMLInstallNeverMovesAKeyIntoTheBlock(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	def := tomlDef(path)
	body := "x = 1\n# >>> gig events: hexokit >>>\ny = 2\n"
	writeTOML(t, path, body)
	if _, err := (tomlBlock{}).Install(def, "hexokit", tomlTestArgv(), false); err != nil {
		t.Fatal(err)
	}
	after := readBody(t, path)
	if strings.Count(after, "y = 2") != 1 {
		t.Fatalf("install lost or duplicated y = 2:\n%s", after)
	}
	if strings.Index(after, "y = 2") > strings.Index(after, tomlBegin("hexokit")) {
		t.Errorf("install moved y = 2 into the block:\n%s", after)
	}
	first := after
	res, err := (tomlBlock{}).Install(def, "hexokit", tomlTestArgv(), false)
	if err != nil {
		t.Fatal(err)
	}
	if res.Action != ActionUnchanged {
		t.Errorf("second install Action = %q, want unchanged", res.Action)
	}
	if second := readBody(t, path); second != first {
		t.Errorf("second install changed the bytes:\n%q\nwant\n%q", second, first)
	}
}
