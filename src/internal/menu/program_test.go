package menu

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/sahil87/gig/internal/proc"
	"github.com/sahil87/gig/internal/render"
)

// window is the terminal size the program measures before a key acts.
type window struct{ width, height int }

func (w *window) size() (int, int, error) { return w.width, w.height, nil }

func testProgram(t *testing.T, services Services) (*program, *window) {
	t.Helper()
	win := &window{80, 24}
	p := newProgram(New("test", fixtureRows(), []string{"claude"}), services, false, win.size)
	if cmd := update(p, tea.WindowSizeMsg{Width: win.width, Height: win.height}); cmd != nil {
		t.Fatalf("a fitting window returned a command: %v", cmd())
	}
	return p, win
}

func update(p *program, msg tea.Msg) tea.Cmd {
	model, cmd := p.Update(msg)
	if model != p {
		panic("Update replaced the model")
	}
	return cmd
}

func screen(p *program) string { return p.View().Content }

func key(code rune) tea.KeyPressMsg { return tea.KeyPressMsg{Code: code} }

func text(r rune) tea.KeyPressMsg { return tea.KeyPressMsg{Code: r, Text: string(r)} }

var ctrlC = tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}

// messages runs a command and the commands of any batch it returns.
func messages(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}
	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		var out []tea.Msg
		for _, c := range batch {
			out = append(out, messages(c)...)
		}
		return out
	}
	return []tea.Msg{msg}
}

func quits(cmd tea.Cmd) bool {
	msgs := messages(cmd)
	return len(msgs) == 1 && msgs[0] == tea.QuitMsg{}
}

func TestProgramDrawsOnTheAlternateScreen(t *testing.T) {
	p, _ := testProgram(t, Services{})
	view := p.View()
	if !view.AltScreen {
		t.Error("the menu is not on the alternate screen")
	}
	if view.Cursor != nil {
		t.Error("the menu shows the terminal cursor")
	}
	if want := strings.Join(p.state.Frame(80, false, nil), "\n"); view.Content != want {
		t.Errorf("view =\n%s\nwant the state's frame:\n%s", view.Content, want)
	}
}

func TestProgramMapsKeysToActions(t *testing.T) {
	for _, tc := range []struct {
		name string
		keys []tea.KeyPressMsg
		want string
	}{
		{"down", []tea.KeyPressMsg{key(tea.KeyDown)}, "> quick"},
		{"up wraps", []tea.KeyPressMsg{key(tea.KeyUp)}, "> quick"},
		{"j", []tea.KeyPressMsg{text('j')}, "> quick"},
		{"k", []tea.KeyPressMsg{text('k')}, "> quick"},
		{"row number", []tea.KeyPressMsg{text('2')}, "> quick"},
		{"right", []tea.KeyPressMsg{key(tea.KeyRight)}, "[claude•]"},
		{"l", []tea.KeyPressMsg{text('l')}, "[claude•]"},
		{"left wraps", []tea.KeyPressMsg{key(tea.KeyLeft)}, "[claude•]"},
		{"h", []tea.KeyPressMsg{text('h')}, "[claude•]"},
		{"effort", []tea.KeyPressMsg{text('e')}, "max*"},
		{"reset", []tea.KeyPressMsg{text('e'), text('x')}, "typed    gig session\n"},
		{"unbound keys change nothing", []tea.KeyPressMsg{text('z'), key(tea.KeyTab), {Code: 'z', Mod: tea.ModCtrl}}, "> session"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var tabs []string
			p, _ := testProgram(t, Services{Tab: func(preset string) ([]Row, error) {
				tabs = append(tabs, preset)
				return fixtureRows(), nil
			}})
			for _, k := range tc.keys {
				if cmd := update(p, k); cmd != nil {
					t.Fatalf("key %v returned a command", k)
				}
			}
			if !strings.Contains(screen(p)+"\n", tc.want) {
				t.Errorf("screen missing %q:\n%s", tc.want, screen(p))
			}
			if strings.Contains(tc.want, "[claude") && (len(tabs) != 1 || tabs[0] != "claude") {
				t.Errorf("tab lookups = %q, want one for claude", tabs)
			}
		})
	}
}

