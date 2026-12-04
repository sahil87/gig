package menu

import (
	"context"
	"fmt"
	"strings"
	"syscall"
	"time"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/sahil87/gig/internal/proc"
	"github.com/sahil87/gig/internal/render"
)

const (
	// spinInterval is how often the loading spinner turns.
	spinInterval = 100 * time.Millisecond
	// reapLimit bounds how long closing the menu waits for killed discovery
	// processes to be reaped. A killed process is reaped at once; the limit
	// only keeps a wedged one from holding up the exit.
	reapLimit = time.Second
)

// Services supplies the effects requested by the menu. Preview uses the
// displayed row's preset with the selected overrides. Models may be slow: it
// runs outside the event loop. It must kill its child processes when its
// context ends, and start them only through the reaper, which the menu stops
// and waits on before it returns.
type Services struct {
	Tab     func(string) ([]Row, error)
	Models  func(context.Context, *proc.Reaper, string) ModelList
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

// checkWindow reports whether a window fits the table of roles roles, and
// if not, the smallest window that does: as wide as the key legend when the
// window is, so the legend stays on one line, else MinWidth and a line more
// for the wrapped legend. The eligibility check and the message both use it.
func checkWindow(width, height, roles int) *WindowTooSmall {
	needWidth := MinWidth
	if legend := render.DisplayWidth(tableKeys); width >= legend {
		needWidth = legend
	}
	need := MinHeight(needWidth, roles)
	if width >= needWidth && height >= need {
		return nil
	}
	return &WindowTooSmall{NeedWidth: needWidth, NeedHeight: need, Width: width, Height: height}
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
	text          utf8Input
	lines         []string
	done          bool
	result        Result

	// The model lookups still running belong to the program: shutdown
	// cancels them, and reaper counts the processes they started.
	lookupCtx    context.Context
	cancelLookup context.CancelFunc
	reaper       proc.Reaper
}

func newProgram(s *State, services Services, color bool, measure func() (int, int, error)) *program {
	p := &program{state: s, services: services, color: color, measure: measure}
	p.lookupCtx, p.cancelLookup = context.WithCancel(context.Background())
	p.remeasure()
	return p
}

func (p *program) Init() tea.Cmd {
	if p.done {
		return tea.Quit // the window shrank before the menu started
	}
	return nil
}

// shutdown ends the model lookups still running so that no discovery process
// outlives the menu, whether gig then exits or execs. Cancelling kills each
// lookup's process group at once, and Stop waits until those processes are
// reaped and lets no new one start.
//
// It does not wait for the lookups themselves. A lookup that is not waiting
// on a process is reading or writing a file (a CLI's settings, the model
// cache), which can block indefinitely, on a FIFO or a stalled mount. Such a
// goroutine holds nothing that outlives gig: when gig exits it ends with the
// process, and when gig execs the agent the kernel discards it with the old
// image, while Go opens every file close-on-exec, so the agent inherits none
// of its descriptors. The model cache is written to a temporary file and
// renamed into place, so an abandoned write can leave a stray temporary
// file but never a half-written entry.
func (p *program) shutdown() {
	p.cancelLookup()
	p.reaper.Stop(reapLimit)
}

func (p *program) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if p.done {
		return p, nil // a key after the one that closed the menu
	}
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		// Measure instead of trusting the message, which carries a default
		// in place of a dimension of 0.
		return p, p.remeasure()
	case tea.KeyPressMsg:
		p.text.reset()
		return p, p.press(msg)
	case uv.UnknownEvent:
		if key, ok := p.text.add(string(msg)); ok {
			return p, p.press(key)
		}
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
	if cmd := p.remeasure(); p.done {
		return cmd
	}
	in, ok := normalise(msg)
	if !ok {
		return nil
	}
	if in.text != "" && p.state.Type(in.text) {
		return p.refresh()
	}
	if in.key == 0 {
		return nil
	}
	return p.act(p.state.Handle(in.key))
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
		return tea.Batch(p.refresh(), p.lookup(action.CLI, action.Request), spin(action.Request))
	}
	return p.refresh()
}

// lookup returns the command that runs a model lookup. The lookup begins when
// Bubble Tea runs the command, outside the event loop, which also recovers a
// panic in it and restores the terminal. It runs under the program's context
// and reaper, so shutdown can end it without waiting for it.
func (p *program) lookup(cli string, request int) tea.Cmd {
	models, ctx, reaper := p.services.Models, p.lookupCtx, &p.reaper
	return func() tea.Msg { return modelsLoaded{request, models(ctx, reaper, cli)} }
}

func spin(request int) tea.Cmd {
	return tea.Tick(spinInterval, func(time.Time) tea.Msg { return spinTick{request} })
}

// remeasure reads the window's size from the terminal and fits the menu to
// it. Every size the menu draws at passes through here and fit.
func (p *program) remeasure() tea.Cmd {
	width, height, err := p.measure()
	if err != nil {
		return p.close(Result{PrintRoster: true})
	}
	if p.lines != nil && width == p.width && height == p.height {
		return nil
	}
	return p.fit(width, height)
}

// fit draws the menu for a window size, or closes it to the roster, without
// building a frame, when the window is smaller than the menu needs.
func (p *program) fit(width, height int) tea.Cmd {
	p.width, p.height = width, height
	if tooSmall := checkWindow(width, height, len(p.state.tabs[0].rows)); tooSmall != nil {
		return p.close(Result{PrintRoster: true, TooSmall: tooSmall})
	}
	return p.refresh()
}

// refresh redraws the frame. A frame taller than the window closes the menu.
func (p *program) refresh() tea.Cmd {
	if p.done {
		return nil
	}
	var preview []string
	if row, sel, ok := p.state.Current(); ok && p.services.Preview != nil && (sel.Model != "" || sel.Effort != "") {
		preview = p.services.Preview(row, sel)
	}
	p.lines = p.state.Frame(p.width, p.color, preview)
	if len(p.lines) > p.height {
		tooSmall := &WindowTooSmall{NeedWidth: p.width, NeedHeight: len(p.lines), Width: p.width, Height: p.height}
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
