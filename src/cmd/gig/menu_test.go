//go:build unix

package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/charmbracelet/x/vt"
	"github.com/creack/pty"
)

// ttyCapture is one PTY. It keeps the raw bytes written to the terminal and
// draws them on a terminal emulator of the same size, which also answers the
// queries a terminal answers.
type ttyCapture struct {
	master, slave *os.File
	mu            sync.Mutex
	output        bytes.Buffer
	emulator      *vt.Emulator
}

func openMenuTTY(t *testing.T, size pty.Winsize) *ttyCapture {
	t.Helper()
	master, slave, err := pty.Open()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		slave.Close()
		master.Close()
	})
	if err := pty.Setsize(slave, &size); err != nil {
		t.Fatal(err)
	}
	tty := &ttyCapture{master: master, slave: slave, emulator: vt.NewEmulator(int(size.Cols), int(size.Rows))}
	t.Cleanup(func() { tty.emulator.Close() })
	go func() { _, _ = io.Copy(master, tty.emulator) }()
	go func() {
		var buf [4096]byte
		for {
			n, err := master.Read(buf[:])
			tty.mu.Lock()
			tty.output.Write(buf[:n])
			_, _ = tty.emulator.Write(buf[:n])
			tty.mu.Unlock()
			if err != nil {
				return
			}
		}
	}()
	return tty
}

// raw is everything written to the terminal, byte for byte.
func (tty *ttyCapture) raw() string {
	tty.mu.Lock()
	defer tty.mu.Unlock()
	return tty.output.String()
}

func (tty *ttyCapture) text() string { return strings.ReplaceAll(tty.raw(), "\r\n", "\n") }

// screen is what the terminal shows now: the alternate screen while the menu
// is up, the normal screen otherwise.
func (tty *ttyCapture) screen() string {
	tty.mu.Lock()
	defer tty.mu.Unlock()
	return tty.emulator.String()
}

// see waits for text in the byte stream, for output written as plain lines.
func (tty *ttyCapture) see(t *testing.T, want string) {
	t.Helper()
	tty.waitFor(t, want, tty.text)
}

// show waits for text on the screen, for the menu, whose renderer redraws
// only the cells that change.
func (tty *ttyCapture) show(t *testing.T, want string) {
	t.Helper()
	tty.waitFor(t, want, tty.screen)
}

func (tty *ttyCapture) waitFor(t *testing.T, want string, read func() string) {
	t.Helper()
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		if strings.Contains(read(), want) {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("terminal missing %q, got %q", want, read())
}

func (tty *ttyCapture) keys(t *testing.T, data string) {
	t.Helper()
	if _, err := tty.master.WriteString(data); err != nil {
		t.Fatal(err)
	}
}

// resize changes the window without notifying the process.
func (tty *ttyCapture) resize(t *testing.T, cols, rows uint16) {
	t.Helper()
	if err := pty.Setsize(tty.slave, &pty.Winsize{Cols: cols, Rows: rows}); err != nil {
		t.Fatal(err)
	}
	tty.mu.Lock()
	tty.emulator.Resize(int(cols), int(rows))
	tty.mu.Unlock()
}

func ttyMode(t *testing.T, tty *os.File) string {
	t.Helper()
	cmd := exec.Command("stty", "-g")
	cmd.Stdin = tty
	data, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("stty -g: %v: %s", err, data)
	}
	return strings.TrimSpace(string(data))
}

var menuWindow = pty.Winsize{Cols: 80, Rows: 24}

const (
	enterAltScreen = "\x1b[?1049h"
	leaveAltScreen = "\x1b[?1049l"
	showCursor     = "\x1b[?25h"
)

type menuProcess struct {
	proc
	input, output *ttyCapture
	prefix        string // written to the terminal before gig started
	initialMode   string
}

func startMenu(t *testing.T, o opts, size pty.Winsize, piped int, args ...string) *menuProcess {
	t.Helper()
	return startMenuWithPrefix(t, o, size, piped, "", args...)
}

