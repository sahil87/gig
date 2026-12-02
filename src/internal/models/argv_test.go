package models

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/sahil87/gig/internal/clis"
)

func TestArgvRowsDefaultsAndDroppedIDs(t *testing.T) {
	path := script(t, `printf '%s' '[{"id":"m1","label":"One","efforts":["high"],"default":true},{"id":"m2","default":true},{"id":""},{"id":"m3","source":"alias"}]'`)
	rows, defaultID, err := argvReader([]string{path})(defaultEnvironment())
	if err != nil {
		t.Fatal(err)
	}
	if defaultID != "m1" || !reflect.DeepEqual(ids(rows), []string{"m1", "m2", "m3"}) {
		t.Fatalf("default %q rows %v", defaultID, ids(rows))
	}
	if !rows[0].Default || rows[1].Default {
		t.Errorf("only the first default must stay: %+v", rows)
	}
	for _, row := range rows {
		if row.Source != SourceTool {
			t.Errorf("row = %+v, want source tool whatever the script said", row)
		}
	}
	if rows[0].Label != "One" || !reflect.DeepEqual(rows[0].Efforts, []string{"high"}) {
		t.Errorf("row = %+v", rows[0])
	}
}

func TestArgvIsRunWithoutAShell(t *testing.T) {
	path := script(t, `printf '[{"id":"%s"}]' "$1"`)
	const awkward = `a b; touch pwned $HOME`
	rows, _, err := argvReader([]string{path, awkward})(defaultEnvironment())
	if err != nil || len(rows) != 1 || rows[0].ID != awkward {
		t.Fatalf("rows=%+v err=%v, want the argument passed through verbatim", rows, err)
	}
}

func TestArgvRunsWithTheCallersEnvironmentAndDirectory(t *testing.T) {
	t.Setenv("GIG_ARGV_TEST", "visible")
	path := script(t, `printf '[{"id":"%s","label":"%s"}]' "$GIG_ARGV_TEST" "$(pwd -P)"`)
	rows, _, err := argvReader([]string{path})(defaultEnvironment())
	if err != nil || len(rows) != 1 {
		t.Fatalf("rows=%+v err=%v", rows, err)
	}
	wd, _ := os.Getwd()
	wd, _ = filepath.EvalSymlinks(wd)
	if rows[0].ID != "visible" || rows[0].Label != wd {
		t.Errorf("row = %+v, want the caller's env var and working directory %s", rows[0], wd)
	}
}

func TestArgvFailures(t *testing.T) {
	for _, test := range []struct{ name, body, want string }{
		{"non-zero", "echo boom >&2\nexit 2\n", "exit status 2: boom"},
		{"malformed", "printf nope\n", "invalid JSON"},
		{"null is not an array", "printf null\n", "expected a JSON array"},
		{"an object is not an array", `printf '{"id":"x"}'` + "\n", "invalid JSON"},
	} {
		t.Run(test.name, func(t *testing.T) {
			rows, _, err := argvReader([]string{script(t, test.body)})(defaultEnvironment())
			if err == nil || !strings.Contains(err.Error(), test.want) || len(rows) != 0 {
				t.Errorf("rows=%v err=%v, want an error containing %q", rows, err, test.want)
			}
		})
	}
	t.Run("command not found", func(t *testing.T) {
		_, _, err := argvReader([]string{filepath.Join(t.TempDir(), "missing")})(defaultEnvironment())
		if err == nil {
			t.Error("want an error for a command that does not exist")
		}
	})
}

func TestBoundedRunnerTimesOutAndKillsTheWholeProcessGroup(t *testing.T) {
	// The script's child holds stdout open; only a group kill plus a bounded
	// pipe drain lets the run return on time.
	path := script(t, "sleep 30 &\nwait\n")
	env := defaultEnvironment()
	env.timeout = 100 * time.Millisecond
	start := time.Now()
	_, _, err := argvReader([]string{path})(env)
	if err == nil || !strings.Contains(err.Error(), "timed out after 100ms") {
		t.Fatalf("err = %v", err)
	}
	if elapsed := time.Since(start); elapsed > 3*time.Second {
		t.Errorf("took %v: the child outlived the timeout", elapsed)
	}
}

func TestDiscoveryTimeoutIsThreeSeconds(t *testing.T) {
	if DiscoveryTimeout != 3*time.Second {
		t.Errorf("DiscoveryTimeout = %v, want 3s (fab's value)", DiscoveryTimeout)
	}
	if got := defaultEnvironment().timeout; got != DiscoveryTimeout {
		t.Errorf("the default environment's timeout = %v", got)
	}
}

func TestDiscoverDispatchesOnTheSpecNotTheCLIName(t *testing.T) {
	home := t.TempDir()
	writeTestFile(t, filepath.Join(home, ".kimi-code", "config.toml"), "[models.k1]\ndisplay_name = \"K1\"\n")
	t.Setenv("HOME", home)
	found, err := discoverWith(clis.Discover{Reader: "kimi"}, defaultEnvironment())
	if err != nil || len(found.Models) != 1 || found.Models[0].ID != "k1" {
		t.Fatalf("found=%+v err=%v", found, err)
	}

	path := script(t, `printf '[{"id":"a","default":true}]'`)
	found, err = discoverWith(clis.Discover{Argv: []string{path}}, defaultEnvironment())
	if err != nil || found.Default != "a" || len(found.Models) != 1 {
		t.Fatalf("found=%+v err=%v", found, err)
	}

	if _, err := discoverWith(clis.Discover{}, defaultEnvironment()); err == nil {
		t.Error("an empty spec has no discovery: want an error")
	}
	if _, err := discoverWith(clis.Discover{Reader: "nope"}, defaultEnvironment()); err == nil {
		t.Error("an unknown reader: want an error")
	}
}

func TestDiscoverKeepsPartialRowsWithTheError(t *testing.T) {
	directory := t.TempDir()
	writeTestFile(t, filepath.Join(directory, "settings.json"), `{broken`)
	t.Setenv("CLAUDE_CONFIG_DIR", directory)
	found, err := discoverWith(clis.Discover{Reader: "claude"}, defaultEnvironment())
	if err == nil || findRow(found.Models, "opus") == nil {
		t.Errorf("found=%v err=%v, want the aliases and the error together", ids(found.Models), err)
	}
}
