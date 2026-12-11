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

// tomlBlockText renders the marker block for the desired entries. It uses LF; the
// installer converts it to the file's own terminator style.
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

// tomlHooksTable is one [[hooks]] element: its line span [start, end) and the
// keys that decide ownership and currency. bodyEnd is one past the last line of
// the complete value (the header when there are no keys). A key that is not a
// string is recorded as present (matcherPresent) or as an extra key, so a
// hand-edited value reads as stale rather than silently matching.
type tomlHooksTable struct {
	start, end     int
	bodyEnd        int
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
// context that the next line inherits. A file that ends inside an unfinished
// value is refused: appending to it could not be made safe.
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
	if depth != 0 {
		return ctx, fmt.Errorf("line %d: the file ends inside an unfinished value — refusing the file", len(lines))
	}
	return ctx, nil
}

// scanTOMLTables finds every [[hooks]] table and its span. A span runs from the
// header to the next top-level table header or EOF. A hooks child table
// ([hooks.<…>] or [[hooks.<…>]], any quoting) refuses the file: kimi never writes
// one, and gig cannot edit around it without re-associating it.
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
		parts, isArray, ok := parseTOMLTableHeaderParts(line)
		if !ok {
			continue
		}
		if len(parts) >= 2 && parts[0] == tomlHooksHeader {
			return nil, fmt.Errorf("line %d: a hooks child table cannot be edited safely — refusing the file", i+1)
		}
		headers = append(headers, header{i, parts, isArray})
	}
	var tables []tomlHooksTable
	for hi, h := range headers {
		if !h.isArray || len(h.parts) != 1 || h.parts[0] != tomlHooksHeader {
			continue
		}
		end := len(lines)
		if hi+1 < len(headers) {
			end = headers[hi+1].line
		}
		tb, err := parseTOMLHooksTable(lines, ctx, h.line, end)
		if err != nil {
			return nil, err
		}
		tables = append(tables, tb)
	}
	return tables, nil
}

