package menu

import (
	"context"
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/sahil87/gig/internal/proc"
	"github.com/sahil87/gig/internal/resolve"
)

// A view the matrix presses keys in, and how to reach it.
type view int

const (
	tableView view = iota
	modelView
)

func (v view) String() string { return [...]string{"table", "model list"}[v] }

// matrixRows are three roles, so Up and Down reach different rows.
func matrixRows() []Row {
	rows := fixtureRows()
	return append(rows, Row{Decision: resolve.Decision{Role: "review", Preset: "claude", CLI: "claude", Model: "opus"}})
}

// matrixProgram is a program in the given view, with three roles and three
// tabs, after a setup that gives every acting key a distinct visible effect:
// in the table the first row's effort is overridden (so x clears it and e
// moves it on); in the model list the filter is "o" and the cursor is on the
// second match (so both arrows move).
func matrixProgram(t *testing.T, v view) *program {
	t.Helper()
	win := &window{80, 24}
	p := newProgram(New("test", matrixRows(), []string{"claude", "codex"}), Services{
		Tab:    func(string) ([]Row, error) { return matrixRows(), nil },
		Models: func(context.Context, *proc.Reaper, string) ModelList { return fixtureModels() },
	}, false, win.size)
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
// exists, and what it does in each view. A nil models outcome means the key
// types into the filter: the text the terminal delivered, or typed when the
// terminal delivered none.
type keyRow struct {
	name          string
	main, keypad  tea.KeyPressMsg
	table, models *outcome
	typed         string
}

func keyRows() []keyRow {
	none := tea.KeyPressMsg{}
	o := func(out outcome) *outcome { return &out }
	return []keyRow{
		{"Up", key(tea.KeyUp), key(tea.KeyKpUp), o(shows("row up", "> review")), o(shows("pick up", "> sonnet")), ""},
		{"Down", key(tea.KeyDown), key(tea.KeyKpDown), o(shows("row down", "> quick")), o(shows("pick down", "> étoile")), ""},
		{"Left", key(tea.KeyLeft), key(tea.KeyKpLeft), o(shows("tab left", "[codex]")), o(nothing), ""},
		{"Right", key(tea.KeyRight), key(tea.KeyKpRight), o(shows("tab right", "[claude•]")), o(nothing), ""},
		{"h", text('h'), none, o(shows("tab left", "[codex]")), nil, "h"},
		{"j", text('j'), none, o(shows("row down", "> quick")), nil, "j"},
		{"k", text('k'), none, o(shows("row up", "> review")), nil, "k"},
		{"l", text('l'), none, o(shows("tab right", "[claude•]")), nil, "l"},
		{"2", text('2'), key(tea.KeyKp2), o(shows("row 2", "> quick")), nil, "2"},
		{"3", text('3'), key(tea.KeyKp3), o(shows("row 3", "> review")), nil, "3"},
		{"9", text('9'), key(tea.KeyKp9), o(nothing), nil, "9"}, // no ninth row
		{"Enter", key(tea.KeyEnter), key(tea.KeyKpEnter), o(start), o(lacks("choose", "filter:", "enter start")), ""},
		{"m", text('m'), none, o(shows("load models", "loading")), nil, "m"},
		{"e", text('e'), none, o(shows("next effort", "low*")), nil, "e"},
		{"x", text('x'), none, o(lacks("reset", "*", "> session")), nil, "x"},
		{"q", text('q'), none, o(quit), nil, "q"},
		{"Escape", key(tea.KeyEscape), none, o(quit), o(lacks("back", "filter:", "enter start")), ""},
		{"Backspace", key(tea.KeyBackspace), none, o(nothing), o(shows("erase", "filter: _")), ""},
		{"text é", text('é'), none, o(nothing), nil, "é"},
		{"text U+FFFD", text('\ufffd'), none, o(nothing), nil, "\ufffd"},
		{"text no-break space", text('\u00a0'), none, o(nothing), nil, "\u00a0"},
		{"text 👍🏽", tea.KeyPressMsg{Code: 0x1f44d, Text: "👍🏽"}, none, o(nothing), nil, "👍🏽"},
		{"keypad +", tea.KeyPressMsg{}, key(tea.KeyKpPlus), o(nothing), nil, "+"},
		{"keypad decimal as comma", tea.KeyPressMsg{}, tea.KeyPressMsg{Code: tea.KeyKpDecimal, Text: ","}, o(nothing), nil, "."},
	}
}

// delivered is a key as a terminal sends it under a lock state: with Caps
// Lock, a letter's text is upper case while its code stays the base key.
func delivered(msg tea.KeyPressMsg, lock tea.KeyMod) tea.KeyPressMsg {
	if lock&tea.ModCapsLock != 0 && len(msg.Text) == 1 && msg.Text[0] >= 'a' && msg.Text[0] <= 'z' {
		msg.Text = strings.ToUpper(msg.Text)
	}
	msg.Mod |= lock
	return msg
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
						msg := delivered(form.msg, lock.mod)
						msg.Mod |= chord.mod
						want := k.table
						if v == modelView {
							want = k.models
						}
						if want == nil {
							typed := msg.Text
							if typed == "" {
								typed = k.typed
							}
							filtered := shows("filter "+typed, "filter: o"+typed+"_")
							want = &filtered
						}
						if chord.mod != 0 {
							want = &nothing
							if k.name == "h" && chord.name == "Ctrl" && v == modelView {
								erase := shows("erase", "filter: _") // Ctrl-H is Backspace
								want = &erase
							}
						}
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
		{"a broken start before U+FFFD", "\xef\xef\xbf\xbd", "filter: o\ufffd_"},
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

func TestShiftedLettersAreNotTableKeys(t *testing.T) {
	// As in the study's mock, only the lower-case letters are bound: Shift+Q
	// does nothing in the table and types Q in the filter.
	shiftQ := tea.KeyPressMsg{Code: 'q', ShiftedCode: 'Q', Text: "Q", Mod: tea.ModShift}
	p := matrixProgram(t, tableView)
	before := screen(p)
	if update(p, shiftQ); p.done || screen(p) != before {
		t.Errorf("Shift+Q acted in the table: done %v", p.done)
	}
	p = matrixProgram(t, modelView)
	if update(p, shiftQ); !strings.Contains(screen(p), "filter: oQ_") {
		t.Errorf("Shift+Q did not type Q:\n%s", screen(p))
	}
}
