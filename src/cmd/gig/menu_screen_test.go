//go:build unix

package main

import (
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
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
	screen := &menuScreen{width: int(menuWindow.Cols)}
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
	screen := &menuScreen{width: int(menuWindow.Cols)}
	screen.write(old)
	if got := string(screen.lines[0].text); got != marker {
		t.Fatalf("marker changed before resize: %q", got)
	}

	const wide = 180
	screen.resize(wide, true)
	if err := pty.Setsize(p.input.slave, &pty.Winsize{Cols: wide, Rows: menuWindow.Rows}); err != nil {
		t.Fatal(err)
	}
	if err := p.cmd.Process.Signal(syscall.SIGWINCH); err != nil {
		t.Fatal(err)
	}
	p.input.see(t, "claude-codex   claude-kimi   codex  ["+preset+"]")
	p.input.see(t, "typed    gig "+role+" -p "+preset)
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

func TestMenuPreservesScreenOnNarrowing(t *testing.T) {
	const marker = "preceding shell output"
	for _, tc := range []struct {
		name   string
		width  uint16
		redraw bool
	}{
		{"quit before redraw", 80, false},
		{"fall back to roster", 36, false},
		{"redraw then quit", 80, true},
	} {
		for _, reflow := range []bool{true, false} {
			mode := "truncate"
			if reflow {
				mode = "reflow"
			}
			t.Run(tc.name+"/"+mode, func(t *testing.T) {
				checkNarrowedMenu(t, marker, tc.width, tc.redraw, reflow)
			})
		}
	}
}

func checkNarrowedMenu(t *testing.T, marker string, width uint16, redraw, reflow bool) {
	t.Helper()
	const initialWidth = 110
	const height = 40
	dir := filepath.Join(t.TempDir(), "long-working-directory")
	mkdir(t, dir)
	p := startMenuWithPrefix(t, opts{dir: dir}, pty.Winsize{Cols: initialWidth, Rows: height}, -1, marker+"\n")
	p.input.see(t, "x reset   enter start   q quit")
	before := p.input.text()
	screen := &menuScreen{width: initialWidth}
	screen.write(before)
	if screen.occupied()[0] != marker {
		t.Fatalf("marker missing before resize: %q", screen.occupied())
	}

	screen.resize(int(width), reflow)
	if err := pty.Setsize(p.input.slave, &pty.Winsize{Cols: width, Rows: height}); err != nil {
		t.Fatal(err)
	}
	if width < 80 {
		if err := p.cmd.Process.Signal(syscall.SIGWINCH); err != nil {
			t.Fatal(err)
		}
	}
	if redraw {
		// A key can cause a redraw before the resize notification arrives.
		p.input.keys(t, "j")
		p.input.see(t, "typed    gig orchestrator")
		after := p.input.text()
		screen.write(after[len(before):])
		if screen.occupied()[0] != marker {
			t.Errorf("marker missing after redraw: %q", screen.occupied())
		}
		before = after
	}
	if width >= 80 {
		p.input.keys(t, "q")
	}
	if got := p.wait().exit; got != 0 {
		t.Fatalf("exit = %d", got)
	}
	p.output.see(t, "ROLE")
	p.input.see(t, wantBareRosterHint)
	screen.write(p.input.text()[len(before):])
	screen.assertClosed(t, marker)
	p.restored(t)
}

func (s *menuScreen) occupied() []string {
	var lines []string
	for _, line := range s.lines {
		if text := strings.TrimRight(string(line.text), " "); text != "" {
			lines = append(lines, text)
		}
	}
	return lines
}

func (s *menuScreen) assertClosed(t *testing.T, marker string) {
	t.Helper()
	want := &menuScreen{width: s.width}
	want.write(marker + "\n" + wantBareRosterHint)
	if got := s.occupied(); !slices.Equal(got, want.occupied()) {
		t.Errorf("screen after exit = %q, want %q", got, want.occupied())
	}
}

// menuScreen interprets the cursor movement, clearing and auto-wrap used in
// these PTY transcripts. They fit on screen without scrolling.
type menuScreen struct {
	width, row, col int
	lines           []menuScreenLine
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

func (s *menuScreen) write(output string) {
	for output != "" {
		switch output[0] {
		case '\r':
			s.col = 0
		case '\n':
			s.row, s.col = s.row+1, 0
			s.line()
		case '\x1b':
			output = s.control(output[2:])
			continue
		default:
			r, n := utf8.DecodeRuneInString(output)
			if s.col == s.width {
				s.row, s.col = s.row+1, 0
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
			s.row += max(1, n)
		case 'C':
			s.col = min(s.width-1, s.col+max(1, n))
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
func (s *menuScreen) resize(width int, reflow bool) {
	if !reflow {
		for i := range s.lines {
			line := &s.lines[i]
			line.text = line.text[:min(width, len(line.text))]
		}
		s.width, s.col = width, min(width, s.col)
		return
	}

	next := &menuScreen{width: width}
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
	s.width, s.lines, s.row, s.col = width, next.lines, cursorRow, cursorCol
}
