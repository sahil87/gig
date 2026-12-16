// Package update implements `gig update` — delegating up to `shll update gig`
// when shll is on PATH, with a standalone Homebrew fallback for `/Cellar/`
// installs and clean degradation for dev builds.
package update

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

const (
	// brewFormula is the fully-qualified tap formula used by the standalone
	// Homebrew fallback when shll is absent.
	brewFormula    = "sahil87/tap/gig"
	shllBinaryName = "shll"
	shllToolName   = "gig"
	installURL     = "https://hexokit.com/install"
)

// Bounds for the brew metadata calls in the Homebrew fallback. Per the toolkit
// update standard's brew-handling clause, any bound must be generous and
// terminate gracefully via SIGTERM plus a grace period, never SIGKILL.
// `brew upgrade` stays unbounded so a kill never lands between unlink and link.
const (
	brewUpdateTimeout = 5 * time.Minute
	brewInfoTimeout   = 60 * time.Second
	brewGraceDelay    = 10 * time.Second
)

// ErrBrewNotFound is returned by Run when the Homebrew fallback cannot locate
// `brew` on PATH after writing its single-line hint to errOut.
var ErrBrewNotFound = errors.New("brew not found on PATH")

// ErrShllNotFound is returned by Run when a shll-managed install cannot locate
// `shll` on PATH after writing its single-line hint to errOut.
var ErrShllNotFound = errors.New("shll not found on PATH")

// ExitError reports a non-zero exit code from the delegated `shll update gig`
// subprocess whose diagnostics have already streamed to stderr.
type ExitError struct {
	Code int
}

func (e *ExitError) Error() string {
	return fmt.Sprintf("shll update exited with code %d", e.Code)
}

type installKind int

const (
	installOther installKind = iota
	installShll
	installBrew
)

// detectInstallFn is swapped by unit tests to exercise every installKind branch
// without requiring special executable paths.
var detectInstallFn = detectInstall

// Run updates the gig binary.
//
// For shll-managed or Homebrew-managed installs with `shll` on PATH, Run
// delegates up to `shll update gig` (streaming stdout/stderr with stdin
// disconnected, ignoring skipBrewUpdate) so shll owns direct downloads, SHA256
// verification, atomic swaps, and legacy Homebrew cleanup.
//
// When `shll` is absent: shll-managed installs fail with ErrShllNotFound, and
// `/Cellar/` Homebrew installs fall back to `brew upgrade sahil87/tap/gig`
// (honoring skipBrewUpdate). Dev or hand-placed builds print manual-update
// guidance and return nil without invoking shll or brew.
func Run(ctx context.Context, skipBrewUpdate bool, currentVersion string, out, errOut io.Writer) error {
	kind := detectInstallFn()
	if kind == installOther {
		fmt.Fprintf(out, "gig %s was not installed via shll or Homebrew.\n", currentVersion)
		fmt.Fprintf(out, "Upgrade it however you installed it, or install via %s\n", installURL)
		return nil
	}

	if shllPath, err := exec.LookPath(shllBinaryName); err == nil {
		return runShllUpdate(ctx, shllPath, out, errOut)
	}

	if kind == installShll {
		fmt.Fprintf(errOut, "gig update: shll not found on PATH; reinstall via %s\n", installURL)
		return ErrShllNotFound
	}

	return runBrewFallback(skipBrewUpdate, currentVersion, out, errOut)
}

func runShllUpdate(ctx context.Context, shllPath string, out, errOut io.Writer) error {
	cmd := exec.CommandContext(ctx, shllPath, "update", shllToolName)
	cmd.Stdin = nil
	cmd.Stdout = out
	cmd.Stderr = errOut
	if err := cmd.Run(); err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return &ExitError{Code: exitErr.ExitCode()}
		}
		return fmt.Errorf("shll update failed: %w", err)
	}
	return nil
}

