//go:build unix

package menu

import (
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
		{"in a model lookup", "m", Services{Models: func(string) ModelList { panic("model loader failed") }}},
		{"in a tab lookup", "l", Services{Tab: func(string) ([]Row, error) { panic("tab loader failed") }}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tt := openTestTerminal(t)
			before := tt.mode(t)
			tty := OpenTerminal(tt.slave, tt.slave, tt.slave, 2)
			if tty == nil {
				t.Fatal("PTY was rejected")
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
