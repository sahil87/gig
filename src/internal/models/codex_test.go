package models

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func fixtureRun(t *testing.T) func(context.Context, string, ...string) ([]byte, error) {
	return func(_ context.Context, name string, args ...string) ([]byte, error) {
		if name != "codex" || !reflect.DeepEqual(args, []string{"debug", "models"}) {
			t.Fatalf("command = %s %v", name, args)
		}
		return os.ReadFile(filepath.Join("testdata", "codex-models.json"))
	}
}

func TestCodexRecordedFixture(t *testing.T) {
	codexHome := t.TempDir()
	writeTestFile(t, filepath.Join(codexHome, "config.toml"), `model = "gpt-6.1-sol"`)
	t.Setenv("CODEX_HOME", codexHome)
	env := defaultEnvironment()
	env.run = fixtureRun(t)
	rows, defaultID, err := discoverCodex(env)
	if err != nil || defaultID != "gpt-6.1-sol" {
		t.Fatalf("defaultID=%q err=%v", defaultID, err)
	}
	if findRow(rows, "gpt-reserve") != nil {
		t.Fatal("hidden codex model was returned")
	}
	sol := findRow(rows, "gpt-6.1-sol")
	if sol == nil || sol.Label != "GPT-6.1 Sol" || sol.Source != SourceTool ||
		!reflect.DeepEqual(sol.Efforts, []string{"low", "medium", "high", "xhigh", "max"}) {
		t.Fatalf("sol row = %+v", sol)
	}
	astra := findRow(rows, "gpt-6-astra")
	if astra == nil || astra.Efforts[len(astra.Efforts)-1] != "ultra" {
		t.Fatalf("astra row = %+v", astra)
	}
	if !reflect.DeepEqual(ids(rows), []string{"gpt-6.1-sol", "gpt-6-astra"}) {
		t.Errorf("rows %v are not in the tool's order", ids(rows))
	}
}

func TestCodexConfigFollowsCodexHomeElseHome(t *testing.T) {
	home := t.TempDir()
	writeTestFile(t, filepath.Join(home, ".codex", "config.toml"), `model = "from-home"`)
	t.Setenv("HOME", home)
	t.Setenv("CODEX_HOME", "")
	if got, err := codexDefault(defaultEnvironment()); err != nil || got != "from-home" {
		t.Errorf("default = %q, %v, want from-home", got, err)
	}
	other := t.TempDir()
	writeTestFile(t, filepath.Join(other, "config.toml"), `model = "from-codex-home"`)
	t.Setenv("CODEX_HOME", other)
	if got, err := codexDefault(defaultEnvironment()); err != nil || got != "from-codex-home" {
		t.Errorf("default = %q, %v, want from-codex-home", got, err)
	}
	t.Setenv("CODEX_HOME", t.TempDir()) // no config.toml
	if got, err := codexDefault(defaultEnvironment()); err != nil || got != "" {
		t.Errorf("default = %q, %v, want none for a missing file", got, err)
	}
}

func TestCodexFailuresReturnAnError(t *testing.T) {
	for _, test := range []struct {
		name, stdout, want string
	}{
		{"malformed JSON", "not-json", "invalid JSON"},
		{"missing models", `{"other":[]}`, "missing models"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv("CODEX_HOME", t.TempDir())
			env := defaultEnvironment()
			env.run = func(context.Context, string, ...string) ([]byte, error) { return []byte(test.stdout), nil }
			rows, _, err := discoverCodex(env)
			if err == nil || !strings.Contains(err.Error(), test.want) || len(rows) != 0 {
				t.Errorf("rows=%v err=%v, want an error containing %q and no rows", rows, err, test.want)
			}
		})
	}
}

func TestCodexProcessFailures(t *testing.T) {
	t.Run("non-zero exit", func(t *testing.T) {
		bin := t.TempDir()
		writeExecutable(t, filepath.Join(bin, "codex"), "#!/bin/sh\nexit 7\n")
		t.Setenv("PATH", bin)
		t.Setenv("CODEX_HOME", t.TempDir())
		_, _, err := discoverCodex(defaultEnvironment())
		if err == nil || !strings.Contains(err.Error(), "exit status 7") {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("timeout", func(t *testing.T) {
		bin := t.TempDir()
		writeExecutable(t, filepath.Join(bin, "codex"), "#!/bin/sh\n/bin/sleep 1\n")
		t.Setenv("PATH", bin)
		t.Setenv("CODEX_HOME", t.TempDir())
		env := defaultEnvironment()
		env.timeout = 20 * time.Millisecond
		_, _, err := discoverCodex(env)
		if err == nil || !strings.Contains(err.Error(), "timed out after 20ms") {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("binary absent", func(t *testing.T) {
		t.Setenv("PATH", t.TempDir())
		t.Setenv("CODEX_HOME", t.TempDir())
		_, _, err := discoverCodex(defaultEnvironment())
		if err == nil || !strings.Contains(err.Error(), "executable file not found") {
			t.Errorf("err = %v", err)
		}
	})
}

func TestCodexDefaultSkipsUnsupportedMultilineValues(t *testing.T) {
	codexHome := t.TempDir()
	writeTestFile(t, filepath.Join(codexHome, "config.toml"), `model = "gpt-6.1-sol"
[mcp_servers.example]
ports = [1, 2]
args = [
  "--flag",
  "[not-a-header]",
]
`)
	t.Setenv("CODEX_HOME", codexHome)
	defaultID, err := codexDefault(defaultEnvironment())
	if err != nil || defaultID != "gpt-6.1-sol" {
		t.Fatalf("defaultID=%q err=%v", defaultID, err)
	}
}

func TestCodexMalformedDefaultErrorsWithoutLosingModels(t *testing.T) {
	codexHome := t.TempDir()
	writeTestFile(t, filepath.Join(codexHome, "config.toml"), `model = "unterminated`)
	t.Setenv("CODEX_HOME", codexHome)
	env := defaultEnvironment()
	env.run = fixtureRun(t)
	rows, _, err := discoverCodex(env)
	if err == nil || !strings.Contains(err.Error(), "parse codex config") {
		t.Fatalf("err = %v", err)
	}
	if findRow(rows, "gpt-6-astra") == nil {
		t.Fatal("valid process rows were lost after a config error")
	}
}

func TestCodexRunAndDefaultErrorsAreJoined(t *testing.T) {
	bin := t.TempDir()
	writeExecutable(t, filepath.Join(bin, "codex"), "#!/bin/sh\nexit 7\n")
	codexHome := t.TempDir()
	writeTestFile(t, filepath.Join(codexHome, "config.toml"), `model = "unterminated`)
	t.Setenv("PATH", bin)
	t.Setenv("CODEX_HOME", codexHome)
	_, _, err := discoverCodex(defaultEnvironment())
	if err == nil {
		t.Fatal("want an error")
	}
	for _, want := range []string{"exit status 7", "parse codex config"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("err = %q, want %q", err, want)
		}
	}
	if strings.Contains(err.Error(), "\n") {
		t.Errorf("joined error must stay on one line: %q", err)
	}
}
