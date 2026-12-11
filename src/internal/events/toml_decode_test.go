package events

import (
	"strings"
	"testing"
)

// TestDecodeTOMLValueString_BasicEscapes decodes a single-line basic string,
// including every escape TOML 1.0 defines, so a re-escaped command still
// compares equal to the one install wrote.
func TestDecodeTOMLValueString_BasicEscapes(t *testing.T) {
	for _, c := range []struct {
		name, in, want string
	}{
		{"plain", `"abc"`, "abc"},
		{"backspace", `"a\bb"`, "a\bb"},
		{"tab", `"a\tb"`, "a\tb"},
		{"newline", `"a\nb"`, "a\nb"},
		{"formfeed", `"a\fb"`, "a\fb"},
		{"carriage", `"a\rb"`, "a\rb"},
		{"quote", `"a\"b"`, `a"b`},
		{"backslash", `"a\\b"`, `a\b`},
		{"unicode4", `"é"`, "é"},
		{"unicode8", `"\U0001F600"`, "😀"},
		{"raw single quote", `"a'b"`, "a'b"},
		{"empty", `""`, ""},
	} {
		got, end, err := decodeTOMLValueString(c.in, 0)
		if err != nil {
			t.Errorf("%s: %q refused: %v", c.name, c.in, err)
			continue
		}
		if got != c.want {
			t.Errorf("%s: decoded %q, want %q", c.name, got, c.want)
		}
		if end != len(c.in) {
			t.Errorf("%s: end = %d, want %d", c.name, end, len(c.in))
		}
	}
}

