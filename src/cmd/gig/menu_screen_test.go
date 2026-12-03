//go:build unix

package main

import (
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
	screen.widen(wide)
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
	if got := string(screen.lines[0].text); got != marker {
		t.Errorf("marker after resize and quit = %q, want %q", got, marker)
	}
	for _, line := range screen.lines {
		if strings.Contains(string(line.text), "enter start") {
			t.Error("menu still visible after quit")
		}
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
		case 'K':
			s.line().text = nil
			s.line().continuation = false
		}
		return sequence[i+1:]
	}
	return ""
}

func (s *menuScreen) widen(width int) {
	lines := make([]menuScreenLine, 0, len(s.lines))
	row := 0
	for i, line := range s.lines {
		if line.continuation {
			previous := &lines[len(lines)-1]
			previous.text = append(previous.text, line.text...)
		} else {
			lines = append(lines, line)
		}
		if i == s.row {
			row = len(lines) - 1
		}
	}
	s.width, s.lines, s.row = width, lines, row
}
