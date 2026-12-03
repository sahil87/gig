package config

import (
	"errors"
	"os"
)

// ReadOptionalDir treats a missing user directory as empty and returns other
// read errors for callers that report them.
func ReadOptionalDir(path string) ([]os.DirEntry, error) {
	files, err := os.ReadDir(path)
	if PathAbsent(path, err) {
		return nil, nil
	}
	return files, err
}

// PathAbsent checks whether err came from a missing path or from following
// a link whose target is missing. The directory entry itself must be absent.
func PathAbsent(path string, err error) bool {
	if !errors.Is(err, os.ErrNotExist) {
		return false
	}
	_, err = os.Lstat(path)
	return errors.Is(err, os.ErrNotExist)
}
