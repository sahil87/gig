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

// tomlBeginPrefix marks any tool's block begin; a foreign one inside a block
// makes the region's extent ambiguous.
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

func (tomlBlock) Install(def *clis.Definition, tool string, argv []string, dryRun bool) (InstallResult, error) {
	path, err := EventPath(def)
	if err != nil {
		return InstallResult{Path: path}, err
	}
	desired := BuildEntries(def, tool, argv)
	var res InstallResult
	err = withConfigLock(path, func() error {
		content, exists, err := readConfig(path)
		if err != nil {
			return err
		}
		block := tomlBlockText(tool, desired)
		next, err := upsertMarkerBlock(content, tool, block)
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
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
	})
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
	err = withConfigLock(path, func() error {
		content, exists, err := readConfig(path)
		if err != nil {
			return err
		}
		if !exists {
			res = RemoveResult{Path: path, Action: ActionAbsent}
			return nil
		}
		lines := strings.Split(content, "\n")
		_, _, found, err := markerBlockBounds(lines, tool)
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		if !found {
			res = RemoveResult{Path: path, Action: ActionAbsent}
			return nil
		}
		removed := countTOMLHooks(lines, tool)
		next, err := removeMarkerBlock(content, tool)
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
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
	})
	if err != nil {
		return RemoveResult{Path: path}, err
	}
	return res, nil
}

func countTOMLHooks(lines []string, tool string) int {
	start, stop, found, err := markerBlockBounds(lines, tool)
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

func (tomlBlock) Present(def *clis.Definition) (Snapshot, error) {
	path, err := EventPath(def)
	if err != nil {
		return Snapshot{}, err
	}
	content, exists, err := readConfig(path)
	snap := Snapshot{Path: path, Found: exists, Entries: map[string][]Entry{}}
	if err != nil {
		snap.Problem = err.Error()
		return snap, nil
	}
	if exists {
		snap.Body = content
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
// end below it, inclusive), whitespace-trimmed, and refuses two malformed
// shapes: a begin with no end, and a second begin — of the same tool or any
// other gig tool — before the end, which would let a replace or remove claim a
// region holding another tool's block or the person's lines.
func markerBlockBounds(lines []string, tool string) (start, stop int, found bool, err error) {
	begin, end := tomlBegin(tool), tomlEnd(tool)
	for i, line := range lines {
		if strings.TrimSpace(line) != begin {
			continue
		}
		for j := i + 1; j < len(lines); j++ {
			trimmed := strings.TrimSpace(lines[j])
			switch {
			case trimmed == end:
				if err := noForeignBegin(lines[i+1 : j], begin); err != nil {
					return 0, 0, false, err
				}
				return i, j, true, nil
			case trimmed == begin:
				return 0, 0, false, fmt.Errorf("marker block %q begins again before its end marker %q — the block is malformed", begin, end)
			case strings.HasPrefix(trimmed, tomlBeginPrefix):
				return 0, 0, false, fmt.Errorf("marker block %q holds another gig events marker (%s) before its end marker — the block is malformed", begin, trimmed)
			case strings.HasPrefix(trimmed, tomlEndPrefix) && trimmed != end:
				return 0, 0, false, fmt.Errorf("marker block %q holds another gig events marker (%s) before its end marker — the block is malformed", begin, trimmed)
			}
		}
		return 0, 0, false, fmt.Errorf("marker block %q has no end marker %q — the block is malformed", begin, end)
	}
	return 0, 0, false, nil
}

// noForeignBegin rejects a duplicated begin inside the region.
func noForeignBegin(lines []string, begin string) error {
	for _, line := range lines {
		if strings.TrimSpace(line) == begin {
			return fmt.Errorf("marker block %q begins again inside its own region — the block is malformed", begin)
		}
	}
	return nil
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
