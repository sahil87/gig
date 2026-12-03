//go:build unix

package main

import (
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/creack/pty"
)

func TestMenuKeepsUnterminatedTerminalOutput(t *testing.T) {
	const prefix = "output without a newline"
	p := startMenuWithPrefix(t, opts{}, menuWindow, -1, prefix)
	p.input.see(t, "enter start")
	assertOriginalScreenLine(t, p, prefix)

	p.input.keys(t, "j")
	p.input.see(t, "typed    gig orchestrator")
	assertOriginalScreenLine(t, p, prefix)

	p.input.keys(t, "q")
	if code := p.wait().exit; code != 0 {
		t.Fatalf("quit exit = %d", code)
	}
	p.input.see(t, wantBareRosterHint)
	assertOriginalScreenLine(t, p, prefix)
}

func assertOriginalScreenLine(t *testing.T, p *menuProcess, want string) {
	t.Helper()
	screen := &menuScreen{width: int(menuWindow.Cols), height: int(menuWindow.Rows)}
	screen.write(p.input.text())
	if got := string(screen.lines[0].text); got != want {
		t.Errorf("first screen line = %q, want %q", got, want)
	}
}

func TestMenuPreservesScreenAboveWrappedCommandOnResize(t *testing.T) {
	const marker = "preceding shell output"
	role, preset := strings.Repeat("r", 60), strings.Repeat("z", 60)
	o := opts{home: t.TempDir()}
	writeRoles(t, o.home, "tool", "roles: {"+role+": {}}\n")
	writePreset(t, o.home, preset, "extends: codex\n")

	p := startMenuWithPrefix(t, o, menuWindow, -1, marker+"\n")
	p.input.see(t, "enter start")
	p.input.keys(t, "6h")
	p.input.see(t, "typed    gig "+role)
	p.input.see(t, "model_reasoning_effort")
	old := p.input.text()
	screen := &menuScreen{width: int(menuWindow.Cols), height: int(menuWindow.Rows)}
	screen.write(old)
	if got := string(screen.lines[0].text); got != marker {
		t.Fatalf("marker changed before resize: %q", got)
	}

	const wide = 180
	screen.resize(wide, int(menuWindow.Rows), true)
	if err := pty.Setsize(p.input.slave, &pty.Winsize{Cols: wide, Rows: menuWindow.Rows}); err != nil {
		t.Fatal(err)
	}
	if err := p.cmd.Process.Signal(syscall.SIGWINCH); err != nil {
		t.Fatal(err)
	}
	waitForMenuPaints(t, p, strings.Count(old, frameFooter)+1)
	redrawn := p.input.text()
	screen.write(redrawn[len(old):])
	if got := string(screen.lines[0].text); got != marker {
		t.Errorf("marker after resize = %q, want %q", got, marker)
	}

	p.input.keys(t, "q")
	if code := p.wait().exit; code != 0 {
		t.Fatalf("quit exit = %d", code)
	}
	p.input.see(t, wantBareRosterHint)
	screen.write(p.input.text()[len(redrawn):])
	screen.assertClosed(t, marker)
}

const frameFooter = "enter start   q quit\n"

