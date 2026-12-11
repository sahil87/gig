package events

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sahil87/gig/internal/clis"
)

// tomlDef builds a toml-block definition whose config is path, with one plain
// moment and one matcher moment so entries carry both shapes.
func tomlDef(path string) *clis.Definition {
	return &clis.Definition{
		Name: "kimi",
		Events: &clis.Events{
			Installer: &clis.EventInstaller{Reader: clis.InstallerTOMLBlock},
			Path:      path,
			Moments: map[string][]clis.EventHook{
				"tool_start": {{Event: "PreToolUse", Matcher: "Bash"}},
				"idle":       {{Event: "Stop"}},
			},
		},
	}
}

func tomlTestArgv() []string { return []string{"true", "{moment}"} }

func writeTOML(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func readTOML(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// tomlTable renders one [[hooks]] table (ending in a newline) for the tests.
func tomlTable(event, matcher, command string, extra ...string) string {
	var b strings.Builder
	b.WriteString("[[hooks]]\n")
	b.WriteString("event = " + tomlBasicString(event) + "\n")
	if matcher != "" {
		b.WriteString("matcher = " + tomlBasicString(matcher) + "\n")
	}
	b.WriteString("command = " + tomlBasicString(command) + "\n")
	for _, line := range extra {
		b.WriteString(line + "\n")
	}
	return b.String()
}

// tomlHexCommands returns the two commands an install for hexokit writes.
func tomlHexCommands(def *clis.Definition) (matcher, plain string) {
	entries := BuildEntries(def, "hexokit", tomlTestArgv())
	for _, e := range entries {
		if e.Matcher != "" {
			matcher = e.Command
		} else {
			plain = e.Command
		}
	}
	return matcher, plain
}

func countOccurrences(s, sub string) int { return strings.Count(s, sub) }

// TestTOMLRemove_StrippedCommentsFindsTablesByContent: after a kimi rewrite
// dropped every comment and moved gig's tables near the top, Remove finds them
// by their decoded command mark and removes every owned span.
func TestTOMLRemove_StrippedCommentsFindsTablesByContent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	def := tomlDef(path)
	matcherCmd, plainCmd := tomlHexCommands(def)
	fabCmd := BuildCommand([]string{"true"}, "fab", "")
	personTable := tomlTable("Stop", "", "echo mine")
	body := "default_model = \"kimi-k2\"\n\n" +
		tomlTable("PreToolUse", "Bash", matcherCmd) + "\n" +
		tomlTable("Stop", "", plainCmd) + "\n" +
		tomlTable("Stop", "", fabCmd) + "\n" +
		personTable + "\n" +
		"[models]\nx = 1\n"
	writeTOML(t, path, body)

	res, err := (tomlBlock{}).Remove(def, "hexokit", false)
	if err != nil {
		t.Fatal(err)
	}
	if res.Removed != 2 {
		t.Errorf("Removed = %d, want 2", res.Removed)
	}
	if res.Action != ActionRemoved {
		t.Errorf("Action = %q, want removed", res.Action)
	}
	after := readTOML(t, path)
	if strings.Contains(after, tomlBasicString(matcherCmd)) || strings.Contains(after, tomlBasicString(plainCmd)) {
		t.Errorf("an owned table survived:\n%s", after)
	}
	for _, want := range []string{tomlBasicString(fabCmd), "echo mine", "[models]\nx = 1"} {
		if !strings.Contains(after, want) {
			t.Errorf("removal lost %q:\n%s", want, after)
		}
	}
}

// TestTOMLInstall_RewrittenFileYieldsOneCopy: install over a rewritten file
// removes every owned table and writes exactly one fresh block.
func TestTOMLInstall_RewrittenFileYieldsOneCopy(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	def := tomlDef(path)
	matcherCmd, plainCmd := tomlHexCommands(def)
	body := tomlTable("PreToolUse", "Bash", matcherCmd) + "\n" +
		tomlTable("Stop", "", plainCmd) + "\n" +
		"[models]\nx = 1\n"
	writeTOML(t, path, body)

	res, err := (tomlBlock{}).Install(def, "hexokit", tomlTestArgv(), false)
	if err != nil {
		t.Fatal(err)
	}
	if res.Action != ActionWritten {
		t.Errorf("Action = %q, want written", res.Action)
	}
	after := readTOML(t, path)
	if got := countOccurrences(after, tomlBasicString(matcherCmd)); got != 1 {
		t.Errorf("matcher command appears %d times, want 1:\n%s", got, after)
	}
	if got := countOccurrences(after, tomlBasicString(plainCmd)); got != 1 {
		t.Errorf("plain command appears %d times, want 1:\n%s", got, after)
	}
	if got := countOccurrences(after, tomlBegin("hexokit")); got != 1 {
		t.Errorf("begin marker appears %d times, want 1", got)
	}
	if !strings.Contains(after, "[models]\nx = 1") {
		t.Errorf("install lost the person's content:\n%s", after)
	}
}

// TestTOMLRemove_MarkedAndUnmarkedDuplicates: one marked block plus one unmarked
// copy both belong to the tool; Remove deletes both tables.
func TestTOMLRemove_MarkedAndUnmarkedDuplicates(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	def := tomlDef(path)
	entries := BuildEntries(def, "hexokit", tomlTestArgv())
	cmd := entries[len(entries)-1].Command // the plain Stop entry
	unmarked := tomlTable("Stop", "", cmd)
	marked := tomlBlockText("hexokit", entries)
	body := "[settings]\nkeep = 1\n" + unmarked + "\n" + marked
	writeTOML(t, path, body)

	res, err := (tomlBlock{}).Remove(def, "hexokit", false)
	if err != nil {
		t.Fatal(err)
	}
	if res.Removed != len(entries)+1 {
		t.Errorf("Removed = %d, want %d", res.Removed, len(entries)+1)
	}
	after := readTOML(t, path)
	if strings.Contains(after, tomlBasicString(cmd)) || strings.Contains(after, tomlBegin("hexokit")) {
		t.Errorf("a duplicate or its marker survived:\n%s", after)
	}
	if !strings.Contains(after, "keep = 1") {
		t.Errorf("the person's content was lost:\n%s", after)
	}
}

// TestTOMLInstall_CollapsesDuplicatesToOne: install over marked and unmarked
// copies leaves one copy of each hook.
func TestTOMLInstall_CollapsesDuplicatesToOne(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	def := tomlDef(path)
	entries := BuildEntries(def, "hexokit", tomlTestArgv())
	cmd := entries[len(entries)-1].Command
	body := tomlTable("Stop", "", cmd) + "\n" + tomlBlockText("hexokit", entries)
	writeTOML(t, path, body)

	if _, err := (tomlBlock{}).Install(def, "hexokit", tomlTestArgv(), false); err != nil {
		t.Fatal(err)
	}
	after := readTOML(t, path)
	if got := countOccurrences(after, tomlBasicString(cmd)); got != 1 {
		t.Errorf("the Stop command appears %d times, want 1:\n%s", got, after)
	}
}

// TestTOMLRemove_LeavesOtherToolsAndPersonAlone: only hexokit's spans and its
// empty block go; another tool's marked and unmarked tables and the person's own
// table stay byte-identical.
func TestTOMLRemove_LeavesOtherToolsAndPersonAlone(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	def := tomlDef(path)
	_, plainCmd := tomlHexCommands(def)
	fabCmd := BuildCommand([]string{"true"}, "fab", "")
	fabMarked := tomlBlockText("fab", BuildEntries(&clis.Definition{Name: "kimi", Events: &clis.Events{
		Moments: map[string][]clis.EventHook{"idle": {{Event: "Stop"}}},
	}}, "fab", tomlTestArgv()))
	person := tomlTable("Stop", "", "echo mine")
	body := tomlTable("Stop", "", plainCmd) + "\n" + tomlTable("Stop", "", fabCmd) + "\n" + fabMarked + "\n" + person
	writeTOML(t, path, body)

	if _, err := (tomlBlock{}).Remove(def, "hexokit", false); err != nil {
		t.Fatal(err)
	}
	after := readTOML(t, path)
	for _, want := range []string{tomlBasicString(fabCmd), fabMarked, person} {
		if !strings.Contains(after, want) {
			t.Errorf("removal touched another owner's content %q:\n%s", want, after)
		}
	}
}

// TestTOMLRemove_ReEscapedCommandStillMatches: a command re-escaped with \u0027
// for its apostrophes (and \\ / \" escapes) decodes to the same command, so the
// table is still the tool's.
func TestTOMLRemove_ReEscapedCommandStillMatches(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	def := tomlDef(path)
	_, plainCmd := tomlHexCommands(def)
	escaped := strings.NewReplacer(`\`, `\\`, `"`, `\"`, `'`, `\u0027`).Replace(plainCmd)
	body := "[[hooks]]\nevent = 'Stop'\ncommand = \"" + escaped + "\"\n"
	writeTOML(t, path, body)

	res, err := (tomlBlock{}).Remove(def, "hexokit", false)
	if err != nil {
		t.Fatal(err)
	}
	if res.Removed != 1 {
		t.Errorf("Removed = %d, want 1 (a re-escaped command must still be owned)", res.Removed)
	}
}

// TestTOMLRemove_ExtraKeyGoesWithItsTable: a key a CLI added (timeout) is part
// of the table's span and is removed with it.
func TestTOMLRemove_ExtraKeyGoesWithItsTable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	def := tomlDef(path)
	_, plainCmd := tomlHexCommands(def)
	body := "[settings]\nkeep = 1\n\n" + tomlTable("Stop", "", plainCmd, "timeout = 30")
	writeTOML(t, path, body)

	res, err := (tomlBlock{}).Remove(def, "hexokit", false)
	if err != nil {
		t.Fatal(err)
	}
	if res.Removed != 1 {
		t.Errorf("Removed = %d, want 1", res.Removed)
	}
	after := readTOML(t, path)
	if strings.Contains(after, "timeout = 30") {
		t.Errorf("the extra key survived:\n%s", after)
	}
	if !strings.Contains(after, "keep = 1") {
		t.Errorf("the person's content was lost:\n%s", after)
	}
}

// TestTOMLInstall_Idempotent: a second install reports unchanged and writes the
// same bytes.
func TestTOMLInstall_Idempotent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	def := tomlDef(path)
	writeTOML(t, path, "default_model = \"kimi-k2\"\n")
	if _, err := (tomlBlock{}).Install(def, "hexokit", tomlTestArgv(), false); err != nil {
		t.Fatal(err)
	}
	first := readTOML(t, path)
	res, err := (tomlBlock{}).Install(def, "hexokit", tomlTestArgv(), false)
	if err != nil {
		t.Fatal(err)
	}
	if res.Action != ActionUnchanged {
		t.Errorf("second install Action = %q, want unchanged", res.Action)
	}
	if second := readTOML(t, path); second != first {
		t.Errorf("second install changed the bytes:\n%q\nwant\n%q", second, first)
	}
}

