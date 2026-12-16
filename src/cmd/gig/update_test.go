package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func copyBinary(t *testing.T, src, dst string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst, data, 0o755); err != nil {
		t.Fatal(err)
	}
}

func writeFakeTool(t *testing.T, dir, name, script string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestUpdate_DevBuildIgnoresShll(t *testing.T) {
	fakeBin := t.TempDir()
	shllLog := filepath.Join(fakeBin, "shll.log")
	writeFakeTool(t, fakeBin, "shll", "#!/bin/sh\necho \"$@\" > \""+shllLog+"\"\nexit 9\n")

	r := runEnv(t, opts{env: []string{"PATH=" + fakeBin + ":/usr/bin:/bin"}}, "update")
	if r.exit != 0 || r.stderr != "" {
		t.Fatalf("exit %d, stdout %q, stderr %q", r.exit, r.stdout, r.stderr)
	}
	for _, want := range []string{"not installed via shll or Homebrew", "https://hexokit.com/install"} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("stdout %q missing %q", r.stdout, want)
		}
	}
	if _, err := os.Stat(shllLog); !os.IsNotExist(err) {
		t.Errorf("dev build must not invoke shll")
	}
}

func TestUpdate_ShllManagedDelegates(t *testing.T) {
	root := t.TempDir()
	libexecBin := filepath.Join(root, "shll", "libexec", "gig", "0.9.0", "gig")
	copyBinary(t, gigBinary, libexecBin)
	shllBin := filepath.Join(root, "shll", "bin", "gig")
	if err := os.MkdirAll(filepath.Dir(shllBin), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../libexec/gig/0.9.0/gig", shllBin); err != nil {
		t.Fatal(err)
	}

	fakeBin := t.TempDir()
	shllLog := filepath.Join(fakeBin, "shll.log")
	writeFakeTool(t, fakeBin, "shll", `#!/bin/sh
printf '%s\n' "$@" > "`+shllLog+`"
echo "delegated ok"
echo "delegated note" >&2
exit 0
`)

	r := startBinaryEnv(t, opts{
		env: []string{"PATH=" + fakeBin + ":/usr/bin:/bin"},
	}, shllBin, "update", "--skip-brew-update").wait()

	if r.exit != 0 {
		t.Fatalf("exit %d, stdout %q, stderr %q", r.exit, r.stdout, r.stderr)
	}
	gotArgs, err := os.ReadFile(shllLog)
	if err != nil {
		t.Fatalf("expected shll to be invoked: %v", err)
	}
	if string(gotArgs) != "update\ngig\n" {
		t.Errorf("shll args = %q, want %q", string(gotArgs), "update\ngig\n")
	}
	if !strings.Contains(r.stdout, "delegated ok") {
		t.Errorf("stdout = %q", r.stdout)
	}
	if !strings.Contains(r.stderr, "delegated note") {
		t.Errorf("stderr = %q", r.stderr)
	}

	// Non-zero exit from shll propagates directly with no duplicate `gig:` line.
	writeFakeTool(t, fakeBin, "shll", "#!/bin/sh\necho 'shll boom' >&2\nexit 42\n")
	rFail := startBinaryEnv(t, opts{
		env: []string{"PATH=" + fakeBin + ":/usr/bin:/bin"},
	}, shllBin, "update").wait()

	if rFail.exit != 42 {
		t.Errorf("exit = %d, want 42 (stderr: %q)", rFail.exit, rFail.stderr)
	}
	if rFail.stderr != "shll boom\n" {
		t.Errorf("stderr = %q, want exact %q (no duplicate gig: error)", rFail.stderr, "shll boom\n")
	}
}

func TestUpdate_ShllManagedCustomShllHome(t *testing.T) {
	shllHome := t.TempDir()
	binPath := filepath.Join(shllHome, "bin", "gig")
	copyBinary(t, gigBinary, binPath)

	fakeBin := t.TempDir()
	shllLog := filepath.Join(fakeBin, "shll.log")
	writeFakeTool(t, fakeBin, "shll", "#!/bin/sh\nprintf '%s\\n' \"$@\" > \""+shllLog+"\"\nexit 0\n")

	r := startBinaryEnv(t, opts{
		env: []string{
			"PATH=" + fakeBin + ":/usr/bin:/bin",
			"SHLL_HOME=" + shllHome,
		},
	}, binPath, "update").wait()

	if r.exit != 0 {
		t.Fatalf("exit %d, stdout %q, stderr %q", r.exit, r.stdout, r.stderr)
	}
	gotArgs, err := os.ReadFile(shllLog)
	if err != nil {
		t.Fatalf("expected shll to be invoked for custom SHLL_HOME: %v", err)
	}
	if string(gotArgs) != "update\ngig\n" {
		t.Errorf("shll args = %q, want %q", string(gotArgs), "update\ngig\n")
	}
}

