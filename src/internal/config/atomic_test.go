package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAtomicWrite_CreatesDirsReplacesAndLeavesNoTemp(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "a", "b")
	path := filepath.Join(dir, "f.yaml")
	for _, body := range []string{"one\n", "two\n"} {
		if err := AtomicWrite(path, []byte(body)); err != nil {
			t.Fatal(err)
		}
		if got, _ := os.ReadFile(path); string(got) != body {
			t.Errorf("file = %q, want %q", got, body)
		}
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Errorf("directory holds %d entries, want only f.yaml", len(entries))
	}
	if info, _ := os.Stat(path); info.Mode().Perm() != 0o644 {
		t.Errorf("mode = %v, want 0644", info.Mode().Perm())
	}
}

func TestAtomicWrite_FailureKeepsTheOldFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "f.yaml")
	if err := AtomicWrite(path, []byte("keep\n")); err != nil {
		t.Fatal(err)
	}
	// The target is a directory, so the final rename fails.
	bad := filepath.Join(dir, "d")
	if err := os.Mkdir(bad, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := AtomicWrite(bad, []byte("x")); err == nil {
		t.Error("renaming a file over a directory must fail")
	}
	if got, _ := os.ReadFile(path); string(got) != "keep\n" {
		t.Errorf("file = %q", got)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 2 {
		t.Errorf("a failed write must not leave its temp file behind: %d entries", len(entries))
	}
}