// TestTOMLInstallRemove_RoundTripsAHookFreeFile: install then rm restores the
// file byte-for-byte.
func TestTOMLInstallRemove_RoundTripsAHookFreeFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	def := tomlDef(path)
	original := "default_model = \"kimi-k2\"\n[permissions]\nmode = \"auto\"\n"
	writeTOML(t, path, original)
	if _, err := (tomlBlock{}).Install(def, "hexokit", tomlTestArgv(), false); err != nil {
		t.Fatal(err)
	}
	if _, err := (tomlBlock{}).Remove(def, "hexokit", false); err != nil {
		t.Fatal(err)
	}
	if after := readTOML(t, path); after != original {
		t.Errorf("round trip =\n%q\nwant\n%q", after, original)
	}
}

// TestTOMLMarkers_NeverRefuseTheFile: malformed, duplicate, orphaned or
// misnamed markers, and marker-shaped lines inside a multiline string, no longer
// refuse install, rm or status.
func TestTOMLMarkers_NeverRefuseTheFile(t *testing.T) {
	for _, c := range []struct{ name, body string }{
		{"orphan begin", "# >>> gig events: hexokit >>>\nkeep = 1\n"},
		{"orphan end", "# <<< gig events: hexokit <<<\nkeep = 1\n"},
		{"duplicate blocks", "# >>> gig events: hexokit >>>\n# <<< gig events: hexokit <<<\n# >>> gig events: hexokit >>>\n# <<< gig events: hexokit <<<\nkeep = 1\n"},
		{"misnamed", "# >>> gig events: SECRET TOKEN >>>\nkeep = 1\n"},
		{"marker inside multiline", "notes = \"\"\"\n# >>> gig events: hexokit >>>\n\"\"\"\nkeep = 1\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.toml")
			def := tomlDef(path)
			writeTOML(t, path, c.body)
			snap := mustPresent(t, tomlBlock{}, def)
			if snap.Problems[problemAll] != "" {
				t.Errorf("Present refused the file: %s", snap.Problems[problemAll])
			}
			if _, err := (tomlBlock{}).Install(def, "hexokit", tomlTestArgv(), false); err != nil {
				t.Errorf("Install refused the file: %v", err)
			}
			if !strings.Contains(readTOML(t, path), "keep = 1") {
				t.Error("install lost the person's content")
			}
		})
	}
}