func startMenuWithPrefix(t *testing.T, o opts, size pty.Winsize, piped int, prefix string, args ...string) *menuProcess {
	t.Helper()
	stdio := openMenuTTY(t, size)
	if _, err := stdio.slave.WriteString(prefix); err != nil {
		t.Fatal(err)
	}
	stdout := openMenuTTY(t, size)
	initialMode := ttyMode(t, stdio.slave)
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	t.Cleanup(cancel)
	cmd := exec.CommandContext(ctx, gigBinary, args...)
	if o.dir == "" {
		o.dir = t.TempDir()
	}
	if o.home == "" && !o.noHome {
		o.home = t.TempDir()
	}
	cmd.Dir = o.dir
	path := "/usr/bin:/bin"
	if o.path != "" {
		path = o.path + string(os.PathListSeparator) + path
	}
	cmd.Env = []string{"PATH=" + path, "TERM=xterm", "NO_COLOR=1"}
	if !o.noHome {
		cmd.Env = append(cmd.Env, "HOME="+o.home)
	}
	cmd.Env = append(cmd.Env, o.env...)
	p := &menuProcess{
		proc:  proc{t: t, args: args, cmd: cmd, out: &bytes.Buffer{}, errb: &bytes.Buffer{}},
		input: stdio, output: stdout, prefix: prefix, initialMode: initialMode,
	}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = stdio.slave, stdout.slave, stdio.slave
	switch piped {
	case 0:
		cmd.Stdin = strings.NewReader("")
	case 1:
		cmd.Stdout = p.out
	case 2:
		cmd.Stderr = p.errb
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	return p
}

func (p *menuProcess) restored(t *testing.T) {
	t.Helper()
	if mode := ttyMode(t, p.input.slave); mode != p.initialMode {
		t.Errorf("terminal mode = %q, want %q", mode, p.initialMode)
	}
}

// opened waits for the first frame of the menu.
func (p *menuProcess) opened(t *testing.T) {
	t.Helper()
	p.input.show(t, "enter start")
	if out := p.output.raw(); out != "" {
		t.Fatalf("stdout while the menu is up = %q", out)
	}
}

// bracketed checks that every byte of the menu is drawn on the alternate
// screen: outside it gig writes only terminal modes and queries, and after
// leaving it only the text in after (the hint, or nothing before a launch).
func (p *menuProcess) bracketed(t *testing.T, after string) {
	t.Helper()
	gig, ok := strings.CutPrefix(p.input.raw(), strings.ReplaceAll(p.prefix, "\n", "\r\n"))
	if !ok {
		t.Fatalf("terminal output does not start with the prefix: %q", p.input.raw())
	}
	enter := strings.Index(gig, enterAltScreen)
	leave := strings.LastIndex(gig, leaveAltScreen)
	if enter < 0 || leave < enter {
		t.Fatalf("alternate screen entered at %d and left at %d: %q", enter, leave, gig)
	}
	if text := stripControls(gig[:enter]); text != "" {
		t.Errorf("drawn before entering the alternate screen: %q", text)
	}
	if text := stripControls(gig[leave:]); text != strings.ReplaceAll(after, "\n", "\r\n") {
		t.Errorf("drawn after leaving the alternate screen: %q, want %q", text, after)
	}
	if !strings.Contains(gig[leave:], showCursor) {
		t.Errorf("cursor not shown after the menu: %q", gig[leave:])
	}
	if strings.Count(gig, enterAltScreen) != 1 {
		t.Errorf("entered the alternate screen %d times", strings.Count(gig, enterAltScreen))
	}
}

var controlSequence = regexp.MustCompile("\x1b(\\[[\x30-\x3f]*[\x20-\x2f]*[\x40-\x7e]|[\x40-\x5f])")

// stripControls removes escape sequences, keeping text, CR and LF.
func stripControls(s string) string { return controlSequence.ReplaceAllString(s, "") }

// noColor checks that a NO_COLOR menu sets no colors or attributes: the only
// select-graphic-rendition sequence allowed is the bare reset.
func noColor(t *testing.T, output string) {
	t.Helper()
	for _, sgr := range regexp.MustCompile("\x1b\\[([0-9;:]*)m").FindAllStringSubmatch(output, -1) {
		if sgr[1] != "" {
			t.Errorf("NO_COLOR output carries the style %q", sgr[0])
		}
	}
}

func TestMenuTerminalFallbacks(t *testing.T) {
	for _, tc := range []struct {
		name string
		pipe int
		size pty.Winsize
		env  []string
		args []string
		note string // the size line gig prints before the hint
	}{
		{"stdin pipe", 0, menuWindow, nil, nil, ""},
		{"stdout pipe", 1, menuWindow, nil, nil, ""},
		{"stderr pipe", 2, menuWindow, nil, nil, ""},
		{"dumb", -1, menuWindow, []string{"TERM=dumb"}, nil, ""},
		{"TERM unset", -1, menuWindow, []string{"TERM="}, nil, ""},
		{"narrow", -1, pty.Winsize{Cols: 59, Rows: 24}, nil, nil, "the menu needs a window of at least 60x19; this one is 59x24"},
		{"short", -1, pty.Winsize{Cols: 80, Rows: 17}, nil, nil, "the menu needs a window of at least 60x18; this one is 80x17"},
		{"short for a wrapped legend", -1, pty.Winsize{Cols: 60, Rows: 18}, nil, nil, "the menu needs a window of at least 60x19; this one is 60x18"},
		{"narrow and dumb", -1, pty.Winsize{Cols: 59, Rows: 24}, []string{"TERM=dumb"}, nil, ""},
		{"narrow with TERM unset", -1, pty.Winsize{Cols: 59, Rows: 24}, []string{"TERM="}, nil, ""},
		{"narrow with stdin piped", 0, pty.Winsize{Cols: 59, Rows: 24}, nil, nil, ""},
		{"narrow with stdout piped", 1, pty.Winsize{Cols: 59, Rows: 24}, nil, nil, ""},
		{"explicit roster", -1, menuWindow, nil, []string{"who", "--all"}, ""},
		{"explicit JSON", -1, menuWindow, nil, []string{"who", "--all", "--json"}, ""},
		{"end of options", -1, menuWindow, nil, []string{"--"}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o := opts{home: t.TempDir(), dir: t.TempDir(), env: tc.env}
			want := runEnv(t, o, tc.args...)
			if tc.note != "" {
				want.stderr = strings.Replace(want.stderr, wantBareRosterHint, tc.note+"\n"+wantBareRosterHint, 1)
			}
			p := startMenu(t, o, tc.size, tc.pipe, tc.args...)
			got := p.wait()
			if tc.pipe != 1 {
				p.output.see(t, want.stdout)
				got.stdout = p.output.text()
			}
			if tc.pipe != 2 && want.stderr != "" {
				p.input.see(t, want.stderr)
			}
			if tc.pipe != 2 {
				got.stderr = p.input.text()
			}
			if got != want {
				t.Errorf("terminal result = %+v, want %+v", got, want)
			}
			if strings.Contains(p.input.raw(), "\x1b") {
				t.Errorf("fallback wrote terminal controls: %q", p.input.raw())
			}
			p.restored(t)
		})
	}
}