func runBrewFallback(skipBrewUpdate bool, currentVersion string, out, errOut io.Writer) error {
	fmt.Fprintf(out, "Current version: %s\n", currentVersion)
	fmt.Fprintln(out, "Checking for updates...")

	if !skipBrewUpdate {
		if err := runBrewMetadataUpdate(errOut); err != nil {
			return err
		}
	}

	latest, err := brewLatestVersion()
	if err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			fmt.Fprintln(errOut, "gig update: brew not found on PATH.")
			return ErrBrewNotFound
		}
		return fmt.Errorf("could not determine latest version: %w", err)
	}

	if normalizeVersion(latest) == normalizeVersion(currentVersion) {
		fmt.Fprintf(out, "Already up to date (%s).\n", currentVersion)
		return nil
	}

	fmt.Fprintf(out, "Updating %s → v%s...\n", currentVersion, normalizeVersion(latest))
	if err := runBrewUpgrade(errOut); err != nil {
		return err
	}

	fmt.Fprintf(out, "Updated to v%s.\n", normalizeVersion(latest))
	return nil
}

func runBrewMetadataUpdate(errOut io.Writer) error {
	ctx, cancel := context.WithTimeout(context.Background(), brewUpdateTimeout)
	defer cancel()
	cmd := newBoundedBrewCmd(ctx, "update", "--quiet")
	cmd.Stderr = os.Stderr
	if _, err := cmd.Output(); err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			fmt.Fprintln(errOut, "gig update: brew not found on PATH.")
			return ErrBrewNotFound
		}
		return fmt.Errorf("brew update failed: %w", err)
	}
	return nil
}

func runBrewUpgrade(errOut io.Writer) error {
	// No timeout on `brew upgrade`: a kill landing between `brew unlink` and
	// `brew link` corrupts the keg. Stdin is disconnected for prompt-free runs.
	upCmd := exec.Command("brew", "upgrade", brewFormula)
	upCmd.Stdin = nil
	upCmd.Stdout = os.Stdout
	upCmd.Stderr = os.Stderr
	if err := upCmd.Run(); err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			fmt.Fprintln(errOut, "gig update: brew not found on PATH.")
			return ErrBrewNotFound
		}
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return fmt.Errorf("brew upgrade exited with code %d", exitErr.ExitCode())
		}
		return fmt.Errorf("brew upgrade failed: %w", err)
	}
	return nil
}

// newBoundedBrewCmd builds a context-bounded brew command that terminates
// gracefully via SIGTERM (never SIGKILL) on context expiry.
func newBoundedBrewCmd(ctx context.Context, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "brew", args...)
	cmd.Cancel = func() error {
		return cmd.Process.Signal(syscall.SIGTERM)
	}
	cmd.WaitDelay = brewGraceDelay
	return cmd
}

func brewLatestVersion() (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), brewInfoTimeout)
	defer cancel()
	cmd := newBoundedBrewCmd(ctx, "info", "--json=v2", brewFormula)
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	var info struct {
		Formulae []struct {
			Versions struct {
				Stable string `json:"stable"`
			} `json:"versions"`
		} `json:"formulae"`
	}
	if err := json.Unmarshal(out, &info); err != nil {
		return "", err
	}
	if len(info.Formulae) == 0 || info.Formulae[0].Versions.Stable == "" {
		return "", errors.New("no stable version found in brew info output")
	}
	return info.Formulae[0].Versions.Stable, nil
}

func detectInstall() installKind {
	self, err := os.Executable()
	if err != nil {
		if os.Getenv("GIG_TEST_FORCE_BREW") == "1" {
			return installBrew
		}
		return installOther
	}
	real, _ := filepath.EvalSymlinks(self)
	kind := classifyPaths(self, real, os.Getenv("SHLL_HOME"))
	if kind == installOther && os.Getenv("GIG_TEST_FORCE_BREW") == "1" {
		return installBrew
	}
	return kind
}

func classifyPaths(self, real, shllHome string) installKind {
	if isShllPath(self, shllHome) || isShllPath(real, shllHome) {
		return installShll
	}
	if strings.Contains(filepath.ToSlash(real), "/Cellar/") {
		return installBrew
	}
	return installOther
}

func isShllPath(p, shllHome string) bool {
	if p == "" {
		return false
	}
	slash := filepath.ToSlash(p)
	if strings.Contains(slash, "/shll/libexec/") || strings.Contains(slash, "/shll/bin/") {
		return true
	}
	if shllHome == "" {
		return false
	}
	root := strings.TrimRight(filepath.ToSlash(filepath.Clean(shllHome)), "/")
	return strings.HasPrefix(slash, root+"/libexec/") || strings.HasPrefix(slash, root+"/bin/")
}

func normalizeVersion(v string) string {
	return strings.TrimPrefix(v, "v")
}
