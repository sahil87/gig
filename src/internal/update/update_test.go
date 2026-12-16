package update

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestNormalizeVersion(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"v0.0.3", "0.0.3"},
		{"0.0.3", "0.0.3"},
		{"", ""},
		{"v", ""},
		{"vvv1.0.0", "vv1.0.0"}, // only one leading "v" is stripped
	}
	for _, c := range cases {
		if got := normalizeVersion(c.in); got != c.want {
			t.Errorf("normalizeVersion(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestClassifyPaths(t *testing.T) {
	cases := []struct {
		name     string
		self     string
		real     string
		shllHome string
		want     installKind
	}{
		{
			name: "shll bin symlink to libexec",
			self: "/home/u/.local/share/shll/bin/gig",
			real: "/home/u/.local/share/shll/libexec/gig/0.9.0/gig",
			want: installShll,
		},
		{
			name: "shll libexec direct",
			self: "/home/u/.local/share/shll/libexec/gig/0.9.0/gig",
			real: "/home/u/.local/share/shll/libexec/gig/0.9.0/gig",
			want: installShll,
		},
		{
			name: "shll bin direct",
			self: "/home/u/.local/share/shll/bin/gig",
			real: "/home/u/.local/share/shll/bin/gig",
			want: installShll,
		},
		{
			name:     "custom SHLL_HOME libexec",
			self:     "/tmp/my-root/bin/gig",
			real:     "/tmp/my-root/libexec/gig/0.9.0/gig",
			shllHome: "/tmp/my-root",
			want:     installShll,
		},
		{
			name:     "custom SHLL_HOME with trailing slash",
			self:     "/tmp/my-root/bin/gig",
			real:     "/tmp/my-root/bin/gig",
			shllHome: "/tmp/my-root/",
			want:     installShll,
		},
		{
			name:     "custom SHLL_HOME does not match sibling prefix",
			self:     "/tmp/my-root-other/bin/gig",
			real:     "/tmp/my-root-other/bin/gig",
			shllHome: "/tmp/my-root",
			want:     installOther,
		},
		{
			name: "homebrew cellar",
			self: "/opt/homebrew/bin/gig",
			real: "/opt/homebrew/Cellar/gig/0.9.0/bin/gig",
			want: installBrew,
		},
		{
			name: "shll takes precedence over cellar in self path",
			self: "/home/u/.local/share/shll/bin/gig",
			real: "/opt/homebrew/Cellar/gig/0.9.0/bin/gig",
			want: installShll,
		},
		{
			name: "dev local bin",
			self: "/home/u/.local/bin/gig",
			real: "/home/u/.local/bin/gig",
			want: installOther,
		},
		{
			name: "go test temp binary",
			self: "/tmp/go-build123/gig",
			real: "/tmp/go-build123/gig",
			want: installOther,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := classifyPaths(c.self, c.real, c.shllHome); got != c.want {
				t.Errorf("classifyPaths(%q, %q, %q) = %v, want %v", c.self, c.real, c.shllHome, got, c.want)
			}
		})
	}
}

func withInstallKind(t *testing.T, kind installKind) {
	t.Helper()
	prev := detectInstallFn
	detectInstallFn = func() installKind { return kind }
	t.Cleanup(func() { detectInstallFn = prev })
}

// writeFakeShll writes a fake `shll` script into dir that records its argv
// (one arg per line) to logPath, prints stdout/stderr lines, and exits code.
func writeFakeShll(t *testing.T, dir, logPath string, body string) {
	t.Helper()
	path := filepath.Join(dir, "shll")
	script := "#!/bin/sh\n" +
		"printf '%s\\n' \"$@\" > \"" + logPath + "\"\n" +
		body + "\n"
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatalf("writing fake shll: %v", err)
	}
}

// TestRunDevInstall confirms that a dev/manual build outside shll/ and /Cellar/
// prints manual-update guidance and exits nil without invoking shll or brew —
// even when fake shll and brew exist on PATH.
func TestRunDevInstall(t *testing.T) {
	withInstallKind(t, installOther)
	tmpDir := t.TempDir()
	shllLog := filepath.Join(tmpDir, "shll.log")
	writeFakeShll(t, tmpDir, shllLog, "exit 0")
	t.Setenv("PATH", tmpDir+":/usr/bin:/bin")

	var stdout, stderr bytes.Buffer
	if err := Run(context.Background(), false, "v0.0.3", &stdout, &stderr); err != nil {
		t.Fatalf("Run on dev install returned err: %v", err)
	}
	out := stdout.String()
	for _, want := range []string{
		"gig v0.0.3 was not installed via shll or Homebrew",
		"https://hexokit.com/install",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("expected stdout to contain %q, got:\n%s", want, out)
		}
	}
	if strings.Contains(out, "brew install") {
		t.Errorf("dev install hint must not prescribe brew install, got:\n%s", out)
	}
	if got := stderr.String(); got != "" {
		t.Errorf("expected empty stderr, got: %q", got)
	}
	if _, err := os.Stat(shllLog); !os.IsNotExist(err) {
		t.Errorf("dev install must not invoke shll")
	}
}

