package events

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/sahil87/gig/internal/clis"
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

// configExists reports whether the config a path names exists, following the
// configured path through real symlinks and independent of the write resolver:
// a file past the read cap, or one gig may not open, is still found. A chain
// that cannot be resolved (a loop, or one past the hop bound) is not found, and
// the resolution error is returned so the caller can report it.
func configExists(path string) (bool, error) {
	_, found, err := resolveConfig(path)
	return found, err
}

// resolveConfig resolves a configured events path to its physical target before
// anything reads it, so R9a's refusal — a `..` in the configured path or in a
// symlink target met while resolving it — happens before the file is opened or
// read (a refused config is never even touched, so its access time never
// moves). found reports whether the resolved target exists; a resolution error
// is returned for the caller to report instead of reading. Read-only snapshots
// resolve once and then read the returned target, so the report describes the
// same file a write would edit.
func resolveConfig(path string) (target string, found bool, err error) {
	target, err = resolveWritePath(path)
	if err != nil {
		return "", false, err
	}
	_, statErr := os.Lstat(target)
	switch {
	case statErr == nil:
		return target, true, nil
	case errors.Is(statErr, os.ErrNotExist):
		return target, false, nil
	default:
		return "", false, statErr
	}
}

// maxSymlinkHops bounds symlink resolution; a chain this long is refused rather
// than guessed at.
const maxSymlinkHops = 16

// resolvePath resolves path component by component, following symlinks without
// lexically cleaning the path first. A `..` is never interpreted: an events path
// cannot contain one (EventPath refuses one), and a symlink target that contains
// one is refused here, exactly as EventPath refuses a configured `..` — after a
// symlinked component the kernel's reading of `..` and a lexical collapse can
// name different files, so gig does not guess. A component that does not exist
// yet (and everything below it) is appended after the last resolvable ancestor,
// so a dangling symlink resolves to its future target. A chain longer than
// maxSymlinkHops is an error.
func resolvePath(path string) (string, error) {
	if slices.Contains(pathComponents(path), "..") {
		return "", &DotDotPathError{Path: path}
	}
	var comps []string
	if filepath.IsAbs(path) {
		comps = pathComponents(path)
	} else {
		wd, err := os.Getwd()
		if err != nil {
			return "", err
		}
		comps = append(pathComponents(wd), pathComponents(path)...)
	}
	resolved := string(filepath.Separator)
	hops := 0
	for i := 0; i < len(comps); i++ {
		c := comps[i]
		switch c {
		case "", ".":
			continue
		case "..":
			// Unreachable: a `..` is refused above and in every symlink target.
			// Never collapse it onto a parent component anyway.
			return "", &DotDotPathError{Path: path}
		}
		next := filepath.Join(resolved, c)
		info, err := os.Lstat(next)
		if err != nil {
			// Nothing below a missing component can exist, so the remainder is
			// appended without further link resolution.
			for _, rest := range comps[i:] {
				switch rest {
				case "", ".":
				case "..":
					return "", &DotDotPathError{Path: path}
				default:
					resolved = filepath.Join(resolved, rest)
				}
			}
			return resolved, nil
		}
		if info.Mode()&os.ModeSymlink == 0 {
			// Every intermediate component must be a directory. The kernel
			// refuses `file/..`, `file/sub` and `file/.` with ENOTDIR, while a
			// lexical collapse would name another, possibly existing file; the
			// read and the write must never address two different targets. A
			// regular file (or other non-directory) followed by more components
			// is therefore a refusal. The final component is the config itself.
			if i+1 < len(comps) && !info.IsDir() {
				return "", fmt.Errorf("%s: %q is not a directory but is followed by more path components; refusing the path", path, c)
			}
			resolved = next
			continue
		}
		hops++
		if hops > maxSymlinkHops {
			return "", fmt.Errorf("%s resolves through more than %d symlinks; refusing to write through the chain", path, maxSymlinkHops)
		}
		link, err := os.Readlink(next)
		if err != nil {
			return "", fmt.Errorf("cannot read the symlink %s: %w", next, err)
		}
		linkComps := pathComponents(link)
		if slices.Contains(linkComps, "..") {
			// The same R9a rule as a configured `..` path: a link target that
			// backs out of its directory is refused, never followed.
			return "", &DotDotPathError{Path: path, LinkTarget: next}
		}
		if filepath.IsAbs(link) {
			resolved = string(filepath.Separator)
		}
		// Re-read the link's components from the current (physical) directory.
		comps = append(linkComps, comps[i+1:]...)
		i = -1
	}
	return resolved, nil
}

