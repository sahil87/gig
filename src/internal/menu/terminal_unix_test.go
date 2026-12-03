//go:build unix

package menu

import (
	"bufio"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/creack/pty"
	"github.com/sahil87/gig/internal/render"
)

func TestTerminalRestoresAfterPanic(t *testing.T) {
	t.Setenv("TERM", "xterm")
	master, slave, err := pty.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer master.Close()
	defer slave.Close()
	if err := pty.Setsize(slave, &pty.Winsize{Cols: 80, Rows: 24}); err != nil {
		t.Fatal(err)
	}
	mode := func(f *os.File) string {
		cmd := exec.Command("stty", "-g")
		cmd.Stdin = f
		data, err := cmd.Output()
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	before := mode(slave)
	tty := OpenTerminal(slave, slave, slave, 2)
	if tty == nil {
		t.Fatal("PTY was rejected")
	}
	scanner := bufio.NewScanner(master)
	feed := make(chan error, 1)
	go func() {
		for scanner.Scan() {
			if strings.Contains(scanner.Text(), "enter start") {
				_, err := master.WriteString("m")
				feed <- err
				return
			}
		}
		feed <- scanner.Err()
	}()

	done := make(chan any, 1)
	go func() {
		defer func() { done <- recover() }()
		_, _ = tty.Run(New("test", fixtureRows(), nil), Services{
			Models: func(string) ModelList { panic("model loader failed") },
		})
	}()
	select {
	case got := <-done:
		if got != "model loader failed" {
			t.Fatalf("recovered %v", got)
		}
	case <-time.After(4 * time.Second):
		t.Fatal("terminal driver did not return")
	}
	if err := <-feed; err != nil {
		t.Fatal(err)
	}
	if after := mode(slave); after != before {
		t.Errorf("terminal after panic = %q, want %q", after, before)
	}
}

func TestMenuPaintedLinesFitMinimumWidth(t *testing.T) {
	rows := fixtureRows()
	rows[0].Command.Start = []string{"agent", "--label", strings.Repeat("long argument ", 20)}
	s := New(strings.Repeat("directory", 24), rows, nil)
	for _, width := range []int{80, 100, 180} {
		for _, line := range s.Frame(width, false, nil) {
			if cells := render.DisplayWidth(line); cells > 79 {
				t.Errorf("at %d columns, painted a line %d columns wide: %q", width, cells, line)
			}
		}
	}
	s.Handle('m')
	s.SetModels(ModelList{Models: []Model{{ID: strings.Repeat("id", 32), Label: strings.Repeat("label", 32)}}})
	for _, line := range s.Frame(180, false, nil) {
		if cells := render.DisplayWidth(line); cells > 79 {
			t.Errorf("model picker painted a line %d columns wide: %q", cells, line)
		}
	}
}
