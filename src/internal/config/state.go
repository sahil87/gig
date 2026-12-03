package config

import (
	"errors"
	"os"
	"path/filepath"
)

// StateDir locates droppable state under an absolute $XDG_STATE_HOME or
// under $HOME/.local/state. It performs no filesystem operations.
func StateDir() (string, error) {
	if xdg := os.Getenv("XDG_STATE_HOME"); filepath.IsAbs(xdg) {
		return filepath.Join(xdg, "gig"), nil
	}
	home := os.Getenv("HOME")
	if home == "" {
		return "", errors.New("$HOME is not set; cannot locate the model cache (~/.local/state/gig)")
	}
	return filepath.Join(home, ".local", "state", "gig"), nil
}

// ModelCacheDir locates the model cache within the state directory.
func ModelCacheDir(stateDir string) string {
	return filepath.Join(stateDir, "models")
}