func TestProgramExitKeys(t *testing.T) {
	for _, tc := range []struct {
		name string
		key  tea.KeyPressMsg
		want Result
	}{
		{"q", text('q'), Result{PrintRoster: true}},
		{"Escape", key(tea.KeyEscape), Result{PrintRoster: true}},
		{"Ctrl-C", ctrlC, Result{PrintRoster: true, ExitCode: 130}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, _ := testProgram(t, Services{})
			if cmd := update(p, tc.key); !quits(cmd) {
				t.Fatal("the key did not quit")
			}
			if p.result.Selection != nil || p.result.PrintRoster != tc.want.PrintRoster || p.result.ExitCode != tc.want.ExitCode {
				t.Errorf("result = %+v, want %+v", p.result, tc.want)
			}
		})
	}

	t.Run("Enter", func(t *testing.T) {
		p, _ := testProgram(t, Services{})
		update(p, text('e'))
		if cmd := update(p, key(tea.KeyEnter)); !quits(cmd) {
			t.Fatal("Enter did not quit")
		}
		// A key that arrives after Enter cannot change what starts.
		update(p, text('q'))
		sel := p.result.Selection
		if sel == nil || sel.Role != "session" || sel.Effort != "max" || p.result.PrintRoster || p.result.ExitCode != 0 {
			t.Errorf("result = %+v, selection %+v", p.result, sel)
		}
	})
}

func TestProgramStopSignals(t *testing.T) {
	for _, tc := range []struct {
		sig    syscall.Signal
		code   int
		roster bool
	}{
		{syscall.SIGINT, 130, true},
		{syscall.SIGTERM, 143, false},
		{syscall.SIGHUP, 129, false},
		{syscall.SIGTSTP, 128 + int(syscall.SIGTSTP), false},
	} {
		t.Run(tc.sig.String(), func(t *testing.T) {
			p, _ := testProgram(t, Services{})
			if cmd := update(p, stopSignal{tc.sig}); !quits(cmd) {
				t.Fatal("the signal did not quit")
			}
			if p.result.ExitCode != tc.code || p.result.PrintRoster != tc.roster || p.result.Selection != nil {
				t.Errorf("result = %+v, want exit %d, roster %v", p.result, tc.code, tc.roster)
			}
		})
	}
}

func TestProgramWindowSize(t *testing.T) {
	for _, tc := range []struct {
		name          string
		width, height int
		need          string
	}{
		{"narrow", 59, 24, "60x16"},
		{"short", 80, fixedRows + 1, "60x15"},
		{"short with a wrapped legend", 60, fixedRows + 2, "60x16"},
	} {
		t.Run(tc.name+" closes to the roster", func(t *testing.T) {
			p, win := testProgram(t, Services{})
			win.width, win.height = tc.width, tc.height
			if cmd := update(p, tea.WindowSizeMsg{Width: tc.width, Height: tc.height}); !quits(cmd) {
				t.Fatal("an undersized window did not close the menu")
			}
			if !p.result.PrintRoster || p.result.ExitCode != 0 || p.result.Selection != nil {
				t.Errorf("result = %+v", p.result)
			}
			want := fmt.Sprintf("the menu needs a window of at least %s; this one is %dx%d", tc.need, tc.width, tc.height)
			if p.result.TooSmall == nil || p.result.TooSmall.Error() != want {
				t.Errorf("size message = %v, want %q", p.result.TooSmall, want)
			}
		})
	}

	t.Run("the minimum window keeps the menu open", func(t *testing.T) {
		p, win := testProgram(t, Services{})
		win.width, win.height = 60, fixedRows+3
		if cmd := update(p, tea.WindowSizeMsg{Width: 60, Height: fixedRows + 3}); cmd != nil {
			t.Fatalf("a 60-column window closed the menu: %+v", p.result)
		}
		for _, want := range []string{"↑↓ role", "←→ preset", "m model", "e effort", "x reset", "enter start", "q quit"} {
			if !strings.Contains(screen(p), want) {
				t.Errorf("legend missing %q at 60 columns:\n%s", want, screen(p))
			}
		}
	})

	t.Run("the measured size wins over the notification", func(t *testing.T) {
		// Bubble Tea reports a fallback size, 24 lines, for a window of 0 lines.
		p, win := testProgram(t, Services{})
		win.width, win.height = 80, 0
		if cmd := update(p, tea.WindowSizeMsg{Width: 80, Height: 24}); !quits(cmd) {
			t.Fatal("a window of 0 lines did not close the menu")
		}
		want := "the menu needs a window of at least 60x15; this one is 80x0"
		if p.result.TooSmall == nil || p.result.TooSmall.Error() != want || !p.result.PrintRoster {
			t.Errorf("result = %+v, size %v, want %q", p.result, p.result.TooSmall, want)
		}
	})

	t.Run("a window that shrank before the menu started", func(t *testing.T) {
		for _, size := range [][2]int{{8, 24}, {80, 0}, {0, 0}} {
			win := &window{size[0], size[1]}
			p := newProgram(New("test", fixtureRows(), []string{"claude"}), Services{}, false, win.size)
			if p.lines != nil {
				t.Errorf("%dx%d: a frame was built: %q", size[0], size[1], p.lines)
			}
			if cmd := p.Init(); !quits(cmd) {
				t.Errorf("%dx%d: Init did not close the menu", size[0], size[1])
			}
			if p.result.TooSmall == nil || !p.result.PrintRoster || p.result.ExitCode != 0 {
				t.Errorf("%dx%d: result = %+v", size[0], size[1], p.result)
			}
		}
	})

	t.Run("a wider window widens the frame", func(t *testing.T) {
		rows := fixtureRows()
		rows[0].Command.Start = []string{"agent", "--label", strings.Repeat("long argument ", 20)}
		win := &window{120, 30}
		p := newProgram(New("test", rows, nil), Services{}, false, win.size)
		if cmd := update(p, tea.WindowSizeMsg{Width: 120, Height: 30}); cmd != nil {
			t.Fatal("a fitting window returned a command")
		}
		widest := 0
		for _, line := range strings.Split(screen(p), "\n") {
			widest = max(widest, render.DisplayWidth(line))
		}
		if widest <= 80 || widest > 120 {
			t.Errorf("widest line at 120 columns = %d", widest)
		}
	})
}

