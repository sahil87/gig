package resolve

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sahil87/gig/internal/clis"
	"github.com/sahil87/gig/internal/presets"
)

func defs(t *testing.T) *clis.Set {
	t.Helper()
	s, err := clis.Load(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// noPresets loads the shipped presets only: an empty config root and cwd.
func noPresets(t *testing.T) *presets.Set {
	t.Helper()
	s, err := presets.Load(t.TempDir(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestResolve_BuiltinAssignment(t *testing.T) {
	d := defs(t)
	cases := []struct {
		role, cli, model, effort string
		flags                    Flags
	}{
		{"session", "claude", "opus", "high", Flags{}},
		{"worker", "claude", "sonnet", "high", Flags{}},
		{"review", "claude", "opus", "high", Flags{}},
		{"quick", "claude", "sonnet", "medium", Flags{}},
		{"foo", "claude", "sonnet", "high", Flags{}},
		{"review", "codex", "gpt-5.6-sol", "xhigh", Flags{CLI: "codex"}},
		{"review", "claude", "m", "e", Flags{Model: "m", Effort: "e"}},
		{"review", "codex", "m", "xhigh", Flags{CLI: "codex", Model: "m"}},
	}
	for _, c := range cases {
		out, err := Resolve(c.role, c.flags, d, noPresets(t), "/x/proj")
		if err != nil {
			t.Fatal(err)
		}
		got := out.Decision
		if got.CLI != c.cli || got.Model != c.model || got.Effort != c.effort {
			t.Errorf("%s %+v: got %s/%s/%s, want %s/%s/%s", c.role, c.flags, got.CLI, got.Model, got.Effort, c.cli, c.model, c.effort)
		}
	}
}

func TestResolve_OriginsAndWarnings(t *testing.T) {
	out, err := Resolve("foo", Flags{Effort: "low"}, defs(t), noPresets(t), "/x/proj")
	if err != nil {
		t.Fatal(err)
	}
	if out.Decision.Registered || len(out.Warnings) != 1 || !strings.Contains(out.Warnings[0], `"foo"`) {
		t.Errorf("registered %v warnings %v", out.Decision.Registered, out.Warnings)
	}
	o := out.Decision.Origin
	if o.CLI != LayerPreset || o.Model != LayerCLI || o.Effort != LayerFlag {
		t.Errorf("origin = %+v", o)
	}
	if got := out.Decision.Command.Start[4]; got != "proj" {
		t.Errorf("start = %v, want {dir} = proj", out.Decision.Command.Start)
	}
}

func TestResolve_EffortOnEffortlessCLI(t *testing.T) {
	out, err := Resolve("worker", Flags{CLI: "kimi", Effort: "high"}, defs(t), noPresets(t), "/x")
	if err != nil {
		t.Fatal(err)
	}
	if out.Decision.Effort != "" || out.Decision.Origin.Effort != "" || len(out.Warnings) != 1 {
		t.Errorf("decision %+v warnings %v", out.Decision, out.Warnings)
	}
}

func TestResolve_UnknownCLI(t *testing.T) {
	if _, err := Resolve("worker", Flags{CLI: "nope"}, defs(t), noPresets(t), "/x"); err == nil || !strings.Contains(err.Error(), `unknown CLI "nope"`) {
		t.Errorf("err = %v", err)
	}
}

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestSelectPreset_OrderAndOrigins(t *testing.T) {
	root, repo := t.TempDir(), t.TempDir()
	writeFile(t, filepath.Join(repo, ".git", "HEAD"), "")
	writeFile(t, filepath.Join(repo, "gig.yaml"), "preset: claude-kimi\n")
	writeFile(t, filepath.Join(root, "config.yaml"), "preset: claude-codex\n")
	ps, err := presets.Load(root, repo)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		flag, name, origin, path string
	}{
		{"codex", "codex", OriginFlag, ""},
		{"", "claude-codex", OriginConfig, ""},
	}
	for _, c := range cases {
		sel, _, err := selectPreset(c.flag, ps)
		if err != nil || sel.name != c.name || sel.origin != c.origin || sel.path != c.path {
			t.Errorf("flag %q: %+v, %v; want %s from %s", c.flag, sel, err, c.name, c.origin)
		}
	}
	// Without config.yaml the repo's preset applies, and it knows its path.
	ps, err = presets.Load(t.TempDir(), repo)
	if err != nil {
		t.Fatal(err)
	}
	sel, warnings, err := selectPreset("", ps)
	if err != nil || sel.name != "claude-kimi" || sel.origin != OriginRepo || sel.path != filepath.Join(repo, "gig.yaml") || len(warnings) != 0 {
		t.Errorf("repo: %+v, %v, %v", sel, warnings, err)
	}
	// With nothing named, the shipped claude is built in.
	sel, _, err = selectPreset("", noPresets(t))
	if err != nil || sel.name != "claude" || sel.origin != OriginBuiltin {
		t.Errorf("default: %+v, %v", sel, err)
	}
}

func TestSelectPreset_UndefinedNamesSkipAndFlagFails(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "config.yaml"), "preset: nope\n")
	ps, err := presets.Load(root, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	sel, warnings, err := selectPreset("", ps)
	if err != nil || sel.name != "claude" || len(warnings) != 1 ||
		warnings[0] != `config.yaml names preset "nope", which is not defined; skipped` {
		t.Errorf("%+v, %v, %v", sel, warnings, err)
	}
	if _, _, err := selectPreset("nope", ps); err == nil || err.Error() != `unknown preset "nope" (known: claude, claude-codex, claude-kimi, codex)` {
		t.Errorf("err = %v", err)
	}
	if _, _, err := selectPreset("bad/name", ps); err == nil || !strings.Contains(err.Error(), "invalid preset name") {
		t.Errorf("err = %v", err)
	}
}

func TestResolve_PresetModelComesFromTheRoleOnly(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "presets", "pin.yaml"), "extends: claude\nroles:\n  worker: { model: haiku }\n")
	ps, err := presets.Load(root, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for role, want := range map[string]string{"worker": "haiku", "review": "opus", "quick": "sonnet"} {
		out, err := Resolve(role, Flags{Preset: "pin"}, defs(t), ps, "/x")
		if err != nil {
			t.Fatal(err)
		}
		if out.Decision.Model != want || out.Decision.Preset != "pin" {
			t.Errorf("%s: model %q preset %q, want %q", role, out.Decision.Model, out.Decision.Preset, want)
		}
	}
}
