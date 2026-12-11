package events

import (
	"path/filepath"
	"strings"
	"testing"
)

// Regression tests for rework cycle 2. The design was simplified: a hooks child
// table is refused rather than associated, an unfinished value at EOF is refused,
// the cut is header-through-last-key, foreign markers are kept, blank collapse is
// per gap, the trailing newline is preserved exactly, marker cleanup runs to a
// fixpoint, and multiline values are validated.

// TestTOMLChildTablesAreRefused: a [hooks.<…>] or [[hooks.<…>]] child anywhere is
// refused by install and rm and reported by status, leaving the file untouched.
func TestTOMLChildTablesAreRefused(t *testing.T) {
	_, plainCmd := tomlHexCommands(tomlDef("unused"))
	for _, c := range []struct{ name, body string }{
		{"adjacent child", tomlTable("Stop", "", plainCmd) + "[hooks.metadata]\nnote = \"x\"\n"},
		{"quoted child", tomlTable("Stop", "", plainCmd) + "[\"hooks\".metadata]\nnote = \"x\"\n"},
		{"array child", tomlTable("Stop", "", plainCmd) + "[[hooks.metadata]]\nnote = \"x\"\n"},
		{"child after another table", tomlTable("Stop", "", plainCmd) + "[model]\nx = 1\n\n[hooks.metadata]\nnote = \"x\"\n"},
		{"personal hooks and child", "[[hooks]]\nevent = \"Stop\"\ncommand = \"echo mine\"\n# >>> gig events: alpha >>>\n[hooks.metadata]\nnote = \"x\"\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.toml")
			def := tomlDef(path)
			writeTOML(t, path, c.body)
			snap := mustPresent(t, tomlBlock{}, def)
			if snap.Problems[problemAll] == "" {
				t.Error("status must report a hooks child table as a problem")
			}
			if _, err := (tomlBlock{}).Install(def, "hexokit", tomlTestArgv(), false); err == nil {
				t.Fatal("install must refuse a hooks child table")
			}
			if after := readBody(t, path); after != c.body {
				t.Errorf("a refused install must leave the file untouched, got %q", after)
			}
			if _, err := (tomlBlock{}).Remove(def, "hexokit", false); err == nil {
				t.Fatal("rm must refuse a hooks child table")
			}
			if after := readBody(t, path); after != c.body {
				t.Errorf("a refused rm must leave the file untouched, got %q", after)
			}
		})
	}
}

// TestTOMLUnfinishedValueIsRefused: a file ending inside an open array, inline
// table or string is refused rather than appended to, so two installs can never
// both "write".
func TestTOMLUnfinishedValueIsRefused(t *testing.T) {
	for _, body := range []string{
		"x = [\n  1,\n",
		"x = { a = 1,\n",
		"x = \"abc\n",
		"x = \"\"\"abc\n",
	} {
		path := filepath.Join(t.TempDir(), "config.toml")
		def := tomlDef(path)
		writeTOML(t, path, body)
		if snap := mustPresent(t, tomlBlock{}, def); snap.Problems[problemAll] == "" {
			t.Errorf("%q: status must report an unfinished value", body)
		}
		if _, err := (tomlBlock{}).Install(def, "hexokit", tomlTestArgv(), false); err == nil {
			t.Errorf("%q: install must refuse an unfinished value", body)
		}
		if after := readBody(t, path); after != body {
			t.Errorf("%q: a refused install must leave the file untouched, got %q", body, after)
		}
	}
}

// TestTOMLRoundTripPreservesTrailingNewlines: install then rm restores a
// hook-free file byte-for-byte whatever its trailing newline state, and a second
// install is unchanged.
func TestTOMLRoundTripPreservesTrailingNewlines(t *testing.T) {
	// A file with no trailing newline is not listed: a block appended after an
	// unterminated last line necessarily terminates that line.
	for _, original := range []string{
		"x = 1\n",
		"x = 1\n\n",
		"x = 1\n\n\n",
		"x = 1\r\n",
		"  \n",
		"\n\n",
	} {
		path := filepath.Join(t.TempDir(), "config.toml")
		def := tomlDef(path)
		writeTOML(t, path, original)
		if _, err := (tomlBlock{}).Install(def, "hexokit", tomlTestArgv(), false); err != nil {
			t.Fatalf("%q: install: %v", original, err)
		}
		first := readBody(t, path)
		if res, err := (tomlBlock{}).Install(def, "hexokit", tomlTestArgv(), false); err != nil {
			t.Fatalf("%q: second install: %v", original, err)
		} else if res.Action != ActionUnchanged {
			t.Errorf("%q: second install Action = %q, want unchanged", original, res.Action)
		}
		if second := readBody(t, path); second != first {
			t.Errorf("%q: second install changed the bytes:\n%q\nwant\n%q", original, second, first)
		}
		if _, err := (tomlBlock{}).Remove(def, "hexokit", false); err != nil {
			t.Fatalf("%q: rm: %v", original, err)
		}
		if after := readBody(t, path); after != original {
			t.Errorf("round trip =\n%q\nwant\n%q", after, original)
		}
	}
}