// TestRunShllDelegation verifies both shll-managed and Homebrew-managed installs
// delegate up to `shll update gig` when shll is on PATH, stream stdout/stderr,
// disconnect stdin (prompt-free), ignore --skip-brew-update, and never invoke brew.
func TestRunShllDelegation(t *testing.T) {
	for _, tc := range []struct {
		name string
		kind installKind
		skip bool
	}{
		{"shll-managed default", installShll, false},
		{"shll-managed skip-brew-update ignored", installShll, true},
		{"brew-managed migrates via shll", installBrew, false},
		{"brew-managed skip-brew-update ignored", installBrew, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			withInstallKind(t, tc.kind)
			tmpDir := t.TempDir()
			shllLog := filepath.Join(tmpDir, "shll.log")
			brewLog := filepath.Join(tmpDir, "brew.log")

			writeFakeShll(t, tmpDir, shllLog, `
if read -r _unused; then
  echo "unexpected stdin" >&2
  exit 9
fi
echo "shll upgraded gig"
echo "shll progress" >&2
exit 0
`)
			if err := os.WriteFile(filepath.Join(tmpDir, "brew"), []byte("#!/bin/sh\necho called > \""+brewLog+"\"\nexit 99\n"), 0o755); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", tmpDir+":/usr/bin:/bin")

			var stdout, stderr bytes.Buffer
			if err := Run(context.Background(), tc.skip, "v0.1.0", &stdout, &stderr); err != nil {
				t.Fatalf("Run returned unexpected err: %v", err)
			}
			gotArgs, err := os.ReadFile(shllLog)
			if err != nil {
				t.Fatalf("expected shll to be invoked: %v", err)
			}
			if string(gotArgs) != "update\ngig\n" {
				t.Errorf("shll argv = %q, want %q", string(gotArgs), "update\ngig\n")
			}
			if !strings.Contains(stdout.String(), "shll upgraded gig") {
				t.Errorf("stdout did not stream shll output: %q", stdout.String())
			}
			if !strings.Contains(stderr.String(), "shll progress") {
				t.Errorf("stderr did not stream shll output: %q", stderr.String())
			}
			if _, err := os.Stat(brewLog); !os.IsNotExist(err) {
				t.Errorf("brew must not be invoked when shll is on PATH")
			}
		})
	}
}

// TestRunShllDelegation_PropagatesExitCode verifies that a non-zero exit from
// `shll update gig` is returned as *ExitError carrying the exact exit status.
func TestRunShllDelegation_PropagatesExitCode(t *testing.T) {
	withInstallKind(t, installShll)
	tmpDir := t.TempDir()
	shllLog := filepath.Join(tmpDir, "shll.log")
	writeFakeShll(t, tmpDir, shllLog, `echo "network failed" >&2; exit 42`)
	t.Setenv("PATH", tmpDir+":/usr/bin:/bin")

	var stdout, stderr bytes.Buffer
	err := Run(context.Background(), false, "v0.1.0", &stdout, &stderr)
	var exitErr *ExitError
	if !errors.As(err, &exitErr) {
		t.Fatalf("expected *ExitError, got %T (%v)", err, err)
	}
	if exitErr.Code != 42 {
		t.Errorf("ExitError.Code = %d, want 42", exitErr.Code)
	}
	if !strings.Contains(stderr.String(), "network failed") {
		t.Errorf("stderr = %q, want shll stderr streamed", stderr.String())
	}
}

// TestRunShllManaged_MissingShll verifies that a shll-managed install whose
// shll executable is missing from PATH returns ErrShllNotFound with a single
// actionable stderr line.
func TestRunShllManaged_MissingShll(t *testing.T) {
	withInstallKind(t, installShll)
	t.Setenv("PATH", t.TempDir())

	var stdout, stderr bytes.Buffer
	err := Run(context.Background(), false, "v0.1.0", &stdout, &stderr)
	if !errors.Is(err, ErrShllNotFound) {
		t.Fatalf("expected ErrShllNotFound, got %v", err)
	}
	if stdout.String() != "" {
		t.Errorf("expected empty stdout, got %q", stdout.String())
	}
	gotErr := stderr.String()
	lines := strings.Split(strings.TrimSuffix(gotErr, "\n"), "\n")
	if len(lines) != 1 {
		t.Errorf("expected single-line stderr, got %d lines:\n%s", len(lines), gotErr)
	}
	for _, want := range []string{"shll", "https://hexokit.com/install"} {
		if !strings.Contains(gotErr, want) {
			t.Errorf("stderr %q missing %q", gotErr, want)
		}
	}
}