func TestMenuRosterErrorPrecedesRawMode(t *testing.T) {
	o := opts{noHome: true}
	p := startMenu(t, o, menuWindow, -1)
	got := p.wait()
	want := runEnv(t, o)
	p.input.see(t, want.stderr)
	if got.exit != 1 || p.output.text() != "" || p.input.text() != want.stderr {
		t.Errorf("terminal result = %d, %q, %q, want %+v", got.exit, p.output.text(), p.input.text(), want)
	}
	p.restored(t)
}

func TestMenuQuitAndRestore(t *testing.T) {
	for _, tc := range []struct {
		name, keys string
		exit       int
	}{
		{"q", "q", 0}, {"Escape", "\x1b", 0}, {"Ctrl-C", "\x03", 130},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o := opts{home: t.TempDir(), dir: t.TempDir()}
			want := runEnv(t, o)
			p := startMenu(t, o, menuWindow, -1)
			p.opened(t)
			p.input.show(t, "[here]")
			p.input.show(t, "> session")
			p.input.keys(t, "e")
			p.input.show(t, "typed    gig session -e")
			p.input.keys(t, tc.keys)
			got := p.wait()
			p.output.see(t, want.stdout)
			p.input.see(t, wantBareRosterHint)
			if got.exit != tc.exit || p.output.text() != want.stdout {
				t.Errorf("quit = %d, %q", got.exit, p.output.text())
			}
			p.bracketed(t, wantBareRosterHint)
			noColor(t, p.input.raw())
			p.restored(t)
		})
	}
}