func TestProgramMeasuresTheWindowBeforeAKeyActs(t *testing.T) {
	for _, k := range []tea.KeyPressMsg{key(tea.KeyEnter), text('j')} {
		p, win := testProgram(t, Services{})
		// The window shrank, and the resize notification has not arrived.
		win.width = 59
		if cmd := update(p, k); !quits(cmd) {
			t.Fatalf("key %v acted in an undersized window", k)
		}
		if p.result.Selection != nil || !p.result.PrintRoster || p.result.ExitCode != 0 || p.result.TooSmall == nil {
			t.Errorf("result after key %v = %+v", k, p.result)
		}
	}
}

// slowModels blocks the model lookup until release is closed or the lookup
// is cancelled.
func slowModels(release <-chan struct{}) Services {
	return Services{Models: func(ctx context.Context, _ *proc.Reaper, _ string) ModelList {
		select {
		case <-release:
		case <-ctx.Done():
		}
		return fixtureModels()
	}}
}

func pressModels(t *testing.T, p *program) tea.Cmd {
	t.Helper()
	done := make(chan tea.Cmd, 1)
	go func() { done <- update(p, text('m')) }()
	select {
	case cmd := <-done:
		if cmd == nil {
			t.Fatal("m returned no command")
		}
		return cmd
	case <-time.After(time.Second):
		t.Fatal("m waited for the model lookup")
		return nil
	}
}

// lookupResult runs the commands m returned and keeps the lookup's answer.
func lookupResult(t *testing.T, cmd tea.Cmd) tea.Msg {
	t.Helper()
	for _, msg := range messages(cmd) {
		if _, ok := msg.(modelsLoaded); ok {
			return msg
		}
	}
	t.Fatal("m started no model lookup")
	return nil
}

func TestProgramShowsLoadingWhileTheModelLookupRuns(t *testing.T) {
	release := make(chan struct{})
	p, _ := testProgram(t, slowModels(release))
	cmd := pressModels(t, p)
	if s := screen(p); !strings.Contains(s, "loading") || !strings.Contains(s, spinnerFrames[0]) || strings.Contains(s, "enter start") {
		t.Fatalf("loading screen:\n%s", s)
	}
	if tick := update(p, spinTick{request: p.state.loading.id}); tick == nil || !strings.Contains(screen(p), spinnerFrames[1]) {
		t.Errorf("the spinner did not advance:\n%s", screen(p))
	}
	close(release)
	update(p, lookupResult(t, cmd))
	if s := screen(p); !strings.Contains(s, "12 models, from the 24-hour cache") || strings.Contains(s, "loading") {
		t.Errorf("model list after loading:\n%s", s)
	}
}

func TestProgramEscapeDuringLoadingDropsTheLateResult(t *testing.T) {
	release := make(chan struct{})
	p, _ := testProgram(t, slowModels(release))
	cmd := pressModels(t, p)
	request := p.state.loading.id
	if cmd := update(p, key(tea.KeyEscape)); cmd != nil {
		t.Fatal("Escape during loading quit the menu")
	}
	if s := screen(p); !strings.Contains(s, "enter start") || strings.Contains(s, "loading") {
		t.Fatalf("Escape did not return to the table:\n%s", s)
	}
	if tick := update(p, spinTick{request: request}); tick != nil {
		t.Error("the spinner kept ticking after Escape")
	}
	close(release)
	update(p, lookupResult(t, cmd))
	if s := screen(p); !strings.Contains(s, "enter start") || strings.Contains(s, "models, from") {
		t.Errorf("the late result changed the screen:\n%s", s)
	}
	if cmd := update(p, text('q')); !quits(cmd) {
		t.Error("q did not quit from the table after the late result")
	}
}

