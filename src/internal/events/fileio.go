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

// maxSymlinkHops bounds symlink resolution; a chain this long is refused rather
// than guessed at.
const maxSymlinkHops = 16

// resolveWritePath follows a symlink chain to the final target, so a dotfiles
// symlink survives an install or rm and its target is the file that changes.
// A symlink whose target does not exist yet resolves to that target's path. A
// chain longer than maxSymlinkHops is an error: gig refuses to write through a
// bound it cannot resolve.
func resolveWritePath(path string) (string, error) {
	cur := path
	for range maxSymlinkHops {
		info, err := os.Lstat(cur)
		if err != nil || info.Mode()&os.ModeSymlink == 0 {
			return cur, nil
		}
		link, err := os.Readlink(cur)
		if err != nil {
			return cur, nil
		}
		if !filepath.IsAbs(link) {
			link = filepath.Join(filepath.Dir(cur), link)
		}
		cur = link
	}
	return "", fmt.Errorf("%s resolves through more than %d symlinks; refusing to write through the chain", path, maxSymlinkHops)
}

// writeConfigFile replaces path atomically, writing through a symlink and
// preserving an existing file's mode; a new file gets defaultMode. The result
// is refused when it would exceed the read cap: a config gig cannot read back
// is one gig cannot inspect or uninstall.
func writeConfigFile(path string, data []byte, defaultMode os.FileMode) error {
	if len(data) > MaxConfigSize {
		return fmt.Errorf("writing %s would make it larger than %d bytes; refusing", path, MaxConfigSize)
	}
	target, err := resolveWritePath(path)
	if err != nil {
		return err
	}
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

// pruneParent removes dir when it is a real, empty directory. A symlinked
// directory (or anything that is not a plain directory) is never unlinked:
// os.Remove on a symlink-to-directory succeeds even when the target holds the
// person's files, which would make them unreachable.
func pruneParent(path string) {
	dir := filepath.Dir(path)
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() {
		return
	}
	_ = os.Remove(dir)
}

// removeRegularFile removes the regular file at path. A symlink at path is
// never unlinked: when path is a symlink the resolved target is removed instead,
// and only when the caller has already established that the file's content is
// gig's (ownership is checked on the content read through the link).
func removeRegularFile(path string) error {
	target, err := resolveWritePath(path)
	if err != nil {
		return err
	}
	info, err := os.Lstat(target)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%s is not a regular file; refusing to remove it", target)
	}
	if err := os.Remove(target); err != nil {
		return err
	}
	// A symlink the person placed at gig's own file name is theirs: leave it.
	if target != path {
		return nil
	}
	pruneParent(path)
	return nil
}

// lockName is the advisory lock file gig keeps beside a config it edits. It is
// hidden and carries no extension the CLIs' loaders pick up.
const lockName = ".gig-events.lock"

// withConfigLock serializes gig's own read–modify–write cycles on the config
// file at path (or in the directory holding it) with an exclusive flock, so two
// concurrent gig processes cannot read the same snapshot and let the later
// rename discard the other's entries. The CLI itself is outside the lock: a
// CLI rewriting its own settings while gig holds the lock can still race, which
// is why every write is atomic and ownership-checked on content.
func withConfigLock(path string, fn func() error) error {
	dir := filepath.Dir(path)
	// A directory that does not exist yet has nothing to lock; the writer
	// creates it. This also keeps --dry-run from creating anything.
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return fn()
	}
	f, err := os.OpenFile(filepath.Join(dir, lockName), os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		// Without a lock file gig still writes atomically; carry on.
		return fn()
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		return fn()
	}
	defer syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	return fn()
}
