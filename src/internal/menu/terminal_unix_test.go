//go:build unix

package menu

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/creack/pty"

	"github.com/sahil87/gig/internal/proc"
	"github.com/sahil87/gig/internal/ptytest"
)

// openTestTerminal is an 80x24 PTY with a usable TERM.
func openTestTerminal(t *testing.T) *ptytest.Terminal {
	t.Helper()
	t.Setenv("TERM", "xterm")
	return ptytest.Open(t, pty.Winsize{Cols: 80, Rows: 24})
}

func TestTerminalRestoresAfterPanic(t *testing.T) {
	for _, tc := range []struct {
		name     string
		keys     string
		services Services
	}{
		{"in a model lookup", "m", Services{Models: func(context.Context, *proc.Reaper, string) ModelList { panic("model loader failed") }}},
		{"in a tab lookup", "l", Services{Tab: func(string) ([]Row, error) { panic("tab loader failed") }}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tt := openTestTerminal(t)
			before := tt.Mode(t)
			tty, err := OpenTerminal(tt.Slave, tt.Slave, tt.Slave, 2)
			if tty == nil || err != nil {
				t.Fatalf("PTY was rejected: %v", err)
			}
			done := make(chan error, 1)
			go func() {
				_, err := tty.Run(New("test", fixtureRows(), []string{"claude"}), tc.services)
				done <- err
			}()
			tt.Show(t, "enter start")
			tt.Keys(t, tc.keys)
			select {
			case err := <-done:
				if !errors.Is(err, tea.ErrProgramPanic) {
					t.Errorf("Run error = %v, want a panic", err)
				}
			case <-time.After(4 * time.Second):
				t.Fatal("the menu did not return after the panic")
			}
			if after := tt.Mode(t); after != before {
				t.Errorf("terminal after panic = %q, want %q", after, before)
			}
			if tt.AltScreen() || !strings.Contains(tt.Raw(), "\x1b[?1049l") {
				t.Error("the panic left the terminal on the alternate screen")
			}
		})
	}
}

func TestOpenTerminalNamesTheWindowItNeeds(t *testing.T) {
	for _, tc := range []struct {
		cols, rows uint16
		want       string
	}{
		{59, 24, "the menu needs a window of at least 60x16; this one is 59x24"},
		{80, 14, "the menu needs a window of at least 60x15; this one is 80x14"},
		{60, 15, "the menu needs a window of at least 60x16; this one is 60x15"},
		{60, 16, ""},
	} {
		tt := openTestTerminal(t)
		if err := pty.Setsize(tt.Slave, &pty.Winsize{Cols: tc.cols, Rows: tc.rows}); err != nil {
			t.Fatal(err)
		}
		tty, err := OpenTerminal(tt.Slave, tt.Slave, tt.Slave, 2)
		switch {
		case tc.want == "" && (tty == nil || err != nil):
			t.Errorf("%dx%d: rejected: %v", tc.cols, tc.rows, err)
		case tc.want != "" && (tty != nil || err == nil || err.Error() != tc.want):
			t.Errorf("%dx%d: terminal %v, error %v, want %q", tc.cols, tc.rows, tty != nil, err, tc.want)
		}
	}

	t.Run("not a terminal gets no message", func(t *testing.T) {
		tt := openTestTerminal(t)
		if err := pty.Setsize(tt.Slave, &pty.Winsize{Cols: 40, Rows: 10}); err != nil {
			t.Fatal(err)
		}
		for _, env := range []string{"dumb", ""} {
			t.Setenv("TERM", env)
			if tty, err := OpenTerminal(tt.Slave, tt.Slave, tt.Slave, 2); tty != nil || err != nil {
				t.Errorf("TERM=%q: terminal %v, error %v", env, tty != nil, err)
			}
		}
		t.Setenv("TERM", "xterm")
		if tty, err := OpenTerminal(strings.NewReader(""), tt.Slave, tt.Slave, 2); tty != nil || err != nil {
			t.Errorf("stdin pipe: terminal %v, error %v", tty != nil, err)
		}
	})
}
