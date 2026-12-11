//go:build unix

package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/creack/pty"

	"github.com/sahil87/gig/internal/ptytest"
)

var menuWindow = pty.Winsize{Cols: 80, Rows: 24}

const (
	enterAltScreen = "\x1b[?1049h"
	leaveAltScreen = "\x1b[?1049l"
	showCursor     = "\x1b[?25h"
)

type menuProcess struct {
	proc
	input, output *ptytest.Terminal
	prefix        string // written to the terminal before gig started
	initialMode   string
}

func startMenu(t *testing.T, o opts, size pty.Winsize, piped int, args ...string) *menuProcess {
	t.Helper()
	return startMenuWithPrefix(t, o, size, piped, "", args...)
}

func startMenuWithPrefix(t *testing.T, o opts, size pty.Winsize, piped int, prefix string, args ...string) *menuProcess {
	t.Helper()
	stdio := ptytest.Open(t, size)
	if _, err := stdio.Slave.WriteString(prefix); err != nil {
		t.Fatal(err)
	}
	stdout := ptytest.Open(t, size)
	initialMode := stdio.Mode(t)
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
	cmd.Stdin, cmd.Stdout, cmd.Stderr = stdio.Slave, stdout.Slave, stdio.Slave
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
	if mode := p.input.Mode(t); mode != p.initialMode {
		t.Errorf("terminal mode = %q, want %q", mode, p.initialMode)
	}
}

// opened waits for the first frame of the menu.
func (p *menuProcess) opened(t *testing.T) {
	t.Helper()
	p.input.Show(t, "enter start")
	if out := p.output.Raw(); out != "" {
		t.Fatalf("stdout while the menu is up = %q", out)
	}
}

