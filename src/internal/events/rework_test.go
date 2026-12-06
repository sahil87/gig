package events

import (
	"os"
	"path/filepath"
	"testing"
)

// TestConfigIdentity_DanglingLeafSymlink: a symlink whose target does not exist
// yet and that target are one identity, so the conflict check and the lock key
// agree before the file is ever written.
func TestConfigIdentity_DanglingLeafSymlink(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "missing", "settings.json") // does not exist
	link := filepath.Join(dir, "link.json")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	a, err := configIdentity(link)
	if err != nil {
		t.Fatal(err)
	}
	b, err := configIdentity(target)
	if err != nil {
		t.Fatal(err)
	}
	if a != b {
		t.Errorf("identities differ for a dangling link and its target: %q != %q", a, b)
	}

	// A relative dangling link resolves against its own directory.
	rel := filepath.Join(dir, "rel.json")
	if err := os.Symlink("other.json", rel); err != nil {
		t.Fatal(err)
	}
	c, _ := configIdentity(rel)
	d, _ := configIdentity(filepath.Join(dir, "other.json"))
	if c != d {
		t.Errorf("a relative dangling link identity = %q, want %q", c, d)
	}
}

// TestWithConfig_MissingStaysMissing: an edit that leaves a missing file's body
// empty wrote nothing, so no file is created and changed is false.
func TestWithConfig_MissingStaysMissing(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	path := filepath.Join(t.TempDir(), "hooks.json")
	for _, dryRun := range []bool{true, false} {
		changed, err := withConfig(path, dryRun, 0o600, func(cur []byte, exists bool) ([]byte, error) {
			if exists {
				t.Fatal("the edit saw a file that does not exist")
			}
			return cur, nil
		})
		if err != nil {
			t.Fatalf("dry-run=%v: %v", dryRun, err)
		}
		if changed {
			t.Errorf("dry-run=%v: an unchanged missing file reported a change", dryRun)
		}
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Errorf("dry-run=%v: an unchanged missing file was created: %v", dryRun, err)
		}
	}
}

// TestWithConfig_DryRunRefusesAnUnresolvableChain: the hop bound is a
// deterministic path check, so a preview refuses the same over-long chain a
// real write does instead of promising a write that would then fail.
func TestWithConfig_DryRunRefusesAnUnresolvableChain(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	dir := t.TempDir()
	first := filepath.Join(dir, "link-0")
	cur := first
	for i := 1; i <= maxSymlinkHops+1; i++ {
		next := filepath.Join(dir, "link-"+itoa(i))
		if err := os.Symlink(next, cur); err != nil {
			t.Fatal(err)
		}
		cur = next
	}
	for _, dryRun := range []bool{true, false} {
		_, err := withConfig(first, dryRun, 0o600, func(cur []byte, exists bool) ([]byte, error) {
			return []byte(`{"x": 1}`), nil
		})
		if err == nil {
			t.Errorf("dry-run=%v: a chain past the hop bound must be refused", dryRun)
		}
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var digits []byte
	for n > 0 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
		n /= 10
	}
	return string(digits)
}
