package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// gigBinary is the compiled binary under test, built once by TestMain.
var gigBinary string

func TestMain(m *testing.M) {
	tmpDir, err := os.MkdirTemp("", "gig-test-bin-*")
	if err != nil {
		fmt.Fprintf(os.Stderr, "cannot create temp dir: %v\n", err)
		os.Exit(1)
	}
	gigBinary = filepath.Join(tmpDir, "gig")
	build := exec.Command("go", "build", "-o", gigBinary, ".")
	build.Stderr = os.Stderr
	if err := build.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "cannot build gig binary: %v\n", err)
		os.Exit(1)
	}
	code := m.Run()
	os.RemoveAll(tmpDir)
	os.Exit(code)
}

type result struct {
	stdout, stderr string
	exit           int
}

func run(t *testing.T, args ...string) result {
	t.Helper()
	cmd := exec.Command(gigBinary, args...)
	cmd.Env = append(os.Environ(), "NO_COLOR=1")
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	exit := 0
	if err := cmd.Run(); err != nil {
		ee, ok := err.(*exec.ExitError)
		if !ok {
			t.Fatalf("running gig %v: %v", args, err)
		}
		exit = ee.ExitCode()
	}
	return result{out.String(), errb.String(), exit}
}

// The version standard: exit 0, stdout only, first line `gig version <v>`.
func TestVersion_Shape(t *testing.T) {
	r := run(t, "--version")
	if r.exit != 0 || r.stderr != "" {
		t.Fatalf("exit %d, stderr %q", r.exit, r.stderr)
	}
	first := strings.SplitN(r.stdout, "\n", 2)[0]
	if !regexp.MustCompile(`^gig version \S+$`).MatchString(first) {
		t.Errorf("first line = %q, want `gig version <v>`", first)
	}
}

// The help-dump standard: hidden, valid JSON envelope naming the tool, and a
// tree that lists the visible commands but never help-dump itself.
func TestHelpDump_Envelope(t *testing.T) {
	r := run(t, "help-dump")
	if r.exit != 0 || r.stderr != "" {
		t.Fatalf("exit %d, stderr %q", r.exit, r.stderr)
	}
	var doc struct {
		Tool          string `json:"tool"`
		SchemaVersion int    `json:"schema_version"`
		Root          struct {
			Name     string `json:"name"`
			Commands []struct {
				Name string `json:"name"`
			} `json:"commands"`
		} `json:"root"`
	}
	if err := json.Unmarshal([]byte(r.stdout), &doc); err != nil {
		t.Fatalf("help-dump is not valid JSON: %v", err)
	}
	if doc.Tool != "gig" || doc.Root.Name != "gig" || doc.SchemaVersion != 1 {
		t.Errorf("envelope = %+v", doc)
	}
	names := map[string]bool{}
	for _, c := range doc.Root.Commands {
		names[c.Name] = true
	}
	for _, want := range []string{"skill", "update"} {
		if !names[want] {
			t.Errorf("tree missing %q: %v", want, names)
		}
	}
	if names["help-dump"] || names["completion"] || names["help"] {
		t.Errorf("tree must not list plumbing commands: %v", names)
	}
	if strings.Contains(run(t, "--help").stdout, "help-dump") {
		t.Error("help-dump must stay hidden from --help")
	}
}

// The skill standard: `gig skill` prints the canonical docs/site/skill.md
// byte for byte, and the embedded copy has not drifted from it.
func TestSkill_MatchesCanonical(t *testing.T) {
	canonical, err := os.ReadFile(filepath.Join("..", "..", "..", "docs", "site", "skill.md"))
	if err != nil {
		t.Fatalf("reading canonical skill bundle: %v", err)
	}
	r := run(t, "skill")
	if r.exit != 0 || r.stderr != "" {
		t.Fatalf("exit %d, stderr %q", r.exit, r.stderr)
	}
	if r.stdout != string(canonical) {
		t.Error("gig skill differs from docs/site/skill.md; run `just sync-skill`")
	}
}

// The update standard: the literal flag shll probes for is in the help, and a
// build not installed by Homebrew reports that and exits 0.
func TestUpdate_Contract(t *testing.T) {
	if help := run(t, "update", "--help").stdout; !strings.Contains(help, "--skip-brew-update") {
		t.Errorf("update --help lacks --skip-brew-update:\n%s", help)
	}
	r := run(t, "update", "--skip-brew-update")
	if r.exit != 0 {
		t.Fatalf("exit %d, stderr %q", r.exit, r.stderr)
	}
	if !strings.Contains(r.stdout, "not installed via Homebrew") {
		t.Errorf("stdout = %q", r.stdout)
	}
}
