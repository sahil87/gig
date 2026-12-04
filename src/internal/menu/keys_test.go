package menu

import (
	"context"
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/sahil87/gig/internal/proc"
)

// A view the matrix presses keys in, and how to reach it.
type view int

const (
	tableView view = iota
	modelView
)

func (v view) String() string { return [...]string{"table", "model list"}[v] }

// matrixProgram is a program in the given view, after a setup that gives
// every acting key a visible effect: in the table the first row's effort is
// overridden (so x clears it and e moves it on); in the model list the
// filter is "o" and the cursor is on the second match (so both arrows move).
func matrixProgram(t *testing.T, v view) *program {
	t.Helper()
	p, _ := testProgram(t, Services{
		Tab:    func(string) ([]Row, error) { return fixtureRows(), nil },
		Models: func(context.Context, *proc.Reaper, string) ModelList { return fixtureModels() },
	})
	if v == tableView {
		update(p, text('e'))
		return p
	}
	pressModels(t, p) // the answer is delivered below, without running the lookup
	update(p, modelsLoaded{request: p.state.loading.id, list: fixtureModels()})
	update(p, text('o'))
	update(p, key(tea.KeyDown))
	return p
}

// An outcome is what a key did, checked against the program after the key.
type outcome struct {
	name  string
	check func(p *program, before string) bool
}

func shows(name, want string) outcome {
	return outcome{name, func(p *program, _ string) bool { return !p.done && strings.Contains(screen(p), want) }}
}

func lacks(name, gone, want string) outcome {
	return outcome{name, func(p *program, _ string) bool {
		return !p.done && !strings.Contains(screen(p), gone) && strings.Contains(screen(p), want)
	}}
}

var (
	nothing = outcome{"nothing", func(p *program, before string) bool { return !p.done && screen(p) == before }}
	quit    = outcome{"quit to the roster", func(p *program, _ string) bool {
		return p.done && p.result.PrintRoster && p.result.ExitCode == 0 && p.result.Selection == nil
	}}
	start = outcome{"start the agent", func(p *program, _ string) bool {
		return p.done && p.result.Selection != nil && p.result.Selection.Role == "session"
	}}
)

// keyRow is one acting key: its main-block form, its keypad form when one
// exists, and what it does in each view.
type keyRow struct {
	name          string
	main, keypad  tea.KeyPressMsg
	table, models outcome
}

func keyRows() []keyRow {
	none := tea.KeyPressMsg{}
	filter := func(typed string) outcome { return shows("filter "+typed, "filter: o"+typed+"_") }
	return []keyRow{
		{"Up", key(tea.KeyUp), key(tea.KeyKpUp), shows("row up", "> quick"), shows("pick up", "> sonnet")},
		{"Down", key(tea.KeyDown), key(tea.KeyKpDown), shows("row down", "> quick"), shows("pick down", "> étoile")},
		{"Left", key(tea.KeyLeft), key(tea.KeyKpLeft), shows("tab left", "[claude•]"), nothing},
		{"Right", key(tea.KeyRight), key(tea.KeyKpRight), shows("tab right", "[claude•]"), nothing},
		{"h", text('h'), none, shows("tab left", "[claude•]"), filter("h")},
		{"j", text('j'), none, shows("row down", "> quick"), filter("j")},
		{"k", text('k'), none, shows("row up", "> quick"), filter("k")},
		{"l", text('l'), none, shows("tab right", "[claude•]"), filter("l")},
		{"2", text('2'), key(tea.KeyKp2), shows("row 2", "> quick"), filter("2")},
		{"9", text('9'), key(tea.KeyKp9), nothing, filter("9")}, // no ninth row
		{"Enter", key(tea.KeyEnter), key(tea.KeyKpEnter), start, lacks("choose", "filter:", "enter start")},
		{"m", text('m'), none, shows("load models", "loading"), filter("m")},
		{"e", text('e'), none, shows("next effort", "low*"), filter("e")},
		{"x", text('x'), none, lacks("reset", "*", "> session"), filter("x")},
		{"q", text('q'), none, quit, filter("q")},
		{"Escape", key(tea.KeyEscape), none, quit, lacks("back", "filter:", "enter start")},
		{"Backspace", key(tea.KeyBackspace), none, nothing, shows("erase", "filter: _")},
		{"text é", text('é'), none, nothing, filter("é")},
		{"text U+FFFD", text('�'), none, nothing, filter("�")},
		{"text 👍🏽", tea.KeyPressMsg{Code: 0x1f44d, Text: "👍🏽"}, none, nothing, filter("👍🏽")},
		{"keypad +", tea.KeyPressMsg{}, key(tea.KeyKpPlus), nothing, filter("+")},
	}
}