// bracketed checks that every byte of the menu is drawn on the alternate
// screen: outside it gig writes only terminal modes and queries, and after
// leaving it only the text in after (the hint, or nothing before a launch).
func (p *menuProcess) bracketed(t *testing.T, after string) {
	t.Helper()
	gig, ok := strings.CutPrefix(p.input.Raw(), strings.ReplaceAll(p.prefix, "\n", "\r\n"))
	if !ok {
		t.Fatalf("terminal output does not start with the prefix: %q", p.input.Raw())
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
		{"short", -1, pty.Winsize{Cols: 80, Rows: 17}, nil, nil, "the menu needs a window of at least 74x18; this one is 80x17"},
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
				p.output.See(t, want.stdout)
				got.stdout = p.output.Text()
			}
			if tc.pipe != 2 && want.stderr != "" {
				p.input.See(t, want.stderr)
			}
			if tc.pipe != 2 {
				got.stderr = p.input.Text()
			}
			if got != want {
				t.Errorf("terminal result = %+v, want %+v", got, want)
			}
			if strings.Contains(p.input.Raw(), "\x1b") {
				t.Errorf("fallback wrote terminal controls: %q", p.input.Raw())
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
	p.input.See(t, want.stderr)
	if got.exit != 1 || p.output.Text() != "" || p.input.Text() != want.stderr {
		t.Errorf("terminal result = %d, %q, %q, want %+v", got.exit, p.output.Text(), p.input.Text(), want)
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
			p.input.Show(t, "[here]")
			p.input.Show(t, "> session")
			p.input.Keys(t, "e")
			p.input.Show(t, "typed    gig session -e")
			p.input.Keys(t, tc.keys)
			got := p.wait()
			p.output.See(t, want.stdout)
			p.input.See(t, wantBareRosterHint)
			if got.exit != tc.exit || p.output.Text() != want.stdout {
				t.Errorf("quit = %d, %q", got.exit, p.output.Text())
			}
			p.bracketed(t, wantBareRosterHint)
			noColor(t, p.input.Raw())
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
			if out := p.output.Raw(); out != "" {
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
		p.output.See(t, want.stdout)
		p.input.See(t, wantBareRosterHint)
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
		{"Enter before the notification", func(t *testing.T, p *menuProcess) { p.input.Keys(t, "\r") }},
		{"Enter right after the notification", func(t *testing.T, p *menuProcess) {
			if err := p.cmd.Process.Signal(syscall.SIGWINCH); err != nil {
				t.Fatal(err)
			}
			p.input.Keys(t, "\r")
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFake(t)
			recordMenuStart(t, f, "claude")
			p := startMenu(t, f.opts(), pty.Winsize{Cols: 100, Rows: 24}, -1)
			p.opened(t)
			p.input.Resize(t, 59, 17)
			tc.event(t, p)
			if got := p.wait().exit; got != 0 {
				t.Fatalf("exit = %d", got)
			}
			if f.ran() {
				t.Fatalf("the agent started with argv %q", f.argv())
			}
			p.output.See(t, "ROLE")
			p.input.See(t, wantBareRosterHint)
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
		{"preset tab", "codex", "agy", "\x1b[C", "typed    gig session -p antigravity", 5, []string{"session", "-p", "antigravity"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFake(t)
			recordMenuStart(t, f, tc.cli)
			marker := trackedMenuHook(t, f.home, tc.preset)
			p := startMenu(t, f.opts(), menuWindow, -1)
			p.opened(t)
			p.input.Show(t, "hook picker (workspace)")
			if count := strings.Count(readFile(t, marker), "\n"); count != 5 {
				t.Fatalf("initial roster hook calls = %d", count)
			}
			p.input.Keys(t, tc.keys)
			p.input.Show(t, tc.typed)
			p.input.Keys(t, "\r")
			if got := p.wait(); got.exit != 0 {
				t.Fatalf("menu launch exit %d, terminal %q", got.exit, p.input.Raw())
			}
			p.bracketed(t, "")
			if p.output.Raw() != "" || f.read("pid") != fmt.Sprintf("%d\n", p.pid()) ||
				strings.TrimSpace(f.read("mode")) != p.initialMode {
				t.Errorf("launch stdout %q, pid %q, mode %q (want %q)", p.output.Raw(), f.read("pid"), f.read("mode"), p.initialMode)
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
	p.input.Show(t, "typed    gig session")
	p.input.Keys(t, "l")
	p.input.Show(t, "typed    gig session -p agent")
	p.input.Keys(t, "q")
	if got := p.wait().exit; got != 0 || exists(marker) || exists(state) {
		t.Fatalf("exit %d, discovered %v, state exists %v", got, exists(marker), exists(state))
	}

	p = startMenu(t, o, menuWindow, -1)
	p.input.Show(t, "typed    gig session")
	p.input.Keys(t, "m")
	p.input.Show(t, "from discovery")
	p.input.Show(t, "the CLI's default")
	p.input.Keys(t, "CHoice\r")
	p.input.Show(t, "typed    gig session -m 'test model'")
	p.input.Keys(t, "e")
	p.input.Show(t, "high*")
	p.input.Show(t, "runs     agent --model 'test model' --effort high")
	p.input.Keys(t, "\r")
	if got := p.wait().exit; got != 0 {
		t.Fatalf("exit %d, terminal %q", got, p.input.Raw())
	}
	f.wantArgv("--model", "test model", "--effort", "high")
	if readFile(t, marker) != "ran\n" || !exists(filepath.Join(state, "gig", "models", "agent.json")) {
		t.Fatal("m did not use and cache model discovery")
	}
	p.restored(t)

	p = startMenu(t, o, menuWindow, -1)
	p.input.Show(t, "typed    gig session")
	p.input.Keys(t, "m")
	p.input.Show(t, "from the 24-hour cache")
	p.input.Keys(t, "\x03")
	if got := p.wait().exit; got != 130 || readFile(t, marker) != "ran\n" {
		t.Fatalf("cached model picker exit %d, discovery count %q", got, readFile(t, marker))
	}
	p.output.See(t, "ROLE")
	p.input.See(t, wantBareRosterHint)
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
	p.input.Keys(t, "m")
	p.input.Show(t, "loading")
	p.input.Keys(t, "\x1b")
	p.input.Show(t, "enter start")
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
	if strings.Contains(p.input.Screen(), "models, from") {
		t.Fatalf("the late result opened the model list:\n%s", p.input.Screen())
	}
	p.input.Keys(t, "q")
	if got := p.wait().exit; got != 0 {
		t.Fatalf("exit %d", got)
	}
	if readFile(t, marker) != "ran\n" {
		t.Errorf("discovery ran %q", readFile(t, marker))
	}
	p.output.See(t, "ROLE")
	p.input.See(t, wantBareRosterHint)
	p.restored(t)
}

func TestMenuReservedRoleUsesExplicitStart(t *testing.T) {
	o := opts{home: t.TempDir(), dir: t.TempDir()}
	writeRoles(t, o.home, "legacy", "roles: {who: {}}\n")
	p := startMenu(t, o, menuWindow, -1)
	p.input.Show(t, "> session")
	p.input.Keys(t, "6")
	p.input.Show(t, "typed    gig start who")
	p.input.Keys(t, "q")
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
		p.input.Show(t, key)
	}
	p.input.Keys(t, "q")
	if got := p.wait().exit; got != 0 {
		t.Fatalf("exit = %d", got)
	}
	p.output.See(t, want.stdout)
	p.input.See(t, wantBareRosterHint)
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
			p.input.Keys(t, "m")
			p.input.Show(t, "loading")
			waitForFile(t, pidFile, p)
			if rest, ok := strings.CutPrefix(tc.keys, "\x1b"); ok {
				// Escape alone, or the terminal reads it with the next key as Alt.
				p.input.Keys(t, "\x1b")
				p.input.Show(t, "enter start")
				p.input.Keys(t, rest)
			} else {
				p.input.Keys(t, tc.keys)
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
	if err := pty.Setsize(p.input.Slave, &pty.Winsize{Cols: 80, Rows: 0}); err != nil {
		t.Fatal(err)
	}
	if err := p.cmd.Process.Signal(syscall.SIGWINCH); err != nil {
		t.Fatal(err)
	}
	if got := p.wait().exit; got != 0 {
		t.Fatalf("exit = %d", got)
	}
	p.output.See(t, want.stdout)
	p.input.See(t, wantBareRosterHint)
	p.bracketed(t, "the menu needs a window of at least 74x18; this one is 80x0\n"+wantBareRosterHint)
}

func TestMenuEnterChordsDoNotLaunch(t *testing.T) {
	for _, tc := range []struct{ name, keys string }{
		{"Ctrl+Enter", "\x1b[13;5u"}, // as the keyboard protocol the menu enables sends it
		{"Alt+Enter", "\x1b\r"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFake(t)
			recordMenuStart(t, f, "claude")
			p := startMenu(t, f.opts(), menuWindow, -1)
			p.opened(t)
			p.input.Keys(t, tc.keys)
			time.Sleep(300 * time.Millisecond)
			p.input.Keys(t, "q")
			if got := p.wait().exit; got != 0 {
				t.Fatalf("exit = %d", got)
			}
			if f.ran() {
				t.Errorf("%s started the agent with argv %q", tc.name, f.argv())
			}
			p.input.See(t, wantBareRosterHint)
		})
	}
}

func TestMenuClosesPromptlyWhileAModelReadStalls(t *testing.T) {
	for _, tc := range []struct {
		name  string
		close func(t *testing.T, p *menuProcess)
		exit  int
		note  string
	}{
		{"Ctrl-C", func(t *testing.T, p *menuProcess) { p.input.Keys(t, "\x03") }, 130, ""},
		{"resize below the minimum", func(t *testing.T, p *menuProcess) {
			p.input.Resize(t, 59, 24)
			if err := p.cmd.Process.Signal(syscall.SIGWINCH); err != nil {
				t.Fatal(err)
			}
		}, 0, "the menu needs a window of at least 60x19; this one is 59x24\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o := opts{home: t.TempDir(), dir: t.TempDir()}
			// Claude's settings file is a FIFO no one writes: reading it
			// blocks until the process ends.
			mkdir(t, filepath.Join(o.home, ".claude"))
			if err := syscall.Mkfifo(filepath.Join(o.home, ".claude", "settings.json"), 0o600); err != nil {
				t.Fatal(err)
			}
			p := startMenu(t, o, menuWindow, -1)
			p.opened(t)
			p.input.Keys(t, "m")
			p.input.Show(t, "loading")
			closed := time.Now()
			tc.close(t, p)
			if got := p.wait().exit; got != tc.exit {
				t.Fatalf("exit = %d, want %d", got, tc.exit)
			}
			if elapsed := time.Since(closed); elapsed > 1500*time.Millisecond {
				t.Errorf("the menu took %v to close", elapsed)
			}
			p.output.See(t, "ROLE")
			p.input.See(t, tc.note+wantBareRosterHint)
			p.restored(t)
		})
	}
}

// waitForFile waits a bounded time for path, and on timeout reports what the
// menu showed, so a discovery that never started is named as such.
func waitForFile(t *testing.T, path string, p *menuProcess) {
	t.Helper()
	deadline := time.Now().Add(4 * time.Second)
	for !exists(path) {
		if time.Now().After(deadline) {
			t.Fatalf("the discovery process never wrote %s; the terminal shows:\n%s", path, p.input.Screen())
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestMenuKeysThroughTheTerminal(t *testing.T) {
	const (
		keypadDown  = "\x1b[57420u" // the keyboard protocol's keypad Down
		keypadEnter = "\x1b[57414u"
	)
	t.Run("keypad Down moves the role", func(t *testing.T) {
		p := startMenu(t, opts{}, menuWindow, -1)
		p.opened(t)
		p.input.Keys(t, keypadDown)
		p.input.Show(t, "typed    gig orchestrator")
		p.input.Keys(t, "q")
		if got := p.wait().exit; got != 0 {
			t.Errorf("exit = %d", got)
		}
	})
	t.Run("keypad Enter chooses a model and U+FFFD reaches the filter", func(t *testing.T) {
		p := startMenu(t, opts{}, menuWindow, -1)
		p.opened(t)
		p.input.Keys(t, "m")
		p.input.Show(t, "filter: _")
		p.input.Keys(t, "\ufffd")
		p.input.Show(t, "filter: \ufffd_")
		p.input.Keys(t, "\x7f")
		p.input.Show(t, "filter: _")
		p.input.Keys(t, "\x1b[B") // from opus, the current model, to sonnet
		p.input.Keys(t, keypadEnter)
		p.input.Show(t, "typed    gig session -m sonnet")
		p.input.Keys(t, "q")
		if got := p.wait().exit; got != 0 {
			t.Errorf("exit = %d", got)
		}
	})
	for _, lock := range []struct {
		name string
		mod  int // the keyboard protocol's modifier bits
	}{{"Caps Lock", 64}, {"Num Lock", 128}, {"Caps and Num Lock", 192}} {
		for _, inList := range []bool{false, true} {
			t.Run("Ctrl-C with "+lock.name+fmt.Sprintf("/model list %v", inList), func(t *testing.T) {
				o := opts{home: t.TempDir(), dir: t.TempDir()}
				want := runEnv(t, o)
				p := startMenu(t, o, menuWindow, -1)
				p.opened(t)
				if inList {
					p.input.Keys(t, "m")
					p.input.Show(t, "filter: _")
				}
				p.input.Keys(t, fmt.Sprintf("\x1b[99;%du", 1+4+lock.mod)) // Ctrl and the lock
				if got := p.wait().exit; got != 130 {
					t.Fatalf("exit = %d", got)
				}
				p.output.See(t, want.stdout)
				p.input.See(t, wantBareRosterHint)
				p.bracketed(t, wantBareRosterHint)
				p.restored(t)
			})
		}
	}
}

func TestMenuOpensAtTheSizeItAsksFor(t *testing.T) {
	for _, tc := range []struct {
		name string
		size pty.Winsize
		note string // empty when the menu opens
	}{
		{"asks for 74x18", pty.Winsize{Cols: 80, Rows: 17}, "the menu needs a window of at least 74x18; this one is 80x17"},
		{"opens at 74x18", pty.Winsize{Cols: 74, Rows: 18}, ""},
		{"one column less asks for 60x19", pty.Winsize{Cols: 73, Rows: 18}, "the menu needs a window of at least 60x19; this one is 73x18"},
		{"opens at 60x19", pty.Winsize{Cols: 60, Rows: 19}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o := opts{home: t.TempDir(), dir: t.TempDir()}
			p := startMenu(t, o, tc.size, -1)
			if tc.note != "" {
				if got := p.wait().exit; got != 0 {
					t.Fatalf("exit = %d", got)
				}
				p.input.See(t, tc.note+"\n"+wantBareRosterHint)
				return
			}
			p.opened(t)
			p.input.Keys(t, "q")
			if got := p.wait().exit; got != 0 {
				t.Fatalf("exit = %d", got)
			}
			p.bracketed(t, wantBareRosterHint)
		})
	}
}

func TestMenuKeyTextThroughTheTerminal(t *testing.T) {
	t.Run("q with Caps Lock quits", func(t *testing.T) {
		p := startMenu(t, opts{}, menuWindow, -1)
		p.opened(t)
		p.input.Keys(t, "\x1b[113;65u") // q, Caps Lock, text omitted
		if got := p.wait().exit; got != 0 {
			t.Fatalf("exit = %d", got)
		}
		p.input.See(t, wantBareRosterHint)
		p.restored(t)
	})
	t.Run("m with Caps Lock opens the list, which takes keypad and odd text", func(t *testing.T) {
		p := startMenu(t, opts{}, menuWindow, -1)
		p.opened(t)
		p.input.Keys(t, "\x1b[109;65;77u") // m, Caps Lock, text M
		p.input.Show(t, "filter: _")
		p.input.Keys(t, "\x1b[57409;1;44u") // keypad decimal whose text is a comma
		p.input.Show(t, "filter: ,_")
		p.input.Keys(t, "\x7f\xef\xef\xbf\xbd") // erase, then a broken start and U+FFFD
		p.input.Show(t, "filter: \ufffd_")
		p.input.Keys(t, "\x7f\u00a0")
		p.input.Show(t, "filter: \u00a0_")
		p.input.Keys(t, "\x1b")
		p.input.Show(t, "enter start")
		p.input.Keys(t, "q")
		if got := p.wait().exit; got != 0 {
			t.Fatalf("exit = %d", got)
		}
	})
}
