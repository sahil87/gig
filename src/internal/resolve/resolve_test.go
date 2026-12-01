package resolve

import (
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
