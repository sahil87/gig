//go:build unix

// Package proc holds what gig's two child-process runners (agents in launch,
// hooks in hooks) share.
package proc

import (
	"os"
	"syscall"
)

// signalExitBase is added to a signal number for the exit status of a process
// the signal killed, as shells do.
const signalExitBase = 128

// ExitStatus is the exit status of a finished process: its exit code, or 128
// plus the signal number when a signal killed it.
func ExitStatus(state *os.ProcessState) int {
	if ws, ok := state.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
		return signalExitBase + int(ws.Signal())
	}
	return state.ExitCode()
}
