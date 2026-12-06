package events

import (
	"fmt"
	"strings"

	"github.com/sahil87/gig/internal/clis"
)

// tomlBlock installs a marker-owned [[hooks]] block inside a person-owned TOML
// file. Each tool gets its own begin/end marker pair, so several tools coexist
// byte-exactly and no TOML parser is involved.
type tomlBlock struct{}

func tomlBegin(tool string) string { return "# >>> gig events: " + tool + " >>>" }
func tomlEnd(tool string) string   { return "# <<< gig events: " + tool + " <<<" }

// The marker line prefixes, for any tool.
const (
	tomlBeginPrefix = "# >>> gig events: "
	tomlEndPrefix   = "# <<< gig events: "
)

// tomlBasicString renders s as a TOML basic string.
func tomlBasicString(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	return `"` + s + `"`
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
// over all tools. Anything else — a begin inside another block, an end without
// a begin, an end closing the wrong block, a begin without an end — leaves the
// extent of some region unknowable, so the whole file is refused. Errors name
// line numbers and gig's own marker names, never the file's other content.
func validateMarkerSequence(lines []string) error {
	var open []string // tools whose begin has no end yet, innermost last
	for i, line := range lines {
		t := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(t, tomlBeginPrefix) && strings.HasSuffix(t, " >>>"):
			tool := strings.TrimSuffix(strings.TrimPrefix(t, tomlBeginPrefix), " >>>")
			if len(open) > 0 {
				return fmt.Errorf("line %d: the marker block for %q begins inside the block for %q — the blocks are malformed", i+1, tool, open[len(open)-1])
			}
			open = append(open, tool)
		case strings.HasPrefix(t, tomlEndPrefix) && strings.HasSuffix(t, " <<<"):
			tool := strings.TrimSuffix(strings.TrimPrefix(t, tomlEndPrefix), " <<<")
			if len(open) == 0 {
				return fmt.Errorf("line %d: an end marker for %q has no begin — the blocks are malformed", i+1, tool)
			}
			inner := open[len(open)-1]
			open = open[:len(open)-1]
			if tool != inner {
				return fmt.Errorf("line %d: the end marker for %q closes the block for %q — the blocks are malformed", i+1, tool, inner)
			}
		}
	}
	if len(open) > 0 {
		return fmt.Errorf("the marker block for %q has no end marker — the blocks are malformed", open[len(open)-1])
	}
	return nil
}

func (tomlBlock) Install(def *clis.Definition, tool string, argv []string, dryRun bool) (InstallResult, error) {
	path, err := EventPath(def)
	if err != nil {
		return InstallResult{Path: path}, err
	}
	desired := BuildEntries(def, tool, argv)
	block := tomlBlockText(tool, desired)
	var res InstallResult
	edit := func() error {
		content, exists, err := readConfig(path)
		if err != nil {
			return err
		}
		if exists {
			if err := validateMarkerSequence(strings.Split(content, "\n")); err != nil {
				return fmt.Errorf("%s: %w", path, err)
			}
		}
		next, err := upsertMarkerBlock(content, tool, block)
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		if err := refuseOversize(path, []byte(next)); err != nil {
			return err
		}
		if exists && next == content {
			res = InstallResult{Path: path, Action: ActionUnchanged, Entries: desired}
			return nil
		}
		if dryRun {
			res = InstallResult{Path: path, Action: ActionWouldWrite, Entries: desired}
			return nil
		}
		if err := writeConfigFile(path, []byte(next), 0o600); err != nil {
			return err
		}
		res = InstallResult{Path: path, Action: ActionWritten, Entries: desired}
		return nil
	}
	if dryRun {
		err = edit()
	} else {
		err = withConfigLock(path, edit)
	}
	if err != nil {
		return InstallResult{Path: path}, err
	}
	return res, nil
}

func (tomlBlock) Remove(def *clis.Definition, tool string, dryRun bool) (RemoveResult, error) {
	path, err := EventPath(def)
	if err != nil {
		return RemoveResult{Path: path}, err
	}
	var res RemoveResult
	edit := func() error {
		content, exists, err := readConfig(path)
		if err != nil {
			return err
		}
		if !exists {
			res = RemoveResult{Path: path, Action: ActionAbsent}
			return nil
		}
		lines := strings.Split(content, "\n")
		if err := validateMarkerSequence(lines); err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		start, stop, found, err := markerBlockBounds(lines, tool)
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		if !found {
			res = RemoveResult{Path: path, Action: ActionAbsent}
			return nil
		}
		removed := 0
		for _, line := range lines[start+1 : stop] {
			if strings.TrimSpace(line) == "[[hooks]]" {
				removed++
			}
		}
		next, err := removeMarkerBlock(content, tool)
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		if err := refuseOversize(path, []byte(next)); err != nil {
			return err
		}
		if dryRun {
			res = RemoveResult{Path: path, Action: ActionWouldRm, Removed: removed}
			return nil
		}
		if err := writeConfigFile(path, []byte(next), 0o600); err != nil {
			return err
		}
		res = RemoveResult{Path: path, Action: ActionRemoved, Removed: removed}
		return nil
	}
	if dryRun {
		err = edit()
	} else {
		err = withConfigLock(path, edit)
	}
	if err != nil {
		return RemoveResult{Path: path}, err
	}
	return res, nil
}

func (tomlBlock) Present(def *clis.Definition) (Snapshot, error) {
	path, err := EventPath(def)
	if err != nil {
		return Snapshot{}, err
	}
	content, exists, err := readConfig(path)
	snap := Snapshot{Path: path, Found: exists, Entries: map[string][]Entry{}, Problems: map[string]string{}}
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
			t := strings.TrimSpace(line)
			if strings.HasPrefix(t, tomlBeginPrefix) && strings.HasSuffix(t, " >>>") {
				tools[strings.TrimSuffix(strings.TrimPrefix(t, tomlBeginPrefix), " >>>")] = true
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
		return 0, 0, false, fmt.Errorf("the marker block for %q has no end marker — the block is malformed", tool)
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
