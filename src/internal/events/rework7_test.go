package events

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sahil87/gig/internal/clis"
)

// TestResolveWritePath_RefusesANonDirectoryIntermediate: the kernel refuses
// `file/..`, `file/sub` and `file/.` when file is not a directory (ENOTDIR),
// but a lexical collapse names another, possibly existing file. Resolution must
// refuse every such path so the read and the write never address two files.
func TestResolveWritePath_RefusesANonDirectoryIntermediate(t *testing.T) {
	root := t.TempDir()
	plain := filepath.Join(root, "plain-file")
	if err := os.WriteFile(plain, []byte("not a directory\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	sibling := filepath.Join(root, "settings.json")
	if err := os.WriteFile(sibling, []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Built by concatenation: filepath.Join would clean the components away.
	for _, bad := range []string{
		root + "/plain-file/../settings.json",
		root + "/plain-file/sub/settings.json",
		root + "/plain-file/./settings.json",
	} {
		if got, err := resolveWritePath(bad); err == nil {
			t.Errorf("resolveWritePath(%q) = %q, want a refusal", bad, got)
		}
	}
	// A regular file as the final component is the config itself, not an
	// intermediate.
	if got, err := resolveWritePath(sibling); err != nil || got != sibling {
		t.Errorf("resolveWritePath(sibling) = %q, %v; a final regular file must resolve", got, err)
	}
	// A real directory followed by more components still resolves.
	dir := filepath.Join(root, "conf")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := resolveWritePath(dir + "/settings.json"); err != nil {
		t.Errorf("a directory followed by a file must resolve: %v", err)
	}
}

// TestScanTOMLStrings_AcceptsUpToFiveClosingQuotes: TOML 1.0 lets a multiline
// string's content end with one or two delimiter characters, so the closing run
// is three, four or five quotes. The scanner must accept all of them (and refuse
// six or more, which is not valid TOML).
func TestScanTOMLStrings_AcceptsUpToFiveClosingQuotes(t *testing.T) {
	for _, c := range []struct{ name, line string }{
		{"basic three", `note = """a"""`},
		{"basic four", `note = """a quote: """"`},
		{"basic five", `note = """two quotes: ` + strings.Repeat(`"`, 5)},
		{"literal three", `note = '''a'''`},
		{"literal four", `note = '''a quote: ''''`},
		{"literal five", `note = '''two quotes: ` + strings.Repeat(`'`, 5)},
		{"empty basic", `note = """"""`},
	} {
		state, err := scanTOMLStrings(c.line, tomlNoString)
		if err != nil {
			t.Errorf("%s: %q refused: %v", c.name, c.line, err)
			continue
		}
		if state != tomlNoString {
			t.Errorf("%s: %q left the scanner in state %d, want closed", c.name, c.line, state)
		}
	}
	// Six closing quotes is not a valid TOML multiline string.
	if _, err := scanTOMLStrings(`note = """abc`+strings.Repeat(`"`, 6), tomlNoString); err == nil {
		t.Error("six closing quotes must be refused as malformed")
	}
	// A comment after a four-quote close is outside the string.
	lines := []string{
		`note = """a quote: """"`,
		"# >>> gig events: hexokit >>>",
	}
	outside, err := tomlOutsideMultiline(lines)
	if err != nil {
		t.Fatalf("a comment after a four-quote close must classify: %v", err)
	}
	if !outside[1] {
		t.Error("the comment line must lie outside the string")
	}
}

// TestPresent_FoundIsIndependentOfReading: existence is a fact even when the
// file cannot be read, so a config over the read cap is still found with its
// problem in detail.
func TestPresent_FoundIsIndependentOfReading(t *testing.T) {
	dir := t.TempDir()
	big := filepath.Join(dir, "settings.json")
	if err := os.WriteFile(big, []byte(strings.Repeat(" ", MaxConfigSize+1)), 0o644); err != nil {
		t.Fatal(err)
	}
	def := &clis.Definition{Name: "claude", Events: &clis.Events{Path: big}}
	snap := mustPresent(t, nestedJSON{}, def)
	if !snap.Found {
		t.Error("an unreadable (over-cap) config must still report found")
	}
	if snap.Problems[problemAll] == "" {
		t.Error("the read problem must be reported in detail")
	}
}
