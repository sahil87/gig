package events

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sahil87/gig/internal/clis"
)

// eventDef builds a minimal definition whose events path is expr and whose
// installer names reader.
func eventDef(name, expr, reader string) *clis.Definition {
	return &clis.Definition{
		Name: name,
		Events: &clis.Events{
			Installer: &clis.EventInstaller{Reader: reader},
			Path:      expr,
			Moments:   map[string][]clis.EventHook{"idle": {{Event: "Stop"}}},
		},
	}
}

// symlinkChain makes n symlinks under dir, the first pointing at target, and
// returns the last one. A path through the returned link crosses n links.
func symlinkChain(t *testing.T, dir, prefix string, n int, target string) string {
	t.Helper()
	cur := target
	for i := 1; i <= n; i++ {
		next := filepath.Join(dir, fmt.Sprintf("%s-%d", prefix, i))
		if err := os.Symlink(cur, next); err != nil {
			t.Fatal(err)
		}
		cur = next
	}
	return cur
}

// TestEventPath_RefusesDotDot: a `..` component anywhere in the expanded events
// path is refused before any file is touched. The refusal names the expanded
// path and says `..` is not allowed in an events path.
func TestEventPath_RefusesDotDot(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	def := eventDef("claude", "~/a/../b/settings.json", clis.InstallerNestedJSON)
	path, err := EventPath(def)
	if err == nil {
		t.Fatalf("EventPath = %q, want a refusal", path)
	}
	want := home + "/a/../b/settings.json"
	if path != want {
		t.Errorf("EventPath path = %q, want the expanded path %q", path, want)
	}
	if !strings.Contains(err.Error(), want) {
		t.Errorf("the refusal %q must name the expanded path %q", err, want)
	}
	if !strings.Contains(err.Error(), "not allowed in an events path") {
		t.Errorf("the refusal %q must say `..` is not allowed in an events path", err)
	}

	// A plain path without `..` still expands.
	plain := eventDef("claude", "~/a/b/settings.json", clis.InstallerNestedJSON)
	if got, err := EventPath(plain); err != nil || got != home+"/a/b/settings.json" {
		t.Errorf("EventPath = %q, %v; want %q", got, err, home+"/a/b/settings.json")
	}

	// An environment value cannot smuggle a `..` in.
	t.Setenv("DOTDOT_DIR", home+"/evil/..")
	env := eventDef("claude", "${DOTDOT_DIR:-~/a}/settings.json", clis.InstallerNestedJSON)
	if _, err := EventPath(env); err == nil {
		t.Error("an environment value containing `..` must be refused")
	}
}

// TestConfigExists_SelfReferencingLinkIsNotFound: existence follows real
// symlinks, so a settings link that points at itself is not found and its
// resolution error is returned.
func TestConfigExists_SelfReferencingLinkIsNotFound(t *testing.T) {
	link := filepath.Join(t.TempDir(), "settings.json")
	if err := os.Symlink(link, link); err != nil {
		t.Fatal(err)
	}
	found, err := configExists(link)
	if found {
		t.Error("a self-referencing settings link must not be found")
	}
	if err == nil {
		t.Error("the resolution error must be reported")
	}
}

// TestConfigExists_OverLimitChainIsNotFound: a chain past the symlink bound is
// not found even when the kernel could still follow it, and its resolution
// error is returned.
func TestConfigExists_OverLimitChainIsNotFound(t *testing.T) {
	dir := t.TempDir()
	real := filepath.Join(dir, "real.json")
	if err := os.WriteFile(real, []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := symlinkChain(t, dir, "link", maxSymlinkHops+1, real)
	found, err := configExists(link)
	if found {
		t.Error("a chain past the hop bound must not be found")
	}
	if err == nil {
		t.Error("the resolution error must be reported")
	}
}

// TestListRows_DirectoryResolutionErrorIsDetail: a whole-file CLI's directory
// that cannot be resolved is not found, and the resolution error is the row's
// detail so `gig events ls` explains why.
func TestListRows_DirectoryResolutionErrorIsDetail(t *testing.T) {
	root := t.TempDir()
	realDir := filepath.Join(root, "real")
	if err := os.Mkdir(realDir, 0o755); err != nil {
		t.Fatal(err)
	}
	chain := symlinkChain(t, root, "link", maxSymlinkHops+1, realDir)
	def := eventDef("copilot", chain, clis.InstallerHookFile)

	rows, err := ListRows([]*clis.Definition{def}, []*clis.Definition{def}, func(*clis.Definition) bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 {
		t.Fatalf("rows = %v", rows)
	}
	if rows[0].Found {
		t.Error("an over-limit chain must not be found")
	}
	if !strings.Contains(rows[0].Detail, "symlink") {
		t.Errorf("the resolution error must be the row detail, got %q", rows[0].Detail)
	}
}

// TestListRows_SelfReferencingSettingsLinkIsNotFound: a file config reached
// through a self-referencing link is not found, with the resolution error in
// detail, so `gig events ls` never claims a config exists that it cannot reach.
func TestListRows_SelfReferencingSettingsLinkIsNotFound(t *testing.T) {
	link := filepath.Join(t.TempDir(), "settings.json")
	if err := os.Symlink(link, link); err != nil {
		t.Fatal(err)
	}
	def := eventDef("claude", link, clis.InstallerNestedJSON)

	rows, err := ListRows([]*clis.Definition{def}, []*clis.Definition{def}, func(*clis.Definition) bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 {
		t.Fatalf("rows = %v", rows)
	}
	if rows[0].Found {
		t.Error("a self-referencing settings link must not be found")
	}
	if rows[0].Detail == "" {
		t.Error("the resolution error must be the row detail")
	}
}

// TestPruneParent_PrunesOnlyTheActualParentOfTheRemovedFile: pruning removes the
// directory the removed file actually lived in, and only when the configured
// route to that directory is a real (non-symlink) directory.
func TestPruneParent_PrunesOnlyTheActualParentOfTheRemovedFile(t *testing.T) {
	t.Run("a real empty configured directory is pruned", func(t *testing.T) {
		hooks := filepath.Join(t.TempDir(), "hooks")
		mkdirAll(t, hooks)
		pruneParent(hooks, hooks)
		if _, err := os.Stat(hooks); !os.IsNotExist(err) {
			t.Errorf("the emptied configured directory was not pruned: %v", err)
		}
	})

	t.Run("a configured symlink and its target are kept", func(t *testing.T) {
		root := t.TempDir()
		target := filepath.Join(root, "target")
		mkdirAll(t, target)
		link := filepath.Join(root, "hooks")
		if err := os.Symlink(target, link); err != nil {
			t.Fatal(err)
		}
		// The removed file lived in target; the configured route is the link.
		pruneParent(target, link)
		if _, err := os.Lstat(link); err != nil {
			t.Errorf("the configured symlink was removed: %v", err)
		}
		if _, err := os.Stat(target); err != nil {
			t.Errorf("the symlink's target was removed: %v", err)
		}
	})

	t.Run("a parent that is not the configured directory is kept", func(t *testing.T) {
		root := t.TempDir()
		actual := filepath.Join(root, "actual")
		mkdirAll(t, actual)
		other := filepath.Join(root, "other")
		mkdirAll(t, other)
		pruneParent(actual, other)
		if _, err := os.Stat(actual); err != nil {
			t.Errorf("a directory that is not the configured one was pruned: %v", err)
		}
		if _, err := os.Stat(other); err != nil {
			t.Errorf("the configured (unrelated) directory was pruned: %v", err)
		}
	})
}

// mkdirAll creates dir (and parents), failing the test on error.
func mkdirAll(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
}
