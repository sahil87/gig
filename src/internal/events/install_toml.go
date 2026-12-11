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

// The header and key names the writer and the scanner share, so they can never
// drift apart.
const (
	tomlHooksHeader = "hooks"
	tomlKeyEvent    = "event"
	tomlKeyMatcher  = "matcher"
	tomlKeyCommand  = "command"
	tomlArrayHeader = "[[" + tomlHooksHeader + "]]"
)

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
		b.WriteString(tomlArrayHeader + "\n")
		fmt.Fprintf(&b, "%s = %s\n", tomlKeyEvent, tomlBasicString(e.Event))
		if e.Matcher != "" {
			fmt.Fprintf(&b, "%s = %s\n", tomlKeyMatcher, tomlBasicString(e.Matcher))
		}
		fmt.Fprintf(&b, "%s = %s\n", tomlKeyCommand, tomlBasicString(e.Command))
		b.WriteString("\n")
	}
	b.WriteString(tomlEnd(tool) + "\n")
	return b.String()
}

// tomlHooksTable is one [[hooks]] element: its line span [start, end) (through
// any child tables) and the keys that decide ownership and currency. A key that
// is not a string is recorded as present (matcherPresent) or as an extra key, so
// a hand-edited value reads as stale rather than silently matching.
type tomlHooksTable struct {
	start, end     int
	bodyEnd        int // one past the last key/value line (the header when there is none)
	event          string
	matcher        string
	matcherPresent bool
	command        string
	extraKeys      bool
	owner          string
}

// tomlContext is the per-line view the scanner needs: whether a line starts
// outside every string, and whether it starts at the top level of the TOML
// grammar (outside strings and outside every multi-line array or inline table).
type tomlContext struct {
	outside    []bool
	topLevel   []bool
	finalDepth int
}

// tomlContexts classifies every line. A table header contributes no bracket
// depth (its brackets are syntax, not a value), so a header line never opens a
// context that the next line inherits.
func tomlContexts(lines []string) (tomlContext, error) {
	ctx := tomlContext{outside: make([]bool, len(lines)), topLevel: make([]bool, len(lines))}
	state, depth := tomlNoString, 0
	for i, line := range lines {
		ctx.outside[i] = state == tomlNoString
		ctx.topLevel[i] = state == tomlNoString && depth == 0
		if ctx.topLevel[i] {
			if _, _, ok := parseTOMLTableHeader(line); ok {
				continue // a header carries no string state or bracket depth
			}
		}
		nextState, nextDepth, err := scanTOMLContext(line, state, depth)
		if err != nil {
			return ctx, fmt.Errorf("line %d: %w", i+1, err)
		}
		state, depth = nextState, nextDepth
	}
	ctx.finalDepth = depth
	switch state {
	case tomlMultilineBasic, tomlMultilineLiteral:
		return ctx, fmt.Errorf("line %d: a TOML multiline string has no end marker — refusing the file", len(lines))
	}
	return ctx, nil
}

// scanTOMLTables finds every [[hooks]] table and its span. A span runs from the
// header through any following [hooks.<…>] child tables, up to the next header
// that is not a hooks child (or EOF); ownership is decided only by the parent
// table's own command.
func scanTOMLTables(lines []string) ([]tomlHooksTable, error) {
	ctx, err := tomlContexts(lines)
	if err != nil {
		return nil, err
	}
	return scanTOMLTablesAt(lines, ctx)
}

func scanTOMLTablesAt(lines []string, ctx tomlContext) ([]tomlHooksTable, error) {
	type header struct {
		line    int
		parts   []string
		isArray bool
	}
	var headers []header
	for i, line := range lines {
		if !ctx.topLevel[i] {
			continue
		}
		if parts, isArray, ok := parseTOMLTableHeaderParts(line); ok {
			headers = append(headers, header{i, parts, isArray})
		}
	}
	var tables []tomlHooksTable
	for hi, h := range headers {
		if !h.isArray || len(h.parts) != 1 || h.parts[0] != tomlHooksHeader {
			continue
		}
		end := len(lines)
		for j := hi + 1; j < len(headers); j++ {
			if isHooksChild(headers[j].parts) {
				continue
			}
			end = headers[j].line
			break
		}
		contentEnd := end
		hasChild := false
		if hi+1 < len(headers) && isHooksChild(headers[hi+1].parts) {
			contentEnd = headers[hi+1].line
			hasChild = true
		}
		tb, err := parseTOMLHooksTable(lines, ctx, h.line, contentEnd)
		if err != nil {
			return nil, err
		}
		tb.end = end
		if hasChild {
			tb.extraKeys = true // a child table is not what install writes
		}
		tables = append(tables, tb)
	}
	return tables, nil
}

