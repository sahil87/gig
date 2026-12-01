package clis

import (
	"reflect"
	"testing"
)

func TestSubstitute(t *testing.T) {
	full := Vars{Model: "m", Effort: "e", Dir: "proj", Role: "worker"}
	cases := []struct {
		name string
		argv []string
		vars Vars
		want []string
	}{
		{"all four", []string{"x", "{model}", "{effort}", "{dir}", "--r={role}"}, full, []string{"x", "m", "e", "proj", "--r=worker"}},
		{"empty arg and its bare flag drop", []string{"x", "--model", "{model}", "-v"}, Vars{}, []string{"x", "-v"}},
		{"empty inside a flag=value drops only that arg", []string{"x", "-a", "--m={model}"}, Vars{}, []string{"x"}}, // -a is a bare flag right before it
		{"previous arg with its own placeholder stays", []string{"x", "--n={dir}", "{model}"}, Vars{Dir: "d"}, []string{"x", "--n=d"}},
		{"previous non-flag stays", []string{"x", "y", "{model}"}, Vars{}, []string{"x", "y"}},
		{"no placeholders untouched", []string{"a", "-b", "c"}, Vars{}, []string{"a", "-b", "c"}},
		{"two placeholders, one empty, drops the arg", []string{"x", "{model}:{effort}"}, Vars{Model: "m"}, []string{"x"}},
	}
	for _, c := range cases {
		if got := Substitute(c.argv, c.vars); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: Substitute(%v) = %v, want %v", c.name, c.argv, got, c.want)
		}
	}
}

func TestSubstituteDoesNotModifyInput(t *testing.T) {
	in := []string{"x", "--model", "{model}"}
	Substitute(in, Vars{})
	if !reflect.DeepEqual(in, []string{"x", "--model", "{model}"}) {
		t.Errorf("input mutated: %v", in)
	}
}

func TestHasPlaceholder(t *testing.T) {
	if !HasPlaceholder([]string{"a", "x={effort}"}, PlaceholderEffort) || HasPlaceholder([]string{"a"}, PlaceholderEffort) {
		t.Error("HasPlaceholder wrong")
	}
}
