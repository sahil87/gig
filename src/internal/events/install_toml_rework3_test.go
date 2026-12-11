package events

import (
	"path/filepath"
	"strings"
	"testing"
)

// Regression tests for rework cycle 3.

// TestTOMLMultiLineArrayValueIsPartOfTheTable: a multi-line array (or inline
// table) is part of the complete value, so the table's body ends after its
// closing line and install/rm remove every continuation line.
func TestTOMLMultiLineArrayValueIsPartOfTheTable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	def := tomlDef(path)
	_, plainCmd := tomlHexCommands(def)
	body := "[[hooks]]\nevent = \"Stop\"\ncommand = " + tomlBasicString(plainCmd) + "\nids = [\n  [1],\n]\n\n[model]\nx = 1\n"
	writeTOML(t, path, body)

	lines := strings.Split(body, "\n")
	tables, err := scanTOMLTables(lines)
	if err != nil {
		t.Fatal(err)
	}
	if len(tables) != 1 {
		t.Fatalf("tables = %d, want 1", len(tables))
	}
	if got, want := tables[0].bodyEnd, 6; got != want {
		t.Errorf("bodyEnd = %d, want %d (after the closing bracket)", got, want)
	}

	if _, err := (tomlBlock{}).Remove(def, "hexokit", false); err != nil {
		t.Fatal(err)
	}
	after := readBody(t, path)
	for _, gone := range []string{"ids", "[1]", "[[hooks]]"} {
		if strings.Contains(after, gone) {
			t.Errorf("removal left %q behind:\n%s", gone, after)
		}
	}
	if !strings.Contains(after, "[model]\nx = 1") {
		t.Errorf("the following table was damaged:\n%s", after)
	}
}

// TestTOMLInstallKeepsTrailingBlankBeforeAForeignTable: a blank line after the
// last key is never cut, so two identical installs produce identical bytes.
func TestTOMLInstallKeepsTrailingBlankBeforeAForeignTable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	def := tomlDef(path)
	body := "x = 1\n# >>> gig events: hexokit >>>\n\n[model]\ny = 2\n"
	writeTOML(t, path, body)
	if _, err := (tomlBlock{}).Install(def, "hexokit", tomlTestArgv(), false); err != nil {
		t.Fatal(err)
	}
	first := readBody(t, path)
	if !strings.Contains(first, "\n\n[model]") {
		t.Errorf("install removed the blank line before [model]:\n%s", first)
	}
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

// TestTOMLRemoveKeepsBlanksAndCommentAfterAnUnmarkedHook: an unmarked owned hook
// followed by blank lines and a personal comment loses nothing after the last
// key.
func TestTOMLRemoveKeepsBlanksAndCommentAfterAnUnmarkedHook(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	def := tomlDef(path)
	_, plainCmd := tomlHexCommands(def)
	body := tomlTable("Stop", "", plainCmd) + "\n\n# person's note\n[model]\nx = 1\n"
	writeTOML(t, path, body)
	if _, err := (tomlBlock{}).Remove(def, "hexokit", false); err != nil {
		t.Fatal(err)
	}
	if want := "\n\n# person's note\n[model]\nx = 1\n"; readBody(t, path) != want {
		t.Errorf("trailing content =\n%q\nwant\n%q", readBody(t, path), want)
	}
}

// TestTOMLBlankCollapseKeepsTheLongerRun: one blank before and three after an
// empty marker pair keep three.
func TestTOMLBlankCollapseKeepsTheLongerRun(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	def := tomlDef(path)
	body := "a = 1\n\n# >>> gig events: hexokit >>>\n# <<< gig events: hexokit <<<\n\n\n\nb = 2\n"
	writeTOML(t, path, body)
	if _, err := (tomlBlock{}).Remove(def, "hexokit", false); err != nil {
		t.Fatal(err)
	}
	if want := "a = 1\n\n\n\nb = 2\n"; readBody(t, path) != want {
		t.Errorf("join =\n%q\nwant\n%q", readBody(t, path), want)
	}
}

// TestTOMLCRLFTerminatorsArePreserved: each surviving line keeps its own
// terminator and the file's exact suffix; new block lines take the file's style.
func TestTOMLCRLFTerminatorsArePreserved(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	def := tomlDef(path)
	original := "x = 1\r\n\r\n"
	writeTOML(t, path, original)
	if _, err := (tomlBlock{}).Install(def, "hexokit", tomlTestArgv(), false); err != nil {
		t.Fatal(err)
	}
	installed := readBody(t, path)
	if !strings.HasPrefix(installed, "x = 1\r\n\r\n# >>> gig events: hexokit >>>\r\n") {
		t.Errorf("install did not keep the CRLF suffix and style:\n%q", installed)
	}
	if _, err := (tomlBlock{}).Remove(def, "hexokit", false); err != nil {
		t.Fatal(err)
	}
	if after := readBody(t, path); after != original {
		t.Errorf("round trip =\n%q\nwant\n%q", after, original)
	}

	// A CRLF-terminated owned table after an LF-terminated personal key: rm leaves
	// the personal key's own LF and nothing else.
	path = filepath.Join(t.TempDir(), "config.toml")
	def = tomlDef(path)
	_, plainCmd := tomlHexCommands(def)
	mixed := "x = 1\n[[hooks]]\r\nevent = \"Stop\"\r\ncommand = " + tomlBasicString(plainCmd) + "\r\n"
	writeTOML(t, path, mixed)
	if _, err := (tomlBlock{}).Remove(def, "hexokit", false); err != nil {
		t.Fatal(err)
	}
	if after := readBody(t, path); after != "x = 1\n" {
		t.Errorf("mixed-terminator removal =\n%q\nwant\n%q", after, "x = 1\n")
	}
}

// TestTOMLRemoveDropsMarkerShapedTextInsideAValue: a beta-marker-shaped line
// inside a multiline value is data, not a foreign label, and goes with the table.
func TestTOMLRemoveDropsMarkerShapedTextInsideAValue(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	def := tomlDef(path)
	_, plainCmd := tomlHexCommands(def)
	body := "[[hooks]]\nevent = \"Stop\"\ncommand = " + tomlBasicString(plainCmd) +
		"\nnotes = \"\"\"\n# >>> gig events: beta >>>\n\"\"\"\n"
	writeTOML(t, path, body)
	if _, err := (tomlBlock{}).Remove(def, "hexokit", false); err != nil {
		t.Fatal(err)
	}
	if after := readBody(t, path); strings.Contains(after, "gig events: beta") {
		t.Errorf("marker-shaped text inside a value survived as a label:\n%s", after)
	}
}

// TestTOMLMultilineTailErrorNamesTheClosingLine: the diagnostic names the line
// with the trailing garbage, not the assignment's start line.
func TestTOMLMultilineTailErrorNamesTheClosingLine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	def := tomlSingleDef(path)
	_, plainCmd := tomlHexCommands(tomlDef("unused"))
	body := "[[hooks]]\nevent = \"\"\"\nStop\n\"\"\" garbage\ncommand = " + tomlBasicString(plainCmd) + "\n"
	writeTOML(t, path, body)
	snap := mustPresent(t, tomlBlock{}, def)
	if snap.Problems[problemAll] == "" {
		t.Fatal("status must refuse the multiline value")
	}
	if !strings.Contains(snap.Problems[problemAll], "line 4") {
		t.Errorf("the problem must name line 4: %q", snap.Problems[problemAll])
	}
	if _, err := (tomlBlock{}).Install(def, "hexokit", tomlTestArgv(), false); err == nil {
		t.Fatal("install must refuse the multiline value")
	}
}
