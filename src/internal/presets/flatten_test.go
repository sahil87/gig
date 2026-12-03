package presets

import (
	"fmt"
	"strings"
	"testing"
)

// ns builds a lookup over literal presets.
func ns(m map[string]Preset) lookupFunc {
	return func(name string) (Preset, bool) { p, ok := m[name]; return p, ok }
}

func TestFlatten_ChildOverParentPerField(t *testing.T) {
	get := ns(map[string]Preset{
		"parent": {Description: "parent", Roles: map[string]RolePick{
			"worker": {CLI: "codex", Model: "pm", Effort: "low"},
			"review": {Effort: "medium"},
		}},
		"child": {Description: "child", Extends: "parent", Roles: map[string]RolePick{
			"worker": {Model: "cm"},
			"quick":  {CLI: "kimi"},
		}},
	})
	flat, err := flatten("child", get)
	if err != nil {
		t.Fatal(err)
	}
	if flat.Description != "child" {
		t.Errorf("description = %q, want the child's own", flat.Description)
	}
	want := map[string]RolePick{
		"worker": {CLI: "codex", Model: "cm", Effort: "low"},
		"review": {Effort: "medium"},
		"quick":  {CLI: "kimi"},
	}
	for role, pick := range want {
		if flat.Roles[role] != pick {
			t.Errorf("%s = %+v, want %+v", role, flat.Roles[role], pick)
		}
	}
	// A child with no description of its own does not inherit one.
	get = ns(map[string]Preset{"p": {Description: "p"}, "c": {Extends: "p"}})
	if flat, _ := flatten("c", get); flat.Description != "" {
		t.Errorf("description = %q", flat.Description)
	}
}

// chain builds n presets p1 -> p2 -> ... -> pn, the last one extending nothing.
func chain(n int) lookupFunc {
	m := map[string]Preset{}
	for i := 1; i <= n; i++ {
		p := Preset{}
		if i < n {
			p.Extends = fmt.Sprintf("p%d", i+1)
		}
		m[fmt.Sprintf("p%d", i)] = p
	}
	return ns(m)
}

func TestChainOf_LimitIsFivePresetsCountingTheChild(t *testing.T) {
	got, err := chainOf("p1", chain(5))
	if err != nil || strings.Join(got, ",") != "p1,p2,p3,p4,p5" {
		t.Errorf("five long: %v, %v", got, err)
	}
	_, err = chainOf("p1", chain(6))
	if !isChainKind(err, chainTooLong) || !strings.Contains(err.Error(), "longer than 5") {
		t.Errorf("six long: %v", err)
	}
}

func TestChainOf_CycleAndMissing(t *testing.T) {
	cycle := ns(map[string]Preset{"a": {Extends: "b"}, "b": {Extends: "a"}, "self": {Extends: "self"}})
	for _, name := range []string{"a", "self"} {
		if _, err := chainOf(name, cycle); !isChainKind(err, chainCycle) {
			t.Errorf("%s: err = %v, want a cycle", name, err)
		}
	}
	_, err := chainOf("orphan", ns(map[string]Preset{"orphan": {Extends: "ghost"}}))
	if !isChainKind(err, chainMissing) || !strings.Contains(err.Error(), "ghost") {
		t.Errorf("missing parent: %v", err)
	}
	if isChainKind(nil, chainCycle) {
		t.Error("nil is no chain error")
	}
}

func TestFlat_CLIFor(t *testing.T) {
	f := Flat{Roles: map[string]RolePick{"worker": {CLI: "codex"}, "session": {CLI: "claude"}, "review": {CLI: "agy"}}}
	for role, want := range map[string]string{"session": "claude", "orchestrator": "claude", "worker": "codex", "review": "agy", "quick": "codex", "custom": "codex"} {
		if got := f.CLIFor(role); got != want {
			t.Errorf("CLIFor(%s) = %q, want %q", role, got, want)
		}
	}
	// Roles with no CLI on their own entry or their parent have no preset CLI.
	if got := (Flat{Roles: map[string]RolePick{"session": {CLI: "codex"}}}).CLIFor("review"); got != "" {
		t.Errorf("review = %q, want none", got)
	}
	if got := (Flat{Roles: map[string]RolePick{"worker": {CLI: "codex"}}}).CLIFor("session"); got != "" {
		t.Errorf("session = %q, want none (the worker's CLI does not flow to session)", got)
	}
	if got := (Flat{Roles: map[string]RolePick{"worker": {CLI: "codex"}}}).CLIFor("orchestrator"); got != "" {
		t.Errorf("orchestrator = %q, want none (the worker's CLI does not flow to orchestrator)", got)
	}
}
