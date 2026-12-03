package presets

import (
	"slices"
	"strings"
	"testing"
)

func TestMarshal_StableOrderAndQuoting(t *testing.T) {
	p := Preset{
		Description: "true", // a string that YAML would read as a boolean
		Extends:     "claude",
		Roles: map[string]RolePick{
			"quick":   {Effort: "low", Model: "mq", CLI: "codex"},
			"session": {CLI: "claude"},
			"worker":  {Model: "m"},
			"review":  {CLI: "codex"},
		},
	}
	want := `description: "true"
extends: claude
roles:
  session:
    cli: claude
  worker:
    model: m
  review:
    cli: codex
  quick:
    cli: codex
    model: mq
    effort: low
`
	got, err := Marshal(p)
	if err != nil || string(got) != want {
		t.Errorf("Marshal =\n%s(err %v)\nwant\n%s", got, err, want)
	}
	// Whatever is written reads back identically.
	back, err := decodeYAML(got)
	if err != nil || back.Description != "true" || back.Roles["quick"] != p.Roles["quick"] {
		t.Errorf("round trip: %+v, %v", back, err)
	}
}

func TestMarshal_EmptyPresetIsAnEmptyMapping(t *testing.T) {
	got, err := Marshal(Preset{})
	if err != nil || string(got) != "{}\n" {
		t.Errorf("Marshal = %q, %v", got, err)
	}
	if back, err := decodeYAML(got); err != nil || back.Extends != "" || len(back.Roles) != 0 {
		t.Errorf("round trip: %+v, %v", back, err)
	}
}

func TestDecodeYAML_IsStrict(t *testing.T) {
	bad := map[string]string{
		"unknown key":      "colour: red\n",
		"unknown pick key": "roles:\n  worker: { speed: fast }\n",
		"wrong type":       "roles: 5\n",
		"bad extends":      "extends: bad/name\n",
		"bad role name":    "roles:\n  \"bad role\": { cli: codex }\n",
		"not yaml":         "roles: [unclosed\n",
	}
	for name, body := range bad {
		if _, err := decodeYAML([]byte(body)); err == nil {
			t.Errorf("%s: accepted %q", name, body)
		}
	}
	if p, err := decodeYAML([]byte("")); err != nil || len(p.Roles) != 0 {
		t.Errorf("an empty file is an empty preset: %+v, %v", p, err)
	}
}

func TestParseJSON(t *testing.T) {
	p, err := ParseJSON([]byte(` {"description":"d","extends":"claude","roles":{"worker":{"cli":"codex"}}} `))
	if err != nil || p.Description != "d" || p.Extends != "claude" || p.Roles["worker"].CLI != "codex" {
		t.Errorf("got %+v, %v", p, err)
	}
	for _, in := range []string{"", "  ", "[]", "null", `{"colour":"red"}`, `{"description":5}`,
		`{"roles":{"worker":{"speed":1}}}`, `{} {}`, `{"roles":`} {
		if _, err := ParseJSON([]byte(in)); err == nil || !strings.Contains(err.Error(), "") {
			t.Errorf("ParseJSON(%q) accepted", in)
		}
	}
}

func TestRoleNames_ShippedFirstThenAlphabetical(t *testing.T) {
	m := map[string]RolePick{"zed": {}, "quick": {}, "alpha": {}, "session": {}, "review": {}}
	got := strings.Join(roleNames(m), " ")
	if got != "session review quick alpha zed" {
		t.Errorf("order = %s", got)
	}
}

func TestParseField(t *testing.T) {
	good := map[string]Field{
		"description":  {top: "description"},
		"extends":      {top: "extends"},
		"worker.cli":   {role: "worker", name: "cli"},
		"review.model": {role: "review", name: "model"},
		"quick.effort": {role: "quick", name: "effort"},
		"custom_1.cli": {role: "custom_1", name: "cli"},
	}
	for path, want := range good {
		if got, err := ParseField(path); err != nil || got != want {
			t.Errorf("ParseField(%q) = %+v, %v", path, got, err)
		}
	}
	for _, path := range []string{"", "bogus", "worker", "worker.speed", ".cli", "a.b.cli", "bad/role.cli", "worker."} {
		if _, err := ParseField(path); err == nil {
			t.Errorf("ParseField(%q) accepted", path)
		}
	}
}

func TestField_ApplyAndClear(t *testing.T) {
	p := Preset{Roles: map[string]RolePick{}}
	for path, value := range map[string]string{"worker.cli": "codex", "worker.model": "m", "description": "d", "extends": "claude"} {
		f, _ := ParseField(path)
		f.apply(&p, value)
	}
	if p.Description != "d" || p.Extends != "claude" || p.Roles["worker"] != (RolePick{CLI: "codex", Model: "m"}) {
		t.Fatalf("after apply: %+v", p)
	}
	for _, path := range []string{"worker.cli", "worker.model", "description", "extends"} {
		f, _ := ParseField(path)
		f.clear(&p)
	}
	if p.Description != "" || p.Extends != "" || len(p.Roles) != 0 {
		t.Errorf("after clear: %+v; an empty role must be removed", p)
	}
}

func TestFieldPaths(t *testing.T) {
	want := []string{
		"description", "extends",
		"worker.cli", "worker.model", "worker.effort",
		"triage.cli", "triage.model", "triage.effort",
	}
	got := FieldPaths([]string{"worker", "triage"})
	if !slices.Equal(got, want) {
		t.Errorf("FieldPaths = %q, want %q", got, want)
	}
	for _, path := range got {
		if _, err := ParseField(path); err != nil {
			t.Errorf("ParseField(%q): %v", path, err)
		}
	}
}
