//go:build unix

// Package proc holds what gig's child-process runners (agents in launch, hooks
// in hooks, model discovery in models) share.
package proc

import (
	"os"
	"os/exec"
	"syscall"
)

// signalExitBase is added to a signal number for the exit status of a process
// the signal killed, as shells do.
const signalExitBase = 128

// ExitStatus is the exit status of a finished process: its exit code, or 128
// plus the signal number when a signal killed it.
func ExitStatus(state *os.ProcessState) int {
	if ws, ok := state.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
		return SignalExitStatus(ws.Signal())
	}
	return state.ExitCode()
}

// SignalExitStatus gives the shell exit status for a signal.
func SignalExitStatus(sig syscall.Signal) int { return signalExitBase + int(sig) }

// Isolate starts cmd in its own process group and, when its context ends,
// kills that whole group, so a child's children die with it instead of holding
// its stdout open. cmd must come from exec.CommandContext.
func Isolate(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
}
