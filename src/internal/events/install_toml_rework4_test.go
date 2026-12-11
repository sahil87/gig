package events

import (
	"path/filepath"
	"testing"
)

// TestTOMLLineTerminatorIsConsumedOnce: a CRLF terminator is stripped exactly
// once, so a raw CR left before it (CR CR LF) is a forbidden control character
// in a multiline value and a stray character after a single-line value. Both
// refuse the file untouched, as a TOML parser rejects them.
func TestTOMLLineTerminatorIsConsumedOnce(t *testing.T) {
	_, plainCmd := tomlHexCommands(tomlSingleDef("unused"))
	for _, body := range []string{
		"[[hooks]]\r\nevent = \"\"\"\r\nStop\r\r\n\"\"\"\r\ncommand = " + tomlBasicString(plainCmd) + "\r\n",
		"[[hooks]]\r\nevent = \"Stop\"\r\r\ncommand = " + tomlBasicString(plainCmd) + "\r\n",
	} {
		path := filepath.Join(t.TempDir(), "config.toml")
		def := tomlSingleDef(path)
		writeTOML(t, path, body)
		if snap := mustPresent(t, tomlBlock{}, def); snap.Problems[problemAll] == "" {
			t.Errorf("%q: status must refuse a CR before the CRLF terminator", body)
		}
		if _, err := (tomlBlock{}).Remove(def, "hexokit", false); err == nil {
			t.Errorf("%q: rm must refuse a CR before the CRLF terminator", body)
		}
		if _, err := (tomlBlock{}).Install(def, "hexokit", tomlTestArgv(), false); err == nil {
			t.Errorf("%q: install must refuse a CR before the CRLF terminator", body)
		}
		if after := readBody(t, path); after != body {
			t.Errorf("%q: a refused file must be untouched, got %q", body, after)
		}
	}
}