// TestTOMLPresent_StillRefusesUnparseableStrings: the parse-safety posture is
// kept without comments — an unterminated string refuses the file untouched.
func TestTOMLPresent_StillRefusesUnparseableStrings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	def := tomlDef(path)
	body := "x = \"unterminated\n"
	writeTOML(t, path, body)
	snap := mustPresent(t, tomlBlock{}, def)
	if snap.Problems[problemAll] == "" {
		t.Fatal("an unterminated string must be a problem")
	}
	if _, err := (tomlBlock{}).Install(def, "hexokit", tomlTestArgv(), false); err == nil {
		t.Fatal("install must refuse an unterminated string")
	}
	if after := readTOML(t, path); after != body {
		t.Errorf("a refused file must be untouched, got %q", after)
	}
}

// TestTOMLPresent_ToolsFromBodyMarks: tools are found from the decoded command
// mark, never from a marker line.
func TestTOMLPresent_ToolsFromBodyMarks(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	def := tomlDef(path)
	hexCmd := BuildCommand([]string{"true"}, "hexokit", "")
	fabCmd := BuildCommand([]string{"true"}, "fab", "")
	writeTOML(t, path, tomlTable("Stop", "", hexCmd)+tomlTable("Stop", "", fabCmd)+tomlTable("Stop", "", "echo mine"))
	snap := mustPresent(t, tomlBlock{}, def)
	if got := strings.Join(snap.Tools, ","); got != "fab,hexokit" {
		t.Errorf("Tools = %q, want fab,hexokit", got)
	}
}

