package events

import (
	"fmt"
	"strings"

	"github.com/sahil87/gig/internal/clis"
	"github.com/sahil87/gig/internal/roles"
)

// tomlBlock installs a marker-owned [[hooks]] block inside a person-owned TOML
// file. Each tool gets its own begin/end marker pair, so several tools coexist
// byte-exactly and no TOML parser is involved.
type tomlBlock struct{}

func tomlBegin(tool string) string { return "# >>> gig events: " + tool + " >>>" }
func tomlEnd(tool string) string   { return "# <<< gig events: " + tool + " <<<" }

// The marker line prefixes, for any tool. The tool name and its delimiters are
// validated separately, so a line that only starts like a marker — a missing or
// invalid tool name included — is malformed rather than ordinary text.
const (
	tomlBeginPrefix = "# >>> gig events:"
	tomlEndPrefix   = "# <<< gig events:"
)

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

// validateMarkerSequence requires every gig events marker line in the file to
// form a well-formed, non-overlapping, non-nested sequence of begin/end pairs
// over all tools, with at most one block per tool. Marks are recognised only as
// whole comment lines outside a TOML multiline string ("""…""" or ”'…”'): a
// marker-shaped line inside one is the person's text, which makes the extent of
// some region unknowable, so the whole file is refused. Anything else — a begin
// inside another block, an end without a begin, an end closing the wrong block,
// a begin without an end, a second block for one tool, or a marker whose tool
// name is missing or not a valid name — refuses the file too. Errors identify a
// malformed marker by line only: neither the tool name nor any other marker
// text is ever quoted.
func validateMarkerSequence(lines []string) error {
	outside, err := tomlOutsideMultiline(lines)
	if err != nil {
		return err
	}
	type openBlock struct {
		tool string
		line int
	}
	var open *openBlock
	began := map[string]int{}
	for i, line := range lines {
		if !outside[i] {
			continue // inside a TOML multiline string: not a comment, never a marker
		}
		t := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(t, tomlBeginPrefix):
			tool, ok := markerTool(t, tomlBeginPrefix, " >>>")
			if !ok {
				return fmt.Errorf("line %d: a gig events begin marker is malformed", i+1)
			}
			if open != nil {
				return fmt.Errorf("line %d: a gig events begin marker appears inside the block begun on line %d — the blocks are malformed", i+1, open.line)
			}
			if first, dup := began[tool]; dup {
				return fmt.Errorf("line %d: a second gig events block (the first began on line %d) — ambiguous", i+1, first)
			}
			open = &openBlock{tool: tool, line: i + 1}
		case strings.HasPrefix(t, tomlEndPrefix):
			tool, ok := markerTool(t, tomlEndPrefix, " <<<")
			if !ok {
				return fmt.Errorf("line %d: a gig events end marker is malformed", i+1)
			}
			if open == nil {
				return fmt.Errorf("line %d: a gig events end marker has no begin — the blocks are malformed", i+1)
			}
			inner := *open
			open = nil
			if tool != inner.tool {
				return fmt.Errorf("line %d: a gig events end marker closes a different block — the blocks are malformed", i+1)
			}
			began[tool] = inner.line
		}
	}
	if open != nil {
		return fmt.Errorf("line %d: a gig events block has no end marker — the blocks are malformed", open.line)
	}
	return nil
}

// TOML string states while scanning for marker safety.
const (
	tomlNoString = iota
	tomlMultilineBasic
	tomlMultilineLiteral
)

