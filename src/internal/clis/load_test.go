package clis

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeUser(t *testing.T, root, name, body string) string {
	t.Helper()
	dir := filepath.Join(root, userDirName)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, name+fileExt)
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLoad_ShippedSetIsValid(t *testing.T) {
	s, err := Load(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(s.Names(), ","); got != "agy,claude,codex,kimi" {
		t.Errorf("names = %s", got)
	}
	if len(s.Warnings) != 0 {
		t.Errorf("warnings = %v", s.Warnings)
	}
	for _, d := range s.List() {
		if d.Source != SourceShipped || d.Prompt == "" || len(d.Start) == 0 || d.Description == "" {
			t.Errorf("%s: %+v", d.Name, d)
		}
		if d.Can.Run != (len(d.Run) > 0) {
			t.Errorf("%s: can.run = %v but run = %v", d.Name, d.Can.Run, d.Run)
		}
	}
}

func TestValidate(t *testing.T) {
	cases := []struct {
		name, body, wantErr string
	}{
		{"ok", "start: [a]\n", ""},
		{"ok extends without start", "extends: claude\n", ""},
		{"env reference", "start: [a]\nenv: { K: $OTHER_1 }\n", ""},
		{"env literal", "start: [a]\nenv: { K: literal }\n", `env "K"`},
		{"env empty", "start: [a]\nenv: { K: '' }\n", `env "K"`},
		{"env brace form", "start: [a]\nenv: { K: '${X}' }\n", `env "K"`},
		{"placeholder", "start: [a, '{x}']\n", "{x}"},
		{"empty braces", "start: [a, '{}']\n", "{}"},
		{"run placeholder", "start: [a]\nrun: [a, '{y}']\n", "{y}"},
		{"prompt", "start: [a]\nprompt: nope\n", "prompt"},
		{"prompt flag", "start: [a]\nprompt: 'flag:-p'\n", ""},
		{"prompt bare flag", "start: [a]\nprompt: 'flag:'\n", "prompt"},
		{"no start", "description: x\n", "start"},
		{"role name", "start: [a]\nroles: { 'bad name': { model: m } }\n", "role"},
		{"bad extends", "extends: 'a/b'\n", "extends"},
	}
	for _, c := range cases {
		r, err := decode([]byte(c.body))
		if err == nil {
			err = r.validate()
		}
		switch {
		case c.wantErr == "" && err != nil:
			t.Errorf("%s: unexpected error %v", c.name, err)
		case c.wantErr != "" && (err == nil || !strings.Contains(err.Error(), c.wantErr)):
			t.Errorf("%s: err = %v, want it to contain %q", c.name, err, c.wantErr)
		}
	}
}

func TestDecode_UnknownKeyAndEmptyFile(t *testing.T) {
	if _, err := decode([]byte("strat: [a]\n")); err == nil || !strings.Contains(err.Error(), "strat") {
		t.Errorf("err = %v", err)
	}
	if r, err := decode(nil); err != nil || len(r.Start) != 0 {
		t.Errorf("empty file: %+v, %v", r, err)
	}
}

func TestFlatten_MergeRules(t *testing.T) {
	root := t.TempDir()
	writeUser(t, root, "child", `description: kid
extends: claude
start: [kid, "{model}"]
env: { A: $X }
roles:
  worker: { model: wm }
  extra: { effort: low }
can: { native: false, effort: [low] }
`)
	s, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	d, err := s.Lookup("child")
	if err != nil {
		t.Fatal(err)
	}
	if d.Description != "kid" || d.Extends != "claude" || d.Source != SourceUser {
		t.Errorf("def = %+v", d)
	}
	if strings.Join(d.Start, " ") != "kid {model}" {
		t.Errorf("start = %v, want replaced whole", d.Start)
	}
	if len(d.Run) == 0 || d.Run[0] != "claude" {
		t.Errorf("run = %v, want inherited", d.Run)
	}
	if got := d.Roles["worker"]; got.Model != "wm" || got.Effort != "high" {
		t.Errorf("worker = %+v, want model overridden, effort inherited", got)
	}
	if got := d.Roles["session"]; got.Model != "opus" {
		t.Errorf("session = %+v, want inherited", got)
	}
	if got := d.Roles["extra"]; got.Effort != "low" {
		t.Errorf("extra = %+v", got)
	}
	if d.Can.Native || len(d.Can.Effort) != 1 || !d.Can.Run {
		t.Errorf("can = %+v, want native off, effort replaced, run kept", d.Can)
	}
	if d.Env["A"] != "$X" {
		t.Errorf("env = %v", d.Env)
	}
	if d.SkillPrefix != "/" || d.Prompt != PromptStdin {
		t.Errorf("skill_prefix %q prompt %q", d.SkillPrefix, d.Prompt)
	}
}

func TestLoad_InvalidShadowKeepsShippedAndRecordsFile(t *testing.T) {
	root := t.TempDir()
	p := writeUser(t, root, "codex", "start: []\n")
	s, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if d, err := s.Lookup("codex"); err != nil || d.Source != SourceShipped {
		t.Errorf("codex = %+v", d)
	}
	if len(s.Warnings) != 1 || !strings.Contains(s.Warnings[0], p) {
		t.Errorf("warnings = %v", s.Warnings)
	}
}

func TestLoad_CycleFallsBackToShippedForShadowingFile(t *testing.T) {
	root := t.TempDir()
	writeUser(t, root, "claude", "extends: claude\n") // wholesale override that extends itself
	s, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if d, err := s.Lookup("claude"); err != nil || d.Source != SourceShipped {
		t.Errorf("claude = %+v, want the shipped definition back", d)
	}
	if len(s.Warnings) == 0 {
		t.Error("want a cycle warning")
	}
}

func TestLookup_Messages(t *testing.T) {
	root := t.TempDir()
	p := writeUser(t, root, "broken", "start: []\n")
	s, _ := Load(root)
	_, err := s.Lookup("nope")
	if err == nil || err.Error() != `unknown CLI "nope" (known: agy, claude, codex, kimi)` {
		t.Errorf("err = %v", err)
	}
	_, err = s.Lookup("broken")
	if err == nil || !strings.Contains(err.Error(), p) {
		t.Errorf("err = %v, want it to name %s", err, p)
	}
}