// isHooksChild reports whether a table header is a child of a [[hooks]] element,
// e.g. [hooks.metadata] or ["hooks".x].
func isHooksChild(parts []string) bool {
	return len(parts) >= 2 && parts[0] == tomlHooksHeader
}

// parseTOMLHooksTable reads the keys of one hooks element. A key line that
// cannot be decoded safely refuses the file, because ownership would be
// unknowable.
func parseTOMLHooksTable(lines []string, ctx tomlContext, start, end int) (tomlHooksTable, error) {
	tb := tomlHooksTable{start: start, end: end, bodyEnd: start + 1}
	for i := start + 1; i < end; i++ {
		if !ctx.topLevel[i] {
			continue
		}
		key, val, isString, ok, next, err := parseTOMLAssignmentAt(lines, i)
		if err != nil {
			return tb, fmt.Errorf("line %d: %w", i+1, err)
		}
		if !ok {
			continue
		}
		switch key {
		case tomlKeyEvent:
			if isString {
				tb.event = val
			}
		case tomlKeyMatcher:
			tb.matcherPresent = true
			if isString {
				tb.matcher = val
			}
		case tomlKeyCommand:
			if isString {
				tb.command = val
			}
		default:
			tb.extraKeys = true
		}
		tb.bodyEnd = next
		if next > i+1 {
			i = next - 1 // the value spanned lines
		}
	}
	tb.owner = MarkedTool(tb.command)
	return tb, nil
}

// parseTOMLAssignmentAt parses the assignment starting on line i and returns the
// index of the line after its value. A multiline value on event/matcher is
// decoded; on any other key it is skipped (and becomes an extra key); a
// multiline command refuses the file.
func parseTOMLAssignmentAt(lines []string, i int) (key, value string, isString, ok bool, next int, err error) {
	line := strings.TrimSuffix(lines[i], "\r")
	s := strings.TrimLeft(line, " \t")
	if s == "" || s[0] == '#' {
		return "", "", false, false, i + 1, nil
	}
	parts, rest, kok, kerr := parseTOMLKeyParts(s)
	if !kok {
		return "", "", false, false, i + 1, kerr
	}
	rest = strings.TrimLeft(rest, " \t")
	if !strings.HasPrefix(rest, "=") {
		return "", "", false, false, i + 1, nil
	}
	rest = strings.TrimLeft(rest[1:], " \t")
	if rest == "" {
		return "", "", false, false, i + 1, fmt.Errorf("a TOML key has no value")
	}
	key = strings.Join(parts, ".")
	if rest[0] != '"' && rest[0] != '\'' {
		return key, "", false, true, i + 1, nil
	}
	if strings.HasPrefix(rest, `"""`) || strings.HasPrefix(rest, "'''") {
		start := len(line) - len(rest)
		if key == tomlKeyCommand {
			return "", "", false, false, i + 1, fmt.Errorf("a multiline command cannot be inspected safely")
		}
		val, endLine, derr := decodeTOMLMultilineString(lines, i, start)
		if derr != nil {
			return "", "", false, false, i + 1, derr
		}
		if key == tomlKeyEvent || key == tomlKeyMatcher {
			return key, val, true, true, endLine + 1, nil
		}
		return key, "", false, true, endLine + 1, nil
	}
	val, end, derr := decodeTOMLValueString(rest, 0)
	if derr != nil {
		return "", "", false, false, i + 1, derr
	}
	if after := strings.TrimLeft(rest[end:], " \t"); after != "" && after[0] != '#' {
		return "", "", false, false, i + 1, fmt.Errorf("unexpected text after a TOML string value")
	}
	return key, val, true, true, i + 1, nil
}

// TOML string states while scanning for line classification.
const (
	tomlNoString = iota
	tomlMultilineBasic
	tomlMultilineLiteral
)