// TestTOMLRemoveKeepsForeignMarkersInsideTheBody: another tool's gig marker line
// inside an owned table's body survives, even between two of its keys.
func TestTOMLRemoveKeepsForeignMarkersInsideTheBody(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	def := tomlDef(path)
	_, plainCmd := tomlHexCommands(def)
	body := "[[hooks]]\nevent = \"Stop\"\n# >>> gig events: beta >>>\ncommand = " + tomlBasicString(plainCmd) + "\ntimeout = 30\n"
	writeTOML(t, path, body)
	if _, err := (tomlBlock{}).Remove(def, "hexokit", false); err != nil {
		t.Fatal(err)
	}
	after := readBody(t, path)
	if !strings.Contains(after, "# >>> gig events: beta >>>") {
		t.Errorf("a foreign marker inside an owned body was deleted:\n%s", after)
	}
	if strings.Contains(after, plainCmd) || strings.Contains(after, "timeout") {
		t.Errorf("the owned table's content survived:\n%s", after)
	}
}

// TestTOMLRemoveKeepsTrailingComments: a comment or blank line after an owned
// table's last key survives, even before a following table.
func TestTOMLRemoveKeepsTrailingComments(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	def := tomlDef(path)
	_, plainCmd := tomlHexCommands(def)
	body := tomlTable("Stop", "", plainCmd) + "# person's note\n\n[settings]\nx = 1\n"
	writeTOML(t, path, body)
	if _, err := (tomlBlock{}).Remove(def, "hexokit", false); err != nil {
		t.Fatal(err)
	}
	after := readBody(t, path)
	if want := "# person's note\n\n[settings]\nx = 1\n"; after != want {
		t.Errorf("trailing comment/blank before a foreign header =\n%q\nwant\n%q", after, want)
	}
}

// TestTOMLBlankCollapseIsPerGap: one blank before, one inside and one after an
// empty marker pair collapse to one, not two.
func TestTOMLBlankCollapseIsPerGap(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	def := tomlDef(path)
	body := "a = 1\n\n# >>> gig events: hexokit >>>\n\n# <<< gig events: hexokit <<<\n\nb = 2\n"
	writeTOML(t, path, body)
	if _, err := (tomlBlock{}).Remove(def, "hexokit", false); err != nil {
		t.Fatal(err)
	}
	if after := readBody(t, path); after != "a = 1\n\nb = 2\n" {
		t.Errorf("join =\n%q\nwant\n%q", after, "a = 1\n\nb = 2\n")
	}
}

// TestTOMLMarkerCleanupReachesAFixpoint: nested empty marker pairs are all
// removed by one rm.
func TestTOMLMarkerCleanupReachesAFixpoint(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	def := tomlDef(path)
	body := "# >>> gig events: hexokit >>>\n# >>> gig events: hexokit >>>\n# <<< gig events: hexokit <<<\n# <<< gig events: hexokit <<<\nkeep = 1\n"
	writeTOML(t, path, body)
	if _, err := (tomlBlock{}).Remove(def, "hexokit", false); err != nil {
		t.Fatal(err)
	}
	if after := readBody(t, path); strings.Contains(after, "gig events: hexokit") {
		t.Errorf("one rm left marker lines behind:\n%s", after)
	}
	if after := readBody(t, path); !strings.Contains(after, "keep = 1") {
		t.Errorf("the person's content was lost:\n%s", after)
	}
}

// TestTOMLMultilineValueValidation: a multiline event is accepted when the line
// after its close carries only whitespace or a comment, and refused for trailing
// garbage or a raw control character.
func TestTOMLMultilineValueValidation(t *testing.T) {
	_, plainCmd := tomlHexCommands(tomlSingleDef("unused"))
	good := "[[hooks]]\nevent = \"\"\"Stop\"\"\"  # a note\ncommand = " + tomlBasicString(plainCmd) + "\n"
	path := filepath.Join(t.TempDir(), "config.toml")
	def := tomlSingleDef(path)
	writeTOML(t, path, good)
	if snap := mustPresent(t, tomlBlock{}, def); snap.Problems[problemAll] != "" {
		t.Fatalf("a valid multiline event was refused: %s", snap.Problems[problemAll])
	}
	if !(tomlBlock{}).CurrentFrom(mustPresent(t, tomlBlock{}, def), def, "hexokit", tomlTestArgv()) {
		t.Error("a valid multiline event must read current")
	}

	for _, body := range []string{
		"[[hooks]]\nevent = \"\"\"Stop\"\"\" garbage\ncommand = " + tomlBasicString(plainCmd) + "\n",
		"[[hooks]]\nevent = \"\"\"\x01Stop\"\"\"\ncommand = " + tomlBasicString(plainCmd) + "\n",
	} {
		path := filepath.Join(t.TempDir(), "config.toml")
		def := tomlSingleDef(path)
		writeTOML(t, path, body)
		if snap := mustPresent(t, tomlBlock{}, def); snap.Problems[problemAll] == "" {
			t.Errorf("%q: status must refuse the multiline value", body)
		}
		if _, err := (tomlBlock{}).Install(def, "hexokit", tomlTestArgv(), false); err == nil {
			t.Errorf("%q: install must refuse the multiline value", body)
		}
		if after := readBody(t, path); after != body {
			t.Errorf("%q: a refused file must be untouched, got %q", body, after)
		}
	}
}
