package events

import (
	"fmt"
	"sort"
	"strings"

	"github.com/sahil87/gig/internal/clis"
)

// tomlBlock installs [[hooks]] tables inside a person-owned TOML file. Ownership
// is decided from each table's own decoded `command` mark — never from a
// comment — so a CLI that rewrites its config and drops every comment still
// leaves gig's hooks findable. Comment markers are still written as labels for
// humans, but they never decide anything.
type tomlBlock struct{}

func tomlBegin(tool string) string { return "# >>> gig events: " + tool + " >>>" }
func tomlEnd(tool string) string   { return "# <<< gig events: " + tool + " <<<" }

// tomlBasicString renders s as a TOML basic string. Every control character is
// escaped (TOML forbids a raw one), so a substituted or definition-supplied
// value can never produce a config a TOML parser rejects.
func tomlBasicString(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '\\':
			b.WriteString(`\\`)
		case '"':
			b.WriteString(`\"`)
		case '\b':
			b.WriteString(`\b`)
		case '\t':
			b.WriteString(`\t`)
		case '\n':
			b.WriteString(`\n`)
		case '\f':
			b.WriteString(`\f`)
		case '\r':
			b.WriteString(`\r`)
		default:
			if r < 0x20 || r == 0x7f {
				fmt.Fprintf(&b, `\u%04X`, r)
			} else {
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
	return b.String()
}

// tomlBlockText renders the marker block for the desired entries.
func tomlBlockText(tool string, entries []Entry) string {
	var b strings.Builder
	b.WriteString(tomlBegin(tool) + "\n")
	for _, e := range entries {
		b.WriteString("[[hooks]]\n")
		fmt.Fprintf(&b, "event = %s\n", tomlBasicString(e.Event))
		if e.Matcher != "" {
			fmt.Fprintf(&b, "matcher = %s\n", tomlBasicString(e.Matcher))
		}
		fmt.Fprintf(&b, "command = %s\n", tomlBasicString(e.Command))
		b.WriteString("\n")
	}
	b.WriteString(tomlEnd(tool) + "\n")
	return b.String()
}

// tomlTable is one [[hooks]] table: its line span [start, end) and the keys that
// decide ownership and currency. A key that is not a string is recorded as
// present (matcherPresent) or as an extra key, so a hand-edited value reads as
// stale rather than silently matching.
type tomlHooksTable struct {
	start, end     int
	event          string
	matcher        string
	matcherPresent bool
	command        string
	extraKeys      bool
	owner          string
}

// tomlHooksHeader names the array-of-tables a hooks table starts with.
const tomlHooksHeader = "hooks"

// scanTOMLTables finds every [[hooks]] table in the file and its span. A span
// runs from the header to the next table header of any kind (or EOF); a table
// that sits outside any marker block, or before another tool's, is found the
// same way. Lines inside a multiline string are never read as headers or keys.
func scanTOMLTables(lines []string, outside []bool) ([]tomlHooksTable, error) {
	type header struct {
		line    int
		name    string
		isArray bool
	}
	var headers []header
	for i, line := range lines {
		if !outside[i] {
			continue
		}
		if name, isArray, ok := parseTOMLTableHeader(line); ok {
			headers = append(headers, header{i, name, isArray})
		}
	}
	var tables []tomlHooksTable
	for hi, h := range headers {
		if !h.isArray || h.name != tomlHooksHeader {
			continue
		}
		end := len(lines)
		if hi+1 < len(headers) {
			end = headers[hi+1].line
		}
		tb, err := parseTOMLHooksTable(lines, outside, h.line, end)
		if err != nil {
			return nil, err
		}
		tables = append(tables, tb)
	}
	return tables, nil
}

// parseTOMLHooksTable reads the keys of one hooks table. A key line that cannot
// be decoded safely refuses the file, because ownership would be unknowable.
func parseTOMLHooksTable(lines []string, outside []bool, start, end int) (tomlHooksTable, error) {
	tb := tomlHooksTable{start: start, end: end}
	for i := start + 1; i < end; i++ {
		if !outside[i] {
			continue // inside a multiline string value
		}
		key, val, isString, ok, err := parseTOMLKeyValue(lines[i])
		if err != nil {
			return tb, fmt.Errorf("line %d: %w", i+1, err)
		}
		if !ok {
			continue
		}
		switch key {
		case "event":
			if isString {
				tb.event = val
			}
		case "matcher":
			tb.matcherPresent = true
			if isString {
				tb.matcher = val
			}
		case "command":
			if isString {
				tb.command = val
			}
		default:
			tb.extraKeys = true
		}
	}
	tb.owner = MarkedTool(tb.command)
	return tb, nil
}

// TOML string states while scanning for line classification.
const (
	tomlNoString = iota
	tomlMultilineBasic
	tomlMultilineLiteral
)

// tomlOutsideMultiline reports, per line, whether it lies outside any TOML
// multiline string, so a line inside one is never read as a header, a key or a
// marker. A string the scan cannot close — an unterminated single-line string, a
// multiline string with no end, or a six-quote close — refuses the file rather
// than guessing.
func tomlOutsideMultiline(lines []string) ([]bool, error) {
	outside := make([]bool, len(lines))
	state := tomlNoString
	for i, line := range lines {
		outside[i] = state == tomlNoString
		next, err := scanTOMLStrings(line, state)
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", i+1, err)
		}
		state = next
	}
	switch state {
	case tomlMultilineBasic, tomlMultilineLiteral:
		return nil, fmt.Errorf("line %d: a TOML multiline string has no end marker — refusing the file", len(lines))
	}
	return outside, nil
}

