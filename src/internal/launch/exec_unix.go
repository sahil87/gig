//go:build unix

package launch

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
)

// signalExitBase is added to a signal number for the exit code of a child
// the signal killed, as shells do.
const signalExitBase = 128

// forwarded are the signals gig passes on to a child it waits for.
var forwarded = []os.Signal{syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGQUIT}

// Exec replaces the gig process with the agent. It returns only when the
// replacement failed; the agent keeps gig's PID, stdio and working directory.
func (l *Launch) Exec() error {
	if err := syscall.Exec(l.Path, l.Argv, l.Env); err != nil {
		return fmt.Errorf("cannot start %q: %w", l.Argv[0], err)
	}
	return nil
}

// Run starts the agent as a child, delivers the prompt per the definition's
// prompt mode, and returns the agent's exit code once it exits (128 plus the
// signal number when a signal killed it). The error is for gig's own
// failures: reading the prompt, starting the child. The child's stdout and
// stderr are the given writers, streamed; it runs in gig's working directory.
//
// stdin mode connects stdin to the child directly. argument and flag: modes
// read all of stdin first and give the child an empty stdin.
func (l *Launch) Run(stdin io.Reader, stdout, stderr io.Writer) (int, error) {
	argv := l.Argv
	var childIn io.Reader
	if l.readsPrompt {
		data, err := io.ReadAll(stdin)
		if err != nil {
			return 0, fmt.Errorf("cannot read the prompt from stdin: %w", err)
		}
		argv = RunArgv(l.Argv, nil, l.prompt, TrimPromptNewlines(string(data)))
	} else {
		childIn = stdin
	}
	cmd := &exec.Cmd{Path: l.Path, Args: argv, Env: l.Env, Stdin: childIn, Stdout: stdout, Stderr: stderr}

	// Subscribe before starting so no signal falls in the gap. A terminal's
	// Ctrl-C also reaches the child directly; it then sees the signal twice.
	signals := make(chan os.Signal, 8)
	signal.Notify(signals, forwarded...)
	defer signal.Stop(signals)
	if err := cmd.Start(); err != nil {
		return 0, fmt.Errorf("cannot start %q: %w", l.Argv[0], err)
	}
	done := make(chan struct{})
	go forward(signals, cmd.Process, done)
	err := cmd.Wait()
	close(done)
	return exitCode(cmd, err)
}

// forward passes each received signal to the child until done is closed.
func forward(signals <-chan os.Signal, child *os.Process, done <-chan struct{}) {
	for {
		select {
		case sig := <-signals:
			_ = child.Signal(sig) // the child may have just exited
		case <-done:
			return
		}
	}
}

// exitCode turns Wait's outcome into the code gig exits with.
func exitCode(cmd *exec.Cmd, waitErr error) (int, error) {
	var exitErr *exec.ExitError
	if waitErr != nil && !errors.As(waitErr, &exitErr) {
		return 0, fmt.Errorf("waiting for %q: %w", cmd.Args[0], waitErr)
	}
	if status, ok := cmd.ProcessState.Sys().(syscall.WaitStatus); ok && status.Signaled() {
		return signalExitBase + int(status.Signal()), nil
	}
	return cmd.ProcessState.ExitCode(), nil
}