func TestProgramLoadingIgnoresOtherKeysAndHonorsCtrlC(t *testing.T) {
	release := make(chan struct{})
	defer close(release)
	p, _ := testProgram(t, slowModels(release))
	pressModels(t, p)
	for _, k := range []tea.KeyPressMsg{text('q'), key(tea.KeyEnter), text('j')} {
		if cmd := update(p, k); cmd != nil {
			t.Fatalf("key %v acted during loading", k)
		}
	}
	if !strings.Contains(screen(p), "loading") {
		t.Fatalf("a key left the loading screen:\n%s", screen(p))
	}
	if cmd := update(p, ctrlC); !quits(cmd) || p.result.ExitCode != 130 || !p.result.PrintRoster {
		t.Errorf("Ctrl-C during loading: %+v", p.result)
	}
}

func TestProgramPickerKeys(t *testing.T) {
	p, _ := testProgram(t, Services{Models: func(context.Context, *proc.Reaper, string) ModelList { return fixtureModels() }})
	update(p, lookupResult(t, pressModels(t, p)))
	for _, k := range []tea.KeyPressMsg{text('S'), text('T'), text('A'), text('R'), text('q'), key(tea.KeyBackspace)} {
		update(p, k)
	}
	if !strings.Contains(screen(p), "filter: STAR_") || !strings.Contains(screen(p), "> étoile") {
		t.Fatalf("filter:\n%s", screen(p))
	}
	update(p, tea.KeyPressMsg{Code: 'h', Mod: tea.ModCtrl}) // ^H is Backspace on some terminals
	update(p, text('é'))
	if !strings.Contains(screen(p), "filter: STAé_") {
		t.Fatalf("filter after ^H and é:\n%s", screen(p))
	}
	update(p, key(tea.KeyBackspace))
	update(p, text('R'))
	update(p, key(tea.KeyEnter))
	if !strings.Contains(screen(p), "étoile*") {
		t.Errorf("Enter did not choose the model:\n%s", screen(p))
	}
}

// shutdownWithin runs shutdown and fails when it takes longer than limit.
func shutdownWithin(t *testing.T, p *program, limit time.Duration) {
	t.Helper()
	done := make(chan struct{})
	go func() { p.shutdown(); close(done) }()
	select {
	case <-done:
	case <-time.After(limit):
		t.Fatalf("shutdown took longer than %v", limit)
	}
}

func TestProgramShutdownReapsDiscoveryProcesses(t *testing.T) {
	for _, tc := range []struct {
		name string
		keys []tea.KeyPressMsg
	}{
		{"loading", nil},
		{"dismissed with Escape", []tea.KeyPressMsg{key(tea.KeyEscape)}},
		{"after Enter", []tea.KeyPressMsg{key(tea.KeyEscape), key(tea.KeyEnter)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pids := make(chan int, 1)
			p, _ := testProgram(t, Services{Models: func(ctx context.Context, reaper *proc.Reaper, _ string) ModelList {
				// A discovery child that runs until it is killed.
				if !reaper.Begin() {
					return ModelList{}
				}
				defer reaper.End()
				cmd := exec.CommandContext(ctx, "sleep", "30")
				proc.Isolate(cmd)
				if err := cmd.Start(); err != nil {
					panic(err)
				}
				pids <- cmd.Process.Pid
				_ = cmd.Wait()
				return ModelList{}
			}})
			pressModels(t, p)
			pid := <-pids
			for _, k := range tc.keys {
				update(p, k)
			}
			shutdownWithin(t, p, 2*time.Second)
			if err := syscall.Kill(pid, 0); err != syscall.ESRCH {
				t.Errorf("the discovery process is still there after shutdown: %v", err)
			}
		})
	}
}

func TestProgramShutdownAbandonsAStalledRead(t *testing.T) {
	stalled := make(chan struct{}) // a read that never returns
	defer close(stalled)
	started := make(chan struct{})
	p, _ := testProgram(t, Services{Models: func(context.Context, *proc.Reaper, string) ModelList {
		close(started)
		<-stalled
		return ModelList{}
	}})
	pressModels(t, p)
	<-started
	shutdownWithin(t, p, 500*time.Millisecond)
}

