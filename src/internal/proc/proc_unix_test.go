//go:build unix

package proc

import (
	"os/exec"
	"testing"
)

func TestExitStatus(t *testing.T) {
	cases := []struct {
		script string
		want   int
	}{
		{"exit 0", 0},
		{"exit 7", 7},
		{"kill -TERM $$", 128 + 15},
		{"kill -KILL $$", 128 + 9},
	}
	for _, c := range cases {
		cmd := exec.Command("/bin/sh", "-c", c.script)
		_ = cmd.Run() // a non-zero or signalled end is an error; the state is what matters
		if got := ExitStatus(cmd.ProcessState); got != c.want {
			t.Errorf("%q: ExitStatus = %d, want %d", c.script, got, c.want)
		}
	}
}