// scanTOMLStrings advances the TOML string state across one line. Comments end a
// line; single-line strings must close on their line; multiline strings carry
// over.
func scanTOMLStrings(line string, state int) (int, error) {
	for i := 0; i < len(line); {
		switch state {
		case tomlNoString:
			switch line[i] {
			case '#':
				return tomlNoString, nil // the rest of the line is a comment
			case '"':
				if strings.HasPrefix(line[i:], `"""`) {
					state = tomlMultilineBasic
					i += 3
					continue
				}
				close := findTOMLQuote(line, i+1, `"`, true)
				if close < 0 {
					return tomlNoString, fmt.Errorf("a TOML string has no end on its line — refusing the file")
				}
				i = close + 1
			case '\'':
				if strings.HasPrefix(line[i:], "'''") {
					state = tomlMultilineLiteral
					i += 3
					continue
				}
				close := findTOMLQuote(line, i+1, `'`, false)
				if close < 0 {
					return tomlNoString, fmt.Errorf("a TOML string has no end on its line — refusing the file")
				}
				i = close + 1
			default:
				i++
			}
		case tomlMultilineBasic:
			end, closed, err := findTOMLMultilineClose(line, i, '"', true)
			if err != nil {
				return tomlNoString, err
			}
			if !closed {
				return tomlMultilineBasic, nil
			}
			state, i = tomlNoString, end
		case tomlMultilineLiteral:
			end, closed, err := findTOMLMultilineClose(line, i, '\'', false)
			if err != nil {
				return tomlNoString, err
			}
			if !closed {
				return tomlMultilineLiteral, nil
			}
			state, i = tomlNoString, end
		}
	}
	return state, nil
}

// findTOMLQuote returns the index of the first unescaped delimiter at or after
// start, or -1. A backslash escapes the next byte in a basic string.
func findTOMLQuote(line string, start int, delim string, escapes bool) int {
	for i := start; i+len(delim) <= len(line); i++ {
		if escapes && line[i] == '\\' {
			i++
			continue
		}
		if strings.HasPrefix(line[i:], delim) {
			return i
		}
	}
	return -1
}

// findTOMLMultilineClose scans one line for the close of a multiline string,
// from start. Per the TOML 1.0 spec the string's content may end with one or two
// delimiter characters, so the closing run is three, four or five quotes: the
// last three are the delimiter and the first one or two are content. A run of
// six or more cannot close a valid string, so the file is refused rather than
// guessed at. end is the index just past the closing run; closed reports whether
// the string closed on this line. A backslash escapes the next byte in a basic
// string.
func findTOMLMultilineClose(line string, start int, quote byte, escapes bool) (end int, closed bool, err error) {
	for i := start; i < len(line); {
		if escapes && line[i] == '\\' {
			i += 2
			continue
		}
		if line[i] != quote {
			i++
			continue
		}
		j := i
		for j < len(line) && line[j] == quote {
			j++
		}
		switch run := j - i; {
		case run >= 6:
			return 0, false, fmt.Errorf("a TOML multiline string closes with %d quotes; at most five may close it — refusing the file", run)
		case run >= 3:
			return j, true, nil
		default:
			i = j // one or two quotes are string content
		}
	}
	return 0, false, nil
}

