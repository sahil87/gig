package doctor

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"syscall"

	"github.com/sahil87/gig/internal/config"
	"github.com/sahil87/gig/internal/presets"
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
		return Check{CheckConfigRoot, Fail, rootErr.Error()}
	}
	return directoryCheck(CheckConfigRoot, path, Fail, accessRead|accessSearch)
}

func modelCache() Check {
	state, err := config.StateDir()
	if err != nil {
		return Check{CheckModelCache, Warn, err.Error()}
	}
	return directoryCheck(CheckModelCache, config.ModelCacheDir(state), Warn, accessWrite|accessSearch)
}

func directoryCheck(name, path string, severity Status, mode uint32) Check {
	info, err := os.Stat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		link, linkErr := os.Lstat(path)
		if errors.Is(linkErr, fs.ErrNotExist) {
			return Check{name, OK, path + " (absent)"}
		}
		if linkErr == nil && link.Mode()&fs.ModeSymlink != 0 {
			return Check{name, severity, path + " is a dangling symbolic link"}
		}
		return Check{name, severity, err.Error()}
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

// pathAbsent distinguishes a missing entry from a link with a missing target.
func pathAbsent(err error) bool {
	var pathErr *fs.PathError
	if !errors.Is(err, fs.ErrNotExist) || !errors.As(err, &pathErr) {
		return false
	}
	_, err = os.Lstat(pathErr.Path)
	return errors.Is(err, fs.ErrNotExist)
}

func repoPathWarnings(cwd, selected string) []string {
	var warnings []string
	for path := range presets.RepoFileCandidates(cwd) {
		if path == selected {
			break
		}
		info, err := os.Stat(path)
		switch {
		case err != nil && !pathAbsent(err):
			warnings = append(warnings, err.Error())
		case err == nil && !info.Mode().IsRegular():
			warnings = append(warnings, fmt.Sprintf("skipping %s: expected a regular file", path))
		}
	}
	return warnings
}
