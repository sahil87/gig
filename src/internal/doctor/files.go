package doctor

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"syscall"

	"github.com/sahil87/gig/internal/config"
)

// Access modes for the Unix directory permission checks.
const (
	accessRead   = 4
	accessWrite  = 2
	accessSearch = 1
)

// ConfigRoot reports whether the config location can be read. rootErr is the
// error from locating it when HOME is missing.
func ConfigRoot(path string, rootErr error) Check {
	if rootErr != nil {
		return Check{"config-root", Fail, rootErr.Error()}
	}
	return directoryCheck("config-root", path, Fail, accessRead|accessSearch)
}

func modelCache() Check {
	state, err := config.StateDir()
	if err != nil {
		return Check{"model-cache", Warn, err.Error()}
	}
	return directoryCheck("model-cache", config.ModelCacheDir(state), Warn, accessWrite|accessSearch)
}

func directoryCheck(name, path string, severity Status, mode uint32) Check {
	info, err := os.Stat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return Check{name, OK, path + " (absent)"}
	case err != nil:
		return Check{name, severity, err.Error()}
	case !info.IsDir():
		return Check{name, severity, path + " is not a directory"}
	}
	if err := syscall.Access(path, mode); err != nil {
		return Check{name, severity, fmt.Sprintf("cannot access %s: %v", path, err)}
	}
	return Check{name, OK, path}
}