func TestMenuStopSignals(t *testing.T) {
	for _, sig := range []syscall.Signal{syscall.SIGTERM, syscall.SIGHUP, syscall.SIGQUIT, syscall.SIGTSTP} {
		t.Run(sig.String(), func(t *testing.T) {
			p := startMenu(t, opts{}, menuWindow, -1)
			p.opened(t)
			if err := p.cmd.Process.Signal(sig); err != nil {
				t.Fatal(err)
			}
			if got, want := p.wait().exit, 128+int(sig); got != want {
				t.Errorf("exit = %d, want %d", got, want)
			}
			p.bracketed(t, "")
			if out := p.output.raw(); out != "" {
				t.Errorf("stdout after a stop signal = %q", out)
			}
			p.restored(t)
		})
	}

	t.Run("SIGINT", func(t *testing.T) {
		o := opts{home: t.TempDir(), dir: t.TempDir()}
		want := runEnv(t, o)
		p := startMenu(t, o, menuWindow, -1)
		p.opened(t)
		if err := p.cmd.Process.Signal(syscall.SIGINT); err != nil {
			t.Fatal(err)
		}
		if got := p.wait().exit; got != 130 {
			t.Errorf("exit = %d, want 130", got)
		}
		p.output.see(t, want.stdout)
		p.input.see(t, wantBareRosterHint)
		p.bracketed(t, wantBareRosterHint)
		p.restored(t)
	})
}

func TestMenuResizeBelowMinimum(t *testing.T) {
	for _, tc := range []struct {
		name  string
		event func(t *testing.T, p *menuProcess)
	}{
		{"resize notification", func(t *testing.T, p *menuProcess) {
			if err := p.cmd.Process.Signal(syscall.SIGWINCH); err != nil {
				t.Fatal(err)
			}
		}},
		// This PTY has no foreground process group, so a size change sends
		// no SIGWINCH by itself: Enter reaches gig before any notification.
		{"Enter before the notification", func(t *testing.T, p *menuProcess) { p.input.keys(t, "\r") }},
		{"Enter right after the notification", func(t *testing.T, p *menuProcess) {
			if err := p.cmd.Process.Signal(syscall.SIGWINCH); err != nil {
				t.Fatal(err)
			}
			p.input.keys(t, "\r")
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFake(t)
			recordMenuStart(t, f, "claude")
			p := startMenu(t, f.opts(), pty.Winsize{Cols: 100, Rows: 24}, -1)
			p.opened(t)
			p.input.resize(t, 59, 17)
			tc.event(t, p)
			if got := p.wait().exit; got != 0 {
				t.Fatalf("exit = %d", got)
			}
			if f.ran() {
				t.Fatalf("the agent started with argv %q", f.argv())
			}
			p.output.see(t, "ROLE")
			p.input.see(t, wantBareRosterHint)
			p.bracketed(t, "the menu needs a window of at least 60x19; this one is 59x17\n"+wantBareRosterHint)
			p.restored(t)
		})
	}
}

