package events

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func TestParseJSON_RejectsInvalidJSON(t *testing.T) {
	bad := []string{
		"{\"a\": True}",          // bare capital literal
		"{\"a\": nul}",           // truncated null
		"{\"a\": 01}",            // leading zero
		"{\"a\": 1.}",            // bare fraction
		"{\"a\": \"x\\q\"}",      // invalid escape
		"{\"a\": \"x\\u12g4\"}",  // bad unicode escape
		"{\"a\": \"x\ny\"}",      // raw control character (RFC 8259)
		"{\"a\": \"x\x01y\"}",    // raw control character
		"{\"a\": 'x'}",           // single quotes
		"{\"a\": \"unterminated", // unterminated string
		"[1, 2,",                 // unterminated array
		"{\"a\": 1} trailing",    // trailing data
	}
	for _, body := range bad {
		if _, err := parseEmptyObject(body); err == nil {
			t.Errorf("parseEmptyObject(%q) accepted invalid JSON", body)
		}
	}
	good := []string{`{"a": true}`, `{"a": null}`, `{"a": 0}`, `{"a": -12.5e+10}`, `{"a": "x\"q\\"}`, `{"a": "é"}`, `{"a": "x\ny"}`}
	for _, body := range good {
		if _, err := parseEmptyObject(body); err != nil {
			t.Errorf("parseEmptyObject(%q) rejected valid JSON: %v", body, err)
		}
	}
}

// TestParseJSON_ErrorsNeverQuoteTheFile: a parse error names a byte offset, so
// a personal value can never leak into a diagnostic.
func TestParseJSON_ErrorsNeverQuoteTheFile(t *testing.T) {
	body := "{\"secret\": \"SECRET-XYZ\", \"x\": True}"
	_, err := parseEmptyObject(body)
	if err == nil {
		t.Fatal("accepted invalid JSON")
	}
	if strings.Contains(err.Error(), "SECRET-XYZ") {
		t.Errorf("the parse error quotes the file's content: %v", err)
	}
	if !strings.Contains(err.Error(), "byte") {
		t.Errorf("the parse error must name a byte offset: %v", err)
	}
}

func TestValidateMarkerSequence(t *testing.T) {
	good := [][]string{
		{"x = 1"},
		{"# >>> gig events: alpha >>>", "[[hooks]]", "# <<< gig events: alpha <<<"},
		{"# >>> gig events: alpha >>>", "# <<< gig events: alpha <<<", "# >>> gig events: beta >>>", "# <<< gig events: beta <<<"},
	}
	for _, lines := range good {
		if err := validateMarkerSequence(lines); err != nil {
			t.Errorf("validateMarkerSequence(%q) = %v, want nil", lines, err)
		}
	}
	bad := []struct {
		name  string
		lines []string
	}{
		{"nested", []string{"# >>> gig events: beta >>>", "# >>> gig events: alpha >>>", "# <<< gig events: alpha <<<", "# <<< gig events: beta <<<"}},
		{"orphan end", []string{"# <<< gig events: alpha <<<"}},
		{"mismatched end", []string{"# >>> gig events: alpha >>>", "# <<< gig events: beta <<<"}},
		{"unterminated", []string{"# >>> gig events: alpha >>>"}},
		{"duplicate begin", []string{"# >>> gig events: alpha >>>", "# >>> gig events: alpha >>>", "# <<< gig events: alpha <<<", "# <<< gig events: alpha <<<"}},
	}
	for _, c := range bad {
		if err := validateMarkerSequence(c.lines); err == nil {
			t.Errorf("%s: validateMarkerSequence accepted %q", c.name, c.lines)
		}
	}
}

