package config

import (
	"errors"
	"os"
)

// ReadOptionalDir treats a missing user directory as empty and returns other
// read errors for callers that report them.
func ReadOptionalDir(path string) ([]os.DirEntry, error) {
	files, err := os.ReadDir(path)
	if errors.Is(err, os.ErrNotExist) {
		// ReadDir follows a symbolic link. Check the entry itself before
		// treating a missing target as an absent directory.
		if _, linkErr := os.Lstat(path); errors.Is(linkErr, os.ErrNotExist) {
			return nil, nil
		}
	}
	return files, err
}