// TestDecodeTOMLValueString_LiteralStringsHaveNoEscapes: a literal string keeps
// every byte verbatim.
func TestDecodeTOMLValueString_LiteralStringsHaveNoEscapes(t *testing.T) {
	got, end, err := decodeTOMLValueString(`'a\nb\\c'`, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got != `a\nb\\c` {
		t.Errorf("literal decoded %q, want the bytes verbatim", got)
	}
	if end != len(`'a\nb\\c'`) {
		t.Errorf("end = %d", end)
	}
}

// TestDecodeTOMLValueString_RefusesInvalidInput: an invalid escape, an
// unterminated string and a multiline string are refusals (ownership cannot be
// decided safely).
func TestDecodeTOMLValueString_RefusesInvalidInput(t *testing.T) {
	for _, in := range []string{
		`"a\qb"`,             // invalid escape
		`"\u12g4"`,           // bad hex in a unicode escape
		`"abc`,               // unterminated
		`'abc`,               // unterminated literal
		`"""abc"""`,          // multiline basic: refused rather than guessed
		`'''abc'''`,          // multiline literal
		`"a` + "\x01" + `b"`, // raw control character
	} {
		if _, _, err := decodeTOMLValueString(in, 0); err == nil {
			t.Errorf("%q was accepted", in)
		}
	}
}

// TestParseTOMLKeyValue decodes the key/value lines a hooks table may hold.
func TestParseTOMLKeyValue(t *testing.T) {
	for _, c := range []struct {
		name     string
		line     string
		key      string
		value    string
		isString bool
		ok       bool
	}{
		{"basic value", `command = "x y"`, "command", "x y", true, true},
		{"literal value", `event = 'Stop'`, "event", "Stop", true, true},
		{"trailing comment", `command = "x" # note`, "command", "x", true, true},
		{"spaces", `  matcher   =   "Bash"  `, "matcher", "Bash", true, true},
		{"quoted key", `"command" = "x"`, "command", "x", true, true},
		{"literal quoted key", `'command' = "x"`, "command", "x", true, true},
		{"other key number", `timeout = 30`, "timeout", "", false, true},
		{"other key array", `tags = ["a", "b"]`, "tags", "", false, true},
		{"blank", ``, "", "", false, false},
		{"comment", `# note`, "", "", false, false},
		{"array continuation", `  "a",`, "", "", false, false},
	} {
		key, value, isString, ok, _, err := parseTOMLAssignmentAt([]string{c.line}, 0)
		if err != nil {
			t.Errorf("%s: %q refused: %v", c.name, c.line, err)
			continue
		}
		if ok != c.ok {
			t.Errorf("%s: ok = %v, want %v", c.name, ok, c.ok)
			continue
		}
		if !ok {
			continue
		}
		if key != c.key || value != c.value || isString != c.isString {
			t.Errorf("%s: (%q, %q, %v), want (%q, %q, %v)", c.name, key, value, isString, c.key, c.value, c.isString)
		}
	}
	// A key line with trailing garbage is not valid TOML: refuse it rather than
	// guess where the value ended.
	if _, _, _, _, _, err := parseTOMLAssignmentAt([]string{`command = "x" y`}, 0); err == nil {
		t.Error(`command = "x" y must be refused`)
	}
}

// TestParseTOMLTableHeader recognizes table boundaries (and only real ones), so
// a multi-line array's continuation line is never mistaken for a header.
func TestParseTOMLTableHeader(t *testing.T) {
	for _, c := range []struct {
		line    string
		name    string
		isArray bool
		ok      bool
	}{
		{`[[hooks]]`, "hooks", true, true},
		{`  [[ hooks ]]  # the hooks tables`, "hooks", true, true},
		{`[models.kimi]`, "models.kimi", false, true},
		{`[ "a b" ]`, "a b", false, true},
		{`[1, 2],`, "", false, false},
		{`[1, 2]`, "", false, false},
		{`event = "x"`, "", false, false},
		{`# [[hooks]]`, "", false, false},
		{`[[hooks]`, "", false, false},
	} {
		name, isArray, ok := parseTOMLTableHeader(c.line)
		if ok != c.ok {
			t.Errorf("%q: ok = %v, want %v", c.line, ok, c.ok)
			continue
		}
		if !ok {
			continue
		}
		if name != c.name || isArray != c.isArray {
			t.Errorf("%q: (%q, %v), want (%q, %v)", c.line, name, isArray, c.name, c.isArray)
		}
	}
}

// TestScanTOMLTables_BuildsSpansAndOwners: a table's span runs from its header
// to the next header (or EOF), keys are decoded, and ownership is the decoded
// command's mark.
func TestScanTOMLTables_BuildsSpansAndOwners(t *testing.T) {
	cmd := BuildCommand([]string{"true"}, "hexokit", "")
	lines := strings.Split(strings.Join([]string{
		`default_model = "kimi-k2"`,
		`[[hooks]]`,
		`event = "Stop"`,
		`command = ` + tomlBasicString(cmd),
		`timeout = 30`,
		``,
		`[models]`,
		`x = 1`,
	}, "\n"), "\n")
	tables, err := scanTOMLTables(lines)
	if err != nil {
		t.Fatal(err)
	}
	if len(tables) != 1 {
		t.Fatalf("tables = %d, want 1", len(tables))
	}
	tb := tables[0]
	if tb.start != 1 || tb.end != 6 {
		t.Errorf("span = [%d,%d), want [1,6)", tb.start, tb.end)
	}
	if tb.owner != "hexokit" {
		t.Errorf("owner = %q, want hexokit", tb.owner)
	}
	if tb.event != "Stop" || tb.command != cmd {
		t.Errorf("event/command = %q/%q", tb.event, tb.command)
	}
	if !tb.extraKeys {
		t.Error("the timeout key must be recorded as an extra key")
	}
}

// TestParseTOMLKeyValue_DottedKeysAndCRLF: a dotted key is a key path (so it can
// never equal event/matcher/command), and a CRLF terminator is not content.
func TestParseTOMLKeyValue_DottedKeysAndCRLF(t *testing.T) {
	key, _, isString, ok, _, err := parseTOMLAssignmentAt([]string{"metadata.timeout = 1"}, 0)
	if err != nil || !ok || isString {
		t.Fatalf("dotted key: (%q, %v, %v, %v)", key, isString, ok, err)
	}
	if key != "metadata.timeout" {
		t.Errorf("dotted key = %q, want metadata.timeout", key)
	}
	// The line model consumes a CRLF terminator once; the parser never sees it.
	if _, val, _, ok, _, err := parseTOMLAssignmentAt([]string{tomlLineText("command = \"x\"\r\n")}, 0); err != nil || !ok || val != "x" {
		t.Errorf("a CRLF terminator must not be trailing garbage: val=%q ok=%v err=%v", val, ok, err)
	}
	// A CR left after that (CR CR LF) is a stray character, as TOML says.
	if _, _, _, _, _, err := parseTOMLAssignmentAt([]string{tomlLineText("command = \"x\"\r\r\n")}, 0); err == nil {
		t.Error("a CR before the CRLF terminator must be refused")
	}
}

// TestDecodeTOMLMultilineString decodes multiline basic and literal values, so a
// rewrite that chooses them is still understood.
func TestDecodeTOMLMultilineString(t *testing.T) {
	for _, c := range []struct {
		name     string
		lines    []string
		start    int
		want     string
		wantLine int
	}{
		{"same line", []string{`x = """Stop"""`}, 4, "Stop", 0},
		{"across lines", []string{`x = """`, "Stop", `"""`}, 4, "Stop\n", 2},
		{"first newline trimmed", []string{`x = """`, "", "a", `"""`}, 4, "\na\n", 3},
		{"escapes", []string{`x = """a\tb"""`}, 4, "a\tb", 0},
		{"line-ending backslash", []string{`x = """a \`, "   b", `"""`}, 4, "a b\n", 2},
		{"literal", []string{`x = '''`, `a\nb`, `'''`}, 4, "a\\nb\n", 2},
		{"quotes inside", []string{`x = """a "" b"""`}, 4, `a "" b`, 0},
	} {
		got, endLine, err := decodeTOMLMultilineString(c.lines, 0, c.start)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if got != c.want || endLine != c.wantLine {
			t.Errorf("%s: (%q, %d), want (%q, %d)", c.name, got, endLine, c.want, c.wantLine)
		}
	}
	if _, _, err := decodeTOMLMultilineString([]string{`x = """abc` + strings.Repeat(`"`, 6)}, 0, 4); err == nil {
		t.Error("a six-quote close must be refused")
	}
	if _, _, err := decodeTOMLMultilineString([]string{`x = """abc`}, 0, 4); err == nil {
		t.Error("an unterminated multiline string must be refused")
	}
}