// TestRunSkipBrewUpdate verifies that when shll is absent on a Homebrew install,
// skipBrewUpdate gates ONLY the `brew update` refresh.
func TestRunSkipBrewUpdate(t *testing.T) {
	tmpDir := t.TempDir()
	logPath := filepath.Join(tmpDir, "brew.log")
	brewPath := filepath.Join(tmpDir, "brew")

	script := `#!/bin/sh
echo "$1" >> "` + logPath + `"
if [ "$1" = "info" ]; then
  cat <<'JSON'
{"formulae":[{"versions":{"stable":"9.9.9"}}]}
JSON
fi
exit 0
`
	if err := os.WriteFile(brewPath, []byte(script), 0o755); err != nil {
		t.Fatalf("writing fake brew: %v", err)
	}

	// Isolate PATH from any host shll so the standalone Homebrew fallback runs.
	t.Setenv("PATH", tmpDir+":/usr/bin:/bin")
	t.Setenv("GIG_TEST_FORCE_BREW", "1")

	readLog := func() string {
		b, err := os.ReadFile(logPath)
		if err != nil {
			if os.IsNotExist(err) {
				return ""
			}
			t.Fatalf("reading brew log: %v", err)
		}
		return string(b)
	}

	t.Run("skip true omits update but upgrades", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		if err := Run(context.Background(), true, "v0.0.0", &stdout, &stderr); err != nil {
			t.Fatalf("Run(skip=true) returned err: %v", err)
		}
		log := readLog()
		if strings.Contains(log, "update") {
			t.Errorf("expected log NOT to contain %q, got:\n%s", "update", log)
		}
		for _, want := range []string{"info", "upgrade"} {
			if !strings.Contains(log, want) {
				t.Errorf("expected log to contain %q, got:\n%s", want, log)
			}
		}
	})

	if err := os.Remove(logPath); err != nil && !os.IsNotExist(err) {
		t.Fatalf("resetting brew log: %v", err)
	}

	t.Run("skip false runs update", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		if err := Run(context.Background(), false, "v0.0.0", &stdout, &stderr); err != nil {
			t.Fatalf("Run(skip=false) returned err: %v", err)
		}
		log := readLog()
		if !strings.Contains(log, "update") {
			t.Errorf("expected log to contain %q, got:\n%s", "update", log)
		}
	})
}

// ---------- Brew-handling safety (toolkit update standard, change 32su) ----------

func TestBrewBoundsAreGenerous(t *testing.T) {
	if brewUpdateTimeout != 5*time.Minute {
		t.Errorf("brewUpdateTimeout = %v, want 5m (generous bound per the update standard)", brewUpdateTimeout)
	}
	if brewInfoTimeout != 60*time.Second {
		t.Errorf("brewInfoTimeout = %v, want 60s (network-tolerant)", brewInfoTimeout)
	}
	if brewGraceDelay != 10*time.Second {
		t.Errorf("brewGraceDelay = %v, want 10s (SIGTERM unwind grace)", brewGraceDelay)
	}
}

func TestNewBoundedBrewCmd_GracefulSIGTERM(t *testing.T) {
	tmpDir := t.TempDir()
	markerPath := filepath.Join(tmpDir, "sigterm-trapped")
	brewPath := filepath.Join(tmpDir, "brew")

	script := `#!/bin/sh
trap 'echo trapped > "` + markerPath + `"; exit 0' TERM
echo ready
i=0
while [ $i -lt 100 ]; do
  sleep 0.1
  i=$((i+1))
done
exit 1
`
	if err := os.WriteFile(brewPath, []byte(script), 0o755); err != nil {
		t.Fatalf("writing fake brew: %v", err)
	}
	t.Setenv("PATH", tmpDir+":/usr/bin:/bin")

	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	cmd := newBoundedBrewCmd(ctx, "update", "--quiet")

	start := time.Now()
	_, err := cmd.Output()
	elapsed := time.Since(start)

	if err != nil && !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected nil or context.DeadlineExceeded after graceful TERM, got: %v", err)
	}
	if _, statErr := os.Stat(markerPath); statErr != nil {
		t.Fatalf("marker file missing — fake brew's TERM trap never ran: %v", statErr)
	}
	if elapsed > 5*time.Second {
		t.Errorf("bounded command took %v; expected prompt graceful termination", elapsed)
	}
}

func TestDetectInstallReturnsValidKind(t *testing.T) {
	got := detectInstall()
	if got != installShll && got != installBrew && got != installOther {
		t.Errorf("unexpected installKind %v", got)
	}
}
