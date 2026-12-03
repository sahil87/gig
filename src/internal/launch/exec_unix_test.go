//go:build unix

package launch

import (
	"bytes"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
	"testing/iotest"
)

func openDevice(t *testing.T, path string) *os.File {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	return f
}

func TestIsTerminal(t *testing.T) {
	pipe, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer pipe.Close()
	defer writer.Close()
	file, err := os.CreateTemp(t.TempDir(), "stdin")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	closed := openDevice(t, os.DevNull)
	if err := closed.Close(); err != nil {
		t.Fatal(err)
	}

	// /dev/zero is a non-null character device and exercises the mode rule.
	for _, tc := range []struct {
		name string
		in   io.Reader
		want bool
	}{
		{"pipe", pipe, false},
		{"file", file, false},
		{"null device", openDevice(t, os.DevNull), false},
		{"non-file reader", strings.NewReader(""), false},
		{"closed file", closed, false},
		{"non-null character device", openDevice(t, "/dev/zero"), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := isTerminal(tc.in); got != tc.want {
				t.Errorf("isTerminal = %t, want %t", got, tc.want)
			}
		})
	}
}

func prepareShellRun(t *testing.T, mode, script string) *Launch {
	t.Helper()
	d := decision(mode, nil)
	d.Command.Run = []string{"/bin/sh", "-c", script, "fake-agent"}
	l, err := Prepare(d, Run, []string{"--extra"}, []string{"HOME=" + t.TempDir(), "PATH=/usr/bin:/bin"})
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func TestRun_StdinHint(t *testing.T) {
	const hint = "reading the prompt from stdin; end with Ctrl-D\n"
	const agentStderr = "agent stderr\n"
	given := "given prompt"
	device := openDevice(t, "/dev/zero")
	for _, tc := range []struct {
		name       string
		input      io.Reader
		prompt     *string
		wantStderr string
	}{
		{"terminal", device, nil, hint + agentStderr},
		{"given prompt", device, &given, agentStderr},
		{"redirected stdin", strings.NewReader("piped prompt"), nil, agentStderr},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// The child keeps stdin attached and has no need to read from it.
			l := prepareShellRun(t, "stdin", `echo 'agent stderr' >&2`)
			l.Prompt = tc.prompt
			var stdout, stderr bytes.Buffer
			code, err := l.Run(tc.input, &stdout, &stderr)
			if err != nil || code != 0 || stdout.Len() != 0 || stderr.String() != tc.wantStderr {
				t.Errorf("Run = (%d, %v), stdout %q, stderr %q; want success, empty stdout, stderr %q", code, err, stdout.String(), stderr.String(), tc.wantStderr)
			}
		})
	}
}

func TestRun_DeliversGivenPrompt(t *testing.T) {
	for _, tc := range []struct{ mode, wantStdout string }{
		{"stdin", "[--extra]a\nb\n\n"},
		{"argument", "[--extra][a\nb\n\n]"},
		{"flag:-p", "[--extra][-p][a\nb\n\n]"},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			l := prepareShellRun(t, tc.mode, `for arg; do printf '[%s]' "$arg"; done; cat`)
			prompt := "a\nb\n\n"
			l.Prompt = &prompt
			input := iotest.ErrReader(errors.New("unexpected read from gig stdin"))
			var stdout, stderr bytes.Buffer
			code, err := l.Run(input, &stdout, &stderr)
			if err != nil || code != 0 || stdout.String() != tc.wantStdout || stderr.Len() != 0 {
				t.Errorf("Run = (%d, %v), stdout %q, stderr %q; want success, stdout %q, empty stderr", code, err, stdout.String(), stderr.String(), tc.wantStdout)
			}
		})
	}
}
