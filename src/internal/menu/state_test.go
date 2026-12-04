package menu

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sahil87/gig/internal/clis"
	"github.com/sahil87/gig/internal/resolve"
)

func fixtureRows() []Row {
	return []Row{
		{Decision: resolve.Decision{
			Role: "session", Preset: "claude", CLI: "claude", Model: "opus", Effort: "high",
			Can:     clis.Can{Effort: []string{"low", "high", "max"}},
			Command: resolve.Command{Start: []string{"claude", "--permission-mode", "bypassPermissions", "-n", "two words"}},
			Origin:  resolve.Origin{Preset: resolve.OriginHook, PresetHook: "test", PresetDetail: "workspace"},
		}},
		{Decision: resolve.Decision{Role: "quick", Preset: "claude", CLI: "kimi"}},
	}
}

func fixtureModels() ModelList {
	answer := ModelList{Source: "the 24-hour cache", Models: []Model{
		{ID: "sonnet", Label: "Sonnet", Default: true},
		{ID: "opus", Label: "Opus"},
		{ID: "étoile", Label: "Bright Star"},
	}}
	for i := 3; i < 12; i++ {
		answer.Models = append(answer.Models, Model{ID: fmt.Sprintf("model-%d", i), Label: "Other Model"})
	}
	return answer
}

func pick(t *testing.T, s *State) Selection {
	t.Helper()
	_, sel, ok := s.Current()
	if !ok {
		t.Fatal("no selected role")
	}
	return sel
}

func TestTableMovement(t *testing.T) {
	for _, tc := range []struct {
		key  Key
		role string
		tab  string
	}{
		{KeyUp, "quick", ""}, {'k', "quick", ""}, {KeyDown, "quick", ""}, {'j', "quick", ""},
		{'2', "quick", ""}, {'0', "session", ""}, {'9', "session", ""},
		{KeyLeft, "session", "codex"}, {'h', "session", "codex"},
		{KeyRight, "session", "claude"}, {'l', "session", "claude"},
	} {
		t.Run(fmt.Sprint(tc.key), func(t *testing.T) {
			s := New("test", fixtureRows(), []string{"claude", "codex"})
			action := s.Handle(tc.key)
			if tc.tab != "" {
				if action.Kind != LoadTab || action.Preset != tc.tab {
					t.Fatalf("action = %+v", action)
				}
				s.SetTab(action.Preset, fixtureRows(), "")
			}
			got := pick(t, s)
			if got.Role != tc.role || got.Preset != tc.tab {
				t.Fatalf("selection = %+v, want %s / %s", got, tc.role, tc.tab)
			}
		})
	}
}

func TestTableOverridesAndActions(t *testing.T) {
	s := New("test", fixtureRows(), []string{"claude"})
	s.Handle('e')
	if got := pick(t, s).Effort; got != "max" {
		t.Fatalf("effort = %q", got)
	}
	s.Handle('j')
	s.Handle('e')
	mustContain(t, s.Frame(80, false, nil), "kimi takes no effort level: its definition lists none")
	s.Handle('k')
	tab := s.Handle('l')
	s.SetTab(tab.Preset, fixtureRows(), "")
	if pick(t, s).Effort != "" {
		t.Fatal("here override leaked to a preset tab")
	}
	if action := s.Handle('h'); action.Kind != Stay || pick(t, s).Effort != "max" {
		t.Fatalf("return to here = %+v / %+v", action, pick(t, s))
	}
	if action := s.Handle('l'); action.Kind != Stay {
		t.Fatalf("tab loaded twice: %+v", action)
	}
	s.Handle('h')
	s.Handle('e')
	s.Handle('e')
	if pick(t, s).Effort != "" {
		t.Fatal("cycling to the base effort should clear its override")
	}
	s.Handle('e')
	s.Handle('x')
	if action := s.Handle(KeyEnter); action.Kind != Start || action.Selection.Effort != "" || action.Selection.Role != "session" {
		t.Fatalf("start = %+v", action)
	}
	for key, want := range map[Key]ActionKind{'q': Quit, KeyEscape: Quit, KeyInterrupt: Interrupt} {
		if got := s.Handle(key).Kind; got != want {
			t.Errorf("key %d: action %v, want %v", key, got, want)
		}
	}
}

