package main

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/sahil87/gig/internal/toolkit"
)

// The Homebrew formula the release workflow publishes to the tap is rendered
// from .github/formula-template.rb by scripts/render-formula.sh. These tests
// run that script with sample values, so they check what the workflow
// actually writes to Formula/gig.rb.

// formulaVersion is the sample version passed to the render script.
const formulaVersion = "9.9.9"

// formulaTarget is one release asset: the tarball the Cross-compile step of
// release.yml builds, and the sample sha256 the test passes for it.
type formulaTarget struct {
	asset string
	sha   string
}

// formulaTargets are in the script's argument order.
var formulaTargets = []formulaTarget{
	{"gig-darwin-arm64.tar.gz", strings.Repeat("a", 64)},
	{"gig-darwin-amd64.tar.gz", strings.Repeat("b", 64)},
	{"gig-linux-arm64.tar.gz", strings.Repeat("c", 64)},
	{"gig-linux-amd64.tar.gz", strings.Repeat("d", 64)},
}

// renderScript is the absolute path of scripts/render-formula.sh.
func renderScript(t *testing.T) string {
	t.Helper()
	path, err := filepath.Abs(filepath.Join("..", "..", "..", "scripts", "render-formula.sh"))
	if err != nil {
		t.Fatal(err)
	}
	return path
}

// runRender runs the render script from a temp directory (so it must not
// depend on the caller's working directory) and returns its result.
func runRender(t *testing.T, args ...string) result {
	t.Helper()
	cmd := exec.Command("bash", append([]string{renderScript(t)}, args...)...)
	cmd.Dir = t.TempDir()
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	r := result{stdout: out.String(), stderr: errb.String()}
	var exitErr *exec.ExitError
	switch {
	case errors.As(err, &exitErr):
		r.exit = exitErr.ExitCode()
	case err != nil:
		t.Fatalf("render-formula.sh: %v", err)
	}
	return r
}

// renderFormula renders the formula with the sample version and shas.
func renderFormula(t *testing.T) string {
	t.Helper()
	args := []string{formulaVersion}
	for _, target := range formulaTargets {
		args = append(args, target.sha)
	}
	r := runRender(t, args...)
	if r.exit != 0 || r.stderr != "" {
		t.Fatalf("render-formula.sh exit %d, stderr:\n%s", r.exit, r.stderr)
	}
	return r.stdout
}

// formulaClass is the class Homebrew expects in a formula file: the file's
// basename, CamelCased. The release workflow writes Formula/gig.rb.
func formulaClass(file string) string {
	name := strings.TrimSuffix(filepath.Base(file), ".rb")
	var b strings.Builder
	for _, part := range strings.FieldsFunc(name, func(r rune) bool { return r == '-' || r == '_' }) {
		b.WriteString(strings.ToUpper(part[:1]) + part[1:])
	}
	return b.String()
}

func TestFormulaClassName(t *testing.T) {
	formula := renderFormula(t)
	classes := regexp.MustCompile(`(?m)^\s*class\s+.*$`).FindAllString(formula, -1)
	want := "class " + formulaClass("Formula/gig.rb") + " < Formula"
	if len(classes) != 1 || strings.TrimSpace(classes[0]) != want {
		t.Errorf("class lines = %q, want exactly [%q]", classes, want)
	}
}

func TestFormulaHasNoWtLeftovers(t *testing.T) {
	formula := renderFormula(t)
	for i, line := range strings.Split(formula, "\n") {
		if regexp.MustCompile(`(?i)\bwt\b`).MatchString(line) {
			t.Errorf("line %d carries a wt leftover: %q", i+1, line)
		}
	}
}

func TestFormulaPlaceholdersSubstituted(t *testing.T) {
	formula := renderFormula(t)
	if !strings.Contains(formula, `version "`+formulaVersion+`"`) {
		t.Errorf("formula has no version %q line", formulaVersion)
	}
	if left := regexp.MustCompile(`VERSION_PLACEHOLDER|SHA_(DARWIN|LINUX)_\w*`).FindAllString(formula, -1); len(left) > 0 {
		t.Errorf("placeholders left in the formula: %q", left)
	}
}

// Each asset's url line must be followed by the sha256 the workflow computed
// for that same asset, so swapped arguments are caught.
func TestFormulaURLsAndShas(t *testing.T) {
	lines := strings.Split(renderFormula(t), "\n")
	for _, target := range formulaTargets {
		wantURL := `url "https://github.com/sahil87/gig/releases/download/v#{version}/` + target.asset + `"`
		wantSha := `sha256 "` + target.sha + `"`
		found := false
		for i, line := range lines {
			if strings.TrimSpace(line) != wantURL {
				continue
			}
			found = true
			if i+1 >= len(lines) || strings.TrimSpace(lines[i+1]) != wantSha {
				t.Errorf("%s: line after url is not %s", target.asset, wantSha)
			}
		}
		if !found {
			t.Errorf("no line %s", wantURL)
		}
		if n := strings.Count(strings.Join(lines, "\n"), target.sha); n != 1 {
			t.Errorf("%s: sha appears %d times, want 1", target.asset, n)
		}
	}
}

func TestFormulaInstallsGig(t *testing.T) {
	formula := renderFormula(t)
	for _, want := range []string{
		`homepage "https://github.com/sahil87/gig"`,
		`link_overwrite "bin/gig"`,
		`bin.install "gig"`,
		`shell_output("#{bin}/gig --version")`,
	} {
		if !strings.Contains(formula, want) {
			t.Errorf("formula lacks %s", want)
		}
	}
}

// ruby -c parses the formula without running it. GitHub's ubuntu runners have
// ruby; a machine without it skips this check.
func TestFormulaIsValidRuby(t *testing.T) {
	ruby, err := exec.LookPath("ruby")
	if err != nil {
		t.Skip("ruby not on PATH; skipping the formula syntax check")
	}
	file := filepath.Join(t.TempDir(), "gig.rb")
	if err := os.WriteFile(file, []byte(renderFormula(t)), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(ruby, "-c", file).CombinedOutput()
	if err != nil || !strings.Contains(string(out), "Syntax OK") {
		t.Errorf("ruby -c: %v\n%s", err, out)
	}
}

func TestFormulaRenderUsageError(t *testing.T) {
	r := runRender(t, formulaVersion)
	if r.exit != toolkit.ExitInvalidArgs {
		t.Errorf("exit = %d, want %d", r.exit, toolkit.ExitInvalidArgs)
	}
	if !strings.Contains(r.stderr, "Usage:") {
		t.Errorf("stderr = %q, want a Usage: line", r.stderr)
	}
	if r.stdout != "" {
		t.Errorf("stdout = %q, want empty", r.stdout)
	}
}
