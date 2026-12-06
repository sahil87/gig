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
// over all tools, with at most one block per tool. Anything else — a begin
// inside another block, an end without a begin, an end closing the wrong block,
// a begin without an end, a second block for one tool, or a marker whose tool
// name is missing or not a valid name — leaves the extent of some region
// unknowable, so the whole file is refused. Errors identify a malformed marker
// by line only: neither the tool name nor any other marker text is ever quoted.
func validateMarkerSequence(lines []string) error {
	type openBlock struct {
		tool string
		line int
	}
	var open *openBlock
	began := map[string]int{}
	for i, line := range lines {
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
		return Snapshot{}, err
	}
	content, exists, err := readConfig(path)
	snap := Snapshot{Path: path, Found: exists, Problems: map[string]string{}}
	if err != nil {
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
