//go:build unix

package menu

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
	"golang.org/x/term"

	"github.com/sahil87/gig/internal/proc"
)

const (
	escapeDelay = 50 * time.Millisecond
	pollDelay   = 50 * time.Millisecond
	maxKeyBytes = 32
	hideCursor  = "\x1b[?25l"
	showCursor  = "\x1b[?25h"
	cursorUpFmt = "\x1b[%dA"
	eraseLine   = "\x1b[2K"
	cursorDown  = "\x1b[B"
	toBottom    = "\x1b[65535B" // a terminal's row count is a uint16
)

// Services supplies the effects requested by the menu. Preview uses the
// displayed row's preset with the selected overrides.
type Services struct {
	Tab     func(string) ([]Row, error)
	Models  func(string) ModelList
	Preview func(Row, Selection) []string
}

// Result tells the caller what to do after the terminal has been restored.
type Result struct {
	Selection   *Selection
	PrintRoster bool
	ExitCode    int
}

type Terminal struct {
	input, output *os.File
	minHeight     int
	width, height int
	color         bool
	painted       int  // the hidden cursor is parked at the start of these rows
	frameMoved    bool // a resize may have moved those rows out of our reach
}

// OpenTerminal checks the streams without changing their state.
func OpenTerminal(stdin io.Reader, stdout, stderr io.Writer, roleCount int) *Terminal {
	if name := os.Getenv("TERM"); name == "" || name == "dumb" {
		return nil
	}
	for _, stream := range []any{stdin, stdout, stderr} {
		file, ok := stream.(*os.File)
		if !ok || !term.IsTerminal(int(file.Fd())) {
			return nil
		}
	}
	_, noColor := os.LookupEnv("NO_COLOR")
	t := &Terminal{
		input: stdin.(*os.File), output: stderr.(*os.File),
		minHeight: fixedRows + roleCount, color: !noColor,
	}
	if !t.sizeFits() {
		return nil
	}
	return t
}

func (t *Terminal) sizeFits() bool {
	var err error
	t.width, t.height, err = term.GetSize(int(t.output.Fd()))
	fits := err == nil && t.width >= minWidth && t.height >= max(t.minHeight, t.painted)
	if !fits && t.painted > 0 {
		t.frameMoved = true
	}
	return fits
}

// Run owns raw mode and the screen only while the menu is open. In particular,
// the caller can exec directly after a successful Run.
func (t *Terminal) Run(s *State, services Services) (result Result, err error) {
	signals := make(chan os.Signal, 8)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGQUIT, syscall.SIGTSTP, syscall.SIGWINCH)
	defer signal.Stop(signals)

	fd := int(t.input.Fd())
	saved, err := term.MakeRaw(fd)
	if err != nil {
		return Result{PrintRoster: true}, nil
	}
	defer func() {
		rawErr := term.Restore(fd, saved)
		var screenErr error
		if t.painted > 0 {
			_, screenErr = io.WriteString(t.output, t.finishScreen())
		}
		err = errors.Join(err, rawErr, screenErr)
	}()
	return t.loop(s, services, signals)
}

func (t *Terminal) loop(s *State, services Services, signals <-chan os.Signal) (Result, error) {
	repaint := true
	var keys keyInput
	for {
		select {
		case sig := <-signals:
			if sig != syscall.SIGWINCH {
				return signalResult(sig.(syscall.Signal)), nil
			}
			repaint = true
		default:
		}
		if repaint {
			// Key input can arrive before the resize signal. Measure the
			// window on every draw so the new frame never uses the old size.
			if !t.sizeFits() {
				return Result{PrintRoster: true}, nil
			}
			fits, err := t.draw(s, services)
			if err != nil || !fits {
				return Result{PrintRoster: !fits}, err
			}
			repaint = false
		}

		key, err := keys.read(int(t.input.Fd()))
		if err != nil {
			return Result{}, fmt.Errorf("reading menu input: %w", err)
		}
		if key != 0 {
			if !t.sizeFits() {
				return Result{PrintRoster: true}, nil
			}
			result, done := applyAction(s, services, s.Handle(key))
			if done {
				return result, nil
			}
			repaint = true
		}
	}
}

func applyAction(s *State, services Services, action Action) (Result, bool) {
	switch action.Kind {
	case Quit:
		return Result{PrintRoster: true}, true
	case Interrupt:
		return signalResult(syscall.SIGINT), true
	case Start:
		return Result{Selection: &action.Selection}, true
	case LoadTab:
		rows, err := services.Tab(action.Preset)
		message := ""
		if err != nil {
			message = err.Error()
		}
		s.SetTab(action.Preset, rows, message)
	case LoadModels:
		s.SetModels(services.Models(action.CLI))
	}
	return Result{}, false
}

func signalResult(sig syscall.Signal) Result {
	return Result{ExitCode: proc.SignalExitStatus(sig), PrintRoster: sig == syscall.SIGINT}
}

func (t *Terminal) draw(s *State, services Services) (bool, error) {
	var preview []string
	if row, sel, ok := s.Current(); ok && s.picker == nil && (sel.Model != "" || sel.Effort != "") {
		preview = services.Preview(row, sel)
	}
	lines := s.Frame(t.width, t.color, preview)
	if len(lines) > t.height {
		return false, nil
	}
	prefix := "\r\n" + hideCursor // preserve any unterminated output
	if t.painted > 0 {
		prefix = t.erasePainted()
	}
	// End the last row explicitly without advancing past it, which could
	// scroll the first row out of view when the frame fills the window.
	t.painted = len(lines)
	park := "\r" + fmt.Sprintf(cursorUpFmt, t.painted-1)
	_, err := io.WriteString(t.output, prefix+strings.Join(lines, "\r\n")+park)
	return true, err
}

// erasePainted clears only the rows of the old frame and returns to its start.
func (t *Terminal) erasePainted() string {
	steps := t.painted - 1
	return strings.Repeat(eraseLine+cursorDown, steps) + eraseLine + fmt.Sprintf(cursorUpFmt, steps)
}

func (t *Terminal) finishScreen() string {
	if t.sizeFits() && !t.frameMoved {
		return t.erasePainted() + showCursor
	}
	// The old frame's rows are no longer known. Append output on a fresh
	// line so the fallback cannot overwrite or erase text from the shell.
	return toBottom + "\r\n" + showCursor
}

type keyInput struct {
	data     []byte
	deadline time.Time
}

// read consumes at most one byte from the terminal per poll so input typed
// after Enter is still available to the agent that inherits stdin.
func (k *keyInput) read(fd int) (Key, error) {
	if key, n := decodeKey(k.data, !time.Now().Before(k.deadline)); n > 0 {
		k.data = k.data[n:]
		return key, nil
	}
	timeout := pollDelay
	if len(k.data) > 0 {
		timeout = min(timeout, time.Until(k.deadline))
	}
	watch := []unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}}
	n, err := unix.Poll(watch, int(max(0, timeout.Round(time.Millisecond)/time.Millisecond)))
	if errors.Is(err, unix.EINTR) || n == 0 && err == nil {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return k.readByte(fd)
}

func (k *keyInput) readByte(fd int) (Key, error) {
	var next [1]byte
	n, err := unix.Read(fd, next[:])
	if errors.Is(err, unix.EINTR) || errors.Is(err, unix.EAGAIN) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	if n == 0 {
		return 0, io.EOF
	}
	k.data = append(k.data, next[0])
	k.deadline = time.Now().Add(escapeDelay)
	if key, used := decodeKey(k.data, len(k.data) >= maxKeyBytes); used > 0 {
		k.data = k.data[used:]
		return key, nil
	}
	return 0, nil
}