// tomlOutsideMultiline reports, per line, whether it lies outside any TOML
// multiline string.
func tomlOutsideMultiline(lines []string) ([]bool, error) {
	ctx, err := tomlContexts(lines)
	return ctx.outside, err
}

// scanTOMLStrings advances the TOML string state across one line, so a line that
// only looks like a comment can be told apart from one inside a multiline
// string. Comments end a line; single-line strings must close on their line;
// multiline strings carry over.
func scanTOMLStrings(line string, state int) (int, error) {
	next, _, err := scanTOMLContext(line, state, 0)
	return next, err
}

// scanTOMLContext advances the string state and the bracket depth across one
// line. Brackets inside strings and comments do not count.
func scanTOMLContext(line string, state, depth int) (int, int, error) {
	for i := 0; i < len(line); {
		switch state {
		case tomlNoString:
			switch line[i] {
			case '#':
				return tomlNoString, depth, nil // the rest of the line is a comment
			case '"':
				if strings.HasPrefix(line[i:], `"""`) {
					state = tomlMultilineBasic
					i += 3
					continue
				}
				close := findTOMLQuote(line, i+1, `"`, true)
				if close < 0 {
					return tomlNoString, depth, fmt.Errorf("a TOML string has no end on its line — refusing the file")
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
					return tomlNoString, depth, fmt.Errorf("a TOML string has no end on its line — refusing the file")
				}
				i = close + 1
			case '[', '{':
				depth++
				i++
			case ']', '}':
				if depth > 0 {
					depth--
				}
				i++
			default:
				i++
			}
		case tomlMultilineBasic:
			end, closed, err := findTOMLMultilineClose(line, i, '"', true)
			if err != nil {
				return tomlNoString, depth, err
			}
			if !closed {
				return tomlMultilineBasic, depth, nil
			}
			state, i = tomlNoString, end
		case tomlMultilineLiteral:
			end, closed, err := findTOMLMultilineClose(line, i, '\'', false)
			if err != nil {
				return tomlNoString, depth, err
			}
			if !closed {
				return tomlMultilineLiteral, depth, nil
			}
			state, i = tomlNoString, end
		}
	}
	return state, depth, nil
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
// lines that no longer enclose content (and its orphan marker lines). Nothing
// else is touched: a foreign marker, a person's comment or a blank line at the
// end of an owned span survives, and blank runs collapse only where a cut joined
// two runs.
func removeOwnedTOML(content, tool string) (tomlRemoval, error) {
	lines := strings.Split(content, "\n")
	ctx, err := tomlContexts(lines)
	if err != nil {
		return tomlRemoval{}, err
	}
	tables, err := scanTOMLTablesAt(lines, ctx)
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
		// Delete the table's content (header through its last key line). In the
		// trailing region after it, delete only blank lines: a comment — this
		// tool's end marker, another tool's marker, or the person's note — is
		// kept (when in doubt, keep the line).
		contentEnd := tb.end
		for contentEnd > tb.start && (isBlankTOML(lines[contentEnd-1]) || (ctx.outside[contentEnd-1] && isCommentTOML(lines[contentEnd-1]))) {
			contentEnd--
		}
		for i := tb.start; i < contentEnd; i++ {
			owned[i] = true
		}
		for i := contentEnd; i < tb.end; i++ {
			if isBlankTOML(lines[i]) {
				owned[i] = true
			}
		}
	}
	// The final empty element is the trailing newline, not table content.
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		owned[len(lines)-1] = false
	}
	surviving := make([]int, 0, len(lines))
	for i := range lines {
		if !owned[i] {
			surviving = append(surviving, i)
		}
	}
	keep, insertOriginal := cleanupTOMLMarkers(lines, ctx, surviving, tool)
	out, origins := collapseBlankRuns(lines, keep)
	insertAt := -1
	if insertOriginal >= 0 {
		insertAt = 0
		for _, origin := range origins {
			if origin >= insertOriginal {
				break
			}
			insertAt++
		}
	}
	return tomlRemoval{lines: out, removed: removed, insertAt: insertAt}, nil
}