// pathComponents splits p on the separator, ignoring a leading slash.
func pathComponents(p string) []string {
	p = filepath.ToSlash(p)
	p = strings.TrimPrefix(p, "/")
	if p == "" {
		return nil
	}
	return strings.Split(p, "/")
}

// resolveWritePath follows a symlink chain to the final target, so a dotfiles
// symlink survives an install or rm and its target is the file that changes.
// A symlink whose target does not exist yet resolves to that target's path. A
// chain longer than maxSymlinkHops is an error: gig refuses to write through a
// bound it cannot resolve.
func resolveWritePath(path string) (string, error) {
	return resolvePath(path)
}

// resolvedEventDir is a definition's events directory (the directory a
// whole-file installer writes its own file into) resolved physically. Every
// surface builds its file path from it, so install, rm, conflict detection and
// status share one filesystem identity even when the configured route passes
// through a symlinked directory.
func resolvedEventDir(def *clis.Definition) (string, error) {
	dir, err := EventPath(def)
	if err != nil {
		return "", err
	}
	return resolveWritePath(dir)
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

// pruneParent removes the directory the removed file actually lived in
// (removedParent), and only when the configured route to it (configuredDir) is a
// real, non-symlink directory that is now empty. The path handed to os.Remove is
// the file's actual parent, never one derived lexically from the configured
// path; a symlinked configured directory is never unlinked, so the person's link
// can never be left dangling (os.Remove on a symlink-to-directory would remove
// the target's contents' directory even when the target holds their files).
func pruneParent(removedParent, configuredDir string) {
	if removedParent == "" || removedParent == string(filepath.Separator) {
		return
	}
	info, err := os.Lstat(configuredDir)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return
	}
	// Only prune when the configured route names the directory the file lived in.
	id, err := configIdentity(configuredDir)
	if err != nil || filepath.Clean(id) != filepath.Clean(removedParent) {
		return
	}
	_ = os.Remove(removedParent)
}

// hookDirEntries inspects the directory a whole-file installer keeps its files
// in. found reports whether the directory exists; problem is set when it is
// missing (absent, not an error), unreadable, or not a directory at all. The
// entries are the directory's contents when found.
func hookDirEntries(dir string) (entries []os.DirEntry, found bool, problem string) {
	info, err := os.Stat(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, false, ""
		}
		return nil, false, fmt.Sprintf("%s: %v", dir, err)
	}
	if !info.IsDir() {
		return nil, false, fmt.Sprintf("%s is not a directory", dir)
	}
	entries, err = os.ReadDir(dir)
	if err != nil {
		return nil, false, err.Error()
	}
	return entries, true, ""
}

// removeRegularFile removes the regular file at path. A symlink at path is
// never unlinked: when path is a symlink the resolved target is removed instead,
// and only when the caller has already established that the file's content is
// gig's (ownership is checked on the content read through the link). Pruning a
// now-empty parent is the caller's decision (see withConfigAt), because the
// directory to prune is the configured one, not the resolved target's.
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
	return os.Remove(target)
}

