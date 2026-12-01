//go:build unix

package hooks

import (
	"os/exec"
	"syscall"
)

// isolate starts cmd in its own process group and, when the context ends,
// kills that whole group, so a hook's children die with it instead of holding
// its stdout open.
func isolate(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
}

// exitStatus is the status to report for a finished hook: its exit code, or
// 128 plus the signal number when a signal killed it, as shells do.
func exitStatus(err *exec.ExitError) int {
	if ws, ok := err.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
		return signalExitBase + int(ws.Signal())
	}
	return err.ExitCode()
}

const signalExitBase = 128
