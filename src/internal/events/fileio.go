package events

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"

	"github.com/sahil87/gig/internal/config"
)

// readConfig reads a tool's config file safely: a missing file is empty (a
// symlink whose target does not exist yet is missing too), and a non-regular
// file (FIFO, directory, device) is refused without blocking. The read is
// capped at MaxConfigSize.
func readConfig(path string) (body string, exists bool, err error) {
	if _, statErr := os.Lstat(path); statErr != nil {
		if errors.Is(statErr, os.ErrNotExist) {
			return "", false, nil
		}
		return "", false, statErr
	}
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", false, nil
		}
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

// refuseOversize rejects an edit whose result gig could not read back: a config
// past the read cap is one gig cannot inspect or uninstall its own hooks from.
// It applies to dry-runs as well, so a preview never promises a write the real
// install would refuse.
func refuseOversize(path string, data []byte) error {
	if len(data) > MaxConfigSize {
		return fmt.Errorf("writing %s would make it larger than %d bytes; refusing", path, MaxConfigSize)
	}
	return nil
}

// writeConfigFile replaces path atomically, writing through a symlink and
// preserving an existing file's mode; a new file gets defaultMode.
func writeConfigFile(path string, data []byte, defaultMode os.FileMode) error {
	if err := refuseOversize(path, data); err != nil {
		return err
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

// lockDir is where gig keeps the advisory locks that serialize its own edits of
// another tool's config: under gig's state home, keyed by the RESOLVED target
// path, so nothing is ever left in the CLI's own directory (a leftover file
// there would block pruning an emptied hooks directory) and two symlinks to one
// target still share one lock.
func lockDir() (string, error) {
	state, err := config.StateDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(state, "events-locks"), nil
}

// withConfigLock runs fn holding an exclusive flock keyed on the final target
// of path — even when the file or its directory does not exist yet, so two
// first-time installers cannot read the same empty config and let the later
// rename discard the other's entries. The CLI itself is outside the lock: a
// CLI rewriting its own settings while gig holds the lock can still race,
// which is why every write is atomic and ownership is decided on content. A
// lock that cannot be taken is a refusal — gig never edits unlocked. Callers
// skip the lock entirely for --dry-run, which writes nothing.
func withConfigLock(path string, fn func() error) error {
	target, err := resolveWritePath(path)
	if err != nil {
		return err
	}
	dir, err := lockDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("cannot create the events lock directory %s: %w", dir, err)
	}
	sum := sha256.Sum256([]byte(target))
	lockPath := filepath.Join(dir, fmt.Sprintf("%x.lock", sum))
	f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return fmt.Errorf("cannot open the events lock %s: %w", lockPath, err)
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		return fmt.Errorf("cannot lock %s: %w", target, err)
	}
	defer syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	return fn()
}
