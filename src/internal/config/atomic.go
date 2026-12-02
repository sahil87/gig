package config

import (
	"os"
	"path/filepath"
)

const (
	dirMode  = 0o755
	fileMode = 0o644
	tempGlob = ".gig-tmp-*"
)

// AtomicWrite replaces path with data: it writes a temp file in the same
// directory and renames it over the target, so a reader never sees a partial
// file and a failed write leaves the old one untouched. Missing directories
// are created.
func AtomicWrite(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, dirMode); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, tempGlob)
	if err != nil {
		return err
	}
	name := tmp.Name()
	if err := writeAndClose(tmp, data); err != nil {
		os.Remove(name)
		return err
	}
	if err := os.Rename(name, path); err != nil {
		os.Remove(name)
		return err
	}
	return nil
}

func writeAndClose(f *os.File, data []byte) error {
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := f.Chmod(fileMode); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
