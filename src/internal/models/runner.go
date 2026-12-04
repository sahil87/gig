package models

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/sahil87/gig/internal/proc"
)

// pipeWaitDelay bounds how long the pipes may stay open after a process is
// killed, so nothing it left behind can hold up discovery.
const pipeWaitDelay = 100 * time.Millisecond

type runFunc func(ctx context.Context, name string, args ...string) ([]byte, error)

// runProcess runs name directly (PATH lookup, no shell) with gig's environment
// and working directory, in its own process group so the whole group dies when
// ctx ends. The error carries the process's stderr when it printed any.
func runProcess(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.WaitDelay = pipeWaitDelay
	proc.Isolate(cmd)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.Output()
	if err != nil {
		if detail := strings.TrimSpace(stderr.String()); detail != "" {
			return nil, fmt.Errorf("%w: %s", err, strings.ReplaceAll(detail, "\n", "; "))
		}
		return nil, err
	}
	return stdout, nil
}

// errStopped is the error of a discovery its lookup's owner stopped.
var errStopped = errors.New("stopped before it started")

// runBounded is env.run limited to env.timeout, and counted by env.reaper.
func runBounded(env environment, name string, args ...string) ([]byte, error) {
	if env.reaper != nil {
		if !env.reaper.Begin() {
			return nil, errStopped
		}
		defer env.reaper.End()
	}
	timeout := env.timeout
	if timeout == 0 {
		timeout = DiscoveryTimeout
	}
	parent := env.ctx
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
	stdout, err := env.run(ctx, name, args...)
	if ctx.Err() == context.DeadlineExceeded {
		return nil, fmt.Errorf("timed out after %s", timeout)
	}
	return stdout, err
}

// configPath is <value of override>/<filename> when that variable is set and
// not empty, else $HOME/<directory>/<filename>. It locates another tool's
// files, not a gig preference.
func configPath(env environment, override, directory, filename string) (string, error) {
	if override != "" {
		if value, ok := env.lookupEnv(override); ok && value != "" {
			return filepath.Join(value, filename), nil
		}
	}
	home, err := env.home()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, directory, filename), nil
}
