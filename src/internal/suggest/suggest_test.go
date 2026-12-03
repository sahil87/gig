package suggest

import "testing"

func TestDistance(t *testing.T) {
	for _, tc := range []struct {
		a, b string
		want int
	}{
		{"", "", 0},
		{"quick", "quick", 0},
		{"sesion", "session", 1},
		{"session", "sesion", 1},
		{"quack", "quick", 1},
		{"quikc", "quick", 1},
		{"quibs", "quick", 2},
		{"workrs", "worker", 2},
		{"Session", "session", 1},
		{"a界", "界a", 1},
		{"sessni", "session", 2},
		{"completni", "completion", 2},
		{"claude-coxd", "claude-codex", 2},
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
		{"five characters", "quibs", []string{"quick"}, ""},
		{"six characters", "workrs", []string{"worker"}, "worker"},
		{"five runes", "界uibs", []string{"界uick"}, ""},
		{"transposition", "quikc", []string{"quick"}, "quick"},
		{"overlapping edits", "sessni", []string{"session"}, "session"},
		{"case difference", "Session", []string{"session"}, "session"},
		{"tie keeps first", "cat", []string{"cut", "bat"}, "cut"},
		{"closer candidate wins", "sesion", []string{"sessions", "session"}, "session"},
		{"equal ignored", "quick", []string{"quick"}, ""},
		{"empty candidates", "quick", nil, ""},
		{"far name", "triage", []string{"quick", "review", "session", "worker"}, ""},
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
