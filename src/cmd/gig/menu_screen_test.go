//go:build unix

package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/charmbracelet/x/vt"
	"github.com/creack/pty"
)

// terminalMarkers puts text below the prompt line and moves back above it, as
// a shell may do after a cursor-positioning command.
func terminalMarkers(above, below string, row int) string {
	return fmt.Sprintf("\x1b[%d;1H%s\x1b[1;1H%s\n", row, below, above)
}

func TestMenuKeepsTheNormalScreen(t *testing.T) {
	const (
		above = "preceding shell output"
		below = "following shell output"
	)
	for _, tc := range []struct {
		name   string
		prefix string
	}{
		{"markers above and below", terminalMarkers(above, below, 20)},
		{"unterminated output", "output without a newline"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// The title shows the working directory, clipped to the window.
			dir := strings.Repeat("d", 110)
			o := opts{home: t.TempDir(), dir: filepath.Join(t.TempDir(), dir)}
			mkdir(t, o.dir)
			want := runEnv(t, o)
			start, wide := pty.Winsize{Cols: 100, Rows: 30}, pty.Winsize{Cols: 120, Rows: 30}
			p := startMenuWithPrefix(t, o, start, -1, tc.prefix)
			p.opened(t)
			p.input.Keys(t, "j")
			p.input.Show(t, "typed    gig orchestrator")

			// A resize within the eligible range repaints at the new width.
			p.input.Resize(t, wide.Cols, wide.Rows)
			if err := p.cmd.Process.Signal(syscall.SIGWINCH); err != nil {
				t.Fatal(err)
			}
			p.input.Show(t, " gig · "+dir)
			p.input.Keys(t, "q")
			if got := p.wait().exit; got != 0 {
				t.Fatalf("exit = %d", got)
			}
			p.output.See(t, want.stdout)
			p.input.See(t, wantBareRosterHint)
			if got := p.output.Text(); got != want.stdout {
				t.Errorf("stdout = %q, want only the roster %q", got, want.stdout)
			}
			p.bracketed(t, wantBareRosterHint)

			// The normal screen is the one gig started on, plus the hint.
			reference := vt.NewEmulator(int(start.Cols), int(start.Rows))
			defer reference.Close()
			_, _ = reference.WriteString(strings.ReplaceAll(tc.prefix, "\n", "\r\n"))
			reference.Resize(int(wide.Cols), int(wide.Rows))
			_, _ = reference.WriteString(strings.ReplaceAll(wantBareRosterHint, "\n", "\r\n"))
			if got, want := p.input.Screen(), reference.String(); got != want {
				t.Errorf("normal screen after the menu:\n%s\nwant:\n%s", got, want)
			}
			p.restored(t)
		})
	}
}