// cleanupTOMLMarkers drops this tool's marker lines that label an empty block
// (the lines between are blank only) or have no partner. It returns the lines to
// keep (original indices) and the original index of the first dropped begin
// marker, or -1. Another tool's markers and any comment between a pair are never
// dropped.
func cleanupTOMLMarkers(lines []string, ctx tomlContext, surviving []int, tool string) (keep []int, insertOriginal int) {
	insertOriginal = -1
	drop := make(map[int]bool)
	var stack []int // positions in surviving of open begin markers
	noteDroppedBegin := func(idx int) {
		if insertOriginal < 0 || idx < insertOriginal {
			insertOriginal = idx
		}
	}
	for pos, idx := range surviving {
		if !ctx.outside[idx] {
			continue
		}
		switch strings.TrimSpace(lines[idx]) {
		case tomlBegin(tool):
			stack = append(stack, pos)
		case tomlEnd(tool):
			if len(stack) == 0 {
				drop[idx] = true // an orphan end
				continue
			}
			beginPos := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			empty := true
			for r := beginPos + 1; r < pos; r++ {
				if !isBlankTOML(lines[surviving[r]]) {
					empty = false
					break
				}
			}
			if empty {
				drop[surviving[beginPos]] = true
				drop[idx] = true
				noteDroppedBegin(surviving[beginPos])
			}
		}
	}
	for _, pos := range stack { // orphan begins
		drop[surviving[pos]] = true
		noteDroppedBegin(surviving[pos])
	}
	keep = make([]int, 0, len(surviving))
	for _, idx := range surviving {
		if !drop[idx] {
			keep = append(keep, idx)
		}
	}
	return keep, insertOriginal
}

// collapseBlankRuns removes the extra blank lines a cut joins: at a gap between
// kept lines, the resulting run is at most the larger of the runs that met
// there. It returns the lines and their original indices.
func collapseBlankRuns(lines []string, keep []int) (out []string, origins []int) {
	out = make([]string, 0, len(keep))
	origins = make([]int, 0, len(keep))
	prevKept := -1
	for k := 0; k < len(keep); {
		idx := keep[k]
		if prevKept >= 0 && idx != prevKept+1 && len(out) > 0 && isBlankTOML(out[len(out)-1]) && isBlankTOML(lines[idx]) {
			trailing := 0
			for j := len(out) - 1; j >= 0 && isBlankTOML(out[j]); j-- {
				trailing++
			}
			leading := 0
			for j := k; j < len(keep) && isBlankTOML(lines[keep[j]]); j++ {
				leading++
			}
			limit := trailing
			if leading > limit {
				limit = leading
			}
			for d := trailing + leading - limit; d > 0 && k < len(keep) && isBlankTOML(lines[keep[k]]); d-- {
				k++
			}
			if k >= len(keep) {
				break
			}
			idx = keep[k]
		}
		out = append(out, lines[idx])
		origins = append(origins, idx)
		prevKept = idx
		k++
	}
	return out, origins
}

// isBlankTOML reports a line that carries no content.
func isBlankTOML(line string) bool { return strings.TrimSpace(line) == "" }

// isCommentTOML reports a comment line.
func isCommentTOML(line string) bool { return strings.HasPrefix(strings.TrimSpace(line), "#") }

// tomlSafeInsert reports whether a fresh block may be inserted at at: the point
// must be at the top level of the TOML grammar, and the next non-blank,
// non-comment line must be a table header (or EOF), so the block's keys never
// land inside a value and no key is moved into the block.
func tomlSafeInsert(lines []string, at int) bool {
	if at < 0 || at > len(lines) {
		return false
	}
	ctx, err := tomlContexts(lines)
	if err != nil {
		return false
	}
	if at == len(lines) {
		return ctx.finalDepth == 0
	}
	if !ctx.topLevel[at] {
		return false
	}
	for i := at; i < len(lines); i++ {
		if isBlankTOML(lines[i]) || isCommentTOML(lines[i]) {
			continue
		}
		_, _, ok := parseTOMLTableHeader(lines[i])
		return ok
	}
	return true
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
		at := removal.insertAt
		if !tomlSafeInsert(removal.lines, at) {
			at = -1 // reuse a former position only at a real table boundary
		}
		return []byte(insertTOMLBlock(removal.lines, at, block)), nil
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
		tables, err := scanTOMLTables(strings.Split(content, "\n"))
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
// key gig does not write — or a child table — is never current.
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
