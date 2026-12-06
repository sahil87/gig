package events

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"
)

// readConfig reads a tool's config file safely: a missing file is empty, and a
// non-regular file (FIFO, directory, device) is refused without blocking. The
// read is capped at MaxConfigSize.
func readConfig(path string) (body string, exists bool, err error) {
	if _, statErr := os.Lstat(path); statErr != nil {
		if errors.Is(statErr, os.ErrNotExist) {
			return "", false, nil
		}
		return "", false, statErr
	}
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return "", false, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return "", false, err
	}
	if !info.Mode().IsRegular() {
		return "", false, fmt.Errorf("%s is not a regular file", path)
	}
	data, err := io.ReadAll(io.LimitReader(f, MaxConfigSize+1))
	if err != nil {
		return "", false, err
	}
	if len(data) > MaxConfigSize {
		return "", false, fmt.Errorf("%s is larger than %d bytes", path, MaxConfigSize)
	}
	return string(data), true, nil
}

// resolveWritePath follows a symlink chain to the final target, so a dotfiles
// symlink survives an install or rm and its target is the file that changes.
// A symlink whose target does not exist yet resolves to that target's path.
func resolveWritePath(path string) string {
	cur := path
	for range 16 {
		info, err := os.Lstat(cur)
		if err != nil || info.Mode()&os.ModeSymlink == 0 {
			return cur
		}
		link, err := os.Readlink(cur)
		if err != nil {
			return cur
		}
		if !filepath.IsAbs(link) {
			link = filepath.Join(filepath.Dir(cur), link)
		}
		cur = link
	}
	return cur
}

// writeConfigFile replaces path atomically, writing through a symlink and
// preserving an existing file's mode; a new file gets defaultMode.
func writeConfigFile(path string, data []byte, defaultMode os.FileMode) error {
	target := resolveWritePath(path)
	mode := defaultMode
	if info, err := os.Stat(target); err == nil {
		mode = info.Mode().Perm()
	}
	return atomicWrite(target, data, mode)
}

func atomicWrite(path string, data []byte, mode os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".gig-events-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	cleanup := func() { os.Remove(name) }
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		cleanup()
		return err
	}
	if err := tmp.Chmod(mode); err != nil {
		tmp.Close()
		cleanup()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return err
	}
	if err := os.Rename(name, path); err != nil {
		cleanup()
		return err
	}
	return nil
}

// pruneParent removes dir when it is empty; it never removes recursively.
func pruneParent(path string) {
	_ = os.Remove(filepath.Dir(path))
}
