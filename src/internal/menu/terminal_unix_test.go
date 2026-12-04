//go:build unix

package menu

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/vt"
	"github.com/creack/pty"
)

// testTerminal is a PTY whose output a terminal emulator draws. The emulator
// answers the program's terminal queries, as a terminal would.
type testTerminal struct {
	master, slave *os.File
	mu            sync.Mutex
	raw           strings.Builder
	screen        *vt.Emulator
}

func openTestTerminal(t *testing.T) *testTerminal {
	t.Helper()
	t.Setenv("TERM", "xterm")
	master, slave, err := pty.Open()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		slave.Close()
		master.Close()
	})
	if err := pty.Setsize(slave, &pty.Winsize{Cols: 80, Rows: 24}); err != nil {
		t.Fatal(err)
	}
	tt := &testTerminal{master: master, slave: slave, screen: vt.NewEmulator(80, 24)}
	t.Cleanup(func() { tt.screen.Close() })
	go func() { _, _ = io.Copy(master, tt.screen) }()
	go func() {
		var buf [4096]byte
		for {
			n, err := master.Read(buf[:])
			tt.mu.Lock()
			tt.raw.Write(buf[:n])
			_, _ = tt.screen.Write(buf[:n])
			tt.mu.Unlock()
			if err != nil {
				return
			}
		}
	}()
	return tt
}

func (tt *testTerminal) show(t *testing.T, want string) {
	t.Helper()
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		tt.mu.Lock()
		got := tt.screen.String()
		tt.mu.Unlock()
		if strings.Contains(got, want) {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("screen missing %q", want)
}

func (tt *testTerminal) mode(t *testing.T) string {
	t.Helper()
	cmd := exec.Command("stty", "-g")
	cmd.Stdin = tt.slave
	data, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestTerminalRestoresAfterPanic(t *testing.T) {
	for _, tc := range []struct {
		name     string
		keys     string
		services Services
	}{
		{"in a model lookup", "m", Services{Models: func(context.Context, string) ModelList { panic("model loader failed") }}},
		{"in a tab lookup", "l", Services{Tab: func(string) ([]Row, error) { panic("tab loader failed") }}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tt := openTestTerminal(t)
			before := tt.mode(t)
			tty, err := OpenTerminal(tt.slave, tt.slave, tt.slave, 2)
			if tty == nil || err != nil {
				t.Fatalf("PTY was rejected: %v", err)
			}
			done := make(chan error, 1)
			go func() {
				_, err := tty.Run(New("test", fixtureRows(), []string{"claude"}), tc.services)
				done <- err
			}()
			tt.show(t, "enter start")
			if _, err := tt.master.WriteString(tc.keys); err != nil {
				t.Fatal(err)
			}
			select {
			case err := <-done:
				if !errors.Is(err, tea.ErrProgramPanic) {
					t.Errorf("Run error = %v, want a panic", err)
				}
			case <-time.After(4 * time.Second):
				t.Fatal("the menu did not return after the panic")
			}
			if after := tt.mode(t); after != before {
				t.Errorf("terminal after panic = %q, want %q", after, before)
			}
			tt.mu.Lock()
			raw := tt.raw.String()
			altScreen := tt.screen.IsAltScreen()
			tt.mu.Unlock()
			if altScreen || !strings.Contains(raw, "\x1b[?1049l") {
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
		if err := pty.Setsize(tt.slave, &pty.Winsize{Cols: tc.cols, Rows: tc.rows}); err != nil {
			t.Fatal(err)
		}
		tty, err := OpenTerminal(tt.slave, tt.slave, tt.slave, 2)
		switch {
		case tc.want == "" && (tty == nil || err != nil):
			t.Errorf("%dx%d: rejected: %v", tc.cols, tc.rows, err)
		case tc.want != "" && (tty != nil || err == nil || err.Error() != tc.want):
			t.Errorf("%dx%d: terminal %v, error %v, want %q", tc.cols, tc.rows, tty != nil, err, tc.want)
		}
	}

	t.Run("not a terminal gets no message", func(t *testing.T) {
		tt := openTestTerminal(t)
		if err := pty.Setsize(tt.slave, &pty.Winsize{Cols: 40, Rows: 10}); err != nil {
			t.Fatal(err)
		}
		for _, env := range []string{"dumb", ""} {
			t.Setenv("TERM", env)
			if tty, err := OpenTerminal(tt.slave, tt.slave, tt.slave, 2); tty != nil || err != nil {
				t.Errorf("TERM=%q: terminal %v, error %v", env, tty != nil, err)
			}
		}
		t.Setenv("TERM", "xterm")
		if tty, err := OpenTerminal(strings.NewReader(""), tt.slave, tt.slave, 2); tty != nil || err != nil {
			t.Errorf("stdin pipe: terminal %v, error %v", tty != nil, err)
		}
	})
}