func TestUpdate_ShllManagedMissingShll(t *testing.T) {
	root := t.TempDir()
	shllBin := filepath.Join(root, "shll", "bin", "gig")
	copyBinary(t, gigBinary, shllBin)

	r := startBinaryEnv(t, opts{
		env: []string{"PATH=" + t.TempDir()},
	}, shllBin, "update").wait()

	if r.exit != 1 {
		t.Errorf("exit = %d, want 1 (stderr: %q)", r.exit, r.stderr)
	}
	if r.stdout != "" {
		t.Errorf("expected empty stdout, got %q", r.stdout)
	}
	lines := strings.Split(strings.TrimSuffix(r.stderr, "\n"), "\n")
	if len(lines) != 1 {
		t.Errorf("expected single-line stderr, got %d lines:\n%s", len(lines), r.stderr)
	}
	for _, want := range []string{"shll", "https://hexokit.com/install"} {
		if !strings.Contains(r.stderr, want) {
			t.Errorf("stderr %q missing %q", r.stderr, want)
		}
	}
}

func TestUpdate_BrewManagedMigratesViaShll(t *testing.T) {
	root := t.TempDir()
	cellarBin := filepath.Join(root, "Cellar", "gig", "0.9.0", "bin", "gig")
	copyBinary(t, gigBinary, cellarBin)

	fakeBin := t.TempDir()
	shllLog := filepath.Join(fakeBin, "shll.log")
	brewLog := filepath.Join(fakeBin, "brew.log")
	writeFakeTool(t, fakeBin, "shll", "#!/bin/sh\nprintf '%s\\n' \"$@\" > \""+shllLog+"\"\necho migrated\n")
	writeFakeTool(t, fakeBin, "brew", "#!/bin/sh\necho called > \""+brewLog+"\"\nexit 99\n")

	r := startBinaryEnv(t, opts{
		env: []string{"PATH=" + fakeBin + ":/usr/bin:/bin"},
	}, cellarBin, "update").wait()

	if r.exit != 0 {
		t.Fatalf("exit %d, stdout %q, stderr %q", r.exit, r.stdout, r.stderr)
	}
	gotArgs, err := os.ReadFile(shllLog)
	if err != nil {
		t.Fatalf("expected shll delegation on /Cellar/ install: %v", err)
	}
	if string(gotArgs) != "update\ngig\n" {
		t.Errorf("shll args = %q, want %q", string(gotArgs), "update\ngig\n")
	}
	if _, err := os.Stat(brewLog); !os.IsNotExist(err) {
		t.Errorf("brew must not run when shll is available")
	}
}

func TestUpdate_BrewManagedFallbackWithoutShll(t *testing.T) {
	root := t.TempDir()
	cellarBin := filepath.Join(root, "Cellar", "gig", "0.9.0", "bin", "gig")
	copyBinary(t, gigBinary, cellarBin)

	fakeBin := t.TempDir()
	brewLog := filepath.Join(fakeBin, "brew.log")
	writeFakeTool(t, fakeBin, "brew", `#!/bin/sh
echo "$1" >> "`+brewLog+`"
if [ "$1" = "info" ]; then
  echo '{"formulae":[{"versions":{"stable":"9.9.9"}}]}'
fi
exit 0
`)

	r := startBinaryEnv(t, opts{
		env: []string{"PATH=" + fakeBin + ":/usr/bin:/bin"},
	}, cellarBin, "update", "--skip-brew-update").wait()

	if r.exit != 0 {
		t.Fatalf("exit %d, stdout %q, stderr %q", r.exit, r.stdout, r.stderr)
	}
	gotBrew, err := os.ReadFile(brewLog)
	if err != nil {
		t.Fatalf("expected brew fallback to run: %v", err)
	}
	if strings.Contains(string(gotBrew), "update") {
		t.Errorf("expected --skip-brew-update to skip brew update, got:\n%s", gotBrew)
	}
	for _, want := range []string{"info", "upgrade"} {
		if !strings.Contains(string(gotBrew), want) {
			t.Errorf("brew log missing %q:\n%s", want, gotBrew)
		}
	}
}
