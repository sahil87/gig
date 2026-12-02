package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, root, name, body string) {
	t.Helper()
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestReadMachine(t *testing.T) {
	cases := []struct {
		name, body, preset string
		warn               string // substring of the one expected warning, "" for none
	}{
		{"names a preset", "preset: codex\n", "codex", ""},
		{"empty file", "", "", ""},
		{"unknown key", "preset: codex\nfoo: 1\n", "codex", `key "foo" ignored`},
		{"not a mapping", "- a\n- b\n", "", "expected a mapping"},
		{"invalid YAML", "preset: [unclosed\n", "", "invalid YAML"},
		{"value is not a name", "preset: [a, b]\n", "", `key "preset" ignored`},
		{"numeric name is still a name", "preset: 123\n", "123", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			write(t, root, MachineFile, c.body)
			m := ReadMachine(root)
			if m.Preset != c.preset || m.Path != filepath.Join(root, MachineFile) {
				t.Errorf("got %+v, want preset %q", m, c.preset)
			}
			switch {
			case c.warn == "" && len(m.Warnings) != 0:
				t.Errorf("warnings = %v", m.Warnings)
			case c.warn != "" && (len(m.Warnings) != 1 || !strings.Contains(m.Warnings[0], c.warn)):
				t.Errorf("warnings = %v, want one containing %q", m.Warnings, c.warn)
			}
		})
	}
}

func TestReadMachine_MissingFileIsNoDefault(t *testing.T) {
	m := ReadMachine(t.TempDir())
	if m.Preset != "" || len(m.Warnings) != 0 {
		t.Errorf("got %+v", m)
	}
}

func TestWriteAndClearMachine(t *testing.T) {
	root := filepath.Join(t.TempDir(), "nested", "gig") // created on demand
	if err := WriteMachinePreset(root, "codex"); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(MachinePath(root)); string(got) != "preset: codex\n" {
		t.Errorf("config.yaml = %q", got)
	}
	// A name YAML would read as a number or boolean stays a string.
	for _, name := range []string{"123", "true", "yes"} {
		if err := WriteMachinePreset(root, name); err != nil {
			t.Fatal(err)
		}
		if got := ReadMachine(root); got.Preset != name || len(got.Warnings) != 0 {
			t.Errorf("round trip of %q: %+v", name, got)
		}
	}
	if removed, err := ClearMachine(root); err != nil || !removed {
		t.Errorf("clear: removed %v, err %v", removed, err)
	}
	if removed, err := ClearMachine(root); err != nil || removed {
		t.Errorf("clear when absent: removed %v, err %v", removed, err)
	}
}