func waitForMenuPaints(t *testing.T, p *menuProcess, count int) {
	t.Helper()
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		if strings.Count(p.input.text(), frameFooter) >= count {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("want %d completed menu frames, got %q", count, p.input.text())
}

func TestMenuPreservesTextBelowMenu(t *testing.T) {
	const width, height = 100, 36
	const marker = "preceding shell output"
	const below = "following shell output"
	prefix := terminalMarkers(marker, below, 31)
	p := startMenuWithPrefix(t, opts{}, pty.Winsize{Cols: width, Rows: height}, -1, prefix)
	waitForMenuPaints(t, p, 1)
	p.input.keys(t, "j")
	waitForMenuPaints(t, p, 2)
	drawn := p.input.text()
	screen := &menuScreen{width: width, height: height}
	screen.write(drawn)
	screen.assertMarkers(t, marker, below)
	p.input.keys(t, "q")
	if got := p.wait().exit; got != 0 {
		t.Fatalf("exit = %d", got)
	}
	p.input.see(t, wantBareRosterHint)
	screen.write(p.input.text()[len(drawn):])
	screen.assertClosed(t, marker, below)
}

// Put text below the menu and move back above it, as a shell may do after a
// cursor-positioning command. A zero row places only the preceding marker.
func terminalMarkers(above, below string, row int) string {
	if row == 0 {
		return above + "\n"
	}
	return fmt.Sprintf("\x1b[%d;1H%s\x1b[1;1H%s\n", row, below, above)
}

func TestMenuPreservesScreenOnNarrowing(t *testing.T) {
	for _, tc := range []struct {
		name   string
		width  uint16
		height uint16
		redraw bool
	}{
		{"minimum height", 80, 18, true},
		{"quit before redraw", 80, 24, false},
		{"redraw then quit", 80, 24, true},
		{"fall back to roster", 36, 24, false},
	} {
		for _, reflow := range []bool{true, false} {
			mode := "truncate"
			if reflow {
				mode = "reflow"
			}
			t.Run(tc.name+"/"+mode, func(t *testing.T) {
				checkNarrowedMenu(t, tc.width, tc.height, tc.redraw, reflow)
			})
		}
	}
}

func checkNarrowedMenu(t *testing.T, width, height uint16, redraw, reflow bool) {
	t.Helper()
	const initialWidth = 100
	const above = "preceding shell output"
	const below = "following shell output"
	f := newFake(t)
	recordMenuStart(t, f, "claude")
	dir := filepath.Join(f.dir, "long-working-directory")
	mkdir(t, dir)
	o := f.opts()
	o.dir = dir
	belowRow := 0
	if height > 18 {
		belowRow = int(height) - 2
	}
	prefix := terminalMarkers(above, below, belowRow)
	p := startMenuWithPrefix(t, o, pty.Winsize{Cols: initialWidth, Rows: height}, -1, prefix)
	waitForMenuPaints(t, p, 1)
	before := p.input.text()
	screen := &menuScreen{width: initialWidth, height: int(height)}
	screen.write(before)
	markers := []string{above}
	if belowRow > 0 {
		markers = append(markers, below)
	}
	screen.assertMarkers(t, markers...)

	screen.resize(int(width), int(height), reflow)
	if err := pty.Setsize(p.input.slave, &pty.Winsize{Cols: width, Rows: height}); err != nil {
		t.Fatal(err)
	}
	if width < 80 {
		// Exercise the fallback by sending Enter before a resize signal.
		p.input.keys(t, "\r")
	} else {
		if redraw {
			p.input.keys(t, "j")
			waitForMenuPaints(t, p, 2)
			after := p.input.text()
			screen.write(after[len(before):])
			screen.assertMarkers(t, markers...)
			before = after
		}
		p.input.keys(t, "q")
	}
	if got := p.wait().exit; got != 0 {
		t.Fatalf("exit = %d", got)
	}
	if f.ran() {
		t.Fatalf("resize and key launched the agent with argv %q", f.argv())
	}
	p.output.see(t, "ROLE")
	p.input.see(t, wantBareRosterHint)
	screen.write(p.input.text()[len(before):])
	if width < 80 {
		screen.assertMarkers(t, markers...)
	} else {
		screen.assertClosed(t, markers...)
	}
	p.restored(t)
}

func (s *menuScreen) occupied() []string {
	var lines []string
	for _, rows := range [][]menuScreenLine{s.history, s.lines} {
		for _, line := range rows {
			if text := strings.TrimRight(string(line.text), " "); text != "" {
				lines = append(lines, text)
			}
		}
	}
	return lines
}

func (s *menuScreen) assertMarkers(t *testing.T, markers ...string) {
	t.Helper()
	for _, marker := range markers {
		if !slices.Contains(s.occupied(), marker) {
			t.Errorf("marker %q missing from terminal: %q", marker, s.occupied())
		}
	}
}

func (s *menuScreen) assertClosed(t *testing.T, markers ...string) {
	t.Helper()
	want := &menuScreen{width: s.width, height: s.height}
	want.write(markers[0] + "\n" + wantBareRosterHint)
	for _, marker := range markers[1:] {
		want.lines = append(want.lines, menuScreenLine{text: []rune(marker)})
	}
	if got := s.occupied(); !slices.Equal(got, want.occupied()) {
		t.Errorf("screen and history after exit = %q, want %q", got, want.occupied())
	}
}

// menuScreen models the viewport and scrollback for the terminal sequences
// used by the PTY tests. Each fixture rune occupies one cell.
type menuScreen struct {
	width, height int
	row, col      int
	lines         []menuScreenLine
	history       []menuScreenLine
}

type menuScreenLine struct {
	text         []rune
	continuation bool // soft-wrapped from the preceding display line
}

func (s *menuScreen) line() *menuScreenLine {
	for len(s.lines) <= s.row {
		s.lines = append(s.lines, menuScreenLine{})
	}
	return &s.lines[s.row]
}

func (s *menuScreen) nextLine() {
	s.row, s.col = s.row+1, 0
	if s.row == s.height {
		s.history = append(s.history, s.lines[0])
		s.lines = s.lines[1:]
		s.row--
	}
	s.line()
}

func (s *menuScreen) write(output string) {
	for output != "" {
		switch output[0] {
		case '\r':
			s.col = 0
		case '\n':
			s.nextLine()
		case '\x1b':
			output = s.control(output[2:])
			continue
		default:
			r, n := utf8.DecodeRuneInString(output)
			if s.col == s.width {
				s.nextLine()
				s.line().continuation = true
			}
			line := s.line()
			for len(line.text) <= s.col {
				line.text = append(line.text, ' ')
			}
			line.text[s.col] = r
			s.col++
			output = output[n:]
			continue
		}
		output = output[1:]
	}
}

func (s *menuScreen) control(sequence string) string {
	for i, b := range sequence {
		if b < '@' || b > '~' {
			continue
		}
		n, _ := strconv.Atoi(sequence[:i])
		switch b {
		case 'A':
			s.row = max(0, s.row-max(1, n))
		case 'B':
			s.row = min(s.height-1, s.row+max(1, n))
		case 'C':
			s.col = min(s.width-1, s.col+max(1, n))
		case 'H':
			row, col, _ := strings.Cut(sequence[:i], ";")
			y, _ := strconv.Atoi(row)
			x, _ := strconv.Atoi(col)
			s.row, s.col = max(0, y-1), max(0, x-1)
		case 'K':
			s.line().text = nil
			s.line().continuation = false
		case 'J':
			line := s.line()
			line.text = line.text[:min(s.col, len(line.text))]
			clear(s.lines[s.row+1:])
		}
		return sequence[i+1:]
	}
	return ""
}

// resize models terminals that reflow logical lines and terminals that
// truncate existing physical lines. Reflow carries the cursor's text position.
func (s *menuScreen) resize(width, height int, reflow bool) {
	if !reflow {
		for i := range s.lines {
			line := &s.lines[i]
			line.text = line.text[:min(width, len(line.text))]
		}
		s.setViewport(width, height, s.lines, s.row, min(width, s.col))
		return
	}

	next := &menuScreen{width: width, height: max(1, len(s.lines)*s.width)}
	var cursorRow, cursorCol int
	for first := 0; first < len(s.lines); {
		end := first + 1
		logical := slices.Clone(s.lines[first].text)
		offset := s.col
		for end < len(s.lines) && s.lines[end].continuation {
			if end <= s.row {
				offset += len(s.lines[end-1].text)
			}
			logical = append(logical, s.lines[end].text...)
			end++
		}
		startRow := next.row
		next.write(string(logical))
		if s.row >= first && s.row < end {
			cursorRow = min(next.row, startRow+offset/width)
			cursorCol = min(width, offset-(cursorRow-startRow)*width)
		}
		if end < len(s.lines) {
			next.write("\n")
		}
		first = end
	}
	s.setViewport(width, height, next.lines, cursorRow, cursorCol)
}

func (s *menuScreen) setViewport(width, height int, lines []menuScreenLine, row, col int) {
	overflow := max(0, len(lines)-height)
	s.history = append(s.history, lines[:overflow]...)
	s.width, s.height = width, height
	s.lines = lines[overflow:]
	s.row, s.col = max(0, row-overflow), col
}
