//go:build unix

// Package ptytest is the pseudo-terminal fixture of gig's terminal tests. A
// Terminal keeps the raw bytes a program writes and draws them on a terminal
// emulator of the same size, which also answers the queries a terminal
// answers. Only tests import it.
package ptytest

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/charmbracelet/x/vt"
	"github.com/creack/pty"
)

// waitLimit bounds how long See and Show wait for text.
const waitLimit = 4 * time.Second

// Terminal is one PTY. A program under test uses Slave; the test types on
// Master.
type Terminal struct {
	Master, Slave *os.File
	mu            sync.Mutex
	output        bytes.Buffer
	emulator      *vt.Emulator
}

// Open opens a PTY of the given size. Cleanup closes it.
func Open(t *testing.T, size pty.Winsize) *Terminal {
	t.Helper()
	master, slave, err := pty.Open()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		slave.Close()
		master.Close()
	})
	if err := pty.Setsize(slave, &size); err != nil {
		t.Fatal(err)
	}
	tty := &Terminal{Master: master, Slave: slave, emulator: vt.NewEmulator(int(size.Cols), int(size.Rows))}
	t.Cleanup(func() { tty.emulator.Close() })
	go func() { _, _ = io.Copy(master, tty.emulator) }()
	go func() {
		var buf [4096]byte
		for {
			n, err := master.Read(buf[:])
			tty.mu.Lock()
			tty.output.Write(buf[:n])
			_, _ = tty.emulator.Write(buf[:n])
			tty.mu.Unlock()
			if err != nil {
				return
			}
		}
	}()
	return tty
}

// Raw is everything written to the terminal, byte for byte.
func (tty *Terminal) Raw() string {
	tty.mu.Lock()
	defer tty.mu.Unlock()
	return tty.output.String()
}

// Text is Raw with CRLF line ends as LF.
func (tty *Terminal) Text() string { return strings.ReplaceAll(tty.Raw(), "\r\n", "\n") }

// Screen is what the terminal shows now: the alternate screen while a
// full-screen program is up, the normal screen otherwise.
func (tty *Terminal) Screen() string {
	tty.mu.Lock()
	defer tty.mu.Unlock()
	return tty.emulator.String()
}

// AltScreen reports whether the terminal is on its alternate screen.
func (tty *Terminal) AltScreen() bool {
	tty.mu.Lock()
	defer tty.mu.Unlock()
	return tty.emulator.IsAltScreen()
}

// See waits for text in the byte stream, for output written as plain lines.
func (tty *Terminal) See(t *testing.T, want string) {
	t.Helper()
	tty.waitFor(t, want, tty.Text)
}

// Show waits for text on the screen, for a renderer that redraws only the
// cells that change.
func (tty *Terminal) Show(t *testing.T, want string) {
	t.Helper()
	tty.waitFor(t, want, tty.Screen)
}

func (tty *Terminal) waitFor(t *testing.T, want string, read func() string) {
	t.Helper()
	deadline := time.Now().Add(waitLimit)
	for time.Now().Before(deadline) {
		if strings.Contains(read(), want) {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("terminal missing %q, got %q", want, read())
}

// Keys types data on the terminal.
func (tty *Terminal) Keys(t *testing.T, data string) {
	t.Helper()
	if _, err := tty.Master.WriteString(data); err != nil {
		t.Fatal(err)
	}
}

// Resize changes the window without notifying the program.
func (tty *Terminal) Resize(t *testing.T, cols, rows uint16) {
	t.Helper()
	if err := pty.Setsize(tty.Slave, &pty.Winsize{Cols: cols, Rows: rows}); err != nil {
		t.Fatal(err)
	}
	tty.mu.Lock()
	tty.emulator.Resize(int(cols), int(rows))
	tty.mu.Unlock()
}

// Mode is the terminal's mode as stty -g prints it.
func (tty *Terminal) Mode(t *testing.T) string {
	t.Helper()
	cmd := exec.Command("stty", "-g")
	cmd.Stdin = tty.Slave
	data, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("stty -g: %v: %s", err, data)
	}
	return strings.TrimSpace(string(data))
}