// TestConfigIdentity_ResolvesThroughSymlinks: a real route and a symlinked
// route to one file have one identity, including while the leaf does not exist
// yet, so the conflict check and the lock key agree.
func TestConfigIdentity_ResolvesThroughSymlinks(t *testing.T) {
	dir := t.TempDir()
	real := filepath.Join(dir, "real")
	if err := os.MkdirAll(real, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	missingReal := filepath.Join(real, "settings.json")
	missingLink := filepath.Join(link, "settings.json")
	a, err := configIdentity(missingReal)
	if err != nil {
		t.Fatal(err)
	}
	b, err := configIdentity(missingLink)
	if err != nil {
		t.Fatal(err)
	}
	if a != b {
		t.Errorf("identities differ for one missing file: %q != %q", a, b)
	}
	if _, err := os.Stat(missingReal); !os.IsNotExist(err) {
		t.Error("computing an identity must not create the file")
	}
	if other, _ := configIdentity(filepath.Join(dir, "elsewhere", "settings.json")); other == a {
		t.Error("distinct files must not share an identity")
	}
}

// TestValidateMarkerSequence_RejectsTwoBlocksForOneTool: two complete,
// sequential blocks for one tool leave the tool's extent ambiguous.
func TestValidateMarkerSequence_RejectsTwoBlocksForOneTool(t *testing.T) {
	lines := []string{
		"# >>> gig events: alpha >>>", "# <<< gig events: alpha <<<",
		"# >>> gig events: alpha >>>", "# <<< gig events: alpha <<<",
	}
	if err := validateMarkerSequence(lines); err == nil {
		t.Fatal("two complete blocks for one tool must be refused")
	}
}

// TestValidateMarkerSequence_NeverQuotesTheName: an invalid marker name is
// reported by line only, so personal text can never reach a diagnostic.
func TestValidateMarkerSequence_NeverQuotesTheName(t *testing.T) {
	err := validateMarkerSequence([]string{"# >>> gig events: SECRET TOKEN >>>"})
	if err == nil {
		t.Fatal("an invalid marker name must be refused")
	}
	if strings.Contains(err.Error(), "SECRET") {
		t.Errorf("the marker's text leaked into the error: %v", err)
	}
	if !strings.Contains(err.Error(), "line 1") {
		t.Errorf("the error must identify the line: %v", err)
	}
}

func TestScalarTyped_KeepsTheJSONType(t *testing.T) {
	number := rawNode("30")
	str := strNode("30")
	if k, v := scalarTyped(number); k != "number" || v != "30" {
		t.Errorf("number = %q %q", k, v)
	}
	if k, v := scalarTyped(str); k != "string" || v != "30" {
		t.Errorf("string = %q %q", k, v)
	}
	if sameEntries([]Entry{{Timeout: "30", TimeoutKind: "number"}}, []Entry{{Timeout: "30", TimeoutKind: "string"}}) {
		t.Error("the number 30 and the string \"30\" must not compare equal")
	}
}

func TestParseJSON_RoundTripsScalarsExactly(t *testing.T) {
	body := "{\n  \"big\": 12345678901234567890,\n  \"amp\": \"a && b\",\n  \"neg\": -1.5e-10\n}\n"
	root, err := parseEmptyObject(body)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := encodeJSON(root, "  ", true)
	if err != nil {
		t.Fatal(err)
	}
	if got := string(encoded); got != body {
		t.Errorf("round trip =\n%s\nwant\n%s", got, body)
	}
}

func TestWriteConfigFile_RefusesToExceedTheReadCap(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	big := strings.Repeat("x", MaxConfigSize+1)
	if err := writeConfigFile(path, []byte(big), 0o600); err == nil {
		t.Fatal("writing past the read cap must be refused")
	}
	if _, err := os.Stat(path); err == nil {
		t.Error("a refused write must leave no file behind")
	}
}

func TestReadConfig_RefusesAFifoWithoutBlocking(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "hooks.json")
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		t.Skipf("mkfifo: %v", err)
	}
	_, _, err := readConfig(path)
	if err == nil {
		t.Fatal("a FIFO must be refused")
	}
}

func TestResolveWritePath_RefusesABoundChain(t *testing.T) {
	dir := t.TempDir()
	// A symlink cycle can never resolve to a file: the bound must refuse it
	// rather than silently write through the loop.
	a, b := filepath.Join(dir, "a"), filepath.Join(dir, "b")
	os.Symlink(b, a)
	os.Symlink(a, b)
	target := filepath.Join(dir, "settings.json")
	os.Symlink(a, target)
	if _, err := resolveWritePath(target); err == nil {
		t.Fatal("a chain past the hop bound must be refused, not written through")
	}
	// A plain dangling symlink still resolves to its (future) target.
	dangling := filepath.Join(dir, "dangling.json")
	os.Symlink(filepath.Join(dir, "not-there-yet"), dangling)
	got, err := resolveWritePath(dangling)
	if err != nil || got != filepath.Join(dir, "not-there-yet") {
		t.Errorf("dangling symlink resolved to %q, err %v", got, err)
	}
}

func TestPruneParent_NeverUnlinksASymlinkedDirectory(t *testing.T) {
	realDir := t.TempDir()
	personal := filepath.Join(realDir, "mine.json")
	os.WriteFile(personal, []byte("keep"), 0o644)
	linkDir := filepath.Join(t.TempDir(), "hooks")
	os.Symlink(realDir, linkDir)
	// gig's file sits inside the symlinked directory; pruning "its" parent must
	// leave the person's directory reachable through the symlink.
	pruneParent(filepath.Join(linkDir, "gig-hexokit.json"))
	if _, err := os.Lstat(linkDir); err != nil {
		t.Fatalf("the symlinked directory was unlinked: %v", err)
	}
	if _, err := os.Stat(personal); err != nil {
		t.Fatalf("the person's file became unreachable: %v", err)
	}
}

func TestRemoveRegularFile_RemovesTheTargetNotTheSymlink(t *testing.T) {
	dir := t.TempDir()
	// A gig-owned regular file the person symlinked at gig's own file name.
	target := filepath.Join(dir, "real-gig-file")
	if err := os.WriteFile(target, []byte("gig's"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "gig-hexokit.json")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if err := removeRegularFile(link); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(link); err != nil {
		t.Fatalf("the symlink itself was unlinked: %v", err)
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Error("the owned target file was not removed")
	}
}

func TestSameEntries_ComparesTypeAndTimeout(t *testing.T) {
	base := Entry{Event: "Stop", Command: "c", Type: "command"}
	if !sameEntries([]Entry{base}, []Entry{base}) {
		t.Fatal("identical entries must compare equal")
	}
	for _, diff := range []Entry{
		{Event: "Stop", Command: "c", Type: "other"},   // changed handler type
		{Event: "Stop", Command: "c", Timeout: "30"},   // changed timeout
		{Event: "Stop", Command: "x", Type: "command"}, // changed command
	} {
		if sameEntries([]Entry{base}, []Entry{diff}) {
			t.Errorf("entries %+v and %+v compared equal", base, diff)
		}
	}
}