// TestTOMLCurrentFrom_ComparesContentNotBytes: a rewritten file (comments
// stripped, tables reordered, command re-escaped) is current; a duplicate or an
// extra key is stale.
func TestTOMLCurrentFrom_ComparesContentNotBytes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	def := tomlDef(path)
	if _, err := (tomlBlock{}).Install(def, "hexokit", tomlTestArgv(), false); err != nil {
		t.Fatal(err)
	}
	installed := readTOML(t, path)

	// Rewrite the way a CLI would: drop comments, reorder the tables, re-escape
	// the command values.
	entries := BuildEntries(def, "hexokit", tomlTestArgv())
	var b strings.Builder
	b.WriteString("default_model = \"kimi-k2\"\n")
	for i := len(entries) - 1; i >= 0; i-- {
		e := entries[i]
		escaped := strings.NewReplacer(`\`, `\\`, `"`, `\"`, `'`, `\u0027`).Replace(e.Command)
		b.WriteString("[[hooks]]\n")
		b.WriteString("event = " + tomlBasicString(e.Event) + "\n")
		if e.Matcher != "" {
			b.WriteString("matcher = " + tomlBasicString(e.Matcher) + "\n")
		}
		b.WriteString("command = \"" + escaped + "\"\n\n")
	}
	rewritten := b.String()
	writeTOML(t, path, rewritten)

	snap := mustPresent(t, tomlBlock{}, def)
	if snap.Problems[problemAll] != "" {
		t.Fatalf("rewritten file refused: %s", snap.Problems[problemAll])
	}
	if !(tomlBlock{}).CurrentFrom(snap, def, "hexokit", tomlTestArgv()) {
		t.Error("a rewritten but content-equal file must be current")
	}

	// A duplicate copy of one hook is stale.
	writeTOML(t, path, installed+tomlTable(entries[0].Event, entries[0].Matcher, entries[0].Command))
	snap = mustPresent(t, tomlBlock{}, def)
	if (tomlBlock{}).CurrentFrom(snap, def, "hexokit", tomlTestArgv()) {
		t.Error("a duplicated owned table must be stale")
	}

	// An extra key is stale.
	writeTOML(t, path, installed+"")
	extra := strings.Replace(installed, "command = ", "timeout = 30\ncommand = ", 1)
	writeTOML(t, path, extra)
	snap = mustPresent(t, tomlBlock{}, def)
	if (tomlBlock{}).CurrentFrom(snap, def, "hexokit", tomlTestArgv()) {
		t.Error("an owned table with an extra key must be stale")
	}
}