func TestFailedTabDoesNotLaunch(t *testing.T) {
	s := New("test", fixtureRows(), []string{"broken"})
	s.Handle(KeyRight)
	s.SetTab("broken", nil, "unknown CLI")
	mustContain(t, s.Frame(80, false, nil), "unknown CLI")
	for _, key := range []Key{KeyEnter, 'm', 'e', 'x'} {
		if got := s.Handle(key).Kind; got != Stay {
			t.Fatalf("key %d on failed tab: %v", key, got)
		}
	}
	s.Handle(KeyLeft)
	pick(t, s)
}

func TestPickerMovementAndEditing(t *testing.T) {
	s := New("test", fixtureRows(), nil)
	if a := s.Handle('m'); a.Kind != LoadModels || a.CLI != "claude" {
		t.Fatalf("m = %+v", a)
	}
	s.SetModels(fixtureModels())
	mustContain(t, s.Frame(80, false, nil), "12 models, from the 24-hour cache", "> opus", "current", "the CLI's default", "3 more below")
	s.Handle(KeyUp)
	s.Handle(KeyUp)
	mustContain(t, s.Frame(80, false, nil), "> sonnet")
	for range 13 {
		s.Handle(KeyDown)
	}
	mustContain(t, s.Frame(80, false, nil), "> model-11")
	for _, key := range "STAR" {
		s.Handle(Key(key))
	}
	mustContain(t, s.Frame(80, false, nil), "filter: STAR_", "> étoile")
	s.Handle('q')
	s.Handle('1')
	s.Handle('É')
	mustContain(t, s.Frame(80, false, nil), "nothing matches", "STARq1É_")
	s.Handle(KeyEnter)
	for range 3 {
		s.Handle(KeyBackspace)
	}
	mustContain(t, s.Frame(80, false, nil), "> étoile")
	if a := s.Handle(KeyInterrupt); a.Kind != Interrupt {
		t.Fatalf("Ctrl-C = %+v", a)
	}
	s.Handle(KeyEnter)
	if got := pick(t, s).Model; got != "étoile" {
		t.Fatalf("model = %q", got)
	}
	s.Handle('m')
	s.SetModels(fixtureModels())
	mustContain(t, s.Frame(80, false, nil), "> étoile", "current")
	s.Handle(KeyEscape)
	if got := pick(t, s).Model; got != "étoile" {
		t.Fatalf("Esc changed the model to %q", got)
	}
	s.Handle('m')
	s.SetModels(fixtureModels())
	s.Handle(KeyUp)
	s.Handle(KeyEnter)
	if got := pick(t, s).Model; got != "" {
		t.Fatalf("choosing base model left override %q", got)
	}
}

func mustContain(t *testing.T, frame []string, want ...string) {
	t.Helper()
	for _, value := range want {
		if !strings.Contains(strings.Join(frame, "\n"), value) {
			t.Errorf("frame missing %q:\n%s", value, strings.Join(frame, "\n"))
		}
	}
}

func TestEffortCycleVisitsDistinctValuesInDefinitionOrder(t *testing.T) {
	rows := fixtureRows()
	rows[0].Effort = "low"
	rows[0].Can.Effort = []string{"low", "low", "high", "low", "max", "high"}
	s := New("test", rows, nil)
	for _, want := range []string{"high", "max", "", "high"} {
		s.Handle('e')
		if got := pick(t, s).Effort; got != want {
			t.Fatalf("effort override = %q, want %q", got, want)
		}
	}
}

func TestEffortCycleSkipsEmptyEntries(t *testing.T) {
	t.Run("valid efforts around an empty entry", func(t *testing.T) {
		rows := fixtureRows()
		rows[0].Effort = "low"
		rows[0].Can.Effort = []string{"low", "", "high"}
		s := New("test", rows, nil)
		for _, want := range []string{"high", "", "high"} {
			s.Handle('e')
			if got := pick(t, s).Effort; got != want {
				t.Fatalf("effort override = %q, want %q", got, want)
			}
		}
	})
	t.Run("empty entries only", func(t *testing.T) {
		rows := fixtureRows()
		rows[0].Can.Effort = []string{"", ""}
		s := New("test", rows, nil)
		s.Handle('e')
		if got := pick(t, s).Effort; got != "" {
			t.Errorf("effort override = %q, want none", got)
		}
		mustContain(t, s.Frame(80, false, nil), "claude takes no effort level")
	})
}