// tomlRemoval is one tool's owned tables and marker labels taken out of a file:
// the surviving lines, how many owned tables went, and where the fresh block
// belongs (an index into lines, or -1 to append at EOF).
type tomlRemoval struct {
	lines    []string
	removed  int
	insertAt int
}

// removeOwnedTOML deletes every hooks table owned by tool and this tool's marker
// lines that no longer enclose content (and its orphan marker lines). The rest of
// the file is kept in order; the final newline is never lost.
func removeOwnedTOML(content, tool string) (tomlRemoval, error) {
	lines := strings.Split(content, "\n")
	outside, err := tomlOutsideMultiline(lines)
	if err != nil {
		return tomlRemoval{}, err
	}
	tables, err := scanTOMLTables(lines, outside)
	if err != nil {
		return tomlRemoval{}, err
	}
	owned := make([]bool, len(lines))
	removed := 0
	for _, tb := range tables {
		if tb.owner != tool {
			continue
		}
		removed++
		for i := tb.start; i < tb.end; i++ {
			owned[i] = true
		}
	}
	// The final empty element is the trailing newline, not table content: a span
	// that reaches EOF must not take it away.
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		owned[len(lines)-1] = false
	}
	surviving := make([]int, 0, len(lines))
	for i := range lines {
		if !owned[i] {
			surviving = append(surviving, i)
		}
	}
	keep, insertAt := cleanupTOMLMarkers(lines, outside, surviving, tool)
	out := make([]string, len(keep))
	for i, idx := range keep {
		out[i] = lines[idx]
	}
	return tomlRemoval{lines: out, removed: removed, insertAt: insertAt}, nil
}

// cleanupTOMLMarkers walks the surviving lines and drops this tool's marker lines
// that label an empty block or have no partner, returning the lines to keep and
// the insertion index for a fresh block (the first dropped begin marker's
// position, or -1). Another tool's markers are never touched.
func cleanupTOMLMarkers(lines []string, outside []bool, surviving []int, tool string) (keep []int, insertAt int) {
	insertAt = -1
	isMarker := func(idx int, marker string) bool {
		return outside[idx] && strings.TrimSpace(lines[idx]) == marker
	}
	for p := 0; p < len(surviving); {
		idx := surviving[p]
		switch {
		case isMarker(idx, tomlBegin(tool)):
			q := -1
			for r := p + 1; r < len(surviving); r++ {
				if isMarker(surviving[r], tomlEnd(tool)) {
					q = r
					break
				}
			}
			if q < 0 { // an orphan begin
				if insertAt < 0 {
					insertAt = len(keep)
				}
				p++
				continue
			}
			empty := true
			for r := p + 1; r < q; r++ {
				if !blankOrComment(lines[surviving[r]]) {
					empty = false
					break
				}
			}
			if empty {
				if insertAt < 0 {
					insertAt = len(keep)
				}
				p = q + 1 // drop the empty block's markers
				continue
			}
			keep = append(keep, surviving[p:q+1]...)
			p = q + 1
		case isMarker(idx, tomlEnd(tool)): // an orphan end
			p++
		default:
			keep = append(keep, idx)
			p++
		}
	}
	return keep, insertAt
}

// blankOrComment reports a line that carries no TOML content.
func blankOrComment(line string) bool {
	t := strings.TrimSpace(line)
	return t == "" || strings.HasPrefix(t, "#")
}

// insertTOMLBlock writes block into lines at at (or before the final newline
// when at is -1).
func insertTOMLBlock(lines []string, at int, block string) string {
	blockLines := strings.Split(strings.TrimSuffix(block, "\n"), "\n")
	if at >= 0 {
		out := append(make([]string, 0, len(lines)+len(blockLines)), lines[:at]...)
		out = append(out, blockLines...)
		out = append(out, lines[at:]...)
		return strings.Join(out, "\n")
	}
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		out := append(make([]string, 0, len(lines)+len(blockLines)), lines[:len(lines)-1]...)
		out = append(out, blockLines...)
		out = append(out, "")
		return strings.Join(out, "\n")
	}
	return strings.Join(append(lines, blockLines...), "\n")
}