// tomlOutsideMultiline reports, per line, whether it lies outside any TOML
// multiline string, so only real comment positions are read as markers. A
// marker-shaped line inside a multiline string is refused: it is the person's
// text, so gig cannot tell where a block ends. A string the scan cannot close —
// an unterminated single-line string, or a multiline string with no end — also
// refuses the file rather than guessing.
func tomlOutsideMultiline(lines []string) ([]bool, error) {
	outside := make([]bool, len(lines))
	state := tomlNoString
	for i, line := range lines {
		outside[i] = state == tomlNoString
		trimmed := strings.TrimSpace(line)
		markerShaped := strings.HasPrefix(trimmed, tomlBeginPrefix) || strings.HasPrefix(trimmed, tomlEndPrefix)
		if state == tomlNoString {
			if markerShaped {
				continue // a whole comment line: no string content to track
			}
		} else if markerShaped {
			return nil, fmt.Errorf("line %d: a gig events marker appears inside a TOML multiline string — refusing the file", i+1)
		}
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

// scanTOMLStrings advances the TOML string state across one line, so a line
// that only looks like a comment can be told apart from one inside a multiline
// string. Comments end a line; single-line strings must close on their line;
// multiline strings carry over.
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

// markerTool splits one marker line into its tool name, accepting it only when
// the line is exactly the marker shape (`<prefix> <name><suffix>`) and the name
// is a valid tool name. Any other text after the prefix, including nothing at
// all, is malformed and is never echoed.
func markerTool(line, prefix, suffix string) (string, bool) {
	rest, ok := strings.CutPrefix(line, prefix)
	if !ok {
		return "", false
	}
	rest, ok = strings.CutPrefix(rest, " ")
	if !ok {
		return "", false
	}
	tool, ok := strings.CutSuffix(rest, suffix)
	if !ok || !roles.ValidName(tool) {
		return "", false
	}
	return tool, true
}

func (tomlBlock) Install(def *clis.Definition, tool string, argv []string, dryRun bool) (InstallResult, error) {
	path, err := EventPath(def)
	if err != nil {
		return InstallResult{Path: path}, err
	}
	desired := BuildEntries(def, tool, argv)
	block := tomlBlockText(tool, desired)
	changed, err := withConfig(path, dryRun, 0o600, func(cur []byte, exists bool) ([]byte, error) {
		if exists {
			if err := validateMarkerSequence(strings.Split(string(cur), "\n")); err != nil {
				return nil, fmt.Errorf("%s: %w", path, err)
			}
		}
		next, err := upsertMarkerBlock(string(cur), tool, block)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		return []byte(next), nil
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
		lines := strings.Split(string(cur), "\n")
		if err := validateMarkerSequence(lines); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		start, stop, found, err := markerBlockBounds(lines, tool)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		if !found {
			return cur, nil
		}
		for _, line := range lines[start+1 : stop] {
			if strings.TrimSpace(line) == "[[hooks]]" {
				removed++
			}
		}
		next, err := removeMarkerBlock(string(cur), tool)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		return []byte(next), nil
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
	snap := Snapshot{Path: path, Found: found, Problems: map[string]string{}}
	if err != nil {
		// Found reports existence independent of reading.
		snap.Problems[problemAll] = err.Error()
		return snap, nil
	}
	if exists {
		snap.Body = content
		if err := validateMarkerSequence(strings.Split(content, "\n")); err != nil {
			snap.Problems[problemAll] = err.Error()
			return snap, nil
		}
	}
	tools := map[string]bool{}
	if exists {
		for _, line := range strings.Split(content, "\n") {
			if tool, ok := markerTool(strings.TrimSpace(line), tomlBeginPrefix, " >>>"); ok {
				tools[tool] = true
			}
		}
	}
	snap.Tools = sortedKeys(tools)
	return snap, nil
}

func (tomlBlock) CurrentFrom(snap Snapshot, def *clis.Definition, tool string, argv []string) bool {
	if !snap.Found {
		return false
	}
	expected, err := upsertMarkerBlock(snap.Body, tool, tomlBlockText(tool, BuildEntries(def, tool, argv)))
	if err != nil {
		return false
	}
	return expected == snap.Body
}

// --- marker-block machinery (ported from hexokit agent_setup.go) ---------------

// markerBlockBounds locates tool's marker-owned region (begin through the first
// end below it, inclusive), whitespace-trimmed. Call validateMarkerSequence
// first: it guarantees the file's blocks are well-formed, so this scan cannot
// claim another tool's region.
func markerBlockBounds(lines []string, tool string) (start, stop int, found bool, err error) {
	begin, end := tomlBegin(tool), tomlEnd(tool)
	for i, line := range lines {
		if strings.TrimSpace(line) != begin {
			continue
		}
		for j := i + 1; j < len(lines); j++ {
			if strings.TrimSpace(lines[j]) == end {
				return i, j, true, nil
			}
		}
		return 0, 0, false, fmt.Errorf("a marker block has no end marker — the block is malformed")
	}
	return 0, 0, false, nil
}

func removeMarkerBlock(content, tool string) (string, error) {
	lines := strings.Split(content, "\n")
	start, stop, found, err := markerBlockBounds(lines, tool)
	if err != nil {
		return "", err
	}
	if !found {
		return content, nil
	}
	out := append(append(make([]string, 0, len(lines)), lines[:start]...), lines[stop+1:]...)
	return strings.Join(out, "\n"), nil
}

func upsertMarkerBlock(content, tool, block string) (string, error) {
	blockLines := strings.Split(strings.TrimSuffix(block, "\n"), "\n")
	lines := strings.Split(content, "\n")
	start, stop, found, err := markerBlockBounds(lines, tool)
	if err != nil {
		return "", err
	}
	if found {
		out := append(make([]string, 0, len(lines)+len(blockLines)), lines[:start]...)
		out = append(out, blockLines...)
		out = append(out, lines[stop+1:]...)
		return strings.Join(out, "\n"), nil
	}
	if lines[len(lines)-1] == "" {
		out := append(make([]string, 0, len(lines)+len(blockLines)), lines[:len(lines)-1]...)
		out = append(out, blockLines...)
		out = append(out, "")
		return strings.Join(out, "\n"), nil
	}
	return strings.Join(append(lines, blockLines...), "\n"), nil
}

func init() { registerInstaller(clis.InstallerTOMLBlock, func() installer { return tomlBlock{} }) }