// parseTOMLHooksTable reads the keys of one hooks table. A key line that cannot
// be decoded safely refuses the file, because ownership would be unknowable.
func parseTOMLHooksTable(lines []string, ctx tomlContext, start, end int) (tomlHooksTable, error) {
	tb := tomlHooksTable{start: start, end: end, bodyEnd: start + 1}
	for i := start + 1; i < end; i++ {
		if !ctx.topLevel[i] {
			continue
		}
		key, val, isString, ok, _, err := parseTOMLAssignmentAt(lines, i)
		if err != nil {
			return tb, err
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
		// The value ends on the first line that is top level again (a multi-line
		// array, inline table or string is not top level inside).
		bodyEnd := i + 1
		for bodyEnd < end && !ctx.topLevel[bodyEnd] {
			bodyEnd++
		}
		tb.bodyEnd = bodyEnd
		i = bodyEnd - 1
	}
	tb.owner = MarkedTool(tb.command)
	return tb, nil
}

// parseTOMLAssignmentAt parses the assignment starting on line i and returns the
// index of the line after its value. A multiline value on event/matcher is
// decoded; on any other key it is scanned and skipped (and becomes an extra
// key); a multiline command refuses the file. Every error names the offending
// line.
func parseTOMLAssignmentAt(lines []string, i int) (key, value string, isString, ok bool, next int, err error) {
	line := strings.TrimSuffix(lines[i], "\r")
	s := strings.TrimLeft(line, " \t")
	if s == "" || s[0] == '#' {
		return "", "", false, false, i + 1, nil
	}
	parts, rest, kok, kerr := parseTOMLKeyParts(s)
	if !kok {
		if kerr != nil {
			return "", "", false, false, i + 1, fmt.Errorf("line %d: %w", i+1, kerr)
		}
		return "", "", false, false, i + 1, nil
	}
	rest = strings.TrimLeft(rest, " \t")
	if !strings.HasPrefix(rest, "=") {
		return "", "", false, false, i + 1, nil
	}
	rest = strings.TrimLeft(rest[1:], " \t")
	if rest == "" {
		return "", "", false, false, i + 1, fmt.Errorf("line %d: a TOML key has no value", i+1)
	}
	key = strings.Join(parts, ".")
	if rest[0] != '"' && rest[0] != '\'' {
		return key, "", false, true, i + 1, nil
	}
	if strings.HasPrefix(rest, `"""`) || strings.HasPrefix(rest, "'''") {
		start := len(line) - len(rest)
		if key == tomlKeyCommand {
			return "", "", false, false, i + 1, fmt.Errorf("line %d: a multiline command cannot be inspected safely", i+1)
		}
		capture := key == tomlKeyEvent || key == tomlKeyMatcher
		val, endLine, derr := scanTOMLMultiline(lines, i, start, capture)
		if derr != nil {
			return "", "", false, false, i + 1, fmt.Errorf("line %d: %w", endLine+1, derr)
		}
		if capture {
			return key, val, true, true, endLine + 1, nil
		}
		return key, "", false, true, endLine + 1, nil
	}
	val, end, derr := decodeTOMLValueString(rest, 0)
	if derr != nil {
		return "", "", false, false, i + 1, fmt.Errorf("line %d: %w", i+1, derr)
	}
	if after := strings.TrimLeft(rest[end:], " \t"); after != "" && after[0] != '#' {
		return "", "", false, false, i + 1, fmt.Errorf("line %d: unexpected text after a TOML string value", i+1)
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

// --- line model: each element keeps its own terminator ----------------------

// tomlParts splits content into lines that keep their terminator bytes, so an
// edit never re-synthesizes a line ending. Rejoining with "" restores the file
// exactly, including a CRLF or a doubled suffix.
func tomlParts(content string) []string { return strings.SplitAfter(content, "\n") }

// tomlLineText is a part without its terminator.
func tomlLineText(part string) string {
	part = strings.TrimSuffix(part, "\n")
	return strings.TrimSuffix(part, "\r")
}

// tomlTerminated reports whether a part ends with a line terminator.
func tomlTerminated(part string) bool { return strings.HasSuffix(part, "\n") }

// tomlTermStyle reports the file's terminator style.
func tomlTermStyle(parts []string) string {
	for _, p := range parts {
		if strings.HasSuffix(p, "\r\n") {
			return "\r\n"
		}
		if strings.HasSuffix(p, "\n") {
			return "\n"
		}
	}
	return "\n"
}

// tomlRemoval is one tool's owned tables and marker labels taken out of a file:
// the surviving parts, how many owned tables went, and where the fresh block
// belongs (an index into parts, or -1 to append at EOF).
type tomlRemoval struct {
	parts    []string
	removed  int
	insertAt int
}

// removeOwnedTOML deletes every hooks table owned by tool and this tool's marker
// lines that no longer enclose content (and its orphan marker lines). The cut is
// the header through the last line of the complete value; inside it, other
// tools' gig marker lines (outside strings) are kept. Comment and blank lines
// after the last key/value line survive untouched, and every surviving line
// keeps its own terminator.
func removeOwnedTOML(content, tool string) (tomlRemoval, error) {
	parts := tomlParts(content)
	lines := make([]string, len(parts))
	for i, p := range parts {
		lines[i] = tomlLineText(p)
	}
	ctx, err := tomlContexts(lines)
	if err != nil {
		return tomlRemoval{}, err
	}
	tables, err := scanTOMLTablesAt(lines, ctx)
	if err != nil {
		return tomlRemoval{}, err
	}
	// The trailing blank lines are the file's newline suffix, never content.
	protected := make([]bool, len(parts))
	for i := len(parts); i > 0 && isBlankTOML(lines[i-1]); i-- {
		protected[i-1] = true
	}
	owned := make([]bool, len(parts))
	removed := 0
	for _, tb := range tables {
		if tb.owner != tool {
			continue
		}
		removed++
		for i := tb.start; i < tb.bodyEnd; i++ {
			if ctx.outside[i] && foreignGigMarker(lines[i], tool) {
				continue // another tool's label always survives
			}
			owned[i] = true
		}
	}
	for i := range owned {
		if protected[i] {
			owned[i] = false
		}
	}
	surviving := make([]int, 0, len(parts))
	for i := range parts {
		if !owned[i] {
			surviving = append(surviving, i)
		}
	}
	keep := surviving
	insertOriginal := -1
	for {
		next, droppedBegin, changed := cleanupTOMLMarkersOnce(lines, ctx, keep, tool)
		keep = next
		if droppedBegin >= 0 && (insertOriginal < 0 || droppedBegin < insertOriginal) {
			insertOriginal = droppedBegin
		}
		if !changed {
			break
		}
	}
	keep = collapseBlankGaps(lines, keep, protected)
	out := make([]string, len(keep))
	for i, idx := range keep {
		out[i] = parts[idx]
	}
	insertAt := -1
	if insertOriginal >= 0 {
		insertAt = 0
		for _, idx := range keep {
			if idx >= insertOriginal {
				break
			}
			insertAt++
		}
	}
	return tomlRemoval{parts: out, removed: removed, insertAt: insertAt}, nil
}

// cleanupTOMLMarkersOnce drops this tool's marker lines that label an empty block
// (only blank lines or this tool's own markers between them) or have no partner.
// A content flag on the open-marker stack keeps it linear. It returns the
// surviving indices, the original index of the first dropped begin marker (or
// -1), and whether anything changed.
func cleanupTOMLMarkersOnce(lines []string, ctx tomlContext, keep []int, tool string) (out []int, droppedBegin int, changed bool) {
	droppedBegin = -1
	drop := make(map[int]bool)
	note := func(idx int) {
		if droppedBegin < 0 || idx < droppedBegin {
			droppedBegin = idx
		}
	}
	type open struct {
		pos       int // position in keep
		contentAt int // content lines seen when it opened
	}
	var stack []open
	content := 0
	for pos, idx := range keep {
		if !ctx.outside[idx] {
			continue
		}
		switch strings.TrimSpace(lines[idx]) {
		case tomlBegin(tool):
			stack = append(stack, open{pos: pos, contentAt: content})
		case tomlEnd(tool):
			if len(stack) == 0 {
				drop[idx] = true // an orphan end
				continue
			}
			o := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if content == o.contentAt {
				for r := o.pos; r <= pos; r++ { // drop the empty block, blanks included
					drop[keep[r]] = true
				}
				note(keep[o.pos])
			}
		default:
			if !isBlankTOML(lines[idx]) {
				content++
			}
		}
	}
	for _, o := range stack { // orphan begins
		drop[keep[o.pos]] = true
		note(keep[o.pos])
	}
	out = make([]int, 0, len(keep))
	for _, idx := range keep {
		if drop[idx] {
			changed = true
			continue
		}
		out = append(out, idx)
	}
	return out, droppedBegin, changed
}

// collapseBlankGaps trims the blank run a cut joined to the longer of the two
// runs that met at that single gap (each counted once in the original file). A
// protected trailing blank element is never dropped.
func collapseBlankGaps(lines []string, keep []int, protected []bool) []int {
	drop := make(map[int]bool)
	for i := 1; i < len(keep); i++ {
		if keep[i] == keep[i-1]+1 {
			continue
		}
		left := 0
		for j := i - 1; j >= 0; j-- {
			if j < i-1 && keep[j] != keep[j+1]-1 {
				break
			}
			if !isBlankTOML(lines[keep[j]]) || protected[keep[j]] {
				break
			}
			left++
		}
		right := 0
		for j := i; j < len(keep); j++ {
			if keep[j] != keep[i]+right {
				break
			}
			if !isBlankTOML(lines[keep[j]]) || protected[keep[j]] {
				break
			}
			right++
		}
		if left > 0 && right > 0 {
			need := left
			if right > need {
				need = right
			}
			for d := 0; d < left+right-need; d++ {
				drop[keep[i]+d] = true
			}
		}
	}
	out := make([]int, 0, len(keep))
	for _, idx := range keep {
		if !drop[idx] {
			out = append(out, idx)
		}
	}
	return out
}

// isBlankTOML reports a line that carries no content.
func isBlankTOML(line string) bool { return strings.TrimSpace(line) == "" }

// isCommentTOML reports a comment line.
func isCommentTOML(line string) bool { return strings.HasPrefix(strings.TrimSpace(line), "#") }

// isOwnMarker reports this tool's begin or end marker line.
func isOwnMarker(line, tool string) bool {
	t := strings.TrimSpace(line)
	return t == tomlBegin(tool) || t == tomlEnd(tool)
}

// tomlMarkerTool parses a gig marker line into its tool name, or ok=false when
// the line is not a valid marker.
func tomlMarkerTool(line string) (tool string, ok bool) {
	t := strings.TrimSpace(line)
	for _, m := range []struct{ prefix, suffix string }{
		{"# >>> gig events:", " >>>"},
		{"# <<< gig events:", " <<<"},
	} {
		rest, found := strings.CutPrefix(t, m.prefix)
		if !found {
			continue
		}
		rest, found = strings.CutPrefix(rest, " ")
		if !found {
			return "", false
		}
		name, found := strings.CutSuffix(rest, m.suffix)
		if !found || !ValidTool(name) {
			return "", false
		}
		return name, true
	}
	return "", false
}

// foreignGigMarker reports a marker line belonging to another tool.
func foreignGigMarker(line, tool string) bool {
	other, ok := tomlMarkerTool(line)
	return ok && other != tool
}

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

// insertTOMLBlock writes block into parts at at (or before the final newline
// when at is -1). The block takes the file's terminator style, and a part that
// does not end with a terminator gains one so the block starts on its own line.
func insertTOMLBlock(parts []string, at int, block, style string) string {
	if style == "\r\n" {
		block = strings.ReplaceAll(block, "\n", "\r\n")
	}
	blockParts := strings.SplitAfter(block, "\n")
	if len(blockParts) > 0 && blockParts[len(blockParts)-1] == "" {
		blockParts = blockParts[:len(blockParts)-1] // the block's own trailing newline
	}
	if at < 0 || at > len(parts) {
		at = len(parts)
		if at > 0 && parts[at-1] == "" {
			at-- // keep the file's final newline marker at the end
		}
	}
	out := make([]string, 0, len(parts)+len(blockParts))
	for i, p := range parts {
		if i == at && i > 0 && !tomlTerminated(out[len(out)-1]) {
			out[len(out)-1] += style
		}
		out = append(out, p)
	}
	if at == len(parts) && len(out) > 0 && !tomlTerminated(out[len(out)-1]) {
		out[len(out)-1] += style
	}
	joined := make([]string, 0, len(out)+len(blockParts))
	joined = append(joined, out[:at]...)
	joined = append(joined, blockParts...)
	joined = append(joined, out[at:]...)
	return strings.Join(joined, "")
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
		lines := make([]string, len(removal.parts))
		for i, p := range removal.parts {
			lines[i] = tomlLineText(p)
		}
		if !tomlSafeInsert(lines, at) {
			at = -1 // reuse a former position only at a real table boundary
		}
		return []byte(insertTOMLBlock(removal.parts, at, block, tomlTermStyle(removal.parts))), nil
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
		return []byte(strings.Join(removal.parts, "")), nil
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
		parts := tomlParts(content)
		lines := make([]string, len(parts))
		for i, p := range parts {
			lines[i] = tomlLineText(p)
		}
		tables, err := scanTOMLTables(lines)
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