var locks = []struct {
	name string
	mod  tea.KeyMod
}{
	{"no lock", 0},
	{"Caps Lock", tea.ModCapsLock},
	{"Num Lock", tea.ModNumLock},
	{"Caps and Num Lock", tea.ModCapsLock | tea.ModNumLock},
}

var chords = []struct {
	name string
	mod  tea.KeyMod
}{
	{"", 0}, {"Ctrl", tea.ModCtrl}, {"Alt", tea.ModAlt}, {"Meta", tea.ModMeta},
}

// TestKeyMatrix presses every acting key, in its main-block and keypad
// forms, under every lock state and chord, in both views, and checks what
// happened. A chord is inert except for the explicit bindings: Ctrl-H is
// Backspace (Ctrl-C has its own test).
func TestKeyMatrix(t *testing.T) {
	rows := 0
	for _, k := range keyRows() {
		for _, form := range []struct {
			name string
			msg  tea.KeyPressMsg
		}{{"main", k.main}, {"keypad", k.keypad}} {
			if form.msg.Code == 0 {
				continue // no such form
			}
			for _, lock := range locks {
				for _, chord := range chords {
					for _, v := range []view{tableView, modelView} {
						want := k.table
						if v == modelView {
							want = k.models
						}
						if chord.mod != 0 {
							want = nothing
							if k.name == "h" && chord.name == "Ctrl" && v == modelView {
								want = shows("erase", "filter: _") // Ctrl-H is Backspace
							}
						}
						msg := form.msg
						msg.Mod |= lock.mod | chord.mod
						name := fmt.Sprintf("%s/%s/%s/%s%s", v, k.name, form.name, lock.name, strings.TrimPrefix(" "+chord.name, " "))
						rows++
						t.Run(name, func(t *testing.T) {
							p := matrixProgram(t, v)
							before := screen(p)
							update(p, msg)
							if !want.check(p, before) {
								t.Errorf("want %s; done %v, result %+v, screen:\n%s", want.name, p.done, p.result, screen(p))
							}
						})
					}
				}
			}
		}
	}
	t.Logf("%d rows", rows)
}

func TestCtrlCUnderEveryLockState(t *testing.T) {
	for _, lock := range append(locks, struct {
		name string
		mod  tea.KeyMod
	}{"Scroll Lock", tea.ModScrollLock}) {
		for _, where := range []string{"table", "model list", "loading"} {
			t.Run(lock.name+"/"+where, func(t *testing.T) {
				release := make(chan struct{})
				defer close(release)
				p, _ := testProgram(t, slowModels(release))
				switch where {
				case "model list":
					p, _ = testProgram(t, Services{Models: func(context.Context, *proc.Reaper, string) ModelList { return fixtureModels() }})
					update(p, lookupResult(t, pressModels(t, p)))
				case "loading":
					pressModels(t, p)
				}
				if cmd := update(p, tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl | lock.mod}); !quits(cmd) {
					t.Fatal("Ctrl-C did not close the menu")
				}
				if p.result.ExitCode != 130 || !p.result.PrintRoster {
					t.Errorf("Ctrl-C result = %+v", p.result)
				}
			})
		}
	}
}

// unknownBytes is input as Bubble Tea's decoder hands on bytes it does not
// take for text: one event per byte, each the rune of the byte's value.
func unknownBytes(p *program, data string) {
	for i := 0; i < len(data); i++ {
		update(p, uv.UnknownEvent(string(rune(data[i]))))
	}
}

func TestReplacementCharacterThroughTheDecoder(t *testing.T) {
	for _, tc := range []struct {
		name, input, want string
	}{
		{"valid U+FFFD", "\xef\xbf\xbd", "filter: o\ufffd_"},
		{"a lone continuation byte", "\xbf", "filter: o_"},
		{"a truncated character", "\xef\xbf", "filter: o_"},
		{"an overlong encoding", "\xc0\xaf", "filter: o_"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := matrixProgram(t, modelView)
			unknownBytes(p, tc.input)
			update(p, text('x')) // a key between bytes ends any partial character
			if want := strings.Replace(tc.want, "_", "x_", 1); !strings.Contains(screen(p), want) {
				t.Errorf("screen lacks %q:\n%s", want, screen(p))
			}
		})
	}
}
