package models

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestClaudeAliasesOnlyAndMissingFilesSilent(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	rows, defaultID, err := discoverClaude(defaultEnvironment())
	if err != nil || defaultID != "" {
		t.Fatalf("defaultID=%q err=%v", defaultID, err)
	}
	if !reflect.DeepEqual(ids(rows), []string{"opus", "sonnet", "haiku", "fable"}) {
		t.Fatalf("aliases = %v", ids(rows))
	}
	for _, row := range rows {
		if row.Source != SourceAlias || row.Label != row.ID {
			t.Errorf("row = %+v, want an alias row labelled by its id", row)
		}
	}
}

func TestClaudeOptionsLabelsAndDefault(t *testing.T) {
	home := t.TempDir()
	writeTestFile(t, filepath.Join(home, ".claude", "settings.json"), `{
  "model": "custom-default",
  "modelPicker": {"options": [{"model": "custom", "label": "Custom Model"}]}
}`)
	t.Setenv("HOME", home)
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	rows, defaultID, err := discoverClaude(defaultEnvironment())
	if err != nil || defaultID != "custom-default" {
		t.Fatalf("defaultID=%q err=%v", defaultID, err)
	}
	custom := findRow(rows, "custom")
	if custom == nil || custom.Label != "Custom Model" || custom.Source != SourceTool {
		t.Fatalf("custom row = %+v", custom)
	}
	if findRow(rows, "opus") == nil {
		t.Errorf("rows %v lack the built-in aliases", ids(rows))
	}
}

func TestClaudeReplaceBuiltInOptions(t *testing.T) {
	directory := t.TempDir()
	writeTestFile(t, filepath.Join(directory, "settings.json"), `{
  "modelPicker": {"replaceBuiltInOptions": true, "options": [{"model": "only-custom"}]}
}`)
	t.Setenv("CLAUDE_CONFIG_DIR", directory)
	rows, _, err := discoverClaude(defaultEnvironment())
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].ID != "only-custom" {
		t.Fatalf("rows = %+v", rows)
	}
}

func TestClaudeLocalOverridesBaseAndConfigDir(t *testing.T) {
	directory := t.TempDir()
	writeTestFile(t, filepath.Join(directory, "settings.json"), `{
  "model": "base-default",
  "modelPicker": {"options": [{"model": "base-option"}]}
}`)
	writeTestFile(t, filepath.Join(directory, "settings.local.json"), `{
  "model": "local-default",
  "modelPicker": {"options": [{"model": "local-option"}]}
}`)
	t.Setenv("CLAUDE_CONFIG_DIR", directory)
	rows, defaultID, err := discoverClaude(defaultEnvironment())
	if err != nil || defaultID != "local-default" {
		t.Fatalf("defaultID=%q err=%v", defaultID, err)
	}
	if findRow(rows, "local-option") == nil || findRow(rows, "base-option") != nil {
		t.Fatalf("local modelPicker did not replace base: %+v", rows)
	}
}

func TestClaudeMalformedSettingsErrorsAndKeepsAliases(t *testing.T) {
	directory := t.TempDir()
	writeTestFile(t, filepath.Join(directory, "settings.json"), `{broken`)
	writeTestFile(t, filepath.Join(directory, "settings.local.json"), `{also-broken`)
	t.Setenv("CLAUDE_CONFIG_DIR", directory)
	rows, _, err := discoverClaude(defaultEnvironment())
	if err == nil || !strings.Contains(err.Error(), "settings.json") || strings.Contains(err.Error(), "\n") {
		t.Fatalf("err = %v, want a one-line error naming settings.json", err)
	}
	if findRow(rows, "opus") == nil {
		t.Errorf("rows %v lack the aliases a malformed file leaves", ids(rows))
	}
}

func TestClaudeRowsCarryNoEffortsOfTheirOwn(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	rows, _, _ := discoverClaude(defaultEnvironment())
	for _, row := range rows {
		if len(row.Efforts) != 0 {
			t.Errorf("%s has efforts %v: claude's come from the definition's can.effort", row.ID, row.Efforts)
		}
	}
}
