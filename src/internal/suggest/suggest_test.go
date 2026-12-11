package suggest

import "testing"

func TestDistance(t *testing.T) {
	for _, tc := range []struct {
		a, b string
		want int
	}{
		{"", "", 0},
		{"fast", "fast", 0},
		{"sesion", "session", 1},
		{"session", "sesion", 1},
		{"last", "fast", 1},
		{"fsat", "fast", 1},
		{"fxsty", "fast", 2},
		{"workrs", "worker", 2},
		{"Session", "session", 1},
		{"a界", "界a", 1},
		{"sessni", "session", 2},
		{"completni", "completion", 2},
		{"claude-coxd-kimi", "claude-codex-kimi", 2},
		{"ca", "abc", 2},
		{"abc", "ca", 2},
		{"界ø", "øλ界", 2},
	} {
		if got := Distance(tc.a, tc.b); got != tc.want {
			t.Errorf("Distance(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestNearest(t *testing.T) {
	for _, tc := range []struct {
		name, typed string
		candidates  []string
		want        string
	}{
		{"five characters", "fxsty", []string{"fast"}, ""},
		{"six characters", "workrs", []string{"worker"}, "worker"},
		{"five runes", "界uibs", []string{"界uick"}, ""},
		{"transposition", "fsat", []string{"fast"}, "fast"},
		{"overlapping edits", "sessni", []string{"session"}, "session"},
		{"case difference", "Session", []string{"session"}, "session"},
		{"tie keeps first", "cat", []string{"cut", "bat"}, "cut"},
		{"closer candidate wins", "sesion", []string{"sessions", "session"}, "session"},
		{"equal ignored", "fast", []string{"fast"}, ""},
		{"empty candidates", "fast", nil, ""},
		{"far name", "triage", []string{"fast", "review", "session", "worker"}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := Nearest(tc.typed, tc.candidates)
			if got != tc.want || ok != (tc.want != "") {
				t.Errorf("Nearest(%q, %q) = %q, %v; want %q, %v", tc.typed, tc.candidates, got, ok, tc.want, tc.want != "")
			}
		})
	}
}

func TestClause(t *testing.T) {
	if got, want := Clause("x"), `; did you mean "x"?`; got != want {
		t.Errorf("Clause(\"x\") = %q, want %q", got, want)
	}
}
