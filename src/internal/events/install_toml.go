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

func tomlBlockCount(entries []Entry) int { return len(entries) }

func (tomlBlock) Install(def *clis.Definition, tool string, argv []string, dryRun bool) (InstallResult, error) {
	path, err := EventPath(def)
	if err != nil {
		return InstallResult{Path: path}, err
	}
	desired := BuildEntries(def, tool, argv)
	content, exists, err := readConfig(path)
	if err != nil {
		return InstallResult{Path: path}, err
	}
	block := tomlBlockText(tool, desired)
	next, err := upsertMarkerBlock(content, tomlBegin(tool), tomlEnd(tool), block)
	if err != nil {
		return InstallResult{Path: path}, fmt.Errorf("%s: %w", path, err)
	}
	if exists && next == content {
		return InstallResult{Path: path, Action: ActionUnchanged, Entries: desired}, nil
	}
	if dryRun {
		return InstallResult{Path: path, Action: ActionWouldWrite, Entries: desired}, nil
	}
	if err := writeConfigFile(path, []byte(next), 0o600); err != nil {
		return InstallResult{Path: path}, err
	}
	return InstallResult{Path: path, Action: ActionWritten, Entries: desired}, nil
}

func (tomlBlock) Remove(def *clis.Definition, tool string, dryRun bool) (RemoveResult, error) {
	path, err := EventPath(def)
	if err != nil {
		return RemoveResult{Path: path}, err
	}
	content, exists, err := readConfig(path)
	if err != nil {
		return RemoveResult{Path: path}, err
	}
	if !exists {
		return RemoveResult{Path: path, Action: ActionAbsent}, nil
	}
	lines := strings.Split(content, "\n")
	_, _, found, err := markerBlockBounds(lines, tomlBegin(tool), tomlEnd(tool))
	if err != nil {
		return RemoveResult{Path: path}, fmt.Errorf("%s: %w", path, err)
	}
	if !found {
		return RemoveResult{Path: path, Action: ActionAbsent}, nil
	}
	removed := countTOMLHooks(lines, tomlBegin(tool), tomlEnd(tool))
	next, err := removeMarkerBlock(content, tomlBegin(tool), tomlEnd(tool))
	if err != nil {
		return RemoveResult{Path: path}, fmt.Errorf("%s: %w", path, err)
	}
	if dryRun {
		return RemoveResult{Path: path, Action: ActionWouldRm, Removed: removed}, nil
	}
	if err := writeConfigFile(path, []byte(next), 0o600); err != nil {
		return RemoveResult{Path: path}, err
	}
	return RemoveResult{Path: path, Action: ActionRemoved, Removed: removed}, nil
}

func countTOMLHooks(lines []string, begin, end string) int {
	start, stop, found, err := markerBlockBounds(lines, begin, end)
	if err != nil || !found {
		return 0
	}
	n := 0
	for _, line := range lines[start+1 : stop] {
		if strings.TrimSpace(line) == "[[hooks]]" {
			n++
		}
	}
	return n
}

func (tomlBlock) Present(def *clis.Definition) (Present, error) {
	path, err := EventPath(def)
	if err != nil {
		return Present{}, err
	}
	content, exists, err := readConfig(path)
	if err != nil {
		return Present{Path: path, Found: exists, Problem: err.Error()}, nil
	}
	pres := Present{Path: path, Found: exists, Tools: []string{}}
	if !exists {
		return pres, nil
	}
	tools := map[string]bool{}
	for _, line := range strings.Split(content, "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "# >>> gig events: ") && strings.HasSuffix(t, " >>>") {
			tools[strings.TrimSuffix(strings.TrimPrefix(t, "# >>> gig events: "), " >>>")] = true
		}
	}
	pres.Tools = sortedKeys(tools)
	return pres, nil
}

func (tomlBlock) Current(def *clis.Definition, tool string, argv []string) (bool, error) {
	path, err := EventPath(def)
	if err != nil {
		return false, err
	}
	content, exists, err := readConfig(path)
	if err != nil {
		return false, err
	}
	if !exists {
		return false, nil
	}
	lines := strings.Split(content, "\n")
	if _, _, found, err := markerBlockBounds(lines, tomlBegin(tool), tomlEnd(tool)); err != nil || !found {
		return false, nil
	}
	expected, err := upsertMarkerBlock(content, tomlBegin(tool), tomlEnd(tool), tomlBlockText(tool, BuildEntries(def, tool, argv)))
	if err != nil {
		return false, nil
	}
	return expected == content, nil
}

// --- marker-block machinery (ported from hexokit agent_setup.go) ---------------

// markerBlockBounds locates the marker-owned region (begin through the first
// end below it, inclusive), whitespace-trimmed. A begin with no end, or a
// second begin before the end, is malformed: the region's extent is unknowable.
func markerBlockBounds(lines []string, begin, end string) (start, stop int, found bool, err error) {
	for i, line := range lines {
		if strings.TrimSpace(line) != begin {
			continue
		}
		for j := i + 1; j < len(lines); j++ {
			switch strings.TrimSpace(lines[j]) {
			case end:
				return i, j, true, nil
			case begin:
				return 0, 0, false, fmt.Errorf("marker block %q begins again before its end marker %q — the block is malformed", begin, end)
			}
		}
		return 0, 0, false, fmt.Errorf("marker block %q has no end marker %q — the block is malformed", begin, end)
	}
	return 0, 0, false, nil
}

func removeMarkerBlock(content, begin, end string) (string, error) {
	lines := strings.Split(content, "\n")
	start, stop, found, err := markerBlockBounds(lines, begin, end)
	if err != nil {
		return "", err
	}
	if !found {
		return content, nil
	}
	out := append(append(make([]string, 0, len(lines)), lines[:start]...), lines[stop+1:]...)
	return strings.Join(out, "\n"), nil
}

func upsertMarkerBlock(content, begin, end, block string) (string, error) {
	blockLines := strings.Split(strings.TrimSuffix(block, "\n"), "\n")
	lines := strings.Split(content, "\n")
	start, stop, found, err := markerBlockBounds(lines, begin, end)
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
