package menu

import (
	"fmt"
	"strings"
	"syscall"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/sahil87/gig/internal/proc"
)

// spinInterval is how often the loading spinner turns.
const spinInterval = 100 * time.Millisecond

// Services supplies the effects requested by the menu. Preview uses the
// displayed row's preset with the selected overrides. Models may be slow: it
// runs outside the event loop.
type Services struct {
	Tab     func(string) ([]Row, error)
	Models  func(string) ModelList
	Preview func(Row, Selection) []string
}

// Result tells the caller what to do after the terminal has been restored.
// TooSmall is set when the window became too small for the menu.
type Result struct {
	Selection   *Selection
	PrintRoster bool
	ExitCode    int
	TooSmall    *WindowTooSmall
}

// WindowTooSmall names the window the menu needs and the one it got.
type WindowTooSmall struct {
	NeedWidth, NeedHeight int
	Width, Height         int
}

func (w *WindowTooSmall) Error() string {
	return fmt.Sprintf("the menu needs a window of at least %dx%d; this one is %dx%d",
		w.NeedWidth, w.NeedHeight, w.Width, w.Height)
}

// checkWindow reports whether a window fits the table of roles roles. The
// height needed is the one at the window's width, or at MinWidth when the
// window is narrower.
func checkWindow(width, height, roles int) *WindowTooSmall {
	need := MinHeight(max(width, MinWidth), roles)
	if width >= MinWidth && height >= need {
		return nil
	}
	return &WindowTooSmall{NeedWidth: MinWidth, NeedHeight: need, Width: width, Height: height}
}

// Messages the program receives besides Bubble Tea's own.
type (
	modelsLoaded struct {
		request int
		list    ModelList
	}
	spinTick   struct{ request int }
	stopSignal struct{ sig syscall.Signal }
)

// program is the Bubble Tea model of the menu. The state machine decides
// what each key does; the program carries out the actions, follows the
// window size and keeps the frame its View returns.
type program struct {
	state         *State
	services      Services
	color         bool
	measure       func() (width, height int, err error)
	width, height int
	lines         []string
	done          bool
	result        Result
}

func newProgram(s *State, services Services, color bool, measure func() (int, int, error)) *program {
	p := &program{state: s, services: services, color: color, measure: measure}
	if width, height, err := measure(); err == nil {
		p.width, p.height = width, height
	}
	p.refresh()
	return p
}

func (p *program) Init() tea.Cmd {
	return p.fit(p.width, p.height)
}

func (p *program) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if p.done {
		return p, nil // a key after the one that closed the menu
	}
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		return p, p.fit(msg.Width, msg.Height)
	case tea.KeyPressMsg:
		return p, p.press(msg)
	case modelsLoaded:
		if p.state.ModelsLoaded(msg.request, msg.list) {
			return p, p.refresh()
		}
	case spinTick:
		if p.state.Spin(msg.request) {
			return p, tea.Batch(p.refresh(), spin(msg.request))
		}
	case stopSignal:
		return p, p.close(signalResult(msg.sig))
	}
	return p, nil
}

func (p *program) View() tea.View {
	view := tea.NewView(strings.Join(p.lines, "\n"))
	view.AltScreen = true
	return view
}

// press acts on a key in the window size in force now. A resize notification
// may still be on its way, so the window is measured first.
func (p *program) press(msg tea.KeyPressMsg) tea.Cmd {
	width, height, err := p.measure()
	if err != nil {
		return p.close(Result{PrintRoster: true})
	}
	if width != p.width || height != p.height {
		if cmd := p.fit(width, height); cmd != nil {
			return cmd
		}
	}
	key, ok := keyOf(msg)
	if !ok {
		return nil
	}
	return p.act(p.state.Handle(key))
}

func (p *program) act(action Action) tea.Cmd {
	switch action.Kind {
	case Quit:
		return p.close(Result{PrintRoster: true})
	case Interrupt:
		return p.close(signalResult(syscall.SIGINT))
	case Start:
		return p.close(Result{Selection: &action.Selection})
	case LoadTab:
		rows, err := p.services.Tab(action.Preset)
		message := ""
		if err != nil {
			message = err.Error()
		}
		p.state.SetTab(action.Preset, rows, message)
	case LoadModels:
		models, cli, request := p.services.Models, action.CLI, action.Request
		lookup := func() tea.Msg { return modelsLoaded{request, models(cli)} }
		return tea.Batch(p.refresh(), lookup, spin(request))
	}
	return p.refresh()
}

func spin(request int) tea.Cmd {
	return tea.Tick(spinInterval, func(time.Time) tea.Msg { return spinTick{request} })
}

// fit draws the menu for a window size, or closes it to the roster when the
// window is smaller than the menu needs.
func (p *program) fit(width, height int) tea.Cmd {
	p.width, p.height = width, height
	if tooSmall := checkWindow(width, height, len(p.state.tabs[0].rows)); tooSmall != nil {
		return p.close(Result{PrintRoster: true, TooSmall: tooSmall})
	}
	return p.refresh()
}

// refresh redraws the frame. A frame taller than the window closes the menu.
func (p *program) refresh() tea.Cmd {
	var preview []string
	if row, sel, ok := p.state.Current(); ok && p.services.Preview != nil && (sel.Model != "" || sel.Effort != "") {
		preview = p.services.Preview(row, sel)
	}
	p.lines = p.state.Frame(p.width, p.color, preview)
	if len(p.lines) > p.height {
		tooSmall := &WindowTooSmall{NeedWidth: MinWidth, NeedHeight: len(p.lines), Width: p.width, Height: p.height}
		return p.close(Result{PrintRoster: true, TooSmall: tooSmall})
	}
	return nil
}

func (p *program) close(result Result) tea.Cmd {
	p.done, p.result = true, result
	return tea.Quit
}

func signalResult(sig syscall.Signal) Result {
	return Result{ExitCode: proc.SignalExitStatus(sig), PrintRoster: sig == syscall.SIGINT}
}