func trackedMenuHook(t *testing.T, home, preset string) string {
	t.Helper()
	marker := filepath.Join(t.TempDir(), "hook-input")
	h := &hookFixture{t: t, home: home}
	hook := writeFile(t, filepath.Join(t.TempDir(), "hook"), fmt.Sprintf(
		"#!/bin/sh\ncat >> %q\nprintf '%%s\\n' '{\"preset\":%q,\"source\":\"workspace\"}'\n", marker, preset))
	if err := os.Chmod(hook, 0o755); err != nil {
		t.Fatal(err)
	}
	h.register("picker", hook)
	return marker
}

func recordMenuStart(t *testing.T, f *fakeEnv, cli string) {
	t.Helper()
	script := "#!/bin/sh\n" +
		"for a in \"$@\"; do printf '%s\\0' \"$a\"; done > \"$GIG_FAKE_REC/argv\"\n" +
		"echo $$ > \"$GIG_FAKE_REC/pid\"\n" +
		"if [ -t 0 ]; then stty -g > \"$GIG_FAKE_REC/mode\"; fi\n"
	if err := os.WriteFile(filepath.Join(f.bin, cli), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestMenuLaunchUsesStart(t *testing.T) {
	for _, tc := range []struct {
		name, preset, cli, keys, typed string
		wantHooks                      int
		startArgs                      []string
	}{
		{"here", "codex", "codex", "", "typed    gig session", 6, []string{"session"}},
		{"preset tab", "codex", "claude", "\x1b[C", "typed    gig session -p claude", 5, []string{"session", "-p", "claude"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFake(t)
			recordMenuStart(t, f, tc.cli)
			marker := trackedMenuHook(t, f.home, tc.preset)
			p := startMenu(t, f.opts(), menuWindow, -1)
			p.opened(t)
			p.input.show(t, "hook picker (workspace)")
			if count := strings.Count(readFile(t, marker), "\n"); count != 5 {
				t.Fatalf("initial roster hook calls = %d", count)
			}
			p.input.keys(t, tc.keys)
			p.input.show(t, tc.typed)
			p.input.keys(t, "\r")
			if got := p.wait(); got.exit != 0 {
				t.Fatalf("menu launch exit %d, terminal %q", got.exit, p.input.raw())
			}
			p.bracketed(t, "")
			if p.output.raw() != "" || f.read("pid") != fmt.Sprintf("%d\n", p.pid()) ||
				strings.TrimSpace(f.read("mode")) != p.initialMode {
				t.Errorf("launch stdout %q, pid %q, mode %q (want %q)", p.output.raw(), f.read("pid"), f.read("mode"), p.initialMode)
			}
			if count := strings.Count(readFile(t, marker), "\n"); count != tc.wantHooks {
				t.Errorf("menu hook calls = %d, want %d", count, tc.wantHooks)
			}
			argv := f.argv()
			direct := runEnv(t, f.opts(), append([]string{"start"}, tc.startArgs...)...)
			if direct.exit != 0 {
				t.Fatalf("direct start: %+v", direct)
			}
			f.wantArgv(argv...)
		})
	}
}

// modelCLI writes an agent CLI whose model discovery runs the given script.
func modelCLI(t *testing.T, f *fakeEnv, script string) (marker string) {
	t.Helper()
	marker = filepath.Join(t.TempDir(), "discovered")
	discovery := writeFile(t, filepath.Join(f.bin, "discover"), fmt.Sprintf("#!/bin/sh\necho ran >> %q\n%s\necho '[{\"id\":\"test model\",\"label\":\"Custom Choice\",\"default\":true}]'\n", marker, script))
	if err := os.Chmod(discovery, 0o755); err != nil {
		t.Fatal(err)
	}
	recordMenuStart(t, f, "agent")
	writeCLI(t, f.home, "agent", fmt.Sprintf(`start: [agent, --model, "{model}", --effort, "{effort}"]
can: {effort: [low, high]}
discover: {argv: [%q]}
roles: {session: {model: base, effort: low}}
`, discovery))
	writePreset(t, f.home, "agent", "roles: {session: {cli: agent}}\n")
	writeConfig(t, f.home, "preset: agent\n")
	return marker
}

func TestMenuModelDiscoveryAndOverrides(t *testing.T) {
	f := newFake(t)
	state := filepath.Join(t.TempDir(), "state")
	marker := modelCLI(t, f, "")
	o := f.opts("XDG_STATE_HOME=" + state)

	p := startMenu(t, o, menuWindow, -1)
	p.input.show(t, "typed    gig session")
	p.input.keys(t, "l")
	p.input.show(t, "typed    gig session -p agent")
	p.input.keys(t, "q")
	if got := p.wait().exit; got != 0 || exists(marker) || exists(state) {
		t.Fatalf("exit %d, discovered %v, state exists %v", got, exists(marker), exists(state))
	}

	p = startMenu(t, o, menuWindow, -1)
	p.input.show(t, "typed    gig session")
	p.input.keys(t, "m")
	p.input.show(t, "from discovery")
	p.input.show(t, "the CLI's default")
	p.input.keys(t, "CHoice\r")
	p.input.show(t, "typed    gig session -m 'test model'")
	p.input.keys(t, "e")
	p.input.show(t, "high*")
	p.input.show(t, "runs     agent --model 'test model' --effort high")
	p.input.keys(t, "\r")
	if got := p.wait().exit; got != 0 {
		t.Fatalf("exit %d, terminal %q", got, p.input.raw())
	}
	f.wantArgv("--model", "test model", "--effort", "high")
	if readFile(t, marker) != "ran\n" || !exists(filepath.Join(state, "gig", "models", "agent.json")) {
		t.Fatal("m did not use and cache model discovery")
	}
	p.restored(t)

	p = startMenu(t, o, menuWindow, -1)
	p.input.show(t, "typed    gig session")
	p.input.keys(t, "m")
	p.input.show(t, "from the 24-hour cache")
	p.input.keys(t, "\x03")
	if got := p.wait().exit; got != 130 || readFile(t, marker) != "ran\n" {
		t.Fatalf("cached model picker exit %d, discovery count %q", got, readFile(t, marker))
	}
	p.output.see(t, "ROLE")
	p.input.see(t, wantBareRosterHint)
	p.restored(t)
}

func TestMenuSlowModelLookupDoesNotBlockEscape(t *testing.T) {
	const lookup = 2 * time.Second
	f := newFake(t)
	marker := modelCLI(t, f, fmt.Sprintf("sleep %d", int(lookup/time.Second)))
	state := t.TempDir()
	o := f.opts("XDG_STATE_HOME=" + state)

	p := startMenu(t, o, menuWindow, -1)
	p.opened(t)
	pressed := time.Now()
	p.input.keys(t, "m")
	p.input.show(t, "loading")
	p.input.keys(t, "\x1b")
	p.input.show(t, "enter start")
	if elapsed := time.Since(pressed); elapsed > lookup/2 {
		t.Fatalf("the table came back after %v", elapsed)
	}
	// Once the lookup has answered, the table is still up: q quits rather
	// than going into a model filter.
	deadline := time.Now().Add(3 * time.Second)
	for !exists(filepath.Join(state, "gig", "models", "agent.json")) && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	time.Sleep(200 * time.Millisecond)
	if strings.Contains(p.input.screen(), "models, from") {
		t.Fatalf("the late result opened the model list:\n%s", p.input.screen())
	}
	p.input.keys(t, "q")
	if got := p.wait().exit; got != 0 {
		t.Fatalf("exit %d", got)
	}
	if readFile(t, marker) != "ran\n" {
		t.Errorf("discovery ran %q", readFile(t, marker))
	}
	p.output.see(t, "ROLE")
	p.input.see(t, wantBareRosterHint)
	p.restored(t)
}

func TestMenuReservedRoleUsesExplicitStart(t *testing.T) {
	o := opts{home: t.TempDir(), dir: t.TempDir()}
	writeRoles(t, o.home, "legacy", "roles: {who: {}}\n")
	p := startMenu(t, o, menuWindow, -1)
	p.input.show(t, "> session")
	p.input.keys(t, "6")
	p.input.show(t, "typed    gig start who")
	p.input.keys(t, "q")
	if got := p.wait().exit; got != 0 {
		t.Errorf("exit = %d", got)
	}
}

func TestMenuOpensInSixtyColumns(t *testing.T) {
	o := opts{home: t.TempDir(), dir: t.TempDir()}
	want := runEnv(t, o)
	p := startMenu(t, o, pty.Winsize{Cols: 60, Rows: 19}, -1)
	p.opened(t)
	for _, key := range []string{"↑↓ role", "←→ preset", "m model", "e effort", "x reset", "enter start", "q quit"} {
		p.input.show(t, key)
	}
	p.input.keys(t, "q")
	if got := p.wait().exit; got != 0 {
		t.Fatalf("exit = %d", got)
	}
	p.output.see(t, want.stdout)
	p.input.see(t, wantBareRosterHint)
	p.bracketed(t, wantBareRosterHint)
	p.restored(t)
}

// discoveryGone reports whether the process whose PID is in path has exited
// and been reaped.
func discoveryGone(t *testing.T, path string) bool {
	t.Helper()
	pid, err := strconv.Atoi(strings.TrimSpace(readFile(t, path)))
	if err != nil {
		t.Fatal(err)
	}
	return syscall.Kill(pid, 0) == syscall.ESRCH
}

func TestMenuExitStopsAnOutstandingModelLookup(t *testing.T) {
	for _, tc := range []struct {
		name, keys string
		exit       int
		launches   bool
	}{
		{"Ctrl-C while loading", "\x03", 130, false},
		{"q after Escape", "\x1bq", 0, false},
		{"Enter after Escape", "\x1b\r", 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFake(t)
			pidFile, late := filepath.Join(t.TempDir(), "pid"), filepath.Join(t.TempDir(), "late")
			modelCLI(t, f, fmt.Sprintf("echo $$ > %q\nsleep 2\necho late > %q", pidFile, late))
			p := startMenu(t, f.opts("XDG_STATE_HOME="+t.TempDir()), menuWindow, -1)
			p.opened(t)
			p.input.keys(t, "m")
			p.input.show(t, "loading")
			for !exists(pidFile) {
				time.Sleep(5 * time.Millisecond)
			}
			if rest, ok := strings.CutPrefix(tc.keys, "\x1b"); ok {
				// Escape alone, or the terminal reads it with the next key as Alt.
				p.input.keys(t, "\x1b")
				p.input.show(t, "enter start")
				p.input.keys(t, rest)
			} else {
				p.input.keys(t, tc.keys)
			}
			if got := p.wait().exit; got != tc.exit {
				t.Fatalf("exit = %d, want %d", got, tc.exit)
			}
			if f.ran() != tc.launches {
				t.Errorf("agent started = %v, want %v", f.ran(), tc.launches)
			}
			if !discoveryGone(t, pidFile) {
				t.Error("the discovery process outlived gig")
			}
			if tc.name == "Ctrl-C while loading" {
				time.Sleep(2500 * time.Millisecond)
				if exists(late) {
					t.Error("the discovery ran on after gig exited")
				}
			}
			p.restored(t)
		})
	}
}

func TestMenuResizeToNoLines(t *testing.T) {
	o := opts{home: t.TempDir(), dir: t.TempDir()}
	want := runEnv(t, o)
	p := startMenu(t, o, menuWindow, -1)
	p.opened(t)
	// Bubble Tea reports 24 lines for a window of none.
	if err := pty.Setsize(p.input.slave, &pty.Winsize{Cols: 80, Rows: 0}); err != nil {
		t.Fatal(err)
	}
	if err := p.cmd.Process.Signal(syscall.SIGWINCH); err != nil {
		t.Fatal(err)
	}
	if got := p.wait().exit; got != 0 {
		t.Fatalf("exit = %d", got)
	}
	p.output.see(t, want.stdout)
	p.input.see(t, wantBareRosterHint)
	p.bracketed(t, "the menu needs a window of at least 60x18; this one is 80x0\n"+wantBareRosterHint)
}