// configIdentity is the filesystem identity of a config path: the real path of
// its nearest existing ancestor (symlinks resolved) joined with the components
// that do not exist yet. Two routes to one file — a real directory and a
// symlinked one — therefore yield one identity even while the file itself is
// missing, so the shared-path conflict check and the advisory lock agree. A
// dangling symlink is followed to its target, so a link and the target it is
// waiting for are one identity too. A `..` in the path or a symlink target is a
// refusal on every surface, so it is returned rather than hidden; any other
// unresolvable chain falls back to the path as given rather than failing a
// read-only report.
func configIdentity(path string) (string, error) {
	resolved, err := resolvePath(path)
	if err != nil {
		var dd *DotDotPathError
		if errors.As(err, &dd) {
			return "", err
		}
		return path, nil
	}
	return resolved, nil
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

// withConfigLock runs fn holding an exclusive flock keyed on the filesystem
// identity of path — even when the file or its directory does not exist yet, so
// two first-time installers cannot read the same empty config and let the later
// rename discard the other's entries (and a real and a symlinked route to one
// file share one lock). The CLI itself is outside the lock: a CLI rewriting its
// own settings while gig holds the lock can still race, which is why every
// write is atomic and ownership is decided on content. A lock that cannot be
// taken is a refusal — gig never edits unlocked. Callers skip the lock entirely
// for --dry-run, which writes nothing.
func withConfigLock(path string, fn func() error) error {
	target, err := configIdentity(path)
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

// withConfig runs one installer edit of path through the single path every
// installer takes, so the dry-run-versus-locked-edit decision lives in one
// place. edit receives the file's current body (empty when missing) and its
// existence, and returns the body to write — or nil to remove the file. A
// real edit re-reads the file under gig's lock and replaces it atomically; a
// dry-run computes the same result without writing or locking. changed reports
// whether the resulting file differs from what was there (a dry-run reports the
// change it would make).
func withConfig(path string, dryRun bool, defaultMode os.FileMode, edit func(cur []byte, exists bool) (next []byte, err error)) (changed bool, err error) {
	return withConfigAt(path, "", dryRun, defaultMode, edit)
}

// withConfigAt is withConfig with pruneAt naming the CONFIGURED file path whose
// directory may be pruned when the edit removes the file. Whole-file installers
// build their file path from the physically resolved directory; the prune
// compares the file's actual parent with the configured route, so it never
// removes a symlink's target and leaves the person's configured link dangling.
func withConfigAt(path, pruneAt string, dryRun bool, defaultMode os.FileMode, edit func(cur []byte, exists bool) (next []byte, err error)) (changed bool, err error) {
	run := func() error {
		// Resolve the path once, then read and write that same physical target:
		// the kernel's read through a symlink (or a `..`) and gig's write must
		// never address two different files.
		target, err := resolveWritePath(path)
		if err != nil {
			return err
		}
		cur, exists, err := readConfig(target)
		if err != nil {
			return err
		}
		next, err := edit([]byte(cur), exists)
		if err != nil {
			return err
		}
		if next == nil {
			changed = exists
			if !exists {
				return nil
			}
			// The same deterministic path checks a real removal runs — the hop
			// bound and a regular-file target — so a preview refuses what the live
			// command would refuse instead of promising the removal.
			if info, lerr := os.Lstat(target); lerr == nil && !info.Mode().IsRegular() {
				return fmt.Errorf("%s is not a regular file; refusing to remove it", target)
			}
			if dryRun {
				return nil
			}
			if err := removeRegularFile(path); err != nil {
				return err
			}
			// A symlink the person placed at gig's own file name is theirs:
			// leave it and its directory alone. Otherwise prune the directory the
			// removed file actually lived in, never one derived lexically from
			// the configured path, so a symlinked directory is never unlinked.
			if target == path && pruneAt != "" {
				pruneParent(filepath.Dir(target), filepath.Dir(pruneAt))
			}
			return nil
		}
		// An unchanged result is a no-op: bytes equal to the original, and a
		// missing file that stays missing (an empty body) is never created.
		if string(next) == cur && (exists || len(next) == 0) {
			changed = false
			return nil
		}
		changed = true
		if err := refuseOversize(path, next); err != nil {
			return err
		}
		if dryRun {
			return nil
		}
		return writeConfigFile(target, next, defaultMode)
	}
	if dryRun {
		err = run()
	} else {
		err = withConfigLock(path, run)
	}
	return changed, err
}
