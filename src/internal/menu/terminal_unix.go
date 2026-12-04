//go:build unix

package menu

import (
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	tea "charm.land/bubbletea/v2"
	"golang.org/x/term"
)

// stopSignals close the menu through the program, so the terminal is restored
// before gig exits with 128 plus the signal number. In raw mode Ctrl-C is a
// key, so SIGINT arrives only from outside.
var stopSignals = []os.Signal{syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGQUIT, syscall.SIGTSTP}

// Terminal is a terminal on all three streams that is large enough for the menu.
type Terminal struct {
	input, output *os.File
	color         bool
}

// OpenTerminal checks the streams without changing their state. It returns
// neither a terminal nor a size when the streams or TERM cannot show a menu,
// and the window it needs when only the window is too small.
func OpenTerminal(stdin io.Reader, stdout, stderr io.Writer, roleCount int) (*Terminal, *WindowTooSmall) {
	if name := os.Getenv("TERM"); name == "" || name == "dumb" {
		return nil, nil
	}
	for _, stream := range []any{stdin, stdout, stderr} {
		file, ok := stream.(*os.File)
		if !ok || !term.IsTerminal(int(file.Fd())) {
			return nil, nil
		}
	}
	_, noColor := os.LookupEnv("NO_COLOR")
	t := &Terminal{input: stdin.(*os.File), output: stderr.(*os.File), color: !noColor}
	width, height, err := t.size()
	if err != nil {
		return nil, nil
	}
	if tooSmall := checkWindow(width, height, roleCount); tooSmall != nil {
		return nil, tooSmall
	}
	return t, nil
}

func (t *Terminal) size() (int, int, error) { return term.GetSize(int(t.output.Fd())) }

// Run shows the menu on the alternate screen of stderr until it closes. When
// Run returns, the terminal is back in the mode and on the screen gig found
// it in, so the caller can print the roster or exec the agent directly.
func (t *Terminal) Run(s *State, services Services) (Result, error) {
	model := newProgram(s, services, t.color, t.size)
	defer model.shutdown()
	program := tea.NewProgram(model,
		tea.WithInput(t.input), tea.WithOutput(t.output), tea.WithoutSignalHandler())

	// Stay subscribed until Run has returned: a signal that arrives while
	// the terminal is being restored is then dropped instead of killing gig
	// before the restore.
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, stopSignals...)
	defer signal.Stop(signals)
	finished := make(chan struct{})
	defer close(finished)
	go func() {
		for {
			select {
			case sig := <-signals:
				program.Send(stopSignal{sig.(syscall.Signal)})
			case <-finished:
				return
			}
		}
	}()

	if _, err := program.Run(); err != nil {
		return Result{}, fmt.Errorf("the menu stopped: %w", err)
	}
	return model.result, nil
}
