package events

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestResolveWritePath_RefusesDotDotInASymlinkTarget: a `..` component in a
// symlink's target is refused exactly like a `..` in the configured path. The
// kernel cancels a missing component against a later `..` only when that
// component exists; a lexical collapse can name an existing, unrelated file, so
// gig never guesses. The refusal names the configured path and says the `..` was
// in a symlink target.
func TestResolveWritePath_RefusesDotDotInASymlinkTarget(t *testing.T) {
	for _, tc := range []struct{ name, target string }{
		{"the target exists", "../shared.json"},
		{"a missing component precedes the dot-dot", "missing/../shared.json"},
		{"the target is missing", "missing/../future.json"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			conf := filepath.Join(root, "conf")
			if err := os.MkdirAll(conf, 0o755); err != nil {
				t.Fatal(err)
			}
			// A file at the lexically collapsed location: resolving must never
			// select it.
			if err := os.WriteFile(filepath.Join(root, "shared.json"), []byte("{}\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(conf, "settings.json")
			if err := os.Symlink(tc.target, path); err != nil {
				t.Fatal(err)
			}

			got, err := resolveWritePath(path)
			if err == nil {
				t.Fatalf("resolveWritePath = %q, want a refusal", got)
			}
			var dd *DotDotPathError
			if !errors.As(err, &dd) {
				t.Fatalf("error = %v, want a DotDotPathError", err)
			}
			if !strings.Contains(err.Error(), path) {
				t.Errorf("the refusal %q must name the configured path %q", err, path)
			}
			if !strings.Contains(err.Error(), "not allowed in an events path") {
				t.Errorf("the refusal %q must say `..` is not allowed in an events path", err)
			}
			if !strings.Contains(err.Error(), "symlink target") {
				t.Errorf("the refusal %q must say the `..` was in a symlink target", err)
			}
		})
	}
}

// TestResolveWritePath_NeverCancelsADotDot: the resolver must not cancel a
// component against `..`; a path handed to it with one is refused, not
// collapsed onto a different file.
func TestResolveWritePath_NeverCancelsADotDot(t *testing.T) {
	root := t.TempDir()
	missing := filepath.Join(root, "missing")
	if err := os.MkdirAll(missing, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "settings.json"), []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Built by concatenation: filepath.Join would clean the components away.
	path := missing + "/../settings.json"
	if got, err := resolveWritePath(path); err == nil {
		t.Fatalf("resolveWritePath(%q) = %q, want a refusal", path, got)
	}
}