func (tomlBlock) Install(def *clis.Definition, tool string, argv []string, dryRun bool) (InstallResult, error) {
	path, err := EventPath(def)
	if err != nil {
		return InstallResult{Path: path}, err
	}
	desired := BuildEntries(def, tool, argv)
	block := tomlBlockText(tool, desired)
	changed, err := withConfig(path, dryRun, 0o600, func(cur []byte, exists bool) ([]byte, error) {
		removal, err := removeOwnedTOML(string(cur), tool)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		return []byte(insertTOMLBlock(removal.lines, removal.insertAt, block)), nil
	})
	if err != nil {
		return InstallResult{Path: path}, err
	}
	return InstallResult{Path: path, Action: installAction(changed, dryRun), Entries: desired}, nil
}

func (tomlBlock) Remove(def *clis.Definition, tool string, dryRun bool) (RemoveResult, error) {
	path, err := EventPath(def)
	if err != nil {
		return RemoveResult{Path: path}, err
	}
	removed := 0
	changed, err := withConfig(path, dryRun, 0o600, func(cur []byte, exists bool) ([]byte, error) {
		if !exists {
			return cur, nil
		}
		removal, err := removeOwnedTOML(string(cur), tool)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		removed = removal.removed
		return []byte(strings.Join(removal.lines, "\n")), nil
	})
	if err != nil {
		return RemoveResult{Path: path}, err
	}
	return RemoveResult{Path: path, Action: removeAction(changed, dryRun), Removed: removed}, nil
}

func (tomlBlock) Present(def *clis.Definition) (Snapshot, error) {
	path, err := EventPath(def)
	if err != nil {
		return problemSnapshot(def, err), nil
	}
	// Resolve before reading: R9a refuses a `..` path or link target before the
	// config is opened, so a refused settings file is never read.
	target, found, err := resolveConfig(path)
	if err != nil {
		return problemSnapshot(def, err), nil
	}
	content, exists, err := readConfig(target)
	snap := Snapshot{Path: path, Found: found, Entries: map[string][]Entry{}, Problems: map[string]string{}}
	if err != nil {
		// Found reports existence independent of reading.
		snap.Problems[problemAll] = err.Error()
		return snap, nil
	}
	tools := map[string]bool{}
	if exists {
		snap.Body = content
		lines := strings.Split(content, "\n")
		outside, err := tomlOutsideMultiline(lines)
		if err != nil {
			snap.Problems[problemAll] = err.Error()
			return snap, nil
		}
		tables, err := scanTOMLTables(lines, outside)
		if err != nil {
			snap.Problems[problemAll] = err.Error()
			return snap, nil
		}
		for _, tb := range tables {
			if tb.owner == "" {
				continue
			}
			tools[tb.owner] = true
			snap.Entries[tb.owner] = append(snap.Entries[tb.owner], tomlEntry(tb))
		}
	}
	snap.Tools = sortedKeys(tools)
	return snap, nil
}

func (tomlBlock) CurrentFrom(snap Snapshot, def *clis.Definition, tool string, argv []string) bool {
	if !snap.Found {
		return false
	}
	return sameTOMLHooks(snap.Entries[tool], BuildEntries(def, tool, argv))
}

// tomlEntry is one owned table as status compares it.
func tomlEntry(tb tomlHooksTable) Entry {
	return Entry{
		Event:          tb.event,
		Matcher:        tb.matcher,
		MatcherPresent: tb.matcherPresent,
		Command:        tb.command,
		ExtraKeys:      tb.extraKeys,
	}
}

// sameTOMLHooks compares the owned tables with what install would write as a
// multiset over (event, matcher presence and value, command). A table carrying a
// key gig does not write is never current.
func sameTOMLHooks(got, want []Entry) bool {
	if len(got) != len(want) {
		return false
	}
	key := func(e Entry) string {
		return e.Event + "\x00" + boolMark(e.MatcherPresent) + e.Matcher + "\x00" + e.Command
	}
	as := make([]string, len(got))
	bs := make([]string, len(want))
	for i, e := range got {
		if e.ExtraKeys {
			return false
		}
		as[i] = key(e)
	}
	for i, e := range want {
		bs[i] = key(e)
	}
	sort.Strings(as)
	sort.Strings(bs)
	for i := range as {
		if as[i] != bs[i] {
			return false
		}
	}
	return true
}

func init() { registerInstaller(clis.InstallerTOMLBlock, func() installer { return tomlBlock{} }) }
