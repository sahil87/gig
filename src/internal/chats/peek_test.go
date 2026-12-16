package chats

import (
	"archive/tar"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestPeekSourceManifest_StoredBundleDirAndArchive_ZeroStateWrites(t *testing.T) {
	homeA := t.TempDir()
	stateA := filepath.Join(homeA, "state")
	t.Setenv("XDG_STATE_HOME", stateA)

	b, err := SaveBundle(SaveOptions{
		Origin: Origin{CLI: "claude", ID: "6f1c2a9e-0000-4000-8000-000000000001", Cwd: "/repo", Model: "opus"},
		Turns:  []Turn{{Role: RoleUser, Parts: []Part{{Type: PartTypeText, Text: "hi"}}}},
		Native: []NativeFile{{RelPath: "session.jsonl", Data: []byte(`{"a":1}` + "\n")}},
		Now:    time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC),
	})
	if err != nil {
		t.Fatal(err)
	}
	tgz := filepath.Join(t.TempDir(), "handoff.tar.gz")
	if err := PackArchive(b.Dir, b.Manifest.ID, tgz); err != nil {
		t.Fatal(err)
	}

	// 1. Stored export ID.
	m1, err := PeekSourceManifest(b.Manifest.ID)
	if err != nil {
		t.Fatalf("PeekSourceManifest(stored id): %v", err)
	}
	if m1.ID != b.Manifest.ID || m1.Origin.CLI != "claude" || !m1.HasNative {
		t.Errorf("stored manifest = %+v, want ID=%s Origin.CLI=claude HasNative=true", m1, b.Manifest.ID)
	}

	// 2. External bundle directory and .tar.gz archive on a fresh machine with NO <state>/gig/exports/.
	stateB := filepath.Join(t.TempDir(), "stateB")
	t.Setenv("XDG_STATE_HOME", stateB)
	exportsB := filepath.Join(stateB, "gig", "exports")

	m2, err := PeekSourceManifest(b.Dir)
	if err != nil {
		t.Fatalf("PeekSourceManifest(dir): %v", err)
	}
	if m2.ID != b.Manifest.ID || m2.Origin.CLI != "claude" {
		t.Errorf("dir manifest = %+v", m2)
	}
	if _, err := os.Stat(exportsB); !os.IsNotExist(err) {
		t.Fatalf("PeekSourceManifest(dir) created %s", exportsB)
	}

	m3, err := PeekSourceManifest(tgz)
	if err != nil {
		t.Fatalf("PeekSourceManifest(tgz): %v", err)
	}
	if m3.ID != b.Manifest.ID || m3.Origin.CLI != "claude" || m3.Digest != b.Manifest.Digest {
		t.Errorf("tgz manifest = %+v", m3)
	}
	if _, err := os.Stat(exportsB); !os.IsNotExist(err) {
		t.Fatalf("PeekSourceManifest(tgz) created %s", exportsB)
	}
}

func TestPeekSourceManifest_ErrorsAndSecurity(t *testing.T) {
	homeA := t.TempDir()
	t.Setenv("XDG_STATE_HOME", homeA)
	b, err := SaveBundle(SaveOptions{
		Origin: Origin{CLI: "claude", ID: "id1"},
		Turns:  []Turn{{Role: RoleUser, Parts: []Part{{Type: PartTypeText, Text: "hi"}}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	tgz := filepath.Join(t.TempDir(), "ok.tar.gz")
	if err := PackArchive(b.Dir, b.Manifest.ID, tgz); err != nil {
		t.Fatal(err)
	}

	stateB := filepath.Join(t.TempDir(), "stateB")
	t.Setenv("XDG_STATE_HOME", stateB)
	exportsB := filepath.Join(stateB, "gig", "exports")

	// Missing stored export ID and missing file path.
	if _, err := PeekSourceManifest("261215-zzzzzz"); err == nil {
		t.Error("expected error for missing export ID")
	}
	if _, err := PeekSourceManifest(filepath.Join(t.TempDir(), "missing.tar.gz")); err == nil {
		t.Error("expected error for missing archive")
	}

	// Symlinked sources (file and dir) must be refused.
	symTgz := filepath.Join(t.TempDir(), "sym.tar.gz")
	if err := os.Symlink(tgz, symTgz); err != nil {
		t.Fatal(err)
	}
	if _, err := PeekSourceManifest(symTgz); err == nil {
		t.Error("PeekSourceManifest allowed symlinked archive")
	}
	symDir := filepath.Join(t.TempDir(), "symdir")
	if err := os.Symlink(b.Dir, symDir); err != nil {
		t.Fatal(err)
	}
	if _, err := PeekSourceManifest(symDir); err == nil {
		t.Error("PeekSourceManifest allowed symlinked dir")
	}

	// Symlinked manifest inside a bundle dir must be refused.
	badDir := filepath.Join(t.TempDir(), "baddir")
	if err := os.MkdirAll(badDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(b.Dir, ManifestFileName), filepath.Join(badDir, ManifestFileName)); err != nil {
		t.Fatal(err)
	}
	if _, err := PeekSourceManifest(badDir); err == nil {
		t.Error("PeekSourceManifest allowed symlinked manifest.yaml in dir")
	}

	// Malicious / corrupt archives must be refused.
	for _, tc := range []struct {
		name    string
		entries []tarEntry
	}{
		{"traversal", []tarEntry{{name: b.Manifest.ID + "/../../etc/passwd", body: "x"}}},
		{"absolute", []tarEntry{{name: "/etc/passwd", body: "x"}}},
		{"symlink entry", []tarEntry{{name: "261215-aaaaaa/link", typeflag: tar.TypeSymlink, linkname: "/etc/passwd"}}},
		{"bad root id", []tarEntry{{name: "not-an-id/manifest.yaml", body: "schema: 1\nid: not-an-id\n"}}},
		{"missing manifest", []tarEntry{{name: "261215-aaaaaa/transcript.jsonl", body: "{}\n"}}},
		{"bad schema", []tarEntry{{name: "261215-aaaaaa/manifest.yaml", body: "schema: 99\nid: 261215-aaaaaa\n"}}},
		{"id mismatch", []tarEntry{{name: "261215-aaaaaa/manifest.yaml", body: "schema: 1\nid: 261215-bbbbbb\n"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			badTgz := filepath.Join(t.TempDir(), "bad.tar.gz")
			writeTarGz(t, badTgz, tc.entries)
			if _, err := PeekSourceManifest(badTgz); err == nil {
				t.Errorf("%s: expected error peeking malicious archive", tc.name)
			}
		})
	}

	// Non-gzip file.
	corrupt := filepath.Join(t.TempDir(), "corrupt.tar.gz")
	if err := os.WriteFile(corrupt, []byte("not gzip"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := PeekSourceManifest(corrupt); err == nil {
		t.Error("expected error on corrupt gzip")
	}

	if _, err := os.Stat(exportsB); !os.IsNotExist(err) {
		t.Errorf("error paths created %s", exportsB)
	}
}