func TestProgramShutdownStartsNoMoreProcesses(t *testing.T) {
	reapers := make(chan *proc.Reaper, 1)
	p, _ := testProgram(t, Services{Models: func(_ context.Context, reaper *proc.Reaper, _ string) ModelList {
		reapers <- reaper
		return ModelList{}
	}})
	pressModels(t, p)
	reaper := <-reapers
	shutdownWithin(t, p, 500*time.Millisecond)
	if reaper.Begin() {
		t.Error("a lookup could start a process after shutdown")
	}
}

func TestProgramTypesMultiRuneText(t *testing.T) {
	const thumbs = "\U0001f44d\U0001f3fd" // thumbs up with a skin tone
	p, _ := testProgram(t, Services{})
	before := screen(p)
	if cmd := update(p, tea.KeyPressMsg{Code: 0x1f44d, Text: thumbs}); cmd != nil || screen(p) != before {
		t.Errorf("multi-rune text acted on the table:\n%s", screen(p))
	}

	p, _ = testProgram(t, Services{Models: func(context.Context, *proc.Reaper, string) ModelList { return fixtureModels() }})
	update(p, lookupResult(t, pressModels(t, p)))
	update(p, text('a'))
	update(p, tea.KeyPressMsg{Code: 0x1f44d, Text: thumbs})
	update(p, text('b'))
	if !strings.Contains(screen(p), "filter: a"+thumbs+"b_") {
		t.Errorf("filter after multi-rune text:\n%s", screen(p))
	}
}

// modifiers are the modifier keys that turn a key into a chord the menu does
// not bind (Shift only changes the text a key types).
var modifiers = []tea.KeyMod{tea.ModCtrl, tea.ModAlt, tea.ModMeta, tea.ModSuper, tea.ModHyper}

func TestProgramIgnoresChordsInTheTable(t *testing.T) {
	for _, k := range []tea.KeyPressMsg{
		key(tea.KeyEnter), key(tea.KeyEscape), key(tea.KeyUp), key(tea.KeyDown), key(tea.KeyLeft), key(tea.KeyRight),
		text('m'), text('e'), text('x'), text('q'), text('j'), text('k'), text('h'), text('l'), text('2'),
	} {
		for _, mod := range modifiers {
			// Terminals differ in whether a chord carries the key's text.
			for _, chord := range []tea.KeyPressMsg{{Code: k.Code, Mod: mod}, {Code: k.Code, Text: k.Text, Mod: mod}} {
				p, _ := testProgram(t, Services{
					Tab:    func(string) ([]Row, error) { return fixtureRows(), nil },
					Models: func(context.Context, *proc.Reaper, string) ModelList { return fixtureModels() },
				})
				before := screen(p)
				if cmd := update(p, chord); cmd != nil || p.done || screen(p) != before {
					t.Errorf("%v with modifier %v acted: done %v, screen:\n%s", k.Code, mod, p.done, screen(p))
				}
			}
		}
	}
}

func TestProgramIgnoresChordsInTheModelList(t *testing.T) {
	for _, k := range []tea.KeyPressMsg{
		key(tea.KeyEnter), key(tea.KeyEscape), key(tea.KeyUp), key(tea.KeyDown), key(tea.KeyBackspace),
		text('s'), text('q'), text('é'), {Code: 0x1f44d, Text: "\U0001f44d\U0001f3fd"},
	} {
		for _, mod := range modifiers {
			if k.Code == 'h' && mod == tea.ModCtrl {
				continue // ^H is the explicit Backspace binding
			}
			p, _ := testProgram(t, Services{Models: func(context.Context, *proc.Reaper, string) ModelList { return fixtureModels() }})
			update(p, lookupResult(t, pressModels(t, p)))
			update(p, text('o'))
			before := screen(p)
			chord := k
			chord.Mod = mod
			if cmd := update(p, chord); cmd != nil || screen(p) != before {
				t.Errorf("%q (%v) with modifier %v acted in the model list:\n%s", k.Text, k.Code, mod, screen(p))
			}
		}
	}
}

func TestProgramChordBindings(t *testing.T) {
	p, _ := testProgram(t, Services{})
	if cmd := update(p, ctrlC); !quits(cmd) || p.result.ExitCode != 130 {
		t.Errorf("Ctrl-C = %+v", p.result)
	}
	p, _ = testProgram(t, Services{Models: func(context.Context, *proc.Reaper, string) ModelList { return fixtureModels() }})
	update(p, lookupResult(t, pressModels(t, p)))
	update(p, text('o'))
	update(p, text('p'))
	update(p, tea.KeyPressMsg{Code: 'h', Mod: tea.ModCtrl})
	if !strings.Contains(screen(p), "filter: o_") {
		t.Errorf("^H did not erase:\n%s", screen(p))
	}
}
